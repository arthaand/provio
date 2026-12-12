"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ArrowRight, CheckCircle2, Clock, Loader2, Save, Send, Sliders } from "lucide-react";
import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { DemandShell, PaginationFooter, useDemandEngine } from "@/features/demand/demand-shell";
import { PROFIT_IMPACT_HELP, PROFIT_PRIORITIES, ProfitImpact, type ProfitPriority } from "@/features/demand/profit-priority";
import { fmtIDR, type SKUDemandProfile } from "@/features/demand/types";
import { ProductThumb } from "@/features/purchase/ui";
import { api, errorMessage } from "@/lib/api/client";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn } from "@/lib/utils/format";

// ============================================================================
// Section 8: Stock Coverage
// ============================================================================
function StockCoverageBody() {
  const { report, isDark, openSKUDrawer } = useDemandEngine();
  const [statusFilter, setStatusFilter] = useState("ALL");
  const [page, setPage] = useState(1);
  const pageSize = 20;

  if (!report) return null;
  const filtered = (report.skus ?? [])
    .filter((s) => statusFilter === "ALL" || s.coverage_status === statusFilter)
    .sort((a, b) => a.stock_coverage_days - b.stock_coverage_days);

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap gap-1.5">
        {["ALL", "OUT_OF_STOCK", "CRITICAL", "LOW", "HEALTHY", "EXCESS_STOCK"].map((st) => (
          <button
            key={st}
            type="button"
            onClick={() => {
              setPage(1);
              setStatusFilter(st);
            }}
            className={cn(
              "rounded-xl border px-3 py-1.5 text-xs font-semibold transition",
              statusFilter === st
                ? "border-[#007AFF] bg-[#007AFF] text-white"
                : isDark
                  ? "border-slate-800 bg-slate-900 text-slate-300"
                  : "border-slate-200 bg-white text-slate-600",
            )}
          >
            {st}
          </button>
        ))}
      </div>

      <div
        className={cn(
          "overflow-hidden rounded-2xl border",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
        )}
      >
        <div className="border-b px-4 py-3" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
          <h3 className="text-sm font-bold">Stock Coverage Analysis (Available Stock ÷ Forecast Daily Demand)</h3>
          <p className="text-xs text-slate-500">
            <strong>Incoming Stock tidak dihitung ke dalam Available Stock</strong> sebelum penerimaan barang (Goods Receipt) dikonfirmasi di gudang.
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
                <th className="px-3.5 py-2.5">SKU & Warehouse</th>
                <th className="px-3 py-2.5 text-right">Available Stock</th>
                <th className="px-3 py-2.5 text-right">Reserved / Damaged</th>
                <th className="px-3 py-2.5 text-right">Incoming PO</th>
                <th className="px-3 py-2.5 text-right">Forecast Daily</th>
                <th className="px-3 py-2.5 text-right">Stock Coverage</th>
                <th className="px-3 py-2.5 text-right">Projected Balance ({report.horizon_days}H)</th>
                <th className="px-3.5 py-2.5">Status</th>
              </tr>
            </thead>
            <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
              {filtered.slice((page - 1) * pageSize, page * pageSize).map((s) => (
                <tr
                  key={s.variant_id}
                  onClick={() => openSKUDrawer(s)}
                  className={cn("cursor-pointer", isDark ? "hover:bg-slate-800/40" : "hover:bg-blue-50/40")}
                >
                  <td className="max-w-[250px] px-3.5 py-2.5">
                    <p className="font-mono font-bold text-[#007AFF]">{s.sku}</p>
                    <p className="truncate text-[11px] text-slate-500">
                      {s.product_name} · {s.warehouse_name}
                    </p>
                  </td>
                  <td className="px-3 py-2.5 text-right font-bold tabular-nums">{s.available_stock}</td>
                  <td className="px-3 py-2.5 text-right text-slate-500 tabular-nums">
                    {s.reserved_stock} / {s.damaged_stock + s.quarantined_stock}
                  </td>
                  <td className="px-3 py-2.5 text-right font-semibold text-emerald-600 tabular-nums">
                    {s.incoming_stock}
                  </td>
                  <td className="px-3 py-2.5 text-right tabular-nums">{s.forecast_daily_demand.toFixed(2)}/hr</td>
                  <td className="px-3 py-2.5 text-right font-bold tabular-nums">{s.stock_coverage_days.toFixed(1)} hari</td>
                  <td
                    className={cn(
                      "px-3 py-2.5 text-right font-bold tabular-nums",
                      s.projected_balance < 0 ? "text-rose-600" : "text-emerald-600",
                    )}
                  >
                    {s.projected_balance} unit
                  </td>
                  <td className="px-3.5 py-2.5">
                    <span
                      className={cn(
                        "rounded-full px-2 py-0.5 text-[10.5px] font-bold",
                        s.coverage_status === "OUT_OF_STOCK" || s.coverage_status === "CRITICAL"
                          ? "bg-rose-500/15 text-rose-600"
                          : s.coverage_status === "LOW"
                            ? "bg-amber-500/15 text-amber-600"
                            : s.coverage_status === "EXCESS_STOCK"
                              ? "bg-indigo-500/15 text-indigo-600"
                              : "bg-emerald-500/15 text-emerald-600",
                      )}
                    >
                      {s.coverage_status}
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <PaginationFooter
          page={page}
          totalItems={filtered.length}
          pageSize={pageSize}
          onPageChange={setPage}
          isDark={isDark}
        />
      </div>
    </div>
  );
}

// ============================================================================
// Section 9: Stockout Prediction
// ============================================================================
function StockoutPredictionBody() {
  const { report, isDark, openSKUDrawer } = useDemandEngine();
  const [riskFilter, setRiskFilter] = useState("ALL");
  const [page, setPage] = useState(1);
  const pageSize = 20;

  if (!report) return null;
  const skus = (report.skus ?? [])
    .filter((s) => s.forecast_daily_demand > 0 || s.available_stock === 0)
    .filter((s) => riskFilter === "ALL" || s.stockout_risk === riskFilter)
    .sort((a, b) => a.stock_coverage_days - b.stock_coverage_days);

  const critCnt = (report.skus ?? []).filter((s) => s.stockout_risk === "CRITICAL").length;
  const highCnt = (report.skus ?? []).filter((s) => s.stockout_risk === "HIGH").length;
  const medCnt = (report.skus ?? []).filter((s) => s.stockout_risk === "MEDIUM").length;

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-3 gap-3">
        <div className={cn("rounded-2xl border p-4", isDark ? "border-slate-800 bg-slate-900" : "border-rose-200 bg-rose-50/50")}>
          <p className="text-xs font-semibold text-rose-600">CRITICAL (Habis 0–{report.settings.stockout_critical_days} Hari)</p>
          <p className="mt-1 text-2xl font-bold text-rose-600">{critCnt} SKU</p>
        </div>
        <div className={cn("rounded-2xl border p-4", isDark ? "border-slate-800 bg-slate-900" : "border-amber-200 bg-amber-50/50")}>
          <p className="text-xs font-semibold text-amber-600">
            HIGH ({report.settings.stockout_critical_days + 1}–{report.settings.stockout_high_days} Hari)
          </p>
          <p className="mt-1 text-2xl font-bold text-amber-600">{highCnt} SKU</p>
        </div>
        <div className={cn("rounded-2xl border p-4", isDark ? "border-slate-800 bg-slate-900" : "border-blue-200 bg-blue-50/50")}>
          <p className="text-xs font-semibold text-[#007AFF]">
            MEDIUM ({report.settings.stockout_high_days + 1}–{report.settings.stockout_medium_days} Hari)
          </p>
          <p className="mt-1 text-2xl font-bold text-[#007AFF]">{medCnt} SKU</p>
        </div>
      </div>

      <div className="flex flex-wrap gap-1.5">
        {["ALL", "CRITICAL", "HIGH", "MEDIUM", "LOW"].map((rk) => (
          <button
            key={rk}
            type="button"
            onClick={() => {
              setPage(1);
              setRiskFilter(rk);
            }}
            className={cn(
              "rounded-xl border px-3 py-1.5 text-xs font-semibold",
              riskFilter === rk ? "border-[#007AFF] bg-[#007AFF] text-white" : "border-slate-200 bg-white text-slate-600 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-300",
            )}
          >
            Risk: {rk}
          </button>
        ))}
      </div>

      <div
        className={cn(
          "overflow-hidden rounded-2xl border",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
        )}
      >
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
                <th className="px-3 py-2.5">Store & Warehouse</th>
                <th className="px-3 py-2.5 text-right">Available</th>
                <th className="px-3 py-2.5 text-right">Daily Demand</th>
                <th className="px-3 py-2.5 text-right">Coverage</th>
                <th className="px-3 py-2.5">Est. Stockout Date</th>
                <th className="px-3 py-2.5">Risk Level</th>
                <th className="px-3.5 py-2.5">Recommended Action</th>
              </tr>
            </thead>
            <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
              {skus.slice((page - 1) * pageSize, page * pageSize).map((s) => (
                <tr
                  key={s.variant_id}
                  onClick={() => openSKUDrawer(s)}
                  className={cn("cursor-pointer", isDark ? "hover:bg-slate-800/40" : "hover:bg-blue-50/40")}
                >
                  <td className="max-w-[240px] px-3.5 py-2.5">
                    <p className="font-mono font-bold text-[#007AFF]">{s.sku}</p>
                    <p className="truncate text-[11px] text-slate-500">{s.product_name}</p>
                  </td>
                  <td className="px-3 py-2.5 text-slate-500">
                    {s.store_name} · {s.warehouse_name}
                  </td>
                  <td className="px-3 py-2.5 text-right font-bold tabular-nums">{s.available_stock}</td>
                  <td className="px-3 py-2.5 text-right tabular-nums">{s.forecast_daily_demand.toFixed(2)}/hr</td>
                  <td className="px-3 py-2.5 text-right font-semibold tabular-nums">{s.stock_coverage_days.toFixed(1)}h</td>
                  <td className="px-3 py-2.5 font-mono font-semibold">
                    {s.estimated_stockout_date || "> 90 Hari"}
                  </td>
                  <td className="px-3 py-2.5">
                    <span
                      className={cn(
                        "rounded-full px-2 py-0.5 text-[10.5px] font-bold",
                        s.stockout_risk === "CRITICAL"
                          ? "bg-rose-500/15 text-rose-600"
                          : s.stockout_risk === "HIGH"
                            ? "bg-amber-500/15 text-amber-600"
                            : s.stockout_risk === "MEDIUM"
                              ? "bg-blue-500/15 text-[#007AFF]"
                              : "bg-emerald-500/15 text-emerald-600",
                      )}
                    >
                      {s.stockout_risk}
                    </span>
                  </td>
                  <td className="px-3.5 py-2.5 font-semibold text-[#007AFF]">
                    {s.recommended_action.replaceAll("_", " ")}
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

// ============================================================================
// Section 10: Reorder Point & PROViO Procure Handoff
// ============================================================================
function ReorderPointBody() {
  const { report, isDark, filter, openSKUDrawer } = useDemandEngine();
  const { selectedStoreScope, activeStore } = useSellerStores();
  const oneStore = selectedStoreScope !== "ALL" && selectedStoreScope !== "ALL_STORES" && selectedStoreScope !== "NONE" && !!selectedStoreScope;
  const queryClient = useQueryClient();
  const [selectedIDs, setSelectedIDs] = useState<string[]>([]);
  const [onlyNeedsReplenishment, setOnlyNeedsReplenishment] = useState(false);
  const [banner, setBanner] = useState<string | null>(null);
  const [page, setPage] = useState(1);
  const [priority, setPriority] = useState<ProfitPriority>("");
  const pageSize = 20;

  const sendBulkMut = useMutation({
    mutationFn: (ids: string[]) =>
      api("/demand/replenishments/send", {
        method: "POST",
        body: {
          variant_ids: ids,
          period_days: filter.days,
          horizon_days: filter.horizonDays,
          notes: "Batch Replenishment Recommendation dari Reorder Point Engine (tanpa auto-PO).",
        },
      }),
    onSuccess: (_res, ids) => {
      setSelectedIDs([]);
      setBanner(`${ids.length.toLocaleString("id-ID")} rekomendasi Replenishment berhasil dikirim ke antrean PROViO Procure.`);
      queryClient.invalidateQueries({ queryKey: ["sentrix-demand-report"] });
      queryClient.invalidateQueries({ queryKey: ["procure-demand-replenishments"] });
    },
    onError: (err) => setBanner(errorMessage(err)),
  });

  const allSortedSkus = useMemo(
    () =>
      // Needed first, the largest profit impact on top.
      [...(report?.skus ?? [])].sort(
        (a, b) =>
          Number(b.replenishment_needed) - Number(a.replenishment_needed) ||
          (b.profit_impact ?? -1) - (a.profit_impact ?? -1),
      ),
    [report?.skus],
  );

  const skus = useMemo(
    () =>
      allSortedSkus.filter((s) => (!onlyNeedsReplenishment || s.replenishment_needed) && (!priority || s.profit_priority === priority)),
    [allSortedSkus, onlyNeedsReplenishment, priority],
  );

  const priorityStats = useMemo(() => {
    const m = new Map<string, { ids: string[]; impact: number }>();
    for (const s of allSortedSkus) {
      if (!s.profit_priority) continue;
      const v = m.get(s.profit_priority) ?? { ids: [], impact: 0 };
      v.ids.push(s.variant_id);
      v.impact += s.profit_impact ?? 0;
      m.set(s.profit_priority, v);
    }
    return m;
  }, [allSortedSkus]);
  const highIDs = priorityStats.get("HIGH")?.ids ?? [];

  const needReplenishmentIDs = useMemo(
    () => allSortedSkus.filter((s) => s.replenishment_needed).map((s) => s.variant_id),
    [allSortedSkus],
  );

  const visibleSkus = useMemo(
    () => skus.slice((page - 1) * pageSize, page * pageSize),
    [skus, page, pageSize],
  );

  const selectedSet = useMemo(() => new Set(selectedIDs), [selectedIDs]);

  const allVisibleSelected =
    visibleSkus.length > 0 && visibleSkus.every((s) => selectedSet.has(s.variant_id));
  const someVisibleSelected = visibleSkus.some((s) => selectedSet.has(s.variant_id));
  const allFilteredSelected =
    skus.length > 0 && skus.every((s) => selectedSet.has(s.variant_id));

  if (!report) return null;

  function toggleID(id: string) {
    setSelectedIDs((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  }

  function toggleVisiblePage() {
    if (allVisibleSelected) {
      const visibleSet = new Set(visibleSkus.map((s) => s.variant_id));
      setSelectedIDs((prev) => prev.filter((id) => !visibleSet.has(id)));
    } else {
      const next = new Set(selectedIDs);
      for (const s of visibleSkus) next.add(s.variant_id);
      setSelectedIDs(Array.from(next));
    }
  }

  function selectAllFiltered() {
    setSelectedIDs(skus.map((s) => s.variant_id));
  }

  function selectAllNeedsReplenishment() {
    setSelectedIDs(needReplenishmentIDs);
  }

  return (
    <div className="space-y-4">
      {banner && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-emerald-300 bg-emerald-50 p-3 text-xs font-semibold text-emerald-900">
          <span className="inline-flex items-center gap-2">
            <CheckCircle2 className="h-4 w-4 text-emerald-600" />
            <span>{banner}</span>
          </span>
          <div className="flex items-center gap-3">
            <Link
              href="/purchase/orders/new?from=demand"
              className="inline-flex items-center gap-1 rounded-lg bg-[#007AFF] px-3 py-1 text-[11.5px] font-bold text-white hover:bg-[#0062CC]"
            >
              <span>Review & Buat PO Sekarang</span>
              <ArrowRight className="h-3.5 w-3.5" />
            </Link>
            <button
              type="button"
              onClick={() => setBanner(null)}
              className="text-[11px] font-bold text-emerald-700 hover:underline"
            >
              Tutup
            </button>
          </div>
        </div>
      )}

      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="space-y-1.5">
          <p className="text-xs text-slate-500">
            Rumus: <strong>Reorder Point = (Average Daily Demand × Supplier Lead Time) + Safety Stock</strong>. Purchase Order tidak dibuat otomatis — rekomendasi dikirim ke <strong>PROViO Procure</strong>.
          </p>
          {oneStore && (
            <p className="rounded-lg bg-amber-500/10 px-2.5 py-1.5 text-xs text-amber-800 dark:text-amber-300">
              Menampilkan SKU yang dijual di <strong>{activeStore?.storeName || activeStore?.storeCode || "store ini"}</strong> beserta permintaannya.
              Stok adalah stok gudang bersama semua store, karena stok tidak dicatat per store; store lain juga mengambil dari stok yang sama.
            </p>
          )}
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => {
                setOnlyNeedsReplenishment((v) => !v);
                setPage(1);
              }}
              className={cn(
                "rounded-lg border px-2.5 py-1 text-[11.5px] font-semibold transition",
                onlyNeedsReplenishment
                  ? "border-[#007AFF] bg-[#007AFF]/10 text-[#007AFF]"
                  : isDark
                    ? "border-slate-700 bg-slate-900 text-slate-300 hover:bg-slate-800"
                    : "border-slate-200 bg-white text-slate-600 hover:bg-slate-50",
              )}
            >
              {onlyNeedsReplenishment
                ? `Filter Aktif: Perlu Replenishment (${needReplenishmentIDs.length.toLocaleString("id-ID")})`
                : `Tampilkan Perlu Replenishment Saja (${needReplenishmentIDs.length.toLocaleString("id-ID")})`}
            </button>

            {needReplenishmentIDs.length > 0 && (
              <button
                type="button"
                onClick={selectAllNeedsReplenishment}
                className={cn(
                  "rounded-lg border px-2.5 py-1 text-[11.5px] font-semibold transition",
                  isDark
                    ? "border-slate-700 bg-slate-900 text-[#60A5FA] hover:bg-slate-800"
                    : "border-blue-200 bg-blue-50/70 text-[#007AFF] hover:bg-blue-100/70",
                )}
              >
                Pilih Semua yang Perlu Replenishment ({needReplenishmentIDs.length.toLocaleString("id-ID")})
              </button>
            )}

            {highIDs.length > 0 && (
              <button
                type="button"
                onClick={() => setSelectedIDs(highIDs)}
                className="rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1 text-[11.5px] font-semibold text-rose-700 transition hover:bg-rose-100"
              >
                Pilih Prioritas Tinggi ({highIDs.length.toLocaleString("id-ID")})
              </button>
            )}

            <button
              type="button"
              onClick={() => (allFilteredSelected ? setSelectedIDs([]) : selectAllFiltered())}
              className={cn(
                "rounded-lg border px-2.5 py-1 text-[11.5px] font-semibold transition",
                isDark
                  ? "border-slate-700 bg-slate-900 text-slate-200 hover:bg-slate-800"
                  : "border-slate-200 bg-white text-slate-700 hover:bg-slate-50",
              )}
            >
              {allFilteredSelected
                ? `Batalkan Pilih Semua (${skus.length.toLocaleString("id-ID")})`
                : `Pilih Semua SKU (${skus.length.toLocaleString("id-ID")})`}
            </button>

            {selectedIDs.length > 0 && (
              <button
                type="button"
                onClick={() => setSelectedIDs([])}
                className="text-[11.5px] font-semibold text-rose-600 hover:underline"
              >
                Reset Pilihan ({selectedIDs.length.toLocaleString("id-ID")})
              </button>
            )}
          </div>
        </div>

        {selectedIDs.length > 0 && (
          <button
            type="button"
            disabled={sendBulkMut.isPending}
            onClick={() => sendBulkMut.mutate(selectedIDs)}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 py-2 text-xs font-semibold text-white shadow-xs hover:bg-[#0066D6] disabled:opacity-60"
          >
            {sendBulkMut.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Send className="h-3.5 w-3.5" />}
            Kirim {selectedIDs.length.toLocaleString("id-ID")} SKU ke PROViO Procure
          </button>
        )}
      </div>

      {priorityStats.size > 0 && (
        <div>
          <div role="group" aria-label="Filter prioritas profit" className="grid gap-2 sm:grid-cols-2 xl:grid-cols-4">
            {PROFIT_PRIORITIES.map((p) => {
              const v = priorityStats.get(p.key);
              const on = priority === p.key;
              return (
                <button
                  key={p.key}
                  type="button"
                  aria-pressed={on}
                  disabled={!v}
                  title={p.hint}
                  onClick={() => {
                    setPriority(on ? "" : p.key);
                    setPage(1);
                  }}
                  className={cn(
                    "flex items-center justify-between gap-3 rounded-xl border px-3 py-2.5 text-left text-xs transition disabled:opacity-50",
                    on
                      ? "border-[#007AFF] bg-[#007AFF]/10"
                      : isDark
                        ? "border-slate-800 bg-slate-900/80 hover:bg-slate-800"
                        : "border-slate-200 bg-white hover:bg-slate-50",
                  )}
                >
                  <span>
                    <span className={cn("inline-block rounded-md px-2 py-0.5 text-[10.5px] font-bold", p.tone)}>{p.label}</span>
                    <span className="mt-1 block text-slate-500">{(v?.ids.length ?? 0).toLocaleString("id-ID")} SKU</span>
                  </span>
                  <span className="text-sm font-bold tabular-nums">{p.key === "UNKNOWN" ? "—" : fmtIDR(v?.impact ?? 0)}</span>
                </button>
              );
            })}
          </div>
          <p className="mt-1.5 text-[11px] text-slate-500">{PROFIT_IMPACT_HELP}</p>
        </div>
      )}

      {/* Gmail-style All-Pages Selection Banner when current page is checked */}
      {allVisibleSelected && !allFilteredSelected && skus.length > visibleSkus.length && (
        <div
          className={cn(
            "flex flex-wrap items-center justify-between gap-2 rounded-xl border px-3.5 py-2 text-xs",
            isDark
              ? "border-blue-900/60 bg-blue-950/40 text-blue-200"
              : "border-blue-200 bg-blue-50/80 text-slate-700",
          )}
        >
          <span>
            Seluruh <strong>{visibleSkus.length} SKU</strong> di halaman ini telah dipilih.
          </span>
          <button
            type="button"
            onClick={selectAllFiltered}
            className="font-bold text-[#007AFF] hover:underline"
          >
            Pilih seluruh {skus.length.toLocaleString("id-ID")} SKU di semua halaman
          </button>
        </div>
      )}

      <div
        className={cn(
          "overflow-hidden rounded-2xl border",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
        )}
      >
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead
              className={cn(
                "border-b text-[11px] uppercase",
                isDark ? "border-slate-800 bg-slate-950/60 text-slate-400" : "border-slate-200 bg-slate-50 text-slate-500",
              )}
            >
              <tr>
                <th className="px-3 py-2.5">
                  <label className="inline-flex cursor-pointer items-center gap-1.5 select-none">
                    <input
                      type="checkbox"
                      aria-label="Pilih semua di halaman ini"
                      checked={allVisibleSelected}
                      ref={(el) => {
                        if (el) el.indeterminate = someVisibleSelected && !allVisibleSelected;
                      }}
                      onChange={toggleVisiblePage}
                      className="h-3.5 w-3.5 cursor-pointer rounded border-slate-300 text-[#007AFF]"
                    />
                    <span>Pilih</span>
                  </label>
                </th>
                <th className="px-3 py-2.5">Produk / Variasi / PO</th>
                <th className="px-3 py-2.5" title={PROFIT_IMPACT_HELP}>Prioritas Profit</th>
                <th className="px-3 py-2.5 text-right">Daily Demand</th>
                <th className="px-3 py-2.5 text-right">Lead Time</th>
                <th className="px-3 py-2.5 text-right">Safety Stock</th>
                <th className="px-3 py-2.5 text-right">Reorder Point</th>
                <th className="px-3 py-2.5 text-right">Projected Inv Pos</th>
                <th className="px-3 py-2.5 text-right">Replenishment Qty</th>
                <th className="px-3.5 py-2.5">Required Order Date</th>
              </tr>
            </thead>
            <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
              {visibleSkus.map((s) => (
                <tr key={s.variant_id} className={isDark ? "hover:bg-slate-800/40" : "hover:bg-blue-50/40"}>
                  <td className="px-3 py-2.5">
                    <input
                      type="checkbox"
                      checked={selectedSet.has(s.variant_id)}
                      onChange={() => toggleID(s.variant_id)}
                      className="h-3.5 w-3.5 cursor-pointer rounded border-slate-300 text-[#007AFF]"
                    />
                  </td>
                  <td className="max-w-[240px] cursor-pointer px-3 py-2.5" onClick={() => openSKUDrawer(s)}>
                    <div className="flex items-center gap-2"><ProductThumb src={s.image_url} alt={s.product_name} size={36} /><div className="min-w-0"><p className="font-mono font-bold text-[#007AFF]">{s.sku}</p><p className="truncate text-[11px] text-slate-500">{s.product_name}{s.variant_name ? ` · ${s.variant_name}` : ""}</p><p className="text-[10px] text-slate-500">{s.incoming_stock > 0 ? `PO berjalan · ${s.incoming_stock} unit masuk` : "Tidak ada PO masuk"}</p></div></div>
                  </td>
                  <td className="px-3 py-2.5">
                    <ProfitImpact priority={s.profit_priority} impact={s.profit_impact} unitProfit={s.unit_profit} muted="text-slate-500" />
                    <StockInfo sku={s} />
                  </td>
                  <td className="px-3 py-2.5 text-right tabular-nums">{s.forecast_daily_demand.toFixed(2)}/hr</td>
                  <td className="px-3 py-2.5 text-right tabular-nums">{s.supplier_lead_time_days} hari</td>
                  <td className="px-3 py-2.5 text-right tabular-nums">{s.recommended_safety_stock}</td>
                  <td className="px-3 py-2.5 text-right font-bold tabular-nums">{s.calculated_reorder_point} unit</td>
                  <td className="px-3 py-2.5 text-right font-semibold tabular-nums">
                    {s.projected_inventory_position} unit
                  </td>
                  <td className="px-3 py-2.5 text-right tabular-nums">
                    {s.replenishment_needed ? (
                      <span className="font-bold text-rose-600">+{s.recommended_order_qty} unit</span>
                    ) : (
                      <span className="text-emerald-600">Cukup</span>
                    )}
                  </td>
                  <td className="px-3.5 py-2.5 font-mono text-[11px]">{s.required_purchase_date}</td>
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

      {/* Sent Replenishment Queue to PROViO Procure */}
      {(report.replenishment_queue ?? []).length > 0 && (
        <div
          className={cn(
            "rounded-2xl border p-4",
            isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
          )}
        >
          <h3 className="text-sm font-bold">Riwayat Pengiriman Rekomendasi ke PROViO Procure</h3>
          <div className="mt-2.5 space-y-2 text-xs">
            {report.replenishment_queue.slice(0, 8).map((rq) => (
              <div
                key={rq.id}
                className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200/70 p-2.5 dark:border-slate-800"
              >
                <div>
                  <span className="font-mono font-bold text-[#007AFF]">{rq.recommendation_code}</span> ·{" "}
                  <strong>{rq.sku}</strong> ({rq.product_name})
                </div>
                <div className="tabular-nums">
                  Qty: <strong>+{rq.recommended_qty} unit</strong> · Est. {fmtIDR(rq.recommended_qty * rq.estimated_unit_cost)} · Target Order:{" "}
                  {rq.required_purchase_date} ·{" "}
                  <span className="rounded bg-blue-500/10 px-2 py-0.5 text-[10.5px] font-bold text-[#007AFF]">
                    {rq.status}
                  </span>
                </div>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

// ============================================================================
// Section 11: Safety Stock (4 Methods + Global Lead Time & Per-SKU Configuration)
// ============================================================================
function SafetyStockBody() {
  const { report, isDark } = useDemandEngine();
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState<SKUDemandProfile | null>(null);
  const [method, setMethod] = useState("STATISTICAL");
  const [svcLevel, setSvcLevel] = useState(95);
  const [leadTime, setLeadTime] = useState(14);
  const [applyLeadTimeToAllFromModal, setApplyLeadTimeToAllFromModal] = useState(false);
  const [fixedUnits, setFixedUnits] = useState(20);
  const [dosDays, setDosDays] = useState(5);

  const [globalLeadTime, setGlobalLeadTime] = useState(14);
  const [overrideAllSkus, setOverrideAllSkus] = useState(true);

  const [msg, setMsg] = useState<string | null>(null);
  const [page, setPage] = useState(1);
  const [sortBy, setSortBy] = useState<"sku" | "current" | "recommended" | "lead">("sku");
  const pageSize = 20;

  useEffect(() => {
    if (report?.settings?.default_lead_time_days) {
      setGlobalLeadTime(report.settings.default_lead_time_days);
    }
  }, [report?.settings?.default_lead_time_days]);

  const bulkLeadTimeMut = useMutation({
    mutationFn: (vars: { days: number; overrideAll: boolean }) =>
      api("/demand/lead-time/bulk", {
        method: "PUT",
        body: {
          lead_time_days: vars.days,
          override_all: vars.overrideAll,
        },
      }),
    onSuccess: (_res, vars) => {
      const count = report?.skus?.length ?? 0;
      setMsg(
        vars.overrideAll
          ? `Lead Time ${vars.days} hari berhasil diterapkan seragam ke keseluruhan produk (${count.toLocaleString("id-ID")} SKU).`
          : `Default Lead Time keseluruhan produk berhasil diperbarui menjadi ${vars.days} hari.`,
      );
      queryClient.invalidateQueries({ queryKey: ["sentrix-demand-report"] });
    },
    onError: (err) => setMsg(errorMessage(err)),
  });

  const saveMut = useMutation({
    mutationFn: async () => {
      if (!editing) throw new Error("No SKU");
      if (applyLeadTimeToAllFromModal) {
        await api("/demand/lead-time/bulk", {
          method: "PUT",
          body: {
            lead_time_days: leadTime,
            override_all: true,
          },
        });
      }
      return api("/demand/sku-configs", {
        method: "PUT",
        body: {
          variant_id: editing.variant_id,
          warehouse_id: editing.warehouse_id || "",
          safety_method: method,
          service_level_pct: svcLevel,
          lead_time_days: applyLeadTimeToAllFromModal ? undefined : leadTime,
          fixed_safety_units: fixedUnits,
          days_of_supply_safety: dosDays,
        },
      });
    },
    onSuccess: () => {
      setMsg(
        applyLeadTimeToAllFromModal
          ? `Lead Time ${leadTime} hari berhasil diterapkan ke keseluruhan produk & konfigurasi Safety Stock disimpan.`
          : "Konfigurasi Safety Stock per-SKU berhasil disimpan.",
      );
      setEditing(null);
      setApplyLeadTimeToAllFromModal(false);
      queryClient.invalidateQueries({ queryKey: ["sentrix-demand-report"] });
    },
    onError: (err) => setMsg(errorMessage(err)),
  });

  if (!report) return null;
  const skus = [...(report.skus ?? [])].sort((a, b) => sortBy === "current" ? b.current_safety_stock - a.current_safety_stock : sortBy === "recommended" ? b.recommended_safety_stock - a.recommended_safety_stock : sortBy === "lead" ? b.supplier_lead_time_days - a.supplier_lead_time_days : a.sku.localeCompare(b.sku));

  return (
    <div className="space-y-4">
      {msg && (
        <div className="flex items-center justify-between rounded-xl border border-blue-200 bg-blue-50 p-3 text-xs font-semibold text-[#007AFF]">
          <span className="inline-flex items-center gap-2">
            <CheckCircle2 className="h-4 w-4 shrink-0" />
            {msg}
          </span>
          <button
            type="button"
            onClick={() => setMsg(null)}
            className="ml-3 text-[11px] font-bold text-slate-500 hover:text-slate-800"
          >
            Tutup
          </button>
        </div>
      )}

      {/* Pengaturan Lead Time Keseluruhan Produk */}
      <label className="flex items-center gap-2 text-xs font-semibold text-slate-600">Urutkan:
        <select value={sortBy} onChange={(e) => { setSortBy(e.target.value as typeof sortBy); setPage(1); }} className="rounded-lg border border-slate-200 bg-white px-2.5 py-1.5"><option value="sku">SKU A–Z</option><option value="current">Safety stock saat ini</option><option value="recommended">Safety stock rekomendasi</option><option value="lead">Lead time</option></select>
      </label>
      <div
        className={cn(
          "rounded-2xl border p-4",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
        )}
      >
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="max-w-xl">
            <div className="flex items-center gap-2">
              <div className="flex h-8 w-8 items-center justify-center rounded-xl bg-[#007AFF]/10 text-[#007AFF]">
                <Clock className="h-4 w-4" />
              </div>
              <div>
                <h3 className="text-sm font-bold">Lead Time (Hari) — Keseluruhan Produk</h3>
                <p className="text-xs text-slate-500">
                  Atur waktu tunggu kedatangan barang (Supplier Lead Time) secara massal untuk seluruh{" "}
                  <strong>{skus.length.toLocaleString("id-ID")} SKU</strong> sekaligus.
                </p>
              </div>
            </div>

            <label className="mt-3 inline-flex cursor-pointer items-center gap-2 text-xs text-slate-600 dark:text-slate-300">
              <input
                type="checkbox"
                checked={overrideAllSkus}
                onChange={(e) => setOverrideAllSkus(e.target.checked)}
                className="h-3.5 w-3.5 rounded border-slate-300 text-[#007AFF] focus:ring-[#007AFF]"
              />
              <span>
                Seragamkan ke seluruh produk (reset override SKU & abaikan lead time PO historis)
              </span>
            </label>
          </div>

          <div className="flex flex-wrap items-center gap-2.5">
            <div className="flex items-center gap-1 rounded-xl border border-slate-200/80 bg-slate-50/80 p-1 dark:border-slate-800 dark:bg-slate-950/50">
              {[3, 7, 14, 21, 30].map((preset) => (
                <button
                  key={preset}
                  type="button"
                  onClick={() => setGlobalLeadTime(preset)}
                  className={cn(
                    "rounded-lg px-2.5 py-1 text-[11.5px] font-bold transition",
                    globalLeadTime === preset
                      ? "bg-[#007AFF] text-white shadow-2xs"
                      : "text-slate-600 hover:bg-slate-200/60 dark:text-slate-300 dark:hover:bg-slate-800",
                  )}
                >
                  {preset}h
                </button>
              ))}
            </div>

            <div className="flex items-center gap-1.5">
              <input
                type="number"
                min={1}
                max={365}
                value={globalLeadTime}
                onChange={(e) => setGlobalLeadTime(Math.max(1, Math.min(365, Number(e.target.value) || 1)))}
                aria-label="Lead Time Keseluruhan Produk (Hari)"
                className={cn(
                  "h-9 w-20 rounded-xl border px-3 text-right text-xs font-bold tabular-nums focus:border-[#007AFF] focus:outline-none",
                  isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-300 bg-white text-slate-900",
                )}
              />
              <span className="text-xs font-semibold text-slate-500">Hari</span>
            </div>

            <button
              type="button"
              disabled={bulkLeadTimeMut.isPending}
              onClick={() => bulkLeadTimeMut.mutate({ days: globalLeadTime, overrideAll: overrideAllSkus })}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-xs font-semibold text-white shadow-xs transition hover:bg-[#0062CC] disabled:opacity-60"
            >
              {bulkLeadTimeMut.isPending ? (
                <Loader2 className="h-3.5 w-3.5 animate-spin" />
              ) : (
                <Save className="h-3.5 w-3.5" />
              )}
              Terapkan ke Seluruh Produk
            </button>
          </div>
        </div>
      </div>

      <div
        className={cn(
          "overflow-hidden rounded-2xl border",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
        )}
      >
        <div className="border-b px-4 py-3" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
          <h3 className="text-sm font-bold">Safety Stock Optimization (4 Calculation Methods)</h3>
          <p className="text-xs text-slate-500">
            Mendukung <strong>FIXED</strong>, <strong>DAYS_OF_SUPPLY</strong>, <strong>DEMAND_VARIABILITY</strong>, dan <strong>STATISTICAL</strong> (distribusi gabungan variabilitas permintaan & lead time).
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
                <th className="px-3.5 py-2.5">Produk / Variasi / PO</th>
                <th className="px-3 py-2.5 text-right">Lead Time</th>
                <th className="px-3 py-2.5 text-right">Current Safety</th>
                <th className="px-3 py-2.5 text-right">Recommended Safety</th>
                <th className="px-3 py-2.5 text-right">Service Level</th>
                <th className="px-3 py-2.5">Method</th>
                <th className="px-3 py-2.5">Penjelasan Perhitungan</th>
                <th className="px-3.5 py-2.5 text-right">Atur</th>
              </tr>
            </thead>
            <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
              {skus.slice((page - 1) * pageSize, page * pageSize).map((s) => (
                <tr key={s.variant_id} className={isDark ? "hover:bg-slate-800/40" : "hover:bg-slate-50"}>
                  <td className="max-w-[240px] px-3.5 py-2.5">
                    <div className="flex items-center gap-2"><ProductThumb src={s.image_url} alt={s.product_name} size={36} /><div className="min-w-0"><p className="font-mono font-bold text-[#007AFF]">{s.sku}</p><p className="truncate text-[11px] text-slate-500">{s.product_name}{s.variant_name ? ` · ${s.variant_name}` : ""}</p><p className="text-[10px] text-slate-500">{s.incoming_stock > 0 ? `PO berjalan · ${s.incoming_stock} unit masuk` : "Tidak ada PO masuk"}</p></div></div>
                  </td>
                  <td className="px-3 py-2.5 text-right font-semibold tabular-nums">
                    {s.supplier_lead_time_days} hari
                  </td>
                  <td className="px-3 py-2.5 text-right tabular-nums">{s.current_safety_stock} unit</td>
                  <td className="px-3 py-2.5 text-right font-bold text-[#007AFF] tabular-nums">
                    {s.recommended_safety_stock} unit
                  </td>
                  <td className="px-3 py-2.5 text-right font-semibold tabular-nums">
                    {s.service_level_pct.toFixed(1)}%
                  </td>
                  <td className="px-3 py-2.5">
                    <span className="rounded bg-blue-500/10 px-2 py-0.5 font-mono text-[10px] font-bold text-[#007AFF]">
                      {s.safety_stock_method}
                    </span>
                  </td>
                  <td className="max-w-sm px-3 py-2.5 text-[11px] text-slate-500">{s.safety_explanation}</td>
                  <td className="px-3.5 py-2.5 text-right">
                    <button
                      type="button"
                      onClick={() => {
                        setEditing(s);
                        setMethod(s.safety_stock_method);
                        setSvcLevel(s.service_level_pct);
                        setLeadTime(s.supplier_lead_time_days);
                        setApplyLeadTimeToAllFromModal(false);
                      }}
                      className="inline-flex items-center gap-1 rounded-lg border border-slate-300/70 px-2.5 py-1 text-[11px] font-semibold text-[#007AFF] hover:bg-blue-50"
                    >
                      <Sliders className="h-3 w-3" /> Konfigurasi
                    </button>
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

      {editing && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4" onClick={() => setEditing(null)}>
          <div
            onClick={(e) => e.stopPropagation()}
            className={cn(
              "w-full max-w-md rounded-2xl border p-5 shadow-2xl",
              isDark ? "border-slate-800 bg-slate-900 text-white" : "border-slate-200 bg-white text-slate-900",
            )}
          >
            <h3 className="text-base font-bold">Konfigurasi Safety Stock — {editing.sku}</h3>
            <p className="text-xs text-slate-500">{editing.product_name}</p>

            <div className="mt-4 space-y-3 text-xs">
              <div>
                <label className="mb-1 block font-semibold">Metode Perhitungan</label>
                <select
                  value={method}
                  onChange={(e) => setMethod(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 bg-transparent px-2.5 py-1.5"
                >
                  <option value="STATISTICAL">STATISTICAL (Gabungan Demand & Lead Time)</option>
                  <option value="DEMAND_VARIABILITY">DEMAND_VARIABILITY (Z × σ_d × √LT)</option>
                  <option value="DAYS_OF_SUPPLY">DAYS_OF_SUPPLY (Demand × Hari Buffer)</option>
                  <option value="FIXED">FIXED (Nilai Tetap)</option>
                </select>
              </div>
              <div className="grid grid-cols-2 gap-2.5">
                <div>
                  <label className="mb-1 block font-semibold">Service Level (%)</label>
                  <input
                    type="number"
                    min={80}
                    max={99.9}
                    step={0.5}
                    value={svcLevel}
                    onChange={(e) => setSvcLevel(Number(e.target.value))}
                    className="w-full rounded-lg border border-slate-300 bg-transparent px-2.5 py-1.5"
                  />
                </div>
                <div>
                  <label className="mb-1 block font-semibold">Lead Time (Hari)</label>
                  <input
                    type="number"
                    min={1}
                    max={365}
                    value={leadTime}
                    onChange={(e) => setLeadTime(Math.max(1, Math.min(365, Number(e.target.value) || 1)))}
                    className="w-full rounded-lg border border-slate-300 bg-transparent px-2.5 py-1.5"
                  />
                </div>
                <div className="col-span-2">
                  <label className="inline-flex cursor-pointer items-center gap-2 rounded-lg border border-slate-200/80 bg-slate-50/70 px-3 py-2 text-[11.5px] font-medium dark:border-slate-800 dark:bg-slate-950/50">
                    <input
                      type="checkbox"
                      checked={applyLeadTimeToAllFromModal}
                      onChange={(e) => setApplyLeadTimeToAllFromModal(e.target.checked)}
                      className="h-3.5 w-3.5 rounded border-slate-300 text-[#007AFF]"
                    />
                    <span>Terapkan Lead Time ({leadTime} hari) ini untuk keseluruhan produk</span>
                  </label>
                </div>
                {method === "FIXED" && (
                  <div className="col-span-2">
                    <label className="mb-1 block font-semibold">Fixed Safety Stock (Unit)</label>
                    <input
                      type="number"
                      min={0}
                      value={fixedUnits}
                      onChange={(e) => setFixedUnits(Number(e.target.value))}
                      className="w-full rounded-lg border border-slate-300 bg-transparent px-2.5 py-1.5"
                    />
                  </div>
                )}
                {method === "DAYS_OF_SUPPLY" && (
                  <div className="col-span-2">
                    <label className="mb-1 block font-semibold">Days of Supply Buffer (Hari)</label>
                    <input
                      type="number"
                      min={1}
                      value={dosDays}
                      onChange={(e) => setDosDays(Number(e.target.value))}
                      className="w-full rounded-lg border border-slate-300 bg-transparent px-2.5 py-1.5"
                    />
                  </div>
                )}
              </div>
            </div>

            <div className="mt-5 flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setEditing(null)}
                className="rounded-xl border border-slate-300 px-3.5 py-1.5 text-xs font-semibold"
              >
                Batal
              </button>
              <button
                type="button"
                disabled={saveMut.isPending}
                onClick={() => saveMut.mutate()}
                className="inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 py-1.5 text-xs font-semibold text-white"
              >
                <Save className="h-3.5 w-3.5" /> Simpan SKU Config
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

export function StockCoverageView() {
  return (
    <DemandShell
      title="Stock Coverage"
      breadcrumb="Stock Coverage"
      description="Ketahanan stok siap jual (Available Stock ÷ Forecast Daily Demand) dengan pemisahan tegas dari Incoming PO."
    >
      <StockCoverageBody />
    </DemandShell>
  );
}

export function StockoutPredictionView() {
  return (
    <DemandShell
      title="Stockout Prediction"
      breadcrumb="Stockout Prediction"
      description="Deteksi dini tanggal estimasi kehabisan stok (CRITICAL, HIGH, MEDIUM, LOW) beserta rekomendasi tindak lanjut."
    >
      <StockoutPredictionBody />
    </DemandShell>
  );
}

export function ReorderPointView() {
  return (
    <DemandShell
      title="Reorder Point & Replenishment"
      breadcrumb="Reorder Point"
      description="Perhitungan titik pemesanan ulang berbasis Lead Time Supplier & Safety Stock, terhubung ke PROViO Procure."
    >
      <ReorderPointBody />
    </DemandShell>
  );
}

export function SafetyStockView() {
  return (
    <DemandShell
      title="Safety Stock"
      breadcrumb="Safety Stock"
      description="Penentuan stok pengaman per SKU & warehouse untuk mengantisipasi fluktuasi permintaan iklan dan variasi lead time."
    >
      <SafetyStockBody />
    </DemandShell>
  );
}

/**
 * Stock of a SKU under its profit priority, judged against the supplier lead time: stock
 * that runs out before a new order can arrive is not safe, however many days it lasts.
 */
function StockInfo({
  sku: s,
}: {
  sku: {
    available_stock: number;
    on_hand_stock: number;
    reserved_stock: number;
    incoming_stock: number;
    stock_coverage_days: number;
    forecast_daily_demand: number;
    supplier_lead_time_days: number;
    recommended_safety_stock: number;
  };
}) {
  const daily = s.forecast_daily_demand;
  const lead = s.supplier_lead_time_days;
  const days = s.stock_coverage_days;
  const safetyDays = daily > 0 ? s.recommended_safety_stock / daily : 0;
  const withPO = daily > 0 ? (s.available_stock + s.incoming_stock) / daily : Infinity;
  let label: string;
  let tone: string;
  let extra = "";
  if (s.available_stock <= 0) {
    label = "Habis";
    tone = "bg-rose-500/15 text-rose-600";
  } else if (daily > 0 && days < lead) {
    if (s.incoming_stock > 0 && withPO >= lead) {
      label = "Menunggu PO";
      tone = "bg-amber-500/15 text-amber-700";
      extra = `PO ${s.incoming_stock} unit menutup lead time`;
    } else {
      label = "Habis sebelum barang datang";
      tone = "bg-rose-500/15 text-rose-600";
      extra = `kosong ±${Math.ceil(lead - (s.incoming_stock > 0 ? withPO : days))} hari`;
    }
  } else if (daily > 0 && days < lead + safetyDays) {
    label = "Pesan sekarang";
    tone = "bg-amber-500/15 text-amber-700";
  } else {
    label = "Aman";
    tone = "bg-emerald-500/15 text-emerald-700";
  }
  const cover = days > 0 && days < 999 ? `cukup ${Math.round(days)} hari` : "";
  return (
    <div
      className="mt-1 whitespace-nowrap text-[10.5px] tabular-nums text-slate-500"
      title={`Stok fisik ${s.on_hand_stock}, dipesan ${s.reserved_stock}, tersedia ${s.available_stock}${s.incoming_stock > 0 ? `, PO masuk ${s.incoming_stock}` : ""} · lead time ${lead} hari, safety stock ${s.recommended_safety_stock} unit`}
    >
      <span className={cn("rounded px-1.5 py-0.5 font-bold", tone)}>{label}</span>
      <p className="mt-0.5">
        Stok {s.available_stock}
        {cover && ` · ${cover}`} · lead time {lead} hari
      </p>
      {extra && <p className={tone.includes("rose") ? "text-rose-600" : "text-amber-700"}>{extra}</p>}
    </div>
  );
}
