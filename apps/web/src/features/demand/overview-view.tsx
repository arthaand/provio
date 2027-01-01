"use client";

import { ArrowDownRight, ArrowUpRight, ChevronRight, Eye } from "lucide-react";
import { useState } from "react";
import {
  DemandKPIGrid,
  DemandShell,
  PaginationFooter,
  useDemandEngine,
} from "@/features/demand/demand-shell";
import type { SKUDemandProfile } from "@/features/demand/types";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

function shortDate(iso: string | undefined, locale: string): string {
  if (!iso) return "";
  const d = new Date(`${iso.slice(0, 10)}T00:00:00`);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleDateString(locale === "en" ? "en-GB" : "id-ID", { day: "numeric", month: "short" });
}

function coverageTone(status: string): string {
  return status === "OUT_OF_STOCK" || status === "CRITICAL"
    ? "bg-rose-500/15 text-rose-600"
    : status === "LOW"
      ? "bg-amber-500/15 text-amber-600"
      : "bg-emerald-500/15 text-emerald-600";
}

function OverviewBody() {
  const { report, isDark, openSKUDrawer } = useDemandEngine();
  const { t, locale } = useLocale();
  const [page, setPage] = useState(1);
  const pageSize = 20;

  if (!report) return null;
  const trend = report.daily_trend ?? [];
  const maxUnits = Math.max(1, ...trend.map((d) => Math.max(d.total_units, d.forecast_units)));
  const skus = report.skus ?? [];
  const visible = skus.slice((page - 1) * pageSize, page * pageSize);
  const num = (n: number) => n.toLocaleString(locale === "en" ? "en-US" : "id-ID");

  const card = cn(
    "rounded-2xl border p-3.5 sm:p-4",
    isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
  );
  const sub = "mt-0.5 text-[11.5px] leading-snug text-slate-500";

  function moverRow(s: SKUDemandProfile, up: boolean) {
    return (
      <button
        key={s.variant_id}
        type="button"
        onClick={() => openSKUDrawer(s)}
        className="flex w-full items-center justify-between gap-3 py-2.5 text-left hover:opacity-80"
      >
        <div className="min-w-0">
          <p className="truncate text-[12.5px] font-semibold">{s.product_name}</p>
          <p className="truncate font-mono text-[11px] text-slate-400">
            {s.sku} ·{" "}
            {up
              ? t("cakupan {n} hari", "covers {n} days", { n: s.stock_coverage_days.toFixed(1) })
              : t("tersedia {n}", "available {n}", { n: num(s.available_stock) })}
          </p>
        </div>
        <div className="shrink-0 text-right tabular-nums">
          <p className={cn("text-[13px] font-bold", up ? "text-emerald-600" : "text-rose-500")}>
            {up ? "+" : ""}
            {s.demand_growth_pct.toFixed(1)}%
          </p>
          <p className="text-[11px] text-slate-400">
            {num(s.prev_period_units)} → {num(s.total_observed_units)}
          </p>
        </div>
      </button>
    );
  }

  return (
    <div className="space-y-3 sm:space-y-4">
      <DemandKPIGrid kpis={report.kpis} isDark={isDark} />

      {/* Demand trend (organic / paid / unattributed) and actual vs forecast */}
      <div className="grid grid-cols-1 gap-3 sm:gap-4 lg:grid-cols-2">
        <div className={card}>
          <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
            <div className="min-w-0">
              <h3 className="text-[13.5px] font-bold sm:text-sm">{t("Tren Permintaan", "Demand Trend")}</h3>
              <p className={sub}>
                {t(
                  "Unit harian tanpa duplikasi. Titik oranye: hari promo/gajian.",
                  "Deduplicated daily units. Orange dot: promo/payday.",
                )}
              </p>
            </div>
            <div className="flex shrink-0 flex-wrap items-center gap-x-2.5 gap-y-1 text-[11px]">
              <span className="inline-flex items-center gap-1 text-[#007AFF]">
                <span className="h-2 w-2 rounded-full bg-[#007AFF]" /> {t("Organik", "Organic")}
              </span>
              <span className="inline-flex items-center gap-1 text-emerald-500">
                <span className="h-2 w-2 rounded-full bg-emerald-500" /> {t("Iklan", "Paid ads")}
              </span>
              <span className="inline-flex items-center gap-1 text-slate-400">
                <span className="h-2 w-2 rounded-full bg-slate-400" /> {t("Lainnya", "Unattributed")}
              </span>
            </div>
          </div>

          <div className="mt-3 flex h-36 items-end gap-[3px] pt-2 sm:mt-4 sm:h-44 sm:gap-1">
            {trend.map((pt) => {
              const totalH = Math.max(4, (pt.total_units / maxUnits) * 100);
              const orgPct = pt.total_units > 0 ? (pt.organic_units / pt.total_units) * 100 : 0;
              const paidPct = pt.total_units > 0 ? (pt.paid_ads_units / pt.total_units) * 100 : 0;
              const unattrPct = Math.max(0, 100 - orgPct - paidPct);
              return (
                <div
                  key={pt.date}
                  title={t(
                    "{d}: {n} unit (organik {o}, iklan {p}, lainnya {u})",
                    "{d}: {n} units (organic {o}, paid {p}, unattributed {u})",
                    { d: pt.date, n: pt.total_units, o: pt.organic_units, p: pt.paid_ads_units, u: pt.unattributed_units },
                  )}
                  className="group relative flex h-full flex-1 flex-col items-center justify-end"
                >
                  {pt.is_promo_day && <span className="mb-0.5 h-1.5 w-1.5 rounded-full bg-amber-500" />}
                  <div className="flex w-full max-w-[18px] flex-col overflow-hidden rounded-t" style={{ height: `${totalH}%` }}>
                    <div style={{ height: `${unattrPct}%` }} className="bg-slate-400/70" />
                    <div style={{ height: `${paidPct}%` }} className="bg-emerald-500" />
                    <div style={{ height: `${orgPct}%` }} className="bg-[#007AFF]" />
                  </div>
                </div>
              );
            })}
          </div>
          <div className="mt-1.5 flex justify-between text-[10.5px] text-slate-400">
            <span>{shortDate(trend[0]?.date, locale)}</span>
            <span>{shortDate(trend[Math.floor(trend.length / 2)]?.date, locale)}</span>
            <span>{shortDate(trend[trend.length - 1]?.date, locale)}</span>
          </div>
        </div>

        <div className={card}>
          <div className="flex items-start justify-between gap-2">
            <div className="min-w-0">
              <h3 className="text-[13.5px] font-bold sm:text-sm">{t("Aktual vs Prediksi", "Actual vs Forecast")}</h3>
              <p className={sub}>{t("Penjualan harian dibanding baseline prediksi", "Daily sales against the forecast baseline")}</p>
            </div>
            <span className="shrink-0 rounded-lg bg-blue-500/10 px-2 py-0.5 text-[11px] font-bold whitespace-nowrap text-[#007AFF]">
              {t("Akurasi {n}%", "Accuracy {n}%", { n: report.accuracy_overall.forecast_accuracy_pct.toFixed(1) })}
            </span>
          </div>

          <div className="mt-3 flex h-36 items-end gap-[3px] pt-2 sm:mt-4 sm:h-44 sm:gap-1">
            {trend.map((pt) => {
              const actH = Math.max(3, (pt.total_units / maxUnits) * 100);
              const fcH = Math.max(3, (pt.forecast_units / maxUnits) * 100);
              return (
                <div
                  key={pt.date}
                  title={t("{d} · aktual {a} · prediksi {f}", "{d} · actual {a} · forecast {f}", {
                    d: pt.date,
                    a: pt.total_units,
                    f: pt.forecast_units,
                  })}
                  className="relative flex h-full flex-1 items-end justify-center gap-px sm:gap-0.5"
                >
                  <div style={{ height: `${actH}%` }} className="w-1/2 rounded-t bg-[#007AFF]" />
                  <div style={{ height: `${fcH}%` }} className="w-1/2 rounded-t bg-sky-300/80 dark:bg-sky-500/40" />
                </div>
              );
            })}
          </div>
          <div className="mt-1.5 flex items-center justify-center gap-4 text-[11px] text-slate-400">
            <span className="inline-flex items-center gap-1">
              <span className="h-2 w-2 rounded-sm bg-[#007AFF]" /> {t("Aktual", "Actual")}
            </span>
            <span className="inline-flex items-center gap-1">
              <span className="h-2 w-2 rounded-sm bg-sky-300" /> {t("Prediksi", "Forecast")}
            </span>
          </div>
        </div>
      </div>

      {/* Coverage distribution, demand by marketplace, demand by store */}
      <div className="grid grid-cols-1 gap-3 sm:gap-4 lg:grid-cols-3">
        <div className={card}>
          <h3 className="text-[13.5px] font-bold sm:text-sm">{t("Sebaran Cakupan Stok", "Stock Coverage")}</h3>
          <p className={sub}>{t("Berapa hari stok cukup menurut prediksi", "How many days stock lasts by the forecast")}</p>
          <div className="mt-3 space-y-2.5">
            {report.coverage_distribution.map((b) => (
              <div key={b.key}>
                <div className="flex justify-between gap-2 text-xs">
                  <span className="truncate font-medium">{b.label}</span>
                  <span className="shrink-0 font-bold tabular-nums">
                    {num(b.sku_count)} <span className="font-normal text-slate-400">({b.share_pct.toFixed(0)}%)</span>
                  </span>
                </div>
                <div className="mt-1 h-2 overflow-hidden rounded-full bg-slate-200 dark:bg-slate-800">
                  <div
                    style={{ width: `${Math.min(100, b.share_pct)}%` }}
                    className={cn(
                      "h-full rounded-full",
                      b.key === "OUT_OF_STOCK" || b.key === "CRITICAL"
                        ? "bg-rose-500"
                        : b.key === "LOW"
                          ? "bg-amber-500"
                          : b.key === "HEALTHY"
                            ? "bg-emerald-500"
                            : "bg-indigo-500",
                    )}
                  />
                </div>
              </div>
            ))}
          </div>
        </div>

        <div className={card}>
          <h3 className="text-[13.5px] font-bold sm:text-sm">{t("Permintaan per Marketplace", "Demand by Marketplace")}</h3>
          <p className={sub}>{t("Unit dan kecepatan jual per channel", "Units and sales velocity per channel")}</p>
          <div className="mt-3 space-y-2.5">
            {report.by_marketplace.length === 0 ? (
              <p className="text-xs text-slate-400">{t("Belum ada transaksi pada periode ini.", "No transactions in this period.")}</p>
            ) : (
              report.by_marketplace.map((m) => (
                <div key={m.key}>
                  <div className="flex justify-between gap-2 text-xs">
                    <span className="truncate font-semibold">{m.label}</span>
                    <span className="shrink-0 tabular-nums">
                      <strong>{num(m.total_units)}</strong>{" "}
                      <span className="text-slate-400">
                        · {t("{v}/hari", "{v}/day", { v: m.daily_velocity })} ({m.share_pct}%)
                      </span>
                    </span>
                  </div>
                  <div className="mt-1 h-2 overflow-hidden rounded-full bg-slate-200 dark:bg-slate-800">
                    <div style={{ width: `${Math.min(100, m.share_pct)}%` }} className="h-full rounded-full bg-[#007AFF]" />
                  </div>
                </div>
              ))
            )}
          </div>
        </div>

        <div className={card}>
          <h3 className="text-[13.5px] font-bold sm:text-sm">{t("Permintaan per Toko", "Demand by Store")}</h3>
          <p className={sub}>{t("Sebaran permintaan antar toko aktif", "Demand across active stores")}</p>
          <div className="mt-3 space-y-2.5">
            {report.by_store.length === 0 ? (
              <p className="text-xs text-slate-400">{t("Belum ada transaksi toko pada periode ini.", "No store transactions in this period.")}</p>
            ) : (
              report.by_store.slice(0, 6).map((st) => (
                <div key={st.key}>
                  <div className="flex justify-between gap-2 text-xs">
                    <span className="truncate font-semibold">{st.label}</span>
                    <span className="shrink-0 tabular-nums">
                      <strong>{num(st.total_units)}</strong> <span className="text-slate-400">({st.share_pct}%)</span>
                    </span>
                  </div>
                  <div className="mt-1 h-2 overflow-hidden rounded-full bg-slate-200 dark:bg-slate-800">
                    <div style={{ width: `${Math.min(100, st.share_pct)}%` }} className="h-full rounded-full bg-emerald-500" />
                  </div>
                </div>
              ))
            )}
          </div>
        </div>
      </div>

      {/* Fastest growing and shrinking demand */}
      <div className="grid grid-cols-1 gap-3 sm:gap-4 lg:grid-cols-2">
        <div className={card}>
          <h3 className="inline-flex items-center gap-1.5 text-[13.5px] font-bold text-emerald-600 sm:text-sm">
            <ArrowUpRight className="h-4 w-4" /> {t("Permintaan Naik Tertinggi", "Fastest Growing Demand")}
          </h3>
          <div className={cn("mt-1 divide-y", isDark ? "divide-slate-800" : "divide-slate-100")}>
            {report.top_increasing.length === 0 ? (
              <p className="py-3 text-xs text-slate-400">{t("Belum ada data.", "No data yet.")}</p>
            ) : (
              report.top_increasing.slice(0, 5).map((s) => moverRow(s, true))
            )}
          </div>
        </div>

        <div className={card}>
          <h3 className="inline-flex items-center gap-1.5 text-[13.5px] font-bold text-rose-500 sm:text-sm">
            <ArrowDownRight className="h-4 w-4" /> {t("Permintaan Turun Tertinggi", "Fastest Falling Demand")}
          </h3>
          <div className={cn("mt-1 divide-y", isDark ? "divide-slate-800" : "divide-slate-100")}>
            {report.top_decreasing.length === 0 ? (
              <p className="py-3 text-xs text-slate-400">{t("Belum ada data.", "No data yet.")}</p>
            ) : (
              report.top_decreasing.slice(0, 5).map((s) => moverRow(s, false))
            )}
          </div>
        </div>
      </div>

      {/* SKU demand & replenishment summary */}
      <div
        className={cn(
          "overflow-hidden rounded-2xl border",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
        )}
      >
        <div className="border-b px-3.5 py-3 sm:px-4" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
          <h3 className="text-[13.5px] font-bold sm:text-sm">{t("Ringkasan Permintaan & Stok per SKU", "SKU Demand & Stock Summary")}</h3>
          <p className={sub}>
            {t(
              "Ketuk SKU untuk melihat proyeksi 7–90 hari, stok pengaman, dan kirim ke PROViO Procure.",
              "Tap a SKU for its 7–90 day projection, safety stock, and to send it to PROViO Procure.",
            )}
          </p>
        </div>

        {/* Phones: a compact card per SKU. */}
        <ul className={cn("space-y-2 p-2.5 md:hidden", isDark ? "bg-slate-950/30" : "bg-slate-50/60")}>
          {visible.map((s) => (
            <li key={s.variant_id}>
              <button
                type="button"
                onClick={() => openSKUDrawer(s)}
                className={cn(
                  "w-full rounded-xl border p-3 text-left transition active:scale-[0.99]",
                  isDark ? "border-slate-800 bg-slate-900" : "border-slate-200 bg-white",
                )}
              >
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <p className="line-clamp-2 text-[13px] leading-snug font-semibold">{s.product_name}</p>
                    <p className="mt-0.5 truncate font-mono text-[11px] font-bold text-[#007AFF]">{s.sku}</p>
                  </div>
                  <span className={cn("shrink-0 rounded-full px-2 py-0.5 text-[10.5px] font-bold whitespace-nowrap", coverageTone(s.coverage_status))}>
                    {t("{n} hari", "{n} days", { n: s.stock_coverage_days.toFixed(1) })}
                  </span>
                </div>
                <div
                  className={cn(
                    "mt-2.5 grid grid-cols-3 overflow-hidden rounded-lg border text-center",
                    isDark ? "border-slate-800" : "border-slate-100",
                  )}
                >
                  <div className="px-1 py-1.5">
                    <p className="text-[14px] leading-tight font-bold tabular-nums">{s.observed_daily_demand.toFixed(1)}</p>
                    <p className="text-[10px] text-slate-400">{t("terjual/hari", "sold/day")}</p>
                  </div>
                  <div className={cn("border-x px-1 py-1.5", isDark ? "border-slate-800 bg-sky-500/5" : "border-slate-100 bg-blue-50/50")}>
                    <p className="text-[14px] leading-tight font-bold text-[#007AFF] tabular-nums">{num(s.predicted_units)}</p>
                    <p className="text-[10px] text-slate-400">{t("prediksi {h}h", "forecast {h}d", { h: report.horizon_days })}</p>
                  </div>
                  <div className="px-1 py-1.5">
                    <p className="text-[14px] leading-tight font-bold tabular-nums">{num(s.available_stock)}</p>
                    <p className="text-[10px] text-slate-400">
                      {s.incoming_stock > 0 ? t("+{n} masuk", "+{n} incoming", { n: num(s.incoming_stock) }) : t("tersedia", "available")}
                    </p>
                  </div>
                </div>
                <div className="mt-2 flex items-center justify-between gap-2 text-[11.5px]">
                  {s.replenishment_needed ? (
                    <span className="font-bold text-[#007AFF]">
                      {t("Pesan ulang +{n} unit", "Reorder +{n} units", { n: num(s.recommended_order_qty) })}
                    </span>
                  ) : (
                    <span className="font-semibold text-emerald-600">{t("Stok aman", "Stock is fine")}</span>
                  )}
                  <span className="inline-flex items-center gap-0.5 text-slate-400">
                    ROP {num(s.calculated_reorder_point)}
                    <ChevronRight className="h-3.5 w-3.5" />
                  </span>
                </div>
              </button>
            </li>
          ))}
        </ul>

        <div className="hidden overflow-x-auto md:block">
          <table className="w-full text-left text-xs">
            <thead
              className={cn(
                "border-b text-[11px] uppercase tracking-wider",
                isDark ? "border-slate-800 bg-slate-950/60 text-slate-400" : "border-slate-200 bg-slate-50 text-slate-500",
              )}
            >
              <tr>
                <th className="px-3.5 py-2.5">{t("SKU & Produk", "SKU & Product")}</th>
                <th className="px-3 py-2.5 text-right">{t("Organik / Iklan / Lainnya", "Organic / Paid / Unattr.")}</th>
                <th className="px-3 py-2.5 text-right">{t("Terjual/Hari", "Daily Velocity")}</th>
                <th className="px-3 py-2.5 text-right">{t("Prediksi ({h}H)", "Forecast ({h}D)", { h: report.horizon_days })}</th>
                <th className="px-3 py-2.5 text-right">{t("Stok Tersedia", "Available Stock")}</th>
                <th className="px-3 py-2.5 text-right">{t("Cakupan Stok", "Stock Coverage")}</th>
                <th className="px-3 py-2.5 text-right">ROP / Safety</th>
                <th className="px-3.5 py-2.5 text-right">{t("Pesan Ulang", "Replenishment")}</th>
              </tr>
            </thead>
            <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
              {visible.map((s) => (
                <tr
                  key={s.variant_id}
                  onClick={() => openSKUDrawer(s)}
                  className={cn("cursor-pointer transition", isDark ? "hover:bg-slate-800/50" : "hover:bg-blue-50/40")}
                >
                  <td className="max-w-[260px] px-3.5 py-2.5">
                    <p className="font-mono font-bold text-[#007AFF]">{s.sku}</p>
                    <p className="truncate text-[11.5px] text-slate-500">{s.product_name}</p>
                  </td>
                  <td className="px-3 py-2.5 text-right tabular-nums">
                    <strong>{s.organic_units}</strong> / <span className="text-emerald-600">{s.paid_ads_units}</span> /{" "}
                    <span className="text-slate-400">{s.unattributed_units}</span>
                  </td>
                  <td className="px-3 py-2.5 text-right font-semibold tabular-nums">
                    {t("{v}/hari", "{v}/day", { v: s.observed_daily_demand.toFixed(2) })}
                  </td>
                  <td className="px-3 py-2.5 text-right font-bold text-[#007AFF] tabular-nums">
                    {t("{n} unit", "{n} units", { n: num(s.predicted_units) })}
                  </td>
                  <td className="px-3 py-2.5 text-right font-bold tabular-nums">
                    {num(s.available_stock)}
                    {s.incoming_stock > 0 && (
                      <span className="block text-[10.5px] font-normal text-emerald-600">
                        {t("+{n} masuk", "+{n} incoming", { n: num(s.incoming_stock) })}
                      </span>
                    )}
                  </td>
                  <td className="px-3 py-2.5 text-right tabular-nums">
                    <span className={cn("rounded-full px-2 py-0.5 text-[10.5px] font-bold", coverageTone(s.coverage_status))}>
                      {t("{n} hari", "{n} days", { n: s.stock_coverage_days.toFixed(1) })} · {s.coverage_status}
                    </span>
                  </td>
                  <td className="px-3 py-2.5 text-right tabular-nums">
                    {s.calculated_reorder_point} / <span className="text-slate-400">{s.recommended_safety_stock}</span>
                  </td>
                  <td className="px-3.5 py-2.5 text-right tabular-nums">
                    {s.replenishment_needed ? (
                      <span className="inline-flex items-center gap-1 font-bold text-[#007AFF]">
                        {t("+{n} unit", "+{n} units", { n: num(s.recommended_order_qty) })} <Eye className="h-3.5 w-3.5" />
                      </span>
                    ) : (
                      <span className="font-medium text-emerald-600">{t("Aman", "Fine")}</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <PaginationFooter page={page} totalItems={skus.length} pageSize={pageSize} onPageChange={setPage} isDark={isDark} />
      </div>
    </div>
  );
}

export function DemandOverviewView() {
  return (
    <DemandShell
      title="Demand Overview"
      breadcrumb="Demand Overview"
      description="Pusat kendali permintaan pasar & kebutuhan stok lintas marketplace, store, produk, SKU, dan warehouse."
    >
      <OverviewBody />
    </DemandShell>
  );
}
