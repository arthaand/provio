package finance

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"sentrix/api/internal/domain/settlement"
)

// ProfitOS Overview built like /finance: on the active basis its summary is the Finance
// overview of the period itself; on the completed basis the same calculation limited to
// completed orders, with the period's ads and fixed costs in full.

// ProfitLine is one cost of the profit and loss.
type ProfitLine struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Amount float64 `json:"amount"`
	Note   string  `json:"note"`
	Group  string  `json:"group"` // PRODUCT | ADS | MARKETPLACE | OPERATIONAL
}

// ProfitPeriod is the profit and loss of one period.
type ProfitPeriod struct {
	From      string       `json:"from"`
	To        string       `json:"to"`
	Days      int          `json:"days"`
	Revenue   float64      `json:"revenue"` // net sales
	Orders    int          `json:"orders"`
	Units     float64      `json:"units"`
	Products  int          `json:"products"`
	Costs     []ProfitLine `json:"costs"`
	TotalCost float64      `json:"total_cost"`
	Profit    float64      `json:"profit"`
	MarginPct float64      `json:"margin_pct"`
	AOV       float64      `json:"aov"`

	AdSpend         float64 `json:"ad_spend"`          // all ads of the period, with PPN
	AdSpendProducts float64 `json:"ad_spend_products"` // part that went to products sold that day
	ROAS            float64 `json:"roas"`              // net sales / ad spend before PPN, as Shopee reports it
	BreakEvenROAS   float64 `json:"break_even_roas"`   // the ROAS at which the profit is zero
	TACoS           float64 `json:"tacos"`             // ad spend / net sales, %
	ReturnOnCOGS    float64 `json:"return_on_cogs"`    // profit / HPP, %

	Cogs               float64 `json:"cogs"`
	CogsEstimated      float64 `json:"cogs_estimated"`        // always 0: Finance does not estimate HPP
	ProductsEstimated  int     `json:"products_estimated"`    // products sold without HPP
	RevenueEstimatedPc float64 `json:"revenue_estimated_pct"` // their share of net sales, %
}

// ProfitProduct is a product row of the overview, in the shape of the ProfitOS table.
type ProfitProduct struct {
	SKU         string  `json:"sku"`
	ProductName string  `json:"product_name"`
	ImageURL    string  `json:"image_url"`
	Revenue     float64 `json:"revenue"`
	Profit      float64 `json:"profit"`
	MarginPct   float64 `json:"margin_pct"`
	TotalQty    float64 `json:"total_qty"`
	Freq        int     `json:"freq"`
	CogsCost    float64 `json:"cogs_cost"`
	UnitCogs    float64 `json:"harga_satuan_cogs"`
	CogsMissing bool    `json:"cogs_estimated"` // no HPP: its HPP counts as 0
	AdCost      float64 `json:"ad_cost"`
	Commission  float64 `json:"admin_fee_nominal"`
	Service     float64 `json:"promo_nominal"`      // service and transaction fees
	Shipping    float64 `json:"shipping_nominal"`   // shipping, return shipping and the shipping programme
	Processing  float64 `json:"processing_nominal"` // processing fee
	FeesTotal   float64 `json:"fees_total"`         // every marketplace deduction
	OpsCost     float64 `json:"ops_cost"`           // Cost Management
	ROAS        float64 `json:"roas_real"`
	ROASImpas   float64 `json:"roas_impas"`
}

// ProfitDay is the net sales and profit of one day.
type ProfitDay struct {
	Date    string  `json:"tanggal"`
	Revenue float64 `json:"total_revenue"`
	Profit  float64 `json:"total_profit"`
}

// ProfitAd is ad spend that no product sold on its day, or multi-product/auto shop ads.
type ProfitAd struct {
	Name        string  `json:"nama_iklan"`
	Spend       float64 `json:"sisa_biaya"`
	Category    string  `json:"category,omitempty"` // AUTO_OR_SHOP | NO_ORDERS
	AdType      string  `json:"ad_type,omitempty"`
	BroadGMV    float64 `json:"broad_gmv,omitempty"`
	BroadOrders int64   `json:"broad_orders,omitempty"`
}

