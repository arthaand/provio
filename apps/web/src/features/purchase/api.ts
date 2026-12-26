"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";

// Shapes returned by /api/v1/purchase/* (services/api/internal/application/purchasing).

export type PaymentTerms = "CASH" | "COD" | "CBD" | "NET_7" | "NET_14" | "NET_30" | "NET_45" | "NET_60";
export type SupplierStatus = "ACTIVE" | "INACTIVE" | "BLACKLISTED";

export type Supplier = {
  id: string;
  code: string;
  name: string;
  contactPerson: string;
  phone: string;
  email: string;
  address: string;
  website: string;
  /** What the supplier sells. */
  productName: string;
  productCategory: string;
  productLinks: string[];
  /** The same links, each with the parent SKU of the master product it supplies. */
  productLinkDetails?: ProductLink[];
  paymentTerms: PaymentTerms;
  status: SupplierStatus;
  notes: string;
  createdAt: string;
  updatedAt: string;
};

export type SupplierInput = Omit<Supplier, "id" | "createdAt" | "updatedAt">;

/** A supplier's product page and the master product (parent SKU) it is for. */
export type ProductLink = { url: string; parentSku: string; productName?: string; productImageUrl?: string };

/** A master product found by parent SKU or name (GET /purchase/parent-skus). */
export type ParentSKU = { sku: string; name: string; imageUrl: string };

export type PurchaseOrderStatus =
  | "DRAFT"
  | "PENDING_APPROVAL"
  | "APPROVED"
  | "ORDERED"
  | "PARTIALLY_RECEIVED"
  | "COMPLETED"
  | "CANCELLED";

export type PurchaseOrderLine = {
  id: string;
  variantId: string;
  parentSku?: string;
  parentImageUrl?: string;
  sku: string;
  productName: string;
  variantName: string;
  imageUrl?: string;
  productLinks?: string[];
  barcode: string;
  orderedQty: number;
  acceptedQty: number;
  damagedQty: number;
  rejectedQty: number;
  outstandingQty: number;
  unitCost: number;
  lineTotal: number;
};

export type PurchaseHistoryEvent = { at: string; actor: string; event: string; detail: string };

export type AdditionalCostType = "IMPORT_SHIPPING" | "LOCAL_SHIPPING" | "CUSTOMS" | "INSURANCE" | "HANDLING" | "OTHER";

export const ADDITIONAL_COST_TYPES: { value: AdditionalCostType; label: string }[] = [
  { value: "IMPORT_SHIPPING", label: "Biaya kirim impor" },
  { value: "LOCAL_SHIPPING", label: "Biaya kirim lokal (ekspedisi)" },
  { value: "CUSTOMS", label: "Bea cukai & pajak impor" },
  { value: "INSURANCE", label: "Asuransi pengiriman" },
  { value: "HANDLING", label: "Bongkar muat / handling" },
  { value: "OTHER", label: "Biaya lainnya" },
];

export type AdditionalCost = {
  id: string;
  poId: string;
  costType: AdditionalCostType;
  costTypeLabel: string;
  description: string;
  vendor: string;
  reference: string;
  costDate: string;
  amount: number;
  includeInHpp: boolean;
  /** Already in an HPP (received units); cannot be deleted. */
  applied: boolean;
  createdByName: string;
  createdAt: string;
};

export type AdditionalCostInput = {
  costType: AdditionalCostType;
  description: string;
  vendor: string;
  reference: string;
  costDate: string;
  amount: number;
  includeInHpp: boolean;
};

export type PurchaseOrder = {
  id: string;
  poNumber: string;
  storeId: string;
  storeCode: string;
  storeName: string;
  supplierId: string;
  supplierName: string;
  warehouseId: string;
  warehouseCode: string;
  orderDate: string;
  expectedDeliveryDate: string;
  subtotal: number;
  discountAmount: number;
  taxPct: number;
  taxAmount: number;
  shippingCost: number;
  totalAmount: number;
  /** The supplier's own order / invoice number, or a link to it. */
  orderReference: string;
  attachmentName: string;
  status: PurchaseOrderStatus;
  notes: string;
  createdBy: string;
  createdByName: string;
  approvedBy: string;
  approvedByName: string;
  orderedAt: string | null;
  completedAt: string | null;
  cancelledAt: string | null;
  createdAt: string;
  updatedAt: string;
  items: PurchaseOrderLine[];
  history: PurchaseHistoryEvent[];
  /** Costs added after the order was created (import / local shipping, customs …). */
  additionalCosts: AdditionalCost[];
  additionalCostTotal: number;
  /** Total + additional costs. */
  landedTotal: number;
};

