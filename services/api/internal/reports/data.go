package reports

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"PROVIO/api/internal/commerce"
	"PROVIO/api/internal/finance"
	"PROVIO/api/internal/insight"
	"PROVIO/api/internal/ports/repositories"
)

// data holds the loaded figures of one report.
type data struct {
	period  Period
	hasPrev bool // sales data covers the whole comparison period

	cur, prev insight.PeriodFinancials
	insights  []insight.BusinessInsight

	stockValue float64
	stockNoHPP int
	stock      repositories.StockHealth

	com, comPrev commerce.CommerceOverview
	fin          finance.FinanceOverview
	po           purchaseFigures
	demand       demandFigures

	ads, adsPrev adFigures
	hasPrevAds   bool

	topRevenue []insight.HeatmapRow
	notes      []string

	products []insight.ProductProfit
	unsold   int // chosen products without sales

	// finProducts: the profit of each product as PROViO Finance counts it.
	finProducts []finance.ProductCost
	// lossDays: days in a row for the loss alert; lossStreaks the products that
	// lost money on each of the last lossDays days of the period.
	lossDays    int
	lossStreaks []lossStreak
}

type lossStreak struct {
	Name string
	Loss float64 // over those days
	Days int     // days in a row up to the end of the period
}

// profit is what remains of the net revenue shown after the total cost shown.
func (d *data) profit() float64     { return d.cur.NetRevenue - d.cur.TotalCost }
func (d *data) prevProfit() float64 { return d.prev.NetRevenue - d.prev.TotalCost }

type adFigures struct{ Clicks, Orders, Spend, GMV float64 }

type purchaseFigures struct {
	Created          int
	CreatedValue     float64
	Pending          int
	PendingValue     float64
	Outstanding      int
	OutstandingValue float64
	Overdue          int
	Receipts         int
	ReceivedUnits    int64
	ReceivedValue    float64
	Open             []openPO
}

type openPO struct {
	Number, Supplier string
	ETA              time.Time
	Value            float64
	Late             bool
}

type demandFigures struct {
	Critical, High, Replenishments int
	Top                            []demandAlert
}

type demandAlert struct{ Product, SKU, Summary string }

const dateISO = "2006-01-02"

