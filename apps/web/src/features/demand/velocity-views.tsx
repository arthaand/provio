"use client";

import { useState } from "react";
import { DemandShell, PaginationFooter, useDemandEngine } from "@/features/demand/demand-shell";
import { fmtIDR } from "@/features/demand/types";
import { cn } from "@/lib/utils/format";

function OrganicBody() {
  const { report, isDark, openSKUDrawer } = useDemandEngine();
  const [page, setPage] = useState(1);
  const pageSize = 20;

  if (!report) return null;
  const skus = [...(report.skus ?? [])].sort((a, b) => b.organic_units - a.organic_units);
  const totOrders = skus.reduce((s, r) => s + r.organic_orders, 0);
  const totUnits = skus.reduce((s, r) => s + r.organic_units, 0);
  const totRev = skus.reduce((s, r) => s + r.organic_revenue, 0);
  const orgVel = report.period_days > 0 ? totUnits / report.period_days : 0;
  const visible = skus.slice((page - 1) * pageSize, page * pageSize);

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {[
          { label: "Organic Orders", val: totOrders.toLocaleString("id-ID") },
          { label: "Organic Units Sold", val: `${totUnits.toLocaleString("id-ID")} unit` },
          { label: "Organic Revenue", val: fmtIDR(totRev) },
          { label: "Organic Sales Velocity", val: `${orgVel.toFixed(2)} unit/hari` },
        ].map((k) => (
          <div
            key={k.label}
            className={cn(
              "rounded-2xl border p-4",
              isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
            )}
          >
            <p className="text-xs text-slate-400">{k.label}</p>
            <p className="mt-1 text-xl font-bold text-[#007AFF] tabular-nums">{k.val}</p>
          </div>
        ))}
      </div>

      <div
        className={cn(
          "overflow-hidden rounded-2xl border",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
        )}
      >
        <div className="border-b px-4 py-3" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
          <h3 className="text-sm font-bold">Organic Sales Velocity per SKU ({report.analysis_period})</h3>
          <p className="text-xs text-slate-500">Rumus: Organic Units Sold ÷ Number of Days ({report.period_days} hari)</p>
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
                <th className="px-3.5 py-2.5">SKU & Produk</th>
                <th className="px-3 py-2.5">Store & Kategori</th>
                <th className="px-3 py-2.5 text-right">Organic Orders</th>
                <th className="px-3 py-2.5 text-right">Organic Units</th>
                <th className="px-3 py-2.5 text-right">Organic Revenue</th>
                <th className="px-3 py-2.5 text-right">Organic Velocity</th>
                <th className="px-3.5 py-2.5 text-right">Organic Growth</th>
              </tr>
            </thead>
            <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
              {visible.map((s) => (
                <tr
                  key={s.variant_id}
                  onClick={() => openSKUDrawer(s)}
                  className={cn("cursor-pointer", isDark ? "hover:bg-slate-800/50" : "hover:bg-blue-50/40")}
                >
                  <td className="max-w-[260px] px-3.5 py-2.5">
                    <p className="font-mono font-bold text-[#007AFF]">{s.sku}</p>
                    <p className="truncate text-[11.5px] text-slate-500">{s.product_name}</p>
                  </td>
                  <td className="px-3 py-2.5 text-slate-500">
                    {s.store_name} · {s.category}
                  </td>
                  <td className="px-3 py-2.5 text-right tabular-nums">{s.organic_orders}</td>
                  <td className="px-3 py-2.5 text-right font-bold tabular-nums">{s.organic_units} unit</td>
                  <td className="px-3 py-2.5 text-right tabular-nums">{fmtIDR(s.organic_revenue)}</td>
                  <td className="px-3 py-2.5 text-right font-bold text-[#007AFF] tabular-nums">
                    {s.organic_velocity.toFixed(2)} unit/hr
                  </td>
                  <td
                    className={cn(
                      "px-3.5 py-2.5 text-right font-semibold tabular-nums",
                      s.organic_growth_pct >= 0 ? "text-emerald-600" : "text-rose-500",
                    )}
                  >
                    {s.organic_growth_pct >= 0 ? "+" : ""}
                    {s.organic_growth_pct.toFixed(1)}%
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

function PaidBody() {
  const { report, isDark, openSKUDrawer } = useDemandEngine();
  const [viewMode, setViewMode] = useState<"CAMPAIGN" | "SKU">("CAMPAIGN");
  const [page, setPage] = useState(1);
  const pageSize = 20;

  if (!report) return null;
  const camps = report.campaign_paid_velocity ?? [];
  const skus = [...(report.skus ?? [])]
    .filter((s) => s.paid_ads_units > 0 || s.ad_spend > 0)
    .sort((a, b) => b.paid_ads_units - a.paid_ads_units);

  const totPaidUnits = skus.reduce((s, r) => s + r.paid_ads_units, 0);
  const totAdSpend = camps.reduce((s, c) => s + c.ad_spend, 0);
  const totAdRev = camps.reduce((s, c) => s + c.ad_revenue, 0);
  const paidVel = report.period_days > 0 ? totPaidUnits / report.period_days : 0;
  const blendedRoas = totAdSpend > 0 ? totAdRev / totAdSpend : 0;

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-5">
        {[
          { label: "Paid Ads Units (Deduplicated)", val: `${totPaidUnits.toLocaleString("id-ID")} unit` },
          { label: "Paid Ads Sales Velocity", val: `${paidVel.toFixed(2)} unit/hari` },
          { label: "Total Ad Spend", val: fmtIDR(totAdSpend) },
          { label: "Attributed Ad Revenue", val: fmtIDR(totAdRev) },
          { label: "Blended ROAS", val: `${blendedRoas.toFixed(2)}x` },
        ].map((k) => (
          <div
            key={k.label}
            className={cn(
              "rounded-2xl border p-3.5",
              isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
            )}
          >
            <p className="text-[11px] text-slate-400">{k.label}</p>
            <p className="mt-1 text-lg font-bold text-emerald-600 tabular-nums">{k.val}</p>
          </div>
        ))}
      </div>

      <div className="flex items-center justify-between">
        <div
          className={cn(
            "inline-flex rounded-xl border p-0.5 text-xs",
            isDark ? "border-slate-800 bg-slate-900" : "border-slate-200 bg-white",
          )}
        >
          <button
            type="button"
            onClick={() => {
              setPage(1);
              setViewMode("CAMPAIGN");
            }}
            className={cn(
              "rounded-lg px-3 py-1.5 font-semibold",
              viewMode === "CAMPAIGN" ? "bg-[#007AFF] text-white" : "text-slate-500",
            )}
          >
            Analisis per Kampanye ({camps.length})
          </button>
          <button
            type="button"
            onClick={() => {
              setPage(1);
              setViewMode("SKU");
            }}
            className={cn(
              "rounded-lg px-3 py-1.5 font-semibold",
              viewMode === "SKU" ? "bg-[#007AFF] text-white" : "text-slate-500",
            )}
          >
            Analisis per SKU ({skus.length})
          </button>
        </div>
      </div>

      {viewMode === "CAMPAIGN" ? (
        <div
          className={cn(
            "overflow-hidden rounded-2xl border",
            isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
          )}
        >
          <div className="border-b px-4 py-3" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
            <h3 className="text-sm font-bold">Paid Ads Sales Velocity by Campaign</h3>
            <p className="text-xs text-slate-500">
              Memisahkan <strong>Ad Reported Orders</strong> (atribusi iklan platform) dan <strong>Actual SKU Orders</strong> tanpa penghitungan ganda. Kampanye tanpa mapping SKU ditandai <strong>UNATTRIBUTED</strong>.
            </p>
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
                  <th className="px-3.5 py-2.5">Kampanye & SKU</th>
                  <th className="px-3 py-2.5 text-right">Ad Orders / Actual</th>
                  <th className="px-3 py-2.5 text-right">Paid Units Sold</th>
                  <th className="px-3 py-2.5 text-right">Paid Velocity</th>
                  <th className="px-3 py-2.5 text-right">Ad Spend & ROAS</th>
                  <th className="px-3 py-2.5 text-right">Demand Contrib %</th>
                  <th className="px-3.5 py-2.5">Attribution Window</th>
                </tr>
              </thead>
              <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
                {camps.slice((page - 1) * pageSize, page * pageSize).map((c) => (
                  <tr key={c.campaign_id} className={isDark ? "hover:bg-slate-800/40" : "hover:bg-slate-50"}>
                    <td className="max-w-[280px] px-3.5 py-2.5">
                      <p className="truncate font-semibold">{c.campaign_name}</p>
                      <p className="font-mono text-[11px] text-slate-400">
                        #{c.campaign_id} · {c.sku || "UNATTRIBUTED"} · {c.store_name}
                      </p>
                    </td>
                    <td className="px-3 py-2.5 text-right tabular-nums">
                      <strong>{c.ad_reported_orders}</strong> / <span className="text-slate-400">{c.actual_orders}</span>
                    </td>
                    <td className="px-3 py-2.5 text-right font-bold text-emerald-600 tabular-nums">
                      {c.paid_ads_units} unit
                    </td>
                    <td className="px-3 py-2.5 text-right font-bold text-[#007AFF] tabular-nums">
                      {c.paid_ads_velocity.toFixed(2)}/hr
                    </td>
                    <td className="px-3 py-2.5 text-right tabular-nums">
                      {fmtIDR(c.ad_spend)} · <strong>{c.roas.toFixed(2)}x</strong> (ACOS {c.acos.toFixed(1)}%)
                    </td>
                    <td className="px-3 py-2.5 text-right font-semibold tabular-nums">
                      {c.demand_contribution_pct.toFixed(1)}%
                    </td>
                    <td className="px-3.5 py-2.5 text-[11px] text-slate-500">
                      <span
                        className={cn(
                          "mr-1.5 rounded px-1.5 py-0.5 text-[10px] font-bold",
                          c.attribution_status === "ATTRIBUTED"
                            ? "bg-emerald-500/15 text-emerald-600"
                            : "bg-amber-500/15 text-amber-600",
                        )}
                      >
                        {c.attribution_status}
                      </span>
                      {c.attribution_window}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <PaginationFooter
            page={page}
            totalItems={camps.length}
            pageSize={pageSize}
            onPageChange={setPage}
            isDark={isDark}
          />
        </div>
      ) : (
        <div
          className={cn(
            "overflow-hidden rounded-2xl border",
            isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
          )}
        >
          <div className="stack-table overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead
                className={cn(
                  "border-b text-[11px] uppercase",
                  isDark ? "border-slate-800 bg-slate-950/60 text-slate-400" : "border-slate-200 bg-slate-50 text-slate-500",
                )}
              >
                <tr>
                  <th className="px-3.5 py-2.5">SKU & Produk</th>
                  <th className="px-3 py-2.5 text-right">Ad Orders / Actual</th>
                  <th className="px-3 py-2.5 text-right">Paid Ads Units</th>
                  <th className="px-3 py-2.5 text-right">Paid Velocity</th>
                  <th className="px-3 py-2.5 text-right">Ad Spend & ROAS</th>
                  <th className="px-3.5 py-2.5 text-right">Paid Share of Demand</th>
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
                    <td className="px-3 py-2.5 text-right tabular-nums">
                      {s.ad_reported_orders} / {s.actual_attributed_orders}
                    </td>
                    <td className="px-3 py-2.5 text-right font-bold text-emerald-600 tabular-nums">
                      {s.paid_ads_units} unit
                    </td>
                    <td className="px-3 py-2.5 text-right font-bold text-[#007AFF] tabular-nums">
                      {s.paid_ads_velocity.toFixed(2)}/hr
                    </td>
                    <td className="px-3 py-2.5 text-right tabular-nums">
                      {fmtIDR(s.ad_spend)} · {s.roas.toFixed(2)}x
                    </td>
                    <td className="px-3.5 py-2.5 text-right font-semibold tabular-nums">
                      {s.paid_share_pct.toFixed(1)}%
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
      )}
    </div>
  );
}

export function OrganicVelocityView() {
  return (
    <DemandShell
      title="Organic Sales Velocity"
      breadcrumb="Organic Sales Velocity"
      description="Analisis kecepatan penjualan organik murni (Organic Units Sold ÷ Periode Hari) per SKU, produk, store, dan kategori."
    >
      <OrganicBody />
    </DemandShell>
  );
}

export function PaidVelocityView() {
  return (
    <DemandShell
      title="Paid Ads Sales Velocity"
      breadcrumb="Paid Ads Sales Velocity"
      description="Kecepatan permintaan unit yang teratribusi ke iklan berbayar tanpa penghitungan ganda terhadap pesanan aktual."
    >
      <PaidBody />
    </DemandShell>
  );
}
