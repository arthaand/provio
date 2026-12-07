-- =============================================================================
-- 0015_enterprise_omnichannel_consolidation.up.sql
-- SENTRIX Enterprise Omnichannel Architecture Consolidation (Backward-Compatible)
--
-- Tujuan:
--   1. Menambahkan tabel domain yang belum tersedia tanpa menduplikasi tabel eksisting:
--        - store_settings & store_warehouses (eksplisit Shared Warehouse lintas Store)
--        - channel_account_permissions (manajemen izin scope API per channel account)
--        - order_payments & order_status_histories + raw_payload/idempotency pada orders
--        - fulfillment_orders, shipments, shipment_items (Intelligent Fulfillment & Split)
--        - report_jobs, report_snapshots, dead_letter_events (Consolidated Analytics & DLQ)
--   2. Melengkapi konteks kepemilikan seller_store_id pada tabel operasional & status
--      verifikasi profit ('INCOMPLETE', 'ESTIMATED', 'CONFIRMED').
--   3. Mengekspos Canonical Domain Views (stores, seller_users, store_users, roles,
--      permissions, channel_products, channel_sync_logs, sku_mappings,
--      warehouse_transfers, goods_receipts, goods_receipt_items, supplier_price_histories)
--      agar 100% kompatibel dengan kode Go eksisting maupun skema domain standar.
-- =============================================================================

-- ---------------------------------------------------------------------------
-- 1. Store Settings & Explicit Shared Warehouse Mapping (store_warehouses)
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS store_settings (
    store_id                   uuid PRIMARY KEY,
    seller_id                  uuid         NOT NULL,
    costing_method             varchar(20)  NOT NULL DEFAULT 'WAC'
                               CHECK (costing_method IN ('WAC', 'FIFO')),
    auto_confirm_orders        boolean      NOT NULL DEFAULT true,
    allow_split_fulfillment    boolean      NOT NULL DEFAULT true,
    auto_sync_inventory        boolean      NOT NULL DEFAULT true,
    default_safety_buffer      integer      NOT NULL DEFAULT 0 CHECK (default_safety_buffer >= 0),
    currency                   varchar(10)  NOT NULL DEFAULT 'IDR',
    timezone                   varchar(60)  NOT NULL DEFAULT 'Asia/Jakarta',
    updated_at                 timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT store_settings_store_fk
        FOREIGN KEY (store_id, seller_id) REFERENCES seller_stores (id, seller_id) ON DELETE CASCADE
);

