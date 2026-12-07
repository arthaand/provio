-- PROViO Insight "Penjualan": analytics read completed orders from Unified Order
-- Management instead of uploaded Shopee exports. Tracks the last sync per merchant.
CREATE TABLE IF NOT EXISTS insight.sales_sync_state (
    merchant_id      uuid        PRIMARY KEY REFERENCES public.merchants (id) ON DELETE CASCADE,
    synced_at        timestamptz NOT NULL DEFAULT now(),
    orders           integer     NOT NULL DEFAULT 0,
    items            integer     NOT NULL DEFAULT 0,
    source_count     integer     NOT NULL DEFAULT 0,
    source_updated   timestamptz NULL
);
