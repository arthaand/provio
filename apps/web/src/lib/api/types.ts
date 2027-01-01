// Response shapes of the PROViO API (services/api/internal/interfaces/http).

export type Permission =
  | "merchant:manage"
  | "integrations:read"
  | "integrations:write"
  | "mappings:read"
  | "mappings:write"
  | "inventory:read"
  | "inventory:write"
  | "sync:read"
  | "sync:run"
  | "reconciliation:read"
  | "reconciliation:write"
  | "reconciliation:approve"
  | "logs:read"
  | "catalog:read"
  | "catalog:write";

export type SellerAccess = { seller_id: string; name: string };
export type MerchantAccess = { merchant_id: string; name: string };
export type ProvioModuleCode = "PROVIO" | "COMMERCE" | "PROCURE" | "INSIGHT" | "GROWTH" | "FINANCE";

export type Me = {
  user_id: string;
  email?: string;
  username?: string;
  has_password?: boolean;
  role_code?: string;
  role_name?: string;
  is_owner?: boolean;
  store_access_scope?: "ALL_STORES" | "SELECTED_STORES";
  allowed_store_codes?: string[];
  allowed_modules?: ProvioModuleCode[];
  /** Features turned off inside the allowed modules: "dashboard", "menu:/orders", "orders.profit". */
  denied_features?: string[];
  seller_id?: string;
  seller_name?: string;
  sellers?: SellerAccess[];
  merchant_id: string;
  merchant_name: string;
  merchants: MerchantAccess[];
  permissions: Permission[];
};

export type DailySync = { day: string; succeeded: number; failed: number };

export type Dashboard = {
  shopee_stores_connected: number;
  loopa_stores_connected: number;
  stores_needing_attention: number;
  mapped_skus: number;
  unmapped_skus: number;
  sync_succeeded_24h: number;
  sync_failed_24h: number;
  sync_pending: number;
  open_conflicts: number;
  discrepancies: number | null;
  last_successful_sync: string | null;
  daily: DailySync[];
};

export type Store = {
  id: string;
  provider: "SHOPEE" | "LOOPA" | string;
  provider_name: string;
  store_name: string;
  external_store_id: string;
  merchant_name: string;
  connection_status: string;
  authorization_status: string;
  health_status: string;
  has_credential: boolean;
  connected_at: string | null;
  last_synced_at: string | null;
  created_at: string;
  mapped_variants: number;
};

export type Capability = { code: string; status: string; verified_at: string | null };
export type Provider = { code: string; name: string; status: string; capabilities: Capability[] };

export type VariantMapping = {
  integration_store_id: string;
  shop_id: string;
  item_id: number;
  model_id: number;
  shopee_sku: string;
  loopa_store_id: string;
  loopa_product_id: string;
  loopa_variant_id: string;
  internal_sku: string;
  status: string;
};

export type InventoryItem = {
  sku: string;
  external_sku: string;
  warehouse: string;
  physical: number;
  reserved: number;
  safety_stock: number;
  allocatable: number;
  source: string;
  captured_at: string;
  shopee_store_id: string;
  sync_status: string;
  shopee_confirmed_qty: number | null;
  last_synced_at: string | null;
  rules: number;
  allocations?: Record<string, number>;
  allocated_total?: number;
  shopee_allocated?: number;
  allocation_warning?: string;
};

export type AllocationRule = {
  integration_store_id: string;
  mode: "FIXED" | "PERCENT";
  value: number;
  min: number;
  max: number | null;
};

export type AllocationView = {
  sku: string;
  warehouse: string;
  snapshot: { physical: number; reserved: number; safety_stock: number };
  rules: AllocationRule[];
  preview: { allocatable: number; total: number; unallocated: number; allocations: Record<string, number> | null };
  warning: string;
};

