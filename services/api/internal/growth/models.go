// Package growth implements PROViO Growth — Multi-Source AI Ads Automation,
// Profit Optimization Intelligence, Human-in-the-Loop Approval Center, Policy
// Validation, Execution Service, and Performance Evaluation.
//
// Core principle:
//
//	AI analyzes -> AI recommends -> Human approves -> System executes -> PROViO measures.
package growth

import "time"

// Source module constants enforcing explicit data ownership (Section 3 & 4).
const (
	SourceInsight   = "PROVIO_INSIGHT"
	SourceProcure   = "PROVIO_PROCURE"
	SourceSentrix   = "PROVIO_SENTRIX"
	SourceShopeeAds = "SHOPEE_ADS"
)

// Recommendation types (Section 6).
const (
	RecIncreaseBudget           = "INCREASE_BUDGET"
	RecDecreaseBudget           = "DECREASE_BUDGET"
	RecPauseCampaign            = "PAUSE_CAMPAIGN"
	RecInventoryClearance       = "INVENTORY_CLEARANCE_CAMPAIGN"
	RecHighMarginPrioritization = "HIGH_MARGIN_PRIORITIZATION"
	RecProcurementCostAlert     = "PROCUREMENT_COST_ALERT"
	RecStockAwareOptimization   = "STOCK_AWARE_OPTIMIZATION"
)

// SourceMetadata carries data provenance, freshness, version, and availability
// for every adapter response (Section 4 & 8).
type SourceMetadata struct {
	SourceModule    string     `json:"source_module"`
	SnapshotID      string     `json:"snapshot_id"`
	DataVersion     string     `json:"data_version"`
	AnalysisPeriod  string     `json:"analysis_period"`
	Available       bool       `json:"available"`
	Freshness       string     `json:"freshness"` // FRESH | AGING | STALE | UNAVAILABLE
	CompletenessPct float64    `json:"completeness_pct"`
	LastUpdated     *time.Time `json:"last_updated,omitempty"`
	Notes           string     `json:"notes,omitempty"`
}

// AdapterHealth summarizes live connectivity and freshness of one source adapter.
type AdapterHealth struct {
	AdapterName     string     `json:"adapter_name"`
	SourceModule    string     `json:"source_module"`
	Connected       bool       `json:"connected"`
	Freshness       string     `json:"freshness"`
	CompletenessPct float64    `json:"completeness_pct"`
	RecordCount     int        `json:"record_count"`
	LatencyMs       int64      `json:"latency_ms"`
	DataVersion     string     `json:"data_version"`
	LastUpdated     *time.Time `json:"last_updated,omitempty"`
	Detail          string     `json:"detail"`
}

// InsightCampaignIntel is owned exclusively by PROViO Insight (Section 2A & 3).
type InsightCampaignIntel struct {
	Meta               SourceMetadata `json:"meta"`
	ExternalCampaignID int64          `json:"external_campaign_id"`
	ChannelAccountID   string         `json:"channel_account_id"`
	AdSpend            float64        `json:"ad_spend"`
	AdRevenue          float64        `json:"ad_revenue"`
	Impressions        int64          `json:"impressions"`
	Clicks             int64          `json:"clicks"`
	CTR                float64        `json:"ctr"`
	CPC                float64        `json:"cpc"`
	AdOrders           int            `json:"ad_orders"`
	AdItemsSold        int            `json:"ad_items_sold"`
	ConversionRate     float64        `json:"conversion_rate"`
	ROAS               float64        `json:"roas"`
	ACOS               float64        `json:"acos"`
	ActiveDays         int            `json:"active_days"`
	Recent7dSpend      float64        `json:"recent_7d_spend"`
	Recent7dRevenue    float64        `json:"recent_7d_revenue"`
	Prev7dSpend        float64        `json:"prev_7d_spend"`
	Prev7dRevenue      float64        `json:"prev_7d_revenue"`

	// Product & Store Sales/Profit Analytics from PROViO Insight fact_order_lines
	ProductGrossSales      float64 `json:"product_gross_sales"`
	ProductNetSales        float64 `json:"product_net_sales"`
	ProductTotalOrders     int     `json:"product_total_orders"`
	ProductConfirmedOrders int     `json:"product_confirmed_orders"`
	ProductCancelledOrders int     `json:"product_cancelled_orders"`
	ProductReturnedOrders  int     `json:"product_returned_orders"`
	ProductUnitsSold       int     `json:"product_units_sold"`
	ProductSettledEscrow   float64 `json:"product_settled_escrow"`
	AverageOrderValue      float64 `json:"average_order_value"`
	EffectivePlatformFeePct float64 `json:"effective_platform_fee_pct"`
	SalesTrendPct          float64 `json:"sales_trend_pct"` // + means growing demand

	// Derived Profit Metrics using Insight's revenue & fee structure + Procure final HPP
	SellingPrice          float64 `json:"selling_price"`
	GrossProfit           float64 `json:"gross_profit"`
	ContributionProfit    float64 `json:"contribution_profit"`
	ContributionMarginPct float64 `json:"contribution_margin_pct"`
	ActualAdProfit        float64 `json:"actual_ad_profit"`
	NetProfit             float64 `json:"net_profit"`
	ProfitMarginPct       float64 `json:"profit_margin_pct"`
	BreakevenROAS         float64 `json:"breakeven_roas"`
	AdvertisingROI        float64 `json:"advertising_roi"`
}

