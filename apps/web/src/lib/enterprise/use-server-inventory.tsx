"use client";

import { useQuery } from "@tanstack/react-query";
import { ChevronLeft, ChevronRight, Search } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { api } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import type { MasterSkuRecord } from "@/lib/enterprise/mock-data";
import { formatNumber } from "@/lib/utils/format";

export type ApiInventoryIntelligenceRow = {
  id: string;
  product_id: string;
  parent_sku: string;
  sku: string;
  product_name: string;
  variant: string;
  category: string;
  brand: string;
  warehouse_id: string;
  warehouse: string;
  physical_stock: number;
  reserved_stock: number;
  damaged_stock: number;
  quarantined_stock: number;
  incoming_stock: number;
  safety_stock: number;
  available_stock: number;
  cost_price: number;
  selling_price: number;
  sold_90d: number;
  daily_velocity: number;
  days_without_sale: number;
  turnover_ratio: number;
  status: MasterSkuRecord["status"];
};

export type ApiInventoryIntelligenceSummary = {
  total_skus: number;
  low_stock_skus: number;
  dead_stock_skus: number;
  active_velocity_skus: number;
  total_book_value: number;
  total_retail_value: number;
  total_damaged_value: number;
  dead_stock_capital: number;
  projected_30d_demand: number;
  reorder_skus: number;
};

const EMPTY_SUMMARY: ApiInventoryIntelligenceSummary = {
  total_skus: 0,
  low_stock_skus: 0,
  dead_stock_skus: 0,
  active_velocity_skus: 0,
  total_book_value: 0,
  total_retail_value: 0,
  total_damaged_value: 0,
  dead_stock_capital: 0,
  projected_30d_demand: 0,
  reorder_skus: 0,
};

export function toMasterSkuRecord(r: ApiInventoryIntelligenceRow): MasterSkuRecord {
  return {
    id: r.id,
    parentSku: r.parent_sku,
    sku: r.sku,
    productName: r.product_name,
    variant: r.variant,
    barcode: "—",
    brand: r.brand,
    category: r.category,
    isBundle: false,
    costPrice: r.cost_price,
    sellingPrice: r.selling_price,
    minStock: 0,
    safetyStock: r.safety_stock,
    reorderPoint: r.safety_stock,
    physicalStock: r.physical_stock,
    damagedStock: r.damaged_stock,
    quarantinedStock: r.quarantined_stock,
    incomingStock: r.incoming_stock,
    reservedStock: r.reserved_stock,
    availableStock: r.available_stock,
    allocatedStock: r.available_stock,
    warehouse: r.warehouse,
    warehouseId: r.warehouse_id || undefined,
    binLocation: "CENTRAL",
    dailyVelocity: r.daily_velocity,
    daysWithoutSale: r.days_without_sale,
    turnoverRatio: r.turnover_ratio,
    status: r.status,
    mappings: [],
  };
}

export function useServerInventoryPage(opts?: {
  filter?: "all" | "low_stock" | "dead_stock" | "active_velocity";
  warehouseId?: string;
  pageSize?: number;
}) {
  const canRead = useCan("inventory:read");
  const pageSize = opts?.pageSize ?? 50;
  const filter = opts?.filter ?? "all";
  const warehouseId = opts?.warehouseId ?? "";

  const [search, setSearch] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [page, setPage] = useState(1);

  useEffect(() => {
    const t = setTimeout(() => {
      setDebouncedSearch(search.trim());
      setPage(1);
    }, 250);
    return () => clearTimeout(t);
  }, [search]);

  useEffect(() => {
    setPage(1);
  }, [filter, warehouseId]);

  const offset = (page - 1) * pageSize;

  const query = useQuery({
    queryKey: ["inventory-intelligence", filter, warehouseId, debouncedSearch, pageSize, offset],
    queryFn: () => {
      const sp = new URLSearchParams();
      sp.set("limit", String(pageSize));
      sp.set("offset", String(offset));
      if (filter !== "all") sp.set("filter", filter);
      if (warehouseId) sp.set("warehouse_id", warehouseId);
      if (debouncedSearch) sp.set("q", debouncedSearch);
      return api<{
        items: ApiInventoryIntelligenceRow[];
        total: number;
        summary: ApiInventoryIntelligenceSummary;
      }>(`/inventory/intelligence?${sp.toString()}`);
    },
    enabled: canRead,
  });

  const items = useMemo(
    () => (query.data?.items ?? []).map(toMasterSkuRecord),
    [query.data],
  );
  const total = query.data?.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / pageSize));
  const summary = query.data?.summary ?? EMPTY_SUMMARY;

  return {
    items,
    total,
    summary,
    page,
    setPage,
    pageSize,
    totalPages,
    search,
    setSearch,
    isLoading: query.isLoading,
    isFetching: query.isFetching,
    refetch: query.refetch,
  };
}

export function ServerSearchBar({
  value,
  onChange,
  placeholder = "Cari SKU, SKU Induk, nama produk, variasi, atau kategori di server...",
  rightSlot,
}: {
  value: string;
  onChange: (v: string) => void;
  placeholder?: string;
  rightSlot?: React.ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2.5 rounded-xl border border-[#E2E8F0] bg-white p-2.5">
      <div className="relative min-w-[260px] flex-1">
        <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#94A3B8]" />
        <input
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder={placeholder}
          className="h-9 w-full rounded-lg border border-[#CBD5E1] pr-3 pl-9 text-[12.5px] text-[#0F172A] focus:border-[#007AFF] focus:outline-none"
        />
      </div>
      {rightSlot}
    </div>
  );
}

export function ServerPaginationBar({
  page,
  totalPages,
  total,
  pageSize,
  onPageChange,
}: {
  page: number;
  totalPages: number;
  total: number;
  pageSize: number;
  onPageChange: (next: number) => void;
}) {
  const from = total === 0 ? 0 : (page - 1) * pageSize + 1;
  const to = Math.min(total, page * pageSize);
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[#E2E8F0] bg-white px-4 py-2.5 text-[12.5px] text-[#475569]">
      <span>
        Paginasi Server: menampilkan <b>{formatNumber(from)}–{formatNumber(to)}</b> dari{" "}
        <b>{formatNumber(total)}</b> baris
      </span>
      <div className="flex items-center gap-1.5">
        <button
          type="button"
          disabled={page <= 1}
          onClick={() => onPageChange(Math.max(1, page - 1))}
          className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-[#CBD5E1] bg-white text-[#334155] hover:bg-[#F8FAFC] disabled:opacity-40"
          aria-label="Halaman sebelumnya"
        >
          <ChevronLeft className="h-4 w-4" />
        </button>
        <span className="px-2.5 font-semibold text-[#0F172A]">
          Hal {formatNumber(page)} / {formatNumber(totalPages)}
        </span>
        <button
          type="button"
          disabled={page >= totalPages}
          onClick={() => onPageChange(Math.min(totalPages, page + 1))}
          className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-[#CBD5E1] bg-white text-[#334155] hover:bg-[#F8FAFC] disabled:opacity-40"
          aria-label="Halaman berikutnya"
        >
          <ChevronRight className="h-4 w-4" />
        </button>
      </div>
    </div>
  );
}
