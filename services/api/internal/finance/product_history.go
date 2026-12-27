package finance

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"sentrix/api/internal/domain/settlement"
)

// Product history for Profit Optimization: per day the selling price, the ROAS of the
// product's ads and the profit as /finance counts it, and which price and ROAS together
// gave the most profit. It shows what went together on past days, not what caused it.

// HistoryDay is one day of a product.
type HistoryDay struct {
	Date       string  `json:"date"`
	Units      float64 `json:"units"`
	Price      float64 `json:"price"` // net sales per unit
	NetSales   float64 `json:"net_sales"`
	Profit     float64 `json:"profit"`   // as /finance; a day with ads and no sale loses its ads
	AdSpend    float64 `json:"ad_spend"` // with PPN
	AdGMV      float64 `json:"ad_gmv"`
	ROAS       float64 `json:"roas"`        // ad GMV / spend before PPN, as Shopee shows it
	ROASTarget float64 `json:"roas_target"` // set on the campaigns that day, 0 when not recorded
}

// HistoryCombo is the days of one price band and one ROAS band.
type HistoryCombo struct {
	PriceBand    string  `json:"price_band"`
	PriceFrom    float64 `json:"price_from"`
	PriceTo      float64 `json:"price_to"`
	ROASBand     string  `json:"roas_band"`
	Days         int     `json:"days"`
	ProfitPerDay float64 `json:"profit_per_day"`
	UnitsPerDay  float64 `json:"units_per_day"`
	MarginPct    float64 `json:"margin_pct"`
	ROAS         float64 `json:"roas"`        // over those days
	ROASTarget   float64 `json:"roas_target"` // average target recorded on those days, 0 when none
	LowData      bool    `json:"low_data"`    // fewer days than minConfidentDays
	Best         bool    `json:"best"`
}

// ProductHistory is the history of one product over a period.
type ProductHistory struct {
	Key         string         `json:"key"`
	ProductName string         `json:"product_name"`
	From        string         `json:"from"`
	To          string         `json:"to"`
	Days        []HistoryDay   `json:"days"`
	Combos      []HistoryCombo `json:"combos"`
	Best        *HistoryCombo  `json:"best"`
	// Days with ad spend and no sale, and what they cost.
	AdOnlyDays int     `json:"ad_only_days"`
	AdOnlyLoss float64 `json:"ad_only_loss"`
	// TargetsSince: first day ROAS targets were recorded ("" = none yet).
	TargetsSince string `json:"targets_since"`
}

const (
	minBestDays      = 3 // a combination needs this many days to be recommended
	minConfidentDays = 5
)

// ROAS bands, by the ROAS Shopee shows (before PPN).
var roasBands = []struct {
	label string
	below float64
}{{"< 3", 3}, {"3 – 5", 5}, {"5 – 8", 8}, {"≥ 8", math.Inf(1)}}

const noAds = "Tanpa iklan"

func roasBand(spend, roas float64) string {
	if spend <= 0 {
		return noAds
	}
	for _, b := range roasBands {
		if roas < b.below {
			return b.label
		}
	}
	return roasBands[len(roasBands)-1].label
}

