-- Uji isolasi tenant pada skema 0001_init.
-- Dijalankan terhadap database yang sudah di-migrate. Seluruh perubahan di-ROLLBACK.
-- Setiap blok DO gagal (RAISE EXCEPTION) jika operasi lintas tenant ternyata diterima.
BEGIN;

INSERT INTO merchants (id, name) VALUES
  ('01970000-0000-7000-8000-00000000000a', 'Merchant A'),
  ('01970000-0000-7000-8000-00000000000b', 'Merchant B');

INSERT INTO integration_providers (id, code, name) VALUES
  ('01970000-0000-7000-8000-0000000000f1', 'SHOPEE', 'Shopee');

INSERT INTO integrations (id, merchant_id, provider_id) VALUES
  ('01970000-0000-7000-8000-0000000000a1', '01970000-0000-7000-8000-00000000000a',
   '01970000-0000-7000-8000-0000000000f1');

INSERT INTO integration_stores (id, merchant_id, integration_id, provider_id, external_store_id) VALUES
  ('01970000-0000-7000-8000-0000000000d1', '01970000-0000-7000-8000-00000000000a',
   '01970000-0000-7000-8000-0000000000a1', '01970000-0000-7000-8000-0000000000f1', 'shop-111');

INSERT INTO merchant_roles (id, merchant_id, code, name) VALUES
  ('01970000-0000-7000-8000-0000000000e1', '01970000-0000-7000-8000-00000000000a', 'OWNER', 'Owner'),
  ('01970000-0000-7000-8000-0000000000e2', '01970000-0000-7000-8000-00000000000b', 'OWNER', 'Owner');

-- 1. Integrasi milik A tidak boleh dirujuk oleh toko merchant B.
DO $$ BEGIN
  BEGIN
    INSERT INTO integration_stores (id, merchant_id, integration_id, provider_id, external_store_id)
    VALUES ('01970000-0000-7000-8000-0000000000d2', '01970000-0000-7000-8000-00000000000b',
            '01970000-0000-7000-8000-0000000000a1', '01970000-0000-7000-8000-0000000000f1', 'shop-222');
    RAISE EXCEPTION 'FAIL: cross-tenant integration_stores accepted';
  EXCEPTION WHEN foreign_key_violation THEN NULL;
  END;
END $$;

-- 2. Role milik merchant A tidak boleh dipakai oleh membership merchant B.
DO $$ BEGIN
  BEGIN
    INSERT INTO users (id, email, password_hash) VALUES
      ('01970000-0000-7000-8000-0000000000b1', 'x@example.test', 'hash');
    INSERT INTO merchant_users (id, merchant_id, user_id, role_id) VALUES
      ('01970000-0000-7000-8000-0000000000b2', '01970000-0000-7000-8000-00000000000b',
       '01970000-0000-7000-8000-0000000000b1', '01970000-0000-7000-8000-0000000000e1');
    RAISE EXCEPTION 'FAIL: cross-tenant merchant_users role accepted';
  EXCEPTION WHEN foreign_key_violation THEN NULL;
  END;
END $$;

-- 3. Kredensial hanya boleh menempel pada toko dengan merchant yang sama.
DO $$ BEGIN
  BEGIN
    INSERT INTO integration_credentials (id, merchant_id, integration_store_id,
                                         encrypted_payload, nonce, encryption_key_id, version)
    VALUES ('01970000-0000-7000-8000-0000000000c1', '01970000-0000-7000-8000-00000000000b',
            '01970000-0000-7000-8000-0000000000d1', '\x00', '\x00', 'k1', 1);
    RAISE EXCEPTION 'FAIL: cross-tenant credential accepted';
  EXCEPTION WHEN foreign_key_violation THEN NULL;
  END;
END $$;

-- 4. Nomor toko eksternal yang sama tidak boleh terhubung ke dua merchant.
DO $$ BEGIN
  BEGIN
    INSERT INTO integration_stores (id, merchant_id, integration_id, provider_id, external_store_id)
    SELECT '01970000-0000-7000-8000-0000000000d3', '01970000-0000-7000-8000-00000000000a',
           integration_id, provider_id, 'shop-111'
    FROM integration_stores WHERE id = '01970000-0000-7000-8000-0000000000d1';
    RAISE EXCEPTION 'FAIL: duplicate external_store_id accepted';
  EXCEPTION WHEN unique_violation THEN NULL;
  END;
END $$;

-- 5. Batas nilai: alokasi persen di atas 100 harus ditolak.
DO $$ BEGIN
  BEGIN
    INSERT INTO inventory_channels (id, merchant_id, provider_id, integration_store_id, channel_code)
    VALUES ('01970000-0000-7000-8000-0000000000c2', '01970000-0000-7000-8000-00000000000a',
            '01970000-0000-7000-8000-0000000000f1', '01970000-0000-7000-8000-0000000000d1', 'SHOPEE');
    INSERT INTO inventory_allocations (id, merchant_id, channel_id, internal_sku, mode, value)
    VALUES ('01970000-0000-7000-8000-0000000000c3', '01970000-0000-7000-8000-00000000000a',
            '01970000-0000-7000-8000-0000000000c2', 'SKU-1', 'PERCENT', 150);
    RAISE EXCEPTION 'FAIL: percent above 100 accepted';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
END $$;

DO $$ BEGIN RAISE NOTICE 'tenant isolation checks: all passed'; END $$;

ROLLBACK;
