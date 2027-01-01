DROP INDEX IF EXISTS insight.fact_order_lines_customer_idx;
ALTER TABLE insight.fact_order_lines DROP COLUMN IF EXISTS payment_void;
ALTER TABLE insight.fact_order_lines DROP COLUMN IF EXISTS customer_key;
