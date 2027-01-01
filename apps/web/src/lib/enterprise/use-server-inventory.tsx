"use client";

import { useQuery } from "@tanstack/react-query";
import { Search } from "lucide-react";
import { TablePagination } from "@/components/enterprise/table-pagination";
import { useEffect, useMemo, useState } from "react";
import { api } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import type { MasterSkuRecord } from "@/lib/enterprise/mock-data";

export type ApiInventoryIntelligenceRow = {
  id: string;
  product_id: string;
  parent_sku: string;
  sku: string;
  product_name: string;
  image_url?: string; // variant image, else product image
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
  // Unit totals over every matching SKU (not only the current page).
  total_physical: number;
  total_available: number;
  total_reserved: number;
  total_non_sellable: number;
  out_of_stock_skus: number;
};

/** Server-side filters: the analysis views plus one per row status. */
export type InventoryStatusFilter =
  | "all"
  | "low_stock"
  | "dead_stock"
  | "active_velocity"
  | "status_active"
  | "status_low"
  | "status_out"
  | "status_inactive";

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
  total_physical: 0,
  total_available: 0,
  total_reserved: 0,
  total_non_sellable: 0,
  out_of_stock_skus: 0,
};

export function toMasterSkuRecord(r: ApiInventoryIntelligenceRow): MasterSkuRecord {
  return {
    id: r.id,
    parentSku: r.parent_sku,
    sku: r.sku,
    productName: r.product_name,
    imageUrl: r.image_url || undefined,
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
  filter?: InventoryStatusFilter;
  warehouseId?: string;
  pageSize?: number;
}) {
  const canRead = useCan("inventory:read");
  const [pageSize, setPageSizeState] = useState(opts?.pageSize ?? 50);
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
    setPageSize: (size: number) => {
      setPageSizeState(size);
      setPage(1);
    },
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
      <div className="relative w-full min-w-0 flex-1 sm:min-w-[260px]">
        <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#94A3B8]" />
        <input
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder={placeholder}
          className="h-10 w-full rounded-lg border border-[#CBD5E1] pr-3 pl-9 text-[13px] text-[#0F172A] focus:border-[#007AFF] focus:outline-none sm:h-9 sm:text-[12.5px]"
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
  return (
    <TablePagination
      page={page}
      pages={totalPages}
      total={total}
      pageSize={pageSize}
      onPage={onPageChange}
      className="rounded-xl border border-[#E2E8F0]"
    />
  );
}
