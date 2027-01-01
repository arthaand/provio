"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Bell, CheckCircle2, Layers } from "lucide-react";
import { useMemo, useState } from "react";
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
      queryClient.invalidateQueries({ queryKey: ["PROVIO-demand-report"] });
    },
  });

  const skus = report?.skus ?? [];
  const variantById = useMemo(() => {
    const map = new Map<string, string>();
    for (const s of skus) {
      if (s.variant_id && s.variant_name) {
        map.set(s.variant_id, s.variant_name);
      }
    }
    return map;
  }, [skus]);

  if (!report) return null;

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
          { label: "Total Observed Demand (Unik)", val: totObs, pct: 100, tone: isDark ? "text-white" : "text-slate-900" },
          { label: "ORGANIC", val: totOrg, pct: totObs > 0 ? (totOrg / totObs) * 100 : 0, tone: isDark ? "text-sky-400" : "text-[#007AFF]" },
          { label: "PAID_ADS", val: totPaid, pct: totObs > 0 ? (totPaid / totObs) * 100 : 0, tone: isDark ? "text-emerald-400" : "text-emerald-600" },
          { label: "AFFILIATE / LIVE / CAMPAIGN", val: totOther, pct: totObs > 0 ? (totOther / totObs) * 100 : 0, tone: isDark ? "text-violet-400" : "text-violet-600" },
          { label: "UNATTRIBUTED", val: totUnattr, pct: totObs > 0 ? (totUnattr / totObs) * 100 : 0, tone: isDark ? "text-amber-400" : "text-amber-600" },
        ].map((c) => (
          <div
            key={c.label}
            className={cn(
              "rounded-2xl border p-3.5",
              isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
            )}
          >
            <p className={cn("text-[11px] font-semibold", isDark ? "text-slate-400" : "text-slate-500")}>{c.label}</p>
            <p className={cn("mt-1 text-xl font-bold tabular-nums", c.tone)}>
              {c.val.toLocaleString("id-ID")}{" "}
              <span className={cn("text-xs font-normal", isDark ? "text-slate-400" : "text-slate-500")}>unit</span>
            </p>
            <p className={cn("text-[11px]", isDark ? "text-slate-400" : "text-slate-500")}>{c.pct.toFixed(1)}% dari total demand</p>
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
              "inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition",
              tab === "CLASSIFICATION"
                ? "bg-[#007AFF] text-white"
                : isDark
                  ? "text-slate-300 hover:bg-slate-800 hover:text-white"
                  : "text-slate-500 hover:text-slate-800",
            )}
          >
            <Layers className="h-3.5 w-3.5" /> Klasifikasi Sumber Demand per SKU
          </button>
          <button
            type="button"
            onClick={() => setTab("ALERTS")}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition",
              tab === "ALERTS"
                ? "bg-[#007AFF] text-white"
                : isDark
                  ? "text-slate-300 hover:bg-slate-800 hover:text-white"
                  : "text-slate-500 hover:text-slate-800",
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
              "rounded-xl border px-3 py-1.5 text-xs font-medium outline-none",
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
          <div className={cn("border-b px-4 py-3", isDark ? "border-slate-800" : "border-slate-200")}>
            <h3 className={cn("text-sm font-bold", isDark ? "text-white" : "text-slate-900")}>
              Deduplicated Demand Classification Matrix
            </h3>
            <p className={cn("text-xs", isDark ? "text-slate-400" : "text-slate-500")}>
              Setiap transaksi order hanya dihitung satu kali. Penjualan tanpa sinyal atribusi yang terverifikasi dikelompokkan ke{" "}
              <strong className={isDark ? "text-slate-200" : "text-slate-700"}>UNATTRIBUTED</strong> (tidak diasumsikan otomatis sebagai Organic).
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
                  <th className="px-3.5 py-2.5">SKU & Produk</th>
                  <th className="px-3 py-2.5">Variasi</th>
                  <th className="px-3 py-2.5">Store & Marketplace</th>
                  <th className="px-3 py-2.5 text-right">ORGANIC</th>
                  <th className="px-3 py-2.5 text-right">PAID_ADS</th>
                  <th className="px-3 py-2.5 text-right">UNATTRIBUTED</th>
                  <th className="px-3 py-2.5 text-right">Total Observed</th>
                  <th className="px-3.5 py-2.5">Sumber Dominan</th>
                </tr>
              </thead>
              <tbody className={cn("divide-y", isDark ? "divide-slate-800" : "divide-slate-100")}>
                {visibleSKUs.map((s) => {
                  const variantLabel = s.variant_name?.trim() || "—";
                  const isDefaultVariant = !s.variant_name?.trim() || s.variant_name.trim() === "Default";
                  return (
                    <tr
                      key={s.variant_id}
                      onClick={() => openSKUDrawer(s)}
                      className={cn("cursor-pointer transition", isDark ? "hover:bg-slate-800/60" : "hover:bg-blue-50/40")}
                    >
                      <td className="max-w-[260px] px-3.5 py-2.5">
                        <p className={cn("font-mono font-bold", isDark ? "text-sky-400" : "text-[#007AFF]")}>{s.sku}</p>
                        <p className={cn("truncate text-[11.5px]", isDark ? "text-slate-200" : "text-slate-700")}>
                          {s.product_name}
                        </p>
                      </td>
                      <td className="max-w-[180px] px-3 py-2.5">
                        <span
                          title={variantLabel}
                          className={cn(
                            "inline-block max-w-full truncate rounded-md border px-2 py-0.5 text-[11px] font-medium",
                            isDefaultVariant
                              ? isDark
                                ? "border-slate-700 bg-slate-800 text-slate-400"
                                : "border-slate-200 bg-slate-100 text-slate-500"
                              : isDark
                                ? "border-violet-500/30 bg-violet-500/15 text-violet-300"
                                : "border-violet-200 bg-violet-50 text-violet-700",
                          )}
                        >
                          {variantLabel}
                        </span>
                      </td>
                      <td className={cn("px-3 py-2.5", isDark ? "text-slate-300" : "text-slate-600")}>
                        {s.store_name} · <strong className={isDark ? "text-slate-100" : "text-slate-800"}>{s.marketplace}</strong>
                      </td>
                      <td className={cn("px-3 py-2.5 text-right font-semibold tabular-nums", isDark ? "text-sky-400" : "text-[#007AFF]")}>
                        {s.organic_units.toLocaleString("id-ID")}
                      </td>
                      <td className={cn("px-3 py-2.5 text-right font-semibold tabular-nums", isDark ? "text-emerald-400" : "text-emerald-600")}>
                        {s.paid_ads_units.toLocaleString("id-ID")}
                      </td>
                      <td className={cn("px-3 py-2.5 text-right font-semibold tabular-nums", isDark ? "text-amber-400" : "text-amber-600")}>
                        {s.unattributed_units.toLocaleString("id-ID")}
                      </td>
                      <td className={cn("px-3 py-2.5 text-right font-bold tabular-nums", isDark ? "text-white" : "text-slate-900")}>
                        {s.total_observed_units.toLocaleString("id-ID")} unit
                      </td>
                      <td className="px-3.5 py-2.5">
                        <span
                          className={cn(
                            "rounded-md px-2 py-0.5 text-[10.5px] font-bold",
                            isDark
                              ? "border border-sky-500/30 bg-sky-500/15 text-sky-300"
                              : "bg-blue-500/10 text-[#007AFF]",
                          )}
                        >
                          {s.primary_demand_source}
                        </span>
                      </td>
                    </tr>
                  );
                })}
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
            <div
              className={cn(
                "rounded-2xl border border-dashed p-10 text-center text-sm",
                isDark ? "border-slate-700 text-slate-400" : "border-slate-300 text-slate-500",
              )}
            >
              Tidak ada Demand Alert pada status ini.
            </div>
          ) : (
            alerts.map((al) => {
              const variantName = variantById.get(al.variant_id);
              const showVariant = variantName && variantName.trim() !== "" && variantName.trim() !== "Default";
              return (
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
                        <span className={cn("font-mono text-[11px] font-bold", isDark ? "text-sky-400" : "text-[#007AFF]")}>
                          {al.alert_code}
                        </span>
                        <span
                          className={cn(
                            "rounded-md px-2 py-0.5 text-[10.5px] font-bold uppercase",
                            al.severity === "CRITICAL"
                              ? cn("bg-rose-500/15", isDark ? "text-rose-400" : "text-rose-600")
                              : al.severity === "HIGH"
                                ? cn("bg-amber-500/15", isDark ? "text-amber-400" : "text-amber-600")
                                : cn("bg-blue-500/15", isDark ? "text-sky-400" : "text-[#007AFF]"),
                          )}
                        >
                          {al.severity} · {al.alert_type}
                        </span>
                        <span
                          className={cn(
                            "rounded-full px-2 py-0.5 text-[10.5px] font-semibold",
                            isDark ? "bg-slate-800 text-slate-200" : "bg-slate-500/15 text-slate-700",
                          )}
                        >
                          {al.status}
                        </span>
                        <span className={cn("text-[11px]", isDark ? "text-slate-400" : "text-slate-500")}>
                          · SKU {al.sku}
                          {showVariant ? ` · Variasi ${variantName}` : ""} · {al.warehouse_name}
                        </span>
                      </div>
                      <p className={cn("text-[13px] font-semibold", isDark ? "text-slate-100" : "text-slate-900")}>
                        {al.summary}
                      </p>
                      <p className={cn("text-xs", isDark ? "text-sky-400" : "text-[#007AFF]")}>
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
                                ? "border-slate-700 bg-slate-800 text-slate-200 hover:bg-slate-700"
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
              );
            })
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
