ALTER TABLE external_product_mappings DROP COLUMN IF EXISTS loopa_merchant_id;
DELETE FROM integration_providers WHERE code IN ('SHOPEE', 'LOOPA');
