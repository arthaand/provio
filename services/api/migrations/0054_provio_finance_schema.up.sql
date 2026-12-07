-- ============================================================================
-- 0054: PROViO Finance Domain Schema (schema finance)
--
-- Creates the dedicated `finance` PostgreSQL schema for PROViO Finance:
--   1. Non-destructively moves Cost Management tables (`calculation_types`,
--      `cost_categories`, `cost_source_types`, `costs`) from `insight` into
--      `finance`, preserving 100% of existing rows, primary keys, sequences,
--      indexes, and foreign keys.
--   2. Exposes updatable compatibility views in `insight.*` pointing to
--      `finance.*` so cross-module analytical queries remain backward-compatible.
--   3. Creates `finance.expense_entries` (operational & financial expense
--      journal scoped per Seller & Store) and `finance.audit_logs`.
--   4. Updates `identity.merchant_users.allowed_modules` default to include
--      `FINANCE` and backfills `FINANCE` on existing memberships that already
--      held `INSIGHT` or `FINANCE_MANAGER` role.
-- ============================================================================

CREATE SCHEMA IF NOT EXISTS finance;
CREATE SCHEMA IF NOT EXISTS insight;

-- 1. Move existing base tables from insight -> finance if present
DO $$
DECLARE
    tbl text;
BEGIN
    FOREACH tbl IN ARRAY ARRAY['calculation_types', 'cost_categories', 'cost_source_types', 'costs'] LOOP
        IF EXISTS (
            SELECT 1
            FROM pg_class c
            JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'insight' AND c.relname = tbl AND c.relkind = 'r'
        ) AND NOT EXISTS (
            SELECT 1
            FROM pg_class c
            JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'finance' AND c.relname = tbl AND c.relkind = 'r'
        ) THEN
            EXECUTE format('ALTER TABLE insight.%I SET SCHEMA finance', tbl);
        END IF;
    END LOOP;
END $$;

-- 2. Canonical PROViO Finance Cost Management lookup & rule tables
CREATE TABLE IF NOT EXISTS finance.calculation_types (
    id          bigserial    PRIMARY KEY,
    code        varchar(50)  NOT NULL UNIQUE,
    name        varchar(100) NOT NULL,
    description text         NULL,
    created_at  timestamp    DEFAULT now()
);

CREATE TABLE IF NOT EXISTS finance.cost_categories (
    id          bigserial    PRIMARY KEY,
    name        varchar(100) NOT NULL UNIQUE,
    description text         NULL,
    created_at  timestamp    DEFAULT now()
);

CREATE TABLE IF NOT EXISTS finance.cost_source_types (
    id          bigserial    PRIMARY KEY,
    code        varchar(50)  NOT NULL UNIQUE,
    name        varchar(100) NOT NULL,
    description text         NULL,
    is_active   boolean      DEFAULT true,
    created_at  timestamp    DEFAULT CURRENT_TIMESTAMP,
    updated_at  timestamp    DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO finance.calculation_types (code, name, description) VALUES
    ('PER_ORDER', 'Per Order', 'Biaya dihitung setiap pesanan'),
    ('PER_MONTH', 'Per Bulan', 'Biaya dihitung bulanan'),
    ('TOTAL_REVENUE', 'Total Pendapatan', 'Biaya dihitung berdasarkan pendapatan')
ON CONFLICT (code) DO NOTHING;

INSERT INTO finance.cost_categories (name, description) VALUES
    ('Biaya Operasional', 'Biaya operasional bisnis'),
    ('Biaya Pengemasan', 'Biaya packing dan packaging'),
    ('Biaya Keuangan', 'Biaya administrasi dan transaksi keuangan'),
    ('Biaya Teknologi', 'Biaya sistem, server, aplikasi, dan tools'),
    ('Biaya Lainnya', 'Biaya di luar kategori utama'),
    ('Biaya Marketplace', 'Biaya marketplace lainnya')
ON CONFLICT (name) DO NOTHING;

INSERT INTO finance.cost_source_types (code, name, is_active) VALUES
    ('SHOPEE', 'Biaya Platform Shopee', true),
    ('INTERNAL', 'Biaya Operasional', true)
ON CONFLICT (code) DO NOTHING;

CREATE TABLE IF NOT EXISTS finance.costs (
    id                  bigserial    PRIMARY KEY,
    merchant_id         uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id     uuid         NULL,
    name                varchar(150) NOT NULL,
    category_id         bigint       NOT NULL REFERENCES finance.cost_categories (id),
    calculation_type_id bigint       NOT NULL REFERENCES finance.calculation_types (id),
    value               numeric      DEFAULT 0,
    notes               text         NULL,
    is_active           boolean      DEFAULT true,
    created_at          timestamp    DEFAULT now(),
    updated_at          timestamp    DEFAULT now(),
    cost_source_type_id bigint       NULL REFERENCES finance.cost_source_types (id),
    value_type          varchar      NULL
);

ALTER TABLE finance.costs ADD COLUMN IF NOT EXISTS seller_store_id uuid NULL;
DO $$ BEGIN
    ALTER TABLE finance.costs
        ADD CONSTRAINT finance_costs_seller_store_fk
        FOREIGN KEY (seller_store_id, merchant_id)
        REFERENCES sentrix.seller_stores (id, seller_id) ON DELETE CASCADE;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE INDEX IF NOT EXISTS finance_costs_merchant_idx ON finance.costs (merchant_id);
CREATE INDEX IF NOT EXISTS finance_costs_store_idx ON finance.costs (merchant_id, seller_store_id);

-- 3. Updatable compatibility views in insight.* pointing to finance.*
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'insight' AND c.relname = 'calculation_types' AND c.relkind = 'r'
    ) THEN
        EXECUTE 'CREATE OR REPLACE VIEW insight.calculation_types AS SELECT * FROM finance.calculation_types';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'insight' AND c.relname = 'cost_categories' AND c.relkind = 'r'
    ) THEN
        EXECUTE 'CREATE OR REPLACE VIEW insight.cost_categories AS SELECT * FROM finance.cost_categories';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'insight' AND c.relname = 'cost_source_types' AND c.relkind = 'r'
    ) THEN
        EXECUTE 'CREATE OR REPLACE VIEW insight.cost_source_types AS SELECT * FROM finance.cost_source_types';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'insight' AND c.relname = 'costs' AND c.relkind = 'r'
    ) THEN
        EXECUTE 'CREATE OR REPLACE VIEW insight.costs AS SELECT * FROM finance.costs';
    END IF;
