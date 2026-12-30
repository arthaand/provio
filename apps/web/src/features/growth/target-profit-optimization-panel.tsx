"use client";

import { useMutation } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowUpRight,
  BarChart3,
  CheckCircle2,
  Flame,
  Info,
  Package,
  ShieldCheck,
  Sparkles,
  Target,
  TrendingUp,
  Wallet,
} from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import {
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { api, errorMessage } from "@/lib/api/client";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { cn, formatNumber } from "@/lib/utils/format";

type RecommendedSKUPlan = {
  variant_id: string;
  product_name: string;
  variant_name: string;
  sku: string;
  parent_sku: string;
  image_url: string;
  channel: string;
  target_units: number;
  selling_price: number;
  unit_hpp: number;
  unit_profit: number;
  estimated_profit: number;
  estimated_revenue: number;
  estimated_capital: number;
  estimated_ad_cost: number;
  profit_margin_pct: number;
  roi_capital_pct: number;
  roas: number;
  return_rate_pct: number;
  trend_pct: number;
  available_stock: number;
  daily_velocity: number;
  stock_days: number;
  score: number;
  is_top_pick: boolean;
  reason: string;
};

type ScenarioSummary = {
  key: "conservative" | "balanced" | "aggressive";
  label: string;
  description: string;
  multiplier: number;
  estimated_profit: number;
  gap_to_target: number;
  achievement_pct: number;
  estimated_units: number;
  total_capital: number;
  estimated_ad_spend: number;
  estimated_revenue: number;
  target_achievable: boolean;
  recommendations: RecommendedSKUPlan[];
};

type ProfitInsightItem = {
  category: string;
  title: string;
  detail: string;
  tone: "positive" | "warning" | "info" | "danger";
};

type TargetPeriod = "daily" | "weekly" | "monthly";

type TargetProfitPlanResponse = {
  generated_at: string;
  target_daily_profit: number;
  target_period?: TargetPeriod;
  target_period_days?: number;
  period_days: number;
  channel: string;
  mode: "target_profit" | "max_profit";
  analyzed_sku_count: number;
  eligible_sku_count: number;
  confidence_level: "HIGH" | "MEDIUM" | "LOW";
  confidence_pct: number;
  assumptions: string[];
  scenarios: ScenarioSummary[];
  insights: ProfitInsightItem[];
};

const TARGET_PRESETS_BY_PERIOD: Record<TargetPeriod, number[]> = {
  daily: [250_000, 500_000, 1_000_000, 2_000_000],
  weekly: [1_500_000, 3_500_000, 7_000_000, 15_000_000],
  monthly: [5_000_000, 15_000_000, 30_000_000, 50_000_000],
};
const TARGET_PERIOD_META: Record<TargetPeriod, { label: string; unitLabel: string; defaultTarget: string }> = {
  daily: { label: "Harian", unitLabel: "Hari", defaultTarget: "500000" },
  weekly: { label: "Mingguan", unitLabel: "Minggu", defaultTarget: "3500000" },
  monthly: { label: "Bulanan", unitLabel: "Bulan", defaultTarget: "15000000" },
};
const PERIOD_OPTIONS = [7, 14, 30, 60, 90];
const CHANNEL_OPTIONS = [
  { value: "ALL", label: "All Channels" },
  { value: "SHOPEE", label: "Shopee" },
  { value: "TIKTOK_SHOP", label: "TikTok Shop" },
  { value: "TOKOPEDIA", label: "Tokopedia" },
  { value: "LAZADA", label: "Lazada" },
];

export function TargetProfitOptimizationPanel({
  isDark,
  storeId,
}: {
  isDark: boolean;
  storeId?: string;
}) {
  const [targetPeriod, setTargetPeriod] = useState<TargetPeriod>("daily");
  const [targetProfit, setTargetProfit] = useState("500000");
  const [periodDays, setPeriodDays] = useState(30);
  const [channel, setChannel] = useState("ALL");
  const [mode, setMode] = useState<"target_profit" | "max_profit">("target_profit");
  const [maxCapital, setMaxCapital] = useState("");
  const [maxAdBudget, setMaxAdBudget] = useState("");
  const [activeScenarioKey, setActiveScenarioKey] = useState<"conservative" | "balanced" | "aggressive">("balanced");
  const [page, setPage] = useState(1);
  const pageSize = 10;
  const [plan, setPlan] = useState<TargetProfitPlanResponse | null>(null);
  const [applySuccess, setApplySuccess] = useState<string | null>(null);

  const generateMut = useMutation({
    mutationFn: () =>
      api<TargetProfitPlanResponse>("/growth/profit-optimization/target-plan", {
        method: "POST",
        body: {
          target_daily_profit: Number(targetProfit.replace(/[^\d]/g, "")) || 500_000,
          target_period: targetPeriod,
          period_days: periodDays,
          channel,
          mode,
          max_daily_capital: Number(maxCapital.replace(/[^\d]/g, "")) || 0,
          max_daily_ad_budget: Number(maxAdBudget.replace(/[^\d]/g, "")) || 0,
          store_id: storeId || "",
        },
      }),
    onSuccess: (data) => {
      setPlan(data);
      setPage(1);
      setApplySuccess(null);
    },
  });

  const applyMut = useMutation({
    mutationFn: (sc: ScenarioSummary) =>
      api<{ plan_id: string }>("/growth/profit-optimization/target-plan/apply", {
        method: "POST",
        body: {
          scenario_key: sc.key,
          target_daily_profit: plan?.target_daily_profit ?? 0,
          estimated_profit: sc.estimated_profit,
          estimated_units: sc.estimated_units,
          total_capital: sc.total_capital,
          recommendations: sc.recommendations,
        },
      }),
    onSuccess: (res, sc) => {
      setApplySuccess(
        `Rencana operasional skenario ${sc.label} (${sc.recommendations.length} SKU · ${formatNumber(sc.estimated_units)} unit) berhasil disimpan (${res.plan_id}).`,
      );
    },
  });

  // Reset hasil saat store berubah agar user klik Generate Optimization secara eksplisit.
  useEffect(() => {
    setPlan(null);
    setApplySuccess(null);
  }, [storeId]);

  const activeScenario = useMemo(() => {
    if (!plan?.scenarios?.length) return null;
    return plan.scenarios.find((s) => s.key === activeScenarioKey) ?? plan.scenarios[1] ?? plan.scenarios[0];
  }, [plan, activeScenarioKey]);

  const totalRecs = activeScenario?.recommendations.length ?? 0;
  const totalPages = Math.max(1, Math.ceil(totalRecs / pageSize));
  const safePage = Math.min(page, totalPages);
  const pagedRecommendations = useMemo(() => {
    if (!activeScenario) return [];
    const start = (safePage - 1) * pageSize;
    return activeScenario.recommendations.slice(start, start + pageSize);
  }, [activeScenario, safePage, pageSize]);

  const chartData = useMemo(() => {
    if (!plan?.scenarios) return [];
    return plan.scenarios.map((s) => ({
      name: s.label,
      Profit: Math.round(s.estimated_profit),
      Modal: Math.round(s.total_capital),
      Iklan: Math.round(s.estimated_ad_spend),
    }));
  }, [plan]);

  const cardClass = cn(
    "rounded-2xl border p-5 transition",
    isDark ? "border-slate-800 bg-slate-900" : "border-slate-200 bg-white shadow-2xs",
  );

  const inputClass = cn(
    "h-9 w-full rounded-xl border px-3 text-[12.5px] outline-none transition",
    isDark
      ? "border-slate-700 bg-slate-950 text-slate-100 placeholder:text-slate-500 focus:border-[#007AFF]"
      : "border-slate-200 bg-slate-50 text-slate-900 placeholder:text-slate-400 focus:border-[#007AFF] focus:bg-white",
  );

  const headingText = isDark ? "text-slate-100" : "text-slate-900";
  const mutedText = isDark ? "text-slate-400" : "text-slate-500";
  const labelText = isDark ? "text-slate-300" : "text-slate-700";

  return (
    <div className="space-y-5">
      {/* 1. Input Target Profit Panel */}
      <section className={cardClass}>
        <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
          <div>
            <div className={cn("inline-flex items-center gap-1.5 text-[14.5px] font-bold", headingText)}>
              <Sparkles className="h-4 w-4 text-[#007AFF]" />
              <span>AI Profit Optimization Engine</span>
            </div>
            <p className={cn("mt-0.5 text-[12px]", mutedText)}>
              Masukkan target laba bersih operasional harian lalu klik <strong>Generate Optimization</strong> untuk mendapatkan rekomendasi kombinasi SKU, target unit, modal HPP, dan strategi iklan terbaik berbasis data historis.
            </p>
          </div>
          {plan && (
            <span
              className={cn(
                "inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-[11.5px] font-bold",
                plan.confidence_level === "HIGH"
                  ? "border-[#A7F3D0] bg-[#ECFDF5] text-[#065F46]"
                  : plan.confidence_level === "MEDIUM"
                    ? "border-[#FDE68A] bg-[#FFFBEB] text-[#B45309]"
                    : "border-[#FECACA] bg-[#FEF2F2] text-[#B91C1C]",
              )}
            >
              <ShieldCheck className="h-3.5 w-3.5" />
              Confidence {plan.confidence_level} ({plan.confidence_pct}%)
            </span>
          )}
        </div>

        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-3">
          <div>
            <div className="mb-1 flex items-center justify-between gap-2">
              <label className={cn("block text-[11.5px] font-semibold", labelText)}>
                Target Profit {TARGET_PERIOD_META[targetPeriod].label} (Rp)
              </label>
              <div className={cn("inline-flex rounded-lg p-0.5 text-[10.5px] font-semibold", isDark ? "bg-slate-800" : "bg-slate-100")}>
                {(["daily", "weekly", "monthly"] as TargetPeriod[]).map((tp) => (
                  <button
                    key={tp}
                    type="button"
                    onClick={() => {
                      setTargetPeriod(tp);
                      setTargetProfit(TARGET_PERIOD_META[tp].defaultTarget);
                    }}
                    className={cn(
                      "rounded-md px-2 py-0.5 transition",
                      targetPeriod === tp
                        ? isDark
                          ? "bg-slate-900 text-[#38BDF8] shadow-xs"
                          : "bg-white text-[#007AFF] shadow-xs"
                        : isDark
                          ? "text-slate-400 hover:text-slate-200"
                          : "text-slate-500 hover:text-slate-900",
                    )}
                  >
                    {TARGET_PERIOD_META[tp].label}
                  </button>
                ))}
              </div>
            </div>
            <input
              type="text"
              inputMode="numeric"
              value={targetProfit ? Number(targetProfit.replace(/[^\d]/g, "")).toLocaleString("id-ID") : ""}
              onChange={(e) => setTargetProfit(e.target.value.replace(/[^\d]/g, ""))}
              placeholder="500.000"
              className={cn(inputClass, "font-mono font-bold")}
            />
            <div className="mt-1.5 flex flex-wrap gap-1">
              {TARGET_PRESETS_BY_PERIOD[targetPeriod].map((preset) => (
                <button
                  key={preset}
                  type="button"
                  onClick={() => setTargetProfit(String(preset))}
                  className={cn(
                    "rounded-md border px-2 py-0.5 text-[10.5px] font-semibold transition",
                    Number(targetProfit) === preset
                      ? "border-[#007AFF] bg-[#EFF6FF] text-[#007AFF]"
                      : isDark
                        ? "border-slate-700 text-slate-400 hover:bg-slate-800"
                        : "border-[#E2E8F0] text-[#64748B] hover:bg-[#F8FAFC]",
                  )}
                >
                  {formatIDRCompact(preset)}
                </button>
              ))}
            </div>
          </div>

          <div>
            <label className={cn("mb-1 block text-[11.5px] font-semibold", labelText)}>
              Periode Analisis
            </label>
            <select
              value={periodDays}
              onChange={(e) => setPeriodDays(Number(e.target.value))}
              className={inputClass}
            >
              {PERIOD_OPTIONS.map((d) => (
                <option key={d} value={d}>
                  {d} Hari Terakhir
                </option>
              ))}
            </select>
          </div>

          <div>
            <label className={cn("mb-1 block text-[11.5px] font-semibold", labelText)}>
              Channel Penjualan
            </label>
            <select
              value={channel}
              onChange={(e) => setChannel(e.target.value)}
              className={inputClass}
            >
              {CHANNEL_OPTIONS.map((ch) => (
                <option key={ch.value} value={ch.value}>
                  {ch.label}
                </option>
              ))}
            </select>
          </div>

          <div>
            <label className={cn("mb-1 block text-[11.5px] font-semibold", labelText)}>
              Mode Optimasi
            </label>
            <div className={cn("grid h-9 grid-cols-2 gap-1 rounded-xl p-1", isDark ? "bg-slate-800" : "bg-slate-100")}>
              <button
                type="button"
                onClick={() => setMode("target_profit")}
                className={cn(
                  "rounded-lg text-[12px] font-semibold transition",
                  mode === "target_profit"
                    ? isDark ? "bg-slate-900 text-[#38BDF8] shadow-xs" : "bg-white text-[#007AFF] shadow-xs"
                    : isDark ? "text-slate-400 hover:text-slate-200" : "text-slate-500 hover:text-slate-900",
                )}
              >
                Target Profit
              </button>
              <button
                type="button"
                onClick={() => setMode("max_profit")}
                className={cn(
                  "rounded-lg text-[12px] font-semibold transition",
                  mode === "max_profit"
                    ? isDark ? "bg-slate-900 text-[#38BDF8] shadow-xs" : "bg-white text-[#007AFF] shadow-xs"
                    : isDark ? "text-slate-400 hover:text-slate-200" : "text-slate-500 hover:text-slate-900",
                )}
              >
                Profit Maksimal
              </button>
            </div>
          </div>

          <div>
            <label className={cn("mb-1 block text-[11.5px] font-semibold", labelText)}>
              Batas Modal Harian (Opsional)
            </label>
            <input
              type="text"
              inputMode="numeric"
              value={maxCapital ? Number(maxCapital.replace(/[^\d]/g, "")).toLocaleString("id-ID") : ""}
              onChange={(e) => setMaxCapital(e.target.value.replace(/[^\d]/g, ""))}
              placeholder="Tanpa batas modal"
              className={cn(inputClass, "font-mono")}
            />
          </div>

          <div>
            <label className={cn("mb-1 block text-[11.5px] font-semibold", labelText)}>
              Budget Iklan Harian (Opsional)
            </label>
            <input
              type="text"
              inputMode="numeric"
              value={maxAdBudget ? Number(maxAdBudget.replace(/[^\d]/g, "")).toLocaleString("id-ID") : ""}
              onChange={(e) => setMaxAdBudget(e.target.value.replace(/[^\d]/g, ""))}
              placeholder="Otomatis dari rasio historis"
              className={cn(inputClass, "font-mono")}
            />
          </div>
        </div>

        <div className={cn("mt-4 flex flex-wrap items-center justify-between gap-3 border-t pt-4", isDark ? "border-slate-800" : "border-slate-100")}>
          <p className={cn("text-[11.5px]", mutedText)}>
            {plan
              ? `Menganalisis ${formatNumber(plan.analyzed_sku_count)} SKU aktif (${formatNumber(plan.eligible_sku_count)} SKU profitable & berstok tersedia).`
              : "Atur target profit harian di atas lalu klik Generate Optimization untuk mulai menganalisis."}
          </p>
          <button
            type="button"
            disabled={generateMut.isPending}
            onClick={() => generateMut.mutate()}
            className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white shadow-2xs transition hover:bg-[#0062CC] disabled:opacity-50"
          >
            <Sparkles className="h-3.5 w-3.5" />
            <span>{generateMut.isPending ? "Menganalisis…" : "Generate Optimization"}</span>
          </button>
        </div>

        {generateMut.isError && (
          <p className="mt-3 rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-3.5 py-2.5 text-[12.5px] font-semibold text-[#B91C1C]">
            {errorMessage(generateMut.error)}
          </p>
        )}
      </section>

      {applySuccess && (
        <div className="flex items-center justify-between rounded-2xl border border-[#A7F3D0] bg-[#ECFDF5] px-4 py-3 text-[12.5px] font-semibold text-[#065F46]">
          <span className="inline-flex items-center gap-2">
            <CheckCircle2 className="h-4 w-4 shrink-0" />
            <span>{applySuccess}</span>
          </span>
          <button type="button" onClick={() => setApplySuccess(null)} className="text-[11.5px] underline">
            Tutup
          </button>
        </div>
      )}

      {plan && activeScenario && (
        <>
          {/* 2. Dashboard Optimization KPIs + Progress Bar */}
          <section className={cardClass}>
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Target className="h-4 w-4 text-[#007AFF]" />
                <h3 className={cn("text-[14px] font-bold", headingText)}>
                  Pencapaian Target Profit — Skenario {activeScenario.label}
                </h3>
              </div>
              <span
                className={cn(
                  "rounded-full px-2.5 py-0.5 text-[11.5px] font-bold tabular-nums",
                  activeScenario.achievement_pct >= 100
                    ? "bg-[#ECFDF5] text-[#059669]"
                    : activeScenario.achievement_pct >= 75
                      ? "bg-[#FFFBEB] text-[#B45309]"
                      : "bg-[#FEF2F2] text-[#DC2626]",
                )}
              >
                {activeScenario.achievement_pct.toFixed(1)}% dari target
              </span>
            </div>

            <div className={cn("h-2.5 w-full overflow-hidden rounded-full", isDark ? "bg-slate-800" : "bg-[#E2E8F0]")}>
              <div
                className={cn(
                  "h-full rounded-full transition-all duration-500",
                  activeScenario.achievement_pct >= 100
                    ? "bg-[#059669]"
                    : activeScenario.achievement_pct >= 75
                      ? "bg-[#F59E0B]"
                      : "bg-[#007AFF]",
                )}
                style={{ width: `${Math.min(100, Math.max(2, activeScenario.achievement_pct))}%` }}
              />
            </div>

            <div className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-3">
              <KpiMini
                label={`Target Profit / ${TARGET_PERIOD_META[plan.target_period ?? targetPeriod].unitLabel}`}
                value={formatIDR(plan.target_daily_profit)}
                large
                isDark={isDark}
              />
              <KpiMini
                label="Estimasi Profit"
                value={formatIDR(activeScenario.estimated_profit)}
                tone="emerald"
                large
                isDark={isDark}
              />
              <KpiMini
                label="Gap vs Target"
                value={`${activeScenario.gap_to_target >= 0 ? "+" : ""}${formatIDR(activeScenario.gap_to_target)}`}
                tone={activeScenario.gap_to_target >= 0 ? "emerald" : "rose"}
                large
                isDark={isDark}
              />
            </div>
            <div className="mt-3 grid grid-cols-2 gap-3 lg:grid-cols-4">
              <KpiMini
                label="Est. Unit Terjual"
                value={`${formatNumber(activeScenario.estimated_units)} unit`}
                isDark={isDark}
              />
              <KpiMini label="Total Modal HPP" value={formatIDR(activeScenario.total_capital)} isDark={isDark} />
              <KpiMini
                label="Est. Budget Iklan"
                value={formatIDR(activeScenario.estimated_ad_spend)}
                isDark={isDark}
              />
              <KpiMini
                label="Estimasi Revenue"
                value={formatIDR(activeScenario.estimated_revenue)}
                tone="blue"
                isDark={isDark}
              />
            </div>
          </section>

          {/* 3. Simulasi 3 Skenario + Grafik Proyeksi */}
          <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
            <section className={cn(cardClass, "lg:col-span-7")}>
              <div className="mb-3 flex items-center justify-between">
                <h3 className={cn("text-[14px] font-bold", headingText)}>
                  Simulasi Skenario (Klik untuk Beralih)
                </h3>
                <span className={cn("text-[11px]", mutedText)}>Conservative · Balanced · Aggressive</span>
              </div>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                {plan.scenarios.map((sc) => {
                  const active = sc.key === activeScenario.key;
                  return (
                    <button
                      key={sc.key}
                      type="button"
                      onClick={() => {
                        setActiveScenarioKey(sc.key);
                        setPage(1);
                      }}
                      className={cn(
                        "flex flex-col justify-between rounded-xl border p-3.5 text-left transition",
                        active
                          ? isDark
                            ? "border-[#007AFF] bg-blue-950/40 ring-1 ring-[#007AFF]"
                            : "border-[#007AFF] bg-[#EFF6FF]/70 ring-1 ring-[#007AFF]"
                          : isDark
                            ? "border-slate-800 bg-slate-950/60 hover:border-slate-700"
                            : "border-[#E2E8F0] bg-[#FAFBFD] hover:border-[#CBD5E1]",
                      )}
                    >
                      <div>
                        <div className="flex items-center justify-between gap-1">
                          <span className={cn("text-[13px] font-bold", headingText)}>{sc.label}</span>
                          <span className={cn("rounded-md px-1.5 py-0.5 font-mono text-[10.5px] font-bold shadow-2xs", isDark ? "bg-slate-800 text-[#38BDF8]" : "bg-white text-[#007AFF]")}>
                            {sc.achievement_pct.toFixed(0)}%
                          </span>
                        </div>
                        <p className={cn("mt-1 text-[11px] leading-snug", mutedText)}>
                          {sc.description}
                        </p>
                      </div>
                      <dl className={cn("mt-3 space-y-1 border-t pt-2.5 text-[11.5px]", isDark ? "border-slate-800" : "border-[#E2E8F0]/70")}>
                        <div className="flex justify-between">
                          <dt className={mutedText}>Profit</dt>
                          <dd className="font-mono font-bold text-[#10B981]">{formatIDRCompact(sc.estimated_profit)}</dd>
                        </div>
                        <div className="flex justify-between">
                          <dt className={mutedText}>Modal</dt>
                          <dd className={cn("font-mono font-semibold", isDark ? "text-slate-200" : "text-[#0F172A]")}>
                            {formatIDRCompact(sc.total_capital)}
                          </dd>
                        </div>
                        <div className="flex justify-between">
                          <dt className={mutedText}>Unit</dt>
                          <dd className={cn("font-mono font-semibold", isDark ? "text-slate-200" : "text-[#0F172A]")}>
                            {formatNumber(sc.estimated_units)} unit
                          </dd>
                        </div>
                        <div className="flex justify-between">
                          <dt className={mutedText}>Iklan</dt>
                          <dd className={cn("font-mono font-semibold", labelText)}>
                            {formatIDRCompact(sc.estimated_ad_spend)}
                          </dd>
                        </div>
                      </dl>
                    </button>
                  );
                })}
              </div>
            </section>

            <section className={cn(cardClass, "lg:col-span-5")}>
              <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-1.5">
                  <BarChart3 className="h-4 w-4 text-[#007AFF]" />
                  <h3 className={cn("text-[14px] font-bold", headingText)}>
                    Proyeksi Profit vs Modal &amp; Iklan
                  </h3>
                </div>
                <div className={cn("flex items-center gap-2.5 text-[10.5px] font-semibold", mutedText)}>
                  <span className="inline-flex items-center gap-1">
                    <span className="h-2 w-2 rounded-full bg-[#059669]" /> Profit
                  </span>
                  <span className="inline-flex items-center gap-1">
                    <span className="h-2 w-2 rounded-full bg-[#007AFF]" /> Modal
                  </span>
                  <span className="inline-flex items-center gap-1">
                    <span className="h-2 w-2 rounded-full bg-[#F59E0B]" /> Iklan
                  </span>
                </div>
              </div>
              <div className="h-56 w-full">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={chartData} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
                    <CartesianGrid strokeDasharray="3 3" stroke={isDark ? "#1E293B" : "#E2E8F0"} />
                    <XAxis dataKey="name" tick={{ fontSize: 11, fill: isDark ? "#94A3B8" : "#64748B" }} />
                    <YAxis
                      tick={{ fontSize: 10.5, fill: isDark ? "#94A3B8" : "#64748B" }}
                      tickFormatter={(v) => formatIDRCompact(Number(v))}
                    />
                    <Tooltip
                      formatter={(val: unknown) => formatIDR(Number(val ?? 0))}
                      contentStyle={{
                        borderRadius: 12,
                        borderColor: isDark ? "#334155" : "#E2E8F0",
                        backgroundColor: isDark ? "#0F172A" : "#FFFFFF",
                        fontSize: 12,
                      }}
                    />
                    <Bar dataKey="Profit" fill="#059669" radius={[6, 6, 0, 0]} />
                    <Bar dataKey="Modal" fill="#007AFF" radius={[6, 6, 0, 0]} />
                    <Bar dataKey="Iklan" fill="#F59E0B" radius={[6, 6, 0, 0]} />
                  </BarChart>
                </ResponsiveContainer>
              </div>
            </section>
          </div>

          {/* 4. Tabel Rekomendasi Produk */}
          <section className={cn(cardClass, "overflow-hidden p-0")}>
            <div className={cn("flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4", isDark ? "border-slate-800" : "border-[#EEF2F6]")}>
              <div>
                <h3 className={cn("text-[14.5px] font-bold", headingText)}>
                  Rekomendasi Kombinasi Produk — Skenario {activeScenario.label}
                </h3>
                <p className={cn("text-[12px]", mutedText)}>
                  Diurutkan berdasarkan kontribusi laba bersih operasional, margin, ROI modal, tren, dan kesehatan stok.
                </p>
              </div>
              <button
                type="button"
                disabled={applyMut.isPending || activeScenario.recommendations.length === 0}
                onClick={() => applyMut.mutate(activeScenario)}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#059669] px-4 text-[12.5px] font-semibold text-white shadow-2xs transition hover:bg-[#047857] disabled:opacity-50"
              >
                <CheckCircle2 className="h-4 w-4" />
                <span>{applyMut.isPending ? "Menyimpan…" : "Apply Recommendation"}</span>
              </button>
            </div>

            <div>
              <table className="w-full table-fixed border-collapse text-left text-[12px]">
                <thead>
                  <tr
                    className={cn(
                      "border-b text-[10.5px] font-bold tracking-wider uppercase",
                      isDark ? "border-slate-800 bg-slate-950 text-slate-400" : "border-[#EEF2F6] bg-[#F8FAFC] text-[#64748B]",
                    )}
                  >
                    <th className="w-[42%] px-4 py-3">Produk</th>
                    <th className="w-[10%] px-2 py-3 text-right">Target</th>
                    <th className="w-[12%] px-2 py-3 text-right">Harga</th>
                    <th className="w-[12%] px-2 py-3 text-right">Margin / ROI</th>
                    <th className="w-[9%] px-2 py-3 text-right">Stok</th>
                    <th className="w-[15%] px-4 py-3 text-right">Est. Profit</th>
                  </tr>
                </thead>
                <tbody className={cn("divide-y", isDark ? "divide-slate-800" : "divide-[#F1F5F9]")}>
                  {activeScenario.recommendations.length === 0 ? (
                    <tr>
                      <td colSpan={6} className="px-4 py-10 text-center text-[#64748B]">
                        Belum ada SKU yang memenuhi kriteria (profit bersih positif &amp; stok tersedia) pada filter ini.
                      </td>
                    </tr>
                  ) : (
                    pagedRecommendations.map((item) => (
                      <tr
                        key={item.variant_id}
                        className={cn(
                          "transition",
                          item.is_top_pick
                            ? isDark
                              ? "bg-emerald-950/20 hover:bg-emerald-950/30"
                              : "bg-[#ECFDF5]/35 hover:bg-[#ECFDF5]/60"
                            : isDark
                              ? "hover:bg-slate-800/40"
                              : "hover:bg-[#F8FAFC]",
                        )}
                      >
                        <td className="px-4 py-3">
                          <div className="flex items-start gap-2.5">
                            {item.image_url ? (
                              <img
                                src={item.image_url}
                                alt={item.product_name}
                                className="h-9 w-9 shrink-0 rounded-lg border border-[#E2E8F0] object-cover"
                              />
                            ) : (
                              <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] text-[#94A3B8]">
                                <Package className="h-4 w-4" />
                              </div>
                            )}
                            <div className="min-w-0">
                              <div className="flex items-center gap-1.5">
                                <p className={cn("truncate font-bold", headingText)}>
                                  {item.product_name}
                                </p>
                                {item.is_top_pick && (
                                  <span className={cn("inline-flex shrink-0 items-center gap-0.5 rounded-md px-1.5 py-0.5 text-[9.5px] font-bold ring-1", isDark ? "bg-emerald-950/60 text-emerald-300 ring-emerald-700" : "bg-[#ECFDF5] text-[#059669] ring-[#A7F3D0]")}>
                                    <Flame className="h-2.5 w-2.5" />
                                    Top Pick
                                  </span>
                                )}
                              </div>
                              <p className={cn("mt-0.5 font-mono text-[11px] font-semibold", labelText)}>
                                {item.sku}
                                {item.variant_name && item.variant_name !== "Default" && (
                                  <span className={cn("ml-1.5 font-sans font-normal", mutedText)}>
                                    · {item.variant_name}
                                  </span>
                                )}
                              </p>
                              <p className={cn("mt-0.5 text-[11px]", mutedText)}>{item.reason}</p>
                            </div>
                          </div>
                        </td>
                        <td className="px-3 py-3 text-right font-mono font-extrabold text-[#38BDF8]">
                          {formatNumber(item.target_units)}
                        </td>
                        <td className={cn("px-3 py-3 text-right font-mono", isDark ? "text-slate-200" : "text-[#334155]")}>
                          {formatIDR(item.selling_price)}
                        </td>
                        <td className="px-3 py-3 text-right font-mono text-[11.5px]">
                          <span className="font-bold text-[#10B981]">{item.profit_margin_pct.toFixed(1)}%</span>
                          <span className={cn("block text-[10.5px]", mutedText)}>
                            ROI {item.roi_capital_pct.toFixed(0)}%
                          </span>
                        </td>
                        <td className={cn("px-3 py-3 text-right font-mono text-[11.5px]", labelText)}>
                          {formatNumber(item.available_stock)}
                        </td>
                        <td className="px-4 py-3 text-right font-mono font-extrabold text-[#10B981]">
                          {formatIDR(item.estimated_profit)}
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
                {activeScenario.recommendations.length > 0 && (
                  <tfoot>
                    <tr
                      className={cn(
                        "border-t-2 font-bold",
                        isDark ? "border-slate-700 bg-slate-950 text-slate-100" : "border-[#E2E8F0] bg-[#F8FAFC] text-[#0F172A]",
                      )}
                    >
                      <td className="px-4 py-3">
                        Total ({activeScenario.recommendations.length} SKU)
                      </td>
                      <td className="px-3 py-3 text-right font-mono text-[#007AFF]">
                        {formatNumber(activeScenario.estimated_units)}
                      </td>
                      <td className="px-3 py-3 text-right font-mono text-[11.5px] text-[#64748B]">
                        Rev {formatIDRCompact(activeScenario.estimated_revenue)}
                      </td>
                      <td className="px-3 py-3 text-right font-mono text-[11.5px] text-[#64748B]">
                        HPP {formatIDRCompact(activeScenario.total_capital)}
                      </td>
                      <td className="px-3 py-3" />
                      <td className="px-4 py-3 text-right font-mono text-[13.5px] text-[#059669]">
                        {formatIDR(activeScenario.estimated_profit)}
                      </td>
                    </tr>
                  </tfoot>
                )}
              </table>
            </div>

            {totalPages > 1 && (
              <div
                className={cn(
                  "flex flex-wrap items-center justify-between gap-2 border-t px-5 py-3 text-[12px]",
                  isDark ? "border-slate-800 bg-slate-950/60 text-slate-400" : "border-[#EEF2F6] bg-[#FAFBFD] text-[#64748B]",
                )}
              >
                <span>
                  Menampilkan{" "}
                  <strong className={headingText}>
                    {(safePage - 1) * pageSize + 1}–{Math.min(safePage * pageSize, totalRecs)}
                  </strong>{" "}
                  dari <strong className={headingText}>{formatNumber(totalRecs)}</strong> SKU
                </span>
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    disabled={safePage <= 1}
                    onClick={() => setPage((p) => Math.max(1, p - 1))}
                    className={cn(
                      "h-8 rounded-lg border px-2.5 text-[11.5px] font-semibold transition disabled:cursor-not-allowed disabled:opacity-40",
                      isDark
                        ? "border-slate-700 bg-slate-900 text-slate-200 hover:bg-slate-800"
                        : "border-[#CBD5E1] bg-white text-[#334155] hover:bg-[#F8FAFC]",
                    )}
                  >
                    Sebelumnya
                  </button>
                  <span className={cn("px-2 font-mono text-[11.5px] font-semibold", headingText)}>
                    {safePage} / {totalPages}
                  </span>
                  <button
                    type="button"
                    disabled={safePage >= totalPages}
                    onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                    className={cn(
                      "h-8 rounded-lg border px-2.5 text-[11.5px] font-semibold transition disabled:cursor-not-allowed disabled:opacity-40",
                      isDark
                        ? "border-slate-700 bg-slate-900 text-slate-200 hover:bg-slate-800"
                        : "border-[#CBD5E1] bg-white text-[#334155] hover:bg-[#F8FAFC]",
                    )}
                  >
                    Berikutnya
                  </button>
                </div>
              </div>
            )}
          </section>

          {/* 5. AI Insight & Asumsi Prediksi */}
          <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
            <section className={cn(cardClass, "lg:col-span-7")}>
              <div className="mb-3 flex items-center gap-1.5">
                <TrendingUp className="h-4 w-4 text-[#007AFF]" />
                <h3 className={cn("text-[14px] font-bold", headingText)}>AI Insight &amp; Strategi</h3>
              </div>
              <div className="space-y-2.5">
                {plan.insights.map((ins, idx) => (
                  <div
                    key={`${ins.category}-${idx}`}
                    className={cn(
                      "flex items-start gap-2.5 rounded-xl border px-3.5 py-2.5 text-[12px]",
                      ins.tone === "positive"
                        ? isDark
                          ? "border-emerald-800 bg-emerald-950/40 text-emerald-200"
                          : "border-[#A7F3D0] bg-[#ECFDF5]/60 text-[#065F46]"
                        : ins.tone === "warning"
                          ? isDark
                            ? "border-amber-800 bg-amber-950/40 text-amber-200"
                            : "border-[#FDE68A] bg-[#FFFBEB]/80 text-[#92400E]"
                          : ins.tone === "danger"
                            ? isDark
                              ? "border-rose-800 bg-rose-950/40 text-rose-200"
                              : "border-[#FECACA] bg-[#FEF2F2]/80 text-[#991B1B]"
                            : isDark
                              ? "border-sky-800 bg-sky-950/40 text-sky-200"
                              : "border-[#BAE6FD] bg-[#F0F9FF]/70 text-[#0C4A6E]",
                    )}
                  >
                    {ins.tone === "warning" || ins.tone === "danger" ? (
                      <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
                    ) : ins.tone === "positive" ? (
                      <ArrowUpRight className="mt-0.5 h-4 w-4 shrink-0" />
                    ) : (
                      <Info className="mt-0.5 h-4 w-4 shrink-0" />
                    )}
                    <div>
                      <p className="font-bold">{ins.title}</p>
                      <p className="mt-0.5 leading-relaxed opacity-90">{ins.detail}</p>
                    </div>
                  </div>
                ))}
              </div>
            </section>

            <section className={cn(cardClass, "lg:col-span-5")}>
              <div className="mb-3 flex items-center gap-1.5">
                <Wallet className={cn("h-4 w-4", mutedText)} />
                <h3 className={cn("text-[14px] font-bold", headingText)}>
                  Asumsi &amp; Prinsip Perhitungan
                </h3>
              </div>
              <ul className={cn("list-disc space-y-2 pl-4 text-[12px] leading-relaxed", labelText)}>
                {plan.assumptions.map((a, i) => (
                  <li key={i}>{a}</li>
                ))}
              </ul>
            </section>
          </div>
        </>
      )}
    </div>
  );
}

function KpiMini({
  label,
  value,
  tone,
  large,
  isDark,
}: {
  label: string;
  value: string;
  tone?: "emerald" | "rose" | "blue";
  large?: boolean;
  isDark: boolean;
}) {
  return (
    <div
      className={cn(
        "rounded-xl border px-3.5 py-3",
        isDark ? "border-slate-800 bg-slate-950/70" : "border-[#EEF2F6] bg-[#FAFBFD]",
      )}
    >
      <p className="text-[11px] font-semibold text-[#64748B]">{label}</p>
      <p
        className={cn(
          "mt-1 font-mono font-extrabold tabular-nums tracking-tight",
          large ? "text-[17px]" : "text-[14px]",
          tone === "emerald"
            ? "text-[#059669]"
            : tone === "rose"
              ? "text-[#DC2626]"
              : tone === "blue"
                ? "text-[#007AFF]"
                : isDark
                  ? "text-slate-100"
                  : "text-[#0F172A]",
        )}
      >
        {value}
      </p>
    </div>
  );
}
