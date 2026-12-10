import {
  BarChart3,
  Filter,
  Grid2x2,
  MapPin,
  Megaphone,
  Package,
  Truck,
  Users,
  Factory,
  type LucideIcon,
} from "lucide-react";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { formatNumber } from "@/lib/utils/format";

// Contracts of /api/v1/insight/heatmap (services/api/internal/insight/heatmap.go).
// Measures are omitted when zero.
export type Measures = Partial<
  Record<
    | "revenue" | "profit" | "costed_revenue" | "orders" | "units" | "all_orders" | "cancelled" | "returned"
    | "buyers" | "repeat_buyers" | "process_hours" | "processed" | "ship_due" | "ship_late"
    | "impressions" | "clicks" | "ad_orders" | "ad_spend" | "ad_gmv"
    | "stock_out" | "stock_in"
    | "purchase_orders" | "purchase_units" | "purchase_value",
    number
  >
>;

export type HeatmapGrid = {
  from: string;
  to: string;
  groups: { key: string; label: string; columns: { key: string; label: string; title: string }[] }[];
  rows: { key: string; label: string; sub: string; image_url: string; total: Measures }[];
  total_rows: number;
  cells: { r: number; c: number; m: Measures }[];
  total: Measures;
  note: string;
};

/** Totals of a period and of the one before it (null when its data is incomplete). */
export type HeatmapPeriods = {
  from: string;
  to: string;
  days: number;
  current: Measures;
  previous: Measures | null;
  previous_ads: Measures | null;
  previous_from: string;
  previous_to: string;
  last_order_at: string;
};

export type HeatmapOverview = HeatmapPeriods & {
  peak_revenue: { label: string; value: number } | null;
  peak_orders: { label: string; value: number } | null;
  peak_conversion: { label: string; value: number } | null;
  daily_revenue: number;
  top_products: { name: string; sku: string; profit: number }[];
  insights: { tone: "positive" | "warning" | "info"; text: string }[];
};

export type Source = "orders" | "ads" | "stock" | "purchase";
export type RowDim =
  | "product" | "variant" | "category" | "store" | "courier" | "payment" | "province" | "city" | "campaign" | "supplier";
export type ColumnDim = "day" | "week" | "month" | "year" | "weekday_hour" | "weekday" | "hour";
export type TabId = "sales" | "conversion" | "product" | "marketing" | "customer" | "ops" | "geo" | "supplier" | "other";

export const TABS: { id: TabId; label: string; icon: LucideIcon }[] = [
  { id: "sales", label: "Revenue & Profit", icon: BarChart3 },
  { id: "conversion", label: "Conversion Rate", icon: Filter },
  { id: "product", label: "Produk & Stok", icon: Package },
  { id: "marketing", label: "Marketing & Iklan", icon: Megaphone },
  { id: "customer", label: "Customer", icon: Users },
  { id: "ops", label: "Operasional", icon: Truck },
  { id: "geo", label: "Geografis", icon: MapPin },
  { id: "supplier", label: "Supplier", icon: Factory },
  { id: "other", label: "Lainnya", icon: Grid2x2 },
];

export const ROW_LABEL: Record<RowDim, string> = {
  product: "Produk (SKU Induk)",
  variant: "Variasi (SKU)",
  category: "Kategori",
  store: "Toko",
  courier: "Ekspedisi",
  payment: "Metode Pembayaran",
  province: "Provinsi",
  city: "Kota",
  campaign: "Kampanye Iklan",
  supplier: "Supplier",
};

export const COLUMN_LABEL: Record<ColumnDim, string> = {
  day: "Tanggal × Jam",
  week: "Minggu × Hari",
  month: "Bulan × Tanggal",
  year: "Tahun × Bulan",
  weekday_hour: "Hari × Jam",
  weekday: "Hari dalam Minggu",
  hour: "Jam dalam Sehari",
};

const HOURLY: ColumnDim[] = ["day", "weekday_hour", "hour"];

/** Ads are kept per day here and purchase orders only have a date. */
export const hasHours = (source: Source) => source === "orders" || source === "stock";

export const columnsOf = (source: Source) =>
  (Object.keys(COLUMN_LABEL) as ColumnDim[]).filter((c) => hasHours(source) || !HOURLY.includes(c));

export const PERIODS: { column: ColumnDim; label: string }[] = [
  { column: "day", label: "Hari" },
  { column: "week", label: "Minggu" },
  { column: "month", label: "Bulan" },
  { column: "year", label: "Tahun" },
];

const pct = (v: number) => `${v.toLocaleString("id-ID", { maximumFractionDigits: 2 })}%`;
const hours = (v: number) => `${v.toLocaleString("id-ID", { maximumFractionDigits: 1 })} jam`;
const times = (v: number) => `${v.toLocaleString("id-ID", { maximumFractionDigits: 2 })}×`;