export type SyncJob = {
  job_id: string;
  status: string;
  provider: string;
  job_type: string;
  direction: string;
  trigger: string;
  correlation_id: string;
  attempt_count: number;
  max_attempts: number;
  next_attempt_at: string | null;
  created_at: string;
  updated_at: string;
  finished_at: string | null;
  sku: string;
  warehouse: string;
  integration_store_id: string;
  previous_qty: number | null;
  requested_qty: number;
  applied_qty: number | null;
  item_status: string;
  error_code: string;
  attempts?: SyncAttempt[];
};

export type SyncAttempt = {
  attempt_no: number;
  outcome: string;
  error_code: string;
  error_summary: string;
  started_at: string;
  finished_at: string | null;
};

export type SyncLog = {
  id: string;
  operation_id: string;
  correlation_id: string;
  provider: string;
  integration_store_id: string;
  sku: string;
  external_sku: string;
  operation_type: string;
  direction: string;
  previous_qty: number | null;
  requested_qty: number | null;
  result: string;
  error_code: string;
  retry_status: string;
  occurred_at: string;
};

export type ReconJob = {
  id: string;
  status: string;
  requested_by: string;
  created_at: string;
  finished_at: string | null;
  counts: Record<string, number>;
};

export type ReconAction = {
  action_id: string;
  item_id: string;
  action: string;
  status: string;
  requested_by: string;
  approved_by: string;
  requested_at: string;
  executed_at: string | null;
  result: Record<string, unknown> | null;
};

export type ReconItem = {
  item_id: string;
  sku: string;
  external_sku: string;
  warehouse: string;
  loopa_qty: number | null;
  shopee_qty: number | null;
  allocated_qty: number | null;
  diff_qty: number | null;
  status: string;
  reason: string;
  last_synced_at: string | null;
  actions: ReconAction[];
};

export type ReconJobDetail = ReconJob & { items: ReconItem[] };

export type Page<T> = { items: T[]; next_after?: string; next_before?: string };

// ---- Central inventory ----------------------------------------------------

export type Warehouse = { id: string; code: string; name: string; status: string; created_at: string };

export type ProductVariant = {
  id: string;
  sku: string;
  barcode: string;
  image_url?: string;
  attributes: Record<string, string> | null;
  unit: string;
  weight_grams: number | null;
  length_mm?: number | null;
  width_mm?: number | null;
  height_mm?: number | null;
  status: string;
};

export type ProductCategoryNode = {
  id: string;
  parent_id?: string;
  code: string;
  name: string;
  slug: string;
  icon?: string;
  color?: string;
  level: number;
  sort_order: number;
  is_leaf: boolean;
  is_active: boolean;
  subcategories?: ProductCategoryNode[];
};

export type Product = {
  id: string;
  internal_sku: string;
  name: string;
  barcode: string;
  image_url?: string;
  brand: string;
  category: string;
  subcategory?: string;
  category_id?: string;
  subcategory_id?: string;
  category_code?: string;
  uom: string;
  product_type: string;
  tracking_type: string;
  status: string;
  created_at: string;
  variants: ProductVariant[];
};

export type Balance = {
  warehouse_id: string;
  warehouse: string;
  variant_id: string;
  sku: string;
  on_hand: number;
  reserved: number;
  damaged: number;
  incoming: number;
  safety_stock: number;
  available: number;
  oversold: number;
  version: number;
  updated_at: string;
};

export type LedgerEntry = {
  id: string;
  warehouse_id: string;
  warehouse: string;
  sku: string;
  product_name?: string;
  variant_name?: string;
  movement_type: string;
  quantity: number;
  on_hand_delta: number;
  reserved_delta: number;
  damaged_delta: number;
  on_hand_after: number;
  reserved_after: number;
  damaged_after: number;
  reference_type: string;
  reference_id: string;
  actor_type: string;
  actor_id: string;
  reason: string;
  reverses_entry_id: string;
  reversed_by: string;
  created_at: string;
};

export type Reservation = {
  id: string;
  warehouse_id: string;
  warehouse: string;
  sku: string;
  order_ref: string;
  channel: string;
  integration_store_id: string;
  quantity: number;
  status: string;
  expires_at: string;
  created_at: string;
  finished_at: string | null;
};
