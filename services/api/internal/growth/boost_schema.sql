-- Product Boost (Naikkan Produk): settings per Shopee shop, the manual order of
-- its products and every boost sent. Idempotent.
CREATE TABLE IF NOT EXISTS growth.boost_settings (
    channel_account_id uuid        PRIMARY KEY REFERENCES inventory.channel_accounts (id) ON DELETE CASCADE,
    merchant_id        uuid        NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    mode               varchar(20) NOT NULL DEFAULT 'SMART_ROTATION' CHECK (mode IN ('BEST_SELLER', 'SMART_ROTATION', 'MANUAL')),
    enabled            boolean     NOT NULL DEFAULT false,
    start_hour         smallint    NOT NULL DEFAULT 8 CHECK (start_hour BETWEEN 0 AND 23), -- WIB
    end_hour           smallint    NOT NULL DEFAULT 22 CHECK (end_hour BETWEEN 0 AND 24),
    min_stock          integer     NOT NULL DEFAULT 1 CHECK (min_stock >= 0),
    skip_loss          boolean     NOT NULL DEFAULT true,
    rest_days          smallint    NOT NULL DEFAULT 3 CHECK (rest_days BETWEEN 1 AND 14),
    next_run_at        timestamptz NOT NULL DEFAULT now(),
    last_run_at        timestamptz NULL,
    last_error         varchar(300) NOT NULL DEFAULT '',
    updated_by         uuid        NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    updated_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_boost_settings_due_idx ON growth.boost_settings (next_run_at) WHERE enabled;

CREATE TABLE IF NOT EXISTS growth.boost_priorities (
    channel_account_id uuid     NOT NULL REFERENCES growth.boost_settings (channel_account_id) ON DELETE CASCADE,
    channel_product_id uuid     NOT NULL REFERENCES inventory.channel_products (id) ON DELETE CASCADE,
    position           smallint NOT NULL,
    PRIMARY KEY (channel_account_id, channel_product_id)
);

CREATE TABLE IF NOT EXISTS growth.boost_history (
    id                 uuid         PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id        uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    channel_account_id uuid         NOT NULL REFERENCES inventory.channel_accounts (id) ON DELETE CASCADE,
    channel_product_id uuid         NULL REFERENCES inventory.channel_products (id) ON DELETE SET NULL,
    external_item_id   bigint       NOT NULL,
    product_name       varchar(300) NOT NULL,
    mode               varchar(20)  NOT NULL,
    source             varchar(10)  NOT NULL CHECK (source IN ('AUTO', 'MANUAL')), -- worker, or a click
    score              numeric(12,2) NOT NULL DEFAULT 0,
    status             varchar(10)  NOT NULL CHECK (status IN ('BOOSTED', 'REFUSED')),
    reason             varchar(300) NOT NULL DEFAULT '',
    actor_user_id      uuid         NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at         timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_boost_history_account_idx ON growth.boost_history (channel_account_id, created_at DESC);
CREATE INDEX IF NOT EXISTS growth_boost_history_product_idx ON growth.boost_history (channel_product_id, status, created_at DESC);

-- Last tick of the worker, so the page can tell when none runs.
CREATE TABLE IF NOT EXISTS growth.boost_scheduler (
    id      boolean     PRIMARY KEY DEFAULT true CHECK (id),
    seen_at timestamptz NOT NULL
);
