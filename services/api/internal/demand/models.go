// Package demand implements PROViO Sentrix — Demand Engine:
// Demand Intelligence, Organic & Paid Ads Sales Velocity, Total Demand Forecast,
// Stock Coverage, Stockout Prediction, Reorder Point, Safety Stock, Forecast Accuracy,
// Demand Alert Center, and PROViO Procure Replenishment Handoff.
package demand

import "time"

// Demand source classification (Section 4).
const (
	SourceOrganic      = "ORGANIC"
	SourcePaidAds      = "PAID_ADS"
	SourceAffiliate    = "AFFILIATE"
	SourceLiveCommerce = "LIVE_COMMERCE"
	SourceCampaign     = "CAMPAIGN"
	SourceUnattributed = "UNATTRIBUTED"
)

// Forecast methods (Section 7).
const (
	MethodAutoBestFit        = "AUTO_BEST_FIT"
	MethodMovingAverage      = "MOVING_AVERAGE"
	MethodWeightedMovingAvg  = "WEIGHTED_MOVING_AVERAGE"
	MethodExponentialSmooth  = "EXPONENTIAL_SMOOTHING"
	MethodSeasonalDOW        = "SEASONAL_DOW"
	MethodTrendRegression    = "TREND_REGRESSION"
)

// Safety Stock methods (Section 11).
const (
	SafetyFixed             = "FIXED"
	SafetyDaysOfSupply      = "DAYS_OF_SUPPLY"
	SafetyDemandVariability = "DEMAND_VARIABILITY"
	SafetyStatistical       = "STATISTICAL"
)

// DemandFilter carries all global filters across Demand Engine endpoints (Section 3).
type DemandFilter struct {
	DateFrom    string `json:"date_from"`
	DateTo      string `json:"date_to"`
	Days        int    `json:"days"`
	HorizonDays int    `json:"horizon_days"` // 7 | 14 | 30 | 60 | 90
	Marketplace string `json:"marketplace"`  // ALL | SHOPEE | LOOPA | TIKTOK | TOKOPEDIA
	StoreID     string `json:"store_id"`
	WarehouseID string `json:"warehouse_id"`
	ProductID   string `json:"product_id"`
	Search      string `json:"q"`
	Category    string `json:"category"`
}

// SourceFreshness reports data provenance & staleness warnings (Section 15).
type SourceFreshness struct {
	SourceName         string     `json:"source_name"`
	Connected          bool       `json:"connected"`
	Freshness          string     `json:"freshness"` // FRESH | AGING | STALE | LIMITED
	LastSyncedAt       *time.Time `json:"last_synced_at,omitempty"`
	AttributionWindow  string     `json:"attribution_window,omitempty"`
	StaleWarning       bool       `json:"stale_warning"`
	LimitationNote     string     `json:"limitation_note,omitempty"`
}

// KPIMetric provides Current Value, Previous Period Comparison, Pct Change, Freshness & Period (Section 3).
type KPIMetric struct {
	Key            string  `json:"key"`
	Label          string  `json:"label"`
	Unit           string  `json:"unit"`
	CurrentValue   float64 `json:"current_value"`
	PreviousValue  float64 `json:"previous_value"`
	ChangePct      float64 `json:"change_pct"`
	DataFreshness  string  `json:"data_freshness"`
	AnalysisPeriod string  `json:"analysis_period"`
}

// DailyDemandPoint plots daily Organic, Paid Ads, Other Attributed, Unattributed & Forecasted units.
type DailyDemandPoint struct {
	Date              string  `json:"date"`
	TotalUnits        int     `json:"total_units"`
	OrganicUnits      int     `json:"organic_units"`
	PaidAdsUnits      int     `json:"paid_ads_units"`
	OtherAttrUnits    int     `json:"other_attr_units"`
	UnattributedUnits int     `json:"unattributed_units"`
	ForecastUnits     float64 `json:"forecast_units"`
	DailyVelocity     float64 `json:"daily_velocity"`
	StockoutRiskCount int     `json:"stockout_risk_count"`
	IsPromoDay        bool    `json:"is_promo_day"`
}

