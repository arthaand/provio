"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { AlertTriangle, Calculator, History, Loader2, Play, RefreshCw, Sparkles, TrendingUp, X } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import {
  ActionCell,
  ApplyOptimizationDialog,
  NumberField,
  isRunnable,
  type ApplyInput,
} from "@/features/growth/profit-optimization-actions";
import { GrowthShell, useGrowthUI } from "@/features/growth/growth-shell";
import { ProfitHistoryPanel } from "@/features/growth/profit-history-panel";
import { TargetProfitOptimizationPanel } from "@/features/growth/target-profit-optimization-panel";
import { formatRupiah, type ProfitOptimizationResult } from "@/features/growth/types";
import { api, errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { cn, formatNumber } from "@/lib/utils/format";

type View = "run" | "manual" | "rest";

const VIEWS: { id: View; label: string; note: string }[] = [
  { id: "run", label: "Bisa dijalankan", note: "Pilih kampanye, lalu jalankan langsung ke Shopee atau kirim ke Approval Center." },
  { id: "manual", label: "Budget di bawah Rp100rb", note: "API Shopee tidak menerima budget di bawah Rp100.000, jadi kampanye ini perlu diubah sendiri." },
  { id: "rest", label: "Tidak perlu / tertahan", note: "Budgetnya sudah tepat, kampanyenya sudah berakhir, atau ada syarat yang belum terpenuhi." },
];

function ProfitOptimizationBody() {
  const { isDark, periodDays, storeQueryParam } = useGrowthUI();
  const [totalDailyBudget, setTotalDailyBudget] = useState<number>(0); // 0 follows the budget now running
  const [horizonDays, setHorizonDays] = useState<number>(14);
  const [minMargin, setMinMargin] = useState<number>(12);
  const [minROAS, setMinROAS] = useState<number>(2.5);
  const [hppDeltaPct, setHppDeltaPct] = useState<number>(0);

  const [view, setView] = useState<View>("run");
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [applying, setApplying] = useState<string[] | null>(null);
  const canRequest = useCan("integrations:write");
  const canApprove = useCan("reconciliation:approve");

  const input: ApplyInput = {
    period_days: periodDays,
    total_daily_budget: totalDailyBudget,
    horizon_days: horizonDays,
    min_profit_margin_pct: minMargin,
    min_roas: minROAS,
    simulated_hpp_delta_pct: hppDeltaPct,
  };

  const { data, isLoading, isFetching, error, refetch } = useQuery({
    placeholderData: keepPreviousData,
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
        body: input,
      });
    },
  });

  const rows = useMemo(() => data?.allocations ?? [], [data]);
  const groups = useMemo(
    () => ({
      run: rows.filter((al) => isRunnable(al.action)),
      manual: rows.filter((al) => al.action.kind === "MANUAL"),
      rest: rows.filter((al) => al.action.kind === "BLOCKED" || al.action.kind === "NONE"),
    }),
    [rows],
  );
  const shown = groups[view];
  // A campaign whose action disappeared after a recalculation is no longer chosen.
  const chosen = groups.run.filter((al) => picked.has(al.campaign_id));
  const safe = groups.run.filter((al) => !al.action.check);
  const allSafe = safe.length > 0 && safe.every((al) => picked.has(al.campaign_id));
  const toggle = (id: string) =>
    setPicked((old) => {
      const next = new Set(old);
      if (!next.delete(id)) next.add(id);
      return next;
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
            <NumberField value={totalDailyBudget || (data?.daily_budget_limit ?? 0)} onCommit={setTotalDailyBudget} min={100000} max={1000000000} step={50000} isDark={isDark} />
            <p className="mt-1 text-[11px] text-slate-500">
              {totalDailyBudget ? (
                <button type="button" onClick={() => setTotalDailyBudget(0)} className="font-semibold text-[#007AFF] hover:underline">
                  Samakan dengan budget berjalan
                </button>
              ) : (
                "Sama dengan budget berjalan"
              )}
            </p>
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
            <NumberField value={minMargin} onCommit={setMinMargin} min={1} max={60} step={1} isDark={isDark} />
          </div>

          <div>
            <label className="block text-[11px] font-semibold text-slate-500">Minimum Target ROAS (x)</label>
            <NumberField value={minROAS} onCommit={setMinROAS} min={1} max={20} step={0.2} isDark={isDark} />
          </div>

          <div>
            <label className="block text-[11px] font-semibold text-slate-500">
              Simulasi Perubahan HPP Procure (%)
            </label>
            <NumberField value={hppDeltaPct} onCommit={setHppDeltaPct} min={-30} max={50} step={2} isDark={isDark} />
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
                Est. Ad Spend: {formatRupiah(data.expected_ad_spend)} (belum PPN)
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
              <p className="mt-1 text-[11.5px] text-slate-500">Sudah dikurangi iklan + PPN 11%</p>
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

          {/* What to do, by who can do it */}
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <div className={cn("inline-flex flex-wrap gap-1 rounded-xl p-1", isDark ? "bg-slate-800/80" : "bg-slate-100")} role="tablist">
                {VIEWS.map((v) => (
                  <button
                    key={v.id}
                    type="button"
                    role="tab"
                    aria-selected={view === v.id}
                    onClick={() => setView(v.id)}
                    className={cn(
                      "rounded-lg px-3 py-1.5 text-[12.5px] font-semibold transition",
                      view === v.id
                        ? isDark ? "bg-slate-950 text-white shadow-sm" : "bg-white text-slate-900 shadow-sm"
                        : isDark ? "text-slate-400 hover:text-white" : "text-slate-500 hover:text-slate-900",
                    )}
                  >
                    {v.label} <span className="tabular-nums opacity-60">{groups[v.id].length}</span>
                  </button>
                ))}
              </div>
              <p className="mt-1.5 text-[12px] text-slate-500">
                {VIEWS.find((v) => v.id === view)?.note}
              </p>
            </div>
            {view === "run" && canRequest && safe.length > 0 && (
              <button
                type="button"
                onClick={() => setPicked(allSafe ? new Set() : new Set([...picked, ...safe.map((al) => al.campaign_id)]))}
                title="Kampanye dengan catatan kuning tidak ikut terpilih"
                className={cn(
                  "rounded-xl border px-3 py-2 text-[12.5px] font-semibold",
                  isDark ? "border-slate-700 text-slate-200 hover:bg-slate-800" : "border-slate-200 bg-white text-slate-700 hover:bg-slate-50",
                )}
              >
                {allSafe ? "Batalkan pilihan" : `Pilih ${safe.length} tanpa catatan`}
              </button>
            )}
          </div>

          {/* Per-Campaign Allocation Table */}
          <div
            className={cn(
              "overflow-x-auto rounded-2xl border transition-opacity",
              isDark ? "border-slate-800 bg-slate-900/70" : "border-slate-200 bg-white",
              isFetching && "opacity-60",
            )}
          >
            <table className="w-full min-w-[1030px] text-left text-[12.5px]">
              <thead
                className={cn(
                  "border-b text-[11px] font-semibold uppercase tracking-wider",
                  isDark ? "border-slate-800 bg-slate-950/80 text-slate-400" : "border-slate-200 bg-slate-50 text-slate-500",
                )}
              >
                <tr>
                  <th className="px-3.5 py-3">Kampanye & SKU</th>
                  <th className="px-3 py-3">Tindakan</th>
                  <th className="px-3 py-3">Alasan</th>
                  <th className="px-3 py-3 text-right">Budget Ideal</th>
                  <th className="px-3 py-3 text-right">ROAS vs BE</th>
                  <th className="px-3 py-3 text-right">Perkiraan Laba ({data.horizon_days}H)</th>
                  <th className="px-3.5 py-3 text-right">Stok Perlu / Ada</th>
                </tr>
              </thead>
              <tbody className={cn("divide-y", isDark ? "divide-slate-800" : "divide-slate-100")}>
                {shown.length === 0 && (
                  <tr>
                    <td colSpan={7} className="px-3.5 py-10 text-center text-[13px] text-slate-500">
                      {view === "run" ? "Tidak ada perubahan yang perlu dijalankan sekarang." : "Tidak ada kampanye di bagian ini."}
                    </td>
                  </tr>
                )}
                {shown.map((al) => (
                  <tr key={al.campaign_id} className={isDark ? "hover:bg-slate-800/40" : "hover:bg-blue-50/30"}>
                    <td className="max-w-[290px] px-3.5 py-3">
                      <label className={cn("flex items-start gap-2.5", view === "run" && canRequest && "cursor-pointer")}>
                        {view === "run" && canRequest && (
                          <input
                            type="checkbox"
                            checked={picked.has(al.campaign_id)}
                            onChange={() => toggle(al.campaign_id)}
                            aria-label={`Pilih ${al.campaign_name}`}
                            className="mt-0.5 h-4 w-4 shrink-0 accent-[#007AFF]"
                          />
                        )}
                        <span className="min-w-0">
                          <span className={cn("block truncate font-semibold", isDark ? "text-white" : "text-slate-900")} title={al.campaign_name}>
                            {al.campaign_name}
                          </span>
                          <span className="mt-0.5 block text-[11px] text-slate-500">
                            {al.store_name} · {al.sku || "UNMAPPED"} · Conf {al.confidence_pct.toFixed(0)}%
                          </span>
                        </span>
                      </label>
                    </td>

                    <td className="min-w-[200px] px-3 py-3">
                      <ActionCell
                        al={al}
                        isDark={isDark}
                        onRun={canRequest && isRunnable(al.action) && !isFetching ? () => setApplying([al.campaign_id]) : undefined}
                      />
                    </td>

                    <td className="max-w-[230px] px-3 py-3">
                      <p className={cn("line-clamp-3 text-[11.5px]", isDark ? "text-slate-400" : "text-slate-600")}>
                        {al.decision_reason}
                      </p>
                    </td>

                    <td className={cn("px-3 py-3 text-right font-semibold tabular-nums", isDark ? "text-white" : "text-slate-900")}>
                      {formatRupiah(al.recommended_daily_budget)}
                      <span className="block text-[11px] font-normal text-slate-500">
                        sekarang {formatRupiah(al.current_daily_budget)}
                      </span>
                    </td>

                    <td className="px-3 py-3 text-right tabular-nums">
                      <p className="font-semibold">{al.historical_roas.toFixed(2)}x</p>
                      <p className="text-[11px] text-slate-400" title="BE: ROAS minimal agar margin menutup iklan dan PPN 11%">
                        BE {al.breakeven_roas.toFixed(2)}x · Mgn {al.contribution_margin_pct.toFixed(1)}%
                      </p>
                    </td>

                    <td className="px-3 py-3 text-right tabular-nums">
                      {al.action.profit_lift !== 0 ? (
                        <p className={cn("font-bold", al.action.profit_lift > 0 ? "text-emerald-600" : "text-rose-600")}>
                          {al.action.profit_lift > 0 ? "+" : ""}
                          {formatRupiah(al.action.profit_lift)}
                        </p>
                      ) : (
                        <p className="text-slate-400">–</p>
                      )}
                      <p className="text-[11px] text-slate-500">laba kini {formatRupiah(al.current_ad_profit)}</p>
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

          {view === "run" && chosen.length > 0 && (
            <div
              className={cn(
                "sticky bottom-4 z-20 flex flex-wrap items-center justify-between gap-3 rounded-2xl border px-4 py-3 shadow-lg",
                isDark ? "border-slate-700 bg-slate-900" : "border-slate-200 bg-white",
              )}
            >
              <p className={cn("text-[13px]", isDark ? "text-slate-200" : "text-slate-700")}>
                <strong className="tabular-nums">{chosen.length} kampanye</strong> dipilih · perkiraan laba{" "}
                <strong className="text-emerald-600 tabular-nums">
                  +{formatRupiah(chosen.reduce((sum, al) => sum + al.action.profit_lift, 0))}
                </strong>{" "}
                dalam {data.horizon_days} hari
              </p>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => setPicked(new Set())}
                  aria-label="Batalkan pilihan"
                  className="rounded-xl p-2 text-slate-500 hover:bg-slate-500/10"
                >
                  <X className="h-4 w-4" />
                </button>
                <button
                  type="button"
                  disabled={isFetching || chosen.length > 50}
                  onClick={() => setApplying(chosen.map((al) => al.campaign_id))}
                  className="inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 py-2 text-[13px] font-semibold text-white hover:bg-[#0066D6] disabled:opacity-60"
                >
                  <Play className="h-3.5 w-3.5" /> Tinjau & jalankan
                </button>
              </div>
            </div>
          )}

          {applying && (
            <ApplyOptimizationDialog
              items={groups.run.filter((al) => applying.includes(al.campaign_id))}
              input={input}
              storeId={storeQueryParam}
              horizonDays={data.horizon_days}
              canApprove={canApprove}
              isDark={isDark}
              onClose={(changed) => {
                setApplying(null);
                if (changed) setPicked(new Set());
              }}
            />
          )}
        </>
      )}
    </div>
  );
}