// ProcureProductIntel is owned exclusively by PROViO Procure (Section 2B & 3).
type ProcureProductIntel struct {
	Meta                 SourceMetadata `json:"meta"`
	ProductID            string         `json:"product_id"`
	VariantID            string         `json:"variant_id"`
	SKU                  string         `json:"sku"`
	FinalHPP             float64        `json:"final_hpp"`
	CostMethod           string         `json:"cost_method"`
	CostSource           string         `json:"cost_source"`
	LastPurchasePrice    float64        `json:"last_purchase_price"`
	LastLandedUnitCost   float64        `json:"last_landed_unit_cost"`
	ImportShippingCost   float64        `json:"import_shipping_cost"`
	LocalShippingCost    float64        `json:"local_shipping_cost"`
	CustomsAndImportFees float64        `json:"customs_and_import_fees"`
	SupplierName         string         `json:"supplier_name"`
	LeadTimeDays         int            `json:"lead_time_days"`
	PreviousHPP          float64        `json:"previous_hpp"`
	HPPChangePct         float64        `json:"hpp_change_pct"` // + means HPP increased
	ReceiptCount         int            `json:"receipt_count"`
}

// SentrixInventoryIntel is owned exclusively by PROViO Sentrix (Section 2C & 3).
// IncomingStock is NEVER added to AvailableStock.
type SentrixInventoryIntel struct {
	Meta              SourceMetadata `json:"meta"`
	ProductID         string         `json:"product_id"`
	VariantID         string         `json:"variant_id"`
	SKU               string         `json:"sku"`
	ProductName       string         `json:"product_name"`
	Category          string         `json:"category"`
	WarehouseCount    int            `json:"warehouse_count"`
	OnHandStock       int            `json:"on_hand_stock"`
	AvailableStock    int            `json:"available_stock"`
	ReservedStock     int            `json:"reserved_stock"`
	CommittedStock30d int            `json:"committed_stock_30d"`
	IncomingStock     int            `json:"incoming_stock"`
	DamagedLocked     int            `json:"damaged_locked"`
	SafetyStock       int            `json:"safety_stock"`
	ReorderPoint      int            `json:"reorder_point"`
	Adjustments30d    int            `json:"adjustments_30d"`
	DailySalesVelocity float64       `json:"daily_sales_velocity"`
	InventoryTurnover float64        `json:"inventory_turnover"`
	DaysOfInventory   float64        `json:"days_of_inventory"`
	StockCoverageDays float64        `json:"stock_coverage_days"`
	ReorderStatus     string         `json:"reorder_status"` // HEALTHY | LOW_STOCK | OUT_OF_STOCK | OVERSTOCK
	LowStockAlert     bool           `json:"low_stock_alert"`
	OutOfStockAlert   bool           `json:"out_of_stock_alert"`
	OverstockAlert    bool           `json:"overstock_alert"`
}

// UnifiedIntelligenceContext merges all 4 sources strictly by exact IDs (Section 4).
type UnifiedIntelligenceContext struct {
	MerchantID         string                `json:"merchant_id"`
	SellerStoreID      string                `json:"seller_store_id"`
	StoreCode          string                `json:"store_code"`
	StoreName          string                `json:"store_name"`
	ChannelAccountID   string                `json:"channel_account_id"`
	ShopName           string                `json:"shop_name"`
	CampaignUUID       string                `json:"campaign_uuid"`
	ExternalCampaignID int64                 `json:"external_campaign_id"`
	CampaignName       string                `json:"campaign_name"`
	CampaignStatus     string                `json:"campaign_status"`
	AdType             string                `json:"ad_type"`
	Placement          string                `json:"placement"`
	BiddingMode        string                `json:"bidding_mode"`
	CurrentDailyBudget float64               `json:"current_daily_budget"`
	TargetROAS         float64               `json:"target_roas"`
	ExternalItemID     string                `json:"external_item_id"`
	ProductID          string                `json:"product_id"`
	VariantID          string                `json:"variant_id"`
	SKU                string                `json:"sku"`
	MappingStatus      string                `json:"mapping_status"`
	AnalysisPeriod     string                `json:"analysis_period"`
	PeriodDays         int                   `json:"period_days"`
	Insight            InsightCampaignIntel  `json:"insight"`
	Procure            ProcureProductIntel   `json:"procure"`
	Sentrix            SentrixInventoryIntel `json:"sentrix"`
	CompletenessPct    float64               `json:"completeness_pct"`
	FreshnessStatus    string                `json:"freshness_status"`
}

