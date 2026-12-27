-- 0073_rename_sentrix_schema_to_inventory.up.sql
-- Idempotently renames PostgreSQL schema "sentrix" to "inventory", updates database
-- search_path, and refreshes PL/pgSQL trigger functions under schema "inventory".

DO $$
DECLARE
    rec record;
    rem_cnt integer;
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended('schema:domain_schemas', 0));

    IF EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = 'sentrix')
       AND NOT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = 'inventory') THEN
        ALTER SCHEMA sentrix RENAME TO inventory;
    ELSIF EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = 'sentrix')
          AND EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = 'inventory') THEN
        -- Move non-partition tables & partitioned parents first
        FOR rec IN
            SELECT c.relname
            FROM pg_class c
            JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'sentrix'
              AND c.relkind IN ('r', 'p')
              AND NOT c.relispartition
        LOOP
            IF to_regclass('inventory.' || quote_ident(rec.relname)) IS NULL THEN
                EXECUTE format('ALTER TABLE sentrix.%I SET SCHEMA inventory', rec.relname);
            END IF;
        END LOOP;

        -- Move child partitions
        FOR rec IN
            SELECT c.relname
            FROM pg_class c
            JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'sentrix'
              AND c.relkind IN ('r', 'p')
              AND c.relispartition
        LOOP
            IF to_regclass('inventory.' || quote_ident(rec.relname)) IS NULL THEN
                EXECUTE format('ALTER TABLE sentrix.%I SET SCHEMA inventory', rec.relname);
            END IF;
        END LOOP;

        -- Move views & materialized views
        FOR rec IN
            SELECT c.relname, c.relkind
            FROM pg_class c
            JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'sentrix'
              AND c.relkind IN ('v', 'm')
        LOOP
            IF to_regclass('inventory.' || quote_ident(rec.relname)) IS NULL THEN
                IF rec.relkind = 'm' THEN
                    EXECUTE format('ALTER MATERIALIZED VIEW sentrix.%I SET SCHEMA inventory', rec.relname);
                ELSE
                    EXECUTE format('ALTER VIEW sentrix.%I SET SCHEMA inventory', rec.relname);
                END IF;
            END IF;
        END LOOP;

        -- Move standalone sequences
        FOR rec IN
            SELECT c.relname
            FROM pg_class c
            JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'sentrix'
              AND c.relkind = 'S'
        LOOP
            IF to_regclass('inventory.' || quote_ident(rec.relname)) IS NULL THEN
                EXECUTE format('ALTER SEQUENCE sentrix.%I SET SCHEMA inventory', rec.relname);
            END IF;
        END LOOP;

        -- Move functions
        FOR rec IN
            SELECT p.oid::regprocedure::text AS sig,
                   p.proname,
                   pg_get_function_identity_arguments(p.oid) AS args
            FROM pg_proc p
            JOIN pg_namespace n ON n.oid = p.pronamespace
            WHERE n.nspname = 'sentrix'
        LOOP
            IF to_regprocedure(format('inventory.%I(%s)', rec.proname, rec.args)) IS NULL THEN
                EXECUTE format('ALTER FUNCTION %s SET SCHEMA inventory', rec.sig);
            END IF;
        END LOOP;

        SELECT (
            (SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'sentrix')
            +
            (SELECT count(*) FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace WHERE n.nspname = 'sentrix')
        ) INTO rem_cnt;

        IF rem_cnt = 0 THEN
            DROP SCHEMA sentrix;
        END IF;
    END IF;
END $$;

CREATE SCHEMA IF NOT EXISTS inventory;

DO $$
BEGIN
    EXECUTE format(
        'ALTER DATABASE %I SET search_path TO inventory, identity, procure, public',
        current_database()
    );
EXCEPTION WHEN insufficient_privilege THEN
    RAISE NOTICE 'Skipping ALTER DATABASE search_path due to insufficient privilege';
END $$;

SET search_path TO inventory, identity, procure, public;

CREATE OR REPLACE FUNCTION inventory.inventory_ledger_append_only()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'DELETE' AND (
        current_setting('inventory.allow_ledger_purge', true) = 'on'
        OR current_setting('sentrix.allow_ledger_purge', true) = 'on'
    ) THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'inventory_ledger is append-only: % is not allowed; post a reversal or adjustment instead', TG_OP
        USING ERRCODE = 'restrict_violation';
END;
$$;