// ProfitPareto tells how concentrated net sales are.
type ProfitPareto struct {
	Products     int     `json:"products"`
	Top80        int     `json:"top80"`
	Top80Pct     float64 `json:"top80_pct"`
	TopProduct   string  `json:"top_product"`
	TopShare     float64 `json:"top_share"`
	LossProducts int     `json:"loss_products"`
	LossAmount   float64 `json:"loss_amount"`
}

// ProfitOverview is the ProfitOS Overview of a period.
type ProfitOverview struct {
	Current     ProfitPeriod    `json:"current"`
	Previous    *ProfitPeriod   `json:"previous"`
	Daily       []ProfitDay     `json:"daily"`
	Products    []ProfitProduct `json:"products"`
	Unallocated []ProfitAd      `json:"unallocated_ads"`
	Pareto      ProfitPareto    `json:"pareto"`
	Basis       string          `json:"basis"` // active | completed
	DataFrom    string          `json:"data_from"`
	DataTo      string          `json:"data_to"`
}

// ProfitOverview builds the overview of from–to (YYYY-MM-DD; both empty = all time).
func (m *Module) ProfitOverview(ctx context.Context, sc Scope, fromStr, toStr string, completed bool) (ProfitOverview, error) {
	out := ProfitOverview{Basis: "active", Daily: []ProfitDay{}, Products: []ProfitProduct{}, Unallocated: []ProfitAd{}}
	if completed {
		out.Basis = "completed"
	}
	filterStores, stores := effectiveStoreUUIDs(ctx, m, sc)
	if !filterStores || len(stores) > 0 {
		if first, last, _ := m.loadOrderSpanAndMonths(ctx, sc.MerchantID, filterStores, stores); first != nil && last != nil {
			out.DataFrom, out.DataTo = first.Format("2006-01-02"), last.Format("2006-01-02")
		}
	}
	// The previous period is computed alongside; an explicit period resolves as given.
	allTime := strings.TrimSpace(fromStr) == "" && strings.TrimSpace(toStr) == ""
	var (
		prev    profitPeriodData
		prevErr error
		wg      sync.WaitGroup
	)
	if pf, pt, ok := previousOf(strings.TrimSpace(fromStr), strings.TrimSpace(toStr)); ok && !allTime {
		wg.Add(1)
		go func() {
			defer wg.Done()
			prev, _, _, prevErr = m.profitPeriod(ctx, sc, pf, pt, completed)
			if prevErr == nil {
				out.Previous = &prev.ProfitPeriod
			}
		}()
	}
	cur, ov, products, err := m.profitPeriod(ctx, sc, fromStr, toStr, completed)
	wg.Wait()
	if err != nil {
		return out, err
	}
	if prevErr != nil {
		return out, prevErr
	}
	out.Current = cur.ProfitPeriod

	if completed {
		for day, d := range cur.totals.daily {
			out.Daily = append(out.Daily, ProfitDay{Date: day, Revenue: math.Round(d.net), Profit: math.Round(d.net - d.cost)})
		}
		sort.Slice(out.Daily, func(i, j int) bool { return out.Daily[i].Date < out.Daily[j].Date })
	} else {
		for _, d := range ov.DailyTrend {
			out.Daily = append(out.Daily, ProfitDay{Date: d.Date, Revenue: d.NetSales, Profit: d.NetProfit})
		}
	}

	for _, p := range products {
		out.Products = append(out.Products, profitProduct(p))
	}
	out.Pareto = paretoOfProducts(out.Products, out.Current.Revenue)
	if out.Unallocated, err = m.unallocatedAds(ctx, sc, ov, out.Current.AdSpend-out.Current.AdSpendProducts); err != nil {
		return out, err
	}
	return out, nil
}

type profitPeriodData struct {
	ProfitPeriod
	totals productTotals
}

