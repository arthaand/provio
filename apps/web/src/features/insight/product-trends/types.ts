// Shapes of /api/v1/insight/product-trends (services/api/internal/insight/product_trend.go).

export type TrendClass =
  | "HOT_TREND"
  | "GROWING"
  | "STABLE"
  | "SATURATED"
  | "DECLINING"
  | "OUT_OF_STOCK"
  | "LOW_STOCK"
  | "DORMANT"
  | "DISCONTINUED"
  | "DEAD"
  | "SEASONAL"
  | "SEASONAL_INACTIVE"
  | "INSUFFICIENT_DATA";
export type AvailabilityStatus = "IN_STOCK" | "LOW_STOCK" | "OUT_OF_STOCK" | "PARTIAL_STOCK" | "UNKNOWN";
export type RecoveryAction =
  | "RESTOCK"
  | "PRICE_OPTIMIZATION"
  | "ADS_OPTIMIZATION"
  | "LISTING_OPTIMIZATION"
  | "SEASONAL_REACTIVATION"
  | "CLEARANCE"
  | "DISCONTINUE";
export type TrendStage = "INTRODUCTION" | "GROWTH" | "MATURITY" | "SATURATION" | "DECLINE";
export type TrendAction = "BUY_MORE" | "SCALE_ADS" | "MAINTAIN" | "OPTIMIZE" | "REDUCE_STOCK" | "STOP_SELLING";

export type TrendMetric = { value: number | null; label: string; source: string; note?: string };

export type TrendMetrics = {
  sales_growth: TrendMetric;
  sales_velocity: TrendMetric;
  demand_momentum: TrendMetric;
  profit_margin: TrendMetric;
  conversion_rate: TrendMetric;
  competition: TrendMetric;
  price_trend: TrendMetric;
  inventory_health: TrendMetric;
  seasonality: TrendMetric;
};

export type TrendRecommendation = {
  action: TrendAction;
  reason: string;
  indicators: { name: string; value: string; positive: boolean }[];
  confidence: number;
  risk: "LOW" | "MEDIUM" | "HIGH";
  risk_note: string;
};

export type TrendAvailability = {
  status: AvailabilityStatus;
  rate_pct: number | null;
  in_stock_days: number;
  out_of_stock_days: number;
  unknown_days: number;
  known_since: string;
  current_stock: number;
  safety_stock: number;
  cover_days: number | null;
  demand_in_stock: number | null;
  lost_units: number;
  lost_revenue: number;
  replenish: number;
  note: string;
  variants_total: number;
  variants_out: number;
  out_share_pct: number | null;
  variant_rate_pct: number | null;
  variants: TrendVariant[] | null;
};

export type TrendVariant = {
  variant_id: string;
  sku: string;
  name: string;
  share_pct: number;
  stock: number;
  status: AvailabilityStatus;
  in_stock_days: number;
  out_of_stock_days: number;
  units: number;
  demand_per_day: number;
  cover_days: number | null;
  lost_units: number;
  lost_revenue: number;
  replenish: number;
};

export type TrendForecast = {
  units_7: number;
  units_30: number;
  units_90: number;
  revenue_30: number;
  profit_30: number | null;
  recommend_stock: number;
  dead_stock_units: number;
  dead_stock_value: number | null;
  method: string;
};

export type TrendProduct = {
  product_id: string;
  name: string;
  sku: string;
  category: string;
  image_url: string;
  stores: string[];
  channels: string[];
  score: number;
  class: TrendClass;
  class_reason: string;
  evidence: { name: string; value: string; positive: boolean }[];
  demand_status: TrendClass;
  availability: TrendAvailability;
  recovery: { action: RecoveryAction; reason: string } | null;
  stage: TrendStage | "";
  units: number;
  prev_units: number;
  orders: number;
  revenue: number;
  profit: number | null;
  stock: number;
  first_sale: string;
  never_sold: boolean;
  metrics: TrendMetrics;
  recommendation: TrendRecommendation;
  forecast: TrendForecast;
  confidence: number;
  confidence_note: string;
};

export type TrendSource = { name: string; available: boolean; detail: string };

export type ProductTrendReport = {
  period: number;
  from: string;
  to: string;
  prev_from: string;
  prev_to: string;
  history_start: string;
  history_days: number;
  stock_since: string;
  comparable: boolean;
  note?: string;
  overview: {
    analyzed: number;
    by_class: Partial<Record<TrendClass, number>>;
    by_stage: Partial<Record<TrendStage, number>>;
    by_action: Partial<Record<TrendAction, number>>;
    dead_risk: number;
    never_sold: number;
    never_sold_stock: number;
    by_availability: Partial<Record<AvailabilityStatus, number>>;
    by_recovery: Partial<Record<RecoveryAction, number>>;
    lost_revenue: number;
    average_score: number;
  };
  products: TrendProduct[];
  sources: TrendSource[];
  market: TrendSource[];
  generated_at: string;
};

