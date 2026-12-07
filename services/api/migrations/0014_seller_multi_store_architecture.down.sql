-- 0014_seller_multi_store_architecture.down.sql
DROP TRIGGER IF EXISTS channel_accounts_limit_trg ON channel_accounts;
DROP FUNCTION IF EXISTS enforce_store_marketplace_limit();
DROP TABLE IF EXISTS seller_user_store_access;
ALTER TABLE profit_transactions DROP COLUMN IF EXISTS seller_store_id;
ALTER TABLE orders DROP COLUMN IF EXISTS seller_store_id;
ALTER TABLE inventory_ledger DROP COLUMN IF EXISTS seller_store_id;
ALTER TABLE inventory_balances DROP CONSTRAINT IF EXISTS inventory_balances_store_wh_var_uq;
ALTER TABLE inventory_balances DROP COLUMN IF EXISTS seller_store_id;
ALTER TABLE inventory_balances ADD CONSTRAINT inventory_balances_uq UNIQUE (merchant_id, warehouse_id, variant_id);
ALTER TABLE channel_accounts DROP COLUMN IF EXISTS seller_store_id;
DROP TABLE IF EXISTS seller_stores;
DROP VIEW IF EXISTS sellers;
