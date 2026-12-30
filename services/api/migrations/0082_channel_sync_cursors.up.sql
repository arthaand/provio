-- 0082_channel_sync_cursors.up.sql
-- Per-account checkpoints for incremental polling (orders, catalog). Shopee
-- keeps its own cursor for now; TikTok Shop and Shopify use this table.

CREATE TABLE IF NOT EXISTS commerce.channel_sync_cursors (
    channel_account_id uuid        NOT NULL,
    merchant_id        uuid        NOT NULL,
    stream             varchar(40) NOT NULL,          -- e.g. ORDERS, CATALOG
    cursor_at          timestamptz,                   -- last update_time fully processed
    cursor_token       varchar(500),                  -- page token / opaque checkpoint
    last_error         text,
    updated_at         timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (channel_account_id, stream),
    CONSTRAINT channel_sync_cursors_account_fk
        FOREIGN KEY (channel_account_id, merchant_id)
        REFERENCES commerce.channel_accounts (id, merchant_id) ON DELETE CASCADE
);
