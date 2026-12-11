package insight

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"sentrix/api/internal/domain/settlement"
	"sentrix/api/internal/insight/repository"
)

// Product Trend Intelligence: whether a product still has a market, from the shop's own
// orders, costs, marketplace fees, Shopee Ads and stock. Revenue alone never makes a
// product good: the score weighs demand growth, profit, competition and stock risk.
// Nothing is guessed. A figure without data is nil and lowers the confidence.

var ErrTrendRequest = errors.New("invalid product trend request")

// TrendPeriods are the windows the page offers, in days.
var TrendPeriods = map[int]bool{7: true, 30: true, 90: true, 180: true, 365: true}

const (
	trendLeadDays   = 14 // days to restock: what the stock must cover before new goods arrive
	trendSafetyDays = 7
	trendOverstock  = 90 // days of stock beyond which money sits in the warehouse
	seasonalMinDays = 365
)

// Classes, stages and decisions.
const (
	ClassHot       = "HOT_TREND"
	ClassGrowing   = "GROWING"
	ClassStable    = "STABLE"
	ClassSaturated = "SATURATED"
	ClassDeclining = "DECLINING"
	ClassDead      = "DEAD"
	ClassSeasonal  = "SEASONAL"

	StageIntroduction = "INTRODUCTION"
	StageGrowth       = "GROWTH"
	StageMaturity     = "MATURITY"
	StageSaturation   = "SATURATION"
	StageDecline      = "DECLINE"

	ActBuyMore  = "BUY_MORE"
	ActScaleAds = "SCALE_ADS"
	ActMaintain = "MAINTAIN"
	ActOptimize = "OPTIMIZE"
	ActReduce   = "REDUCE_STOCK"
	ActStop     = "STOP_SELLING"
)

// TrendMetric is one figure with how it is read. Value is nil when the data is missing.
type TrendMetric struct {
	Value  *float64 `json:"value"`
	Label  string   `json:"label"`  // short reading, e.g. "Naik", "Sehat"
	Source string   `json:"source"` // where it comes from
	Note   string   `json:"note,omitempty"`
}

type TrendIndicator struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Positive bool   `json:"positive"`
}

type TrendRecommendation struct {
	Action     string           `json:"action"`
	Reason     string           `json:"reason"`
	Indicators []TrendIndicator `json:"indicators"`
	Confidence int              `json:"confidence"` // 0-100
	Risk       string           `json:"risk"`       // LOW | MEDIUM | HIGH
	RiskNote   string           `json:"risk_note"`
}

type TrendForecast struct {
	Units7         float64  `json:"units_7"`
	Units30        float64  `json:"units_30"`
	Units90        float64  `json:"units_90"`
	Revenue30      float64  `json:"revenue_30"`
	Profit30       *float64 `json:"profit_30"`        // nil without a known cost
	RecommendStock int      `json:"recommend_stock"`  // units to buy now, 0 when the stock suffices
	DeadStockUnits int      `json:"dead_stock_units"` // stock beyond 90 days of demand
	DeadStockValue *float64 `json:"dead_stock_value"` // at cost
	Method         string   `json:"method"`
}

type TrendMetrics struct {
	SalesGrowth     TrendMetric `json:"sales_growth"`     // % vs the previous window
	SalesVelocity   TrendMetric `json:"sales_velocity"`   // units per day
	DemandMomentum  TrendMetric `json:"demand_momentum"`  // % change per week within the window
	ProfitMargin    TrendMetric `json:"profit_margin"`    // % of net sales after cost, fees and ads
	ConversionRate  TrendMetric `json:"conversion_rate"`  // % ad orders per ad click
	Competition     TrendMetric `json:"competition"`      // change of the cost per ad click
	PriceTrend      TrendMetric `json:"price_trend"`      // % change of the own selling price
	InventoryHealth TrendMetric `json:"inventory_health"` // days of stock
	Seasonality     TrendMetric `json:"seasonality"`
}

type TrendProduct struct {
	ProductID      string              `json:"product_id"`
	Name           string              `json:"name"`
	SKU            string              `json:"sku"`
	Category       string              `json:"category"`
	ImageURL       string              `json:"image_url"`
	Stores         []string            `json:"stores"`
	Channels       []string            `json:"channels"`
	Score          int                 `json:"score"` // Product Trend Score 0-100
	Class          string              `json:"class"`
	Stage          string              `json:"stage"`
	Units          int                 `json:"units"`
	PrevUnits      int                 `json:"prev_units"`
	Orders         int                 `json:"orders"`
	Revenue        float64             `json:"revenue"`
	Profit         *float64            `json:"profit"`
	Stock          int                 `json:"stock"`
	FirstSale      string              `json:"first_sale"`
	NeverSold      bool                `json:"never_sold"` // stocked, never ordered
	Metrics        TrendMetrics        `json:"metrics"`
	Recommendation TrendRecommendation `json:"recommendation"`
	Forecast       TrendForecast       `json:"forecast"`
	Confidence     int                 `json:"confidence"`
	ConfidenceNote string              `json:"confidence_note"`
}

type TrendSource struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Detail    string `json:"detail"`
}

type TrendOverview struct {
	Analyzed       int            `json:"analyzed"`
	ByClass        map[string]int `json:"by_class"`
	ByStage        map[string]int `json:"by_stage"`
	ByAction       map[string]int `json:"by_action"`
	DeadRisk       int            `json:"dead_risk"`  // dead or with dead stock
	NeverSold      int            `json:"never_sold"` // stocked products never ordered, not in Analyzed
	NeverSoldStock int            `json:"never_sold_stock"`
	AverageScore   float64        `json:"average_score"`
}

