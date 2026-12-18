"use client";

import Link from "next/link";
import { useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useQuery } from "@tanstack/react-query";
import {
  ArrowDownRight,
  ArrowRight,
  ArrowUpRight,
  Boxes,
  Calculator,
  ChevronRight,
  Loader2,
  Megaphone,
  MoonStar,
  Plus,
  RefreshCw,
  Rocket,
  ShoppingCart,
  Sun,
  Sunrise,
  Sunset,
  TrendingDown,
  TrendingUp,
  Volume2,
  VolumeX,
  Wallet,
  X,
} from "lucide-react";
import {
  claimProfitAnnouncement,
  playProfitSound,
  profitDropBreakdown,
  profitDropReason,
  profitMessage,
  profitSoundEnabled,
  recordProfitDropEvent,
  setProfitSoundEnabled,
  type ProfitSnapshot,
  unlockProfitSound,
} from "@/features/finance/profit-sound";
import {
  DateRangeSelect,
  dateRangeBounds,
  dateRangeLabel,
  toLocalDateKey,
} from "@/components/enterprise/date-range-filter";
import { useDashboardDate } from "@/features/dashboard/dashboard-date-context";
import { FinanceTrendApexChart, type DailyTrendPoint } from "@/features/dashboard/finance-trend-chart";
import { LiveProfitTransactions } from "@/features/dashboard/live-profit-transactions";
import { ProductProfitRanking } from "@/features/dashboard/product-profit-ranking";
import { MultiStoreDashboardGrid } from "@/features/dashboard/multi-store-grid";
import { DashboardKpiModal, type DashboardKpiModalKind } from "@/features/dashboard/dashboard-kpi-modals";
import { api } from "@/lib/api/client";
import { useCanModule, useSession } from "@/lib/auth/session";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn, formatNumber } from "@/lib/utils/format";

type MetricWithTrend = {
  current: number;
  previous: number;
  growth_pct: number;
  trend: "UP" | "DOWN" | "FLAT";
  positive: boolean;
};

type ExecFinanceSummaryBreakdown = {
  total_orders: number;
  total_units: number;
  ad_spend: number;
  ad_tax?: number;
  cancelled_orders?: number;
  cancelled_paid_orders?: number;
  unpaid_orders?: number;
  refund_and_return_total?: number;
  cogs?: number;
  marketplace_fees?: number;
  cost_rules_amt?: number;
  posted_expenses_amt?: number;
  asset_depreciation_amt?: number;
  asset_maintenance_amt?: number;
  loan_interest_penalty_amt?: number;
};

type ExecFinanceOverview = {
  period_from: string;
  period_to: string;
  prev_period_from: string;
  prev_period_to: string;
  days: number;
  revenue: MetricWithTrend;
  expenses: MetricWithTrend;
  gross_profit: MetricWithTrend;
  net_profit: MetricWithTrend;
  net_margin_pct: MetricWithTrend;
  total_liabilities: number;
  daily_performance: Array<{
    date: string;
    orders: number;
    net_sales: number;
    cogs: number;
    marketplace_fees: number;
    ad_spend: number;
    operating_costs: number;
    net_profit: number;
  }>;
  health_score: number;
  summary_breakdown?: ExecFinanceSummaryBreakdown;
  cache_hit?: boolean;
};

function getFormattedTodayLabel(): string {
  return new Intl.DateTimeFormat("id-ID", {
    weekday: "long",
    day: "numeric",
    month: "long",
    year: "numeric",
  }).format(new Date());
}

function HealthScoreBadge({ score, loading = false }: { score: number; loading?: boolean }) {
  if (loading) {
    return (
      <div className="inline-flex shrink-0 items-center gap-2 rounded-xl border border-[#E6ECF5] bg-white px-2 py-1.5 shadow-2xs sm:gap-3 sm:rounded-2xl sm:px-3.5 sm:py-2">
        <div className="provio-skeleton h-9 w-9 shrink-0 rounded-full sm:h-11 sm:w-11" />
        <div className="space-y-1.5 pr-1">
          <div className="provio-skeleton h-2.5 w-16 rounded" />
          <div className="provio-skeleton hidden h-3.5 w-12 rounded sm:block" />
        </div>
      </div>
    );
  }
  const clamped = Math.max(0, Math.min(100, Math.round(score)));
  const r = 16;
  const c = 2 * Math.PI * r;
  const offset = c - (clamped / 100) * c;

  const meta =
    clamped >= 75
      ? {
        stroke: "#10B981",
        track: "#D1FAE5",
        cardCls: "border-emerald-200/80 bg-gradient-to-br from-emerald-50/90 to-white hover:border-emerald-300",
        badgeCls: "bg-emerald-100/80 text-emerald-800",
        scoreCls: "text-emerald-700",
        label: "Sehat",
      }
      : clamped >= 50
        ? {
          stroke: "#F59E0B",
          track: "#FEF3C7",
          cardCls: "border-amber-200/80 bg-gradient-to-br from-amber-50/80 to-white hover:border-amber-300",
          badgeCls: "bg-amber-100/80 text-amber-800",
          scoreCls: "text-amber-700",
          label: "Cukup",
        }
        : {
          stroke: "#EF4444",
          track: "#FEE2E2",
          cardCls: "border-rose-200/80 bg-gradient-to-br from-rose-50/80 to-white hover:border-rose-300",
          badgeCls: "bg-rose-100/80 text-rose-800",
          scoreCls: "text-rose-700",
          label: "Waspada",
        };

  return (
    <Link
      href="/finance"
      title="Lihat rincian Financial Health Score di Financial Overview"
      className={cn(
        "group inline-flex shrink-0 items-center gap-2 rounded-xl border px-2 py-1.5 shadow-2xs transition sm:gap-3 sm:rounded-2xl sm:px-3.5 sm:py-2",
        meta.cardCls,
      )}
    >
      {/* Radial SVG Progress Gauge */}
      <div className="relative flex h-9 w-9 shrink-0 items-center justify-center sm:h-11 sm:w-11">
        <svg className="h-full w-full -rotate-90" viewBox="0 0 40 40" aria-hidden="true">
          <circle cx="20" cy="20" r={r} fill="none" stroke={meta.track} strokeWidth="3.8" />
          <circle
            cx="20"
            cy="20"
            r={r}
            fill="none"
            stroke={meta.stroke}
            strokeWidth="3.8"
            strokeLinecap="round"
            strokeDasharray={c}
            strokeDashoffset={offset}
            className="transition-all duration-500"
          />
        </svg>
        <span className={cn("absolute text-[11.5px] font-extrabold tabular-nums sm:text-[13px]", meta.scoreCls)}>
          {clamped}
        </span>
      </div>

      {/* Text Label & Status */}
      <div className="min-w-0 pr-0.5 text-left">
        <div className="flex flex-col items-start gap-0.5 sm:flex-row sm:items-center sm:gap-1.5">
          <span className="text-[10px] leading-tight font-semibold tracking-tight text-[#64748B] whitespace-nowrap sm:text-[11px]">
            Health Score
          </span>
          <span className={cn("inline-flex items-center gap-0.5 rounded-full px-1.5 py-0.5 text-[9.5px] leading-none font-bold", meta.badgeCls)}>
            <span>{meta.label}</span>
            <ChevronRight className="h-2.5 w-2.5 sm:hidden" />
          </span>
        </div>
        <div className="mt-0.5 hidden items-baseline gap-1 sm:flex">
          <span className="text-[14px] font-extrabold text-[#0F172A] tabular-nums sm:text-[15.5px]">
            {clamped}
          </span>
          <span className="text-[11px] font-medium text-[#94A3B8]">/ 100</span>
          <ChevronRight className="ml-0.5 h-3.5 w-3.5 text-[#94A3B8] transition group-hover:translate-x-0.5 group-hover:text-[#007AFF]" />
        </div>
      </div>
    </Link>
  );
}

function getTimeGreetingMeta(): {
  text: string;
  period: "morning" | "noon" | "evening" | "night";
} {
  const h = new Date().getHours();
  if (h >= 5 && h < 11) return { text: "Selamat Pagi", period: "morning" };
  if (h >= 11 && h < 15) return { text: "Selamat Siang", period: "noon" };
  if (h >= 15 && h < 18) return { text: "Selamat Sore", period: "evening" };
  return { text: "Selamat Malam", period: "night" };
}

