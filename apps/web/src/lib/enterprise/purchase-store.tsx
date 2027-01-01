"use client";

import { useQuery } from "@tanstack/react-query";
import { usePathname } from "next/navigation";
import { createContext, useContext, useMemo } from "react";
import { api } from "@/lib/api/client";
import { sanitizeSpreadsheetFormula } from "@/lib/utils/csv-sanitize";
import { SALES_ORDERS_QUERY_KEY } from "@/lib/enterprise/sales-orders";
import type { Balance, Page, Product } from "@/lib/api/types";
import { useCan, useCanModule, useSession } from "@/lib/auth/session";
import type { MasterSkuRecord } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import {
  useGoodsReceivings,
  usePurchaseOrders,
  useSuppliers,
  type GoodsReceiving,
  type PurchaseOrder,
  type Supplier,
} from "@/features/purchase/api";

// Purchase data lives in PostgreSQL behind /api/v1/purchase/* (see features/purchase/api.ts).
// These aliases keep the names other screens import.
export type {
  PaymentTerms,
  PurchaseHistoryEvent,
  PurchaseOrderLine,
  PurchaseOrderStatus,
} from "@/features/purchase/api";
export type SupplierRecord = Supplier;
export type PurchaseOrderRecord = PurchaseOrder;
export type GoodsReceivingRecord = GoodsReceiving;
export type GrnLineRecord = GoodsReceiving["lines"][number];

type PurchaseContextValue = {
  suppliers: SupplierRecord[];
  purchaseOrders: PurchaseOrderRecord[];
  goodsReceivings: GoodsReceivingRecord[];
  centralInventory: MasterSkuRecord[];
  masterProductsCount: number;
  purchaseLoading: boolean;
};

const PurchaseContext = createContext<PurchaseContextValue | null>(null);

type ApiChannelMapping = {
  id: string;
  variantId: string;
  internalSku: string;
  productName: string;
  channel: string;
  storeName: string;
  sellerStoreCode: string;
  externalProductId: string;
  externalVariantId: string;
  externalSku: string;
  allocatedQty: number;
  sellingPrice: number;
  syncStatus: "SYNCED" | "PENDING" | "FAILED" | "CONFLICT";
};

const CENTRAL_CATALOG_ROUTES = new Set([
  "/products",
  "/consolidated",
  "/stock-transfer",
  "/stock-adjustment",
  "/allocation",
  "/reports/inventory",
  "/purchase",
  "/purchase/reports",
  "/purchase/orders/new",
]);

