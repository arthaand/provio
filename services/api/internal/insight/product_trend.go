package insight

import (
	"context"
	"errors"
	"math"
	"time"

	"PROVIO/api/internal/domain/settlement"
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
