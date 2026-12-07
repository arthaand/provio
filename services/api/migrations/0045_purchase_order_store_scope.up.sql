-- 0045_purchase_order_store_scope.up.sql
-- Allows Purchase Orders to be scoped to a specific Seller Store OR left NULL
-- ("Semua Store / tidak terkait store tertentu").

ALTER TABLE purchase_orders
    ADD COLUMN IF NOT EXISTS seller_store_id uuid REFERENCES seller_stores (id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS purchase_orders_store_idx
    ON purchase_orders (merchant_id, seller_store_id);