type ProductTrendReport struct {
	Period       int            `json:"period"`
	From         string         `json:"from"`
	To           string         `json:"to"`
	PrevFrom     string         `json:"prev_from"`
	PrevTo       string         `json:"prev_to"`
	HistoryStart string         `json:"history_start"`
	HistoryDays  int            `json:"history_days"`
	Comparable   bool           `json:"comparable"` // the previous window has data
	Note         string         `json:"note,omitempty"`
	Overview     TrendOverview  `json:"overview"`
	Products     []TrendProduct `json:"products"`
	Sources      []TrendSource  `json:"sources"`
	Market       []TrendSource  `json:"market"`
	GeneratedAt  time.Time      `json:"generated_at"`
}

type TrendPoint struct {
	Date     string   `json:"date"`
	Units    float64  `json:"units"`
	Revenue  float64  `json:"revenue"`
	Profit   *float64 `json:"profit"`
	AdSpend  float64  `json:"ad_spend"`
	Forecast bool     `json:"forecast"`
}

type ProductTrendDetail struct {
	Product TrendProduct `json:"product"`
	Daily   []TrendPoint `json:"daily"` // the window and, after it, 30 forecast days
	ByStore []TrendSplit `json:"by_store"`
}

type TrendSplit struct {
	Name    string  `json:"name"`
	Channel string  `json:"channel"`
	Units   int     `json:"units"`
	Revenue float64 `json:"revenue"`
}

// per product and day
type trendDay struct {
	units, orders       float64
	revenue, cost, fees float64
	costedUnits         float64
	spend, clicks       float64
	impressions, adOrd  float64
}

type trendRaw struct {
	id, name, sku, category, image string
	cap                            float64 // daily units above this are one-off bulk orders, for the trend
	spikes                         int
	first                          time.Time
	stock                          int
	unitCost                       float64
	stores, channels               map[string]bool
	days                           map[string]*trendDay // by YYYY-MM-DD
}

// trendUnits caps a day's units at the product's spike cap.
func (r *trendRaw) trendUnits(u float64) float64 {
	if r.cap > 0 && u > r.cap {
		return r.cap
	}
	return u
}

// setSpikeCap: a day above three times the usual selling day (the median of the days
// with sales), and above 3 units, is a bulk order that says little about demand.
func (r *trendRaw) setSpikeCap(from, to time.Time) {
	var days []float64
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		if x := r.days[d.Format("2006-01-02")]; x != nil && x.units > 0 {
			days = append(days, x.units)
		}
	}
	if len(days) < 4 {
		return
	}
	r.cap = math.Max(3, 3*median(days))
	for _, u := range days {
		if u > r.cap {
			r.spikes++
		}
	}
}

func (r *trendRaw) day(d string) *trendDay {
	if r.days[d] == nil {
		r.days[d] = &trendDay{}
	}
	return r.days[d]
}

// ProductTrends analyses every product sold or stocked over the period (days) ending today.
func (m *Module) ProductTrends(ctx context.Context, merchantID string, period int) (ProductTrendReport, error) {
	rep, raws, err := m.productTrendData(ctx, merchantID, period, "")
	if err != nil {
		return rep, err
	}
	return finishTrendReport(rep, raws), nil
}

// ProductTrendDetail is one product with its daily series and forecast.
func (m *Module) ProductTrendDetail(ctx context.Context, merchantID string, period int, productID string) (ProductTrendDetail, error) {
	var out ProductTrendDetail
	if !uuidLike(productID) {
		return out, ErrTrendRequest
	}
	rep, raws, err := m.productTrendData(ctx, merchantID, period, productID)
	if err != nil {
		return out, err
	}
	raw := raws[productID]
	if raw == nil {
		return out, ErrTrendRequest
	}
	full := finishTrendReport(rep, raws)
	for _, p := range full.Products {
		if p.ProductID == productID {
			out.Product = p
		}
	}
	from, _ := time.ParseInLocation("2006-01-02", rep.From, wib)
	to, _ := time.ParseInLocation("2006-01-02", rep.To, wib)
	margin := unitMargin(raw, from, to)
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		k := d.Format("2006-01-02")
		pt := TrendPoint{Date: k}
		if x := raw.days[k]; x != nil {
			pt.Units, pt.Revenue, pt.AdSpend = x.units, math.Round(x.revenue), math.Round(settlement.AdsCost(x.spend))
			if margin != nil {
				v := math.Round(x.revenue - x.cost - x.fees - settlement.AdsCost(x.spend))
				pt.Profit = &v
			}
		} else if margin != nil {
			z := 0.0
			pt.Profit = &z
		}
		out.Daily = append(out.Daily, pt)
	}
	daily := out.Product.Forecast.Units30 / 30
	price := 0.0
	if out.Product.Units > 0 {
		price = out.Product.Revenue / float64(out.Product.Units)
	}
	for i := 1; i <= 30; i++ {
		pt := TrendPoint{Date: to.AddDate(0, 0, i).Format("2006-01-02"), Units: math.Round(daily*10) / 10, Revenue: math.Round(daily * price), Forecast: true}
		if out.Product.Profit != nil && out.Product.Revenue > 0 {
			v := math.Round(pt.Revenue * *out.Product.Profit / out.Product.Revenue)
			pt.Profit = &v
		}
		out.Daily = append(out.Daily, pt)
	}
	out.ByStore, err = m.productTrendSplit(ctx, merchantID, productID, from, to)
	return out, err
}

