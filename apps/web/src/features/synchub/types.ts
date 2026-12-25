export type ProductSyncRoutePattern =
  | "SHOPEE_TO_SENTRIX_TO_LOOPA"
  | "SHOPEE_TO_SENTRIX_TO_SHOPEE"
  | "LOOPA_TO_SENTRIX_TO_SHOPEE"
  | "LOOPA_TO_SENTRIX_TO_LOOPA"
  | "SHOPEE_TO_SENTRIX_TO_TIKTOK"
  | "SHOPEE_TO_SENTRIX_TO_TOKOPEDIA"
  | "SHOPEE_TO_SENTRIX"
  | "LOOPA_TO_SENTRIX"
  | "TIKTOK_TO_SENTRIX"
  | "TOKOPEDIA_TO_SENTRIX"
  | "SENTRIX_TO_SHOPEE"
  | "SENTRIX_TO_LOOPA"
  | "SENTRIX_TO_TIKTOK"
  | "SENTRIX_TO_TOKOPEDIA";

export type InventorySyncRoutePattern =
  | "SHOPEE_TO_SENTRIX_TO_LOOPA"
  | "SENTRIX_TO_SHOPEE"
  | "SENTRIX_TO_LOOPA"
  | "SENTRIX_TO_TIKTOK"
  | "SENTRIX_TO_TOKOPEDIA"
  | "SENTRIX_TO_ALL_CHANNELS";

export const PRODUCT_SYNC_ROUTES: Array<{
  value: ProductSyncRoutePattern;
  label: string;
  source: string;
  via: string;
  destination: string;
  summary: string;
}> = [
  {
    value: "SHOPEE_TO_SENTRIX_TO_LOOPA",
    label: "Shopee → Sentrix → Loopa",
    source: "SHOPEE",
    via: "SENTRIX",
    destination: "LOOPA",
    summary: "Tarik katalog Shopee ke Master Sentrix, validasi SKU/atribut, lalu publikasikan ke Loopa.",
  },
  {
    value: "SHOPEE_TO_SENTRIX_TO_SHOPEE",
    label: "Shopee → Sentrix → Shopee",
    source: "SHOPEE",
    via: "SENTRIX",
    destination: "SHOPEE",
    summary: "Transfer / copy atau sinkronkan produk antar toko Shopee (mis. Minio → Diamonic Mall) via Sentrix.",
  },
  {
    value: "LOOPA_TO_SENTRIX_TO_SHOPEE",
    label: "Loopa → Sentrix → Shopee",
    source: "LOOPA",
    via: "SENTRIX",
    destination: "SHOPEE",
    summary: "Tarik katalog Loopa (catalog-service) ke Master Sentrix, lalu publikasikan ke Shopee.",
  },
  {
    value: "LOOPA_TO_SENTRIX_TO_LOOPA",
    label: "Loopa → Sentrix → Loopa",
    source: "LOOPA",
    via: "SENTRIX",
    destination: "LOOPA",
    summary: "Transfer / copy atau sinkronkan produk antar toko Loopa melalui Master Sentrix.",
  },
  {
    value: "SHOPEE_TO_SENTRIX_TO_TIKTOK",
    label: "Shopee → Sentrix → TikTok Shop",
    source: "SHOPEE",
    via: "SENTRIX",
    destination: "TIKTOK",
    summary: "Tarik katalog Shopee ke Master Sentrix, lalu perbarui produk terpetakan di TikTok Shop.",
  },
  {
    value: "SHOPEE_TO_SENTRIX_TO_TOKOPEDIA",
    label: "Shopee → Sentrix → Tokopedia",
    source: "SHOPEE",
    via: "SENTRIX",
    destination: "TOKOPEDIA",
    summary: "Tarik katalog Shopee ke Master Sentrix, lalu perbarui produk terpetakan di Tokopedia.",
  },
  {
    value: "SHOPEE_TO_SENTRIX",
    label: "Shopee → Sentrix",
    source: "SHOPEE",
    via: "SENTRIX",
    destination: "SENTRIX",
    summary: "Impor & perbarui Master Product Sentrix dari listing Shopee yang tervalidasi.",
  },
  {
    value: "LOOPA_TO_SENTRIX",
    label: "Loopa → Sentrix",
    source: "LOOPA",
    via: "SENTRIX",
    destination: "SENTRIX",
    summary: "Impor & perbarui Master Product Sentrix dari Loopa catalog-service via sentrix-providers.",
  },
  {
    value: "TIKTOK_TO_SENTRIX",
    label: "TikTok Shop → Sentrix",
    source: "TIKTOK",
    via: "SENTRIX",
    destination: "SENTRIX",
    summary: "Tarik & sinkronkan listing TikTok Shop Open API v202309 ke Master Product Sentrix.",
  },
  {
    value: "TOKOPEDIA_TO_SENTRIX",
    label: "Tokopedia → Sentrix",
    source: "TOKOPEDIA",
    via: "SENTRIX",
    destination: "SENTRIX",
    summary: "Tarik & sinkronkan listing Tokopedia Seller API ke Master Product Sentrix.",
  },
  {
    value: "SENTRIX_TO_SHOPEE",
    label: "Sentrix → Shopee",
    source: "SENTRIX",
    via: "SENTRIX",
    destination: "SHOPEE",
    summary: "Kirim pembaruan field Master Product Sentrix ke listing Shopee yang terpetakan.",
  },
  {
    value: "SENTRIX_TO_LOOPA",
    label: "Sentrix → Loopa",
    source: "SENTRIX",
    via: "SENTRIX",
    destination: "LOOPA",
    summary: "Publikasikan atau perbarui produk Master Sentrix ke toko Loopa (catalog-service).",
  },
  {
    value: "SENTRIX_TO_TIKTOK",
    label: "Sentrix → TikTok Shop",
    source: "SENTRIX",
    via: "SENTRIX",
    destination: "TIKTOK",
    summary: "Kirim pembaruan produk, SKU, dan harga dari Master Sentrix ke TikTok Shop.",
  },
  {
    value: "SENTRIX_TO_TOKOPEDIA",
    label: "Sentrix → Tokopedia",
    source: "SENTRIX",
    via: "SENTRIX",
    destination: "TOKOPEDIA",
    summary: "Kirim pembaruan produk, SKU, dan harga dari Master Sentrix ke Tokopedia.",
  },
];