export type PurchaseOrderInput = {
  storeId?: string;
  supplierId: string;
  warehouseId: string;
  orderDate: string;
  expectedDeliveryDate: string;
  discountAmount: number;
  taxPct: number;
  shippingCost: number;
  /** The supplier's own order / invoice number, or a link to it. */
  orderReference: string;
  attachmentName: string;
  notes: string;
  submit: boolean;
  items: { variantId: string; orderedQty: number; unitCost: number }[];
};

export type PurchaseOrderAction = "SUBMIT" | "APPROVE" | "ORDER" | "CANCEL";

export type GoodsReceivingLine = {
  id: string;
  poItemId: string;
  variantId: string;
  sku: string;
  productName: string;
  variantName: string;
  barcode: string;
  orderedQty: number;
  previouslyReceived: number;
  currentReceived: number;
  damagedQty: number;
  rejectedQty: number;
  acceptedQty: number;
  outstandingQty: number;
  unitCost: number;
  ledgerEntryId: string;
  warehouseId?: string;
  warehouseCode?: string;
  locationId?: string;
  binLocation?: string;
};

export type GoodsReceiving = {
  id: string;
  grnNumber: string;
  poId: string;
  poNumber: string;
  supplierId: string;
  supplierName: string;
  warehouseId: string;
  warehouseCode: string;
  locationId: string;
  binLocation: string;
  receivingDate: string;
  photoNames: string[];
  status: string;
  notes: string;
  receivedBy: string;
  receivedByName: string;
  postedAt: string | null;
  createdAt: string;
  ledgerEntryRef: string;
  syncTriggered: boolean;
  lines: GoodsReceivingLine[];
};

export type GoodsReceivingInput = {
  id: string;
  poId: string;
  receivingDate: string;
  locationId: string;
  photoNames: string[];
  notes: string;
  lines: {
    poItemId: string;
    currentReceived: number;
    damagedQty: number;
    rejectedQty: number;
    warehouseId?: string;
    locationId?: string;
  }[];
};

export type WarehouseLocation = { id: string; warehouseId: string; locationCode: string; zone: string };

export const PAYMENT_TERMS: PaymentTerms[] = ["CASH", "COD", "CBD", "NET_7", "NET_14", "NET_30", "NET_45", "NET_60"];

export const PAYMENT_TERM_LABEL: Record<PaymentTerms, string> = {
  CASH: "Cash Lunas",
  COD: "COD (bayar saat barang tiba)",
  CBD: "CBD (bayar sebelum dikirim)",
  NET_7: "NET 7 hari",
  NET_14: "NET 14 hari",
  NET_30: "NET 30 hari",
  NET_45: "NET 45 hari",
  NET_60: "NET 60 hari",
};

/** Short label for tables and badges, e.g. "Cash Lunas", "NET 30". */
export function paymentTermShort(t: string): string {
  return t === "CASH" ? "Cash Lunas" : t.replace("_", " ");
}

export const PO_EDITABLE: PurchaseOrderStatus[] = ["DRAFT", "PENDING_APPROVAL", "APPROVED", "ORDERED"];
export const PO_RECEIVABLE: PurchaseOrderStatus[] = ["ORDERED", "PARTIALLY_RECEIVED"];

export const purchaseKeys = {
  suppliers: ["purchase", "suppliers"] as const,
  supplier: (id: string) => ["purchase", "suppliers", id] as const,
  orders: ["purchase", "orders"] as const,
  order: (id: string) => ["purchase", "orders", id] as const,
  receivings: ["purchase", "receivings"] as const,
  receiving: (id: string) => ["purchase", "receivings", id] as const,
  locations: ["purchase", "locations"] as const,
};

export function useSuppliers(enabledOverride = true) {
  const can = useCan("catalog:read");
  return useQuery({
    queryKey: purchaseKeys.suppliers,
    queryFn: () => api<{ items: Supplier[] }>("/purchase/suppliers"),
    select: (d) => d.items,
    enabled: can && enabledOverride,
  });
}

export function useSupplier(id: string | undefined) {
  return useQuery({
    queryKey: purchaseKeys.supplier(id ?? ""),
    queryFn: () => api<Supplier>(`/purchase/suppliers/${encodeURIComponent(id ?? "")}`),
    enabled: Boolean(id),
  });
}

