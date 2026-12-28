-- Embedded idempotent schema for PROViO Commerce (migrations 0055 & 0074).
CREATE SCHEMA IF NOT EXISTS commerce;

INSERT INTO commerce.sales_channels (id, code, name, category, rate_limit_per_min)
VALUES ('01970000-0000-7000-8100-000000000008', 'OFFLINE_POS', 'Offline POS', 'POS', 1200)
ON CONFLICT (code) DO NOTHING;

CREATE TABLE IF NOT EXISTS commerce.pos_registers (
    id                     uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id            uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id        uuid          NULL,
    warehouse_id           uuid          NULL,
    register_code          varchar(40)   NOT NULL,
    register_name          varchar(140)  NOT NULL,
    sub_channel            varchar(30)   NOT NULL DEFAULT 'WALK_IN'
                           CHECK (sub_channel IN ('WALK_IN', 'WHATSAPP', 'B2B', 'EVENT')),
    default_payment_method varchar(30)   NOT NULL DEFAULT 'CASH',
    default_mdr_pct        numeric(6,3)  NOT NULL DEFAULT 0 CHECK (default_mdr_pct >= 0 AND default_mdr_pct <= 100),
    auto_deduct_stock      boolean       NOT NULL DEFAULT true,
    is_active              boolean       NOT NULL DEFAULT true,
    created_at             timestamptz   NOT NULL DEFAULT now(),
    updated_at             timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, register_code)
);

DO $$ BEGIN
    ALTER TABLE commerce.pos_registers
        ADD CONSTRAINT commerce_pos_registers_store_fk
        FOREIGN KEY (seller_store_id, merchant_id)
        REFERENCES commerce.seller_stores (id, seller_id) ON DELETE CASCADE;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
    ALTER TABLE commerce.pos_registers
        ADD CONSTRAINT commerce_pos_registers_wh_fk
        FOREIGN KEY (warehouse_id, merchant_id)
        REFERENCES inventory.warehouses (id, merchant_id) ON DELETE SET NULL;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE INDEX IF NOT EXISTS commerce_pos_registers_merchant_idx
    ON commerce.pos_registers (merchant_id, seller_store_id);

CREATE TABLE IF NOT EXISTS commerce.customers (
    id              uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id     uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id uuid          NULL,
    customer_code   varchar(40)   NOT NULL,
    name            varchar(160)  NOT NULL,
    phone           varchar(40)   NOT NULL DEFAULT '',
    email           varchar(160)  NOT NULL DEFAULT '',
    city            varchar(120)  NOT NULL DEFAULT '',
    segment         varchar(30)   NOT NULL DEFAULT 'RETAIL'
                    CHECK (segment IN ('RETAIL', 'RESELLER', 'B2B', 'VIP')),
    total_orders    integer       NOT NULL DEFAULT 0 CHECK (total_orders >= 0),
    total_spent     numeric(16,2) NOT NULL DEFAULT 0 CHECK (total_spent >= 0),
    last_order_at   timestamptz   NULL,
    notes           text          NOT NULL DEFAULT '',
    created_at      timestamptz   NOT NULL DEFAULT now(),
    updated_at      timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, customer_code)
);

DO $$ BEGIN
    ALTER TABLE commerce.customers
        ADD CONSTRAINT commerce_customers_store_fk
        FOREIGN KEY (seller_store_id, merchant_id)
        REFERENCES commerce.seller_stores (id, seller_id) ON DELETE SET NULL;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE INDEX IF NOT EXISTS commerce_customers_merchant_idx
    ON commerce.customers (merchant_id, name);
CREATE INDEX IF NOT EXISTS commerce_customers_phone_idx
    ON commerce.customers (merchant_id, phone);