export const PRODUCT_SYNC_FIELDS: Array<{
  key: string;
  label: string;
  description: string;
  optional?: boolean;
}> = [
  { key: "name", label: "Product Information (Nama Produk)", description: "Judul & informasi utama produk" },
  { key: "description", label: "Product Description", description: "Deskripsi lengkap listing produk" },
  { key: "images", label: "Product Images", description: "Galeri foto utama & varian" },
  { key: "category", label: "Product Category", description: "Klasifikasi kategori produk" },
  { key: "attributes", label: "Product Attributes", description: "Brand, spesifikasi, dimensi & bobot" },
  { key: "variants", label: "Product Variants", description: "Struktur varian warna/ukuran" },
  {
    key: "sku",
    label: "SKU",
    description: "SKU induk & SKU variasi. Ke Shopee: item_sku dan model_sku disamakan dengan SKU SENTRIX, lalu diverifikasi ulang.",
  },
  { key: "status", label: "Product Status", description: "ACTIVE / INACTIVE / DRAFT" },
  {
    key: "selling_price",
    label: "Selling Price (Opsional)",
    description: "Harga jual per SKU (tunduk pada aturan Conflict Resolution)",
    optional: true,
  },
];

export type ChannelConnectionSummary = {
  channel_code: string;
  channel_name: string;
  connected: boolean;
  connected_count: number;
  account_id?: string;
  store_name?: string;
  seller_store_code?: string;
  external_store_id?: string;
  api_health: string;
  mapped_skus: number;
  last_synchronized?: string;
};

