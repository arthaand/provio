-- 0079_fix_store_marketplace_limit.up.sql
-- Since 0047 the trigger function read seller_stores.max_marketplace_integrations,
-- a column that does not exist (the column is max_marketplace_connections,
-- 0014). Every INSERT into commerce.channel_accounts with a seller_store_id
-- failed, so no new marketplace account could be connected.

CREATE OR REPLACE FUNCTION commerce.enforce_store_marketplace_limit()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    max_allowed integer;
    current_cnt integer;
BEGIN
    IF NEW.seller_store_id IS NULL THEN
        RETURN NEW;
    END IF;

    SELECT max_marketplace_connections INTO max_allowed
    FROM commerce.seller_stores
    WHERE id = NEW.seller_store_id AND seller_id = NEW.merchant_id;

    SELECT count(*) INTO current_cnt
    FROM commerce.channel_accounts
    WHERE seller_store_id = NEW.seller_store_id
      AND id <> COALESCE(NEW.id, '00000000-0000-0000-0000-000000000000'::uuid);

    IF max_allowed IS NOT NULL AND current_cnt >= max_allowed THEN
        RAISE EXCEPTION 'Store marketplace integration limit (%) exceeded for store %', max_allowed, NEW.seller_store_id
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;

-- Recreate the trigger so it calls the schema-qualified function.
DROP TRIGGER IF EXISTS channel_accounts_limit_trg ON commerce.channel_accounts;
CREATE TRIGGER channel_accounts_limit_trg
    BEFORE INSERT OR UPDATE OF seller_store_id ON commerce.channel_accounts
    FOR EACH ROW EXECUTE FUNCTION commerce.enforce_store_marketplace_limit();