// load reads the sources the items need, for the given stores and products
// (empty = all). today is the WIB date of the report.
func (m *Module) load(ctx context.Context, merchantID string, stores, products []string, p Period, today time.Time, need source, lossDays int) (*data, error) {
	if lossDays <= 0 {
		lossDays = defaultLossStreak
	}
	d := &data{period: p, lossDays: lossDays}
	selected := len(stores) > 0
	ictx := insight.WithMerchant(ctx, merchantID)
	if selected {
		var ok bool
		if ictx, ok = insight.WithAllowedStores(ictx, stores); !ok {
			return nil, invalid("toko pada laporan tidak valid")
		}
	}
	if stores == nil {
		stores = []string{}
	}
	if products == nil {
		products = []string{}
	}
	from, to, compFrom, compTo := p.From.Format(dateISO), p.To.Format(dateISO), p.CompFrom.Format(dateISO), p.CompTo.Format(dateISO)

	var firstOrder, lastOrder, firstAd *time.Time
	if err := m.pool.QueryRow(ctx, `
		SELECT MIN(created_at_wib), MAX(created_at_wib),
		       (SELECT MIN(a.date)::timestamp FROM insight.ads_daily a LEFT JOIN commerce.channel_accounts ca ON ca.id = a.channel_account_id
		        WHERE a.merchant_id = $1 AND (NOT $2::bool OR ca.seller_store_id = ANY($3::uuid[])))
		FROM insight.fact_order_lines WHERE merchant_id = $1 AND (NOT $2::bool OR seller_store_id = ANY($3::uuid[]))`,
		merchantID, selected, stores).Scan(&firstOrder, &lastOrder, &firstAd); err != nil {
		return nil, fmt.Errorf("report data span: %w", err)
	}
	covers := func(first *time.Time) bool { return first != nil && first.Before(p.CompFrom.AddDate(0, 0, 1)) }
	d.hasPrev, d.hasPrevAds = covers(firstOrder), covers(firstAd)
	if lastOrder != nil && lastOrder.Before(p.To) {
		d.notes = append(d.notes, fmt.Sprintf("Order terakhir yang tersinkron: %s. Angka penjualan setelah tanggal itu belum masuk.", dateLabel(*lastOrder)))
	}
	if !d.hasPrev && need&(srcFinancials|srcCommerce) != 0 {
		d.notes = append(d.notes, "Data penjualan belum mencakup seluruh periode pembanding, jadi perubahan tidak ditampilkan.")
	}

	if len(products) > 0 {
		d.notes = append(d.notes, "Laporan ini hanya menghitung produk yang dipilih. Biaya marketplace dan biaya per order dibagi menurut nilai produk di tiap pesanan, biaya bulanan menurut porsi penjualan.")
		if need&(srcFinancials|srcSettlement|srcAds) != 0 {
			d.notes = append(d.notes, "Biaya iklan berasal dari kampanye produk yang dipilih. Iklan tingkat toko tidak termasuk.")
		}
		if need&srcPurchase != 0 {
			d.notes = append(d.notes, "Nilai PO dihitung dari harga beli produk yang dipilih, belum termasuk PPN dan ongkir.")
		}
	}

	if need&srcFinancials != 0 {
		r, err := insight.NewComparisons(m.insight).ComparisonSummary(ictx, merchantID, insight.ComparisonRequest{
			Granularity: insight.GranularityCustom, ComparisonMode: insight.CompareCustom,
			From: from, To: to, CompFrom: compFrom, CompTo: compTo, ProductIDs: products,
		})
		if err != nil {
			return nil, fmt.Errorf("report financials: %w", err)
		}
		d.cur, d.prev, d.insights = r.Current, r.Comparison, r.Insights
	}
	if need&srcCommerce != 0 {
		sc := commerce.Scope{MerchantID: merchantID, AllowedStoreIDs: stores, Restricted: selected, ProductIDs: products}
		var err error
		if d.com, err = m.commerce.GetOverview(ctx, sc, from, to); err == nil {
			d.comPrev, err = m.commerce.GetOverview(ctx, sc, compFrom, compTo)
		}
		if err != nil {
			return nil, fmt.Errorf("report commerce: %w", err)
		}
	}
	if need&srcSettlement != 0 {
		var err error
		if d.fin, err = m.finance.GetOverview(ctx, finance.Scope{MerchantID: merchantID, AllowedStoreIDs: stores, Restricted: selected, ProductIDs: products}, from, to); err != nil {
			return nil, fmt.Errorf("report finance: %w", err)
		}
	}
	if need&srcInventory != 0 {
		page, err := m.costs.ListCosts(ctx, merchantID, repositories.CostFilter{StoreRefs: stores, ProductIDs: products, Limit: 1})
		if err != nil {
			return nil, fmt.Errorf("report inventory value: %w", err)
		}
		d.stockValue, d.stockNoHPP = page.Summary.InventoryValue, page.Summary.MissingWithStock
		if d.stock, err = m.costs.StockHealth(ctx, merchantID, stores, products, p.To); err != nil {
			return nil, err
		}
	}
	for _, top := range []struct {
		src  source
		rank string
		dst  *[]insight.HeatmapRow
	}{{srcTopRevenue, "revenue", &d.topRevenue}} {
		if need&top.src == 0 {
			continue
		}
		g, err := insight.NewHeatmaps(m.insight).Heatmap(ictx, merchantID, insight.HeatmapRequest{Source: "orders", Row: "product", Column: "weekday", RankBy: top.rank, Limit: 5, From: from, To: to, ProductIDs: products})
		if err != nil {
			return nil, fmt.Errorf("report top products: %w", err)
		}
		*top.dst = g.Rows
	}
	if need&srcAds != 0 {
		for _, w := range []struct {
			from, to time.Time
			dst      *adFigures
		}{{p.From, p.To, &d.ads}, {p.CompFrom, p.CompTo, &d.adsPrev}} {
			const figures = `SELECT COALESCE(SUM(a.clicks), 0)::float8, COALESCE(SUM(a.broad_orders), 0)::float8, COALESCE(SUM(a.expense), 0)::float8, COALESCE(SUM(a.broad_gmv), 0)::float8 FROM `
			query, args := figures+`
				insight.ads_daily a LEFT JOIN commerce.channel_accounts ca ON ca.id = a.channel_account_id
				WHERE a.merchant_id = $1 AND (NOT $2::bool OR ca.seller_store_id = ANY($3::uuid[])) AND a.date BETWEEN $4 AND $5`, []any{merchantID, selected, stores, w.from, w.to}
			if len(products) > 0 {
				query, args = figures+insight.ProductAdsSQL, []any{merchantID, w.from, w.to, selected, stores, products}
			}
			if err := m.pool.QueryRow(ctx, query, args...).Scan(&w.dst.Clicks, &w.dst.Orders, &w.dst.Spend, &w.dst.GMV); err != nil {
				return nil, fmt.Errorf("report ads: %w", err)
			}
		}
	}
	if need&(srcFinProducts|srcLossStreak) != 0 {
		if err := m.loadFinanceProducts(ctx, merchantID, stores, selected, products, p, need, d); err != nil {
			return nil, err
		}
	}
	if need&srcProducts != 0 && len(products) > 0 {
		var err error
		if d.products, d.unsold, err = m.insight.ProductProfitability(ictx, merchantID, from, to, products); err != nil {
			return nil, fmt.Errorf("report product profitability: %w", err)
		}
		d.notes = append(d.notes, "Product Profitability memakai cara hitung ProfitOS: pesanan aktif, biaya Shopee dari tarif rata-rata, dan produk tanpa HPP diperkirakan 45% dari harga jual. Labanya sebelum biaya operasional, jadi bisa berbeda dari Laba Rugi.")
	}
	if need&srcPurchase != 0 {
		if err := m.loadPurchases(ctx, merchantID, selected, stores, products, p, today, &d.po); err != nil {
			return nil, err
		}
		if selected {
			d.notes = append(d.notes, "PO untuk \"Semua Store\" tidak termasuk karena laporan ini dibatasi ke toko tertentu.")
		}
	}
	if need&srcDemand != 0 {
		if err := m.loadDemand(ctx, merchantID, selected, stores, products, &d.demand); err != nil {
			return nil, err
		}
	}
	return d, nil
}