type Tab = "optimization" | "simulation" | "history";

const TABS: { id: Tab; label: string; icon: typeof Calculator }[] = [
  { id: "optimization", label: "Profit Optimization", icon: Sparkles },
  { id: "simulation", label: "Simulasi Budget Iklan", icon: Calculator },
  { id: "history", label: "Riwayat Harga, ROAS & Profit", icon: History },
];

/** The page's tabs; the chosen one is kept in the URL (?tab=simulation|history). */
function ProfitOptimizationTabs() {
  const { isDark, storeQueryParam } = useGrowthUI();
  const [tab, setTab] = useState<Tab>("optimization");
  useEffect(() => {
    const t = new URLSearchParams(window.location.search).get("tab");
    if (t === "history" || t === "simulation") setTab(t);
  }, []);
  const choose = (t: Tab) => {
    setTab(t);
    const url = new URL(window.location.href);
    if (t === "optimization") url.searchParams.delete("tab");
    else url.searchParams.set("tab", t);
    window.history.replaceState(null, "", url);
  };
  return (
    <div className="space-y-4">
      <div role="tablist" className={cn("inline-flex flex-wrap gap-1 rounded-xl border p-1", isDark ? "border-slate-800 bg-slate-900" : "border-slate-200 bg-white shadow-2xs")}>
        {TABS.map(({ id, label, icon: Icon }) => (
          <button
            key={id}
            type="button"
            role="tab"
            aria-selected={tab === id}
            onClick={() => choose(id)}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-[12.5px] font-semibold transition",
              tab === id ? "bg-[#007AFF] text-white shadow-2xs" : isDark ? "text-slate-300 hover:bg-slate-800" : "text-slate-600 hover:bg-slate-100",
            )}
          >
            <Icon className="h-3.5 w-3.5" />
            {label}
          </button>
        ))}
      </div>
      {tab === "optimization" ? (
        <TargetProfitOptimizationPanel isDark={isDark} storeId={storeQueryParam} />
      ) : tab === "simulation" ? (
        <ProfitOptimizationBody />
      ) : (
        <ProfitHistoryPanel isDark={isDark} storeId={storeQueryParam} />
      )}
    </div>
  );
}

export function GrowthProfitOptimizationView() {
  return (
    <GrowthShell
      title="Profit Optimization Intelligence"
      subtitle="Simulasi alokasi budget iklan antarkampanye, dan riwayat harga, ROAS, serta profit per produk untuk menemukan kombinasi paling menguntungkan."
    >
      <ProfitOptimizationTabs />
    </GrowthShell>
  );
}
