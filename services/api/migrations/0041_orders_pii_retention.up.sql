-- 0041_orders_pii_retention.up.sql
-- Implements ISO/IEC 27001:2022 A.5.34 & A.8.11 and Indonesia UU No. 27/2022 (UU PDP)
-- data minimization & retention policy on marketplace orders after reconciliation (>90 days).

CREATE EXTENSION IF NOT EXISTS pgcrypto;

ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS pii_scrubbed_at timestamptz NULL;

CREATE INDEX IF NOT EXISTS orders_pii_retention_due_idx
    ON orders (order_date)
    WHERE pii_scrubbed_at IS NULL
      AND order_status IN ('COMPLETED', 'CANCELLED', 'RETURNED');