export type SyncErrorAlert = {
  id: string;
  job_id: string;
  channel_code: string;
  internal_sku: string;
  product_name: string;
  error_type: string;
  message: string;
  occurred_at: string;
};

export type SyncJobSummary = {
  id: string;
  source_channel: string;
  destination_channel: string;
  route_pattern: string;
  job_type: string;
  sync_scope: string;
  selected_fields: string[];
  total_items: number;
  processed_items: number;
  success_items: number;
  failed_items: number;
  pending_items: number;
  status: string;
  initiated_by_name: string;
  duration_ms: number;
  error_summary?: string;
  created_at: string;
  started_at?: string;
  finished_at?: string;
};

export type SyncDashboardSummary = {
  total_master_products: number;
  total_master_skus: number;
  total_connected_products: number;
  products_not_synced: number;
  sync_failed_count: number;
  inventory_mismatches: number;
  open_conflicts: number;
  open_dlq_count: number;
  last_synchronization?: string;
  channel_statuses: ChannelConnectionSummary[];
  recent_jobs: SyncJobSummary[];
  actionable_errors: SyncErrorAlert[];
};

export type SyncableProductRow = {
  product_id: string;
  master_sku: string;
  name: string;
  description: string;
  category: string;
  brand: string;
  image_url: string;
  status: string;
  selling_price: number;
  variants_count: number;
  available_stock: number;
  mapped_channels: string[];
  channel_skus: Record<string, string>;
  channel_prices: Record<string, number>;
  channel_titles: Record<string, string>;
  has_price_conflict: boolean;
  updated_at: string;
};

export type FieldDiff = {
  field: string;
  before_value: unknown;
  after_value: unknown;
  changed: boolean;
  conflict: boolean;
};

export type ProductSyncPreviewItem = {
  product_id: string;
  product_name: string;
  master_sku: string;
  source_channel: string;
  destination_channel: string;
  source_sku: string;
  destination_sku: string;
  category: string;
  variants_count: number;
  image_url: string;
  action: string;
  field_changes: FieldDiff[];
  has_conflict: boolean;
};

export type ProductSyncPreviewResponse = {
  route_pattern: string;
  source_channel: string;
  destination_channel: string;
  scope: string;
  selected_fields: string[];
  total_candidates: number;
  will_modify_count: number;
  conflicts_detected: number;
  items: ProductSyncPreviewItem[];
};

export type InventorySyncRow = {
  variant_id: string;
  product_id: string;
  parent_sku?: string;
  master_sku: string;
  product_name: string;
  variant_name: string;
  category: string;
  warehouse_id: string;
  warehouse_code: string;
  warehouse_name: string;
  physical_stock: number;
  reserved_stock: number;
  safety_stock: number;
  available_stock: number;
  channel_allocation: Record<string, number>;
  channel_reported: Record<string, number>;
  shopee_warehouse_stock?: Record<string, number>;
  last_synced_stock: Record<string, number>;
  mapped_channels: string[];
  has_mismatch: boolean;
  last_synced_at?: string;
};

export type SKUMappingRow = {
  id: string;
  master_product_id: string;
  master_variant_id: string;
  parent_sku?: string;
  master_sku: string;
  product_name: string;
  variant_name: string;
  channel_account_id: string;
  channel_code: string;
  store_name: string;
  external_product_id: string;
  external_variant_id: string;
  external_sku: string;
  mapping_method: string;
  validation_status: string;
  sync_enabled: boolean;
  updated_at: string;
};

export type UnmappedChannelSKURow = {
  channel_variant_id: string;
  channel_account_id: string;
  channel_code: string;
  store_name: string;
  external_product_id: string;
  external_variant_id: string;
  external_sku: string;
  listing_name: string;
  variant_name: string;
  selling_price: number;
  channel_qty: number;
  suggested_master_variant_id?: string;
  suggested_master_sku?: string;
};

export type DuplicateSKURow = {
  external_sku: string;
  channel_code: string;
  store_name: string;
  occurrences: number;
  listing_ids: string[];
};

