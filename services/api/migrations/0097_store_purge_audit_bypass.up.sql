-- 0097_store_purge_audit_bypass.up.sql
-- Store deletion (Owner + password) also removes the store's ads audit entries. The append-only guard on
-- growth.ads_audit_logs now lets DELETE through only when the deleting transaction itself sets
-- PROVIO.allow_store_purge = 'on' (SET LOCAL / set_config(..., true)). UPDATE and TRUNCATE stay forbidden.
-- (inventory.inventory_ledger already has the equivalent PROVIO.allow_ledger_purge switch.)
CREATE OR REPLACE FUNCTION growth.prevent_ads_audit_logs_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'DELETE' AND current_setting('PROVIO.allow_store_purge', true) = 'on' THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'growth.ads_audit_logs bersifat append-only: operasi % dilarang', TG_OP
        USING ERRCODE = '55000';
END;
$$;
