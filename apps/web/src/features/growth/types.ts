export type AdapterHealth = {
  adapter_name: string;
  source_module: string;
  connected: boolean;
  freshness: string;
  completeness_pct: number;
  record_count: number;
  latency_ms: number;
  data_version: string;
  last_updated?: string;
  detail: string;
};

export type EvidenceItem = {
  id: string;
  source_module: "PROVIO_INSIGHT" | "PROVIO_PROCURE" | "PROVIO_SENTRIX" | "SHOPEE_ADS" | string;
  metric_key: string;
  metric_label: string;
  metric_value: string;
  numeric_value?: number;
  unit: string;
  availability: "AVAILABLE" | "UNAVAILABLE" | string;
  source_snapshot_id: string;
  data_freshness: string;
  analysis_period: string;
  source_updated_at?: string;
};

export type RecommendationAction = {
  id: string;
  operation_code: string;
  target_entity: string;
  target_id: string;
  current_config: Record<string, unknown>;
  proposed_config: Record<string, unknown>;
  guardrail_notes: string;
};

export type Recommendation = {
  id: string;
  recommendation_code: string;
  merchant_id: string;
  seller_store_id: string;
  store_name: string;
  store_code: string;
  campaign_id: string;
  external_campaign_id: number;
  campaign_name: string;
  campaign_status: string;
  product_id?: string;
  variant_id?: string;
  sku?: string;
  product_name?: string;
  intelligence_snapshot_id: string;
  insight_snapshot_id: string;
  procure_snapshot_id?: string;
  sentric_snapshot_id?: string;
  data_freshness: string;
  completeness_pct: number;
  recommendation_type: string;
  action_type: string;
  priority: "CRITICAL" | "HIGH" | "MEDIUM" | "LOW" | string;
  risk_level: "LOW" | "MEDIUM" | "HIGH" | "CRITICAL" | string;
  confidence_pct: number;
  status: string;
  approval_request_id?: string;
  approval_status?: string;
  insight_used: boolean;
  procure_used: boolean;
  sentric_used: boolean;
  current_daily_budget: number;
  proposed_daily_budget: number;
  budget_delta_pct: number;
  expected_ad_spend: number;
  expected_revenue: number;
  expected_ad_profit: number;
  expected_profit_delta: number;
  breakeven_roas?: number;
  actual_roas?: number;
  business_problem: string;
  root_cause: string;
  opportunity: string;
  proposed_action: string;
  expected_impact: string;
  risk_assessment: string;
  analysis_period: string;
  expires_at: string;
  created_at: string;
  evidence?: EvidenceItem[];
  actions?: RecommendationAction[];
};

export type DailyAdsProfitPoint = {
  date: string;
  ad_spend: number;
  ad_revenue: number;
  estimated_profit: number;
  orders: number;
  roas: number;
};

export type PerformanceEvaluation = {
  id: string;
  execution_job_id: string;
  recommendation_id: string;
  campaign_name: string;
  sku: string;
  evaluation_window: string;
  ad_profit_before: number;
  ad_profit_after: number;
  ad_profit_improvement: number;
  roas_before: number;
  roas_after: number;
  roas_improvement: number;
  ad_spend_before: number;
  ad_spend_after: number;
  revenue_before: number;
  revenue_after: number;
  inventory_turnover_before: number;
  inventory_turnover_after: number;
  stock_available_after: number;
  budget_utilization_pct: number;
  outcome_verdict: string;
  synced_to_insight_at?: string;
  evaluated_at: string;
};

export type OverviewDashboard = {
  analysis_period: string;
  period_days: number;
  total_campaigns: number;
  ongoing_campaigns: number;
  mapped_campaigns: number;
  ad_spend: number;
  ad_revenue: number;
  blended_roas: number;
  actual_advertising_profit: number;
  potential_profit_uplift: number;
  pending_approvals: number;
  executed_actions: number;
  stock_risk_campaigns: number;
  hpp_spike_alerts: number;
  loss_making_campaigns: number;
  adapters: AdapterHealth[];
  daily_trend: DailyAdsProfitPoint[];
  by_recommendation_type: Record<string, number>;
  top_recommendations: Recommendation[];
  recent_evaluations?: PerformanceEvaluation[];
};

