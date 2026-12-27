-- 0072_dashboard_query_performance.up.sql
-- Eliminates 1.56M sequential scans on insight.product_cost & 1.48M sequential scans
-- on procure.purchase_order_items during /dashboard & /finance HPP resolution, adds
-- merchant+time index for wallet cash-flow aggregations, and drops remaining duplicate index.

CREATE INDEX IF NOT EXISTS insight_product_cost_merchant_variant_idx
    ON insight.product_cost (merchant_id, variant_id)
    WHERE variant_id IS NOT NULL AND cogs > 0;

CREATE INDEX IF NOT EXISTS purchase_order_items_latest_cost_idx
    ON procure.purchase_order_items (merchant_id, variant_id, created_at DESC)
    WHERE unit_cost > 0;

CREATE INDEX IF NOT EXISTS wallet_transactions_merchant_occurred_idx
    ON finance.wallet_transactions (merchant_id, occurred_at DESC)
    WHERE effective = true;

DROP INDEX IF EXISTS sentrix.orders_merchant_order_date_idx;

ANALYZE insight.product_cost;
ANALYZE procure.purchase_order_items;
ANALYZE sentrix.order_returns;
ANALYZE sentrix.order_items;
ANALYZE sentrix.orders;
ANALYZE sentrix.product_variants;
ANALYZE sentrix.inventory_balances;