export function usePurchaseOrders(enabledOverride = true) {
  const can = useCan("inventory:read");
  return useQuery({
    queryKey: purchaseKeys.orders,
    queryFn: () => api<{ items: PurchaseOrder[] }>("/purchase/orders"),
    select: (d) => d.items,
    enabled: can && enabledOverride,
  });
}

export function usePurchaseOrder(id: string | undefined) {
  return useQuery({
    queryKey: purchaseKeys.order(id ?? ""),
    queryFn: () => api<PurchaseOrder>(`/purchase/orders/${encodeURIComponent(id ?? "")}`),
    enabled: Boolean(id),
  });
}

export function useGoodsReceivings(enabledOverride = true) {
  const can = useCan("inventory:read");
  return useQuery({
    queryKey: purchaseKeys.receivings,
    queryFn: () => api<{ items: GoodsReceiving[] }>("/purchase/receivings"),
    select: (d) => d.items,
    enabled: can && enabledOverride,
  });
}

export function useGoodsReceiving(id: string | undefined) {
  return useQuery({
    queryKey: purchaseKeys.receiving(id ?? ""),
    queryFn: () => api<GoodsReceiving>(`/purchase/receivings/${encodeURIComponent(id ?? "")}`),
    enabled: Boolean(id),
  });
}

export function useWarehouseLocations() {
  const can = useCan("inventory:read");
  return useQuery({
    queryKey: purchaseKeys.locations,
    queryFn: () => api<{ items: WarehouseLocation[] }>("/purchase/locations"),
    select: (d) => d.items,
    enabled: can,
  });
}

/** Write calls; each refreshes the purchase lists (and stock, for receipts) afterwards. */
export function usePurchaseMutations() {
  const qc = useQueryClient();
  const refresh = (...keys: readonly (readonly unknown[])[]) =>
    Promise.all(keys.map((k) => qc.invalidateQueries({ queryKey: k })));

  return {
    async saveSupplier(id: string | undefined, input: SupplierInput) {
      const saved = id
        ? await api<Supplier>(`/purchase/suppliers/${encodeURIComponent(id)}`, { method: "PUT", body: input })
        : await api<Supplier>("/purchase/suppliers", { method: "POST", body: input });
      await refresh(purchaseKeys.suppliers);
      return saved;
    },
    async deleteSupplier(id: string) {
      await api<void>(`/purchase/suppliers/${encodeURIComponent(id)}`, { method: "DELETE" });
      await refresh(purchaseKeys.suppliers);
    },
    async savePurchaseOrder(id: string | undefined, input: PurchaseOrderInput) {
      const saved = id
        ? await api<PurchaseOrder>(`/purchase/orders/${encodeURIComponent(id)}`, { method: "PUT", body: input })
        : await api<PurchaseOrder>("/purchase/orders", { method: "POST", body: input });
      await refresh(purchaseKeys.orders);
      qc.setQueryData(purchaseKeys.order(saved.id), saved);
      return saved;
    },
    async purchaseOrderAction(id: string, action: PurchaseOrderAction, note = "") {
      const saved = await api<PurchaseOrder>(`/purchase/orders/${encodeURIComponent(id)}/actions`, {
        method: "POST",
        body: { action, note },
      });
      await refresh(purchaseKeys.orders);
      qc.setQueryData(purchaseKeys.order(saved.id), saved);
      return saved;
    },
    async addOrderCost(id: string, input: AdditionalCostInput) {
      const saved = await api<PurchaseOrder>(`/purchase/orders/${encodeURIComponent(id)}/costs`, { method: "POST", body: input });
      await refresh(purchaseKeys.orders);
      qc.setQueryData(purchaseKeys.order(saved.id), saved);
      return saved;
    },
    async deleteOrderCost(id: string, costId: string) {
      const saved = await api<PurchaseOrder>(
        `/purchase/orders/${encodeURIComponent(id)}/costs/${encodeURIComponent(costId)}`,
        { method: "DELETE" },
      );
      await refresh(purchaseKeys.orders);
      qc.setQueryData(purchaseKeys.order(saved.id), saved);
      return saved;
    },
    async postGoodsReceiving(input: GoodsReceivingInput) {
      const res = await api<{ receiving: GoodsReceiving; replayed: boolean }>("/purchase/receivings", {
        method: "POST",
        body: input,
      });
      await refresh(
        purchaseKeys.receivings,
        purchaseKeys.orders,
        purchaseKeys.order(input.poId),
        ["inventory-balances"],
        ["inventory-ledger"],
      );
      return res;
    },
  };
}