// AutomationRule represents configurable thresholds per Seller/Store/Campaign/Product (Section 10).
type AutomationRule struct {
	ID                            string    `json:"id"`
	MerchantID                    string    `json:"merchant_id"`
	ScopeType                     string    `json:"scope_type"`
	ScopeID                       string    `json:"scope_id,omitempty"`
	ScopeLabel                    string    `json:"scope_label,omitempty"`
	RuleName                      string    `json:"rule_name"`
	MinROAS                       float64   `json:"min_roas"`
	TargetROAS                    float64   `json:"target_roas"`
	MinProfitMarginPct            float64   `json:"min_profit_margin_pct"`
	MaxAdSpend                    float64   `json:"max_ad_spend"`
	MaxBudgetIncreasePct          float64   `json:"max_budget_increase_pct"`
	MaxBudgetDecreasePct          float64   `json:"max_budget_decrease_pct"`
	MinAvailableStock             int       `json:"min_available_stock"`
	MaxStockCoverageDays          int       `json:"max_stock_coverage_days"`
	MaxDailyBudget                float64   `json:"max_daily_budget"`
	MinDataConfidencePct          float64   `json:"min_data_confidence_pct"`
	RecommendationExpirationHours int       `json:"recommendation_expiration_hours"`
	ApprovalMode                  string    `json:"approval_mode"`
	IsActive                      bool      `json:"is_active"`
	UpdatedAt                     time.Time `json:"updated_at"`
}

// AutomationPolicy represents tenant-wide safety guardrails (Section 10 & 11).
type AutomationPolicy struct {
	ID                             string    `json:"id"`
	MerchantID                     string    `json:"merchant_id"`
	RequireHumanApproval           bool      `json:"require_human_approval"`
	BlockOnZeroAvailableStock      bool      `json:"block_on_zero_available_stock"`
	ExcludeIncomingFromAvailable   bool      `json:"exclude_incoming_from_available"`
	RevalidateBeforeExecution      bool      `json:"revalidate_before_execution"`
	HPPSpikeAlertThresholdPct      float64   `json:"hpp_spike_alert_threshold_pct"`
	StockDropRevalidationPct       float64   `json:"stock_drop_revalidation_pct"`
	MaxDataStalenessHours          int       `json:"max_data_staleness_hours"`
	ClearanceMinPostPromoMarginPct float64   `json:"clearance_min_post_promo_margin_pct"`
	PublishEvaluationToInsight     bool      `json:"publish_evaluation_to_insight"`
	UpdatedAt                      time.Time `json:"updated_at"`
}

// EvidenceItem is one transparent evidence metric attached to a recommendation (Section 8).
type EvidenceItem struct {
	ID               string     `json:"id"`
	SourceModule     string     `json:"source_module"`
	MetricKey        string     `json:"metric_key"`
	MetricLabel      string     `json:"metric_label"`
	MetricValue      string     `json:"metric_value"`
	NumericValue     *float64   `json:"numeric_value,omitempty"`
	Unit             string     `json:"unit"`
	Availability     string     `json:"availability"`
	SourceSnapshotID string     `json:"source_snapshot_id"`
	DataFreshness    string     `json:"data_freshness"`
	AnalysisPeriod   string     `json:"analysis_period"`
	SourceUpdatedAt  *time.Time `json:"source_updated_at,omitempty"`
}

// RecommendationAction is the structured mutation payload (Section 8 & 11).
type RecommendationAction struct {
	ID             string         `json:"id"`
	OperationCode  string         `json:"operation_code"`
	TargetEntity   string         `json:"target_entity"`
	TargetID       string         `json:"target_id"`
	CurrentConfig  map[string]any `json:"current_config"`
	ProposedConfig map[string]any `json:"proposed_config"`
	GuardrailNotes string         `json:"guardrail_notes"`
}