// ProductHistory returns the history of the product with the ProfitOS key over from–to.
func (m *Module) ProductHistory(ctx context.Context, sc Scope, key, fromStr, toStr string) (ProductHistory, error) {
	out := ProductHistory{Key: key, Days: []HistoryDay{}, Combos: []HistoryCombo{}}
	ov, err := m.GetOverview(ctx, sc, fromStr, toStr)
	if err != nil {
		return out, err
	}
	out.From, out.To = ov.From, ov.To
	items, totals, err := m.productCostsWith(ctx, sc, ov, false, false)
	if err != nil {
		return out, err
	}
	for _, it := range items {
		if it.Key == key {
			out.ProductName = it.ProductName
		}
	}
	ids := []string{}
	for id := range totals.productIDs[key] {
		ids = append(ids, id)
	}
	ads, since, err := m.productAdsDaily(ctx, sc, ov, ids)
	if err != nil {
		return out, err
	}
	out.TargetsSince = since
	// Ads before the first synced order have no sales to compare with.
	filterStores, stores := effectiveStoreUUIDs(ctx, m, sc)
	firstOrder := ""
	if first, _, _ := m.loadOrderSpanAndMonths(ctx, sc.MerchantID, filterStores, stores); first != nil {
		firstOrder = first.Format("2006-01-02")
	}

	byDay := map[string]*HistoryDay{}
	for day, d := range totals.byKeyDay[key] {
		h := &HistoryDay{Date: day, Units: d.units, NetSales: math.Round(d.net), Profit: math.Round(d.net - d.cost)}
		if d.units > 0 {
			h.Price = math.Round(d.net / d.units)
		}
		byDay[day] = h
	}
	for day, a := range ads {
		if day < firstOrder {
			continue
		}
		h := byDay[day]
		if h == nil {
			// Ads without a sale: their cost is lost (not charged to the product by /finance).
			h = &HistoryDay{Date: day, Profit: -math.Round(settlement.AdsCost(a.spend))}
			byDay[day] = h
			out.AdOnlyDays++
			out.AdOnlyLoss += settlement.AdsCost(a.spend)
		}
		h.AdSpend = math.Round(settlement.AdsCost(a.spend))
		h.AdGMV = math.Round(a.gmv)
		h.ROASTarget = math.Round(a.target*100) / 100
		if a.spend > 0 {
			h.ROAS = math.Round(a.gmv/a.spend*100) / 100
		}
	}
	for _, h := range byDay {
		out.Days = append(out.Days, *h)
	}
	sort.Slice(out.Days, func(i, j int) bool { return out.Days[i].Date < out.Days[j].Date })
	out.AdOnlyLoss = math.Round(out.AdOnlyLoss)
	out.Combos, out.Best = historyCombos(out.Days)
	return out, nil
}

type adsDay struct{ spend, gmv, target float64 }

// productAdsDaily is the ad spend, ad GMV and ROAS target (weighted by spend) per day of
// the campaigns of the products, and the first day targets were recorded.
func (m *Module) productAdsDaily(ctx context.Context, sc Scope, ov FinanceOverview, productIDs []string) (map[string]adsDay, string, error) {
	out := map[string]adsDay{}
	var since *time.Time
	if err := m.pool.QueryRow(ctx, `SELECT MIN(date)::timestamp FROM insight.shopee_ads_campaign_settings_daily WHERE merchant_id = $1`, sc.MerchantID).Scan(&since); err != nil {
		return nil, "", fmt.Errorf("roas target history: %w", err)
	}
	sinceStr := ""
	if since != nil {
		sinceStr = since.Format("2006-01-02")
	}
	if len(productIDs) == 0 {
		return out, sinceStr, nil
	}
	filterStores, stores := effectiveStoreUUIDs(ctx, m, sc)
	if stores == nil {
		stores = []string{}
	}
	rows, err := m.pool.Query(ctx, `
		SELECT to_char(a.date, 'YYYY-MM-DD'), SUM(a.expense)::float8, SUM(a.broad_gmv)::float8,
		       COALESCE(SUM(st.roas_target * a.expense) FILTER (WHERE st.roas_target > 0) / NULLIF(SUM(a.expense) FILTER (WHERE st.roas_target > 0), 0), 0)::float8
		FROM insight.shopee_ads_campaign_daily a
		JOIN insight.shopee_ads_campaigns c ON c.merchant_id = a.merchant_id AND c.channel_account_id = a.channel_account_id AND c.campaign_id = a.campaign_id
		JOIN inventory.channel_accounts ca ON ca.id = a.channel_account_id AND ca.merchant_id = a.merchant_id
		JOIN LATERAL (
			SELECT master_product_id FROM inventory.channel_products
			WHERE merchant_id = a.merchant_id AND channel_account_id = a.channel_account_id AND external_product_id = c.item_ids[1]::text LIMIT 1
		) cp ON cp.master_product_id = ANY($4::uuid[])
		LEFT JOIN insight.shopee_ads_campaign_settings_daily st
		  ON st.merchant_id = a.merchant_id AND st.channel_account_id = a.channel_account_id AND st.campaign_id = a.campaign_id AND st.date = a.date
		WHERE a.merchant_id = $1 AND a.date BETWEEN $2::date AND $3::date AND a.expense > 0
		  AND (NOT $5::bool OR ca.seller_store_id = ANY($6::uuid[]))
		GROUP BY a.date`, sc.MerchantID, ov.From, ov.To, productIDs, filterStores, stores)
	if err != nil {
		return nil, "", fmt.Errorf("product ads daily: %w", err)
	}
	var day string
	var a adsDay
	if _, err := pgx.ForEachRow(rows, []any{&day, &a.spend, &a.gmv, &a.target}, func() error { out[day] = a; return nil }); err != nil {
		return nil, "", fmt.Errorf("product ads daily: %w", err)
	}
	return out, sinceStr, nil
}

