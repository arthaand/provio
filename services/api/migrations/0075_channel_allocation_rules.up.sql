-- 0075_channel_allocation_rules.up.sql
-- Persistent Channel Allocation Rules in schema "commerce" governing how
-- available stock is allocated, buffered, and guarded per channel/store/category/warehouse/SKU.

CREATE TABLE IF NOT EXISTS commerce.channel_allocation_rules (
    id                 uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id        uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id    uuid          NULL,
    rule_name          varchar(160)  NOT NULL,
    scope_type         varchar(20)   NOT NULL DEFAULT 'GLOBAL'
                       CHECK (scope_type IN ('GLOBAL', 'CATEGORY', 'WAREHOUSE', 'SKU')),
    scope_value        varchar(200)  NOT NULL DEFAULT '',
    channel_code       varchar(40)   NOT NULL
                       CHECK (channel_code IN ('ALL', 'SHOPEE', 'TIKTOK_SHOP', 'TOKOPEDIA', 'LOOPA', 'LAZADA', 'SHOPIFY')),
    strategy_mode      varchar(20)   NOT NULL DEFAULT 'PERCENT'
                       CHECK (strategy_mode IN ('FULL_SHARED', 'PERCENT', 'FIXED_CAP')),
    allocation_pct     integer       NOT NULL DEFAULT 100 CHECK (allocation_pct >= 0 AND allocation_pct <= 100),
    max_units          integer       NULL CHECK (max_units IS NULL OR max_units >= 0),
    safety_buffer      integer       NOT NULL DEFAULT 0 CHECK (safety_buffer >= 0),
    low_stock_cutoff   integer       NOT NULL DEFAULT 0 CHECK (low_stock_cutoff >= 0),
    priority           integer       NOT NULL DEFAULT 1 CHECK (priority >= 1 AND priority <= 10),
    auto_reallocate    boolean       NOT NULL DEFAULT true,
    status             varchar(20)   NOT NULL DEFAULT 'ACTIVE'
                       CHECK (status IN ('ACTIVE', 'PAUSED')),
    notes              varchar(400)  NOT NULL DEFAULT '',
    created_by         uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at         timestamptz   NOT NULL DEFAULT now(),
    updated_at         timestamptz   NOT NULL DEFAULT now()
);

DO $$ BEGIN
    ALTER TABLE commerce.channel_allocation_rules
        ADD CONSTRAINT commerce_channel_alloc_rules_store_fk
        FOREIGN KEY (seller_store_id, merchant_id)
        REFERENCES commerce.seller_stores (id, seller_id) ON DELETE CASCADE;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE INDEX IF NOT EXISTS commerce_channel_alloc_rules_merchant_idx
    ON commerce.channel_allocation_rules (merchant_id, status, priority ASC, updated_at DESC);
