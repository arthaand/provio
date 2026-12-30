-- PROViO subscription & payment schema: plans, merchant subscriptions and
-- payment transactions (Midtrans). Idempotent; applied at API startup after the
-- backoffice schema.
CREATE SCHEMA IF NOT EXISTS subscribe;

-- Move tables created by earlier versions in the backoffice schema. SET SCHEMA
-- keeps data, constraints, foreign keys and indexes.
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['plans', 'subscriptions', 'transactions'] LOOP
        IF to_regclass('backoffice.' || t) IS NOT NULL AND to_regclass('subscribe.' || t) IS NULL THEN
            EXECUTE format('ALTER TABLE backoffice.%I SET SCHEMA subscribe', t);
        END IF;
    END LOOP;
    IF to_regclass('subscribe.backoffice_transactions_created_idx') IS NOT NULL THEN
        ALTER INDEX subscribe.backoffice_transactions_created_idx RENAME TO subscribe_transactions_created_idx;
    END IF;
    IF to_regclass('subscribe.backoffice_transactions_merchant_idx') IS NOT NULL THEN
        ALTER INDEX subscribe.backoffice_transactions_merchant_idx RENAME TO subscribe_transactions_merchant_idx;
    END IF;
    IF to_regclass('subscribe.backoffice_transactions_pending_idx') IS NOT NULL THEN
        ALTER INDEX subscribe.backoffice_transactions_pending_idx RENAME TO subscribe_transactions_pending_idx;
    END IF;
END $$;

-- ---------------------------------------------------------------- Plans & subscriptions
CREATE TABLE IF NOT EXISTS subscribe.plans (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code           varchar(50)  NOT NULL UNIQUE,
    name           varchar(100) NOT NULL,
    description    text         NOT NULL DEFAULT '',
    price_monthly  bigint       NOT NULL DEFAULT 0 CHECK (price_monthly >= 0),
    price_yearly   bigint       NOT NULL DEFAULT 0 CHECK (price_yearly >= 0),
    max_users      integer      NOT NULL DEFAULT 0 CHECK (max_users >= 0),   -- 0 = unlimited
    max_stores     integer      NOT NULL DEFAULT 0 CHECK (max_stores >= 0),  -- 0 = unlimited
    modules        text[]       NOT NULL DEFAULT '{}',
    is_active      boolean      NOT NULL DEFAULT true,
    sort_order     integer      NOT NULL DEFAULT 0,
    created_at     timestamptz  NOT NULL DEFAULT now(),
    updated_at     timestamptz  NOT NULL DEFAULT now()
);

-- One current subscription per merchant (history lives in transactions).
CREATE TABLE IF NOT EXISTS subscribe.subscriptions (
    merchant_id     uuid PRIMARY KEY REFERENCES identity.merchants (id) ON DELETE CASCADE,
    plan_id         uuid        NOT NULL REFERENCES subscribe.plans (id),
    billing_period  varchar(10) NOT NULL DEFAULT 'MONTHLY' CHECK (billing_period IN ('MONTHLY', 'YEARLY')),
    status          varchar(20) NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('TRIAL', 'ACTIVE', 'EXPIRED', 'CANCELLED')),
    started_at      timestamptz NOT NULL DEFAULT now(),
    expires_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS subscribe.transactions (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_no         varchar(40)  NOT NULL UNIQUE,
    merchant_id        uuid         REFERENCES identity.merchants (id) ON DELETE SET NULL,
    plan_id            uuid         REFERENCES subscribe.plans (id) ON DELETE SET NULL,
    type               varchar(20)  NOT NULL DEFAULT 'SUBSCRIPTION' CHECK (type IN ('SUBSCRIPTION', 'RENEWAL', 'UPGRADE', 'TOPUP', 'REFUND')),
    description        text         NOT NULL DEFAULT '',
    amount             bigint       NOT NULL CHECK (amount >= 0),
    payment_provider   varchar(40)  NOT NULL DEFAULT 'MANUAL',
    payment_reference  varchar(120) NOT NULL DEFAULT '',
    status             varchar(20)  NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'PAID', 'FAILED', 'REFUNDED', 'CANCELLED')),
    paid_at            timestamptz,
    created_by         uuid,
    created_at         timestamptz  NOT NULL DEFAULT now(),
    updated_at         timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS subscribe_transactions_created_idx ON subscribe.transactions (created_at DESC);