/** A ratio has no value without its denominator; that is not the same as 0. */
const ratio = (a = 0, b = 0, k = 1) => (b > 0 ? (a / b) * k : null);

export const marginOf = (m: Measures) => ratio(m.profit, m.costed_revenue, 100);
export const conversionOf = (m: Measures) => ratio(m.ad_orders, m.clicks, 100);

export type Metric = {
  id: string;
  tab: TabId;
  label: string;
  source: Source;
  /** Base measure that picks and orders the rows. */
  rank: keyof Measures;
  rows: RowDim[];
  value: (m: Measures) => number | null;
  format: (v: number) => string;
  /** Short form for the colour legend. */
  compact?: (v: number) => string;
  /** Amounts start the colour scale at 0, ratios at their lowest value. */
  ratio?: boolean;
  hint?: string;
};

const SALES_ROWS: RowDim[] = ["product", "variant", "category", "store", "courier", "payment"];
const ADS_ROWS: RowDim[] = ["product", "category", "campaign", "store"];
const PROFIT_HINT = "Profit = revenue − HPP − biaya marketplace, sebelum iklan dan operasional. Produk tanpa HPP tidak dihitung.";
const ADS_HINT = "Dari Iklan Shopee, per hari. Konversi per jam ada di tab Conversion Rate.";

