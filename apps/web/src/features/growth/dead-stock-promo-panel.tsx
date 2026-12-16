"use client";

import {
  AlertTriangle,
  ArchiveRestore,
  ArrowDownWideNarrow,
  BadgePercent,
  CheckSquare,
  Coins,
  Layers,
  PackagePlus,
  PackageX,
  Search,
  Sparkles,
  Square,
  Zap,
} from "lucide-react";
import Link from "next/link";
import { useMemo, useState } from "react";
import {
  KINDS,
  rupiah,
  type DeadStockItem,
  type Kind,
  type Overview,
  type PromoDraft,
} from "@/features/growth/promotions-api";
import { ProductThumb } from "@/features/purchase/ui";
import { cn, formatNumber } from "@/lib/utils/format";

type TierFilter = "ALL" | "DEAD" | "OVERSTOCK";
type ValueBasis = "PRIORITY_COST" | "RETAIL_VALUE" | "STOCK_UNITS";

export function buildSingleDeadStockDraft(
  item: DeadStockItem,
  overview: Overview,
): Partial<PromoDraft> & { kind: Kind } {
  const bestSeller = findBestAnchor(overview, [item.product_id]);
  const pct = Math.max(5, item.recommended_discount_pct || 10);
  const shortLabel = item.name.slice(0, 18).trim();

  if (item.suggested_kind === "ADD_ON" && (item.anchor_product_id || bestSeller)) {
    const anchorId = item.anchor_product_id || bestSeller!.id;
    return {
      kind: "ADD_ON",
      name: `Tebus Hemat ${pct}%`,
      product_ids: [anchorId],
      add_on_ids: [item.product_id],
      percent: pct,
      buyer_limit: 1,
    };
  }
  if (item.suggested_kind === "FLASH_SALE") {
    return {
      kind: "FLASH_SALE",
      product_ids: [item.product_id],
      percent: pct,
      quantity: Math.min(Math.max(5, item.stock), 30),
      buyer_limit: 5,
    };
  }
  if (item.suggested_kind === "BUNDLE") {
    return {
      kind: "BUNDLE",
      name: `Beli 2 Hemat ${pct}%`,
      product_ids: [item.product_id],
      percent: Math.min(pct, 20),
      min_items: 2,
      buyer_limit: 10,
    };
  }
  return {
    kind: "DISCOUNT",
    name: `Clearance ${shortLabel}`.slice(0, 40),
    product_ids: [item.product_id],
    percent: pct,
  };
}

function findBestAnchor(overview: Overview, excludeIds: string[]) {
  const excluded = new Set(excludeIds);
  const candidates = overview.products.filter((p) => p.stock > 0 && !excluded.has(p.id));
  if (candidates.length === 0) return null;
  return candidates.sort((a, b) => b.orders_30d - a.orders_30d || b.units_30d - a.units_30d)[0];
}

function chooseSafeBatchDiscount(items: DeadStockItem[], fallback = 10): number {
  const withSafe = items.filter((x) => x.cost !== null && x.max_safe_discount_pct > 0);
  if (withSafe.length === 0) return fallback;
  const minMaxSafe = Math.min(...withSafe.map((x) => x.max_safe_discount_pct));
  const avgRec = Math.round(
    withSafe.reduce((acc, x) => acc + x.recommended_discount_pct, 0) / withSafe.length,
  );
  return Math.max(5, Math.min(25, minMaxSafe, avgRec || fallback));
}