// Recommendation is the full AI recommendation record & detail view (Section 6 & 8).
type Recommendation struct {
	ID                     string                 `json:"id"`
	RecommendationCode     string                 `json:"recommendation_code"`
	MerchantID             string                 `json:"merchant_id"`
	SellerStoreID          string                 `json:"seller_store_id"`
	StoreName              string                 `json:"store_name"`
	StoreCode              string                 `json:"store_code"`
	CampaignID             string                 `json:"campaign_id"`
	ExternalCampaignID     int64                  `json:"external_campaign_id"`
	CampaignName           string                 `json:"campaign_name"`
	CampaignStatus         string                 `json:"campaign_status"`
	ProductID              string                 `json:"product_id,omitempty"`
	VariantID              string                 `json:"variant_id,omitempty"`
	SKU                    string                 `json:"sku,omitempty"`
	ProductName            string                 `json:"product_name,omitempty"`
	IntelligenceSnapshotID string                 `json:"intelligence_snapshot_id"`
	InsightSnapshotID      string                 `json:"insight_snapshot_id"`
	ProcureSnapshotID      string                 `json:"procure_snapshot_id,omitempty"`
	SentricSnapshotID      string                 `json:"sentric_snapshot_id,omitempty"`
	DataFreshness          string                 `json:"data_freshness"`
	CompletenessPct        float64                `json:"completeness_pct"`
	RecommendationType     string                 `json:"recommendation_type"`
	ActionType             string                 `json:"action_type"`
	Priority               string                 `json:"priority"`
	RiskLevel              string                 `json:"risk_level"`
	ConfidencePct          float64                `json:"confidence_pct"`
	Status                 string                 `json:"status"`
	ApprovalRequestID      string                 `json:"approval_request_id,omitempty"`
	ApprovalStatus         string                 `json:"approval_status,omitempty"`
	InsightUsed            bool                   `json:"insight_used"`
	ProcureUsed            bool                   `json:"procure_used"`
	SentricUsed            bool                   `json:"sentric_used"`
	CurrentDailyBudget     float64                `json:"current_daily_budget"`
	ProposedDailyBudget    float64                `json:"proposed_daily_budget"`
	BudgetDeltaPct         float64                `json:"budget_delta_pct"`
	ExpectedAdSpend        float64                `json:"expected_ad_spend"`
	ExpectedRevenue        float64                `json:"expected_revenue"`
	ExpectedAdProfit       float64                `json:"expected_ad_profit"`
	ExpectedProfitDelta    float64                `json:"expected_profit_delta"`
	BreakevenROAS          *float64               `json:"breakeven_roas,omitempty"`
	ActualROAS             *float64               `json:"actual_roas,omitempty"`
	BusinessProblem        string                 `json:"business_problem"`
	RootCause              string                 `json:"root_cause"`
	Opportunity            string                 `json:"opportunity"`
	ProposedAction         string                 `json:"proposed_action"`
	ExpectedImpact         string                 `json:"expected_impact"`
	RiskAssessment         string                 `json:"risk_assessment"`
	AnalysisPeriod         string                 `json:"analysis_period"`
	ExpiresAt              time.Time              `json:"expires_at"`
	CreatedAt              time.Time              `json:"created_at"`
	Evidence               []EvidenceItem         `json:"evidence,omitempty"`
	Actions                []RecommendationAction `json:"actions,omitempty"`
}

// CampaignRow represents a Shopee Ads campaign enriched with multi-source intelligence.
type CampaignRow struct {
	ID                    string   `json:"id"`
	ExternalCampaignID    int64    `json:"external_campaign_id"`
	SellerStoreID         string   `json:"seller_store_id"`
	StoreCode             string   `json:"store_code"`
	StoreName             string   `json:"store_name"`
	ShopName              string   `json:"shop_name"`
	CampaignName          string   `json:"campaign_name"`
	AdType                string   `json:"ad_type"`
	Status                string   `json:"status"`
	Placement             string   `json:"placement"`
	BiddingMode           string   `json:"bidding_mode"`
	DailyBudget           float64  `json:"daily_budget"`
	TargetROAS            float64  `json:"target_roas"`
	MappingStatus         string   `json:"mapping_status"`
	SKU                   string   `json:"sku"`
	ProductName           string   `json:"product_name"`
	AdSpend               float64  `json:"ad_spend"`
	AdRevenue             float64  `json:"ad_revenue"`
	Impressions           int64    `json:"impressions"`
	Clicks                int64    `json:"clicks"`
	CTR                   float64  `json:"ctr"`
	CPC                   float64  `json:"cpc"`
	Orders                int      `json:"orders"`
	ConversionRate        float64  `json:"conversion_rate"`
	ROAS                  float64  `json:"roas"`
	BreakevenROAS         float64  `json:"breakeven_roas"`
	FinalHPP              float64  `json:"final_hpp"`
	SellingPrice          float64  `json:"selling_price"`
	ContributionMarginPct float64  `json:"contribution_margin_pct"`
	ActualAdProfit        float64  `json:"actual_ad_profit"`
	AvailableStock        int      `json:"available_stock"`
	ReservedStock         int      `json:"reserved_stock"`
	IncomingStock         int      `json:"incoming_stock"`
	DaysOfInventory       float64  `json:"days_of_inventory"`
	ReorderStatus         string   `json:"reorder_status"`
	ActiveRecommendation  string   `json:"active_recommendation,omitempty"`
	ProcureAvailable      bool     `json:"procure_available"`
	SentrixAvailable      bool     `json:"sentrix_available"`
}

// ProfitOptimizationInput parameterizes the constrained Profit Optimization simulator (Section 7).
type ProfitOptimizationInput struct {
	StoreID               string  `json:"store_id"`
	PeriodDays            int     `json:"period_days"`
	TotalDailyBudget      float64 `json:"total_daily_budget"`
	HorizonDays           int     `json:"horizon_days"`
	MinProfitMarginPct    float64 `json:"min_profit_margin_pct"`
	MinROAS               float64 `json:"min_roas"`
	MaxStockCoverageDays  float64 `json:"max_stock_coverage_days"`
	SimulatedHPPDeltaPct  float64 `json:"simulated_hpp_delta_pct"`
}