export function PurchaseProvider({ children }: { children: React.ReactNode }) {
  const me = useSession();
  const pathname = usePathname() ?? "";
  const canCatalog = useCan("catalog:read");
  const canInventory = useCan("inventory:read");
  const canIntegrations = useCan("integrations:read");
  const canProcureModule = useCanModule("PROCURE");
  const { activeStore, visibleStores, canViewAllStores, selectedStoreScope } = useSellerStores();

  // Lazy / route-scoped fetching (ISO 25010 P1): never preload 20k rows globally
  // on /orders, /sync/*, /insight/*, /reconciliation, /inventory, /intelligence/*, /logs, /settings, etc.
  const needsPurchaseDocs =
    canProcureModule && (pathname.startsWith("/purchase") || pathname === "/consolidated");
  const needsCentralCatalog =
    CENTRAL_CATALOG_ROUTES.has(pathname) ||
    (pathname.startsWith("/purchase/orders/") && pathname.endsWith("/edit"));

  const suppliersQuery = useSuppliers(needsPurchaseDocs);
  const ordersQuery = usePurchaseOrders(needsPurchaseDocs);
  const receivingsQuery = useGoodsReceivings(needsPurchaseDocs);
  const suppliers = useMemo(() => suppliersQuery.data ?? [], [suppliersQuery.data]);

  const purchaseOrders = useMemo(() => {
    if (selectedStoreScope === "NONE") return [];
    const all = ordersQuery.data ?? [];
    const allowedCodes = new Set(
      [...visibleStores.map((s) => s.storeCode), ...(me.allowed_store_codes ?? [])].map((c) => c.toUpperCase()),
    );
    const allowedIds = new Set(visibleStores.map((s) => s.id));
    return all.filter((po) => {
      if (!canViewAllStores) {
        const matchesAllowed =
          (po.storeId && allowedIds.has(po.storeId)) ||
          (po.storeCode && allowedCodes.has(po.storeCode.toUpperCase()));
        if (!matchesAllowed) return false;
      }
      if (!activeStore) return true;
      if (po.storeId === activeStore.id || po.storeCode === activeStore.storeCode) return true;
      return canViewAllStores && !po.storeId && !po.storeCode;
    });
  }, [ordersQuery.data, selectedStoreScope, visibleStores, me.allowed_store_codes, canViewAllStores, activeStore]);

  const goodsReceivings = useMemo(() => {
    if (selectedStoreScope === "NONE") return [];
    const all = receivingsQuery.data ?? [];
    if (canViewAllStores && !activeStore) return all;
    const allowedPoIds = new Set(purchaseOrders.map((po) => po.id));
    return all.filter((g) => allowedPoIds.has(g.poId));
  }, [receivingsQuery.data, selectedStoreScope, canViewAllStores, activeStore, purchaseOrders]);
  const purchaseLoading = suppliersQuery.isLoading || ordersQuery.isLoading || receivingsQuery.isLoading;

  const productsQuery = useQuery({
    queryKey: ["products"],
    queryFn: () => api<Page<Product>>("/products", { query: { limit: 2000 } }),
    enabled: canCatalog && needsCentralCatalog,
  });

  const balancesQuery = useQuery({
    queryKey: ["inventory-balances", "central-store"],
    queryFn: () => api<Page<Balance>>("/inventory/balances", { query: { limit: 20000 } }),
    enabled: canInventory && needsCentralCatalog,
  });

  const mappingsQuery = useQuery({
    queryKey: ["channel-mappings"],
    queryFn: () => api<{ items: ApiChannelMapping[] }>("/integrations/mappings"),
    enabled: canIntegrations && needsCentralCatalog,
  });

  const velocityOrdersQuery = useQuery({
    // Same query as useSalesOrders, so both share one cache entry.
    queryKey: [...SALES_ORDERS_QUERY_KEY, me.user_id, selectedStoreScope],
    queryFn: () =>
      api<{ items: Array<{ sku: string; quantity: number }> }>("/sales/orders", {
        query: {
          store_id:
            selectedStoreScope !== "ALL" && selectedStoreScope !== "NONE"
              ? activeStore?.id || selectedStoreScope
              : undefined,
        },
      }),
    enabled: canIntegrations && needsCentralCatalog && selectedStoreScope !== "NONE",
  });

  const masterProductsCount = productsQuery.data?.items?.length ?? 0;

  const incomingByVariant = useMemo(() => {
    const m = new Map<string, number>();
    for (const po of purchaseOrders) {
      if (po.status !== "ORDERED" && po.status !== "PARTIALLY_RECEIVED") continue;
      for (const it of po.items) {
        if (it.outstandingQty > 0) m.set(it.variantId, (m.get(it.variantId) ?? 0) + it.outstandingQty);
      }
    }
    return m;
  }, [purchaseOrders]);

  const centralInventory = useMemo<MasterSkuRecord[]>(() => {
    const balancesByVariant = new Map<string, Balance>();
    for (const b of balancesQuery.data?.items ?? []) {
      balancesByVariant.set(b.variant_id, b);
    }

    const mappingsByVariant = new Map<string, ApiChannelMapping[]>();
    for (const m of mappingsQuery.data?.items ?? []) {
      const list = mappingsByVariant.get(m.variantId) ?? [];
      list.push(m);
      mappingsByVariant.set(m.variantId, list);
    }

    const soldQtyBySku = new Map<string, number>();
    for (const ord of velocityOrdersQuery.data?.items ?? []) {
      if (ord.sku) {
        soldQtyBySku.set(ord.sku, (soldQtyBySku.get(ord.sku) ?? 0) + (ord.quantity || 0));
      }
    }

    const fromDb: MasterSkuRecord[] = (productsQuery.data?.items ?? []).flatMap((p) =>
      p.variants.map((v) => {
        const bal = balancesByVariant.get(v.id);
        const varMappings = mappingsByVariant.get(v.id) ?? [];
        const physical = bal?.on_hand ?? 0;
        const damaged = bal?.damaged ?? 0;
        const reserved = bal?.reserved ?? 0;
        // Ordered but not yet received units (open purchase orders) are incoming stock.
        const incoming = (bal?.incoming ?? 0) + (incomingByVariant.get(v.id) ?? 0);
        const safety = bal?.safety_stock ?? 0;
        const available = bal?.available ?? Math.max(0, physical - damaged - reserved - safety);
        const attrs = (v.attributes ?? {}) as Record<string, unknown>;
        const variationLabel =
          typeof attrs.variation === "string" && attrs.variation
            ? attrs.variation
            : "Default";
        const attrPrice =
          typeof attrs.selling_price === "number"
            ? attrs.selling_price
            : typeof attrs.selling_price === "string"
              ? Number(attrs.selling_price) || 0
              : 0;
        const attrCost =
          typeof attrs.cost_price === "number"
            ? attrs.cost_price
            : typeof attrs.cost_price === "string"
              ? Number(attrs.cost_price) || 0
              : 0;
        const sellingPrice = attrPrice || varMappings[0]?.sellingPrice || 0;
        const allocated = varMappings.reduce((s, m) => s + (m.allocatedQty || 0), 0);

        const sold90d = soldQtyBySku.get(v.sku) ?? 0;
        const dailyVel = sold90d > 0 ? Number((sold90d / 90).toFixed(2)) : 0;
        const turnover = physical > 0 && sold90d > 0 ? Number(((sold90d * 4) / physical).toFixed(1)) : 0;

        return {
          id: v.id,
          productId: p.id,
          parentSku: p.internal_sku,
          sku: v.sku,
          productName: p.name,
          variant: variationLabel,
          barcode: v.barcode || p.barcode || "—",
          imageUrl: v.image_url || p.image_url || undefined,
          parentImageUrl: p.image_url || undefined,
          brand: p.brand || "—",
          category: p.category || "General",
          subcategory: p.subcategory || undefined,
          categoryId: p.category_id || undefined,
          subcategoryId: p.subcategory_id || undefined,
          categoryCode: p.category_code || undefined,
          isBundle: false,
          costPrice: attrCost,
          sellingPrice,
          minStock: 0,
          safetyStock: safety,
          reorderPoint: safety,
          physicalStock: physical,
          damagedStock: damaged,
          quarantinedStock: 0,
          incomingStock: incoming,
          reservedStock: reserved,
          availableStock: available,
          allocatedStock: allocated || available,
          warehouse: bal?.warehouse || "WH-UTAMA",
          warehouseId: bal?.warehouse_id,
          binLocation: "CENTRAL",
          dailyVelocity: dailyVel,
          daysWithoutSale: sold90d > 0 ? 0 : 30,
          turnoverRatio: turnover,
          productStatus: p.status,
          status:
            v.status !== "ACTIVE"
              ? "INACTIVE"
              : available <= 0
                ? "OUT_OF_STOCK"
                : available <= safety
                  ? "LOW_STOCK"
                  : "ACTIVE",
          mappings: varMappings.map((m) => ({
            channel: m.channel,
            storeName: m.storeName,
            externalProductId: m.externalProductId,
            externalVariantId: m.externalVariantId,
            externalSku: m.externalSku,
            allocatedQty: m.allocatedQty,
            confirmedQty: m.allocatedQty,
            syncStatus: m.syncStatus,
          })),
        };
      }),
    );

    return fromDb;
  }, [productsQuery.data, balancesQuery.data, mappingsQuery.data, velocityOrdersQuery.data, incomingByVariant]);

  return (
    <PurchaseContext.Provider
      value={{
        suppliers,
        purchaseOrders,
        goodsReceivings,
        centralInventory,
        masterProductsCount,
        purchaseLoading,
      }}
    >
      {children}
    </PurchaseContext.Provider>
  );
}