CREATE INDEX IF NOT EXISTS subscribe_transactions_merchant_idx ON subscribe.transactions (merchant_id);


-- ---------------------------------------------------------------- Seed data
INSERT INTO subscribe.plans (code, name, description, price_monthly, price_yearly, max_users, max_stores, modules, sort_order) VALUES
    ('STARTER', 'Starter', 'Untuk seller yang baru memulai omnichannel', 395000, 2990000, 3, 2, ARRAY['PROVIO','COMMERCE','PROCURE','GROWTH','FINANCE'], 1),
    ('GROWTH', 'Growth', 'Untuk bisnis yang sedang berkembang', 595000, 7990000, 10, 5, ARRAY['PROVIO','COMMERCE','PROCURE','INSIGHT','GROWTH','FINANCE'], 2)
ON CONFLICT (code) DO NOTHING;

-- ---------------------------------------------------------------- Midtrans checkout
-- A self-service checkout stores what it buys on the invoice, so the
-- subscription can be activated when Midtrans reports the payment.
ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS billing_period varchar(10);
ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS months integer;
ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS snap_token varchar(120) NOT NULL DEFAULT '';
ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS snap_redirect_url text NOT NULL DEFAULT '';
ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS gateway_status varchar(40) NOT NULL DEFAULT '';
ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS payment_method varchar(60) NOT NULL DEFAULT '';
ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS applied_at timestamptz;  -- subscription activated from this payment
ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS created_by_user uuid;
CREATE INDEX IF NOT EXISTS subscribe_transactions_pending_idx ON subscribe.transactions (merchant_id, status) WHERE status = 'PENDING';