CREATE OR REPLACE FUNCTION inventory.inventory_ledger_global_uniqueness()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended(NEW.merchant_id::text || '|idem|' || NEW.idempotency_key, 0));
    IF EXISTS (
        SELECT 1 FROM inventory.inventory_ledger
        WHERE merchant_id = NEW.merchant_id
          AND idempotency_key = NEW.idempotency_key
    ) THEN
        RAISE EXCEPTION 'duplicate key value violates unique constraint "inventory_ledger_idempotency_uq"'
            USING ERRCODE = 'unique_violation', CONSTRAINT = 'inventory_ledger_idempotency_uq';
    END IF;

    IF NEW.reverses_entry_id IS NOT NULL THEN
        PERFORM pg_advisory_xact_lock(hashtextextended(NEW.reverses_entry_id::text, 1));
        IF NOT EXISTS (SELECT 1 FROM inventory.inventory_ledger WHERE id = NEW.reverses_entry_id) THEN
            RAISE EXCEPTION 'insert or update on table "inventory_ledger" violates foreign key constraint "inventory_ledger_reverses_entry_id_fkey"'
                USING ERRCODE = 'foreign_key_violation', CONSTRAINT = 'inventory_ledger_reverses_entry_id_fkey';
        END IF;
        IF EXISTS (SELECT 1 FROM inventory.inventory_ledger WHERE reverses_entry_id = NEW.reverses_entry_id) THEN
            RAISE EXCEPTION 'duplicate key value violates unique constraint "inventory_ledger_reversal_uq"'
                USING ERRCODE = 'unique_violation', CONSTRAINT = 'inventory_ledger_reversal_uq';
        END IF;
    END IF;

    IF NEW.reference_type IN ('MARKETPLACE_ORDER', 'SHOPEE_ORDER', 'LOOPA_ORDER', 'TIKTOK_ORDER', 'TOKOPEDIA_ORDER')
       AND NEW.movement_type IN ('SALES_RESERVATION', 'SALES_COMMIT') THEN
        PERFORM pg_advisory_xact_lock(hashtextextended(
            NEW.merchant_id::text || '|ord|' || NEW.reference_type || '|' || NEW.reference_id || '|' || NEW.variant_id::text || '|' || NEW.movement_type, 2
        ));
        IF EXISTS (
            SELECT 1 FROM inventory.inventory_ledger
            WHERE merchant_id = NEW.merchant_id
              AND reference_type = NEW.reference_type
              AND reference_id = NEW.reference_id
              AND variant_id = NEW.variant_id
              AND movement_type = NEW.movement_type
        ) THEN
            RAISE EXCEPTION 'duplicate key value violates unique constraint "inventory_ledger_order_deduct_uq"'
                USING ERRCODE = 'unique_violation', CONSTRAINT = 'inventory_ledger_order_deduct_uq';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

CREATE OR REPLACE FUNCTION inventory.enforce_store_marketplace_limit()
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

    SELECT max_marketplace_integrations INTO max_allowed
    FROM inventory.seller_stores
    WHERE id = NEW.seller_store_id AND seller_id = NEW.merchant_id;

    SELECT count(*) INTO current_cnt
    FROM inventory.channel_accounts
    WHERE seller_store_id = NEW.seller_store_id
      AND id <> COALESCE(NEW.id, '00000000-0000-0000-0000-000000000000'::uuid);

    IF max_allowed IS NOT NULL AND current_cnt >= max_allowed THEN
        RAISE EXCEPTION 'Store marketplace integration limit (%) exceeded for store %', max_allowed, NEW.seller_store_id
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;

CREATE OR REPLACE FUNCTION inventory.sync_channel_connection_from_account()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    ch_code varchar(50);
    ext_id  varchar(120);
BEGIN
    SELECT code INTO ch_code FROM inventory.sales_channels WHERE id = NEW.sales_channel_id;
    ext_id := regexp_replace(NEW.account_identifier, '^(shop_id|store_id):', '');

    INSERT INTO inventory.channel_connections
        (id, merchant_id, seller_store_id, channel_account_id, channel_code, external_store_id, store_name, connection_status, api_health, last_synced_at, updated_at)
    VALUES
        (public.uuid_generate_v7(), NEW.merchant_id, NEW.seller_store_id, NEW.id, COALESCE(ch_code, 'UNKNOWN'), ext_id, NEW.store_name, NEW.connection_status, NEW.api_status, NEW.last_synced_at, now())
    ON CONFLICT (channel_account_id) DO UPDATE SET
        seller_store_id   = EXCLUDED.seller_store_id,
        store_name        = EXCLUDED.store_name,
        connection_status = EXCLUDED.connection_status,
        api_health        = EXCLUDED.api_health,
        last_synced_at    = EXCLUDED.last_synced_at,
        updated_at        = now();
    RETURN NEW;
END;
$$;
