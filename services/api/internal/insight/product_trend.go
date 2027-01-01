package insight

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"PROVIO/api/internal/domain/settlement"
	"PROVIO/api/internal/insight/repository"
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
	// Availability and catalog states, decided before demand (a product without stock
	// cannot sell, whatever its market).
	ClassOutOfStock       = "OUT_OF_STOCK"
	ClassLowStock         = "LOW_STOCK"
	ClassDormant          = "DORMANT"
	ClassDiscontinued     = "DISCONTINUED"
	ClassSeasonalInactive = "SEASONAL_INACTIVE"
	ClassInsufficient     = "INSUFFICIENT_DATA"

	AvailIn      = "IN_STOCK"
	AvailLow     = "LOW_STOCK"
	AvailOut     = "OUT_OF_STOCK"
	AvailUnknown = "UNKNOWN"
	AvailPartial = "PARTIAL_STOCK" // some variants buyers want are out

	RecRestock     = "RESTOCK"
	RecPrice       = "PRICE_OPTIMIZATION"
	RecAds         = "ADS_OPTIMIZATION"
	RecListing     = "LISTING_OPTIMIZATION"
	RecSeasonal    = "SEASONAL_REACTIVATION"
	RecClearance   = "CLEARANCE"
	RecDiscontinue = "DISCONTINUE"

	minObservedDays = 14  // days a product must be seen available before its demand is judged
	deadMinDays     = 90  // available days of (almost) no sales before a product can be dead
	deadMinHistory  = 180 // days of history: shorter, a quiet product may just be out of season

	// Units a product must be expected to sell (at last period's rate) before a drop can be called declining.
	declineMinExpected = 8
	// Units sold over the history before variant shares say which variants usually sell.
	variantMinUnits = 5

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

// TrendAvailability: whether the product could be bought, from the warehouse ledger.
type TrendAvailability struct {
	Status         string   `json:"status"`        // IN_STOCK | LOW_STOCK | OUT_OF_STOCK | UNKNOWN
	RatePct        *float64 `json:"rate_pct"`      // in-stock days ÷ days with known stock
	InStockDays    int      `json:"in_stock_days"` // in the period
	OutOfStockDays int      `json:"out_of_stock_days"`
	UnknownDays    int      `json:"unknown_days"` // before the stock history starts
	KnownSince     string   `json:"known_since"`
	CurrentStock   int      `json:"current_stock"`
	SafetyStock    int      `json:"safety_stock"`
	CoverDays      *float64 `json:"cover_days"`
	DemandInStock  *float64 `json:"demand_in_stock"` // units per day on days it could be bought
	LostUnits      float64  `json:"lost_units"`      // estimated, over the out-of-stock days of the period
	LostRevenue    float64  `json:"lost_revenue"`
	Replenish      int      `json:"replenish"` // units to order now
	Note           string   `json:"note"`

	// Variants: a product in stock can still lose sales on the variants that ran out.
	VariantsTotal  int            `json:"variants_total"`   // variants that sell or hold stock
	VariantsOut    int            `json:"variants_out"`     // of them, out of stock now
	OutSharePct    *float64       `json:"out_share_pct"`    // their share of the product's demand
	VariantRatePct *float64       `json:"variant_rate_pct"` // demand-weighted availability over the period
	Variants       []TrendVariant `json:"variants"`
}

// TrendVariant is the availability of one variant. Its demand is the product's demand
// on available days times the variant's share of the product's sales.
type TrendVariant struct {
	VariantID      string   `json:"variant_id"`
	SKU            string   `json:"sku"`
	Name           string   `json:"name"`
	SharePct       float64  `json:"share_pct"`
	Stock          int      `json:"stock"`
	Status         string   `json:"status"`
	InStockDays    int      `json:"in_stock_days"`
	OutOfStockDays int      `json:"out_of_stock_days"`
	Units          int      `json:"units"` // in the period
	DemandPerDay   float64  `json:"demand_per_day"`
	CoverDays      *float64 `json:"cover_days"`
	LostUnits      float64  `json:"lost_units"`
	LostRevenue    float64  `json:"lost_revenue"`
	Replenish      int      `json:"replenish"`
}

// TrendRecovery is what to do about a product that sells less than it could.
type TrendRecovery struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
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
	ClassReason    string              `json:"class_reason"`
	Evidence       []TrendIndicator    `json:"evidence"`
	DemandStatus   string              `json:"demand_status"` // demand alone, on the days the product could be bought
	Availability   TrendAvailability   `json:"availability"`
	Recovery       *TrendRecovery      `json:"recovery"`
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
	ByAvailability map[string]int `json:"by_availability"`
	ByRecovery     map[string]int `json:"by_recovery"`
	LostRevenue    float64        `json:"lost_revenue"` // estimated, while out of stock in the period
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
	StockSince   string         `json:"stock_since"` // first day of the warehouse ledger
	Comparable   bool           `json:"comparable"`  // the previous window has data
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
	Stock    *float64 `json:"stock"` // free stock at the end of the day, when known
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
	free                           map[string]float64 // free stock at the end of each day, from the ledger
	stockFrom                      time.Time          // first day free is known
	outSince                       time.Time          // before the ledger: known out of stock from this day (see inferOutBeforeLedger)
	status                         string
	listings, safety               int
	hasBalance                     bool
	variants                       map[string]*trendVariant
	stores, channels               map[string]bool
	days                           map[string]*trendDay // by YYYY-MM-DD
}

// state tells whether the product could be bought on day d (k is its key): a sale proves
// it, the ledger tells the rest, and before the ledger starts it is unknown.
func (r *trendRaw) state(d time.Time, k string, units float64) string {
	if units > 0 {
		return AvailIn
	}
	if r.stockFrom.IsZero() || d.Before(r.stockFrom) {
		if !r.outSince.IsZero() && !d.Before(r.outSince) {
			return AvailOut
		}
		return AvailUnknown
	}
	if r.free[k] > 0 {
		return AvailIn
	}
	return AvailOut
}

// shares returns the shares of day d's demand that could (in), could not (out) or may
// (unknown) be served: per variant, weighted by the variant's share of the product's sales.
func (r *trendRaw) shares(d time.Time, k string, units float64) (in, out, unknown float64) {
	ledger := !r.stockFrom.IsZero() && !d.Before(r.stockFrom)
	if len(r.variants) < 2 {
		switch r.state(d, k, units) {
		case AvailIn:
			return 1, 0, 0
		case AvailOut:
			return 0, 1, 0
		}
		return 0, 0, 1
	}
	for _, v := range r.variants {
		if v.share == 0 {
			continue
		}
		switch {
		case v.units[k] > 0:
			in += v.share
		case !ledger && !v.outSince.IsZero() && !d.Before(v.outSince):
			out += v.share
		case !ledger:
			unknown += v.share
		case v.free[k] > 0:
			in += v.share
		default:
			out += v.share
		}
	}
	return
}

