"use client";

import { useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import { api } from "@/lib/api/client";
import { useCan, useSession } from "@/lib/auth/session";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";

// Sales of non-cancelled marketplace orders (GET /api/v1/sales/orders), used for
// revenue figures in Consolidated Analytics and Stores. Profit is analysed in
// PROViO Insight (ProfitOS), not here.

export type RawSalesOrder = {
  id: string;
  orderSn: string;
  orderDate: string;
  sellerStoreCode?: string;
  sellerStoreName?: string;
  marketplace: string;
  storeName: string;
  warehouseCode: string;
  category: string;
  productName: string;
  variation: string;
  sku: string;
  quantity: number;
  originalUnitPrice: number;
  sellerDiscount: number;
  buyerPaidAmount: number;
  sellerFundedRefund: number;
  orderStatus: "COMPLETED" | "SHIPPED" | "PROCESSED" | "TO_RETURN";
  escrowConfirmed: boolean;
  escrowAmount: number | null;
};

export type SalesOrder = RawSalesOrder & {
  sellerStoreCode: string;
  sellerStoreName: string;
  /** Quantity × original unit price. */
  grossSales: number;
  /** Gross sales minus seller discount and seller-funded refunds. */
  netSales: number;
};

export const SALES_ORDERS_QUERY_KEY = ["sales-orders"] as const;

/** Orders of the stores the user may see, with their sales amounts. */
export function useSalesOrders() {
  const me = useSession();
  const canRead = useCan("integrations:read");
  const { visibleStores, canViewAllStores, selectedStoreScope, activeStore, resolveStoreForAccountName } =
    useSellerStores();

  const storeParam =
    selectedStoreScope !== "ALL" && selectedStoreScope !== "NONE"
      ? activeStore?.id || selectedStoreScope
      : undefined;

  const query = useQuery({
    queryKey: [...SALES_ORDERS_QUERY_KEY, me.user_id, selectedStoreScope],
    queryFn: () =>
      api<{ items: RawSalesOrder[] }>("/sales/orders", {
        query: { store_id: storeParam },
      }),
    enabled: canRead && selectedStoreScope !== "NONE",
  });

  const allOrders = useMemo<SalesOrder[]>(() => {
    if (selectedStoreScope === "NONE") return [];
    const visibleCodes = new Set(visibleStores.map((s) => s.storeCode.toUpperCase()));
    const allowedCodes = new Set((me.allowed_store_codes ?? []).map((c) => c.toUpperCase()));
    return (query.data?.items ?? [])
      .map((o) => {
        const owner =
          o.sellerStoreCode && o.sellerStoreCode !== "UNASSIGNED"
            ? { storeCode: o.sellerStoreCode, storeName: o.sellerStoreName || o.sellerStoreCode }
            : resolveStoreForAccountName(o.storeName, o.sku);
        const grossSales = o.quantity * o.originalUnitPrice;
        return {
          ...o,
          sellerStoreCode: owner.storeCode,
          sellerStoreName: owner.storeName,
          grossSales,
          netSales: grossSales - o.sellerDiscount - o.sellerFundedRefund,
        };
      })
      .filter((o) => {
        if (canViewAllStores) return true;
        const up = o.sellerStoreCode.toUpperCase();
        return visibleCodes.has(up) || allowedCodes.has(up);
      });
  }, [query.data, visibleStores, canViewAllStores, selectedStoreScope, me.allowed_store_codes, resolveStoreForAccountName]);

  return { allOrders, isLoading: query.isLoading };
}