// CampaignAllocationSim is one campaign's simulated allocation under Profit Optimization.
type CampaignAllocationSim struct {
	CampaignID              string  `json:"campaign_id"`
	ExternalCampaignID      int64   `json:"external_campaign_id"`
	CampaignName            string  `json:"campaign_name"`
	StoreName               string  `json:"store_name"`
	SKU                     string  `json:"sku"`
	ProductName             string  `json:"product_name"`
	Decision                string  `json:"decision"` // SCALE_UP | MAINTAIN | REDUCE | PAUSE | STOCK_CAPPED
	DecisionReason          string  `json:"decision_reason"`
	CurrentDailyBudget      float64 `json:"current_daily_budget"`
	RecommendedDailyBudget  float64 `json:"recommended_daily_budget"`
	BudgetChangePct         float64 `json:"budget_change_pct"`
	CurrentPeriodSpend      float64 `json:"current_period_spend"`
	ExpectedAdSpend         float64 `json:"expected_ad_spend"`
	ExpectedRevenue         float64 `json:"expected_revenue"`
	ExpectedAdProfit        float64 `json:"expected_ad_profit"`
	CurrentAdProfit         float64 `json:"current_ad_profit"`
	ProfitLift              float64 `json:"profit_lift"`
	HistoricalROAS          float64 `json:"historical_roas"`
	BreakevenROAS           float64 `json:"breakeven_roas"`
	ContributionMarginPct   float64 `json:"contribution_margin_pct"`
	FinalHPP                float64 `json:"final_hpp"`
	AvailableStock          int     `json:"available_stock"`
	IncomingStock           int     `json:"incoming_stock"`
	InventoryRequiredUnits  int     `json:"inventory_required_units"`
	LostSalesUnitsFromStock int     `json:"lost_sales_units_from_stock"`
	LostProfitFromStock     float64 `json:"lost_profit_from_stock"`
	ConfidencePct           float64 `json:"confidence_pct"`
	RiskLevel               string  `json:"risk_level"`

	Action OptimizationAction `json:"action"`
}

// ProfitOptimizationResult returns portfolio summary + per-campaign optimal allocation.
type ProfitOptimizationResult struct {
	AnalysisPeriod          string                  `json:"analysis_period"`
	HorizonDays             int                     `json:"horizon_days"`
	DailyBudgetLimit        float64                 `json:"daily_budget_limit"`
	TotalBudgetLimit        float64                 `json:"total_budget_limit"`
	CurrentDailyBudgetSum   float64                 `json:"current_daily_budget_sum"`
	RecommendedDailySum     float64                 `json:"recommended_daily_sum"`
	CurrentExpectedSpend    float64                 `json:"current_expected_spend"`
	ExpectedAdSpend         float64                 `json:"expected_ad_spend"`
	CurrentExpectedRevenue  float64                 `json:"current_expected_revenue"`
	ExpectedRevenue         float64                 `json:"expected_revenue"`
	CurrentExpectedProfit   float64                 `json:"current_expected_profit"`
	ExpectedAdProfit        float64                 `json:"expected_ad_profit"`
	NetProfitUplift         float64                 `json:"net_profit_uplift"`
	TotalInventoryRequired  int                     `json:"total_inventory_required"`
	TotalLostProfitStockCap float64                 `json:"total_lost_profit_stock_cap"`
	ProfitableCampaigns     int                     `json:"profitable_campaigns"`
	LossMakingCampaigns     int                     `json:"loss_making_campaigns"`
	StockCappedCampaigns    int                     `json:"stock_capped_campaigns"`
	PortfolioRiskLevel      string                  `json:"portfolio_risk_level"`
	Allocations             []CampaignAllocationSim `json:"allocations"`
}

// ApprovalHistoryEntry is one immutable audit step on an Approval Request.
type ApprovalHistoryEntry struct {
	ID          string    `json:"id"`
	Action      string    `json:"action"`
	FromStatus  string    `json:"from_status"`
	ToStatus    string    `json:"to_status"`
	ActorEmail  string    `json:"actor_email"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"created_at"`
}

// ApprovalItem is the 10-part Approval Center detail object (Section 9).
type ApprovalItem struct {
	ID                    string                 `json:"id"`
	RecommendationID      string                 `json:"recommendation_id"`
	Status                string                 `json:"status"`
	Priority              string                 `json:"priority"`
	RiskLevel             string                 `json:"risk_level"`
	EstimatedProfitImpact float64                `json:"estimated_profit_impact"`
	InventoryImpact       string                 `json:"inventory_impact"`
	RiskAssessment        string                 `json:"risk_assessment"`
	RevalidationRequired  bool                   `json:"revalidation_required"`
	RevalidationReason    string                 `json:"revalidation_reason"`
	LastRevalidatedAt     *time.Time             `json:"last_revalidated_at,omitempty"`
	DecisionNote          string                 `json:"decision_note"`
	DecidedByEmail        string                 `json:"decided_by_email,omitempty"`
	DecidedAt             *time.Time             `json:"decided_at,omitempty"`
	ExpiresAt             time.Time              `json:"expires_at"`
	CreatedAt             time.Time              `json:"created_at"`
	Recommendation        Recommendation         `json:"recommendation"`
	History               []ApprovalHistoryEntry `json:"history"`
}