function TimeGreetingIcon({ period }: { period: "morning" | "noon" | "evening" | "night" }) {
  if (period === "morning") {
    return (
      <span
        aria-hidden="true"
        className="relative inline-flex h-6.5 w-6.5 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-gradient-to-b from-sky-300 via-amber-200 to-orange-300 shadow-[0_3px_10px_rgba(251,146,60,0.38)] ring-1 ring-amber-300/60 sm:h-9 sm:w-9 sm:rounded-xl"
      >
        <svg viewBox="0 0 36 36" className="h-full w-full">
          {/* Rising golden sun */}
          <g className="animate-provio-sunrise">
            <circle cx="18" cy="21" r="8.5" fill="#FDE047" opacity="0.45" />
            <circle cx="18" cy="21" r="6" fill="#F59E0B" />
            <circle cx="18" cy="21" r="4.5" fill="#FEF08A" />
          </g>
          {/* Drifting morning cloud */}
          <g className="animate-provio-cloud">
            <path
              d="M7 15.5a3 3 0 0 1 5.6-1.4A2.4 2.4 0 0 1 16 16.3a2.2 2.2 0 0 1-2.2 2.2H8.5A2.5 2.5 0 0 1 7 15.5Z"
              fill="#FFFFFF"
              opacity="0.92"
            />
          </g>
          {/* Warm horizon */}
          <rect x="0" y="25" width="36" height="11" fill="#FB923C" opacity="0.4" />
          <line x1="4" y1="25" x2="32" y2="25" stroke="#FFF7ED" strokeWidth="1.4" strokeLinecap="round" opacity="0.85" />
        </svg>
      </span>
    );
  }

  if (period === "noon") {
    return (
      <span
        aria-hidden="true"
        className="relative inline-flex h-6.5 w-6.5 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-gradient-to-b from-sky-400 via-sky-500 to-blue-500 shadow-[0_3px_10px_rgba(14,165,233,0.42)] ring-1 ring-sky-300/60 sm:h-9 sm:w-9 sm:rounded-xl"
      >
        <svg viewBox="0 0 36 36" className="h-full w-full">
          {/* Rotating sunbeams */}
          <g className="animate-provio-sunspin" stroke="#FEF08A" strokeWidth="1.8" strokeLinecap="round">
            <line x1="18" y1="4.5" x2="18" y2="7.5" />
            <line x1="18" y1="24.5" x2="18" y2="27.5" />
            <line x1="6.5" y1="16" x2="9.5" y2="16" />
            <line x1="26.5" y1="16" x2="29.5" y2="16" />
            <line x1="10" y1="8" x2="12.1" y2="10.1" />
            <line x1="23.9" y1="21.9" x2="26" y2="24" />
            <line x1="26" y1="8" x2="23.9" y2="10.1" />
            <line x1="12.1" y1="21.9" x2="10" y2="24" />
          </g>
          <circle cx="18" cy="16" r="6" fill="#FACC15" />
          <circle cx="18" cy="16" r="4.3" fill="#FEF9C3" />
          {/* Fluffy drifting cloud */}
          <g className="animate-provio-cloud">
            <path
              d="M15 26a3.2 3.2 0 0 1 6.1-1.3A2.6 2.6 0 0 1 25 27.1a2.4 2.4 0 0 1-2.4 2.4h-6.2A2.6 2.6 0 0 1 15 26Z"
              fill="#FFFFFF"
              opacity="0.95"
            />
          </g>
        </svg>
      </span>
    );
  }

  if (period === "evening") {
    return (
      <span
        aria-hidden="true"
        className="relative inline-flex h-6.5 w-6.5 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-gradient-to-b from-indigo-600 via-rose-500 to-amber-400 shadow-[0_3px_12px_rgba(244,63,94,0.42)] ring-1 ring-orange-300/50 sm:h-9 sm:w-9 sm:rounded-xl"
      >
        <svg viewBox="0 0 36 36" className="h-full w-full">
          {/* Glowing sunset sun */}
          <g className="animate-provio-sunrise">
            <circle cx="18" cy="22" r="9.5" fill="#FDE047" opacity="0.32" />
            <circle cx="18" cy="22" r="6.5" fill="#FB923C" />
            <circle cx="18" cy="22" r="4.6" fill="#FEF08A" />
          </g>
          {/* Floating twilight cloud */}
          <g className="animate-provio-cloud">
            <path
              d="M6.5 13.5a2.8 2.8 0 0 1 5.3-1.2 2.2 2.2 0 0 1 3.2 2 2 2 0 0 1-2 2H8.2a2.2 2.2 0 0 1-1.7-2.8Z"
              fill="#FFE4E6"
              opacity="0.88"
            />
          </g>
          {/* Twilight sea / horizon shimmer */}
          <rect x="0" y="25" width="36" height="11" fill="#4C1D95" opacity="0.48" />
          <line x1="9" y1="28" x2="27" y2="28" stroke="#FDE68A" strokeWidth="1.3" strokeLinecap="round" opacity="0.8" />
          <line x1="13" y1="31" x2="23" y2="31" stroke="#FDBA74" strokeWidth="1.2" strokeLinecap="round" opacity="0.65" />
        </svg>
      </span>
    );
  }

  return (
    <span
      aria-hidden="true"
      className="relative inline-flex h-6.5 w-6.5 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-gradient-to-b from-slate-900 via-indigo-950 to-violet-950 shadow-[0_3px_12px_rgba(99,102,241,0.42)] ring-1 ring-indigo-400/40 sm:h-9 sm:w-9 sm:rounded-xl"
    >
      <svg viewBox="0 0 36 36" className="h-full w-full">
        {/* Twinkling stars */}
        <circle cx="9" cy="10" r="1.2" fill="#FEF08A" className="animate-provio-twinkle" />
        <circle
          cx="27.5"
          cy="9.5"
          r="1.4"
          fill="#E0E7FF"
          className="animate-provio-twinkle"
          style={{ animationDelay: "0.7s" }}
        />
        <circle
          cx="26"
          cy="24"
          r="1"
          fill="#FDE68A"
          className="animate-provio-twinkle"
          style={{ animationDelay: "1.3s" }}
        />
        {/* Gently rocking glowing crescent moon */}
        <g className="animate-provio-moon">
          <path
            d="M21.5 11.2a7.2 7.2 0 1 0 3.3 12.1 5.6 5.6 0 0 1-3.3-12.1Z"
            fill="#FDE68A"
          />
        </g>
      </svg>
    </span>
  );
}

function AnimatedMetricValue({
  value,
  scopeKey,
  formatter,
  deltaFormatter,
  loadingText = "Memuat…",
  className,
}: {
  value: number | undefined;
  scopeKey: string;
  formatter: (n: number) => string;
  deltaFormatter?: (n: number) => string;
  loadingText?: string;
  className?: string;
}) {
  const [display, setDisplay] = useState<number>(value ?? 0);
  const [change, setChange] = useState<{ dir: "up" | "down"; delta: number } | null>(null);
  const prevRef = useRef<{ scopeKey: string; value: number } | null>(null);
  const rafRef = useRef<number | null>(null);
  const timerRef = useRef<number | null>(null);

  useEffect(() => {
    if (value === undefined) return;
    const prev = prevRef.current;

    // First load or date/store filter switched: snap to new baseline without false up/down animation
    if (!prev || prev.scopeKey !== scopeKey) {
      if (rafRef.current) cancelAnimationFrame(rafRef.current);
      if (timerRef.current) window.clearTimeout(timerRef.current);
      prevRef.current = { scopeKey, value };
      setDisplay(value);
      setChange(null);
      return;
    }

    if (prev.value === value) return;

    const from = prev.value;
    const delta = value - from;
    const dir = delta > 0 ? "up" : "down";
    setChange({ dir, delta });
    if (timerRef.current) window.clearTimeout(timerRef.current);
    timerRef.current = window.setTimeout(() => setChange(null), 4500);

    const duration = 650;
    const start = performance.now();
    if (rafRef.current) cancelAnimationFrame(rafRef.current);

    const step = (now: number) => {
      const t = Math.min(1, (now - start) / duration);
      // ease-out cubic
      const eased = 1 - Math.pow(1 - t, 3);
      setDisplay(from + (value - from) * eased);
      if (t < 1) {
        rafRef.current = requestAnimationFrame(step);
      } else {
        setDisplay(value);
        prevRef.current = { scopeKey, value };
      }
    };

    rafRef.current = requestAnimationFrame(step);

    return () => {
      if (rafRef.current) cancelAnimationFrame(rafRef.current);
    };
  }, [value, scopeKey]);

  useEffect(() => {
    return () => {
      if (timerRef.current) window.clearTimeout(timerRef.current);
    };
  }, []);

  if (value === undefined) {
    return <span className={cn("animate-pulse opacity-75", className)}>{loadingText}</span>;
  }

  return (
    <span
      className={cn(
        "inline-flex max-w-full items-center gap-1.5 transition-colors duration-300",
        change?.dir === "up" && "text-emerald-600",
        change?.dir === "down" && "text-rose-600",
        className,
      )}
    >
      <span className="truncate">{formatter(Math.round(display))}</span>
      {change && (
        <span
          aria-live="polite"
          className={cn(
            "inline-flex shrink-0 items-center gap-0.5 rounded-full px-1.5 py-0.5 text-[10px] leading-none font-extrabold tabular-nums shadow-2xs ring-1 animate-bounce",
            change.dir === "up"
              ? "bg-emerald-100 text-emerald-700 ring-emerald-300/80"
              : "bg-rose-100 text-rose-700 ring-rose-300/80",
          )}
        >
          <span>{change.dir === "up" ? "▲" : "▼"}</span>
          {deltaFormatter && (
            <span>
              {change.dir === "up" ? "+" : "−"}
              {deltaFormatter(Math.abs(change.delta))}
            </span>
          )}
        </span>
      )}
    </span>
  );
}