// profitPeriod is the profit and loss of one period, with the Finance overview and the
// products it is built from.
func (m *Module) profitPeriod(ctx context.Context, sc Scope, fromStr, toStr string, completed bool) (profitPeriodData, FinanceOverview, []ProductCost, error) {
	var out profitPeriodData
	ov, err := m.GetOverview(ctx, sc, fromStr, toStr)
	if err != nil {
		return out, ov, nil, err
	}
	products, totals, err := m.productCostsWith(ctx, sc, ov, completed, false)
	if err != nil {
		return out, ov, nil, err
	}
	out.totals = totals
	s := &out.ProfitPeriod
	s.From, s.To, s.Days, s.Products = ov.From, ov.To, ov.Days, len(products)
	s.Costs = []ProfitLine{}
	var fees ProductFees
	missingRevenue := 0.0
	for _, p := range products {
		s.AdSpendProducts += p.Ads
		f := p.Fees
		fees.Commission += f.Commission
		fees.Service += f.Service
		fees.Transaction += f.Transaction
		fees.Shipping += f.Shipping
		fees.ReturnShipping += f.ReturnShipping
		fees.Processing += f.Processing
		fees.Tax += f.Tax
		fees.Affiliate += f.Affiliate
		fees.Program += f.Program
		fees.Voucher += f.Voucher
		fees.Other += f.Other
		fees.Total += f.Total
		if p.MissingHPP {
			s.ProductsEstimated++
			missingRevenue += p.NetSales
		}
		if completed {
			s.Revenue += p.NetSales
			s.Cogs += p.COGS
		}
	}
	s.AdSpend = ov.AdSpend
	var ops []ProfitLine
	if completed {
		s.Orders, s.Units = totals.orders, totals.units
		perOrder, total := ov.costs.periodCost(totals.stores)
		ops = append(ops,
			ProfitLine{Key: "ops-per-order", Label: "Biaya per pesanan", Amount: perOrder, Group: "OPERATIONAL",
				Note: fmt.Sprintf("Cost Management × %d pesanan selesai", totals.orders)},
			ProfitLine{Key: "ops-fixed", Label: "Biaya tetap, persentase & pengeluaran", Amount: total - perOrder, Group: "OPERATIONAL",
				Note: "Cost Management dan pengeluaran yang dicatat pada periode ini"})
	} else {
		s.Revenue, s.Orders, s.Units, s.Cogs = ov.NetSales, ov.TotalOrders, float64(ov.TotalUnits), ov.COGS
		fees = ProductFees{Commission: ov.CommissionFees, Service: ov.ServiceFees, Transaction: ov.TransactionFees,
			Shipping: ov.ShippingNetCost, ReturnShipping: ov.ReturnShippingCost, Processing: ov.ProcessingFees, Tax: ov.TaxWithheld,
			Affiliate: ov.AffiliateFees, Program: ov.ShippingProgramFees, Voucher: ov.SellerVouchers, Other: ov.OtherCharges,
			Total: ov.TotalMarketplaceFees}
		sort.Slice(ov.CategoryBreakdown, func(i, j int) bool { return ov.CategoryBreakdown[i].TotalAmount > ov.CategoryBreakdown[j].TotalAmount })
		named := 0.0
		for _, c := range ov.CategoryBreakdown {
			note := []string{}
			if c.RuleImpact != 0 {
				note = append(note, "Cost Management "+rupiahStr(c.RuleImpact))
			}
			if c.ExpenseTotal != 0 {
				note = append(note, "pengeluaran "+rupiahStr(c.ExpenseTotal))
			}
			ops = append(ops, ProfitLine{Key: fmt.Sprintf("ops-%d", c.CategoryID), Label: c.CategoryName, Amount: c.TotalAmount, Group: "OPERATIONAL", Note: strings.Join(note, " + ")})
			named += c.TotalAmount
		}
		if rest := ov.ConfiguredCostRulesAmt + ov.PostedExpensesAmt - named; math.Abs(rest) >= 1 {
			ops = append(ops, ProfitLine{Key: "ops-other", Label: "Biaya operasional lainnya", Amount: rest, Group: "OPERATIONAL"})
		}
	}

	cogsNote := "HPP unit yang tidak diretur"
	if s.ProductsEstimated > 0 {
		cogsNote = fmt.Sprintf("%d produk belum punya HPP (dihitung Rp0)", s.ProductsEstimated)
	}
	s.Costs = append(s.Costs,
		ProfitLine{Key: "cogs", Label: "HPP (Modal)", Amount: s.Cogs, Note: cogsNote, Group: "PRODUCT"},
		ProfitLine{Key: "ads", Label: "Iklan Shopee (termasuk PPN 11%)", Amount: s.AdSpend, Group: "ADS",
			Note: fmt.Sprintf("PPN %s; %s untuk produk yang terjual di hari iklannya", rupiahStr(s.AdSpend-s.AdSpend/(1+settlement.AdsTaxRate)), rupiahStr(s.AdSpendProducts))})
	for _, f := range []struct {
		key, label string
		amount     float64
		always     bool
	}{
		{"commission", "Komisi Shopee", fees.Commission, true},
		{"service", "Biaya layanan", fees.Service, true},
		{"transaction", "Biaya transaksi", fees.Transaction, true},
		{"shipping", "Ongkir ditanggung penjual", fees.Shipping, false},
		{"return-shipping", "Ongkir retur", fees.ReturnShipping, false},
		{"affiliate", "Komisi Affiliate", fees.Affiliate, true},
		{"program", "Program Hemat Biaya Kirim", fees.Program, true},
		{"processing", "Biaya proses pesanan", fees.Processing, false},
		{"tax", "Pajak dipotong Shopee", fees.Tax, false},
		{"voucher", "Voucher penjual", fees.Voucher, false},
		{"other", "Potongan Shopee lainnya", fees.Other, false},
	} {
		if f.always || math.Round(f.amount) != 0 {
			note := ""
			if f.key == "other" && f.amount < 0 {
				note = "Negatif: rincian potongan Shopee lebih besar dari total potongannya (kompensasi Shopee), sama seperti di Finance"
			}
			s.Costs = append(s.Costs, ProfitLine{Key: f.key, Label: f.label, Amount: math.Round(f.amount), Group: "MARKETPLACE", Note: note})
		}
	}
	s.Costs = append(s.Costs, ops...)
	for i := range s.Costs {
		s.Costs[i].Amount = math.Round(s.Costs[i].Amount) + 0
		s.TotalCost += s.Costs[i].Amount
	}
	s.Revenue, s.Cogs, s.AdSpendProducts = math.Round(s.Revenue), math.Round(s.Cogs), math.Round(s.AdSpendProducts)
	s.Profit = s.Revenue - s.TotalCost
	if !completed {
		// The same figure as /finance; the lines are rounded one by one.
		s.Profit = ov.NetOperatingProfit
		s.TotalCost = s.Revenue - s.Profit
	}
	if s.Revenue > 0 {
		s.MarginPct = round1(s.Profit / s.Revenue * 100)
		s.TACoS = round1(s.AdSpend / s.Revenue * 100)
		s.RevenueEstimatedPc = round1(missingRevenue / s.Revenue * 100)
	}
	if s.Orders > 0 {
		s.AOV = math.Round(s.Revenue / float64(s.Orders))
	}
	adsNet := s.AdSpend / (1 + settlement.AdsTaxRate)
	if adsNet > 0 {
		s.ROAS = round2(s.Revenue / adsNet)
	}
	if beforeAds := s.Revenue - (s.TotalCost - s.AdSpend); beforeAds > 0 {
		s.BreakEvenROAS = round2((1 + settlement.AdsTaxRate) * s.Revenue / beforeAds)
	}
	if s.Cogs > 0 {
		s.ReturnOnCOGS = round1(s.Profit / s.Cogs * 100)
	}
	return out, ov, products, nil
}

