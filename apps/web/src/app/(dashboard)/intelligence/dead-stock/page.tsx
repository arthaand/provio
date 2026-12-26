"use client";

import { ArchiveX, Filter, RotateCcw } from "lucide-react";
import { useMemo, useState } from "react";
import {
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { useWarehouses } from "@/features/stock/queries";
import { formatIDR, formatIDRCompact, type MasterSkuRecord } from "@/lib/enterprise/mock-data";
import {
  ServerPaginationBar,
  ServerSearchBar,
  useServerInventoryPage,
} from "@/lib/enterprise/use-server-inventory";
import { cn, formatNumber } from "@/lib/utils/format";

type AgingFilter = "all" | "60_90" | "91_150" | "gt_150";
type ActionFilter = "all" | "clearance" | "bundle";
type CapitalFilter = "all" | "lt_500k" | "500k_2m" | "2m_5m" | "gt_5m";
type QtyFilter = "all" | "1_10" | "11_50" | "51_100" | "gt_100";
type SortOption = "tied_desc" | "aging_desc" | "qty_desc" | "sku_asc";

export default function DeadStockAnalysisPage() {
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

  const { items, total, summary, page, setPage, pageSize, totalPages, search, setSearch } =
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
      header: "SKU & Product",
      sortValue: (r) => r.sku,
      csvValue: (r) => r.sku,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.sku}</p>
          <p className="text-[11.5px] text-[#64748B]">
            {r.productName} ({r.variant}) · {r.warehouse}
          </p>
        </div>
      ),
    },
    {
      key: "daysWithoutSale",
      header: "Aging Tanpa Penjualan",
      align: "right",
      sortValue: (r) => r.daysWithoutSale,
      csvValue: (r) => r.daysWithoutSale,
      render: (r) => <span className="font-bold text-[#DC2626]">{r.daysWithoutSale} hari</span>,
    },
    {
      key: "physicalStock",
      header: "Stagnant Qty",
      align: "right",
      sortValue: (r) => r.physicalStock,
      csvValue: (r) => r.physicalStock,
      render: (r) => <span className="font-semibold">{formatNumber(r.physicalStock)} unit</span>,
    },
    {
      key: "tiedValue",
      header: "Tied-Up Capital",
      align: "right",
      sortValue: (r) => r.physicalStock * r.costPrice,
      csvValue: (r) => r.physicalStock * r.costPrice,
      render: (r) => <span className="font-extrabold text-[#0F172A]">{formatIDR(r.physicalStock * r.costPrice)}</span>,
    },
    {
      key: "recommendation",
      header: "Action Recommendation",
      csvValue: (r) => (r.daysWithoutSale > 150 ? "Clearance Markdown 35%" : "Promo Bundle Pair"),
      render: (r) => (
        <EnterpriseStatusBadge
          status={r.daysWithoutSale > 150 ? "DEAD_STOCK" : "SLOW_MOVING"}
          label={r.daysWithoutSale > 150 ? "Clearance Markdown 35%" : "Bundle dengan Fast-Mover"}
        />
      ),
    },
  ];

  const selectCls =
    "h-9 w-full rounded-xl border border-[#CBD5E1] bg-white px-2.5 text-[12.5px] font-medium text-[#0F172A] focus:border-[#007AFF] focus:outline-none";

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="DEMAND ENGINE · INVENTORY INTELLIGENCE"
        title="Dead Stock Analysis"
        description="Identifikasi persediaan tidak bergerak (≥60 hari) yang mengikat modal kerja dengan filter lengkap per gudang, aging, kategori, brand, stok, dan modal tertahan."
      />

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={hasActiveFilter ? "Dead Stock (Terfilter)" : "Dead Stock SKUs"}
          value={formatNumber(hasActiveFilter ? filteredItems.length : summary.dead_stock_skus)}
          subtext={hasActiveFilter ? `Dari total ${formatNumber(summary.dead_stock_skus)} SKU` : undefined}
          tone="red"
          icon={<ArchiveX className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={hasActiveFilter ? "Tied-Up Capital (Terfilter)" : "Tied-Up Capital"}
          value={formatIDRCompact(hasActiveFilter ? filteredCapital : summary.dead_stock_capital)}
          tone="amber"
        />
        <EnterpriseKpiCard
          label="Avg Aging"
          value={`${filteredAvgAging} Hari`}
        />
        <EnterpriseKpiCard
          label="Est. Holding Cost / Bln"
          value={formatIDRCompact(Math.round((hasActiveFilter ? filteredCapital : summary.dead_stock_capital) * 0.025))}
        />
      </div>

      {/* Filter Panel */}
      <div className="space-y-3 rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2 text-[13px] font-bold text-[#0F172A]">
            <Filter className="h-4 w-4 text-[#007AFF]" />
            <span>Filter Dead Stock</span>
            <span className="rounded-full bg-[#E6F2FF] px-2 py-0.5 text-[11px] font-bold text-[#007AFF]">
              {formatNumber(filteredItems.length)} / {formatNumber(items.length)} SKU di halaman ini
            </span>
          </div>
          {hasActiveFilter && (
            <button
              type="button"
              onClick={resetFilters}
              className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[#DCE3EE] bg-white px-2.5 text-[12px] font-semibold text-[#475569] hover:bg-[#F8FAFC]"
            >
              <RotateCcw className="h-3.5 w-3.5" />
              <span>Reset Filter</span>
            </button>
          )}
        </div>

        {/* Quick Preset Chips */}
        <div className="flex flex-wrap gap-2">
          {[
            {
              label: "Semua Dead Stock",
              active: agingFilter === "all" && actionFilter === "all" && capitalFilter === "all" && qtyFilter === "all",
              onClick: () => {
                setAgingFilter("all");
                setActionFilter("all");
                setCapitalFilter("all");
                setQtyFilter("all");
              },
            },
            {
              label: "Prioritas Clearance (> 150 Hari)",
              active: agingFilter === "gt_150",
              onClick: () => setAgingFilter(agingFilter === "gt_150" ? "all" : "gt_150"),
            },
            {
              label: "Aging 91–150 Hari",
              active: agingFilter === "91_150",
              onClick: () => setAgingFilter(agingFilter === "91_150" ? "all" : "91_150"),
            },
            {
              label: "Modal > Rp5 Jt",
              active: capitalFilter === "gt_5m",
              onClick: () => setCapitalFilter(capitalFilter === "gt_5m" ? "all" : "gt_5m"),
            },
            {
              label: "Stok > 100 Unit",
              active: qtyFilter === "gt_100",
              onClick: () => setQtyFilter(qtyFilter === "gt_100" ? "all" : "gt_100"),
            },
          ].map((chip) => (
            <button
              key={chip.label}
              type="button"
              onClick={chip.onClick}
              className={cn(
                "rounded-full border px-3 py-1 text-[11.5px] font-semibold transition cursor-pointer",
                chip.active
                  ? "border-[#007AFF] bg-[#007AFF] text-white"
                  : "border-[#DCE3EE] bg-[#F8FAFC] text-[#475569] hover:border-[#007AFF]/40 hover:text-[#0F172A]",
              )}
            >
              {chip.label}
            </button>
          ))}
        </div>

        <ServerSearchBar value={search} onChange={setSearch} />

        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">Gudang</span>
            <select value={warehouseId} onChange={(e) => setWarehouseId(e.target.value)} className={selectCls}>
              <option value="">Semua Gudang</option>
              {warehouses.map((w) => (
                <option key={w.id} value={w.id}>
                  {w.code} — {w.name}
                </option>
              ))}
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">Rentang Aging</span>
            <select
              value={agingFilter}
              onChange={(e) => setAgingFilter(e.target.value as AgingFilter)}
              className={selectCls}
            >
              <option value="all">Semua (≥ 60 hari)</option>
              <option value="60_90">60 – 90 hari</option>
              <option value="91_150">91 – 150 hari</option>
              <option value="gt_150">&gt; 150 hari</option>
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">Rekomendasi Aksi</span>
            <select
              value={actionFilter}
              onChange={(e) => setActionFilter(e.target.value as ActionFilter)}
              className={selectCls}
            >
              <option value="all">Semua Rekomendasi</option>
              <option value="clearance">Clearance Markdown 35%</option>
              <option value="bundle">Bundle dengan Fast-Mover</option>
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">Modal Tertahan</span>
            <select
              value={capitalFilter}
              onChange={(e) => setCapitalFilter(e.target.value as CapitalFilter)}
              className={selectCls}
            >
              <option value="all">Semua Nilai</option>
              <option value="lt_500k">&lt; Rp500 rb</option>
              <option value="500k_2m">Rp500 rb – Rp2 jt</option>
              <option value="2m_5m">Rp2 jt – Rp5 jt</option>
              <option value="gt_5m">&gt; Rp5 jt</option>
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">Stagnant Qty</span>
            <select value={qtyFilter} onChange={(e) => setQtyFilter(e.target.value as QtyFilter)} className={selectCls}>
              <option value="all">Semua Qty</option>
              <option value="1_10">1 – 10 unit</option>
              <option value="11_50">11 – 50 unit</option>
              <option value="51_100">51 – 100 unit</option>
              <option value="gt_100">&gt; 100 unit</option>
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">Kategori</span>
            <select value={categoryFilter} onChange={(e) => setCategoryFilter(e.target.value)} className={selectCls}>
              <option value="">Semua Kategori</option>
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
              <option value="">Semua Brand</option>
              {brands.map((b) => (
                <option key={b} value={b}>
                  {b}
                </option>
              ))}
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">Urutkan</span>
            <select value={sortBy} onChange={(e) => setSortBy(e.target.value as SortOption)} className={selectCls}>
              <option value="tied_desc">Modal Tertahan Terbesar</option>
              <option value="aging_desc">Aging Terlama</option>
              <option value="qty_desc">Stok Terbanyak</option>
              <option value="sku_asc">SKU (A–Z)</option>
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">Min. Aging (hari)</span>
            <input
              type="number"
              min={0}
              value={minDays}
              onChange={(e) => setMinDays(e.target.value)}
              placeholder="Contoh: 120"
              className={selectCls}
            />
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">Min. Stok (unit)</span>
            <input
              type="number"
              min={0}
              value={minQty}
              onChange={(e) => setMinQty(e.target.value)}
              placeholder="Contoh: 20"
              className={selectCls}
            />
          </label>
        </div>
      </div>

      <EnterpriseDataTable
        data={filteredItems}
        columns={columns}
        getRowId={(r) => `${r.id}-${r.warehouse}`}
        exportFilename="sentrix-dead-stock.csv"
      />

      <ServerPaginationBar
        page={page}
        totalPages={totalPages}
        total={total}
        pageSize={pageSize}
        onPageChange={setPage}
      />
    </div>
  );
}