CREATE TABLE IF NOT EXISTS commerce.offline_transactions (
    id                   uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    order_id             uuid          NOT NULL UNIQUE REFERENCES commerce.orders (id) ON DELETE CASCADE,
    merchant_id          uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id      uuid          NULL,
    warehouse_id         uuid          NULL,
    register_id          uuid          NULL REFERENCES commerce.pos_registers (id) ON DELETE SET NULL,
    customer_id          uuid          NULL REFERENCES commerce.customers (id) ON DELETE SET NULL,
    invoice_no           varchar(120)  NOT NULL,
    sub_channel          varchar(30)   NOT NULL DEFAULT 'WALK_IN'
                         CHECK (sub_channel IN ('WALK_IN', 'WHATSAPP', 'B2B', 'EVENT')),
    customer_name        varchar(160)  NOT NULL DEFAULT '',
    customer_phone       varchar(40)   NOT NULL DEFAULT '',
    city                 varchar(120)  NOT NULL DEFAULT '',
    payment_method       varchar(30)   NOT NULL DEFAULT 'CASH',
    payment_status       varchar(20)   NOT NULL DEFAULT 'PAID'
                         CHECK (payment_status IN ('PAID', 'TEMPO', 'VOID')),
    due_date             date          NULL,
    reference_no         varchar(100)  NOT NULL DEFAULT '',
    gross_amount         numeric(16,2) NOT NULL DEFAULT 0 CHECK (gross_amount >= 0),
    discount_amount      numeric(16,2) NOT NULL DEFAULT 0 CHECK (discount_amount >= 0),
    buyer_shipping_fee   numeric(15,2) NOT NULL DEFAULT 0 CHECK (buyer_shipping_fee >= 0),
    seller_shipping_cost numeric(15,2) NOT NULL DEFAULT 0 CHECK (seller_shipping_cost >= 0),
    payment_fee          numeric(15,2) NOT NULL DEFAULT 0 CHECK (payment_fee >= 0),
    net_amount           numeric(16,2) NOT NULL DEFAULT 0 CHECK (net_amount >= 0),
    deduct_stock         boolean       NOT NULL DEFAULT true,
    notes                text          NOT NULL DEFAULT '',
    cashier_user_id      uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    cashier_email        varchar(180)  NOT NULL DEFAULT '',
    paid_at              timestamptz   NULL,
    voided_at            timestamptz   NULL,
    void_reason          varchar(300)  NOT NULL DEFAULT '',
    created_at           timestamptz   NOT NULL DEFAULT now(),
    updated_at           timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, invoice_no)
);

DO $$ BEGIN
    ALTER TABLE commerce.offline_transactions
        ADD CONSTRAINT commerce_offline_txn_store_fk
        FOREIGN KEY (seller_store_id, merchant_id)
        REFERENCES commerce.seller_stores (id, seller_id) ON DELETE SET NULL;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE INDEX IF NOT EXISTS commerce_offline_txn_merchant_created_idx
    ON commerce.offline_transactions (merchant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS commerce_offline_txn_store_status_idx
    ON commerce.offline_transactions (merchant_id, seller_store_id, payment_status);

CREATE TABLE IF NOT EXISTS commerce.channel_policies (
    id                   uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id          uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id      uuid          NOT NULL,
    channel_code         varchar(50)   NOT NULL,
    is_enabled           boolean       NOT NULL DEFAULT true,
    default_mdr_pct      numeric(6,3)  NOT NULL DEFAULT 0 CHECK (default_mdr_pct >= 0 AND default_mdr_pct <= 100),
    auto_confirm_payment boolean       NOT NULL DEFAULT true,
    price_markup_pct     numeric(6,2)  NOT NULL DEFAULT 0,
    updated_at           timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, seller_store_id, channel_code)
);

DO $$ BEGIN
    ALTER TABLE commerce.channel_policies
        ADD CONSTRAINT commerce_channel_policies_store_fk
        FOREIGN KEY (seller_store_id, merchant_id)
        REFERENCES commerce.seller_stores (id, seller_id) ON DELETE CASCADE;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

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

