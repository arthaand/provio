// API shapes of /api/v1/insight/rfm/* (services/api/internal/insight/rfm.go).

export type RFMSegment =
  | "CHAMPIONS"
  | "LOYAL"
  | "POTENTIAL_LOYALIST"
  | "RECENT"
  | "PROMISING"
  | "NEED_ATTENTION"
  | "ABOUT_TO_SLEEP"
  | "AT_RISK"
  | "CANNOT_LOSE"
  | "HIBERNATING"
  | "LOST";

export type RFMSettings = {
  method: "PERCENTILE" | "THRESHOLD";
  window_days: number;
  recency_days: number[];
  frequency_min: number[];
  monetary_min: number[];
  updated_at?: string;
  updated_by?: string;
};

export type RFMRun = {
  id: string;
  as_of: string;
  window_from: string;
  window_to: string;
  customers: number;
  orders: number;
  revenue: number;
  duration_ms: number;
  computed_at: string;
  method: string;
  anonymous_orders: number;
};

export type RFMSegmentStat = {
  segment: RFMSegment;
  customers: number;
  revenue: number;
  share_customers: number;
  share_revenue: number;
  avg_recency_days: number;
  avg_orders: number;
  avg_monetary: number;
};

export type RFMMatrixCell = { r: number; f: number; customers: number; revenue: number };
export type RFMValueBucket = { key: string; min: number; max: number; customers: number; revenue: number };
export type RFMLifecycleStage = { stage: string; segments: RFMSegment[]; customers: number; revenue: number };
export type RFMTrendPoint = { as_of: string; segments: Partial<Record<RFMSegment, number>> };
export type RFMScoreRange = { score: number; min: number; max: number; customers: number };

export type RFMKPIs = {
  customers: number;
  active: number;
  champions: number;
  loyal: number;
  potential: number;
  at_risk: number;
  inactive: number;
  avg_frequency: number;
  avg_order_value: number;
  revenue: number;
  repeat_rate: number;
};

export type RFMDashboard = {
  run: RFMRun;
  kpis: RFMKPIs;
  segments: RFMSegmentStat[];
  matrix: RFMMatrixCell[];
  values: RFMValueBucket[];
  lifecycle: RFMLifecycleStage[];
  trend: RFMTrendPoint[];
  trend_note?: string;
  settings: RFMSettings;
  channels: { value: string; label: string }[];
  categories: string[];
  thresholds: { recency: RFMScoreRange[]; frequency: RFMScoreRange[]; monetary: RFMScoreRange[] };
};

export type RFMCustomer = {
  key: string;
  name: string;
  channel: string;
  store: string;
  orders: number;
  monetary: number;
  avg_order: number;
  first_order_at: string;
  last_order_at: string;
  recency_days: number;
  r: number;
  f: number;
  m: number;
  score: string;
  segment: RFMSegment;
};

export type RFMCustomerPage = { items: RFMCustomer[]; total: number; page: number; page_size: number };

export type RFMCustomerDetail = {
  customer: RFMCustomer;
  orders: {
    id: string;
    order_sn: string;
    date: string;
    channel: string;
    store: string;
    status: string;
    amount: number;
    items: number;
  }[];
  months: { month: string; orders: number; amount: number }[];
  segment_history: { as_of: string; segment: RFMSegment; score: string }[];
  top_products: { value: string; label: string }[];
  avg_days_between: number;
};

export type RFMCampaign = {
  id: string;
  name: string;
  segment: RFMSegment;
  offer: string;
  voucher_code: string;
  channel_note: string;
  starts_on: string;
  ends_on: string;
  audience: number;
  created_by: string;
  created_at: string;
  status: "SCHEDULED" | "RUNNING" | "ENDED";
  converted: number;
  conversion_rate: number;
  revenue: number;
  orders: number;
  baseline_converted: number;
  baseline_revenue: number;
  baseline_rate: number;
  revenue_lift: number;
};

/** Filters of the analysis; the store comes from the global store picker. */
export type RFMFilter = { from: string; to: string; channel: string; category: string };

/** Drill-down into the customer list (from a chart, a matrix cell or a segment). */
export type RFMDrill = { segment?: RFMSegment | ""; r?: number; f?: number; m?: number };