// DimensionBreakdown summarizes demand by Marketplace, Store, Category, or Coverage Bucket.
type DimensionBreakdown struct {
	Key               string  `json:"key"`
	Label             string  `json:"label"`
	TotalUnits        int     `json:"total_units"`
	OrganicUnits      int     `json:"organic_units"`
	PaidAdsUnits      int     `json:"paid_ads_units"`
	UnattributedUnits int     `json:"unattributed_units"`
	Revenue           float64 `json:"revenue"`
	DailyVelocity     float64 `json:"daily_velocity"`
	SharePct          float64 `json:"share_pct"`
	SKUCount          int     `json:"sku_count"`
}

// HorizonProjection gives predicted demand for a specific horizon (7, 14, 30, 60, 90 days).
type HorizonProjection struct {
	HorizonDays     int     `json:"horizon_days"`
	PredictedUnits  int     `json:"predicted_units"`
	LowerBoundUnits int     `json:"lower_bound_units"`
	UpperBoundUnits int     `json:"upper_bound_units"`
	NetReplenishQty int     `json:"net_replenish_qty"`
}

// SKUDemandProfile is the unified per-SKU demand, velocity, forecast, coverage, stockout,
// reorder point, safety stock, and accuracy intelligence row.
type SKUDemandProfile struct {
	VariantID            string              `json:"variant_id"`
	ProductID            string              `json:"product_id"`
	ParentSKU            string              `json:"parent_sku"`
	SKU                  string              `json:"sku"`
	ProductName          string              `json:"product_name"`
	VariantName          string              `json:"variant_name"`
	Category             string              `json:"category"`
	StoreID              string              `json:"store_id,omitempty"`
	StoreName            string              `json:"store_name"`
	Marketplace          string              `json:"marketplace"`
	WarehouseID          string              `json:"warehouse_id,omitempty"`
	WarehouseName        string              `json:"warehouse_name"`

	// Observed Demand & Deduplicated Source Classification (Actual Data)
	PeriodDays           int                 `json:"period_days"`
	ActiveInStockDays    int                 `json:"active_in_stock_days"`
	StockoutDaysDetected int                 `json:"stockout_days_detected"`
	TotalOrders          int                 `json:"total_orders"`
	TotalObservedUnits   int                 `json:"total_observed_units"`
	PrevPeriodUnits      int                 `json:"prev_period_units"`
	DemandGrowthPct      float64             `json:"demand_growth_pct"`

	// Organic Sales Velocity (Section 5)
	OrganicOrders        int                 `json:"organic_orders"`
	OrganicUnits         int                 `json:"organic_units"`
	OrganicRevenue       float64             `json:"organic_revenue"`
	OrganicVelocity      float64             `json:"organic_velocity"`
	OrganicGrowthPct     float64             `json:"organic_growth_pct"`

	// Paid Ads Sales Velocity (Section 6)
	AdReportedOrders     int                 `json:"ad_reported_orders"` // raw platform ad orders
	ActualAttributedOrders int               `json:"actual_attributed_orders"`
	PaidAdsUnits         int                 `json:"paid_ads_units"`
	PaidAdsRevenue       float64             `json:"paid_ads_revenue"`
	AdSpend              float64             `json:"ad_spend"`
	PaidAdsVelocity      float64             `json:"paid_ads_velocity"`
	ROAS                 float64             `json:"roas"`
	ACOS                 float64             `json:"acos"`
	PaidSharePct         float64             `json:"paid_share_pct"`
	PaidGrowthPct        float64             `json:"paid_growth_pct"`
	ActiveCampaignCount  int                 `json:"active_campaign_count"`

	// Other & Unattributed (Section 4 & 15)
	OtherAttributedUnits int                 `json:"other_attributed_units"`
	UnattributedUnits    int                 `json:"unattributed_units"`
	PrimaryDemandSource  string              `json:"primary_demand_source"`

	// Total Demand Velocity & Forecast (Predicted Data — Section 7)
	ObservedDailyDemand  float64             `json:"observed_daily_demand"`
	AdjustedDailyDemand  float64             `json:"adjusted_daily_demand"` // stockout-adjusted
	ForecastDailyDemand  float64             `json:"forecast_daily_demand"`
	DemandStdDev         float64             `json:"demand_std_dev"`
	ForecastHorizonDays  int                 `json:"forecast_horizon_days"`
	ForecastMethod       string              `json:"forecast_method"`
	PredictedUnits       int                 `json:"predicted_units"`
	LowerBoundUnits      int                 `json:"lower_bound_units"`
	UpperBoundUnits      int                 `json:"upper_bound_units"`
	ConfidencePct        float64             `json:"confidence_pct"`
	ForecastGeneratedAt  time.Time           `json:"forecast_generated_at"`
	Horizons             []HorizonProjection `json:"horizons"`

	// Inventory Breakdown from PROViO Sentrix (Section 8 — NEVER adds Incoming to Available!)
	OnHandStock          int                 `json:"on_hand_stock"`
	AvailableStock       int                 `json:"available_stock"`
	ReservedStock        int                 `json:"reserved_stock"`
	CommittedStock       int                 `json:"committed_stock"`
	IncomingStock        int                 `json:"incoming_stock"`
	DamagedStock         int                 `json:"damaged_stock"`
	QuarantinedStock     int                 `json:"quarantined_stock"`
	StockCoverageDays    float64             `json:"stock_coverage_days"`
	CoverageStatus       string              `json:"coverage_status"` // HEALTHY | LOW | CRITICAL | OUT_OF_STOCK | EXCESS_STOCK
	ProjectedBalance     int                 `json:"projected_balance"`

	// Stockout Prediction (Section 9)
	EstimatedStockoutDate *string            `json:"estimated_stockout_date,omitempty"`
	DaysUntilStockout    float64             `json:"days_until_stockout"`
	StockoutRisk         string              `json:"stockout_risk"` // CRITICAL | HIGH | MEDIUM | LOW
	RecommendedAction    string              `json:"recommended_action"`

	// Reorder Point & Replenishment Planning (Section 10)
	SupplierID           string              `json:"supplier_id,omitempty"`
	SupplierName         string              `json:"supplier_name,omitempty"`
	SupplierLeadTimeDays int                 `json:"supplier_lead_time_days"`
	LeadTimeStdDays      float64             `json:"lead_time_std_days"`
	UnitCost             float64             `json:"unit_cost"`
	SellingPrice         float64             `json:"selling_price"`
	CurrentReorderPoint  int                 `json:"current_reorder_point"`
	CalculatedReorderPt  int                 `json:"calculated_reorder_point"`
	ProjectedInvPosition int                 `json:"projected_inventory_position"`
	ReplenishmentNeeded  bool                `json:"replenishment_needed"`
	RecommendedOrderQty  int                 `json:"recommended_order_qty"`
	ImageURL             string              `json:"image_url,omitempty"`
	// Profit impact (see profit_priority.go); nil without HPP or price, and the
	// impact and priority only when replenishment is needed. MarginPct and
	// ReturnOnHPPPct follow PROViO Finance (net profit ÷ net sales, net profit ÷ HPP).
	UnitProfit           *float64            `json:"unit_profit"`
	MarginPct            *float64            `json:"margin_pct"`
	ReturnOnHPPPct       *float64            `json:"return_on_hpp_pct"`
	ProfitImpact         *float64            `json:"profit_impact"`
	ProfitPriority       string              `json:"profit_priority"`
	RequiredPurchaseDate string              `json:"required_purchase_date"`

	// Safety Stock (Section 11)
	CurrentSafetyStock   int                 `json:"current_safety_stock"`
	RecommendedSafetyStk int                 `json:"recommended_safety_stock"`
	ServiceLevelPct      float64             `json:"service_level_pct"`
	SafetyStockMethod    string              `json:"safety_stock_method"`
	SafetyExplanation    string              `json:"safety_explanation"`

	// Forecast Accuracy Backtest / Evaluation (Section 12)
	ActualEvalUnits      int                 `json:"actual_eval_units"`
	ForecastEvalUnits    int                 `json:"forecast_eval_units"`
	MAE                  float64             `json:"mae"`
	RMSE                 float64             `json:"rmse"`
	WAPE                 float64             `json:"wape"`
	ForecastBiasPct      float64             `json:"forecast_bias_pct"` // + Overforecast, - Underforecast
	ForecastAccuracyPct  float64             `json:"forecast_accuracy_pct"`
	BiasDirection        string              `json:"bias_direction"` // OVERFORECAST | UNDERFORECAST | BALANCED
}

