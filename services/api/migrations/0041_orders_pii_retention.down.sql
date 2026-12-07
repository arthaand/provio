-- 0041_orders_pii_retention.down.sql

DROP INDEX IF EXISTS orders_pii_retention_due_idx;

ALTER TABLE orders
    DROP COLUMN IF EXISTS pii_scrubbed_at;
