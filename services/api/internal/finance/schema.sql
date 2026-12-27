-- PROViO Finance idempotent startup schema (0054)

CREATE SCHEMA IF NOT EXISTS finance;
CREATE SCHEMA IF NOT EXISTS insight;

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
    value_type          varchar      NULL,
    target_parent_skus  text[]       NOT NULL DEFAULT '{}'
);

ALTER TABLE finance.costs ADD COLUMN IF NOT EXISTS seller_store_id uuid NULL;
ALTER TABLE finance.costs ADD COLUMN IF NOT EXISTS target_parent_skus text[] NOT NULL DEFAULT '{}';
DO $$ BEGIN
    ALTER TABLE finance.costs
        ADD CONSTRAINT finance_costs_seller_store_fk
        FOREIGN KEY (seller_store_id, merchant_id)
        REFERENCES inventory.seller_stores (id, seller_id) ON DELETE CASCADE;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE INDEX IF NOT EXISTS finance_costs_merchant_idx ON finance.costs (merchant_id);
CREATE INDEX IF NOT EXISTS finance_costs_store_idx ON finance.costs (merchant_id, seller_store_id);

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
        REFERENCES inventory.seller_stores (id, seller_id) ON DELETE CASCADE;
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

-- ============================================================================
-- Profit Management & Profit Allocation (Ledger-based, Idempotent, Versioned)
-- ============================================================================

CREATE TABLE IF NOT EXISTS finance.profit_allocation_categories (
    id          uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    code        varchar(40)   NOT NULL,
    name        varchar(100)  NOT NULL,
    description text          NOT NULL DEFAULT '',
    percentage  numeric(6,2)  NOT NULL DEFAULT 0 CHECK (percentage >= 0 AND percentage <= 100),
    priority    integer       NOT NULL DEFAULT 10,
    is_active   boolean       NOT NULL DEFAULT true,
    is_system   boolean       NOT NULL DEFAULT false,
    created_at  timestamptz   NOT NULL DEFAULT now(),
    updated_at  timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, code)
);

CREATE TABLE IF NOT EXISTS finance.profit_allocation_rules (
    id                   uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id          uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    version              integer       NOT NULL DEFAULT 1,
    frequency            varchar(20)   NOT NULL DEFAULT 'MONTHLY'
                         CHECK (frequency IN ('DAILY', 'WEEKLY', 'MONTHLY')),
    auto_enabled         boolean       NOT NULL DEFAULT false,
    min_profit_threshold numeric(16,2) NOT NULL DEFAULT 0,
    min_cash_reserve     numeric(16,2) NOT NULL DEFAULT 0,
    basis                varchar(40)   NOT NULL DEFAULT 'REALIZED_NET_PROFIT',
    effective_date       date          NOT NULL DEFAULT CURRENT_DATE,
    created_by           uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at           timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, version)
);

CREATE TABLE IF NOT EXISTS finance.profit_allocations (
    id                uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id       uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    idempotency_key   varchar(120)  NOT NULL,
    allocation_date   date          NOT NULL DEFAULT CURRENT_DATE,
    period_from       date          NOT NULL,
    period_to         date          NOT NULL,
    period_label      varchar(60)   NOT NULL DEFAULT '',
    net_profit_amount numeric(16,2) NOT NULL CHECK (net_profit_amount > 0),
    status            varchar(20)   NOT NULL DEFAULT 'POSTED'
                      CHECK (status IN ('POSTED', 'REVERSED')),
    rule_version      integer       NOT NULL DEFAULT 1,
    rule_snapshot     jsonb         NOT NULL DEFAULT '{}'::jsonb,
    approved_by       uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    approved_by_name  varchar(120)  NOT NULL DEFAULT '',
    notes             text          NOT NULL DEFAULT '',
    reversed_at       timestamptz   NULL,
    created_at        timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, idempotency_key)
);