// stockOK is the part of day d's demand whose stock was on the shelf and not running low,
// and the units those variants sold. A variant runs low when it opens the day with less
// than two days of its usual demand (at least one unit) or sells out during the day: a
// listing showing "1 left", or a size that is gone by noon, sells less although buyers
// still want it. rate is the product's usual daily demand. Days before the stock ledger
// count as fully served unless the item is known to be out (inferOutBeforeLedger).
func (r *trendRaw) stockOK(d time.Time, k string, rate float64) (share, units float64) {
	ledger := func(day time.Time) bool { return !r.stockFrom.IsZero() && !day.Before(r.stockFrom) }
	prev := d.AddDate(0, 0, -1)
	pk := prev.Format("2006-01-02")
	enough := func(opening, closing, sold, demand float64) bool {
		if opening < math.Max(1, 2*demand) {
			return false
		}
		return !(sold > 0 && closing <= 0)
	}
	if len(r.variants) < 2 {
		u := 0.0
		if x := r.days[k]; x != nil {
			u = x.units
		}
		if !ledger(d) {
			if r.state(d, k, u) == AvailOut {
				return 0, 0
			}
			return 1, r.trendUnits(u)
		}
		opening := r.free[k] + u // no opening balance before the ledger: rebuild it
		if ledger(prev) {
			opening = r.free[pk]
		}
		if !enough(opening, r.free[k], u, rate) {
			return 0, 0
		}
		return 1, r.trendUnits(u)
	}
	for _, v := range r.variants {
		if v.share == 0 {
			continue
		}
		vu := v.units[k]
		if !ledger(d) {
			if vu == 0 && !v.outSince.IsZero() && !d.Before(v.outSince) {
				continue
			}
			share += v.share
			units += vu
			continue
		}
		opening := v.free[k] + vu
		if ledger(prev) {
			opening = v.free[pk]
		}
		if enough(opening, v.free[k], vu, rate*v.share) {
			share += v.share
			units += vu
		}
	}
	return share, r.trendUnits(units)
}

// stockOKWindow sums stockOK over the days: units sold and days (weighted by the share
// of demand) on which stock was sufficient.
func stockOKWindow(r *trendRaw, from, to time.Time, rate float64) (units, days float64) {
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		s, u := r.stockOK(d, d.Format("2006-01-02"), rate)
		units += u
		days += s
	}
	return units, days
}

// stockOKMomentum is weeklyMomentum on the days with sufficient stock only.
func stockOKMomentum(r *trendRaw, from, to time.Time, rate float64) (float64, bool) {
	var xs, ys []float64
	i := 0.0
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		if s, u := r.stockOK(d, d.Format("2006-01-02"), rate); s >= 0.3 {
			xs, ys = append(xs, i), append(ys, u/s)
		}
		i++
	}
	return slopePerWeek(xs, ys)
}

// stockedDays are the in-stock days of a window weighted by the share of demand their
// stock could serve: a day on which only slow variants had stock is a small part of a
// day. Products without a sales history (no variant shares) count whole days.
func (s windowSum) stockedDays() float64 {
	if s.inW+s.outW+s.unknownW == 0 {
		return float64(s.inDays)
	}
	return s.inW
}

// availableDays are the days not known to be out of stock: demand is measured on them only.
func (s windowSum) availableDays() int { return s.inDays + s.unknownDays }

// servedDays are the days weighted by the share of demand that could be served.
func (s windowSum) servedDays() float64 { return s.inW + s.unknownW }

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
	// The whole shop, so the product is scored against the same peers as in the list.
	rep, raws, err := m.productTrendData(ctx, merchantID, period, "")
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
		if v, ok := raw.free[k]; ok {
			pt.Stock = ptr(v)
		}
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

// ---------------------------------------------------------------------------
// Analysis
// ---------------------------------------------------------------------------

type trendVariant struct {
	id, sku, name string
	active        bool
	stock         int
	share         float64            // of the product's units over the loaded history
	units         map[string]float64 // sold per day
	free          map[string]float64 // free stock at the end of each day
	outSince      time.Time          // before the ledger: known out of stock from this day
}

type windowSum struct {
	inW, outW, unknownW                             float64 // demand-weighted availability of the days
	inDays, outDays, unknownDays                    int     // availability of the days
	trend                                           float64 // units with one-off spikes capped
	units, orders, revenue, cost, fees, costedUnits float64
	spend, clicks, impressions, adOrders            float64
	days                                            int // days with data available
}

func sumWindow(r *trendRaw, from, to time.Time) windowSum {
	var s windowSum
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		k := d.Format("2006-01-02")
		x := r.days[k]
		units := 0.0
		if x != nil {
			units = x.units
		}
		switch r.state(d, k, units) {
		case AvailIn:
			s.inDays++
		case AvailOut:
			s.outDays++
		default:
			s.unknownDays++
		}
		in, out, unknown := r.shares(d, k, units)
		s.inW += in
		s.outW += out
		s.unknownW += unknown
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
		k := d.Format("2006-01-02")
		u := 0.0
		if x := r.days[k]; x != nil {
			u = r.trendUnits(x.units)
		}
		// An empty shelf says nothing about demand: scale each day to the share it could serve.
		if in, _, unknown := r.shares(d, k, u); in+unknown >= 0.3 {
			xs, ys = append(xs, i), append(ys, u/(in+unknown))
		}
		i++
	}
	return slopePerWeek(xs, ys)
}

