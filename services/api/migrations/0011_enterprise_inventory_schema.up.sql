-- =============================================================================
-- 0011_enterprise_inventory_schema.up.sql
-- SENTRIX Enterprise Omnichannel Inventory Management Schema
--
-- Prinsip:
--   1. Single Source of Truth: inventory_ledger immutable + inventory_balances.
--   2. Available Stock = (on_hand - damaged - quarantined) - reserved - safety_stock.
--      Allocated stock adalah kuota distribusi kanal dan TIDAK mengurangi saldo fisik dua kali.
--   3. Satu internal SKU dapat dipetakan ke banyak listing marketplace lintas toko.
--   4. Setiap mutasi stok sensitif (Adjustment, Transfer, Write-Off, Reconciliation)
--      mendukung Approval Workflow (approved_by <> requested_by) dan tercatat di audit trail.
-- =============================================================================

-- 1. Hapus tabel warisan yang tidak diperlukan / digantikan arsitektur baru
DROP TABLE IF EXISTS integration_permissions CASCADE;
DROP TABLE IF EXISTS webhook_events CASCADE;

-- 2. Lengkapi daftar provider omnichannel (8 channel utama)
INSERT INTO integration_providers (id, code, name, status) VALUES
  ('01970000-0000-7000-8000-000000000001', 'SHOPEE',       'Shopee',            'ACTIVE'),
  ('01970000-0000-7000-8000-000000000002', 'LOOPA',        'Loopa Store',       'ACTIVE'),
  ('01970000-0000-7000-8000-000000000003', 'TOKOPEDIA',    'Tokopedia',         'ACTIVE'),
  ('01970000-0000-7000-8000-000000000004', 'TIKTOK_SHOP',  'TikTok Shop',       'ACTIVE'),
  ('01970000-0000-7000-8000-000000000005', 'LAZADA',       'Lazada',            'ACTIVE'),
  ('01970000-0000-7000-8000-000000000006', 'WOOCOMMERCE',  'WooCommerce',       'ACTIVE'),
  ('01970000-0000-7000-8000-000000000007', 'SHOPIFY',      'Shopify',           'ACTIVE'),
  ('01970000-0000-7000-8000-000000000008', 'OFFLINE_POS',  'Offline POS',       'ACTIVE')
ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name, updated_at = now();

-- 3. Perkaya tabel master products, product_variants, warehouses, inventory_balances
ALTER TABLE products
  ADD COLUMN IF NOT EXISTS image_url         text,
  ADD COLUMN IF NOT EXISTS is_bundle         boolean       NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS valuation_method  varchar(20)   NOT NULL DEFAULT 'WAC'
      CHECK (valuation_method IN ('WAC', 'FIFO', 'STANDARD'));

ALTER TABLE product_variants
  ADD COLUMN IF NOT EXISTS variant_name   varchar(200),
  ADD COLUMN IF NOT EXISTS image_url      text,
  ADD COLUMN IF NOT EXISTS cost_price     numeric(15,2) NOT NULL DEFAULT 0 CHECK (cost_price >= 0),
  ADD COLUMN IF NOT EXISTS selling_price  numeric(15,2) NOT NULL DEFAULT 0 CHECK (selling_price >= 0),
  ADD COLUMN IF NOT EXISTS min_stock      integer       NOT NULL DEFAULT 0 CHECK (min_stock >= 0),
  ADD COLUMN IF NOT EXISTS safety_stock   integer       NOT NULL DEFAULT 0 CHECK (safety_stock >= 0),
  ADD COLUMN IF NOT EXISTS reorder_point  integer       NOT NULL DEFAULT 0 CHECK (reorder_point >= 0);

ALTER TABLE warehouses
  ADD COLUMN IF NOT EXISTS address           text,
  ADD COLUMN IF NOT EXISTS city              varchar(100),
  ADD COLUMN IF NOT EXISTS warehouse_type    varchar(40)  NOT NULL DEFAULT 'FULFILLMENT'
      CHECK (warehouse_type IN ('FULFILLMENT', 'DISTRIBUTION', 'TRANSIT', 'RETAIL_STORE', 'COLD_STORAGE')),
  ADD COLUMN IF NOT EXISTS manager_name      varchar(150),
  ADD COLUMN IF NOT EXISTS staff_count       integer      NOT NULL DEFAULT 0 CHECK (staff_count >= 0),
  ADD COLUMN IF NOT EXISTS storage_capacity  integer      NOT NULL DEFAULT 0 CHECK (storage_capacity >= 0);

