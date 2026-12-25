-- 0067: track Fulfilled by Shopee (Pengiriman Kilat / shopee_stock) separately from seller warehouse stock.
ALTER TABLE sentrix.channel_inventory_snapshots
    ADD COLUMN IF NOT EXISTS shopee_warehouse_qty integer NOT NULL DEFAULT 0;
