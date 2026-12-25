"use client";

import { useQuery } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowDownRight,
  ArrowUpRight,
  BarChart3,
  Boxes,
  CalendarRange,
  CheckCircle2,
  ChevronRight,
  Flame,
  Info,
  Loader2,
  Megaphone,
  PackageX,
  RefreshCw,
  ShoppingCart,
  Sparkles,
  Store,
  TrendingDown,
  TrendingUp,
  X,
} from "lucide-react";
import { useMemo, useState } from "react";
import {
  Area,
  AreaChart,
  CartesianGrid,
  Legend,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { GrowthShell, useGrowthUI } from "@/features/growth/growth-shell";
import { formatRupiah } from "@/features/growth/types";
import { api, errorMessage } from "@/lib/api/client";
import { cn, formatNumber } from "@/lib/utils/format";

type SalesPeriodMetrics = {
  from: string;
  to: string;
  days: number;
  valid_orders: number;
  cancelled_orders: number;
  item_sales: number;
  refunds: number;
  net_sales: number;
  sales_per_day: number;
  orders_per_day: number;
  aov: number;
};

type SalesDecomposition = {
  total_delta: number;
  day_gap_effect: number;
  order_volume_effect: number;
  aov_effect: number;
  equal_day_rate_delta: number;
  net_sales_delta_pct: number;
  sales_per_day_delta: number;
  sales_per_day_delta_pct: number;
  orders_per_day_delta: number;
  orders_per_day_delta_pct: number;
  aov_delta: number;
  aov_delta_pct: number;
  day_gap: number;
};

type StoreComparisonRow = {
  seller_store_id: string;
  store_name: string;
  store_code: string;
  platform: string;
  net_sales_a: number;
  net_sales_b: number;
  net_sales_delta: number;
  net_sales_delta_pct: number;
  sales_per_day_a: number;
  sales_per_day_b: number;
  sales_per_day_delta_pct: number;
  orders_a: number;
  orders_b: number;
  aov_a: number;
  aov_b: number;
  share_of_drop_pct: number;
};

type DailyComparisonPoint = {
  day_index: number;
  date_a: string;
  net_sales_a: number;
  orders_a: number;
  ad_spend_a: number;
  ad_revenue_a: number;
  date_b: string;
  net_sales_b: number;
  orders_b: number;
  ad_spend_b: number;
  ad_revenue_b: number;
};

type SKUComparisonRow = {
  sku: string;
  product_name: string;
  variation_name: string;
  qty_a: number;
  qty_b: number;
  qty_delta: number;
  sales_a: number;
  sales_b: number;
  sales_delta: number;
  sales_delta_pct: number;
  cogs_a: number;
  cogs_b: number;
  mkt_fees_a: number;
  mkt_fees_b: number;
  profit_a: number;
  profit_b: number;
  profit_delta: number;
  profit_margin_a: number;
  profit_margin_b: number;
  avg_price_a: number;
  avg_price_b: number;
  avg_price_delta_pct: number;
  ad_spend_a: number;
  ad_spend_b: number;
  ad_gmv_a: number;
  ad_gmv_b: number;
  ad_roas_a: number;
  ad_roas_b: number;
  ad_impressions_a: number;
  ad_impressions_b: number;
  ad_clicks_a: number;
  ad_clicks_b: number;
  ad_ctr_a: number;
  ad_ctr_b: number;
  ad_orders_a: number;
  ad_orders_b: number;
  ad_conv_rate_a: number;
  ad_conv_rate_b: number;
  on_hand_stock: number;
  available_stock: number;
  shopee_reported_qty: number;
  driver_tag: "STOK_HABIS" | "STOK_MENIPIS" | "IKLAN_TURUN" | "KONVERSI_TURUN" | "HARGA_NAIK" | "TURUN_PERMINTAAN" | "NAIK" | string;
  diagnosis_reason: string;
};

type AdsPeriodMetrics = {
  impressions: number;
  clicks: number;
  ctr_pct: number;
  spend: number;
  spend_per_day: number;
  orders: number;
  gmv: number;
  roas: number;
  conv_rate_pct: number;
  cpa: number;
  ad_share_of_sales_pct: number;
};

type AdsComparisonSummary = {
  period_a: AdsPeriodMetrics;
  period_b: AdsPeriodMetrics;
  spend_delta: number;
  spend_delta_pct: number;
  spend_per_day_delta_pct: number;
  impressions_delta_pct: number;
  clicks_delta_pct: number;
  orders_delta_pct: number;
  gmv_delta: number;
  gmv_delta_pct: number;
  roas_delta: number;
  conv_rate_delta_pct: number;
};

type SalesInsightItem = {
  severity: "critical" | "warning" | "info" | "positive" | string;
  category: string;
  title: string;
  detail: string;
  impact?: string;
};

type SalesAnalysisReport = {
  period_a: SalesPeriodMetrics;
  period_b: SalesPeriodMetrics;
  comparison: SalesDecomposition;
  stores: StoreComparisonRow[];
  daily_series: DailyComparisonPoint[];
  top_dropping_skus: SKUComparisonRow[];
  stockout_skus: SKUComparisonRow[];
  top_growing_skus: SKUComparisonRow[];
  stockout_drop_total: number;
  low_stock_drop_total: number;
  demand_drop_total: number;
  stockout_sku_count: number;
  demand_drop_sku_count: number;
  ads: AdsComparisonSummary;
  insights: SalesInsightItem[];
};

type ChartMetric = "net_sales" | "orders" | "ad_revenue" | "ad_spend";
type SKUTab = "all_drops" | "stockout" | "demand_drop" | "growing";

const MONTHS_EN = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

function getJakartaDateParts(): { year: number; month: number; day: number } {
  try {
    const parts = new Intl.DateTimeFormat("en-CA", {
      timeZone: "Asia/Jakarta",
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
    }).formatToParts(new Date());
    const map = Object.fromEntries(parts.map((p) => [p.type, p.value]));
    return {
      year: Number(map.year),
      month: Number(map.month),
      day: Number(map.day),
    };
  } catch {
    const d = new Date();
    return { year: d.getFullYear(), month: d.getMonth() + 1, day: d.getDate() };
  }
}

function pad2(n: number): string {
  return String(n).padStart(2, "0");
}

function daysInMonth(year: number, month: number): number {
  return new Date(year, month, 0).getDate();
}

function buildMonthRange(year: number, month: number, matchDay?: number): { from: string; to: string } {
  const maxD = daysInMonth(year, month);
  const endD = matchDay ? Math.min(matchDay, maxD) : maxD;
  return {
    from: `${year}-${pad2(month)}-01`,
    to: `${year}-${pad2(month)}-${pad2(endD)}`,
  };
}

function formatShortDate(iso: string): string {
  if (!iso || iso.length < 10) return iso || "-";
  const [, m, d] = iso.split("-");
  const mi = Number(m) - 1;
  return `${Number(d)} ${MONTHS_EN[mi] ?? m}`;
}

function formatRangeBadge(from: string, to: string): string {
  if (!from || !to) return "-";
  return `${formatShortDate(from)} – ${formatShortDate(to)} ${to.slice(0, 4)}`;
}

function formatSignedIDR(v: number): string {
  if (v > 0) return `+${formatRupiah(v)}`;
  if (v < 0) return `-${formatRupiah(Math.abs(v))}`;
  return formatRupiah(0);
}

function formatSignedPct(v: number): string {
  if (!Number.isFinite(v)) return "0.0%";
  const rounded = Math.round(v * 10) / 10;
  return `${rounded > 0 ? "+" : ""}${rounded.toFixed(1)}%`;
}

function DeltaPill({ pct, invert = false }: { pct: number; invert?: boolean }) {
  const good = invert ? pct <= 0 : pct >= 0;
  const zero = Math.abs(pct) < 0.05;
  return (
    <span
      className={cn(
        "inline-flex items-center gap-0.5 rounded-full px-2 py-0.5 text-[11px] font-semibold",
        zero
          ? "bg-slate-500/15 text-slate-400"
          : good
            ? "bg-emerald-500/15 text-emerald-600 dark:text-emerald-400"
            : "bg-rose-500/15 text-rose-600 dark:text-rose-400",
      )}
    >
      {pct > 0 ? <ArrowUpRight className="h-3 w-3" /> : pct < 0 ? <ArrowDownRight className="h-3 w-3" /> : null}
      {formatSignedPct(pct)}
    </span>
  );
}

function DriverBadge({ tag, isDark }: { tag: string; isDark: boolean }) {
  switch (tag) {
    case "STOK_HABIS":
      return (
        <span
          className={cn(
            "inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10.5px] font-semibold",
            isDark
              ? "border-rose-500/40 bg-rose-500/15 text-rose-300"
              : "border-rose-200 bg-rose-50 text-rose-700",
          )}
        >
          <PackageX className="h-3 w-3" />
          Out of Stock
        </span>
      );
    case "STOK_MENIPIS":
      return (
        <span
          className={cn(
            "inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10.5px] font-semibold",
            isDark
              ? "border-amber-500/40 bg-amber-500/15 text-amber-300"
              : "border-amber-200 bg-amber-50 text-amber-700",
          )}
        >
          <AlertTriangle className="h-3 w-3" />
          Low Stock
        </span>
      );
    case "IKLAN_TURUN":
      return (
        <span
          className={cn(
            "inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10.5px] font-semibold",
            isDark
              ? "border-violet-500/40 bg-violet-500/15 text-violet-300"
              : "border-violet-200 bg-violet-50 text-violet-700",
          )}
        >
          <Megaphone className="h-3 w-3" />
          Ads / Traffic Cut
        </span>
      );
    case "KONVERSI_TURUN":
      return (
        <span
          className={cn(
            "inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10.5px] font-semibold",
            isDark
              ? "border-orange-500/40 bg-orange-500/15 text-orange-300"
              : "border-orange-200 bg-orange-50 text-orange-700",
          )}
        >
          <TrendingDown className="h-3 w-3" />
          Conversion Drop
        </span>
      );
    case "HARGA_NAIK":
      return (
        <span
          className={cn(
            "inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10.5px] font-semibold",
            isDark
              ? "border-indigo-500/40 bg-indigo-500/15 text-indigo-300"
              : "border-indigo-200 bg-indigo-50 text-indigo-700",
          )}
        >
          <TrendingUp className="h-3 w-3" />
          Price Increased
        </span>
      );
    case "NAIK":
      return (
        <span
          className={cn(
            "inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10.5px] font-semibold",
            isDark
              ? "border-emerald-500/40 bg-emerald-500/15 text-emerald-300"
              : "border-emerald-200 bg-emerald-50 text-emerald-700",
          )}
        >
          <TrendingUp className="h-3 w-3" />
          Growing
        </span>
      );
    default:
      return (
        <span
          className={cn(
            "inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10.5px] font-semibold",
            isDark
              ? "border-sky-500/40 bg-sky-500/15 text-sky-300"
              : "border-sky-200 bg-sky-50 text-sky-700",
          )}
        >
          <TrendingDown className="h-3 w-3" />
          Demand Drop
        </span>
      );
  }
}

function SalesAnalysisBody() {
  const { isDark, storeQueryParam } = useGrowthUI();
  const today = useMemo(() => getJakartaDateParts(), []);

  // Default: previous month MTD vs current month MTD
  const initialPrevMonth = today.month === 1 ? { year: today.year - 1, month: 12 } : { year: today.year, month: today.month - 1 };
  const initialRangeA = buildMonthRange(initialPrevMonth.year, initialPrevMonth.month, today.day);
  const initialRangeB = buildMonthRange(today.year, today.month, today.day);

  const [matchMTD, setMatchMTD] = useState(true);
  const [draftA, setDraftA] = useState(initialRangeA);
  const [draftB, setDraftB] = useState(initialRangeB);
  const [applied, setApplied] = useState({
    fromA: initialRangeA.from,
    toA: initialRangeA.to,
    fromB: initialRangeB.from,
    toB: initialRangeB.to,
  });

  const [chartMetric, setChartMetric] = useState<ChartMetric>("net_sales");
  const [skuTab, setSkuTab] = useState<SKUTab>("all_drops");
  const [skuSearch, setSkuSearch] = useState("");
  const [selectedInsight, setSelectedInsight] = useState<SalesInsightItem | null>(null);

  const presets = useMemo(() => {
    const curYear = today.year;
    const curMonth = today.month;
    const prevM = curMonth === 1 ? { y: curYear - 1, m: 12 } : { y: curYear, m: curMonth - 1 };
    const mtdDay = matchMTD ? today.day : undefined;

    return [
      {
        id: "mom",
        label: `${MONTHS_EN[prevM.m - 1]} vs ${MONTHS_EN[curMonth - 1]}`,
        fromA: buildMonthRange(prevM.y, prevM.m, mtdDay).from,
        toA: buildMonthRange(prevM.y, prevM.m, mtdDay).to,
        fromB: buildMonthRange(curYear, curMonth, today.day).from,
        toB: buildMonthRange(curYear, curMonth, today.day).to,
      },
      {
        id: "oct-dec",
        label: `October vs ${MONTHS_EN[curMonth - 1]}`,
        fromA: buildMonthRange(curYear, 10, mtdDay).from,
        toA: buildMonthRange(curYear, 10, mtdDay).to,
        fromB: buildMonthRange(curYear, curMonth, today.day).from,
        toB: buildMonthRange(curYear, curMonth, today.day).to,
      },
      {
        id: "sep-dec",
        label: `September vs ${MONTHS_EN[curMonth - 1]}`,
        fromA: buildMonthRange(curYear, 9, mtdDay).from,
        toA: buildMonthRange(curYear, 9, mtdDay).to,
        fromB: buildMonthRange(curYear, curMonth, today.day).from,
        toB: buildMonthRange(curYear, curMonth, today.day).to,
      },
      {
        id: "aug-dec",
        label: `August vs ${MONTHS_EN[curMonth - 1]}`,
        fromA: buildMonthRange(curYear, 8, mtdDay).from,
        toA: buildMonthRange(curYear, 8, mtdDay).to,
        fromB: buildMonthRange(curYear, curMonth, today.day).from,
        toB: buildMonthRange(curYear, curMonth, today.day).to,
      },
      {
        id: "jul-dec",
        label: `July vs ${MONTHS_EN[curMonth - 1]}`,
        fromA: buildMonthRange(curYear, 7, mtdDay).from,
        toA: buildMonthRange(curYear, 7, mtdDay).to,
        fromB: buildMonthRange(curYear, curMonth, today.day).from,
        toB: buildMonthRange(curYear, curMonth, today.day).to,
      },
    ];
  }, [today, matchMTD]);

  const applyPreset = (p: (typeof presets)[number]) => {
    setDraftA({ from: p.fromA, to: p.toA });
    setDraftB({ from: p.fromB, to: p.toB });
    setApplied({ fromA: p.fromA, toA: p.toA, fromB: p.fromB, toB: p.toB });
  };

  const applyCustomDates = () => {
    setApplied({
      fromA: draftA.from,
      toA: draftA.to,
      fromB: draftB.from,
      toB: draftB.to,
    });
  };

  const { data, isLoading, isFetching, error, refetch } = useQuery({
    queryKey: ["growth-sales-analysis", storeQueryParam, applied.fromA, applied.toA, applied.fromB, applied.toB],
    queryFn: () =>
      api<SalesAnalysisReport>("/growth/sales-analysis", {
        query: {
          from_a: applied.fromA,
          to_a: applied.toA,
          from_b: applied.fromB,
          to_b: applied.toB,
          store_id: storeQueryParam || undefined,
        },
      }),
  });

  const surface = isDark
    ? "border-slate-800 bg-slate-900/80 text-slate-100"
    : "border-slate-200/80 bg-white text-slate-900 shadow-xs";
  const mutedText = isDark ? "text-slate-400" : "text-slate-500";
  const subSurface = isDark ? "border-slate-800 bg-slate-950/60" : "border-slate-200/70 bg-slate-50/70";

  const chartData = useMemo(() => {
    if (!data?.daily_series) return [];
    return data.daily_series.map((d) => {
      const label = `D${d.day_index}`;
      switch (chartMetric) {
        case "orders":
          return { ...d, label, valA: d.orders_a, valB: d.orders_b };
        case "ad_revenue":
          return { ...d, label, valA: d.ad_revenue_a, valB: d.ad_revenue_b };
        case "ad_spend":
          return { ...d, label, valA: d.ad_spend_a, valB: d.ad_spend_b };
        default:
          return { ...d, label, valA: d.net_sales_a, valB: d.net_sales_b };
      }
    });
  }, [data, chartMetric]);

  const activeSKURows = useMemo(() => {
    if (!data) return [];
    let list: SKUComparisonRow[] = [];
    if (skuTab === "all_drops") list = data.top_dropping_skus ?? [];
    else if (skuTab === "stockout") list = data.stockout_skus ?? [];
    else if (skuTab === "demand_drop")
      list = (data.top_dropping_skus ?? []).filter(
        (r) => r.driver_tag !== "STOK_HABIS" && r.driver_tag !== "STOK_MENIPIS" && r.driver_tag !== "NAIK",
      );
    else list = data.top_growing_skus ?? [];

    const q = skuSearch.trim().toLowerCase();
    if (!q) return list;
    return list.filter(
      (r) =>
        r.sku.toLowerCase().includes(q) ||
        r.product_name.toLowerCase().includes(q) ||
        r.variation_name.toLowerCase().includes(q),
    );
  }, [data, skuTab, skuSearch]);

  const periodALabel = data ? formatRangeBadge(data.period_a.from, data.period_a.to) : formatRangeBadge(applied.fromA, applied.toA);
  const periodBLabel = data ? formatRangeBadge(data.period_b.from, data.period_b.to) : formatRangeBadge(applied.fromB, applied.toB);

  return (
    <div className="space-y-5">
      {/* Filter & Period Selector Panel */}
      <div className={cn("rounded-2xl border p-4 sm:p-5", surface)}>
        <div className="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
          <div className="flex flex-wrap items-center gap-2">
            <span className={cn("inline-flex items-center gap-1.5 text-[12px] font-semibold", mutedText)}>
              <CalendarRange className="h-4 w-4 text-[#007AFF]" />
              Quick Presets:
            </span>
            {presets.map((p) => {
              const active =
                applied.fromA === p.fromA &&
                applied.toA === p.toA &&
                applied.fromB === p.fromB &&
                applied.toB === p.toB;
              return (
                <button
                  key={p.id}
                  type="button"
                  onClick={() => applyPreset(p)}
                  className={cn(
                    "rounded-xl border px-3 py-1.5 text-[12px] font-medium transition",
                    active
                      ? "border-[#007AFF] bg-[#007AFF] text-white shadow-xs"
                      : isDark
                        ? "border-slate-700 bg-slate-800/80 text-slate-300 hover:bg-slate-800"
                        : "border-slate-200 bg-slate-50 text-slate-700 hover:bg-blue-50/70 hover:text-[#0066CC]",
                  )}
                >
                  {p.label}
                </button>
              );
            })}
          </div>

          <label className="inline-flex cursor-pointer items-center gap-2 text-[12px] font-medium">
            <input
              type="checkbox"
              checked={matchMTD}
              onChange={(e) => {
                const next = e.target.checked;
                setMatchMTD(next);
                const monthA = Number(draftA.from.slice(5, 7));
                const yearA = Number(draftA.from.slice(0, 4));
                if (yearA > 0 && monthA >= 1 && monthA <= 12) {
                  const updatedA = buildMonthRange(yearA, monthA, next ? today.day : undefined);
                  setDraftA(updatedA);
                  setApplied((prev) => ({ ...prev, fromA: updatedA.from, toA: updatedA.to }));
                }
              }}
              className="h-4 w-4 rounded border-slate-300 accent-[#007AFF]"
            />
            <span className={mutedText}>Samakan jumlah hari MTD (tgl 1–{today.day})</span>
          </label>
        </div>

        <div className="mt-4 grid grid-cols-1 gap-3 md:grid-cols-12 md:items-end">
          <div className={cn("rounded-xl border p-3 md:col-span-5", subSurface)}>
            <div className="mb-1.5 flex items-center justify-between text-[11px] font-semibold uppercase tracking-wide">
              <span className="text-slate-500 dark:text-slate-400">Period A (Baseline / Comparison)</span>
              <span className="rounded bg-slate-500/15 px-1.5 py-0.5 text-[10px] text-slate-500 dark:text-slate-300">
                Dashed Line
              </span>
            </div>
            <div className="flex items-center gap-2">
              <input
                type="date"
                value={draftA.from}
                onChange={(e) => setDraftA((s) => ({ ...s, from: e.target.value }))}
                className={cn(
                  "w-full rounded-lg border px-2.5 py-1.5 text-[12.5px]",
                  isDark ? "border-slate-700 bg-slate-900 text-white" : "border-slate-200 bg-white text-slate-900",
                )}
              />
              <span className={mutedText}>to</span>
              <input
                type="date"
                value={draftA.to}
                onChange={(e) => setDraftA((s) => ({ ...s, to: e.target.value }))}
                className={cn(
                  "w-full rounded-lg border px-2.5 py-1.5 text-[12.5px]",
                  isDark ? "border-slate-700 bg-slate-900 text-white" : "border-slate-200 bg-white text-slate-900",
                )}
              />
            </div>
          </div>

          <div className={cn("rounded-xl border p-3 md:col-span-5", subSurface)}>
            <div className="mb-1.5 flex items-center justify-between text-[11px] font-semibold uppercase tracking-wide">
              <span className="text-[#007AFF]">Period B (Analyzed Period)</span>
              <span className="rounded bg-[#007AFF]/15 px-1.5 py-0.5 text-[10px] text-[#007AFF]">
                Primary Line
              </span>
            </div>
            <div className="flex items-center gap-2">
              <input
                type="date"
                value={draftB.from}
                onChange={(e) => setDraftB((s) => ({ ...s, from: e.target.value }))}
                className={cn(
                  "w-full rounded-lg border px-2.5 py-1.5 text-[12.5px]",
                  isDark ? "border-slate-700 bg-slate-900 text-white" : "border-slate-200 bg-white text-slate-900",
                )}
              />
              <span className={mutedText}>to</span>
              <input
                type="date"
                value={draftB.to}
                onChange={(e) => setDraftB((s) => ({ ...s, to: e.target.value }))}
                className={cn(
                  "w-full rounded-lg border px-2.5 py-1.5 text-[12.5px]",
                  isDark ? "border-slate-700 bg-slate-900 text-white" : "border-slate-200 bg-white text-slate-900",
                )}
              />
            </div>
          </div>

          <div className="flex gap-2 md:col-span-2">
            <button
              type="button"
              onClick={applyCustomDates}
              className="inline-flex h-10 flex-1 items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[13px] font-semibold text-white shadow-xs transition hover:bg-[#0066CC]"
            >
              {isFetching ? <Loader2 className="h-4 w-4 animate-spin" /> : <BarChart3 className="h-4 w-4" />}
              Analyze
            </button>
            <button
              type="button"
              onClick={() => refetch()}
              title="Refresh data"
              className={cn(
                "inline-flex h-10 w-10 items-center justify-center rounded-xl border transition",
                isDark ? "border-slate-700 bg-slate-800 text-slate-300 hover:bg-slate-700" : "border-slate-200 bg-white text-slate-600 hover:bg-slate-50",
              )}
            >
              <RefreshCw className={cn("h-4 w-4", isFetching && "animate-spin")} />
            </button>
          </div>
        </div>
      </div>

      {isLoading ? (
        <div className={cn("flex min-h-[260px] flex-col items-center justify-center gap-2 rounded-2xl border p-8", surface)}>
          <Loader2 className="h-7 w-7 animate-spin text-[#007AFF]" />
          <p className={cn("text-[13px]", mutedText)}>Menganalisa perbandingan penjualan, stok SKU, dan Iklan Shopee...</p>
        </div>
      ) : error ? (
        <div className={cn("rounded-2xl border p-5", isDark ? "border-rose-500/40 bg-rose-950/30 text-rose-200" : "border-rose-200 bg-rose-50 text-rose-800")}>
          <div className="flex items-center gap-2 font-semibold">
            <AlertTriangle className="h-4 w-4" />
            Failed to load sales analysis
          </div>
          <p className="mt-1 text-[13px] opacity-90">{errorMessage(error)}</p>
        </div>
      ) : data ? (
        <>
          {/* 1. Executive Diagnostic Insights */}
          <div className={cn("rounded-2xl border p-4 sm:p-5", surface)}>
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Sparkles className="h-4 w-4 text-[#007AFF]" />
                <h2 className="text-[15px] font-bold">Sales Variance Diagnosis</h2>
              </div>
              <span className={cn("text-[12px]", mutedText)}>
                {periodALabel} ({data.period_a.days}d) vs {periodBLabel} ({data.period_b.days}d)
              </span>
            </div>

            <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
              {data.insights.map((ins, idx) => {
                const badgeStyle =
                  ins.severity === "critical"
                    ? isDark
                      ? "border-rose-500/35 bg-rose-500/10"
                      : "border-rose-200 bg-rose-50/70"
                    : ins.severity === "warning"
                      ? isDark
                        ? "border-amber-500/35 bg-amber-500/10"
                        : "border-amber-200 bg-amber-50/70"
                      : ins.severity === "positive"
                        ? isDark
                          ? "border-emerald-500/35 bg-emerald-500/10"
                          : "border-emerald-200 bg-emerald-50/70"
                        : isDark
                          ? "border-blue-500/35 bg-blue-500/10"
                          : "border-blue-200 bg-blue-50/70";

                const Icon =
                  ins.severity === "critical"
                    ? AlertTriangle
                    : ins.severity === "warning"
                      ? Flame
                      : ins.severity === "positive"
                        ? CheckCircle2
                        : Info;

                const iconColor =
                  ins.severity === "critical"
                    ? "text-rose-500"
                    : ins.severity === "warning"
                      ? "text-amber-500"
                      : ins.severity === "positive"
                        ? "text-emerald-500"
                        : "text-blue-500";

                return (
                  <button
                    key={idx}
                    type="button"
                    onClick={() => setSelectedInsight(ins)}
                    className={cn(
                      "group rounded-xl border p-3.5 text-left transition hover:-translate-y-0.5 hover:shadow-sm focus:outline-none focus:ring-2 focus:ring-[#007AFF]/40",
                      badgeStyle,
                    )}
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div className="flex items-center gap-1.5 font-semibold text-[13px]">
                        <Icon className={cn("h-4 w-4 shrink-0", iconColor)} />
                        <span>{ins.title}</span>
                      </div>
                      {ins.impact && (
                        <span className="shrink-0 rounded-md bg-black/5 px-1.5 py-0.5 text-[11px] font-bold dark:bg-white/10">
                          {ins.impact}
                        </span>
                      )}
                    </div>
                    <p className={cn("mt-1.5 text-[12px] leading-relaxed", isDark ? "text-slate-300" : "text-slate-600")}>
                      {ins.detail}
                    </p>
                    <div className="mt-2 inline-flex items-center gap-1 text-[11px] font-semibold text-[#007AFF] group-hover:underline">
                      <span>Lihat detail</span>
                      <ChevronRight className="h-3.5 w-3.5 transition-transform group-hover:translate-x-0.5" />
                    </div>
                  </button>
                );
              })}
            </div>
          </div>

          {/* 2. 4 Main KPI Cards */}
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <div className={cn("rounded-2xl border p-4", surface)}>
              <div className="flex items-center justify-between">
                <span className={cn("text-[12px] font-medium", mutedText)}>Net Sales</span>
                <DeltaPill pct={data.comparison.net_sales_delta_pct} />
              </div>
              <div className="mt-2 text-[22px] font-bold tracking-tight">{formatRupiah(data.period_b.net_sales)}</div>
              <div className={cn("mt-1 flex items-center justify-between text-[11.5px]", mutedText)}>
                <span>Baseline: {formatRupiah(data.period_a.net_sales)}</span>
                <span className={cn("font-semibold", data.comparison.total_delta < 0 ? "text-rose-500" : "text-emerald-500")}>
                  {formatSignedIDR(data.comparison.total_delta)}
                </span>
              </div>
            </div>

            <div className={cn("rounded-2xl border p-4", surface)}>
              <div className="flex items-center justify-between">
                <span className={cn("text-[12px] font-medium", mutedText)}>Daily Sales Velocity</span>
                <DeltaPill pct={data.comparison.sales_per_day_delta_pct} />
              </div>
              <div className="mt-2 text-[22px] font-bold tracking-tight">{formatRupiah(data.period_b.sales_per_day)}</div>
              <div className={cn("mt-1 flex items-center justify-between text-[11.5px]", mutedText)}>
                <span>Baseline: {formatRupiah(data.period_a.sales_per_day)}/day</span>
                <span className={cn("font-semibold", data.comparison.sales_per_day_delta < 0 ? "text-rose-500" : "text-emerald-500")}>
                  {formatSignedIDR(data.comparison.sales_per_day_delta)}/day
                </span>
              </div>
            </div>

            <div className={cn("rounded-2xl border p-4", surface)}>
              <div className="flex items-center justify-between">
                <span className={cn("text-[12px] font-medium", mutedText)}>Valid Orders / Day</span>
                <DeltaPill pct={data.comparison.orders_per_day_delta_pct} />
              </div>
              <div className="mt-2 text-[22px] font-bold tracking-tight">
                {data.period_b.orders_per_day.toFixed(1)} <span className="text-[13px] font-normal">orders/day</span>
              </div>
              <div className={cn("mt-1 flex items-center justify-between text-[11.5px]", mutedText)}>
                <span>
                  Total: {formatNumber(data.period_b.valid_orders)} vs {formatNumber(data.period_a.valid_orders)}
                </span>
                <span>({data.period_a.orders_per_day.toFixed(1)}/day)</span>
              </div>
            </div>

            <div className={cn("rounded-2xl border p-4", surface)}>
              <div className="flex items-center justify-between">
                <span className={cn("text-[12px] font-medium", mutedText)}>Average Order Value (AOV)</span>
                <DeltaPill pct={data.comparison.aov_delta_pct} />
              </div>
              <div className="mt-2 text-[22px] font-bold tracking-tight">{formatRupiah(data.period_b.aov)}</div>
              <div className={cn("mt-1 flex items-center justify-between text-[11.5px]", mutedText)}>
                <span>Baseline: {formatRupiah(data.period_a.aov)}</span>
                <span className={cn("font-semibold", data.comparison.aov_delta < 0 ? "text-rose-500" : "text-emerald-500")}>
                  {formatSignedIDR(data.comparison.aov_delta)}
                </span>
              </div>
            </div>
          </div>

          {/* 3. Mathematical Waterfall Decomposition */}
          <div className={cn("rounded-2xl border p-4 sm:p-5", surface)}>
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <ShoppingCart className="h-4 w-4 text-[#007AFF]" />
                <h2 className="text-[14.5px] font-bold">Sales Variance Breakdown (Mathematical Decomposition)</h2>
              </div>
              <span className={cn("text-[12px]", mutedText)}>
                Beda Hari + Volume Order Harian + Perubahan AOV = Total Selisih
              </span>
            </div>

            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
              <div className={cn("rounded-xl border p-3", subSurface)}>
                <div className={cn("text-[11.5px] font-medium", mutedText)}>
                  1. Day-Count Gap Effect ({data.period_a.days} → {data.period_b.days}d)
                </div>
                <div className={cn("mt-1 text-[17px] font-bold", data.comparison.day_gap_effect < 0 ? "text-amber-500" : data.comparison.day_gap_effect > 0 ? "text-emerald-500" : "")}>
                  {formatSignedIDR(data.comparison.day_gap_effect)}
                </div>
                <div className={cn("mt-0.5 text-[11px]", mutedText)}>
                  {data.comparison.day_gap === 0
                    ? "Durasi periode sama (apple-to-apple)"
                    : `${Math.abs(data.comparison.day_gap)} hari × baseline ${formatRupiah(data.period_a.sales_per_day)}/hari`}
                </div>
              </div>

              <div className={cn("rounded-xl border p-3", subSurface)}>
                <div className={cn("text-[11.5px] font-medium", mutedText)}>2. Daily Order Volume Effect</div>
                <div className={cn("mt-1 text-[17px] font-bold", data.comparison.order_volume_effect < 0 ? "text-rose-500" : "text-emerald-500")}>
                  {formatSignedIDR(data.comparison.order_volume_effect)}
                </div>
                <div className={cn("mt-0.5 text-[11px]", mutedText)}>
                  {data.period_a.orders_per_day.toFixed(1)} → {data.period_b.orders_per_day.toFixed(1)} order/hari
                </div>
              </div>

              <div className={cn("rounded-xl border p-3", subSurface)}>
                <div className={cn("text-[11.5px] font-medium", mutedText)}>3. Order Value (AOV) Effect</div>
                <div className={cn("mt-1 text-[17px] font-bold", data.comparison.aov_effect < 0 ? "text-rose-500" : "text-emerald-500")}>
                  {formatSignedIDR(data.comparison.aov_effect)}
                </div>
                <div className={cn("mt-0.5 text-[11px]", mutedText)}>
                  {formatRupiah(data.period_a.aov)} → {formatRupiah(data.period_b.aov)} per order
                </div>
              </div>

              <div className={cn("rounded-xl border p-3", isDark ? "border-blue-500/35 bg-blue-500/10" : "border-blue-200 bg-blue-50/70")}>
                <div className={cn("text-[11.5px] font-semibold", isDark ? "text-blue-300" : "text-blue-700")}>
                  Total Variance (Period A → B)
                </div>
                <div className={cn("mt-1 text-[17px] font-bold", data.comparison.total_delta < 0 ? "text-rose-500" : "text-emerald-500")}>
                  {formatSignedIDR(data.comparison.total_delta)}
                </div>
                <div className={cn("mt-0.5 text-[11px]", mutedText)}>
                  Selisih kecepatan pada hari setara: {formatSignedIDR(data.comparison.equal_day_rate_delta)}
                </div>
              </div>
            </div>
          </div>

          {/* 4. Aligned Daily Chart */}
          <div className={cn("rounded-2xl border p-4 sm:p-5", surface)}>
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
              <div>
                <h2 className="text-[15px] font-bold">Aligned Daily Trend (Day 1 to End of Period)</h2>
                <p className={cn("text-[12px]", mutedText)}>
                  Perbandingan penjualan hari per hari antara {periodALabel} dan {periodBLabel}
                </p>
              </div>
              <div className={cn("inline-flex rounded-xl border p-0.5 text-[12px]", isDark ? "border-slate-800 bg-slate-950" : "border-slate-200 bg-slate-50")}>
                {[
                  { id: "net_sales", label: "Net Sales" },
                  { id: "orders", label: "Valid Orders" },
                  { id: "ad_revenue", label: "Ads GMV" },
                  { id: "ad_spend", label: "Ad Spend" },
                ].map((m) => (
                  <button
                    key={m.id}
                    type="button"
                    onClick={() => setChartMetric(m.id as ChartMetric)}
                    className={cn(
                      "rounded-lg px-2.5 py-1 font-medium transition",
                      chartMetric === m.id
                        ? "bg-[#007AFF] text-white"
                        : isDark
                          ? "text-slate-400 hover:text-white"
                          : "text-slate-600 hover:text-slate-900",
                    )}
                  >
                    {m.label}
                  </button>
                ))}
              </div>
            </div>

            <div className="h-[280px] w-full">
              <ResponsiveContainer width="100%" height="100%">
                <AreaChart data={chartData} margin={{ top: 10, right: 14, left: 4, bottom: 0 }}>
                  <defs>
                    <linearGradient id="gradB" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="5%" stopColor="#007AFF" stopOpacity={0.28} />
                      <stop offset="95%" stopColor="#007AFF" stopOpacity={0.02} />
                    </linearGradient>
                  </defs>
                  <CartesianGrid strokeDasharray="3 3" stroke={isDark ? "#1E293B" : "#E2E8F0"} />
                  <XAxis dataKey="label" tick={{ fontSize: 11, fill: isDark ? "#94A3B8" : "#64748B" }} />
                  <YAxis
                    tick={{ fontSize: 11, fill: isDark ? "#94A3B8" : "#64748B" }}
                    tickFormatter={(v: number) =>
                      chartMetric === "orders" ? String(v) : v >= 1_000_000 ? `${(v / 1_000_000).toFixed(1)}M` : `${Math.round(v / 1000)}K`
                    }
                  />
                  <Tooltip
                    contentStyle={{
                      backgroundColor: isDark ? "#0F172A" : "#FFFFFF",
                      borderColor: isDark ? "#334155" : "#E2E8F0",
                      borderRadius: "12px",
                      fontSize: "12px",
                    }}
                    formatter={(value, name) => {
                      const num = Number(value ?? 0);
                      const formatted = chartMetric === "orders" ? `${formatNumber(num)} orders` : formatRupiah(num);
                      return [formatted, name === "valB" ? `Period B (${periodBLabel})` : `Period A (${periodALabel})`];
                    }}
                    labelFormatter={(_, payload) => {
                      const row = payload?.[0]?.payload as DailyComparisonPoint | undefined;
                      if (!row) return "";
                      return `Day ${row.day_index} · A: ${formatShortDate(row.date_a)} | B: ${formatShortDate(row.date_b)}`;
                    }}
                  />
                  <Legend
                    formatter={(val) =>
                      val === "valB" ? `Period B (${periodBLabel})` : `Period A (${periodALabel})`
                    }
                  />
                  <Area
                    type="monotone"
                    dataKey="valA"
                    stroke={isDark ? "#94A3B8" : "#64748B"}
                    strokeWidth={2}
                    strokeDasharray="5 4"
                    fill="transparent"
                  />
                  <Area
                    type="monotone"
                    dataKey="valB"
                    stroke="#007AFF"
                    strokeWidth={2.5}
                    fill="url(#gradB)"
                  />
                </AreaChart>
              </ResponsiveContainer>
            </div>
          </div>

          {/* 5. Store Comparison & Shopee Ads Comparison */}
          <div className="grid grid-cols-1 gap-5 xl:grid-cols-12">
            {/* Store breakdown */}
            <div className={cn("rounded-2xl border p-4 sm:p-5 xl:col-span-7", surface)}>
              <div className="mb-3 flex items-center gap-2">
                <Store className="h-4 w-4 text-[#007AFF]" />
                <h2 className="text-[15px] font-bold">Store Comparison</h2>
              </div>
              <div className="overflow-x-auto">
                <table className="w-full min-w-[600px] text-left text-[12.5px]">
                  <thead>
                    <tr className={cn("border-b text-[11px] uppercase tracking-wide", isDark ? "border-slate-800 text-slate-400" : "border-slate-200 text-slate-500")}>
                      <th className="py-2 pr-3">Store</th>
                      <th className="py-2 px-2 text-right">Sales A</th>
                      <th className="py-2 px-2 text-right">Sales B</th>
                      <th className="py-2 px-2 text-right">Daily Delta</th>
                      <th className="py-2 px-2 text-right">Orders (A→B)</th>
                      <th className="py-2 pl-2 text-right">AOV (A→B)</th>
                    </tr>
                  </thead>
                  <tbody className={cn("divide-y", isDark ? "divide-slate-800/80" : "divide-slate-100")}>
                    {data.stores.map((s) => (
                      <tr key={s.seller_store_id || s.store_name}>
                        <td className="py-2.5 pr-3">
                          <div className="font-semibold">{s.store_name}</div>
                          <div className={cn("text-[11px]", mutedText)}>
                            {s.platform} {s.share_of_drop_pct > 0 ? `· ${s.share_of_drop_pct.toFixed(1)}% porsi turun` : ""}
                          </div>
                        </td>
                        <td className="py-2.5 px-2 text-right tabular-nums">
                          <div>{formatRupiah(s.net_sales_a)}</div>
                          <div className={cn("text-[11px]", mutedText)}>{formatRupiah(s.sales_per_day_a)}/d</div>
                        </td>
                        <td className="py-2.5 px-2 text-right tabular-nums">
                          <div className="font-semibold">{formatRupiah(s.net_sales_b)}</div>
                          <div className={cn("text-[11px]", mutedText)}>{formatRupiah(s.sales_per_day_b)}/d</div>
                        </td>
                        <td className="py-2.5 px-2 text-right">
                          <DeltaPill pct={s.sales_per_day_delta_pct} />
                          <div className={cn("mt-0.5 text-[11px] tabular-nums", s.net_sales_delta < 0 ? "text-rose-500" : "text-emerald-500")}>
                            {formatSignedIDR(s.net_sales_delta)}
                          </div>
                        </td>
                        <td className="py-2.5 px-2 text-right tabular-nums">
                          {formatNumber(s.orders_a)} → <span className="font-semibold">{formatNumber(s.orders_b)}</span>
                        </td>
                        <td className="py-2.5 pl-2 text-right tabular-nums">
                          {formatRupiah(s.aov_a)} → <span className="font-semibold">{formatRupiah(s.aov_b)}</span>
                        </td>
                      </tr>
                    ))}
                    {data.stores.length === 0 && (
                      <tr>
                        <td colSpan={6} className={cn("py-6 text-center text-[13px]", mutedText)}>
                          Tidak ada transaksi pada rentang tanggal yang dipilih.
                        </td>
                      </tr>
                    )}
                  </tbody>
                </table>
              </div>
            </div>

            {/* Shopee Ads comparison */}
            <div className={cn("rounded-2xl border p-4 sm:p-5 xl:col-span-5", surface)}>
              <div className="mb-3 flex items-center gap-2">
                <Megaphone className="h-4 w-4 text-[#007AFF]" />
                <h2 className="text-[15px] font-bold">Shopee Ads Performance</h2>
              </div>
              <div className="space-y-2 text-[12.5px]">
                {[
                  {
                    label: "Total Ad Spend",
                    a: formatRupiah(data.ads.period_a.spend),
                    b: formatRupiah(data.ads.period_b.spend),
                    pct: data.ads.spend_delta_pct,
                    sub: `Harian: ${formatRupiah(data.ads.period_a.spend_per_day)} → ${formatRupiah(data.ads.period_b.spend_per_day)}/hari`,
                  },
                  {
                    label: "Ads GMV (Broad)",
                    a: formatRupiah(data.ads.period_a.gmv),
                    b: formatRupiah(data.ads.period_b.gmv),
                    pct: data.ads.gmv_delta_pct,
                    sub: `Kontribusi ke Omzet Nett: ${data.ads.period_a.ad_share_of_sales_pct.toFixed(1)}% → ${data.ads.period_b.ad_share_of_sales_pct.toFixed(1)}%`,
                  },
                  {
                    label: "Ads ROAS",
                    a: `${data.ads.period_a.roas.toFixed(2)}x`,
                    b: `${data.ads.period_b.roas.toFixed(2)}x`,
                    pct: data.ads.period_a.roas > 0 ? (data.ads.roas_delta / data.ads.period_a.roas) * 100 : 0,
                    sub: `Konversi Klik: ${data.ads.period_a.conv_rate_pct.toFixed(2)}% → ${data.ads.period_b.conv_rate_pct.toFixed(2)}%`,
                  },
                  {
                    label: "Impressions & Clicks",
                    a: `${formatNumber(data.ads.period_a.impressions)} / ${formatNumber(data.ads.period_a.clicks)}`,
                    b: `${formatNumber(data.ads.period_b.impressions)} / ${formatNumber(data.ads.period_b.clicks)}`,
                    pct: data.ads.clicks_delta_pct,
                    sub: `CTR: ${data.ads.period_a.ctr_pct.toFixed(2)}% → ${data.ads.period_b.ctr_pct.toFixed(2)}%`,
                  },
                  {
                    label: "Ad Orders & CPA",
                    a: `${formatNumber(data.ads.period_a.orders)} (${formatRupiah(data.ads.period_a.cpa)})`,
                    b: `${formatNumber(data.ads.period_b.orders)} (${formatRupiah(data.ads.period_b.cpa)})`,
                    pct: data.ads.orders_delta_pct,
                    sub: "Order ter-atribusi iklan & biaya per order",
                  },
                ].map((row) => (
                  <div key={row.label} className={cn("flex items-center justify-between gap-2 rounded-xl border px-3 py-2", subSurface)}>
                    <div>
                      <div className="font-semibold">{row.label}</div>
                      <div className={cn("text-[11px]", mutedText)}>{row.sub}</div>
                    </div>
                    <div className="text-right">
                      <div className="flex items-center justify-end gap-1.5 tabular-nums">
                        <span className={mutedText}>{row.a}</span>
                        <span>→</span>
                        <span className="font-bold">{row.b}</span>
                      </div>
                      <div className="mt-0.5">
                        <DeltaPill pct={row.pct} />
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          </div>

          {/* 6. Root-Cause SKU Breakdown */}
          <div className={cn("rounded-2xl border p-4 sm:p-5", surface)}>
            <div className="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
              <div>
                <div className="flex items-center gap-2">
                  <Boxes className="h-4 w-4 text-[#007AFF]" />
                  <h2 className="text-[15px] font-bold">SKU Root-Cause Breakdown: Out of Stock vs Demand Drop</h2>
                </div>
                <p className={cn("text-[12px]", mutedText)}>
                  Memisahkan produk yang turun karena stok habis dari produk dengan stok aman namun permintaannya menurun.
                </p>
              </div>

              <div className="flex flex-wrap gap-2 text-[12px]">
                <span className={cn("rounded-xl border px-3 py-1.5 font-semibold", isDark ? "border-rose-500/35 bg-rose-500/10 text-rose-300" : "border-rose-200 bg-rose-50 text-rose-700")}>
                  Out of Stock ({data.stockout_sku_count} SKUs): -{formatRupiah(data.stockout_drop_total)}
                </span>
                <span className={cn("rounded-xl border px-3 py-1.5 font-semibold", isDark ? "border-amber-500/35 bg-amber-500/10 text-amber-300" : "border-amber-200 bg-amber-50 text-amber-700")}>
                  Low Stock: -{formatRupiah(data.low_stock_drop_total)}
                </span>
                <span className={cn("rounded-xl border px-3 py-1.5 font-semibold", isDark ? "border-sky-500/35 bg-sky-500/10 text-sky-300" : "border-sky-200 bg-sky-50 text-sky-700")}>
                  Demand Drop ({data.demand_drop_sku_count} SKUs): -{formatRupiah(data.demand_drop_total)}
                </span>
              </div>
            </div>

            <div id="sku-breakdown-section" className="mt-4 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              <div className={cn("inline-flex flex-wrap rounded-xl border p-0.5 text-[12px]", isDark ? "border-slate-800 bg-slate-950" : "border-slate-200 bg-slate-50")}>
                {[
                  { id: "all_drops", label: `All Declines (${data.top_dropping_skus.length})` },
                  { id: "stockout", label: `Out of Stock (${data.stockout_skus.length})` },
                  { id: "demand_drop", label: "In Stock · Demand Drop" },
                  { id: "growing", label: `Growing SKUs (${data.top_growing_skus.length})` },
                ].map((t) => (
                  <button
                    key={t.id}
                    type="button"
                    onClick={() => setSkuTab(t.id as SKUTab)}
                    className={cn(
                      "rounded-lg px-3 py-1.5 font-medium transition",
                      skuTab === t.id
                        ? "bg-[#007AFF] text-white"
                        : isDark
                          ? "text-slate-400 hover:text-white"
                          : "text-slate-600 hover:text-slate-900",
                    )}
                  >
                    {t.label}
                  </button>
                ))}
              </div>

              <input
                type="search"
                value={skuSearch}
                onChange={(e) => setSkuSearch(e.target.value)}
                placeholder="Search SKU or product name..."
                className={cn(
                  "h-9 w-full rounded-xl border px-3 text-[12.5px] sm:w-64",
                  isDark ? "border-slate-700 bg-slate-950 text-white placeholder:text-slate-500" : "border-slate-200 bg-white text-slate-900",
                )}
              />
            </div>

            {/* Mobile / Tablet card list (zero horizontal scroll) */}
            <div className="mt-3 space-y-2.5 lg:hidden">
              {activeSKURows.map((r) => (
                <div key={`${r.sku}-${r.driver_tag}-card`} className={cn("rounded-xl border p-3 text-[12px]", subSurface)}>
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      <div className="font-mono text-[11px] font-semibold text-[#007AFF]">{r.sku}</div>
                      <div className="truncate font-semibold">{r.product_name || "-"}</div>
                      {r.variation_name && <div className={cn("text-[11px]", mutedText)}>Variant: {r.variation_name}</div>}
                    </div>
                    <div className="shrink-0 text-right">
                      <DriverBadge tag={r.driver_tag} isDark={isDark} />
                    </div>
                  </div>
                  <div className="mt-2 grid grid-cols-2 gap-2 border-t pt-2 dark:border-slate-800">
                    <div>
                      <div className={cn("text-[10.5px]", mutedText)}>Sales A → B</div>
                      <div className="font-semibold tabular-nums">
                        {formatRupiah(r.sales_a)} → {formatRupiah(r.sales_b)}
                      </div>
                      <div className={cn("text-[11px] font-bold tabular-nums", r.sales_delta < 0 ? "text-rose-500" : "text-emerald-500")}>
                        {formatSignedIDR(r.sales_delta)} ({formatSignedPct(r.sales_delta_pct)})
                      </div>
                    </div>
                    <div className="text-right">
                      <div className={cn("text-[10.5px]", mutedText)}>Profit A → B</div>
                      <div className="font-semibold tabular-nums">
                        {formatSignedIDR(r.profit_a)} → {formatSignedIDR(r.profit_b)}
                      </div>
                      <div className={cn("text-[11px] font-bold tabular-nums", r.profit_delta < 0 ? "text-rose-500" : "text-emerald-500")}>
                        {formatSignedIDR(r.profit_delta)} · Margin {r.profit_margin_b.toFixed(1)}%
                      </div>
                    </div>
                    <div>
                      <div className={cn("text-[10.5px]", mutedText)}>Qty & Harga</div>
                      <div className="tabular-nums">
                        {formatNumber(r.qty_a)} → <span className="font-semibold">{formatNumber(r.qty_b)}</span> pcs
                      </div>
                      <div className={cn("text-[11px] tabular-nums", mutedText)}>
                        {r.avg_price_a > 0 ? formatRupiah(r.avg_price_a) : "-"} → {r.avg_price_b > 0 ? formatRupiah(r.avg_price_b) : "-"}
                      </div>
                    </div>
                    <div>
                      <div className={cn("text-[10.5px]", mutedText)}>Ads & Klik</div>
                      {r.ad_spend_a > 0 || r.ad_spend_b > 0 || r.ad_clicks_a > 0 || r.ad_clicks_b > 0 ? (
                        <div className="tabular-nums">
                          {formatRupiah(r.ad_spend_a)} → {formatRupiah(r.ad_spend_b)} · {formatNumber(r.ad_clicks_a)}→{formatNumber(r.ad_clicks_b)} klik
                        </div>
                      ) : (
                        <div className={mutedText}>Non-Iklan</div>
                      )}
                    </div>
                    <div className="text-right">
                      <div className={cn("text-[10.5px]", mutedText)}>Stok Saat Ini</div>
                      <div className={cn("font-semibold tabular-nums", r.available_stock <= 0 ? "text-rose-500" : "")}>
                        Wh: {formatNumber(r.available_stock)} · Shp: {r.shopee_reported_qty >= 0 ? formatNumber(r.shopee_reported_qty) : "-"}
                      </div>
                    </div>
                  </div>
                  {r.diagnosis_reason && (
                    <div className={cn("mt-1.5 text-[11px]", mutedText)}>{r.diagnosis_reason}</div>
                  )}
                </div>
              ))}
              {activeSKURows.length === 0 && (
                <div className={cn("py-6 text-center text-[13px]", mutedText)}>Tidak ada SKU pada kategori ini.</div>
              )}
            </div>

            {/* Desktop table (fits 100% width with zero horizontal scroll) */}
            <div className="mt-3 hidden lg:block">
              <table className="w-full table-fixed text-left text-[12px]">
                <thead>
                  <tr className={cn("border-b text-[10.5px] uppercase tracking-wide", isDark ? "border-slate-800 text-slate-400" : "border-slate-200 text-slate-500")}>
                    <th className="w-[21%] py-2 pr-2">SKU & Product</th>
                    <th className="w-[15%] py-2 px-1.5 text-right">Sales A → B</th>
                    <th className="w-[15%] py-2 px-1.5 text-right">Profit A → B</th>
                    <th className="w-[13%] py-2 px-1.5 text-right">Qty & Price</th>
                    <th className="w-[16%] py-2 px-1.5 text-right">Ads & Clicks</th>
                    <th className="w-[8%] py-2 px-1.5 text-right">Stock</th>
                    <th className="w-[12%] py-2 pl-2 text-right">Diagnosis</th>
                  </tr>
                </thead>
                <tbody className={cn("divide-y", isDark ? "divide-slate-800/80" : "divide-slate-100")}>
                  {activeSKURows.map((r) => (
                    <tr key={`${r.sku}-${r.driver_tag}`}>
                      <td className="py-2.5 pr-2 align-top">
                        <div className="truncate font-mono text-[11px] font-semibold text-[#007AFF]">{r.sku}</div>
                        <div className="truncate font-medium" title={r.product_name}>
                          {r.product_name || "-"}
                        </div>
                        {r.variation_name && (
                          <div className={cn("truncate text-[10.5px]", mutedText)} title={r.variation_name}>
                            {r.variation_name}
                          </div>
                        )}
                      </td>
                      <td className="py-2.5 px-1.5 text-right align-top tabular-nums">
                        <div className="truncate">
                          <span className={mutedText}>{formatRupiah(r.sales_a)}</span> →{" "}
                          <span className="font-semibold">{formatRupiah(r.sales_b)}</span>
                        </div>
                        <div className={cn("font-bold", r.sales_delta < 0 ? "text-rose-500" : "text-emerald-500")}>
                          {formatSignedIDR(r.sales_delta)} ({formatSignedPct(r.sales_delta_pct)})
                        </div>
                      </td>
                      <td className="py-2.5 px-1.5 text-right align-top tabular-nums">
                        <div className="truncate">
                          <span className={mutedText}>{formatSignedIDR(r.profit_a)}</span> →{" "}
                          <span className={cn("font-semibold", r.profit_b < 0 ? "text-rose-500" : "text-emerald-500")}>
                            {formatSignedIDR(r.profit_b)}
                          </span>
                        </div>
                        <div className={cn("text-[10.5px] font-semibold", r.profit_delta < 0 ? "text-rose-500" : "text-emerald-500")}>
                          {formatSignedIDR(r.profit_delta)} · {r.profit_margin_b.toFixed(1)}%
                        </div>
                      </td>
                      <td className="py-2.5 px-1.5 text-right align-top tabular-nums">
                        <div>
                          {formatNumber(r.qty_a)} → <span className="font-semibold">{formatNumber(r.qty_b)}</span>{" "}
                          <span className={cn("text-[10.5px]", r.qty_delta < 0 ? "text-rose-500" : "text-emerald-500")}>
                            ({r.qty_delta > 0 ? "+" : ""}{formatNumber(r.qty_delta)})
                          </span>
                        </div>
                        <div className={cn("truncate text-[10.5px]", mutedText)}>
                          {r.avg_price_a > 0 ? formatRupiah(r.avg_price_a) : "-"} → {r.avg_price_b > 0 ? formatRupiah(r.avg_price_b) : "-"}
                          {r.avg_price_delta_pct !== 0 && (
                            <span className={cn("ml-1 font-semibold", r.avg_price_delta_pct > 0 ? "text-amber-500" : "text-sky-500")}>
                              {formatSignedPct(r.avg_price_delta_pct)}
                            </span>
                          )}
                        </div>
                      </td>
                      <td className="py-2.5 px-1.5 text-right align-top tabular-nums">
                        {r.ad_spend_a > 0 || r.ad_spend_b > 0 || r.ad_clicks_a > 0 || r.ad_clicks_b > 0 ? (
                          <>
                            <div className="truncate">
                              {formatRupiah(r.ad_spend_a)} → <span className="font-semibold">{formatRupiah(r.ad_spend_b)}</span>
                            </div>
                            <div className={cn("truncate text-[10.5px]", mutedText)}>
                              {formatNumber(r.ad_clicks_a)}→{formatNumber(r.ad_clicks_b)} klik · {r.ad_conv_rate_b.toFixed(1)}% · {r.ad_roas_b.toFixed(1)}x
                            </div>
                          </>
                        ) : (
                          <span className={cn("text-[10.5px]", mutedText)}>Non-Iklan</span>
                        )}
                      </td>
                      <td className="py-2.5 px-1.5 text-right align-top tabular-nums">
                        <div className={cn("font-semibold", r.available_stock <= 0 ? "text-rose-500" : r.available_stock <= 5 ? "text-amber-500" : "")}>
                          Wh {formatNumber(r.available_stock)}
                        </div>
                        <div className={cn("text-[10.5px]", mutedText)}>
                          Shp {r.shopee_reported_qty >= 0 ? formatNumber(r.shopee_reported_qty) : "-"}
                        </div>
                      </td>
                      <td className="py-2.5 pl-2 text-right align-top">
                        <DriverBadge tag={r.driver_tag} isDark={isDark} />
                        {r.diagnosis_reason && (
                          <div className={cn("mt-1 text-[10.5px] leading-snug", mutedText)}>
                            {r.diagnosis_reason}
                          </div>
                        )}
                      </td>
                    </tr>
                  ))}
                  {activeSKURows.length === 0 && (
                    <tr>
                      <td colSpan={7} className={cn("py-6 text-center text-[13px]", mutedText)}>
                        Tidak ada SKU pada kategori ini.
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </>
      ) : null}

      {/* Sales Variance Diagnosis Detail Modal */}
      {selectedInsight && data && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/60 p-4 backdrop-blur-xs"
          onClick={() => setSelectedInsight(null)}
        >
          <div
            className={cn(
              "flex max-h-[88vh] w-full max-w-4xl flex-col overflow-hidden rounded-2xl border shadow-2xl",
              isDark ? "border-slate-800 bg-slate-900 text-slate-100" : "border-slate-200 bg-white text-slate-900",
            )}
            onClick={(e) => e.stopPropagation()}
          >
            <div className={cn("flex items-start justify-between gap-3 border-b px-5 py-4", isDark ? "border-slate-800" : "border-slate-200")}>
              <div>
                <div className="flex flex-wrap items-center gap-2">
                  <span className="rounded-md bg-[#007AFF]/10 px-2 py-0.5 text-[10.5px] font-bold uppercase tracking-wider text-[#007AFF]">
                    {selectedInsight.category}
                  </span>
                  {selectedInsight.impact && (
                    <span className={cn("rounded-md px-2 py-0.5 text-[11px] font-bold", isDark ? "bg-slate-800 text-slate-200" : "bg-slate-100 text-slate-800")}>
                      Dampak: {selectedInsight.impact}
                    </span>
                  )}
                </div>
                <h3 className="mt-1.5 text-[16px] font-bold">{selectedInsight.title}</h3>
                <p className={cn("mt-1 text-[12.5px] leading-relaxed", isDark ? "text-slate-300" : "text-slate-600")}>
                  {selectedInsight.detail}
                </p>
              </div>
              <button
                type="button"
                onClick={() => setSelectedInsight(null)}
                aria-label="Tutup detail diagnosis"
                className={cn("rounded-lg p-1.5 transition", isDark ? "hover:bg-slate-800 text-slate-400" : "hover:bg-slate-100 text-slate-500")}
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            <div className="flex-1 space-y-4 overflow-y-auto p-5">
              {/* Period comparison strip */}
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                <div className={cn("rounded-xl border p-3", subSurface)}>
                  <div className={cn("text-[11px]", mutedText)}>Net Sales ({periodALabel} → {periodBLabel})</div>
                  <div className="mt-1 text-[13px] font-bold">{formatRupiah(data.period_a.net_sales)} → {formatRupiah(data.period_b.net_sales)}</div>
                  <div className={cn("text-[11px] font-semibold", data.comparison.total_delta < 0 ? "text-rose-500" : "text-emerald-500")}>
                    {formatSignedIDR(data.comparison.total_delta)}
                  </div>
                </div>
                <div className={cn("rounded-xl border p-3", subSurface)}>
                  <div className={cn("text-[11px]", mutedText)}>Velocity / Hari</div>
                  <div className="mt-1 text-[13px] font-bold">{formatRupiah(data.period_a.sales_per_day)} → {formatRupiah(data.period_b.sales_per_day)}</div>
                  <div className={cn("text-[11px] font-semibold", data.comparison.sales_per_day_delta < 0 ? "text-rose-500" : "text-emerald-500")}>
                    {formatSignedIDR(data.comparison.sales_per_day_delta)}/hr
                  </div>
                </div>
                <div className={cn("rounded-xl border p-3", subSurface)}>
                  <div className={cn("text-[11px]", mutedText)}>Order Valid / Hari</div>
                  <div className="mt-1 text-[13px] font-bold">{data.period_a.orders_per_day.toFixed(1)} → {data.period_b.orders_per_day.toFixed(1)}</div>
                  <div className={cn("text-[11px]", mutedText)}>Total: {formatNumber(data.period_a.valid_orders)} → {formatNumber(data.period_b.valid_orders)}</div>
                </div>
                <div className={cn("rounded-xl border p-3", subSurface)}>
                  <div className={cn("text-[11px]", mutedText)}>AOV</div>
                  <div className="mt-1 text-[13px] font-bold">{formatRupiah(data.period_a.aov)} → {formatRupiah(data.period_b.aov)}</div>
                  <div className={cn("text-[11px]", mutedText)}>Durasi: {data.period_a.days}d vs {data.period_b.days}d</div>
                </div>
              </div>

              {/* Category-specific details */}
              {selectedInsight.category === "STORE" && (
                <div>
                  <h4 className="mb-2 text-[13px] font-bold">Rincian Penjualan per Store</h4>
                  <div className={cn("overflow-x-auto rounded-xl border", isDark ? "border-slate-800" : "border-slate-200")}>
                    <table className="w-full text-left text-[12px]">
                      <thead className={cn("text-[11px] uppercase", isDark ? "bg-slate-950 text-slate-400" : "bg-slate-50 text-slate-500")}>
                        <tr>
                          <th className="px-3 py-2">Store</th>
                          <th className="px-3 py-2 text-right">{periodALabel}</th>
                          <th className="px-3 py-2 text-right">{periodBLabel}</th>
                          <th className="px-3 py-2 text-right">Selisih</th>
                          <th className="px-3 py-2 text-right">Order (A → B)</th>
                        </tr>
                      </thead>
                      <tbody className={cn("divide-y", isDark ? "divide-slate-800" : "divide-slate-100")}>
                        {data.stores.map((st) => (
                          <tr key={st.seller_store_id}>
                            <td className="px-3 py-2 font-semibold">{st.store_name}</td>
                            <td className="px-3 py-2 text-right tabular-nums">{formatRupiah(st.net_sales_a)}</td>
                            <td className="px-3 py-2 text-right tabular-nums">{formatRupiah(st.net_sales_b)}</td>
                            <td className={cn("px-3 py-2 text-right font-semibold tabular-nums", st.net_sales_delta < 0 ? "text-rose-500" : "text-emerald-500")}>
                              {formatSignedIDR(st.net_sales_delta)} ({st.net_sales_delta_pct >= 0 ? "+" : ""}{st.net_sales_delta_pct.toFixed(1)}%)
                            </td>
                            <td className="px-3 py-2 text-right tabular-nums">{formatNumber(st.orders_a)} → {formatNumber(st.orders_b)}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                </div>
              )}

              {selectedInsight.category === "IKLAN" && (
                <div className="space-y-3">
                  <h4 className="text-[13px] font-bold">Perbandingan Funnel Iklan ({periodALabel} vs {periodBLabel})</h4>
                  <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
                    {[
                      { label: "Biaya Iklan", a: formatRupiah(data.ads.period_a.spend), b: formatRupiah(data.ads.period_b.spend), pct: data.ads.spend_delta_pct },
                      { label: "Klik Iklan", a: formatNumber(data.ads.period_a.clicks), b: formatNumber(data.ads.period_b.clicks), pct: data.ads.clicks_delta_pct },
                      { label: "Konversi Iklan", a: `${data.ads.period_a.conv_rate_pct.toFixed(2)}%`, b: `${data.ads.period_b.conv_rate_pct.toFixed(2)}%`, pct: data.ads.conv_rate_delta_pct },
                      { label: "ROAS Iklan", a: `${data.ads.period_a.roas.toFixed(2)}x`, b: `${data.ads.period_b.roas.toFixed(2)}x`, pct: data.ads.roas_delta },
                    ].map((m) => (
                      <div key={m.label} className={cn("rounded-xl border p-2.5", subSurface)}>
                        <div className={cn("text-[11px]", mutedText)}>{m.label}</div>
                        <div className="mt-1 text-[12.5px] font-bold">{m.a} → {m.b}</div>
                        <div className={cn("text-[11px] font-semibold", m.pct < 0 ? "text-rose-500" : "text-emerald-500")}>
                          {m.pct >= 0 ? "+" : ""}{m.pct.toFixed(1)}%
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {/* Matching SKUs table */}
              {(() => {
                const cat = selectedInsight.category;
                let modalSkus: SKUComparisonRow[] = [];
                let heading = "SKU Terkait Diagnosis";
                if (cat === "STOK_HABIS") {
                  modalSkus = data.stockout_skus.slice(0, 20);
                  heading = `SKU Stok Habis / Kritis (${data.stockout_skus.length} SKU)`;
                } else if (cat === "PRODUK_NAIK") {
                  modalSkus = data.top_growing_skus.slice(0, 20);
                  heading = `Top SKU Penjualan Naik (${data.top_growing_skus.length} SKU)`;
                } else if (cat === "IKLAN") {
                  modalSkus = [...data.top_dropping_skus, ...data.stockout_skus]
                    .filter((r) => r.driver_tag === "IKLAN_TURUN" || r.driver_tag === "KONVERSI_TURUN" || Math.abs(r.ad_spend_b - r.ad_spend_a) > 0)
                    .sort((a, b) => a.sales_delta - b.sales_delta)
                    .slice(0, 20);
                  heading = "SKU dengan Perubahan Iklan / Konversi Terbesar";
                } else if (cat === "PERMINTAAN") {
                  modalSkus = data.top_dropping_skus
                    .filter((r) => r.driver_tag !== "STOK_HABIS")
                    .slice(0, 20);
                  heading = "SKU Penurunan Permintaan / Konversi (Stok Tersedia)";
                } else {
                  modalSkus = [...data.top_dropping_skus, ...data.top_growing_skus]
                    .sort((a, b) => Math.abs(b.sales_delta) - Math.abs(a.sales_delta))
                    .slice(0, 15);
                  heading = "Top SKU Perubahan Terbesar";
                }
                if (modalSkus.length === 0) return null;
                return (
                  <div>
                    <h4 className="mb-2 text-[13px] font-bold">{heading}</h4>
                    <div className={cn("overflow-x-auto rounded-xl border", isDark ? "border-slate-800" : "border-slate-200")}>
                      <table className="w-full text-left text-[12px]">
                        <thead className={cn("text-[11px] uppercase", isDark ? "bg-slate-950 text-slate-400" : "bg-slate-50 text-slate-500")}>
                          <tr>
                            <th className="px-3 py-2">SKU &amp; Produk</th>
                            <th className="px-3 py-2 text-right">Stok</th>
                            <th className="px-3 py-2 text-right">Sales A</th>
                            <th className="px-3 py-2 text-right">Sales B</th>
                            <th className="px-3 py-2 text-right">Selisih</th>
                            <th className="px-3 py-2">Keterangan</th>
                          </tr>
                        </thead>
                        <tbody className={cn("divide-y", isDark ? "divide-slate-800" : "divide-slate-100")}>
                          {modalSkus.map((r) => (
                            <tr key={r.sku}>
                              <td className="px-3 py-2">
                                <div className="font-mono text-[11px] font-bold text-[#007AFF]">{r.sku}</div>
                                <div className="max-w-[240px] truncate text-[11.5px] font-medium">{r.product_name}</div>
                              </td>
                              <td className="px-3 py-2 text-right tabular-nums">{formatNumber(r.available_stock)}</td>
                              <td className="px-3 py-2 text-right tabular-nums">{formatRupiah(r.sales_a)}</td>
                              <td className="px-3 py-2 text-right tabular-nums">{formatRupiah(r.sales_b)}</td>
                              <td className={cn("px-3 py-2 text-right font-semibold tabular-nums", r.sales_delta < 0 ? "text-rose-500" : "text-emerald-500")}>
                                {formatSignedIDR(r.sales_delta)}
                              </td>
                              <td className={cn("max-w-[240px] px-3 py-2 text-[11px]", mutedText)}>{r.diagnosis_reason || r.driver_tag}</td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  </div>
                );
              })()}
            </div>

            <div className={cn("flex flex-wrap items-center justify-end gap-2 border-t px-5 py-3", isDark ? "border-slate-800" : "border-slate-200")}>
              {(selectedInsight.category === "STOK_HABIS" ||
                selectedInsight.category === "PERMINTAAN" ||
                selectedInsight.category === "PRODUK_NAIK") && (
                <button
                  type="button"
                  onClick={() => {
                    const nextTab: SKUTab =
                      selectedInsight.category === "STOK_HABIS"
                        ? "stockout"
                        : selectedInsight.category === "PRODUK_NAIK"
                          ? "growing"
                          : "demand_drop";
                    setSkuTab(nextTab);
                    setSelectedInsight(null);
                    document.getElementById("sku-breakdown-section")?.scrollIntoView({ behavior: "smooth" });
                  }}
                  className="rounded-xl bg-[#007AFF] px-3.5 py-2 text-[12px] font-semibold text-white hover:bg-[#0062CC]"
                >
                  Filter Tabel SKU ke Kategori Ini
                </button>
              )}
              <button
                type="button"
                onClick={() => setSelectedInsight(null)}
                className={cn(
                  "rounded-xl border px-3.5 py-2 text-[12px] font-semibold",
                  isDark ? "border-slate-700 text-slate-200 hover:bg-slate-800" : "border-slate-200 text-slate-700 hover:bg-slate-50",
                )}
              >
                Tutup
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

export function GrowthSalesAnalysisView() {
  return (
    <GrowthShell
      title="Sales Analysis & Period Comparison"
      subtitle="Bandingkan performa penjualan dua periode tanggal (misal Jul / Okt vs Des), dan bedah dampak beda jumlah hari, volume order vs AOV, SKU habis stok, serta Iklan Shopee."
      hidePeriod
    >
      <SalesAnalysisBody />
    </GrowthShell>
  );
}
