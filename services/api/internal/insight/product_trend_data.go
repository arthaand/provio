package insight

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"PROVIO/api/internal/domain/settlement"
	"PROVIO/api/internal/insight/repository"
)

func (m *Module) productTrendData(ctx context.Context, merchantID string, period int, only string) (ProductTrendReport, map[string]*trendRaw, error) {
	rep := ProductTrendReport{Period: period, Products: []TrendProduct{}, GeneratedAt: time.Now()}
	if !TrendPeriods[period] {
		return rep, nil, ErrTrendRequest
	}
	now := time.Now().In(wib)
	to := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, wib)
	from := to.AddDate(0, 0, 1-period)
	prevFrom, prevTo := from.AddDate(0, 0, -period), from.AddDate(0, 0, -1)
	rep.From, rep.To, rep.PrevFrom, rep.PrevTo = from.Format("2006-01-02"), to.Format("2006-01-02"), prevFrom.Format("2006-01-02"), prevTo.Format("2006-01-02")
	filterStores, stores := heatmapStores(ctx)
	// Seasonality needs a year besides the two windows.
	start := prevFrom
	if y := to.AddDate(-1, 0, 1); y.Before(start) {
		start = y
	}
	end := to.AddDate(0, 0, 1)

	var first *time.Time
	if err := m.pool.QueryRow(ctx, `SELECT MIN(order_date) FROM commerce.orders WHERE merchant_id = $1 AND order_status NOT IN ('CANCELLED', 'UNPAID')
		AND (NOT $2::bool OR seller_store_id = ANY($3::uuid[]))`, merchantID, filterStores, stores).Scan(&first); err != nil {
		return rep, nil, fmt.Errorf("trend history: %w", err)
	}
	if first == nil {
		rep.Note = "Belum ada pesanan untuk dianalisis."
		rep.Sources, rep.Market = trendSources(false), trendMarket(false)
		return rep, map[string]*trendRaw{}, nil
	}
	fd := first.In(wib)
	histStart := time.Date(fd.Year(), fd.Month(), fd.Day(), 0, 0, 0, 0, wib)
	rep.HistoryStart = histStart.Format("2006-01-02")
	rep.HistoryDays = int(to.Sub(histStart).Hours()/24) + 1
	// Growth needs at least half of the previous window filled with data.
	rep.Comparable = int(prevTo.Sub(maxTime(histStart, prevFrom)).Hours()/24)+1 >= (period+1)/2
	switch {
	case histStart.After(from):
		rep.Note = fmt.Sprintf("Data pesanan baru tersedia sejak %s (%d hari), lebih pendek dari periode %d hari. Pertumbuhan dihitung dari arah penjualan di dalam periode, dan keyakinan diturunkan.", histStart.Format("2 Jan 2006"), rep.HistoryDays, period)
	case !rep.Comparable:
		rep.Note = fmt.Sprintf("Periode pembanding (%s – %s) belum cukup berisi data karena pesanan baru tersedia sejak %s. Pertumbuhan dibaca dari arah penjualan di dalam periode.", prevFrom.Format("2 Jan"), prevTo.Format("2 Jan 2006"), histStart.Format("2 Jan 2006"))
	}

	raws := map[string]*trendRaw{}
	get := func(id string) *trendRaw {
		if raws[id] == nil {
			raws[id] = &trendRaw{id: id, stores: map[string]bool{}, channels: map[string]bool{}, days: map[string]*trendDay{}, free: map[string]float64{}, variants: map[string]*trendVariant{}}
		}
		return raws[id]
	}

	// 1. Sales per product and day, with cost (less goods received back) and a share of the order's fees.
	rows, err := m.pool.Query(ctx, `
		WITH lines AS (
			SELECT o.id AS order_id, COALESCE(oi.product_id, pv.product_id) AS product_id,
			       to_char((o.order_date AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM-DD') AS day,
			       oi.quantity::float8 AS units, (oi.quantity * COALESCE(oi.deal_price, 0))::float8 AS amount,
			       `+keptUnits+` AS kept,
			       COALESCE(NULLIF(pv.cost_price, 0), po.unit_cost, pc.cogs, 0)::float8 AS unit_cost,
			       COALESCE(ss.store_name, 'Tanpa toko') AS store, sc.code AS channel,
			       (COALESCE(f.commission_fee, 0) + COALESCE(f.service_fee, 0) + COALESCE(f.seller_transaction_fee, 0) + COALESCE(f.other_charges, 0))::float8 AS order_fees,
			       SUM(oi.quantity * COALESCE(oi.deal_price, 0)) OVER (PARTITION BY o.id)::float8 AS order_amount
			FROM commerce.orders o
			JOIN commerce.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
			JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
			LEFT JOIN commerce.seller_stores ss ON ss.id = o.seller_store_id
			LEFT JOIN commerce.marketplace_fee_details f ON f.order_id = o.id AND f.merchant_id = o.merchant_id
			LEFT JOIN LATERAL (SELECT v.id, v.product_id, v.cost_price FROM inventory.product_variants v WHERE v.merchant_id = $1
			           AND (v.id = oi.variant_id OR (oi.variant_id IS NULL AND v.sku = oi.internal_sku)) LIMIT 1) pv ON true
			LEFT JOIN LATERAL (SELECT unit_cost FROM procure.purchase_order_items WHERE merchant_id = $1 AND variant_id = pv.id AND unit_cost > 0
			           ORDER BY created_at DESC LIMIT 1) po ON COALESCE(pv.cost_price, 0) = 0
			LEFT JOIN LATERAL (SELECT cogs FROM insight.product_cost WHERE merchant_id = $1 AND (variant_id = pv.id OR variation_sku = oi.internal_sku)
			           AND cogs > 0 LIMIT 1) pc ON COALESCE(pv.cost_price, 0) = 0 AND po.unit_cost IS NULL
			WHERE o.merchant_id = $1 AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date >= $2 AND o.order_date < $3
			  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
			  AND ($6 = '' OR COALESCE(oi.product_id, pv.product_id)::text = $6)
		)
		SELECT product_id::text, day, store, channel, COUNT(DISTINCT order_id)::float8, SUM(units), SUM(amount),
		       SUM(kept * unit_cost), SUM(units) FILTER (WHERE unit_cost > 0),
		       SUM(CASE WHEN order_amount > 0 THEN order_fees * amount / order_amount ELSE 0 END)
		FROM lines WHERE product_id IS NOT NULL
		GROUP BY 1, 2, 3, 4`, merchantID, start, end, filterStores, stores, only)
	if err != nil {
		return rep, nil, fmt.Errorf("trend sales: %w", err)
	}
	for rows.Next() {
		var id, day, store, channel string
		var orders, units, amount, cost, fees float64
		var costed *float64
		if err := rows.Scan(&id, &day, &store, &channel, &orders, &units, &amount, &cost, &costed, &fees); err != nil {
			rows.Close()
			return rep, nil, fmt.Errorf("trend sales: %w", err)
		}
		r := get(id)
		r.stores[store], r.channels[channel] = true, true
		d := r.day(day)
		d.orders += orders
		d.units += units
		d.revenue += amount
		d.cost += cost
		d.fees += fees
		if costed != nil {
			d.costedUnits += *costed
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return rep, nil, fmt.Errorf("trend sales: %w", err)
	}

	// 2. Shopee Ads of the product's campaigns.
	rows, err = m.pool.Query(ctx, `
		SELECT cp.master_product_id::text, to_char(a.date, 'YYYY-MM-DD'),
		       SUM(a.expense)::float8, SUM(a.clicks)::float8, SUM(a.impressions)::float8, SUM(a.broad_orders)::float8
		FROM insight.ads_campaign_daily a
		JOIN insight.ads_campaigns c ON c.merchant_id = a.merchant_id AND c.channel_account_id = a.channel_account_id AND c.campaign_id = a.campaign_id
		JOIN LATERAL (SELECT master_product_id FROM inventory.channel_products WHERE merchant_id = a.merchant_id AND channel_account_id = a.channel_account_id
		           AND external_product_id = c.item_ids[1]::text AND master_product_id IS NOT NULL LIMIT 1) cp ON true
		WHERE a.merchant_id = $1 AND a.date >= $2::date AND a.date < $3::date AND ($4 = '' OR cp.master_product_id::text = $4)`+
		repository.StoreAccountsFilter(ctx, "a.channel_account_id")+`
		GROUP BY 1, 2`, merchantID, start, end, only)
	if err != nil {
		return rep, nil, fmt.Errorf("trend ads: %w", err)
	}
	for rows.Next() {
		var id, day string
		var spend, clicks, impressions, orders float64
		if err := rows.Scan(&id, &day, &spend, &clicks, &impressions, &orders); err != nil {
			rows.Close()
			return rep, nil, fmt.Errorf("trend ads: %w", err)
		}
		d := get(id).day(day)
		d.spend += spend
		d.clicks += clicks
		d.impressions += impressions
		d.adOrd += orders
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return rep, nil, fmt.Errorf("trend ads: %w", err)
	}

	// 3. Products, their free stock and unit cost. Stock is shared by the stores: it counts whatever the filter.
	rows, err = m.pool.Query(ctx, `
		SELECT p.id::text, p.name, COALESCE(p.internal_sku, ''), COALESCE(NULLIF(p.category, ''), 'Tanpa kategori'),
		       COALESCE(NULLIF(p.image_url, ''), (SELECT image_url FROM inventory.channel_products WHERE merchant_id = $1 AND master_product_id = p.id
		                                          AND NULLIF(image_url, '') IS NOT NULL LIMIT 1), ''),
		       COALESCE((SELECT SUM(GREATEST(b.on_hand - b.reserved, 0)) FROM inventory.inventory_balances b
		                 JOIN inventory.product_variants v ON v.id = b.variant_id WHERE v.product_id = p.id AND b.merchant_id = $1 AND b.seller_store_id IS NULL), 0)::int,
		       COALESCE((SELECT AVG(NULLIF(v.cost_price, 0)) FROM inventory.product_variants v WHERE v.product_id = p.id), 0)::float8,
		       (SELECT MIN(o.order_date) FROM commerce.order_items oi JOIN commerce.orders o ON o.id = oi.order_id
		         WHERE oi.merchant_id = $1 AND oi.product_id = p.id AND o.order_status NOT IN ('CANCELLED', 'UNPAID')),
		       p.status,
		       (SELECT COUNT(*) FROM inventory.channel_products cp WHERE cp.merchant_id = $1 AND cp.master_product_id = p.id AND cp.status = 'ACTIVE')::int,
		       COALESCE((SELECT SUM(b.safety_stock) FROM inventory.inventory_balances b JOIN inventory.product_variants v ON v.id = b.variant_id
		                 WHERE v.product_id = p.id AND b.merchant_id = $1 AND b.seller_store_id IS NULL), 0)::int,
		       EXISTS (SELECT 1 FROM inventory.inventory_balances b JOIN inventory.product_variants v ON v.id = b.variant_id WHERE v.product_id = p.id AND b.merchant_id = $1)
		FROM inventory.products p
		WHERE p.merchant_id = $1 AND ($2 = '' OR p.id::text = $2)`, merchantID, only)
	if err != nil {
		return rep, nil, fmt.Errorf("trend products: %w", err)
	}
	for rows.Next() {
		var id, name, sku, category, image string
		var stock int
		var cost float64
		var firstSale *time.Time
		var status string
		var listings, safety int
		var hasBalance bool
		if err := rows.Scan(&id, &name, &sku, &category, &image, &stock, &cost, &firstSale, &status, &listings, &safety, &hasBalance); err != nil {
			rows.Close()
			return rep, nil, fmt.Errorf("trend products: %w", err)
		}
		r := raws[id]
		if r == nil {
			if stock <= 0 || filterStores { // nothing to say about a product neither sold nor stocked
				continue
			}
			r = get(id)
		}
		r.name, r.sku, r.category, r.image, r.stock, r.unitCost = name, sku, category, image, stock, cost
		r.status, r.listings, r.safety, r.hasBalance = status, listings, safety, hasBalance
		if firstSale != nil {
			r.first = firstSale.In(wib)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return rep, nil, fmt.Errorf("trend products: %w", err)
	}
	for id, r := range raws {
		if r.name == "" { // ads of a product no longer in the catalog
			delete(raws, id)
		}
	}

	// 3b. Variants: their current free stock and daily sales, to see which ones ran out.
	rows, err = m.pool.Query(ctx, `
		SELECT v.product_id::text, v.id::text, COALESCE(v.sku, ''), COALESCE(NULLIF(v.variant_name, ''), v.attributes->>'variation', ''), v.status = 'ACTIVE',
		       COALESCE((SELECT SUM(GREATEST(b.on_hand - b.reserved, 0)) FROM inventory.inventory_balances b
		                 WHERE b.variant_id = v.id AND b.merchant_id = $1 AND b.seller_store_id IS NULL), 0)::int
		FROM inventory.product_variants v WHERE v.merchant_id = $1 AND ($2 = '' OR v.product_id::text = $2)`, merchantID, only)
	if err != nil {
		return rep, nil, fmt.Errorf("trend variants: %w", err)
	}
	for rows.Next() {
		var pid string
		v := &trendVariant{units: map[string]float64{}, free: map[string]float64{}}
		if err := rows.Scan(&pid, &v.id, &v.sku, &v.name, &v.active, &v.stock); err != nil {
			rows.Close()
			return rep, nil, fmt.Errorf("trend variants: %w", err)
		}
		if r := raws[pid]; r != nil {
			r.variants[v.id] = v
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return rep, nil, fmt.Errorf("trend variants: %w", err)
	}
	rows, err = m.pool.Query(ctx, `
		SELECT COALESCE(oi.product_id, v.product_id)::text, oi.variant_id::text,
		       to_char((o.order_date AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM-DD'), SUM(oi.quantity)::float8
		FROM commerce.orders o JOIN commerce.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
		JOIN inventory.product_variants v ON v.id = oi.variant_id
		WHERE o.merchant_id = $1 AND o.order_status NOT IN ('CANCELLED', 'UNPAID') AND o.order_date >= $2 AND o.order_date < $3
		  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[])) AND ($6 = '' OR COALESCE(oi.product_id, v.product_id)::text = $6)
		GROUP BY 1, 2, 3`, merchantID, start, end, filterStores, stores, only)
	if err != nil {
		return rep, nil, fmt.Errorf("trend variant sales: %w", err)
	}
	for rows.Next() {
		var pid, vid, day string
		var units float64
		if err := rows.Scan(&pid, &vid, &day, &units); err != nil {
			rows.Close()
			return rep, nil, fmt.Errorf("trend variant sales: %w", err)
		}
		if r := raws[pid]; r != nil && r.variants[vid] != nil {
			r.variants[vid].units[day] += units
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return rep, nil, fmt.Errorf("trend variant sales: %w", err)
	}
	// Each variant's share of the product's demand. Variants on sale but never sold share
	// what is left equally only when nothing sold at all.
	for _, r := range raws {
		total, listed := 0.0, 0
		for id, v := range r.variants {
			n := 0.0
			for _, u := range v.units {
				n += u
			}
			if !v.active && n == 0 {
				delete(r.variants, id) // withdrawn and unsold: no demand to serve
				continue
			}
			v.share = n
			total += n
			listed++
		}
		for _, v := range r.variants {
			switch {
			case total > 0:
				v.share /= total
			case listed > 0:
				v.share = 1 / float64(listed)
			}
		}
	}

	// 4. Free stock at the end of each day, rebuilt from the warehouse ledger: the last
	//    entry of each variant and warehouse on a day, carried to the following days.
	rows, err = m.pool.Query(ctx, `
		SELECT v.product_id::text, l.variant_id::text || ':' || l.warehouse_id::text || ':' || COALESCE(l.seller_store_id::text, ''),
		       to_char((l.created_at AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM-DD'),
		       (array_agg(l.on_hand_after - l.reserved_after ORDER BY l.created_at DESC, l.id DESC))[1]::float8
		FROM inventory.inventory_ledger l JOIN inventory.product_variants v ON v.id = l.variant_id
		WHERE l.merchant_id = $1 AND l.created_at < $2 AND ($3 = '' OR v.product_id::text = $3)
		GROUP BY 1, 2, 3`, merchantID, end, only)
	if err != nil {
		return rep, nil, fmt.Errorf("trend stock history: %w", err)
	}
	type entry struct {
		pair, day string
		free      float64
	}
	byProduct := map[string][]entry{}
	var stockSince string
	for rows.Next() {
		var id string
		var e entry
		if err := rows.Scan(&id, &e.pair, &e.day, &e.free); err != nil {
			rows.Close()
			return rep, nil, fmt.Errorf("trend stock history: %w", err)
		}
		if raws[id] != nil {
			byProduct[id] = append(byProduct[id], e)
		}
		if stockSince == "" || e.day < stockSince {
			stockSince = e.day
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return rep, nil, fmt.Errorf("trend stock history: %w", err)
	}
	// The ledger's first day for the whole merchant, also when one product is asked for.
	var ledgerStart *time.Time
	if err := m.pool.QueryRow(ctx, `SELECT MIN(created_at) FROM inventory.inventory_ledger WHERE merchant_id = $1`, merchantID).Scan(&ledgerStart); err != nil {
		return rep, nil, fmt.Errorf("trend stock history: %w", err)
	}
	if ledgerStart != nil {
		stockSince = ledgerStart.In(wib).Format("2006-01-02")
	}
	rep.StockSince = stockSince
	// Opening balances were written only for stock above zero: a variant without an
	// entry yet had none, and a product without any entry has not moved since the ledger began.
	since, _ := time.ParseInLocation("2006-01-02", stockSince, wib)
	for id, r := range raws {
		if stockSince == "" || !r.hasBalance {
			continue
		}
		r.stockFrom = since
		list := byProduct[id]
		if len(list) == 0 {
			for d := since; !d.After(to); d = d.AddDate(0, 0, 1) {
				k := d.Format("2006-01-02")
				r.free[k] = math.Max(0, float64(r.stock))
				for _, v := range r.variants {
					v.free[k] = math.Max(0, float64(v.stock))
				}
			}
			continue
		}
		byDay := map[string][]entry{}
		for _, e := range list {
			byDay[e.day] = append(byDay[e.day], e)
		}
		current := map[string]float64{}
		for d := r.stockFrom; !d.After(to); d = d.AddDate(0, 0, 1) {
			k := d.Format("2006-01-02")
			for _, e := range byDay[k] {
				current[e.pair] = math.Max(0, e.free)
			}
			total := 0.0
			perVariant := map[string]float64{}
			for pair, v := range current {
				total += v
				perVariant[strings.SplitN(pair, ":", 2)[0]] += v
			}
			r.free[k] = total
			for vid, v := range r.variants {
				v.free[k] = perVariant[vid]
			}
		}
	}
	hist, _ := time.ParseInLocation("2006-01-02", rep.HistoryStart, wib)
	for _, r := range raws {
		inferOutBeforeLedger(r, hist)
	}
	hasAds := false
	for _, r := range raws {
		for _, d := range r.days {
			if d.spend > 0 || d.clicks > 0 {
				hasAds = true
			}
		}
	}
	rep.Sources, rep.Market = trendSources(hasAds), trendMarket(hasAds)
	return rep, raws, nil
}

// inferOutBeforeLedger marks the days before the stock ledger on which an item was
// already out of stock. Stock only goes down through sales, so an item that is out on the
// first ledger day and has not sold since day X has had no stock since the day after X.
// Without this, those days count as unknown (possibly in stock) and a stock-out would
// read as falling demand.
func inferOutBeforeLedger(r *trendRaw, hist time.Time) {
	if r.stockFrom.IsZero() {
		return
	}
	k0 := r.stockFrom.Format("2006-01-02")
	since := func(free float64, sold func(string) float64) time.Time {
		if free > 0 {
			return time.Time{}
		}
		for d := r.stockFrom; !d.Before(hist); d = d.AddDate(0, 0, -1) {
			if sold(d.Format("2006-01-02")) > 0 {
				if d.Equal(r.stockFrom) {
					return time.Time{} // it still had stock on the first ledger day
				}
				return d.AddDate(0, 0, 1)
			}
		}
		return time.Time{} // never sold: nothing shows it ever had stock
	}
	r.outSince = since(r.free[k0], func(k string) float64 {
		if x := r.days[k]; x != nil {
			return x.units
		}
		return 0
	})
	for _, v := range r.variants {
		v.outSince = since(v.free[k0], func(k string) float64 { return v.units[k] })
	}
}

// keptUnits is settlement.KeptUnitsSQL: units still a cost after returns came back.
const keptUnits = settlement.KeptUnitsSQL

func (m *Module) productTrendSplit(ctx context.Context, merchantID, productID string, from, to time.Time) ([]TrendSplit, error) {
	filterStores, stores := heatmapStores(ctx)
	rows, err := m.pool.Query(ctx, `
		SELECT COALESCE(ss.store_name, 'Tanpa toko'), sc.code, SUM(oi.quantity)::int, SUM(oi.quantity * COALESCE(oi.deal_price, 0))::float8
		FROM commerce.orders o JOIN commerce.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
		JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
		LEFT JOIN commerce.seller_stores ss ON ss.id = o.seller_store_id
		LEFT JOIN inventory.product_variants v ON v.id = oi.variant_id
		WHERE o.merchant_id = $1 AND o.order_status NOT IN ('CANCELLED', 'UNPAID') AND o.order_date >= $2 AND o.order_date < $3
		  AND COALESCE(oi.product_id, v.product_id)::text = $4 AND (NOT $5::bool OR o.seller_store_id = ANY($6::uuid[]))
		GROUP BY 1, 2 ORDER BY 4 DESC`, merchantID, from, to.AddDate(0, 0, 1), productID, filterStores, stores)
	if err != nil {
		return nil, fmt.Errorf("trend split: %w", err)
	}
	defer rows.Close()
	out := []TrendSplit{}
	for rows.Next() {
		var s TrendSplit
		if err := rows.Scan(&s.Name, &s.Channel, &s.Units, &s.Revenue); err != nil {
			return nil, fmt.Errorf("trend split: %w", err)
		}
		s.Revenue = math.Round(s.Revenue)
		out = append(out, s)
	}
	return out, rows.Err()
}

func trendSources(hasAds bool) []TrendSource {
	ads := TrendSource{Name: "Shopee Ads", Available: hasAds, Detail: "Klik, tayangan, biaya per klik, dan pesanan dari iklan per produk."}
	if !hasAds {
		ads.Detail = "Belum ada data iklan untuk produk di periode ini: konversi dan persaingan tidak dihitung."
	}
	return []TrendSource{
		{Name: "Pesanan marketplace", Available: true, Detail: "Unit, omzet, dan harga jual dari pesanan yang tidak batal, semua toko dan marketplace."},
		{Name: "HPP & biaya marketplace", Available: true, Detail: "HPP produk (dikurangi retur layak jual) dan potongan marketplace per pesanan."},
		ads,
		{Name: "Stok gudang", Available: true, Detail: "Stok bebas (on hand dikurangi reserved) di semua gudang."},
	}
}

func trendMarket(hasAds bool) []TrendSource {
	return []TrendSource{
		{Name: "Produk pesaing", Detail: "Belum ada sumber data pesaing yang terhubung."},
		{Name: "Harga pesaing", Detail: "Belum ada sumber data harga pesaing. Tren harga memakai harga jual toko sendiri."},
		{Name: "Tren pencarian", Detail: "Belum ada sumber data pencarian (misalnya kata kunci Shopee atau Google Trends)."},
		{Name: "Permintaan pasar", Available: true, Detail: "Dibaca dari pertumbuhan dan arah penjualan toko sendiri."},
		{Name: "Popularitas produk", Available: hasAds, Detail: "Dibaca dari tayangan dan klik Shopee Ads."},
		{Name: "Kejenuhan pasar", Available: hasAds, Detail: "Dibaca dari kenaikan biaya per klik iklan dan turunnya harga jual."},
		{Name: "Permintaan musiman", Detail: fmt.Sprintf("Butuh minimal %d hari riwayat penjualan.", seasonalMinDays)},
	}
}
