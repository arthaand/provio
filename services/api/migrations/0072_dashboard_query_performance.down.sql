-- 0072_dashboard_query_performance.down.sql

DROP INDEX IF EXISTS insight.insight_product_cost_merchant_variant_idx;
DROP INDEX IF EXISTS procure.purchase_order_items_latest_cost_idx;
DROP INDEX IF EXISTS finance.wallet_transactions_merchant_occurred_idx;