function LightTrendPill({ m }: { m?: MetricWithTrend }) {
  if (!m) return null;
  const cls =
    m.trend === "FLAT"
      ? "bg-slate-100 text-slate-600"
      : m.positive
        ? "bg-emerald-50 text-emerald-700"
        : "bg-rose-50 text-rose-700";
  return (
    <span
      className={cn(
        "inline-flex shrink-0 items-center gap-0.5 rounded-full px-1.5 py-0.5 text-[10px] font-semibold sm:px-2 sm:text-[11px]",
        cls,
      )}
    >
      {m.trend === "UP" ? (
        <ArrowUpRight className="h-3 w-3" />
      ) : m.trend === "DOWN" ? (
        <ArrowDownRight className="h-3 w-3" />
      ) : null}
      {m.growth_pct > 0 ? "+" : ""}
      {m.growth_pct}%
    </span>
  );
}

export function DashboardView() {
  const me = useSession();
  const canFinance = useCanModule("FINANCE");
  const canCommerce = useCanModule("COMMERCE");
  const canSentrix = useCanModule("SENTRIX");
  const canProcure = useCanModule("PROCURE");
  const canInsight = useCanModule("INSIGHT");
  const canGrowth = useCanModule("GROWTH");

  const {
    selectedStoreScope,
    setSelectedStoreScope,
    activeStore,
    canViewAllStores,
    visibleStores,
  } = useSellerStores();
  const {
    dateRange,
    setDateRange,
    refreshTick,
    triggerRefresh,
    months,
    currentMonthValue,
    storeViewMode,
    setStoreViewMode,
  } = useDashboardDate();
  const isSplitStoreView = storeViewMode === "SPLIT_BY_STORE" && visibleStores.length > 1;

  const [soundOn, setSoundOn] = useState(true);
  const [kpiModal, setKpiModal] = useState<DashboardKpiModalKind>(null);
  const [profitNotice, setProfitNotice] = useState<{
    id: number;
    delta: number;
    profit: number;
    title: string;
    message: string;
  } | null>(null);
  const [txTabRequest, setTxTabRequest] = useState<{
    tab: "transactions" | "drops";
    seq: number;
  } | null>(null);
  const lastProfitRef = useRef<{ key: string; profit: number; snapshot: ProfitSnapshot } | null>(null);
  const consumedFinRefreshRef = useRef(refreshTick);
  const consumedTrendRefreshRef = useRef(refreshTick);

  useEffect(() => {
    setSoundOn(profitSoundEnabled());
    const unlock = () => unlockProfitSound();
    window.addEventListener("pointerdown", unlock, { once: true });
    window.addEventListener("keydown", unlock, { once: true });
    return () => {
      window.removeEventListener("pointerdown", unlock);
      window.removeEventListener("keydown", unlock);
    };
  }, []);

  const bounds = useMemo(() => dateRangeBounds(dateRange), [dateRange]);
  const isTodayView = dateRange === "TODAY";
  const last7Bounds = useMemo(() => dateRangeBounds("LAST_7_DAYS"), []);
  const yesterdayBounds = useMemo(() => dateRangeBounds("YESTERDAY"), []);
  const storeQueryParam =
    selectedStoreScope === "ALL"
      ? "ALL"
      : selectedStoreScope !== "NONE"
        ? activeStore?.id || selectedStoreScope
        : undefined;

  // 4-stage sequential top-to-bottom loading cascade:
  // Stage 1: Header + Top KPIs (or split-store cards)
  // Stage 2: Trend Chart & Yesterday comparison
  // Stage 3: Live Profit Transactions
  // Stage 4: Top Profit & Loss Products
  const loadScopeKey = `${selectedStoreScope}:${bounds.from}:${bounds.to}:${refreshTick}:${isSplitStoreView ? "SPLIT" : "SINGLE"}`;
  const [cascade, setCascade] = useState<{ key: string; stage: 1 | 2 | 3 | 4 }>({
    key: loadScopeKey,
    stage: 1,
  });
  const [splitDoneKey, setSplitDoneKey] = useState("");
  const [txDoneKey, setTxDoneKey] = useState("");
  const [rankDoneKey, setRankDoneKey] = useState("");
  const activeStage: 1 | 2 | 3 | 4 = cascade.key === loadScopeKey ? cascade.stage : 1;

  // Single ultra-fast Redis-SWR cached endpoint (<10ms) with 15s live real-time polling
  // On "Hari Ini", pass refresh=1 only on manual refresh or subsequent 15s live polls of the SAME store & period.
  const finQuery = useQuery({
    queryKey: ["exec-dash-finance", selectedStoreScope, bounds.from, bounds.to, refreshTick],
    queryFn: () => {
      const manualRefresh = refreshTick > consumedFinRefreshRef.current;
      consumedFinRefreshRef.current = refreshTick;
      const expectedScopeKey = `${me.user_id}:${selectedStoreScope}:${bounds.from}:${bounds.to}`;
      const isSameStoreLivePoll =
        isTodayView && lastProfitRef.current?.key === expectedScopeKey;
      return api<ExecFinanceOverview>("/finance/financial-overview", {
        query: {
          from: bounds.from,
          to: bounds.to,
          ...(storeQueryParam ? { store_id: storeQueryParam } : {}),
          ...(manualRefresh || isSameStoreLivePoll ? { refresh: "1" } : {}),
        },
      });
    },
    enabled: canFinance && selectedStoreScope !== "NONE" && (!isSplitStoreView || activeStage >= 2),
    staleTime: 10_000,
    refetchInterval: 15_000,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
    placeholderData: (prev, prevQuery) =>
      prevQuery?.queryKey?.[1] === selectedStoreScope &&
      prevQuery?.queryKey?.[2] === bounds.from &&
      prevQuery?.queryKey?.[3] === bounds.to &&
      prevQuery?.queryKey?.[4] === refreshTick
        ? prev
        : undefined,
  });

  // When viewing "Hari Ini", fetch 7-day trailing series for the Trend Chart (Stage 2)
  const trend7dQuery = useQuery({
    queryKey: ["exec-dash-finance-trend-7d", selectedStoreScope, last7Bounds.from, last7Bounds.to, refreshTick],
    queryFn: () => {
      const manualRefresh = refreshTick > consumedTrendRefreshRef.current;
      consumedTrendRefreshRef.current = refreshTick;
      const expectedScopeKey = `${me.user_id}:${selectedStoreScope}:${bounds.from}:${bounds.to}`;
      const isSameStoreLivePoll =
        isTodayView && lastProfitRef.current?.key === expectedScopeKey;
      return api<ExecFinanceOverview>("/finance/financial-overview", {
        query: {
          from: last7Bounds.from,
          to: last7Bounds.to,
          ...(storeQueryParam ? { store_id: storeQueryParam } : {}),
          ...(manualRefresh || isSameStoreLivePoll ? { refresh: "1" } : {}),
        },
      });
    },
    enabled: canFinance && isTodayView && selectedStoreScope !== "NONE" && activeStage >= 2,
    staleTime: 10_000,
    refetchInterval: 15_000,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
    placeholderData: (prev, prevQuery) =>
      prevQuery?.queryKey?.[1] === selectedStoreScope &&
      prevQuery?.queryKey?.[2] === last7Bounds.from &&
      prevQuery?.queryKey?.[3] === last7Bounds.to &&
      prevQuery?.queryKey?.[4] === refreshTick
        ? prev
        : undefined,
  });

  // When not on "Hari Ini" (where fin.net_profit.previous is already yesterday), fetch yesterday's net profit (Stage 2)
  const yesterdayQuery = useQuery({
    queryKey: ["exec-dash-finance-yesterday", selectedStoreScope, yesterdayBounds.from, refreshTick],
    queryFn: () =>
      api<ExecFinanceOverview>("/finance/financial-overview", {
        query: {
          from: yesterdayBounds.from,
          to: yesterdayBounds.to,
          ...(storeQueryParam ? { store_id: storeQueryParam } : {}),
        },
      }),
    enabled: canFinance && !isTodayView && selectedStoreScope !== "NONE" && activeStage >= 2,
    staleTime: 5 * 60_000,
    placeholderData: (prev, prevQuery) =>
      prevQuery?.queryKey?.[1] === selectedStoreScope &&
      prevQuery?.queryKey?.[2] === yesterdayBounds.from &&
      prevQuery?.queryKey?.[3] === refreshTick
        ? prev
        : undefined,
  });

  const stage1Ready = !canFinance || selectedStoreScope === "NONE"
    ? true
    : isSplitStoreView
      ? splitDoneKey === loadScopeKey
      : !finQuery.isPending;
  const stage2Ready =
    activeStage >= 2 &&
    (!isSplitStoreView || !finQuery.isPending) &&
    (!isTodayView || !trend7dQuery.isPending);
  const stage3Ready = activeStage >= 3 && txDoneKey === loadScopeKey;
  const allStagesLoaded =
    !canFinance ||
    selectedStoreScope === "NONE" ||
    (activeStage >= 4 && rankDoneKey === loadScopeKey);

  useEffect(() => {
    if (!canFinance || selectedStoreScope === "NONE") return;
    if (activeStage === 1 && stage1Ready) {
      const t = window.setTimeout(() => setCascade({ key: loadScopeKey, stage: 2 }), 120);
      return () => window.clearTimeout(t);
    }
    if (activeStage === 2 && stage2Ready) {
      const t = window.setTimeout(() => setCascade({ key: loadScopeKey, stage: 3 }), 120);
      return () => window.clearTimeout(t);
    }
    if (activeStage === 3 && stage3Ready) {
      const t = window.setTimeout(() => setCascade({ key: loadScopeKey, stage: 4 }), 120);
      return () => window.clearTimeout(t);
    }
  }, [canFinance, selectedStoreScope, activeStage, stage1Ready, stage2Ready, stage3Ready, loadScopeKey]);

  const fin = finQuery.data;
  const yesterdayNetProfit = isTodayView
    ? fin?.net_profit.previous
    : yesterdayQuery.data?.net_profit.current;
  const trendFin = isTodayView ? (trend7dQuery.data ?? fin) : fin;
  const sb = fin?.summary_breakdown;

  const storeScopeLabel = activeStore
    ? activeStore.storeName || activeStore.storeCode
    : canViewAllStores
      ? "Semua store"
      : `${visibleStores.length} store yang diizinkan`;

  // Real-time profit change notification (only for live updates on "Hari Ini", never on filter/placeholder switches)
  useEffect(() => {
    if (!fin || !isTodayView || finQuery.isPlaceholderData) return;
    if (fin.period_from !== bounds.from || fin.period_to !== bounds.to) return;

    const profit = Math.round(fin.net_profit.current ?? 0);
    const breakdown = fin.summary_breakdown;
    const snapshot: ProfitSnapshot = {
      net_sales: fin.revenue.current,
      refund_total: breakdown?.refund_and_return_total ?? 0,
      returning_total: 0,
      cogs: breakdown?.cogs ?? 0,
      total_marketplace_fees: breakdown?.marketplace_fees ?? 0,
      ad_spend: breakdown?.ad_spend ?? 0,
      configured_cost_rules_amt: breakdown?.cost_rules_amt ?? 0,
      posted_expenses_amt: breakdown?.posted_expenses_amt ?? 0,
      cancelled_orders: breakdown?.cancelled_orders ?? 0,
      total_orders: breakdown?.total_orders ?? 0,
    };

    const scopeKey = `${me.user_id}:${selectedStoreScope}:${fin.period_from}:${fin.period_to}`;
    const prev = lastProfitRef.current;
    lastProfitRef.current = { key: scopeKey, profit, snapshot };

    const announceKey = `${me.user_id}:${selectedStoreScope}:${fin.period_from}`;
    if (!prev || prev.key !== scopeKey || prev.profit === profit) {
      if (!prev || prev.key !== scopeKey) {
        claimProfitAnnouncement(announceKey, profit);
      }
      return;
    }

    let cancelled = false;
    const delta = profit - prev.profit;
    const run = async () => {
      if (!claimProfitAnnouncement(announceKey, profit)) {
        return;
      }

      let reason = "";
      if (delta < 0) {
        let topAdProductName = "";
        if ((snapshot.ad_spend ?? 0) > (prev.snapshot.ad_spend ?? 0)) {
          try {
            const pc = await api<{ items?: { product_name?: string; ads?: number }[] }>(
              "/finance/product-costs",
              {
                query: {
                  from: bounds.from,
                  to: bounds.to,
                  ...(storeQueryParam ? { store_id: storeQueryParam } : {}),
                },
              },
            );
            const top = [...(pc?.items ?? [])]
              .filter((x) => (x.ads ?? 0) > 0 && x.product_name)
              .sort((a, b) => (b.ads ?? 0) - (a.ads ?? 0))[0];
            if (top?.product_name) topAdProductName = top.product_name;
          } catch {
            /* optional enrichment */
          }
        }
        reason = profitDropReason(prev.snapshot, snapshot, topAdProductName);
        const drivers = profitDropBreakdown(prev.snapshot, snapshot, topAdProductName);
        recordProfitDropEvent({
          date: fin.period_from,
          storeScope: selectedStoreScope,
          storeLabel: storeScopeLabel,
          delta,
          profitBefore: prev.profit,
          profitAfter: profit,
          reason,
          drivers,
        });
      } else {
        try {
          const st = await api<{ items?: { product_names?: string[] }[] }>("/finance/settlements", {
            query: {
              from: bounds.from,
              to: bounds.to,
              limit: 3,
              ...(storeQueryParam ? { store_id: storeQueryParam } : {}),
            },
          });
          const latestProduct = (st?.items ?? []).find((x) => (x.product_names?.length ?? 0) > 0)?.product_names?.[0];
          if (latestProduct) reason = latestProduct;
        } catch {
          /* optional enrichment */
        }
      }

      if (cancelled) return;
      const msg = profitSoundEnabled()
        ? playProfitSound(delta > 0, delta, { reason: reason || undefined })
        : profitMessage(delta, undefined, reason || undefined);
      setProfitNotice({
        id: Date.now(),
        delta,
        profit,
        ...msg,
      });
    };

    void run();
    return () => {
      cancelled = true;
    };
  }, [fin, finQuery.isPlaceholderData, isTodayView, me.user_id, selectedStoreScope, storeQueryParam, storeScopeLabel, bounds.from, bounds.to]);

  useEffect(() => {
    if (!profitNotice) return;
    const t = window.setTimeout(() => setProfitNotice(null), 8_000);
    return () => window.clearTimeout(t);
  }, [profitNotice]);

  const lastUpdatedLabel = useMemo(() => {
    if (!finQuery.dataUpdatedAt) return "";
    return new Intl.DateTimeFormat("id-ID", {
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
    }).format(new Date(finQuery.dataUpdatedAt));
  }, [finQuery.dataUpdatedAt]);

  const dailyChart = useMemo<DailyTrendPoint[]>(() => {
    const dayFmt = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short" });
    const formatLabel = (dateStr: string) => {
      const [y, m, day] = dateStr.split("-").map(Number);
      return y && m && day ? dayFmt.format(new Date(y, m - 1, day)) : dateStr.slice(5);
    };

    const raw = trendFin?.daily_performance ?? [];
    if (!isTodayView) {
      return raw.map((d) => ({
        date: d.date,
        label: formatLabel(d.date),
        revenue: Math.round(d.net_sales),
        expenses: Math.round(d.cogs + d.marketplace_fees + d.ad_spend + d.operating_costs),
        profit: Math.round(d.net_profit),
      }));
    }

    // Center "Hari Ini" at index 3 of 7: [H-3, H-2, H-1, Hari Ini, H+1, H+2, H+3]
    const byDate = new Map(raw.map((d) => [d.date, d]));
    const todayDate = new Date();
    todayDate.setHours(0, 0, 0, 0);

    const points: DailyTrendPoint[] = [];
    for (let offset = -3; offset <= 3; offset++) {
      const d = new Date(todayDate);
      d.setDate(todayDate.getDate() + offset);
      const key = toLocalDateKey(d);
      const row = byDate.get(key);
      const isFuture = offset > 0;
      points.push({
        date: key,
        label: formatLabel(key),
        revenue: isFuture ? null : Math.round(row?.net_sales ?? 0),
        expenses: isFuture
          ? null
          : Math.round(
            (row?.cogs ?? 0) +
            (row?.marketplace_fees ?? 0) +
            (row?.ad_spend ?? 0) +
            (row?.operating_costs ?? 0),
          ),
        profit: isFuture ? null : Math.round(row?.net_profit ?? 0),
        isToday: offset === 0,
      });
    }
    return points;
  }, [trendFin, isTodayView]);

  const rawEmailFirst = me.email ? me.email.split("@")[0]?.split(".")[0] ?? "" : "";
  const emailFirstSegment = rawEmailFirst
    ? rawEmailFirst.charAt(0).toUpperCase() + rawEmailFirst.slice(1)
    : "";
  const sellerDisplayName =
    emailFirstSegment || me.username || me.seller_name || me.merchant_name || "PROViO Enterprise";
  const healthScore = fin?.health_score ?? 82;
  const adSpend = sb?.ad_spend ?? 0;
  const adTax = sb?.ad_tax ?? (adSpend > 0 ? Math.round(adSpend - adSpend / 1.11) : 0);
  const adSpendExclTax = Math.max(0, Math.round(adSpend - adTax));
  const metricScopeKey = `${selectedStoreScope}:${fin?.period_from ?? ""}:${fin?.period_to ?? ""}`;

  return (
    <div className="space-y-3.5 pb-4 sm:space-y-5">
      {/* =====================================================================
          1. EXECUTIVE GREETING, HEALTH SCORE GAUGE & DATE CONTROLS
      ===================================================================== */}
      <header className="relative rounded-2xl border border-[#E6ECF5] bg-white p-3.5 shadow-2xs sm:p-5">
        {!allStagesLoaded && (
          <div
            aria-hidden="true"
            className="pointer-events-none absolute top-0 right-0 left-0 h-1 overflow-hidden rounded-t-2xl bg-[#E6F2FF]"
          >
            <div
              className="h-full bg-gradient-to-r from-[#007AFF] via-[#2563EB] to-[#6D28D9] transition-all duration-300"
              style={{ width: `${activeStage === 1 ? 25 : activeStage === 2 ? 50 : activeStage === 3 ? 75 : 92}%` }}
            />
          </div>
        )}
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 rounded-2xl bg-[radial-gradient(ellipse_at_top_right,rgba(0,122,255,0.06),transparent_58%)]"
        />

          {/* Top Row: Date + Greeting on Left, Health Score + Laba Kemarin Aligned Flush on Right */}
          <div className="relative flex items-start justify-between gap-2 sm:gap-3">
            <div className="min-w-0 flex-1">
              <div className="flex flex-wrap items-center gap-1.5 text-[10.5px] font-medium text-[#64748B] sm:text-[12px]">
                <span className="truncate">{getFormattedTodayLabel()}</span>
                <span
                  title={lastUpdatedLabel ? `Real-time aktif · Diperbarui ${lastUpdatedLabel}` : "Real-time aktif"}
                  className="inline-flex items-center gap-1 rounded-full border border-emerald-200/80 bg-emerald-50/90 px-1.5 py-0.5 text-[9.5px] font-bold text-emerald-700 sm:px-2 sm:text-[10px]"
                >
                  <span className="relative flex h-1.5 w-1.5">
                    <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75" />
                    <span className="relative inline-flex h-1.5 w-1.5 rounded-full bg-emerald-500" />
                  </span>
                  <span>LIVE</span>
                  {lastUpdatedLabel && (
                    <span className="hidden font-medium text-emerald-600/90 tabular-nums sm:inline">
                      · {lastUpdatedLabel}
                    </span>
                  )}
                </span>
                {!allStagesLoaded && (
                  <span className="inline-flex items-center gap-1 rounded-full border border-[#DCE7F7] bg-[#F4F8FF] px-2 py-0.5 text-[9.5px] font-semibold text-[#007AFF] sm:text-[10px]">
                    <Loader2 className="h-2.5 w-2.5 animate-spin" />
                    <span>Memuat bagian {activeStage}/4…</span>
                  </span>
                )}
                <button
                  type="button"
                  onClick={() => {
                    const next = !soundOn;
                    setSoundOn(next);
                    setProfitSoundEnabled(next);
                    if (next) unlockProfitSound();
                  }}
                  title={soundOn ? "Suara notifikasi profit aktif (klik untuk matikan)" : "Suara notifikasi profit mati (klik untuk aktifkan)"}
                  aria-label={soundOn ? "Matikan suara notifikasi profit" : "Aktifkan suara notifikasi profit"}
                  className={cn(
                    "inline-flex h-5 w-5 items-center justify-center rounded-full border transition",
                    soundOn
                      ? "border-emerald-200 bg-emerald-50 text-emerald-700 hover:bg-emerald-100"
                      : "border-slate-200 bg-slate-50 text-slate-400 hover:text-slate-600",
                  )}
                >
                  {soundOn ? <Volume2 className="h-3 w-3" /> : <VolumeX className="h-3 w-3" />}
                </button>
                <span className="hidden items-center gap-1 rounded-full border border-[#DCE7F7] bg-[#F4F8FF] px-1.5 py-0.5 text-[9.5px] font-semibold text-[#007AFF] sm:inline-flex md:hidden">
                  {finQuery.isFetching && <RefreshCw className="h-2.5 w-2.5 animate-spin" />}
                  <span>{dateRangeLabel(dateRange)}</span>
                </span>
              </div>

              {/* Greeting directly beneath Date/LIVE (never pushed below right column!) */}
              <div className="mt-1.5 flex items-center gap-1.5 sm:mt-2 sm:gap-2.5">
                <TimeGreetingIcon period={getTimeGreetingMeta().period} />
                <h1 className="min-w-0 truncate text-[14.5px] leading-tight tracking-[-0.02em] whitespace-nowrap sm:text-[23px] lg:text-[24px]">
                  <span className="font-semibold text-[#475569]">{getTimeGreetingMeta().text}, </span>
                  <span className="font-extrabold text-[#0F172A]">{sellerDisplayName}</span>
                </h1>
              </div>

              {/* Compact active period pill right under greeting on phones */}
              <div className="mt-1.5 flex items-center sm:hidden">
                <span className="inline-flex items-center gap-1 rounded-full border border-[#DCE7F7] bg-[#F4F8FF] px-2 py-0.5 text-[9.5px] font-semibold text-[#007AFF]">
                  {finQuery.isFetching && <RefreshCw className="h-2.5 w-2.5 animate-spin" />}
                  <span>Periode: {dateRangeLabel(dateRange)}</span>
                </span>
              </div>

              <p className="mt-1 hidden max-w-2xl text-[12.5px] text-[#6E6E73] sm:block">
                Ringkasan eksekutif real-time omzet bersih, laba bersih, total pesanan, biaya iklan, dan tren harian.
              </p>
            </div>

            {canFinance && (
              <div className="flex shrink-0 flex-col items-stretch gap-1.5">
                <HealthScoreBadge score={healthScore} loading={finQuery.isPending} />
                <button
                  type="button"
                  onClick={() => setDateRange("YESTERDAY")}
                  title="Klik untuk menampilkan laporan Kemarin"
                  className="flex flex-col items-start justify-center rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] px-2.5 py-1 text-left shadow-2xs transition hover:border-blue-300 hover:bg-[#EBF4FF] sm:flex-row sm:items-center sm:justify-between sm:gap-1.5 sm:px-3 sm:py-1.5"
                >
                  <span className="text-[9.5px] leading-tight font-semibold text-[#64748B] whitespace-nowrap sm:text-[11px]">
                    Laba Kemarin
                  </span>
                  <span
                    className={cn(
                      "font-mono text-[10.5px] leading-tight font-bold tabular-nums sm:text-[11.5px]",
                      yesterdayNetProfit === undefined
                        ? "text-[#64748B]"
                        : yesterdayNetProfit >= 0
                          ? "text-emerald-700"
                          : "text-rose-700",
                    )}
                  >
                    {yesterdayNetProfit !== undefined ? (
                      formatIDR(yesterdayNetProfit)
                    ) : (
                      <span className="provio-skeleton inline-block h-3 w-16 rounded align-middle" />
                    )}
                  </span>
                </button>
              </div>
            )}
          </div>

          {/* Bottom Row (Desktop/Tablet >= md): Segmented Date Presets + Interactive Visual Calendar + Refresh
            On mobile (< md), date controls live in the fused MobileBottomDock around the PROViO emblem. */}
          <div className="relative mt-4 hidden items-center justify-between gap-3 border-t border-[#EEF2F7] pt-3.5 md:flex">
            {/* 1-Tap Segmented Quick Presets */}
            <div className="inline-flex h-9 items-center rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-0.5">
              {[
                { label: "Hari Ini", value: "TODAY" },
                { label: "7H", value: "LAST_7_DAYS" },
                { label: "30H", value: "LAST_30_DAYS" },
                { label: "Bulan Ini", value: currentMonthValue },
              ].map((p) => {
                const active = dateRange === p.value;
                return (
                  <button
                    key={p.label}
                    type="button"
                    onClick={() => setDateRange(p.value)}
                    className={cn(
                      "rounded-lg px-3 py-1 text-[11.5px] font-semibold whitespace-nowrap transition",
                      active
                        ? "bg-[#007AFF] text-white shadow-2xs"
                        : "text-[#64748B] hover:text-[#0F172A]",
                    )}
                  >
                    {p.label}
                  </button>
                );
              })}
            </div>

            <div className="flex items-center gap-2">
              <DateRangeSelect
                value={dateRange}
                onChange={setDateRange}
                months={months}
                className="min-w-0"
              />
              <button
                type="button"
                onClick={triggerRefresh}
                aria-label="Refresh data"
                className="inline-flex h-9 shrink-0 items-center justify-center gap-1.5 rounded-xl border border-[#E6ECF5] bg-white px-3 text-[12px] font-semibold text-[#334155] shadow-2xs transition hover:bg-[#F8FAFC] active:scale-98"
              >
                <RefreshCw className={cn("h-3.5 w-3.5", finQuery.isFetching && "animate-spin")} />
                <span>Refresh</span>
              </button>
            </div>
          </div>
        </header>

        {/* =====================================================================
          1B. PER-STORE SPLIT VIEW (ALL STORES IN ONE PAGE)
      ===================================================================== */}
        {canFinance && isSplitStoreView && (
          <MultiStoreDashboardGrid
            stores={visibleStores}
            from={bounds.from}
            to={bounds.to}
            refreshTick={refreshTick}
            scopeKey={loadScopeKey}
            onAllLoaded={setSplitDoneKey}
            onFocusStore={(code) => {
              setStoreViewMode("SINGLE");
              setSelectedStoreScope(code);
            }}
            onSwitchCombined={() => {
              setStoreViewMode("SINGLE");
              setSelectedStoreScope("ALL");
            }}
          />
        )}

        {/* =====================================================================
          2. TOP KPI CARDS (2-COL GRID): OMZET, LABA BERSIH, PESANAN, BIAYA IKLAN
      ===================================================================== */}
        {canFinance && !isSplitStoreView && (
          <section className="grid grid-cols-2 gap-2.5 sm:gap-3">
            <button
              type="button"
              onClick={() => setKpiModal("omzet")}
              className="group rounded-2xl border border-[#E6ECF5] bg-white p-3 text-left shadow-2xs transition hover:border-blue-300 hover:shadow-sm active:scale-[0.99] sm:p-4"
            >
              <div className="flex items-center justify-between gap-1.5">
                <span className="truncate text-[11px] font-medium text-[#64748B] group-hover:text-[#1D4ED8] sm:text-[11.5px]">
                  <span className="sm:hidden">Omzet Bersih</span>
                  <span className="hidden sm:inline">Omzet Bersih (Net Sales)</span>
                </span>
                {finQuery.isPending ? (
                  <span className="provio-skeleton h-4 w-10 rounded-full" />
                ) : (
                  <LightTrendPill m={fin?.revenue} />
                )}
              </div>
              <p className="mt-1.5 flex items-center text-[15.5px] font-bold text-[#0F172A] tabular-nums sm:text-[21px]">
                {finQuery.isPending ? (
                  <span className="provio-skeleton h-5.5 w-32 rounded-lg sm:h-7 sm:w-44" />
                ) : (
                  <AnimatedMetricValue
                    value={fin?.revenue.current}
                    scopeKey={metricScopeKey}
                    formatter={formatIDR}
                    deltaFormatter={formatIDRCompact}
                  />
                )}
              </p>
              <div className="mt-1 flex items-center justify-between gap-1 text-[10.5px] text-[#64748B] sm:text-[11px]">
                {finQuery.isPending ? (
                  <span className="provio-skeleton h-3 w-20 rounded" />
                ) : (
                  <span className="truncate">Prev: {formatIDRCompact(fin?.revenue.previous ?? 0)}</span>
                )}
                <ChevronRight className="h-3.5 w-3.5 shrink-0 text-[#94A3B8] transition group-hover:translate-x-0.5 group-hover:text-[#2563EB]" />
              </div>
            </button>

            <button
              type="button"
              onClick={() => {
                document
                  .getElementById("dashboard-profit-transactions")
                  ?.scrollIntoView({ behavior: "smooth", block: "start" });
              }}
              className="provio-profit-hero group relative isolate overflow-hidden rounded-2xl border border-indigo-400/30 bg-gradient-to-br from-[#0751C9] via-[#1743D0] to-[#8B35EC] p-3 text-left text-white shadow-md shadow-indigo-900/20 transition hover:brightness-105 hover:shadow-lg active:scale-[0.99] sm:p-4"
            >
              <div
                aria-hidden="true"
                className="pointer-events-none absolute -top-10 -right-8 -z-10 h-28 w-28 rounded-full bg-fuchsia-400/45 blur-2xl"
              />
              <div
                aria-hidden="true"
                className="pointer-events-none absolute -bottom-10 left-1/4 -z-10 h-24 w-24 rounded-full bg-cyan-300/25 blur-2xl"
              />
              <div className="flex items-center justify-between gap-1.5">
                <span className="truncate text-[11px] font-semibold text-white/90 sm:text-[11.5px]">
                  <span className="sm:hidden">Laba Bersih</span>
                  <span className="hidden sm:inline">Laba Bersih (Net Profit)</span>
                </span>
                {finQuery.isPending ? (
                  <span className="provio-skeleton-hero h-4 w-10 rounded-full" />
                ) : fin?.net_profit ? (
                  <span
                    className={cn(
                      "inline-flex shrink-0 items-center gap-0.5 rounded-full border px-1.5 py-0.5 text-[10px] font-bold sm:px-2 sm:text-[11px]",
                      fin.net_profit.trend === "FLAT"
                        ? "border-white/25 bg-white/15 text-white"
                        : fin.net_profit.positive
                          ? "border-emerald-300/40 bg-emerald-400/20 text-emerald-100"
                          : "border-rose-300/40 bg-rose-400/25 text-rose-100",
                    )}
                  >
                    {fin.net_profit.trend === "UP" ? (
                      <ArrowUpRight className="h-3 w-3" />
                    ) : fin.net_profit.trend === "DOWN" ? (
                      <ArrowDownRight className="h-3 w-3" />
                    ) : null}
                    {fin.net_profit.growth_pct > 0 ? "+" : ""}
                    {fin.net_profit.growth_pct}%
                  </span>
                ) : null}
              </div>
              <p className="mt-1.5 flex items-center text-[15.5px] font-extrabold text-white drop-shadow-xs tabular-nums sm:text-[21px]">
                {finQuery.isPending ? (
                  <span className="provio-skeleton-hero h-5.5 w-32 rounded-lg sm:h-7 sm:w-44" />
                ) : (
                  <AnimatedMetricValue
                    value={fin?.net_profit.current}
                    scopeKey={metricScopeKey}
                    formatter={formatIDR}
                    deltaFormatter={formatIDRCompact}
                    className="text-white"
                  />
                )}
              </p>
              <div className="mt-1 flex items-center justify-between gap-1 text-[10.5px] text-white/80 sm:text-[11px]">
                {finQuery.isPending ? (
                  <span className="provio-skeleton-hero h-3 w-24 rounded" />
                ) : (
                  <span className="truncate">
                    Margin <strong className="text-white">{fin?.net_margin_pct.current ?? 0}%</strong>
                    <span className="hidden sm:inline"> · Gross {formatIDRCompact(fin?.gross_profit.current ?? 0)}</span>
                  </span>
                )}
                <ChevronRight className="h-3.5 w-3.5 shrink-0 text-white/80 transition group-hover:translate-x-0.5 group-hover:text-white" />
              </div>
            </button>

            <button
              type="button"
              onClick={() => setKpiModal("orders")}
              className="group rounded-2xl border border-[#E6ECF5] bg-white p-3 text-left shadow-2xs transition hover:border-blue-300 hover:shadow-sm active:scale-[0.99] sm:p-4"
            >
              <div className="flex items-center justify-between gap-1.5">
                <span className="truncate text-[11px] font-medium text-[#64748B] group-hover:text-[#1D4ED8] sm:text-[11.5px]">
                  Pesanan
                </span>
                <ShoppingCart className="h-3.5 w-3.5 shrink-0 text-[#007AFF] sm:h-4 sm:w-4" />
              </div>
              <p className="mt-1.5 truncate text-[15.5px] font-bold text-[#0F172A] tabular-nums sm:text-[21px]">
                {finQuery.isPending ? (
                  <span className="provio-skeleton inline-block h-5.5 w-24 rounded-lg align-middle sm:h-7 sm:w-32" />
                ) : (
                  <AnimatedMetricValue
                    value={fin ? (sb?.total_orders ?? 0) : undefined}
                    scopeKey={metricScopeKey}
                    formatter={(n) => `${formatNumber(n)} pesanan`}
                  />
                )}
              </p>
              <div className="mt-1 flex items-center justify-between gap-1 text-[10.5px] text-[#64748B] sm:text-[11px]">
                {finQuery.isPending ? (
                  <span className="provio-skeleton h-3 w-20 rounded" />
                ) : (
                  <span className="truncate">{formatNumber(sb?.total_units ?? 0)} unit terjual</span>
                )}
                <ChevronRight className="h-3.5 w-3.5 shrink-0 text-[#94A3B8] transition group-hover:translate-x-0.5 group-hover:text-[#2563EB]" />
              </div>
              {!finQuery.isPending && (sb?.cancelled_orders ?? 0) > 0 && (
                <p className="mt-1 truncate text-[10px] font-medium text-rose-700">
                  Tidak termasuk {formatNumber(sb?.cancelled_orders ?? 0)} batal
                  {(sb?.cancelled_paid_orders ?? 0) > 0 && (
                    <span className="hidden sm:inline">
                      {" "}({formatNumber(sb?.cancelled_paid_orders ?? 0)} COD/bayar)
                    </span>
                  )}
                </p>
              )}
            </button>

            <button
              type="button"
              onClick={() => setKpiModal("ads")}
              className="group rounded-2xl border border-[#E6ECF5] bg-white p-3 text-left shadow-2xs transition hover:border-blue-300 hover:shadow-sm active:scale-[0.99] sm:p-4"
            >
              <div className="flex items-center justify-between gap-1.5">
                <span className="truncate text-[11px] font-medium text-[#64748B] group-hover:text-[#1D4ED8] sm:text-[11.5px]">
                  Biaya Iklan
                </span>
                <Megaphone className="h-3.5 w-3.5 shrink-0 text-fuchsia-600 sm:h-4 sm:w-4" />
              </div>
              <p className="mt-1.5 truncate text-[15.5px] font-bold text-[#0F172A] tabular-nums sm:text-[21px]">
                {finQuery.isPending ? (
                  <span className="provio-skeleton inline-block h-5.5 w-28 rounded-lg align-middle sm:h-7 sm:w-36" />
                ) : (
                  <AnimatedMetricValue
                    value={fin ? adSpend : undefined}
                    scopeKey={metricScopeKey}
                    formatter={formatIDR}
                  />
                )}
              </p>
              <div className="mt-1 flex items-center justify-between gap-1 text-[10.5px] text-[#64748B] sm:text-[11px]">
                {finQuery.isPending ? (
                  <span className="provio-skeleton h-3 w-20 rounded" />
                ) : (
                  <span className="truncate">
                    {fin && fin.revenue.current > 0
                      ? `${((adSpend / fin.revenue.current) * 100).toFixed(1)}% dari omzet`
                      : "Shopee Ads"}
                  </span>
                )}
                <ChevronRight className="h-3.5 w-3.5 shrink-0 text-[#94A3B8] transition group-hover:translate-x-0.5 group-hover:text-[#2563EB]" />
              </div>
              {!finQuery.isPending && adSpend > 0 && (
                <p
                  title={`Iklan Shopee ${formatIDR(adSpendExclTax)} + PPN 11% ${formatIDR(adTax)} = ${formatIDR(adSpend)}`}
                  className="mt-1 truncate text-[10px] font-medium text-fuchsia-700"
                >
                  Termasuk PPN 11% ({formatIDR(adTax)})
                </p>
              )}
            </button>
          </section>
        )}

        {/* =====================================================================
          3. PROVIO FINANCE · TREN OMZET, BIAYA & PROFIT (Full-Width Card)
      ===================================================================== */}
        {canFinance && (
          <section className="rounded-2xl border border-[#E6ECF5] bg-white p-3.5 shadow-2xs sm:p-5">
            <div className="flex items-start justify-between gap-2.5">
              <div className="flex min-w-0 items-center gap-2.5">
                <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-blue-50 text-[#2563EB] sm:h-9 sm:w-9">
                  <Wallet className="h-4 w-4 sm:h-4.5 sm:w-4.5" />
                </div>
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <h2 className="truncate text-[13.5px] font-bold text-[#0F172A] sm:text-[14.5px]">
                      <span className="sm:hidden">Tren Omzet, Biaya &amp; Profit</span>
                      <span className="hidden sm:inline">PROViO Finance · Tren Omzet, Biaya &amp; Profit</span>
                    </h2>
                    <LightTrendPill m={fin?.net_profit} />
                  </div>
                  <p className="truncate text-[11px] text-[#64748B] sm:text-[11.5px]">
                    {isTodayView
                      ? `7 hari terakhir (${trendFin?.period_from ?? last7Bounds.from} s/d ${trendFin?.period_to ?? last7Bounds.to})`
                      : `${fin?.period_from ?? bounds.from} s/d ${fin?.period_to ?? bounds.to}`}
                  </p>
                </div>
              </div>
              <Link
                href="/finance"
                className="inline-flex shrink-0 items-center gap-1 rounded-xl bg-blue-50 px-2.5 py-1.5 text-[11.5px] font-semibold text-[#2563EB] transition hover:bg-blue-100 sm:px-3 sm:text-[12px]"
              >
                <span>Finance</span>
                <ArrowRight className="h-3.5 w-3.5" />
              </Link>
            </div>

            <FinanceTrendApexChart
              data={stage2Ready ? dailyChart : []}
              isLoading={!stage2Ready}
              statusText={activeStage < 2 ? "Menunggu ringkasan KPI…" : "Memuat grafik tren keuangan…"}
            />

            <div className="mt-3 -mx-1 flex flex-nowrap gap-1.5 overflow-x-auto border-t border-[#EEF2F7] px-1 pt-2.5 text-[11px] [scrollbar-width:none] [&::-webkit-scrollbar]:hidden sm:mx-0 sm:flex-wrap sm:gap-2 sm:overflow-visible sm:px-0 sm:pt-3 sm:text-[11.5px]">
              <Link href="/finance/profit-loss" className="shrink-0 rounded-lg bg-[#F8FAFC] px-2.5 py-1 font-medium text-[#334155] hover:bg-slate-100">
                Profit &amp; Loss
              </Link>
              <Link href="/finance/cash-flow" className="shrink-0 rounded-lg bg-[#F8FAFC] px-2.5 py-1 font-medium text-[#334155] hover:bg-slate-100">
                Cash Flow
              </Link>
              <Link href="/finance/settlements" className="shrink-0 rounded-lg bg-[#F8FAFC] px-2.5 py-1 font-medium text-[#334155] hover:bg-slate-100">
                Escrow &amp; Settlements
              </Link>
              <Link href="/finance/liabilities" className="shrink-0 rounded-lg bg-[#F8FAFC] px-2.5 py-1 font-medium text-[#334155] hover:bg-slate-100">
                Liabilities ({formatIDRCompact(fin?.total_liabilities ?? 0)})
              </Link>
              <Link href="/finance/profit-management" className="shrink-0 rounded-lg bg-[#F8FAFC] px-2.5 py-1 font-medium text-[#334155] hover:bg-slate-100">
                Profit Management
              </Link>
            </div>
          </section>
        )}

        {/* =====================================================================
          3B. TRANSAKSI PENJUALAN YANG BERKONTRIBUSI (REAL-TIME) — STAGE 3
      ===================================================================== */}
        {canFinance && (
          <div id="dashboard-profit-transactions" className="scroll-mt-16">
            <LiveProfitTransactions
              from={bounds.from}
              to={bounds.to}
              refreshTick={refreshTick}
              enabled={canFinance && activeStage >= 3}
              isQueued={activeStage < 3}
              scopeKey={loadScopeKey}
              onStageLoaded={setTxDoneKey}
              summaryBreakdown={sb}
              netProfit={fin ? Math.round(fin.net_profit.current) : undefined}
              tabRequest={txTabRequest}
            />
          </div>
        )}

        {/* =====================================================================
          3C. TOP PRODUK BERDASARKAN PROFIT & TOP PRODUK MERUGI — STAGE 4
      ===================================================================== */}
        {canFinance && (
          <ProductProfitRanking
            from={bounds.from}
            to={bounds.to}
            refreshTick={refreshTick}
            enabled={canFinance && activeStage >= 4}
            isQueued={activeStage < 4}
            scopeKey={loadScopeKey}
            onStageLoaded={setRankDoneKey}
          />
        )}

        {/* =====================================================================
          4. QUICK-LAUNCH ACTION STRIP
      ===================================================================== */}
        <section className="rounded-2xl border border-[#E6ECF5] bg-white px-3.5 py-2.5 shadow-2xs sm:px-4 sm:py-3">
          <div className="-mx-1 flex items-center gap-1.5 overflow-x-auto px-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden sm:mx-0 sm:flex-wrap sm:gap-2 sm:overflow-visible sm:px-0">
            <span className="shrink-0 pr-0.5 text-[11px] font-semibold text-[#64748B]">Aksi Cepat:</span>
            {canFinance && (
              <Link
                href="/finance"
                className="inline-flex shrink-0 items-center gap-1.5 rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] px-2.5 py-1.5 text-[11.5px] font-semibold text-[#334155] transition hover:border-blue-300 hover:bg-[#E6F2FF]/60 hover:text-[#007AFF] sm:px-3"
              >
                <Wallet className="h-3.5 w-3.5 text-[#007AFF]" />
                Financial Overview
              </Link>
            )}
            {canProcure && (
              <Link
                href="/purchase/orders"
                className="inline-flex shrink-0 items-center gap-1.5 rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] px-2.5 py-1.5 text-[11.5px] font-semibold text-[#334155] transition hover:border-blue-300 hover:bg-[#E6F2FF]/60 hover:text-[#007AFF] sm:px-3"
              >
                <Plus className="h-3.5 w-3.5 text-[#007AFF]" />
                Purchase Orders
              </Link>
            )}
            {canCommerce && (
              <Link
                href="/commerce/pos"
                className="inline-flex shrink-0 items-center gap-1.5 rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] px-2.5 py-1.5 text-[11.5px] font-semibold text-[#334155] transition hover:border-blue-300 hover:bg-[#E6F2FF]/60 hover:text-[#007AFF] sm:px-3"
              >
                <Calculator className="h-3.5 w-3.5 text-[#007AFF]" />
                Kasir Mini POS
              </Link>
            )}
            {(canCommerce || canSentrix) && (
              <Link
                href="/orders"
                className="inline-flex shrink-0 items-center gap-1.5 rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] px-2.5 py-1.5 text-[11.5px] font-semibold text-[#334155] transition hover:border-blue-300 hover:bg-[#E6F2FF]/60 hover:text-[#007AFF] sm:px-3"
              >
                <ShoppingCart className="h-3.5 w-3.5 text-[#007AFF]" />
                Pesanan Omnichannel
              </Link>
            )}
            {canSentrix && (
              <Link
                href="/inventory"
                className="inline-flex shrink-0 items-center gap-1.5 rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] px-2.5 py-1.5 text-[11.5px] font-semibold text-[#334155] transition hover:border-blue-300 hover:bg-[#E6F2FF]/60 hover:text-[#007AFF] sm:px-3"
              >
                <Boxes className="h-3.5 w-3.5 text-[#007AFF]" />
                Stok &amp; Gudang
              </Link>
            )}
            {canGrowth && (
              <Link
                href="/growth/recommendations"
                className="inline-flex shrink-0 items-center gap-1.5 rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] px-2.5 py-1.5 text-[11.5px] font-semibold text-[#334155] transition hover:border-blue-300 hover:bg-[#E6F2FF]/60 hover:text-[#007AFF] sm:px-3"
              >
                <Rocket className="h-3.5 w-3.5 text-[#007AFF]" />
                AI Ads Optimizer
              </Link>
            )}
            {canInsight && (
              <Link
                href="/insight/profitos"
                className="inline-flex shrink-0 items-center gap-1.5 rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] px-2.5 py-1.5 text-[11.5px] font-semibold text-[#334155] transition hover:border-blue-300 hover:bg-[#E6F2FF]/60 hover:text-[#007AFF] sm:px-3"
              >
                <TrendingUp className="h-3.5 w-3.5 text-[#007AFF]" />
                ProfitOS
              </Link>
            )}
          </div>
        </section>

        {/* Interactive KPI Detail Popups (Omzet, Pesanan, Biaya Iklan) */}
        <DashboardKpiModal
          kind={kpiModal}
          onClose={() => setKpiModal(null)}
          dateRange={dateRange}
          from={bounds.from}
          to={bounds.to}
          adSpendSummary={adSpend > 0 ? { total: adSpend, tax: adTax, beforeTax: adSpendExclTax } : undefined}
        />

        {/* Real-Time Profit Change Toast Notification */}
        {profitNotice &&
          typeof document !== "undefined" &&
          createPortal(
            <div
              role="status"
              aria-live="polite"
              className="fixed right-4 bottom-[calc(5.25rem+env(safe-area-inset-bottom))] z-[145] w-[320px] max-w-[calc(100vw-2rem)] md:bottom-4"
            >
              <div
                className={cn(
                  "flex items-start gap-3 rounded-2xl border px-4 py-3 shadow-2xl",
                  profitNotice.delta > 0
                    ? "provio-profit-toast-up border-emerald-200 bg-gradient-to-r from-emerald-50 to-teal-50"
                    : "provio-profit-toast-down border-rose-200 bg-gradient-to-r from-rose-50 to-orange-50",
                )}
              >
                <span
                  className={cn(
                    "flex h-9 w-9 shrink-0 items-center justify-center rounded-xl text-white",
                    profitNotice.delta > 0 ? "bg-emerald-500" : "bg-rose-500",
                  )}
                >
                  {profitNotice.delta > 0 ? (
                    <TrendingUp className="h-5 w-5" />
                  ) : (
                    <TrendingDown className="h-5 w-5" />
                  )}
                </span>
                {profitNotice.delta < 0 ? (
                  <button
                    type="button"
                    onClick={() => {
                      setProfitNotice(null);
                      setTxTabRequest({ tab: "drops", seq: Date.now() });
                      document
                        .getElementById("dashboard-profit-transactions")
                        ?.scrollIntoView({ behavior: "smooth", block: "start" });
                    }}
                    className="min-w-0 flex-1 text-left"
                  >
                    <p className="text-[13.5px] font-extrabold text-rose-700">
                      {profitNotice.title}
                    </p>
                    <p className="mt-0.5 text-[12px] text-slate-700">{profitNotice.message}</p>
                    <p className="mt-1 text-[11px] font-semibold text-slate-600">🏪 {storeScopeLabel}</p>
                    <p className="mt-0.5 text-[11px] text-slate-500 tabular-nums">
                      −{formatIDR(Math.abs(profitNotice.delta))} · laba bersih {formatIDR(profitNotice.profit)} · lihat rincian
                    </p>
                  </button>
                ) : (
                  <Link
                    href="/finance/profit-loss"
                    onClick={() => setProfitNotice(null)}
                    className="min-w-0 flex-1"
                  >
                    <p className="text-[13.5px] font-extrabold text-emerald-800">
                      {profitNotice.title}
                    </p>
                    <p className="mt-0.5 text-[12px] text-slate-700">{profitNotice.message}</p>
                    <p className="mt-1 text-[11px] font-semibold text-slate-600">🏪 {storeScopeLabel}</p>
                    <p className="mt-0.5 text-[11px] text-slate-500 tabular-nums">
                      +{formatIDR(Math.abs(profitNotice.delta))} · laba bersih {formatIDR(profitNotice.profit)}
                    </p>
                  </Link>
                )}
                <button
                  type="button"
                  onClick={() => setProfitNotice(null)}
                  aria-label="Tutup notifikasi"
                  className="rounded-lg p-0.5 text-slate-400 hover:bg-white/70 hover:text-slate-600"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>
            </div>,
            document.body,
          )}
    </div>
  );
}