export const METRICS: Metric[] = [
  { id: "revenue", tab: "sales", label: "Revenue", source: "orders", rank: "revenue", rows: SALES_ROWS, value: (m) => m.revenue ?? 0, format: formatIDR, compact: formatIDRCompact },
  { id: "profit", tab: "sales", label: "Profit", source: "orders", rank: "profit", rows: SALES_ROWS, value: (m) => (m.costed_revenue ? (m.profit ?? 0) : null), format: formatIDR, compact: formatIDRCompact, hint: PROFIT_HINT },
  { id: "margin", tab: "sales", label: "Profit Margin", source: "orders", rank: "revenue", rows: SALES_ROWS, value: marginOf, format: pct, ratio: true, hint: PROFIT_HINT },
  { id: "orders", tab: "sales", label: "Jumlah Order", source: "orders", rank: "orders", rows: SALES_ROWS, value: (m) => m.orders ?? 0, format: formatNumber },
  { id: "aov", tab: "sales", label: "Nilai per Order", source: "orders", rank: "revenue", rows: SALES_ROWS, value: (m) => ratio(m.revenue, m.orders), format: formatIDR, compact: formatIDRCompact, ratio: true },

  { id: "units", tab: "product", label: "Unit Terjual", source: "orders", rank: "units", rows: ["product", "variant", "category", "store"], value: (m) => m.units ?? 0, format: formatNumber },
  { id: "stock_out", tab: "product", label: "Stok Keluar", source: "stock", rank: "stock_out", rows: ["product", "variant", "category"], value: (m) => m.stock_out ?? 0, format: formatNumber, hint: "Dari buku besar stok, tanpa saldo awal." },
  { id: "stock_in", tab: "product", label: "Stok Masuk", source: "stock", rank: "stock_in", rows: ["product", "variant", "category"], value: (m) => m.stock_in ?? 0, format: formatNumber, hint: "Dari buku besar stok, tanpa saldo awal." },
  { id: "return_rate", tab: "product", label: "Tingkat Retur", source: "orders", rank: "returned", rows: ["product", "variant", "category", "courier"], value: (m) => ratio(m.returned, m.orders, 100), format: pct, ratio: true, hint: "Hanya menampilkan baris yang memiliki retur." },

  { id: "roas", tab: "marketing", label: "ROAS Iklan", source: "ads", rank: "ad_spend", rows: ADS_ROWS, value: (m) => ratio(m.ad_gmv, m.ad_spend), format: times, ratio: true, hint: ADS_HINT },
  { id: "ad_spend", tab: "marketing", label: "Biaya Iklan", source: "ads", rank: "ad_spend", rows: ADS_ROWS, value: (m) => m.ad_spend ?? 0, format: formatIDR, compact: formatIDRCompact, hint: ADS_HINT },
  { id: "clicks", tab: "marketing", label: "Klik Iklan", source: "ads", rank: "clicks", rows: ADS_ROWS, value: (m) => m.clicks ?? 0, format: formatNumber, hint: ADS_HINT },
  { id: "ad_orders", tab: "marketing", label: "Order dari Iklan", source: "ads", rank: "ad_orders", rows: ADS_ROWS, value: (m) => m.ad_orders ?? 0, format: formatNumber, hint: ADS_HINT },
  { id: "conversion", tab: "marketing", label: "Konversi Iklan", source: "ads", rank: "clicks", rows: ADS_ROWS, value: conversionOf, format: pct, ratio: true, hint: `Order iklan ÷ klik iklan. ${ADS_HINT}` },
  { id: "ctr", tab: "marketing", label: "CTR Iklan", source: "ads", rank: "clicks", rows: ADS_ROWS, value: (m) => ratio(m.clicks, m.impressions, 100), format: pct, ratio: true, hint: `Klik ÷ tayangan. ${ADS_HINT}` },

  { id: "buyers", tab: "customer", label: "Pembeli Unik", source: "orders", rank: "buyers", rows: SALES_ROWS, value: (m) => m.buyers ?? 0, format: formatNumber },
  { id: "repeat_rate", tab: "customer", label: "Pembeli Berulang", source: "orders", rank: "buyers", rows: SALES_ROWS, value: (m) => ratio(m.repeat_buyers, m.buyers, 100), format: pct, ratio: true, hint: "Porsi pembeli yang pernah order sebelumnya, sejak data order pertama di PROViO." },

  { id: "process_time", tab: "ops", label: "Waktu Proses Kirim", source: "orders", rank: "orders", rows: ["courier", "product", "category", "store"], value: (m) => ratio(m.process_hours, m.processed), format: hours, ratio: true, hint: "Rata-rata jam dari pembayaran sampai paket dikirim." },
  { id: "late_rate", tab: "ops", label: "Keterlambatan Kirim", source: "orders", rank: "orders", rows: ["courier", "product", "category", "store"], value: (m) => ratio(m.ship_late, m.ship_due, 100), format: pct, ratio: true, hint: "Order yang dikirim melewati batas kirim." },
  { id: "cancel_rate", tab: "ops", label: "Tingkat Pembatalan", source: "orders", rank: "orders", rows: ["product", "category", "payment", "store"], value: (m) => ratio(m.cancelled, m.all_orders, 100), format: pct, ratio: true },

  { id: "geo_revenue", tab: "geo", label: "Revenue per Wilayah", source: "orders", rank: "revenue", rows: ["province", "city"], value: (m) => m.revenue ?? 0, format: formatIDR, compact: formatIDRCompact },
  { id: "geo_orders", tab: "geo", label: "Order per Wilayah", source: "orders", rank: "orders", rows: ["province", "city"], value: (m) => m.orders ?? 0, format: formatNumber },

  { id: "purchase_value", tab: "supplier", label: "Nilai Pembelian", source: "purchase", rank: "purchase_value", rows: ["supplier", "product"], value: (m) => m.purchase_value ?? 0, format: formatIDR, compact: formatIDRCompact, hint: "Jumlah × harga satuan PO, tanpa draft dan PO batal." },
  { id: "purchase_units", tab: "supplier", label: "Unit Dipesan", source: "purchase", rank: "purchase_units", rows: ["supplier", "product"], value: (m) => m.purchase_units ?? 0, format: formatNumber },
  { id: "purchase_orders", tab: "supplier", label: "Jumlah PO", source: "purchase", rank: "purchase_orders", rows: ["supplier", "product"], value: (m) => m.purchase_orders ?? 0, format: formatNumber },

  { id: "payment_orders", tab: "other", label: "Order per Metode Bayar", source: "orders", rank: "orders", rows: ["payment", "courier", "store", "category"], value: (m) => m.orders ?? 0, format: formatNumber },
  { id: "cancelled", tab: "other", label: "Order Dibatalkan", source: "orders", rank: "cancelled", rows: ["payment", "product", "category", "store"], value: (m) => m.cancelled ?? 0, format: formatNumber },
];

export const metricById = (id: string) => METRICS.find((m) => m.id === id) ?? METRICS[0];

/** Lines of the cell tooltip and of the CSV, per source. */
export const DETAILS: Record<Source, { label: string; color: string; text: (m: Measures) => string }[]> = {
  orders: [
    { label: "Revenue", color: "#34D399", text: (m) => formatIDR(m.revenue ?? 0) },
    { label: "Profit", color: "#38BDF8", text: (m) => (m.costed_revenue ? formatIDR(m.profit ?? 0) : "HPP belum ada") },
    { label: "Margin", color: "#FACC15", text: (m) => fmt(marginOf(m), pct) },
    { label: "Order", color: "#FB923C", text: (m) => formatNumber(m.orders ?? 0) },
    { label: "Dibatalkan", color: "#F87171", text: (m) => formatNumber(m.cancelled ?? 0) },
  ],
  ads: [
    { label: "Klik", color: "#38BDF8", text: (m) => formatNumber(m.clicks ?? 0) },
    { label: "Order iklan", color: "#FB923C", text: (m) => formatNumber(m.ad_orders ?? 0) },
    { label: "Konversi", color: "#FACC15", text: (m) => fmt(conversionOf(m), pct) },
    { label: "Biaya", color: "#F87171", text: (m) => formatIDR(m.ad_spend ?? 0) },
    { label: "ROAS", color: "#34D399", text: (m) => fmt(ratio(m.ad_gmv, m.ad_spend), times) },
  ],
  stock: [
    { label: "Stok keluar", color: "#FB923C", text: (m) => formatNumber(m.stock_out ?? 0) },
    { label: "Stok masuk", color: "#34D399", text: (m) => formatNumber(m.stock_in ?? 0) },
  ],
  purchase: [
    { label: "Nilai", color: "#34D399", text: (m) => formatIDR(m.purchase_value ?? 0) },
    { label: "Unit", color: "#38BDF8", text: (m) => formatNumber(m.purchase_units ?? 0) },
    { label: "PO", color: "#FACC15", text: (m) => formatNumber(m.purchase_orders ?? 0) },
  ],
};