// poItem limits purchase order items i of merchant $1 to the products parameter.
func poItem(products string) string {
	return `(cardinality(` + products + `::uuid[]) = 0 OR i.variant_id IN (SELECT id FROM inventory.product_variants WHERE merchant_id = $1 AND product_id = ANY(` + products + `::uuid[])))`
}

func (m *Module) loadPurchases(ctx context.Context, merchantID string, selected bool, stores, products []string, p Period, today time.Time, out *purchaseFigures) error {
	// Open value is what is still to come at the purchase price, before PPN and shipping.
	if err := m.pool.QueryRow(ctx, `
		WITH po AS (
			SELECT o.order_date, o.status, o.expected_delivery_date, COALESCE(it.open_value, 0) AS open_value,
			       COALESCE(it.open_qty, 0) > 0 AND o.status IN ('APPROVED', 'ORDERED', 'PARTIALLY_RECEIVED') AS open,
			       CASE WHEN cardinality($7::uuid[]) = 0 THEN o.total_amount ELSE it.ordered_value END AS total_amount
			FROM procure.purchase_orders o
			LEFT JOIN LATERAL (
				SELECT SUM(i.outstanding_qty * i.unit_cost) AS open_value, SUM(GREATEST(i.outstanding_qty, 0)) AS open_qty, SUM(i.ordered_qty * i.unit_cost) AS ordered_value
				FROM procure.purchase_order_items i WHERE i.po_id = o.id AND i.merchant_id = o.merchant_id AND `+poItem("$7")+`
			) it ON true
			WHERE o.merchant_id = $1 AND (NOT $2::bool OR o.seller_store_id = ANY($3::uuid[]))
			  AND (cardinality($7::uuid[]) = 0 OR it.ordered_value IS NOT NULL)
		)
		SELECT COUNT(*) FILTER (WHERE order_date BETWEEN $4 AND $5 AND status NOT IN ('DRAFT', 'CANCELLED')),
		       COALESCE(SUM(total_amount) FILTER (WHERE order_date BETWEEN $4 AND $5 AND status NOT IN ('DRAFT', 'CANCELLED')), 0)::float8,
		       COUNT(*) FILTER (WHERE status = 'PENDING_APPROVAL'),
		       COALESCE(SUM(total_amount) FILTER (WHERE status = 'PENDING_APPROVAL'), 0)::float8,
		       COUNT(*) FILTER (WHERE open), COALESCE(SUM(open_value) FILTER (WHERE open), 0)::float8,
		       COUNT(*) FILTER (WHERE open AND expected_delivery_date < $6)
		FROM po`, merchantID, selected, stores, p.From, p.To, today, products).
		Scan(&out.Created, &out.CreatedValue, &out.Pending, &out.PendingValue, &out.Outstanding, &out.OutstandingValue, &out.Overdue); err != nil {
		return fmt.Errorf("report purchase orders: %w", err)
	}
	if err := m.pool.QueryRow(ctx, `
		SELECT COUNT(DISTINCT g.id), COALESCE(SUM(gi.accepted_qty), 0)::bigint, COALESCE(SUM(gi.accepted_qty * i.unit_cost), 0)::float8
		FROM procure.goods_receivings g
		JOIN procure.purchase_orders o ON o.id = g.po_id AND o.merchant_id = g.merchant_id
		JOIN procure.goods_receiving_items gi ON gi.grn_id = g.id AND gi.merchant_id = g.merchant_id
		JOIN procure.purchase_order_items i ON i.id = gi.po_item_id AND i.merchant_id = gi.merchant_id
		WHERE g.merchant_id = $1 AND g.status = 'POSTED' AND g.receiving_date BETWEEN $4 AND $5
		  AND (NOT $2::bool OR o.seller_store_id = ANY($3::uuid[])) AND `+poItem("$6"), merchantID, selected, stores, p.From, p.To, products).
		Scan(&out.Receipts, &out.ReceivedUnits, &out.ReceivedValue); err != nil {
		return fmt.Errorf("report receivings: %w", err)
	}
	rows, err := m.pool.Query(ctx, `
		SELECT o.po_number, s.name, o.expected_delivery_date::timestamp, SUM(i.outstanding_qty * i.unit_cost)::float8, o.expected_delivery_date < $4
		FROM procure.purchase_orders o
		JOIN procure.suppliers s ON s.id = o.supplier_id AND s.merchant_id = o.merchant_id
		JOIN procure.purchase_order_items i ON i.po_id = o.id AND i.merchant_id = o.merchant_id
		WHERE o.merchant_id = $1 AND o.status IN ('APPROVED', 'ORDERED', 'PARTIALLY_RECEIVED') AND i.outstanding_qty > 0
		  AND (NOT $2::bool OR o.seller_store_id = ANY($3::uuid[])) AND `+poItem("$5")+`
		GROUP BY o.id, s.name ORDER BY o.expected_delivery_date, o.po_number LIMIT 5`, merchantID, selected, stores, today, products)
	if err == nil {
		out.Open, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (o openPO, err error) {
			return o, r.Scan(&o.Number, &o.Supplier, &o.ETA, &o.Value, &o.Late)
		})
	}
	if err != nil {
		return fmt.Errorf("report open purchase orders: %w", err)
	}
	return nil
}