func profitProduct(p ProductCost) ProfitProduct {
	out := ProfitProduct{SKU: p.SKU, ProductName: p.ProductName, ImageURL: p.ImageURL, Revenue: p.NetSales, Profit: p.Profit,
		MarginPct: p.MarginPct, TotalQty: p.Units, Freq: p.Orders, CogsCost: p.COGS, CogsMissing: p.MissingHPP, AdCost: p.Ads,
		Commission: math.Round(p.Fees.Commission), Service: math.Round(p.Fees.Service + p.Fees.Transaction),
		Shipping:   math.Round(p.Fees.Shipping + p.Fees.ReturnShipping + p.Fees.Program),
		Processing: math.Round(p.Fees.Processing), FeesTotal: math.Round(p.Fees.Total), OpsCost: math.Round(p.PerOrder + p.Fixed)}
	if p.Units > 0 {
		out.UnitCogs = math.Round(p.COGS / p.Units)
	}
	if adsNet := p.Ads / (1 + settlement.AdsTaxRate); adsNet > 0 {
		out.ROAS = round2(p.NetSales / adsNet)
	}
	if beforeAds := p.NetSales - p.COGS - p.Fees.Total - p.PerOrder - p.Fixed; beforeAds > 0 {
		out.ROASImpas = round2((1 + settlement.AdsTaxRate) * p.NetSales / beforeAds)
	}
	return out
}

