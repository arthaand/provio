// Enterprise Domain Types & Currency Formatters for PROViO
// Zero Dummy Data Policy: All operational collections initialize empty ([])
// and reflect only real PostgreSQL API records or user-created transactions.

export function formatIDR(amount: number): string {
  return new Intl.NumberFormat("id-ID", {
    style: "currency",
    currency: "IDR",
    maximumFractionDigits: 0,
  }).format(amount);
}

export function formatIDRCompact(amount: number): string {
  if (amount >= 1_000_000_000) return `Rp ${(amount / 1_000_000_000).toFixed(2).replace(".", ",")} M`;
  if (amount >= 1_000_000) return `Rp ${(amount / 1_000_000).toFixed(1).replace(".", ",")} Jt`;
  return formatIDR(amount);
}

export type ChannelListingMap = {
  channel: string;
  storeName: string;
  externalProductId: string;
  externalVariantId: string;
  externalSku: string;
  allocatedQty: number;
  confirmedQty: number;
  syncStatus: "SYNCED" | "PENDING" | "PROCESSING" | "FAILED" | "CONFLICT";
};

export type MasterSkuRecord = {
  id: string;
  /** Product (SKU Induk) id in the database; absent for local-only records. */
  productId?: string;
  parentSku?: string;
  sku: string;
  productName: string;
  variant: string;
  barcode: string;
  imageUrl?: string;
  /** Image of the parent product (SKU Induk), when it has one. */
  parentImageUrl?: string;
  brand: string;
  category: string;
  subcategory?: string;
  categoryId?: string;
  subcategoryId?: string;
  categoryCode?: string;
  isBundle: boolean;
  bundleComponents?: string[];
  costPrice: number;
  sellingPrice: number;
  minStock: number;
  safetyStock: number;
  reorderPoint: number;
  physicalStock: number;
  damagedStock: number;
  quarantinedStock: number;
  incomingStock: number;
  reservedStock: number;
  availableStock: number;
  allocatedStock: number;
  warehouse: string;
  /** UUID of the warehouse holding the balance; absent when the SKU has no balance yet. */
  warehouseId?: string;
  binLocation: string;
  dailyVelocity: number;
  daysWithoutSale: number;
  turnoverRatio: number;
  status: "ACTIVE" | "LOW_STOCK" | "OUT_OF_STOCK" | "INACTIVE";
  /** The product's own status from the API: DRAFT (not posted), ACTIVE or INACTIVE. */
  productStatus?: string;
  mappings: ChannelListingMap[];
};

export const ENTERPRISE_SKUS: MasterSkuRecord[] = [];

export type ChannelIntegrationRecord = {
  id: string;
  channel: string;
  storeName: string;
  accountIdentifier: string;
  connectionStatus: "CONNECTED" | "DEGRADED" | "PENDING" | "EXPIRED";
  apiStatus: "HEALTHY" | "RATE_LIMITED" | "DEGRADED" | "ERROR";
  lastSync: string;
  syncFrequency: string;
  mappedProducts: number;
  unmappedProducts: number;
  syncErrors: number;
  rateLimitUsedPct: number;
};

export const ENTERPRISE_CHANNELS: ChannelIntegrationRecord[] = [];

export type EnterpriseWarehouseRecord = {
  id: string;
  code: string;
  name: string;
  city: string;
  address: string;
  type: "FULFILLMENT" | "DISTRIBUTION" | "TRANSIT" | "RETAIL_STORE" | "COLD_STORAGE";
  manager: string;
  staffCount: number;
  capacityUnits: number;
  occupiedUnits: number;
  availableStock: number;
  reservedStock: number;
  status: "ACTIVE" | "INACTIVE";
};

export const ENTERPRISE_WAREHOUSES: EnterpriseWarehouseRecord[] = [];

export type BinLocationRecord = {
  id: string;
  warehouseCode: string;
  locationCode: string;
  zone: string;
  rack: string;
  bin: string;
  type: "RECEIVING" | "PICKING" | "BULK_STORAGE" | "PACKING" | "QUARANTINE";
  skuCount: number;
  occupiedQty: number;
  maxCapacity: number;
  status: "ACTIVE" | "FULL" | "MAINTENANCE";
};

export const ENTERPRISE_BINS: BinLocationRecord[] = [];