// ExecutionLogStep represents one of the 12 Execution Service pipeline steps (Section 11).
type ExecutionLogStep struct {
	StepNo   int            `json:"step_no"`
	StepCode string         `json:"step_code"`
	Status   string         `json:"status"`
	Detail   string         `json:"detail"`
	Metadata map[string]any `json:"metadata,omitempty"`
	LoggedAt time.Time      `json:"logged_at"`
}

// PerformanceEvaluation compares business metrics pre- vs post-execution (Section 12).
type PerformanceEvaluation struct {
	ID                      string     `json:"id"`
	ExecutionJobID          string     `json:"execution_job_id"`
	RecommendationID        string     `json:"recommendation_id"`
	CampaignName            string     `json:"campaign_name"`
	SKU                     string     `json:"sku"`
	EvaluationWindow        string     `json:"evaluation_window"`
	AdProfitBefore          float64    `json:"ad_profit_before"`
	AdProfitAfter           float64    `json:"ad_profit_after"`
	AdProfitImprovement     float64    `json:"ad_profit_improvement"`
	ROASBefore              float64    `json:"roas_before"`
	ROASAfter               float64    `json:"roas_after"`
	ROASImprovement         float64    `json:"roas_improvement"`
	AdSpendBefore           float64    `json:"ad_spend_before"`
	AdSpendAfter            float64    `json:"ad_spend_after"`
	RevenueBefore           float64    `json:"revenue_before"`
	RevenueAfter            float64    `json:"revenue_after"`
	InventoryTurnoverBefore float64    `json:"inventory_turnover_before"`
	InventoryTurnoverAfter  float64    `json:"inventory_turnover_after"`
	StockAvailableAfter     int        `json:"stock_available_after"`
	BudgetUtilizationPct    float64    `json:"budget_utilization_pct"`
	OutcomeVerdict          string     `json:"outcome_verdict"`
	SyncedToInsightAt       *time.Time `json:"synced_to_insight_at,omitempty"`
	EvaluatedAt             time.Time  `json:"evaluated_at"`
}

// ExecutionJobItem combines an execution job, its 12-step log, and its evaluation.
type ExecutionJobItem struct {
	ID                 string                 `json:"id"`
	RecommendationID   string                 `json:"recommendation_id"`
	RecommendationCode string                 `json:"recommendation_code"`
	RecommendationType string                 `json:"recommendation_type"`
	ApprovalRequestID  string                 `json:"approval_request_id"`
	CampaignID         string                 `json:"campaign_id"`
	ExternalCampaignID int64                  `json:"external_campaign_id"`
	CampaignName       string                 `json:"campaign_name"`
	StoreName          string                 `json:"store_name"`
	SKU                string                 `json:"sku"`
	OperationCode      string                 `json:"operation_code"`
	Status             string                 `json:"status"`
	RevalidationPassed bool                   `json:"revalidation_passed"`
	RequestPayload     map[string]any         `json:"request_payload"`
	APIResponse        map[string]any         `json:"api_response"`
	FailureReason      string                 `json:"failure_reason"`
	ManualInstructions string                 `json:"manual_instructions"`
	ExecutedByEmail    string                 `json:"executed_by_email,omitempty"`
	StartedAt          time.Time              `json:"started_at"`
	FinishedAt         *time.Time             `json:"finished_at,omitempty"`
	Logs               []ExecutionLogStep     `json:"logs"`
	Evaluation         *PerformanceEvaluation `json:"evaluation,omitempty"`
}

// OverviewDashboard aggregates top-level KPIs and charts for /growth (Section 15).
type OverviewDashboard struct {
	AnalysisPeriod          string                 `json:"analysis_period"`
	PeriodDays              int                    `json:"period_days"`
	TotalCampaigns          int                    `json:"total_campaigns"`
	OngoingCampaigns        int                    `json:"ongoing_campaigns"`
	MappedCampaigns         int                    `json:"mapped_campaigns"`
	AdSpend                 float64                `json:"ad_spend"`
	AdRevenue               float64                `json:"ad_revenue"`
	BlendedROAS             float64                `json:"blended_roas"`
	ActualAdvertisingProfit float64                `json:"actual_advertising_profit"`
	PotentialProfitUplift   float64                `json:"potential_profit_uplift"`
	PendingApprovals        int                    `json:"pending_approvals"`
	ExecutedActions         int                    `json:"executed_actions"`
	StockRiskCampaigns      int                    `json:"stock_risk_campaigns"`
	HPPSpikeAlerts          int                    `json:"hpp_spike_alerts"`
	LossMakingCampaigns     int                    `json:"loss_making_campaigns"`
	Adapters                []AdapterHealth        `json:"adapters"`
	DailyTrend              []DailyAdsProfitPoint  `json:"daily_trend"`
	ByRecommendationType    map[string]int         `json:"by_recommendation_type"`
	TopRecommendations      []Recommendation       `json:"top_recommendations"`
	RecentEvaluations       []PerformanceEvaluation `json:"recent_evaluations"`
}

