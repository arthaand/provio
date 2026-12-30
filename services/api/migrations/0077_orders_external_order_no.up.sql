-- 0077_orders_external_order_no.up.sql
-- external_order_sn must hold the platform's globally unique order ID (it is part
-- of the unique key (sales_channel_id, external_order_sn)). Channels whose
-- human-facing order number is only unique per shop (Shopify "#1001") keep that
-- number here for display.

ALTER TABLE commerce.orders
    ADD COLUMN IF NOT EXISTS external_order_no varchar(64);

COMMENT ON COLUMN commerce.orders.external_order_no IS
    'Nomor pesanan untuk ditampilkan (mis. Shopify #1001). Kunci unik tetap external_order_sn = ID global platform.';

-- Shopify orders written before this migration used the per-shop name as key.
UPDATE commerce.orders o
SET external_order_no = o.external_order_sn,
    external_order_sn = o.raw_payload ->> 'id'
FROM commerce.sales_channels sc
WHERE sc.id = o.sales_channel_id
  AND sc.code = 'SHOPIFY'
  AND o.external_order_no IS NULL
  AND COALESCE(o.raw_payload ->> 'id', '') ~ '^[0-9]+$'
  AND o.external_order_sn !~ '^[0-9]+$';