export type TrendPoint = { date: string; units: number; revenue: number; profit: number | null; ad_spend: number; stock: number | null; forecast: boolean };

export type ProductTrendDetail = {
  product: TrendProduct;
  daily: TrendPoint[];
  by_store: { name: string; channel: string; units: number; revenue: number }[];
};

export const PERIODS = [
  { days: 7, label: "7 Hari" },
  { days: 30, label: "30 Hari" },
  { days: 90, label: "90 Hari" },
  { days: 180, label: "6 Bulan" },
  { days: 365, label: "12 Bulan" },
] as const;

export const CLASS_META: Record<TrendClass, { label: string; tone: string; dot: string; text: string }> = {
  HOT_TREND: { label: "Hot Trend", tone: "bg-[#FFF1E6] text-[#C2410C] ring-[#FED7AA]", dot: "#F97316", text: "Permintaan naik cepat" },
  GROWING: { label: "Growing", tone: "bg-[#E8F7EE] text-[#047857] ring-[#BBF7D0]", dot: "#10B981", text: "Permintaan naik" },
  STABLE: { label: "Stable", tone: "bg-[#EAF1FF] text-[#1D4ED8] ring-[#C7D7FE]", dot: "#3B82F6", text: "Permintaan stabil" },
  SATURATED: { label: "Saturated", tone: "bg-[#F3EEFF] text-[#6D28D9] ring-[#DDD6FE]", dot: "#8B5CF6", text: "Pertumbuhan melambat, kompetisi tinggi" },
  DECLINING: { label: "Declining", tone: "bg-[#FFF7E6] text-[#B45309] ring-[#FDE68A]", dot: "#F59E0B", text: "Permintaan turun pada hari stok cukup, bukan karena stok habis atau menipis" },
  OUT_OF_STOCK: { label: "Out of Stock", tone: "bg-[#FEE2E2] text-[#B91C1C] ring-[#FECACA]", dot: "#DC2626", text: "Stok habis, tidak bisa dijual" },
  LOW_STOCK: { label: "Low Stock", tone: "bg-[#FFEDD5] text-[#C2410C] ring-[#FED7AA]", dot: "#FB923C", text: "Stok hampir habis, permintaan masih ada" },
  DORMANT: { label: "Dormant", tone: "bg-[#F1F5F9] text-[#334155] ring-[#CBD5E1]", dot: "#64748B", text: "Tersedia, tidak ada penjualan: perlu investigasi" },
  DISCONTINUED: { label: "Discontinued", tone: "bg-[#F1F5F9] text-[#475569] ring-[#E2E8F0]", dot: "#94A3B8", text: "Dihentikan, tidak dijual lagi" },
  DEAD: { label: "Dead Product", tone: "bg-[#FEECEC] text-[#991B1B] ring-[#FECACA]", dot: "#7F1D1D", text: "Tidak ada permintaan, tidak layak dipertahankan" },
  SEASONAL: { label: "Seasonal", tone: "bg-[#E6FAFB] text-[#0E7490] ring-[#A5F3FC]", dot: "#06B6D4", text: "Sedang musim ramai" },
  SEASONAL_INACTIVE: { label: "Seasonal Inactive", tone: "bg-[#ECFEFF] text-[#155E75] ring-[#CFFAFE]", dot: "#67E8F9", text: "Di luar musimnya" },
  INSUFFICIENT_DATA: { label: "Insufficient Data", tone: "bg-[#F8FAFC] text-[#64748B] ring-[#E2E8F0]", dot: "#CBD5E1", text: "Data belum cukup untuk menilai" },
};

export const AVAIL_META: Record<AvailabilityStatus, { label: string; tone: string }> = {
  IN_STOCK: { label: "Tersedia", tone: "text-[#047857]" },
  LOW_STOCK: { label: "Menipis", tone: "text-[#C2410C]" },
  OUT_OF_STOCK: { label: "Habis", tone: "text-[#B91C1C]" },
  PARTIAL_STOCK: { label: "Sebagian varian habis", tone: "text-[#C2410C]" },
  UNKNOWN: { label: "Tidak diketahui", tone: "text-[#64748B]" },
};