CREATE TABLE IF NOT EXISTS finance.profit_allocation_ledger (
    id            uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id   uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    allocation_id uuid          NULL REFERENCES finance.profit_allocations (id) ON DELETE SET NULL,
    category_id   uuid          NULL REFERENCES finance.profit_allocation_categories (id) ON DELETE SET NULL,
    category_code varchar(40)   NOT NULL,
    category_name varchar(100)  NOT NULL,
    entry_type    varchar(20)   NOT NULL CHECK (entry_type IN ('ALLOCATION', 'REVERSAL', 'WITHDRAWAL', 'ADJUSTMENT')),
    percentage    numeric(6,2)  NOT NULL DEFAULT 0,
    amount        numeric(16,2) NOT NULL,
    notes         text          NOT NULL DEFAULT '',
    created_by    uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at    timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_profit_ledger_merchant_cat_idx
    ON finance.profit_allocation_ledger (merchant_id, category_code, created_at DESC);

CREATE TABLE IF NOT EXISTS finance.profit_distributions (
    id              uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id     uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    recipient_name  varchar(120)  NOT NULL,
    ownership_pct   numeric(6,2)  NOT NULL DEFAULT 100 CHECK (ownership_pct > 0 AND ownership_pct <= 100),
    amount          numeric(16,2) NOT NULL CHECK (amount > 0),
    status          varchar(24)   NOT NULL DEFAULT 'PENDING_APPROVAL'
                    CHECK (status IN ('PENDING_APPROVAL', 'APPROVED', 'PAID', 'CANCELLED')),
    approved_by     uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    approved_name   varchar(120)  NOT NULL DEFAULT '',
    approved_at     timestamptz   NULL,
    paid_at         timestamptz   NULL,
    notes           text          NOT NULL DEFAULT '',
    created_by      uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at      timestamptz   NOT NULL DEFAULT now(),
    updated_at      timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_profit_distributions_merchant_idx
    ON finance.profit_distributions (merchant_id, created_at DESC);

ALTER TABLE finance.profit_allocations ADD COLUMN IF NOT EXISTS seller_store_id uuid NULL;
ALTER TABLE finance.profit_allocation_ledger ADD COLUMN IF NOT EXISTS seller_store_id uuid NULL;
CREATE INDEX IF NOT EXISTS finance_profit_allocations_store_period_idx
    ON finance.profit_allocations (merchant_id, seller_store_id, period_from, period_to);
CREATE INDEX IF NOT EXISTS finance_profit_ledger_store_cat_idx
    ON finance.profit_allocation_ledger (merchant_id, seller_store_id, category_code, created_at DESC);

-- ============================================================================
-- Asset Management (Current, Fixed, Intangible, Depreciation, Maintenance,
-- Transfers, Disposal, and Double-Entry Asset Journals)
-- ============================================================================

CREATE TABLE IF NOT EXISTS finance.assets (
    id                       uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id              uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id          uuid          NULL,
    asset_code               varchar(64)   NOT NULL,
    asset_class              varchar(24)   NOT NULL CHECK (asset_class IN ('CURRENT', 'FIXED', 'INTANGIBLE')),
    category                 varchar(64)   NOT NULL,
    name                     varchar(180)  NOT NULL,
    description              text          NOT NULL DEFAULT '',
    acquisition_date         date          NOT NULL DEFAULT CURRENT_DATE,
    purchase_cost            numeric(16,2) NOT NULL DEFAULT 0 CHECK (purchase_cost >= 0),
    acquisition_cost         numeric(16,2) NOT NULL DEFAULT 0 CHECK (acquisition_cost >= 0),
    useful_life_months       int           NOT NULL DEFAULT 0 CHECK (useful_life_months >= 0),
    residual_value           numeric(16,2) NOT NULL DEFAULT 0 CHECK (residual_value >= 0),
    depreciation_method      varchar(32)   NOT NULL DEFAULT 'STRAIGHT_LINE'
                             CHECK (depreciation_method IN ('STRAIGHT_LINE', 'DECLINING_BALANCE', 'DOUBLE_DECLINING', 'UNITS_OF_PRODUCTION', 'NONE')),
    depreciation_start_date  date          NULL,
    accumulated_depreciation numeric(16,2) NOT NULL DEFAULT 0 CHECK (accumulated_depreciation >= 0),
    net_book_value           numeric(16,2) NOT NULL DEFAULT 0,
    fair_value               numeric(16,2) NULL,
    location                 varchar(120)  NOT NULL DEFAULT '',
    department               varchar(120)  NOT NULL DEFAULT '',
    responsible_person       varchar(120)  NOT NULL DEFAULT '',
    condition                varchar(24)   NOT NULL DEFAULT 'GOOD'
                             CHECK (condition IN ('GOOD', 'FAIR', 'POOR', 'DAMAGED')),
    status                   varchar(24)   NOT NULL DEFAULT 'ACTIVE'
                             CHECK (status IN ('ACTIVE', 'INACTIVE', 'MAINTENANCE', 'DISPOSED')),
    warranty_expires_at      date          NULL,
    expiration_date          date          NULL,
    license_info             text          NOT NULL DEFAULT '',
    ownership_info           text          NOT NULL DEFAULT '',
    photo_url                text          NOT NULL DEFAULT '',
    document_url             text          NOT NULL DEFAULT '',
    created_by               uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at               timestamptz   NOT NULL DEFAULT now(),
    updated_at               timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, asset_code)
);

CREATE INDEX IF NOT EXISTS finance_assets_merchant_class_idx
    ON finance.assets (merchant_id, asset_class, status, created_at DESC);

CREATE TABLE IF NOT EXISTS finance.asset_depreciation_logs (
    id                  uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id         uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    asset_id            uuid          NOT NULL REFERENCES finance.assets (id) ON DELETE CASCADE,
    period_ym           varchar(7)    NOT NULL,
    depreciation_amount numeric(16,2) NOT NULL CHECK (depreciation_amount >= 0),
    accumulated_after   numeric(16,2) NOT NULL DEFAULT 0,
    nbv_after           numeric(16,2) NOT NULL DEFAULT 0,
    method              varchar(32)   NOT NULL,
    journal_ref         varchar(64)   NOT NULL DEFAULT '',
    created_by          uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at          timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (asset_id, period_ym)
);

CREATE INDEX IF NOT EXISTS finance_asset_depr_merchant_idx
    ON finance.asset_depreciation_logs (merchant_id, period_ym DESC, created_at DESC);

CREATE TABLE IF NOT EXISTS finance.asset_maintenances (
    id                    uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id           uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    asset_id              uuid          NOT NULL REFERENCES finance.assets (id) ON DELETE CASCADE,
    maintenance_type      varchar(24)   NOT NULL DEFAULT 'PREVENTIVE'
                          CHECK (maintenance_type IN ('PREVENTIVE', 'CORRECTIVE')),
    maintenance_date      date          NOT NULL DEFAULT CURRENT_DATE,
    next_maintenance_date date          NULL,
    cost                  numeric(16,2) NOT NULL DEFAULT 0 CHECK (cost >= 0),
    provider              varchar(160)  NOT NULL DEFAULT '',
    notes                 text          NOT NULL DEFAULT '',
    created_by            uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at            timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_asset_maint_merchant_idx
    ON finance.asset_maintenances (merchant_id, maintenance_date DESC);

CREATE TABLE IF NOT EXISTS finance.asset_transfers (
    id                  uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id         uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    asset_id            uuid          NOT NULL REFERENCES finance.assets (id) ON DELETE CASCADE,
    previous_location   varchar(120)  NOT NULL DEFAULT '',
    new_location        varchar(120)  NOT NULL DEFAULT '',
    previous_department varchar(120)  NOT NULL DEFAULT '',
    new_department      varchar(120)  NOT NULL DEFAULT '',
    previous_pic        varchar(120)  NOT NULL DEFAULT '',
    new_pic             varchar(120)  NOT NULL DEFAULT '',
    transfer_date       date          NOT NULL DEFAULT CURRENT_DATE,
    reason              text          NOT NULL DEFAULT '',
    approved_by         varchar(120)  NOT NULL DEFAULT '',
    created_by          uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at          timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_asset_transfers_merchant_idx
    ON finance.asset_transfers (merchant_id, transfer_date DESC);

CREATE TABLE IF NOT EXISTS finance.asset_disposals (
    id                       uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id              uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    asset_id                 uuid          NOT NULL REFERENCES finance.assets (id) ON DELETE CASCADE,
    disposal_type            varchar(24)   NOT NULL
                             CHECK (disposal_type IN ('SALE', 'WRITE_OFF', 'DONATION', 'RETIREMENT', 'LOSS')),
    disposal_date            date          NOT NULL DEFAULT CURRENT_DATE,
    original_cost            numeric(16,2) NOT NULL DEFAULT 0,
    accumulated_depreciation numeric(16,2) NOT NULL DEFAULT 0,
    net_book_value           numeric(16,2) NOT NULL DEFAULT 0,
    disposal_value           numeric(16,2) NOT NULL DEFAULT 0,
    gain_loss                numeric(16,2) NOT NULL DEFAULT 0,
    approval_status          varchar(24)   NOT NULL DEFAULT 'APPROVED'
                             CHECK (approval_status IN ('PENDING', 'APPROVED', 'REJECTED')),
    approved_by              varchar(120)  NOT NULL DEFAULT '',
    notes                    text          NOT NULL DEFAULT '',
    created_by               uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at               timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_asset_disposals_merchant_idx
    ON finance.asset_disposals (merchant_id, disposal_date DESC);

CREATE TABLE IF NOT EXISTS finance.asset_journal_entries (
    id             uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id    uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    journal_ref    varchar(64)   NOT NULL,
    entry_date     date          NOT NULL DEFAULT CURRENT_DATE,
    account_debit  varchar(120)  NOT NULL,
    account_credit varchar(120)  NOT NULL,
    amount         numeric(16,2) NOT NULL CHECK (amount >= 0),
    entity_type    varchar(40)   NOT NULL DEFAULT 'ASSET',
    entity_id      uuid          NULL,
    description    text          NOT NULL DEFAULT '',
    created_by     uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at     timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_asset_journals_merchant_idx
    ON finance.asset_journal_entries (merchant_id, entry_date DESC, created_at DESC);

-- ============================================================================
-- Liability Management (AP, Short-term, Long-term, Loans, Tax, Accrued,
-- Installments, Payments, and Double-Entry Liability Journals)
-- ============================================================================

CREATE TABLE IF NOT EXISTS finance.liabilities (
    id                 uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id        uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id    uuid          NULL,
    liability_code     varchar(64)   NOT NULL,
    liability_class    varchar(24)   NOT NULL CHECK (liability_class IN ('CURRENT', 'NON_CURRENT')),
    liability_type     varchar(24)   NOT NULL CHECK (liability_type IN ('AP', 'SHORT_TERM', 'LONG_TERM', 'LOAN', 'TAX', 'ACCRUED')),
    category           varchar(80)   NOT NULL,
    name               varchar(180)  NOT NULL,
    creditor_name      varchar(160)  NOT NULL DEFAULT '',
    invoice_number     varchar(80)   NOT NULL DEFAULT '',
    po_number          varchar(80)   NOT NULL DEFAULT '',
    grn_number         varchar(80)   NOT NULL DEFAULT '',
    contract_number    varchar(80)   NOT NULL DEFAULT '',
    issue_date         date          NOT NULL DEFAULT CURRENT_DATE,
    due_date           date          NOT NULL DEFAULT CURRENT_DATE,
    maturity_date      date          NULL,
    tax_period         varchar(32)   NOT NULL DEFAULT '',
    accrual_period     varchar(32)   NOT NULL DEFAULT '',
    original_amount    numeric(16,2) NOT NULL DEFAULT 0 CHECK (original_amount >= 0),
    paid_amount        numeric(16,2) NOT NULL DEFAULT 0 CHECK (paid_amount >= 0),
    outstanding_amount numeric(16,2) NOT NULL DEFAULT 0 CHECK (outstanding_amount >= 0),
    interest_rate      numeric(7,4)  NOT NULL DEFAULT 0 CHECK (interest_rate >= 0),
    interest_method    varchar(24)   NOT NULL DEFAULT 'NONE'
                       CHECK (interest_method IN ('FLAT', 'EFFECTIVE', 'ANNUITY', 'FIXED', 'NONE')),
    tenure_months      int           NOT NULL DEFAULT 0 CHECK (tenure_months >= 0),
    monthly_installment numeric(16,2) NOT NULL DEFAULT 0 CHECK (monthly_installment >= 0),
    payment_frequency  varchar(24)   NOT NULL DEFAULT 'MONTHLY',
    payment_terms      varchar(64)   NOT NULL DEFAULT '',
    priority           varchar(16)   NOT NULL DEFAULT 'MEDIUM'
                       CHECK (priority IN ('CRITICAL', 'HIGH', 'MEDIUM', 'LOW')),
    collateral_info    text          NOT NULL DEFAULT '',
    document_url       text          NOT NULL DEFAULT '',
    notes              text          NOT NULL DEFAULT '',
    status             varchar(24)   NOT NULL DEFAULT 'APPROVED'
                       CHECK (status IN ('DRAFT', 'PENDING_APPROVAL', 'APPROVED', 'PARTIALLY_PAID', 'PAID', 'OVERDUE', 'CANCELLED')),
    created_by         uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at         timestamptz   NOT NULL DEFAULT now(),
    updated_at         timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, liability_code)
);

CREATE INDEX IF NOT EXISTS finance_liabilities_merchant_idx
    ON finance.liabilities (merchant_id, liability_type, status, due_date);

CREATE UNIQUE INDEX IF NOT EXISTS finance_liabilities_dup_invoice_uidx
    ON finance.liabilities (merchant_id, LOWER(creditor_name), LOWER(invoice_number))
    WHERE invoice_number <> '' AND status <> 'CANCELLED';

CREATE TABLE IF NOT EXISTS finance.liability_installments (
    id                 uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id        uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    liability_id       uuid          NOT NULL REFERENCES finance.liabilities (id) ON DELETE CASCADE,
    installment_no     int           NOT NULL CHECK (installment_no > 0),
    due_date           date          NOT NULL,
    principal_amount   numeric(16,2) NOT NULL DEFAULT 0 CHECK (principal_amount >= 0),
    interest_amount    numeric(16,2) NOT NULL DEFAULT 0 CHECK (interest_amount >= 0),
    total_amount       numeric(16,2) NOT NULL DEFAULT 0 CHECK (total_amount >= 0),
    paid_amount        numeric(16,2) NOT NULL DEFAULT 0 CHECK (paid_amount >= 0),
    outstanding_amount numeric(16,2) NOT NULL DEFAULT 0 CHECK (outstanding_amount >= 0),
    status             varchar(24)   NOT NULL DEFAULT 'UNPAID'
                       CHECK (status IN ('UNPAID', 'PARTIALLY_PAID', 'PAID', 'OVERDUE')),
    paid_at            timestamptz   NULL,
    created_at         timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (liability_id, installment_no)
);

CREATE INDEX IF NOT EXISTS finance_liability_installments_due_idx
    ON finance.liability_installments (merchant_id, due_date, status);

CREATE TABLE IF NOT EXISTS finance.liability_payments (
    id               uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id      uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    liability_id     uuid          NOT NULL REFERENCES finance.liabilities (id) ON DELETE CASCADE,
    installment_id   uuid          NULL REFERENCES finance.liability_installments (id) ON DELETE SET NULL,
    idempotency_key  varchar(120)  NOT NULL,
    payment_date     date          NOT NULL DEFAULT CURRENT_DATE,
    payment_method   varchar(40)   NOT NULL DEFAULT 'BANK_TRANSFER',
    bank_account     varchar(120)  NOT NULL DEFAULT '',
    principal_paid   numeric(16,2) NOT NULL DEFAULT 0 CHECK (principal_paid >= 0),
    interest_paid    numeric(16,2) NOT NULL DEFAULT 0 CHECK (interest_paid >= 0),
    penalty_paid     numeric(16,2) NOT NULL DEFAULT 0 CHECK (penalty_paid >= 0),
    total_paid       numeric(16,2) NOT NULL DEFAULT 0 CHECK (total_paid > 0),
    reference_number varchar(80)   NOT NULL DEFAULT '',
    status           varchar(24)   NOT NULL DEFAULT 'PAID'
                     CHECK (status IN ('PENDING', 'APPROVED', 'PAID', 'REVERSED')),
    notes            text          NOT NULL DEFAULT '',
    created_by       uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at       timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, idempotency_key)
);

CREATE INDEX IF NOT EXISTS finance_liability_payments_merchant_idx
    ON finance.liability_payments (merchant_id, payment_date DESC, created_at DESC);

CREATE TABLE IF NOT EXISTS finance.liability_journal_entries (
    id             uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id    uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    journal_ref    varchar(64)   NOT NULL,
    entry_date     date          NOT NULL DEFAULT CURRENT_DATE,
    account_debit  varchar(120)  NOT NULL,
    account_credit varchar(120)  NOT NULL,
    amount         numeric(16,2) NOT NULL CHECK (amount >= 0),
    entity_type    varchar(40)   NOT NULL DEFAULT 'LIABILITY',
    entity_id      uuid          NULL,
    description    text          NOT NULL DEFAULT '',
    created_by     uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at     timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_liability_journals_merchant_idx
    ON finance.liability_journal_entries (merchant_id, entry_date DESC, created_at DESC);

-- ============================================================================
-- Cash Flow Management (Accounts, Inflow/Outflow/Transfer Transactions,
-- Budgets, and Bank Reconciliation)
-- ============================================================================

CREATE TABLE IF NOT EXISTS finance.cash_accounts (
    id               uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id      uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id  uuid          NULL,
    account_name     varchar(140)  NOT NULL,
    account_number   varchar(64)   NOT NULL DEFAULT '',
    bank_name        varchar(100)  NOT NULL DEFAULT '',
    account_type     varchar(32)   NOT NULL DEFAULT 'OPERATIONAL_BANK'
                     CHECK (account_type IN ('CASH_ON_HAND', 'MAIN_BANK', 'OPERATIONAL_BANK', 'SAVINGS', 'PETTY_CASH', 'PAYMENT_GATEWAY', 'MARKETPLACE_SETTLEMENT', 'OTHER')),
    opening_balance  numeric(16,2) NOT NULL DEFAULT 0,
    current_balance  numeric(16,2) NOT NULL DEFAULT 0,
    reserved_balance numeric(16,2) NOT NULL DEFAULT 0 CHECK (reserved_balance >= 0),
    currency         varchar(8)    NOT NULL DEFAULT 'IDR',
    is_active        boolean       NOT NULL DEFAULT true,
    created_by       uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at       timestamptz   NOT NULL DEFAULT now(),
    updated_at       timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_cash_accounts_merchant_idx
    ON finance.cash_accounts (merchant_id, is_active, created_at DESC);

CREATE TABLE IF NOT EXISTS finance.cash_transactions (
    id                     uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id            uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id        uuid          NULL,
    tx_code                varchar(64)   NOT NULL,
    idempotency_key        varchar(120)  NOT NULL,
    tx_date                date          NOT NULL DEFAULT CURRENT_DATE,
    direction              varchar(16)   NOT NULL CHECK (direction IN ('INFLOW', 'OUTFLOW', 'TRANSFER')),
    activity_type          varchar(24)   NOT NULL CHECK (activity_type IN ('OPERATING', 'INVESTING', 'FINANCING', 'INTERNAL_TRANSFER')),
    category               varchar(80)   NOT NULL,
    description            text          NOT NULL DEFAULT '',
    counterparty           varchar(140)  NOT NULL DEFAULT '',
    reference_number       varchar(80)   NOT NULL DEFAULT '',
    payment_method         varchar(40)   NOT NULL DEFAULT 'BANK_TRANSFER',
    account_id             uuid          NULL REFERENCES finance.cash_accounts (id) ON DELETE SET NULL,
    destination_account_id uuid          NULL REFERENCES finance.cash_accounts (id) ON DELETE SET NULL,
    amount                 numeric(16,2) NOT NULL CHECK (amount > 0),
    transfer_fee           numeric(16,2) NOT NULL DEFAULT 0 CHECK (transfer_fee >= 0),
    currency               varchar(8)    NOT NULL DEFAULT 'IDR',
    exchange_rate          numeric(14,6) NOT NULL DEFAULT 1,
    status                 varchar(20)   NOT NULL DEFAULT 'POSTED'
                           CHECK (status IN ('POSTED', 'SCHEDULED', 'REVERSED')),
    is_reconciled          boolean       NOT NULL DEFAULT false,
    reconciled_at          timestamptz   NULL,
    notes                  text          NOT NULL DEFAULT '',
    created_by             uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at             timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, tx_code),
    UNIQUE (merchant_id, idempotency_key)
);

CREATE INDEX IF NOT EXISTS finance_cash_tx_merchant_date_idx
    ON finance.cash_transactions (merchant_id, tx_date DESC, created_at DESC);

CREATE TABLE IF NOT EXISTS finance.cash_budgets (
    id              uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id     uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id uuid          NULL,
    period_ym       varchar(7)    NOT NULL,
    direction       varchar(16)   NOT NULL CHECK (direction IN ('INFLOW', 'OUTFLOW')),
    activity_type   varchar(24)   NOT NULL DEFAULT 'OPERATING',
    category        varchar(80)   NOT NULL,
    department      varchar(80)   NOT NULL DEFAULT 'General',
    planned_amount  numeric(16,2) NOT NULL CHECK (planned_amount >= 0),
    notes           text          NOT NULL DEFAULT '',
    created_by      uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at      timestamptz   NOT NULL DEFAULT now(),
    updated_at      timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_cash_budgets_merchant_idx
    ON finance.cash_budgets (merchant_id, period_ym DESC);

CREATE TABLE IF NOT EXISTS finance.cash_reconciliations (
    id                     uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id            uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    account_id             uuid          NOT NULL REFERENCES finance.cash_accounts (id) ON DELETE CASCADE,
    reconciliation_date    date          NOT NULL DEFAULT CURRENT_DATE,
    book_balance           numeric(16,2) NOT NULL DEFAULT 0,
    bank_statement_balance numeric(16,2) NOT NULL DEFAULT 0,
    difference             numeric(16,2) NOT NULL DEFAULT 0,
    matched_count          int           NOT NULL DEFAULT 0,
    unmatched_count        int           NOT NULL DEFAULT 0,
    status                 varchar(24)   NOT NULL DEFAULT 'CONFIRMED'
                           CHECK (status IN ('CONFIRMED', 'DISCREPANCY')),
    notes                  text          NOT NULL DEFAULT '',
    confirmed_by           varchar(120)  NOT NULL DEFAULT '',
    created_at             timestamptz   NOT NULL DEFAULT now()
);

ALTER TABLE finance.liability_payments
    ADD COLUMN IF NOT EXISTS cash_account_id uuid NULL REFERENCES finance.cash_accounts (id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS finance_cash_recon_merchant_idx
    ON finance.cash_reconciliations (merchant_id, reconciliation_date DESC);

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

CREATE TABLE IF NOT EXISTS finance.listing_price_updates (
    id                  uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id         uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    channel_account_id  uuid          NOT NULL,
    channel_variant_id  uuid          NOT NULL,
    master_variant_id   uuid          NULL,
    external_sku        varchar(120)  NOT NULL DEFAULT '',
    product_name        varchar(300)  NOT NULL DEFAULT '',
    variant_name        varchar(200)  NOT NULL DEFAULT '',
    old_price           numeric(16,2) NOT NULL DEFAULT 0,
    new_price           numeric(16,2) NOT NULL DEFAULT 0,
    created_at          timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_listing_price_updates_account_idx
    ON finance.listing_price_updates (merchant_id, channel_account_id, created_at DESC);

-- Dashboard & Finance HPP / Wallet performance indexes (0072)
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'insight' AND c.relname = 'product_cost' AND c.relkind = 'r'
    ) THEN
        EXECUTE 'CREATE INDEX IF NOT EXISTS insight_product_cost_merchant_variant_idx ON insight.product_cost (merchant_id, variant_id) WHERE variant_id IS NOT NULL AND cogs > 0';
    END IF;
    IF EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'procure' AND c.relname = 'purchase_order_items' AND c.relkind = 'r'
    ) THEN
        EXECUTE 'CREATE INDEX IF NOT EXISTS purchase_order_items_latest_cost_idx ON procure.purchase_order_items (merchant_id, variant_id, created_at DESC) WHERE unit_cost > 0';
    END IF;
    IF EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'finance' AND c.relname = 'wallet_transactions' AND c.relkind = 'r'
    ) THEN
        EXECUTE 'CREATE INDEX IF NOT EXISTS wallet_transactions_merchant_occurred_idx ON finance.wallet_transactions (merchant_id, occurred_at DESC) WHERE effective = true';
    END IF;
END $$;

DROP INDEX IF EXISTS inventory.orders_merchant_order_date_idx;