// CampaignPaidVelocityRow details campaign-level Paid Ads Sales Velocity (Section 6).
type CampaignPaidVelocityRow struct {
	CampaignID           int64      `json:"campaign_id"`
	CampaignName         string     `json:"campaign_name"`
	CampaignStatus       string     `json:"campaign_status"`
	StoreName            string     `json:"store_name"`
	Marketplace          string     `json:"marketplace"`
	VariantID            string     `json:"variant_id,omitempty"`
	SKU                  string     `json:"sku"`
	ProductName          string     `json:"product_name"`
	AdReportedOrders     int        `json:"ad_reported_orders"`
	ActualOrders         int        `json:"actual_orders"`
	PaidAdsUnits         int        `json:"paid_ads_units"`
	AdRevenue            float64    `json:"ad_revenue"`
	AdSpend              float64    `json:"ad_spend"`
	PaidAdsVelocity      float64    `json:"paid_ads_velocity"`
	ROAS                 float64    `json:"roas"`
	ACOS                 float64    `json:"acos"`
	DemandContributionPct float64   `json:"demand_contribution_pct"`
	PaidGrowthPct        float64    `json:"paid_growth_pct"`
	AttributionStatus    string     `json:"attribution_status"` // ATTRIBUTED | UNATTRIBUTED
	AttributionWindow    string     `json:"attribution_window"`
	LastSyncedAt         *time.Time `json:"last_synced_at,omitempty"`
}