// DailyAdsProfitPoint plots daily Ad Spend, Ad Revenue, and Estimated Ad Profit.
type DailyAdsProfitPoint struct {
	Date           string  `json:"date"`
	AdSpend        float64 `json:"ad_spend"`
	AdRevenue      float64 `json:"ad_revenue"`
	EstimatedProfit float64 `json:"estimated_profit"`
	Orders         int     `json:"orders"`
	ROAS           float64 `json:"roas"`
}

// AdsAccountStatus summarizes connected Shopee Ads accounts & stores for /growth/settings.
type AdsAccountStatus struct {
	ID               string     `json:"id"`
	StoreID          string     `json:"store_id"`
	StoreCode        string     `json:"store_code"`
	StoreName        string     `json:"store_name"`
	ChannelAccountID string     `json:"channel_account_id"`
	ExternalShopID   string     `json:"external_shop_id"`
	ShopName         string     `json:"shop_name"`
	AdsCreditBalance *float64   `json:"ads_credit_balance,omitempty"`
	APIReadReady     bool       `json:"api_read_ready"`
	APIWriteReady    bool       `json:"api_write_ready"`
	PermissionDenied bool       `json:"permission_denied"`
	ConnectionStatus string     `json:"connection_status"`
	CampaignCount    int        `json:"campaign_count"`
	LastSyncedAt     *time.Time `json:"last_synced_at,omitempty"`
	LastError        string     `json:"last_error,omitempty"`
}

// AuditLogItem represents one immutable row from growth.ads_audit_logs.
type AuditLogItem struct {
	ID            string         `json:"id"`
	Action        string         `json:"action"`
	EntityType    string         `json:"entity_type"`
	EntityID      string         `json:"entity_id"`
	ActorType     string         `json:"actor_type"`
	ActorEmail    string         `json:"actor_email"`
	SourceModules []string       `json:"source_modules"`
	BeforeState   map[string]any `json:"before_state"`
	AfterState    map[string]any `json:"after_state"`
	CreatedAt     time.Time      `json:"created_at"`
}

// ============================================================================
// Campaign Review & Recovery Task List + Marketing Funnel Diagnostics
// ============================================================================

// FunnelMetricItem represents one metric in the 4-stage Marketing & Profit Funnel.
type FunnelMetricItem struct {
	Code           string  `json:"code"`
	Name           string  `json:"name"`
	Stage          string  `json:"stage"`           // VISIBILITY | TRAFFIC_APPEAL | CONVERSION | PROFITABILITY
	Role           string  `json:"role"`            // Fungsi bisnis metrik
	Formula        string  `json:"formula"`         // Rumus perhitungan
	RelevanceNote  string  `json:"relevance_note"`  // CORE | ADDED_ESSENTIAL | SECONDARY_CPC
	RawValue       float64 `json:"raw_value"`
	FormattedValue string  `json:"formatted_value"`
	Benchmark      string  `json:"benchmark"`
	Health         string  `json:"health"` // HEALTHY | WARNING | CRITICAL | OBSERVATION
	Insight        string  `json:"insight"`
}

// ExcludedFunnelMetric explains metrics intentionally omitted for Shopee Ads accuracy.
type ExcludedFunnelMetric struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// FunnelActionRecommendation provides a concrete recovery action for a funnel bottleneck.
type FunnelActionRecommendation struct {
	Priority       string `json:"priority"` // CRITICAL | HIGH | MEDIUM
	Stage          string `json:"stage"`
	OwnerModule    string `json:"owner_module"` // SHOPEE_ADS | STOREFRONT | PROVIO_PROCURE | PROVIO_SENTRIX
	Issue          string `json:"issue"`
	Action         string `json:"action"`
	ExpectedImpact string `json:"expected_impact"`
}