export type CampaignRow = {
  id: string;
  external_campaign_id: number;
  seller_store_id: string;
  store_code: string;
  store_name: string;
  shop_name: string;
  campaign_name: string;
  ad_type: string;
  status: string;
  placement: string;
  bidding_mode: string;
  daily_budget: number;
  target_roas?: number;
  mapping_status: string;
  sku: string;
  product_name: string;
  ad_spend: number;
  ad_revenue: number;
  impressions: number;
  clicks: number;
  ctr: number;
  cpc: number;
  orders: number;
  conversion_rate: number;
  roas: number;
  breakeven_roas: number;
  final_hpp: number;
  selling_price: number;
  contribution_margin_pct: number;
  actual_ad_profit: number;
  available_stock: number;
  reserved_stock: number;
  incoming_stock: number;
  days_of_inventory: number;
  reorder_status: string;
  active_recommendation?: string;
  procure_available: boolean;
  sentrix_available: boolean;
};

export type OptimizationAction = {
  kind: "PAUSE" | "RESUME" | "INCREASE" | "DECREASE" | "MANUAL" | "BLOCKED" | "NONE";
  /** Daily budget after the step; 0 for a pause. */
  budget: number;
  partial: boolean;
  reason: string;
  check: string;
  pending: boolean;
  profit_lift: number;
};

export type CampaignAllocationSim = {
  action: OptimizationAction;
  campaign_id: string;
  external_campaign_id: number;
  campaign_name: string;
  store_name: string;
  sku: string;
  product_name: string;
  decision: "SCALE_UP" | "MAINTAIN" | "REDUCE" | "PAUSE" | "STOCK_CAPPED" | string;
  decision_reason: string;
  current_daily_budget: number;
  recommended_daily_budget: number;
  budget_change_pct: number;
  current_period_spend: number;
  expected_ad_spend: number;
  expected_revenue: number;
  expected_ad_profit: number;
  current_ad_profit: number;
  profit_lift: number;
  historical_roas: number;
  breakeven_roas: number;
  contribution_margin_pct: number;
  final_hpp: number;
  available_stock: number;
  incoming_stock: number;
  inventory_required_units: number;
  lost_sales_units_from_stock: number;
  lost_profit_from_stock: number;
  confidence_pct: number;
  risk_level: string;
};

export type ProfitOptimizationResult = {
  analysis_period: string;
  horizon_days: number;
  daily_budget_limit: number;
  total_budget_limit: number;
  current_daily_budget_sum: number;
  recommended_daily_sum: number;
  current_expected_spend: number;
  expected_ad_spend: number;
  current_expected_revenue: number;
  expected_revenue: number;
  current_expected_profit: number;
  expected_ad_profit: number;
  net_profit_uplift: number;
  total_inventory_required: number;
  total_lost_profit_stock_cap: number;
  profitable_campaigns: number;
  loss_making_campaigns: number;
  stock_capped_campaigns: number;
  portfolio_risk_level: string;
  allocations: CampaignAllocationSim[];
};

export type ApprovalHistoryEntry = {
  id: string;
  action: string;
  from_status: string;
  to_status: string;
  actor_email: string;
  note: string;
  created_at: string;
};

export type ApprovalItem = {
  id: string;
  recommendation_id: string;
  status: string;
  priority: string;
  risk_level: string;
  estimated_profit_impact: number;
  inventory_impact: string;
  risk_assessment: string;
  revalidation_required: boolean;
  revalidation_reason: string;
  last_revalidated_at?: string;
  decision_note: string;
  decided_by_email?: string;
  decided_at?: string;
  expires_at: string;
  created_at: string;
  recommendation: Recommendation;
  history: ApprovalHistoryEntry[];
};

export type AutomationRule = {
  id: string;
  merchant_id: string;
  scope_type: "SELLER" | "STORE" | "CAMPAIGN" | "PRODUCT" | string;
  scope_id?: string;
  scope_label?: string;
  rule_name: string;
  min_roas: number;
  target_roas: number;
  min_profit_margin_pct: number;
  max_ad_spend: number;
  max_budget_increase_pct: number;
  max_budget_decrease_pct: number;
  min_available_stock: number;
  max_stock_coverage_days: number;
  max_daily_budget: number;
  min_data_confidence_pct: number;
  recommendation_expiration_hours: number;
  approval_mode: string;
  is_active: boolean;
  updated_at: string;
};

