-- The seller balance of each Shopee shop: every movement, to check each order's payout
-- against the money received. Filled by the order poll.
CREATE SCHEMA IF NOT EXISTS finance;
CREATE TABLE IF NOT EXISTS finance.wallet_transactions (
    id                 uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id        uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    channel_account_id uuid          NOT NULL REFERENCES commerce.channel_accounts (id) ON DELETE CASCADE,
    occurred_at        timestamptz   NOT NULL,
    seq                integer       NOT NULL, -- order within what Shopee returned, newest first
    category           varchar(20)   NOT NULL CHECK (category IN ('ORDER', 'ADJUSTMENT', 'ADS', 'AFFILIATE', 'WITHDRAWAL', 'OTHER')),
    type               varchar(60)   NOT NULL,
    tab                varchar(60)   NOT NULL DEFAULT '',
    status             varchar(20)   NOT NULL DEFAULT '',
    amount             numeric(16,2) NOT NULL, -- below zero: money out
    effective          boolean       NOT NULL, -- moves the balance (not failed, not a withdrawal's completion)
    balance_after      numeric(16,2) NOT NULL,
    order_sn           varchar(120)  NOT NULL DEFAULT '',
    refund_sn          varchar(120)  NOT NULL DEFAULT '',
    withdrawal_id      bigint        NULL,
    title              varchar(300)  NOT NULL DEFAULT '',
    reason             varchar(500)  NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS wallet_transactions_time_idx ON finance.wallet_transactions (channel_account_id, occurred_at DESC);
CREATE INDEX IF NOT EXISTS wallet_transactions_order_idx ON finance.wallet_transactions (merchant_id, order_sn) WHERE order_sn <> '';
CREATE TABLE IF NOT EXISTS finance.wallet_sync (
    channel_account_id uuid          PRIMARY KEY REFERENCES commerce.channel_accounts (id) ON DELETE CASCADE,
    merchant_id        uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    synced_from        timestamptz   NULL, -- every movement from here …
    synced_to          timestamptz   NULL, -- … to here is stored
    pending_income     numeric(16,2) NULL, -- held by Shopee until the orders are completed
    last_error         varchar(500)  NOT NULL DEFAULT '',
    updated_at         timestamptz   NOT NULL DEFAULT now()
);
