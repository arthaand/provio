"use client";

import { ArrowDownRight, ArrowUpRight, Eye } from "lucide-react";
import { useState } from "react";
import {
  DemandKPIGrid,
  DemandShell,
  PaginationFooter,
  useDemandEngine,
} from "@/features/demand/demand-shell";
import { cn } from "@/lib/utils/format";

function OverviewBody() {
  const { report, isDark, openSKUDrawer } = useDemandEngine();
  const [page, setPage] = useState(1);
  const pageSize = 20;

  if (!report) return null;
  const trend = report.daily_trend ?? [];
  const maxUnits = Math.max(1, ...trend.map((d) => Math.max(d.total_units, d.forecast_units)));
  const skus = report.skus ?? [];
  const visible = skus.slice((page - 1) * pageSize, page * pageSize);

  return (
    <div className="space-y-4">
      {/* 10 KPI Cards */}
      <DemandKPIGrid kpis={report.kpis} isDark={isDark} />

      {/* Row 1 Charts: (1 & 2) Total Demand Trend + Organic vs Paid Ads, (4) Actual vs Forecasted */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <div
          className={cn(
            "rounded-2xl border p-4",
            isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
          )}
        >
          <div className="flex items-center justify-between">
            <div>
              <h3 className="text-sm font-bold">Total Demand Trend — Organic vs Paid Ads vs Unattributed</h3>
              <p className="text-[11.5px] text-slate-500">
                Unit permintaan terdeduplikasi harian (titik oranye menandai tanggal promo/payday)
              </p>
            </div>
            <div className="flex items-center gap-2 text-[11px]">
              <span className="inline-flex items-center gap-1 text-[#007AFF]">
                <span className="h-2 w-2 rounded-full bg-[#007AFF]" /> Organic
              </span>
              <span className="inline-flex items-center gap-1 text-emerald-500">
                <span className="h-2 w-2 rounded-full bg-emerald-500" /> Paid Ads
              </span>
              <span className="inline-flex items-center gap-1 text-slate-400">
                <span className="h-2 w-2 rounded-full bg-slate-400" /> Unattributed
              </span>
            </div>
          </div>

          <div className="mt-4 flex h-44 items-end gap-1 pt-2">
            {trend.map((pt) => {
              const totalH = Math.max(4, (pt.total_units / maxUnits) * 100);
              const orgPct = pt.total_units > 0 ? (pt.organic_units / pt.total_units) * 100 : 0;
              const paidPct = pt.total_units > 0 ? (pt.paid_ads_units / pt.total_units) * 100 : 0;
              const unattrPct = Math.max(0, 100 - orgPct - paidPct);
              return (
                <div
                  key={pt.date}
                  title={`${pt.date}: Total ${pt.total_units} unit (Organic ${pt.organic_units}, Paid Ads ${pt.paid_ads_units}, Unattributed ${pt.unattributed_units})`}
                  className="group relative flex h-full flex-1 flex-col items-center justify-end"
                >
                  {pt.is_promo_day && (
                    <span className="mb-0.5 h-1.5 w-1.5 rounded-full bg-amber-500" title="Periode Promo / Payday" />
                  )}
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
            <span>{trend[0]?.date}</span>
            <span>{trend[Math.floor(trend.length / 2)]?.date}</span>
            <span>{trend[trend.length - 1]?.date}</span>
          </div>
        </div>

        {/* Actual vs Forecasted Demand & Daily Sales Velocity */}
        <div
          className={cn(
            "rounded-2xl border p-4",
            isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
          )}
        >
          <div className="flex items-center justify-between">
            <div>
              <h3 className="text-sm font-bold">Actual Demand vs Forecasted Baseline & Daily Velocity</h3>
              <p className="text-[11.5px] text-slate-500">
                Perbandingan realisasi penjualan harian (batang biru) terhadap garis baseline forecast
              </p>
            </div>
            <span className="rounded-lg bg-blue-500/10 px-2 py-0.5 text-[11px] font-bold text-[#007AFF]">
              Accuracy {report.accuracy_overall.forecast_accuracy_pct.toFixed(1)}%
            </span>
          </div>

          <div className="mt-4 flex h-44 items-end gap-1 pt-2">
            {trend.map((pt) => {
              const actH = Math.max(3, (pt.total_units / maxUnits) * 100);
              const fcH = Math.max(3, (pt.forecast_units / maxUnits) * 100);
              return (
                <div
                  key={pt.date}
                  title={`${pt.date} · Actual: ${pt.total_units} unit · Forecast Baseline: ${pt.forecast_units} unit`}
                  className="relative flex h-full flex-1 items-end justify-center gap-0.5"
                >
                  <div style={{ height: `${actH}%` }} className="w-1/2 rounded-t bg-[#007AFF]" />
                  <div style={{ height: `${fcH}%` }} className="w-1/2 rounded-t bg-sky-300/80 dark:bg-sky-500/40" />
                </div>
              );
            })}
          </div>
          <div className="mt-1.5 flex justify-between text-[10.5px] text-slate-400">
            <span>Biru Tua: Actual Demand</span>
            <span>Biru Muda: Forecasted Demand</span>
          </div>
        </div>
      </div>

      {/* Row 2 Charts: Stock Coverage Distribution, Demand by Marketplace, Demand by Store */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
        <div
          className={cn(
            "rounded-2xl border p-4",
            isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
          )}
        >
          <h3 className="text-sm font-bold">Stock Coverage Distribution</h3>
          <p className="text-[11.5px] text-slate-500">Sebaran kecukupan stok SKU berdasarkan Forecast Daily Demand</p>
          <div className="mt-3 space-y-2.5">
            {report.coverage_distribution.map((b) => (
              <div key={b.key}>
                <div className="flex justify-between text-xs">
                  <span className="font-medium">{b.label}</span>
                  <span className="font-bold tabular-nums">
                    {b.sku_count} SKU ({b.share_pct.toFixed(1)}%)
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

        <div
          className={cn(
            "rounded-2xl border p-4",
            isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
          )}
        >
          <h3 className="text-sm font-bold">Demand by Marketplace</h3>
          <p className="text-[11.5px] text-slate-500">Kontribusi unit & kecepatan jual per kanal penjualan</p>
          <div className="mt-3 space-y-2.5">
            {report.by_marketplace.length === 0 ? (
              <p className="text-xs text-slate-400">Belum ada transaksi pada periode ini.</p>
            ) : (
              report.by_marketplace.map((m) => (
                <div key={m.key}>
                  <div className="flex justify-between text-xs">
                    <span className="font-semibold">{m.label}</span>
                    <span className="tabular-nums">
                      <strong>{m.total_units.toLocaleString("id-ID")}</strong> unit · {m.daily_velocity}/hr ({m.share_pct}%)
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

        <div
          className={cn(
            "rounded-2xl border p-4",
            isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
          )}
        >
          <h3 className="text-sm font-bold">Demand by Store</h3>
          <p className="text-[11.5px] text-slate-500">Distribusi permintaan lintas toko aktif</p>
          <div className="mt-3 space-y-2.5">
            {report.by_store.length === 0 ? (
              <p className="text-xs text-slate-400">Belum ada transaksi toko pada periode ini.</p>
            ) : (
              report.by_store.slice(0, 6).map((st) => (
                <div key={st.key}>
                  <div className="flex justify-between text-xs">
                    <span className="truncate font-semibold">{st.label}</span>
                    <span className="shrink-0 tabular-nums">
                      <strong>{st.total_units.toLocaleString("id-ID")}</strong> unit ({st.share_pct}%)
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

      {/* Row 3: Top Increasing & Top Decreasing Demand Products */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <div
          className={cn(
            "rounded-2xl border p-4",
            isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
          )}
        >
          <h3 className="inline-flex items-center gap-1.5 text-sm font-bold text-emerald-600">
            <ArrowUpRight className="h-4 w-4" /> Top Increasing Demand Products
          </h3>
          <div className="mt-2.5 divide-y text-xs" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
            {report.top_increasing.slice(0, 5).map((s) => (
              <div
                key={s.variant_id}
                onClick={() => openSKUDrawer(s)}
                className="flex cursor-pointer items-center justify-between py-2 hover:opacity-80"
              >
                <div className="min-w-0 pr-3">
                  <p className="truncate font-semibold">{s.product_name}</p>
                  <p className="font-mono text-[11px] text-slate-400">
                    {s.sku} · Cov {s.stock_coverage_days.toFixed(1)}h
                  </p>
                </div>
                <div className="text-right tabular-nums">
                  <p className="font-bold text-emerald-600">+{s.demand_growth_pct.toFixed(1)}%</p>
                  <p className="text-[11px] text-slate-400">
                    {s.prev_period_units} → {s.total_observed_units} unit
                  </p>
                </div>
              </div>
            ))}
          </div>
        </div>

        <div
          className={cn(
            "rounded-2xl border p-4",
            isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
          )}
        >
          <h3 className="inline-flex items-center gap-1.5 text-sm font-bold text-rose-500">
            <ArrowDownRight className="h-4 w-4" /> Top Decreasing Demand Products
          </h3>
          <div className="mt-2.5 divide-y text-xs" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
            {report.top_decreasing.slice(0, 5).map((s) => (
              <div
                key={s.variant_id}
                onClick={() => openSKUDrawer(s)}
                className="flex cursor-pointer items-center justify-between py-2 hover:opacity-80"
              >
                <div className="min-w-0 pr-3">
                  <p className="truncate font-semibold">{s.product_name}</p>
                  <p className="font-mono text-[11px] text-slate-400">
                    {s.sku} · Avail {s.available_stock} unit
                  </p>
                </div>
                <div className="text-right tabular-nums">
                  <p className="font-bold text-rose-500">{s.demand_growth_pct.toFixed(1)}%</p>
                  <p className="text-[11px] text-slate-400">
                    {s.prev_period_units} → {s.total_observed_units} unit
                  </p>
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>

      {/* Unified SKU Demand & Replenishment Planning Matrix */}
      <div
        className={cn(
          "overflow-hidden rounded-2xl border",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
        )}
      >
        <div className="border-b px-4 py-3" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
          <h3 className="text-sm font-bold">SKU Demand & Inventory Planning Summary</h3>
          <p className="text-xs text-slate-500">
            Klik baris SKU untuk membuka proyeksi 7/14/30/60/90 hari, rumus Safety Stock, dan kirim ke PROViO Procure.
          </p>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead
              className={cn(
                "border-b text-[11px] uppercase tracking-wider",
                isDark ? "border-slate-800 bg-slate-950/60 text-slate-400" : "border-slate-200 bg-slate-50 text-slate-500",
              )}
            >
              <tr>
                <th className="px-3.5 py-2.5">SKU & Produk</th>
                <th className="px-3 py-2.5 text-right">Organic / Paid / Unattr</th>
                <th className="px-3 py-2.5 text-right">Daily Velocity</th>
                <th className="px-3 py-2.5 text-right">Forecast ({report.horizon_days}H)</th>
                <th className="px-3 py-2.5 text-right">Available Stock</th>
                <th className="px-3 py-2.5 text-right">Stock Coverage</th>
                <th className="px-3 py-2.5 text-right">Reorder Pt / Safety</th>
                <th className="px-3.5 py-2.5 text-right">Replenishment</th>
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
                    {s.observed_daily_demand.toFixed(2)}/hr
                  </td>
                  <td className="px-3 py-2.5 text-right font-bold text-[#007AFF] tabular-nums">
                    {s.predicted_units.toLocaleString("id-ID")} unit
                  </td>
                  <td className="px-3 py-2.5 text-right font-bold tabular-nums">
                    {s.available_stock.toLocaleString("id-ID")}
                    {s.incoming_stock > 0 && (
                      <span className="block text-[10.5px] font-normal text-emerald-600">
                        +{s.incoming_stock} incoming
                      </span>
                    )}
                  </td>
                  <td className="px-3 py-2.5 text-right tabular-nums">
                    <span
                      className={cn(
                        "rounded-full px-2 py-0.5 text-[10.5px] font-bold",
                        s.coverage_status === "OUT_OF_STOCK" || s.coverage_status === "CRITICAL"
                          ? "bg-rose-500/15 text-rose-600"
                          : s.coverage_status === "LOW"
                            ? "bg-amber-500/15 text-amber-600"
                            : "bg-emerald-500/15 text-emerald-600",
                      )}
                    >
                      {s.stock_coverage_days.toFixed(1)}h · {s.coverage_status}
                    </span>
                  </td>
                  <td className="px-3 py-2.5 text-right tabular-nums">
                    {s.calculated_reorder_point} / <span className="text-slate-400">{s.recommended_safety_stock}</span>
                  </td>
                  <td className="px-3.5 py-2.5 text-right tabular-nums">
                    {s.replenishment_needed ? (
                      <span className="inline-flex items-center gap-1 font-bold text-[#007AFF]">
                        +{s.recommended_order_qty} unit <Eye className="h-3.5 w-3.5" />
                      </span>
                    ) : (
                      <span className="text-emerald-600 font-medium">Aman</span>
                    )}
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