func paretoOfProducts(products []ProfitProduct, revenue float64) ProfitPareto {
	p := ProfitPareto{Products: len(products)}
	for _, x := range products {
		if x.Profit < 0 {
			p.LossProducts++
			p.LossAmount += -x.Profit
		}
	}
	if revenue <= 0 || len(products) == 0 {
		return p
	}
	sorted := append([]ProfitProduct(nil), products...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Revenue > sorted[j].Revenue })
	cum := 0.0
	for i, x := range sorted {
		cum += x.Revenue
		if cum/revenue >= 0.8 {
			p.Top80 = i + 1
			break
		}
	}
	if p.Top80 == 0 {
		p.Top80 = len(sorted)
	}
	p.TopProduct = sorted[0].ProductName
	p.TopShare = round1(sorted[0].Revenue / revenue * 100)
	p.Top80Pct = round1(float64(p.Top80) / float64(len(sorted)) * 100)
	return p
}

// unallocatedAds lists the product campaigns whose spend found no sale of their product
// on the day, then the rest (shop and other ads) so the list adds up to rest.
func (m *Module) unallocatedAds(ctx context.Context, sc Scope, ov FinanceOverview, rest float64) ([]ProfitAd, error) {
	out := []ProfitAd{}
	if math.Round(rest) <= 0 {
		return out, nil
	}
	filterStores, stores := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(stores) == 0 {
		return out, nil
	}
	_, _, from, toExcl, _ := parsePeriodWIB(ov.From, ov.To)
	rows, err := m.pool.Query(ctx, productDaysSQL+`
		SELECT
			COALESCE(NULLIF(c.name, ''), 'Iklan ' || a.campaign_id::text),
			COALESCE(LOWER(MAX(c.ad_type)), 'manual'),
			COALESCE(MAX(cardinality(c.item_ids)), 0)::int,
			SUM(a.expense)::float8,
			COALESCE(SUM(a.broad_gmv), 0)::float8,
			COALESCE(SUM(a.broad_orders), 0)::bigint
		FROM insight.shopee_ads_campaign_daily a
		JOIN insight.shopee_ads_campaigns c ON c.merchant_id = a.merchant_id AND c.channel_account_id = a.channel_account_id AND c.campaign_id = a.campaign_id
		JOIN inventory.channel_accounts ca ON ca.id = a.channel_account_id AND ca.merchant_id = a.merchant_id
		LEFT JOIN LATERAL (
			SELECT master_product_id FROM inventory.channel_products
			WHERE merchant_id = a.merchant_id AND channel_account_id = a.channel_account_id AND external_product_id = c.item_ids[1]::text LIMIT 1
		) cp ON true
		LEFT JOIN product_days pd ON pd.account = a.channel_account_id AND pd.day = a.date AND pd.product = cp.master_product_id
		WHERE a.merchant_id = $1 AND a.date >= ($2::timestamptz AT TIME ZONE 'Asia/Jakarta')::date AND a.date < ($3::timestamptz AT TIME ZONE 'Asia/Jakarta')::date
		  AND a.expense > 0 AND pd.product IS NULL AND (NOT $4::bool OR ca.seller_store_id = ANY($5::uuid[]))
		GROUP BY 1, COALESCE(LOWER(c.ad_type), 'manual') ORDER BY 4 DESC`, sc.MerchantID, from, toExcl, filterStores, stores)
	if err != nil {
		return nil, fmt.Errorf("unallocated ads: %w", err)
	}
	var name, adType string
	var itemCount int
	var spend, broadGMV float64
	var broadOrders int64
	if _, err := pgx.ForEachRow(rows, []any{&name, &adType, &itemCount, &spend, &broadGMV, &broadOrders}, func() error {
		v := math.Round(settlement.AdsCost(spend))
		if v > 0 && v <= rest {
			cat := "NO_ORDERS"
			if adType == "auto" || itemCount == 0 || itemCount > 1 {
				cat = "AUTO_OR_SHOP"
			}
			out = append(out, ProfitAd{
				Name:        name,
				Spend:       v,
				Category:    cat,
				AdType:      adType,
				BroadGMV:    math.Round(broadGMV),
				BroadOrders: broadOrders,
			})
			rest -= v
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("unallocated ads: %w", err)
	}
	if math.Round(rest) > 0 {
		var residualGMV float64
		var residualOrders int64
		_ = m.pool.QueryRow(ctx, `
			SELECT
				COALESCE(SUM(d.broad_gmv), 0)::float8 - COALESCE((
					SELECT SUM(cd.broad_gmv)
					FROM insight.shopee_ads_campaign_daily cd
					JOIN inventory.channel_accounts ca2 ON ca2.id = cd.channel_account_id AND ca2.merchant_id = cd.merchant_id
					WHERE cd.merchant_id = $1
					  AND cd.date >= ($2::timestamptz AT TIME ZONE 'Asia/Jakarta')::date
					  AND cd.date < ($3::timestamptz AT TIME ZONE 'Asia/Jakarta')::date
					  AND (NOT $4::bool OR ca2.seller_store_id = ANY($5::uuid[]))
				), 0)::float8,
				COALESCE(SUM(d.broad_orders), 0)::bigint - COALESCE((
					SELECT SUM(cd.broad_orders)
					FROM insight.shopee_ads_campaign_daily cd
					JOIN inventory.channel_accounts ca2 ON ca2.id = cd.channel_account_id AND ca2.merchant_id = cd.merchant_id
					WHERE cd.merchant_id = $1
					  AND cd.date >= ($2::timestamptz AT TIME ZONE 'Asia/Jakarta')::date
					  AND cd.date < ($3::timestamptz AT TIME ZONE 'Asia/Jakarta')::date
					  AND (NOT $4::bool OR ca2.seller_store_id = ANY($5::uuid[]))
				), 0)::bigint
			FROM insight.shopee_ads_daily d
			JOIN inventory.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
			WHERE d.merchant_id = $1
			  AND d.date >= ($2::timestamptz AT TIME ZONE 'Asia/Jakarta')::date
			  AND d.date < ($3::timestamptz AT TIME ZONE 'Asia/Jakarta')::date
			  AND (NOT $4::bool OR ca.seller_store_id = ANY($5::uuid[]))
		`, sc.MerchantID, from, toExcl, filterStores, stores).Scan(&residualGMV, &residualOrders)

		out = append(out, ProfitAd{
			Name:        "Iklan Produk Otomatis / Iklan Toko",
			Spend:       math.Round(rest),
			Category:    "AUTO_OR_SHOP",
			AdType:      "auto",
			BroadGMV:    math.Max(0, math.Round(residualGMV)),
			BroadOrders: max(int64(0), residualOrders),
		})
	}
	return out, nil
}

// previousOf is the period of the same length just before from–to.
func previousOf(from, to string) (string, string, bool) {
	f, err1 := time.Parse("2006-01-02", from)
	t, err2 := time.Parse("2006-01-02", to)
	if err1 != nil || err2 != nil || t.Before(f) {
		return "", "", false
	}
	days := int(t.Sub(f).Hours()/24) + 1
	pt := f.AddDate(0, 0, -1)
	return pt.AddDate(0, 0, -(days - 1)).Format("2006-01-02"), pt.Format("2006-01-02"), true
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }

func rupiahStr(v float64) string {
	neg := v < 0
	n := int64(math.Round(math.Abs(v)))
	s := fmt.Sprintf("%d", n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-Rp" + b.String()
	}
	return "Rp" + b.String()
}
