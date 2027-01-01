"use client";

import { Calculator, ChevronDown, Filter, RotateCcw } from "lucide-react";
import { useMemo, useState } from "react";
import {
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { ProductThumb } from "@/components/ui/product-thumb";
import { useWarehouses } from "@/features/stock/queries";
import { formatIDR, formatIDRCompact, type MasterSkuRecord } from "@/lib/enterprise/mock-data";
import {
  ServerSearchBar,
  useServerInventoryPage,
} from "@/lib/enterprise/use-server-inventory";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

type StockFilter = "all" | "in_stock" | "zero_stock" | "no_cost";
type AssetFilter = "all" | "lt_500k" | "500k_2m" | "2m_5m" | "gt_5m";
type TurnoverFilter = "all" | "high" | "medium" | "low";
type SortOption = "asset_desc" | "qty_desc" | "cost_desc" | "turnover_desc" | "sku_asc";

export default function InventoryValuationPage() {
  const { t, tr } = useLocale();
  const [moreFilters, setMoreFilters] = useState(false);
  const warehousesQuery = useWarehouses();
  const warehouses = warehousesQuery.data ?? [];

  const [method, setMethod] = useState<"WAC" | "FIFO">("WAC");
  const [warehouseId, setWarehouseId] = useState("");
  const [categoryFilter, setCategoryFilter] = useState("");
  const [brandFilter, setBrandFilter] = useState("");
  const [stockFilter, setStockFilter] = useState<StockFilter>("all");
  const [assetFilter, setAssetFilter] = useState<AssetFilter>("all");
  const [turnoverFilter, setTurnoverFilter] = useState<TurnoverFilter>("all");
  const [minQty, setMinQty] = useState("");
  const [sortBy, setSortBy] = useState<SortOption>("asset_desc");

  const { items, total, summary, isLoading, page, setPage, pageSize, totalPages, search, setSearch } =
    useServerInventoryPage({ filter: "all", warehouseId, pageSize: 200 });

  const factor = method === "FIFO" ? 1 : 1;

  const categories = useMemo(
    () => Array.from(new Set(items.map((r) => r.category).filter(Boolean))).sort(),
    [items],
  );
  const brands = useMemo(
    () => Array.from(new Set(items.map((r) => r.brand).filter(Boolean))).sort(),
    [items],
  );

  const filteredItems = useMemo(() => {
    const minQtyNum = minQty.trim() === "" ? null : Number(minQty);

    const out = items.filter((r) => {
      const assetVal = Math.round(r.physicalStock * r.costPrice * factor);

      if (categoryFilter && r.category !== categoryFilter) return false;
      if (brandFilter && r.brand !== brandFilter) return false;

      if (stockFilter === "in_stock" && r.physicalStock <= 0) return false;
      if (stockFilter === "zero_stock" && r.physicalStock > 0) return false;
      if (stockFilter === "no_cost" && r.costPrice > 0) return false;

      if (minQtyNum !== null && !Number.isNaN(minQtyNum) && r.physicalStock < minQtyNum) return false;

      if (assetFilter === "lt_500k" && !(assetVal < 500_000)) return false;
      if (assetFilter === "500k_2m" && !(assetVal >= 500_000 && assetVal <= 2_000_000)) return false;
      if (assetFilter === "2m_5m" && !(assetVal > 2_000_000 && assetVal <= 5_000_000)) return false;
      if (assetFilter === "gt_5m" && !(assetVal > 5_000_000)) return false;

      if (turnoverFilter === "high" && r.turnoverRatio < 4) return false;
      if (turnoverFilter === "medium" && !(r.turnoverRatio >= 1 && r.turnoverRatio < 4)) return false;
      if (turnoverFilter === "low" && r.turnoverRatio >= 1) return false;

      return true;
    });

    out.sort((a, b) => {
      if (sortBy === "asset_desc") return b.physicalStock * b.costPrice - a.physicalStock * a.costPrice;
      if (sortBy === "qty_desc") return b.physicalStock - a.physicalStock;
      if (sortBy === "cost_desc") return b.costPrice - a.costPrice;
      if (sortBy === "turnover_desc") return b.turnoverRatio - a.turnoverRatio;
      return a.sku.localeCompare(b.sku);
    });

    return out;
  }, [items, factor, categoryFilter, brandFilter, stockFilter, assetFilter, turnoverFilter, minQty, sortBy]);

  const hasActiveFilter =
    Boolean(warehouseId) ||
    Boolean(search.trim()) ||
    Boolean(categoryFilter) ||
    Boolean(brandFilter) ||
    stockFilter !== "all" ||
    assetFilter !== "all" ||
    turnoverFilter !== "all" ||
    minQty.trim() !== "";

  function resetFilters() {
    setWarehouseId("");
    setSearch("");
    setCategoryFilter("");
    setBrandFilter("");
    setStockFilter("all");
    setAssetFilter("all");
    setTurnoverFilter("all");
    setMinQty("");
    setSortBy("asset_desc");
  }

  const filteredBookValue = useMemo(
    () => filteredItems.reduce((s, r) => s + Math.round(r.physicalStock * r.costPrice * factor), 0),
    [filteredItems, factor],
  );
  const filteredRetailValue = useMemo(
    () => filteredItems.reduce((s, r) => s + Math.round(r.physicalStock * r.sellingPrice), 0),
    [filteredItems],
  );
  const filteredDamagedValue = useMemo(
    () => filteredItems.reduce((s, r) => s + Math.round(r.damagedStock * r.costPrice), 0),
    [filteredItems],
  );

  const columns: TableColumn<MasterSkuRecord>[] = [
    {
      key: "sku",
      header: t("SKU & Kategori", "SKU & Category"),
      sortValue: (r) => r.sku,
      csvValue: (r) => r.sku,
      render: (r) => (
        <div className="flex items-center gap-2.5">
          <ProductThumb url={r.imageUrl || r.parentImageUrl} className="h-9 w-9" />
          <div className="min-w-0">
            <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.sku}</p>
            <p className="text-[11.5px] text-[#64748B]">
              {r.productName} ({r.variant}) · {r.category} · {r.warehouse}
            </p>
          </div>
        </div>
      ),
    },
    {
      key: "physicalStock",
      header: t("Stok Fisik", "On-Hand Units"),
      align: "right",
      sortValue: (r) => r.physicalStock,
      csvValue: (r) => r.physicalStock,
      render: (r) => <span className="font-semibold">{formatNumber(r.physicalStock)}</span>,
    },
    {
      key: "unitCost",
      header: t("HPP/Unit ({m})", "Unit Cost ({m})", { m: method }),
      align: "right",
      sortValue: (r) => Math.round(r.costPrice * factor),
      csvValue: (r) => Math.round(r.costPrice * factor),
      render: (r) => <span>{formatIDR(Math.round(r.costPrice * factor))}</span>,
    },
    {
      key: "assetValue",
      header: t("Nilai Aset", "Asset Value"),
      align: "right",
      sortValue: (r) => Math.round(r.physicalStock * r.costPrice * factor),
      csvValue: (r) => Math.round(r.physicalStock * r.costPrice * factor),
      render: (r) => (
        <span className="font-extrabold text-[#0F172A]">
          {formatIDR(Math.round(r.physicalStock * r.costPrice * factor))}
        </span>
      ),
    },
    {
      key: "turnover",
      header: t("Perputaran", "Turnover"),
      align: "right",
      sortValue: (r) => r.turnoverRatio,
      csvValue: (r) => r.turnoverRatio,
      render: (r) => <span className="font-semibold text-[#007AFF]">{t("{n}x / thn", "{n}x / yr", { n: r.turnoverRatio })}</span>,
    },
  ];

  // Phone layout of one SKU: photo and names, then units, unit cost and the asset value.
  function mobileCard(r: MasterSkuRecord) {
    const asset = Math.round(r.physicalStock * r.costPrice * factor);
    return (
      <div className="flex gap-3">
        <ProductThumb url={r.imageUrl || r.parentImageUrl} className="h-14 w-14 rounded-xl" />
        <div className="min-w-0 flex-1 space-y-2">
          <div className="flex items-start justify-between gap-2">
            <div className="min-w-0">
              <p className="line-clamp-2 text-[13.5px] leading-snug font-semibold text-[#0F172A]">{r.productName}</p>
              <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px]">
                <span className="rounded-md bg-[#F1F5F9] px-1.5 py-0.5 font-mono font-semibold text-[#334155]">{r.sku}</span>
                <span className="rounded-md bg-[#EFF6FF] px-1.5 py-0.5 font-semibold text-[#1D4ED8]">{r.warehouse}</span>
                {r.category && <span className="truncate text-[#64748B]">{r.category}</span>}
              </div>
            </div>
            <div className="shrink-0 text-right">
              <p className="text-[15px] leading-tight font-extrabold text-[#0F172A] tabular-nums">{formatIDRCompact(asset)}</p>
              <p className="text-[10px] font-semibold text-[#64748B]">{t("nilai aset", "asset value")}</p>
            </div>
          </div>
          <div className="flex flex-wrap gap-x-3 gap-y-0.5 text-[11.5px] text-[#64748B]">
            <span>
              {t("Stok", "Stock")} <strong className="text-[#0F172A] tabular-nums">{formatNumber(r.physicalStock)}</strong>
            </span>
            <span>
              {t("HPP", "Cost")}{" "}
              <strong className={cn("tabular-nums", r.costPrice > 0 ? "text-[#0F172A]" : "text-[#B45309]")}>
                {r.costPrice > 0 ? formatIDR(Math.round(r.costPrice * factor)) : t("belum diisi", "not set")}
              </strong>
            </span>
            <span>
              {t("Perputaran", "Turnover")}{" "}
              <strong className="text-[#007AFF] tabular-nums">{t("{n}x / thn", "{n}x / yr", { n: r.turnoverRatio })}</strong>
            </span>
          </div>
        </div>
      </div>
    );
  }

  const selectCls =
    "h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-2.5 text-[13px] font-medium text-[#0F172A] focus:border-[#007AFF] focus:outline-none sm:h-9 sm:text-[12.5px]";

  return (
    <div className="space-y-4 sm:space-y-5">
      <EnterprisePageHeader
        category={tr("demand.valCategory")}
        title={tr("demand.valTitle")}
        description={tr("demand.valDesc")}
        actions={
          <div className="grid w-full grid-cols-2 rounded-xl border border-[#DCE3EE] bg-white p-1 sm:inline-flex sm:w-auto">
            {(["WAC", "FIFO"] as const).map((m) => (
              <button
                key={m}
                type="button"
                onClick={() => setMethod(m)}
                className={
                  method === m
                    ? "rounded-lg bg-[#007AFF] px-3.5 py-2 text-[12.5px] font-bold text-white sm:py-1 sm:text-[12px]"
                    : "px-3.5 py-2 text-[12.5px] font-semibold text-[#475569] sm:py-1 sm:text-[12px]"
                }
              >
                {t("Metode {m}", "{m} method", { m })}
              </button>
            ))}
          </div>
        }
      />

      <div className="grid grid-cols-2 gap-2.5 sm:gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={hasActiveFilter ? t("Aset ({m}, terfilter)", "Asset ({m}, filtered)", { m: method }) : t("Aset persediaan ({m})", "Inventory asset ({m})", { m: method })}
          value={formatIDRCompact(hasActiveFilter ? filteredBookValue : summary.total_book_value * factor)}
          icon={<Calculator className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={hasActiveFilter ? t("Nilai jual (terfilter)", "Retail value (filtered)") : t("Potensi nilai jual", "Retail potential value")}
          value={formatIDRCompact(hasActiveFilter ? filteredRetailValue : summary.total_retail_value)}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label={tr("demand.valKpiDamaged")}
          value={formatIDRCompact(hasActiveFilter ? filteredDamagedValue : summary.total_damaged_value)}
          tone="amber"
        />
        <EnterpriseKpiCard
          label={hasActiveFilter ? t("SKU terfilter", "Filtered SKUs") : t("SKU dinilai", "Valued SKUs")}
          value={formatNumber(hasActiveFilter ? filteredItems.length : summary.total_skus)}
          subtext={hasActiveFilter ? t("Dari total {n} SKU", "Of {n} SKUs in total", { n: formatNumber(summary.total_skus) }) : undefined}
        />
      </div>

      {/* Filter Panel */}
      <div className="space-y-3 rounded-2xl border border-[#E6ECF5] bg-white p-3.5 shadow-xs sm:p-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex min-w-0 flex-wrap items-center gap-2 text-[13px] font-bold text-[#0F172A]">
            <Filter className="h-4 w-4 text-[#007AFF]" />
            <span>{t("Filter Valuasi Stok", "Valuation Filters")}</span>
            <span className="rounded-full bg-[#E6F2FF] px-2 py-0.5 text-[11px] font-bold text-[#007AFF]">
              {t("{a} / {b} SKU di halaman ini", "{a} / {b} SKUs on this page", {
                a: formatNumber(filteredItems.length),
                b: formatNumber(items.length),
              })}
            </span>
          </div>
          {hasActiveFilter && (
            <button
              type="button"
              onClick={resetFilters}
              className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[#DCE3EE] bg-white px-2.5 text-[12px] font-semibold text-[#475569] hover:bg-[#F8FAFC]"
            >
              <RotateCcw className="h-3.5 w-3.5" />
              <span>{t("Reset filter", "Reset filters")}</span>
            </button>
          )}
        </div>

        {/* Quick Preset Chips */}
        <div className="-mx-3.5 flex gap-2 overflow-x-auto px-3.5 [scrollbar-width:none] sm:mx-0 sm:flex-wrap sm:px-0 [&::-webkit-scrollbar]:hidden">
          {[
            {
              label: t("Semua SKU", "All SKUs"),
              active: stockFilter === "all" && assetFilter === "all" && turnoverFilter === "all",
              onClick: () => {
                setStockFilter("all");
                setAssetFilter("all");
                setTurnoverFilter("all");
              },
            },
            {
              label: t("Ada stok (> 0)", "In stock (> 0)"),
              active: stockFilter === "in_stock",
              onClick: () => setStockFilter(stockFilter === "in_stock" ? "all" : "in_stock"),
            },
            {
              label: t("Nilai aset > Rp5 jt", "Asset value > Rp5M"),
              active: assetFilter === "gt_5m",
              onClick: () => setAssetFilter(assetFilter === "gt_5m" ? "all" : "gt_5m"),
            },
            {
              label: t("HPP belum diisi (Rp0)", "No unit cost (Rp0)"),
              active: stockFilter === "no_cost",
              onClick: () => setStockFilter(stockFilter === "no_cost" ? "all" : "no_cost"),
            },
            {
              label: t("Perputaran tinggi (≥ 4x)", "High turnover (≥ 4x)"),
              active: turnoverFilter === "high",
              onClick: () => setTurnoverFilter(turnoverFilter === "high" ? "all" : "high"),
            },
          ].map((chip) => (
            <button
              key={chip.label}
              type="button"
              onClick={chip.onClick}
              className={cn(
                "shrink-0 cursor-pointer rounded-full border px-3 py-1.5 text-[12px] font-semibold whitespace-nowrap transition sm:py-1 sm:text-[11.5px]",
                chip.active
                  ? "border-[#007AFF] bg-[#007AFF] text-white"
                  : "border-[#DCE3EE] bg-[#F8FAFC] text-[#475569] hover:border-[#007AFF]/40 hover:text-[#0F172A]",
              )}
            >
              {chip.label}
            </button>
          ))}
        </div>

        <ServerSearchBar
          value={search}
          onChange={setSearch}
          placeholder={t("Cari SKU, nama produk, kategori…", "Search SKU, product name, category…")}
        />

        <button
          type="button"
          onClick={() => setMoreFilters((v) => !v)}
          aria-expanded={moreFilters}
          className="flex w-full items-center justify-between rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] px-3 py-2.5 text-[13px] font-semibold text-[#334155] sm:hidden"
        >
          {t("Filter lanjutan", "More filters")}
          <ChevronDown className={cn("h-4 w-4 transition-transform", moreFilters && "rotate-180")} />
        </button>

        <div className={cn("grid-cols-2 gap-3 sm:grid sm:grid-cols-3 lg:grid-cols-4", moreFilters ? "grid" : "hidden")}>
          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">{t("Gudang", "Warehouse")}</span>
            <select value={warehouseId} onChange={(e) => setWarehouseId(e.target.value)} className={selectCls}>
              <option value="">{t("Semua gudang", "All warehouses")}</option>
              {warehouses.map((w) => (
                <option key={w.id} value={w.id}>
                  {w.code} — {w.name}
                </option>
              ))}
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">{t("Status stok", "Stock status")}</span>
            <select
              value={stockFilter}
              onChange={(e) => setStockFilter(e.target.value as StockFilter)}
              className={selectCls}
            >
              <option value="all">{t("Semua status", "All statuses")}</option>
              <option value="in_stock">{t("Ada stok (> 0)", "In stock (> 0)")}</option>
              <option value="zero_stock">{t("Stok kosong (0)", "Out of stock (0)")}</option>
              <option value="no_cost">{t("HPP belum diisi (Rp0)", "No unit cost (Rp0)")}</option>
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">{t("Nilai aset", "Asset value")}</span>
            <select
              value={assetFilter}
              onChange={(e) => setAssetFilter(e.target.value as AssetFilter)}
              className={selectCls}
            >
              <option value="all">{t("Semua nilai", "Any value")}</option>
              <option value="lt_500k">{t("< Rp500 rb", "< Rp500K")}</option>
              <option value="500k_2m">{t("Rp500 rb – Rp2 jt", "Rp500K – Rp2M")}</option>
              <option value="2m_5m">{t("Rp2 jt – Rp5 jt", "Rp2M – Rp5M")}</option>
              <option value="gt_5m">{t("> Rp5 jt", "> Rp5M")}</option>
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">{t("Perputaran", "Turnover")}</span>
            <select
              value={turnoverFilter}
              onChange={(e) => setTurnoverFilter(e.target.value as TurnoverFilter)}
              className={selectCls}
            >
              <option value="all">{t("Semua perputaran", "Any turnover")}</option>
              <option value="high">{t("Tinggi (≥ 4x / thn)", "High (≥ 4x / yr)")}</option>
              <option value="medium">{t("Sedang (1–4x / thn)", "Medium (1–4x / yr)")}</option>
              <option value="low">{t("Rendah (< 1x / thn)", "Low (< 1x / yr)")}</option>
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">{t("Kategori", "Category")}</span>
            <select value={categoryFilter} onChange={(e) => setCategoryFilter(e.target.value)} className={selectCls}>
              <option value="">{t("Semua kategori", "All categories")}</option>
              {categories.map((cat) => (
                <option key={cat} value={cat}>
                  {cat}
                </option>
              ))}
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">Brand</span>
            <select value={brandFilter} onChange={(e) => setBrandFilter(e.target.value)} className={selectCls}>
              <option value="">{t("Semua brand", "All brands")}</option>
              {brands.map((b) => (
                <option key={b} value={b}>
                  {b}
                </option>
              ))}
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">{t("Min. stok (unit)", "Min. stock (units)")}</span>
            <input
              type="number"
              min={0}
              value={minQty}
              onChange={(e) => setMinQty(e.target.value)}
              placeholder={t("Contoh: 10", "E.g. 10")}
              className={selectCls}
            />
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">{t("Urutkan", "Sort by")}</span>
            <select value={sortBy} onChange={(e) => setSortBy(e.target.value as SortOption)} className={selectCls}>
              <option value="asset_desc">{t("Nilai aset terbesar", "Largest asset value")}</option>
              <option value="qty_desc">{t("Stok terbanyak", "Most stock")}</option>
              <option value="cost_desc">{t("HPP tertinggi", "Highest unit cost")}</option>
              <option value="turnover_desc">{t("Perputaran tertinggi", "Highest turnover")}</option>
              <option value="sku_asc">SKU (A–Z)</option>
            </select>
          </label>
        </div>
      </div>

      <EnterpriseDataTable
        data={filteredItems}
        columns={columns}
        getRowId={(r) => `${r.id}-${r.warehouse}`}
        exportFilename={`PROVIO-valuation-${method.toLowerCase()}.csv`}
        isLoading={isLoading}
        mobileCard={mobileCard}
        serverPagination={{
          page,
          pages: totalPages,
          total,
          pageSize,
          onPage: (p) => {
            setPage(p);
            window.scrollTo({ top: 0, behavior: "smooth" });
          },
        }}
      />
    </div>
  );
}