func (m *Module) loadDemand(ctx context.Context, merchantID string, selected bool, stores, products []string, out *demandFigures) error {
	const open = `a.merchant_id = $1 AND a.status NOT IN ('RESOLVED', 'DISMISSED') AND (NOT $2::bool OR a.seller_store_id = ANY($3::uuid[]))
		AND (cardinality($4::uuid[]) = 0 OR a.variant_id IN (SELECT id FROM inventory.product_variants WHERE merchant_id = $1 AND product_id = ANY($4::uuid[])))`
	if err := m.pool.QueryRow(ctx, `
		SELECT COUNT(*) FILTER (WHERE a.severity = 'CRITICAL'), COUNT(*) FILTER (WHERE a.severity = 'HIGH'),
		       (SELECT COUNT(*) FROM procure.replenishment_recommendations r
		        WHERE r.merchant_id = $1 AND r.status = 'PENDING_PROCURE_REVIEW' AND (NOT $2::bool OR r.seller_store_id = ANY($3::uuid[]))
		          AND (cardinality($4::uuid[]) = 0 OR r.product_id = ANY($4::uuid[])))
		FROM inventory.demand_alerts a WHERE `+open, merchantID, selected, stores, products).Scan(&out.Critical, &out.High, &out.Replenishments); err != nil {
		return fmt.Errorf("report demand alerts: %w", err)
	}
	rows, err := m.pool.Query(ctx, `
		SELECT COALESCE(p.name, a.sku), a.sku, a.summary
		FROM inventory.demand_alerts a LEFT JOIN inventory.products p ON p.id = a.product_id AND p.merchant_id = a.merchant_id
		WHERE `+open+` AND a.severity IN ('CRITICAL', 'HIGH')
		ORDER BY a.severity = 'CRITICAL' DESC, a.triggered_at DESC, a.sku LIMIT 5`, merchantID, selected, stores, products)
	if err == nil {
		out.Top, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (a demandAlert, err error) {
			return a, r.Scan(&a.Product, &a.SKU, &a.Summary)
		})
	}
	if err != nil {
		return fmt.Errorf("report top demand alerts: %w", err)
	}
	return nil
}