export type AutomationPolicy = {
  id: string;
  merchant_id: string;
  require_human_approval: boolean;
  block_on_zero_available_stock: boolean;
  exclude_incoming_from_available: boolean;
  revalidate_before_execution: boolean;
  hpp_spike_alert_threshold_pct: number;
  stock_drop_revalidation_pct: number;
  max_data_staleness_hours: number;
  clearance_min_post_promo_margin_pct: number;
  publish_evaluation_to_insight: boolean;
  updated_at: string;
};

export type ExecutionLogStep = {
  step_no: number;
  step_code: string;
  status: string;
  detail: string;
  metadata?: Record<string, unknown>;
  logged_at: string;
};

export type ExecutionJobItem = {
  id: string;
  recommendation_id: string;
  recommendation_code: string;
  recommendation_type: string;
  approval_request_id: string;
  campaign_id: string;
  external_campaign_id: number;
  campaign_name: string;
  store_name: string;
  sku: string;
  operation_code: string;
  status: string;
  revalidation_passed: boolean;
  request_payload: Record<string, unknown>;
  api_response: Record<string, unknown>;
  failure_reason: string;
  manual_instructions: string;
  executed_by_email?: string;
  started_at: string;
  finished_at?: string;
  logs: ExecutionLogStep[];
  evaluation?: PerformanceEvaluation;
};

export type AdsAccountStatus = {
  id: string;
  store_id: string;
  store_code: string;
  store_name: string;
  channel_account_id: string;
  external_shop_id: string;
  shop_name: string;
  ads_credit_balance?: number;
  api_read_ready: boolean;
  api_write_ready: boolean;
  permission_denied: boolean;
  connection_status: string;
  campaign_count: number;
  last_synced_at?: string;
  last_error?: string;
};

export type AuditLogItem = {
  id: string;
  action: string;
  entity_type: string;
  entity_id: string;
  actor_type: string;
  actor_email: string;
  source_modules: string[];
  before_state: Record<string, unknown>;
  after_state: Record<string, unknown>;
  created_at: string;
};

export const REC_TYPE_META: Record<
  string,
  { label: string; shortLabel: string; badgeLight: string; badgeDark: string }
> = {
  INCREASE_BUDGET: {
    label: "Increase Budget",
    shortLabel: "Scale Budget",
    badgeLight: "bg-blue-50 text-blue-700 border-blue-200",
    badgeDark: "bg-blue-500/15 text-blue-300 border-blue-500/30",
  },
  DECREASE_BUDGET: {
    label: "Decrease Budget",
    shortLabel: "Trim Budget",
    badgeLight: "bg-amber-50 text-amber-700 border-amber-200",
    badgeDark: "bg-amber-500/15 text-amber-300 border-amber-500/30",
  },
  PAUSE_CAMPAIGN: {
    label: "Pause Campaign",
    shortLabel: "Pause Ads",
    badgeLight: "bg-rose-50 text-rose-700 border-rose-200",
    badgeDark: "bg-rose-500/15 text-rose-300 border-rose-500/30",
  },
  INVENTORY_CLEARANCE_CAMPAIGN: {
    label: "Inventory Clearance",
    shortLabel: "Clearance",
    badgeLight: "bg-indigo-50 text-indigo-700 border-indigo-200",
    badgeDark: "bg-indigo-500/15 text-indigo-300 border-indigo-500/30",
  },
  HIGH_MARGIN_PRIORITIZATION: {
    label: "High Margin Priority",
    shortLabel: "High Margin",
    badgeLight: "bg-emerald-50 text-emerald-700 border-emerald-200",
    badgeDark: "bg-emerald-500/15 text-emerald-300 border-emerald-500/30",
  },
  PROCUREMENT_COST_ALERT: {
    label: "Procurement Cost Alert",
    shortLabel: "HPP Spike Alert",
    badgeLight: "bg-orange-50 text-orange-700 border-orange-200",
    badgeDark: "bg-orange-500/15 text-orange-300 border-orange-500/30",
  },
  STOCK_AWARE_OPTIMIZATION: {
    label: "Stock-Aware Optimization",
    shortLabel: "Stock Cap",
    badgeLight: "bg-sky-50 text-sky-700 border-sky-200",
    badgeDark: "bg-sky-500/15 text-sky-300 border-sky-500/30",
  },
};

