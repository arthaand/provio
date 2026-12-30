-- 0077_orders_external_order_no.down.sql
UPDATE commerce.orders o
SET external_order_sn = o.external_order_no
FROM commerce.sales_channels sc
WHERE sc.id = o.sales_channel_id
  AND sc.code = 'SHOPIFY'
  AND o.external_order_no IS NOT NULL;

ALTER TABLE commerce.orders DROP COLUMN IF EXISTS external_order_no;