// loadFinanceProducts reads the profit of each product as /finance counts it:
// for the period, and day by day back from its end for the loss alert.
func (m *Module) loadFinanceProducts(ctx context.Context, merchantID string, stores []string, selected bool, products []string, p Period, need source, d *data) error {
	sc := finance.Scope{MerchantID: merchantID, AllowedStoreIDs: stores, Restricted: selected}
	chosen := map[string]bool{}
	for _, id := range products {
		chosen[id] = true
	}
	keep := func(items []finance.ProductCost) []finance.ProductCost {
		if len(chosen) == 0 {
			return items
		}
		out := items[:0]
		for _, it := range items {
			if chosen[it.ProductID] {
				out = append(out, it)
			}
		}
		return out
	}
	if need&srcFinProducts != 0 {
		items, err := m.finance.ProductCosts(ctx, sc, p.From.Format(dateISO), p.To.Format(dateISO), false, false)
		if err != nil {
			return fmt.Errorf("report product profit: %w", err)
		}
		d.finProducts = keep(items)
	}
	if need&srcLossStreak == 0 {
		return nil
	}
	// Back from the last day: a product stays a candidate while it lost money every day.
	type run struct {
		name string
		loss float64
		days int
	}
	var runs map[string]*run
	for i := 0; i < d.lossDays; i++ {
		day := p.To.AddDate(0, 0, -i).Format(dateISO)
		items, err := m.finance.ProductCosts(ctx, sc, day, day, false, false)
		if err != nil {
			return fmt.Errorf("report loss streak: %w", err)
		}
		next := map[string]*run{}
		for _, it := range keep(items) {
			if it.Profit >= 0 {
				continue
			}
			if i == 0 {
				next[it.Key] = &run{name: it.ProductName, loss: -it.Profit, days: 1}
			} else if r := runs[it.Key]; r != nil {
				r.loss -= it.Profit
				r.days++
				next[it.Key] = r
			}
		}
		runs = next
		if len(runs) == 0 {
			return nil
		}
	}
	for _, r := range runs {
		d.lossStreaks = append(d.lossStreaks, lossStreak{Name: r.name, Loss: r.loss, Days: r.days})
	}
	slices.SortFunc(d.lossStreaks, func(a, b lossStreak) int { return cmp.Or(cmp.Compare(b.Loss, a.Loss), cmp.Compare(a.Name, b.Name)) })
	return nil
}