ALTER TABLE inventory_balances
  ADD COLUMN IF NOT EXISTS quarantined  integer NOT NULL DEFAULT 0 CHECK (quarantined >= 0),
  ADD COLUMN IF NOT EXISTS locked       integer NOT NULL DEFAULT 0 CHECK (locked >= 0);

-- 4. Product Bundles (Bill of Materials untuk Bundle SKU)
CREATE TABLE IF NOT EXISTS product_bundles (
    id                    uuid PRIMARY KEY,
    merchant_id           uuid    NOT NULL,
    bundle_variant_id     uuid    NOT NULL,
    component_variant_id  uuid    NOT NULL,
    component_qty         integer NOT NULL CHECK (component_qty > 0),
    created_at            timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT product_bundles_parent_fk
        FOREIGN KEY (bundle_variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT product_bundles_comp_fk
        FOREIGN KEY (component_variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE RESTRICT,
    CONSTRAINT product_bundles_no_self_chk CHECK (bundle_variant_id <> component_variant_id),
    CONSTRAINT product_bundles_uq UNIQUE (merchant_id, bundle_variant_id, component_variant_id)
);

-- 5. Warehouse Locations (Zone / Aisle / Rack / Shelf / Bin)
CREATE TABLE IF NOT EXISTS warehouse_locations (
    id              uuid PRIMARY KEY,
    merchant_id     uuid         NOT NULL,
    warehouse_id    uuid         NOT NULL,
    location_code   varchar(80)  NOT NULL,  -- contoh: Z-A-R02-S03-B01
    zone_code       varchar(30)  NOT NULL,
    aisle_code      varchar(30),
    rack_code       varchar(30),
    bin_code        varchar(30),
    location_type   varchar(30)  NOT NULL DEFAULT 'PICKING'
                    CHECK (location_type IN ('RECEIVING', 'PICKING', 'BULK_STORAGE', 'PACKING', 'QUARANTINE', 'RETURNS')),
    max_capacity    integer      NOT NULL DEFAULT 0 CHECK (max_capacity >= 0),
    occupied_qty    integer      NOT NULL DEFAULT 0 CHECK (occupied_qty >= 0),
    status          varchar(20)  NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'FULL', 'MAINTENANCE', 'INACTIVE')),
    created_at      timestamptz  NOT NULL DEFAULT now(),
    updated_at      timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT warehouse_locations_wh_fk
        FOREIGN KEY (warehouse_id, merchant_id) REFERENCES warehouses (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT warehouse_locations_code_uq UNIQUE (merchant_id, warehouse_id, location_code),
    CONSTRAINT warehouse_locations_tenant_uq UNIQUE (id, merchant_id)
);

-- 6. Inventory Items (Lot / Batch / Serial / Cost Layer per Bin untuk FIFO & WAC)
CREATE TABLE IF NOT EXISTS inventory_items (
    id              uuid PRIMARY KEY,
    merchant_id     uuid          NOT NULL,
    warehouse_id    uuid          NOT NULL,
    location_id     uuid,
    variant_id      uuid          NOT NULL,
    batch_no        varchar(80),
    serial_no       varchar(100),
    condition       varchar(20)   NOT NULL DEFAULT 'SELLABLE'
                    CHECK (condition IN ('SELLABLE', 'DAMAGED', 'QUARANTINED', 'EXPIRED')),
    quantity        integer       NOT NULL DEFAULT 0 CHECK (quantity >= 0),
    unit_cost       numeric(15,2) NOT NULL DEFAULT 0 CHECK (unit_cost >= 0),
    received_at     timestamptz   NOT NULL DEFAULT now(),
    expires_at      timestamptz,
    created_at      timestamptz   NOT NULL DEFAULT now(),
    updated_at      timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT inventory_items_wh_fk
        FOREIGN KEY (warehouse_id, merchant_id) REFERENCES warehouses (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT inventory_items_loc_fk
        FOREIGN KEY (location_id, merchant_id) REFERENCES warehouse_locations (id, merchant_id) ON DELETE SET NULL,
    CONSTRAINT inventory_items_var_fk
        FOREIGN KEY (variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS inventory_items_fifo_idx
    ON inventory_items (merchant_id, variant_id, warehouse_id, received_at ASC)
    WHERE condition = 'SELLABLE' AND quantity > 0;

-- 7. Sales Channels, Channel Accounts, 1-to-N Channel Product Mappings & Snapshots
CREATE TABLE IF NOT EXISTS sales_channels (
    id           uuid PRIMARY KEY,
    code         varchar(50)  NOT NULL UNIQUE,  -- SHOPEE, TOKOPEDIA, TIKTOK_SHOP, LAZADA, LOOPA, WOOCOMMERCE, SHOPIFY, OFFLINE_POS
    name         varchar(100) NOT NULL,
    category     varchar(30)  NOT NULL DEFAULT 'MARKETPLACE'
                 CHECK (category IN ('MARKETPLACE', 'WEBSTORE', 'POS')),
    rate_limit_per_min integer NOT NULL DEFAULT 600,
    status       varchar(20)  NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'MAINTENANCE', 'DISABLED')),
    created_at   timestamptz  NOT NULL DEFAULT now()
);

INSERT INTO sales_channels (id, code, name, category, rate_limit_per_min) VALUES
  ('01970000-0000-7000-8100-000000000001', 'SHOPEE',       'Shopee',       'MARKETPLACE', 600),
  ('01970000-0000-7000-8100-000000000002', 'TOKOPEDIA',    'Tokopedia',    'MARKETPLACE', 500),
  ('01970000-0000-7000-8100-000000000003', 'TIKTOK_SHOP',  'TikTok Shop',  'MARKETPLACE', 600),
  ('01970000-0000-7000-8100-000000000004', 'LAZADA',       'Lazada',       'MARKETPLACE', 500),
  ('01970000-0000-7000-8100-000000000005', 'LOOPA',        'Loopa Store',  'MARKETPLACE', 1000),
  ('01970000-0000-7000-8100-000000000006', 'WOOCOMMERCE',  'WooCommerce',  'WEBSTORE',    300),
  ('01970000-0000-7000-8100-000000000007', 'SHOPIFY',      'Shopify',      'WEBSTORE',    400),
  ('01970000-0000-7000-8100-000000000008', 'OFFLINE_POS',  'Offline POS',  'POS',         1200)
ON CONFLICT (code) DO NOTHING;

CREATE TABLE IF NOT EXISTS channel_accounts (
    id                    uuid PRIMARY KEY,
    merchant_id           uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    sales_channel_id      uuid         NOT NULL REFERENCES sales_channels (id),
    integration_store_id  uuid,
    store_name            varchar(200) NOT NULL,
    account_identifier    varchar(150) NOT NULL,
    connection_status     varchar(30)  NOT NULL DEFAULT 'CONNECTED'
                          CHECK (connection_status IN ('PENDING', 'CONNECTED', 'DISCONNECTED', 'EXPIRED')),
    api_status            varchar(30)  NOT NULL DEFAULT 'HEALTHY'
                          CHECK (api_status IN ('HEALTHY', 'DEGRADED', 'RATE_LIMITED', 'ERROR')),
    sync_frequency_sec    integer      NOT NULL DEFAULT 60 CHECK (sync_frequency_sec >= 10),
    auto_sync_enabled     boolean      NOT NULL DEFAULT true,
    last_synced_at        timestamptz,
    sync_error_count      integer      NOT NULL DEFAULT 0 CHECK (sync_error_count >= 0),
    created_at            timestamptz  NOT NULL DEFAULT now(),
    updated_at            timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT channel_accounts_store_fk
        FOREIGN KEY (integration_store_id, merchant_id) REFERENCES integration_stores (id, merchant_id) ON DELETE SET NULL,
    CONSTRAINT channel_accounts_ext_uq UNIQUE (sales_channel_id, account_identifier),
    CONSTRAINT channel_accounts_tenant_uq UNIQUE (id, merchant_id)
);

-- Mendukung 1 Internal SKU -> banyak listing marketplace lintas toko/channel
CREATE TABLE IF NOT EXISTS channel_product_mappings (
    id                    uuid PRIMARY KEY,
    merchant_id           uuid         NOT NULL,
    channel_account_id    uuid         NOT NULL,
    variant_id            uuid         NOT NULL,
    internal_sku          varchar(100) NOT NULL,
    external_product_id   varchar(120) NOT NULL,
    external_variant_id   varchar(120) NOT NULL DEFAULT '',
    external_sku          varchar(120),
    listing_title         varchar(300),
    sync_enabled          boolean      NOT NULL DEFAULT true,
    mapping_status        varchar(20)  NOT NULL DEFAULT 'ACTIVE'
                          CHECK (mapping_status IN ('ACTIVE', 'PAUSED', 'CONFLICT', 'UNLINKED')),
    created_at            timestamptz  NOT NULL DEFAULT now(),
    updated_at            timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT channel_product_mappings_acc_fk
        FOREIGN KEY (channel_account_id, merchant_id) REFERENCES channel_accounts (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT channel_product_mappings_var_fk
        FOREIGN KEY (variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT channel_product_mappings_listing_uq
        UNIQUE (channel_account_id, external_product_id, external_variant_id),
    CONSTRAINT channel_product_mappings_tenant_uq UNIQUE (id, merchant_id)
);
CREATE INDEX IF NOT EXISTS channel_product_mappings_sku_idx
    ON channel_product_mappings (merchant_id, internal_sku);

CREATE TABLE IF NOT EXISTS channel_inventory_snapshots (
    id                    uuid PRIMARY KEY,
    merchant_id           uuid        NOT NULL,
    mapping_id            uuid        NOT NULL,
    channel_reported_qty  integer     NOT NULL CHECK (channel_reported_qty >= 0),
    sentrix_pushed_qty    integer,
    sync_status           varchar(20) NOT NULL DEFAULT 'SYNCED'
                          CHECK (sync_status IN ('SYNCED', 'PENDING', 'PROCESSING', 'FAILED', 'CONFLICT')),
    version               bigint      NOT NULL DEFAULT 1,
    captured_at           timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT channel_inventory_snapshots_map_fk
        FOREIGN KEY (mapping_id, merchant_id) REFERENCES channel_product_mappings (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT channel_inventory_snapshots_uq UNIQUE (mapping_id)
);

-- 8. Smart Stock Allocations (mendukung SKU / Kategori / Gudang / Channel)
CREATE TABLE IF NOT EXISTS stock_allocations (
    id                  uuid PRIMARY KEY,
    merchant_id         uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    channel_account_id  uuid         NOT NULL,
    warehouse_id        uuid,
    variant_id          uuid,
    category_filter     varchar(150),
    allocation_mode     varchar(20)  NOT NULL CHECK (allocation_mode IN ('MANUAL', 'PERCENT', 'FIXED', 'DYNAMIC')),
    allocation_value    integer      NOT NULL CHECK (allocation_value >= 0),
    priority_rank       integer      NOT NULL DEFAULT 1 CHECK (priority_rank > 0),
    min_channel_stock   integer      NOT NULL DEFAULT 0 CHECK (min_channel_stock >= 0),
    max_channel_stock   integer      CHECK (max_channel_stock IS NULL OR max_channel_stock >= min_channel_stock),
    safety_stock        integer      NOT NULL DEFAULT 0 CHECK (safety_stock >= 0),
    buffer_stock        integer      NOT NULL DEFAULT 0 CHECK (buffer_stock >= 0),
    auto_reallocate     boolean      NOT NULL DEFAULT true,
    version             integer      NOT NULL DEFAULT 1,
    status              varchar(20)  NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'PAUSED')),
    created_at          timestamptz  NOT NULL DEFAULT now(),
    updated_at          timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT stock_allocations_acc_fk
        FOREIGN KEY (channel_account_id, merchant_id) REFERENCES channel_accounts (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT stock_allocations_wh_fk
        FOREIGN KEY (warehouse_id, merchant_id) REFERENCES warehouses (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT stock_allocations_var_fk
        FOREIGN KEY (variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT stock_allocations_pct_chk CHECK (allocation_mode <> 'PERCENT' OR allocation_value <= 100)
);

-- 9. Operational Stock Movements, Adjustments (Approval Workflow), Transfers & Opname
CREATE TABLE IF NOT EXISTS stock_movements (
    id                uuid PRIMARY KEY,
    merchant_id       uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    movement_no       varchar(60)  NOT NULL,
    warehouse_id      uuid         NOT NULL,
    location_id       uuid,
    variant_id        uuid         NOT NULL,
    operation_type    varchar(30)  NOT NULL
                      CHECK (operation_type IN ('STOCK_IN', 'STOCK_OUT', 'RECEIVING', 'PUTAWAY', 'PICKING', 'PACKING', 'STOCK_LOCK', 'STOCK_RELEASE')),
    quantity          integer      NOT NULL CHECK (quantity > 0),
    reference_doc     varchar(100),
    status            varchar(20)  NOT NULL DEFAULT 'COMPLETED'
                      CHECK (status IN ('PENDING', 'IN_PROGRESS', 'COMPLETED', 'CANCELLED')),
    performed_by      uuid REFERENCES users (id),
    ledger_entry_id   uuid REFERENCES inventory_ledger (id),
    notes             varchar(500),
    created_at        timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT stock_movements_wh_fk
        FOREIGN KEY (warehouse_id, merchant_id) REFERENCES warehouses (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT stock_movements_var_fk
        FOREIGN KEY (variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT stock_movements_no_uq UNIQUE (merchant_id, movement_no)
);

CREATE TABLE IF NOT EXISTS stock_adjustments (
    id                uuid PRIMARY KEY,
    merchant_id       uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    adjustment_no     varchar(60)  NOT NULL,
    warehouse_id      uuid         NOT NULL,
    variant_id        uuid         NOT NULL,
    adjustment_type   varchar(30)  NOT NULL
                      CHECK (adjustment_type IN ('RECOUNT_GAIN', 'RECOUNT_LOSS', 'DAMAGE', 'EXPIRED_WRITEOFF', 'FOUND', 'CORRECTION')),
    system_qty        integer      NOT NULL CHECK (system_qty >= 0),
    adjusted_qty      integer      NOT NULL CHECK (adjusted_qty >= 0),
    delta_qty         integer      NOT NULL,
    reason            varchar(500) NOT NULL,
    status            varchar(25)  NOT NULL DEFAULT 'PENDING_APPROVAL'
                      CHECK (status IN ('DRAFT', 'PENDING_APPROVAL', 'APPROVED', 'APPLIED', 'REJECTED')),
    requested_by      uuid         NOT NULL REFERENCES users (id),
    approved_by       uuid REFERENCES users (id),
    ledger_entry_id   uuid REFERENCES inventory_ledger (id),
    requested_at      timestamptz  NOT NULL DEFAULT now(),
    approved_at       timestamptz,
    applied_at        timestamptz,
    CONSTRAINT stock_adjustments_wh_fk
        FOREIGN KEY (warehouse_id, merchant_id) REFERENCES warehouses (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT stock_adjustments_var_fk
        FOREIGN KEY (variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT stock_adjustments_dual_control_chk
        CHECK (approved_by IS NULL OR approved_by <> requested_by),
    CONSTRAINT stock_adjustments_no_uq UNIQUE (merchant_id, adjustment_no)
);

CREATE TABLE IF NOT EXISTS inventory_transfers (
    id                    uuid PRIMARY KEY,
    merchant_id           uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    transfer_no           varchar(60)  NOT NULL,
    source_warehouse_id   uuid         NOT NULL,
    target_warehouse_id   uuid         NOT NULL,
    status                varchar(25)  NOT NULL DEFAULT 'PENDING_APPROVAL'
                          CHECK (status IN ('DRAFT', 'PENDING_APPROVAL', 'APPROVED', 'IN_TRANSIT', 'RECEIVED', 'CANCELLED')),
    requested_by          uuid         NOT NULL REFERENCES users (id),
    approved_by           uuid REFERENCES users (id),
    shipped_at            timestamptz,
    received_at           timestamptz,
    notes                 varchar(500),
    created_at            timestamptz  NOT NULL DEFAULT now(),
    updated_at            timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT inventory_transfers_src_fk
        FOREIGN KEY (source_warehouse_id, merchant_id) REFERENCES warehouses (id, merchant_id),
    CONSTRAINT inventory_transfers_dst_fk
        FOREIGN KEY (target_warehouse_id, merchant_id) REFERENCES warehouses (id, merchant_id),
    CONSTRAINT inventory_transfers_diff_wh_chk CHECK (source_warehouse_id <> target_warehouse_id),
    CONSTRAINT inventory_transfers_dual_control_chk CHECK (approved_by IS NULL OR approved_by <> requested_by),
    CONSTRAINT inventory_transfers_no_uq UNIQUE (merchant_id, transfer_no),
    CONSTRAINT inventory_transfers_tenant_uq UNIQUE (id, merchant_id)
);

CREATE TABLE IF NOT EXISTS inventory_transfer_items (
    id             uuid PRIMARY KEY,
    merchant_id    uuid    NOT NULL,
    transfer_id    uuid    NOT NULL,
    variant_id     uuid    NOT NULL,
    requested_qty  integer NOT NULL CHECK (requested_qty > 0),
    shipped_qty    integer NOT NULL DEFAULT 0 CHECK (shipped_qty >= 0),
    received_qty   integer NOT NULL DEFAULT 0 CHECK (received_qty >= 0),
    CONSTRAINT inventory_transfer_items_trf_fk
        FOREIGN KEY (transfer_id, merchant_id) REFERENCES inventory_transfers (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT inventory_transfer_items_var_fk
        FOREIGN KEY (variant_id, merchant_id) REFERENCES product_variants (id, merchant_id),
    CONSTRAINT inventory_transfer_items_uq UNIQUE (transfer_id, variant_id)
);

CREATE TABLE IF NOT EXISTS stock_opnames (
    id              uuid PRIMARY KEY,
    merchant_id     uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    opname_no       varchar(60)  NOT NULL,
    warehouse_id    uuid         NOT NULL,
    zone_filter     varchar(50),
    opname_type     varchar(25)  NOT NULL DEFAULT 'CYCLE_COUNT'
                    CHECK (opname_type IN ('CYCLE_COUNT', 'FULL_OPNAME', 'SPOT_CHECK')),
    status          varchar(25)  NOT NULL DEFAULT 'IN_PROGRESS'
                    CHECK (status IN ('SCHEDULED', 'IN_PROGRESS', 'PENDING_APPROVAL', 'COMPLETED', 'CANCELLED')),
    created_by      uuid REFERENCES users (id),
    approved_by     uuid REFERENCES users (id),
    started_at      timestamptz  NOT NULL DEFAULT now(),
    completed_at    timestamptz,
    CONSTRAINT stock_opnames_wh_fk
        FOREIGN KEY (warehouse_id, merchant_id) REFERENCES warehouses (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT stock_opnames_no_uq UNIQUE (merchant_id, opname_no),
    CONSTRAINT stock_opnames_tenant_uq UNIQUE (id, merchant_id)
);

CREATE TABLE IF NOT EXISTS stock_opname_items (
    id            uuid PRIMARY KEY,
    merchant_id   uuid    NOT NULL,
    opname_id     uuid    NOT NULL,
    variant_id    uuid    NOT NULL,
    location_id   uuid,
    system_qty    integer NOT NULL CHECK (system_qty >= 0),
    counted_qty   integer CHECK (counted_qty IS NULL OR counted_qty >= 0),
    variance_qty  integer GENERATED ALWAYS AS (counted_qty - system_qty) STORED,
    counted_by    uuid REFERENCES users (id),
    counted_at    timestamptz,
    CONSTRAINT stock_opname_items_op_fk
        FOREIGN KEY (opname_id, merchant_id) REFERENCES stock_opnames (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT stock_opname_items_var_fk
        FOREIGN KEY (variant_id, merchant_id) REFERENCES product_variants (id, merchant_id)
);

-- 10. Stock Reconciliations (3-Way: Internal vs Marketplace vs Physical Warehouse)
CREATE TABLE IF NOT EXISTS stock_reconciliations (
    id                      uuid PRIMARY KEY,
    merchant_id             uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    reconciliation_no       varchar(60)  NOT NULL,
    warehouse_id            uuid         NOT NULL,
    channel_account_id      uuid,
    variant_id              uuid         NOT NULL,
    internal_stock          integer      NOT NULL,
    marketplace_stock       integer      NOT NULL,
    physical_stock          integer      NOT NULL,
    diff_marketplace        integer      GENERATED ALWAYS AS (marketplace_stock - internal_stock) STORED,
    diff_physical           integer      GENERATED ALWAYS AS (physical_stock - internal_stock) STORED,
    reconciliation_mode     varchar(20)  NOT NULL DEFAULT 'AUTO' CHECK (reconciliation_mode IN ('AUTO', 'MANUAL')),
    reconciliation_status   varchar(25)  NOT NULL DEFAULT 'MATCHED'
                            CHECK (reconciliation_status IN ('MATCHED', 'DISCREPANCY', 'INVESTIGATING', 'PENDING_APPROVAL', 'RESOLVED')),
    resolved_by             uuid REFERENCES users (id),
    approved_by             uuid REFERENCES users (id),
    reconciled_at           timestamptz  NOT NULL DEFAULT now(),
    resolved_at             timestamptz,
    notes                   varchar(500),
    CONSTRAINT stock_reconciliations_wh_fk
        FOREIGN KEY (warehouse_id, merchant_id) REFERENCES warehouses (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT stock_reconciliations_var_fk
        FOREIGN KEY (variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE CASCADE
);

-- 11. Inventory Forecasts & Intelligence
CREATE TABLE IF NOT EXISTS inventory_forecasts (
    id                        uuid PRIMARY KEY,
    merchant_id               uuid          NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    variant_id                uuid          NOT NULL,
    warehouse_id              uuid,
    avg_daily_sales           numeric(12,2) NOT NULL DEFAULT 0,
    forecast_30d_units        integer       NOT NULL DEFAULT 0,
    days_until_stockout       integer,
    recommended_reorder_qty   integer       NOT NULL DEFAULT 0,
    turnover_ratio            numeric(8,2)  NOT NULL DEFAULT 0,
    days_without_sale         integer       NOT NULL DEFAULT 0,
    stock_health_class        varchar(25)   NOT NULL DEFAULT 'HEALTHY'
                              CHECK (stock_health_class IN ('FAST_MOVING', 'HEALTHY', 'LOW_STOCK', 'SLOW_MOVING', 'DEAD_STOCK')),
    computed_at               timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT inventory_forecasts_var_fk
        FOREIGN KEY (variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT inventory_forecasts_wh_fk
        FOREIGN KEY (warehouse_id, merchant_id) REFERENCES warehouses (id, merchant_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS inventory_forecasts_health_idx
    ON inventory_forecasts (merchant_id, stock_health_class);

-- 12. Inventory Audit Logs & Standard Aliases (stock_sync_jobs, stock_sync_logs)
CREATE TABLE IF NOT EXISTS inventory_audit_logs (
    id              uuid PRIMARY KEY,
    merchant_id     uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    actor_user_id   uuid REFERENCES users (id) ON DELETE SET NULL,
    actor_role      varchar(50),
    action_code     varchar(80)  NOT NULL,
    module          varchar(50)  NOT NULL,
    entity_type     varchar(80)  NOT NULL,
    entity_id       varchar(100) NOT NULL,
    approval_ref    varchar(100),
    ip_address      varchar(64),
    before_snapshot jsonb,
    after_snapshot  jsonb,
    created_at      timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS inventory_audit_logs_merchant_time_idx
    ON inventory_audit_logs (merchant_id, created_at DESC);

CREATE OR REPLACE VIEW stock_sync_jobs AS SELECT * FROM sync_jobs;
CREATE OR REPLACE VIEW stock_sync_logs AS SELECT * FROM sync_logs;