func uuidLike(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F'):
		default:
			return false
		}
	}
	return true
}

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
	if err := m.pool.QueryRow(ctx, `SELECT MIN(order_date) FROM sentrix.orders WHERE merchant_id = $1 AND order_status NOT IN ('CANCELLED', 'UNPAID')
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
			raws[id] = &trendRaw{id: id, stores: map[string]bool{}, channels: map[string]bool{}, days: map[string]*trendDay{}}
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
			FROM sentrix.orders o
			JOIN sentrix.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
			JOIN sentrix.sales_channels sc ON sc.id = o.sales_channel_id
			LEFT JOIN sentrix.seller_stores ss ON ss.id = o.seller_store_id
			LEFT JOIN sentrix.marketplace_fee_details f ON f.order_id = o.id AND f.merchant_id = o.merchant_id
			LEFT JOIN LATERAL (SELECT v.id, v.product_id, v.cost_price FROM sentrix.product_variants v WHERE v.merchant_id = $1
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
		FROM insight.shopee_ads_campaign_daily a
		JOIN insight.shopee_ads_campaigns c ON c.merchant_id = a.merchant_id AND c.channel_account_id = a.channel_account_id AND c.campaign_id = a.campaign_id
		JOIN LATERAL (SELECT master_product_id FROM sentrix.channel_products WHERE merchant_id = a.merchant_id AND channel_account_id = a.channel_account_id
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
		       COALESCE(NULLIF(p.image_url, ''), (SELECT image_url FROM sentrix.channel_products WHERE merchant_id = $1 AND master_product_id = p.id
		                                          AND NULLIF(image_url, '') IS NOT NULL LIMIT 1), ''),
		       COALESCE((SELECT SUM(GREATEST(b.on_hand - b.reserved, 0)) FROM sentrix.inventory_balances b
		                 JOIN sentrix.product_variants v ON v.id = b.variant_id WHERE v.product_id = p.id AND b.merchant_id = $1 AND b.seller_store_id IS NULL), 0)::int,
		       COALESCE((SELECT AVG(NULLIF(v.cost_price, 0)) FROM sentrix.product_variants v WHERE v.product_id = p.id), 0)::float8,
		       (SELECT MIN(o.order_date) FROM sentrix.order_items oi JOIN sentrix.orders o ON o.id = oi.order_id
		         WHERE oi.merchant_id = $1 AND oi.product_id = p.id AND o.order_status NOT IN ('CANCELLED', 'UNPAID'))
		FROM sentrix.products p
		WHERE p.merchant_id = $1 AND ($2 = '' OR p.id::text = $2)`, merchantID, only)
	if err != nil {
		return rep, nil, fmt.Errorf("trend products: %w", err)
	}
	for rows.Next() {
		var id, name, sku, category, image string
		var stock int
		var cost float64
		var firstSale *time.Time
		if err := rows.Scan(&id, &name, &sku, &category, &image, &stock, &cost, &firstSale); err != nil {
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

// keptUnits is settlement.KeptUnitsSQL: units still a cost after returns came back.
const keptUnits = settlement.KeptUnitsSQL

func (m *Module) productTrendSplit(ctx context.Context, merchantID, productID string, from, to time.Time) ([]TrendSplit, error) {
	filterStores, stores := heatmapStores(ctx)
	rows, err := m.pool.Query(ctx, `
		SELECT COALESCE(ss.store_name, 'Tanpa toko'), sc.code, SUM(oi.quantity)::int, SUM(oi.quantity * COALESCE(oi.deal_price, 0))::float8
		FROM sentrix.orders o JOIN sentrix.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
		JOIN sentrix.sales_channels sc ON sc.id = o.sales_channel_id
		LEFT JOIN sentrix.seller_stores ss ON ss.id = o.seller_store_id
		LEFT JOIN sentrix.product_variants v ON v.id = oi.variant_id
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

// ---------------------------------------------------------------------------
// Analysis
// ---------------------------------------------------------------------------

type windowSum struct {
	trend                                           float64 // units with one-off spikes capped
	units, orders, revenue, cost, fees, costedUnits float64
	spend, clicks, impressions, adOrders            float64
	days                                            int // days with data available
}

func sumWindow(r *trendRaw, from, to time.Time) windowSum {
	var s windowSum
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		x := r.days[d.Format("2006-01-02")]
		if x == nil {
			continue
		}
		s.units += x.units
		s.trend += r.trendUnits(x.units)
		s.orders += x.orders
		s.revenue += x.revenue
		s.cost += x.cost
		s.fees += x.fees
		s.costedUnits += x.costedUnits
		s.spend += x.spend
		s.clicks += x.clicks
		s.impressions += x.impressions
		s.adOrders += x.adOrd
	}
	return s
}

// unitMargin is the margin after cost, fees and ads (with PPN) when the cost is known for most units.
func unitMargin(r *trendRaw, from, to time.Time) *float64 {
	s := sumWindow(r, from, to)
	if s.revenue <= 0 || s.costedUnits < 0.8*s.units {
		return nil
	}
	v := (s.revenue - s.cost - s.fees - settlement.AdsCost(s.spend)) / s.revenue * 100
	return &v
}

func ptr(v float64) *float64 { return &v }

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// slope fits units per day over the days and returns the change per week relative to the mean.
func weeklyMomentum(r *trendRaw, from, to time.Time) (float64, bool) {
	var xs, ys []float64
	i := 0.0
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		u := 0.0
		if x := r.days[d.Format("2006-01-02")]; x != nil {
			u = r.trendUnits(x.units)
		}
		xs, ys = append(xs, i), append(ys, u)
		i++
	}
	n := float64(len(xs))
	if n < 7 {
		return 0, false
	}
	var sx, sy, sxy, sxx float64
	for k := range xs {
		sx += xs[k]
		sy += ys[k]
		sxy += xs[k] * ys[k]
		sxx += xs[k] * xs[k]
	}
	mean := sy / n
	den := n*sxx - sx*sx
	if mean <= 0 || den == 0 {
		return 0, false
	}
	slope := (n*sxy - sx*sy) / den
	return slope * 7 / mean * 100, true
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func finishTrendReport(rep ProductTrendReport, raws map[string]*trendRaw) ProductTrendReport {
	from, _ := time.ParseInLocation("2006-01-02", rep.From, wib)
	to, _ := time.ParseInLocation("2006-01-02", rep.To, wib)
	prevFrom, _ := time.ParseInLocation("2006-01-02", rep.PrevFrom, wib)
	prevTo, _ := time.ParseInLocation("2006-01-02", rep.PrevTo, wib)
	hist, _ := time.ParseInLocation("2006-01-02", rep.HistoryStart, wib)
	rep.Overview = TrendOverview{ByClass: map[string]int{}, ByStage: map[string]int{}, ByAction: map[string]int{}}
	if len(raws) == 0 {
		return rep
	}
	// Days of the windows that hold data.
	effFrom := from
	if hist.After(from) {
		effFrom = hist
	}
	curDays := int(to.Sub(effFrom).Hours()/24) + 1
	prevDays := 0
	if !hist.After(prevTo) {
		pf := prevFrom
		if hist.After(pf) {
			pf = hist
		}
		prevDays = int(prevTo.Sub(pf).Hours()/24) + 1
	}

	// The shop's typical conversion and velocity, to read each product against.
	var convs, velos []float64
	for _, r := range raws {
		s := sumWindow(r, from, to)
		if s.clicks >= 30 {
			convs = append(convs, s.adOrders/s.clicks*100)
		}
		if s.units > 0 {
			velos = append(velos, s.units/float64(curDays))
		}
	}
	medianConv := median(convs)
	sort.Float64s(velos)

	var total float64
	for _, r := range raws {
		r.setSpikeCap(prevFrom, to)
		p := analyseProduct(rep, r, from, to, effFrom, prevFrom, prevTo, curDays, prevDays, medianConv, velos)
		rep.Products = append(rep.Products, p)
		if p.NeverSold {
			rep.Overview.NeverSold++
			rep.Overview.NeverSoldStock += p.Stock
			rep.Overview.DeadRisk++
			continue
		}
		rep.Overview.Analyzed++
		total += float64(p.Score)
		rep.Overview.ByClass[p.Class]++
		rep.Overview.ByStage[p.Stage]++
		rep.Overview.ByAction[p.Recommendation.Action]++
		if p.Class == ClassDead || p.Forecast.DeadStockUnits > 0 {
			rep.Overview.DeadRisk++
		}
	}
	if rep.Overview.Analyzed > 0 {
		rep.Overview.AverageScore = round1(total / float64(rep.Overview.Analyzed))
	}
	sort.Slice(rep.Products, func(i, j int) bool {
		if rep.Products[i].Score != rep.Products[j].Score {
			return rep.Products[i].Score > rep.Products[j].Score
		}
		return rep.Products[i].Units > rep.Products[j].Units
	})
	return rep
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	return s[len(s)/2]
}

func analyseProduct(rep ProductTrendReport, r *trendRaw, from, to, effFrom, prevFrom, prevTo time.Time, curDays, prevDays int, medianConv float64, velos []float64) TrendProduct {
	cur, prev := sumWindow(r, from, to), sumWindow(r, prevFrom, prevTo)
	p := TrendProduct{
		ProductID: r.id, Name: r.name, SKU: r.sku, Category: r.category, ImageURL: r.image,
		Units: int(cur.units), PrevUnits: int(prev.units), Orders: int(cur.orders), Revenue: math.Round(cur.revenue), Stock: r.stock,
		Stores: keys(r.stores), Channels: keys(r.channels),
	}
	if !r.first.IsZero() {
		p.FirstSale = r.first.Format("2006-01-02")
	}
	mt := &p.Metrics
	velocity := cur.trend / float64(curDays) // demand pace, without one-off bulk orders

	// Sales growth against the previous window, per day of data on each side.
	var growth *float64
	if rep.Comparable && prev.units > 0 {
		g := (velocity/(prev.trend/float64(prevDays)) - 1) * 100
		growth = &g
	} else if rep.Comparable && prev.units == 0 && cur.units >= 3 {
		g := 100.0 // new demand: capped, not infinite
		growth = &g
	}
	mt.SalesGrowth = TrendMetric{Value: growth, Source: "Pesanan", Label: trendWord(growth, 15, -15, "Naik", "Stabil", "Turun")}
	if growth == nil {
		mt.SalesGrowth.Note = "Periode sebelumnya belum punya cukup data."
	}
	mt.SalesVelocity = TrendMetric{Value: ptr(round1(velocity*100) / 100), Source: "Pesanan", Label: velocityLabel(velocity, velos)}
	spikeNote := ""
	if r.spikes > 0 {
		spikeNote = fmt.Sprintf("%d hari dengan pesanan besar (di atas %.0f unit) dibatasi agar tidak dianggap tren.", r.spikes, r.cap)
		mt.SalesVelocity.Note = spikeNote
	}

	momentumFrom := effFrom
	var momentum *float64
	if mo, ok := weeklyMomentum(r, momentumFrom, to); ok && cur.units >= 5 {
		momentum = ptr(round1(clamp(mo, -100, 200)))
	}
	mt.DemandMomentum = TrendMetric{Value: momentum, Source: "Pesanan harian", Label: trendWord(momentum, 5, -5, "Menguat", "Datar", "Melemah"), Note: spikeNote}
	if momentum == nil {
		mt.DemandMomentum.Note = "Butuh minimal 7 hari dan 5 unit terjual."
	}

	margin := unitMargin(r, from, to)
	if margin != nil {
		profit := math.Round(cur.revenue * *margin / 100)
		p.Profit = &profit
		margin = ptr(round1(*margin))
	}
	mt.ProfitMargin = TrendMetric{Value: margin, Source: "HPP, biaya marketplace, iklan + PPN", Label: marginLabel(margin)}
	if margin == nil {
		if cur.units == 0 {
			mt.ProfitMargin.Note = "Tidak ada penjualan di periode ini."
		} else {
			mt.ProfitMargin.Note = "HPP belum lengkap untuk sebagian besar unit."
		}
	}

	var conv *float64
	if cur.clicks >= 30 {
		conv = ptr(round1(cur.adOrders/cur.clicks*1000) / 10)
	}
	mt.ConversionRate = TrendMetric{Value: conv, Source: "Shopee Ads (pesanan iklan ÷ klik)"}
	switch {
	case conv == nil:
		mt.ConversionRate.Note = "Butuh minimal 30 klik iklan."
	case medianConv > 0 && *conv >= medianConv*1.2:
		mt.ConversionRate.Label = "Di atas rata-rata toko"
	case medianConv > 0 && *conv <= medianConv*0.7:
		mt.ConversionRate.Label = "Di bawah rata-rata toko"
	default:
		mt.ConversionRate.Label = "Sekitar rata-rata toko"
	}

	// Competition: what a click costs now against before. Bidding wars raise it.
	var cpcChange *float64
	if cur.clicks >= 30 && prev.clicks >= 30 {
		cpcChange = ptr(round1((cur.spend/cur.clicks)/(prev.spend/prev.clicks)*100 - 100))
	}
	mt.Competition = TrendMetric{Value: cpcChange, Source: "Biaya per klik Shopee Ads"}
	switch {
	case cpcChange == nil:
		mt.Competition.Note = "Butuh data iklan di periode ini dan sebelumnya."
	case *cpcChange >= 20:
		mt.Competition.Label = "Tinggi"
	case *cpcChange <= -10:
		mt.Competition.Label = "Rendah"
	default:
		mt.Competition.Label = "Sedang"
	}

	var priceTrend *float64
	if cur.units > 0 && prev.units > 0 {
		priceTrend = ptr(round1((cur.revenue/cur.units)/(prev.revenue/prev.units)*100 - 100))
	}
	mt.PriceTrend = TrendMetric{Value: priceTrend, Source: "Harga jual toko sendiri", Label: trendWord(priceTrend, 3, -3, "Naik", "Stabil", "Turun"),
		Note: "Harga pesaing belum tersedia."}

	// Inventory health: days the free stock lasts at the current pace.
	var cover *float64
	invLabel := ""
	switch {
	case r.stock <= 0 && cur.units > 0:
		cover, invLabel = ptr(0), "Habis"
	case r.stock <= 0:
		invLabel = "Tidak ada stok"
	case velocity <= 0:
		invLabel = "Tidak bergerak"
	default:
		cover = ptr(round1(float64(r.stock) / velocity))
		switch {
		case *cover < trendSafetyDays:
			invLabel = "Kritis"
		case *cover < trendLeadDays+trendSafetyDays:
			invLabel = "Menipis"
		case *cover > trendOverstock:
			invLabel = "Berlebih"
		default:
			invLabel = "Sehat"
		}
	}
	mt.InventoryHealth = TrendMetric{Value: cover, Label: invLabel, Source: "Stok gudang", Note: "Nilai = hari stok bertahan."}

	mt.Seasonality = TrendMetric{Source: "Penjualan bulanan", Note: fmt.Sprintf("Butuh %d hari riwayat; tersedia %d hari.", seasonalMinDays, rep.HistoryDays)}
	seasonal := false
	if rep.HistoryDays >= seasonalMinDays {
		if idx, ok := seasonalityIndex(r, to); ok {
			mt.Seasonality = TrendMetric{Value: ptr(round1(idx)), Source: "Penjualan bulanan 12 bulan"}
			switch {
			case idx >= 1.5:
				mt.Seasonality.Label, seasonal = "Musim ramai", true
			case idx <= 0.6:
				mt.Seasonality.Label, seasonal = "Musim sepi", true
			default:
				mt.Seasonality.Label = "Normal"
			}
		}
	}

	// Score: demand first, then profit and stock risk. Revenue is not a part of it.
	type part struct{ w, v float64 }
	var parts []part
	if growth != nil {
		parts = append(parts, part{20, 50 + 50*math.Tanh(*growth/50)})
	}
	if momentum != nil {
		parts = append(parts, part{15, 50 + 50*math.Tanh(*momentum/25)})
	}
	if margin != nil {
		parts = append(parts, part{25, clamp((*margin+10)/50*100, 0, 100)})
	}
	parts = append(parts, part{10, velocityPercentile(velocity, velos)})
	if conv != nil && medianConv > 0 {
		parts = append(parts, part{10, 50 + 50*math.Tanh(*conv/medianConv-1)})
	}
	if cpcChange != nil {
		parts = append(parts, part{5, 50 - 50*math.Tanh(*cpcChange/50)})
	}
	parts = append(parts, part{15, inventoryScore(r.stock, cur.units, cover)})
	var sw, sv float64
	for _, x := range parts {
		sw += x.w
		sv += x.w * x.v
	}
	// Few orders say little: pull the score towards the middle until there are ten.
	p.Score = int(math.Round(50 + (sv/sw-50)*math.Min(1, cur.orders/10)))

	// Classification.
	g := 0.0
	if growth != nil {
		g = *growth
	} else if momentum != nil {
		g = *momentum * float64(curDays) / 7 / 2 // the change across half the window
	}
	mom := 0.0
	if momentum != nil {
		mom = *momentum
	}
	introduced := !r.first.IsZero() && to.Sub(r.first) < 21*24*time.Hour
	// A product is dead after a month without a sale, whatever the period shown.
	deadDays := rep.Period
	if deadDays < 30 {
		deadDays = 30
	}
	recentUnits := sumWindow(r, to.AddDate(0, 0, 1-deadDays), to).units
	p.NeverSold = r.first.IsZero() && recentUnits == 0 && cur.units == 0 && prev.units == 0
	switch {
	case recentUnits == 0 || (velocity < 0.05 && g <= 0 && rep.Period >= 30):
		p.Class = ClassDead
	case cur.units == 0 && prev.units >= 3:
		p.Class = ClassDeclining // it sold before, not in these days
	case cur.units == 0:
		p.Class = ClassStable // sells now and then: too little to read a trend
	case seasonal:
		p.Class = ClassSeasonal
	case g >= 50 && mom >= 0 && (margin == nil || *margin > 0) && cur.units >= 10:
		p.Class = ClassHot
	case (g >= 15 || mom >= 10) && cur.units >= 5:
		p.Class = ClassGrowing
	case g <= -20 && mom <= 0:
		p.Class = ClassDeclining
	case math.Abs(g) < 15 && ((cpcChange != nil && *cpcChange >= 20) || (priceTrend != nil && *priceTrend <= -5) || (margin != nil && *margin < 5)):
		p.Class = ClassSaturated
	case g <= -20:
		p.Class = ClassDeclining
	default:
		p.Class = ClassStable
	}
	if p.Class == ClassDead {
		p.Score = int(math.Min(float64(p.Score), 20))
	}
	switch {
	case introduced && p.Class != ClassDead:
		p.Stage = StageIntroduction
	case p.Class == ClassHot || p.Class == ClassGrowing:
		p.Stage = StageGrowth
	case p.Class == ClassSaturated:
		p.Stage = StageSaturation
	case p.Class == ClassDeclining || p.Class == ClassDead:
		p.Stage = StageDecline
	default:
		p.Stage = StageMaturity
	}

	p.Forecast = forecast(r, velocity, momentum, cur, margin, to)
	p.Confidence, p.ConfidenceNote = trendConfidence(cur, curDays, rep.Period, margin != nil, cur.clicks >= 30, growth != nil)
	p.Recommendation = recommend(p, margin, conv, medianConv, cover, cpcChange, priceTrend, cur)
	return p
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func trendWord(v *float64, up, down float64, a, b, c string) string {
	switch {
	case v == nil:
		return ""
	case *v >= up:
		return a
	case *v <= down:
		return c
	default:
		return b
	}
}

func marginLabel(m *float64) string {
	switch {
	case m == nil:
		return ""
	case *m < 0:
		return "Rugi"
	case *m < 10:
		return "Tipis"
	case *m < 25:
		return "Sehat"
	default:
		return "Tinggi"
	}
}

func velocityPercentile(v float64, sorted []float64) float64 {
	if len(sorted) == 0 || v <= 0 {
		return 0
	}
	i := sort.SearchFloat64s(sorted, v)
	return float64(i+1) / float64(len(sorted)) * 100
}

func velocityLabel(v float64, sorted []float64) string {
	switch pct := velocityPercentile(v, sorted); {
	case v <= 0:
		return "Tidak terjual"
	case pct >= 80:
		return "Cepat"
	case pct >= 40:
		return "Sedang"
	default:
		return "Lambat"
	}
}

func inventoryScore(stock int, units float64, cover *float64) float64 {
	switch {
	case stock > 0 && units == 0:
		return 0 // money in goods nobody buys
	case stock <= 0 && units > 0:
		return 35 // sales lost while empty
	case cover == nil:
		return 40
	case *cover < trendSafetyDays:
		return 55
	case *cover <= 60:
		return 100
	case *cover <= trendOverstock:
		return 75
	case *cover <= 180:
		return 40
	default:
		return 20
	}
}

func seasonalityIndex(r *trendRaw, to time.Time) (float64, bool) {
	var total, thisMonth float64
	months := map[string]float64{}
	for d, x := range r.days {
		if len(d) >= 7 {
			months[d[:7]] += x.units
			total += x.units
		}
	}
	if len(months) < 12 || total == 0 {
		return 0, false
	}
	thisMonth = months[to.Format("2006-01")]
	return thisMonth / (total / float64(len(months))), true
}

// forecast projects daily demand: recent days weigh more, the momentum bends it, capped.
func forecast(r *trendRaw, velocity float64, momentum *float64, cur windowSum, margin *float64, to time.Time) TrendForecast {
	recent := 0.0
	for i := 0; i < 14; i++ {
		if x := r.days[to.AddDate(0, 0, -i).Format("2006-01-02")]; x != nil {
			recent += r.trendUnits(x.units)
		}
	}
	base := 0.6*recent/14 + 0.4*velocity
	m := 0.0
	if momentum != nil {
		m = *momentum / 100
	}
	horizon := func(days int) float64 {
		f := clamp(1+m*float64(days)/7/2, 0.3, 2)
		return math.Round(base*float64(days)*f*10) / 10
	}
	f := TrendForecast{Units7: horizon(7), Units30: horizon(30), Units90: horizon(90),
		Method: "Rata-rata harian (14 hari terakhir 60%, periode 40%), disesuaikan dengan arah permintaan, dibatasi 0,3–2 kali."}
	price := 0.0
	if cur.units > 0 {
		price = cur.revenue / cur.units
	}
	if r.spikes > 0 {
		f.Method += " Pesanan besar sekali waktu tidak ikut diproyeksikan."
	}
	f.Revenue30 = math.Round(f.Units30 * price)
	if margin != nil {
		f.Profit30 = ptr(math.Round(f.Revenue30 * *margin / 100))
	}
	need := horizon(trendLeadDays+30) + base*trendSafetyDays
	f.RecommendStock = int(math.Max(0, math.Ceil(need-float64(r.stock))))
	if dead := float64(r.stock) - f.Units90; r.stock > 0 && dead > 0 {
		f.DeadStockUnits = int(math.Floor(dead))
		if r.unitCost > 0 {
			f.DeadStockValue = ptr(math.Round(float64(f.DeadStockUnits) * r.unitCost))
		}
	}
	return f
}

func trendConfidence(cur windowSum, days, period int, costKnown, adsKnown, comparable bool) (int, string) {
	c := math.Min(cur.orders/30, 1)*40 + math.Min(float64(days)/float64(period), 1)*25
	var missing []string
	if costKnown {
		c += 15
	} else {
		missing = append(missing, "HPP belum lengkap")
	}
	if comparable {
		c += 10
	} else {
		missing = append(missing, "periode pembanding kurang")
	}
	if adsKnown {
		c += 10
	} else {
		missing = append(missing, "tanpa data iklan")
	}
	note := fmt.Sprintf("%d pesanan dalam %d hari data", int(cur.orders), days)
	if cur.orders < 10 {
		missing = append(missing, "pesanan sedikit")
	}
	if cur.trend < cur.units*0.7 {
		c = math.Max(0, c-10)
		missing = append(missing, "sebagian besar unit dari pesanan besar sekali waktu")
	}
	if len(missing) > 0 {
		note += "; " + joinComma(missing)
	}
	return int(math.Round(c)), note
}

func joinComma(xs []string) string {
	out := ""
	for i, x := range xs {
		if i > 0 {
			out += ", "
		}
		out += x
	}
	return out
}

func pct(v *float64) string {
	if v == nil {
		return "—"
	}
	return fmt.Sprintf("%+.1f%%", *v)
}

func recommend(p TrendProduct, margin, conv *float64, medianConv float64, cover, cpcChange, priceTrend *float64, cur windowSum) TrendRecommendation {
	mt := p.Metrics
	ind := []TrendIndicator{
		{Name: "Pertumbuhan penjualan", Value: pct(mt.SalesGrowth.Value), Positive: mt.SalesGrowth.Value != nil && *mt.SalesGrowth.Value > 0},
		{Name: "Arah permintaan / minggu", Value: pct(mt.DemandMomentum.Value), Positive: mt.DemandMomentum.Value != nil && *mt.DemandMomentum.Value > 0},
	}
	if margin != nil {
		ind = append(ind, TrendIndicator{Name: "Margin bersih", Value: fmt.Sprintf("%.1f%%", *margin), Positive: *margin >= 10})
	} else {
		ind = append(ind, TrendIndicator{Name: "Margin bersih", Value: "HPP belum lengkap"})
	}
	if cover != nil {
		ind = append(ind, TrendIndicator{Name: "Stok bertahan", Value: fmt.Sprintf("%.0f hari", *cover), Positive: *cover >= trendLeadDays && *cover <= trendOverstock})
	} else {
		ind = append(ind, TrendIndicator{Name: "Stok", Value: mt.InventoryHealth.Label})
	}
	if conv != nil {
		ind = append(ind, TrendIndicator{Name: "Konversi iklan", Value: fmt.Sprintf("%.1f%%", *conv), Positive: medianConv > 0 && *conv >= medianConv})
	}
	if cpcChange != nil {
		ind = append(ind, TrendIndicator{Name: "Biaya per klik", Value: pct(cpcChange), Positive: *cpcChange < 0})
	}
	roas := 0.0
	if cur.spend > 0 {
		roas = cur.revenue / cur.spend
	}
	breakEven := 0.0
	if margin != nil && cur.revenue > 0 {
		// margin before ads, for the ROAS at which ads stop paying
		before := *margin/100 + settlement.AdsCost(cur.spend)/cur.revenue
		if before > 0 {
			breakEven = settlement.AdsCost(1) / before
		}
	}
	growing := p.Class == ClassHot || p.Class == ClassGrowing
	rec := TrendRecommendation{Indicators: ind, Confidence: p.Confidence}
	enough := cur.orders >= 5 // before spending on stock or ads
	switch {
	case p.Class == ClassDead && p.Stock > 0:
		rec.Action, rec.Reason = ActStop, fmt.Sprintf("Tidak terjual di periode ini sementara %d unit masih di gudang. Habiskan stok dengan promo, lalu jangan beli lagi.", p.Stock)
	case p.Class == ClassDead:
		rec.Action, rec.Reason = ActStop, "Tidak ada penjualan dan tidak ada stok. Pertimbangkan menonaktifkan listing ini."
	case p.Class == ClassDeclining && margin != nil && *margin < 0:
		rec.Action, rec.Reason = ActStop, fmt.Sprintf("Penjualan turun dan setiap penjualan rugi (margin %.1f%%). Hentikan pembelian dan iklan.", *margin)
	case p.Class == ClassDeclining || (cover != nil && *cover > trendOverstock && !growing):
		rec.Action = ActReduce
		if cover != nil && *cover > trendOverstock {
			rec.Reason = fmt.Sprintf("Stok cukup untuk %.0f hari pada kecepatan sekarang. Kurangi pembelian berikutnya.", *cover)
		} else {
			rec.Reason = "Permintaan menurun dibanding periode sebelumnya. Kurangi pembelian supaya stok tidak menumpuk."
		}
	case enough && growing && margin != nil && *margin >= 10 && (p.Stock <= 0 || (cover != nil && *cover < trendLeadDays+trendSafetyDays)):
		rec.Action = ActBuyMore
		rec.Reason = fmt.Sprintf("Permintaan naik dengan margin %.1f%%, tetapi stok hanya cukup %s. Tambah sekitar %d unit.", *margin, coverText(cover), p.Forecast.RecommendStock)
	case enough && (growing || p.Class == ClassStable) && margin != nil && *margin >= 15 && cover != nil && *cover >= trendLeadDays && (cur.spend == 0 || roas > breakEven*1.2):
		rec.Action = ActScaleAds
		if cur.spend > 0 {
			rec.Reason = fmt.Sprintf("Margin %.1f%% dan ROAS %.1fx di atas batas impas %.1fx, stok cukup. Iklan bisa ditambah bertahap.", *margin, roas, breakEven)
		} else {
			rec.Reason = fmt.Sprintf("Margin %.1f%% dan stok cukup, tetapi belum diiklankan. Coba iklan dengan anggaran kecil.", *margin)
		}
	case margin == nil && cur.units > 0:
		rec.Action, rec.Reason = ActOptimize, "Lengkapi HPP produk ini dulu: tanpa HPP, untung-ruginya tidak bisa dinilai."
	case (margin != nil && *margin < 5) || p.Class == ClassSaturated || (conv != nil && medianConv > 0 && *conv < medianConv*0.7):
		rec.Action = ActOptimize
		switch {
		case margin != nil && *margin < 5:
			rec.Reason = fmt.Sprintf("Margin hanya %.1f%%. Tinjau harga, biaya iklan, atau HPP.", *margin)
		case conv != nil && medianConv > 0 && *conv < medianConv*0.7:
			rec.Reason = fmt.Sprintf("Konversi iklan %.1f%%, di bawah rata-rata toko %.1f%%. Perbaiki foto, judul, atau harga listing.", *conv, medianConv)
		default:
			rec.Reason = "Pasar mulai jenuh: biaya per klik naik atau harga turun sementara penjualan datar. Bedakan produk atau perbaiki listing."
		}
	case !enough && cur.units > 0:
		rec.Action, rec.Reason = ActMaintain, fmt.Sprintf("Baru %d pesanan di periode ini: terlalu sedikit untuk menambah stok atau iklan. Pantau dulu.", int(cur.orders))
	default:
		rec.Action, rec.Reason = ActMaintain, "Penjualan, margin, dan stok dalam kondisi wajar. Pertahankan."
	}
	switch {
	case p.Confidence < 40 || (margin != nil && *margin < 0) || p.Class == ClassDead:
		rec.Risk = "HIGH"
	case p.Confidence < 70 || p.Class == ClassDeclining || p.Class == ClassSaturated || (cover != nil && (*cover < trendSafetyDays || *cover > trendOverstock)):
		rec.Risk = "MEDIUM"
	default:
		rec.Risk = "LOW"
	}
	switch rec.Action {
	case ActBuyMore:
		rec.RiskNote = "Jika permintaan berbalik turun, stok tambahan bisa menumpuk. Beli bertahap."
	case ActScaleAds:
		rec.RiskNote = "Biaya per klik bisa naik saat anggaran ditambah. Pantau ROAS setiap minggu."
	case ActReduce:
		rec.RiskNote = "Terlalu sedikit stok bisa membuat penjualan hilang bila permintaan pulih."
	case ActStop:
		rec.RiskNote = "Pastikan bukan karena stok kosong, listing nonaktif, atau musim sepi."
	case ActOptimize:
		rec.RiskNote = "Perubahan harga atau listing butuh 1–2 minggu sebelum hasilnya terlihat."
	default:
		rec.RiskNote = "Tetap pantau stok dan biaya iklan."
	}
	if p.Confidence < 40 {
		rec.RiskNote = "Data masih sedikit, perlakukan sebagai indikasi awal. " + rec.RiskNote
	}
	return rec
}

func coverText(cover *float64) string {
	if cover == nil || *cover <= 0 {
		return "habis"
	}
	return fmt.Sprintf("%.0f hari", *cover)
}