// historyCombos groups the days with sales by price band and ROAS band; the best is the
// one with the most profit per day among those with enough days.
func historyCombos(days []HistoryDay) ([]HistoryCombo, *HistoryCombo) {
	var prices []float64
	for _, d := range days {
		if d.Units > 0 {
			prices = append(prices, d.Price)
		}
	}
	if len(prices) == 0 {
		return []HistoryCombo{}, nil
	}
	bands := priceBands(prices)
	type acc struct {
		HistoryCombo
		profit, net, units, spend, gmv, targetSpend, targetSum float64
	}
	groups := map[string]*acc{}
	for _, d := range days {
		if d.Units <= 0 {
			continue
		}
		bi := 0
		for bi < len(bands)-1 && d.Price > bands[bi][1] {
			bi++
		}
		rb := roasBand(d.AdSpend, d.ROAS)
		k := fmt.Sprintf("%d|%s", bi, rb)
		g := groups[k]
		if g == nil {
			g = &acc{HistoryCombo: HistoryCombo{PriceFrom: bands[bi][0], PriceTo: bands[bi][1], ROASBand: rb}}
			g.PriceBand = priceLabel(bands[bi][0], bands[bi][1])
			groups[k] = g
		}
		g.Days++
		g.profit += d.Profit
		g.net += d.NetSales
		g.units += d.Units
		spendNet := d.AdSpend / (1 + settlement.AdsTaxRate)
		g.spend += spendNet
		g.gmv += d.AdGMV
		if d.ROASTarget > 0 {
			g.targetSpend += spendNet
			g.targetSum += d.ROASTarget * spendNet
		}
	}
	out := []HistoryCombo{}
	for _, g := range groups {
		c := g.HistoryCombo
		n := float64(c.Days)
		c.ProfitPerDay = math.Round(g.profit / n)
		c.UnitsPerDay = math.Round(g.units/n*10) / 10
		if g.net > 0 {
			c.MarginPct = math.Round(g.profit/g.net*1000) / 10
		}
		if g.spend > 0 {
			c.ROAS = math.Round(g.gmv/g.spend*100) / 100
		}
		if g.targetSpend > 0 {
			c.ROASTarget = math.Round(g.targetSum/g.targetSpend*100) / 100
		}
		c.LowData = c.Days < minConfidentDays
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ProfitPerDay != out[j].ProfitPerDay {
			return out[i].ProfitPerDay > out[j].ProfitPerDay
		}
		return out[i].Days > out[j].Days
	})
	for i := range out {
		if out[i].Days >= minBestDays && out[i].ProfitPerDay > 0 {
			out[i].Best = true
			best := out[i]
			return out, &best
		}
	}
	return out, nil
}

// priceBands splits the daily prices into up to three bands of about as many days,
// [from, to] each; prices within 3% of each other are one band.
func priceBands(prices []float64) [][2]float64 {
	sort.Float64s(prices)
	lo, hi := prices[0], prices[len(prices)-1]
	if hi <= lo*1.03 || len(prices) < 6 {
		return [][2]float64{{lo, hi}}
	}
	cut := func(q float64) float64 { return prices[int(q*float64(len(prices)-1))] }
	c1, c2 := cut(1.0/3), cut(2.0/3)
	bands := [][2]float64{{lo, c1}}
	if c2 > c1 {
		bands = append(bands, [2]float64{c1 + 1, c2})
	}
	if hi > c2 {
		bands = append(bands, [2]float64{c2 + 1, hi})
	}
	return bands
}

func priceLabel(from, to float64) string {
	if math.Round(from) == math.Round(to) {
		return rupiahStr(from)
	}
	return rupiahStr(from) + " – " + rupiahStr(to)
}