// slopePerWeek fits ys over xs (day numbers) and returns the change per week relative to the mean.
func slopePerWeek(xs, ys []float64) (float64, bool) {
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
	rep.Overview = TrendOverview{ByClass: map[string]int{}, ByStage: map[string]int{}, ByAction: map[string]int{}, ByAvailability: map[string]int{}, ByRecovery: map[string]int{}}
	if len(raws) == 0 {
		return rep
	}
	for _, r := range raws {
		inferOutBeforeLedger(r, hist) // idempotent; also set when the data is loaded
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
		}
		rep.Overview.Analyzed++
		total += float64(p.Score)
		rep.Overview.ByClass[p.Class]++
		if p.Stage != "" {
			rep.Overview.ByStage[p.Stage]++
		}
		rep.Overview.ByAction[p.Recommendation.Action]++
		rep.Overview.ByAvailability[p.Availability.Status]++
		if p.Recovery != nil {
			rep.Overview.ByRecovery[p.Recovery.Action]++
		}
		rep.Overview.LostRevenue += p.Availability.LostRevenue
		// At risk: no demand while available. Dormant needs a look, it is not dead.
		if p.Class == ClassDead || p.Class == ClassDormant {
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

// inStockDemand is the daily demand on the latest (up to 30) days the product could be
// bought, looking back from to: what it sold before it ran out. nil with fewer than 7 such days.
func inStockDemand(r *trendRaw, to, start time.Time) (*float64, int) {
	units, days := 0.0, 0.0
	for d := to; !d.Before(start) && days < 30; d = d.AddDate(0, 0, -1) {
		k := d.Format("2006-01-02")
		u := 0.0
		if x := r.days[k]; x != nil {
			u = r.trendUnits(x.units)
		}
		in, _, unknown := r.shares(d, k, u)
		if in+unknown < 0.3 {
			continue
		}
		if r.stockFrom.IsZero() || d.Before(r.stockFrom) {
			// before the ledger, count only days the product is known to have sold around
			if !(r.first.IsZero() || !d.Before(r.first)) {
				continue
			}
		}
		units += u
		days += in + unknown
	}
	if days < 7 {
		return nil, int(days)
	}
	v := units / days
	return &v, int(days)
}

func analyseProduct(rep ProductTrendReport, r *trendRaw, from, to, effFrom, prevFrom, prevTo time.Time, curDays, prevDays int, medianConv float64, velos []float64) TrendProduct {
	hist, _ := time.ParseInLocation("2006-01-02", rep.HistoryStart, wib)
	cur := sumWindow(r, effFrom, to)
	prev := windowSum{}
	if prevDays > 0 {
		prev = sumWindow(r, maxTime(prevFrom, hist), prevTo)
	}
	p := TrendProduct{
		ProductID: r.id, Name: r.name, SKU: r.sku, Category: r.category, ImageURL: r.image,
		Units: int(cur.units), PrevUnits: int(prev.units), Orders: int(cur.orders), Revenue: math.Round(cur.revenue), Stock: r.stock,
		Stores: keys(r.stores), Channels: keys(r.channels), Evidence: []TrendIndicator{},
	}
	if !r.first.IsZero() {
		p.FirstSale = r.first.Format("2006-01-02")
	}
	p.NeverSold = r.first.IsZero() && cur.units == 0 && prev.units == 0
	mt := &p.Metrics

	// Demand is measured on the days the product could be bought.
	// Days count by the share of demand their stock could serve: a day the best-selling
	// variant was out is only part of a day.
	served := cur.servedDays()
	availDays := int(math.Round(served))
	velocity := 0.0
	if served > 0 {
		velocity = cur.trend / served
	}
	demandBefore, demandDays := inStockDemand(r, to, hist.AddDate(0, 0, -1))

	var growth *float64
	prevAvail := prev.servedDays()
	if rep.Comparable && prevAvail*2 >= float64(prevDays) && prevAvail > 0 && prev.units > 0 && served > 0 {
		g := (velocity/(prev.trend/prevAvail) - 1) * 100
		growth = &g
	} else if rep.Comparable && prevAvail*2 >= float64(prevDays) && prev.units == 0 && cur.units >= 3 {
		g := 100.0
		growth = &g
	}
	mt.SalesGrowth = TrendMetric{Value: growth, Source: "Pesanan, hanya hari stok tersedia", Label: trendWord(growth, 15, -15, "Naik", "Stabil", "Turun")}
	if growth == nil {
		mt.SalesGrowth.Note = "Periode pembanding belum punya cukup hari dengan stok tersedia."
	}
	mt.SalesVelocity = TrendMetric{Value: ptr(round1(velocity*100) / 100), Source: "Unit ÷ hari stok tersedia (per varian)", Label: velocityLabel(velocity, velos)}
	spikeNote := ""
	if r.spikes > 0 {
		spikeNote = fmt.Sprintf("%d hari dengan pesanan besar (di atas %.0f unit) dibatasi agar tidak dianggap tren.", r.spikes, r.cap)
		mt.SalesVelocity.Note = spikeNote
	}
	var momentum *float64
	if mo, ok := weeklyMomentum(r, effFrom, to); ok && cur.units >= 5 && cur.inDays >= 7 {
		momentum = ptr(round1(clamp(mo, -100, 200)))
	}
	mt.DemandMomentum = TrendMetric{Value: momentum, Source: "Pesanan harian, tanpa hari stok habis", Label: trendWord(momentum, 5, -5, "Menguat", "Datar", "Melemah"), Note: spikeNote}
	if momentum == nil {
		mt.DemandMomentum.Note = "Butuh minimal 7 hari stok terbukti tersedia dan 5 unit terjual."
	}

	margin := unitMargin(r, effFrom, to)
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
	mt.PriceTrend = TrendMetric{Value: priceTrend, Source: "Harga jual toko sendiri", Label: trendWord(priceTrend, 3, -3, "Naik", "Stabil", "Turun"), Note: "Harga pesaing belum tersedia."}

	// Availability (UAC-016/017).
	av := &p.Availability
	av.CurrentStock, av.SafetyStock, av.InStockDays, av.OutOfStockDays, av.UnknownDays = r.stock, r.safety, cur.inDays, cur.outDays, cur.unknownDays
	if !r.stockFrom.IsZero() {
		av.KnownSince = r.stockFrom.Format("2006-01-02")
	}
	if known := cur.inDays + cur.outDays; known > 0 && !r.stockFrom.IsZero() {
		av.RatePct = ptr(round1(float64(cur.inDays) / float64(known) * 100))
	}
	if known := cur.inW + cur.outW; known > 0 && len(r.variants) > 1 {
		av.VariantRatePct = ptr(round1(cur.inW / known * 100))
	}
	rate := velocity
	if demandBefore != nil && (velocity == 0 || r.stock <= 0) {
		rate = *demandBefore
	}
	if rate > 0 {
		av.DemandInStock = ptr(round1(rate*100) / 100)
	}
	var cover *float64
	if r.stock > 0 && rate > 0 {
		cover = ptr(round1(float64(r.stock) / rate))
	}
	av.CoverDays = cover
	switch {
	case !r.hasBalance:
		av.Status, av.Note = AvailUnknown, "Produk belum punya catatan stok di gudang."
	case r.stock <= 0:
		av.Status = AvailOut
	case (r.safety > 0 && r.stock <= r.safety) || (cover != nil && *cover < trendLeadDays+trendSafetyDays):
		av.Status = AvailLow
	default:
		av.Status = AvailIn
	}
	price := 0.0
	if cur.units > 0 {
		price = cur.revenue / cur.units
	} else if prev.units > 0 {
		price = prev.revenue / prev.units
	}
	if cur.outDays > 0 && demandBefore != nil {
		av.LostUnits = round1(float64(cur.outDays) * *demandBefore)
		av.LostRevenue = math.Round(av.LostUnits * price)
	}
	// Per variant: stock of one variant does not serve buyers of another.
	variantReplenish := 0
	if len(r.variants) > 1 {
		av.Variants = []TrendVariant{}
		var lost, outShare float64
		for _, v := range r.variants {
			if v.share == 0 && v.stock <= 0 {
				continue
			}
			tv := TrendVariant{VariantID: v.id, SKU: v.sku, Name: v.name, SharePct: round1(v.share * 100), Stock: v.stock, DemandPerDay: round1(rate*v.share*100) / 100}
			for d := effFrom; !d.After(to); d = d.AddDate(0, 0, 1) {
				k := d.Format("2006-01-02")
				tv.Units += int(v.units[k])
				switch {
				case v.units[k] > 0:
					tv.InStockDays++
				case (r.stockFrom.IsZero() || d.Before(r.stockFrom)) && !v.outSince.IsZero() && !d.Before(v.outSince):
					tv.OutOfStockDays++
				case r.stockFrom.IsZero() || d.Before(r.stockFrom):
				case v.free[k] > 0:
					tv.InStockDays++
				default:
					tv.OutOfStockDays++
				}
			}
			demand := rate * v.share
			if demand > 0 && v.stock > 0 {
				tv.CoverDays = ptr(round1(float64(v.stock) / demand))
			}
			switch {
			case v.stock <= 0:
				tv.Status = AvailOut
				if v.share > 0 {
					av.VariantsOut++
					outShare += v.share
				}
			case tv.CoverDays != nil && *tv.CoverDays < trendLeadDays+trendSafetyDays:
				tv.Status = AvailLow
			default:
				tv.Status = AvailIn
			}
			tv.LostUnits = round1(float64(tv.OutOfStockDays) * demand)
			tv.LostRevenue = math.Round(tv.LostUnits * price)
			lost += tv.LostUnits
			if demand > 0 {
				tv.Replenish = int(math.Max(0, math.Ceil(demand*float64(trendLeadDays+30+trendSafetyDays)-float64(v.stock))))
				variantReplenish += tv.Replenish
			}
			av.Variants = append(av.Variants, tv)
		}
		sort.Slice(av.Variants, func(i, j int) bool {
			if av.Variants[i].SharePct != av.Variants[j].SharePct {
				return av.Variants[i].SharePct > av.Variants[j].SharePct
			}
			return av.Variants[i].Stock > av.Variants[j].Stock
		})
		av.VariantsTotal = len(av.Variants)
		if len(av.Variants) > 40 {
			av.Variants = av.Variants[:40]
		}
		if av.VariantsTotal > 0 {
			av.OutSharePct = ptr(round1(outShare * 100))
		}
		if demandBefore != nil || rate > 0 {
			av.LostUnits = round1(lost)
			av.LostRevenue = math.Round(lost * price)
		}
		// In stock, but the variants that sell are not.
		if av.Status == AvailIn && outShare >= 0.3 {
			av.Status = AvailPartial
		}
	}
	if rate > 0 {
		need := rate*float64(trendLeadDays+30) + rate*trendSafetyDays
		av.Replenish = int(math.Max(0, math.Ceil(need-float64(r.stock))))
	}
	invLabel := map[string]string{AvailIn: "Tersedia", AvailLow: "Menipis", AvailOut: "Habis", AvailUnknown: "Tidak diketahui", AvailPartial: "Sebagian varian habis"}[av.Status]
	if av.Status == AvailIn && cover != nil && *cover > trendOverstock {
		invLabel = "Berlebih"
	}
	mt.InventoryHealth = TrendMetric{Value: cover, Label: invLabel, Source: "Stok gudang & ledger harian", Note: "Nilai = hari stok bertahan pada permintaan saat stok tersedia."}

	mt.Seasonality = TrendMetric{Source: "Penjualan bulanan", Note: fmt.Sprintf("Butuh %d hari riwayat; tersedia %d hari.", seasonalMinDays, rep.HistoryDays)}
	seasonIdx := 0.0
	seasonKnown := false
	if rep.HistoryDays >= seasonalMinDays {
		if idx, ok := seasonalityIndex(r, to); ok {
			seasonIdx, seasonKnown = idx, true
			mt.Seasonality = TrendMetric{Value: ptr(round1(idx)), Source: "Penjualan bulanan 12 bulan"}
			switch {
			case idx >= 1.5:
				mt.Seasonality.Label = "Musim ramai"
			case idx <= 0.6:
				mt.Seasonality.Label = "Musim sepi"
			default:
				mt.Seasonality.Label = "Normal"
			}
		}
	}

	// Demand status (UAC-018 to UAC-021), on available days only.
	g := 0.0
	if growth != nil {
		g = *growth
	} else if momentum != nil {
		g = *momentum * float64(availDays) / 7 / 2
	}
	mom := 0.0
	if momentum != nil {
		mom = *momentum
	}
	ev := func(name, value string, positive bool) {
		p.Evidence = append(p.Evidence, TrendIndicator{Name: name, Value: value, Positive: positive})
	}
	ev("Hari stok tersedia", fmt.Sprintf("%d dari %d hari", cur.inDays, curDays), cur.inDays*2 >= curDays)
	if cur.outDays > 0 {
		ev("Hari stok habis", fmt.Sprintf("%d hari", cur.outDays), false)
	}
	if cur.unknownDays > 0 {
		ev("Hari tanpa data stok", fmt.Sprintf("%d hari", cur.unknownDays), false)
	}
	ev("Unit terjual", fmt.Sprintf("%d unit", int(cur.units)), cur.units > 0)
	if cur.impressions > 0 || cur.clicks > 0 {
		ev("Tayangan / klik iklan", fmt.Sprintf("%s / %s", fmtCount(cur.impressions), fmtCount(cur.clicks)), cur.clicks > 0)
	}
	// Recent days with (almost) no sales although available.
	quiet := sumWindow(r, maxTime(to.AddDate(0, 0, 1-deadMinDays), hist), to)
	trafficDrop, convDrop := trafficChange(cur, prev)
	reasonTraffic := ""
	if trafficDrop != nil && *trafficDrop <= -25 {
		reasonTraffic = fmt.Sprintf(" Tayangan iklan per hari turun %.0f%%.", -*trafficDrop)
	}
	if convDrop != nil && *convDrop <= -25 {
		reasonTraffic += fmt.Sprintf(" Konversi iklan turun %.0f%%.", -*convDrop)
	}

	// A fall in sales only counts as falling demand when it shows on the days stock was
	// sufficient: not out, not running low, and for the variants that sell. Judged
	// against the product's usual demand (the higher of this period and the last).
	usual := velocity
	if prevAvail > 0 && prev.trend/prevAvail > usual {
		usual = prev.trend / prevAvail
	}
	okUnits, okDays := stockOKWindow(r, effFrom, to, usual)
	var okGrowth, okMom *float64
	expected := 0.0 // units the days with sufficient stock would have sold at last period's rate
	if rep.Comparable && okDays >= 7 {
		if pu, pd := stockOKWindow(r, maxTime(prevFrom, hist), prevTo, usual); pd >= 7 && pu > 0 {
			okGrowth = ptr(round1(((okUnits/okDays)/(pu/pd) - 1) * 100))
			expected = pu / pd * okDays
		}
	}
	// A drop is real only when it is larger than chance: sales on a day are roughly
	// Poisson, so fewer units than expected − 1.645·√expected (one-sided 95%) and
	// enough volume to tell (at least 8 units expected).
	significant := expected >= declineMinExpected && okUnits <= expected-1.645*math.Sqrt(expected)
	if mo, ok := stockOKMomentum(r, effFrom, to, usual); ok && cur.units >= 5 && okDays >= 7 {
		okMom = ptr(round1(clamp(mo, -100, 200)))
	}
	limitedDays := float64(curDays) - okDays // out of stock or running low, weighted by demand share
	stockHit := limitedDays >= math.Max(2, 0.1*float64(curDays)) || av.Status == AvailLow || av.Status == AvailPartial
	if limitedDays >= 1 {
		ev("Hari stok cukup", fmt.Sprintf("%.0f dari %d hari", okDays, curDays), limitedDays < 0.1*float64(curDays))
	}
	if okGrowth != nil {
		ev("Permintaan saat stok cukup", fmt.Sprintf("%+.0f%%", *okGrowth), *okGrowth > -20)
	}
	stockNote := ""

	introduced := !r.first.IsZero() && to.Sub(r.first) < 21*24*time.Hour
	// No sales is judged over at least 30 days, whatever the period shown.
	idleDays := rep.Period
	if idleDays < 30 {
		idleDays = 30
	}
	idle := sumWindow(r, maxTime(to.AddDate(0, 0, 1-idleDays), hist), to)
	// Which variants "usually sell" is only known from enough sales; with fewer, judge the
	// product as a whole.
	variantEvidence := len(r.variants) > 1 && sumWindow(r, hist, to).units >= variantMinUnits
	stocked := func(s windowSum) float64 {
		if variantEvidence {
			return s.stockedDays()
		}
		return float64(s.inDays)
	}
	minSeen := minObservedDays
	if rep.Period < minSeen {
		minSeen = rep.Period
	}
	switch {
	case cur.units == 0 && r.stock <= 0 && demandBefore != nil && *demandBefore > 0:
		p.DemandStatus = ClassStable
		p.ClassReason = fmt.Sprintf("Tidak terjual karena stok habis. Sebelum habis, permintaannya %.2f unit/hari.", *demandBefore)
	case cur.units == 0 && r.stock > 0 && variantEvidence && idle.outW > 0 && idle.outW >= idle.inW:
		// Stock left, but only of variants nobody buys: not a demand problem.
		p.DemandStatus = ClassStable
		p.ClassReason = fmt.Sprintf("Tidak terjual karena varian yang biasanya laku habis: stok yang ada hanya melayani %.0f%% permintaan produk ini.", 100*idle.inW/(idle.inW+idle.outW))
	case cur.units == 0 && idle.units > 0:
		p.DemandStatus = ClassStable
		p.ClassReason = fmt.Sprintf("Tidak terjual di %d hari ini, tetapi terjual %d unit dalam %d hari terakhir: terlalu jarang untuk dibaca sebagai tren.", rep.Period, int(idle.units), idleDays)
	case cur.units == 0 && stocked(idle) < minObservedDays:
		p.DemandStatus = ClassInsufficient
		p.ClassReason = fmt.Sprintf("Baru %.0f hari terbukti tersedia dalam %d hari terakhir (butuh %d). Ketersediaan stok di hari lain belum tercatat, jadi tidak adanya penjualan belum bisa dinilai.", stocked(idle), idleDays, minObservedDays)
	case cur.units == 0 && seasonKnown && seasonIdx <= 0.6:
		p.DemandStatus = ClassSeasonalInactive
		p.ClassReason = "Tidak terjual di bulan yang biasanya sepi untuk produk ini; permintaan diperkirakan kembali di musimnya."
	// Dead needs proof: available for months, (almost) nothing sold, so it cannot earn its keep.
	case stocked(quiet) >= deadMinDays && rep.HistoryDays >= deadMinHistory && (quiet.units <= 1 || (quiet.units <= 3 && (margin == nil || *margin < 10))):
		p.DemandStatus = ClassDead
		p.ClassReason = fmt.Sprintf("Tersedia %.0f hari dengan hanya %d unit terjual dalam riwayat %d hari: permintaan sangat rendah dan tidak cukup untuk menutup biaya menyimpan stok.", stocked(quiet), int(quiet.units), rep.HistoryDays)
		if !seasonKnown {
			p.ClassReason += " Pola musiman belum bisa dipastikan (butuh 12 bulan)."
		}
	case cur.units == 0:
		p.DemandStatus = ClassDormant
		p.ClassReason = fmt.Sprintf("Tersedia %.0f hari dalam %d hari terakhir tanpa satu pun penjualan. Perlu dicek: tayangan, harga, listing, dan persaingan.", stocked(idle), idleDays)
		if cur.impressions == 0 {
			p.ClassReason += " Produk ini tidak diiklankan, jadi tidak ada data tayangan."
		}
	case availDays < minSeen && cur.units < 10:
		p.DemandStatus = ClassInsufficient
		p.ClassReason = fmt.Sprintf("Baru %d hari data dan %d unit terjual: terlalu sedikit untuk menilai tren.", availDays, int(cur.units))
	case seasonKnown && seasonIdx >= 1.5:
		p.DemandStatus = ClassSeasonal
		p.ClassReason = fmt.Sprintf("Sedang musim ramai: penjualan bulan ini %.1f kali rata-rata bulanan.", seasonIdx)
	case seasonKnown && seasonIdx <= 0.6 && g < 0:
		p.DemandStatus = ClassSeasonalInactive
		p.ClassReason = fmt.Sprintf("Penjualan turun di musim sepi (%.1f kali rata-rata bulanan), bukan karena permintaan hilang.", seasonIdx)
	case g >= 50 && mom >= 0 && (margin == nil || *margin > 0) && cur.units >= 10:
		p.DemandStatus = ClassHot
		p.ClassReason = "Permintaan naik cepat pada hari-hari stok tersedia."
	case (g >= 15 || mom >= 10) && cur.units >= 5:
		p.DemandStatus = ClassGrowing
		p.ClassReason = "Permintaan naik pada hari-hari stok tersedia."
	case (g <= -20 && mom <= 0) || (growth == nil && mom <= -10):
		okDecline := (okGrowth != nil && *okGrowth <= -20 && (okMom == nil || *okMom <= 0) && significant) ||
			(okGrowth == nil && okMom != nil && *okMom <= -10 && cur.units >= declineMinExpected)
		tooFew := (okGrowth != nil && *okGrowth <= -20 && !significant) || (okGrowth == nil && cur.units < declineMinExpected)
		switch {
		case okDecline && okDays >= float64(minSeen):
			p.DemandStatus = ClassDeclining
			drop := ""
			if okGrowth != nil {
				drop = fmt.Sprintf(" %.0f%%", -*okGrowth)
			}
			p.ClassReason = fmt.Sprintf("Permintaan turun%s pada %.0f hari dengan stok cukup; hari stok habis atau menipis tidak dihitung, jadi penurunan ini bukan karena stok.%s", drop, okDays, reasonTraffic)
		case stockHit:
			// Sales fell while the shelf (or the variants that sell) ran low: restock, do not phase out.
			p.DemandStatus = ClassStable
			stockNote = fmt.Sprintf("Penjualan turun, tetapi stok habis atau menipis pada %.0f dari %d hari", limitedDays, curDays)
			if av.VariantsOut > 0 && av.OutSharePct != nil {
				stockNote += fmt.Sprintf(" (%d varian habis, %.0f%% permintaan)", av.VariantsOut, *av.OutSharePct)
			}
			stockNote += ". Pada hari stok cukup permintaannya tidak turun, jadi penurunan ini karena stok, bukan karena produk tidak laku."
			p.ClassReason = stockNote
		case tooFew && okDays >= float64(minSeen):
			p.DemandStatus = ClassInsufficient
			p.ClassReason = fmt.Sprintf("Penjualan turun dari %d menjadi %d unit, tetapi volumenya terlalu kecil untuk memastikan penurunan permintaan (perbedaan ini masih bisa terjadi secara kebetulan).", int(prev.units), int(cur.units))
		case okDays < float64(minSeen):
			p.DemandStatus = ClassInsufficient
			p.ClassReason = fmt.Sprintf("Penjualan terlihat turun, tetapi baru %.0f hari dengan stok cukup (butuh %d). Penurunan belum bisa dipastikan bukan karena stok.", okDays, minSeen)
		default:
			p.DemandStatus = ClassStable
			p.ClassReason = "Penjualan sempat turun, tetapi tidak konsisten pada hari-hari stok cukup."
		}
	case math.Abs(g) < 15 && ((cpcChange != nil && *cpcChange >= 20) || (priceTrend != nil && *priceTrend <= -5) || (margin != nil && *margin < 5)):
		p.DemandStatus = ClassSaturated
		p.ClassReason = "Pertumbuhan datar sementara biaya per klik naik, harga turun, atau margin tipis."
	default:
		p.DemandStatus = ClassStable
		p.ClassReason = "Permintaan stabil pada hari-hari stok tersedia."
	}

	// Final status: catalog, then availability, then demand.
	switch {
	case r.status != "ACTIVE" || (r.listings == 0 && cur.units == 0 && !p.NeverSold):
		p.Class = ClassDiscontinued
		if r.status != "ACTIVE" {
			p.ClassReason = "Produk dihentikan di katalog (" + r.status + ")."
		} else {
			p.ClassReason = "Tidak ada listing aktif di marketplace mana pun."
		}
	case av.Status == AvailOut:
		p.Class = ClassOutOfStock
		switch {
		case av.DemandInStock != nil:
			p.ClassReason = fmt.Sprintf("Stok habis. Permintaan saat stok tersedia %.2f unit/hari, jadi produk ini tidak bisa dijual meski masih dicari.", *av.DemandInStock)
		default:
			p.ClassReason = "Stok habis. Belum cukup data untuk mengukur permintaannya."
		}
		if av.LostRevenue > 0 {
			p.ClassReason += fmt.Sprintf(" Perkiraan penjualan hilang %.0f unit (%s) selama %d hari stok habis.", av.LostUnits, formatRupiah(av.LostRevenue), cur.outDays)
		}
	case av.Status == AvailPartial && (p.DemandStatus == ClassHot || p.DemandStatus == ClassGrowing || p.DemandStatus == ClassStable || p.DemandStatus == ClassSeasonal):
		p.Class = ClassLowStock
		p.ClassReason = fmt.Sprintf("Masih ada %d unit, tetapi %d varian yang mencakup %.0f%% permintaan habis: %s.", r.stock, av.VariantsOut, *av.OutSharePct, outVariantNames(av.Variants))
		if av.LostRevenue > 0 {
			p.ClassReason += fmt.Sprintf(" Perkiraan penjualan hilang %s.", formatRupiah(av.LostRevenue))
		}
	case av.Status == AvailLow && (p.DemandStatus == ClassHot || p.DemandStatus == ClassGrowing || p.DemandStatus == ClassStable || p.DemandStatus == ClassSeasonal):
		p.Class = ClassLowStock
		p.ClassReason = fmt.Sprintf("Stok tinggal %d unit, cukup untuk %s, sementara permintaan %s.", r.stock, coverText(cover), strings.ToLower(classWords[p.DemandStatus]))
	default:
		p.Class = p.DemandStatus
	}
	if stockNote != "" && p.Class == ClassLowStock {
		p.ClassReason += " " + stockNote
	}
	if p.Class == ClassDead || p.Class == ClassDiscontinued || p.Class == ClassDormant {
		p.Score = 0 // set below
	}

	// Score: demand first, then profit and availability risk. Revenue is not a part of it.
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
	parts = append(parts, part{10, velocityPercentile(rate, velos)})
	if conv != nil && medianConv > 0 {
		parts = append(parts, part{10, 50 + 50*math.Tanh(*conv/medianConv-1)})
	}
	if cpcChange != nil {
		parts = append(parts, part{5, 50 - 50*math.Tanh(*cpcChange/50)})
	}
	if v, ok := availabilityScore(av, cover, p.DemandStatus); ok {
		parts = append(parts, part{15, v})
	}
	var sw, sv float64
	for _, x := range parts {
		sw += x.w
		sv += x.w * x.v
	}
	orders := cur.orders
	if orders == 0 && demandBefore != nil {
		orders = float64(demandDays) * *demandBefore // sold before it ran out
	}
	p.Score = int(math.Round(50 + (sv/sw-50)*math.Min(1, orders/10)))
	switch p.Class {
	case ClassDead, ClassDiscontinued:
		p.Score = int(math.Min(float64(p.Score), 20))
	case ClassDormant:
		p.Score = int(math.Min(float64(p.Score), 35))
	}

	switch {
	case p.DemandStatus == ClassInsufficient || p.DemandStatus == ClassDormant || p.Class == ClassDiscontinued:
		p.Stage = "" // not enough sales to place it
	case introduced:
		p.Stage = StageIntroduction
	case p.DemandStatus == ClassHot || p.DemandStatus == ClassGrowing:
		p.Stage = StageGrowth
	case p.DemandStatus == ClassSaturated:
		p.Stage = StageSaturation
	case p.DemandStatus == ClassDeclining || p.DemandStatus == ClassDead:
		p.Stage = StageDecline
	default:
		p.Stage = StageMaturity
	}

	// The trend bends the forecast only once two weeks of availability back it.
	forecastMomentum := momentum
	if cur.inDays < minObservedDays || r.stock <= 0 {
		forecastMomentum = nil
	}
	p.Forecast = forecast(r, rate, forecastMomentum, cur, margin, to)
	if len(av.Variants) > 0 && variantReplenish > p.Forecast.RecommendStock {
		p.Forecast.RecommendStock = variantReplenish // stock of other variants does not cover the ones that run out
	}
	av.Replenish = p.Forecast.RecommendStock // one figure for the page and the advice
	p.Confidence, p.ConfidenceNote = trendConfidence(cur, curDays, rep.Period, margin != nil, cur.clicks >= 30, growth != nil)
	if cur.unknownDays > 0 && curDays > 0 {
		penalty := 20 * float64(cur.unknownDays) / float64(curDays)
		p.Confidence = int(math.Max(0, math.Round(float64(p.Confidence)-penalty)))
		p.ConfidenceNote += fmt.Sprintf("; %d hari tanpa data stok", cur.unknownDays)
	}
	if p.Class == ClassInsufficient {
		p.Confidence = int(math.Min(float64(p.Confidence), 35))
	}
	p.Recommendation, p.Recovery = recommend(p, margin, conv, medianConv, cover, cpcChange, priceTrend, cur, trafficDrop, convDrop)
	return p
}

func outVariantNames(vs []TrendVariant) string {
	var names []string
	for _, v := range vs {
		if v.Status == AvailOut && v.SharePct > 0 && len(names) < 3 {
			name := v.Name
			if name == "" {
				name = v.SKU
			}
			names = append(names, fmt.Sprintf("%s (%.0f%%)", name, v.SharePct))
		}
	}
	return joinComma(names)
}

var classWords = map[string]string{
	ClassHot: "Naik cepat", ClassGrowing: "Naik", ClassStable: "Stabil", ClassSeasonal: "Sedang musimnya",
}

func fmtCount(v float64) string { return fmt.Sprintf("%.0f", v) }

func formatRupiah(v float64) string {
	neg := v < 0
	n := int64(math.Round(math.Abs(v)))
	s := fmt.Sprintf("%d", n)
	out := ""
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out += "."
		}
		out += string(c)
	}
	if neg {
		return "-Rp" + out
	}
	return "Rp" + out
}

