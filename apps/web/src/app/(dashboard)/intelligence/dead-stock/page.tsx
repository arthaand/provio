"use client";

import { ArchiveX, ChevronDown, Filter, RotateCcw } from "lucide-react";
import { useMemo, useState } from "react";
import {
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { ProductThumb } from "@/components/ui/product-thumb";
import { useWarehouses } from "@/features/stock/queries";
import { formatIDR, formatIDRCompact, type MasterSkuRecord } from "@/lib/enterprise/mock-data";
import { ServerSearchBar, useServerInventoryPage } from "@/lib/enterprise/use-server-inventory";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

type AgingFilter = "all" | "60_90" | "91_150" | "gt_150";
type ActionFilter = "all" | "clearance" | "bundle";
type CapitalFilter = "all" | "lt_500k" | "500k_2m" | "2m_5m" | "gt_5m";
type QtyFilter = "all" | "1_10" | "11_50" | "51_100" | "gt_100";
type SortOption = "tied_desc" | "aging_desc" | "qty_desc" | "sku_asc";

export default function DeadStockAnalysisPage() {
  const { t, tr } = useLocale();
  const [moreFilters, setMoreFilters] = useState(false);
  const warehousesQuery = useWarehouses();
  const warehouses = warehousesQuery.data ?? [];

  const [warehouseId, setWarehouseId] = useState("");
  const [agingFilter, setAgingFilter] = useState<AgingFilter>("all");
  const [actionFilter, setActionFilter] = useState<ActionFilter>("all");
  const [categoryFilter, setCategoryFilter] = useState("");
  const [brandFilter, setBrandFilter] = useState("");
  const [capitalFilter, setCapitalFilter] = useState<CapitalFilter>("all");
  const [qtyFilter, setQtyFilter] = useState<QtyFilter>("all");
  const [minDays, setMinDays] = useState("");
  const [minQty, setMinQty] = useState("");
  const [sortBy, setSortBy] = useState<SortOption>("tied_desc");

  const { items, total, summary, isLoading, page, setPage, pageSize, totalPages, search, setSearch } =
    useServerInventoryPage({ filter: "dead_stock", warehouseId, pageSize: 200 });

  const categories = useMemo(
    () => Array.from(new Set(items.map((r) => r.category).filter(Boolean))).sort(),
    [items],
  );
  const brands = useMemo(
    () => Array.from(new Set(items.map((r) => r.brand).filter(Boolean))).sort(),
    [items],
  );

  const filteredItems = useMemo(() => {
    const minDaysNum = minDays.trim() === "" ? null : Number(minDays);
    const minQtyNum = minQty.trim() === "" ? null : Number(minQty);

    const out = items.filter((r) => {
      const tiedValue = r.physicalStock * r.costPrice;
      const isClearance = r.daysWithoutSale > 150;

      if (agingFilter === "60_90" && !(r.daysWithoutSale >= 60 && r.daysWithoutSale <= 90)) return false;
      if (agingFilter === "91_150" && !(r.daysWithoutSale >= 91 && r.daysWithoutSale <= 150)) return false;
      if (agingFilter === "gt_150" && !(r.daysWithoutSale > 150)) return false;

      if (minDaysNum !== null && !Number.isNaN(minDaysNum) && r.daysWithoutSale < minDaysNum) return false;
      if (minQtyNum !== null && !Number.isNaN(minQtyNum) && r.physicalStock < minQtyNum) return false;

      if (actionFilter === "clearance" && !isClearance) return false;
      if (actionFilter === "bundle" && isClearance) return false;

      if (categoryFilter && r.category !== categoryFilter) return false;
      if (brandFilter && r.brand !== brandFilter) return false;

      if (capitalFilter === "lt_500k" && !(tiedValue < 500_000)) return false;
      if (capitalFilter === "500k_2m" && !(tiedValue >= 500_000 && tiedValue <= 2_000_000)) return false;
      if (capitalFilter === "2m_5m" && !(tiedValue > 2_000_000 && tiedValue <= 5_000_000)) return false;
      if (capitalFilter === "gt_5m" && !(tiedValue > 5_000_000)) return false;

      if (qtyFilter === "1_10" && !(r.physicalStock >= 1 && r.physicalStock <= 10)) return false;
      if (qtyFilter === "11_50" && !(r.physicalStock >= 11 && r.physicalStock <= 50)) return false;
      if (qtyFilter === "51_100" && !(r.physicalStock >= 51 && r.physicalStock <= 100)) return false;
      if (qtyFilter === "gt_100" && !(r.physicalStock > 100)) return false;

      return true;
    });

    out.sort((a, b) => {
      if (sortBy === "tied_desc") return b.physicalStock * b.costPrice - a.physicalStock * a.costPrice;
      if (sortBy === "aging_desc") return b.daysWithoutSale - a.daysWithoutSale;
      if (sortBy === "qty_desc") return b.physicalStock - a.physicalStock;
      return a.sku.localeCompare(b.sku);
    });

    return out;
  }, [items, agingFilter, actionFilter, categoryFilter, brandFilter, capitalFilter, qtyFilter, minDays, minQty, sortBy]);

  const hasActiveFilter =
    Boolean(warehouseId) ||
    Boolean(search.trim()) ||
    agingFilter !== "all" ||
    actionFilter !== "all" ||
    Boolean(categoryFilter) ||
    Boolean(brandFilter) ||
    capitalFilter !== "all" ||
    qtyFilter !== "all" ||
    minDays.trim() !== "" ||
    minQty.trim() !== "";

  function resetFilters() {
    setWarehouseId("");
    setSearch("");
    setAgingFilter("all");
    setActionFilter("all");
    setCategoryFilter("");
    setBrandFilter("");
    setCapitalFilter("all");
    setQtyFilter("all");
    setMinDays("");
    setMinQty("");
    setSortBy("tied_desc");
  }

  const filteredCapital = useMemo(
    () => filteredItems.reduce((s, r) => s + r.physicalStock * r.costPrice, 0),
    [filteredItems],
  );
  const filteredAvgAging = useMemo(
    () =>
      filteredItems.length > 0
        ? Math.round(filteredItems.reduce((s, x) => s + x.daysWithoutSale, 0) / filteredItems.length)
        : 0,
    [filteredItems],
  );

  const columns: TableColumn<MasterSkuRecord>[] = [
    {
      key: "sku",
      header: t("SKU & Produk", "SKU & Product"),
      sortValue: (r) => r.sku,
      csvValue: (r) => r.sku,
      render: (r) => (
        <div className="flex items-center gap-2.5">
          <ProductThumb url={r.imageUrl || r.parentImageUrl} className="h-9 w-9" />
          <div className="min-w-0">
            <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.sku}</p>
            <p className="text-[11.5px] text-[#64748B]">
              {r.productName} ({r.variant}) · {r.warehouse}
            </p>
          </div>
        </div>
      ),
    },
    {
      key: "daysWithoutSale",
      header: t("Aging Tanpa Penjualan", "Days Without Sale"),
      align: "right",
      sortValue: (r) => r.daysWithoutSale,
      csvValue: (r) => r.daysWithoutSale,
      render: (r) => <span className="font-bold text-[#DC2626]">{t("{n} hari", "{n} days", { n: r.daysWithoutSale })}</span>,
    },
    {
      key: "physicalStock",
      header: t("Stok Mengendap", "Stagnant Qty"),
      align: "right",
      sortValue: (r) => r.physicalStock,
      csvValue: (r) => r.physicalStock,
      render: (r) => <span className="font-semibold">{t("{n} unit", "{n} units", { n: formatNumber(r.physicalStock) })}</span>,
    },
    {
      key: "tiedValue",
      header: t("Modal Tertahan", "Tied-Up Capital"),
      align: "right",
      sortValue: (r) => r.physicalStock * r.costPrice,
      csvValue: (r) => r.physicalStock * r.costPrice,
      render: (r) => <span className="font-extrabold text-[#0F172A]">{formatIDR(r.physicalStock * r.costPrice)}</span>,
    },
    {
      key: "recommendation",
      header: t("Rekomendasi Aksi", "Recommended Action"),
      csvValue: (r) => (r.daysWithoutSale > 150 ? "Clearance Markdown 35%" : "Promo Bundle Pair"),
      render: (r) => (
        <EnterpriseStatusBadge
          status={r.daysWithoutSale > 150 ? "DEAD_STOCK" : "SLOW_MOVING"}
          label={recLabel(r)}
        />
      ),
    },
  ];

  function recLabel(r: MasterSkuRecord): string {
    return r.daysWithoutSale > 150 ? t("Clearance diskon 35%", "Clearance markdown 35%") : t("Bundle dengan fast-mover", "Bundle with a fast-mover");
  }

  // Phone layout of one SKU: photo and names, how long it has sat, what it ties up, the advice.
  function mobileCard(r: MasterSkuRecord) {
    return (
      <div className="flex gap-3">
        <ProductThumb url={r.imageUrl || r.parentImageUrl} className="h-14 w-14 rounded-xl" />
        <div className="min-w-0 flex-1 space-y-2">
          <div>
            <p className="line-clamp-2 text-[13.5px] leading-snug font-semibold text-[#0F172A]">{r.productName}</p>
            <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px]">
              <span className="rounded-md bg-[#F1F5F9] px-1.5 py-0.5 font-mono font-semibold text-[#334155]">{r.sku}</span>
              <span className="rounded-md bg-[#EFF6FF] px-1.5 py-0.5 font-semibold text-[#1D4ED8]">{r.warehouse}</span>
              {r.variant && r.variant !== "Default" && <span className="truncate text-[#64748B]">{r.variant}</span>}
            </div>
          </div>
          <div className="grid grid-cols-3 overflow-hidden rounded-xl border border-[#EEF2F7] text-center">
            <div className="bg-[#FEF2F2] px-1 py-1.5">
              <p className="text-[15px] leading-tight font-extrabold text-[#DC2626] tabular-nums">{formatNumber(r.daysWithoutSale)}</p>
              <p className="text-[10px] font-semibold text-[#DC2626]/80">{t("hari diam", "days idle")}</p>
            </div>
            <div className="border-x border-[#EEF2F7] px-1 py-1.5">
              <p className="text-[15px] leading-tight font-bold text-[#0F172A] tabular-nums">{formatNumber(r.physicalStock)}</p>
              <p className="text-[10px] font-semibold text-[#64748B]">{t("unit", "units")}</p>
            </div>
            <div className="px-1 py-1.5">
              <p className="truncate text-[14px] leading-tight font-bold text-[#0F172A] tabular-nums">
                {formatIDRCompact(r.physicalStock * r.costPrice)}
              </p>
              <p className="text-[10px] font-semibold text-[#64748B]">{t("modal", "capital")}</p>
            </div>
          </div>
          <EnterpriseStatusBadge status={r.daysWithoutSale > 150 ? "DEAD_STOCK" : "SLOW_MOVING"} label={recLabel(r)} />
        </div>
      </div>
    );
  }

  const selectCls =
    "h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-2.5 text-[13px] font-medium text-[#0F172A] focus:border-[#007AFF] focus:outline-none sm:h-9 sm:text-[12.5px]";

  return (
    <div className="space-y-4 sm:space-y-5">
      <EnterprisePageHeader
        category={tr("demand.deadCategory")}
        title={tr("demand.deadTitle")}
        description={tr("demand.deadDesc")}
      />

      <div className="grid grid-cols-2 gap-2.5 sm:gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={hasActiveFilter ? t("Dead stock (terfilter)", "Dead stock (filtered)") : t("SKU dead stock", "Dead stock SKUs")}
          value={formatNumber(hasActiveFilter ? filteredItems.length : summary.dead_stock_skus)}
          subtext={hasActiveFilter ? t("Dari total {n} SKU", "Of {n} SKUs in total", { n: formatNumber(summary.dead_stock_skus) }) : undefined}
          tone="red"
          icon={<ArchiveX className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={hasActiveFilter ? t("Modal tertahan (terfilter)", "Tied-up capital (filtered)") : t("Modal tertahan", "Tied-up capital")}
          value={formatIDRCompact(hasActiveFilter ? filteredCapital : summary.dead_stock_capital)}
          tone="amber"
        />
        <EnterpriseKpiCard
          label={tr("demand.deadKpiAging")}
          value={t("{n} hari", "{n} days", { n: filteredAvgAging })}
        />
        <EnterpriseKpiCard
          label={tr("demand.deadKpiHoldingCost")}
          value={formatIDRCompact(Math.round((hasActiveFilter ? filteredCapital : summary.dead_stock_capital) * 0.025))}
        />
      </div>

      {/* Filter Panel */}
      <div className="space-y-3 rounded-2xl border border-[#E6ECF5] bg-white p-3.5 shadow-xs sm:p-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex min-w-0 flex-wrap items-center gap-2 text-[13px] font-bold text-[#0F172A]">
            <Filter className="h-4 w-4 text-[#007AFF]" />
            <span>{t("Filter Dead Stock", "Dead Stock Filters")}</span>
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
              label: t("Semua dead stock", "All dead stock"),
              active: agingFilter === "all" && actionFilter === "all" && capitalFilter === "all" && qtyFilter === "all",
              onClick: () => {
                setAgingFilter("all");
                setActionFilter("all");
                setCapitalFilter("all");
                setQtyFilter("all");
              },
            },
            {
              label: t("Prioritas clearance (> 150 hari)", "Clearance priority (> 150 days)"),
              active: agingFilter === "gt_150",
              onClick: () => setAgingFilter(agingFilter === "gt_150" ? "all" : "gt_150"),
            },
            {
              label: t("Aging 91–150 hari", "Aging 91–150 days"),
              active: agingFilter === "91_150",
              onClick: () => setAgingFilter(agingFilter === "91_150" ? "all" : "91_150"),
            },
            {
              label: t("Modal > Rp5 jt", "Capital > Rp5M"),
              active: capitalFilter === "gt_5m",
              onClick: () => setCapitalFilter(capitalFilter === "gt_5m" ? "all" : "gt_5m"),
            },
            {
              label: t("Stok > 100 unit", "Stock > 100 units"),
              active: qtyFilter === "gt_100",
              onClick: () => setQtyFilter(qtyFilter === "gt_100" ? "all" : "gt_100"),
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
            <span className="text-[11px] font-semibold text-[#64748B]">{t("Rentang aging", "Aging range")}</span>
            <select
              value={agingFilter}
              onChange={(e) => setAgingFilter(e.target.value as AgingFilter)}
              className={selectCls}
            >
              <option value="all">{t("Semua (≥ 60 hari)", "All (≥ 60 days)")}</option>
              <option value="60_90">{t("60 – 90 hari", "60 – 90 days")}</option>
              <option value="91_150">{t("91 – 150 hari", "91 – 150 days")}</option>
              <option value="gt_150">{t("> 150 hari", "> 150 days")}</option>
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">{t("Rekomendasi aksi", "Recommended action")}</span>
            <select
              value={actionFilter}
              onChange={(e) => setActionFilter(e.target.value as ActionFilter)}
              className={selectCls}
            >
              <option value="all">{t("Semua rekomendasi", "All recommendations")}</option>
              <option value="clearance">{t("Clearance diskon 35%", "Clearance markdown 35%")}</option>
              <option value="bundle">{t("Bundle dengan fast-mover", "Bundle with a fast-mover")}</option>
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">{t("Modal tertahan", "Tied-up capital")}</span>
            <select
              value={capitalFilter}
              onChange={(e) => setCapitalFilter(e.target.value as CapitalFilter)}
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
            <span className="text-[11px] font-semibold text-[#64748B]">{t("Stok mengendap", "Stagnant qty")}</span>
            <select value={qtyFilter} onChange={(e) => setQtyFilter(e.target.value as QtyFilter)} className={selectCls}>
              <option value="all">{t("Semua qty", "Any qty")}</option>
              <option value="1_10">{t("1 – 10 unit", "1 – 10 units")}</option>
              <option value="11_50">{t("11 – 50 unit", "11 – 50 units")}</option>
              <option value="51_100">{t("51 – 100 unit", "51 – 100 units")}</option>
              <option value="gt_100">{t("> 100 unit", "> 100 units")}</option>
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
            <span className="text-[11px] font-semibold text-[#64748B]">{t("Urutkan", "Sort by")}</span>
            <select value={sortBy} onChange={(e) => setSortBy(e.target.value as SortOption)} className={selectCls}>
              <option value="tied_desc">{t("Modal tertahan terbesar", "Largest tied-up capital")}</option>
              <option value="aging_desc">{t("Aging terlama", "Longest aging")}</option>
              <option value="qty_desc">{t("Stok terbanyak", "Most stock")}</option>
              <option value="sku_asc">SKU (A–Z)</option>
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">{t("Min. aging (hari)", "Min. aging (days)")}</span>
            <input
              type="number"
              min={0}
              value={minDays}
              onChange={(e) => setMinDays(e.target.value)}
              placeholder={t("Contoh: 120", "E.g. 120")}
              className={selectCls}
            />
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">{t("Min. stok (unit)", "Min. stock (units)")}</span>
            <input
              type="number"
              min={0}
              value={minQty}
              onChange={(e) => setMinQty(e.target.value)}
              placeholder={t("Contoh: 20", "E.g. 20")}
              className={selectCls}
            />
          </label>
        </div>
      </div>

      <EnterpriseDataTable
        data={filteredItems}
        columns={columns}
        getRowId={(r) => `${r.id}-${r.warehouse}`}
        exportFilename="PROVIO-dead-stock.csv"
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
