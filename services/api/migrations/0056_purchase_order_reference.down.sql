-- 0056_purchase_order_reference.down.sql
ALTER TABLE procure.purchase_orders DROP COLUMN IF EXISTS order_reference;
