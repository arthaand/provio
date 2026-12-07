-- 0027 down: drops the warehouse; orders_detail goes with it (rebuilt by 0027 up).
DROP VIEW IF EXISTS insight.orders_detail;
DROP TABLE IF EXISTS insight.data_quality, insight.batch_watermarks, insight.batch_runs, insight.dim_products, insight.fact_order_lines;
DROP INDEX IF EXISTS insight.insight_product_cost_sentrix_uq;
ALTER TABLE insight.product_cost DROP COLUMN IF EXISTS source, DROP COLUMN IF EXISTS variant_id;