export function DeadStockPromoPanel({
  overview,
  isDark,
  canWrite,
  onCreatePromo,
}: {
  overview: Overview;
  isDark: boolean;
  canWrite: boolean;
  onCreatePromo: (draft: Partial<PromoDraft> & { kind: Kind }) => void;
}) {
  const items = useMemo(() => overview.dead_stock ?? [], [overview.dead_stock]);
  const [tier, setTier] = useState<TierFilter>("ALL");
  const [basis, setBasis] = useState<ValueBasis>("PRIORITY_COST");
  const [search, setSearch] = useState("");
  const [selectedIds, setSelectedIds] = useState<string[]>([]);

  const muted = isDark ? "text-slate-400" : "text-slate-500";
  const heading = isDark ? "text-slate-100" : "text-slate-900";
  const card = cn(
    "rounded-2xl border",
    isDark ? "border-slate-800 bg-slate-900/75" : "border-slate-200 bg-white",
  );

  const summary = useMemo(() => {
    let totalPriorityValue = 0;
    let totalCostKnown = 0;
    let totalRetailValue = 0;
    let totalStockUnits = 0;
    let totalDeadUnits = 0;
    let pureDeadCount = 0;
    let overstockCount = 0;
    let estCashRecovery = 0;
    let missingHppCount = 0;

    for (const it of items) {
      totalPriorityValue += it.stock_value;
      if (it.stock_cost_value !== null) {
        totalCostKnown += it.stock_cost_value;
      } else {
        missingHppCount += 1;
      }
      totalRetailValue += it.stock_retail_value;
      totalStockUnits += it.stock;
      totalDeadUnits += it.dead_units;
      estCashRecovery += it.est_cash_recovery;
      if (it.tier === "DEAD") pureDeadCount += 1;
      else overstockCount += 1;
    }

    const topItem = items[0] ?? null;
    return {
      totalPriorityValue,
      totalCostKnown,
      totalRetailValue,
      totalStockUnits,
      totalDeadUnits,
      pureDeadCount,
      overstockCount,
      estCashRecovery,
      missingHppCount,
      topItem,
    };
  }, [items]);

  const sortedFiltered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return [...items]
      .filter((it) => {
        if (tier !== "ALL" && it.tier !== tier) return false;
        if (!q) return true;
        return `${it.name} ${it.sku}`.toLowerCase().includes(q);
      })
      .sort((a, b) => {
        if (basis === "RETAIL_VALUE") {
          return b.stock_retail_value - a.stock_retail_value || b.stock_value - a.stock_value;
        }
        if (basis === "STOCK_UNITS") {
          return b.stock - a.stock || b.stock_value - a.stock_value;
        }
        return b.stock_value - a.stock_value || b.stock_retail_value - a.stock_retail_value;
      });
  }, [items, tier, basis, search]);

  const selectedSet = useMemo(() => new Set(selectedIds), [selectedIds]);
  const selectedItems = useMemo(
    () => sortedFiltered.filter((it) => selectedSet.has(it.product_id)),
    [sortedFiltered, selectedSet],
  );

  const toggleOne = (id: string) => {
    setSelectedIds((prev) =>
      prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id],
    );
  };

  const selectTopPriority = (limit = 10) => {
    setSelectedIds(sortedFiltered.slice(0, limit).map((x) => x.product_id));
  };

  const launchBatchPromo = (kind: Kind, sourceItems?: DeadStockItem[]) => {
    const pool = (sourceItems && sourceItems.length > 0 ? sourceItems : selectedItems).filter(
      (x) => x.stock > 0,
    );
    if (pool.length === 0) return;

    if (kind === "ADD_ON") {
      const addOnTargets = pool.slice(0, 15);
      const anchor = findBestAnchor(
        overview,
        addOnTargets.map((x) => x.product_id),
      );
      const pct = chooseSafeBatchDiscount(addOnTargets, 12);
      onCreatePromo({
        kind: "ADD_ON",
        name: `Tebus Hemat Dead Stock ${pct}%`.slice(0, 40),
        product_ids: anchor ? [anchor.id] : [],
        add_on_ids: addOnTargets.map((x) => x.product_id),
        percent: pct,
        buyer_limit: 2,
      });
      return;
    }

    if (kind === "FLASH_SALE") {
      const flashTargets = pool.slice(0, 10);
      const pct = chooseSafeBatchDiscount(flashTargets, 12);
      const minStock = Math.max(1, Math.min(...flashTargets.map((x) => x.stock), 20));
      onCreatePromo({
        kind: "FLASH_SALE",
        product_ids: flashTargets.map((x) => x.product_id),
        percent: pct,
        quantity: minStock,
        buyer_limit: 5,
      });
      return;
    }

    if (kind === "BUNDLE") {
      const bundleTargets = pool.slice(0, 15);
      const pct = Math.min(15, chooseSafeBatchDiscount(bundleTargets, 8));
      onCreatePromo({
        kind: "BUNDLE",
        name: `Beli 2 Hemat ${pct}%`,
        product_ids: bundleTargets.map((x) => x.product_id),
        percent: pct,
        min_items: 2,
        buyer_limit: 10,
      });
      return;
    }

    const discountTargets = pool.slice(0, 20);
    const pct = chooseSafeBatchDiscount(discountTargets, 10);
    onCreatePromo({
      kind: "DISCOUNT",
      name: `Clearance Prioritas Stok ${pct}%`,
      product_ids: discountTargets.map((x) => x.product_id),
      percent: pct,
    });
  };

  // Pre-filtered top safe candidates for 1-click priority campaign buttons
  const topSafeDiscountPool = useMemo(() => {
    const safe = items.filter(
      (x) => !x.on_sale && (x.cost === null || x.max_safe_discount_pct >= 5),
    );
    return (safe.length > 0 ? safe : items).slice(0, 15);
  }, [items]);

  const topFlashPool = useMemo(() => {
    const highStock = items.filter(
      (x) => x.stock >= 5 && (x.cost === null || x.max_safe_discount_pct >= 8),
    );
    return (highStock.length > 0 ? highStock : items).slice(0, 10);
  }, [items]);

  if (items.length === 0) {
    return (
      <section className={cn(card, "px-5 py-12 text-center")}>
        <ArchiveRestore className="mx-auto h-9 w-9 text-emerald-500" />
        <h2 className={cn("mt-3 text-[15px] font-bold", heading)}>
          Tidak Ada Barang Dead Stock Berstok Aktif
        </h2>
        <p className={cn("mx-auto mt-1 max-w-lg text-[12.5px]", muted)}>
          Seluruh produk aktif yang memiliki stok di toko ini bergerak sehat dalam 30–90 hari terakhir.
        </p>
      </section>
    );
  }

  return (
    <div className="space-y-4">
      {/* Header Banner */}
      <section className={cn(card, "p-4 sm:p-5")}>
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="max-w-2xl">
            <div className="inline-flex items-center gap-2">
              <span
                className={cn(
                  "flex h-9 w-9 items-center justify-center rounded-xl",
                  isDark
                    ? "bg-amber-500/15 text-amber-300"
                    : "bg-amber-100 text-amber-700",
                )}
              >
                <PackageX className="h-4.5 w-4.5" />
              </span>
              <div>
                <h2 className={cn("text-[15px] font-bold", heading)}>
                  Prioritas Promo Barang Dead Stock — Nilai Stok Tertinggi
                </h2>
                <p className={cn("text-[12px]", muted)}>
                  Mengurutkan stok mati (0 terjual) dan overstock (&gt;90 hari) mulai dari modal stok tertahan paling besar agar pencairan kas maksimal tanpa jual rugi.
                </p>
              </div>
            </div>
          </div>

          {/* 1-Click Quick Priority Campaign Actions */}
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              disabled={!canWrite || topSafeDiscountPool.length === 0}
              onClick={() => launchBatchPromo("DISCOUNT", topSafeDiscountPool)}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-3.5 text-[12px] font-semibold text-white shadow-2xs transition hover:bg-[#0062CC] disabled:opacity-45"
            >
              <BadgePercent className="h-3.5 w-3.5" />
              <span>
                Diskon Top Prioritas ({topSafeDiscountPool.length} SKU)
              </span>
            </button>
            <button
              type="button"
              disabled={!canWrite || items.length === 0}
              onClick={() => launchBatchPromo("ADD_ON", items.slice(0, 10))}
              className={cn(
                "inline-flex h-9 items-center gap-1.5 rounded-xl border px-3 text-[12px] font-semibold transition disabled:opacity-45",
                isDark
                  ? "border-slate-700 bg-slate-800/80 text-slate-100 hover:bg-slate-800"
                  : "border-slate-300 bg-white text-slate-800 hover:bg-slate-50",
              )}
            >
              <PackagePlus className="h-3.5 w-3.5 text-[#007AFF]" />
              <span>Add-On × Produk Terlaris</span>
            </button>
            <button
              type="button"
              disabled={!canWrite || topFlashPool.length === 0}
              onClick={() => launchBatchPromo("FLASH_SALE", topFlashPool)}
              className={cn(
                "inline-flex h-9 items-center gap-1.5 rounded-xl border px-3 text-[12px] font-semibold transition disabled:opacity-45",
                isDark
                  ? "border-slate-700 bg-slate-800/80 text-slate-100 hover:bg-slate-800"
                  : "border-slate-300 bg-white text-slate-800 hover:bg-slate-50",
              )}
            >
              <Zap className="h-3.5 w-3.5 text-amber-500" />
              <span>Flash Sale Cuci Gudang</span>
            </button>
          </div>
        </div>

        {/* 4 Summary KPI Cards */}
        <div className="mt-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
          <div
            className={cn(
              "rounded-xl border p-3.5",
              isDark
                ? "border-amber-500/25 bg-amber-950/25"
                : "border-amber-200/80 bg-amber-50/70",
            )}
          >
            <p
              className={cn(
                "text-[11.5px] font-medium",
                isDark ? "text-amber-200/80" : "text-amber-900/75",
              )}
            >
              Total Nilai Stok Tertahan
            </p>
            <p
              className={cn(
                "mt-1 text-[19px] font-bold tabular-nums",
                isDark ? "text-amber-300" : "text-amber-900",
              )}
            >
              {rupiah(summary.totalPriorityValue)}
            </p>
            <p className={cn("mt-0.5 text-[11.5px]", muted)}>
              Nilai jual ritel {rupiah(summary.totalRetailValue)} · {formatNumber(items.length)} SKU
            </p>
          </div>

          <div
            className={cn(
              "rounded-xl border p-3.5",
              isDark
                ? "border-sky-500/25 bg-sky-950/25"
                : "border-sky-200/80 bg-sky-50/70",
            )}
          >
            <p
              className={cn(
                "text-[11.5px] font-medium",
                isDark ? "text-sky-200/80" : "text-sky-900/75",
              )}
            >
              Prioritas #1 Nilai Stok Tertinggi
            </p>
            <p
              className={cn(
                "mt-1 text-[19px] font-bold tabular-nums",
                isDark ? "text-sky-300" : "text-sky-900",
              )}
            >
              {summary.topItem ? rupiah(summary.topItem.stock_value) : "—"}
            </p>
            <p
              className={cn("mt-0.5 truncate text-[11.5px]", muted)}
              title={summary.topItem?.name}
            >
              {summary.topItem
                ? `${formatNumber(summary.topItem.stock)} pcs · ${summary.topItem.name}`
                : "—"}
            </p>
          </div>

          <div
            className={cn(
              "rounded-xl border p-3.5",
              isDark
                ? "border-slate-800 bg-slate-900/80"
                : "border-slate-200 bg-slate-50/75",
            )}
          >
            <p className={cn("text-[11.5px] font-medium", muted)}>
              Unit Stok Mati &amp; Mengendap
            </p>
            <p className={cn("mt-1 text-[19px] font-bold tabular-nums", heading)}>
              {formatNumber(summary.totalDeadUnits)} pcs
            </p>
            <p className={cn("mt-0.5 text-[11.5px]", muted)}>
              {formatNumber(summary.pureDeadCount)} SKU 0 terjual ·{" "}
              {formatNumber(summary.overstockCount)} SKU overstock &gt;90h
            </p>
          </div>

          <div
            className={cn(
              "rounded-xl border p-3.5",
              isDark
                ? "border-emerald-500/25 bg-emerald-950/25"
                : "border-emerald-200/80 bg-emerald-50/70",
            )}
          >
            <p
              className={cn(
                "text-[11.5px] font-medium",
                isDark ? "text-emerald-200/80" : "text-emerald-900/75",
              )}
            >
              Estimasi Pencairan Kas Bersih
            </p>
            <p
              className={cn(
                "mt-1 text-[19px] font-bold tabular-nums",
                isDark ? "text-emerald-300" : "text-emerald-800",
              )}
            >
              {rupiah(summary.estCashRecovery)}
            </p>
            <p className={cn("mt-0.5 text-[11.5px]", muted)}>
              Dana bersih setelah potongan Shopee &amp; biaya pesanan
            </p>
          </div>
        </div>

        {summary.missingHppCount > 0 && (
          <div
            className={cn(
              "mt-3 flex flex-wrap items-center justify-between gap-2 rounded-xl border px-3.5 py-2.5 text-[12px]",
              isDark
                ? "border-amber-500/30 bg-amber-950/30 text-amber-200"
                : "border-amber-200 bg-amber-50 text-amber-900",
            )}
          >
            <span className="inline-flex items-center gap-1.5">
              <AlertTriangle className="h-3.5 w-3.5 shrink-0" />
              {formatNumber(summary.missingHppCount)} SKU dead stock belum memiliki HPP, sehingga nilai stok dihitung dari harga jual dan batas diskon aman perlu dicek.
            </span>
            <Link href="/purchase/cost" className="font-bold underline">
              Lengkapi HPP
            </Link>
          </div>
        )}
      </section>

      {/* Filter, Value Sort Basis & Multi-select Toolbar */}
      <section className={cn(card, "overflow-hidden")}>
        <div
          className={cn(
            "flex flex-wrap items-center justify-between gap-3 border-b p-4 sm:px-5",
            isDark ? "border-slate-800" : "border-slate-200",
          )}
        >
          <div className="flex flex-wrap items-center gap-2">
            <div
              className={cn(
                "inline-flex rounded-xl p-1 text-[12px] font-semibold",
                isDark ? "bg-slate-800" : "bg-slate-100",
              )}
            >
              {(
                [
                  ["ALL", `Semua (${items.length})`],
                  ["DEAD", `0 Terjual (${summary.pureDeadCount})`],
                  ["OVERSTOCK", `Overstock >90h (${summary.overstockCount})`],
                ] as [TierFilter, string][]
              ).map(([key, label]) => (
                <button
                  key={key}
                  type="button"
                  onClick={() => setTier(key)}
                  className={cn(
                    "rounded-lg px-2.5 py-1 transition",
                    tier === key
                      ? isDark
                        ? "bg-slate-900 text-[#38BDF8] shadow-xs"
                        : "bg-white text-[#007AFF] shadow-xs"
                      : muted,
                  )}
                >
                  {label}
                </button>
              ))}
            </div>

            <label
              className={cn(
                "inline-flex h-8.5 items-center gap-1.5 rounded-xl border px-2.5 text-[12px] font-semibold",
                isDark
                  ? "border-slate-700 bg-slate-800/80 text-slate-200"
                  : "border-slate-200 bg-white text-slate-700",
              )}
            >
              <ArrowDownWideNarrow className="h-3.5 w-3.5 text-[#007AFF]" />
              <span className={muted}>Prioritas:</span>
              <select
                value={basis}
                onChange={(e) => setBasis(e.target.value as ValueBasis)}
                className="bg-transparent font-semibold focus:outline-none"
              >
                <option value="PRIORITY_COST">Nilai Modal Stok Tertinggi</option>
                <option value="RETAIL_VALUE">Nilai Jual Stok Tertinggi</option>
                <option value="STOCK_UNITS">Jumlah Unit Stok Terbanyak</option>
              </select>
            </label>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <div className="relative">
              <Search
                className={cn(
                  "pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2",
                  muted,
                )}
              />
              <input
                type="search"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="Cari nama / SKU dead stock…"
                className={cn(
                  "h-8.5 w-52 rounded-xl border pr-3 pl-8 text-[12px] focus:border-[#007AFF] focus:outline-none sm:w-60",
                  isDark
                    ? "border-slate-700 bg-slate-800/90 text-slate-100 placeholder:text-slate-500"
                    : "border-slate-200 bg-slate-50 text-slate-900 placeholder:text-slate-400",
                )}
              />
            </div>
            <button
              type="button"
              onClick={() =>
                selectedIds.length > 0 ? setSelectedIds([]) : selectTopPriority(10)
              }
              className={cn(
                "inline-flex h-8.5 items-center gap-1.5 rounded-xl border px-2.5 text-[12px] font-semibold transition",
                isDark
                  ? "border-slate-700 hover:bg-slate-800"
                  : "border-slate-200 hover:bg-slate-50",
              )}
            >
              {selectedIds.length > 0 ? (
                <>
                  <Square className="h-3.5 w-3.5" /> Reset ({selectedIds.length})
                </>
              ) : (
                <>
                  <CheckSquare className="h-3.5 w-3.5 text-[#007AFF]" /> Pilih Top 10 Nilai Tertinggi
                </>
              )}
            </button>
          </div>
        </div>

        {/* Batch Selection Action Strip */}
        {selectedItems.length > 0 && (
          <div
            className={cn(
              "flex flex-wrap items-center justify-between gap-3 border-b px-4 py-2.5 sm:px-5",
              isDark
                ? "border-sky-500/25 bg-sky-950/35"
                : "border-sky-200 bg-sky-50/90",
            )}
          >
            <div className="flex flex-wrap items-center gap-2 text-[12.5px]">
              <Coins className="h-4 w-4 text-[#007AFF]" />
              <span className="font-bold">
                {selectedItems.length} produk dead stock dipilih
              </span>
              <span className={muted}>
                · Total nilai stok{" "}
                <strong className={heading}>
                  {rupiah(
                    selectedItems.reduce((acc, x) => acc + x.stock_value, 0),
                  )}
                </strong>{" "}
                ({formatNumber(selectedItems.reduce((acc, x) => acc + x.stock, 0))} pcs)
              </span>
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              <button
                type="button"
                disabled={!canWrite}
                onClick={() => launchBatchPromo("DISCOUNT")}
                className="inline-flex h-8 items-center gap-1 rounded-lg bg-[#007AFF] px-3 text-[12px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-45"
              >
                <BadgePercent className="h-3.5 w-3.5" /> Buat Diskon
              </button>
              <button
                type="button"
                disabled={!canWrite}
                onClick={() => launchBatchPromo("ADD_ON")}
                className={cn(
                  "inline-flex h-8 items-center gap-1 rounded-lg border px-2.5 text-[12px] font-semibold disabled:opacity-45",
                  isDark
                    ? "border-slate-700 bg-slate-900 text-slate-100 hover:bg-slate-800"
                    : "border-slate-300 bg-white text-slate-800 hover:bg-slate-50",
                )}
              >
                <PackagePlus className="h-3.5 w-3.5 text-[#007AFF]" /> Add-On
              </button>
              <button
                type="button"
                disabled={!canWrite}
                onClick={() => launchBatchPromo("BUNDLE")}
                className={cn(
                  "inline-flex h-8 items-center gap-1 rounded-lg border px-2.5 text-[12px] font-semibold disabled:opacity-45",
                  isDark
                    ? "border-slate-700 bg-slate-900 text-slate-100 hover:bg-slate-800"
                    : "border-slate-300 bg-white text-slate-800 hover:bg-slate-50",
                )}
              >
                <Layers className="h-3.5 w-3.5 text-indigo-500" /> Bundle
              </button>
              <button
                type="button"
                disabled={!canWrite}
                onClick={() => launchBatchPromo("FLASH_SALE")}
                className={cn(
                  "inline-flex h-8 items-center gap-1 rounded-lg border px-2.5 text-[12px] font-semibold disabled:opacity-45",
                  isDark
                    ? "border-slate-700 bg-slate-900 text-slate-100 hover:bg-slate-800"
                    : "border-slate-300 bg-white text-slate-800 hover:bg-slate-50",
                )}
              >
                <Zap className="h-3.5 w-3.5 text-amber-500" /> Flash Sale
              </button>
            </div>
          </div>
        )}

        {/* Ranked Dead Stock Product List */}
        {sortedFiltered.length === 0 ? (
          <p className={cn("px-5 py-10 text-center text-[12.5px]", muted)}>
            Tidak ada produk dead stock yang cocok dengan filter pencarian.
          </p>
        ) : (
          <ul
            className={cn(
              "divide-y text-[12.5px]",
              isDark ? "divide-slate-800" : "divide-slate-100",
            )}
          >
            {sortedFiltered.map((it, idx) => {
              const checked = selectedSet.has(it.product_id);
              const isTop3 = idx < 3;
              const profitPositive =
                it.est_unit_profit === null || it.est_unit_profit >= 0;

              return (
                <li
                  key={it.product_id}
                  className={cn(
                    "flex flex-wrap items-center gap-x-5 gap-y-3 px-4 py-3.5 transition sm:px-5",
                    checked
                      ? isDark
                        ? "bg-sky-950/25"
                        : "bg-sky-50/55"
                      : isDark
                        ? "hover:bg-slate-800/35"
                        : "hover:bg-slate-50/60",
                  )}
                >
                  {/* Rank + Checkbox + Product */}
                  <div className="flex min-w-0 flex-1 basis-72 items-start gap-3">
                    <input
                      type="checkbox"
                      checked={checked}
                      onChange={() => toggleOne(it.product_id)}
                      aria-label={`Pilih ${it.name}`}
                      className="mt-2.5 h-4 w-4 shrink-0 rounded accent-[#007AFF]"
                    />
                    <div className="relative shrink-0">
                      <ProductThumb src={it.image_url} alt={it.name} size={44} />
                      <span
                        className={cn(
                          "absolute -top-1.5 -left-1.5 rounded-md px-1.5 py-0.5 text-[10px] font-extrabold tabular-nums shadow-xs",
                          isTop3
                            ? "bg-amber-500 text-white"
                            : isDark
                              ? "bg-slate-800 text-slate-300 ring-1 ring-slate-700"
                              : "bg-slate-800 text-white",
                        )}
                      >
                        #{idx + 1}
                      </span>
                    </div>
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span
                          className={cn(
                            "rounded-md px-1.5 py-0.5 text-[10.5px] font-bold",
                            it.tier === "DEAD"
                              ? isDark
                                ? "bg-rose-500/20 text-rose-300"
                                : "bg-rose-100 text-rose-800"
                              : isDark
                                ? "bg-amber-500/20 text-amber-300"
                                : "bg-amber-100 text-amber-800",
                          )}
                        >
                          {it.tier === "DEAD"
                            ? "Dead Stock · 0 Terjual"
                            : "Overstock >90 Hari"}
                        </span>
                        {isTop3 && (
                          <span
                            className={cn(
                              "inline-flex items-center gap-0.5 rounded-md px-1.5 py-0.5 text-[10.5px] font-bold",
                              isDark
                                ? "bg-sky-500/20 text-sky-300"
                                : "bg-sky-100 text-sky-800",
                            )}
                          >
                            <Sparkles className="h-2.5 w-2.5" /> Prioritas Utama
                          </span>
                        )}
                        {it.on_sale && (
                          <span
                            className={cn(
                              "rounded-md px-1.5 py-0.5 text-[10.5px] font-semibold",
                              isDark
                                ? "bg-slate-800 text-slate-300"
                                : "bg-slate-100 text-slate-600",
                            )}
                          >
                            Sedang diskon
                          </span>
                        )}
                      </div>
                      <p
                        className={cn(
                          "mt-1 line-clamp-2 leading-snug font-semibold",
                          heading,
                        )}
                        title={it.name}
                      >
                        {it.name}
                      </p>
                      <p className={cn("mt-0.5 text-[11.5px]", muted)}>
                        {it.sku ? `SKU ${it.sku} · ` : ""}
                        {it.reason}
                      </p>
                    </div>
                  </div>

                  {/* Tied-up Stock Value (Primary Priority Column) */}
                  <div className="w-40 shrink-0">
                    <p className={cn("text-[11px] font-medium", muted)}>
                      {it.stock_cost_value !== null
                        ? "Nilai Modal Stok (HPP)"
                        : "Nilai Jual Stok"}
                    </p>
                    <p
                      className={cn(
                        "text-[14.5px] font-extrabold tabular-nums",
                        isTop3
                          ? isDark
                            ? "text-amber-300"
                            : "text-amber-700"
                          : heading,
                      )}
                    >
                      {rupiah(
                        basis === "RETAIL_VALUE"
                          ? it.stock_retail_value
                          : it.stock_value,
                      )}
                    </p>
                    <p className={cn("text-[11px] tabular-nums", muted)}>
                      {formatNumber(it.stock)} pcs
                      {it.stock_cost_value !== null &&
                        basis !== "RETAIL_VALUE" &&
                        ` · Jual ${rupiah(it.stock_retail_value)}`}
                    </p>
                  </div>

                  {/* Recommended Promo Strategy & Safe Price */}
                  <div className="w-44 shrink-0">
                    <p className={cn("text-[11px] font-medium", muted)}>
                      Strategi: {KINDS[it.suggested_kind].label}
                    </p>
                    <p className="font-bold tabular-nums">
                      <span className={cn("mr-1.5 text-[11.5px] font-normal line-through", muted)}>
                        {rupiah(it.price)}
                      </span>
                      <span className="text-[#007AFF]">
                        {rupiah(it.est_promo_price)}
                      </span>{" "}
                      <span className="text-[11px] font-bold text-emerald-600">
                        (-{it.recommended_discount_pct}%)
                      </span>
                    </p>
                    <p className={cn("text-[11px]", muted)}>
                      {it.cost !== null
                        ? `HPP ${rupiah(it.cost)} · Maks aman ${it.max_safe_discount_pct}%`
                        : "HPP belum diisi"}
                    </p>
                  </div>

                  {/* Net Unit Profit & Cash Recovery */}
                  <div className="w-38 shrink-0">
                    <p className={cn("text-[11px] font-medium", muted)}>
                      Profit / Unit &amp; Kas Cair
                    </p>
                    <p
                      className={cn(
                        "font-bold tabular-nums",
                        it.est_unit_profit === null
                          ? "text-amber-600"
                          : profitPositive
                            ? "text-emerald-600"
                            : "text-rose-600",
                      )}
                    >
                      {it.est_unit_profit === null
                        ? "Cek HPP"
                        : `${it.est_unit_profit >= 0 ? "+" : ""}${rupiah(it.est_unit_profit)}/pcs`}
                    </p>
                    <p className={cn("text-[11px] tabular-nums", muted)}>
                      Kas cair {rupiah(it.est_cash_recovery)}
                    </p>
                  </div>

                  {/* 1-Click Action */}
                  <div className="shrink-0">
                    <button
                      type="button"
                      disabled={!canWrite}
                      onClick={() =>
                        onCreatePromo(buildSingleDeadStockDraft(it, overview))
                      }
                      className="inline-flex h-8.5 items-center gap-1.5 rounded-xl bg-[#007AFF] px-3.5 text-[12px] font-semibold text-white shadow-2xs transition hover:bg-[#0062CC] disabled:opacity-45"
                    >
                      <BadgePercent className="h-3.5 w-3.5" />
                      <span>Promosikan</span>
                    </button>
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </section>
    </div>
  );
}
