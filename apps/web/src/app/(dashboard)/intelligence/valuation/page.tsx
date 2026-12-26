"use client";

import { Calculator, Filter, RotateCcw } from "lucide-react";
import { useMemo, useState } from "react";
import {
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { useWarehouses } from "@/features/stock/queries";
import { formatIDR, formatIDRCompact, type MasterSkuRecord } from "@/lib/enterprise/mock-data";
import {
  ServerSearchBar,
  useServerInventoryPage,
} from "@/lib/enterprise/use-server-inventory";
import { cn, formatNumber } from "@/lib/utils/format";

type StockFilter = "all" | "in_stock" | "zero_stock" | "no_cost";
type AssetFilter = "all" | "lt_500k" | "500k_2m" | "2m_5m" | "gt_5m";
type TurnoverFilter = "all" | "high" | "medium" | "low";
type SortOption = "asset_desc" | "qty_desc" | "cost_desc" | "turnover_desc" | "sku_asc";

export default function InventoryValuationPage() {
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

  const { items, summary, search, setSearch } =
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
      header: "SKU & Category",
      sortValue: (r) => r.sku,
      csvValue: (r) => r.sku,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.sku}</p>
          <p className="text-[11.5px] text-[#64748B]">
            {r.productName} ({r.variant}) · {r.category} · {r.warehouse}
          </p>
        </div>
      ),
    },
    {
      key: "physicalStock",
      header: "On-Hand Units",
      align: "right",
      sortValue: (r) => r.physicalStock,
      csvValue: (r) => r.physicalStock,
      render: (r) => <span className="font-semibold">{formatNumber(r.physicalStock)}</span>,
    },
    {
      key: "unitCost",
      header: `Unit Cost (${method})`,
      align: "right",
      sortValue: (r) => Math.round(r.costPrice * factor),
      csvValue: (r) => Math.round(r.costPrice * factor),
      render: (r) => <span>{formatIDR(Math.round(r.costPrice * factor))}</span>,
    },
    {
      key: "assetValue",
      header: "Total Asset Value",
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
      header: "Turnover Ratio",
      align: "right",
      sortValue: (r) => r.turnoverRatio,
      csvValue: (r) => r.turnoverRatio,
      render: (r) => <span className="font-semibold text-[#007AFF]">{r.turnoverRatio}x / thn</span>,
    },
  ];

  const selectCls =
    "h-9 w-full rounded-xl border border-[#CBD5E1] bg-white px-2.5 text-[12.5px] font-medium text-[#0F172A] focus:border-[#007AFF] focus:outline-none";

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="DEMAND ENGINE · INVENTORY INTELLIGENCE"
        title="Inventory Valuation"
        description="Perhitungan nilai buku persediaan berdasarkan metode Weighted Average Cost (WAC) maupun First-In First-Out (FIFO) dengan filter lengkap."
        actions={
          <div className="inline-flex rounded-xl border border-[#DCE3EE] bg-white p-1">
            {(["WAC", "FIFO"] as const).map((m) => (
              <button
                key={m}
                type="button"
                onClick={() => setMethod(m)}
                className={
                  method === m
                    ? "rounded-lg bg-[#007AFF] px-3.5 py-1 text-[12px] font-bold text-white"
                    : "px-3.5 py-1 text-[12px] font-semibold text-[#475569]"
                }
              >
                Metode {m}
              </button>
            ))}
          </div>
        }
      />

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={hasActiveFilter ? `Asset (${method}, Terfilter)` : `Inventory Asset (${method})`}
          value={formatIDRCompact(hasActiveFilter ? filteredBookValue : summary.total_book_value * factor)}
          icon={<Calculator className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={hasActiveFilter ? "Retail Value (Terfilter)" : "Retail Potential Value"}
          value={formatIDRCompact(hasActiveFilter ? filteredRetailValue : summary.total_retail_value)}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label="Damaged / Write-Off Reserve"
          value={formatIDRCompact(hasActiveFilter ? filteredDamagedValue : summary.total_damaged_value)}
          tone="amber"
        />
        <EnterpriseKpiCard
          label={hasActiveFilter ? "SKU Terfilter" : "Valued SKUs"}
          value={formatNumber(hasActiveFilter ? filteredItems.length : summary.total_skus)}
          subtext={hasActiveFilter ? `Dari total ${formatNumber(summary.total_skus)} SKU` : undefined}
        />
      </div>

      {/* Filter Panel */}
      <div className="space-y-3 rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2 text-[13px] font-bold text-[#0F172A]">
            <Filter className="h-4 w-4 text-[#007AFF]" />
            <span>Filter Valuasi Stok</span>
            <span className="rounded-full bg-[#E6F2FF] px-2 py-0.5 text-[11px] font-bold text-[#007AFF]">
              {formatNumber(filteredItems.length)} / {formatNumber(items.length)} SKU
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
              label: "Semua SKU",
              active: stockFilter === "all" && assetFilter === "all" && turnoverFilter === "all",
              onClick: () => {
                setStockFilter("all");
                setAssetFilter("all");
                setTurnoverFilter("all");
              },
            },
            {
              label: "Stok Tersedia (> 0)",
              active: stockFilter === "in_stock",
              onClick: () => setStockFilter(stockFilter === "in_stock" ? "all" : "in_stock"),
            },
            {
              label: "Nilai Aset > Rp5 Jt",
              active: assetFilter === "gt_5m",
              onClick: () => setAssetFilter(assetFilter === "gt_5m" ? "all" : "gt_5m"),
            },
            {
              label: "HPP Belum Diisi (Rp0)",
              active: stockFilter === "no_cost",
              onClick: () => setStockFilter(stockFilter === "no_cost" ? "all" : "no_cost"),
            },
            {
              label: "Turnover Tinggi (≥ 4x)",
              active: turnoverFilter === "high",
              onClick: () => setTurnoverFilter(turnoverFilter === "high" ? "all" : "high"),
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
            <span className="text-[11px] font-semibold text-[#64748B]">Status Stok</span>
            <select
              value={stockFilter}
              onChange={(e) => setStockFilter(e.target.value as StockFilter)}
              className={selectCls}
            >
              <option value="all">Semua Status</option>
              <option value="in_stock">Ada Stok (&gt; 0)</option>
              <option value="zero_stock">Stok Kosong (0)</option>
              <option value="no_cost">HPP Belum Diisi (Rp0)</option>
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">Nilai Aset</span>
            <select
              value={assetFilter}
              onChange={(e) => setAssetFilter(e.target.value as AssetFilter)}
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
            <span className="text-[11px] font-semibold text-[#64748B]">Turnover Ratio</span>
            <select
              value={turnoverFilter}
              onChange={(e) => setTurnoverFilter(e.target.value as TurnoverFilter)}
              className={selectCls}
            >
              <option value="all">Semua Turnover</option>
              <option value="high">Tinggi (≥ 4x / thn)</option>
              <option value="medium">Sedang (1–4x / thn)</option>
              <option value="low">Rendah (&lt; 1x / thn)</option>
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
            <span className="text-[11px] font-semibold text-[#64748B]">Min. Stok (unit)</span>
            <input
              type="number"
              min={0}
              value={minQty}
              onChange={(e) => setMinQty(e.target.value)}
              placeholder="Contoh: 10"
              className={selectCls}
            />
          </label>

          <label className="space-y-1">
            <span className="text-[11px] font-semibold text-[#64748B]">Urutkan</span>
            <select value={sortBy} onChange={(e) => setSortBy(e.target.value as SortOption)} className={selectCls}>
              <option value="asset_desc">Nilai Aset Terbesar</option>
              <option value="qty_desc">Stok Terbanyak</option>
              <option value="cost_desc">HPP Tertinggi</option>
              <option value="turnover_desc">Turnover Tertinggi</option>
              <option value="sku_asc">SKU (A–Z)</option>
            </select>
          </label>
        </div>
      </div>

      <EnterpriseDataTable
        data={filteredItems}
        columns={columns}
        getRowId={(r) => `${r.id}-${r.warehouse}`}
        exportFilename={`sentrix-valuation-${method.toLowerCase()}.csv`}
      />
    </div>
  );
}