// DemandAlertItem represents one alert in the Demand Alert Center (Section 13).
type DemandAlertItem struct {
	ID                string         `json:"id"`
	AlertCode         string         `json:"alert_code"`
	ProductID         string         `json:"product_id,omitempty"`
	VariantID         string         `json:"variant_id"`
	SKU               string         `json:"sku"`
	ProductName       string         `json:"product_name"`
	StoreID           string         `json:"store_id,omitempty"`
	StoreName         string         `json:"store_name"`
	WarehouseID       string         `json:"warehouse_id,omitempty"`
	WarehouseName     string         `json:"warehouse_name"`
	AlertType         string         `json:"alert_type"`
	Severity          string         `json:"severity"`
	Status            string         `json:"status"`
	Summary           string         `json:"summary"`
	RecommendedAction string         `json:"recommended_action"`
	Metadata          map[string]any `json:"metadata"`
	AssignedTo        string         `json:"assigned_to,omitempty"`
	AssignedEmail     string         `json:"assigned_email,omitempty"`
	ResolutionNote    string         `json:"resolution_note"`
	TriggeredAt       time.Time      `json:"triggered_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
	ResolvedAt        *time.Time     `json:"resolved_at,omitempty"`
}

// DemandSettings configures thresholds & formulas for the Demand Engine (Section 8, 9, 11, 15).
type DemandSettings struct {
	MerchantID             string    `json:"merchant_id"`
	CriticalCoverageDays   int       `json:"critical_coverage_days"`
	LowCoverageDays        int       `json:"low_coverage_days"`
	HealthyCoverageDays    int       `json:"healthy_coverage_days"`
	ExcessCoverageDays     int       `json:"excess_coverage_days"`
	StockoutCriticalDays   int       `json:"stockout_critical_days"`
	StockoutHighDays       int       `json:"stockout_high_days"`
	StockoutMediumDays     int       `json:"stockout_medium_days"`
	DefaultLeadTimeDays    int       `json:"default_lead_time_days"`
	ForceGlobalLeadTime    bool      `json:"force_global_lead_time"`
	LeadTimeStdDays        float64   `json:"lead_time_std_days"`
	DefaultSafetyMethod    string    `json:"default_safety_method"`
	DefaultServiceLevelPct float64   `json:"default_service_level_pct"`
	FixedSafetyUnits       int       `json:"fixed_safety_units"`
	DaysOfSupplySafety     int       `json:"days_of_supply_safety"`
	DefaultForecastMethod  string    `json:"default_forecast_method"`
	AttributionWindowDays  int       `json:"attribution_window_days"`
	ExcludeStockoutDays    bool      `json:"exclude_stockout_days"`
	StaleDataWarningHours  int       `json:"stale_data_warning_hours"`
	UpdatedAt              time.Time `json:"updated_at"`
}

// SKUConfigOverride configures per-SKU / Warehouse safety stock & lead time parameters.
type SKUConfigOverride struct {
	VariantID           string   `json:"variant_id"`
	WarehouseID         string   `json:"warehouse_id,omitempty"`
	SafetyMethod        string   `json:"safety_method"`
	ServiceLevelPct     float64  `json:"service_level_pct"`
	FixedSafetyUnits    *int     `json:"fixed_safety_units,omitempty"`
	DaysOfSupplySafety  *int     `json:"days_of_supply_safety,omitempty"`
	LeadTimeDays        *int     `json:"lead_time_days,omitempty"`
	LeadTimeStdDays     *float64 `json:"lead_time_std_days,omitempty"`
	ForecastMethod      string   `json:"forecast_method,omitempty"`
}

// ProcureReplenishmentItem represents a recommendation handed off to PROViO Procure (Section 10 & 14).
type ProcureReplenishmentItem struct {
	ID                    string     `json:"id"`
	RequestID             string     `json:"request_id"`
	RequestCode           string     `json:"request_code"`
	RecommendationCode    string     `json:"recommendation_code"`
	ProductID             string     `json:"product_id"`
	VariantID             string     `json:"variant_id"`
	ParentSKU             string     `json:"parent_sku"`
	SKU                   string     `json:"sku"`
	ProductName           string     `json:"product_name"`
	VariantName           string     `json:"variant_name"`
	ImageURL              string     `json:"image_url"`
	StoreID               string     `json:"store_id,omitempty"`
	StoreName             string     `json:"store_name"`
	WarehouseID           string     `json:"warehouse_id,omitempty"`
	WarehouseName         string     `json:"warehouse_name"`
	SupplierID            string     `json:"supplier_id,omitempty"`
	SupplierName          string     `json:"supplier_name"`
	SupplierLeadTimeDays  int        `json:"supplier_lead_time_days"`
	AvailableStock        int        `json:"available_stock"`
	IncomingStock         int        `json:"incoming_stock"`
	SafetyStock           int        `json:"safety_stock"`
	ReorderPoint          int        `json:"reorder_point"`
	ForecastDailyDemand   float64    `json:"forecast_daily_demand"`
	TargetHorizonDays     int        `json:"target_horizon_days"`
	RecommendedQty        int        `json:"recommended_qty"`
	EstimatedUnitCost     float64    `json:"estimated_unit_cost"`
	UnitProfit            *float64   `json:"unit_profit"`
	MarginPct             *float64   `json:"margin_pct"`
	ReturnOnHPPPct        *float64   `json:"return_on_hpp_pct"`
	ProfitImpact          *float64   `json:"profit_impact"`
	ProfitPriority        string     `json:"profit_priority"`
	RequiredPurchaseDate  string     `json:"required_purchase_date"`
	EstimatedStockoutDate string     `json:"estimated_stockout_date,omitempty"`
	Status                string     `json:"status"`
	PONumber              string     `json:"po_number,omitempty"`
	RejectedReason        string     `json:"rejected_reason,omitempty"`
	RejectedAt            *time.Time `json:"rejected_at,omitempty"`
	CreatedByEmail        string     `json:"created_by_email,omitempty"`
	Notes                 string     `json:"notes"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

// ProcureReplenishmentRequest summarizes one submission batch from Demand Engine (1 request = 1 row)
// along with its full SKU list for popup inspection, multi-select PO creation, or rejection.
type ProcureReplenishmentRequest struct {
	RequestID            string                     `json:"request_id"`
	RequestCode          string                     `json:"request_code"`
	Status               string                     `json:"status"`
	SKUCount             int                        `json:"sku_count"`
	ProductCount         int                        `json:"product_count"`
	PrimaryProductName   string                     `json:"primary_product_name"`
	StoreID              string                     `json:"store_id,omitempty"`
	StoreName            string                     `json:"store_name"`
	WarehouseID          string                     `json:"warehouse_id,omitempty"`
	WarehouseName        string                     `json:"warehouse_name"`
	SupplierID           string                     `json:"supplier_id,omitempty"`
	SupplierName         string                     `json:"supplier_name"`
	MaxLeadTimeDays      int                        `json:"max_lead_time_days"`
	TargetHorizonDays    int                        `json:"target_horizon_days"`
	TotalAvailableStock  int                        `json:"total_available_stock"`
	TotalReorderPoint    int                        `json:"total_reorder_point"`
	TotalRecommendedQty  int                        `json:"total_recommended_qty"`
	TotalEstimatedAmount float64                    `json:"total_estimated_amount"`
	ProfitImpact         *float64                   `json:"profit_impact"`
	ProfitPriority       string                     `json:"profit_priority"`
	HighPrioritySKUs     int                        `json:"high_priority_skus"`
	UnknownProfitSKUs    int                        `json:"unknown_profit_skus"`
	EarliestRequiredDate string                     `json:"earliest_required_date"`
	PONumber             string                     `json:"po_number,omitempty"`
	RejectedReason       string                     `json:"rejected_reason,omitempty"`
	RejectedAt           *time.Time                 `json:"rejected_at,omitempty"`
	Notes                string                     `json:"notes"`
	CreatedByEmail       string                     `json:"created_by_email,omitempty"`
	CreatedAt            time.Time                  `json:"created_at"`
	UpdatedAt            time.Time                  `json:"updated_at"`
	Items                []ProcureReplenishmentItem `json:"items"`
}

// AccuracySummary aggregates MAE, RMSE, WAPE, Forecast Bias & Accuracy across a dimension.
type AccuracySummary struct {
	Dimension          string  `json:"dimension"`
	Key                string  `json:"key"`
	Label              string  `json:"label"`
	SKUCount           int     `json:"sku_count"`
	ActualUnits        int     `json:"actual_units"`
	ForecastUnits      int     `json:"forecast_units"`
	MAE                float64 `json:"mae"`
	RMSE               float64 `json:"rmse"`
	WAPE               float64 `json:"wape"`
	ForecastBiasPct    float64 `json:"forecast_bias_pct"`
	ForecastAccuracyPct float64 `json:"forecast_accuracy_pct"`
	BiasDirection      string  `json:"bias_direction"`
}

// FilterOptions provides real dropdown choices for Stores, Warehouses, Categories & Marketplaces.
type FilterOptions struct {
	Stores       []OptionItem `json:"stores"`
	Warehouses   []OptionItem `json:"warehouses"`
	Categories   []string     `json:"categories"`
	Marketplaces []string     `json:"marketplaces"`
}

type OptionItem struct {
	ID    string `json:"id"`
	Code  string `json:"code"`
	Label string `json:"label"`
}

// DemandEngineReport is the unified payload powering Demand Overview & sub-modules.
type DemandEngineReport struct {
	AnalysisPeriod          string                     `json:"analysis_period"`
	PeriodDays              int                        `json:"period_days"`
	HorizonDays             int                        `json:"horizon_days"`
	GeneratedAt             time.Time                  `json:"generated_at"`
	Sources                 []SourceFreshness          `json:"sources"`
	Settings                DemandSettings             `json:"settings"`
	FilterOptions           FilterOptions              `json:"filter_options"`
	KPIs                    []KPIMetric                `json:"kpis"`
	DailyTrend              []DailyDemandPoint         `json:"daily_trend"`
	ByMarketplace           []DimensionBreakdown       `json:"by_marketplace"`
	ByStore                 []DimensionBreakdown       `json:"by_store"`
	ByCategory              []DimensionBreakdown       `json:"by_category"`
	CoverageDistribution    []DimensionBreakdown       `json:"coverage_distribution"`
	TopIncreasing           []SKUDemandProfile         `json:"top_increasing"`
	TopDecreasing           []SKUDemandProfile         `json:"top_decreasing"`
	SKUs                    []SKUDemandProfile         `json:"skus"`
	CampaignPaidVelocity    []CampaignPaidVelocityRow  `json:"campaign_paid_velocity"`
	Alerts                  []DemandAlertItem          `json:"alerts"`
	AccuracyOverall         AccuracySummary            `json:"accuracy_overall"`
	AccuracyByStore         []AccuracySummary          `json:"accuracy_by_store"`
	AccuracyByMarketplace   []AccuracySummary          `json:"accuracy_by_marketplace"`
	AccuracyByHorizon       []AccuracySummary          `json:"accuracy_by_horizon"`
	ReplenishmentQueue      []ProcureReplenishmentItem `json:"replenishment_queue"`
}
