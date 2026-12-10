-- 0056_purchase_order_reference.up.sql
-- The supplier's own order / invoice number of a purchase order, or a link to it.

ALTER TABLE procure.purchase_orders
    ADD COLUMN IF NOT EXISTS order_reference varchar(200);
