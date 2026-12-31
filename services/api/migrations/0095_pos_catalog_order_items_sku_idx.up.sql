-- 0095_pos_catalog_order_items_sku_idx.up.sql
-- Mini POS catalog looks up the latest deal price per SKU (commerce.order_items.internal_sku).
-- Without this index each lookup scanned the merchant's order items.
CREATE INDEX IF NOT EXISTS order_items_merchant_internal_sku_idx
    ON commerce.order_items (merchant_id, internal_sku, created_at DESC)
    WHERE deal_price > 0;