CREATE TABLE IF NOT EXISTS commerce.audit_logs (
    id            uuid        PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id   uuid        NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    actor_user_id uuid        NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    action        varchar(80) NOT NULL,
    entity_type   varchar(60) NOT NULL,
    entity_id     varchar(80) NOT NULL DEFAULT '',
    payload       jsonb       NOT NULL DEFAULT '{}'::jsonb,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS commerce_audit_logs_merchant_time_idx
    ON commerce.audit_logs (merchant_id, created_at DESC);

CREATE OR REPLACE FUNCTION commerce.prevent_audit_logs_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'commerce.audit_logs is append-only and cannot be modified or deleted';
END;
$$;

DROP TRIGGER IF EXISTS commerce_audit_logs_immutable_trg ON commerce.audit_logs;
CREATE TRIGGER commerce_audit_logs_immutable_trg
    BEFORE UPDATE OR DELETE ON commerce.audit_logs
    FOR EACH ROW EXECUTE FUNCTION commerce.prevent_audit_logs_mutation();

CREATE OR REPLACE VIEW commerce.unified_sales_ledger AS
SELECT
    o.id AS order_id,
    o.merchant_id,
    o.seller_store_id,
    ss.store_code,
    ss.store_name,
    o.warehouse_id,
    w.code AS warehouse_code,
    sc.code AS channel_code,
    sc.name AS channel_name,
    sc.category AS channel_category,
    COALESCE(ot.sub_channel, sc.code) AS sub_channel,
    COALESCE(ca.store_name, ss.store_name, sc.name) AS channel_account_name,
    o.external_order_sn,
    o.order_status,
    COALESCE(ot.payment_status, CASE WHEN COALESCE(mfd.verification_status, 'ESTIMATED') = 'CONFIRMED' THEN 'PAID' ELSE 'PENDING_ESCROW' END) AS settlement_status,
    COALESCE(o.payment_method, sc.name) AS payment_method,
    COALESCE(ot.customer_name, o.buyer_username, o.customer_masked, '') AS customer_name,
    o.shipping_city,
    o.buyer_paid_amount,
    COALESCE(mfd.commission_fee, 0) + COALESCE(mfd.service_fee, 0) + COALESCE(mfd.seller_transaction_fee, 0) AS total_channel_fees,
    COALESCE(mfd.seller_discount, 0) AS seller_discount,
    mfd.escrow_amount AS settled_amount,
    o.order_date,
    o.completed_at,
    o.created_at
FROM commerce.orders o
JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
LEFT JOIN commerce.seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
LEFT JOIN inventory.warehouses w ON w.id = o.warehouse_id AND w.merchant_id = o.merchant_id
LEFT JOIN commerce.channel_accounts ca ON ca.id = o.channel_account_id AND ca.merchant_id = o.merchant_id
LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
LEFT JOIN commerce.offline_transactions ot ON ot.order_id = o.id AND ot.merchant_id = o.merchant_id;

ALTER TABLE identity.merchant_users
    ALTER COLUMN allowed_modules SET DEFAULT ARRAY['SENTRIX', 'COMMERCE', 'PROCURE', 'INSIGHT', 'GROWTH', 'FINANCE']::text[];

UPDATE identity.merchant_users mu
SET allowed_modules = array_append(mu.allowed_modules, 'COMMERCE')
FROM identity.merchant_roles mr
WHERE mr.id = mu.role_id
  AND mr.merchant_id = mu.merchant_id
  AND NOT ('COMMERCE' = ANY(COALESCE(mu.allowed_modules, '{}')))
  AND (
      'SENTRIX' = ANY(COALESCE(mu.allowed_modules, '{}'))
      OR UPPER(COALESCE(mr.code, '')) IN ('OWNER', 'BUSINESS_OWNER', 'SUPER_ADMIN', 'OPERATIONS_ADMIN', 'CHANNEL_MANAGER', 'WAREHOUSE_MANAGER')
  );
