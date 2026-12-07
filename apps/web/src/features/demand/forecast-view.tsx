"use client";

import { useState } from "react";
import { DemandShell, PaginationFooter, useDemandEngine } from "@/features/demand/demand-shell";
import { cn } from "@/lib/utils/format";

function ForecastBody() {
  const { report, isDark, filter, setFilter, openSKUDrawer } = useDemandEngine();
  const [page, setPage] = useState(1);
  const pageSize = 20;

  if (!report) return null;
  const skus = [...(report.skus ?? [])].sort((a, b) => b.predicted_units - a.predicted_units);
  const days = Math.max(1, report.period_days);
  const orgU = skus.reduce((s, r) => s + r.organic_units, 0);
  const paidU = skus.reduce((s, r) => s + r.paid_ads_units, 0);
  const othU = skus.reduce((s, r) => s + r.other_attributed_units, 0);
  const unattrU = skus.reduce((s, r) => s + r.unattributed_units, 0);
  const totU = orgU + paidU + othU + unattrU;

  return (
    <div className="space-y-4">
      {/* Horizon Selector Buttons (7, 14, 30, 60, 90 Days) */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div
          className={cn(
            "inline-flex rounded-xl border p-1 text-xs",
            isDark ? "border-slate-800 bg-slate-900" : "border-slate-200 bg-white",
          )}
        >
          {[7, 14, 30, 60, 90].map((h) => (
            <button
              key={h}
              type="button"
              onClick={() => setFilter((f) => ({ ...f, horizonDays: h }))}
              className={cn(
                "rounded-lg px-3 py-1.5 font-bold transition",
                filter.horizonDays === h ? "bg-[#007AFF] text-white" : "text-slate-500 hover:text-slate-900",
              )}
            >
              Forecast {h} Hari
            </button>
          ))}
        </div>

        <span className="text-xs text-slate-500">
          Membedakan <strong>Actual Observed Demand</strong> ({report.period_days}H historis) vs{" "}
          <strong className="text-[#007AFF]">Forecasted Demand ({report.horizon_days}H ke depan)</strong>
        </span>
      </div>

      {/* Total Observed Demand Component Table (Section 7 Example Matrix) */}
      <div
        className={cn(
          "overflow-hidden rounded-2xl border",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
        )}
      >
        <div className="border-b px-4 py-3" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
          <h3 className="text-sm font-bold">Komponen Total Observed Demand & Daily Velocity (Tanpa Tumpang Tindih)</h3>
        </div>
        <table className="w-full text-left text-xs">
          <thead
            className={cn(
              "border-b text-[11px] uppercase",
              isDark ? "border-slate-800 bg-slate-950/60 text-slate-400" : "border-slate-200 bg-slate-50 text-slate-500",
            )}
          >
            <tr>
              <th className="px-4 py-2">Demand Source</th>
              <th className="px-4 py-2 text-right">Observed Units ({report.period_days}H)</th>
              <th className="px-4 py-2 text-right">Daily Velocity (Units/Day)</th>
              <th className="px-4 py-2 text-right">Share (%)</th>
            </tr>
          </thead>
          <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
            {[
              { name: "Organic Sales", u: orgU },
              { name: "Paid Ads Sales", u: paidU },
              { name: "Affiliate / Live / Campaign", u: othU },
              { name: "Unattributed Sales", u: unattrU },
            ].map((r) => (
              <tr key={r.name}>
                <td className="px-4 py-2 font-medium">{r.name}</td>
                <td className="px-4 py-2 text-right font-semibold tabular-nums">{r.u.toLocaleString("id-ID")}</td>
                <td className="px-4 py-2 text-right tabular-nums">{(r.u / days).toFixed(2)}</td>
                <td className="px-4 py-2 text-right tabular-nums">
                  {totU > 0 ? ((r.u / totU) * 100).toFixed(1) : "0.0"}%
                </td>
              </tr>
            ))}
            <tr className={cn("font-bold", isDark ? "bg-slate-950/70" : "bg-blue-50/50")}>
              <td className="px-4 py-2.5 text-[#007AFF]">Total Observed Demand</td>
              <td className="px-4 py-2.5 text-right text-[#007AFF] tabular-nums">{totU.toLocaleString("id-ID")}</td>
              <td className="px-4 py-2.5 text-right text-[#007AFF] tabular-nums">{(totU / days).toFixed(2)}</td>
              <td className="px-4 py-2.5 text-right text-[#007AFF]">100.0%</td>
            </tr>
          </tbody>
        </table>
      </div>

      {/* Per-SKU Total Demand Forecast Table */}
      <div
        className={cn(
          "overflow-hidden rounded-2xl border",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
        )}
      >
        <div className="border-b px-4 py-3" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
          <h3 className="text-sm font-bold">SKU Demand Forecast ({report.horizon_days} Hari ke Depan)</h3>
          <p className="text-xs text-slate-500">
            Metode dipilih otomatis per karakteristik SKU (Moving Average, Weighted MA, Exponential Smoothing, Seasonal DOW, atau Trend Regression).
          </p>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead
              className={cn(
                "border-b text-[11px] uppercase",
                isDark ? "border-slate-800 bg-slate-950/60 text-slate-400" : "border-slate-200 bg-slate-50 text-slate-500",
              )}
            >
              <tr>
                <th className="px-3.5 py-2.5">SKU & Produk</th>
                <th className="px-3 py-2.5 text-right">Actual ({report.period_days}H)</th>
                <th className="px-3 py-2.5 text-right">Forecast Daily Rate</th>
                <th className="px-3 py-2.5">Forecast Method</th>
                <th className="px-3 py-2.5 text-right">Predicted ({report.horizon_days}H)</th>
                <th className="px-3 py-2.5 text-right">Forecast Range (80% CI)</th>
                <th className="px-3.5 py-2.5 text-right">Confidence</th>
              </tr>
            </thead>
            <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
              {skus.slice((page - 1) * pageSize, page * pageSize).map((s) => (
                <tr
                  key={s.variant_id}
                  onClick={() => openSKUDrawer(s)}
                  className={cn("cursor-pointer", isDark ? "hover:bg-slate-800/40" : "hover:bg-blue-50/40")}
                >
                  <td className="max-w-[260px] px-3.5 py-2.5">
                    <p className="font-mono font-bold text-[#007AFF]">{s.sku}</p>
                    <p className="truncate text-[11.5px] text-slate-500">{s.product_name}</p>
                  </td>
                  <td className="px-3 py-2.5 text-right font-semibold tabular-nums">
                    {s.total_observed_units} unit
                    {s.stockout_days_detected > 0 && (
                      <span className="block text-[10px] text-amber-600">
                        ({s.stockout_days_detected}h OOS dikecualikan)
                      </span>
                    )}
                  </td>
                  <td className="px-3 py-2.5 text-right font-semibold tabular-nums">
                    {s.forecast_daily_demand.toFixed(2)}/hr
                  </td>
                  <td className="px-3 py-2.5">
                    <span className="rounded bg-blue-500/10 px-2 py-0.5 font-mono text-[10.5px] font-semibold text-[#007AFF]">
                      {s.forecast_method}
                    </span>
                  </td>
                  <td className="px-3 py-2.5 text-right text-sm font-bold text-[#007AFF] tabular-nums">
                    {s.predicted_units.toLocaleString("id-ID")} unit
                  </td>
                  <td className="px-3 py-2.5 text-right text-slate-500 tabular-nums">
                    {s.lower_bound_units.toLocaleString("id-ID")} – {s.upper_bound_units.toLocaleString("id-ID")}
                  </td>
                  <td className="px-3.5 py-2.5 text-right font-semibold text-emerald-600 tabular-nums">
                    {s.confidence_pct.toFixed(0)}%
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <PaginationFooter
          page={page}
          totalItems={skus.length}
          pageSize={pageSize}
          onPageChange={setPage}
          isDark={isDark}
        />
      </div>
    </div>
  );
}

export function TotalDemandForecastView() {
  return (
    <DemandShell
      title="Total Demand Forecast"
      breadcrumb="Total Demand Forecast"
      description="Proyeksi kebutuhan stok 7, 14, 30, 60, dan 90 hari per SKU dengan pemilihan metode terbaik otomatis dan koreksi hari stockout."
    >
      <ForecastBody />
    </DemandShell>
  );
}
