-- =============================================================================
-- 0014_seller_multi_store_architecture.up.sql
-- SENTRIX Seller -> Multi-Store -> Multi-Marketplace & Scoped RBAC Architecture
--
-- Aturan Bisnis Utama:
--   1. Entitas tingkat atas adalah SELLER (menggantikan terminologi merchant).
--   2. Satu Seller dapat memiliki banyak Store (seller_stores); setiap Store
--      memiliki identitas (id UUID), nama (store_name), dan kode unik (store_code).
--   3. Setiap Store dapat menghubungkan banyak Marketplace (channel_accounts).
--   4. Satu akun marketplace hanya boleh terhubung ke satu Store/Seller sesuai
--      aturan kepemilikan (UNIQUE sales_channel_id + account_identifier) dan
--      dibatasi oleh kuota integrasi per Store (trigger enforce_store_marketplace_limit).
--   5. Setiap Store memiliki laporan penjualan & profit sendiri (seller_store_id pada
--      orders & profit_transactions), dan Seller dapat melihat laporan gabungan seluruh Store.
--   6. User dapat diberikan akses ke seluruh Store (ALL_STORES) atau hanya Store
--      tertentu (SELECTED_STORES melalui seller_user_store_access).
--   7. Inventory dapat dikelola terpusat (CENTRALIZED: seller_store_id IS NULL) atau
--      berdasarkan Store & Warehouse (BY_STORE_WAREHOUSE: seller_store_id terisi).
-- =============================================================================

-- 1. Lengkapi tabel dasar organisasi Seller & ekspos view kanonik `sellers`
ALTER TABLE merchants
  ADD COLUMN IF NOT EXISTS seller_code varchar(50),
  ADD COLUMN IF NOT EXISTS default_inventory_mode varchar(30) NOT NULL DEFAULT 'CENTRALIZED'
      CHECK (default_inventory_mode IN ('CENTRALIZED', 'BY_STORE_WAREHOUSE')),
  ADD COLUMN IF NOT EXISTS max_stores integer NOT NULL DEFAULT 50 CHECK (max_stores > 0);

CREATE UNIQUE INDEX IF NOT EXISTS sellers_code_uq ON merchants (upper(seller_code)) WHERE seller_code IS NOT NULL;

CREATE OR REPLACE VIEW sellers AS
SELECT
    id,
    COALESCE(seller_code, 'SLR-' || upper(substr(id::text, 1, 8))) AS seller_code,
    name AS seller_name,
    status,
    default_inventory_mode,
    max_stores,
    created_at,
    updated_at
FROM merchants;

-- 2. Tabel `seller_stores` (Satu Seller -> Banyak Store dengan identitas, nama & kode unik)
CREATE TABLE IF NOT EXISTS seller_stores (
    id                           uuid PRIMARY KEY,
    seller_id                    uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    store_code                   varchar(50)  NOT NULL,
    store_name                   varchar(200) NOT NULL,
    description                  varchar(500),
    inventory_mode               varchar(30)  NOT NULL DEFAULT 'INHERIT_SELLER'
                                 CHECK (inventory_mode IN ('INHERIT_SELLER', 'CENTRALIZED', 'BY_STORE_WAREHOUSE')),
    default_warehouse_id         uuid,
    max_marketplace_connections  integer      NOT NULL DEFAULT 15 CHECK (max_marketplace_connections > 0),
    status                       varchar(20)  NOT NULL DEFAULT 'ACTIVE'
                                 CHECK (status IN ('ACTIVE', 'SUSPENDED', 'ARCHIVED')),
    created_at                   timestamptz  NOT NULL DEFAULT now(),
    updated_at                   timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT seller_stores_wh_fk
        FOREIGN KEY (default_warehouse_id, seller_id) REFERENCES warehouses (id, merchant_id) ON DELETE SET NULL,
    CONSTRAINT seller_stores_code_uq UNIQUE (seller_id, store_code),
    CONSTRAINT seller_stores_tenant_uq UNIQUE (id, seller_id)
);
CREATE INDEX IF NOT EXISTS seller_stores_seller_status_idx ON seller_stores (seller_id, status);

-- 3. Hubungkan `channel_accounts` ke `seller_stores` + Penegakan Kepemilikan & Batas Integrasi
ALTER TABLE channel_accounts
  ADD COLUMN IF NOT EXISTS seller_store_id uuid;

DO $$ BEGIN
    ALTER TABLE channel_accounts
      ADD CONSTRAINT channel_accounts_seller_store_fk
      FOREIGN KEY (seller_store_id, merchant_id) REFERENCES seller_stores (id, seller_id) ON DELETE CASCADE;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