export const fmt = (v: number | null, f: (v: number) => string) => (v === null ? "—" : f(v));

// ---------------------------------------------------------------------------
// Colour scale
// ---------------------------------------------------------------------------

export type PaletteId = "spectrum" | "blue";

export const PALETTES: Record<PaletteId, { label: string; stops: string[] }> = {
  spectrum: { label: "Spektrum", stops: ["#2F6BFF", "#45C4F5", "#6FE7C8", "#B5F06A", "#FFE93B", "#FF9F45", "#F5384B"] },
  blue: { label: "Biru (ramah buta warna)", stops: ["#E3EEFF", "#A9CBFF", "#6BA3FB", "#2F74EA", "#123F9E"] },
};

export const gradientOf = (p: PaletteId) => `linear-gradient(90deg, ${PALETTES[p].stops.join(", ")})`;

export function colorAt(p: PaletteId, t: number): string {
  const { stops } = PALETTES[p];
  const x = Math.min(1, Math.max(0, t)) * (stops.length - 1);
  const i = Math.min(stops.length - 2, Math.floor(x));
  const part = (hex: string, k: number) => parseInt(hex.slice(1 + k * 2, 3 + k * 2), 16);
  const rgb = [0, 1, 2].map((k) => Math.round(part(stops[i], k) + (part(stops[i + 1], k) - part(stops[i], k)) * (x - i)));
  return `rgb(${rgb.join(",")})`;
}

export type ScaleMode = "rank" | "linear";

/**
 * Colours of the cell values. "rank" spreads the colours evenly over the
 * distinct values, so one bestseller does not flatten every other row to blue;
 * "linear" follows the amounts and caps the top 2% as outliers.
 */
export function makeScale(values: number[], mode: ScaleMode, palette: PaletteId, fromZero: boolean) {
  const sorted = [...values].sort((a, b) => a - b);
  const distinct = [...new Set(sorted)];
  const min = sorted[0] ?? 0;
  const max = sorted[sorted.length - 1] ?? 0;
  if (mode === "rank") {
    const at = new Map(distinct.map((v, i) => [v, distinct.length > 1 ? i / (distinct.length - 1) : 1]));
    return { min, max, color: (v: number) => colorAt(palette, at.get(v) ?? 0) };
  }
  const lo = fromZero ? Math.min(0, min) : min;
  const hi = sorted.length > 50 ? sorted[Math.floor((sorted.length - 1) * 0.98)] : max;
  return { min: lo, max, color: (v: number) => colorAt(palette, hi > lo ? (v - lo) / (hi - lo) : 1) };
}

/**
 * Six round ticks over the bulk of the values, with the colour running between
 * the first and the last; values outside them take the end colours.
 */
export function tickScale(values: number[], palette: PaletteId, whole: boolean) {
  const sorted = [...values].sort((a, b) => a - b);
  const at = (q: number) => sorted[Math.round((sorted.length - 1) * q)] ?? 0;
  const [lo, hi] = [at(0.05), at(0.95)];
  const steps = whole ? [1, 2, 3, 4, 5, 10, 20, 50, 100, 200, 500, 1000, 5000] : [0.05, 0.1, 0.2, 0.25, 0.5, 1, 2, 2.5, 5, 10, 20];
  const step = steps.find((x) => Math.floor(lo / x) * x + 5 * x >= hi) ?? steps[steps.length - 1];
  const start = Math.floor(lo / step) * step;
  const place = (v: number) => Math.min(1, Math.max(0, (v - start) / (5 * step)));
  return {
    ticks: Array.from({ length: 6 }, (_, i) => Number((start + i * step).toFixed(2))),
    /** Position on the scale, 0–1. */
    place,
    color: (v: number) => colorAt(palette, place(v)),
  };
}