-- ---------------------------------------------------------------- Token top-up
-- Prepaid tokens per merchant (like provio-etl quota): packages are bought
-- through Midtrans, the wallet holds the balance, and the ledger records
-- every credit and debit with the balance after it.
CREATE TABLE IF NOT EXISTS subscribe.token_packages (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code        varchar(50)  NOT NULL UNIQUE,
    name        varchar(100) NOT NULL,
    description text         NOT NULL DEFAULT '',
    tokens      bigint       NOT NULL CHECK (tokens > 0),
    bonus       bigint       NOT NULL DEFAULT 0 CHECK (bonus >= 0),
    price       bigint       NOT NULL CHECK (price >= 0),
    is_active   boolean      NOT NULL DEFAULT true,
    sort_order  integer      NOT NULL DEFAULT 0,
    created_at  timestamptz  NOT NULL DEFAULT now(),
    updated_at  timestamptz  NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS subscribe.token_wallets (
    merchant_id uuid PRIMARY KEY REFERENCES identity.merchants (id) ON DELETE CASCADE,
    balance     bigint      NOT NULL DEFAULT 0 CHECK (balance >= 0),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS subscribe.token_ledger (
    id            bigserial PRIMARY KEY,
    merchant_id   uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    delta         bigint       NOT NULL CHECK (delta <> 0),
    balance_after bigint       NOT NULL CHECK (balance_after >= 0),
    activity      varchar(40)  NOT NULL,  -- TOPUP | USAGE:<feature> | ADJUSTMENT | REFUND
    reference     varchar(120) NOT NULL DEFAULT '',
    notes         text         NOT NULL DEFAULT '',
    created_by    varchar(320) NOT NULL DEFAULT '',
    created_at    timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS subscribe_token_ledger_merchant_idx ON subscribe.token_ledger (merchant_id, created_at DESC);

ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS token_package_id uuid REFERENCES subscribe.token_packages (id) ON DELETE SET NULL;
ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS tokens bigint;  -- tokens credited when this invoice is paid

-- Package codes read "PESANAN_*" (order quota). Rename seeded rows created
-- with the old TOKEN_* codes before the seed below, so nothing is duplicated.
UPDATE subscribe.token_packages t SET code = 'PESANAN_' || substr(t.code, 7), updated_at = now()
WHERE t.code IN ('TOKEN_10K', 'TOKEN_50K', 'TOKEN_100K')
  AND NOT EXISTS (SELECT 1 FROM subscribe.token_packages x WHERE x.code = 'PESANAN_' || substr(t.code, 7));

INSERT INTO subscribe.token_packages (code, name, description, tokens, bonus, price, sort_order) VALUES
    ('PESANAN_10K', 'Paket Starter', 'Kuota 10.000 pesanan untuk pemakaian ringan', 10000, 0, 99000, 1),
    ('PESANAN_50K', 'Paket Growth', 'Kuota 50.000 pesanan', 50000, 0, 295000, 2),
    ('PESANAN_100K', 'Paket Scale', 'Kuota 100.000 pesanan', 100000, 0, 395000, 3)
ON CONFLICT (code) DO NOTHING;

-- Wording: token packages are sold as "kuota pesanan" (order quota). Rename
-- the seeded descriptions once; admin-edited descriptions are left alone.
UPDATE subscribe.token_packages SET description = 'Kuota ' || replace(description, ' token', ' pesanan'), updated_at = now()
WHERE code IN ('PESANAN_10K', 'PESANAN_50K', 'PESANAN_100K')
  AND description IN ('10.000 token untuk pemakaian ringan', '50.000 token, hemat 20%', '100.000 token, hemat 30%');

-- ---------------------------------------------------------------- Free plan
-- Default plan for new sellers: Rp 0, 1 user, 1 store, Commerce + Inventory
-- (PROVIO) + Finance. It never expires (expires_at far in the future).
INSERT INTO subscribe.plans (code, name, description, price_monthly, price_yearly, max_users, max_stores, modules, sort_order)
VALUES ('FREE', 'Free', 'Gratis untuk mulai berjualan: 1 user, 1 toko', 0, 0, 1, 1, ARRAY['PROVIO','COMMERCE','FINANCE'], 0)
ON CONFLICT (code) DO NOTHING;

-- Every merchant created from now on starts on FREE, whatever path created it
-- (registration, Google sign-in, PROVIOctl). Existing merchants are not
-- touched: they keep their current plan, or no plan (= unrestricted).
CREATE OR REPLACE FUNCTION subscribe.assign_free_plan() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO subscribe.subscriptions (merchant_id, plan_id, billing_period, status, started_at, expires_at)
    SELECT NEW.id, p.id, 'MONTHLY', 'ACTIVE', now(), now() + interval '100 years'
    FROM subscribe.plans p WHERE p.code = 'FREE' AND p.is_active
    ON CONFLICT (merchant_id) DO NOTHING;
    RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS merchants_assign_free_plan ON identity.merchants;
CREATE TRIGGER merchants_assign_free_plan AFTER INSERT ON identity.merchants
    FOR EACH ROW EXECUTE FUNCTION subscribe.assign_free_plan();

-- ---------------------------------------------------------------- Monthly order limit
-- 0 = unlimited. FREE allows 2.000 orders per calendar month.
ALTER TABLE subscribe.plans ADD COLUMN IF NOT EXISTS max_orders_monthly integer NOT NULL DEFAULT 0 CHECK (max_orders_monthly >= 0);
UPDATE subscribe.plans SET max_orders_monthly = 2000, description = 'Gratis untuk mulai berjualan: 1 user, 1 toko, 2.000 pesanan/bulan', updated_at = now()
WHERE code = 'FREE' AND max_orders_monthly = 0 AND description IN ('Gratis untuk mulai berjualan: 1 user, 1 toko', 'Gratis selamanya untuk mulai berjualan: 1 user, 1 toko');
-- STARTER allows 10.000 orders per month. Only a never-edited seed row is
-- touched, so a limit changed later in the backoffice is never overwritten.
UPDATE subscribe.plans SET max_orders_monthly = 10000, updated_at = now()
WHERE code = 'STARTER' AND max_orders_monthly = 0 AND updated_at = created_at;
-- GROWTH allows 30.000 orders per month (never-edited seed rows only).
UPDATE subscribe.plans SET max_orders_monthly = 20000, updated_at = now()
WHERE code = 'GROWTH' AND max_orders_monthly = 0 AND updated_at = created_at;

-- ---------------------------------------------------------------- Billing periods: 1, 3, 6, 12 months
-- price_quarterly / price_semiannual: 0 means "monthly price x months" (no
-- discount); set a value to offer a discount. YEARLY keeps price_yearly.
ALTER TABLE subscribe.plans ADD COLUMN IF NOT EXISTS price_quarterly bigint NOT NULL DEFAULT 0 CHECK (price_quarterly >= 0);
ALTER TABLE subscribe.plans ADD COLUMN IF NOT EXISTS price_semiannual bigint NOT NULL DEFAULT 0 CHECK (price_semiannual >= 0);

DO $$
DECLARE c text;
BEGIN
    -- Replace the old MONTHLY/YEARLY check (its name predates the schema move).
    FOR c IN SELECT conname FROM pg_constraint
             WHERE conrelid = 'subscribe.subscriptions'::regclass AND contype = 'c'
               AND pg_get_constraintdef(oid) LIKE '%billing_period%' AND conname <> 'subscriptions_billing_period_4_check'
    LOOP
        EXECUTE format('ALTER TABLE subscribe.subscriptions DROP CONSTRAINT %I', c);
    END LOOP;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'subscriptions_billing_period_4_check') THEN
        ALTER TABLE subscribe.subscriptions ADD CONSTRAINT subscriptions_billing_period_4_check
            CHECK (billing_period IN ('MONTHLY', 'QUARTERLY', 'SEMIANNUAL', 'YEARLY'));
    END IF;
END $$;


-- ---------------------------------------------------------------- Data retention per plan
-- retention_months: how long a merchant's history (completed/cancelled
-- orders, stock movements, sync logs, ...) is kept. 0 = forever. Defaults
-- (FREE 2, STARTER 12, GROWTH 24) are set only when the column is created, so
-- a value changed later in the backoffice is never overwritten.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = 'subscribe' AND table_name = 'plans' AND column_name = 'retention_months') THEN
        ALTER TABLE subscribe.plans ADD COLUMN retention_months integer NOT NULL DEFAULT 0 CHECK (retention_months >= 0);
        UPDATE subscribe.plans SET retention_months = CASE code WHEN 'FREE' THEN 2 WHEN 'STARTER' THEN 12 WHEN 'GROWTH' THEN 24 ELSE 0 END;
    END IF;
