import type { ProfitPriority } from "@/features/demand/profit-priority";

export type DemandFilterState = {
  dateFrom: string;
  dateTo: string;
  days: number;
  horizonDays: number;
  marketplace: string;
  warehouseId: string;
  category: string;
  search: string;
};

export type SourceFreshness = {
  source_name: string;
  connected: boolean;
  freshness: "FRESH" | "AGING" | "STALE" | "LIMITED" | string;
  last_synced_at?: string;
  attribution_window?: string;
  stale_warning: boolean;
  limitation_note?: string;
};

export type KPIMetric = {
  key: string;
  label: string;
  unit: string;
  current_value: number;
  previous_value: number;
  change_pct: number;
  data_freshness: string;
  analysis_period: string;
};

export type DailyDemandPoint = {
  date: string;
  total_units: number;
  organic_units: number;
  paid_ads_units: number;
  other_attr_units: number;
  unattributed_units: number;
  forecast_units: number;
  daily_velocity: number;
  stockout_risk_count: number;
  is_promo_day: boolean;
};

export type DimensionBreakdown = {
  key: string;
  label: string;
  total_units: number;
  organic_units: number;
  paid_ads_units: number;
  unattributed_units: number;
  revenue: number;
  daily_velocity: number;
  share_pct: number;
  sku_count: number;
};

export type HorizonProjection = {
  horizon_days: number;
  predicted_units: number;
  lower_bound_units: number;
  upper_bound_units: number;
  net_replenish_qty: number;
};

export type SKUDemandProfile = {
  variant_id: string;
  product_id: string;
  parent_sku?: string;
  sku: string;
  product_name: string;
  variant_name: string;
  category: string;
  store_id?: string;
  store_name: string;
  marketplace: string;
  warehouse_id?: string;
  warehouse_name: string;

  period_days: number;
  active_in_stock_days: number;
  stockout_days_detected: number;
  total_orders: number;
  total_observed_units: number;
  prev_period_units: number;
  demand_growth_pct: number;

  organic_orders: number;
  organic_units: number;
  organic_revenue: number;
  organic_velocity: number;
  organic_growth_pct: number;

  ad_reported_orders: number;
  actual_attributed_orders: number;
  paid_ads_units: number;
  paid_ads_revenue: number;
  ad_spend: number;
  paid_ads_velocity: number;
  roas: number;
  acos: number;
  paid_share_pct: number;
  paid_growth_pct: number;
  active_campaign_count: number;

  other_attributed_units: number;
  unattributed_units: number;
  primary_demand_source: string;

  observed_daily_demand: number;
  adjusted_daily_demand: number;
  forecast_daily_demand: number;
  demand_std_dev: number;
  forecast_horizon_days: number;
  forecast_method: string;
  predicted_units: number;
  lower_bound_units: number;
  upper_bound_units: number;
  confidence_pct: number;
  forecast_generated_at: string;
  horizons: HorizonProjection[];

  on_hand_stock: number;
  available_stock: number;
  reserved_stock: number;
  committed_stock: number;
  incoming_stock: number;
  /** Earliest expected arrival of open (non-draft) PO units, YYYY-MM-DD. */
  incoming_eta?: string;
  damaged_stock: number;
  quarantined_stock: number;
  stock_coverage_days: number;
  coverage_status: "HEALTHY" | "LOW" | "CRITICAL" | "OUT_OF_STOCK" | "EXCESS_STOCK" | string;
  projected_balance: number;

  estimated_stockout_date?: string;
  days_until_stockout: number;
  stockout_risk: "CRITICAL" | "HIGH" | "MEDIUM" | "LOW" | string;
  recommended_action: string;

  supplier_id?: string;
  supplier_name?: string;
  supplier_lead_time_days: number;
  lead_time_std_days: number;
  unit_cost: number;
  selling_price: number;
  current_reorder_point: number;
  calculated_reorder_point: number;
  projected_inventory_position: number;
  replenishment_needed: boolean;
  recommended_order_qty: number;
  image_url?: string;
  /** Null without HPP or selling price. */
  unit_profit: number | null;
  /** Finance net margin % (profit bersih ÷ penjualan bersih); null without HPP or price. */
  margin_pct?: number | null;
  /** Finance Return on HPP % (profit bersih ÷ HPP); null without HPP or price. */
  return_on_hpp_pct?: number | null;
  /** Profit missed within the horizon without an order; only when replenishment is needed. */
  profit_impact: number | null;
  profit_priority: ProfitPriority;
  required_purchase_date: string;

  current_safety_stock: number;
  recommended_safety_stock: number;
  service_level_pct: number;
  safety_stock_method: string;
  safety_explanation: string;

  actual_eval_units: number;
  forecast_eval_units: number;
  mae: number;
  rmse: number;
  wape: number;
  forecast_bias_pct: number;
  forecast_accuracy_pct: number;
  bias_direction: "OVERFORECAST" | "UNDERFORECAST" | "BALANCED" | string;
};

export type CampaignPaidVelocityRow = {
  campaign_id: number;
  campaign_name: string;
  campaign_status: string;
  store_name: string;
  marketplace: string;
  variant_id?: string;
  sku: string;
  product_name: string;
  ad_reported_orders: number;
  actual_orders: number;
  paid_ads_units: number;
  ad_revenue: number;
  ad_spend: number;
  paid_ads_velocity: number;
  roas: number;
  acos: number;
  demand_contribution_pct: number;
  paid_growth_pct: number;
  attribution_status: string;
  attribution_window: string;
  last_synced_at?: string;
};