export function usePurchaseStore() {
  const ctx = useContext(PurchaseContext);
  if (!ctx) throw new Error("usePurchaseStore must be used inside PurchaseProvider");
  return ctx;
}

export function exportToExcelXML(
  filename: string,
  sheetName: string,
  headers: string[],
  rows: (string | number)[][],
) {
  const esc = (v: string | number) =>
    sanitizeSpreadsheetFormula(v)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");

  const headerXml = `<Row>${headers.map((h) => `<Cell><Data ss:Type="String">${esc(h)}</Data></Cell>`).join("")}</Row>`;
  const bodyXml = rows
    .map(
      (r) =>
        `<Row>${r
          .map((c) =>
            typeof c === "number"
              ? `<Cell><Data ss:Type="Number">${c}</Data></Cell>`
              : `<Cell><Data ss:Type="String">${esc(c)}</Data></Cell>`,
          )
          .join("")}</Row>`,
    )
    .join("");

  const xml = `<?xml version="1.0"?><?mso-application progid="Excel.Sheet"?>
<Workbook xmlns="urn:schemas-microsoft-com:office:spreadsheet"
 xmlns:ss="urn:schemas-microsoft-com:office:spreadsheet">
 <Worksheet ss:Name="${esc(sheetName.slice(0, 28))}">
  <Table>${headerXml}${bodyXml}</Table>
 </Worksheet>
</Workbook>`;

  const blob = new Blob([xml], { type: "application/vnd.ms-excel;charset=utf-8;" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}