END $$;

-- One row per merchant per retention run (dry-run or applied), for the backoffice.
CREATE TABLE IF NOT EXISTS subscribe.retention_runs (
    id            bigserial PRIMARY KEY,
    merchant_id   uuid         REFERENCES identity.merchants (id) ON DELETE SET NULL,
    merchant_name varchar(200) NOT NULL DEFAULT '',
    plan_code     varchar(50)  NOT NULL DEFAULT '',
    cutoff        timestamptz  NOT NULL,
    dry_run       boolean      NOT NULL,
    counts        jsonb        NOT NULL DEFAULT '{}',
    error         text         NOT NULL DEFAULT '',
    ran_at        timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS subscribe_retention_runs_ran_idx ON subscribe.retention_runs (ran_at DESC);

-- Migrate legacy 'SENTRIX' module code to 'PROVIO' (Inventory) idempotently on startup.
UPDATE subscribe.plans
SET modules = array_replace(modules, 'SENTRIX', 'PROVIO'), updated_at = now()
WHERE 'SENTRIX' = ANY(modules);

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'identity' AND table_name = 'merchant_users' AND column_name = 'allowed_modules'
    ) THEN
        UPDATE identity.merchant_users
        SET allowed_modules = array_replace(allowed_modules, 'SENTRIX', 'PROVIO')
        WHERE 'SENTRIX' = ANY(allowed_modules);
    END IF;
END $$;
