-- 0084_order_items_order_created_idx.up.sql
-- Index previously created at API startup (cmd/api ensureInventorySyncHardening);
-- owned by migrations now (architecture review: no runtime DDL). The runtime
-- marketplace_fee_details_order_id_idx is not recreated: UNIQUE (order_id)
-- already indexes that column.
CREATE INDEX IF NOT EXISTS order_items_order_id_created_idx
    ON commerce.order_items (order_id, created_at);