export const RECOVERY_META: Record<RecoveryAction, { label: string; text: string }> = {
  RESTOCK: { label: "RESTOCK", text: "Isi ulang stok" },
  PRICE_OPTIMIZATION: { label: "PRICE OPTIMIZATION", text: "Tinjau harga" },
  ADS_OPTIMIZATION: { label: "ADS OPTIMIZATION", text: "Perbaiki iklan & eksposur" },
  LISTING_OPTIMIZATION: { label: "LISTING OPTIMIZATION", text: "Perbaiki foto, judul, deskripsi" },
  SEASONAL_REACTIVATION: { label: "SEASONAL REACTIVATION", text: "Aktifkan lagi menjelang musim" },
  CLEARANCE: { label: "CLEARANCE", text: "Habiskan stok" },
  DISCONTINUE: { label: "DISCONTINUE", text: "Hentikan produk" },
};

export const stageLabel = (s: TrendStage | "") => (s ? STAGE_META[s].label : "Belum dapat ditentukan");

export const STAGE_META: Record<TrendStage, { label: string; text: string }> = {
  INTRODUCTION: { label: "Introduction", text: "Baru mulai terjual" },
  GROWTH: { label: "Growth", text: "Permintaan naik" },
  MATURITY: { label: "Maturity", text: "Penjualan stabil" },
  SATURATION: { label: "Saturation", text: "Pasar jenuh" },
  DECLINE: { label: "Decline", text: "Permintaan turun" },
};

export const ACTION_META: Record<TrendAction, { label: string; tone: string; text: string }> = {
  BUY_MORE: { label: "BUY MORE", tone: "bg-[#1652F0] text-white", text: "Tambah stok" },
  SCALE_ADS: { label: "SCALE ADS", tone: "bg-[#0EA5E9] text-white", text: "Tambah iklan" },
  MAINTAIN: { label: "MAINTAIN", tone: "bg-[#E2E8F0] text-[#1E293B]", text: "Pertahankan" },
  OPTIMIZE: { label: "OPTIMIZE", tone: "bg-[#EDE9FE] text-[#5B21B6]", text: "Perbaiki harga, iklan, atau listing" },
  REDUCE_STOCK: { label: "REDUCE STOCK", tone: "bg-[#FEF3C7] text-[#92400E]", text: "Kurangi pembelian" },
  STOP_SELLING: { label: "STOP SELLING", tone: "bg-[#FEE2E2] text-[#991B1B]", text: "Pertimbangkan berhenti" },
};

export const RISK_META: Record<TrendRecommendation["risk"], { label: string; tone: string }> = {
  LOW: { label: "Risiko rendah", tone: "text-[#047857]" },
  MEDIUM: { label: "Risiko sedang", tone: "text-[#B45309]" },
  HIGH: { label: "Risiko tinggi", tone: "text-[#B91C1C]" },
};

export const METRIC_ROWS: { key: keyof TrendMetrics; label: string; format: (v: number) => string }[] = [
  { key: "sales_growth", label: "Sales Growth", format: (v) => signed(v, "%") },
  { key: "sales_velocity", label: "Sales Velocity", format: (v) => `${num(v, 2)} unit/hari` },
  { key: "demand_momentum", label: "Demand Momentum", format: (v) => `${signed(v, "%")}/minggu` },
  { key: "profit_margin", label: "Profit Margin", format: (v) => `${num(v, 1)}%` },
  { key: "conversion_rate", label: "Conversion Rate", format: (v) => `${num(v, 1)}%` },
  { key: "competition", label: "Competition Level", format: (v) => `CPC ${signed(v, "%")}` },
  { key: "price_trend", label: "Market Price Trend", format: (v) => signed(v, "%") },
  { key: "inventory_health", label: "Inventory Health", format: (v) => `${num(v, 0)} hari` },
  { key: "seasonality", label: "Seasonality Index", format: (v) => `${num(v, 2)}×` },
];

export function num(v: number, digits = 0): string {
  return v.toLocaleString("id-ID", { maximumFractionDigits: digits, minimumFractionDigits: 0 });
}

export function signed(v: number, unit: string): string {
  return `${v > 0 ? "+" : ""}${num(v, 1)}${unit}`;
}

export function metricText(m: TrendMetric, format: (v: number) => string): string {
  return m.value === null ? "—" : format(m.value);
}

export function scoreColor(score: number): string {
  if (score >= 75) return "#1652F0";
  if (score >= 55) return "#0EA5E9";
  if (score >= 35) return "#F59E0B";
  return "#EF4444";
}
