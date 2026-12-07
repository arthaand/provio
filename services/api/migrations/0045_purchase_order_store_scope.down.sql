-- 0045_purchase_order_store_scope.down.sql
DROP INDEX IF EXISTS purchase_orders_store_idx;
ALTER TABLE purchase_orders DROP COLUMN IF EXISTS seller_store_id;
