"use client";

import { useQuery } from "@tanstack/react-query";
import {
  Activity,
  AlertTriangle,
  ArrowDownRight,
  ArrowRight,
  ArrowUpDown,
  ArrowUpRight,
  BarChart3,
  Calendar,
  CheckCircle2,
  Clock,
  Coins,
  Database,
  Download,
  ExternalLink,
  Filter,
  HelpCircle,
  Info,
  Layers,
  Minus,
  Moon,
  RotateCcw,
  Search,
  SlidersHorizontal,
  Sparkles,
  Store,
  Sun,
  TrendingDown,
  TrendingUp,
  Wallet,
} from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { DetailDrawer } from "@/components/enterprise/enterprise-ui";
import {
  D3CostBreakdownStackedChart,
  D3CostComparisonHorizontalChart,
  D3CostDistributionDonutChart,
  D3ProfitabilityTrendChart,
  D3RevenueProfitTrendChart,
  D3RevenueVsCostBarChart,
} from "@/features/insight/revenue-profit-d3-charts";
import { api, errorMessage } from "@/lib/api/client";
import { useSession } from "@/lib/auth/session";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { escapeCsvCell } from "@/lib/utils/csv-sanitize";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";
import { AutoMobilePageHero } from "@/components/enterprise/mobile-page-hero";

// ============================================================================
// TypeScript Contracts Matching Go Backend (/api/v1/insight/comparison/*)
// ============================================================================

type PeriodGranularity = "DAILY" | "WEEKLY" | "MONTHLY" | "QUARTERLY" | "YEARLY" | "CUSTOM";
type ComparisonMode = "PREVIOUS_PERIOD" | "SAME_PERIOD_LAST_YEAR" | "CUSTOM_COMPARISON" | "MULTI_PERIOD";

type PeriodWindow = {
  key: string;
  label: string;
  from: string;
  to: string;
  full_from: string;
  full_to: string;
  days: number;
  full_days: number;
  is_partial: boolean;
  elapsed_aligned: boolean;
};

type ResolvedWindows = {
  granularity: PeriodGranularity;
  comparison_mode: ComparisonMode;
  current: PeriodWindow;
  comparison: PeriodWindow;
  additional: PeriodWindow[];
  is_partial_current: boolean;
  elapsed_days_used: number;
  alignment_note: string;
};

type CostQualitySplit = {
  total: number;
  actual_amount: number;
  estimated_amount: number;
  posted_amount: number;
  unposted_amount: number;
};

type PeriodFinancials = {
  orders_count: number;
  recognized_orders_count: number;
  units_sold: number;
  distinct_skus: number;
  missing_hpp_skus: number;
  missing_hpp_units: number;
  gross_revenue: number;
  seller_discounts: number;
  seller_refunds: number;
  net_revenue: number;
  recognized_revenue: number;
  unrecognized_revenue: number;
  total_cost: number;
  recognized_total_cost: number;
  cogs: CostQualitySplit;
  marketplace_fees: CostQualitySplit;
  shipping_costs: CostQualitySplit;
  marketing_costs: CostQualitySplit;
  operational_costs: CostQualitySplit;
  other_costs: CostQualitySplit;
  unposted_draft_expenses: number;
  operating_expenses: number;
  gross_profit: number;
  operating_profit: number;
  net_profit: number;
  gross_profit_margin: number;
  operating_profit_margin: number;
  net_profit_margin: number;
  cost_to_revenue_ratio: number;
};

type MetricComparison = {
  key: string;
  label: string;
  group: "REVENUE" | "COST" | "PROFIT" | "RATIO" | string;
  unit: "IDR" | "PCT" | string;
  source_system: string;
  current_value: number;
  previous_value: number;
  difference_amount: number;
  difference_pct: number | null;
  margin_change_pp: number | null;
  direction: "UP" | "DOWN" | "FLAT" | string;
  status: "POSITIVE" | "NEGATIVE" | "ATTENTION" | "STABLE" | string;
  status_label: string;
  drilldown_key: string;
};

type CostCategoryComparison = {
  key: string;
  label: string;
  source_system: string;
  accounting_class: string;
  previous_cost: number;
  current_cost: number;
  difference_amount: number;
  difference_pct: number | null;
  contribution_to_total_cost_pct: number;
  contribution_to_revenue_pct: number;
  prev_contribution_to_revenue_pct: number;
  revenue_ratio_change_pp: number;
  actual_amount: number;
  estimated_amount: number;
  posted_amount: number;
  unposted_amount: number;
  status: string;
  status_label: string;
  drilldown_key: string;
};

type CostPerformanceAnalysis = {
  categories: CostCategoryComparison[];
  top_cost_increase: CostCategoryComparison | null;
  top_cost_reduction: CostCategoryComparison | null;
  highest_cost_contribution: CostCategoryComparison | null;
  cost_vs_revenue_growth: {
    revenue_growth_pct: number | null;
    cost_growth_pct: number | null;
    spread_pp: number | null;
    is_outpacing_revenue: boolean;
    verdict: string;
  };
  cost_efficiency: {
    current_cost_to_revenue_pct: number;
    previous_cost_to_revenue_pct: number;
    change_pp: number;
    is_improved: boolean;
    summary: string;
  };
};

type OverallPerformanceSummary = {
  status:
    | "POSITIVE_PERFORMANCE"
    | "STABLE_PERFORMANCE"
    | "NEGATIVE_PERFORMANCE"
    | "MIXED_PERFORMANCE"
    | "INSUFFICIENT_DATA";
  label: string;
  headline: string;
  narrative: string;
  revenue_growth_pct: number | null;
  cost_growth_pct: number | null;
  net_profit_growth_pct: number | null;
  net_margin_current_pct: number;
  net_margin_change_pp: number;
  data_completeness_pct: number;
  thresholds: {
    min_orders: number;
    min_revenue_idr: number;
    stable_revenue_band_pct: number;
    stable_profit_band_pct: number;
    stable_margin_band_pp: number;
    min_completeness_pct: number;
  };
  threshold_explanation: string;
};

type BusinessInsight = {
  id: string;
  type: string;
  tone: "positive" | "warning" | "negative" | "info" | string;
  title: string;
  description: string;
  supporting_metrics: { label: string; current: string; previous: string; change: string }[];
  comparison_period: string;
  business_impact: string;
  confidence_level: "HIGH" | "MEDIUM" | "LOW" | string;
  recommended_action: string;
  target_section: string;
  drilldown_key?: string;
};

type DailyComparisonPoint = {
  day_index: number;
  current_date: string;
  comparison_date: string;
  current_orders: number;
  comparison_orders: number;
  current_gross_revenue: number;
  current_net_revenue: number;
  comparison_net_revenue: number;
  current_total_cost: number;
  comparison_total_cost: number;
  current_net_profit: number;
  comparison_net_profit: number;
  cogs: number;
  marketplace_fees: number;
  shipping_costs: number;
  marketing_costs: number;
  operational_costs: number;
  other_costs: number;
  gross_margin_pct: number;
  net_margin_pct: number;
  cost_to_revenue_ratio_pct: number;
};

type DataCompletenessStatus = {
  score_pct: number;
  status: "COMPLETE" | "PARTIAL" | "INCOMPLETE" | string;
  last_order_sync_at: string;
  last_ads_sync_at: string;
  last_insight_batch_at: string;
  hpp_coverage_pct: number;
  escrow_confirmed_pct: number;
  missing_hpp_skus: number;
  unposted_expenses_idr: number;
  unrecognized_orders_cnt: number;
  warnings: string[];
};

type ComparisonSummaryResponse = {
  windows: ResolvedWindows;
  filter_options: {
    channels: { code: string; label: string }[];
    categories: string[];
  };
  current: PeriodFinancials;
  comparison: PeriodFinancials;
  multi_periods: { window: PeriodWindow; financials: PeriodFinancials }[];
  overall: OverallPerformanceSummary;
  kpi_groups: {
    revenue: MetricComparison[];
    cost: MetricComparison[];
    profit: MetricComparison[];
  };
  comparison_table: MetricComparison[];
  cost_analysis: CostPerformanceAnalysis;
  insights: BusinessInsight[];
  daily_series: DailyComparisonPoint[];
  data_completeness: DataCompletenessStatus;
};

type DrilldownResponse = {
  metric_key: string;
  metric_label: string;
  source_system: string;
  period_label: string;
  total_amount: number;
  actual_amount: number;
  estimated_amount: number;
  posted_amount: number;
  unposted_amount: number;
  items: {
    id: string;
    date: string;
    reference: string;
    title: string;
    channel_or_store: string;
    source_system: string;
    accounting_status: string;
    quantity: number;
    amount: number;
    secondary_amount: number;
    secondary_label: string;
  }[];
};

// ============================================================================
// Constants & Formatters
// ============================================================================

const GRANULARITIES: { value: PeriodGranularity; label: string }[] = [
  { value: "DAILY", label: "Harian" },
  { value: "WEEKLY", label: "Mingguan" },
  { value: "MONTHLY", label: "Bulanan" },
  { value: "QUARTERLY", label: "Kuartalan" },
  { value: "YEARLY", label: "Tahunan" },
  { value: "CUSTOM", label: "Kustom" },
];

const COMP_MODES: { value: ComparisonMode; label: string }[] = [
  { value: "PREVIOUS_PERIOD", label: "Periode Sebelumnya" },
  { value: "SAME_PERIOD_LAST_YEAR", label: "Periode Sama Tahun Lalu (YoY)" },
  { value: "CUSTOM_COMPARISON", label: "Rentang Pembanding Kustom" },
  { value: "MULTI_PERIOD", label: "Multi-Periode (3 Periode)" },
];

const COST_COLORS = ["#2563EB", "#0EA5E9", "#F59E0B", "#6366F1", "#10B981", "#64748B"];

const METRIC_TOOLTIPS: Record<string, string> = {
  GROSS_REVENUE: "Nilai penjualan kotor sebelum dikurangi diskon penjual & retur (Sumber: PROViO Commerce).",
  NET_REVENUE: "Gross Revenue dikurangi diskon penjual & refund yang ditanggung seller (Sumber: PROViO Commerce).",
  RECOGNIZED_REVENUE: "Pendapatan yang telah memenuhi syarat pengakuan (pesanan COMPLETED atau settlement CONFIRMED di PROViO Finance).",
  TOTAL_COST: "Akumulasi seluruh komponen biaya tanpa duplikasi (COGS + Marketplace + Shipping + Marketing + Operational + Other).",
  COGS: "Harga Pokok Penjualan aktual & landed cost dari PROViO Procure / Master SKU.",
  MARKETPLACE_FEES: "Komisi admin, biaya layanan, & transaksi dari rekonsiliasi escrow PROViO Finance.",
  SHIPPING_COSTS: "Selisih ongkos kirim bersih & ongkir retur yang ditanggung seller (PROViO Finance).",
  MARKETING_COSTS: "Belanja iklan tersinkronisasi dari PROViO Growth / Shopee Ads Open API.",
  OPERATIONAL_COSTS: "Aturan biaya operasional aktif & jurnal pengeluaran POSTED di PROViO Finance.",
  OTHER_COSTS: "Biaya administrasi keuangan, pajak & biaya non-operasional lainnya di PROViO Finance.",
  GROSS_PROFIT: "Net Revenue − COGS.",
  OPERATING_PROFIT: "Gross Profit − Operating Expenses (Marketplace + Shipping + Marketing + Operational).",
  NET_PROFIT: "Recognized Revenue − seluruh biaya yang diakui sesuai kebijakan PROViO Finance.",
  GROSS_PROFIT_MARGIN: "Gross Profit / Net Revenue × 100%. Perubahan ditampilkan dalam percentage points (pp).",
  NET_PROFIT_MARGIN: "Net Profit / Net Revenue × 100%. Perubahan ditampilkan dalam percentage points (pp).",
  COST_TO_REVENUE_RATIO: "Total Cost / Net Revenue × 100%. Penurunan pp menunjukkan efisiensi biaya membaik.",
};

function fmtPct(v: number | null | undefined, decimals = 1): string {
  if (v === null || v === undefined || Number.isNaN(v)) return "Baru";
  const sign = v > 0 ? "+" : "";
  return `${sign}${v.toFixed(decimals)}%`;
}

