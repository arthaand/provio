-- Promotion Engine: the Shopee promotions made here or read from Shopee. Idempotent.
CREATE TABLE IF NOT EXISTS growth.promotions (
    id                 uuid         PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id        uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    channel_account_id uuid         NOT NULL REFERENCES inventory.channel_accounts (id) ON DELETE CASCADE,
    kind               varchar(20)  NOT NULL CHECK (kind IN ('DISCOUNT', 'VOUCHER', 'BUNDLE', 'ADD_ON', 'TOP_PICKS', 'FOLLOW_PRIZE', 'FLASH_SALE')),
    external_id        bigint       NULL,
    name               varchar(150) NOT NULL DEFAULT '',
    starts_at          timestamptz  NULL, -- NULL: TOP_PICKS
    ends_at            timestamptz  NULL,
    -- SENDING: Shopee was asked, the answer is not in (a crash leaves it there).
    state              varchar(10)  NOT NULL CHECK (state IN ('SENDING', 'LIVE', 'ENDED', 'FAILED', 'UNKNOWN')),
    source             varchar(10)  NOT NULL CHECK (source IN ('PROVIO', 'SHOPEE')),
    plan               jsonb        NOT NULL DEFAULT '{}'::jsonb, -- PromoDraft
    quantity           integer      NOT NULL DEFAULT 0,
    used               integer      NOT NULL DEFAULT 0,
    problem            varchar(1000) NOT NULL DEFAULT '',
    created_by         uuid         NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at         timestamptz  NOT NULL DEFAULT now(),
    updated_at         timestamptz  NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS growth_promotions_external_uq ON growth.promotions (channel_account_id, kind, external_id) WHERE external_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS growth_promotions_account_idx ON growth.promotions (channel_account_id, created_at DESC);