// FunnelDiagnostic contains the complete full-funnel marketing & unit-economics diagnosis.
type FunnelDiagnostic struct {
	PeriodDays         int                          `json:"period_days"`
	AnalysisPeriod     string                       `json:"analysis_period"`
	BottleneckStage    string                       `json:"bottleneck_stage"`
	BottleneckLabel    string                       `json:"bottleneck_label"`
	HealthScore        int                          `json:"health_score"`
	ExecutiveSummary   string                       `json:"executive_summary"`
	Impressions        int64                        `json:"impressions"`
	Clicks             int64                        `json:"clicks"`
	CTR                float64                      `json:"ctr"`
	CPC                float64                      `json:"cpc"`
	CPM                float64                      `json:"cpm"`
	CVR                float64                      `json:"cvr"`
	AdSpend            float64                      `json:"ad_spend"`
	AdOrders           int                          `json:"ad_orders"`
	AdUnitsSold        int                          `json:"ad_units_sold"`
	AOV                float64                      `json:"aov"`
	AdRevenue          float64                      `json:"ad_revenue"`
	ROAS               float64                      `json:"roas"`
	BreakevenROAS      float64                      `json:"breakeven_roas"`
	ACOS               float64                      `json:"acos"`
	MaxSafeACOS        float64                      `json:"max_safe_acos"`
	CPA                float64                      `json:"cpa"`
	MaxSafeCPA         float64                      `json:"max_safe_cpa"`
	SellingPrice       float64                      `json:"selling_price"`
	FinalHPP           float64                      `json:"final_hpp"`
	ContributionPct    float64                      `json:"contribution_pct"`
	AdvertisingProfit  float64                      `json:"advertising_profit"`
	NetAdvertisingROI  float64                      `json:"net_advertising_roi"`
	AvailableStock     int                          `json:"available_stock"`
	ReservedStock      int                          `json:"reserved_stock"`
	IncomingStock      int                          `json:"incoming_stock"`
	StockCoverageDays  float64                      `json:"stock_coverage_days"`
	Metrics            []FunnelMetricItem           `json:"metrics"`
	ExcludedMetrics    []ExcludedFunnelMetric       `json:"excluded_metrics"`
	Recommendations    []FunnelActionRecommendation `json:"recommendations"`
}

// ReviewChecklistItem is an actionable recovery step inside a Campaign Review Task.
type ReviewChecklistItem struct {
	ID       string `json:"id"`
	Category string `json:"category"`
	Label    string `json:"label"`
	Done     bool   `json:"done"`
}

// CampaignReviewTask represents a paused campaign queued for human review & corrective action.
type CampaignReviewTask struct {
	ID                  string                `json:"id"`
	TaskCode            string                `json:"task_code"`
	MerchantID          string                `json:"merchant_id"`
	SellerStoreID       string                `json:"seller_store_id,omitempty"`
	StoreName           string                `json:"store_name"`
	CampaignID          string                `json:"campaign_id"`
	ExternalCampaignID  int64                 `json:"external_campaign_id"`
	CampaignName        string                `json:"campaign_name"`
	CampaignStatus      string                `json:"campaign_status"`
	CurrentDailyBudget  float64               `json:"current_daily_budget"`
	CurrentTargetROAS   float64               `json:"current_target_roas"`
	RecommendationID    string                `json:"recommendation_id,omitempty"`
	RecommendationCode  string                `json:"recommendation_code,omitempty"`
	ApprovalRequestID   string                `json:"approval_request_id,omitempty"`
	ExecutionJobID      string                `json:"execution_job_id,omitempty"`
	ProductID           string                `json:"product_id,omitempty"`
	VariantID           string                `json:"variant_id,omitempty"`
	SKU                 string                `json:"sku,omitempty"`
	ProductName         string                `json:"product_name,omitempty"`
	Title               string                `json:"title"`
	PauseReason         string                `json:"pause_reason"`
	BottleneckStage     string                `json:"bottleneck_stage"`
	Priority            string                `json:"priority"`
	Status              string                `json:"status"`
	AssignedTo          string                `json:"assigned_to,omitempty"`
	AssignedEmail       string                `json:"assigned_email,omitempty"`
	ReviewNotes         string                `json:"review_notes"`
	ResolutionAction    string                `json:"resolution_action"`
	Checklist           []ReviewChecklistItem `json:"checklist"`
	Funnel              FunnelDiagnostic      `json:"funnel"`
	RelaunchDailyBudget float64               `json:"relaunch_daily_budget"`
	RelaunchRoasTarget  float64               `json:"relaunch_roas_target"`
	DueAt               *time.Time            `json:"due_at,omitempty"`
	ResolvedByEmail     string                `json:"resolved_by_email,omitempty"`
	ResolvedAt          *time.Time            `json:"resolved_at,omitempty"`
	CreatedAt           time.Time             `json:"created_at"`
	UpdatedAt           time.Time             `json:"updated_at"`
}

// ReviewTasksOverview bundles the task queue KPIs, tasks, and aggregate store marketing funnel.
type ReviewTasksOverview struct {
	OpenCount            int                  `json:"open_count"`
	InProgressCount      int                  `json:"in_progress_count"`
	ReadyToRelaunchCount int                  `json:"ready_to_relaunch_count"`
	RelaunchedCount      int                  `json:"relaunched_count"`
	ArchivedCount        int                  `json:"archived_count"`
	SavedDailyBurn       float64              `json:"saved_daily_burn"`
	AggregateFunnel      FunnelDiagnostic     `json:"aggregate_funnel"`
	Tasks                []CampaignReviewTask `json:"tasks"`
}