function fmtPP(v: number | null | undefined, decimals = 2): string {
  if (v === null || v === undefined || Number.isNaN(v)) return "0.00 pp";
  const sign = v > 0 ? "+" : "";
  return `${sign}${v.toFixed(decimals)} pp`;
}

function fmtMetricVal(val: number, unit: string, compact = false): string {
  if (unit === "PCT") return `${val.toFixed(2)}%`;
  return compact ? formatIDRCompact(val) : formatIDR(val);
}

function todayISO(): string {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

function daysAgoISO(days: number): string {
  const d = new Date();
  d.setDate(d.getDate() - days);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

export default function RevenueProfitComparisonPage() {
  const { tr } = useLocale();
  const me = useSession();
  const { activeStore, selectedStoreScope, visibleStores, canViewAllStores } = useSellerStores();

  const [darkMode, setDarkMode] = useState(false);
  useEffect(() => {
    try {
      if (localStorage.getItem("provio_insight_comp_theme") === "dark") setDarkMode(true);
    } catch {
      /* ignore */
    }
  }, []);

  function toggleDark() {
    setDarkMode((prev) => {
      const next = !prev;
      try {
        localStorage.setItem("provio_insight_comp_theme", next ? "dark" : "light");
      } catch {
        /* ignore */
      }
      return next;
    });
  }

  // 1. Period & Comparison Controls
  const now = useMemo(() => new Date(), []);
  const curYear = now.getFullYear();
  const curMonthStr = `${curYear}-${String(now.getMonth() + 1).padStart(2, "0")}`;
  const curQuarter = Math.floor(now.getMonth() / 3) + 1;

  const [granularity, setGranularity] = useState<PeriodGranularity>("MONTHLY");
  const [comparisonMode, setComparisonMode] = useState<ComparisonMode>("PREVIOUS_PERIOD");
  const [dailyDate, setDailyDate] = useState(() => todayISO());
  const [weeklyEnd, setWeeklyEnd] = useState(() => todayISO());
  const [monthValue, setMonthValue] = useState(curMonthStr);
  const [quarterYear, setQuarterYear] = useState(String(curYear));
  const [quarterNum, setQuarterNum] = useState(`Q${curQuarter}`);
  const [yearValue, setYearValue] = useState(String(curYear));
  const [customFrom, setCustomFrom] = useState(() => daysAgoISO(29));
  const [customTo, setCustomTo] = useState(() => todayISO());
  const [compFrom, setCompFrom] = useState(() => daysAgoISO(59));
  const [compTo, setCompTo] = useState(() => daysAgoISO(30));
  const [alignElapsed, setAlignElapsed] = useState(true);

  // Unified Dimension Filters
  const [channel, setChannel] = useState("ALL");
  const [category, setCategory] = useState("ALL");
  const [skuSearch, setSkuSearch] = useState("");
  const [appliedSku, setAppliedSku] = useState("");

  // Configurable Thresholds Panel
  const [showThresholdConfig, setShowThresholdConfig] = useState(false);
  const [minOrdersTh, setMinOrdersTh] = useState(5);
  const [stableBandTh, setStableBandTh] = useState(2.5);
  const [stableMarginTh, setStableMarginTh] = useState(1.0);

  // KPI Detail Explorer Tab (keeps page tidy while providing 1-click access to all 17 KPIs)
  const [kpiTab, setKpiTab] = useState<"REVENUE" | "PROFIT" | "COST" | "ALL">("PROFIT");

  // Chart Display Controls (never mutates underlying source numbers)
  const [chartLayout, setChartLayout] = useState<"TREND" | "COST" | "PROFITABILITY" | "ALL">("ALL");

  // Detailed Table Sorting & Filtering
  const [tableGroupFilter, setTableGroupFilter] = useState<"ALL" | "REVENUE" | "COST" | "PROFIT" | "UP" | "DOWN">("ALL");
  const [tableSearch, setTableSearch] = useState("");
  const [sortCol, setSortCol] = useState<"label" | "current" | "previous" | "diff" | "pct">("current");
  const [sortDesc, setSortDesc] = useState(true);

  // Drill-down Drawer State
  const [drillMetric, setDrillMetric] = useState<string | null>(null);

  // Section refs for 1-click insight navigation
  const chartsRef = useRef<HTMLElement | null>(null);
  const costSectionRef = useRef<HTMLElement | null>(null);
  const tableSectionRef = useRef<HTMLElement | null>(null);

  const anchorParam = useMemo(() => {
    switch (granularity) {
      case "DAILY":
        return dailyDate;
      case "WEEKLY":
        return weeklyEnd;
      case "MONTHLY":
        return monthValue;
      case "QUARTERLY":
        return `${quarterYear}-${quarterNum}`;
      case "YEARLY":
        return yearValue;
      default:
        return "";
    }
  }, [granularity, dailyDate, weeklyEnd, monthValue, quarterYear, quarterNum, yearValue]);

  const storeParam =
    selectedStoreScope === "NONE"
      ? "00000000-0000-0000-0000-000000000000"
      : selectedStoreScope !== "ALL"
        ? activeStore?.id || selectedStoreScope
        : undefined;

  const queryParams = useMemo(
    () => ({
      granularity,
      comparison_mode: comparisonMode,
      anchor: anchorParam || undefined,
      from: granularity === "CUSTOM" ? customFrom : undefined,
      to: granularity === "CUSTOM" ? customTo : undefined,
      comp_from: comparisonMode === "CUSTOM_COMPARISON" ? compFrom : undefined,
      comp_to: comparisonMode === "CUSTOM_COMPARISON" ? compTo : undefined,
      align_elapsed: alignElapsed ? "true" : "false",
      multi_count: comparisonMode === "MULTI_PERIOD" ? 3 : undefined,
      channel: channel !== "ALL" ? channel : undefined,
      category: category !== "ALL" ? category : undefined,
      sku: appliedSku || undefined,
      store_id: storeParam,
      min_orders: minOrdersTh,
      stable_band_pct: stableBandTh,
      stable_margin_pp: stableMarginTh,
    }),
    [
      granularity,
      comparisonMode,
      anchorParam,
      customFrom,
      customTo,
      compFrom,
      compTo,
      alignElapsed,
      channel,
      category,
      appliedSku,
      storeParam,
      minOrdersTh,
      stableBandTh,
      stableMarginTh,
    ],
  );

  const summaryQuery = useQuery({
    queryKey: ["provio-insight-comparison-summary", me.user_id, selectedStoreScope, queryParams],
    queryFn: () => api<ComparisonSummaryResponse>("/insight/comparison/summary", { query: queryParams }),
    enabled: selectedStoreScope !== "NONE",
  });

  const drillQuery = useQuery({
    queryKey: ["provio-insight-comparison-drilldown", me.user_id, selectedStoreScope, drillMetric, queryParams],
    queryFn: () =>
      api<DrilldownResponse>("/insight/comparison/drilldown", {
        query: { ...queryParams, metric: drillMetric || "NET_REVENUE" },
      }),
    enabled: !!drillMetric && selectedStoreScope !== "NONE",
  });

  const d = summaryQuery.data;

  const storeScopeLabel =
    selectedStoreScope === "NONE"
      ? "Belum Ada Akses Store"
      : activeStore
        ? `${activeStore.storeCode} · ${activeStore.storeName}`
        : !canViewAllStores
          ? `Store Diizinkan (${visibleStores.length} Store)`
          : `Semua Store (${visibleStores.length} Store)`;

  const monthOptions = useMemo(() => {
    const out: string[] = [];
    const cursor = new Date();
    cursor.setDate(1);
    for (let i = 0; i < 24; i++) {
      out.push(`${cursor.getFullYear()}-${String(cursor.getMonth() + 1).padStart(2, "0")}`);
      cursor.setMonth(cursor.getMonth() - 1);
    }
    return out;
  }, []);

  const hasActiveDimensionFilter = channel !== "ALL" || category !== "ALL" || appliedSku !== "";

  // 4 Hero Executive KPIs pulled from backend kpi_groups so numbers never duplicate or diverge
  const heroMetrics = useMemo(() => {
    if (!d) return [];
    const all = [...d.kpi_groups.revenue, ...d.kpi_groups.cost, ...d.kpi_groups.profit];
    const find = (k: string) => all.find((x) => x.key === k);
    return [
      find("NET_REVENUE"),
      find("TOTAL_COST"),
      find("NET_PROFIT"),
      find("NET_PROFIT_MARGIN"),
    ].filter((x): x is MetricComparison => Boolean(x));
  }, [d]);

  // Filtered & sorted Detailed Comparison Table
  const filteredTableRows = useMemo(() => {
    const base = d?.comparison_table ?? [];
    const q = tableSearch.trim().toLowerCase();
    return base
      .filter((r) => {
        if (tableGroupFilter === "REVENUE") return r.group === "REVENUE";
        if (tableGroupFilter === "COST") return r.group === "COST" || r.group === "RATIO";
        if (tableGroupFilter === "PROFIT") return r.group === "PROFIT";
        if (tableGroupFilter === "UP") return r.direction === "UP";
        if (tableGroupFilter === "DOWN") return r.direction === "DOWN";
        return true;
      })
      .filter((r) => !q || r.label.toLowerCase().includes(q) || r.source_system.toLowerCase().includes(q))
      .slice()
      .sort((a, b) => {
        let av = 0;
        let bv = 0;
        if (sortCol === "label") {
          return sortDesc ? b.label.localeCompare(a.label) : a.label.localeCompare(b.label);
        }
        if (sortCol === "current") {
          av = a.current_value;
          bv = b.current_value;
        } else if (sortCol === "previous") {
          av = a.previous_value;
          bv = b.previous_value;
        } else if (sortCol === "diff") {
          av = a.difference_amount;
          bv = b.difference_amount;
        } else {
          av = a.unit === "PCT" ? (a.margin_change_pp ?? 0) : (a.difference_pct ?? 0);
          bv = b.unit === "PCT" ? (b.margin_change_pp ?? 0) : (b.difference_pct ?? 0);
        }
        return sortDesc ? bv - av : av - bv;
      });
  }, [d?.comparison_table, tableGroupFilter, tableSearch, sortCol, sortDesc]);

  // Chart datasets derived purely from d
  const revVsCostBars = useMemo(() => {
    if (!d) return [];
    return (d.multi_periods ?? [])
      .slice()
      .reverse()
      .map((mp) => ({
        period: mp.window.label,
        netRevenue: mp.financials.net_revenue,
        totalCost: mp.financials.total_cost,
        netProfit: mp.financials.net_profit,
      }));
  }, [d]);

  const costDistributionPie = useMemo(() => {
    return (d?.cost_analysis?.categories ?? [])
      .filter((c) => c.current_cost > 0)
      .map((c, idx) => ({
        key: c.key,
        name: c.label.replace(" (HPP & Landed Cost)", "").replace(" (Ads)", ""),
        value: c.current_cost,
        share: c.contribution_to_total_cost_pct,
        color: COST_COLORS[idx % COST_COLORS.length],
        drilldownKey: c.drilldown_key,
      }));
  }, [d]);

  const costComparisonBars = useMemo(() => {
    return (d?.cost_analysis?.categories ?? []).map((c) => ({
      key: c.key,
      name: c.label.replace(" (HPP & Landed Cost)", "").replace(" (Ads)", ""),
      current: c.current_cost,
      previous: c.previous_cost,
      diffPct: c.difference_pct,
      drilldownKey: c.drilldown_key,
    }));
  }, [d]);

  function handleInsightNavigate(ins: BusinessInsight) {
    if (ins.target_section.startsWith("chart-")) {
      if (ins.target_section === "chart-cost-comparison") setChartLayout("COST");
      else if (ins.target_section === "chart-profitability") setChartLayout("PROFITABILITY");
      else setChartLayout("ALL");
      chartsRef.current?.scrollIntoView({ behavior: "smooth", block: "start" });
      return;
    }
    if (ins.target_section === "cost-analysis") {
      costSectionRef.current?.scrollIntoView({ behavior: "smooth", block: "start" });
      return;
    }
    if (ins.target_section === "detailed-table") {
      tableSectionRef.current?.scrollIntoView({ behavior: "smooth", block: "start" });
    }
    if (ins.drilldown_key) {
      setDrillMetric(ins.drilldown_key);
    }
  }

  function exportComparisonCsv() {
    if (!d) return;
    const headers = [
      "Metric",
      "Group",
      "Source",
      `Current (${d.windows.current.label})`,
      `Comparison (${d.windows.comparison.label})`,
      "Difference",
      "Change (% / pp)",
      "Status",
    ];
    const lines = [headers.map((h) => escapeCsvCell(h)).join(",")];
    for (const r of filteredTableRows) {
      const chg = r.unit === "PCT" ? fmtPP(r.margin_change_pp) : fmtPct(r.difference_pct);
      lines.push(
        [
          r.label,
          r.group,
          r.source_system,
          String(r.current_value),
          String(r.previous_value),
          String(r.difference_amount),
          chg,
          r.status_label,
        ]
          .map((cell) => escapeCsvCell(cell))
          .join(","),
      );
    }
    const blob = new Blob([lines.join("\n")], { type: "text/csv;charset=utf-8;" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `provio-insight-comparison-${d.windows.current.from}-vs-${d.windows.comparison.from}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  }

  // Refined Enterprise Surface Tokens
  const surface = darkMode
    ? "border-slate-800 bg-[#0F172A] text-slate-50"
    : "border-[#E6ECF5] bg-white text-[#0F172A]";
  const subSurface = darkMode
    ? "border-slate-800/90 bg-slate-900/75 text-slate-300"
    : "border-[#EEF2F6] bg-[#F8FAFC] text-[#334155]";
  const mutedText = darkMode ? "text-slate-400" : "text-[#64748B]";
  const inputCls = darkMode
    ? "border-slate-700 bg-slate-800/90 text-slate-100 focus:border-blue-500 focus:outline-none"
    : "border-[#DCE3EE] bg-white text-[#0F172A] focus:border-[#2563EB] focus:outline-none";
  const segTrackCls = darkMode ? "bg-slate-800/90 border border-slate-700/80" : "bg-[#F1F5F9] border border-[#E2E8F0]/70";

  const overallBadgeStyle = (st?: OverallPerformanceSummary["status"]) => {
    switch (st) {
      case "POSITIVE_PERFORMANCE":
        return darkMode
          ? "border-emerald-500/30 bg-emerald-500/15 text-emerald-300"
          : "border-[#A7F3D0] bg-[#ECFDF5] text-[#065F46]";
      case "NEGATIVE_PERFORMANCE":
        return darkMode
          ? "border-rose-500/30 bg-rose-500/15 text-rose-300"
          : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]";
      case "MIXED_PERFORMANCE":
        return darkMode
          ? "border-amber-500/30 bg-amber-500/15 text-amber-300"
          : "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]";
      case "STABLE_PERFORMANCE":
        return darkMode
          ? "border-blue-500/30 bg-blue-500/15 text-blue-300"
          : "border-[#BFDBFE] bg-[#EFF6FF] text-[#1E40AF]";
      default:
        return darkMode
          ? "border-slate-700 bg-slate-800 text-slate-300"
          : "border-[#CBD5E1] bg-[#F1F5F9] text-[#475569]";
    }
  };

  const statusPillStyle = (st: string) => {
    if (st === "POSITIVE")
      return darkMode
        ? "border-emerald-500/30 bg-emerald-500/15 text-emerald-300"
        : "border-[#A7F3D0] bg-[#ECFDF5] text-[#059669]";
    if (st === "NEGATIVE")
      return darkMode
        ? "border-rose-500/30 bg-rose-500/15 text-rose-300"
        : "border-[#FECACA] bg-[#FEF2F2] text-[#DC2626]";
    if (st === "ATTENTION")
      return darkMode
        ? "border-amber-500/30 bg-amber-500/15 text-amber-300"
        : "border-[#FDE68A] bg-[#FFFBEB] text-[#D97706]";
    return darkMode
      ? "border-blue-500/30 bg-blue-500/15 text-blue-300"
      : "border-[#BFDBFE] bg-[#EFF6FF] text-[#2563EB]";
  };

  return (
    <div
      className={cn(
        "space-y-6 transition-colors",
        darkMode && "-m-3 rounded-2xl bg-[#090E1A] p-4 text-slate-50 sm:-m-4 sm:p-6",
      )}
    >
      {/* ==================================================================== */}
      {/* HEADER + STORE & DATA FRESHNESS BADGES                               */}
      {/* ==================================================================== */}
      <AutoMobilePageHero title={tr("insight.revProfitTitle")} />
      <header className="flex flex-col justify-between gap-3 sm:gap-4 lg:flex-row lg:items-center">
        <div className="max-sm:sr-only">
          <p className={cn("text-[11px] font-semibold tracking-[0.06em] uppercase", darkMode ? "text-blue-400" : "text-[#2563EB]")}>
            PROViO INSIGHT · REVENUE, COST &amp; PROFITABILITY ANALYTICS
          </p>
          <h1 className="mt-1 text-[23px] leading-tight font-bold tracking-[-0.022em] sm:text-[26px]">
            {tr("insight.revProfitTitle")}
          </h1>
          <p className={cn("mt-1 max-w-3xl text-[13px] leading-relaxed", mutedText)}>
            Ringkasan perbandingan performa bisnis lintas periode dari sumber resmi PROViO Commerce, Finance, Procure,
            dan Growth.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <span
            className={cn(
              "inline-flex h-9 items-center gap-1.5 rounded-xl border px-3 text-[12px] font-semibold",
              darkMode
                ? "border-blue-500/30 bg-blue-500/10 text-blue-300"
                : "border-[#BFDBFE] bg-[#EFF6FF] text-[#1D4ED8]",
            )}
          >
            <Store className="h-3.5 w-3.5" />
            <span>{storeScopeLabel}</span>
          </span>

          {d && (
            <span
              title={
                d.data_completeness.warnings.join(" ") ||
                `Order sync: ${d.data_completeness.last_order_sync_at || "—"}`
              }
              className={cn(
                "inline-flex h-9 items-center gap-1.5 rounded-xl border px-3 text-[12px] font-semibold",
                d.data_completeness.status === "COMPLETE"
                  ? darkMode
                    ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-300"
                    : "border-[#A7F3D0] bg-[#ECFDF5] text-[#065F46]"
                  : darkMode
                    ? "border-amber-500/30 bg-amber-500/10 text-amber-300"
                    : "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]",
              )}
            >
              <Database className="h-3.5 w-3.5" />
              <span>Kelengkapan Data {d.data_completeness.score_pct.toFixed(0)}%</span>
            </span>
          )}
        </div>
      </header>

      {/* ==================================================================== */}
      {/* 1. UNIFIED PERIOD, COMPARISON & DIMENSION CONTROL BAR                */}
      {/* ==================================================================== */}
      <section className={cn("overflow-hidden rounded-2xl border shadow-2xs", surface)}>
        {/* Top Row: Segmented Granularity + Anchor Date + Comparison Selector */}
        <div className="flex flex-col justify-between gap-3 p-3 sm:p-4 xl:flex-row xl:items-center">
          <div className="flex flex-wrap items-center gap-2.5 max-sm:[&>input]:h-10 max-sm:[&>input]:w-full max-sm:[&>select]:h-10 max-sm:[&>select]:w-full">
            <div
              className={cn(
                "flex w-full items-center gap-0.5 overflow-x-auto rounded-xl p-1 [scrollbar-width:none] sm:inline-flex sm:w-auto sm:flex-wrap [&::-webkit-scrollbar]:hidden",
                segTrackCls,
              )}
            >
              {GRANULARITIES.map((g) => (
                <button
                  key={g.value}
                  type="button"
                  onClick={() => setGranularity(g.value)}
                  className={cn(
                    "h-8 shrink-0 rounded-lg px-3 text-[12px] font-semibold whitespace-nowrap transition sm:h-7.5",
                    granularity === g.value
                      ? "bg-[#2563EB] text-white shadow-xs"
                      : darkMode
                        ? "text-slate-300 hover:text-white"
                        : "text-[#475569] hover:text-[#0F172A]",
                  )}
                >
                  {g.label}
                </button>
              ))}
            </div>

            {/* Contextual Period Picker */}
            {granularity === "DAILY" && (
              <input
                type="date"
                value={dailyDate}
                onChange={(e) => setDailyDate(e.target.value)}
                className={cn("h-9 rounded-xl border px-3 font-mono text-[12px]", inputCls)}
              />
            )}
            {granularity === "WEEKLY" && (
              <div className="flex items-center gap-1.5 text-[12px]">
                <span className={mutedText}>s/d</span>
                <input
                  type="date"
                  value={weeklyEnd}
                  onChange={(e) => setWeeklyEnd(e.target.value)}
                  className={cn("h-9 rounded-xl border px-3 font-mono text-[12px]", inputCls)}
                />
              </div>
            )}
            {granularity === "MONTHLY" && (
              <select
                value={monthValue}
                onChange={(e) => setMonthValue(e.target.value)}
                className={cn("h-9 rounded-xl border px-3 text-[12.5px] font-semibold", inputCls)}
              >
                {monthOptions.map((ym) => (
                  <option key={ym} value={ym}>
                    Bulan {ym}
                  </option>
                ))}
              </select>
            )}
            {granularity === "QUARTERLY" && (
              <div className="flex items-center gap-1.5">
                <select
                  value={quarterNum}
                  onChange={(e) => setQuarterNum(e.target.value)}
                  className={cn("h-9 rounded-xl border px-2.5 text-[12.5px] font-semibold", inputCls)}
                >
                  {["Q1", "Q2", "Q3", "Q4"].map((q) => (
                    <option key={q} value={q}>
                      {q}
                    </option>
                  ))}
                </select>
                <select
                  value={quarterYear}
                  onChange={(e) => setQuarterYear(e.target.value)}
                  className={cn("h-9 rounded-xl border px-2.5 text-[12.5px] font-semibold", inputCls)}
                >
                  {[curYear, curYear - 1, curYear - 2].map((y) => (
                    <option key={y} value={String(y)}>
                      {y}
                    </option>
                  ))}
                </select>
              </div>
            )}
            {granularity === "YEARLY" && (
              <select
                value={yearValue}
                onChange={(e) => setYearValue(e.target.value)}
                className={cn("h-9 rounded-xl border px-3 text-[12.5px] font-semibold", inputCls)}
              >
                {[curYear, curYear - 1, curYear - 2].map((y) => (
                  <option key={y} value={String(y)}>
                    Tahun {y}
                  </option>
                ))}
              </select>
            )}
            {granularity === "CUSTOM" && (
              <div className="flex flex-wrap items-center gap-1.5">
                <input
                  type="date"
                  value={customFrom}
                  onChange={(e) => setCustomFrom(e.target.value)}
                  className={cn("h-9 rounded-xl border px-2.5 font-mono text-[12px]", inputCls)}
                />
                <span className={mutedText}>–</span>
                <input
                  type="date"
                  value={customTo}
                  onChange={(e) => setCustomTo(e.target.value)}
                  className={cn("h-9 rounded-xl border px-2.5 font-mono text-[12px]", inputCls)}
                />
              </div>
            )}
          </div>

          {/* Right: Comparison Mode + Elapsed Days */}
          <div className="flex flex-wrap items-center gap-2">
            <span className={cn("text-[12px] font-medium", mutedText)}>Bandingkan:</span>
            <select
              value={comparisonMode}
              onChange={(e) => setComparisonMode(e.target.value as ComparisonMode)}
              className={cn("h-9 min-w-0 rounded-xl border px-3 text-[12.5px] font-semibold max-sm:h-10 max-sm:flex-1", inputCls)}
            >
              {COMP_MODES.map((cm) => (
                <option key={cm.value} value={cm.value}>
                  {cm.label}
                </option>
              ))}
            </select>

            {comparisonMode === "CUSTOM_COMPARISON" && (
              <div className="flex flex-wrap items-center gap-1.5">
                <input
                  type="date"
                  value={compFrom}
                  onChange={(e) => setCompFrom(e.target.value)}
                  className={cn("h-9 rounded-xl border px-2.5 font-mono text-[12px]", inputCls)}
                />
                <span className={mutedText}>–</span>
                <input
                  type="date"
                  value={compTo}
                  onChange={(e) => setCompTo(e.target.value)}
                  className={cn("h-9 rounded-xl border px-2.5 font-mono text-[12px]", inputCls)}
                />
              </div>
            )}

            <label
              className={cn(
                "inline-flex h-9 cursor-pointer items-center gap-2 rounded-xl border px-3 text-[12px] font-medium transition",
                alignElapsed
                  ? darkMode
                    ? "border-blue-500/40 bg-blue-500/15 text-blue-300"
                    : "border-[#BFDBFE] bg-[#EFF6FF] text-[#1D4ED8]"
                  : subSurface,
              )}
              title="Setarakan jumlah hari berjalan pada periode yang belum selesai"
            >
              <input
                type="checkbox"
                checked={alignElapsed}
                onChange={(e) => setAlignElapsed(e.target.checked)}
                className="h-3.5 w-3.5 rounded accent-[#2563EB]"
              />
              <span>Elapsed Days</span>
            </label>
          </div>
        </div>

        {/* Second Row: Dimension Filters + Threshold Button */}
        <div
          className={cn(
            "flex flex-col justify-between gap-2.5 border-t px-3 py-2.5 sm:flex-row sm:items-center sm:px-4",
            darkMode ? "border-slate-800 bg-slate-900/50" : "border-[#EEF2F6] bg-[#F8FAFC]/80",
          )}
        >
          <div className="flex flex-wrap items-center gap-2">
            <span className={cn("inline-flex items-center gap-1.5 text-[11.5px] font-semibold", mutedText)}>
              <Filter className="h-3.5 w-3.5 text-[#2563EB]" />
              <span>Dimensi:</span>
            </span>

            <select
              value={channel}
              onChange={(e) => setChannel(e.target.value)}
              className={cn("h-8 min-w-0 rounded-lg border px-2.5 text-[12px] font-medium max-sm:h-10 max-sm:flex-1 max-sm:basis-[45%]", inputCls)}
            >
              <option value="ALL">Semua Kanal Penjualan</option>
              {(d?.filter_options?.channels ?? []).map((ch) => (
                <option key={ch.code} value={ch.code}>
                  {ch.label} ({ch.code})
                </option>
              ))}
            </select>

            <select
              value={category}
              onChange={(e) => setCategory(e.target.value)}
              className={cn("h-8 min-w-0 rounded-lg border px-2.5 text-[12px] font-medium max-sm:h-10 max-sm:flex-1 max-sm:basis-[45%]", inputCls)}
            >
              <option value="ALL">Semua Kategori Produk</option>
              {(d?.filter_options?.categories ?? []).map((cat) => (
                <option key={cat} value={cat}>
                  {cat}
                </option>
              ))}
            </select>

            <form
              onSubmit={(e) => {
                e.preventDefault();
                setAppliedSku(skuSearch.trim());
              }}
              className="relative flex items-center max-sm:w-full"
            >
              <Search className="pointer-events-none absolute left-2.5 h-3.5 w-3.5 text-[#94A3B8]" />
              <input
                type="text"
                value={skuSearch}
                onChange={(e) => {
                  setSkuSearch(e.target.value);
                  if (!e.target.value.trim()) setAppliedSku("");
                }}
                placeholder="Cari SKU / Produk (Enter)..."
                className={cn("h-8 w-48 rounded-lg border pr-2.5 pl-8 text-[12px] max-sm:h-10 max-sm:w-full", inputCls)}
              />
            </form>

            {hasActiveDimensionFilter && (
              <button
                type="button"
                onClick={() => {
                  setChannel("ALL");
                  setCategory("ALL");
                  setSkuSearch("");
                  setAppliedSku("");
                }}
                className="inline-flex h-8 items-center gap-1 rounded-lg px-2 text-[11.5px] font-semibold text-[#2563EB] hover:bg-[#2563EB]/10"
              >
                <RotateCcw className="h-3 w-3" />
                <span>Reset</span>
              </button>
            )}
          </div>

          <div className="flex flex-wrap items-center justify-between gap-3">
            {d && (
              <div className={cn("flex flex-wrap items-center gap-1.5 text-[11.5px]", mutedText)}>
                <Calendar className="h-3.5 w-3.5 text-[#2563EB]" />
                <strong className={darkMode ? "text-slate-200" : "text-[#0F172A]"}>{d.windows.current.label}</strong>
                <span className="font-mono text-[11px]">({d.windows.current.from} – {d.windows.current.to})</span>
                <span>vs</span>
                <strong className={darkMode ? "text-slate-200" : "text-[#0F172A]"}>{d.windows.comparison.label}</strong>
                <span className="font-mono text-[11px]">({d.windows.comparison.from} – {d.windows.comparison.to})</span>
              </div>
            )}

            <button
              type="button"
              onClick={() => setShowThresholdConfig((v) => !v)}
              className={cn(
                "inline-flex h-8 items-center gap-1.5 rounded-lg border px-2.5 text-[11.5px] font-medium transition",
                showThresholdConfig
                  ? "border-[#2563EB] bg-[#2563EB] text-white"
                  : darkMode
                    ? "border-slate-700 bg-slate-800 text-slate-300 hover:bg-slate-700"
                    : "border-[#DCE3EE] bg-white text-[#475569] hover:bg-slate-50",
              )}
            >
              <SlidersHorizontal className="h-3.5 w-3.5" />
              <span>Threshold</span>
            </button>
          </div>
        </div>

        {/* Alignment Note Strip (only shown when partial period alignment note exists) */}
        {d?.windows.alignment_note && (
          <div
            className={cn(
              "flex items-center gap-2 border-t px-4 py-2 text-[11.5px] font-medium",
              darkMode
                ? "border-slate-800 bg-blue-950/30 text-blue-300"
                : "border-[#DBEAFE] bg-[#EFF6FF]/70 text-[#1E40AF]",
            )}
          >
            <Clock className="h-3.5 w-3.5 shrink-0" />
            <span>{d.windows.alignment_note}</span>
          </div>
        )}

        {/* Collapsible Threshold Settings */}
        {showThresholdConfig && (
          <div
            className={cn(
              "grid grid-cols-1 gap-3 border-t p-4 text-[12px] sm:grid-cols-3",
              darkMode ? "border-slate-800 bg-slate-900" : "border-[#EEF2F6] bg-[#F8FAFC]",
            )}
          >
            <div>
              <label className="mb-1 block font-semibold">Minimum Pesanan per Periode</label>
              <input
                type="number"
                min={1}
                max={500}
                value={minOrdersTh}
                onChange={(e) => setMinOrdersTh(Math.max(1, Number(e.target.value) || 5))}
                className={cn("h-8.5 w-full rounded-lg border px-2.5 font-mono", inputCls)}
              />
            </div>
            <div>
              <label className="mb-1 block font-semibold">Pita Stabil Revenue &amp; Profit (±%)</label>
              <input
                type="number"
                step={0.5}
                min={0.5}
                max={25}
                value={stableBandTh}
                onChange={(e) => setStableBandTh(Math.max(0.5, Number(e.target.value) || 2.5))}
                className={cn("h-8.5 w-full rounded-lg border px-2.5 font-mono", inputCls)}
              />
            </div>
            <div>
              <label className="mb-1 block font-semibold">Pita Stabil Net Margin (±pp)</label>
              <input
                type="number"
                step={0.25}
                min={0.25}
                max={10}
                value={stableMarginTh}
                onChange={(e) => setStableMarginTh(Math.max(0.25, Number(e.target.value) || 1.0))}
                className={cn("h-8.5 w-full rounded-lg border px-2.5 font-mono", inputCls)}
              />
            </div>
          </div>
        )}
      </section>

      {/* Loading & Error States */}
      {summaryQuery.isError && (
        <div className="rounded-2xl border border-[#FECACA] bg-[#FEF2F2] p-4 text-[13px] font-medium text-[#B91C1C]">
          Gagal memuat Comparison Summary: {errorMessage(summaryQuery.error)}
        </div>
      )}

      {summaryQuery.isLoading && !d ? (
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
          {Array.from({ length: 4 }).map((_, i) => (
            <div key={i} className="h-32 animate-pulse rounded-2xl border border-[#E2E8F0] bg-[#F1F5F9]/70 p-4" />
          ))}
        </div>
      ) : d ? (
        <>
          {/* ================================================================== */}
          {/* 2. EXECUTIVE HERO KPI STRIP (4 PRIMARY METRICS) + TABBED EXPLORER  */}
          {/* ================================================================== */}
          <section className="space-y-4">
            {/* 4 Hero Executive Cards */}
            <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 xl:grid-cols-4">
              {heroMetrics.map((m) => (
                <KpiComparisonCard
                  key={`hero-${m.key}`}
                  m={m}
                  darkMode={darkMode}
                  highlight={m.key === "NET_PROFIT"}
                  hero
                  subtitle={
                    m.key === "NET_REVENUE"
                      ? `${formatNumber(d.current.orders_count)} pesanan · ${formatNumber(d.current.units_sold)} unit`
                      : m.key === "TOTAL_COST"
                        ? `Cost-to-Rev ${d.current.cost_to_revenue_ratio.toFixed(1)}%`
                        : undefined
                  }
                  onDrill={() => setDrillMetric(m.drilldown_key)}
                />
              ))}
            </div>

            {/* Organized Segmented KPI Explorer (All 17 Master KPIs without visual clutter) */}
            <div className={cn("rounded-2xl border p-4 shadow-2xs", surface)}>
              <div className="mb-3.5 flex flex-col justify-between gap-2.5 sm:flex-row sm:items-center">
                <div className="flex flex-wrap items-center gap-1.5">
                  <div className={cn("inline-flex flex-wrap items-center gap-0.5 rounded-xl p-1", segTrackCls)}>
                    {(
                      [
                        { id: "PROFIT", label: "Profit & Margin (5)", icon: Wallet },
                        { id: "REVENUE", label: "Revenue (4)", icon: TrendingUp },
                        { id: "COST", label: "Komponen Biaya (8)", icon: Coins },
                        { id: "ALL", label: "Semua Metrik (17)", icon: Layers },
                      ] as const
                    ).map((tab) => {
                      const Icon = tab.icon;
                      return (
                        <button
                          key={tab.id}
                          type="button"
                          onClick={() => setKpiTab(tab.id)}
                          className={cn(
                            "inline-flex h-7.5 items-center gap-1.5 rounded-lg px-3 text-[12px] font-semibold transition",
                            kpiTab === tab.id
                              ? "bg-[#2563EB] text-white shadow-xs"
                              : darkMode
                                ? "text-slate-300 hover:text-white"
                                : "text-[#475569] hover:text-[#0F172A]",
                          )}
                        >
                          <Icon className="h-3.5 w-3.5" />
                          <span>{tab.label}</span>
                        </button>
                      );
                    })}
                  </div>

                  {d.current.unposted_draft_expenses > 0 && (
                    <span className="rounded-lg border border-[#FDE68A] bg-[#FFFBEB] px-2.5 py-1 text-[11px] font-semibold text-[#92400E]">
                      Unposted Draft: {formatIDR(d.current.unposted_draft_expenses)} (dipisahkan dari Total Cost)
                    </span>
                  )}
                </div>

                <span className={cn("text-[11.5px]", mutedText)}>
                  Klik kartu metrik mana pun untuk menelusuri transaksi sumber
                </span>
              </div>

              <div className="space-y-4">
                {(kpiTab === "REVENUE" || kpiTab === "ALL") && (
                  <div>
                    {kpiTab === "ALL" && (
                      <p className="mb-2 text-[11px] font-bold tracking-wider text-[#2563EB] uppercase">
                        Revenue Performance
                      </p>
                    )}
                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
                      {d.kpi_groups.revenue.map((m) => (
                        <KpiComparisonCard
                          key={m.key}
                          m={m}
                          darkMode={darkMode}
                          onDrill={() => setDrillMetric(m.drilldown_key)}
                        />
                      ))}
                      <div className={cn("flex flex-col justify-between rounded-xl border p-3.5", subSurface)}>
                        <div className="flex items-center justify-between">
                          <span className={cn("text-[12px] font-semibold", mutedText)}>Revenue Growth (Net)</span>
                          <TrendingUp className="h-4 w-4 text-[#2563EB]" />
                        </div>
                        <p
                          className={cn(
                            "mt-2 font-mono text-[20px] font-bold tabular-nums",
                            (d.overall.revenue_growth_pct ?? 0) >= 0 ? "text-[#2563EB]" : "text-[#DC2626]",
                          )}
                        >
                          {fmtPct(d.overall.revenue_growth_pct)}
                        </p>
                        <div className="mt-2.5 border-t border-current/10 pt-2 text-[11px]">
                          <span className={mutedText}>
                            Selisih:{" "}
                            <strong className="font-mono">
                              {formatIDR(d.current.net_revenue - d.comparison.net_revenue)}
                            </strong>
                          </span>
                        </div>
                      </div>
                    </div>
                  </div>
                )}

                {(kpiTab === "PROFIT" || kpiTab === "ALL") && (
                  <div>
                    {kpiTab === "ALL" && (
                      <p className="mb-2 text-[11px] font-bold tracking-wider text-[#2563EB] uppercase">
                        Profit &amp; Margin Performance (Perubahan Margin dalam pp)
                      </p>
                    )}
                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-5">
                      {d.kpi_groups.profit.slice(0, 5).map((m) => (
                        <KpiComparisonCard
                          key={m.key}
                          m={m}
                          darkMode={darkMode}
                          highlight={m.key === "NET_PROFIT"}
                          onDrill={() => setDrillMetric(m.drilldown_key)}
                        />
                      ))}
                    </div>
                  </div>
                )}

                {(kpiTab === "COST" || kpiTab === "ALL") && (
                  <div>
                    {kpiTab === "ALL" && (
                      <p className="mb-2 text-[11px] font-bold tracking-wider text-[#2563EB] uppercase">
                        Cost Performance &amp; Cost Growth
                      </p>
                    )}
                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
                      {d.kpi_groups.cost.map((m) => (
                        <KpiComparisonCard
                          key={m.key}
                          m={m}
                          darkMode={darkMode}
                          onDrill={() => setDrillMetric(m.drilldown_key)}
                        />
                      ))}
                      <div className={cn("flex flex-col justify-between rounded-xl border p-3.5", subSurface)}>
                        <div className="flex items-center justify-between">
                          <span className={cn("text-[12px] font-semibold", mutedText)}>Cost Growth vs Revenue</span>
                          <Activity className="h-4 w-4 text-[#2563EB]" />
                        </div>
                        <p
                          className={cn(
                            "mt-2 font-mono text-[20px] font-bold tabular-nums",
                            d.cost_analysis.cost_vs_revenue_growth.is_outpacing_revenue
                              ? "text-[#DC2626]"
                              : "text-[#059669]",
                          )}
                        >
                          {fmtPct(d.overall.cost_growth_pct)}
                        </p>
                        <div className="mt-2.5 border-t border-current/10 pt-2 text-[11px]">
                          <span className={mutedText}>
                            Cost-to-Rev:{" "}
                            <strong className="font-mono">
                              {d.current.cost_to_revenue_ratio.toFixed(1)}% ({fmtPP(d.cost_analysis.cost_efficiency.change_pp, 1)})
                            </strong>
                          </span>
                        </div>
                      </div>
                    </div>
                  </div>
                )}
              </div>
            </div>
          </section>

          {/* ================================================================== */}
          {/* 3. COMPARISON SUMMARY & OVERALL BUSINESS PERFORMANCE               */}
          {/* ================================================================== */}
          <section className={cn("rounded-2xl border p-4 shadow-2xs sm:p-5", surface)}>
            <div className="grid grid-cols-1 gap-5 xl:grid-cols-12 xl:items-center">
              <div className="space-y-2.5 xl:col-span-8">
                <div className="flex flex-wrap items-center gap-2.5">
                  <span
                    className={cn(
                      "inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-[11.5px] font-bold",
                      overallBadgeStyle(d.overall.status),
                    )}
                  >
                    <Sparkles className="h-3.5 w-3.5" />
                    <span>{d.overall.label}</span>
                  </span>
                  <span className={cn("text-[12px] font-medium", mutedText)}>
                    Comparison Summary · {d.windows.current.label} vs {d.windows.comparison.label}
                  </span>
                </div>

                <h2 className="text-[17px] leading-snug font-bold tracking-[-0.01em]">{d.overall.headline}</h2>
                <p className={cn("max-w-4xl text-[13px] leading-relaxed", mutedText)}>{d.overall.narrative}</p>
                <p className={cn("flex items-start gap-1.5 pt-0.5 text-[11.5px]", mutedText)}>
                  <Info className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#2563EB]" />
                  <span>{d.overall.threshold_explanation}</span>
                </p>
              </div>

              {/* Clean 2x2 Executive Scorecard */}
              <div className="grid grid-cols-2 gap-2.5 xl:col-span-4">
                <div className={cn("rounded-xl border p-3", subSurface)}>
                  <p className={cn("text-[11px] font-medium", mutedText)}>Pertumbuhan Revenue</p>
                  <p className="mt-1 font-mono text-[17px] font-bold text-[#2563EB] tabular-nums">
                    {fmtPct(d.overall.revenue_growth_pct)}
                  </p>
                </div>
                <div className={cn("rounded-xl border p-3", subSurface)}>
                  <p className={cn("text-[11px] font-medium", mutedText)}>Pertumbuhan Biaya</p>
                  <p className="mt-1 font-mono text-[17px] font-bold tabular-nums">
                    {fmtPct(d.overall.cost_growth_pct)}
                  </p>
                </div>
                <div className={cn("rounded-xl border p-3", subSurface)}>
                  <p className={cn("text-[11px] font-medium", mutedText)}>Pertumbuhan Net Profit</p>
                  <p
                    className={cn(
                      "mt-1 font-mono text-[17px] font-bold tabular-nums",
                      (d.overall.net_profit_growth_pct ?? 0) >= 0 ? "text-[#059669]" : "text-[#DC2626]",
                    )}
                  >
                    {fmtPct(d.overall.net_profit_growth_pct)}
                  </p>
                </div>
                <div className={cn("rounded-xl border p-3", subSurface)}>
                  <p className={cn("text-[11px] font-medium", mutedText)}>Perubahan Net Margin</p>
                  <p
                    className={cn(
                      "mt-1 font-mono text-[17px] font-bold tabular-nums",
                      d.overall.net_margin_change_pp >= 0 ? "text-[#059669]" : "text-[#DC2626]",
                    )}
                  >
                    {fmtPP(d.overall.net_margin_change_pp)}
                  </p>
                </div>
              </div>
            </div>

            {/* Multi-Period Strip when MULTI_PERIOD mode is selected */}
            {d.multi_periods.length > 2 && (
              <div className="mt-4 border-t border-current/10 pt-4">
                <p className="mb-2.5 text-[11.5px] font-bold tracking-wider text-[#2563EB] uppercase">
                  Perbandingan Multi-Periode ({d.multi_periods.length} Periode Setara)
                </p>
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                  {d.multi_periods.map((mp, idx) => (
                    <div key={mp.window.key} className={cn("rounded-xl border p-3.5", subSurface)}>
                      <div className="flex items-center justify-between">
                        <span className="text-[12.5px] font-bold">{mp.window.label}</span>
                        {idx === 0 && (
                          <span className="rounded-md bg-[#2563EB] px-2 py-0.5 text-[10px] font-semibold text-white">
                            Periode Aktif
                          </span>
                        )}
                      </div>
                      <div className="mt-2.5 space-y-1.5 text-[12px]">
                        <div className="flex justify-between">
                          <span className={mutedText}>Net Revenue</span>
                          <strong className="font-mono tabular-nums">{formatIDRCompact(mp.financials.net_revenue)}</strong>
                        </div>
                        <div className="flex justify-between">
                          <span className={mutedText}>Total Cost</span>
                          <strong className="font-mono tabular-nums">{formatIDRCompact(mp.financials.total_cost)}</strong>
                        </div>
                        <div className="flex justify-between border-t border-current/10 pt-1">
                          <span className={mutedText}>Net Profit</span>
                          <strong
                            className={cn(
                              "font-mono tabular-nums",
                              mp.financials.net_profit >= 0 ? "text-[#059669]" : "text-[#DC2626]",
                            )}
                          >
                            {formatIDRCompact(mp.financials.net_profit)} ({mp.financials.net_profit_margin.toFixed(1)}%)
                          </strong>
                        </div>
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            )}

            {/* Data Completeness Notice */}
            {d.data_completeness.warnings.length > 0 && (
              <div
                className={cn(
                  "mt-4 flex items-start gap-2.5 rounded-xl border px-3.5 py-2.5 text-[12px]",
                  darkMode
                    ? "border-amber-500/30 bg-amber-500/10 text-amber-200"
                    : "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]",
                )}
              >
                <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-[#D97706]" />
                <div>
                  <span className="font-semibold">Catatan Kelengkapan Data: </span>
                  <span>{d.data_completeness.warnings.join(" ")}</span>
                </div>
              </div>
            )}
          </section>

          {/* ================================================================== */}
          {/* 4. BUSINESS PERFORMANCE INSIGHTS                                   */}
          {/* ================================================================== */}
          <section className="space-y-3">
            <div className="flex flex-wrap items-end justify-between gap-2">
              <div>
                <h2 className="text-[16px] font-bold tracking-[-0.01em]">Business Performance Insights</h2>
                <p className={cn("text-[12px]", mutedText)}>
                  Temuan otomatis berbasis bukti angka terverifikasi beserta dampak bisnis dan tindakan yang disarankan
                </p>
              </div>
              <span className={cn("text-[11.5px] font-medium", mutedText)}>
                {formatNumber(d.insights.length)} insight teridentifikasi
              </span>
            </div>

            <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
              {d.insights.map((ins) => {
                const toneAccent =
                  ins.tone === "positive"
                    ? { dot: "bg-[#059669]", badge: darkMode ? "bg-emerald-500/15 text-emerald-300" : "bg-[#ECFDF5] text-[#065F46]" }
                    : ins.tone === "negative"
                      ? { dot: "bg-[#DC2626]", badge: darkMode ? "bg-rose-500/15 text-rose-300" : "bg-[#FEF2F2] text-[#991B1B]" }
                      : ins.tone === "warning"
                        ? { dot: "bg-[#D97706]", badge: darkMode ? "bg-amber-500/15 text-amber-300" : "bg-[#FFFBEB] text-[#92400E]" }
                        : { dot: "bg-[#2563EB]", badge: darkMode ? "bg-blue-500/15 text-blue-300" : "bg-[#EFF6FF] text-[#1D4ED8]" };

                return (
                  <div
                    key={ins.id}
                    className={cn("flex flex-col justify-between rounded-2xl border p-4.5 shadow-2xs transition", surface)}
                  >
                    <div className="space-y-3">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className={cn("inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-[10.5px] font-bold uppercase", toneAccent.badge)}>
                          <span className={cn("h-1.5 w-1.5 rounded-full", toneAccent.dot)} />
                          <span>{ins.type.replace(/_/g, " ")}</span>
                        </span>

                        <div className="flex items-center gap-2 text-[11px]">
                          <span className={mutedText}>{ins.comparison_period}</span>
                          <span
                            className={cn(
                              "rounded-md px-1.5 py-0.5 font-mono text-[10px] font-semibold",
                              ins.confidence_level === "HIGH"
                                ? darkMode
                                  ? "bg-emerald-500/15 text-emerald-300"
                                  : "bg-[#DCFCE7] text-[#166534]"
                                : ins.confidence_level === "MEDIUM"
                                  ? darkMode
                                    ? "bg-blue-500/15 text-blue-300"
                                    : "bg-[#DBEAFE] text-[#1E40AF]"
                                  : darkMode
                                    ? "bg-amber-500/15 text-amber-300"
                                    : "bg-[#FEF3C7] text-[#92400E]",
                            )}
                          >
                            {ins.confidence_level}
                          </span>
                        </div>
                      </div>

                      <div>
                        <h3 className="text-[14.5px] leading-snug font-bold">{ins.title}</h3>
                        <p className={cn("mt-1 text-[12.5px] leading-relaxed", mutedText)}>{ins.description}</p>
                      </div>

                      {/* Supporting Metrics Clean Strip */}
                      {ins.supporting_metrics.length > 0 && (
                        <div className={cn("grid grid-cols-1 divide-y rounded-xl border sm:grid-cols-3 sm:divide-x sm:divide-y-0", subSurface, darkMode ? "divide-slate-800" : "divide-[#E2E8F0]")}>
                          {ins.supporting_metrics.map((sm) => (
                            <div key={sm.label} className="px-3 py-2">
                              <p className={cn("truncate text-[10.5px] font-medium", mutedText)}>{sm.label}</p>
                              <p className="mt-0.5 font-mono text-[13px] font-bold tabular-nums">{sm.current}</p>
                              <p className={cn("font-mono text-[10.5px] tabular-nums", mutedText)}>
                                vs {sm.previous} ({sm.change})
                              </p>
                            </div>
                          ))}
                        </div>
                      )}

                      {/* Impact & Recommendation */}
                      <div className={cn("space-y-1.5 rounded-xl border px-3 py-2.5 text-[12px] leading-relaxed", subSurface)}>
                        <p>
                          <span className="font-semibold text-[#2563EB]">Dampak Bisnis: </span>
                          <span>{ins.business_impact}</span>
                        </p>
                        <p>
                          <span className="font-semibold text-[#059669]">Rekomendasi: </span>
                          <span>{ins.recommended_action}</span>
                        </p>
                      </div>
                    </div>

                    <div className="mt-3.5 flex items-center justify-end gap-2 border-t border-current/10 pt-3">
                      {ins.drilldown_key && (
                        <button
                          type="button"
                          onClick={() => setDrillMetric(ins.drilldown_key!)}
                          className="inline-flex items-center gap-1 rounded-lg px-2.5 py-1 text-[11.5px] font-semibold text-[#2563EB] transition hover:bg-[#2563EB]/10"
                        >
                          <span>Telusuri Transaksi</span>
                          <ExternalLink className="h-3.5 w-3.5" />
                        </button>
                      )}
                      <button
                        type="button"
                        onClick={() => handleInsightNavigate(ins)}
                        className={cn(
                          "inline-flex items-center gap-1 rounded-lg px-3 py-1 text-[11.5px] font-semibold transition",
                          darkMode
                            ? "bg-blue-500/15 text-blue-300 hover:bg-blue-500/25"
                            : "bg-[#EFF6FF] text-[#1D4ED8] hover:bg-[#DBEAFE]",
                        )}
                      >
                        <span>Lihat Grafik</span>
                        <ArrowRight className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          </section>

          {/* ================================================================== */}
          {/* 5. REVENUE & PROFIT CHARTS (6 INTEGRATED CHARTS)                   */}
          {/* ================================================================== */}
          <section ref={chartsRef} className="space-y-3.5">
            <div className="flex flex-col justify-between gap-2.5 sm:flex-row sm:items-center">
              <div>
                <h2 className="text-[16px] font-bold tracking-[-0.01em]">Visualisasi Tren, Biaya &amp; Profitabilitas</h2>
                <p className={cn("text-[12px]", mutedText)}>
                  Seluruh grafik mengikuti periode &amp; filter dimensi aktif tanpa mengubah angka sumber
                </p>
              </div>
              <div className={cn("inline-flex flex-wrap items-center gap-0.5 rounded-xl p-1", segTrackCls)}>
                {(
                  [
                    { id: "ALL", label: "Semua Grafik (6)" },
                    { id: "TREND", label: "Revenue & Skala" },
                    { id: "COST", label: "Komposisi Biaya" },
                    { id: "PROFITABILITY", label: "Tren Margin" },
                  ] as const
                ).map((tab) => (
                  <button
                    key={tab.id}
                    type="button"
                    onClick={() => setChartLayout(tab.id)}
                    className={cn(
                      "h-7.5 rounded-lg px-3 text-[12px] font-semibold transition",
                      chartLayout === tab.id
                        ? "bg-[#2563EB] text-white shadow-xs"
                        : darkMode
                          ? "text-slate-300 hover:text-white"
                          : "text-[#475569] hover:text-[#0F172A]",
                    )}
                  >
                    {tab.label}
                  </button>
                ))}
              </div>
            </div>

            <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
              {/* D3 Chart 1: Revenue & Profit Trend */}
              {(chartLayout === "ALL" || chartLayout === "TREND") && (
                <div className={cn("rounded-2xl border p-4 shadow-2xs sm:p-5 xl:col-span-7", surface)}>
                  <div className="mb-3 flex items-start justify-between gap-2">
                    <div>
                      <h3 className="text-[14px] font-bold">Revenue &amp; Profit Trend</h3>
                      <p className={cn("text-[11.5px]", mutedText)}>
                        Perbandingan harian Net Revenue berjalan vs periode pembanding dan Net Profit (D3.js)
                      </p>
                    </div>
                    <BarChart3 className="h-4 w-4 shrink-0 text-[#2563EB]" />
                  </div>
                  <D3RevenueProfitTrendChart
                    data={d.daily_series}
                    currentLabel={d.windows.current.label}
                    comparisonLabel={d.windows.comparison.label}
                    darkMode={darkMode}
                  />
                </div>
              )}

              {/* D3 Chart 2: Revenue vs Total Cost */}
              {(chartLayout === "ALL" || chartLayout === "TREND") && (
                <div className={cn("rounded-2xl border p-4 shadow-2xs sm:p-5 xl:col-span-5", surface)}>
                  <div className="mb-3">
                    <h3 className="text-[14px] font-bold">Revenue vs Total Cost</h3>
                    <p className={cn("text-[11.5px]", mutedText)}>
                      Perbandingan skala Net Revenue, Total Cost, dan Net Profit antar periode
                    </p>
                  </div>
                  <D3RevenueVsCostBarChart data={revVsCostBars} darkMode={darkMode} />
                </div>
              )}

              {/* D3 Chart 3: Cost Breakdown Trend */}
              {(chartLayout === "ALL" || chartLayout === "COST") && (
                <div className={cn("rounded-2xl border p-4 shadow-2xs sm:p-5 xl:col-span-7", surface)}>
                  <div className="mb-3">
                    <h3 className="text-[14px] font-bold">Cost Breakdown Trend</h3>
                    <p className={cn("text-[11.5px]", mutedText)}>
                      Komposisi pergerakan biaya harian per kategori pada periode berjalan
                    </p>
                  </div>
                  <D3CostBreakdownStackedChart data={d.daily_series} darkMode={darkMode} />
                </div>
              )}

              {/* D3 Chart 4: Cost Distribution (Interactive Donut + Legend) */}
              {(chartLayout === "ALL" || chartLayout === "COST") && (
                <div className={cn("rounded-2xl border p-4 shadow-2xs sm:p-5 xl:col-span-5", surface)}>
                  <div className="mb-3">
                    <h3 className="text-[14px] font-bold">Cost Distribution ({d.windows.current.label})</h3>
                    <p className={cn("text-[11.5px]", mutedText)}>
                      Proporsi kategori biaya terhadap Total Cost ({formatIDRCompact(d.current.total_cost)}) · Klik segmen untuk drill-down
                    </p>
                  </div>
                  <D3CostDistributionDonutChart
                    data={costDistributionPie}
                    totalCost={d.current.total_cost}
                    darkMode={darkMode}
                    onSelectSlice={(key) => setDrillMetric(key)}
                  />
                </div>
              )}

              {/* D3 Chart 5: Cost Comparison per Category */}
              {(chartLayout === "ALL" || chartLayout === "COST") && (
                <div
                  className={cn(
                    "rounded-2xl border p-4 shadow-2xs sm:p-5",
                    chartLayout === "COST" ? "xl:col-span-12" : "xl:col-span-6",
                    surface,
                  )}
                >
                  <div className="mb-3">
                    <h3 className="text-[14px] font-bold">Cost Comparison per Category</h3>
                    <p className={cn("text-[11.5px]", mutedText)}>
                      Perbandingan nominal biaya per kategori: {d.windows.current.label} vs {d.windows.comparison.label} · Klik baris untuk drill-down
                    </p>
                  </div>
                  <D3CostComparisonHorizontalChart
                    data={costComparisonBars}
                    currentLabel={d.windows.current.label}
                    comparisonLabel={d.windows.comparison.label}
                    darkMode={darkMode}
                    onSelectCategory={(key) => setDrillMetric(key)}
                  />
                </div>
              )}

              {/* D3 Chart 6: Profitability Trend */}
              {(chartLayout === "ALL" || chartLayout === "PROFITABILITY") && (
                <div
                  className={cn(
                    "rounded-2xl border p-4 shadow-2xs sm:p-5",
                    chartLayout === "PROFITABILITY" ? "xl:col-span-12" : "xl:col-span-6",
                    surface,
                  )}
                >
                  <div className="mb-3">
                    <h3 className="text-[14px] font-bold">Profitability &amp; Cost Efficiency Trend</h3>
                    <p className={cn("text-[11.5px]", mutedText)}>
                      Pergerakan harian Gross Margin (%), Net Profit Margin (%), dan Cost-to-Revenue Ratio (%)
                    </p>
                  </div>
                  <D3ProfitabilityTrendChart data={d.daily_series} darkMode={darkMode} />
                </div>
              )}
            </div>
          </section>

          {/* ================================================================== */}
          {/* 6. COST BREAKDOWN & EFFICIENCY ANALYSIS                            */}
          {/* ================================================================== */}
          <section ref={costSectionRef} className={cn("space-y-4 rounded-2xl border p-4 shadow-2xs sm:p-5", surface)}>
            <div className="flex flex-col justify-between gap-2 sm:flex-row sm:items-center">
              <div>
                <h2 className="text-[16px] font-bold tracking-[-0.01em]">Cost Breakdown &amp; Efficiency Analysis</h2>
                <p className={cn("text-[12px]", mutedText)}>
                  Analisis kenaikan terbesar, penghematan terbesar, kontribusi biaya, dan klasifikasi Actual / Posted / Estimated
                </p>
              </div>
            </div>

            {/* 4 Cost Highlight Cards */}
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
              <div className={cn("rounded-xl border p-3.5", subSurface)}>
                <div className="flex items-center justify-between">
                  <p className="text-[11px] font-bold tracking-wider text-[#DC2626] uppercase">Top Cost Increase</p>
                  <TrendingUp className="h-3.5 w-3.5 text-[#DC2626]" />
                </div>
                {d.cost_analysis.top_cost_increase ? (
                  <>
                    <p className="mt-1.5 truncate text-[13px] font-bold">{d.cost_analysis.top_cost_increase.label}</p>
                    <p className="mt-0.5 font-mono text-[14.5px] font-bold text-[#DC2626] tabular-nums">
                      +{formatIDR(d.cost_analysis.top_cost_increase.difference_amount)}{" "}
                      <span className="text-[11.5px]">({fmtPct(d.cost_analysis.top_cost_increase.difference_pct)})</span>
                    </p>
                  </>
                ) : (
                  <p className={cn("mt-2 text-[12px]", mutedText)}>Tidak ada kategori biaya yang naik.</p>
                )}
              </div>

              <div className={cn("rounded-xl border p-3.5", subSurface)}>
                <div className="flex items-center justify-between">
                  <p className="text-[11px] font-bold tracking-wider text-[#059669] uppercase">Top Cost Reduction</p>
                  <TrendingDown className="h-3.5 w-3.5 text-[#059669]" />
                </div>
                {d.cost_analysis.top_cost_reduction ? (
                  <>
                    <p className="mt-1.5 truncate text-[13px] font-bold">{d.cost_analysis.top_cost_reduction.label}</p>
                    <p className="mt-0.5 font-mono text-[14.5px] font-bold text-[#059669] tabular-nums">
                      {formatIDR(d.cost_analysis.top_cost_reduction.difference_amount)}{" "}
                      <span className="text-[11.5px]">({fmtPct(d.cost_analysis.top_cost_reduction.difference_pct)})</span>
                    </p>
                  </>
                ) : (
                  <p className={cn("mt-2 text-[12px]", mutedText)}>Tidak ada penurunan nominal biaya.</p>
                )}
              </div>

              <div className={cn("rounded-xl border p-3.5", subSurface)}>
                <div className="flex items-center justify-between">
                  <p className="text-[11px] font-bold tracking-wider text-[#2563EB] uppercase">Highest Contribution</p>
                  <Coins className="h-3.5 w-3.5 text-[#2563EB]" />
                </div>
                {d.cost_analysis.highest_cost_contribution ? (
                  <>
                    <p className="mt-1.5 truncate text-[13px] font-bold">
                      {d.cost_analysis.highest_cost_contribution.label}
                    </p>
                    <p className="mt-0.5 font-mono text-[14.5px] font-bold text-[#2563EB] tabular-nums">
                      {formatIDRCompact(d.cost_analysis.highest_cost_contribution.current_cost)}{" "}
                      <span className="text-[11.5px]">
                        ({d.cost_analysis.highest_cost_contribution.contribution_to_total_cost_pct.toFixed(1)}%)
                      </span>
                    </p>
                  </>
                ) : (
                  <p className={cn("mt-2 text-[12px]", mutedText)}>Belum ada biaya tercatat.</p>
                )}
              </div>

              <div className={cn("rounded-xl border p-3.5", subSurface)}>
                <div className="flex items-center justify-between">
                  <p className="text-[11px] font-bold tracking-wider text-[#2563EB] uppercase">Cost Efficiency Ratio</p>
                  <CheckCircle2 className="h-3.5 w-3.5 text-[#2563EB]" />
                </div>
                <p className="mt-1.5 font-mono text-[15px] font-bold tabular-nums">
                  {d.cost_analysis.cost_efficiency.current_cost_to_revenue_pct.toFixed(2)}%{" "}
                  <span
                    className={cn(
                      "text-[12px]",
                      d.cost_analysis.cost_efficiency.is_improved ? "text-[#059669]" : "text-[#D97706]",
                    )}
                  >
                    ({fmtPP(d.cost_analysis.cost_efficiency.change_pp)})
                  </span>
                </p>
                <p className={cn("mt-0.5 text-[11px]", mutedText)}>
                  Sebelumnya {d.cost_analysis.cost_efficiency.previous_cost_to_revenue_pct.toFixed(2)}% thd Net Revenue
                </p>
              </div>
            </div>

            <div
              className={cn(
                "rounded-xl border px-3.5 py-2.5 text-[12.5px]",
                darkMode
                  ? "border-blue-500/30 bg-blue-500/10 text-blue-200"
                  : "border-[#DBEAFE] bg-[#EFF6FF]/70 text-[#1E3A8A]",
              )}
            >
              <strong className="font-semibold">Cost Growth vs Revenue Growth:</strong>{" "}
              {d.cost_analysis.cost_vs_revenue_growth.verdict}
            </div>

            {/* 6-Category Cost Performance Table */}
            <div className={cn("overflow-x-auto rounded-xl border", darkMode ? "border-slate-800" : "border-[#EEF2F6]")}>
              <table className="stack-table w-full text-left text-[12.5px]">
                <thead>
                  <tr
                    className={cn(
                      "border-b text-[11px] font-semibold tracking-wider uppercase",
                      darkMode ? "border-slate-800 bg-slate-900/80 text-slate-400" : "border-[#EEF2F6] bg-[#F8FAFC] text-[#64748B]",
                    )}
                  >
                    <th className="px-3.5 py-2.5">Kategori Biaya &amp; Sumber</th>
                    <th className="px-3 py-2.5 text-right">Previous</th>
                    <th className="px-3 py-2.5 text-right">Current</th>
                    <th className="px-3 py-2.5 text-right">Difference</th>
                    <th className="px-3 py-2.5 text-right">Change %</th>
                    <th className="px-3 py-2.5 text-right">% Total Cost</th>
                    <th className="px-3 py-2.5 text-right">% Revenue</th>
                    <th className="px-3 py-2.5">Kualitas Data</th>
                    <th className="px-3.5 py-2.5 text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody className={cn("divide-y", darkMode ? "divide-slate-800" : "divide-[#F1F5F9]")}>
                  {d.cost_analysis.categories.map((c) => (
                    <tr key={c.key} className="transition-colors hover:bg-[#2563EB]/[0.04]">
                      <td className="px-3.5 py-3">
                        <p className="font-semibold">{c.label}</p>
                        <p className={cn("text-[11px]", mutedText)}>{c.source_system}</p>
                      </td>
                      <td className={cn("px-3 py-3 text-right font-mono tabular-nums", mutedText)}>
                        {formatIDR(c.previous_cost)}
                      </td>
                      <td className="px-3 py-3 text-right font-mono font-bold tabular-nums">
                        {formatIDR(c.current_cost)}
                      </td>
                      <td
                        className={cn(
                          "px-3 py-3 text-right font-mono font-semibold tabular-nums",
                          c.difference_amount > 0 ? "text-[#DC2626]" : c.difference_amount < 0 ? "text-[#059669]" : mutedText,
                        )}
                      >
                        {c.difference_amount > 0 ? `+${formatIDR(c.difference_amount)}` : formatIDR(c.difference_amount)}
                      </td>
                      <td className="px-3 py-3 text-right font-mono font-semibold tabular-nums">
                        {fmtPct(c.difference_pct)}
                      </td>
                      <td className="px-3 py-3 text-right font-mono tabular-nums">
                        {c.contribution_to_total_cost_pct.toFixed(1)}%
                      </td>
                      <td className="px-3 py-3 text-right font-mono tabular-nums">
                        {c.contribution_to_revenue_pct.toFixed(1)}%{" "}
                        <span className={cn("text-[10.5px]", mutedText)}>({fmtPP(c.revenue_ratio_change_pp, 1)})</span>
                      </td>
                      <td className="px-3 py-3">
                        <div className="flex flex-wrap gap-1">
                          {c.actual_amount > 0 && (
                            <span className="rounded-md bg-[#DCFCE7] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[#166534]">
                              Actual {formatIDRCompact(c.actual_amount)}
                            </span>
                          )}
                          {c.posted_amount > 0 && (
                            <span className="rounded-md bg-[#DBEAFE] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[#1E40AF]">
                              Posted {formatIDRCompact(c.posted_amount)}
                            </span>
                          )}
                          {c.estimated_amount > 0 && (
                            <span className="rounded-md bg-[#FEF3C7] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[#92400E]">
                              Est {formatIDRCompact(c.estimated_amount)}
                            </span>
                          )}
                          {c.unposted_amount > 0 && (
                            <span className="rounded-md bg-[#F1F5F9] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[#475569]">
                              Unposted {formatIDRCompact(c.unposted_amount)}
                            </span>
                          )}
                        </div>
                      </td>
                      <td className="px-3.5 py-3 text-right">
                        <button
                          type="button"
                          onClick={() => setDrillMetric(c.drilldown_key)}
                          className={cn(
                            "rounded-lg border px-2.5 py-1 text-[11.5px] font-semibold transition",
                            darkMode
                              ? "border-blue-500/30 bg-blue-500/15 text-blue-300 hover:bg-blue-500/25"
                              : "border-[#BFDBFE] bg-[#EFF6FF] text-[#1D4ED8] hover:bg-[#DBEAFE]",
                          )}
                        >
                          Telusuri →
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>

          {/* ================================================================== */}
          {/* 7. DETAILED COMPARISON TABLE (SORTABLE, FILTERABLE, DRILL-DOWN)    */}
          {/* ================================================================== */}
          <section ref={tableSectionRef} className={cn("space-y-4 rounded-2xl border p-4 shadow-2xs sm:p-5", surface)}>
            <div className="flex flex-col justify-between gap-3 lg:flex-row lg:items-center">
              <div>
                <h2 className="text-[16px] font-bold tracking-[-0.01em]">Detailed Comparison Table</h2>
                <p className={cn("text-[12px]", mutedText)}>
                  Komparasi lengkap seluruh metrik Revenue, Cost, Profit, dan Margin (pp) beserta sumber data resmi
                </p>
              </div>

              <div className="flex flex-wrap items-center gap-2">
                <div className={cn("inline-flex flex-wrap items-center gap-0.5 rounded-xl p-1", segTrackCls)}>
                  {(
                    [
                      { id: "ALL", label: "Semua" },
                      { id: "REVENUE", label: "Revenue" },
                      { id: "COST", label: "Costs" },
                      { id: "PROFIT", label: "Profit" },
                      { id: "UP", label: "Naik ↑" },
                      { id: "DOWN", label: "Turun ↓" },
                    ] as const
                  ).map((f) => (
                    <button
                      key={f.id}
                      type="button"
                      onClick={() => setTableGroupFilter(f.id)}
                      className={cn(
                        "h-7 rounded-lg px-2.5 text-[11.5px] font-semibold transition",
                        tableGroupFilter === f.id
                          ? "bg-[#2563EB] text-white shadow-xs"
                          : darkMode
                            ? "text-slate-300 hover:text-white"
                            : "text-[#475569] hover:text-[#0F172A]",
                      )}
                    >
                      {f.label}
                    </button>
                  ))}
                </div>

                <div className="relative">
                  <Search className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-[#94A3B8]" />
                  <input
                    type="text"
                    value={tableSearch}
                    onChange={(e) => setTableSearch(e.target.value)}
                    placeholder="Cari metrik..."
                    className={cn("h-8.5 w-40 rounded-xl border pr-2.5 pl-8 text-[12px]", inputCls)}
                  />
                </div>

                <button
                  type="button"
                  onClick={exportComparisonCsv}
                  className="inline-flex h-8.5 items-center gap-1.5 rounded-xl bg-[#2563EB] px-3.5 text-[12px] font-semibold text-white shadow-xs transition hover:bg-[#1D4ED8]"
                >
                  <Download className="h-3.5 w-3.5" />
                  <span>Export CSV</span>
                </button>
              </div>
            </div>

            <div className={cn("overflow-x-auto rounded-xl border", darkMode ? "border-slate-800" : "border-[#EEF2F6]")}>
              <table className="stack-table w-full text-left text-[12.5px]">
                <thead>
                  <tr
                    className={cn(
                      "border-b text-[11px] font-semibold tracking-wider uppercase",
                      darkMode ? "border-slate-800 bg-slate-900/80 text-slate-400" : "border-[#EEF2F6] bg-[#F8FAFC] text-[#64748B]",
                    )}
                  >
                    <th className="px-3.5 py-2.5">
                      <button
                        type="button"
                        onClick={() => {
                          setSortCol("label");
                          setSortDesc((v) => !v);
                        }}
                        className="inline-flex items-center gap-1"
                      >
                        <span>Metric</span>
                        <ArrowUpDown className="h-3 w-3" />
                      </button>
                    </th>
                    <th className="px-3 py-2.5 text-right">
                      <button
                        type="button"
                        onClick={() => {
                          setSortCol("current");
                          setSortDesc((v) => !v);
                        }}
                        className="inline-flex items-center gap-1"
                      >
                        <span>Current ({d.windows.current.label})</span>
                        <ArrowUpDown className="h-3 w-3" />
                      </button>
                    </th>
                    <th className="px-3 py-2.5 text-right">
                      <button
                        type="button"
                        onClick={() => {
                          setSortCol("previous");
                          setSortDesc((v) => !v);
                        }}
                        className="inline-flex items-center gap-1"
                      >
                        <span>Comparison ({d.windows.comparison.label})</span>
                        <ArrowUpDown className="h-3 w-3" />
                      </button>
                    </th>
                    <th className="px-3 py-2.5 text-right">
                      <button
                        type="button"
                        onClick={() => {
                          setSortCol("diff");
                          setSortDesc((v) => !v);
                        }}
                        className="inline-flex items-center gap-1"
                      >
                        <span>Difference</span>
                        <ArrowUpDown className="h-3 w-3" />
                      </button>
                    </th>
                    <th className="px-3 py-2.5 text-right">
                      <button
                        type="button"
                        onClick={() => {
                          setSortCol("pct");
                          setSortDesc((v) => !v);
                        }}
                        className="inline-flex items-center gap-1"
                      >
                        <span>Change (% / pp)</span>
                        <ArrowUpDown className="h-3 w-3" />
                      </button>
                    </th>
                    <th className="px-3 py-2.5 text-center">Status</th>
                    <th className="px-3.5 py-2.5 text-right">Sumber &amp; Drill-Down</th>
                  </tr>
                </thead>
                <tbody className={cn("divide-y", darkMode ? "divide-slate-800" : "divide-[#F1F5F9]")}>
                  {filteredTableRows.map((r) => (
                    <tr key={r.key} className="transition-colors hover:bg-[#2563EB]/[0.04]">
                      <td className="px-3.5 py-3">
                        <div className="flex items-center gap-1.5">
                          <span className="font-semibold">{r.label}</span>
                          {METRIC_TOOLTIPS[r.key] && (
                            <span title={METRIC_TOOLTIPS[r.key]} className="cursor-help text-[#94A3B8]">
                              <HelpCircle className="h-3.5 w-3.5" />
                            </span>
                          )}
                        </div>
                        <span className={cn("text-[10px] font-semibold tracking-wider uppercase", mutedText)}>
                          {r.group}
                        </span>
                      </td>
                      <td className="px-3 py-3 text-right font-mono font-bold tabular-nums">
                        {fmtMetricVal(r.current_value, r.unit)}
                      </td>
                      <td className={cn("px-3 py-3 text-right font-mono tabular-nums", mutedText)}>
                        {fmtMetricVal(r.previous_value, r.unit)}
                      </td>
                      <td className="px-3 py-3 text-right font-mono font-semibold tabular-nums">
                        {r.unit === "PCT"
                          ? fmtPP(r.margin_change_pp)
                          : r.difference_amount > 0
                            ? `+${formatIDR(r.difference_amount)}`
                            : formatIDR(r.difference_amount)}
                      </td>
                      <td className="px-3 py-3 text-right font-mono font-semibold tabular-nums">
                        <span className="inline-flex items-center gap-1">
                          {r.direction === "UP" ? (
                            <ArrowUpRight className="h-3.5 w-3.5" />
                          ) : r.direction === "DOWN" ? (
                            <ArrowDownRight className="h-3.5 w-3.5" />
                          ) : (
                            <Minus className="h-3.5 w-3.5" />
                          )}
                          <span>{r.unit === "PCT" ? fmtPP(r.margin_change_pp) : fmtPct(r.difference_pct)}</span>
                        </span>
                      </td>
                      <td className="px-3 py-3 text-center">
                        <span
                          className={cn(
                            "inline-flex rounded-full border px-2.5 py-0.5 text-[11px] font-semibold",
                            statusPillStyle(r.status),
                          )}
                        >
                          {r.status_label}
                        </span>
                      </td>
                      <td className="px-3.5 py-3 text-right">
                        <button
                          type="button"
                          onClick={() => setDrillMetric(r.drilldown_key)}
                          className="inline-flex items-center gap-1 text-[11.5px] font-semibold text-[#2563EB] hover:underline"
                        >
                          <span>{r.source_system}</span>
                          <ExternalLink className="h-3 w-3" />
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
        </>
      ) : null}

      {/* ==================================================================== */}
      {/* SOURCE TRANSACTIONS DRILL-DOWN DRAWER                                */}
      {/* ==================================================================== */}
      <DetailDrawer
        open={!!drillMetric}
        onClose={() => setDrillMetric(null)}
        title={drillQuery.data?.metric_label || "Telusuri Transaksi Sumber"}
        subtitle={
          drillQuery.data
            ? `Sumber Resmi: ${drillQuery.data.source_system} · Periode ${drillQuery.data.period_label}`
            : "Memuat rincian transaksi..."
        }
      >
        {drillQuery.isLoading ? (
          <div className="py-12 text-center text-[13px] text-[#64748B]">Memuat rincian transaksi sumber...</div>
        ) : drillQuery.isError ? (
          <div className="rounded-xl border border-[#FECACA] bg-[#FEF2F2] p-3 text-[12.5px] text-[#B91C1C]">
            {errorMessage(drillQuery.error)}
          </div>
        ) : drillQuery.data ? (
          <div className="space-y-4 text-[12.5px]">
            <div className="grid grid-cols-2 gap-3 rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] p-3.5">
              <div>
                <p className="text-[11px] font-medium text-[#64748B]">Total Diakui / Tercatat</p>
                <p className="mt-0.5 font-mono text-[16px] font-bold text-[#0F172A] tabular-nums">
                  {formatIDR(drillQuery.data.total_amount)}
                </p>
              </div>
              <div className="space-y-0.5 text-[11px] text-[#475569]">
                {drillQuery.data.actual_amount > 0 && (
                  <p>
                    Actual: <strong className="font-mono text-[#059669]">{formatIDR(drillQuery.data.actual_amount)}</strong>
                  </p>
                )}
                {drillQuery.data.posted_amount > 0 && (
                  <p>
                    Posted: <strong className="font-mono text-[#2563EB]">{formatIDR(drillQuery.data.posted_amount)}</strong>
                  </p>
                )}
                {drillQuery.data.estimated_amount > 0 && (
                  <p>
                    Estimated: <strong className="font-mono text-[#D97706]">{formatIDR(drillQuery.data.estimated_amount)}</strong>
                  </p>
                )}
                {drillQuery.data.unposted_amount > 0 && (
                  <p>
                    Unposted (DRAFT):{" "}
                    <strong className="font-mono text-[#64748B]">{formatIDR(drillQuery.data.unposted_amount)}</strong>
                  </p>
                )}
              </div>
            </div>

            {drillQuery.data.items.length === 0 ? (
              <div className="rounded-xl border border-dashed border-[#CBD5E1] py-10 text-center text-[#64748B]">
                Tidak ada baris transaksi pada filter &amp; periode ini.
              </div>
            ) : (
              <div className="divide-y divide-[#F1F5F9] overflow-hidden rounded-xl border border-[#E2E8F0] bg-white">
                {drillQuery.data.items.map((it) => (
                  <div key={it.id} className="flex items-start justify-between gap-3 p-3 transition hover:bg-[#F8FAFC]">
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="font-mono text-[11.5px] font-semibold text-[#2563EB]">{it.reference}</span>
                        <span
                          className={cn(
                            "rounded-md px-1.5 py-0.5 font-mono text-[10px] font-semibold",
                            it.accounting_status === "ACTUAL" || it.accounting_status === "POSTED"
                              ? "bg-[#DCFCE7] text-[#166534]"
                              : it.accounting_status === "UNPOSTED" || it.accounting_status === "MISSING_HPP"
                                ? "bg-[#FEE2E2] text-[#991B1B]"
                                : "bg-[#FEF3C7] text-[#92400E]",
                          )}
                        >
                          {it.accounting_status}
                        </span>
                      </div>
                      <p className="mt-0.5 truncate font-semibold text-[#0F172A]">{it.title}</p>
                      <p className="text-[11px] text-[#64748B]">
                        {it.date} · {it.channel_or_store} · {it.source_system}
                      </p>
                    </div>
                    <div className="shrink-0 text-right">
                      <p className="font-mono font-bold text-[#0F172A] tabular-nums">{formatIDR(it.amount)}</p>
                      {it.secondary_label && (
                        <p className="font-mono text-[10.5px] text-[#64748B] tabular-nums">
                          {it.secondary_label}: {formatIDR(it.secondary_amount)}
                        </p>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        ) : null}
      </DetailDrawer>
    </div>
  );
}

// ============================================================================
// Reusable KPI Comparison Card Component
// ============================================================================

function KpiComparisonCard({
  m,
  darkMode,
  highlight = false,
  hero = false,
  subtitle,
  onDrill,
}: {
  m: MetricComparison;
  darkMode: boolean;
  highlight?: boolean;
  hero?: boolean;
  subtitle?: string;
  onDrill: () => void;
}) {
  const pillCls =
    m.status === "POSITIVE"
      ? darkMode
        ? "border-emerald-500/30 bg-emerald-500/15 text-emerald-300"
        : "border-[#A7F3D0] bg-[#ECFDF5] text-[#059669]"
      : m.status === "NEGATIVE"
        ? darkMode
          ? "border-rose-500/30 bg-rose-500/15 text-rose-300"
          : "border-[#FECACA] bg-[#FEF2F2] text-[#DC2626]"
        : m.status === "ATTENTION"
          ? darkMode
            ? "border-amber-500/30 bg-amber-500/15 text-amber-300"
            : "border-[#FDE68A] bg-[#FFFBEB] text-[#D97706]"
          : darkMode
            ? "border-blue-500/30 bg-blue-500/15 text-blue-300"
            : "border-[#BFDBFE] bg-[#EFF6FF] text-[#2563EB]";

  return (
    <button
      type="button"
      onClick={onDrill}
      title={METRIC_TOOLTIPS[m.key] || m.source_system}
      className={cn(
        "group flex flex-col justify-between text-left transition",
        hero ? "rounded-2xl border p-4 shadow-2xs" : "rounded-xl border p-3.5",
        highlight
          ? darkMode
            ? "border-blue-500/60 bg-gradient-to-br from-[#0F172A] to-blue-950/50 hover:border-blue-400"
            : "border-[#93C5FD] bg-gradient-to-br from-white via-white to-[#EFF6FF]/75 hover:border-[#2563EB]"
          : darkMode
            ? hero
              ? "border-slate-800 bg-[#0F172A] hover:border-blue-500/60"
              : "border-slate-800/90 bg-slate-900/75 hover:border-blue-500/60"
            : hero
              ? "border-[#E6ECF5] bg-white hover:border-[#2563EB]/60 hover:shadow-xs"
              : "border-[#EEF2F6] bg-[#F8FAFC]/60 hover:border-[#93C5FD] hover:bg-white",
      )}
    >
      <div>
        <div className="flex items-start justify-between gap-2">
          <span
            className={cn(
              "text-[12px] font-semibold leading-snug",
              darkMode ? "text-slate-300" : "text-[#475569]",
            )}
          >
            {m.label}
          </span>
          <span
            className={cn(
              "inline-flex shrink-0 items-center gap-0.5 rounded-md border px-1.5 py-0.5 font-mono text-[10.5px] font-semibold tabular-nums",
              pillCls,
            )}
          >
            {m.direction === "UP" ? (
              <ArrowUpRight className="h-3 w-3" />
            ) : m.direction === "DOWN" ? (
              <ArrowDownRight className="h-3 w-3" />
            ) : (
              <Minus className="h-3 w-3" />
            )}
            <span>{m.unit === "PCT" ? fmtPP(m.margin_change_pp) : fmtPct(m.difference_pct)}</span>
          </span>
        </div>

        <p
          className={cn(
            "mt-2 font-mono leading-tight font-bold tracking-[-0.02em] tabular-nums",
            hero ? "text-[23px]" : "text-[19px]",
          )}
        >
          {fmtMetricVal(m.current_value, m.unit, true)}
        </p>

        {m.unit === "IDR" ? (
          <p className={cn("mt-0.5 font-mono text-[10.5px] tabular-nums", darkMode ? "text-slate-500" : "text-[#94A3B8]")}>
            {subtitle ?? formatIDR(m.current_value)}
          </p>
        ) : subtitle ? (
          <p className={cn("mt-0.5 text-[11px]", darkMode ? "text-slate-400" : "text-[#64748B]")}>{subtitle}</p>
        ) : null}
      </div>

      <div className="mt-3 flex items-center justify-between gap-2 border-t border-current/10 pt-2 text-[11px]">
        <span className={darkMode ? "text-slate-400" : "text-[#64748B]"}>
          Prev: <strong className="font-mono tabular-nums">{fmtMetricVal(m.previous_value, m.unit, true)}</strong>
        </span>
        <span
          className={cn(
            "font-mono font-semibold tabular-nums",
            m.status === "POSITIVE"
              ? "text-[#059669]"
              : m.status === "NEGATIVE"
                ? "text-[#DC2626]"
                : "text-[#2563EB]",
          )}
        >
          {m.unit === "PCT"
            ? fmtPP(m.margin_change_pp)
            : m.difference_amount > 0
              ? `+${formatIDRCompact(m.difference_amount)}`
              : formatIDRCompact(m.difference_amount)}
        </span>
      </div>
    </button>
  );
}
