-- Membatalkan 0007. Ledger dihapus sebagai purge yang disengaja.
SET LOCAL sentrix.allow_ledger_purge = 'on';
DELETE FROM inventory_snapshots WHERE source = 'LEDGER';
ALTER TABLE inventory_snapshots DROP CONSTRAINT inventory_snapshots_source_check;
ALTER TABLE inventory_snapshots ADD CONSTRAINT inventory_snapshots_source_check
    CHECK (source IN ('LOOPA_API', 'MANUAL', 'RECONCILIATION'));
DROP TABLE IF EXISTS stock_reservations;
DROP TRIGGER IF EXISTS inventory_ledger_no_truncate ON inventory_ledger;
DROP TRIGGER IF EXISTS inventory_ledger_no_update_delete ON inventory_ledger;
DROP TABLE IF EXISTS inventory_ledger;
DROP FUNCTION IF EXISTS inventory_ledger_append_only();
DROP TABLE IF EXISTS inventory_balances;
DROP TABLE IF EXISTS product_variants;
DROP TABLE IF EXISTS products;
DROP TABLE IF EXISTS warehouses;
