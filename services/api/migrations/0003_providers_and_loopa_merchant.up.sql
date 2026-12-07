-- Seed provider tahap awal. ID tetap agar konsisten antar lingkungan.
INSERT INTO integration_providers (id, code, name) VALUES
  ('01970000-0000-7000-8000-000000000001', 'SHOPEE', 'Shopee'),
  ('01970000-0000-7000-8000-000000000002', 'LOOPA',  'Loopa Marketplace')
ON CONFLICT (code) DO NOTHING;

-- Loopa merchant ID wajib disimpan bersama pemetaan produk (lihat mapping.LoopaRef).
-- Tabel ini harus kosong saat kolom ditambahkan.
ALTER TABLE external_product_mappings
    ADD COLUMN loopa_merchant_id varchar(100) NOT NULL;
