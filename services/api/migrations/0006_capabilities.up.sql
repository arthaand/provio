-- Status kemampuan provider sesuai hasil verifikasi saat ini.
-- SUPPORTED hanya jika kontrak diverifikasi dari sumber resmi/kode pemilik API:
--   SHOPEE.STOCK_UPDATE : dokumen resmi v2.product.update_stock (diberikan pemilik proyek)
--   LOOPA.STOCK_READ    : kode loopa/services/catalog-service (GET /api/v1/inventory/stock/{sku_id})
-- Sisanya VERIFICATION_REQUIRED dan tidak boleh ditampilkan sebagai fitur aktif.
INSERT INTO integration_capabilities (id, provider_id, capability_code, status, verified_at)
SELECT v.id::uuid, p.id, v.code, v.status, CASE WHEN v.status = 'SUPPORTED' THEN now() END
FROM (VALUES
  ('01970000-0000-7000-8000-000000000101', 'SHOPEE', 'STOCK_UPDATE',         'SUPPORTED'),
  ('01970000-0000-7000-8000-000000000102', 'SHOPEE', 'OAUTH',                'VERIFICATION_REQUIRED'),
  ('01970000-0000-7000-8000-000000000103', 'SHOPEE', 'PRODUCT_LIST',         'VERIFICATION_REQUIRED'),
  ('01970000-0000-7000-8000-000000000104', 'SHOPEE', 'STOCK_READ',           'VERIFICATION_REQUIRED'),
  ('01970000-0000-7000-8000-000000000105', 'SHOPEE', 'PROMOTION_STOCK_READ', 'VERIFICATION_REQUIRED'),
  ('01970000-0000-7000-8000-000000000106', 'SHOPEE', 'WEBHOOK',              'VERIFICATION_REQUIRED'),
  ('01970000-0000-7000-8000-000000000201', 'LOOPA',  'STOCK_READ',           'SUPPORTED'),
  ('01970000-0000-7000-8000-000000000202', 'LOOPA',  'STOCK_RESERVATION',    'VERIFICATION_REQUIRED'),
  ('01970000-0000-7000-8000-000000000203', 'LOOPA',  'ORDER_EVENTS',         'VERIFICATION_REQUIRED')
) AS v(id, provider, code, status)
JOIN integration_providers p ON p.code = v.provider
ON CONFLICT (provider_id, capability_code) DO NOTHING;