-- Relasi eksplisit N-ke-M antara Store dan Warehouse bersama (tanpa menduplikasi physical stock)
CREATE TABLE IF NOT EXISTS store_warehouses (
    id                      uuid PRIMARY KEY,
    seller_id               uuid          NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    store_id                uuid          NOT NULL,
    warehouse_id            uuid          NOT NULL,
    priority_rank           integer       NOT NULL DEFAULT 1 CHECK (priority_rank > 0),
    fulfillment_cost_index  numeric(8,2)  NOT NULL DEFAULT 1.00 CHECK (fulfillment_cost_index >= 0),
    shipping_zones          jsonb         NOT NULL DEFAULT '[]'::jsonb,
    can_fulfill             boolean       NOT NULL DEFAULT true,
    can_receive_returns     boolean       NOT NULL DEFAULT true,
    status                  varchar(20)   NOT NULL DEFAULT 'ACTIVE'
                            CHECK (status IN ('ACTIVE', 'PAUSED')),
    created_at              timestamptz   NOT NULL DEFAULT now(),
    updated_at              timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT store_warehouses_store_fk
        FOREIGN KEY (store_id, seller_id) REFERENCES seller_stores (id, seller_id) ON DELETE CASCADE,
    CONSTRAINT store_warehouses_wh_fk
        FOREIGN KEY (warehouse_id, seller_id) REFERENCES warehouses (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT store_warehouses_uq UNIQUE (store_id, warehouse_id)
);
CREATE INDEX IF NOT EXISTS store_warehouses_routing_idx
    ON store_warehouses (seller_id, store_id, priority_rank ASC) WHERE status = 'ACTIVE' AND can_fulfill = true;

-- ---------------------------------------------------------------------------
-- 2. Channel Account API Permissions
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS channel_account_permissions (
    id                  uuid PRIMARY KEY,
    seller_id           uuid         NOT NULL,
    channel_account_id  uuid         NOT NULL,
    scope_code          varchar(150) NOT NULL, -- contoh: order.read, payment.escrow.read, product.stock.write
    granted             boolean      NOT NULL DEFAULT true,
    granted_at          timestamptz  NOT NULL DEFAULT now(),
    revoked_at          timestamptz,
    CONSTRAINT channel_account_permissions_acc_fk
        FOREIGN KEY (channel_account_id, seller_id) REFERENCES channel_accounts (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT channel_account_permissions_uq UNIQUE (channel_account_id, scope_code)
);

-- ---------------------------------------------------------------------------
-- 3. Operational Store Ownership Context (seller_store_id)
-- ---------------------------------------------------------------------------
ALTER TABLE stock_allocations
    ADD COLUMN IF NOT EXISTS seller_store_id uuid;
DO $$ BEGIN
    ALTER TABLE stock_allocations
        ADD CONSTRAINT stock_allocations_seller_store_fk
        FOREIGN KEY (seller_store_id, merchant_id) REFERENCES seller_stores (id, seller_id) ON DELETE CASCADE;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

ALTER TABLE stock_reservations
    ADD COLUMN IF NOT EXISTS seller_store_id uuid;
DO $$ BEGIN
    ALTER TABLE stock_reservations
        ADD CONSTRAINT stock_reservations_seller_store_fk
        FOREIGN KEY (seller_store_id, merchant_id) REFERENCES seller_stores (id, seller_id) ON DELETE SET NULL;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

ALTER TABLE purchase_orders
    ADD COLUMN IF NOT EXISTS seller_store_id uuid;
DO $$ BEGIN
    ALTER TABLE purchase_orders
        ADD CONSTRAINT purchase_orders_seller_store_fk
        FOREIGN KEY (seller_store_id, merchant_id) REFERENCES seller_stores (id, seller_id) ON DELETE SET NULL;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

ALTER TABLE goods_receivings
    ADD COLUMN IF NOT EXISTS seller_store_id uuid;
DO $$ BEGIN
    ALTER TABLE goods_receivings
        ADD CONSTRAINT goods_receivings_seller_store_fk
        FOREIGN KEY (seller_store_id, merchant_id) REFERENCES seller_stores (id, seller_id) ON DELETE SET NULL;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

ALTER TABLE business_expenses
    ADD COLUMN IF NOT EXISTS seller_store_id uuid;
DO $$ BEGIN
    ALTER TABLE business_expenses
        ADD CONSTRAINT business_expenses_seller_store_fk
        FOREIGN KEY (seller_store_id, merchant_id) REFERENCES seller_stores (id, seller_id) ON DELETE SET NULL;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

ALTER TABLE advertising_costs
    ADD COLUMN IF NOT EXISTS seller_store_id uuid;
DO $$ BEGIN
    ALTER TABLE advertising_costs
        ADD CONSTRAINT advertising_costs_seller_store_fk
        FOREIGN KEY (seller_store_id, merchant_id) REFERENCES seller_stores (id, seller_id) ON DELETE SET NULL;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

-- ---------------------------------------------------------------------------
-- 4. Unified Order Management Enhancements (raw_payload, payments, status history)
-- ---------------------------------------------------------------------------
ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS external_status    varchar(80),
    ADD COLUMN IF NOT EXISTS raw_payload        jsonb NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS idempotency_key    varchar(200),
    ADD COLUMN IF NOT EXISTS shipping_city      varchar(120),
    ADD COLUMN IF NOT EXISTS shipping_province  varchar(120),
    ADD COLUMN IF NOT EXISTS customer_masked    varchar(150);

CREATE UNIQUE INDEX IF NOT EXISTS orders_seller_idem_uq
    ON orders (merchant_id, idempotency_key) WHERE idempotency_key IS NOT NULL;

CREATE TABLE IF NOT EXISTS order_payments (
    id                      uuid PRIMARY KEY,
    seller_id               uuid          NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    store_id                uuid,
    order_id                uuid          NOT NULL,
    payment_method          varchar(80)   NOT NULL,
    currency                varchar(10)   NOT NULL DEFAULT 'IDR',
    gross_amount            numeric(16,2) NOT NULL CHECK (gross_amount >= 0),
    seller_discount_amount  numeric(16,2) NOT NULL DEFAULT 0 CHECK (seller_discount_amount >= 0),
    platform_subsidy_amount numeric(16,2) NOT NULL DEFAULT 0 CHECK (platform_subsidy_amount >= 0),
    buyer_paid_amount       numeric(16,2) NOT NULL CHECK (buyer_paid_amount >= 0),
    escrow_amount           numeric(16,2),
    payment_status          varchar(30)   NOT NULL DEFAULT 'PAID'
                            CHECK (payment_status IN ('UNPAID', 'PAID', 'ESCROW_PENDING', 'SETTLED', 'REFUNDED')),
    paid_at                 timestamptz,
    settled_at              timestamptz,
    created_at              timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT order_payments_order_fk
        FOREIGN KEY (order_id, seller_id) REFERENCES orders (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT order_payments_store_fk
        FOREIGN KEY (store_id, seller_id) REFERENCES seller_stores (id, seller_id) ON DELETE SET NULL,
    CONSTRAINT order_payments_order_uq UNIQUE (order_id)
);

CREATE TABLE IF NOT EXISTS order_status_histories (
    id                uuid PRIMARY KEY,
    seller_id         uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    order_id          uuid         NOT NULL,
    previous_status   varchar(30),
    new_status        varchar(30)  NOT NULL,
    external_status   varchar(80),
    triggered_by      varchar(30)  NOT NULL DEFAULT 'WEBHOOK'
                      CHECK (triggered_by IN ('WEBHOOK', 'POLLING', 'USER', 'SYSTEM')),
    notes             varchar(500),
    occurred_at       timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT order_status_histories_order_fk
        FOREIGN KEY (order_id, seller_id) REFERENCES orders (id, merchant_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS order_status_histories_order_idx
    ON order_status_histories (seller_id, order_id, occurred_at DESC);

-- ---------------------------------------------------------------------------
-- 5. Fulfillment Management & Intelligent Warehouse Routing
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS fulfillment_orders (
    id                uuid PRIMARY KEY,
    seller_id         uuid          NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    store_id          uuid,
    order_id          uuid          NOT NULL,
    warehouse_id      uuid          NOT NULL,
    fulfillment_no    varchar(60)   NOT NULL,
    routing_strategy  varchar(40)   NOT NULL DEFAULT 'OPTIMAL_SCORE'
                      CHECK (routing_strategy IN ('OPTIMAL_SCORE', 'PRIORITY_RANK', 'LOWEST_COST', 'PROXIMITY', 'SPLIT_WAREHOUSE', 'MANUAL')),
    routing_score     numeric(8,2)  NOT NULL DEFAULT 0,
    is_partial        boolean       NOT NULL DEFAULT false,
    status            varchar(30)   NOT NULL DEFAULT 'ASSIGNED'
                      CHECK (status IN ('ASSIGNED', 'PICKING', 'PACKING', 'READY_TO_SHIP', 'SHIPPED', 'DELIVERED', 'CANCELLED')),
    assigned_at       timestamptz   NOT NULL DEFAULT now(),
    completed_at      timestamptz,
    created_at        timestamptz   NOT NULL DEFAULT now(),
    updated_at        timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT fulfillment_orders_order_fk
        FOREIGN KEY (order_id, seller_id) REFERENCES orders (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT fulfillment_orders_store_fk
        FOREIGN KEY (store_id, seller_id) REFERENCES seller_stores (id, seller_id) ON DELETE SET NULL,
    CONSTRAINT fulfillment_orders_wh_fk
        FOREIGN KEY (warehouse_id, seller_id) REFERENCES warehouses (id, merchant_id),
    CONSTRAINT fulfillment_orders_no_uq UNIQUE (seller_id, fulfillment_no),
    CONSTRAINT fulfillment_orders_tenant_uq UNIQUE (id, seller_id)
);
CREATE INDEX IF NOT EXISTS fulfillment_orders_status_idx
    ON fulfillment_orders (seller_id, warehouse_id, status, assigned_at DESC);

CREATE TABLE IF NOT EXISTS shipments (
    id                    uuid PRIMARY KEY,
    seller_id             uuid          NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    store_id              uuid,
    fulfillment_order_id  uuid          NOT NULL,
    warehouse_id          uuid          NOT NULL,
    shipment_no           varchar(60)   NOT NULL,
    carrier_code          varchar(60)   NOT NULL, -- SPX, JNE, JNT, SICEPAT, INSTANT
    service_type          varchar(60)   NOT NULL DEFAULT 'REG',
    tracking_number       varchar(120),
    shipping_label_url    text,
    shipping_cost         numeric(15,2) NOT NULL DEFAULT 0 CHECK (shipping_cost >= 0),
    status                varchar(30)   NOT NULL DEFAULT 'LABEL_CREATED'
                          CHECK (status IN ('LABEL_CREATED', 'PICKED', 'PACKED', 'HANDED_OVER', 'IN_TRANSIT', 'DELIVERED', 'RETURNED', 'CANCELLED')),
    picked_at             timestamptz,
    packed_at             timestamptz,
    shipped_at            timestamptz,
    delivered_at          timestamptz,
    created_at            timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT shipments_fo_fk
        FOREIGN KEY (fulfillment_order_id, seller_id) REFERENCES fulfillment_orders (id, seller_id) ON DELETE CASCADE,
    CONSTRAINT shipments_store_fk
        FOREIGN KEY (store_id, seller_id) REFERENCES seller_stores (id, seller_id) ON DELETE SET NULL,
    CONSTRAINT shipments_wh_fk
        FOREIGN KEY (warehouse_id, seller_id) REFERENCES warehouses (id, merchant_id),
    CONSTRAINT shipments_no_uq UNIQUE (seller_id, shipment_no),
    CONSTRAINT shipments_tenant_uq UNIQUE (id, seller_id)
);
CREATE INDEX IF NOT EXISTS shipments_tracking_idx ON shipments (seller_id, tracking_number) WHERE tracking_number IS NOT NULL;

CREATE TABLE IF NOT EXISTS shipment_items (
    id              uuid PRIMARY KEY,
    seller_id       uuid         NOT NULL,
    shipment_id     uuid         NOT NULL,
    order_item_id   uuid         NOT NULL,
    variant_id      uuid,
    location_id     uuid,
    sku             varchar(100) NOT NULL,
    quantity        integer      NOT NULL CHECK (quantity > 0),
    CONSTRAINT shipment_items_shipment_fk
        FOREIGN KEY (shipment_id, seller_id) REFERENCES shipments (id, seller_id) ON DELETE CASCADE,
    CONSTRAINT shipment_items_oi_fk
        FOREIGN KEY (order_item_id, seller_id) REFERENCES order_items (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT shipment_items_loc_fk
        FOREIGN KEY (location_id, seller_id) REFERENCES warehouse_locations (id, merchant_id) ON DELETE SET NULL
);

-- ---------------------------------------------------------------------------
-- 6. Profit Verification Status Upgrade ('INCOMPLETE' | 'ESTIMATED' | 'CONFIRMED')
-- ---------------------------------------------------------------------------
ALTER TABLE profit_transactions DROP CONSTRAINT IF EXISTS profit_transactions_verification_status_check;
ALTER TABLE profit_transactions
    ADD CONSTRAINT profit_transactions_verification_status_check
    CHECK (verification_status IN ('INCOMPLETE', 'ESTIMATED', 'CONFIRMED'));

ALTER TABLE marketplace_fee_details DROP CONSTRAINT IF EXISTS marketplace_fee_details_verification_status_check;
ALTER TABLE marketplace_fee_details
    ADD CONSTRAINT marketplace_fee_details_verification_status_check
    CHECK (verification_status IN ('INCOMPLETE', 'ESTIMATED', 'CONFIRMED'));

-- ---------------------------------------------------------------------------
-- 7. Consolidated Report Snapshots, Report Jobs & Dead Letter Queue (DLQ)
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS report_jobs (
    id            uuid PRIMARY KEY,
    seller_id     uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    store_id      uuid, -- NULL berarti laporan gabungan seluruh Store yang diizinkan
    report_type   varchar(60)  NOT NULL
                  CHECK (report_type IN ('CONSOLIDATED_EXEC', 'INVENTORY_VALUATION', 'STOCK_MOVEMENT', 'PURCHASE_SUMMARY', 'PROFIT_PNL', 'STORE_PERFORMANCE', 'CHANNEL_PERFORMANCE')),
    parameters    jsonb        NOT NULL DEFAULT '{}'::jsonb,
    file_format   varchar(15)  NOT NULL DEFAULT 'CSV' CHECK (file_format IN ('CSV', 'XLSX', 'JSON')),
    status        varchar(20)  NOT NULL DEFAULT 'PENDING'
                  CHECK (status IN ('PENDING', 'RUNNING', 'COMPLETED', 'FAILED')),
    requested_by  uuid REFERENCES users (id) ON DELETE SET NULL,
    output_uri    text,
    error_message varchar(500),
    created_at    timestamptz  NOT NULL DEFAULT now(),
    completed_at  timestamptz,
    CONSTRAINT report_jobs_store_fk
        FOREIGN KEY (store_id, seller_id) REFERENCES seller_stores (id, seller_id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS report_snapshots (
    id             uuid PRIMARY KEY,
    seller_id      uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    store_id       uuid, -- NULL untuk Consolidated Seller Snapshot (bebas double counting)
    snapshot_type  varchar(60)  NOT NULL,
    period_start   date         NOT NULL,
    period_end     date         NOT NULL,
    metrics        jsonb        NOT NULL DEFAULT '{}'::jsonb,
    dedup_hash     varchar(128) NOT NULL,
    generated_at   timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT report_snapshots_store_fk
        FOREIGN KEY (store_id, seller_id) REFERENCES seller_stores (id, seller_id) ON DELETE CASCADE,
    CONSTRAINT report_snapshots_dedup_uq UNIQUE (seller_id, dedup_hash)
);

CREATE TABLE IF NOT EXISTS dead_letter_events (
    id               uuid PRIMARY KEY,
    seller_id        uuid         REFERENCES merchants (id) ON DELETE CASCADE,
    store_id         uuid,
    source_type      varchar(40)  NOT NULL CHECK (source_type IN ('OUTBOX', 'WEBHOOK', 'SYNC_JOB', 'PROFIT_JOB')),
    source_event_id  varchar(120) NOT NULL,
    topic            varchar(120) NOT NULL,
    payload          jsonb        NOT NULL DEFAULT '{}'::jsonb,
    error_message    text         NOT NULL,
    attempt_count    integer      NOT NULL DEFAULT 1 CHECK (attempt_count > 0),
    status           varchar(20)  NOT NULL DEFAULT 'DEAD'
                     CHECK (status IN ('DEAD', 'REPLAYING', 'RESOLVED', 'DISCARDED')),
    failed_at        timestamptz  NOT NULL DEFAULT now(),
    replayed_at      timestamptz
);
CREATE INDEX IF NOT EXISTS dead_letter_events_status_idx ON dead_letter_events (status, failed_at DESC);

-- ---------------------------------------------------------------------------
-- 8. Canonical Domain Views (Zero Duplication, 100% Backward-Compatible)
-- ---------------------------------------------------------------------------
CREATE OR REPLACE VIEW roles AS
SELECT id, merchant_id AS seller_id, code, name, created_at
FROM merchant_roles;

CREATE OR REPLACE VIEW permissions AS
SELECT id, merchant_id AS seller_id, role_id, permission, created_at
FROM merchant_permissions;

CREATE OR REPLACE VIEW seller_users AS
SELECT id, merchant_id AS seller_id, user_id, role_id, store_access_scope, status, created_at, updated_at
FROM merchant_users;

CREATE OR REPLACE VIEW stores AS
SELECT
    id,
    seller_id,
    store_code,
    store_name,
    description,
    inventory_mode,
    default_warehouse_id,
    max_marketplace_connections,
    status,
    created_at,
    updated_at
FROM seller_stores;

CREATE OR REPLACE VIEW store_users AS
SELECT id, seller_id, membership_id, store_id, granted_at
FROM seller_user_store_access;

CREATE OR REPLACE VIEW sku_mappings AS
SELECT
    id,
    merchant_id AS seller_id,
    channel_account_id,
    variant_id,
    internal_sku,
    external_product_id,
    external_variant_id,
    external_sku,
    listing_title,
    sync_enabled,
    mapping_status,
    created_at,
    updated_at
FROM channel_product_mappings;

CREATE OR REPLACE VIEW channel_products AS
SELECT
    cpm.id,
    cpm.merchant_id AS seller_id,
    ca.seller_store_id AS store_id,
    cpm.channel_account_id,
    cpm.variant_id,
    cpm.internal_sku,
    cpm.external_product_id,
    cpm.external_variant_id,
    cpm.external_sku,
    cpm.listing_title,
    cpm.sync_enabled,
    cpm.mapping_status,
    cis.channel_reported_qty,
    cis.sentrix_pushed_qty,
    cis.sync_status,
    cpm.updated_at
FROM channel_product_mappings cpm
JOIN channel_accounts ca ON ca.id = cpm.channel_account_id AND ca.merchant_id = cpm.merchant_id
LEFT JOIN channel_inventory_snapshots cis ON cis.mapping_id = cpm.id AND cis.merchant_id = cpm.merchant_id;

CREATE OR REPLACE VIEW channel_sync_logs AS
SELECT
    id,
    merchant_id AS seller_id,
    operation_id,
    correlation_id,
    provider_code,
    integration_store_id,
    internal_sku,
    external_sku,
    operation_type,
    direction,
    previous_qty,
    requested_qty,
    result,
    error_code,
    retry_status,
    occurred_at,
    created_at
FROM sync_logs;

CREATE OR REPLACE VIEW warehouse_transfers AS
SELECT
    id,
    merchant_id AS seller_id,
    transfer_no,
    source_warehouse_id,
    target_warehouse_id,
    status,
    requested_by,
    approved_by,
    shipped_at,
    received_at,
    notes,
    created_at,
    updated_at
FROM inventory_transfers;

CREATE OR REPLACE VIEW goods_receipts AS
SELECT
    id,
    merchant_id AS seller_id,
    seller_store_id AS store_id,
    grn_number,
    po_id,
    supplier_id,
    warehouse_id,
    location_id,
    receiving_date,
    photo_urls,
    status,
    notes,
    received_by,
    posted_at,
    created_at
FROM goods_receivings;

CREATE OR REPLACE VIEW goods_receipt_items AS
SELECT
    id,
    merchant_id AS seller_id,
    grn_id,
    po_item_id,
    variant_id,
    sku,
    barcode,
    ordered_qty,
    previously_received_qty,
    current_received_qty,
    damaged_qty,
    rejected_qty,
    accepted_qty,
    outstanding_qty,
    ledger_entry_id,
    created_at
FROM goods_receiving_items;

CREATE OR REPLACE VIEW supplier_price_histories AS
SELECT
    poi.id,
    po.merchant_id AS seller_id,
    po.seller_store_id AS store_id,
    po.supplier_id,
    po.id AS purchase_order_id,
    po.po_number,
    po.order_date,
    poi.variant_id,
    poi.sku,
    poi.ordered_qty,
    poi.unit_cost,
    poi.discount_amount
FROM purchase_order_items poi
JOIN purchase_orders po ON po.id = poi.po_id AND po.merchant_id = poi.merchant_id;