// trafficChange compares ad impressions per available day and ad conversion with the previous window (in %).
func trafficChange(cur, prev windowSum) (traffic, conv *float64) {
	if ca, pa := cur.availableDays(), prev.availableDays(); ca > 0 && pa > 0 && prev.impressions >= 500 {
		v := (cur.impressions/float64(ca))/(prev.impressions/float64(pa))*100 - 100
		traffic = &v
	}
	if cur.clicks >= 30 && prev.clicks >= 30 && prev.adOrders > 0 {
		v := (cur.adOrders/cur.clicks)/(prev.adOrders/prev.clicks)*100 - 100
		conv = &v
	}
	return
}

func availabilityScore(av *TrendAvailability, cover *float64, demand string) (float64, bool) {
	switch {
	case av.Status == AvailUnknown:
		return 0, false
	case av.Status == AvailOut && av.DemandInStock != nil:
		return 35, true // sales lost while empty, but demand is there
	case av.Status == AvailOut:
		return 20, true
	case demand == ClassDormant || demand == ClassDead:
		return 10, true // money in goods nobody buys
	case av.Status == AvailLow || av.Status == AvailPartial:
		return 55, true
	case cover == nil:
		return 40, true
	case *cover <= 60:
		return 100, true
	case *cover <= trendOverstock:
		return 75, true
	case *cover <= 180:
		return 40, true
	default:
		return 20, true
	}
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
	// The latest 14 days the product could be bought: empty shelves are not low demand.
	recent, seen := 0.0, 0.0
	for i := 0; i < 60 && seen < 14; i++ {
		d := to.AddDate(0, 0, -i)
		k := d.Format("2006-01-02")
		u := 0.0
		if x := r.days[k]; x != nil {
			u = r.trendUnits(x.units)
		}
		in, _, unknown := r.shares(d, k, u)
		if in+unknown < 0.3 {
			continue
		}
		recent += u
		seen += in + unknown
	}
	base := velocity
	if seen > 0 && r.stock > 0 {
		base = 0.6*recent/seen + 0.4*velocity
	}
	m := 0.0
	if momentum != nil {
		m = *momentum / 100
	}
	horizon := func(days int) float64 {
		f := clamp(1+m*float64(days)/7/2, 0.3, 2)
		return math.Round(base*float64(days)*f*10) / 10
	}
	f := TrendForecast{Units7: horizon(7), Units30: horizon(30), Units90: horizon(90),
		Method: "Rata-rata harian pada hari stok tersedia (14 hari terakhir 60%, periode 40%), disesuaikan dengan arah permintaan, dibatasi 0,3–2 kali."}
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

func recommend(p TrendProduct, margin, conv *float64, medianConv float64, cover, cpcChange, priceTrend *float64, cur windowSum, trafficDrop, convDrop *float64) (TrendRecommendation, *TrendRecovery) {
	mt := p.Metrics
	av := p.Availability
	ind := []TrendIndicator{
		{Name: "Ketersediaan stok", Value: availabilityText(av), Positive: av.Status == AvailIn},
		{Name: "Permintaan saat stok ada", Value: demandText(av.DemandInStock), Positive: av.DemandInStock != nil && *av.DemandInStock > 0},
		{Name: "Arah permintaan / minggu", Value: pct(mt.DemandMomentum.Value), Positive: mt.DemandMomentum.Value != nil && *mt.DemandMomentum.Value > 0},
	}
	if mt.SalesGrowth.Value != nil {
		ind = append(ind, TrendIndicator{Name: "Pertumbuhan penjualan", Value: pct(mt.SalesGrowth.Value), Positive: *mt.SalesGrowth.Value > 0})
	}
	if margin != nil {
		ind = append(ind, TrendIndicator{Name: "Margin bersih", Value: fmt.Sprintf("%.1f%%", *margin), Positive: *margin >= 10})
	} else {
		ind = append(ind, TrendIndicator{Name: "Margin bersih", Value: "HPP belum lengkap"})
	}
	if conv != nil {
		ind = append(ind, TrendIndicator{Name: "Konversi iklan", Value: fmt.Sprintf("%.1f%%", *conv), Positive: medianConv > 0 && *conv >= medianConv})
	}
	if cpcChange != nil {
		ind = append(ind, TrendIndicator{Name: "Biaya per klik", Value: pct(cpcChange), Positive: *cpcChange < 0})
	}
	if av.LostRevenue > 0 {
		ind = append(ind, TrendIndicator{Name: "Penjualan hilang (stok habis)", Value: formatRupiah(av.LostRevenue)})
	}
	roas := 0.0
	if cur.spend > 0 {
		roas = cur.revenue / cur.spend
	}
	breakEven := 0.0
	if margin != nil && cur.revenue > 0 {
		before := *margin/100 + settlement.AdsCost(cur.spend)/cur.revenue
		if before > 0 {
			breakEven = settlement.AdsCost(1) / before
		}
	}
	growing := p.DemandStatus == ClassHot || p.DemandStatus == ClassGrowing
	enough := cur.orders >= 5 || (av.DemandInStock != nil && *av.DemandInStock >= 0.2)
	rec := TrendRecommendation{Indicators: ind, Confidence: p.Confidence}
	var recovery *TrendRecovery
	set := func(action, reason string) { rec.Action, rec.Reason = action, reason }
	recover := func(action, reason string) { recovery = &TrendRecovery{Action: action, Reason: reason} }

	// Why a product with stock does not sell: exposure, listing or price.
	diagnose := func() {
		switch {
		case cur.impressions == 0:
			recover(RecAds, "Belum ada data tayangan karena produk tidak diiklankan. Coba iklan dengan anggaran kecil untuk mengukur minat pembeli.")
		case trafficDrop != nil && *trafficDrop <= -25:
			recover(RecAds, fmt.Sprintf("Tayangan per hari turun %.0f%%. Periksa anggaran, bid, dan kata kunci iklan.", -*trafficDrop))
		case cur.impressions > 0 && cur.clicks/cur.impressions < 0.01:
			recover(RecListing, fmt.Sprintf("Banyak dilihat (%.0f tayangan) tetapi jarang diklik. Perbaiki foto utama dan judul.", cur.impressions))
		case priceTrend != nil && *priceTrend >= 5:
			recover(RecPrice, fmt.Sprintf("Harga jual naik %.0f%% sejak periode sebelumnya. Tinjau harga terhadap pesaing.", *priceTrend))
		case (convDrop != nil && *convDrop <= -25) || (conv != nil && medianConv > 0 && *conv < medianConv*0.7):
			recover(RecListing, "Diklik tetapi jarang dibeli. Periksa harga, deskripsi, ulasan, dan variasi.")
		default:
			recover(RecPrice, "Bandingkan harga dan penawaran dengan produk sejenis di marketplace.")
		}
	}

	switch {
	case p.Class == ClassDiscontinued:
		set(ActStop, "Produk sudah tidak dijual. "+p.ClassReason)
		if p.Stock > 0 {
			recover(RecClearance, fmt.Sprintf("Masih ada %d unit di gudang: habiskan dengan promo atau bundling.", p.Stock))
		}
	case p.Class == ClassOutOfStock && av.DemandInStock != nil && *av.DemandInStock < 0.2:
		set(ActMaintain, fmt.Sprintf("Stok habis dengan permintaan rendah (%.2f unit/hari saat stok ada). Isi ulang hanya bila produk ini tetap ingin dijual.", *av.DemandInStock))
		recover(RecRestock, fmt.Sprintf("Bila tetap dijual, cukup isi %d unit.", av.Replenish))
	case p.Class == ClassOutOfStock && av.DemandInStock != nil && (margin == nil || *margin >= 0):
		set(ActBuyMore, fmt.Sprintf("Stok habis padahal permintaannya %.2f unit/hari. Isi ulang sekitar %d unit.", *av.DemandInStock, av.Replenish))
		recover(RecRestock, fmt.Sprintf("Pesan %d unit untuk 14 hari pengiriman + 30 hari penjualan + 7 hari cadangan.", av.Replenish))
	case p.Class == ClassOutOfStock && av.DemandInStock != nil:
		set(ActOptimize, fmt.Sprintf("Stok habis, tetapi setiap penjualan rugi (margin %.1f%%). Perbaiki harga atau HPP sebelum mengisi ulang.", *margin))
		recover(RecPrice, "Naikkan harga atau turunkan HPP sampai margin positif, baru isi ulang stok.")
	case p.Class == ClassOutOfStock:
		set(ActMaintain, "Stok habis dan permintaannya belum terukur. Isi sedikit untuk menguji pasar, atau biarkan.")
	case p.Class == ClassLowStock && av.Status == AvailPartial && enough && (margin == nil || *margin >= 0):
		set(ActBuyMore, fmt.Sprintf("Varian yang dicari pembeli habis: %s. Isi ulang varian itu, bukan menambah varian yang masih ada.", outVariantNames(av.Variants)))
		recover(RecRestock, fmt.Sprintf("Pesan sekitar %d unit, dibagi per varian sesuai permintaannya (lihat tabel varian).", av.Replenish))
	case p.Class == ClassLowStock && enough && (margin == nil || *margin >= 10):
		set(ActBuyMore, fmt.Sprintf("Permintaan %s tetapi stok hanya cukup %s. Tambah sekitar %d unit sebelum habis.", strings.ToLower(classWords[p.DemandStatus]), coverText(cover), av.Replenish))
		recover(RecRestock, fmt.Sprintf("Pesan %d unit sekarang agar tidak kehabisan.", av.Replenish))
	case p.DemandStatus == ClassInsufficient:
		set(ActMaintain, "Data belum cukup untuk menilai produk ini. "+p.ClassReason)
	case p.DemandStatus == ClassSeasonalInactive:
		set(ActMaintain, "Sedang di luar musimnya. Jangan tambah stok sekarang; siapkan untuk musim berikutnya.")
		recover(RecSeasonal, "Aktifkan kembali iklan dan stok menjelang musimnya.")
	case p.DemandStatus == ClassDead:
		set(ActStop, p.ClassReason)
		if p.Stock > 0 {
			recover(RecClearance, fmt.Sprintf("Habiskan %d unit dengan diskon, bundling, atau voucher, lalu hentikan.", p.Stock))
		} else {
			recover(RecDiscontinue, "Nonaktifkan listing dan jangan beli lagi.")
		}
	case p.DemandStatus == ClassDormant:
		set(ActOptimize, p.ClassReason)
		diagnose()
	case p.DemandStatus == ClassDeclining && margin != nil && *margin < 0:
		set(ActStop, fmt.Sprintf("Permintaan turun saat stok tersedia dan setiap penjualan rugi (margin %.1f%%). Hentikan pembelian dan iklan.", *margin))
		if p.Stock > 0 {
			recover(RecClearance, fmt.Sprintf("Habiskan %d unit tersisa.", p.Stock))
		}
	case p.DemandStatus == ClassDeclining:
		set(ActReduce, p.ClassReason+" Kurangi pembelian berikutnya.")
		diagnose()
	case cover != nil && *cover > trendOverstock && !growing:
		set(ActReduce, fmt.Sprintf("Stok cukup untuk %.0f hari pada permintaan sekarang. Kurangi pembelian berikutnya.", *cover))
		if *cover > 180 {
			recover(RecClearance, "Stok sangat berlebih: pertimbangkan promo untuk membebaskan modal.")
		}
	case enough && growing && margin != nil && *margin >= 10 && cover != nil && *cover < trendLeadDays+trendSafetyDays:
		set(ActBuyMore, fmt.Sprintf("Permintaan naik dengan margin %.1f%%, stok cukup %s. Tambah sekitar %d unit.", *margin, coverText(cover), av.Replenish))
		recover(RecRestock, fmt.Sprintf("Pesan %d unit.", av.Replenish))
	case enough && (growing || p.DemandStatus == ClassStable || p.DemandStatus == ClassSeasonal) && margin != nil && *margin >= 15 && cover != nil && *cover >= trendLeadDays && (cur.spend == 0 || roas > breakEven*1.2):
		if cur.spend > 0 {
			set(ActScaleAds, fmt.Sprintf("Margin %.1f%% dan ROAS %.1fx di atas batas impas %.1fx, stok cukup. Iklan bisa ditambah bertahap.", *margin, roas, breakEven))
		} else {
			set(ActScaleAds, fmt.Sprintf("Margin %.1f%% dan stok cukup, tetapi belum diiklankan. Coba iklan dengan anggaran kecil.", *margin))
		}
	case margin == nil && cur.units > 0:
		set(ActOptimize, "Lengkapi HPP produk ini dulu: tanpa HPP, untung-ruginya tidak bisa dinilai.")
	case margin != nil && *margin < 5:
		set(ActOptimize, fmt.Sprintf("Margin hanya %.1f%%. Tinjau harga, biaya iklan, atau HPP.", *margin))
		recover(RecPrice, "Naikkan harga bertahap atau turunkan biaya iklan sampai margin di atas 10%.")
	case p.DemandStatus == ClassSaturated:
		set(ActOptimize, p.ClassReason+" Bedakan produk atau perbaiki listing.")
		if cpcChange != nil && *cpcChange >= 20 {
			recover(RecAds, fmt.Sprintf("Biaya per klik naik %.0f%%: pindahkan anggaran ke kata kunci yang lebih spesifik.", *cpcChange))
		} else {
			recover(RecListing, "Tonjolkan pembeda produk di foto dan judul, atau buat bundling.")
		}
	case conv != nil && medianConv > 0 && *conv < medianConv*0.7:
		set(ActOptimize, fmt.Sprintf("Konversi iklan %.1f%%, di bawah rata-rata toko %.1f%%.", *conv, medianConv))
		recover(RecListing, "Perbaiki foto, judul, dan deskripsi listing.")
	case !enough && cur.units > 0:
		set(ActMaintain, fmt.Sprintf("Baru %d pesanan di periode ini: terlalu sedikit untuk menambah stok atau iklan. Pantau dulu.", int(cur.orders)))
	default:
		set(ActMaintain, "Penjualan, margin, dan stok dalam kondisi wajar. Pertahankan.")
	}

	switch {
	case p.Confidence < 40 || (margin != nil && *margin < 0) || p.Class == ClassDead || p.Class == ClassOutOfStock:
		rec.Risk = "HIGH"
	case p.Confidence < 70 || p.Class == ClassDeclining || p.Class == ClassSaturated || p.Class == ClassLowStock || p.Class == ClassDormant:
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
		rec.RiskNote = "Pastikan produk benar-benar tersedia dan listing aktif sebelum menghentikannya."
	case ActOptimize:
		rec.RiskNote = "Perubahan harga atau listing butuh 1–2 minggu sebelum hasilnya terlihat."
	default:
		rec.RiskNote = "Tetap pantau stok dan permintaan."
	}
	if p.Confidence < 40 {
		rec.RiskNote = "Data masih sedikit, perlakukan sebagai indikasi awal. " + rec.RiskNote
	}
	return rec, recovery
}

func availabilityText(av TrendAvailability) string {
	switch av.Status {
	case AvailOut:
		return "Habis"
	case AvailLow:
		return fmt.Sprintf("Menipis (%d unit)", av.CurrentStock)
	case AvailPartial:
		return fmt.Sprintf("%d dari %d varian habis", av.VariantsOut, av.VariantsTotal)
	case AvailUnknown:
		return "Tidak diketahui"
	}
	if av.RatePct != nil {
		return fmt.Sprintf("Tersedia (%.0f%% hari)", *av.RatePct)
	}
	return fmt.Sprintf("Tersedia (%d unit)", av.CurrentStock)
}

func demandText(v *float64) string {
	if v == nil {
		return "Belum terukur"
	}
	return fmt.Sprintf("%.2f unit/hari", *v)
}

func coverText(cover *float64) string {
	if cover == nil || *cover <= 0 {
		return "habis"
	}
	return fmt.Sprintf("%.0f hari", *cover)
}