export type DemandAlertItem = {
  id: string;
  alert_code: string;
  product_id?: string;
  variant_id: string;
  sku: string;
  product_name: string;
  store_id?: string;
  store_name: string;
  warehouse_id?: string;
  warehouse_name: string;
  alert_type: string;
  severity: string;
  status: string;
  summary: string;
  recommended_action: string;
  metadata?: Record<string, unknown>;
  assigned_to?: string;
  assigned_email?: string;
  resolution_note: string;
  triggered_at: string;
  updated_at: string;
  resolved_at?: string;
};

export type DemandSettings = {
  merchant_id: string;
  critical_coverage_days: number;
  low_coverage_days: number;
  healthy_coverage_days: number;
  excess_coverage_days: number;
  stockout_critical_days: number;
  stockout_high_days: number;
  stockout_medium_days: number;
  default_lead_time_days: number;
  force_global_lead_time?: boolean;
  lead_time_std_days: number;
  default_safety_method: string;
  default_service_level_pct: number;
  fixed_safety_units: number;
  days_of_supply_safety: number;
  default_forecast_method: string;
  attribution_window_days: number;
  exclude_stockout_days: boolean;
  stale_data_warning_hours: number;
  updated_at?: string;
};

export type ProcureReplenishmentItem = {
  id: string;
  request_id: string;
  request_code: string;
  recommendation_code: string;
  product_id: string;
  variant_id: string;
  parent_sku?: string;
  sku: string;
  product_name: string;
  variant_name?: string;
  image_url?: string;
  store_id?: string;
  store_name: string;
  warehouse_id?: string;
  warehouse_name: string;
  supplier_id?: string;
  supplier_name: string;
  supplier_lead_time_days: number;
  available_stock: number;
  incoming_stock: number;
  safety_stock: number;
  reorder_point: number;
  forecast_daily_demand: number;
  target_horizon_days: number;
  recommended_qty: number;
  estimated_unit_cost: number;
  unit_profit: number | null;
  margin_pct?: number | null;
  return_on_hpp_pct?: number | null;
  profit_impact: number | null;
  profit_priority: ProfitPriority;
  required_purchase_date: string;
  estimated_stockout_date?: string;
  status: string;
  po_number?: string;
  rejected_reason?: string;
  rejected_at?: string;
  created_by_email?: string;
  notes: string;
  created_at: string;
  updated_at?: string;
};

export type ProcureReplenishmentRequest = {
  request_id: string;
  request_code: string;
  status: string;
  sku_count: number;
  product_count: number;
  primary_product_name: string;
  store_id?: string;
  store_name: string;
  warehouse_id?: string;
  warehouse_name: string;
  supplier_id?: string;
  supplier_name: string;
  max_lead_time_days: number;
  target_horizon_days: number;
  total_available_stock: number;
  total_reorder_point: number;
  total_recommended_qty: number;
  total_estimated_amount: number;
  profit_impact: number | null;
  profit_priority: ProfitPriority;
  high_priority_skus: number;
  unknown_profit_skus: number;
  earliest_required_date: string;
  po_number?: string;
  rejected_reason?: string;
  rejected_at?: string;
  notes: string;
  created_by_email?: string;
  created_at: string;
  updated_at: string;
  items: ProcureReplenishmentItem[];
};

export type AccuracySummary = {
  dimension: string;
  key: string;
  label: string;
  sku_count: number;
  actual_units: number;
  forecast_units: number;
  mae: number;
  rmse: number;
  wape: number;
  forecast_bias_pct: number;
  forecast_accuracy_pct: number;
  bias_direction: string;
};

export type OptionItem = {
  id: string;
  code: string;
  label: string;
};

export type DemandEngineReport = {
  analysis_period: string;
  period_days: number;
  horizon_days: number;
  generated_at: string;
  sources: SourceFreshness[];
  settings: DemandSettings;
  filter_options: {
    stores: OptionItem[];
    warehouses: OptionItem[];
    categories: string[];
    marketplaces: string[];
  };
  kpis: KPIMetric[];
  daily_trend: DailyDemandPoint[];
  by_marketplace: DimensionBreakdown[];
  by_store: DimensionBreakdown[];
  by_category: DimensionBreakdown[];
  coverage_distribution: DimensionBreakdown[];
  top_increasing: SKUDemandProfile[];
  top_decreasing: SKUDemandProfile[];
  skus: SKUDemandProfile[];
  campaign_paid_velocity: CampaignPaidVelocityRow[];
  alerts: DemandAlertItem[];
  accuracy_overall: AccuracySummary;
  accuracy_by_store: AccuracySummary[];
  accuracy_by_marketplace: AccuracySummary[];
  accuracy_by_horizon: AccuracySummary[];
  replenishment_queue: ProcureReplenishmentItem[];
};

export function fmtIDR(v: number | null | undefined): string {
  if (v === null || v === undefined || Number.isNaN(v)) return "Rp0";
  const r = Math.round(v);
  return `${r < 0 ? "-" : ""}Rp${Math.abs(r).toLocaleString("id-ID")}`;
}