export function formatRupiah(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(value)) return "Rp0";
  const rounded = Math.round(value);
  const sign = rounded < 0 ? "-" : "";
  return `${sign}Rp${Math.abs(rounded).toLocaleString("id-ID")}`;
}

export type FunnelMetricItem = {
  code: string;
  name: string;
  stage: "VISIBILITY" | "TRAFFIC_APPEAL" | "CONVERSION" | "PROFITABILITY" | string;
  role: string;
  formula: string;
  relevance_note: "CORE" | "ADDED_ESSENTIAL" | "SECONDARY_CPC" | string;
  raw_value: number;
  formatted_value: string;
  benchmark: string;
  health: "HEALTHY" | "WARNING" | "CRITICAL" | "OBSERVATION" | string;
  insight: string;
};

export type ExcludedFunnelMetric = {
  name: string;
  reason: string;
};

export type FunnelActionRecommendation = {
  priority: "CRITICAL" | "HIGH" | "MEDIUM" | string;
  stage: string;
  owner_module: string;
  issue: string;
  action: string;
  expected_impact: string;
};

export type FunnelDiagnostic = {
  period_days: number;
  analysis_period: string;
  bottleneck_stage: string;
  bottleneck_label: string;
  health_score: number;
  executive_summary: string;
  impressions: number;
  clicks: number;
  ctr: number;
  cpc: number;
  cpm: number;
  cvr: number;
  ad_spend: number;
  ad_orders: number;
  ad_units_sold: number;
  aov: number;
  ad_revenue: number;
  roas: number;
  breakeven_roas: number;
  acos: number;
  max_safe_acos: number;
  cpa: number;
  max_safe_cpa: number;
  selling_price: number;
  final_hpp: number;
  contribution_pct: number;
  advertising_profit: number;
  net_advertising_roi: number;
  available_stock: number;
  reserved_stock: number;
  incoming_stock: number;
  stock_coverage_days: number;
  metrics: FunnelMetricItem[];
  excluded_metrics: ExcludedFunnelMetric[];
  recommendations: FunnelActionRecommendation[];
};

export type ReviewChecklistItem = {
  id: string;
  category: string;
  label: string;
  done: boolean;
};

export type CampaignReviewTask = {
  id: string;
  task_code: string;
  merchant_id: string;
  seller_store_id?: string;
  store_name: string;
  campaign_id: string;
  external_campaign_id: number;
  campaign_name: string;
  campaign_status: string;
  current_daily_budget: number;
  current_target_roas?: number;
  recommendation_id?: string;
  recommendation_code?: string;
  approval_request_id?: string;
  execution_job_id?: string;
  product_id?: string;
  variant_id?: string;
  sku?: string;
  product_name?: string;
  title: string;
  pause_reason: string;
  bottleneck_stage: string;
  priority: string;
  status:
    | "OPEN"
    | "IN_REVIEW"
    | "ACTION_IN_PROGRESS"
    | "READY_TO_RELAUNCH"
    | "RELAUNCHED"
    | "ARCHIVED"
    | string;
  assigned_to?: string;
  assigned_email?: string;
  review_notes: string;
  resolution_action: string;
  checklist: ReviewChecklistItem[];
  funnel: FunnelDiagnostic;
  relaunch_daily_budget: number;
  relaunch_roas_target: number;
  due_at?: string;
  resolved_by_email?: string;
  resolved_at?: string;
  created_at: string;
  updated_at: string;
};

export type ReviewTasksOverview = {
  open_count: number;
  in_progress_count: number;
  ready_to_relaunch_count: number;
  relaunched_count: number;
  archived_count: number;
  saved_daily_burn: number;
  aggregate_funnel: FunnelDiagnostic;
  tasks: CampaignReviewTask[];
};