-- Trigger: memastikan jumlah akun marketplace pada satu Store tidak melebihi batas integrasi Store tersebut
CREATE OR REPLACE FUNCTION enforce_store_marketplace_limit() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    max_allowed integer;
    current_cnt integer;
BEGIN
    IF NEW.seller_store_id IS NULL THEN
        RETURN NEW;
    END IF;

    SELECT max_marketplace_connections INTO max_allowed
    FROM seller_stores
    WHERE id = NEW.seller_store_id AND seller_id = NEW.merchant_id;

    SELECT count(*) INTO current_cnt
    FROM channel_accounts
    WHERE seller_store_id = NEW.seller_store_id
      AND id <> COALESCE(NEW.id, '00000000-0000-0000-0000-000000000000'::uuid);

    IF max_allowed IS NOT NULL AND current_cnt >= max_allowed THEN
        RAISE EXCEPTION 'Store marketplace integration limit (%) exceeded for store %', max_allowed, NEW.seller_store_id
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END
$$;

DROP TRIGGER IF EXISTS channel_accounts_limit_trg ON channel_accounts;
CREATE TRIGGER channel_accounts_limit_trg
    BEFORE INSERT OR UPDATE OF seller_store_id ON channel_accounts
    FOR EACH ROW EXECUTE FUNCTION enforce_store_marketplace_limit();

-- 4. Akses User ke Store Tertentu (Store-Scoped RBAC)
ALTER TABLE merchant_users
  ADD COLUMN IF NOT EXISTS store_access_scope varchar(25) NOT NULL DEFAULT 'ALL_STORES'
      CHECK (store_access_scope IN ('ALL_STORES', 'SELECTED_STORES'));

CREATE TABLE IF NOT EXISTS seller_user_store_access (
    id             uuid PRIMARY KEY,
    seller_id      uuid        NOT NULL,
    membership_id  uuid        NOT NULL REFERENCES merchant_users (id) ON DELETE CASCADE,
    store_id       uuid        NOT NULL,
    granted_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT seller_user_store_access_store_fk
        FOREIGN KEY (store_id, seller_id) REFERENCES seller_stores (id, seller_id) ON DELETE CASCADE,
    CONSTRAINT seller_user_store_access_uq UNIQUE (membership_id, store_id)
);
CREATE INDEX IF NOT EXISTS seller_user_store_access_member_idx ON seller_user_store_access (membership_id);

-- 5. Konfigurasi Inventory Terpusat vs Berdasarkan Store & Warehouse
--    Saat CENTRALIZED: seller_store_id bernilai NULL (satu pool stok bersama per gudang).
--    Saat BY_STORE_WAREHOUSE: seller_store_id berisi ID Store pemilik stok di gudang tersebut.
ALTER TABLE inventory_balances
  ADD COLUMN IF NOT EXISTS seller_store_id uuid;

DO $$ BEGIN
    ALTER TABLE inventory_balances
      ADD CONSTRAINT inventory_balances_seller_store_fk
      FOREIGN KEY (seller_store_id, merchant_id) REFERENCES seller_stores (id, seller_id) ON DELETE CASCADE;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

ALTER TABLE inventory_balances DROP CONSTRAINT IF EXISTS inventory_balances_uq;
ALTER TABLE inventory_balances
  ADD CONSTRAINT inventory_balances_store_wh_var_uq
  UNIQUE NULLS NOT DISTINCT (merchant_id, seller_store_id, warehouse_id, variant_id);

ALTER TABLE inventory_ledger
  ADD COLUMN IF NOT EXISTS seller_store_id uuid;

-- 6. Laporan Penjualan & Profit per Store maupun Gabungan Seluruh Store Seller
ALTER TABLE orders
  ADD COLUMN IF NOT EXISTS seller_store_id uuid;

DO $$ BEGIN
    ALTER TABLE orders
      ADD CONSTRAINT orders_seller_store_fk
      FOREIGN KEY (seller_store_id, merchant_id) REFERENCES seller_stores (id, seller_id) ON DELETE SET NULL;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;
CREATE INDEX IF NOT EXISTS orders_seller_store_date_idx ON orders (merchant_id, seller_store_id, order_date DESC);

ALTER TABLE profit_transactions
  ADD COLUMN IF NOT EXISTS seller_store_id uuid;

DO $$ BEGIN
    ALTER TABLE profit_transactions
      ADD CONSTRAINT profit_transactions_seller_store_fk
      FOREIGN KEY (seller_store_id, merchant_id) REFERENCES seller_stores (id, seller_id) ON DELETE SET NULL;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;
CREATE INDEX IF NOT EXISTS profit_transactions_seller_store_idx
    ON profit_transactions (merchant_id, seller_store_id, calculated_at DESC);
