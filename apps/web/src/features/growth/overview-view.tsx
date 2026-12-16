"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowRight,
  Calculator,
  CheckCircle2,
  ClipboardCheck,
  Coins,
  Database,
  Loader2,
  Megaphone,
  Percent,
  RefreshCw,
  ShieldCheck,
  Sparkles,
  Target,
  TrendingUp,
  Zap,
} from "lucide-react";
import Link from "next/link";
import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { ConnectedSourceBadges, GrowthShell, useGrowthUI } from "@/features/growth/growth-shell";
import { formatRupiah, type OverviewDashboard, REC_TYPE_META } from "@/features/growth/types";
import { api, errorMessage } from "@/lib/api/client";
import { cn, formatNumber } from "@/lib/utils/format";

function OverviewBody() {
  const { isDark, periodDays, storeQueryParam } = useGrowthUI();
  const queryClient = useQueryClient();

  const { data, isLoading, error } = useQuery({
    queryKey: ["growth-overview", storeQueryParam, periodDays],
    queryFn: () => {
      const qs = new URLSearchParams({ days: String(periodDays) });
      if (storeQueryParam) qs.set("store_id", storeQueryParam);
      return api<OverviewDashboard>(`/growth/overview?${qs.toString()}`);
    },
  });

  const analyzeMut = useMutation({
    mutationFn: () => {
      const qs = storeQueryParam ? `?store_id=${encodeURIComponent(storeQueryParam)}` : "";
      return api(`/growth/recommendations/generate${qs}`, {
        method: "POST",
        body: { period_days: periodDays, limit: 25 },
      });
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["growth-overview"] });
      queryClient.invalidateQueries({ queryKey: ["growth-recommendations"] });
      queryClient.invalidateQueries({ queryKey: ["growth-approvals"] });
    },
  });

  const cardCls = cn(
    "rounded-2xl border p-4 transition",
    isDark ? "border-slate-800 bg-slate-900/75" : "border-slate-200/80 bg-white shadow-2xs",
  );

  if (isLoading) {
    return (
      <div className="flex h-64 items-center justify-center gap-2 text-sm text-slate-400">
        <Loader2 className="h-4 w-4 animate-spin text-[#007AFF]" />
        Memuat Unified Intelligence Context (Insight + Procure + Sentrix)...
      </div>
    );
  }

  if (error || !data) {
    return (
      <div className="rounded-2xl border border-rose-300 bg-rose-50 p-4 text-sm text-rose-700">
        Gagal memuat PROViO Growth Overview: {errorMessage(error)}
      </div>
    );
  }

  return (
    <div className="space-y-5">
      {/* Action Bar */}
      <div
        className={cn(
          "flex flex-col justify-between gap-3 rounded-2xl border p-4 sm:flex-row sm:items-center",
          isDark
            ? "border-blue-500/25 bg-gradient-to-r from-blue-950/60 via-slate-900 to-slate-900"
            : "border-blue-100 bg-gradient-to-r from-[#EFF6FF] via-white to-[#F0F9FF]",
        )}
      >
        <div>
          <p className={cn("text-[11.5px] font-semibold uppercase tracking-wider", isDark ? "text-blue-400" : "text-[#0066CC]")}>
            Maximum Sustainable Profit Architecture · Periode {data.analysis_period}
          </p>
          <p className={cn("mt-0.5 text-[13px]", isDark ? "text-slate-300" : "text-slate-600")}>
            AI menganalisis <strong>{formatNumber(data.total_campaigns)}</strong> kampanye Shopee Ads ({formatNumber(data.mapped_campaigns)} terpetakan exact-ID ke HPP Procure & Gudang Sentrix). Semua perubahan wajib disetujui manusia sebelum dieksekusi.
          </p>
        </div>
        <div className="flex shrink-0 flex-wrap items-center gap-2">
          <button
            type="button"
            disabled={analyzeMut.isPending}
            onClick={() => analyzeMut.mutate()}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-3.5 py-2 text-[12.5px] font-semibold text-white shadow-xs transition hover:bg-[#0066D6] disabled:opacity-60"
          >
            {analyzeMut.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Sparkles className="h-3.5 w-3.5" />}
            Jalankan Analisis AI
          </button>
          <Link
            href="/growth/calculator"
            className={cn(
              "inline-flex items-center gap-1.5 rounded-xl border px-3.5 py-2 text-[12.5px] font-semibold transition",
              isDark
                ? "border-slate-700 bg-slate-800 text-slate-100 hover:bg-slate-700"
                : "border-slate-200 bg-white text-slate-800 hover:bg-slate-50",
            )}
          >
            <Calculator className="h-3.5 w-3.5 text-[#007AFF]" />
            Profit Calculator
          </Link>
          <Link
            href="/growth/approvals"
            className={cn(
              "inline-flex items-center gap-1.5 rounded-xl border px-3.5 py-2 text-[12.5px] font-semibold transition",
              isDark
                ? "border-slate-700 bg-slate-800 text-slate-100 hover:bg-slate-700"
                : "border-slate-200 bg-white text-slate-800 hover:bg-slate-50",
            )}
          >
            <ClipboardCheck className="h-3.5 w-3.5 text-[#007AFF]" />
            Approval Center ({data.pending_approvals})
          </Link>
        </div>
      </div>

      {/* PROViO AdEngine Quick Access Strip inside PROViO Growth */}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
        {[
          {
            href: "/growth/adengine",
            title: "AdEngine Overview",
            desc: "Kesehatan kampanye iklan Shopee, profit setelah HPP, dan prioritas tindakan.",
            icon: Megaphone,
          },
          {
            href: "/growth/adengine/funnel",
            title: "Marketing Funnel",
            desc: "Analisis tayangan → klik → pesanan per kampanye beserta skor kuartil toko.",
            icon: Target,
          },
          {
            href: "/growth/adengine/cost-per-sale",
            title: "Cost per Sale",
            desc: "Biaya iklan per produk terjual dibanding batas impas (CPS) dari margin HPP.",
            icon: Percent,
          },
          {
            href: "/growth/ad-cost",
            title: "Ad Cost",
            desc: "Rincian biaya harian & sinkronisasi langsung kampanye dari Shopee Open API.",
            icon: Coins,
          },
        ].map((item) => {
          const Icon = item.icon;
          return (
            <Link
              key={item.href}
              href={item.href}
              className={cn(
                "group flex items-start justify-between gap-3 rounded-2xl border p-3.5 transition",
                isDark
                  ? "border-slate-800 bg-slate-900/75 hover:border-blue-500/40"
                  : "border-slate-200/80 bg-white shadow-2xs hover:border-[#007AFF]/40 hover:shadow-xs",
              )}
            >
              <div className="space-y-1">
                <div className={cn("inline-flex items-center gap-2 text-[13px] font-bold", isDark ? "text-slate-100 group-hover:text-blue-400" : "text-[#0F172A] group-hover:text-[#007AFF]")}>
                  <Icon className="h-4 w-4 text-[#007AFF]" />
                  <span>{item.title}</span>
                </div>
                <p className={cn("text-[11.5px] leading-relaxed", isDark ? "text-slate-400" : "text-slate-500")}>
                  {item.desc}
                </p>
              </div>
              <ArrowRight className="mt-0.5 h-4 w-4 shrink-0 text-slate-400 transition group-hover:translate-x-0.5 group-hover:text-[#007AFF]" />
            </Link>
          );
        })}
      </div>

      {/* KPI Strip */}
      <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 xl:grid-cols-5">
        <div className={cardCls}>
          <div className="flex items-center justify-between">
            <span className="text-[12px] font-medium text-slate-500">Actual Advertising Profit</span>
            <span className="rounded-lg bg-emerald-500/15 p-1.5 text-emerald-600">
              <Coins className="h-4 w-4" />
            </span>
          </div>
          <p className={cn("mt-2 text-[21px] font-bold tabular-nums", data.actual_advertising_profit >= 0 ? (isDark ? "text-emerald-400" : "text-emerald-700") : "text-rose-600")}>
            {formatRupiah(data.actual_advertising_profit)}
          </p>
          <p className="mt-1 text-[11.5px] text-slate-500">
            Setelah HPP Final Procure, fee platform & biaya iklan
          </p>
        </div>

        <div className={cardCls}>
          <div className="flex items-center justify-between">
            <span className="text-[12px] font-medium text-slate-500">Potensi Profit Uplift (14H)</span>
            <span className="rounded-lg bg-blue-500/15 p-1.5 text-[#007AFF]">
              <TrendingUp className="h-4 w-4" />
            </span>
          </div>
          <p className="mt-2 text-[21px] font-bold text-[#007AFF] tabular-nums">
            +{formatRupiah(data.potential_profit_uplift)}
          </p>
          <p className="mt-1 text-[11.5px] text-slate-500">
            Dari {data.pending_approvals} rekomendasi AI menunggu approval
          </p>
        </div>

        <div className={cardCls}>
          <div className="flex items-center justify-between">
            <span className="text-[12px] font-medium text-slate-500">Ad Spend & Blended ROAS</span>
            <span className="rounded-lg bg-indigo-500/15 p-1.5 text-indigo-500">
              <Megaphone className="h-4 w-4" />
            </span>
          </div>
          <p className={cn("mt-2 text-[21px] font-bold tabular-nums", isDark ? "text-white" : "text-slate-900")}>
            {formatRupiah(data.ad_spend)}
          </p>
          <p className="mt-1 text-[11.5px] text-slate-500">
            GMV {formatRupiah(data.ad_revenue)} · ROAS <strong>{data.blended_roas.toFixed(2)}x</strong>
          </p>
        </div>

        <div className={cardCls}>
          <div className="flex items-center justify-between">
            <span className="text-[12px] font-medium text-slate-500">Kampanye Aktif & Rugi</span>
            <span className="rounded-lg bg-amber-500/15 p-1.5 text-amber-500">
              <Zap className="h-4 w-4" />
            </span>
          </div>
          <p className={cn("mt-2 text-[21px] font-bold tabular-nums", isDark ? "text-white" : "text-slate-900")}>
            {formatNumber(data.ongoing_campaigns)} <span className="text-sm font-normal text-slate-400">/ {formatNumber(data.total_campaigns)}</span>
          </p>
          <p className="mt-1 text-[11.5px] text-slate-500">
            {data.loss_making_campaigns} kampanye merugi terdeteksi
          </p>
        </div>

        <div className={cardCls}>
          <div className="flex items-center justify-between">
            <span className="text-[12px] font-medium text-slate-500">Risiko Stok & HPP Alert</span>
            <span className="rounded-lg bg-rose-500/15 p-1.5 text-rose-500">
              <AlertTriangle className="h-4 w-4" />
            </span>
          </div>
          <p className={cn("mt-2 text-[21px] font-bold tabular-nums", (data.stock_risk_campaigns + data.hpp_spike_alerts) > 0 ? "text-amber-500" : "text-emerald-600")}>
            {data.stock_risk_campaigns} Stok · {data.hpp_spike_alerts} HPP
          </p>
          <p className="mt-1 text-[11.5px] text-slate-500">
            {data.executed_actions} tindakan telah dieksekusi
          </p>
        </div>
      </div>

      {/* Multi-Source Intelligence Adapters Status */}
      <div className={cardCls}>
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className={cn("text-[14px] font-semibold", isDark ? "text-white" : "text-slate-900")}>
              Multi-Source Intelligence Integration Layer
            </h2>
            <p className="text-[12px] text-slate-500">
              Kepemilikan data tegas: Analytics dari PROViO Insight · HPP & Landed Cost dari PROViO Procure · Available Stock dari PROViO Inventory
            </p>
          </div>
          <span className="inline-flex items-center gap-1 text-[11.5px] font-medium text-emerald-600">
            <ShieldCheck className="h-3.5 w-3.5" /> Zero Logic Duplication · Exact-ID Joined
          </span>
        </div>

        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-4">
          {data.adapters.map((ad) => (
            <div
              key={ad.adapter_name}
              className={cn(
                "rounded-xl border p-3",
                isDark ? "border-slate-800 bg-slate-950/60" : "border-slate-200/70 bg-slate-50/70",
              )}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="inline-flex items-center gap-1.5 text-[12px] font-semibold text-[#007AFF]">
                  <Database className="h-3.5 w-3.5" />
                  {ad.adapter_name}
                </span>
                <span
                  className={cn(
                    "rounded-full px-2 py-0.5 text-[10.5px] font-semibold",
                    ad.connected
                      ? "bg-emerald-500/15 text-emerald-600"
                      : "bg-amber-500/15 text-amber-600",
                  )}
                >
                  {ad.connected ? `CONNECTED · ${ad.freshness}` : "UNAVAILABLE"}
                </span>
              </div>
              <p className={cn("mt-1.5 text-[11.5px] leading-snug", isDark ? "text-slate-300" : "text-slate-600")}>
                {ad.detail}
              </p>
              <div className="mt-2 flex items-center justify-between text-[11px] text-slate-400">
                <span>Completeness {ad.completeness_pct}%</span>
                <span>{formatNumber(ad.record_count)} rec · {ad.latency_ms}ms</span>
              </div>
            </div>
          ))}
        </div>
      </div>

      {/* Daily Ads Revenue vs Spend vs Profit Chart + Recommendation Types */}
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-3">
        <div className={cn(cardCls, "xl:col-span-2")}>
          <div className="mb-3 flex items-center justify-between">
            <div>
              <h2 className={cn("text-[14px] font-semibold", isDark ? "text-white" : "text-slate-900")}>
                Tren Harian Ad Revenue, Ad Spend & Advertising Profit
              </h2>
              <p className="text-[12px] text-slate-500">
                Sumber: PROViO Insight (`shopee_ads_campaign_daily`) + Margin Kontribusi HPP Procure
              </p>
            </div>
          </div>

          <div className="h-[260px] w-full">
            {data.daily_trend && data.daily_trend.length > 0 ? (
              <ResponsiveContainer width="100%" height="100%">
                <AreaChart data={data.daily_trend} margin={{ top: 8, right: 12, left: 0, bottom: 0 }}>
                  <defs>
                    <linearGradient id="gRev" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="5%" stopColor="#007AFF" stopOpacity={0.28} />
                      <stop offset="95%" stopColor="#007AFF" stopOpacity={0} />
                    </linearGradient>
                    <linearGradient id="gProf" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="5%" stopColor="#10B981" stopOpacity={0.28} />
                      <stop offset="95%" stopColor="#10B981" stopOpacity={0} />
                    </linearGradient>
                  </defs>
                  <CartesianGrid strokeDasharray="3 3" stroke={isDark ? "#1E293B" : "#E2E8F0"} />
                  <XAxis dataKey="date" tick={{ fontSize: 11, fill: "#94A3B8" }} tickFormatter={(v: string) => v.slice(5)} />
                  <YAxis tick={{ fontSize: 11, fill: "#94A3B8" }} tickFormatter={(v: number) => `${Math.round(v / 1000)}k`} />
                  <Tooltip
                    contentStyle={{
                      backgroundColor: isDark ? "#0F172A" : "#FFFFFF",
                      borderColor: isDark ? "#334155" : "#E2E8F0",
                      borderRadius: "12px",
                      fontSize: "12px",
                    }}
                    formatter={(val: number, name: string) => [formatRupiah(val), name]}
                  />
                  <Area type="monotone" dataKey="ad_revenue" name="Ad Revenue" stroke="#007AFF" strokeWidth={2} fill="url(#gRev)" />
                  <Area type="monotone" dataKey="estimated_profit" name="Est. Ad Profit" stroke="#10B981" strokeWidth={2} fill="url(#gProf)" />
                  <Area type="monotone" dataKey="ad_spend" name="Ad Spend" stroke="#F59E0B" strokeWidth={1.8} fillOpacity={0} />
                </AreaChart>
              </ResponsiveContainer>
            ) : (
              <div className="flex h-full items-center justify-center text-xs text-slate-400">
                Belum ada data harian iklan pada rentang ini.
              </div>
            )}
          </div>
        </div>

        <div className={cardCls}>
          <div className="mb-3 flex items-center justify-between">
            <h2 className={cn("text-[14px] font-semibold", isDark ? "text-white" : "text-slate-900")}>
              Distribusi Rekomendasi AI Aktif
            </h2>
            <Link href="/growth/recommendations" className="text-[12px] font-semibold text-[#007AFF] hover:underline">
              Lihat Semua →
            </Link>
          </div>
          <div className="space-y-2">
            {Object.entries(REC_TYPE_META).map(([code, meta]) => {
              const count = data.by_recommendation_type?.[code] ?? 0;
              return (
                <div
                  key={code}
                  className={cn(
                    "flex items-center justify-between rounded-xl border px-3 py-2 text-[12.5px]",
                    isDark ? "border-slate-800 bg-slate-950/50" : "border-slate-100 bg-slate-50/70",
                  )}
                >
                  <span className={cn("rounded-md border px-2 py-0.5 text-[11px] font-semibold", isDark ? meta.badgeDark : meta.badgeLight)}>
                    {meta.label}
                  </span>
                  <span className={cn("font-bold tabular-nums", isDark ? "text-white" : "text-slate-900")}>
                    {count}
                  </span>
                </div>
              );
            })}
          </div>
        </div>
      </div>

      {/* Top Priority AI Recommendations */}
      <div className={cardCls}>
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className={cn("text-[14px] font-semibold", isDark ? "text-white" : "text-slate-900")}>
              Rekomendasi Prioritas Tertinggi (Menunggu Human Approval)
            </h2>
            <p className="text-[12px] text-slate-500">
              Setiap rekomendasi menampilkan hanya modul sumber yang benar-benar digunakan dalam keputusan AI
            </p>
          </div>
          <div className="flex items-center gap-2">
            <Link
              href="/growth/profit-optimization"
              className="inline-flex items-center gap-1 rounded-lg border border-blue-200 bg-blue-50 px-2.5 py-1 text-[12px] font-semibold text-[#0066CC] hover:bg-blue-100"
            >
              Simulasi Profit Optimization <ArrowRight className="h-3.5 w-3.5" />
            </Link>
          </div>
        </div>

        {(!data.top_recommendations || data.top_recommendations.length === 0) ? (
          <div className="rounded-xl border border-dashed border-slate-300 p-8 text-center text-sm text-slate-500">
            Belum ada rekomendasi aktif. Klik <strong>Jalankan Analisis AI</strong> untuk menganalisis portofolio kampanye Shopee Ads.
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
            {data.top_recommendations.map((rec) => {
              const meta = REC_TYPE_META[rec.recommendation_type] ?? REC_TYPE_META.INCREASE_BUDGET;
              return (
                <div
                  key={rec.id}
                  className={cn(
                    "flex flex-col justify-between rounded-2xl border p-4 transition",
                    isDark
                      ? "border-slate-800 bg-slate-950/70 hover:border-blue-500/40"
                      : "border-slate-200/80 bg-slate-50/40 hover:border-blue-300",
                  )}
                >
                  <div>
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="font-mono text-[11px] font-semibold text-slate-400">
                          {rec.recommendation_code}
                        </span>
                        <span className={cn("rounded-md border px-2 py-0.5 text-[11px] font-semibold", isDark ? meta.badgeDark : meta.badgeLight)}>
                          {meta.label}
                        </span>
                        <span
                          className={cn(
                            "rounded-md px-2 py-0.5 text-[10.5px] font-bold uppercase",
                            rec.priority === "CRITICAL"
                              ? "bg-rose-500/15 text-rose-600"
                              : rec.priority === "HIGH"
                                ? "bg-amber-500/15 text-amber-600"
                                : "bg-blue-500/15 text-blue-600",
                          )}
                        >
                          {rec.priority}
                        </span>
                      </div>
                      <span className="text-[12px] font-bold text-emerald-600 tabular-nums">
                        +{formatRupiah(rec.expected_profit_delta)} / 14H
                      </span>
                    </div>

                    <h3 className={cn("mt-2 line-clamp-1 text-[13.5px] font-semibold", isDark ? "text-white" : "text-slate-900")}>
                      {rec.campaign_name}
                    </h3>
                    <p className="mt-0.5 text-[11.5px] text-slate-500">
                      {rec.store_name} {rec.sku ? `· SKU ${rec.sku}` : ""} · Budget {formatRupiah(rec.current_daily_budget)} →{" "}
                      <strong>{formatRupiah(rec.proposed_daily_budget)}</strong>
                    </p>
                    <p className={cn("mt-2 line-clamp-2 text-[12px]", isDark ? "text-slate-300" : "text-slate-600")}>
                      {rec.proposed_action}
                    </p>
                  </div>

                  <div className="mt-3 flex flex-wrap items-center justify-between gap-2 border-t pt-2.5"
                       style={{ borderColor: isDark ? "rgba(148,163,184,0.12)" : "rgba(15,23,42,0.06)" }}>
                    <ConnectedSourceBadges
                      insightUsed={rec.insight_used}
                      procureUsed={rec.procure_used}
                      sentricUsed={rec.sentric_used}
                      isDark={isDark}
                    />
                    <Link
                      href={`/growth/approvals?highlight=${rec.approval_request_id ?? ""}`}
                      className="inline-flex items-center gap-1 text-[12px] font-semibold text-[#007AFF] hover:underline"
                    >
                      Tinjau & Approve <ArrowRight className="h-3.5 w-3.5" />
                    </Link>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>

      {/* Closed-Loop Business Flow Banner */}
      <div
        className={cn(
          "rounded-2xl border p-4",
          isDark ? "border-slate-800 bg-slate-900/60" : "border-slate-200/80 bg-slate-50/70",
        )}
      >
        <p className="mb-2 text-[11px] font-semibold uppercase tracking-wider text-slate-400">
          Closed-Loop Business Flow
        </p>
        <div className="flex flex-wrap items-center gap-2 text-[12px] font-medium">
          {[
            "1. PROViO Insight + Procure + Sentrix",
            "2. Unified Intelligence Context",
            "3. AI Recommendation & Profit Engine",
            "4. Human Approval Center",
            "5. Policy Revalidation & Shopee Execution",
            "6. Performance Evaluation → PROViO Insight",
          ].map((step, i) => (
            <div key={step} className="flex items-center gap-2">
              {i > 0 && <ArrowRight className="h-3.5 w-3.5 text-slate-400" />}
              <span
                className={cn(
                  "inline-flex items-center gap-1 rounded-lg border px-2.5 py-1",
                  isDark ? "border-slate-700 bg-slate-800 text-slate-200" : "border-slate-200 bg-white text-slate-700",
                )}
              >
                <CheckCircle2 className="h-3.5 w-3.5 text-[#007AFF]" />
                {step}
              </span>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

export function GrowthOverviewView() {
  return (
    <GrowthShell
      title="Marketing & Ads Automation Overview"
      subtitle="Optimasi iklan Shopee berbasis Multi-Source AI Intelligence untuk mencapai Maximum Sustainable Profit."
    >
      <OverviewBody />
    </GrowthShell>
  );
}
