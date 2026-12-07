"use client";

import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, Calculator, Loader2, RefreshCw, TrendingUp } from "lucide-react";
import { useState } from "react";
import { GrowthShell, useGrowthUI } from "@/features/growth/growth-shell";
import { formatRupiah, type ProfitOptimizationResult } from "@/features/growth/types";
import { api, errorMessage } from "@/lib/api/client";
import { cn, formatNumber } from "@/lib/utils/format";

function ProfitOptimizationBody() {
  const { isDark, periodDays, storeQueryParam } = useGrowthUI();
  const [totalDailyBudget, setTotalDailyBudget] = useState<number>(1500000);
  const [horizonDays, setHorizonDays] = useState<number>(14);
  const [minMargin, setMinMargin] = useState<number>(12);
  const [minROAS, setMinROAS] = useState<number>(2.5);
  const [hppDeltaPct, setHppDeltaPct] = useState<number>(0);

  const { data, isLoading, isFetching, error, refetch } = useQuery({
    queryKey: [
      "growth-profit-sim-v2",
      storeQueryParam,
      periodDays,
      totalDailyBudget,
      horizonDays,
      minMargin,
      minROAS,
      hppDeltaPct,
    ],
    queryFn: () => {
      const qs = storeQueryParam ? `?store_id=${encodeURIComponent(storeQueryParam)}` : "";
      return api<ProfitOptimizationResult>(`/growth/profit-optimization/simulate${qs}`, {
        method: "POST",
        body: {
          period_days: periodDays,
          total_daily_budget: totalDailyBudget,
          horizon_days: horizonDays,
          min_profit_margin_pct: minMargin,
          min_roas: minROAS,
          simulated_hpp_delta_pct: hppDeltaPct,
        },
      });
    },
  });

  const card = cn(
    "rounded-2xl border p-4",
    isDark ? "border-slate-800 bg-slate-900/75" : "border-slate-200/80 bg-white shadow-2xs",
  );

  return (
    <div className="space-y-5">
      {/* Constraint & Simulation Controls */}
      <div className={card}>
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Calculator className="h-4 w-4 text-[#007AFF]" />
            <h2 className={cn("text-[14px] font-semibold", isDark ? "text-white" : "text-slate-900")}>
              Parameter & Batasan Optimasi Profit Non-Linear (Diminishing Returns α = 0.72)
            </h2>
          </div>
          <button
            type="button"
            disabled={isFetching}
            onClick={() => refetch()}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-3 py-1.5 text-[12px] font-semibold text-white shadow-2xs hover:bg-[#0066D6] disabled:opacity-60"
          >
            {isFetching ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <RefreshCw className="h-3.5 w-3.5" />}
            Hitung Ulang Simulasi
          </button>
        </div>

        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-5">
          <div>
            <label className="block text-[11px] font-semibold text-slate-500">
              Plafon Total Daily Budget (IDR)
            </label>
            <input
              type="number"
              step={50000}
              min={100000}
              value={totalDailyBudget}
              onChange={(e) => setTotalDailyBudget(Math.max(50000, Number(e.target.value) || 0))}
              className={cn(
                "mt-1 w-full rounded-xl border px-3 py-2 text-[13px] font-semibold tabular-nums outline-none focus:border-[#007AFF]",
                isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50 text-slate-900",
              )}
            />
          </div>

          <div>
            <label className="block text-[11px] font-semibold text-slate-500">Horizon Simulasi</label>
            <select
              value={horizonDays}
              onChange={(e) => setHorizonDays(Number(e.target.value))}
              className={cn(
                "mt-1 w-full rounded-xl border px-3 py-2 text-[13px] font-semibold outline-none",
                isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50 text-slate-900",
              )}
            >
              <option value={7}>7 Hari ke Depan</option>
              <option value={14}>14 Hari ke Depan</option>
              <option value={30}>30 Hari ke Depan</option>
            </select>
          </div>

          <div>
            <label className="block text-[11px] font-semibold text-slate-500">Minimum Margin (%)</label>
            <input
              type="number"
              step={1}
              min={1}
              max={60}
              value={minMargin}
              onChange={(e) => setMinMargin(Number(e.target.value) || 0)}
              className={cn(
                "mt-1 w-full rounded-xl border px-3 py-2 text-[13px] font-semibold tabular-nums outline-none",
                isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50 text-slate-900",
              )}
            />
          </div>

          <div>
            <label className="block text-[11px] font-semibold text-slate-500">Minimum Target ROAS (x)</label>
            <input
              type="number"
              step={0.2}
              min={1}
              max={20}
              value={minROAS}
              onChange={(e) => setMinROAS(Number(e.target.value) || 1)}
              className={cn(
                "mt-1 w-full rounded-xl border px-3 py-2 text-[13px] font-semibold tabular-nums outline-none",
                isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50 text-slate-900",
              )}
            />
          </div>

          <div>
            <label className="block text-[11px] font-semibold text-slate-500">
              Simulasi Perubahan HPP Procure (%)
            </label>
            <input
              type="number"
              step={2}
              min={-30}
              max={50}
              value={hppDeltaPct}
              onChange={(e) => setHppDeltaPct(Number(e.target.value) || 0)}
              className={cn(
                "mt-1 w-full rounded-xl border px-3 py-2 text-[13px] font-semibold tabular-nums outline-none",
                isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50 text-slate-900",
              )}
            />
          </div>
        </div>
      </div>

      {error && (
        <div className="flex items-center justify-between gap-3 rounded-xl border border-rose-200 bg-rose-50 p-3 text-xs text-rose-700">
          <span>{errorMessage(error)}</span>
          <button
            type="button"
            onClick={() => refetch()}
            className="shrink-0 rounded-lg bg-rose-600 px-2.5 py-1 font-semibold text-white hover:bg-rose-700"
          >
            Coba Lagi
          </button>
        </div>
      )}

      {isLoading || !data ? (
        <div className="flex h-48 items-center justify-center gap-2 text-sm text-slate-400">
          <Loader2 className="h-4 w-4 animate-spin text-[#007AFF]" /> Menghitung alokasi optimal marginal profit...
        </div>
      ) : (
        <>
          {/* Summary Comparison Cards */}
          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 xl:grid-cols-4">
            <div className={card}>
              <span className="text-[11.5px] font-medium text-slate-500">Daily Budget Allocation</span>
              <p className={cn("mt-1.5 text-[19px] font-bold tabular-nums", isDark ? "text-white" : "text-slate-900")}>
                {formatRupiah(data.recommended_daily_sum)}/hr
              </p>
              <p className="mt-1 text-[11.5px] text-slate-500">
                Saat ini: {formatRupiah(data.current_daily_budget_sum)}/hr
              </p>
            </div>

            <div className={card}>
              <span className="text-[11.5px] font-medium text-slate-500">
                Expected Ad Spend & Revenue ({data.horizon_days}H)
              </span>
              <p className={cn("mt-1.5 text-[19px] font-bold tabular-nums", isDark ? "text-white" : "text-slate-900")}>
                {formatRupiah(data.expected_revenue)}
              </p>
              <p className="mt-1 text-[11.5px] text-slate-500">
                Est. Ad Spend: {formatRupiah(data.expected_ad_spend)}
              </p>
            </div>

            <div className={card}>
              <span className="text-[11.5px] font-medium text-slate-500">
                Expected Advertising Profit ({data.horizon_days}H)
              </span>
              <p className="mt-1.5 text-[19px] font-bold text-emerald-600 tabular-nums">
                {formatRupiah(data.expected_ad_profit)}
              </p>
              <p className="mt-1 inline-flex items-center gap-1 text-[11.5px] font-semibold text-[#007AFF]">
                <TrendingUp className="h-3.5 w-3.5" /> Uplift{" "}
                {data.net_profit_uplift >= 0 ? "+" : ""}
                {formatRupiah(data.net_profit_uplift)} vs baseline
              </p>
            </div>

            <div className={card}>
              <span className="text-[11.5px] font-medium text-slate-500">
                Kebutuhan Stok & Lost Profit Stok
              </span>
              <p className={cn("mt-1.5 text-[19px] font-bold tabular-nums", isDark ? "text-white" : "text-slate-900")}>
                {formatNumber(data.total_inventory_required)} pcs
              </p>
              <p className="mt-1 inline-flex items-center gap-1 text-[11.5px] text-amber-600">
                <AlertTriangle className="h-3.5 w-3.5" /> {data.stock_capped_campaigns} SKU tertahan stok ({formatRupiah(data.total_lost_profit_stock_cap)})
              </p>
            </div>
          </div>

          {/* Per-Campaign Allocation Table */}
          <div
            className={cn(
              "overflow-x-auto rounded-2xl border",
              isDark ? "border-slate-800 bg-slate-900/70" : "border-slate-200 bg-white",
            )}
          >
            <table className="w-full min-w-[1120px] text-left text-[12.5px]">
              <thead
                className={cn(
                  "border-b text-[11px] font-semibold uppercase tracking-wider",
                  isDark ? "border-slate-800 bg-slate-950/80 text-slate-400" : "border-slate-200 bg-slate-50 text-slate-500",
                )}
              >
                <tr>
                  <th className="px-3.5 py-3">Kampanye & SKU</th>
                  <th className="px-3 py-3">Keputusan AI</th>
                  <th className="px-3 py-3 text-right">Budget Saat Ini</th>
                  <th className="px-3 py-3 text-right">Rekomendasi Budget</th>
                  <th className="px-3 py-3 text-right">ROAS vs BE</th>
                  <th className="px-3 py-3 text-right">Est. Ad Profit ({data.horizon_days}H)</th>
                  <th className="px-3 py-3 text-right">Profit Lift</th>
                  <th className="px-3.5 py-3 text-right">Kebutuhan vs Available Stok</th>
                </tr>
              </thead>
              <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
                {(data.allocations ?? []).map((al) => (
                  <tr key={al.campaign_id} className={isDark ? "hover:bg-slate-800/40" : "hover:bg-blue-50/30"}>
                    <td className="max-w-[290px] px-3.5 py-3">
                      <p className={cn("truncate font-semibold", isDark ? "text-white" : "text-slate-900")} title={al.campaign_name}>
                        {al.campaign_name}
                      </p>
                      <p className="mt-0.5 text-[11px] text-slate-500">
                        {al.store_name} · {al.sku || "UNMAPPED"} · Conf {al.confidence_pct.toFixed(0)}%
                      </p>
                    </td>

                    <td className="max-w-[230px] px-3 py-3">
                      <span
                        className={cn(
                          "inline-block rounded-md px-2 py-0.5 text-[10.5px] font-bold uppercase",
                          al.decision === "SCALE_UP"
                            ? "bg-emerald-500/15 text-emerald-600"
                            : al.decision === "PAUSE"
                              ? "bg-rose-500/15 text-rose-600"
                              : al.decision === "STOCK_CAPPED"
                                ? "bg-amber-500/15 text-amber-600"
                                : "bg-blue-500/15 text-[#007AFF]",
                        )}
                      >
                        {al.decision}
                      </span>
                      <p className="mt-1 line-clamp-2 text-[11px] text-slate-500">{al.decision_reason}</p>
                    </td>

                    <td className="px-3 py-3 text-right font-mono tabular-nums">
                      {formatRupiah(al.current_daily_budget)}
                    </td>

                    <td className="px-3 py-3 text-right font-mono font-bold text-[#007AFF] tabular-nums">
                      {formatRupiah(al.recommended_daily_budget)}
                      <span className="block text-[10.5px] font-normal text-slate-400">
                        {al.budget_change_pct >= 0 ? "+" : ""}
                        {al.budget_change_pct.toFixed(1)}%
                      </span>
                    </td>

                    <td className="px-3 py-3 text-right tabular-nums">
                      <p className="font-semibold">{al.historical_roas.toFixed(2)}x</p>
                      <p className="text-[11px] text-slate-400">
                        BE {al.breakeven_roas.toFixed(2)}x · Mgn {al.contribution_margin_pct.toFixed(1)}%
                      </p>
                    </td>

                    <td className="px-3 py-3 text-right font-semibold tabular-nums">
                      {formatRupiah(al.expected_ad_profit)}
                    </td>

                    <td className="px-3 py-3 text-right font-bold tabular-nums">
                      <span className={al.profit_lift >= 0 ? "text-emerald-600" : "text-rose-600"}>
                        {al.profit_lift >= 0 ? "+" : ""}
                        {formatRupiah(al.profit_lift)}
                      </span>
                    </td>

                    <td className="px-3.5 py-3 text-right tabular-nums">
                      <p className="font-semibold">
                        {formatNumber(al.inventory_required_units)} / {formatNumber(al.available_stock)} pcs
                      </p>
                      {al.lost_sales_units_from_stock > 0 ? (
                        <p className="text-[10.5px] font-semibold text-amber-600">
                          Lost {al.lost_sales_units_from_stock} pcs ({formatRupiah(al.lost_profit_from_stock)})
                        </p>
                      ) : (
                        <p className="text-[10.5px] text-slate-400">Risk {al.risk_level}</p>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </div>
  );
}

export function GrowthProfitOptimizationView() {
  return (
    <GrowthShell
      title="Profit Optimization Intelligence"
      subtitle="Simulasi alokasi budget iklan antarkampanye untuk memaksimalkan laba bersih berkelanjutan dengan batas margin, ROAS, dan stok gudang."
    >
      <ProfitOptimizationBody />
    </GrowthShell>
  );
}
