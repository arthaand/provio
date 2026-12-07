"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Bell, CheckCircle2, Layers, ShieldAlert } from "lucide-react";
import { useState } from "react";
import { DemandShell, PaginationFooter, useDemandEngine } from "@/features/demand/demand-shell";
import { api } from "@/lib/api/client";
import { cn } from "@/lib/utils/format";

function IntelligenceBody() {
  const { report, isDark, openSKUDrawer } = useDemandEngine();
  const queryClient = useQueryClient();
  const [tab, setTab] = useState<"CLASSIFICATION" | "ALERTS">("CLASSIFICATION");
  const [alertFilter, setAlertFilter] = useState("ALL");
  const [page, setPage] = useState(1);
  const pageSize = 20;

  const alertMut = useMutation({
    mutationFn: (vars: { id: string; status: string }) =>
      api(`/demand/alerts/${vars.id}`, {
        method: "PUT",
        body: { status: vars.status, note: `Status diubah ke ${vars.status}` },
      }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["sentrix-demand-report"] });
    },
  });

  if (!report) return null;

  const skus = report.skus ?? [];
  const totObs = skus.reduce((a, s) => a + s.total_observed_units, 0);
  const totOrg = skus.reduce((a, s) => a + s.organic_units, 0);
  const totPaid = skus.reduce((a, s) => a + s.paid_ads_units, 0);
  const totOther = skus.reduce((a, s) => a + s.other_attributed_units, 0);
  const totUnattr = skus.reduce((a, s) => a + s.unattributed_units, 0);

  const alerts = (report.alerts ?? []).filter(
    (a) => alertFilter === "ALL" || a.status === alertFilter,
  );
  const visibleSKUs = skus.slice((page - 1) * pageSize, page * pageSize);

  return (
    <div className="space-y-4">
      {/* Deduplicated Source Summary Cards */}
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-5">
        {[
          { label: "Total Observed Demand (Unik)", val: totObs, pct: 100, tone: "text-slate-900 dark:text-white" },
          { label: "ORGANIC", val: totOrg, pct: totObs > 0 ? (totOrg / totObs) * 100 : 0, tone: "text-[#007AFF]" },
          { label: "PAID_ADS", val: totPaid, pct: totObs > 0 ? (totPaid / totObs) * 100 : 0, tone: "text-emerald-600" },
          { label: "AFFILIATE / LIVE / CAMPAIGN", val: totOther, pct: totObs > 0 ? (totOther / totObs) * 100 : 0, tone: "text-violet-600" },
          { label: "UNATTRIBUTED", val: totUnattr, pct: totObs > 0 ? (totUnattr / totObs) * 100 : 0, tone: "text-amber-600" },
        ].map((c) => (
          <div
            key={c.label}
            className={cn(
              "rounded-2xl border p-3.5",
              isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
            )}
          >
            <p className="text-[11px] font-semibold text-slate-400">{c.label}</p>
            <p className={cn("mt-1 text-xl font-bold tabular-nums", c.tone)}>
              {c.val.toLocaleString("id-ID")} <span className="text-xs font-normal text-slate-400">unit</span>
            </p>
            <p className="text-[11px] text-slate-500">{c.pct.toFixed(1)}% dari total demand</p>
          </div>
        ))}
      </div>

      {/* Mode Switcher */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div
          className={cn(
            "inline-flex rounded-xl border p-0.5 text-xs",
            isDark ? "border-slate-800 bg-slate-900" : "border-slate-200 bg-white",
          )}
        >
          <button
            type="button"
            onClick={() => setTab("CLASSIFICATION")}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold",
              tab === "CLASSIFICATION" ? "bg-[#007AFF] text-white" : "text-slate-500",
            )}
          >
            <Layers className="h-3.5 w-3.5" /> Klasifikasi Sumber Demand per SKU
          </button>
          <button
            type="button"
            onClick={() => setTab("ALERTS")}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold",
              tab === "ALERTS" ? "bg-[#007AFF] text-white" : "text-slate-500",
            )}
          >
            <Bell className="h-3.5 w-3.5" /> Demand Alert Center ({report.alerts?.length ?? 0})
          </button>
        </div>

        {tab === "ALERTS" && (
          <select
            value={alertFilter}
            onChange={(e) => setAlertFilter(e.target.value)}
            className={cn(
              "rounded-xl border px-3 py-1.5 text-xs font-medium",
              isDark ? "border-slate-700 bg-slate-900 text-white" : "border-slate-200 bg-white text-slate-800",
            )}
          >
            <option value="ALL">Semua Status Alert</option>
            <option value="NEW">NEW</option>
            <option value="ACKNOWLEDGED">ACKNOWLEDGED</option>
            <option value="UNDER_REVIEW">UNDER_REVIEW</option>
            <option value="ACTION_REQUIRED">ACTION_REQUIRED</option>
            <option value="RESOLVED">RESOLVED</option>
            <option value="DISMISSED">DISMISSED</option>
          </select>
        )}
      </div>

      {tab === "CLASSIFICATION" ? (
        <div
          className={cn(
            "overflow-hidden rounded-2xl border",
            isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
          )}
        >
          <div className="border-b px-4 py-3" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
            <h3 className="text-sm font-bold">Deduplicated Demand Classification Matrix</h3>
            <p className="text-xs text-slate-500">
              Setiap transaksi order hanya dihitung satu kali. Penjualan tanpa sinyal atribusi yang terverifikasi dikelompokkan ke <strong>UNATTRIBUTED</strong> (tidak diasumsikan otomatis sebagai Organic).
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
                  <th className="px-3 py-2.5">Store & Marketplace</th>
                  <th className="px-3 py-2.5 text-right">ORGANIC</th>
                  <th className="px-3 py-2.5 text-right">PAID_ADS</th>
                  <th className="px-3 py-2.5 text-right">UNATTRIBUTED</th>
                  <th className="px-3 py-2.5 text-right">Total Observed</th>
                  <th className="px-3.5 py-2.5">Sumber Dominan</th>
                </tr>
              </thead>
              <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
                {visibleSKUs.map((s) => (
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
                      {s.store_name} · <strong>{s.marketplace}</strong>
                    </td>
                    <td className="px-3 py-2.5 text-right font-semibold text-[#007AFF] tabular-nums">
                      {s.organic_units.toLocaleString("id-ID")}
                    </td>
                    <td className="px-3 py-2.5 text-right font-semibold text-emerald-600 tabular-nums">
                      {s.paid_ads_units.toLocaleString("id-ID")}
                    </td>
                    <td className="px-3 py-2.5 text-right font-semibold text-amber-600 tabular-nums">
                      {s.unattributed_units.toLocaleString("id-ID")}
                    </td>
                    <td className="px-3 py-2.5 text-right font-bold tabular-nums">
                      {s.total_observed_units.toLocaleString("id-ID")} unit
                    </td>
                    <td className="px-3.5 py-2.5">
                      <span className="rounded-md bg-blue-500/10 px-2 py-0.5 text-[10.5px] font-bold text-[#007AFF]">
                        {s.primary_demand_source}
                      </span>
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
      ) : (
        <div className="space-y-3">
          {alerts.length === 0 ? (
            <div className="rounded-2xl border border-dashed border-slate-300 p-10 text-center text-sm text-slate-500">
              Tidak ada Demand Alert pada status ini.
            </div>
          ) : (
            alerts.map((al) => (
              <div
                key={al.id}
                className={cn(
                  "rounded-2xl border p-4",
                  isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
                )}
              >
                <div className="flex flex-col justify-between gap-3 lg:flex-row lg:items-center">
                  <div className="space-y-1">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="font-mono text-[11px] font-bold text-[#007AFF]">{al.alert_code}</span>
                      <span
                        className={cn(
                          "rounded-md px-2 py-0.5 text-[10.5px] font-bold uppercase",
                          al.severity === "CRITICAL"
                            ? "bg-rose-500/15 text-rose-600"
                            : al.severity === "HIGH"
                              ? "bg-amber-500/15 text-amber-600"
                              : "bg-blue-500/15 text-[#007AFF]",
                        )}
                      >
                        {al.severity} · {al.alert_type}
                      </span>
                      <span className="rounded-full bg-slate-500/15 px-2 py-0.5 text-[10.5px] font-semibold">
                        {al.status}
                      </span>
                      <span className="text-[11px] text-slate-400">
                        · SKU {al.sku} · {al.warehouse_name}
                      </span>
                    </div>
                    <p className="text-[13px] font-semibold">{al.summary}</p>
                    <p className="text-xs text-[#007AFF]">
                      <strong>Rekomendasi Tindakan:</strong> {al.recommended_action}
                    </p>
                  </div>

                  <div className="flex flex-wrap items-center gap-1.5">
                    {["ACKNOWLEDGED", "UNDER_REVIEW", "ACTION_REQUIRED", "RESOLVED", "DISMISSED"].map((st) => (
                      <button
                        key={st}
                        type="button"
                        disabled={alertMut.isPending || al.status === st}
                        onClick={() => alertMut.mutate({ id: al.id, status: st })}
                        className={cn(
                          "rounded-lg border px-2.5 py-1 text-[11px] font-semibold transition",
                          al.status === st
                            ? "border-[#007AFF] bg-[#007AFF] text-white"
                            : isDark
                              ? "border-slate-700 bg-slate-800 text-slate-300 hover:bg-slate-700"
                              : "border-slate-200 bg-slate-50 text-slate-700 hover:bg-slate-100",
                        )}
                      >
                        {st === "RESOLVED" ? (
                          <span className="inline-flex items-center gap-1">
                            <CheckCircle2 className="h-3 w-3" /> Resolve
                          </span>
                        ) : (
                          st.replace("_", " ")
                        )}
                      </button>
                    ))}
                  </div>
                </div>
              </div>
            ))
          )}
        </div>
      )}
    </div>
  );
}

export function DemandIntelligenceView() {
  return (
    <DemandShell
      title="Demand Intelligence & Alert Center"
      breadcrumb="Demand Intelligence"
      description="Mesin konsolidasi permintaan multi-sumber tanpa duplikasi beserta pusat peringatan dini (Demand Alert Center)."
    >
      <IntelligenceBody />
    </DemandShell>
  );
}