export type StockAdjustmentRecord = {
  id: string;
  adjustmentNo: string;
  sku: string;
  productName: string;
  variant?: string;
  warehouse: string;
  type: "RECOUNT_GAIN" | "RECOUNT_LOSS" | "DAMAGE" | "EXPIRED_WRITEOFF" | "CORRECTION";
  systemQty: number;
  adjustedQty: number;
  deltaQty: number;
  valueImpact: number;
  reason: string;
  requestedBy: string;
  approvedBy: string | null;
  status: "PENDING_APPROVAL" | "APPROVED" | "APPLIED" | "REJECTED";
  createdAt: string;
};

export const INITIAL_ADJUSTMENTS: StockAdjustmentRecord[] = [];

export type StockTransferRecord = {
  id: string;
  transferNo: string;
  sku: string;
  productName: string;
  sourceWarehouse: string;
  targetWarehouse: string;
  qty: number;
  status: "PENDING_APPROVAL" | "IN_TRANSIT" | "RECEIVED" | "APPROVED";
  requestedBy: string;
  approvedBy: string | null;
  eta: string;
  createdAt: string;
};

export const INITIAL_TRANSFERS: StockTransferRecord[] = [];

export type ThreeWayReconRecord = {
  id: string;
  reconNo: string;
  sku: string;
  productName: string;
  variant?: string;
  warehouse: string;
  channel: string;
  internalStock: number;
  reservedStock?: number;
  marketplaceStock: number;
  physicalStock: number;
  diffMarketplace: number;
  diffPhysical: number;
  lastReconciliation: string;
  status: "MATCHED" | "DISCREPANCY" | "INVESTIGATING" | "RESOLVED";
};

export const INITIAL_RECONCILIATIONS: ThreeWayReconRecord[] = [];

export type EnterpriseRoleSpec = {
  code: string;
  name: string;
  usersCount: number;
  scopeSummary: string;
  canApproveAdjustments: boolean;
  canApproveTransfers: boolean;
  canManageCredentials: boolean;
};

// System RBAC Role Definitions (0 dummy user counts)
export const ENTERPRISE_ROLES: EnterpriseRoleSpec[] = [
  { code: "SUPER_ADMIN", name: "Super Admin", usersCount: 0, scopeSummary: "Akses penuh lintas sistem, keamanan, vault kredensial, dan konfigurasi platform", canApproveAdjustments: true, canApproveTransfers: true, canManageCredentials: true },
  { code: "BUSINESS_OWNER", name: "Business Owner", usersCount: 0, scopeSummary: "Visibilitas eksekutif, profitabilitas, valuasi persediaan, dan persetujuan write-off besar", canApproveAdjustments: true, canApproveTransfers: true, canManageCredentials: true },
  { code: "INVENTORY_MANAGER", name: "Inventory Manager", usersCount: 0, scopeSummary: "Master SKU, aturan alokasi omnichannel, rekonsiliasi stok, dan persetujuan penyesuaian", canApproveAdjustments: true, canApproveTransfers: true, canManageCredentials: false },
  { code: "WAREHOUSE_MANAGER", name: "Warehouse Manager", usersCount: 0, scopeSummary: "Operasional gudang, lokasi rak/bin, stock opname, dan persetujuan transfer antar-gudang", canApproveAdjustments: true, canApproveTransfers: true, canManageCredentials: false },
  { code: "WAREHOUSE_STAFF", name: "Warehouse Staff", usersCount: 0, scopeSummary: "Receiving, putaway, wave picking, packing, serta pengajuan draft stock count/adjustment", canApproveAdjustments: false, canApproveTransfers: false, canManageCredentials: false },
  { code: "INVENTORY_ANALYST", name: "Inventory Analyst", usersCount: 0, scopeSummary: "Forecasting, analisis dead stock, perencanaan reorder PO, dan optimasi alokasi kanal", canApproveAdjustments: false, canApproveTransfers: false, canManageCredentials: false },
  { code: "FINANCE_MANAGER", name: "Finance Manager", usersCount: 0, scopeSummary: "Valuasi persediaan WAC/FIFO, HPP/COGS, profitabilitas per SKU, dan persetujuan write-off", canApproveAdjustments: true, canApproveTransfers: false, canManageCredentials: false },
  { code: "AUDITOR", name: "Auditor", usersCount: 0, scopeSummary: "Akses baca-saja ke immutable ledger, riwayat rekonsiliasi, dan jejak audit kepatuhan", canApproveAdjustments: false, canApproveTransfers: false, canManageCredentials: false },
];