END $$;

-- 4. PROViO Finance Operational Expense Ledger & Immutable Audit Logs
CREATE TABLE IF NOT EXISTS finance.expense_entries (
    id              uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    entry_code      varchar(40)   NOT NULL,
    merchant_id     uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id uuid          NULL,
    category_id     bigint        NOT NULL REFERENCES finance.cost_categories (id),
    entry_date      date          NOT NULL DEFAULT CURRENT_DATE,
    title           varchar(180)  NOT NULL,
    vendor          varchar(140)  NOT NULL DEFAULT '',
    payment_method  varchar(60)   NOT NULL DEFAULT 'BANK_TRANSFER',
    amount          numeric(16,2) NOT NULL CHECK (amount >= 0),
    status          varchar(24)   NOT NULL DEFAULT 'POSTED'
                    CHECK (status IN ('DRAFT', 'POSTED', 'VOID')),
    reference_no    varchar(100)  NOT NULL DEFAULT '',
    notes           text          NOT NULL DEFAULT '',
    created_by      uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at      timestamptz   NOT NULL DEFAULT now(),
    updated_at      timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, entry_code)
);

DO $$ BEGIN
    ALTER TABLE finance.expense_entries
        ADD CONSTRAINT finance_expense_entries_store_fk
        FOREIGN KEY (seller_store_id, merchant_id)
        REFERENCES sentrix.seller_stores (id, seller_id) ON DELETE CASCADE;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE INDEX IF NOT EXISTS finance_expense_entries_merchant_date_idx
    ON finance.expense_entries (merchant_id, entry_date DESC);
CREATE INDEX IF NOT EXISTS finance_expense_entries_store_date_idx
    ON finance.expense_entries (merchant_id, seller_store_id, entry_date DESC);

CREATE TABLE IF NOT EXISTS finance.audit_logs (
    id            uuid        PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id   uuid        NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    actor_user_id uuid        NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    action        varchar(80) NOT NULL,
    entity_type   varchar(60) NOT NULL,
    entity_id     varchar(80) NOT NULL DEFAULT '',
    payload       jsonb       NOT NULL DEFAULT '{}'::jsonb,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_audit_logs_merchant_time_idx
    ON finance.audit_logs (merchant_id, created_at DESC);

-- 5. Include FINANCE in PROViO module defaults & backfill existing INSIGHT / FINANCE_MANAGER members
ALTER TABLE identity.merchant_users
    ALTER COLUMN allowed_modules SET DEFAULT ARRAY['SENTRIX', 'PROCURE', 'INSIGHT', 'GROWTH', 'FINANCE']::text[];

UPDATE identity.merchant_users mu
SET allowed_modules = array_append(mu.allowed_modules, 'FINANCE')
FROM identity.merchant_roles mr
WHERE mr.id = mu.role_id
  AND mr.merchant_id = mu.merchant_id
  AND NOT ('FINANCE' = ANY(COALESCE(mu.allowed_modules, '{}')))
  AND (
      'INSIGHT' = ANY(COALESCE(mu.allowed_modules, '{}'))
      OR UPPER(COALESCE(mr.code, '')) IN ('OWNER', 'BUSINESS_OWNER', 'SUPER_ADMIN', 'OPERATIONS_ADMIN', 'FINANCE_MANAGER')
  );
