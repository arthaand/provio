-- =============================================================================
-- 0018_product_inventory_sync_hub.up.sql
-- SENTRIX Enterprise Product & Inventory Synchronization Hub
--
-- Prinsip Utama:
--   1. Sentrix adalah Central Product Master, Central SKU Mapping, & Central Inventory.
--   2. Seluruh sinkronisasi lintas channel wajib melewati Sentrix (Shopee <-> Sentrix <-> Loopa).
--   3. Primary key menggunakan UUID v7 (RFC 9562 time-ordered UUID).
--   4. Satu Master SKU dapat dipetakan ke banyak External SKU lintas channel/store,
--      dengan unique constraint mencegah duplikasi mapping.
--   5. Inventory channel TIDAK pernah menimpa inventory_balances master secara otomatis.
-- =============================================================================

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- Generator UUID v7 (RFC 9562: 48-bit Unix epoch ms + ver 7 + 74-bit csprng)
CREATE OR REPLACE FUNCTION uuid_generate_v7() RETURNS uuid LANGUAGE plpgsql VOLATILE AS $$
DECLARE
    unix_ts_ms bytea;
    rand_bytes bytea;
    raw_uuid   bytea;
BEGIN
    unix_ts_ms := substring(int8send((extract(epoch FROM clock_timestamp()) * 1000)::bigint) FROM 3 FOR 6);
    rand_bytes := gen_random_bytes(10);
    raw_uuid   := unix_ts_ms || rand_bytes;
    raw_uuid   := set_byte(raw_uuid, 6, (get_byte(raw_uuid, 6) & 15) | 112);  -- version 0111 (7)
    raw_uuid   := set_byte(raw_uuid, 8, (get_byte(raw_uuid, 8) & 63) | 128);  -- variant 10xx
    RETURN encode(raw_uuid, 'hex')::uuid;
END
$$;

-- 1. Perkaya Master Products + Tabel product_images & product_attributes
ALTER TABLE products
  ADD COLUMN IF NOT EXISTS description text,
  ADD COLUMN IF NOT EXISTS sync_source_of_truth varchar(30) NOT NULL DEFAULT 'SENTRIX';

