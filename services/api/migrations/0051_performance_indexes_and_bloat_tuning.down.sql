-- 0051_performance_indexes_and_bloat_tuning.down.sql

ALTER TABLE PROVIO.sync_job_items RESET (
    autovacuum_vacuum_scale_factor,
    autovacuum_analyze_scale_factor,
    autovacuum_vacuum_cost_limit
);

CREATE INDEX IF NOT EXISTS orders_merchant_order_date_idx
    ON PROVIO.orders (merchant_id, order_date DESC);

DROP INDEX IF EXISTS PROVIO.orders_merchant_store_id_idx;
DROP INDEX IF EXISTS insight.insight_fol_merchant_store_created_idx;
DROP INDEX IF EXISTS growth.growth_approval_history_req_idx;
DROP INDEX IF EXISTS PROVIO.channel_product_variants_merchant_prod_idx;
DROP INDEX IF EXISTS PROVIO.channel_product_variants_merchant_master_idx;
DROP INDEX IF EXISTS PROVIO.channel_products_merchant_master_prod_idx;
DROP INDEX IF EXISTS PROVIO.channel_sku_mappings_merchant_variant_idx;
DROP INDEX IF EXISTS PROVIO.channel_product_mappings_merchant_variant_idx;
DROP INDEX IF EXISTS PROVIO.order_items_merchant_variant_idx;
DROP INDEX IF EXISTS PROVIO.inventory_balances_merchant_variant_idx;
DROP INDEX IF EXISTS PROVIO.product_variants_merchant_product_idx;
DROP INDEX IF EXISTS procure.purchase_order_items_merchant_variant_idx;