export type SyncConflictRow = {
  id: string;
  job_id?: string;
  channel_code: string;
  product_id?: string;
  variant_id?: string;
  internal_sku: string;
  external_sku: string;
  product_name: string;
  conflict_type: string;
  field_name: string;
  sentrix_value: unknown;
  source_value: unknown;
  status: string;
  resolution_strategy?: string;
  resolution_note?: string;
  resolved_at?: string;
  created_at: string;
};

export type SyncJobItemDetail = {
  id: string;
  product_id?: string;
  variant_id?: string;
  internal_sku: string;
  external_sku: string;
  product_name: string;
  action_type: string;
  previous_qty?: number;
  requested_qty: number;
  applied_qty?: number;
  status: string;
  error_code?: string;
  error_message?: string;
  attempt_count: number;
  before_data: Record<string, unknown>;
  after_data: Record<string, unknown>;
  updated_at: string;
};

export type SyncJobDetail = {
  job: SyncJobSummary;
  items: SyncJobItemDetail[];
};

export type SyncSettingRecord = {
  id: string;
  channel_code: string;
  sync_mode: string;
  auto_sync_enabled: boolean;
  scheduled_cron: string;
  sync_interval_minutes: number;
  default_source_of_truth: string;
  inventory_sync_rule: string;
  conflict_resolution_rule: string;
  sync_selling_price: boolean;
  max_retries: number;
  backoff_base_seconds: number;
  rate_limit_per_minute: number;
  /** Jadwal Tarik Pesanan in seconds (0 = paused). Read from the GLOBAL scope. */
  order_pull_interval_seconds?: number;
  updated_at: string;
};

export type SyncFieldMappingRecord = {
  id: string;
  channel_code: string;
  sentrix_field: string;
  channel_field: string;
  sync_direction: string;
  authority_rule: string;
  enabled: boolean;
};

export function formatRouteLabel(pattern: string): string {
  switch (pattern) {
    case "SHOPEE_TO_SENTRIX_TO_LOOPA":
      return "Shopee → Sentrix → Loopa";
    case "SHOPEE_TO_SENTRIX_TO_SHOPEE":
      return "Shopee → Sentrix → Shopee";
    case "LOOPA_TO_SENTRIX_TO_SHOPEE":
      return "Loopa → Sentrix → Shopee";
    case "LOOPA_TO_SENTRIX_TO_LOOPA":
      return "Loopa → Sentrix → Loopa";
    case "SHOPEE_TO_SENTRIX_TO_TIKTOK":
      return "Shopee → Sentrix → TikTok Shop";
    case "SHOPEE_TO_SENTRIX_TO_TOKOPEDIA":
      return "Shopee → Sentrix → Tokopedia";
    case "SHOPEE_TO_SENTRIX":
      return "Shopee → Sentrix";
    case "LOOPA_TO_SENTRIX":
      return "Loopa → Sentrix";
    case "TIKTOK_TO_SENTRIX":
      return "TikTok Shop → Sentrix";
    case "TOKOPEDIA_TO_SENTRIX":
      return "Tokopedia → Sentrix";
    case "SENTRIX_TO_SHOPEE":
      return "Sentrix → Shopee";
    case "SENTRIX_TO_LOOPA":
      return "Sentrix → Loopa";
    case "SENTRIX_TO_TIKTOK":
      return "Sentrix → TikTok Shop";
    case "SENTRIX_TO_TOKOPEDIA":
      return "Sentrix → Tokopedia";
    case "SENTRIX_TO_ALL_CHANNELS":
      return "Sentrix → All Channels";
    default:
      return pattern || "Sentrix Hub";
  }
}

export function formatDurationMs(ms: number): string {
  if (!ms || ms <= 0) return "< 1s";
  if (ms < 1000) return `${ms}ms`;
  const sec = ms / 1000;
  if (sec < 60) return `${sec.toFixed(1)}s`;
  const min = Math.floor(sec / 60);
  const rem = Math.round(sec % 60);
  return `${min}m ${rem}s`;
}