CREATE TABLE IF NOT EXISTS product_images (
    id          uuid PRIMARY KEY DEFAULT uuid_generate_v7(),
    merchant_id uuid        NOT NULL,
    product_id  uuid        NOT NULL,
    image_url   text        NOT NULL,
    sort_order  integer     NOT NULL DEFAULT 0 CHECK (sort_order >= 0),
    is_primary  boolean     NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT product_images_prod_fk
        FOREIGN KEY (product_id, merchant_id) REFERENCES products (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT product_images_order_uq UNIQUE (product_id, sort_order)
);
CREATE INDEX IF NOT EXISTS product_images_merchant_prod_idx ON product_images (merchant_id, product_id);

CREATE TABLE IF NOT EXISTS product_attributes (
    id              uuid PRIMARY KEY DEFAULT uuid_generate_v7(),
    merchant_id     uuid         NOT NULL,
    product_id      uuid         NOT NULL,
    attribute_key   varchar(120) NOT NULL,
    attribute_value text         NOT NULL,
    created_at      timestamptz  NOT NULL DEFAULT now(),
    updated_at      timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT product_attributes_prod_fk
        FOREIGN KEY (product_id, merchant_id) REFERENCES products (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT product_attributes_key_uq UNIQUE (product_id, attribute_key)
);
CREATE INDEX IF NOT EXISTS product_attributes_merchant_prod_idx ON product_attributes (merchant_id, product_id);

-- 2. channel_connections (terhubung 1-ke-1 dengan channel_accounts & seller_stores)
CREATE TABLE IF NOT EXISTS channel_connections (
    id                  uuid PRIMARY KEY DEFAULT uuid_generate_v7(),
    merchant_id         uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    seller_store_id     uuid,
    channel_account_id  uuid         NOT NULL,
    channel_code        varchar(50)  NOT NULL,
    external_store_id   varchar(120) NOT NULL,
    store_name          varchar(200) NOT NULL,
    connection_status   varchar(30)  NOT NULL DEFAULT 'CONNECTED'
                        CHECK (connection_status IN ('PENDING', 'CONNECTED', 'DISCONNECTED', 'EXPIRED')),
    api_health          varchar(30)  NOT NULL DEFAULT 'HEALTHY',
    last_synced_at      timestamptz,
    created_at          timestamptz  NOT NULL DEFAULT now(),
    updated_at          timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT channel_connections_acc_fk
        FOREIGN KEY (channel_account_id, merchant_id) REFERENCES channel_accounts (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT channel_connections_acc_uq UNIQUE (channel_account_id),
    CONSTRAINT channel_connections_ext_uq UNIQUE (channel_code, external_store_id)
);

CREATE OR REPLACE FUNCTION sync_channel_connection_from_account() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    ch_code  varchar(50);
    ext_id   varchar(120);
BEGIN
    SELECT code INTO ch_code FROM sales_channels WHERE id = NEW.sales_channel_id;
    ext_id := regexp_replace(NEW.account_identifier, '^(shop_id|store_id):', '');

    INSERT INTO channel_connections
        (id, merchant_id, seller_store_id, channel_account_id, channel_code, external_store_id, store_name, connection_status, api_health, last_synced_at, updated_at)
    VALUES
        (uuid_generate_v7(), NEW.merchant_id, NEW.seller_store_id, NEW.id, COALESCE(ch_code, 'UNKNOWN'), ext_id, NEW.store_name, NEW.connection_status, NEW.api_status, NEW.last_synced_at, now())
    ON CONFLICT (channel_account_id) DO UPDATE SET
        seller_store_id   = EXCLUDED.seller_store_id,
        store_name        = EXCLUDED.store_name,
        connection_status = EXCLUDED.connection_status,
        api_health        = EXCLUDED.api_health,
        last_synced_at    = EXCLUDED.last_synced_at,
        updated_at        = now();
    RETURN NEW;
END
$$;

DROP TRIGGER IF EXISTS channel_accounts_sync_conn_trg ON channel_accounts;
CREATE TRIGGER channel_accounts_sync_conn_trg
    AFTER INSERT OR UPDATE ON channel_accounts
    FOR EACH ROW EXECUTE FUNCTION sync_channel_connection_from_account();

-- Backfill channel_connections dari channel_accounts yang sudah aktif
INSERT INTO channel_connections
    (id, merchant_id, seller_store_id, channel_account_id, channel_code, external_store_id, store_name, connection_status, api_health, last_synced_at)
SELECT
    uuid_generate_v7(),
    ca.merchant_id,
    ca.seller_store_id,
    ca.id,
    sc.code,
    regexp_replace(ca.account_identifier, '^(shop_id|store_id):', ''),
    ca.store_name,
    ca.connection_status,
    ca.api_status,
    ca.last_synced_at
FROM channel_accounts ca
JOIN sales_channels sc ON sc.id = ca.sales_channel_id
ON CONFLICT (channel_account_id) DO NOTHING;

-- 3. channel_products, channel_product_variants, & channel_sku_mappings
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM pg_class c
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = current_schema()
          AND c.relname = 'channel_products'
          AND c.relkind = 'v'
    ) THEN
        DROP VIEW channel_products;
    END IF;
END
$$;

CREATE TABLE IF NOT EXISTS channel_products (
    id                  uuid PRIMARY KEY DEFAULT uuid_generate_v7(),
    merchant_id         uuid          NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    channel_account_id  uuid          NOT NULL,
    channel_code        varchar(50)   NOT NULL,
    master_product_id   uuid,
    external_product_id varchar(120)  NOT NULL,
    external_parent_sku varchar(120),
    name                varchar(300)  NOT NULL,
    description         text,
    category            varchar(150),
    brand               varchar(150),
    image_url           text,
    images_json         jsonb         NOT NULL DEFAULT '[]'::jsonb,
    attributes_json     jsonb         NOT NULL DEFAULT '{}'::jsonb,
    status              varchar(30)   NOT NULL DEFAULT 'ACTIVE',
    selling_price       numeric(15,2) NOT NULL DEFAULT 0 CHECK (selling_price >= 0),
    raw_hash            varchar(64),
    last_pulled_at      timestamptz,
    last_pushed_at      timestamptz,
    created_at          timestamptz   NOT NULL DEFAULT now(),
    updated_at          timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT channel_products_acc_fk
        FOREIGN KEY (channel_account_id, merchant_id) REFERENCES channel_accounts (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT channel_products_master_fk
        FOREIGN KEY (master_product_id, merchant_id) REFERENCES products (id, merchant_id) ON DELETE SET NULL,
    CONSTRAINT channel_products_ext_uq UNIQUE (channel_account_id, external_product_id),
    CONSTRAINT channel_products_tenant_uq UNIQUE (id, merchant_id)
);
CREATE INDEX IF NOT EXISTS channel_products_master_idx ON channel_products (merchant_id, master_product_id);

CREATE TABLE IF NOT EXISTS channel_product_variants (
    id                    uuid PRIMARY KEY DEFAULT uuid_generate_v7(),
    merchant_id           uuid          NOT NULL,
    channel_product_id    uuid          NOT NULL,
    channel_account_id    uuid          NOT NULL,
    master_variant_id     uuid,
    external_product_id   varchar(120)  NOT NULL,
    external_variant_id   varchar(120)  NOT NULL DEFAULT '',
    external_sku          varchar(120),
    variant_name          varchar(200),
    selling_price         numeric(15,2) NOT NULL DEFAULT 0 CHECK (selling_price >= 0),
    compare_price         numeric(15,2) NOT NULL DEFAULT 0 CHECK (compare_price >= 0),
    channel_reported_qty  integer       NOT NULL DEFAULT 0 CHECK (channel_reported_qty >= 0),
    last_synced_qty       integer,
    weight_grams          integer       CHECK (weight_grams IS NULL OR weight_grams >= 0),
    image_url             text,
    status                varchar(30)   NOT NULL DEFAULT 'ACTIVE',
    created_at            timestamptz   NOT NULL DEFAULT now(),
    updated_at            timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT channel_product_variants_prod_fk
        FOREIGN KEY (channel_product_id, merchant_id) REFERENCES channel_products (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT channel_product_variants_master_fk
        FOREIGN KEY (master_variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE SET NULL,
    CONSTRAINT channel_product_variants_ext_uq UNIQUE (channel_account_id, external_product_id, external_variant_id),
    CONSTRAINT channel_product_variants_tenant_uq UNIQUE (id, merchant_id)
);
CREATE INDEX IF NOT EXISTS channel_product_variants_sku_idx ON channel_product_variants (merchant_id, external_sku);

CREATE TABLE IF NOT EXISTS channel_sku_mappings (
    id                  uuid PRIMARY KEY DEFAULT uuid_generate_v7(),
    merchant_id         uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    master_product_id   uuid         NOT NULL,
    master_variant_id   uuid         NOT NULL,
    master_sku          varchar(100) NOT NULL,
    channel_account_id  uuid         NOT NULL,
    channel_code        varchar(50)  NOT NULL,
    external_product_id varchar(120) NOT NULL,
    external_variant_id varchar(120) NOT NULL DEFAULT '',
    external_sku        varchar(120) NOT NULL,
    mapping_method      varchar(20)  NOT NULL DEFAULT 'AUTO_SKU'
                        CHECK (mapping_method IN ('AUTO_SKU', 'MANUAL', 'BULK', 'PUBLISHED')),
    validation_status   varchar(25)  NOT NULL DEFAULT 'VALIDATED'
                        CHECK (validation_status IN ('VALIDATED', 'PENDING_REVIEW', 'DUPLICATE_CONFLICT', 'INVALID')),
    sync_enabled        boolean      NOT NULL DEFAULT true,
    verified_by         uuid REFERENCES users (id) ON DELETE SET NULL,
    verified_at         timestamptz,
    created_at          timestamptz  NOT NULL DEFAULT now(),
    updated_at          timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT channel_sku_mappings_prod_fk
        FOREIGN KEY (master_product_id, merchant_id) REFERENCES products (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT channel_sku_mappings_var_fk
        FOREIGN KEY (master_variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT channel_sku_mappings_acc_fk
        FOREIGN KEY (channel_account_id, merchant_id) REFERENCES channel_accounts (id, merchant_id) ON DELETE CASCADE,
    -- Mencegah duplicate mapping pada listing yang sama maupun master_variant yang sama di satu akun channel
    CONSTRAINT channel_sku_mappings_ext_listing_uq UNIQUE (channel_account_id, external_product_id, external_variant_id),
    CONSTRAINT channel_sku_mappings_master_acc_uq UNIQUE (channel_account_id, master_variant_id)
);
CREATE INDEX IF NOT EXISTS channel_sku_mappings_master_sku_idx ON channel_sku_mappings (merchant_id, master_sku);
CREATE INDEX IF NOT EXISTS channel_sku_mappings_ext_sku_idx ON channel_sku_mappings (merchant_id, channel_code, external_sku);

-- Backfill channel_products, channel_product_variants, dan channel_sku_mappings dari data nyata channel_product_mappings
INSERT INTO channel_products
    (id, merchant_id, channel_account_id, channel_code, master_product_id, external_product_id,
     external_parent_sku, name, category, brand, image_url, status, selling_price, last_pulled_at)
SELECT DISTINCT ON (cpm.channel_account_id, cpm.external_product_id)
    uuid_generate_v7(),
    cpm.merchant_id,
    cpm.channel_account_id,
    sc.code,
    pv.product_id,
    cpm.external_product_id,
    p.internal_sku,
    COALESCE(NULLIF(cpm.listing_title, ''), p.name),
    p.category,
    p.brand,
    p.image_url,
    p.status,
    GREATEST(
        pv.selling_price,
        CASE WHEN (pv.attributes->>'selling_price') ~ '^[0-9]+(\.[0-9]+)?$'
             THEN (pv.attributes->>'selling_price')::numeric(15,2)
             ELSE 0
        END
    ),
    cpm.updated_at
FROM channel_product_mappings cpm
JOIN channel_accounts ca ON ca.id = cpm.channel_account_id AND ca.merchant_id = cpm.merchant_id
JOIN sales_channels sc ON sc.id = ca.sales_channel_id
JOIN product_variants pv ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
ON CONFLICT (channel_account_id, external_product_id) DO NOTHING;

INSERT INTO channel_product_variants
    (id, merchant_id, channel_product_id, channel_account_id, master_variant_id,
     external_product_id, external_variant_id, external_sku, variant_name,
     selling_price, channel_reported_qty, last_synced_qty, weight_grams, image_url, status)
SELECT
    uuid_generate_v7(),
    cpm.merchant_id,
    cp.id,
    cpm.channel_account_id,
    cpm.variant_id,
    cpm.external_product_id,
    cpm.external_variant_id,
    COALESCE(NULLIF(cpm.external_sku, ''), pv.sku),
    COALESCE(pv.variant_name, pv.attributes->>'variation', 'Default'),
    GREATEST(
        pv.selling_price,
        CASE WHEN (pv.attributes->>'selling_price') ~ '^[0-9]+(\.[0-9]+)?$'
             THEN (pv.attributes->>'selling_price')::numeric(15,2)
             ELSE 0
        END
    ),
    COALESCE(cis.channel_reported_qty, 0),
    cis.sentrix_pushed_qty,
    pv.weight_grams,
    pv.image_url,
    pv.status
FROM channel_product_mappings cpm
JOIN channel_products cp
  ON cp.channel_account_id = cpm.channel_account_id
 AND cp.external_product_id = cpm.external_product_id
 AND cp.merchant_id = cpm.merchant_id
JOIN product_variants pv ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
LEFT JOIN channel_inventory_snapshots cis ON cis.mapping_id = cpm.id AND cis.merchant_id = cpm.merchant_id
ON CONFLICT (channel_account_id, external_product_id, external_variant_id) DO NOTHING;

INSERT INTO channel_sku_mappings
    (id, merchant_id, master_product_id, master_variant_id, master_sku,
     channel_account_id, channel_code, external_product_id, external_variant_id, external_sku,
     mapping_method, validation_status, sync_enabled, verified_at)
SELECT DISTINCT ON (cpm.channel_account_id, cpm.variant_id)
    uuid_generate_v7(),
    cpm.merchant_id,
    pv.product_id,
    cpm.variant_id,
    pv.sku,
    cpm.channel_account_id,
    sc.code,
    cpm.external_product_id,
    cpm.external_variant_id,
    COALESCE(NULLIF(cpm.external_sku, ''), pv.sku),
    'AUTO_SKU',
    'VALIDATED',
    cpm.sync_enabled,
    cpm.created_at
FROM channel_product_mappings cpm
JOIN channel_accounts ca ON ca.id = cpm.channel_account_id AND ca.merchant_id = cpm.merchant_id
JOIN sales_channels sc ON sc.id = ca.sales_channel_id
JOIN product_variants pv ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
ON CONFLICT (channel_account_id, master_variant_id) DO NOTHING;

-- 4. Perkaya sync_jobs, sync_job_items, sync_conflicts, & sync_logs untuk Async Sync Engine
ALTER TABLE sync_jobs DROP CONSTRAINT IF EXISTS sync_jobs_status_check;
ALTER TABLE sync_jobs DROP CONSTRAINT IF EXISTS sync_jobs_direction_check;

ALTER TABLE sync_jobs
  ADD COLUMN IF NOT EXISTS source_channel       varchar(50)  NOT NULL DEFAULT 'SENTRIX',
  ADD COLUMN IF NOT EXISTS destination_channel  varchar(50)  NOT NULL DEFAULT 'SHOPEE',
  ADD COLUMN IF NOT EXISTS source_account_id    uuid,
  ADD COLUMN IF NOT EXISTS dest_account_id      uuid,
  ADD COLUMN IF NOT EXISTS route_pattern        varchar(80)  NOT NULL DEFAULT 'SENTRIX_TO_SHOPEE',
  ADD COLUMN IF NOT EXISTS sync_scope           varchar(30)  NOT NULL DEFAULT 'FULL',
  ADD COLUMN IF NOT EXISTS selected_fields      jsonb        NOT NULL DEFAULT '[]'::jsonb,
  ADD COLUMN IF NOT EXISTS total_items          integer      NOT NULL DEFAULT 0 CHECK (total_items >= 0),
  ADD COLUMN IF NOT EXISTS processed_items      integer      NOT NULL DEFAULT 0 CHECK (processed_items >= 0),
  ADD COLUMN IF NOT EXISTS success_items        integer      NOT NULL DEFAULT 0 CHECK (success_items >= 0),
  ADD COLUMN IF NOT EXISTS failed_items         integer      NOT NULL DEFAULT 0 CHECK (failed_items >= 0),
  ADD COLUMN IF NOT EXISTS initiated_by         uuid REFERENCES users (id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS initiated_by_name    varchar(150),
  ADD COLUMN IF NOT EXISTS started_at           timestamptz,
  ADD COLUMN IF NOT EXISTS paused_at            timestamptz,
  ADD COLUMN IF NOT EXISTS error_summary        text;

ALTER TABLE sync_jobs
  ADD CONSTRAINT sync_jobs_status_check
  CHECK (status IN (
      'PENDING', 'PROCESSING', 'RUNNING', 'PAUSED',
      'COMPLETED', 'SUCCEEDED', 'COMPLETED_WITH_ERRORS', 'PARTIALLY_FAILED',
      'FAILED', 'CANCELLED'
  ));

ALTER TABLE sync_jobs
  ADD CONSTRAINT sync_jobs_direction_check
  CHECK (direction IN ('INBOUND', 'OUTBOUND', 'INTERNAL', 'BRIDGE'));

DROP INDEX IF EXISTS sync_jobs_due_idx;
CREATE INDEX IF NOT EXISTS sync_jobs_due_idx
    ON sync_jobs (status, next_attempt_at, created_at ASC)
    WHERE status IN ('PENDING', 'PROCESSING', 'RUNNING');

ALTER TABLE sync_job_items DROP CONSTRAINT IF EXISTS sync_job_items_status_check;
ALTER TABLE sync_job_items ALTER COLUMN requested_qty SET DEFAULT 0;

ALTER TABLE sync_job_items
  ADD COLUMN IF NOT EXISTS product_id     uuid,
  ADD COLUMN IF NOT EXISTS variant_id     uuid,
  ADD COLUMN IF NOT EXISTS product_name   varchar(300),
  ADD COLUMN IF NOT EXISTS action_type    varchar(40)  NOT NULL DEFAULT 'SYNC_ITEM',
  ADD COLUMN IF NOT EXISTS before_data    jsonb        NOT NULL DEFAULT '{}'::jsonb,
  ADD COLUMN IF NOT EXISTS after_data     jsonb        NOT NULL DEFAULT '{}'::jsonb,
  ADD COLUMN IF NOT EXISTS error_message  text,
  ADD COLUMN IF NOT EXISTS attempt_count  integer      NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
  ADD COLUMN IF NOT EXISTS next_retry_at  timestamptz;

ALTER TABLE sync_job_items
  ADD CONSTRAINT sync_job_items_status_check
  CHECK (status IN ('PENDING', 'PROCESSING', 'SUCCEEDED', 'FAILED', 'SKIPPED', 'CONFLICT', 'CANCELLED'));

ALTER TABLE sync_conflicts DROP CONSTRAINT IF EXISTS sync_conflicts_status_check;

ALTER TABLE sync_conflicts
  ADD COLUMN IF NOT EXISTS channel_account_id   uuid,
  ADD COLUMN IF NOT EXISTS channel_code         varchar(50),
  ADD COLUMN IF NOT EXISTS product_id           uuid,
  ADD COLUMN IF NOT EXISTS variant_id           uuid,
  ADD COLUMN IF NOT EXISTS internal_sku         varchar(100),
  ADD COLUMN IF NOT EXISTS external_sku         varchar(120),
  ADD COLUMN IF NOT EXISTS product_name         varchar(300),
  ADD COLUMN IF NOT EXISTS field_name           varchar(80),
  ADD COLUMN IF NOT EXISTS sentrix_value        jsonb        NOT NULL DEFAULT 'null'::jsonb,
  ADD COLUMN IF NOT EXISTS source_value         jsonb        NOT NULL DEFAULT 'null'::jsonb,
  ADD COLUMN IF NOT EXISTS resolution_strategy  varchar(30)
      CHECK (resolution_strategy IS NULL OR resolution_strategy IN ('KEEP_SENTRIX', 'USE_SOURCE', 'MANUAL_REVIEW')),
  ADD COLUMN IF NOT EXISTS resolution_note      text;

ALTER TABLE sync_conflicts
  ADD CONSTRAINT sync_conflicts_status_check
  CHECK (status IN ('OPEN', 'MANUAL_REVIEW', 'RESOLVED', 'IGNORED'));

ALTER TABLE sync_logs
  ADD COLUMN IF NOT EXISTS job_id          uuid,
  ADD COLUMN IF NOT EXISTS level           varchar(20) NOT NULL DEFAULT 'INFO',
  ADD COLUMN IF NOT EXISTS message         text,
  ADD COLUMN IF NOT EXISTS before_snapshot jsonb,
  ADD COLUMN IF NOT EXISTS after_snapshot  jsonb;

-- 5. sync_field_mappings, sync_settings, & sync_dead_letter_queue
CREATE TABLE IF NOT EXISTS sync_field_mappings (
    id              uuid PRIMARY KEY DEFAULT uuid_generate_v7(),
    merchant_id     uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    channel_code    varchar(50)  NOT NULL,
    sentrix_field   varchar(80)  NOT NULL,
    channel_field   varchar(120) NOT NULL,
    sync_direction  varchar(25)  NOT NULL DEFAULT 'BIDIRECTIONAL'
                    CHECK (sync_direction IN ('INBOUND', 'OUTBOUND', 'BIDIRECTIONAL')),
    authority_rule  varchar(30)  NOT NULL DEFAULT 'SENTRIX_MASTER'
                    CHECK (authority_rule IN ('SENTRIX_MASTER', 'SOURCE_CHANNEL', 'MANUAL_REVIEW')),
    enabled         boolean      NOT NULL DEFAULT true,
    created_at      timestamptz  NOT NULL DEFAULT now(),
    updated_at      timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT sync_field_mappings_uq UNIQUE (merchant_id, channel_code, sentrix_field)
);

CREATE TABLE IF NOT EXISTS sync_settings (
    id                        uuid PRIMARY KEY DEFAULT uuid_generate_v7(),
    merchant_id               uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    channel_code              varchar(50)  NOT NULL,  -- GLOBAL, SHOPEE, LOOPA
    sync_mode                 varchar(25)  NOT NULL DEFAULT 'MANUAL'
                              CHECK (sync_mode IN ('AUTO', 'MANUAL', 'SCHEDULED')),
    auto_sync_enabled         boolean      NOT NULL DEFAULT false,
    scheduled_cron            varchar(80)  NOT NULL DEFAULT '*/15 * * * *',
    sync_interval_minutes     integer      NOT NULL DEFAULT 15 CHECK (sync_interval_minutes >= 1),
    default_source_of_truth   varchar(30)  NOT NULL DEFAULT 'SENTRIX'
                              CHECK (default_source_of_truth IN ('SENTRIX', 'SHOPEE', 'LOOPA')),
    inventory_sync_rule       varchar(40)  NOT NULL DEFAULT 'WAREHOUSE_TO_SENTRIX_TO_CHANNEL'
                              CHECK (inventory_sync_rule IN ('WAREHOUSE_TO_SENTRIX_TO_CHANNEL', 'RECONCILE_BEFORE_PUSH')),
    conflict_resolution_rule  varchar(30)  NOT NULL DEFAULT 'KEEP_SENTRIX'
                              CHECK (conflict_resolution_rule IN ('KEEP_SENTRIX', 'USE_SOURCE', 'MANUAL_REVIEW')),
    sync_selling_price        boolean      NOT NULL DEFAULT false,
    max_retries               integer      NOT NULL DEFAULT 5 CHECK (max_retries BETWEEN 1 AND 12),
    backoff_base_seconds      integer      NOT NULL DEFAULT 5 CHECK (backoff_base_seconds BETWEEN 1 AND 300),
    rate_limit_per_minute     integer      NOT NULL DEFAULT 120 CHECK (rate_limit_per_minute >= 10),
    updated_by                uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at                timestamptz  NOT NULL DEFAULT now(),
    updated_at                timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT sync_settings_channel_uq UNIQUE (merchant_id, channel_code)
);

CREATE TABLE IF NOT EXISTS sync_dead_letter_queue (
    id           uuid PRIMARY KEY DEFAULT uuid_generate_v7(),
    merchant_id  uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    job_id       uuid         NOT NULL,
    item_id      uuid,
    channel_code varchar(50)  NOT NULL,
    internal_sku varchar(100),
    external_sku varchar(120),
    payload      jsonb        NOT NULL DEFAULT '{}'::jsonb,
    last_error   text         NOT NULL,
    attempts     integer      NOT NULL DEFAULT 1,
    status       varchar(20)  NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'REQUEUED', 'DISCARDED')),
    created_at   timestamptz  NOT NULL DEFAULT now(),
    updated_at   timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS sync_dlq_merchant_status_idx ON sync_dead_letter_queue (merchant_id, status, created_at DESC);

-- 6. inventory_reservations & inventory_allocations (UUIDv7 PK + Unique Constraints)
CREATE TABLE IF NOT EXISTS inventory_reservations (
    id                uuid PRIMARY KEY DEFAULT uuid_generate_v7(),
    merchant_id       uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    warehouse_id      uuid         NOT NULL,
    variant_id        uuid         NOT NULL,
    channel_code      varchar(50),
    external_order_id varchar(120) NOT NULL,
    reserved_qty      integer      NOT NULL CHECK (reserved_qty > 0),
    status            varchar(25)  NOT NULL DEFAULT 'ACTIVE'
                      CHECK (status IN ('ACTIVE', 'COMMITTED', 'RELEASED', 'EXPIRED')),
    expires_at        timestamptz,
    created_at        timestamptz  NOT NULL DEFAULT now(),
    updated_at        timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT inventory_reservations_wh_fk
        FOREIGN KEY (warehouse_id, merchant_id) REFERENCES warehouses (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT inventory_reservations_var_fk
        FOREIGN KEY (variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT inventory_reservations_order_var_uq UNIQUE (merchant_id, external_order_id, variant_id)
);
CREATE INDEX IF NOT EXISTS inventory_reservations_active_idx
    ON inventory_reservations (merchant_id, variant_id, warehouse_id)
    WHERE status = 'ACTIVE';

ALTER TABLE inventory_allocations
    ALTER COLUMN id SET DEFAULT uuid_generate_v7(),
    ADD COLUMN IF NOT EXISTS variant_id      uuid,
    ADD COLUMN IF NOT EXISTS warehouse_id    uuid,
    ADD COLUMN IF NOT EXISTS last_synced_qty integer,
    ADD COLUMN IF NOT EXISTS last_synced_at  timestamptz;
CREATE INDEX IF NOT EXISTS inventory_allocations_merchant_var_idx
    ON inventory_allocations (merchant_id, variant_id);
