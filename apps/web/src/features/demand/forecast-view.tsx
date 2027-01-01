"use client";

import { Info } from "lucide-react";
import { useState } from "react";
import { DemandShell, PaginationFooter, useDemandEngine } from "@/features/demand/demand-shell";
import { ForecastMethodDialog, methodName } from "@/features/demand/forecast-method-info";
import type { SKUDemandProfile } from "@/features/demand/types";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

function ForecastBody() {
  const { report, isDark, filter, setFilter, openSKUDrawer } = useDemandEngine();
  const { t, locale } = useLocale();
  const [page, setPage] = useState(1);
  // Method explanation: a SKU's method, or the general guide (null sku).
  const [methodInfo, setMethodInfo] = useState<{ sku: SKUDemandProfile | null } | null>(null);
  const pageSize = 20;
  const num = (n: number) => n.toLocaleString(locale === "en" ? "en-US" : "id-ID");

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
            "-mx-3.5 flex gap-1 overflow-x-auto border-y p-1 px-3.5 text-xs [scrollbar-width:none] sm:mx-0 sm:inline-flex sm:rounded-xl sm:border sm:px-1 [&::-webkit-scrollbar]:hidden",
            isDark ? "border-slate-800 bg-slate-900" : "border-slate-200 bg-white",
          )}
        >
          {[7, 14, 30, 60, 90].map((h) => (
            <button
              key={h}
              type="button"
              onClick={() => setFilter((f) => ({ ...f, horizonDays: h }))}
              className={cn(
                "shrink-0 rounded-lg px-3 py-2 font-bold whitespace-nowrap transition sm:py-1.5",
                filter.horizonDays === h ? "bg-[#007AFF] text-white" : "text-slate-500 hover:text-slate-900",
              )}
            >
              {t("Forecast {h} Hari", "{h}-Day Forecast", { h })}
            </button>
          ))}
        </div>

        <span className="text-xs text-slate-500">
          {t("Aktual {p} hari terakhir vs", "Actual over the last {p} days vs", { p: report.period_days })}{" "}
          <strong className="text-[#007AFF]">{t("prediksi {h} hari ke depan", "forecast for the next {h} days", { h: report.horizon_days })}</strong>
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
          <h3 className="text-sm font-bold">{t("Sumber Permintaan & Kecepatan Jual Harian", "Demand Sources & Daily Velocity")}</h3>
          <p className="text-xs text-slate-500">{t("Setiap unit hanya dihitung sekali", "Each unit is counted once")}</p>
        </div>
        <div className="stack-table">
        <table className="w-full text-left text-xs">
          <thead
            className={cn(
              "border-b text-[11px] uppercase",
              isDark ? "border-slate-800 bg-slate-950/60 text-slate-400" : "border-slate-200 bg-slate-50 text-slate-500",
            )}
          >
            <tr>
              <th className="px-4 py-2">{t("Sumber", "Source")}</th>
              <th className="px-4 py-2 text-right">{t("Unit ({p} hari)", "Units ({p} days)", { p: report.period_days })}</th>
              <th className="px-4 py-2 text-right">{t("Unit/Hari", "Units/Day")}</th>
              <th className="px-4 py-2 text-right">{t("Porsi", "Share")}</th>
            </tr>
          </thead>
          <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
            {[
              { name: t("Penjualan organik", "Organic sales"), u: orgU },
              { name: t("Penjualan iklan", "Paid ads sales"), u: paidU },
              { name: t("Affiliate / live / kampanye", "Affiliate / live / campaign"), u: othU },
              { name: t("Tanpa sumber", "Unattributed sales"), u: unattrU },
            ].map((r) => (
              <tr key={r.name}>
                <td className="px-4 py-2 font-medium">{r.name}</td>
                <td className="px-4 py-2 text-right font-semibold tabular-nums">{num(r.u)}</td>
                <td className="px-4 py-2 text-right tabular-nums">{(r.u / days).toFixed(2)}</td>
                <td className="px-4 py-2 text-right tabular-nums">
                  {totU > 0 ? ((r.u / totU) * 100).toFixed(1) : "0.0"}%
                </td>
              </tr>
            ))}
            <tr className={cn("font-bold", isDark ? "bg-slate-950/70" : "bg-blue-50/50")}>
              <td className="px-4 py-2.5 text-[#007AFF]">{t("Total permintaan", "Total demand")}</td>
              <td className="px-4 py-2.5 text-right text-[#007AFF] tabular-nums">{num(totU)}</td>
              <td className="px-4 py-2.5 text-right text-[#007AFF] tabular-nums">{(totU / days).toFixed(2)}</td>
              <td className="px-4 py-2.5 text-right text-[#007AFF]">100.0%</td>
            </tr>
          </tbody>
        </table>
        </div>
      </div>

      {/* Per-SKU Total Demand Forecast Table */}
      <div
        className={cn(
          "overflow-hidden rounded-2xl border",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
        )}
      >
        <div className="border-b px-4 py-3" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
          <div className="flex items-start justify-between gap-3">
            <div className="min-w-0">
              <h3 className="text-sm font-bold">{t("Prediksi per SKU ({h} Hari ke Depan)", "Forecast per SKU (Next {h} Days)", { h: report.horizon_days })}</h3>
              <p className="text-xs text-slate-500">
                {t(
                  "Metode dipilih otomatis per SKU. Ketuk nama metode untuk melihat penjelasannya.",
                  "The method is picked per SKU automatically. Tap a method name to see how it works.",
                )}
              </p>
            </div>
            <button
              type="button"
              onClick={() => setMethodInfo({ sku: null })}
              className="inline-flex shrink-0 items-center gap-1 rounded-lg bg-blue-500/10 px-2.5 py-1.5 text-[11.5px] font-semibold text-[#007AFF] hover:bg-blue-500/15"
            >
              <Info className="h-3.5 w-3.5" />
              {t("Tentang metode", "About methods")}
            </button>
          </div>
        </div>
        <div className="stack-table overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead
              className={cn(
                "border-b text-[11px] uppercase",
                isDark ? "border-slate-800 bg-slate-950/60 text-slate-400" : "border-slate-200 bg-slate-50 text-slate-500",
              )}
            >
              <tr>
                <th className="px-3.5 py-2.5">{t("SKU & Produk", "SKU & Product")}</th>
                <th className="px-3 py-2.5 text-right">{t("Aktual ({p} hari)", "Actual ({p} days)", { p: report.period_days })}</th>
                <th className="px-3 py-2.5 text-right">{t("Prediksi/Hari", "Forecast/Day")}</th>
                <th className="px-3 py-2.5">
                  <button
                    type="button"
                    onClick={() => setMethodInfo({ sku: null })}
                    className="inline-flex items-center gap-1 uppercase hover:text-[#007AFF]"
                  >
                    {t("Metode Forecast", "Forecast Method")} <Info className="h-3.5 w-3.5" />
                  </button>
                </th>
                <th className="px-3 py-2.5 text-right">{t("Prediksi ({h} hari)", "Predicted ({h} days)", { h: report.horizon_days })}</th>
                <th className="px-3 py-2.5 text-right">{t("Rentang (80%)", "Range (80%)")}</th>
                <th className="px-3.5 py-2.5 text-right">{t("Keyakinan", "Confidence")}</th>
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
                    {t("{n} unit", "{n} units", { n: num(s.total_observed_units) })}
                    {s.stockout_days_detected > 0 && (
                      <span className="block text-[10px] text-amber-600">
                        {t("({n} hari stok habis dikecualikan)", "({n} out-of-stock days excluded)", { n: s.stockout_days_detected })}
                      </span>
                    )}
                  </td>
                  <td className="px-3 py-2.5 text-right font-semibold tabular-nums">
                    {t("{v}/hari", "{v}/day", { v: s.forecast_daily_demand.toFixed(2) })}
                  </td>
                  <td className="px-3 py-2.5">
                    <button
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation();
                        setMethodInfo({ sku: s });
                      }}
                      title={t("Lihat penjelasan metode", "See how this method works")}
                      className="inline-flex items-center gap-1 rounded-md bg-blue-500/10 px-2 py-1 text-left text-[11px] font-semibold text-[#007AFF] underline decoration-dotted underline-offset-2 hover:bg-blue-500/20"
                    >
                      {methodName(s.forecast_method, t)}
                      <Info className="h-3 w-3 shrink-0" />
                    </button>
                  </td>
                  <td className="px-3 py-2.5 text-right text-sm font-bold text-[#007AFF] tabular-nums">
                    {t("{n} unit", "{n} units", { n: num(s.predicted_units) })}
                  </td>
                  <td className="px-3 py-2.5 text-right text-slate-500 tabular-nums">
                    {num(s.lower_bound_units)} – {num(s.upper_bound_units)}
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

      <ForecastMethodDialog
        open={!!methodInfo}
        onClose={() => setMethodInfo(null)}
        sku={methodInfo?.sku}
        isDark={isDark}
      />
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
