-- 0085_startup_schema.up.sql
--
-- Every schema object the API used to create at startup, owned by migrations
-- now (architecture review: composition root, no runtime DDL). The statements
-- are the ones a fresh database ran at startup once it reached a steady state
-- (second boot; the third ran the same), recorded from the server log and
-- kept in their original order and text (function bodies are stored
-- verbatim, so even indentation is kept). All are idempotent (IF NOT EXISTS, OR REPLACE,
-- guarded DO blocks), so databases that already ran them at startup are
-- unchanged. Not included: inventory ledger partitions (still maintained at
-- runtime), the PII retention scrub and per-tenant data repairs that keep
-- running at runtime.
--
-- No down script: these objects predate this migration (created at startup),
-- so a rollback would have nothing correct to restore.

SET LOCAL search_path TO inventory, identity, commerce, procure, public;

-- startup statement 10
-- Embedded copy of 0047_domain_schemas_separation + 0073_rename_PROVIO_schema_to_inventory
-- + 0074_move_order_and_integration_tables_to_commerce applied idempotently at startup.

DO $$
DECLARE
    rec record;
    rem_cnt integer;
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended('schema:domain_schemas', 0));

    IF EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = 'provio')
       AND NOT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = 'inventory') THEN
        ALTER SCHEMA PROVIO RENAME TO inventory;
    ELSIF EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = 'provio')
          AND EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = 'inventory') THEN
        FOR rec IN
            SELECT c.relname
            FROM pg_class c
            JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'provio'
              AND c.relkind IN ('r', 'p')
              AND NOT c.relispartition
        LOOP
            IF to_regclass('inventory.' || quote_ident(rec.relname)) IS NULL THEN
                EXECUTE format('ALTER TABLE PROVIO.%I SET SCHEMA inventory', rec.relname);
            END IF;
        END LOOP;

        FOR rec IN
            SELECT c.relname
            FROM pg_class c
            JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'provio'
              AND c.relkind IN ('r', 'p')
              AND c.relispartition
        LOOP
            IF to_regclass('inventory.' || quote_ident(rec.relname)) IS NULL THEN
                EXECUTE format('ALTER TABLE PROVIO.%I SET SCHEMA inventory', rec.relname);
            END IF;
        END LOOP;

        FOR rec IN
            SELECT c.relname, c.relkind
            FROM pg_class c
            JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'provio'
              AND c.relkind IN ('v', 'm')
        LOOP
            IF to_regclass('inventory.' || quote_ident(rec.relname)) IS NULL THEN
                IF rec.relkind = 'm' THEN
                    EXECUTE format('ALTER MATERIALIZED VIEW PROVIO.%I SET SCHEMA inventory', rec.relname);
                ELSE
                    EXECUTE format('ALTER VIEW PROVIO.%I SET SCHEMA inventory', rec.relname);
                END IF;
            END IF;
        END LOOP;

        FOR rec IN
            SELECT c.relname
            FROM pg_class c
            JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'provio'
              AND c.relkind = 'S'
        LOOP
            IF to_regclass('inventory.' || quote_ident(rec.relname)) IS NULL THEN
                EXECUTE format('ALTER SEQUENCE PROVIO.%I SET SCHEMA inventory', rec.relname);
            END IF;
        END LOOP;

        FOR rec IN
            SELECT p.oid::regprocedure::text AS sig,
                   p.proname,
                   pg_get_function_identity_arguments(p.oid) AS args
            FROM pg_proc p
            JOIN pg_namespace n ON n.oid = p.pronamespace
            WHERE n.nspname = 'provio'
        LOOP
            IF to_regprocedure(format('inventory.%I(%s)', rec.proname, rec.args)) IS NULL THEN
                EXECUTE format('ALTER FUNCTION %s SET SCHEMA inventory', rec.sig);
            END IF;
        END LOOP;

        SELECT (
            (SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'provio')
            +
            (SELECT count(*) FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace WHERE n.nspname = 'provio')
        ) INTO rem_cnt;

        IF rem_cnt = 0 THEN
            DROP SCHEMA PROVIO;
        END IF;
    END IF;
END $$;

CREATE SCHEMA IF NOT EXISTS identity;
CREATE SCHEMA IF NOT EXISTS inventory;
CREATE SCHEMA IF NOT EXISTS commerce;
CREATE SCHEMA IF NOT EXISTS procure;
CREATE SCHEMA IF NOT EXISTS insight;

DO $$
BEGIN
    EXECUTE format(
        'ALTER DATABASE %I SET search_path TO inventory, identity, commerce, procure, public',
        current_database()
    );
EXCEPTION WHEN insufficient_privilege THEN
    RAISE NOTICE 'Skipping ALTER DATABASE search_path due to insufficient privilege';
END $$;

SET search_path TO inventory, identity, commerce, procure, public;

DO $$
DECLARE
    tbl text;
    vw  text;
    fn  text;
    rec record;

    identity_tables text[] := ARRAY[
        'merchants',
        'users',
        'user_identities',
        'user_trusted_devices',
        'login_otp_challenges',
        'merchant_roles',
        'merchant_permissions',
        'merchant_users',
        'merchant_invitations',
        'merchant_access_reviews',
        'seller_user_store_access',
        'channel_account_permissions',
        'sessions',
        'oauth_states',
        'approval_settings',
        'audit_logs'
    ];

    procure_tables text[] := ARRAY[
        'suppliers',
        'purchase_orders',
        'purchase_order_items',
        'purchase_order_costs',
        'goods_receivings',
        'goods_receiving_items',
        'cost_settings',
        'variant_cost_history'
    ];

    commerce_proxy_views text[] := ARRAY[
        'sales_channels',
        'seller_stores',
        'channel_accounts',
        'orders',
        'order_items',
        'marketplace_fee_details'
    ];

    commerce_tables text[] := ARRAY[
        'seller_stores',
        'store_settings',
        'store_warehouses',
        'sales_channels',
        'channel_accounts',
        'channel_connections',
        'integrations',
        'integration_providers',
        'integration_capabilities',
        'integration_stores',
        'integration_credentials',
        'shopee_partner_configs',
        'loopa_partner_configs',
        'tiktok_partner_configs',
        'orders',
        'order_items',
        'order_payments',
        'order_status_histories',
        'order_returns',
        'order_stock_deduction_state',
        'channel_order_events',
        'marketplace_fee_details',
        'fulfillment_orders',
        'shipments',
        'shipment_items'
    ];

    inventory_tables text[] := ARRAY[
        'product_categories',
        'products',
        'product_variants',
        'product_images',
        'product_attributes',
        'product_bundles',
        'channel_products',
        'channel_product_variants',
        'channel_product_mappings',
        'channel_sku_mappings',
        'external_product_mappings',
        'external_variant_mappings',
        'external_sku_mappings',
        'warehouses',
        'warehouse_locations',
        'inventory_balances',
        'inventory_items',
        'inventory_reservations',
        'stock_reservations',
        'inventory_allocations',
        'stock_allocations',
        'inventory_channels',
        'inventory_snapshots',
        'channel_inventory_snapshots',
        'inventory_forecasts',
        'inventory_transfers',
        'inventory_transfer_items',
        'stock_movements',
        'stock_adjustments',
        'stock_opnames',
        'stock_opname_items',
        'stock_reconciliations',
        'inventory_audit_logs',
        'sync_settings',
        'sync_field_mappings',
        'sync_jobs',
        'sync_job_items',
        'sync_attempts',
        'sync_logs',
        'sync_conflicts',
        'sync_quarantine',
        'sync_dead_letter_queue',
        'inventory_sync_states',
        'reconciliation_jobs',
        'reconciliation_items',
        'reconciliation_actions',
        'report_jobs',
        'report_snapshots',
        'outbox_events',
        'inbox_events',
        'dead_letter_events'
    ];

    identity_views text[] := ARRAY[
        'sellers',
        'seller_users',
        'roles',
        'permissions',
        'store_users'
    ];

    procure_views text[] := ARRAY[
        'goods_receipts',
        'goods_receipt_items',
        'supplier_price_histories'
    ];

    commerce_views text[] := ARRAY[
        'stores'
    ];

    inventory_views text[] := ARRAY[
        'sku_mappings',
        'channel_sync_logs',
        'stock_sync_jobs',
        'stock_sync_logs',
        'warehouse_transfers'
    ];

    commerce_functions text[] := ARRAY[
        'enforce_store_marketplace_limit',
        'sync_channel_connection_from_account'
    ];

    inventory_functions text[] := ARRAY[
        'inventory_ledger_append_only',
        'inventory_ledger_global_uniqueness'
    ];
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended('schema:domain_schemas', 0));

    FOREACH tbl IN ARRAY identity_tables LOOP
        IF to_regclass('public.' || quote_ident(tbl)) IS NOT NULL
           AND to_regclass('identity.' || quote_ident(tbl)) IS NULL THEN
            EXECUTE format('ALTER TABLE public.%I SET SCHEMA identity', tbl);
        END IF;
    END LOOP;

    FOREACH tbl IN ARRAY procure_tables LOOP
        IF to_regclass('public.' || quote_ident(tbl)) IS NOT NULL
           AND to_regclass('procure.' || quote_ident(tbl)) IS NULL THEN
            EXECUTE format('ALTER TABLE public.%I SET SCHEMA procure', tbl);
        END IF;
    END LOOP;

    -- If any legacy proxy views still exist in commerce (0055), drop them before moving real tables into commerce.
    IF EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'commerce' AND c.relname = ANY(commerce_proxy_views) AND c.relkind = 'v'
    ) THEN
        IF EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'commerce' AND c.relname = 'unified_sales_ledger' AND c.relkind = 'v'
        ) THEN
            DROP VIEW commerce.unified_sales_ledger;
        END IF;
        FOREACH vw IN ARRAY commerce_proxy_views LOOP
            IF EXISTS (
                SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
                WHERE n.nspname = 'commerce' AND c.relname = vw AND c.relkind = 'v'
            ) THEN
                EXECUTE format('DROP VIEW commerce.%I', vw);
            END IF;
        END LOOP;
    END IF;

    -- Move Order & Integration tables from public or inventory into commerce.
    FOREACH tbl IN ARRAY commerce_tables LOOP
        IF to_regclass('inventory.' || quote_ident(tbl)) IS NOT NULL
           AND to_regclass('commerce.' || quote_ident(tbl)) IS NULL THEN
            EXECUTE format('ALTER TABLE inventory.%I SET SCHEMA commerce', tbl);
        ELSIF to_regclass('public.' || quote_ident(tbl)) IS NOT NULL
              AND to_regclass('commerce.' || quote_ident(tbl)) IS NULL THEN
            EXECUTE format('ALTER TABLE public.%I SET SCHEMA commerce', tbl);
        END IF;
    END LOOP;

    IF to_regclass('public.inventory_ledger') IS NOT NULL
       AND to_regclass('inventory.inventory_ledger') IS NULL THEN
        ALTER TABLE public.inventory_ledger SET SCHEMA inventory;
    END IF;

    FOR rec IN
        SELECT child.relname AS part_name
        FROM pg_inherits i
        JOIN pg_class parent ON parent.oid = i.inhparent
        JOIN pg_namespace pn ON pn.oid = parent.relnamespace
        JOIN pg_class child ON child.oid = i.inhrelid
        JOIN pg_namespace cn ON cn.oid = child.relnamespace
        WHERE pn.nspname IN ('inventory', 'public')
          AND parent.relname = 'inventory_ledger'
          AND cn.nspname = 'public'
    LOOP
        IF to_regclass('inventory.' || quote_ident(rec.part_name)) IS NULL THEN
            EXECUTE format('ALTER TABLE public.%I SET SCHEMA inventory', rec.part_name);
        END IF;
    END LOOP;

    FOREACH tbl IN ARRAY inventory_tables LOOP
        IF to_regclass('public.' || quote_ident(tbl)) IS NOT NULL
           AND to_regclass('inventory.' || quote_ident(tbl)) IS NULL THEN
            EXECUTE format('ALTER TABLE public.%I SET SCHEMA inventory', tbl);
        END IF;
    END LOOP;

    FOR rec IN
        SELECT c.relname
        FROM pg_class c
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'public'
          AND c.relkind IN ('r', 'p')
          AND c.relname <> 'schema_migrations'
          AND NOT EXISTS (
              SELECT 1 FROM pg_depend d
              WHERE d.classid = 'pg_class'::regclass
                AND d.objid = c.oid
                AND d.deptype = 'e'
          )
    LOOP
        IF to_regclass('inventory.' || quote_ident(rec.relname)) IS NULL THEN
            EXECUTE format('ALTER TABLE public.%I SET SCHEMA inventory', rec.relname);
        END IF;
    END LOOP;

    FOREACH vw IN ARRAY identity_views LOOP
        IF EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'public' AND c.relname = vw AND c.relkind = 'v'
        ) AND NOT EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'identity' AND c.relname = vw
        ) THEN
            EXECUTE format('ALTER VIEW public.%I SET SCHEMA identity', vw);
        END IF;
    END LOOP;

    FOREACH vw IN ARRAY procure_views LOOP
        IF EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'public' AND c.relname = vw AND c.relkind = 'v'
        ) AND NOT EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'procure' AND c.relname = vw
        ) THEN
            EXECUTE format('ALTER VIEW public.%I SET SCHEMA procure', vw);
        END IF;
    END LOOP;

    FOREACH vw IN ARRAY commerce_views LOOP
        IF EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'inventory' AND c.relname = vw AND c.relkind = 'v'
        ) AND NOT EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'commerce' AND c.relname = vw
        ) THEN
            EXECUTE format('ALTER VIEW inventory.%I SET SCHEMA commerce', vw);
        ELSIF EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'public' AND c.relname = vw AND c.relkind = 'v'
        ) AND NOT EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'commerce' AND c.relname = vw
        ) THEN
            EXECUTE format('ALTER VIEW public.%I SET SCHEMA commerce', vw);
        END IF;
    END LOOP;

    FOREACH vw IN ARRAY inventory_views LOOP
        IF EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'public' AND c.relname = vw AND c.relkind = 'v'
        ) AND NOT EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'inventory' AND c.relname = vw
        ) THEN
            EXECUTE format('ALTER VIEW public.%I SET SCHEMA inventory', vw);
        END IF;
    END LOOP;

    IF to_regprocedure('public.prevent_audit_logs_mutation()') IS NOT NULL THEN
        IF to_regprocedure('identity.prevent_audit_logs_mutation()') IS NULL THEN
            ALTER FUNCTION public.prevent_audit_logs_mutation() SET SCHEMA identity;
        END IF;
    END IF;

    FOREACH fn IN ARRAY commerce_functions LOOP
        IF to_regprocedure('inventory.' || quote_ident(fn) || '()') IS NOT NULL THEN
            IF to_regprocedure('commerce.' || quote_ident(fn) || '()') IS NULL THEN
                EXECUTE format('ALTER FUNCTION inventory.%I() SET SCHEMA commerce', fn);
            ELSE
                EXECUTE format('DROP FUNCTION inventory.%I()', fn);
            END IF;
        ELSIF to_regprocedure('public.' || quote_ident(fn) || '()') IS NOT NULL THEN
            IF to_regprocedure('commerce.' || quote_ident(fn) || '()') IS NULL THEN
                EXECUTE format('ALTER FUNCTION public.%I() SET SCHEMA commerce', fn);
            END IF;
        END IF;
    END LOOP;

    FOREACH fn IN ARRAY inventory_functions LOOP
        IF to_regprocedure('public.' || quote_ident(fn) || '()') IS NOT NULL THEN
            IF to_regprocedure('inventory.' || quote_ident(fn) || '()') IS NULL THEN
                EXECUTE format('ALTER FUNCTION public.%I() SET SCHEMA inventory', fn);
            END IF;
        END IF;
    END LOOP;
END $$;

CREATE OR REPLACE FUNCTION identity.prevent_audit_logs_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs bersifat append-only (ISO 27001 A.8.15 / SEC-03): operasi % dilarang', TG_OP
        USING ERRCODE = '55000';
END;
$$;

CREATE OR REPLACE FUNCTION inventory.inventory_ledger_append_only()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'DELETE' AND (
        current_setting('inventory.allow_ledger_purge', true) = 'on'
        OR current_setting('PROVIO.allow_ledger_purge', true) = 'on'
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

CREATE OR REPLACE FUNCTION commerce.sync_channel_connection_from_account()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    ch_code varchar(50);
    ext_id  varchar(120);
BEGIN
    SELECT code INTO ch_code FROM commerce.sales_channels WHERE id = NEW.sales_channel_id;
    ext_id := regexp_replace(NEW.account_identifier, '^(shop_id|store_id):', '');

    INSERT INTO commerce.channel_connections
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
;

-- startup statement 11
DO $$
DECLARE r record;
BEGIN
    FOR r IN SELECT * FROM (VALUES
        ('inventory', 'channel_inventory_snapshots', 'sentrix_pushed_qty',    'provio_pushed_qty'),
        ('inventory', 'reconciliation_items',        'sentrix_allocated_qty', 'provio_allocated_qty'),
        ('inventory', 'sync_conflicts',              'sentrix_value',         'provio_value'),
        ('inventory', 'sync_field_mappings',         'sentrix_field',         'provio_field')
    ) AS v(sch, tbl, old_col, new_col)
    LOOP
        IF EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = r.sch AND table_name = r.tbl AND column_name = r.old_col)
           AND NOT EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = r.sch AND table_name = r.tbl AND column_name = r.new_col)
        THEN
            EXECUTE format('ALTER TABLE %I.%I RENAME COLUMN %I TO %I', r.sch, r.tbl, r.old_col, r.new_col);
        END IF;
    END LOOP;

    -- Stored config values: the code now reads and writes PROVIO_* values, but
    -- rows and CHECK constraints created before the rename still use SENTRIX_*.
    -- Each constraint is swapped only while it still names a SENTRIX value.
    IF to_regclass('inventory.sync_field_mappings') IS NOT NULL
       AND EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'sync_field_mappings_authority_rule_check'
                   AND conrelid = 'inventory.sync_field_mappings'::regclass AND pg_get_constraintdef(oid) LIKE '%SENTRIX%') THEN
        ALTER TABLE inventory.sync_field_mappings DROP CONSTRAINT sync_field_mappings_authority_rule_check;
        UPDATE inventory.sync_field_mappings SET authority_rule = 'PROVIO_MASTER' WHERE authority_rule = 'SENTRIX_MASTER';
        ALTER TABLE inventory.sync_field_mappings ADD CONSTRAINT sync_field_mappings_authority_rule_check
            CHECK (authority_rule IN ('PROVIO_MASTER', 'SOURCE_CHANNEL', 'MANUAL_REVIEW'));
    END IF;

    IF to_regclass('inventory.sync_settings') IS NOT NULL THEN
        IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'sync_settings_default_source_of_truth_check'
                   AND conrelid = 'inventory.sync_settings'::regclass AND pg_get_constraintdef(oid) LIKE '%SENTRIX%') THEN
            ALTER TABLE inventory.sync_settings DROP CONSTRAINT sync_settings_default_source_of_truth_check;
            UPDATE inventory.sync_settings SET default_source_of_truth = 'PROVIO' WHERE default_source_of_truth = 'SENTRIX';
            ALTER TABLE inventory.sync_settings ADD CONSTRAINT sync_settings_default_source_of_truth_check
                CHECK (default_source_of_truth IN ('PROVIO', 'SHOPEE', 'LOOPA'));
        END IF;
        IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'sync_settings_inventory_sync_rule_check'
                   AND conrelid = 'inventory.sync_settings'::regclass AND pg_get_constraintdef(oid) LIKE '%SENTRIX%') THEN
            ALTER TABLE inventory.sync_settings DROP CONSTRAINT sync_settings_inventory_sync_rule_check;
            UPDATE inventory.sync_settings SET inventory_sync_rule = 'WAREHOUSE_TO_PROVIO_TO_CHANNEL' WHERE inventory_sync_rule = 'WAREHOUSE_TO_SENTRIX_TO_CHANNEL';
            ALTER TABLE inventory.sync_settings ADD CONSTRAINT sync_settings_inventory_sync_rule_check
                CHECK (inventory_sync_rule IN ('WAREHOUSE_TO_PROVIO_TO_CHANNEL', 'RECONCILE_BEFORE_PUSH'));
        END IF;
        IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'sync_settings_conflict_resolution_rule_check'
                   AND conrelid = 'inventory.sync_settings'::regclass AND pg_get_constraintdef(oid) LIKE '%SENTRIX%') THEN
            ALTER TABLE inventory.sync_settings DROP CONSTRAINT sync_settings_conflict_resolution_rule_check;
            UPDATE inventory.sync_settings SET conflict_resolution_rule = 'KEEP_PROVIO' WHERE conflict_resolution_rule = 'KEEP_SENTRIX';
            ALTER TABLE inventory.sync_settings ADD CONSTRAINT sync_settings_conflict_resolution_rule_check
                CHECK (conflict_resolution_rule IN ('KEEP_PROVIO', 'USE_SOURCE', 'MANUAL_REVIEW'));
        END IF;
    END IF;

    IF to_regclass('growth.ads_recommendation_evidence') IS NOT NULL
       AND EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'ads_recommendation_evidence_source_module_check'
                   AND conrelid = 'growth.ads_recommendation_evidence'::regclass AND pg_get_constraintdef(oid) LIKE '%SENTRIX%') THEN
        ALTER TABLE growth.ads_recommendation_evidence DROP CONSTRAINT ads_recommendation_evidence_source_module_check;
        UPDATE growth.ads_recommendation_evidence SET source_module = 'PROVIO_PROVIO' WHERE source_module = 'PROVIO_SENTRIX';
        ALTER TABLE growth.ads_recommendation_evidence ADD CONSTRAINT ads_recommendation_evidence_source_module_check
            CHECK (source_module IN ('PROVIO_INSIGHT', 'PROVIO_PROCURE', 'PROVIO_PROVIO', 'SHOPEE_ADS'));
    END IF;

    -- Unconstrained columns the code compares against (no-op once converted).
    IF to_regclass('inventory.products') IS NOT NULL THEN
        UPDATE inventory.products SET sync_source_of_truth = 'PROVIO' WHERE sync_source_of_truth = 'SENTRIX';
    END IF;
    IF to_regclass('inventory.sync_jobs') IS NOT NULL THEN
        UPDATE inventory.sync_jobs SET source_channel = 'PROVIO' WHERE source_channel = 'SENTRIX';
        UPDATE inventory.sync_jobs SET route_pattern = replace(route_pattern, 'SENTRIX', 'PROVIO') WHERE route_pattern LIKE '%SENTRIX%';
    END IF;
END $$;
;

-- startup statement 20
-- PROViO Backoffice (platform administration). Idempotent: applied at API
-- startup and by `PROVIOctl bootstrap-backoffice-admin`.
--
-- Backoffice admins are platform operators, separate from merchant users in
-- identity.users: they never belong to a merchant and their sessions live in
-- their own table and cookie.
CREATE SCHEMA IF NOT EXISTS backoffice;

-- ---------------------------------------------------------------- RBAC
CREATE TABLE IF NOT EXISTS backoffice.roles (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code         varchar(50)  NOT NULL UNIQUE,
    name         varchar(100) NOT NULL,
    description  text         NOT NULL DEFAULT '',
    is_system    boolean      NOT NULL DEFAULT false,  -- SUPER_ADMIN: cannot be edited or deleted
    created_at   timestamptz  NOT NULL DEFAULT now(),
    updated_at   timestamptz  NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS backoffice.role_menus (
    role_id    uuid        NOT NULL REFERENCES backoffice.roles (id) ON DELETE CASCADE,
    menu_code  varchar(50) NOT NULL,
    PRIMARY KEY (role_id, menu_code)
);

CREATE TABLE IF NOT EXISTS backoffice.admins (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email          varchar(320) NOT NULL,
    full_name      varchar(200) NOT NULL,
    password_hash  text         NOT NULL,
    role_id        uuid         NOT NULL REFERENCES backoffice.roles (id),
    status         varchar(20)  NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'DISABLED')),
    last_login_at  timestamptz,
    created_at     timestamptz  NOT NULL DEFAULT now(),
    updated_at     timestamptz  NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS backoffice_admins_email_uq ON backoffice.admins (lower(email));

CREATE TABLE IF NOT EXISTS backoffice.sessions (
    token_hash  char(64)    PRIMARY KEY,  -- hex SHA-256; the raw token is never stored
    admin_id    uuid        NOT NULL REFERENCES backoffice.admins (id) ON DELETE CASCADE,
    expires_at  timestamptz NOT NULL,
    revoked_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS backoffice_sessions_admin_idx ON backoffice.sessions (admin_id);

CREATE TABLE IF NOT EXISTS backoffice.audit_logs (
    id          bigserial PRIMARY KEY,
    admin_id    uuid,
    admin_email varchar(320) NOT NULL DEFAULT '',
    action      varchar(80)  NOT NULL,
    target      varchar(200) NOT NULL DEFAULT '',
    detail      text         NOT NULL DEFAULT '',
    created_at  timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS backoffice_audit_created_idx ON backoffice.audit_logs (created_at DESC);

-- ---------------------------------------------------------------- Support
CREATE TABLE IF NOT EXISTS backoffice.tickets (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_no    varchar(30)  NOT NULL UNIQUE,
    merchant_id  uuid         REFERENCES identity.merchants (id) ON DELETE SET NULL,
    user_id      uuid         REFERENCES identity.users (id) ON DELETE SET NULL,
    subject      varchar(200) NOT NULL,
    message      text         NOT NULL,
    category     varchar(40)  NOT NULL DEFAULT 'GENERAL',
    priority     varchar(10)  NOT NULL DEFAULT 'MEDIUM' CHECK (priority IN ('LOW', 'MEDIUM', 'HIGH')),
    status       varchar(20)  NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'IN_PROGRESS', 'RESOLVED', 'CLOSED')),
    created_at   timestamptz  NOT NULL DEFAULT now(),
    updated_at   timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS backoffice_tickets_created_idx ON backoffice.tickets (created_at DESC);

CREATE TABLE IF NOT EXISTS backoffice.ticket_replies (
    id           bigserial PRIMARY KEY,
    ticket_id    uuid        NOT NULL REFERENCES backoffice.tickets (id) ON DELETE CASCADE,
    author_type  varchar(10) NOT NULL CHECK (author_type IN ('ADMIN', 'USER')),
    author_id    uuid,
    author_name  varchar(200) NOT NULL DEFAULT '',
    message      text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS backoffice_ticket_replies_ticket_idx ON backoffice.ticket_replies (ticket_id, created_at);

CREATE TABLE IF NOT EXISTS backoffice.feedback (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    merchant_id      uuid     REFERENCES identity.merchants (id) ON DELETE SET NULL,
    user_id          uuid     REFERENCES identity.users (id) ON DELETE SET NULL,
    csat_score       smallint NOT NULL CHECK (csat_score BETWEEN 1 AND 5),
    nps_score        smallint NOT NULL CHECK (nps_score BETWEEN 0 AND 10),
    ux_score         smallint NOT NULL CHECK (ux_score BETWEEN 1 AND 5),
    csat_comment     text     NOT NULL DEFAULT '',
    general_comment  text     NOT NULL DEFAULT '',
    reviewed_at      timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS backoffice_feedback_created_idx ON backoffice.feedback (created_at DESC);

-- ---------------------------------------------------------------- Content
CREATE TABLE IF NOT EXISTS backoffice.blog_posts (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug          varchar(220) NOT NULL UNIQUE,
    title         varchar(200) NOT NULL,
    category      varchar(60)  NOT NULL DEFAULT '',
    author        varchar(120) NOT NULL DEFAULT '',
    excerpt       text         NOT NULL DEFAULT '',
    content       text         NOT NULL DEFAULT '',
    status        varchar(20)  NOT NULL DEFAULT 'DRAFT' CHECK (status IN ('DRAFT', 'PUBLISHED', 'ARCHIVED')),
    published_at  timestamptz,
    created_by    uuid,
    created_at    timestamptz  NOT NULL DEFAULT now(),
    updated_at    timestamptz  NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS backoffice.settings (
    key        varchar(100) PRIMARY KEY,
    value      jsonb        NOT NULL DEFAULT '{}'::jsonb,
    updated_at timestamptz  NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS backoffice.password_resets (
    token_hash char(64)    PRIMARY KEY,
    admin_id   uuid        NOT NULL REFERENCES backoffice.admins (id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS backoffice_password_resets_admin_idx ON backoffice.password_resets (admin_id);

-- ---------------------------------------------------------------- Seed data
INSERT INTO backoffice.roles (code, name, description, is_system) VALUES
    ('SUPER_ADMIN', 'Super Admin', 'Akses penuh ke seluruh menu backoffice', true),
    ('FINANCE', 'Finance Manager', 'Paket, langganan, dan transaksi pembayaran', false),
    ('SUPPORT', 'Customer Support', 'Tiket bantuan dan feedback pengguna', false),
    ('CONTENT', 'Content Editor', 'Blog dan artikel', false)
ON CONFLICT (code) DO NOTHING;

INSERT INTO backoffice.role_menus (role_id, menu_code)
SELECT r.id, m.menu
FROM backoffice.roles r
JOIN (VALUES
    ('FINANCE', 'insight'), ('FINANCE', 'plans'), ('FINANCE', 'subscriptions'), ('FINANCE', 'transactions'),
    ('SUPPORT', 'insight'), ('SUPPORT', 'subscriptions'), ('SUPPORT', 'tickets'), ('SUPPORT', 'feedback'),
    ('CONTENT', 'blogs')
) AS m(code, menu) ON m.code = r.code
WHERE NOT EXISTS (SELECT 1 FROM backoffice.role_menus x WHERE x.role_id = r.id)
ON CONFLICT DO NOTHING;
;

-- startup statement 21
-- PROViO subscription & payment schema: plans, merchant subscriptions and
-- payment transactions (Midtrans). Idempotent; applied at API startup after the
-- backoffice schema.
CREATE SCHEMA IF NOT EXISTS subscribe;

-- Move tables created by earlier versions in the backoffice schema. SET SCHEMA
-- keeps data, constraints, foreign keys and indexes.
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['plans', 'subscriptions', 'transactions'] LOOP
        IF to_regclass('backoffice.' || t) IS NOT NULL AND to_regclass('subscribe.' || t) IS NULL THEN
            EXECUTE format('ALTER TABLE backoffice.%I SET SCHEMA subscribe', t);
        END IF;
    END LOOP;
    IF to_regclass('subscribe.backoffice_transactions_created_idx') IS NOT NULL THEN
        ALTER INDEX subscribe.backoffice_transactions_created_idx RENAME TO subscribe_transactions_created_idx;
    END IF;
    IF to_regclass('subscribe.backoffice_transactions_merchant_idx') IS NOT NULL THEN
        ALTER INDEX subscribe.backoffice_transactions_merchant_idx RENAME TO subscribe_transactions_merchant_idx;
    END IF;
    IF to_regclass('subscribe.backoffice_transactions_pending_idx') IS NOT NULL THEN
        ALTER INDEX subscribe.backoffice_transactions_pending_idx RENAME TO subscribe_transactions_pending_idx;
    END IF;
END $$;

-- ---------------------------------------------------------------- Plans & subscriptions
CREATE TABLE IF NOT EXISTS subscribe.plans (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code           varchar(50)  NOT NULL UNIQUE,
    name           varchar(100) NOT NULL,
    description    text         NOT NULL DEFAULT '',
    price_monthly  bigint       NOT NULL DEFAULT 0 CHECK (price_monthly >= 0),
    price_yearly   bigint       NOT NULL DEFAULT 0 CHECK (price_yearly >= 0),
    max_users      integer      NOT NULL DEFAULT 0 CHECK (max_users >= 0),   -- 0 = unlimited
    max_stores     integer      NOT NULL DEFAULT 0 CHECK (max_stores >= 0),  -- 0 = unlimited
    modules        text[]       NOT NULL DEFAULT '{}',
    is_active      boolean      NOT NULL DEFAULT true,
    sort_order     integer      NOT NULL DEFAULT 0,
    created_at     timestamptz  NOT NULL DEFAULT now(),
    updated_at     timestamptz  NOT NULL DEFAULT now()
);

-- One current subscription per merchant (history lives in transactions).
CREATE TABLE IF NOT EXISTS subscribe.subscriptions (
    merchant_id     uuid PRIMARY KEY REFERENCES identity.merchants (id) ON DELETE CASCADE,
    plan_id         uuid        NOT NULL REFERENCES subscribe.plans (id),
    billing_period  varchar(10) NOT NULL DEFAULT 'MONTHLY' CHECK (billing_period IN ('MONTHLY', 'YEARLY')),
    status          varchar(20) NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('TRIAL', 'ACTIVE', 'EXPIRED', 'CANCELLED')),
    started_at      timestamptz NOT NULL DEFAULT now(),
    expires_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS subscribe.transactions (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_no         varchar(40)  NOT NULL UNIQUE,
    merchant_id        uuid         REFERENCES identity.merchants (id) ON DELETE SET NULL,
    plan_id            uuid         REFERENCES subscribe.plans (id) ON DELETE SET NULL,
    type               varchar(20)  NOT NULL DEFAULT 'SUBSCRIPTION' CHECK (type IN ('SUBSCRIPTION', 'RENEWAL', 'UPGRADE', 'TOPUP', 'REFUND')),
    description        text         NOT NULL DEFAULT '',
    amount             bigint       NOT NULL CHECK (amount >= 0),
    payment_provider   varchar(40)  NOT NULL DEFAULT 'MANUAL',
    payment_reference  varchar(120) NOT NULL DEFAULT '',
    status             varchar(20)  NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'PAID', 'FAILED', 'REFUNDED', 'CANCELLED')),
    paid_at            timestamptz,
    created_by         uuid,
    created_at         timestamptz  NOT NULL DEFAULT now(),
    updated_at         timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS subscribe_transactions_created_idx ON subscribe.transactions (created_at DESC);
CREATE INDEX IF NOT EXISTS subscribe_transactions_merchant_idx ON subscribe.transactions (merchant_id);


-- ---------------------------------------------------------------- Seed data
INSERT INTO subscribe.plans (code, name, description, price_monthly, price_yearly, max_users, max_stores, modules, sort_order) VALUES
    ('STARTER', 'Starter', 'Untuk seller yang baru memulai omnichannel', 395000, 2990000, 3, 2, ARRAY['PROVIO','COMMERCE','PROCURE','GROWTH','FINANCE'], 1),
    ('GROWTH', 'Growth', 'Untuk bisnis yang sedang berkembang', 595000, 7990000, 10, 5, ARRAY['PROVIO','COMMERCE','PROCURE','INSIGHT','GROWTH','FINANCE'], 2)
ON CONFLICT (code) DO NOTHING;

-- ---------------------------------------------------------------- Midtrans checkout
-- A self-service checkout stores what it buys on the invoice, so the
-- subscription can be activated when Midtrans reports the payment.
ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS billing_period varchar(10);
ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS months integer;
ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS snap_token varchar(120) NOT NULL DEFAULT '';
ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS snap_redirect_url text NOT NULL DEFAULT '';
ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS gateway_status varchar(40) NOT NULL DEFAULT '';
ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS payment_method varchar(60) NOT NULL DEFAULT '';
ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS applied_at timestamptz;  -- subscription activated from this payment
ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS created_by_user uuid;
CREATE INDEX IF NOT EXISTS subscribe_transactions_pending_idx ON subscribe.transactions (merchant_id, status) WHERE status = 'PENDING';

-- ---------------------------------------------------------------- Token top-up
-- Prepaid tokens per merchant (like provio-etl quota): packages are bought
-- through Midtrans, the wallet holds the balance, and the ledger records
-- every credit and debit with the balance after it.
CREATE TABLE IF NOT EXISTS subscribe.token_packages (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code        varchar(50)  NOT NULL UNIQUE,
    name        varchar(100) NOT NULL,
    description text         NOT NULL DEFAULT '',
    tokens      bigint       NOT NULL CHECK (tokens > 0),
    bonus       bigint       NOT NULL DEFAULT 0 CHECK (bonus >= 0),
    price       bigint       NOT NULL CHECK (price >= 0),
    is_active   boolean      NOT NULL DEFAULT true,
    sort_order  integer      NOT NULL DEFAULT 0,
    created_at  timestamptz  NOT NULL DEFAULT now(),
    updated_at  timestamptz  NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS subscribe.token_wallets (
    merchant_id uuid PRIMARY KEY REFERENCES identity.merchants (id) ON DELETE CASCADE,
    balance     bigint      NOT NULL DEFAULT 0 CHECK (balance >= 0),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS subscribe.token_ledger (
    id            bigserial PRIMARY KEY,
    merchant_id   uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    delta         bigint       NOT NULL CHECK (delta <> 0),
    balance_after bigint       NOT NULL CHECK (balance_after >= 0),
    activity      varchar(40)  NOT NULL,  -- TOPUP | USAGE:<feature> | ADJUSTMENT | REFUND
    reference     varchar(120) NOT NULL DEFAULT '',
    notes         text         NOT NULL DEFAULT '',
    created_by    varchar(320) NOT NULL DEFAULT '',
    created_at    timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS subscribe_token_ledger_merchant_idx ON subscribe.token_ledger (merchant_id, created_at DESC);

ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS token_package_id uuid REFERENCES subscribe.token_packages (id) ON DELETE SET NULL;
ALTER TABLE subscribe.transactions ADD COLUMN IF NOT EXISTS tokens bigint;  -- tokens credited when this invoice is paid

-- Package codes read "PESANAN_*" (order quota). Rename seeded rows created
-- with the old TOKEN_* codes before the seed below, so nothing is duplicated.
UPDATE subscribe.token_packages t SET code = 'PESANAN_' || substr(t.code, 7), updated_at = now()
WHERE t.code IN ('TOKEN_10K', 'TOKEN_50K', 'TOKEN_100K')
  AND NOT EXISTS (SELECT 1 FROM subscribe.token_packages x WHERE x.code = 'PESANAN_' || substr(t.code, 7));

INSERT INTO subscribe.token_packages (code, name, description, tokens, bonus, price, sort_order) VALUES
    ('PESANAN_10K', 'Paket Starter', 'Kuota 10.000 pesanan untuk pemakaian ringan', 10000, 0, 99000, 1),
    ('PESANAN_50K', 'Paket Growth', 'Kuota 50.000 pesanan', 50000, 0, 295000, 2),
    ('PESANAN_100K', 'Paket Scale', 'Kuota 100.000 pesanan', 100000, 0, 395000, 3)
ON CONFLICT (code) DO NOTHING;

-- Wording: token packages are sold as "kuota pesanan" (order quota). Rename
-- the seeded descriptions once; admin-edited descriptions are left alone.
UPDATE subscribe.token_packages SET description = 'Kuota ' || replace(description, ' token', ' pesanan'), updated_at = now()
WHERE code IN ('PESANAN_10K', 'PESANAN_50K', 'PESANAN_100K')
  AND description IN ('10.000 token untuk pemakaian ringan', '50.000 token, hemat 20%', '100.000 token, hemat 30%');

-- ---------------------------------------------------------------- Free plan
-- Default plan for new sellers: Rp 0, 1 user, 1 store, Commerce + Inventory
-- (PROVIO) + Finance. It never expires (expires_at far in the future).
INSERT INTO subscribe.plans (code, name, description, price_monthly, price_yearly, max_users, max_stores, modules, sort_order)
VALUES ('FREE', 'Free', 'Gratis untuk mulai berjualan: 1 user, 1 toko', 0, 0, 1, 1, ARRAY['PROVIO','COMMERCE','FINANCE'], 0)
ON CONFLICT (code) DO NOTHING;

-- Every merchant created from now on starts on FREE, whatever path created it
-- (registration, Google sign-in, PROVIOctl). Existing merchants are not
-- touched: they keep their current plan, or no plan (= unrestricted).
CREATE OR REPLACE FUNCTION subscribe.assign_free_plan() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO subscribe.subscriptions (merchant_id, plan_id, billing_period, status, started_at, expires_at)
    SELECT NEW.id, p.id, 'MONTHLY', 'ACTIVE', now(), now() + interval '100 years'
    FROM subscribe.plans p WHERE p.code = 'FREE' AND p.is_active
    ON CONFLICT (merchant_id) DO NOTHING;
    RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS merchants_assign_free_plan ON identity.merchants;
CREATE TRIGGER merchants_assign_free_plan AFTER INSERT ON identity.merchants
    FOR EACH ROW EXECUTE FUNCTION subscribe.assign_free_plan();

-- ---------------------------------------------------------------- Monthly order limit
-- 0 = unlimited. FREE allows 2.000 orders per calendar month.
ALTER TABLE subscribe.plans ADD COLUMN IF NOT EXISTS max_orders_monthly integer NOT NULL DEFAULT 0 CHECK (max_orders_monthly >= 0);
UPDATE subscribe.plans SET max_orders_monthly = 2000, description = 'Gratis untuk mulai berjualan: 1 user, 1 toko, 2.000 pesanan/bulan', updated_at = now()
WHERE code = 'FREE' AND max_orders_monthly = 0 AND description IN ('Gratis untuk mulai berjualan: 1 user, 1 toko', 'Gratis selamanya untuk mulai berjualan: 1 user, 1 toko');
-- STARTER allows 10.000 orders per month. Only a never-edited seed row is
-- touched, so a limit changed later in the backoffice is never overwritten.
UPDATE subscribe.plans SET max_orders_monthly = 10000, updated_at = now()
WHERE code = 'STARTER' AND max_orders_monthly = 0 AND updated_at = created_at;
-- GROWTH allows 30.000 orders per month (never-edited seed rows only).
UPDATE subscribe.plans SET max_orders_monthly = 20000, updated_at = now()
WHERE code = 'GROWTH' AND max_orders_monthly = 0 AND updated_at = created_at;

-- ---------------------------------------------------------------- Billing periods: 1, 3, 6, 12 months
-- price_quarterly / price_semiannual: 0 means "monthly price x months" (no
-- discount); set a value to offer a discount. YEARLY keeps price_yearly.
ALTER TABLE subscribe.plans ADD COLUMN IF NOT EXISTS price_quarterly bigint NOT NULL DEFAULT 0 CHECK (price_quarterly >= 0);
ALTER TABLE subscribe.plans ADD COLUMN IF NOT EXISTS price_semiannual bigint NOT NULL DEFAULT 0 CHECK (price_semiannual >= 0);

DO $$
DECLARE c text;
BEGIN
    -- Replace the old MONTHLY/YEARLY check (its name predates the schema move).
    FOR c IN SELECT conname FROM pg_constraint
             WHERE conrelid = 'subscribe.subscriptions'::regclass AND contype = 'c'
               AND pg_get_constraintdef(oid) LIKE '%billing_period%' AND conname <> 'subscriptions_billing_period_4_check'
    LOOP
        EXECUTE format('ALTER TABLE subscribe.subscriptions DROP CONSTRAINT %I', c);
    END LOOP;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'subscriptions_billing_period_4_check') THEN
        ALTER TABLE subscribe.subscriptions ADD CONSTRAINT subscriptions_billing_period_4_check
            CHECK (billing_period IN ('MONTHLY', 'QUARTERLY', 'SEMIANNUAL', 'YEARLY'));
    END IF;
END $$;


-- ---------------------------------------------------------------- Data retention per plan
-- retention_months: how long a merchant's history (completed/cancelled
-- orders, stock movements, sync logs, ...) is kept. 0 = forever. Defaults
-- (FREE 2, STARTER 12, GROWTH 24) are set only when the column is created, so
-- a value changed later in the backoffice is never overwritten.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = 'subscribe' AND table_name = 'plans' AND column_name = 'retention_months') THEN
        ALTER TABLE subscribe.plans ADD COLUMN retention_months integer NOT NULL DEFAULT 0 CHECK (retention_months >= 0);
        UPDATE subscribe.plans SET retention_months = CASE code WHEN 'FREE' THEN 2 WHEN 'STARTER' THEN 12 WHEN 'GROWTH' THEN 24 ELSE 0 END;
    END IF;
END $$;

-- One row per merchant per retention run (dry-run or applied), for the backoffice.
CREATE TABLE IF NOT EXISTS subscribe.retention_runs (
    id            bigserial PRIMARY KEY,
    merchant_id   uuid         REFERENCES identity.merchants (id) ON DELETE SET NULL,
    merchant_name varchar(200) NOT NULL DEFAULT '',
    plan_code     varchar(50)  NOT NULL DEFAULT '',
    cutoff        timestamptz  NOT NULL,
    dry_run       boolean      NOT NULL,
    counts        jsonb        NOT NULL DEFAULT '{}',
    error         text         NOT NULL DEFAULT '',
    ran_at        timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS subscribe_retention_runs_ran_idx ON subscribe.retention_runs (ran_at DESC);

-- Migrate legacy 'SENTRIX' module code to 'PROVIO' (Inventory) idempotently on startup.
UPDATE subscribe.plans
SET modules = array_replace(modules, 'SENTRIX', 'PROVIO'), updated_at = now()
WHERE 'SENTRIX' = ANY(modules);

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'identity' AND table_name = 'merchant_users' AND column_name = 'allowed_modules'
    ) THEN
        UPDATE identity.merchant_users
        SET allowed_modules = array_replace(allowed_modules, 'SENTRIX', 'PROVIO')
        WHERE 'SENTRIX' = ANY(allowed_modules);
    END IF;
END $$;
;

-- startup statement 22
INSERT INTO integration_providers (id, code, name, status)
		 VALUES (uuid_generate_v7(), 'TIKTOK_SHOP', 'TikTok Shop Partner Center', 'ACTIVE'),
		        (uuid_generate_v7(), 'TOKOPEDIA', 'Tokopedia', 'ACTIVE'),
		        (uuid_generate_v7(), 'SHOPIFY', 'Shopify Admin API', 'ACTIVE')
		 ON CONFLICT (code) DO NOTHING
;

-- startup statement 23
INSERT INTO sales_channels (id, code, name, category, rate_limit_per_min)
		 VALUES (uuid_generate_v7(), 'TIKTOK_SHOP', 'TikTok Shop', 'MARKETPLACE', 600),
		        (uuid_generate_v7(), 'TOKOPEDIA', 'Tokopedia', 'MARKETPLACE', 180),
		        (uuid_generate_v7(), 'SHOPIFY', 'Shopify', 'WEBSTORE', 240)
		 ON CONFLICT (code) DO NOTHING
;

-- startup statement 25
ALTER TABLE identity.users ADD COLUMN IF NOT EXISTS password_set boolean NOT NULL DEFAULT true
;

-- startup statement 26
DO $$
BEGIN
    -- 1. Ensure every active tenant has at least one default warehouse (WH-UTAMA).
    INSERT INTO warehouses (id, merchant_id, code, name, status)
    SELECT uuid_generate_v7(), m.id, 'WH-UTAMA', 'Gudang Utama', 'ACTIVE'
    FROM merchants m
    WHERE m.status = 'ACTIVE'
      AND NOT EXISTS (SELECT 1 FROM warehouses w WHERE w.merchant_id = m.id)
    ON CONFLICT (merchant_id, code) DO NOTHING;

    -- 2. Purge legacy scheduler sync_jobs on tenants that have 0 stores (audit_logs stays append-only).
    DELETE FROM sync_jobs sj
    WHERE NOT EXISTS (SELECT 1 FROM seller_stores ss WHERE ss.seller_id = sj.merchant_id);

    -- 3. Purge seeded sync_settings and sync_field_mappings on tenants without any connected channel.
    DELETE FROM sync_settings ss
    WHERE NOT EXISTS (
        SELECT 1 FROM channel_accounts ca
        WHERE ca.merchant_id = ss.merchant_id AND ca.connection_status = 'CONNECTED'
    );

    DELETE FROM sync_field_mappings sfm
    WHERE NOT EXISTS (
        SELECT 1 FROM channel_accounts ca
        WHERE ca.merchant_id = sfm.merchant_id AND ca.connection_status = 'CONNECTED'
    );
END
$$;
;

-- startup statement 27
ALTER TABLE identity.merchant_users
		   ADD COLUMN IF NOT EXISTS last_access_reviewed_at timestamptz NULL,
		   ADD COLUMN IF NOT EXISTS last_access_reviewed_by uuid NULL REFERENCES identity.users (id) ON DELETE SET NULL,
		   ADD COLUMN IF NOT EXISTS allowed_modules text[] NOT NULL DEFAULT ARRAY['PROVIO','COMMERCE','PROCURE','INSIGHT','GROWTH','FINANCE']::text[]
;

-- startup statement 28
DELETE FROM identity.merchant_permissions mp
		 USING identity.merchant_roles mr
		 WHERE mp.role_id = mr.id
		   AND mp.merchant_id = mr.merchant_id
		   AND UPPER(mr.code) NOT IN ('OWNER', 'BUSINESS_OWNER')
		   AND mp.permission = 'merchant:manage'
;

-- startup statement 29
CREATE TABLE IF NOT EXISTS identity.merchant_invitations (
		   id            uuid         PRIMARY KEY,
		   merchant_id   uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
		   membership_id uuid         NOT NULL REFERENCES identity.merchant_users (id) ON DELETE CASCADE,
		   user_id       uuid         NOT NULL REFERENCES identity.users (id) ON DELETE CASCADE,
		   email         varchar(320) NOT NULL,
		   token_hash    varchar(64)  NOT NULL UNIQUE,
		   invited_by    uuid         NULL REFERENCES identity.users (id) ON DELETE SET NULL,
		   expires_at    timestamptz  NOT NULL,
		   accepted_at   timestamptz  NULL,
		   revoked_at    timestamptz  NULL,
		   created_at    timestamptz  NOT NULL DEFAULT now()
		 )
;

-- startup statement 30
CREATE INDEX IF NOT EXISTS merchant_invitations_membership_idx
		   ON identity.merchant_invitations (membership_id, created_at DESC)
;

-- startup statement 31
CREATE INDEX IF NOT EXISTS merchant_invitations_merchant_idx
		   ON identity.merchant_invitations (merchant_id, created_at DESC)
;

-- startup statement 32
CREATE TABLE IF NOT EXISTS identity.merchant_access_reviews (
		   id              uuid         PRIMARY KEY,
		   merchant_id     uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
		   quarter_label   varchar(20)  NOT NULL,
		   reviewed_by     uuid         NOT NULL REFERENCES identity.users (id),
		   reviewer_email  varchar(255) NOT NULL,
		   total_members   integer      NOT NULL DEFAULT 0,
		   owners_count    integer      NOT NULL DEFAULT 0,
		   revoked_count   integer      NOT NULL DEFAULT 0,
		   notes           text         NOT NULL DEFAULT '',
		   member_snapshot jsonb        NOT NULL DEFAULT '[]'::jsonb,
		   next_due_at     timestamptz  NOT NULL,
		   reviewed_at     timestamptz  NOT NULL DEFAULT now()
		 )
;

-- startup statement 33
CREATE INDEX IF NOT EXISTS merchant_access_reviews_merchant_idx
		   ON identity.merchant_access_reviews (merchant_id, reviewed_at DESC)
;

-- startup statement 34
CREATE OR REPLACE FUNCTION identity.prevent_audit_logs_mutation()
		 RETURNS trigger
		 LANGUAGE plpgsql
		 AS $$
		 BEGIN
		     -- Allow PostgreSQL FK ON DELETE SET NULL on merchant_id/actor_user_id
		     -- while keeping every audit log row and field strictly immutable.
		     IF TG_OP = 'UPDATE'
		        AND pg_trigger_depth() > 1
		        AND (to_jsonb(NEW) - 'merchant_id' - 'actor_user_id') IS NOT DISTINCT FROM (to_jsonb(OLD) - 'merchant_id' - 'actor_user_id')
		        AND (NEW.merchant_id IS NOT DISTINCT FROM OLD.merchant_id OR NEW.merchant_id IS NULL)
		        AND (NEW.actor_user_id IS NOT DISTINCT FROM OLD.actor_user_id OR NEW.actor_user_id IS NULL)
		     THEN
		         RETURN NEW;
		     END IF;
		     RAISE EXCEPTION 'audit_logs bersifat append-only (ISO 27001 A.8.15 / SEC-03): operasi % dilarang', TG_OP
		         USING ERRCODE = '55000';
		 END;
		 $$
;

-- startup statement 35
DO $$
		 BEGIN
		     IF NOT EXISTS (
		         SELECT 1 FROM pg_trigger
		         WHERE tgrelid = to_regclass('identity.audit_logs')
		           AND tgname = 'audit_logs_no_update_delete_trg'
		     ) THEN
		         CREATE TRIGGER audit_logs_no_update_delete_trg
		             BEFORE UPDATE OR DELETE ON identity.audit_logs
		             FOR EACH ROW
		             EXECUTE FUNCTION identity.prevent_audit_logs_mutation();
		     END IF;
		     IF NOT EXISTS (
		         SELECT 1 FROM pg_trigger
		         WHERE tgrelid = to_regclass('identity.audit_logs')
		           AND tgname = 'audit_logs_no_truncate_trg'
		     ) THEN
		         CREATE TRIGGER audit_logs_no_truncate_trg
		             BEFORE TRUNCATE ON identity.audit_logs
		             FOR EACH STATEMENT
		             EXECUTE FUNCTION identity.prevent_audit_logs_mutation();
		     END IF;
		 END $$
;

-- startup statement 36
CREATE INDEX IF NOT EXISTS audit_logs_action_time_idx ON identity.audit_logs (action, created_at DESC)
;

-- startup statement 37
ALTER TABLE identity.users ADD COLUMN IF NOT EXISTS username varchar(100)
;

-- startup statement 38
WITH candidates AS (
		    SELECT id,
		           lower(regexp_replace(split_part(email, '@', 1), '[^a-zA-Z0-9._-]', '', 'g')) AS base_uname,
		           row_number() OVER (
		               PARTITION BY lower(regexp_replace(split_part(email, '@', 1), '[^a-zA-Z0-9._-]', '', 'g'))
		               ORDER BY created_at ASC, id ASC
		           ) AS rn
		    FROM identity.users
		    WHERE username IS NULL OR btrim(username) = ''
		)
		UPDATE identity.users u
		SET username = CASE
		    WHEN c.base_uname = '' THEN 'user_' || substr(replace(u.id::text, '-', ''), 1, 8)
		    WHEN c.rn = 1 AND NOT EXISTS (
		        SELECT 1 FROM identity.users ex WHERE ex.id <> u.id AND lower(ex.username) = c.base_uname
		    ) THEN c.base_uname
		    ELSE c.base_uname || '_' || substr(replace(u.id::text, '-', ''), 1, 4)
		END
		FROM candidates c
		WHERE u.id = c.id
;

-- startup statement 39
CREATE UNIQUE INDEX IF NOT EXISTS users_username_lower_uq
		 ON identity.users (lower(username))
		 WHERE username IS NOT NULL AND btrim(username) <> ''
;

-- startup statement 40
CREATE TABLE IF NOT EXISTS identity.user_trusted_devices (
		    id                uuid PRIMARY KEY,
		    user_id           uuid         NOT NULL REFERENCES identity.users (id) ON DELETE CASCADE,
		    device_token_hash varchar(64)  NOT NULL,
		    device_label      varchar(160) NOT NULL DEFAULT 'Browser',
		    user_agent        text         NOT NULL DEFAULT '',
		    last_ip           varchar(64)  NOT NULL DEFAULT '',
		    trusted_at        timestamptz  NOT NULL DEFAULT now(),
		    last_used_at      timestamptz  NOT NULL DEFAULT now(),
		    expires_at        timestamptz  NOT NULL,
		    revoked_at        timestamptz,
		    CONSTRAINT user_trusted_devices_user_token_uq UNIQUE (user_id, device_token_hash)
		)
;

-- startup statement 41
CREATE INDEX IF NOT EXISTS user_trusted_devices_lookup_idx
		 ON identity.user_trusted_devices (user_id, device_token_hash)
		 WHERE revoked_at IS NULL
;

-- startup statement 42
CREATE TABLE IF NOT EXISTS identity.login_otp_challenges (
		    id           uuid PRIMARY KEY,
		    user_id      uuid         NOT NULL REFERENCES identity.users (id) ON DELETE CASCADE,
		    merchant_id  uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
		    email        varchar(320) NOT NULL,
		    otp_hash     varchar(64)  NOT NULL,
		    device_label varchar(160) NOT NULL DEFAULT 'Browser',
		    user_agent   text         NOT NULL DEFAULT '',
		    client_ip    varchar(64)  NOT NULL DEFAULT '',
		    attempts     integer      NOT NULL DEFAULT 0,
		    max_attempts integer      NOT NULL DEFAULT 5,
		    resend_count integer      NOT NULL DEFAULT 0,
		    last_sent_at timestamptz  NOT NULL DEFAULT now(),
		    expires_at   timestamptz  NOT NULL,
		    consumed_at  timestamptz,
		    created_at   timestamptz  NOT NULL DEFAULT now()
		)
;

-- startup statement 43
CREATE INDEX IF NOT EXISTS login_otp_challenges_user_created_idx
		 ON identity.login_otp_challenges (user_id, created_at DESC)
;

-- startup statement 44
CREATE TABLE IF NOT EXISTS identity.password_reset_tokens (
		    id           uuid         PRIMARY KEY,
		    user_id      uuid         NOT NULL REFERENCES identity.users (id) ON DELETE CASCADE,
		    email        varchar(320) NOT NULL,
		    token_hash   varchar(64)  NOT NULL UNIQUE,
		    requested_ip varchar(64)  NOT NULL DEFAULT '',
		    user_agent   text         NOT NULL DEFAULT '',
		    expires_at   timestamptz  NOT NULL,
		    used_at      timestamptz  NULL,
		    created_at   timestamptz  NOT NULL DEFAULT now()
		)
;

-- startup statement 45
CREATE INDEX IF NOT EXISTS password_reset_tokens_user_created_idx
		 ON identity.password_reset_tokens (user_id, created_at DESC)
;

-- startup statement 46
CREATE INDEX IF NOT EXISTS password_reset_tokens_email_created_idx
		 ON identity.password_reset_tokens (lower(email), created_at DESC)
;

-- startup statement 54
		CREATE TABLE IF NOT EXISTS commerce.order_stock_deduction_state (
		    merchant_id   uuid        PRIMARY KEY REFERENCES identity.merchants (id) ON DELETE CASCADE,
		    enabled_since timestamptz NOT NULL DEFAULT now()
		)
;

-- startup statement 55
		ALTER TABLE sync_conflicts DROP CONSTRAINT IF EXISTS sync_conflicts_resolution_strategy_check;
		ALTER TABLE sync_conflicts ADD CONSTRAINT sync_conflicts_resolution_strategy_check
		    CHECK (resolution_strategy IS NULL OR resolution_strategy IN ('KEEP_PROVIO', 'USE_SOURCE', 'MANUAL_REVIEW', 'AUTO_MATCHED'));
		CREATE UNIQUE INDEX IF NOT EXISTS sync_conflicts_open_inventory_uq
		    ON sync_conflicts (merchant_id, channel_account_id, variant_id)
		    WHERE conflict_type = 'INVENTORY_MISMATCH' AND status IN ('OPEN', 'MANUAL_REVIEW');
		-- F-02: the scheduler stacked FULL jobs (8,121 items each) faster than they
		-- finished, delaying order-driven (EVENT) pushes for hours. The backlog is
		-- cancelled (the scheduler enqueues a fresh FULL push on its next tick) and at
		-- most one scheduled job per merchant may be active from now on.
		UPDATE sync_job_items i SET status = 'CANCELLED', updated_at = now()
		FROM sync_jobs j
		WHERE i.job_id = j.id AND i.status = 'PENDING'
		  AND j.trigger_type = 'SCHEDULED' AND j.status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED')
		  AND j.created_at < now() - interval '30 minutes';
		UPDATE sync_jobs SET status = 'CANCELLED', finished_at = now(), locked_until = NULL, updated_at = now()
		WHERE trigger_type = 'SCHEDULED' AND status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED')
		  AND created_at < now() - interval '30 minutes';
		-- Concurrent ticks (several API instances) leave only the newest active job.
		UPDATE sync_job_items i SET status = 'CANCELLED', updated_at = now()
		FROM sync_jobs j
		WHERE i.job_id = j.id AND i.status = 'PENDING'
		  AND j.trigger_type = 'SCHEDULED' AND j.status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED')
		  AND EXISTS (SELECT 1 FROM sync_jobs n WHERE n.merchant_id = j.merchant_id AND n.trigger_type = 'SCHEDULED'
		              AND n.status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED') AND (n.created_at, n.id) > (j.created_at, j.id));
		UPDATE sync_jobs j SET status = 'CANCELLED', finished_at = now(), locked_until = NULL, updated_at = now()
		WHERE j.trigger_type = 'SCHEDULED' AND j.status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED')
		  AND EXISTS (SELECT 1 FROM sync_jobs n WHERE n.merchant_id = j.merchant_id AND n.trigger_type = 'SCHEDULED'
		              AND n.status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED') AND (n.created_at, n.id) > (j.created_at, j.id));
		CREATE UNIQUE INDEX IF NOT EXISTS sync_jobs_one_active_scheduled_uq
		    ON sync_jobs (merchant_id)
		    WHERE trigger_type = 'SCHEDULED' AND status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED');
;

-- startup statement 56
-- 0030: complete stock lifecycle (audit P1: F-02, F-04, F-05, F-06, F-07, F-10).

-- F-05: order lines whose goods come back (marketplace return or failed
-- delivery). Receiving posts CUSTOMER_RETURN (and STOCK_DAMAGE for damaged
-- units) through the Inventory Engine.
CREATE TABLE IF NOT EXISTS commerce.order_returns (
    id              uuid         PRIMARY KEY,
    merchant_id     uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    order_id        uuid         NOT NULL REFERENCES commerce.orders (id) ON DELETE CASCADE,
    variant_id      uuid         NOT NULL REFERENCES inventory.product_variants (id) ON DELETE CASCADE,
    warehouse_id    uuid         REFERENCES inventory.warehouses (id),
    channel_code    varchar(30)  NOT NULL,
    order_sn        varchar(100) NOT NULL,
    source          varchar(20)  NOT NULL CHECK (source IN ('RETURN', 'FAILED_DELIVERY')),
    qty_expected    integer      NOT NULL CHECK (qty_expected > 0),
    qty_sellable    integer      NOT NULL DEFAULT 0 CHECK (qty_sellable >= 0),
    qty_damaged     integer      NOT NULL DEFAULT 0 CHECK (qty_damaged >= 0),
    status          varchar(20)  NOT NULL DEFAULT 'AWAITING' CHECK (status IN ('AWAITING', 'RECEIVED', 'CLOSED')),
    commit_entry_id uuid,
    note            varchar(500),
    handled_by      varchar(100),
    handled_at      timestamptz,
    created_at      timestamptz  NOT NULL DEFAULT now(),
    updated_at      timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT order_returns_line_uq UNIQUE (merchant_id, order_id, variant_id),
    CONSTRAINT order_returns_qty_ck CHECK (qty_sellable + qty_damaged <= qty_expected)
);
CREATE INDEX IF NOT EXISTS order_returns_status_idx ON commerce.order_returns (merchant_id, status, created_at DESC);

-- F-10: a SKU whose push to a channel fails permanently is skipped by
-- automatic jobs until retry_after (or until a push succeeds).
CREATE TABLE IF NOT EXISTS inventory.sync_quarantine (
    id              uuid         PRIMARY KEY,
    merchant_id     uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    variant_id      uuid         NOT NULL,
    channel_code    varchar(30)  NOT NULL,
    internal_sku    varchar(120) NOT NULL,
    error_code      varchar(60)  NOT NULL,
    error_message   text         NOT NULL,
    failure_count   integer      NOT NULL DEFAULT 1,
    first_failed_at timestamptz  NOT NULL DEFAULT now(),
    last_failed_at  timestamptz  NOT NULL DEFAULT now(),
    retry_after     timestamptz  NOT NULL,
    status          varchar(20)  NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'RELEASED')),
    released_at     timestamptz,
    release_reason  varchar(200),
    released_by     varchar(100),
    created_at      timestamptz  NOT NULL DEFAULT now(),
    updated_at      timestamptz  NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS sync_quarantine_active_uq
    ON inventory.sync_quarantine (merchant_id, variant_id, channel_code) WHERE status = 'ACTIVE';

-- F-07: order status webhooks queued for processing, with the channel's
-- update_time to drop events older than the stored order.
CREATE TABLE IF NOT EXISTS commerce.channel_order_events (
    id                uuid         PRIMARY KEY,
    merchant_id       uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    channel_code      varchar(30)  NOT NULL,
    external_shop_id  varchar(60)  NOT NULL,
    external_event_id varchar(200) NOT NULL,
    order_sn          varchar(100) NOT NULL,
    event_status      varchar(40),
    event_update_time timestamptz,
    received_at       timestamptz  NOT NULL DEFAULT now(),
    status            varchar(20)  NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'PROCESSED', 'STALE', 'FAILED')),
    attempts          integer      NOT NULL DEFAULT 0,
    last_error        text,
    processed_at      timestamptz,
    CONSTRAINT channel_order_events_uq UNIQUE (channel_code, external_event_id)
);
CREATE INDEX IF NOT EXISTS channel_order_events_pending_idx
    ON commerce.channel_order_events (received_at) WHERE status = 'PENDING';
;

-- startup statement 58
-- 0031: working stock opname (cycle count / full count) on the tables of 0011.
-- The variance of an item is measured against on_hand at the moment the item
-- was counted (system_qty_at_count), so orders shipped while the warehouse is
-- counting do not show up as false differences. Approval posts the variance as
-- STOCK_COUNT_ADJUSTMENT through the Inventory Engine.
ALTER TABLE inventory.stock_opnames
    ADD COLUMN IF NOT EXISTS category_filter varchar(200),
    ADD COLUMN IF NOT EXISTS blind_count     boolean      NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS notes           varchar(500),
    ADD COLUMN IF NOT EXISTS submitted_at    timestamptz,
    ADD COLUMN IF NOT EXISTS submitted_by    uuid REFERENCES identity.users (id),
    ADD COLUMN IF NOT EXISTS decision_note   varchar(500),
    ADD COLUMN IF NOT EXISTS cancelled_at    timestamptz,
    ADD COLUMN IF NOT EXISTS updated_at      timestamptz  NOT NULL DEFAULT now();

ALTER TABLE inventory.stock_opname_items
    ADD COLUMN IF NOT EXISTS system_qty_at_count integer,
    ADD COLUMN IF NOT EXISTS note                varchar(300),
    ADD COLUMN IF NOT EXISTS adjusted_qty        integer,
    ADD COLUMN IF NOT EXISTS adjustment_entry_id uuid;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'inventory' AND table_name = 'stock_opname_items' AND column_name = 'variance_qty'
          AND generation_expression LIKE '%system_qty_at_count%') THEN
        ALTER TABLE inventory.stock_opname_items DROP COLUMN IF EXISTS variance_qty;
        ALTER TABLE inventory.stock_opname_items ADD COLUMN variance_qty integer
            GENERATED ALWAYS AS (counted_qty - COALESCE(system_qty_at_count, system_qty)) STORED;
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS stock_opname_items_variant_uq ON inventory.stock_opname_items (opname_id, variant_id);
CREATE INDEX IF NOT EXISTS stock_opname_items_last_count_idx ON inventory.stock_opname_items (merchant_id, variant_id, counted_at DESC);
CREATE INDEX IF NOT EXISTS stock_opnames_status_idx ON inventory.stock_opnames (merchant_id, status, started_at DESC);
;

-- startup statement 59
ALTER TABLE inventory.stock_adjustments
    ADD COLUMN IF NOT EXISTS decision_note varchar(500),
    ADD COLUMN IF NOT EXISTS updated_at    timestamptz NOT NULL DEFAULT now();

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'stock_adjustments_dual_control_chk') THEN
        ALTER TABLE inventory.stock_adjustments DROP CONSTRAINT stock_adjustments_dual_control_chk;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS stock_adjustments_status_idx
    ON inventory.stock_adjustments (merchant_id, status, requested_at DESC);
;

-- startup statement 60
-- 0032: HPP (unit cost) management in PROViO Procure.
-- product_variants.cost_price stays the single HPP used by PROViO Insight,
-- stock opname and margins; this adds how it is determined and its history.
--
-- The API applies this file at every start, so each ALTER only runs when
-- something is missing: an ALTER TABLE takes an exclusive lock even when it
-- changes nothing, and would block (or deadlock with) live traffic.
CREATE TABLE IF NOT EXISTS procure.cost_settings (
    merchant_id      uuid        PRIMARY KEY REFERENCES identity.merchants (id) ON DELETE CASCADE,
    method           varchar(20) NOT NULL DEFAULT 'AVERAGE' CHECK (method IN ('AVERAGE', 'LAST_PURCHASE', 'MANUAL')),
    include_tax      boolean     NOT NULL DEFAULT true,
    include_shipping boolean     NOT NULL DEFAULT true,
    updated_by       uuid REFERENCES identity.users (id) ON DELETE SET NULL,
    updated_at       timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS procure.variant_cost_history (
    id                 uuid          PRIMARY KEY,
    merchant_id        uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    variant_id         uuid          NOT NULL REFERENCES inventory.product_variants (id) ON DELETE CASCADE,
    old_cost           numeric(15,2) NOT NULL,
    new_cost           numeric(15,2) NOT NULL,
    source             varchar(20)   NOT NULL
                       CHECK (source IN ('MANUAL', 'IMPORT', 'GRN_AVERAGE', 'GRN_LAST', 'LAST_PURCHASE')),
    reference_type     varchar(40),
    reference_id       varchar(100),
    qty                integer,
    unit_purchase_cost numeric(15,2),
    stock_before       integer,
    note               varchar(500),
    actor_id           uuid REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at         timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS variant_cost_history_time_idx ON procure.variant_cost_history (merchant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS variant_cost_history_variant_idx ON procure.variant_cost_history (merchant_id, variant_id, created_at DESC);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = 'inventory' AND table_name = 'product_variants' AND column_name = 'cost_source') THEN
        ALTER TABLE inventory.product_variants ADD COLUMN cost_source varchar(20);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = 'inventory' AND table_name = 'product_variants' AND column_name = 'cost_updated_at') THEN
        ALTER TABLE inventory.product_variants ADD COLUMN cost_updated_at timestamptz;
    END IF;
    -- Landed unit cost of each receipt line (unit price ± allocated PO
    -- discount, tax and shipping): the "last purchase cost" of a SKU.
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = 'procure' AND table_name = 'goods_receiving_items' AND column_name = 'landed_unit_cost') THEN
        ALTER TABLE procure.goods_receiving_items ADD COLUMN landed_unit_cost numeric(15,2);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_indexes WHERE schemaname = 'procure' AND indexname = 'goods_receiving_items_variant_idx') THEN
        CREATE INDEX goods_receiving_items_variant_idx ON procure.goods_receiving_items (merchant_id, variant_id);
    END IF;
    -- History outlives users: deleting a user keeps the rows, without the actor
    -- (tables created before this rule had a plain foreign key).
    IF EXISTS (SELECT 1 FROM pg_constraint
               WHERE conname = 'variant_cost_history_actor_id_fkey' AND confdeltype <> 'n') THEN
        ALTER TABLE procure.variant_cost_history DROP CONSTRAINT variant_cost_history_actor_id_fkey;
        ALTER TABLE procure.variant_cost_history ADD CONSTRAINT variant_cost_history_actor_id_fkey
            FOREIGN KEY (actor_id) REFERENCES identity.users (id) ON DELETE SET NULL;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_constraint
               WHERE conname = 'cost_settings_updated_by_fkey' AND confdeltype <> 'n') THEN
        ALTER TABLE procure.cost_settings DROP CONSTRAINT cost_settings_updated_by_fkey;
        ALTER TABLE procure.cost_settings ADD CONSTRAINT cost_settings_updated_by_fkey
            FOREIGN KEY (updated_by) REFERENCES identity.users (id) ON DELETE SET NULL;
    END IF;
END $$;
;

-- startup statement 61
-- 0033: supplier profile. Contact details become optional; website, the
-- products a supplier sells (name, category, links) and the "Cash Lunas"
-- (CASH, paid in full) payment term are added.
-- Applied at every API start: each ALTER only runs when still needed, so a
-- start never locks the suppliers table for nothing.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema = 'procure' AND table_name = 'suppliers' AND column_name = 'contact_person' AND is_nullable = 'NO') THEN
        ALTER TABLE procure.suppliers
            ALTER COLUMN contact_person DROP NOT NULL,
            ALTER COLUMN phone DROP NOT NULL,
            ALTER COLUMN email DROP NOT NULL,
            ALTER COLUMN address DROP NOT NULL;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = 'procure' AND table_name = 'suppliers' AND column_name = 'website') THEN
        ALTER TABLE procure.suppliers
            ADD COLUMN website          varchar(300),
            ADD COLUMN product_name     varchar(300),
            ADD COLUMN product_category varchar(200),
            ADD COLUMN product_links    jsonb NOT NULL DEFAULT '[]'::jsonb;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint
                   WHERE conname = 'suppliers_payment_terms_check' AND pg_get_constraintdef(oid) LIKE '%CASH%') THEN
        ALTER TABLE procure.suppliers DROP CONSTRAINT IF EXISTS suppliers_payment_terms_check;
        ALTER TABLE procure.suppliers ADD CONSTRAINT suppliers_payment_terms_check
            CHECK (payment_terms IN ('CASH', 'COD', 'CBD', 'NET_7', 'NET_14', 'NET_30', 'NET_45', 'NET_60'));
    END IF;
END $$;
;

-- startup statement 62
CREATE TABLE IF NOT EXISTS identity.approval_settings (
    merchant_id       uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    module            varchar(40)   NOT NULL,
    enabled           boolean       NOT NULL DEFAULT true,
    separate_approver boolean       NOT NULL DEFAULT true,
    threshold         numeric(16,2) NOT NULL DEFAULT 0 CHECK (threshold >= 0),
    updated_by        uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    updated_at        timestamptz   NOT NULL DEFAULT now(),
    PRIMARY KEY (merchant_id, module)
);

-- Dual control on purchase orders is now a merchant setting enforced by the
-- application (approval_settings), so the fixed database check goes.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'purchase_orders_dual_control_chk') THEN
        ALTER TABLE procure.purchase_orders DROP CONSTRAINT purchase_orders_dual_control_chk;
    END IF;
END $$;
;

-- startup statement 63
ALTER TABLE sync_jobs ADD COLUMN IF NOT EXISTS seller_store_id uuid
;

-- startup statement 64
ALTER TABLE channel_accounts ADD COLUMN IF NOT EXISTS name_locked boolean NOT NULL DEFAULT false;
;

-- startup statement 65
CREATE TABLE IF NOT EXISTS procure.purchase_order_costs (
    id             uuid          PRIMARY KEY,
    merchant_id    uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    po_id          uuid          NOT NULL REFERENCES procure.purchase_orders (id) ON DELETE CASCADE,
    cost_type      varchar(30)   NOT NULL
                   CHECK (cost_type IN ('IMPORT_SHIPPING', 'LOCAL_SHIPPING', 'CUSTOMS', 'INSURANCE', 'HANDLING', 'OTHER')),
    description    varchar(500)  NULL,
    vendor         varchar(200)  NULL,
    reference      varchar(100)  NULL,
    cost_date      date          NOT NULL,
    amount         numeric(16,2) NOT NULL CHECK (amount > 0),
    include_in_hpp boolean       NOT NULL DEFAULT true,
    -- true once the cost is in an HPP (adjusted on received units or used by a
    -- goods receipt); it can no longer be deleted then.
    applied        boolean       NOT NULL DEFAULT false,
    created_by     uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at     timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS purchase_order_costs_po_idx ON procure.purchase_order_costs (merchant_id, po_id);

-- HPP history source LANDED_COST: an additional PO cost on received units.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_constraint
               WHERE conname = 'variant_cost_history_source_check'
                 AND pg_get_constraintdef(oid) NOT LIKE '%LANDED_COST%') THEN
        ALTER TABLE procure.variant_cost_history DROP CONSTRAINT variant_cost_history_source_check;
        ALTER TABLE procure.variant_cost_history ADD CONSTRAINT variant_cost_history_source_check
            CHECK (source IN ('MANUAL', 'IMPORT', 'GRN_AVERAGE', 'GRN_LAST', 'LAST_PURCHASE', 'LANDED_COST'));
    END IF;
END $$;
;

-- startup statement 66
ALTER TABLE procure.purchase_orders ADD COLUMN IF NOT EXISTS seller_store_id uuid REFERENCES commerce.seller_stores (id) ON DELETE SET NULL
;

-- startup statement 67
ALTER TABLE procure.purchase_orders ADD COLUMN IF NOT EXISTS order_reference varchar(200)
;

-- startup statement 68
CREATE INDEX IF NOT EXISTS purchase_orders_store_idx ON procure.purchase_orders (merchant_id, seller_store_id)
;

-- startup statement 69
-- PROViO Finance idempotent startup schema (0054)

CREATE SCHEMA IF NOT EXISTS finance;
CREATE SCHEMA IF NOT EXISTS insight;

DO $$
DECLARE
    tbl text;
BEGIN
    FOREACH tbl IN ARRAY ARRAY['calculation_types', 'cost_categories', 'cost_source_types', 'costs'] LOOP
        IF EXISTS (
            SELECT 1
            FROM pg_class c
            JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'insight' AND c.relname = tbl AND c.relkind = 'r'
        ) AND NOT EXISTS (
            SELECT 1
            FROM pg_class c
            JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'finance' AND c.relname = tbl AND c.relkind = 'r'
        ) THEN
            EXECUTE format('ALTER TABLE insight.%I SET SCHEMA finance', tbl);
        END IF;
    END LOOP;
END $$;

CREATE TABLE IF NOT EXISTS finance.calculation_types (
    id          bigserial    PRIMARY KEY,
    code        varchar(50)  NOT NULL UNIQUE,
    name        varchar(100) NOT NULL,
    description text         NULL,
    created_at  timestamp    DEFAULT now()
);

CREATE TABLE IF NOT EXISTS finance.cost_categories (
    id          bigserial    PRIMARY KEY,
    name        varchar(100) NOT NULL UNIQUE,
    description text         NULL,
    created_at  timestamp    DEFAULT now()
);

CREATE TABLE IF NOT EXISTS finance.cost_source_types (
    id          bigserial    PRIMARY KEY,
    code        varchar(50)  NOT NULL UNIQUE,
    name        varchar(100) NOT NULL,
    description text         NULL,
    is_active   boolean      DEFAULT true,
    created_at  timestamp    DEFAULT CURRENT_TIMESTAMP,
    updated_at  timestamp    DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO finance.calculation_types (code, name, description) VALUES
    ('PER_ORDER', 'Per Order', 'Biaya dihitung setiap pesanan'),
    ('PER_MONTH', 'Per Bulan', 'Biaya dihitung bulanan'),
    ('TOTAL_REVENUE', 'Total Pendapatan', 'Biaya dihitung berdasarkan pendapatan')
ON CONFLICT (code) DO NOTHING;

INSERT INTO finance.cost_categories (name, description) VALUES
    ('Biaya Operasional', 'Biaya operasional bisnis'),
    ('Biaya Pengemasan', 'Biaya packing dan packaging'),
    ('Biaya Keuangan', 'Biaya administrasi dan transaksi keuangan'),
    ('Biaya Teknologi', 'Biaya sistem, server, aplikasi, dan tools'),
    ('Biaya Lainnya', 'Biaya di luar kategori utama'),
    ('Biaya Marketplace', 'Biaya marketplace lainnya')
ON CONFLICT (name) DO NOTHING;

INSERT INTO finance.cost_source_types (code, name, is_active) VALUES
    ('SHOPEE', 'Biaya Platform Shopee', true),
    ('INTERNAL', 'Biaya Operasional', true)
ON CONFLICT (code) DO NOTHING;

CREATE TABLE IF NOT EXISTS finance.costs (
    id                  bigserial    PRIMARY KEY,
    merchant_id         uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id     uuid         NULL,
    name                varchar(150) NOT NULL,
    category_id         bigint       NOT NULL REFERENCES finance.cost_categories (id),
    calculation_type_id bigint       NOT NULL REFERENCES finance.calculation_types (id),
    value               numeric      DEFAULT 0,
    notes               text         NULL,
    is_active           boolean      DEFAULT true,
    created_at          timestamp    DEFAULT now(),
    updated_at          timestamp    DEFAULT now(),
    cost_source_type_id bigint       NULL REFERENCES finance.cost_source_types (id),
    value_type          varchar      NULL,
    target_parent_skus  text[]       NOT NULL DEFAULT '{}'
);

ALTER TABLE finance.costs ADD COLUMN IF NOT EXISTS seller_store_id uuid NULL;
ALTER TABLE finance.costs ADD COLUMN IF NOT EXISTS target_parent_skus text[] NOT NULL DEFAULT '{}';
DO $$ BEGIN
    ALTER TABLE finance.costs
        ADD CONSTRAINT finance_costs_seller_store_fk
        FOREIGN KEY (seller_store_id, merchant_id)
        REFERENCES commerce.seller_stores (id, seller_id) ON DELETE CASCADE;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE INDEX IF NOT EXISTS finance_costs_merchant_idx ON finance.costs (merchant_id);
CREATE INDEX IF NOT EXISTS finance_costs_store_idx ON finance.costs (merchant_id, seller_store_id);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'insight' AND c.relname = 'calculation_types' AND c.relkind = 'r'
    ) THEN
        EXECUTE 'CREATE OR REPLACE VIEW insight.calculation_types AS SELECT * FROM finance.calculation_types';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'insight' AND c.relname = 'cost_categories' AND c.relkind = 'r'
    ) THEN
        EXECUTE 'CREATE OR REPLACE VIEW insight.cost_categories AS SELECT * FROM finance.cost_categories';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'insight' AND c.relname = 'cost_source_types' AND c.relkind = 'r'
    ) THEN
        EXECUTE 'CREATE OR REPLACE VIEW insight.cost_source_types AS SELECT * FROM finance.cost_source_types';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'insight' AND c.relname = 'costs' AND c.relkind = 'r'
    ) THEN
        EXECUTE 'CREATE OR REPLACE VIEW insight.costs AS SELECT * FROM finance.costs';
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS finance.expense_entries (
    id              uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    entry_code      varchar(40)   NOT NULL,
    merchant_id     uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id uuid          NULL,
    category_id     bigint        NOT NULL REFERENCES finance.cost_categories (id),
    entry_date      date          NOT NULL DEFAULT CURRENT_DATE,
    title           varchar(180)  NOT NULL,
    vendor          varchar(140)  NOT NULL DEFAULT '',
    payment_method  varchar(60)   NOT NULL DEFAULT 'BANK_TRANSFER',
    amount          numeric(16,2) NOT NULL CHECK (amount >= 0),
    status          varchar(24)   NOT NULL DEFAULT 'POSTED'
                    CHECK (status IN ('DRAFT', 'POSTED', 'VOID')),
    reference_no    varchar(100)  NOT NULL DEFAULT '',
    notes           text          NOT NULL DEFAULT '',
    created_by      uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at      timestamptz   NOT NULL DEFAULT now(),
    updated_at      timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, entry_code)
);

DO $$ BEGIN
    ALTER TABLE finance.expense_entries
        ADD CONSTRAINT finance_expense_entries_store_fk
        FOREIGN KEY (seller_store_id, merchant_id)
        REFERENCES commerce.seller_stores (id, seller_id) ON DELETE CASCADE;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE INDEX IF NOT EXISTS finance_expense_entries_merchant_date_idx
    ON finance.expense_entries (merchant_id, entry_date DESC);
CREATE INDEX IF NOT EXISTS finance_expense_entries_store_date_idx
    ON finance.expense_entries (merchant_id, seller_store_id, entry_date DESC);

CREATE TABLE IF NOT EXISTS finance.audit_logs (
    id            uuid        PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id   uuid        NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    actor_user_id uuid        NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    action        varchar(80) NOT NULL,
    entity_type   varchar(60) NOT NULL,
    entity_id     varchar(80) NOT NULL DEFAULT '',
    payload       jsonb       NOT NULL DEFAULT '{}'::jsonb,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_audit_logs_merchant_time_idx
    ON finance.audit_logs (merchant_id, created_at DESC);

-- ============================================================================
-- Profit Management & Profit Allocation (Ledger-based, Idempotent, Versioned)
-- ============================================================================

CREATE TABLE IF NOT EXISTS finance.profit_allocation_categories (
    id          uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    code        varchar(40)   NOT NULL,
    name        varchar(100)  NOT NULL,
    description text          NOT NULL DEFAULT '',
    percentage  numeric(6,2)  NOT NULL DEFAULT 0 CHECK (percentage >= 0 AND percentage <= 100),
    priority    integer       NOT NULL DEFAULT 10,
    is_active   boolean       NOT NULL DEFAULT true,
    is_system   boolean       NOT NULL DEFAULT false,
    created_at  timestamptz   NOT NULL DEFAULT now(),
    updated_at  timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, code)
);

CREATE TABLE IF NOT EXISTS finance.profit_allocation_rules (
    id                   uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id          uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    version              integer       NOT NULL DEFAULT 1,
    frequency            varchar(20)   NOT NULL DEFAULT 'MONTHLY'
                         CHECK (frequency IN ('DAILY', 'WEEKLY', 'MONTHLY')),
    auto_enabled         boolean       NOT NULL DEFAULT false,
    min_profit_threshold numeric(16,2) NOT NULL DEFAULT 0,
    min_cash_reserve     numeric(16,2) NOT NULL DEFAULT 0,
    basis                varchar(40)   NOT NULL DEFAULT 'REALIZED_NET_PROFIT',
    effective_date       date          NOT NULL DEFAULT CURRENT_DATE,
    created_by           uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at           timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, version)
);

CREATE TABLE IF NOT EXISTS finance.profit_allocations (
    id                uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id       uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    idempotency_key   varchar(120)  NOT NULL,
    allocation_date   date          NOT NULL DEFAULT CURRENT_DATE,
    period_from       date          NOT NULL,
    period_to         date          NOT NULL,
    period_label      varchar(60)   NOT NULL DEFAULT '',
    net_profit_amount numeric(16,2) NOT NULL CHECK (net_profit_amount > 0),
    status            varchar(20)   NOT NULL DEFAULT 'POSTED'
                      CHECK (status IN ('POSTED', 'REVERSED')),
    rule_version      integer       NOT NULL DEFAULT 1,
    rule_snapshot     jsonb         NOT NULL DEFAULT '{}'::jsonb,
    approved_by       uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    approved_by_name  varchar(120)  NOT NULL DEFAULT '',
    notes             text          NOT NULL DEFAULT '',
    reversed_at       timestamptz   NULL,
    created_at        timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, idempotency_key)
);

CREATE TABLE IF NOT EXISTS finance.profit_allocation_ledger (
    id            uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id   uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    allocation_id uuid          NULL REFERENCES finance.profit_allocations (id) ON DELETE SET NULL,
    category_id   uuid          NULL REFERENCES finance.profit_allocation_categories (id) ON DELETE SET NULL,
    category_code varchar(40)   NOT NULL,
    category_name varchar(100)  NOT NULL,
    entry_type    varchar(20)   NOT NULL CHECK (entry_type IN ('ALLOCATION', 'REVERSAL', 'WITHDRAWAL', 'ADJUSTMENT')),
    percentage    numeric(6,2)  NOT NULL DEFAULT 0,
    amount        numeric(16,2) NOT NULL,
    notes         text          NOT NULL DEFAULT '',
    created_by    uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at    timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_profit_ledger_merchant_cat_idx
    ON finance.profit_allocation_ledger (merchant_id, category_code, created_at DESC);

CREATE TABLE IF NOT EXISTS finance.profit_distributions (
    id              uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id     uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    recipient_name  varchar(120)  NOT NULL,
    ownership_pct   numeric(6,2)  NOT NULL DEFAULT 100 CHECK (ownership_pct > 0 AND ownership_pct <= 100),
    amount          numeric(16,2) NOT NULL CHECK (amount > 0),
    status          varchar(24)   NOT NULL DEFAULT 'PENDING_APPROVAL'
                    CHECK (status IN ('PENDING_APPROVAL', 'APPROVED', 'PAID', 'CANCELLED')),
    approved_by     uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    approved_name   varchar(120)  NOT NULL DEFAULT '',
    approved_at     timestamptz   NULL,
    paid_at         timestamptz   NULL,
    notes           text          NOT NULL DEFAULT '',
    created_by      uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at      timestamptz   NOT NULL DEFAULT now(),
    updated_at      timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_profit_distributions_merchant_idx
    ON finance.profit_distributions (merchant_id, created_at DESC);

ALTER TABLE finance.profit_allocations ADD COLUMN IF NOT EXISTS seller_store_id uuid NULL;
ALTER TABLE finance.profit_allocation_ledger ADD COLUMN IF NOT EXISTS seller_store_id uuid NULL;
CREATE INDEX IF NOT EXISTS finance_profit_allocations_store_period_idx
    ON finance.profit_allocations (merchant_id, seller_store_id, period_from, period_to);
CREATE INDEX IF NOT EXISTS finance_profit_ledger_store_cat_idx
    ON finance.profit_allocation_ledger (merchant_id, seller_store_id, category_code, created_at DESC);

-- ============================================================================
-- Asset Management (Current, Fixed, Intangible, Depreciation, Maintenance,
-- Transfers, Disposal, and Double-Entry Asset Journals)
-- ============================================================================

CREATE TABLE IF NOT EXISTS finance.assets (
    id                       uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id              uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id          uuid          NULL,
    asset_code               varchar(64)   NOT NULL,
    asset_class              varchar(24)   NOT NULL CHECK (asset_class IN ('CURRENT', 'FIXED', 'INTANGIBLE')),
    category                 varchar(64)   NOT NULL,
    name                     varchar(180)  NOT NULL,
    description              text          NOT NULL DEFAULT '',
    acquisition_date         date          NOT NULL DEFAULT CURRENT_DATE,
    purchase_cost            numeric(16,2) NOT NULL DEFAULT 0 CHECK (purchase_cost >= 0),
    acquisition_cost         numeric(16,2) NOT NULL DEFAULT 0 CHECK (acquisition_cost >= 0),
    useful_life_months       int           NOT NULL DEFAULT 0 CHECK (useful_life_months >= 0),
    residual_value           numeric(16,2) NOT NULL DEFAULT 0 CHECK (residual_value >= 0),
    depreciation_method      varchar(32)   NOT NULL DEFAULT 'STRAIGHT_LINE'
                             CHECK (depreciation_method IN ('STRAIGHT_LINE', 'DECLINING_BALANCE', 'DOUBLE_DECLINING', 'UNITS_OF_PRODUCTION', 'NONE')),
    depreciation_start_date  date          NULL,
    accumulated_depreciation numeric(16,2) NOT NULL DEFAULT 0 CHECK (accumulated_depreciation >= 0),
    net_book_value           numeric(16,2) NOT NULL DEFAULT 0,
    fair_value               numeric(16,2) NULL,
    location                 varchar(120)  NOT NULL DEFAULT '',
    department               varchar(120)  NOT NULL DEFAULT '',
    responsible_person       varchar(120)  NOT NULL DEFAULT '',
    condition                varchar(24)   NOT NULL DEFAULT 'GOOD'
                             CHECK (condition IN ('GOOD', 'FAIR', 'POOR', 'DAMAGED')),
    status                   varchar(24)   NOT NULL DEFAULT 'ACTIVE'
                             CHECK (status IN ('ACTIVE', 'INACTIVE', 'MAINTENANCE', 'DISPOSED')),
    warranty_expires_at      date          NULL,
    expiration_date          date          NULL,
    license_info             text          NOT NULL DEFAULT '',
    ownership_info           text          NOT NULL DEFAULT '',
    photo_url                text          NOT NULL DEFAULT '',
    document_url             text          NOT NULL DEFAULT '',
    created_by               uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at               timestamptz   NOT NULL DEFAULT now(),
    updated_at               timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, asset_code)
);

CREATE INDEX IF NOT EXISTS finance_assets_merchant_class_idx
    ON finance.assets (merchant_id, asset_class, status, created_at DESC);

CREATE TABLE IF NOT EXISTS finance.asset_depreciation_logs (
    id                  uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id         uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    asset_id            uuid          NOT NULL REFERENCES finance.assets (id) ON DELETE CASCADE,
    period_ym           varchar(7)    NOT NULL,
    depreciation_amount numeric(16,2) NOT NULL CHECK (depreciation_amount >= 0),
    accumulated_after   numeric(16,2) NOT NULL DEFAULT 0,
    nbv_after           numeric(16,2) NOT NULL DEFAULT 0,
    method              varchar(32)   NOT NULL,
    journal_ref         varchar(64)   NOT NULL DEFAULT '',
    created_by          uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at          timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (asset_id, period_ym)
);

CREATE INDEX IF NOT EXISTS finance_asset_depr_merchant_idx
    ON finance.asset_depreciation_logs (merchant_id, period_ym DESC, created_at DESC);

CREATE TABLE IF NOT EXISTS finance.asset_maintenances (
    id                    uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id           uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    asset_id              uuid          NOT NULL REFERENCES finance.assets (id) ON DELETE CASCADE,
    maintenance_type      varchar(24)   NOT NULL DEFAULT 'PREVENTIVE'
                          CHECK (maintenance_type IN ('PREVENTIVE', 'CORRECTIVE')),
    maintenance_date      date          NOT NULL DEFAULT CURRENT_DATE,
    next_maintenance_date date          NULL,
    cost                  numeric(16,2) NOT NULL DEFAULT 0 CHECK (cost >= 0),
    provider              varchar(160)  NOT NULL DEFAULT '',
    notes                 text          NOT NULL DEFAULT '',
    created_by            uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at            timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_asset_maint_merchant_idx
    ON finance.asset_maintenances (merchant_id, maintenance_date DESC);

CREATE TABLE IF NOT EXISTS finance.asset_transfers (
    id                  uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id         uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    asset_id            uuid          NOT NULL REFERENCES finance.assets (id) ON DELETE CASCADE,
    previous_location   varchar(120)  NOT NULL DEFAULT '',
    new_location        varchar(120)  NOT NULL DEFAULT '',
    previous_department varchar(120)  NOT NULL DEFAULT '',
    new_department      varchar(120)  NOT NULL DEFAULT '',
    previous_pic        varchar(120)  NOT NULL DEFAULT '',
    new_pic             varchar(120)  NOT NULL DEFAULT '',
    transfer_date       date          NOT NULL DEFAULT CURRENT_DATE,
    reason              text          NOT NULL DEFAULT '',
    approved_by         varchar(120)  NOT NULL DEFAULT '',
    created_by          uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at          timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_asset_transfers_merchant_idx
    ON finance.asset_transfers (merchant_id, transfer_date DESC);

CREATE TABLE IF NOT EXISTS finance.asset_disposals (
    id                       uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id              uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    asset_id                 uuid          NOT NULL REFERENCES finance.assets (id) ON DELETE CASCADE,
    disposal_type            varchar(24)   NOT NULL
                             CHECK (disposal_type IN ('SALE', 'WRITE_OFF', 'DONATION', 'RETIREMENT', 'LOSS')),
    disposal_date            date          NOT NULL DEFAULT CURRENT_DATE,
    original_cost            numeric(16,2) NOT NULL DEFAULT 0,
    accumulated_depreciation numeric(16,2) NOT NULL DEFAULT 0,
    net_book_value           numeric(16,2) NOT NULL DEFAULT 0,
    disposal_value           numeric(16,2) NOT NULL DEFAULT 0,
    gain_loss                numeric(16,2) NOT NULL DEFAULT 0,
    approval_status          varchar(24)   NOT NULL DEFAULT 'APPROVED'
                             CHECK (approval_status IN ('PENDING', 'APPROVED', 'REJECTED')),
    approved_by              varchar(120)  NOT NULL DEFAULT '',
    notes                    text          NOT NULL DEFAULT '',
    created_by               uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at               timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_asset_disposals_merchant_idx
    ON finance.asset_disposals (merchant_id, disposal_date DESC);

CREATE TABLE IF NOT EXISTS finance.asset_journal_entries (
    id             uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id    uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    journal_ref    varchar(64)   NOT NULL,
    entry_date     date          NOT NULL DEFAULT CURRENT_DATE,
    account_debit  varchar(120)  NOT NULL,
    account_credit varchar(120)  NOT NULL,
    amount         numeric(16,2) NOT NULL CHECK (amount >= 0),
    entity_type    varchar(40)   NOT NULL DEFAULT 'ASSET',
    entity_id      uuid          NULL,
    description    text          NOT NULL DEFAULT '',
    created_by     uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at     timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_asset_journals_merchant_idx
    ON finance.asset_journal_entries (merchant_id, entry_date DESC, created_at DESC);

-- ============================================================================
-- Liability Management (AP, Short-term, Long-term, Loans, Tax, Accrued,
-- Installments, Payments, and Double-Entry Liability Journals)
-- ============================================================================

CREATE TABLE IF NOT EXISTS finance.liabilities (
    id                 uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id        uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id    uuid          NULL,
    liability_code     varchar(64)   NOT NULL,
    liability_class    varchar(24)   NOT NULL CHECK (liability_class IN ('CURRENT', 'NON_CURRENT')),
    liability_type     varchar(24)   NOT NULL CHECK (liability_type IN ('AP', 'SHORT_TERM', 'LONG_TERM', 'LOAN', 'TAX', 'ACCRUED')),
    category           varchar(80)   NOT NULL,
    name               varchar(180)  NOT NULL,
    creditor_name      varchar(160)  NOT NULL DEFAULT '',
    invoice_number     varchar(80)   NOT NULL DEFAULT '',
    po_number          varchar(80)   NOT NULL DEFAULT '',
    grn_number         varchar(80)   NOT NULL DEFAULT '',
    contract_number    varchar(80)   NOT NULL DEFAULT '',
    issue_date         date          NOT NULL DEFAULT CURRENT_DATE,
    due_date           date          NOT NULL DEFAULT CURRENT_DATE,
    maturity_date      date          NULL,
    tax_period         varchar(32)   NOT NULL DEFAULT '',
    accrual_period     varchar(32)   NOT NULL DEFAULT '',
    original_amount    numeric(16,2) NOT NULL DEFAULT 0 CHECK (original_amount >= 0),
    paid_amount        numeric(16,2) NOT NULL DEFAULT 0 CHECK (paid_amount >= 0),
    outstanding_amount numeric(16,2) NOT NULL DEFAULT 0 CHECK (outstanding_amount >= 0),
    interest_rate      numeric(7,4)  NOT NULL DEFAULT 0 CHECK (interest_rate >= 0),
    interest_method    varchar(24)   NOT NULL DEFAULT 'NONE'
                       CHECK (interest_method IN ('FLAT', 'EFFECTIVE', 'ANNUITY', 'FIXED', 'NONE')),
    tenure_months      int           NOT NULL DEFAULT 0 CHECK (tenure_months >= 0),
    monthly_installment numeric(16,2) NOT NULL DEFAULT 0 CHECK (monthly_installment >= 0),
    payment_frequency  varchar(24)   NOT NULL DEFAULT 'MONTHLY',
    payment_terms      varchar(64)   NOT NULL DEFAULT '',
    priority           varchar(16)   NOT NULL DEFAULT 'MEDIUM'
                       CHECK (priority IN ('CRITICAL', 'HIGH', 'MEDIUM', 'LOW')),
    collateral_info    text          NOT NULL DEFAULT '',
    document_url       text          NOT NULL DEFAULT '',
    notes              text          NOT NULL DEFAULT '',
    status             varchar(24)   NOT NULL DEFAULT 'APPROVED'
                       CHECK (status IN ('DRAFT', 'PENDING_APPROVAL', 'APPROVED', 'PARTIALLY_PAID', 'PAID', 'OVERDUE', 'CANCELLED')),
    created_by         uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at         timestamptz   NOT NULL DEFAULT now(),
    updated_at         timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, liability_code)
);

CREATE INDEX IF NOT EXISTS finance_liabilities_merchant_idx
    ON finance.liabilities (merchant_id, liability_type, status, due_date);

CREATE UNIQUE INDEX IF NOT EXISTS finance_liabilities_dup_invoice_uidx
    ON finance.liabilities (merchant_id, LOWER(creditor_name), LOWER(invoice_number))
    WHERE invoice_number <> '' AND status <> 'CANCELLED';

CREATE TABLE IF NOT EXISTS finance.liability_installments (
    id                 uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id        uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    liability_id       uuid          NOT NULL REFERENCES finance.liabilities (id) ON DELETE CASCADE,
    installment_no     int           NOT NULL CHECK (installment_no > 0),
    due_date           date          NOT NULL,
    principal_amount   numeric(16,2) NOT NULL DEFAULT 0 CHECK (principal_amount >= 0),
    interest_amount    numeric(16,2) NOT NULL DEFAULT 0 CHECK (interest_amount >= 0),
    total_amount       numeric(16,2) NOT NULL DEFAULT 0 CHECK (total_amount >= 0),
    paid_amount        numeric(16,2) NOT NULL DEFAULT 0 CHECK (paid_amount >= 0),
    outstanding_amount numeric(16,2) NOT NULL DEFAULT 0 CHECK (outstanding_amount >= 0),
    status             varchar(24)   NOT NULL DEFAULT 'UNPAID'
                       CHECK (status IN ('UNPAID', 'PARTIALLY_PAID', 'PAID', 'OVERDUE')),
    paid_at            timestamptz   NULL,
    created_at         timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (liability_id, installment_no)
);

CREATE INDEX IF NOT EXISTS finance_liability_installments_due_idx
    ON finance.liability_installments (merchant_id, due_date, status);

CREATE TABLE IF NOT EXISTS finance.liability_payments (
    id               uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id      uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    liability_id     uuid          NOT NULL REFERENCES finance.liabilities (id) ON DELETE CASCADE,
    installment_id   uuid          NULL REFERENCES finance.liability_installments (id) ON DELETE SET NULL,
    idempotency_key  varchar(120)  NOT NULL,
    payment_date     date          NOT NULL DEFAULT CURRENT_DATE,
    payment_method   varchar(40)   NOT NULL DEFAULT 'BANK_TRANSFER',
    bank_account     varchar(120)  NOT NULL DEFAULT '',
    principal_paid   numeric(16,2) NOT NULL DEFAULT 0 CHECK (principal_paid >= 0),
    interest_paid    numeric(16,2) NOT NULL DEFAULT 0 CHECK (interest_paid >= 0),
    penalty_paid     numeric(16,2) NOT NULL DEFAULT 0 CHECK (penalty_paid >= 0),
    total_paid       numeric(16,2) NOT NULL DEFAULT 0 CHECK (total_paid > 0),
    reference_number varchar(80)   NOT NULL DEFAULT '',
    status           varchar(24)   NOT NULL DEFAULT 'PAID'
                     CHECK (status IN ('PENDING', 'APPROVED', 'PAID', 'REVERSED')),
    notes            text          NOT NULL DEFAULT '',
    created_by       uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at       timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, idempotency_key)
);

CREATE INDEX IF NOT EXISTS finance_liability_payments_merchant_idx
    ON finance.liability_payments (merchant_id, payment_date DESC, created_at DESC);

CREATE TABLE IF NOT EXISTS finance.liability_journal_entries (
    id             uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id    uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    journal_ref    varchar(64)   NOT NULL,
    entry_date     date          NOT NULL DEFAULT CURRENT_DATE,
    account_debit  varchar(120)  NOT NULL,
    account_credit varchar(120)  NOT NULL,
    amount         numeric(16,2) NOT NULL CHECK (amount >= 0),
    entity_type    varchar(40)   NOT NULL DEFAULT 'LIABILITY',
    entity_id      uuid          NULL,
    description    text          NOT NULL DEFAULT '',
    created_by     uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at     timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_liability_journals_merchant_idx
    ON finance.liability_journal_entries (merchant_id, entry_date DESC, created_at DESC);

-- ============================================================================
-- Cash Flow Management (Accounts, Inflow/Outflow/Transfer Transactions,
-- Budgets, and Bank Reconciliation)
-- ============================================================================

CREATE TABLE IF NOT EXISTS finance.cash_accounts (
    id               uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id      uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id  uuid          NULL,
    account_name     varchar(140)  NOT NULL,
    account_number   varchar(64)   NOT NULL DEFAULT '',
    bank_name        varchar(100)  NOT NULL DEFAULT '',
    account_type     varchar(32)   NOT NULL DEFAULT 'OPERATIONAL_BANK'
                     CHECK (account_type IN ('CASH_ON_HAND', 'MAIN_BANK', 'OPERATIONAL_BANK', 'SAVINGS', 'PETTY_CASH', 'PAYMENT_GATEWAY', 'MARKETPLACE_SETTLEMENT', 'OTHER')),
    opening_balance  numeric(16,2) NOT NULL DEFAULT 0,
    current_balance  numeric(16,2) NOT NULL DEFAULT 0,
    reserved_balance numeric(16,2) NOT NULL DEFAULT 0 CHECK (reserved_balance >= 0),
    currency         varchar(8)    NOT NULL DEFAULT 'IDR',
    is_active        boolean       NOT NULL DEFAULT true,
    created_by       uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at       timestamptz   NOT NULL DEFAULT now(),
    updated_at       timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_cash_accounts_merchant_idx
    ON finance.cash_accounts (merchant_id, is_active, created_at DESC);

CREATE TABLE IF NOT EXISTS finance.cash_transactions (
    id                     uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id            uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id        uuid          NULL,
    tx_code                varchar(64)   NOT NULL,
    idempotency_key        varchar(120)  NOT NULL,
    tx_date                date          NOT NULL DEFAULT CURRENT_DATE,
    direction              varchar(16)   NOT NULL CHECK (direction IN ('INFLOW', 'OUTFLOW', 'TRANSFER')),
    activity_type          varchar(24)   NOT NULL CHECK (activity_type IN ('OPERATING', 'INVESTING', 'FINANCING', 'INTERNAL_TRANSFER')),
    category               varchar(80)   NOT NULL,
    description            text          NOT NULL DEFAULT '',
    counterparty           varchar(140)  NOT NULL DEFAULT '',
    reference_number       varchar(80)   NOT NULL DEFAULT '',
    payment_method         varchar(40)   NOT NULL DEFAULT 'BANK_TRANSFER',
    account_id             uuid          NULL REFERENCES finance.cash_accounts (id) ON DELETE SET NULL,
    destination_account_id uuid          NULL REFERENCES finance.cash_accounts (id) ON DELETE SET NULL,
    amount                 numeric(16,2) NOT NULL CHECK (amount > 0),
    transfer_fee           numeric(16,2) NOT NULL DEFAULT 0 CHECK (transfer_fee >= 0),
    currency               varchar(8)    NOT NULL DEFAULT 'IDR',
    exchange_rate          numeric(14,6) NOT NULL DEFAULT 1,
    status                 varchar(20)   NOT NULL DEFAULT 'POSTED'
                           CHECK (status IN ('POSTED', 'SCHEDULED', 'REVERSED')),
    is_reconciled          boolean       NOT NULL DEFAULT false,
    reconciled_at          timestamptz   NULL,
    notes                  text          NOT NULL DEFAULT '',
    created_by             uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at             timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, tx_code),
    UNIQUE (merchant_id, idempotency_key)
);

CREATE INDEX IF NOT EXISTS finance_cash_tx_merchant_date_idx
    ON finance.cash_transactions (merchant_id, tx_date DESC, created_at DESC);

CREATE TABLE IF NOT EXISTS finance.cash_budgets (
    id              uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id     uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id uuid          NULL,
    period_ym       varchar(7)    NOT NULL,
    direction       varchar(16)   NOT NULL CHECK (direction IN ('INFLOW', 'OUTFLOW')),
    activity_type   varchar(24)   NOT NULL DEFAULT 'OPERATING',
    category        varchar(80)   NOT NULL,
    department      varchar(80)   NOT NULL DEFAULT 'General',
    planned_amount  numeric(16,2) NOT NULL CHECK (planned_amount >= 0),
    notes           text          NOT NULL DEFAULT '',
    created_by      uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at      timestamptz   NOT NULL DEFAULT now(),
    updated_at      timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_cash_budgets_merchant_idx
    ON finance.cash_budgets (merchant_id, period_ym DESC);

CREATE TABLE IF NOT EXISTS finance.cash_reconciliations (
    id                     uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id            uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    account_id             uuid          NOT NULL REFERENCES finance.cash_accounts (id) ON DELETE CASCADE,
    reconciliation_date    date          NOT NULL DEFAULT CURRENT_DATE,
    book_balance           numeric(16,2) NOT NULL DEFAULT 0,
    bank_statement_balance numeric(16,2) NOT NULL DEFAULT 0,
    difference             numeric(16,2) NOT NULL DEFAULT 0,
    matched_count          int           NOT NULL DEFAULT 0,
    unmatched_count        int           NOT NULL DEFAULT 0,
    status                 varchar(24)   NOT NULL DEFAULT 'CONFIRMED'
                           CHECK (status IN ('CONFIRMED', 'DISCREPANCY')),
    notes                  text          NOT NULL DEFAULT '',
    confirmed_by           varchar(120)  NOT NULL DEFAULT '',
    created_at             timestamptz   NOT NULL DEFAULT now()
);

ALTER TABLE finance.liability_payments
    ADD COLUMN IF NOT EXISTS cash_account_id uuid NULL REFERENCES finance.cash_accounts (id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS finance_cash_recon_merchant_idx
    ON finance.cash_reconciliations (merchant_id, reconciliation_date DESC);

ALTER TABLE identity.merchant_users
    ALTER COLUMN allowed_modules SET DEFAULT ARRAY['PROVIO', 'PROCURE', 'INSIGHT', 'GROWTH', 'FINANCE']::text[];

UPDATE identity.merchant_users mu
SET allowed_modules = array_append(mu.allowed_modules, 'FINANCE')
FROM identity.merchant_roles mr
WHERE mr.id = mu.role_id
  AND mr.merchant_id = mu.merchant_id
  AND NOT ('FINANCE' = ANY(COALESCE(mu.allowed_modules, '{}')))
  AND (
      'INSIGHT' = ANY(COALESCE(mu.allowed_modules, '{}'))
      OR UPPER(COALESCE(mr.code, '')) IN ('OWNER', 'BUSINESS_OWNER', 'SUPER_ADMIN', 'OPERATIONS_ADMIN', 'FINANCE_MANAGER')
  );

CREATE TABLE IF NOT EXISTS finance.listing_price_updates (
    id                  uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id         uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    channel_account_id  uuid          NOT NULL,
    channel_variant_id  uuid          NOT NULL,
    master_variant_id   uuid          NULL,
    external_sku        varchar(120)  NOT NULL DEFAULT '',
    product_name        varchar(300)  NOT NULL DEFAULT '',
    variant_name        varchar(200)  NOT NULL DEFAULT '',
    old_price           numeric(16,2) NOT NULL DEFAULT 0,
    new_price           numeric(16,2) NOT NULL DEFAULT 0,
    created_at          timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS finance_listing_price_updates_account_idx
    ON finance.listing_price_updates (merchant_id, channel_account_id, created_at DESC);

-- Dashboard & Finance HPP / Wallet performance indexes (0072)
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'insight' AND c.relname = 'product_cost' AND c.relkind = 'r'
    ) THEN
        EXECUTE 'CREATE INDEX IF NOT EXISTS insight_product_cost_merchant_variant_idx ON insight.product_cost (merchant_id, variant_id) WHERE variant_id IS NOT NULL AND cogs > 0';
    END IF;
    IF EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'procure' AND c.relname = 'purchase_order_items' AND c.relkind = 'r'
    ) THEN
        EXECUTE 'CREATE INDEX IF NOT EXISTS purchase_order_items_latest_cost_idx ON procure.purchase_order_items (merchant_id, variant_id, created_at DESC) WHERE unit_cost > 0';
    END IF;
    IF EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'finance' AND c.relname = 'wallet_transactions' AND c.relkind = 'r'
    ) THEN
        EXECUTE 'CREATE INDEX IF NOT EXISTS wallet_transactions_merchant_occurred_idx ON finance.wallet_transactions (merchant_id, occurred_at DESC) WHERE effective = true';
    END IF;
END $$;

DROP INDEX IF EXISTS commerce.orders_merchant_order_date_idx;
;

-- startup statement 70
-- Embedded idempotent schema for PROViO Commerce (migrations 0055 & 0074).
CREATE SCHEMA IF NOT EXISTS commerce;

INSERT INTO commerce.sales_channels (id, code, name, category, rate_limit_per_min)
VALUES ('01970000-0000-7000-8100-000000000008', 'OFFLINE_POS', 'Offline POS', 'POS', 1200)
ON CONFLICT (code) DO NOTHING;

CREATE TABLE IF NOT EXISTS commerce.pos_registers (
    id                     uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id            uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id        uuid          NULL,
    warehouse_id           uuid          NULL,
    register_code          varchar(40)   NOT NULL,
    register_name          varchar(140)  NOT NULL,
    sub_channel            varchar(30)   NOT NULL DEFAULT 'WALK_IN'
                           CHECK (sub_channel IN ('WALK_IN', 'WHATSAPP', 'B2B', 'EVENT')),
    default_payment_method varchar(30)   NOT NULL DEFAULT 'CASH',
    default_mdr_pct        numeric(6,3)  NOT NULL DEFAULT 0 CHECK (default_mdr_pct >= 0 AND default_mdr_pct <= 100),
    auto_deduct_stock      boolean       NOT NULL DEFAULT true,
    is_active              boolean       NOT NULL DEFAULT true,
    created_at             timestamptz   NOT NULL DEFAULT now(),
    updated_at             timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, register_code)
);

DO $$ BEGIN
    ALTER TABLE commerce.pos_registers
        ADD CONSTRAINT commerce_pos_registers_store_fk
        FOREIGN KEY (seller_store_id, merchant_id)
        REFERENCES commerce.seller_stores (id, seller_id) ON DELETE CASCADE;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
    ALTER TABLE commerce.pos_registers
        ADD CONSTRAINT commerce_pos_registers_wh_fk
        FOREIGN KEY (warehouse_id, merchant_id)
        REFERENCES inventory.warehouses (id, merchant_id) ON DELETE SET NULL;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE INDEX IF NOT EXISTS commerce_pos_registers_merchant_idx
    ON commerce.pos_registers (merchant_id, seller_store_id);

CREATE TABLE IF NOT EXISTS commerce.customers (
    id              uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id     uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id uuid          NULL,
    customer_code   varchar(40)   NOT NULL,
    name            varchar(160)  NOT NULL,
    phone           varchar(40)   NOT NULL DEFAULT '',
    email           varchar(160)  NOT NULL DEFAULT '',
    city            varchar(120)  NOT NULL DEFAULT '',
    segment         varchar(30)   NOT NULL DEFAULT 'RETAIL'
                    CHECK (segment IN ('RETAIL', 'RESELLER', 'B2B', 'VIP')),
    total_orders    integer       NOT NULL DEFAULT 0 CHECK (total_orders >= 0),
    total_spent     numeric(16,2) NOT NULL DEFAULT 0 CHECK (total_spent >= 0),
    last_order_at   timestamptz   NULL,
    notes           text          NOT NULL DEFAULT '',
    created_at      timestamptz   NOT NULL DEFAULT now(),
    updated_at      timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, customer_code)
);

DO $$ BEGIN
    ALTER TABLE commerce.customers
        ADD CONSTRAINT commerce_customers_store_fk
        FOREIGN KEY (seller_store_id, merchant_id)
        REFERENCES commerce.seller_stores (id, seller_id) ON DELETE SET NULL;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE INDEX IF NOT EXISTS commerce_customers_merchant_idx
    ON commerce.customers (merchant_id, name);
CREATE INDEX IF NOT EXISTS commerce_customers_phone_idx
    ON commerce.customers (merchant_id, phone);

CREATE TABLE IF NOT EXISTS commerce.offline_transactions (
    id                   uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    order_id             uuid          NOT NULL UNIQUE REFERENCES commerce.orders (id) ON DELETE CASCADE,
    merchant_id          uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id      uuid          NULL,
    warehouse_id         uuid          NULL,
    register_id          uuid          NULL REFERENCES commerce.pos_registers (id) ON DELETE SET NULL,
    customer_id          uuid          NULL REFERENCES commerce.customers (id) ON DELETE SET NULL,
    invoice_no           varchar(120)  NOT NULL,
    sub_channel          varchar(30)   NOT NULL DEFAULT 'WALK_IN'
                         CHECK (sub_channel IN ('WALK_IN', 'WHATSAPP', 'B2B', 'EVENT')),
    customer_name        varchar(160)  NOT NULL DEFAULT '',
    customer_phone       varchar(40)   NOT NULL DEFAULT '',
    city                 varchar(120)  NOT NULL DEFAULT '',
    payment_method       varchar(30)   NOT NULL DEFAULT 'CASH',
    payment_status       varchar(20)   NOT NULL DEFAULT 'PAID'
                         CHECK (payment_status IN ('PAID', 'TEMPO', 'VOID')),
    due_date             date          NULL,
    reference_no         varchar(100)  NOT NULL DEFAULT '',
    gross_amount         numeric(16,2) NOT NULL DEFAULT 0 CHECK (gross_amount >= 0),
    discount_amount      numeric(16,2) NOT NULL DEFAULT 0 CHECK (discount_amount >= 0),
    buyer_shipping_fee   numeric(15,2) NOT NULL DEFAULT 0 CHECK (buyer_shipping_fee >= 0),
    seller_shipping_cost numeric(15,2) NOT NULL DEFAULT 0 CHECK (seller_shipping_cost >= 0),
    payment_fee          numeric(15,2) NOT NULL DEFAULT 0 CHECK (payment_fee >= 0),
    net_amount           numeric(16,2) NOT NULL DEFAULT 0 CHECK (net_amount >= 0),
    deduct_stock         boolean       NOT NULL DEFAULT true,
    notes                text          NOT NULL DEFAULT '',
    cashier_user_id      uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    cashier_email        varchar(180)  NOT NULL DEFAULT '',
    paid_at              timestamptz   NULL,
    voided_at            timestamptz   NULL,
    void_reason          varchar(300)  NOT NULL DEFAULT '',
    created_at           timestamptz   NOT NULL DEFAULT now(),
    updated_at           timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, invoice_no)
);

DO $$ BEGIN
    ALTER TABLE commerce.offline_transactions
        ADD CONSTRAINT commerce_offline_txn_store_fk
        FOREIGN KEY (seller_store_id, merchant_id)
        REFERENCES commerce.seller_stores (id, seller_id) ON DELETE SET NULL;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE INDEX IF NOT EXISTS commerce_offline_txn_merchant_created_idx
    ON commerce.offline_transactions (merchant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS commerce_offline_txn_store_status_idx
    ON commerce.offline_transactions (merchant_id, seller_store_id, payment_status);

CREATE TABLE IF NOT EXISTS commerce.channel_policies (
    id                   uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id          uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id      uuid          NOT NULL,
    channel_code         varchar(50)   NOT NULL,
    is_enabled           boolean       NOT NULL DEFAULT true,
    default_mdr_pct      numeric(6,3)  NOT NULL DEFAULT 0 CHECK (default_mdr_pct >= 0 AND default_mdr_pct <= 100),
    auto_confirm_payment boolean       NOT NULL DEFAULT true,
    price_markup_pct     numeric(6,2)  NOT NULL DEFAULT 0,
    updated_at           timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (merchant_id, seller_store_id, channel_code)
);

DO $$ BEGIN
    ALTER TABLE commerce.channel_policies
        ADD CONSTRAINT commerce_channel_policies_store_fk
        FOREIGN KEY (seller_store_id, merchant_id)
        REFERENCES commerce.seller_stores (id, seller_id) ON DELETE CASCADE;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE TABLE IF NOT EXISTS commerce.channel_allocation_rules (
    id                 uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id        uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id    uuid          NULL,
    rule_name          varchar(160)  NOT NULL,
    scope_type         varchar(20)   NOT NULL DEFAULT 'GLOBAL'
                       CHECK (scope_type IN ('GLOBAL', 'CATEGORY', 'WAREHOUSE', 'SKU')),
    scope_value        varchar(200)  NOT NULL DEFAULT '',
    channel_code       varchar(40)   NOT NULL
                       CHECK (channel_code IN ('ALL', 'SHOPEE', 'TIKTOK_SHOP', 'TOKOPEDIA', 'LOOPA', 'LAZADA', 'SHOPIFY')),
    strategy_mode      varchar(20)   NOT NULL DEFAULT 'PERCENT'
                       CHECK (strategy_mode IN ('FULL_SHARED', 'PERCENT', 'FIXED_CAP')),
    allocation_pct     integer       NOT NULL DEFAULT 100 CHECK (allocation_pct >= 0 AND allocation_pct <= 100),
    max_units          integer       NULL CHECK (max_units IS NULL OR max_units >= 0),
    safety_buffer      integer       NOT NULL DEFAULT 0 CHECK (safety_buffer >= 0),
    low_stock_cutoff   integer       NOT NULL DEFAULT 0 CHECK (low_stock_cutoff >= 0),
    priority           integer       NOT NULL DEFAULT 1 CHECK (priority >= 1 AND priority <= 10),
    auto_reallocate    boolean       NOT NULL DEFAULT true,
    status             varchar(20)   NOT NULL DEFAULT 'ACTIVE'
                       CHECK (status IN ('ACTIVE', 'PAUSED')),
    notes              varchar(400)  NOT NULL DEFAULT '',
    created_by         uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at         timestamptz   NOT NULL DEFAULT now(),
    updated_at         timestamptz   NOT NULL DEFAULT now()
);

DO $$ BEGIN
    ALTER TABLE commerce.channel_allocation_rules
        ADD CONSTRAINT commerce_channel_alloc_rules_store_fk
        FOREIGN KEY (seller_store_id, merchant_id)
        REFERENCES commerce.seller_stores (id, seller_id) ON DELETE CASCADE;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE INDEX IF NOT EXISTS commerce_channel_alloc_rules_merchant_idx
    ON commerce.channel_allocation_rules (merchant_id, status, priority ASC, updated_at DESC);

CREATE TABLE IF NOT EXISTS commerce.audit_logs (
    id            uuid        PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id   uuid        NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    actor_user_id uuid        NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    action        varchar(80) NOT NULL,
    entity_type   varchar(60) NOT NULL,
    entity_id     varchar(80) NOT NULL DEFAULT '',
    payload       jsonb       NOT NULL DEFAULT '{}'::jsonb,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS commerce_audit_logs_merchant_time_idx
    ON commerce.audit_logs (merchant_id, created_at DESC);

CREATE OR REPLACE FUNCTION commerce.prevent_audit_logs_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'commerce.audit_logs is append-only and cannot be modified or deleted';
END;
$$;

DROP TRIGGER IF EXISTS commerce_audit_logs_immutable_trg ON commerce.audit_logs;
CREATE TRIGGER commerce_audit_logs_immutable_trg
    BEFORE UPDATE OR DELETE ON commerce.audit_logs
    FOR EACH ROW EXECUTE FUNCTION commerce.prevent_audit_logs_mutation();

CREATE OR REPLACE VIEW commerce.unified_sales_ledger AS
SELECT
    o.id AS order_id,
    o.merchant_id,
    o.seller_store_id,
    ss.store_code,
    ss.store_name,
    o.warehouse_id,
    w.code AS warehouse_code,
    sc.code AS channel_code,
    sc.name AS channel_name,
    sc.category AS channel_category,
    COALESCE(ot.sub_channel, sc.code) AS sub_channel,
    COALESCE(ca.store_name, ss.store_name, sc.name) AS channel_account_name,
    o.external_order_sn,
    o.order_status,
    COALESCE(ot.payment_status, CASE WHEN COALESCE(mfd.verification_status, 'ESTIMATED') = 'CONFIRMED' THEN 'PAID' ELSE 'PENDING_ESCROW' END) AS settlement_status,
    COALESCE(o.payment_method, sc.name) AS payment_method,
    COALESCE(ot.customer_name, o.buyer_username, o.customer_masked, '') AS customer_name,
    o.shipping_city,
    o.buyer_paid_amount,
    COALESCE(mfd.commission_fee, 0) + COALESCE(mfd.service_fee, 0) + COALESCE(mfd.seller_transaction_fee, 0) AS total_channel_fees,
    COALESCE(mfd.seller_discount, 0) AS seller_discount,
    mfd.escrow_amount AS settled_amount,
    o.order_date,
    o.completed_at,
    o.created_at
FROM commerce.orders o
JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
LEFT JOIN commerce.seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
LEFT JOIN inventory.warehouses w ON w.id = o.warehouse_id AND w.merchant_id = o.merchant_id
LEFT JOIN commerce.channel_accounts ca ON ca.id = o.channel_account_id AND ca.merchant_id = o.merchant_id
LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
LEFT JOIN commerce.offline_transactions ot ON ot.order_id = o.id AND ot.merchant_id = o.merchant_id;

ALTER TABLE identity.merchant_users
    ALTER COLUMN allowed_modules SET DEFAULT ARRAY['PROVIO', 'COMMERCE', 'PROCURE', 'INSIGHT', 'GROWTH', 'FINANCE']::text[];

UPDATE identity.merchant_users mu
SET allowed_modules = array_append(mu.allowed_modules, 'COMMERCE')
FROM identity.merchant_roles mr
WHERE mr.id = mu.role_id
  AND mr.merchant_id = mu.merchant_id
  AND NOT ('COMMERCE' = ANY(COALESCE(mu.allowed_modules, '{}')))
  AND (
      'PROVIO' = ANY(COALESCE(mu.allowed_modules, '{}'))
      OR UPPER(COALESCE(mr.code, '')) IN ('OWNER', 'BUSINESS_OWNER', 'SUPER_ADMIN', 'OPERATIONS_ADMIN', 'CHANNEL_MANAGER', 'WAREHOUSE_MANAGER')
  );
;

-- startup statement 71
-- PROViO Insight: analytics tables moved from the PROViO database (schemas
-- "shopee" and "public") into the dedicated "insight" schema of PROVIO.
-- Every row belongs to one PROVIO merchant (merchant_id replaces PROViO's user_id).
-- Idempotent: also applied at API startup.

CREATE SCHEMA IF NOT EXISTS insight;
CREATE SCHEMA IF NOT EXISTS finance;

-- Lookup & cost tables moved to PROViO Finance (schema finance) with updatable
-- compatibility views in insight.* --------------------------------------------

DO $$
DECLARE
    tbl text;
BEGIN
    FOREACH tbl IN ARRAY ARRAY['calculation_types', 'cost_categories', 'cost_source_types', 'costs'] LOOP
        IF EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'insight' AND c.relname = tbl AND c.relkind = 'r'
        ) AND NOT EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'finance' AND c.relname = tbl AND c.relkind = 'r'
        ) THEN
            EXECUTE format('ALTER TABLE insight.%I SET SCHEMA finance', tbl);
        END IF;
    END LOOP;
END $$;

CREATE TABLE IF NOT EXISTS finance.calculation_types (
    id          bigserial    PRIMARY KEY,
    code        varchar(50)  NOT NULL UNIQUE,
    name        varchar(100) NOT NULL,
    description text         NULL,
    created_at  timestamp    DEFAULT now()
);

CREATE TABLE IF NOT EXISTS finance.cost_categories (
    id          bigserial    PRIMARY KEY,
    name        varchar(100) NOT NULL UNIQUE,
    description text         NULL,
    created_at  timestamp    DEFAULT now()
);

CREATE TABLE IF NOT EXISTS finance.cost_source_types (
    id          bigserial    PRIMARY KEY,
    code        varchar(50)  NOT NULL UNIQUE,
    name        varchar(100) NOT NULL,
    description text         NULL,
    is_active   boolean      DEFAULT true,
    created_at  timestamp    DEFAULT CURRENT_TIMESTAMP,
    updated_at  timestamp    DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO finance.calculation_types (code, name, description) VALUES
    ('PER_ORDER', 'Per Order', 'Biaya dihitung setiap pesanan'),
    ('PER_MONTH', 'Per Bulan', 'Biaya dihitung bulanan'),
    ('TOTAL_REVENUE', 'Total Pendapatan', 'Biaya dihitung berdasarkan pendapatan')
ON CONFLICT (code) DO NOTHING;

INSERT INTO finance.cost_categories (name, description) VALUES
    ('Biaya Operasional', 'Biaya operasional bisnis'),
    ('Biaya Pengemasan', 'Biaya packing dan packaging'),
    ('Biaya Keuangan', 'Biaya administrasi dan transaksi keuangan'),
    ('Biaya Teknologi', 'Biaya sistem, server, aplikasi, dan tools'),
    ('Biaya Lainnya', 'Biaya di luar kategori utama'),
    ('Biaya Marketplace', 'Biaya marketplace lainnya')
ON CONFLICT (name) DO NOTHING;

INSERT INTO finance.cost_source_types (code, name, is_active) VALUES
    ('SHOPEE', 'Biaya Platform Shopee', true),
    ('INTERNAL', 'Biaya Operasional', true)
ON CONFLICT (code) DO NOTHING;

CREATE TABLE IF NOT EXISTS finance.costs (
    id                  bigserial    PRIMARY KEY,
    merchant_id         uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id     uuid         NULL,
    name                varchar(150) NOT NULL,
    category_id         bigint       NOT NULL REFERENCES finance.cost_categories (id),
    calculation_type_id bigint       NOT NULL REFERENCES finance.calculation_types (id),
    value               numeric      DEFAULT 0,
    notes               text         NULL,
    is_active           boolean      DEFAULT true,
    created_at          timestamp    DEFAULT now(),
    updated_at          timestamp    DEFAULT now(),
    cost_source_type_id bigint       NULL REFERENCES finance.cost_source_types (id),
    value_type          varchar      NULL,
    target_parent_skus  text[]       NOT NULL DEFAULT '{}'
);
CREATE INDEX IF NOT EXISTS finance_costs_merchant_idx ON finance.costs (merchant_id);
ALTER TABLE finance.costs ADD COLUMN IF NOT EXISTS seller_store_id uuid NULL;
ALTER TABLE finance.costs ADD COLUMN IF NOT EXISTS target_parent_skus text[] NOT NULL DEFAULT '{}';
DO $$ BEGIN
    ALTER TABLE finance.costs
        ADD CONSTRAINT finance_costs_seller_store_fk
        FOREIGN KEY (seller_store_id, merchant_id)
        REFERENCES commerce.seller_stores (id, seller_id) ON DELETE CASCADE;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;
CREATE INDEX IF NOT EXISTS finance_costs_store_idx ON finance.costs (merchant_id, seller_store_id);

CREATE OR REPLACE VIEW insight.calculation_types AS SELECT * FROM finance.calculation_types;
CREATE OR REPLACE VIEW insight.cost_categories AS SELECT * FROM finance.cost_categories;
CREATE OR REPLACE VIEW insight.cost_source_types AS SELECT * FROM finance.cost_source_types;
CREATE OR REPLACE VIEW insight.costs AS SELECT * FROM finance.costs;

-- ============================================================================
-- Analytics warehouse (filled by the Insight batch from PROVIO & procure schemas)
-- ============================================================================

-- Sales: one row per order item of Unified Order Management (all statuses), with
-- the order context the analyses need. Times are WIB wall-clock, as in the Shopee
-- export the PROViO queries were written for. Rebuilt per order by the batch.
CREATE TABLE IF NOT EXISTS insight.fact_order_lines (
    order_item_id            uuid         PRIMARY KEY,
    id                       bigint       GENERATED ALWAYS AS IDENTITY,
    merchant_id              uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    order_id                 uuid         NOT NULL,
    line_no                  integer      NOT NULL,
    order_sn                 varchar(100) NOT NULL,
    channel                  varchar(60)  NOT NULL,
    seller_store_id          uuid         NULL,
    store_name               varchar(200) NULL,
    order_status             varchar(30)  NOT NULL,
    external_status          varchar(40)  NULL,
    status_label             varchar(40)  NOT NULL,
    refund_status            varchar(30)  NULL,
    return_label             varchar(100) NOT NULL DEFAULT '',
    cancel_reason            varchar(300) NULL,
    cancelled_by             varchar(40)  NULL,
    created_at_wib           timestamp    NULL,
    paid_at_wib              timestamp    NULL,
    ship_by_at_wib           timestamp    NULL,
    shipped_at_wib           timestamp    NULL,
    completed_at_wib         timestamp    NULL,
    cancelled_at_wib         timestamp    NULL,
    payment_method           varchar(80)  NULL,
    shipping_carrier         varchar(120) NULL,
    buyer_username           varchar(140) NULL,
    city                     varchar(110) NULL,
    province                 varchar(110) NULL,
    product_id               uuid         NULL,
    variant_id               uuid         NULL,
    parent_sku               varchar(100) NULL,
    sku                      varchar(100) NULL,
    product_name             text         NULL,
    variation_name           varchar(200) NULL,
    category                 varchar(120) NULL,
    quantity                 integer      NOT NULL,
    returned_quantity        integer      NOT NULL DEFAULT 0,
    order_quantity           integer      NULL,
    item_weight_grams        integer      NULL,
    order_weight_grams       integer      NULL,
    original_price           numeric(18,2) NULL,
    deal_price               numeric(18,2) NULL,
    seller_discount          numeric(18,2) NULL,
    line_gross               numeric(18,2) NULL,
    line_net                 numeric(18,2) NULL,
    -- Share of this line in the order's net sales; allocation key for order-level money.
    line_share               numeric(12,8) NULL,
    order_buyer_paid         numeric(18,2) NULL,
    order_escrow             numeric(18,2) NULL,
    order_commission_fee     numeric(18,2) NULL,
    order_service_fee        numeric(18,2) NULL,
    order_transaction_fee    numeric(18,2) NULL,
    order_shipping_fee       numeric(18,2) NULL,
    order_shipping_rebate    numeric(18,2) NULL,
    order_estimated_shipping numeric(18,2) NULL,
    order_buyer_shipping_fee numeric(18,2) NULL,
    order_reverse_shipping   numeric(18,2) NULL,
    order_voucher_seller     numeric(18,2) NULL,
    order_voucher_shopee     numeric(18,2) NULL,
    order_coins              numeric(18,2) NULL,
    escrow_confirmed         boolean      NOT NULL DEFAULT false,
    source_updated_at        timestamptz  NOT NULL,
    loaded_at                timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS insight_fol_merchant_created_idx ON insight.fact_order_lines (merchant_id, created_at_wib);
CREATE INDEX IF NOT EXISTS insight_fol_merchant_order_idx ON insight.fact_order_lines (merchant_id, order_id);
CREATE INDEX IF NOT EXISTS insight_fol_merchant_store_created_idx ON insight.fact_order_lines (merchant_id, seller_store_id, created_at_wib);
CREATE INDEX IF NOT EXISTS insight_fol_merchant_status_idx ON insight.fact_order_lines (merchant_id, status_label);
CREATE INDEX IF NOT EXISTS insight_fol_merchant_product_idx ON insight.fact_order_lines (merchant_id, product_name, created_at_wib);
CREATE INDEX IF NOT EXISTS insight_fol_merchant_variant_idx ON insight.fact_order_lines (merchant_id, variation_name, created_at_wib);
CREATE INDEX IF NOT EXISTS insight_fol_merchant_sku_idx ON insight.fact_order_lines (merchant_id, sku);

-- Products: one row per PROVIO variant (master SKU).
CREATE TABLE IF NOT EXISTS insight.dim_products (
    variant_id     uuid         PRIMARY KEY,
    merchant_id    uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    product_id     uuid         NOT NULL,
    parent_sku     varchar(100) NULL,
    sku            varchar(100) NULL,
    product_name   text         NULL,
    variant_name   varchar(200) NULL,
    category       varchar(120) NULL,
    cost_price     numeric(18,2) NULL,
    -- Unit cost of the latest purchase order line of this variant (Procure).
    last_purchase_cost numeric(18,2) NULL,
    selling_price  numeric(18,2) NULL,
    weight_grams   integer      NULL,
    status         varchar(30)  NULL,
    created_at     timestamptz  NULL,
    loaded_at      timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS insight_dim_products_merchant_sku_idx ON insight.dim_products (merchant_id, sku);

-- Batch bookkeeping ----------------------------------------------------------

CREATE TABLE IF NOT EXISTS insight.batch_runs (
    id           bigint       GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    merchant_id  uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    mode         varchar(20)  NOT NULL,           -- INCREMENTAL | FULL
    trigger      varchar(20)  NOT NULL,           -- SCHEDULE | MANUAL | UPLOAD
    status       varchar(20)  NOT NULL,           -- SUCCESS | FAILED | SKIPPED
    started_at   timestamptz  NOT NULL,
    finished_at  timestamptz  NOT NULL,
    stats        jsonb        NOT NULL DEFAULT '{}'::jsonb,
    error        text         NULL
);
CREATE INDEX IF NOT EXISTS insight_batch_runs_merchant_idx ON insight.batch_runs (merchant_id, started_at DESC);

CREATE TABLE IF NOT EXISTS insight.batch_watermarks (
    merchant_id     uuid        NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    job             varchar(60) NOT NULL,
    high_watermark  timestamptz NULL,
    last_full_at    timestamptz NULL,
    updated_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (merchant_id, job)
);

-- Completeness of the source data per merchant, refreshed by every batch run.
CREATE TABLE IF NOT EXISTS insight.data_quality (
    merchant_id            uuid        PRIMARY KEY REFERENCES identity.merchants (id) ON DELETE CASCADE,
    computed_at            timestamptz NOT NULL DEFAULT now(),
    orders                 integer     NOT NULL DEFAULT 0,
    orders_completed       integer     NOT NULL DEFAULT 0,
    orders_cancelled       integer     NOT NULL DEFAULT 0,
    orders_with_ship_by    integer     NOT NULL DEFAULT 0,
    orders_need_ship_by    integer     NOT NULL DEFAULT 0,
    orders_with_shipped_at integer     NOT NULL DEFAULT 0,
    orders_need_shipped_at integer     NOT NULL DEFAULT 0,
    orders_with_carrier    integer     NOT NULL DEFAULT 0,
    orders_with_completed_at integer   NOT NULL DEFAULT 0,
    orders_with_escrow     integer     NOT NULL DEFAULT 0,
    orders_with_city       integer     NOT NULL DEFAULT 0,
    lines                  integer     NOT NULL DEFAULT 0,
    lines_with_variant     integer     NOT NULL DEFAULT 0,
    lines_with_cost        integer     NOT NULL DEFAULT 0,
    variants               integer     NOT NULL DEFAULT 0,
    variants_with_cost     integer     NOT NULL DEFAULT 0,
    ads_rows               integer     NOT NULL DEFAULT 0,
    first_order_at         timestamptz NULL,
    last_order_at          timestamptz NULL
);

-- Serving layer for the PROViO queries ------------------------------------------
-- The PROViO analyses read the columns of the Shopee order export. orders_detail
-- used to be an uploaded table; it is now a view over the completed orders of
-- fact_order_lines.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.tables
               WHERE table_schema = 'insight' AND table_name = 'orders_detail' AND table_type = 'BASE TABLE') THEN
        DROP TABLE insight.orders_detail;
    END IF;
END $$;

DROP VIEW IF EXISTS insight.orders_detail;
CREATE VIEW insight.orders_detail AS
SELECT f.id::int                                         AS id,
       f.merchant_id,
       f.order_sn::varchar(100)                          AS no_pesanan,
       f.status_label::varchar(100)                      AS status_pesanan,
       NULL::bpchar(1)                                   AS shipped_by_advance_fulfilment,
       f.return_label::varchar(100)                      AS status_pembatalan_pengembalian,
       NULL::varchar(100)                                AS no_resi,
       f.shipping_carrier::varchar(100)                  AS opsi_pengiriman,
       f.shipping_carrier::varchar(50)                   AS metode_pengiriman,
       f.ship_by_at_wib                                  AS batas_kirim,
       f.shipped_at_wib                                  AS waktu_pengiriman_diatur,
       f.created_at_wib                                  AS waktu_pesanan_dibuat,
       f.paid_at_wib                                     AS waktu_pembayaran,
       f.completed_at_wib                                AS waktu_pesanan_selesai,
       f.payment_method::varchar(50)                     AS metode_pembayaran,
       left(f.parent_sku, 50)::varchar(50)               AS sku_induk,
       f.product_name                                    AS nama_produk,
       left(f.sku, 50)::varchar(50)                      AS nomor_referensi_sku,
       left(f.variation_name, 100)::varchar(100)         AS nama_variasi,
       f.original_price::numeric(15,2)                   AS harga_awal,
       f.deal_price::numeric(15,2)                       AS harga_setelah_diskon,
       f.quantity                                        AS jumlah,
       f.returned_quantity                               AS returned_quantity,
       f.order_buyer_paid::numeric(15,2)                 AS dibayar_pembeli,
       (COALESCE(f.seller_discount, 0) + COALESCE(f.order_voucher_seller, 0) * COALESCE(f.line_share, 0))::numeric(15,2) AS total_diskon,
       f.seller_discount::numeric(15,2)                  AS diskon_dari_penjual,
       NULL::numeric(15,2)                               AS diskon_dari_shopee,
       f.order_voucher_seller::numeric(15,2)             AS voucher_penjual,
       f.order_voucher_shopee::numeric(15,2)             AS voucher_shopee,
       f.order_coins::numeric(15,2)                      AS cashback_koin,
       NULL::bpchar(1)                                   AS paket_diskon_flag,
       NULL::numeric(15,2)                               AS paket_diskon_shopee,
       NULL::numeric(15,2)                               AS paket_diskon_penjual,
       f.order_coins::numeric(15,2)                      AS potongan_koin_shopee,
       NULL::numeric(15,2)                               AS diskon_kartu_kredit,
       f.order_buyer_shipping_fee::numeric(15,2)         AS ongkir_dibayar_pembeli,
       f.order_shipping_rebate::numeric(15,2)            AS estimasi_potongan_ongkir,
       f.order_reverse_shipping::numeric(15,2)           AS ongkir_pengembalian,
       COALESCE(f.order_estimated_shipping, f.order_shipping_fee)::numeric(15,2) AS perkiraan_ongkir,
       f.order_buyer_paid::numeric(15,2)                 AS total_pembayaran,
       f.item_weight_grams                               AS berat_produk_gram,
       f.order_quantity                                  AS jumlah_produk_dipesan,
       f.order_weight_grams                              AS total_berat_gram,
       f.buyer_username::varchar(100)                    AS username_pembeli,
       NULL::varchar(100)                                AS nama_penerima,
       NULL::varchar(30)                                 AS no_telepon,
       NULL::text                                        AS alamat_pengiriman,
       f.city::varchar(100)                              AS kota,
       f.province::varchar(100)                          AS provinsi,
       NULL::text                                        AS catatan_pembeli,
       NULL::text                                        AS catatan,
        f.loaded_at::timestamp                            AS created_at,
       0.0::numeric                                      AS allocated_processing_fee,
       f.order_id,
       f.seller_store_id
FROM insight.fact_order_lines f
-- All PROViO Insight analyses use completed ("Selesai") orders only. The fact keeps
-- every status so the warehouse stays a faithful copy of Unified Order Management.
WHERE f.order_status = 'COMPLETED';

-- Same columns over the orders that are paid and not cancelled or returned
-- (to ship, shipped, completed): ProfitOS "all active orders", closer to the
-- sales figure of Shopee Seller Center. Keep the columns in sync with
-- orders_detail above.
DROP VIEW IF EXISTS insight.orders_detail_active;
CREATE VIEW insight.orders_detail_active AS
SELECT f.id::int                                         AS id,
       f.merchant_id,
       f.order_sn::varchar(100)                          AS no_pesanan,
       f.status_label::varchar(100)                      AS status_pesanan,
       NULL::bpchar(1)                                   AS shipped_by_advance_fulfilment,
       f.return_label::varchar(100)                      AS status_pembatalan_pengembalian,
       NULL::varchar(100)                                AS no_resi,
       f.shipping_carrier::varchar(100)                  AS opsi_pengiriman,
       f.shipping_carrier::varchar(50)                   AS metode_pengiriman,
       f.ship_by_at_wib                                  AS batas_kirim,
       f.shipped_at_wib                                  AS waktu_pengiriman_diatur,
       f.created_at_wib                                  AS waktu_pesanan_dibuat,
       f.paid_at_wib                                     AS waktu_pembayaran,
       f.completed_at_wib                                AS waktu_pesanan_selesai,
       f.payment_method::varchar(50)                     AS metode_pembayaran,
       left(f.parent_sku, 50)::varchar(50)               AS sku_induk,
       f.product_name                                    AS nama_produk,
       left(f.sku, 50)::varchar(50)                      AS nomor_referensi_sku,
       left(f.variation_name, 100)::varchar(100)         AS nama_variasi,
       f.original_price::numeric(15,2)                   AS harga_awal,
       f.deal_price::numeric(15,2)                       AS harga_setelah_diskon,
       f.quantity                                        AS jumlah,
       f.returned_quantity                               AS returned_quantity,
       f.order_buyer_paid::numeric(15,2)                 AS dibayar_pembeli,
       (COALESCE(f.seller_discount, 0) + COALESCE(f.order_voucher_seller, 0) * COALESCE(f.line_share, 0))::numeric(15,2) AS total_diskon,
       f.seller_discount::numeric(15,2)                  AS diskon_dari_penjual,
       NULL::numeric(15,2)                               AS diskon_dari_shopee,
       f.order_voucher_seller::numeric(15,2)             AS voucher_penjual,
       f.order_voucher_shopee::numeric(15,2)             AS voucher_shopee,
       f.order_coins::numeric(15,2)                      AS cashback_koin,
       NULL::bpchar(1)                                   AS paket_diskon_flag,
       NULL::numeric(15,2)                               AS paket_diskon_shopee,
       NULL::numeric(15,2)                               AS paket_diskon_penjual,
       f.order_coins::numeric(15,2)                      AS potongan_koin_shopee,
       NULL::numeric(15,2)                               AS diskon_kartu_kredit,
       f.order_buyer_shipping_fee::numeric(15,2)         AS ongkir_dibayar_pembeli,
       f.order_shipping_rebate::numeric(15,2)            AS estimasi_potongan_ongkir,
       f.order_reverse_shipping::numeric(15,2)           AS ongkir_pengembalian,
       COALESCE(f.order_estimated_shipping, f.order_shipping_fee)::numeric(15,2) AS perkiraan_ongkir,
       f.order_buyer_paid::numeric(15,2)                 AS total_pembayaran,
       f.item_weight_grams                               AS berat_produk_gram,
       f.order_quantity                                  AS jumlah_produk_dipesan,
       f.order_weight_grams                              AS total_berat_gram,
       f.buyer_username::varchar(100)                    AS username_pembeli,
       NULL::varchar(100)                                AS nama_penerima,
       NULL::varchar(30)                                 AS no_telepon,
       NULL::text                                        AS alamat_pengiriman,
       f.city::varchar(100)                              AS kota,
       f.province::varchar(100)                          AS provinsi,
       NULL::text                                        AS catatan_pembeli,
       NULL::text                                        AS catatan,
       f.loaded_at::timestamp                            AS created_at,
       0.0::numeric                                      AS allocated_processing_fee,
       f.order_id,
       f.seller_store_id
FROM insight.fact_order_lines f
WHERE f.order_status IN ('COMPLETED', 'PROCESSED', 'READY_TO_SHIP', 'SHIPPED');

-- Shopee Ads: insight.ads_performance is a view over the Shopee Ads Open API data
-- (Ad Cost), created by EnsureAdsCostSchema after the ads_* tables.

-- Product cost (HPP per variant, filled by the batch) ------------------------

CREATE TABLE IF NOT EXISTS insight.product_cost (
    id                            serial PRIMARY KEY,
    merchant_id                   uuid   NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    code                          text   NULL,
    name                          text   NULL,
    parent_sku                    text   NULL,
    variation_sku                 text   NULL,
    cogs                          numeric(12, 2) NULL,
    admin_fee_pct                 numeric(5, 2)  NULL,
    promo_service_fee_pct         numeric(5, 2)  NULL,
    free_shipping_service_fee_pct numeric(5, 2)  NULL,
    notes                         text      NULL,
    is_active                     boolean   DEFAULT true,
    created_at                    timestamp DEFAULT CURRENT_TIMESTAMP,
    updated_at                    timestamp DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS insight_product_cost_merchant_idx ON insight.product_cost (merchant_id);
CREATE INDEX IF NOT EXISTS insight_product_cost_parent_idx ON insight.product_cost (merchant_id, parent_sku);
CREATE INDEX IF NOT EXISTS insight_product_cost_variation_idx ON insight.product_cost (merchant_id, variation_sku);

-- Product cost rows are written by the batch (source PROVIO); UPLOAD rows of the
-- removed Product Upload are deleted by the batch. PROVIO rows come from the
-- variant cost price or the latest purchase order unit cost.
ALTER TABLE insight.product_cost
    ADD COLUMN IF NOT EXISTS source     varchar(20) NOT NULL DEFAULT 'UPLOAD',
    ADD COLUMN IF NOT EXISTS variant_id uuid NULL;
CREATE UNIQUE INDEX IF NOT EXISTS insight_product_cost_PROVIO_uq
    ON insight.product_cost (merchant_id, variant_id) WHERE source = 'PROVIO';

-- Replaced by the batch bookkeeping above.
DROP TABLE IF EXISTS insight.sales_sync_state;
;

-- startup statement 72
-- Embedded copy of 0048_provio_growth_ads_automation.up.sql applied idempotently on startup.

CREATE SCHEMA IF NOT EXISTS growth;

ALTER TABLE identity.merchant_users
    ALTER COLUMN allowed_modules SET DEFAULT ARRAY['PROVIO','PROCURE','INSIGHT','GROWTH']::text[];

UPDATE identity.merchant_users
SET allowed_modules = array_append(allowed_modules, 'GROWTH')
WHERE allowed_modules @> ARRAY['PROVIO','PROCURE','INSIGHT']::text[]
  AND NOT ('GROWTH' = ANY(allowed_modules));

CREATE TABLE IF NOT EXISTS growth.ads_accounts (
    id                 uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id        uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id    uuid          NULL REFERENCES commerce.seller_stores (id) ON DELETE SET NULL,
    channel_account_id uuid          NOT NULL REFERENCES commerce.channel_accounts (id) ON DELETE CASCADE,
    channel_code       varchar(30)   NOT NULL DEFAULT 'SHOPEE',
    external_shop_id   varchar(80)   NOT NULL DEFAULT '',
    shop_name          varchar(200)  NOT NULL DEFAULT '',
    ads_credit_balance numeric(18,2) NULL,
    currency           varchar(10)   NOT NULL DEFAULT 'IDR',
    api_read_ready     boolean       NOT NULL DEFAULT false,
    api_write_ready    boolean       NOT NULL DEFAULT false,
    permission_denied  boolean       NOT NULL DEFAULT false,
    connection_status  varchar(30)   NOT NULL DEFAULT 'CONNECTED',
    last_synced_at     timestamptz   NULL,
    last_error         text          NULL,
    created_at         timestamptz   NOT NULL DEFAULT now(),
    updated_at         timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT growth_ads_accounts_channel_uq UNIQUE (merchant_id, channel_account_id)
);
CREATE INDEX IF NOT EXISTS growth_ads_accounts_store_idx ON growth.ads_accounts (merchant_id, seller_store_id);

CREATE TABLE IF NOT EXISTS growth.ads_stores (
    id                       uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id              uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id          uuid          NOT NULL REFERENCES commerce.seller_stores (id) ON DELETE CASCADE,
    store_code               varchar(60)   NOT NULL,
    store_name               varchar(200)  NOT NULL,
    monthly_marketing_budget numeric(18,2) NOT NULL DEFAULT 15000000,
    daily_budget_cap         numeric(18,2) NOT NULL DEFAULT 750000,
    target_profit_margin_pct numeric(6,2)  NOT NULL DEFAULT 15.00,
    target_roas              numeric(8,2)  NOT NULL DEFAULT 4.00,
    automation_enabled       boolean       NOT NULL DEFAULT true,
    approval_mode            varchar(30)   NOT NULL DEFAULT 'MANUAL_APPROVAL'
                             CHECK (approval_mode IN ('MANUAL_APPROVAL', 'GUARDED_AUTO')),
    last_analyzed_at         timestamptz   NULL,
    created_at               timestamptz   NOT NULL DEFAULT now(),
    updated_at               timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT growth_ads_stores_uq UNIQUE (merchant_id, seller_store_id)
);

CREATE TABLE IF NOT EXISTS growth.ads_campaigns (
    id                   uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id          uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    ads_account_id       uuid          NULL REFERENCES growth.ads_accounts (id) ON DELETE SET NULL,
    seller_store_id      uuid          NULL REFERENCES commerce.seller_stores (id) ON DELETE SET NULL,
    channel_account_id   uuid          NOT NULL,
    external_campaign_id bigint        NOT NULL,
    campaign_name        text          NOT NULL,
    ad_type              varchar(40)   NOT NULL DEFAULT 'manual',
    status               varchar(40)   NOT NULL DEFAULT 'ongoing',
    placement            varchar(60)   NOT NULL DEFAULT 'all',
    bidding_mode         varchar(40)   NOT NULL DEFAULT 'auto_bidding',
    external_item_id     varchar(80)   NULL,
    product_id           uuid          NULL REFERENCES inventory.products (id) ON DELETE SET NULL,
    primary_variant_id   uuid          NULL REFERENCES inventory.product_variants (id) ON DELETE SET NULL,
    sku                  varchar(120)  NULL,
    daily_budget         numeric(18,2) NOT NULL DEFAULT 0,
    target_roas          numeric(8,2)  NULL,
    mapping_status       varchar(20)   NOT NULL DEFAULT 'UNMAPPED'
                         CHECK (mapping_status IN ('MAPPED', 'UNMAPPED')),
    last_synced_at       timestamptz   NOT NULL DEFAULT now(),
    created_at           timestamptz   NOT NULL DEFAULT now(),
    updated_at           timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT growth_ads_campaigns_ext_uq UNIQUE (merchant_id, channel_account_id, external_campaign_id)
);
CREATE INDEX IF NOT EXISTS growth_ads_campaigns_store_idx ON growth.ads_campaigns (merchant_id, seller_store_id, status);
CREATE INDEX IF NOT EXISTS growth_ads_campaigns_product_idx ON growth.ads_campaigns (merchant_id, product_id, primary_variant_id);

CREATE TABLE IF NOT EXISTS growth.ads_campaign_snapshots (
    id                 uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id        uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    campaign_id        uuid          NOT NULL REFERENCES growth.ads_campaigns (id) ON DELETE CASCADE,
    snapshot_reason    varchar(40)   NOT NULL DEFAULT 'ANALYSIS',
    analysis_period    varchar(40)   NOT NULL,
    status             varchar(40)   NOT NULL,
    daily_budget       numeric(18,2) NOT NULL DEFAULT 0,
    bidding_mode       varchar(40)   NOT NULL DEFAULT '',
    ad_spend           numeric(18,2) NOT NULL DEFAULT 0,
    ad_revenue         numeric(18,2) NOT NULL DEFAULT 0,
    impressions        bigint        NOT NULL DEFAULT 0,
    clicks             bigint        NOT NULL DEFAULT 0,
    orders             integer       NOT NULL DEFAULT 0,
    roas               numeric(10,4) NOT NULL DEFAULT 0,
    captured_at        timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_campaign_snapshots_camp_idx ON growth.ads_campaign_snapshots (campaign_id, captured_at DESC);

CREATE TABLE IF NOT EXISTS growth.ads_intelligence_snapshots (
    id                   uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id          uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id      uuid          NULL REFERENCES commerce.seller_stores (id) ON DELETE SET NULL,
    campaign_id          uuid          NULL REFERENCES growth.ads_campaigns (id) ON DELETE SET NULL,
    product_id           uuid          NULL,
    variant_id           uuid          NULL,
    sku                  varchar(120)  NULL,
    insight_snapshot_id  varchar(100)  NOT NULL,
    procure_snapshot_id  varchar(100)  NULL,
    sentric_snapshot_id  varchar(100)  NULL,
    source_module        varchar(60)   NOT NULL DEFAULT 'UNIFIED_INTELLIGENCE_CONTEXT',
    source_data_version  varchar(40)   NOT NULL DEFAULT 'v1.0',
    data_timestamp       timestamptz   NOT NULL DEFAULT now(),
    analysis_period      varchar(40)   NOT NULL,
    insight_connected    boolean       NOT NULL DEFAULT true,
    procure_connected    boolean       NOT NULL DEFAULT false,
    sentric_connected    boolean       NOT NULL DEFAULT false,
    freshness_status     varchar(20)   NOT NULL DEFAULT 'FRESH'
                         CHECK (freshness_status IN ('FRESH', 'AGING', 'STALE')),
    completeness_pct     numeric(5,2)  NOT NULL DEFAULT 100.00,
    context_digest       jsonb         NOT NULL DEFAULT '{}'::jsonb,
    created_at           timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_intel_snapshots_merchant_idx ON growth.ads_intelligence_snapshots (merchant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS growth.ads_recommendations (
    id                       uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    recommendation_code      varchar(40)   NOT NULL,
    merchant_id              uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id          uuid          NULL REFERENCES commerce.seller_stores (id) ON DELETE SET NULL,
    campaign_id              uuid          NOT NULL REFERENCES growth.ads_campaigns (id) ON DELETE CASCADE,
    product_id               uuid          NULL,
    variant_id               uuid          NULL,
    sku                      varchar(120)  NULL,
    intelligence_snapshot_id uuid          NOT NULL REFERENCES growth.ads_intelligence_snapshots (id) ON DELETE RESTRICT,
    campaign_snapshot_id     uuid          NULL REFERENCES growth.ads_campaign_snapshots (id) ON DELETE SET NULL,
    recommendation_type      varchar(40)   NOT NULL CHECK (recommendation_type IN (
                                 'INCREASE_BUDGET',
                                 'DECREASE_BUDGET',
                                 'PAUSE_CAMPAIGN',
                                 'INVENTORY_CLEARANCE_CAMPAIGN',
                                 'HIGH_MARGIN_PRIORITIZATION',
                                 'PROCUREMENT_COST_ALERT',
                                 'STOCK_AWARE_OPTIMIZATION'
                             )),
    action_type              varchar(40)   NOT NULL,
    priority                 varchar(20)   NOT NULL CHECK (priority IN ('CRITICAL', 'HIGH', 'MEDIUM', 'LOW')),
    risk_level               varchar(20)   NOT NULL CHECK (risk_level IN ('LOW', 'MEDIUM', 'HIGH', 'CRITICAL')),
    confidence_pct           numeric(5,2)  NOT NULL DEFAULT 85.00,
    status                   varchar(30)   NOT NULL DEFAULT 'PENDING_APPROVAL' CHECK (status IN (
                                 'PENDING_APPROVAL',
                                 'APPROVED',
                                 'REJECTED',
                                 'REVISION_REQUESTED',
                                 'EXECUTED',
                                 'MANUAL_ACTION_REQUIRED',
                                 'EXPIRED',
                                 'SUPERSEDED'
                             )),
    insight_used             boolean       NOT NULL DEFAULT true,
    procure_used             boolean       NOT NULL DEFAULT false,
    sentric_used             boolean       NOT NULL DEFAULT false,
    current_daily_budget     numeric(18,2) NOT NULL DEFAULT 0,
    proposed_daily_budget    numeric(18,2) NOT NULL DEFAULT 0,
    budget_delta_pct         numeric(8,2)  NOT NULL DEFAULT 0,
    expected_ad_spend        numeric(18,2) NOT NULL DEFAULT 0,
    expected_revenue         numeric(18,2) NOT NULL DEFAULT 0,
    expected_ad_profit       numeric(18,2) NOT NULL DEFAULT 0,
    expected_profit_delta    numeric(18,2) NOT NULL DEFAULT 0,
    breakeven_roas           numeric(10,4) NULL,
    actual_roas              numeric(10,4) NULL,
    business_problem         text          NOT NULL,
    root_cause               text          NOT NULL,
    opportunity              text          NOT NULL,
    proposed_action          text          NOT NULL,
    expected_impact          text          NOT NULL,
    risk_assessment          text          NOT NULL,
    analysis_period          varchar(40)   NOT NULL,
    expires_at               timestamptz   NOT NULL,
    created_at               timestamptz   NOT NULL DEFAULT now(),
    updated_at               timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_recommendations_merchant_idx ON growth.ads_recommendations (merchant_id, status, priority, created_at DESC);
CREATE INDEX IF NOT EXISTS growth_recommendations_store_idx ON growth.ads_recommendations (merchant_id, seller_store_id, created_at DESC);

CREATE TABLE IF NOT EXISTS growth.ads_recommendation_evidence (
    id                 uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id        uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    recommendation_id  uuid          NOT NULL REFERENCES growth.ads_recommendations (id) ON DELETE CASCADE,
    source_module      varchar(30)   NOT NULL CHECK (source_module IN (
                           'PROVIO_INSIGHT',
                           'PROVIO_PROCURE',
                           'PROVIO_PROVIO',
                           'SHOPEE_ADS'
                       )),
    metric_key         varchar(60)   NOT NULL,
    metric_label       varchar(120)  NOT NULL,
    metric_value       varchar(160)  NOT NULL,
    numeric_value      numeric(20,4) NULL,
    unit               varchar(24)   NOT NULL DEFAULT '',
    availability       varchar(20)   NOT NULL DEFAULT 'AVAILABLE'
                       CHECK (availability IN ('AVAILABLE', 'UNAVAILABLE')),
    source_snapshot_id varchar(100)  NOT NULL DEFAULT '',
    data_freshness     varchar(20)   NOT NULL DEFAULT 'FRESH',
    analysis_period    varchar(40)   NOT NULL DEFAULT '',
    source_updated_at  timestamptz   NULL,
    created_at         timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_rec_evidence_rec_idx ON growth.ads_recommendation_evidence (recommendation_id, source_module);

CREATE TABLE IF NOT EXISTS growth.ads_recommendation_actions (
    id                uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id       uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    recommendation_id uuid          NOT NULL REFERENCES growth.ads_recommendations (id) ON DELETE CASCADE,
    operation_code    varchar(50)   NOT NULL,
    target_entity     varchar(40)   NOT NULL DEFAULT 'CAMPAIGN',
    target_id         varchar(100)  NOT NULL,
    current_config    jsonb         NOT NULL DEFAULT '{}'::jsonb,
    proposed_config   jsonb         NOT NULL DEFAULT '{}'::jsonb,
    guardrail_notes   text          NOT NULL DEFAULT '',
    created_at        timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_rec_actions_rec_idx ON growth.ads_recommendation_actions (recommendation_id);

CREATE TABLE IF NOT EXISTS growth.ads_approval_requests (
    id                      uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id             uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id         uuid          NULL REFERENCES commerce.seller_stores (id) ON DELETE SET NULL,
    recommendation_id       uuid          NOT NULL UNIQUE REFERENCES growth.ads_recommendations (id) ON DELETE CASCADE,
    campaign_id             uuid          NOT NULL REFERENCES growth.ads_campaigns (id) ON DELETE CASCADE,
    status                  varchar(30)   NOT NULL DEFAULT 'PENDING' CHECK (status IN (
                                'PENDING',
                                'APPROVED',
                                'REJECTED',
                                'REVISION_REQUESTED',
                                'EXPIRED',
                                'BLOCKED_REVALIDATION'
                            )),
    priority                varchar(20)   NOT NULL DEFAULT 'MEDIUM',
    risk_level              varchar(20)   NOT NULL DEFAULT 'MEDIUM',
    estimated_profit_impact numeric(18,2) NOT NULL DEFAULT 0,
    inventory_impact        text          NOT NULL DEFAULT '',
    risk_assessment         text          NOT NULL DEFAULT '',
    revalidation_required   boolean       NOT NULL DEFAULT false,
    revalidation_reason     text          NOT NULL DEFAULT '',
    last_revalidated_at     timestamptz   NULL,
    requested_by            uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    decided_by              uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    decision_note           text          NOT NULL DEFAULT '',
    decided_at              timestamptz   NULL,
    expires_at              timestamptz   NOT NULL,
    created_at              timestamptz   NOT NULL DEFAULT now(),
    updated_at              timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_approvals_status_idx ON growth.ads_approval_requests (merchant_id, status, created_at DESC);

CREATE TABLE IF NOT EXISTS growth.ads_approval_history (
    id                  uuid         PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id         uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    approval_request_id uuid         NOT NULL REFERENCES growth.ads_approval_requests (id) ON DELETE CASCADE,
    recommendation_id   uuid         NOT NULL REFERENCES growth.ads_recommendations (id) ON DELETE CASCADE,
    action              varchar(40)  NOT NULL,
    from_status         varchar(30)  NOT NULL DEFAULT '',
    to_status           varchar(30)  NOT NULL,
    actor_user_id       uuid         NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    actor_email         varchar(255) NOT NULL DEFAULT 'SYSTEM',
    note                text         NOT NULL DEFAULT '',
    snapshot_state      jsonb        NOT NULL DEFAULT '{}'::jsonb,
    created_at          timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_approval_hist_req_idx ON growth.ads_approval_history (approval_request_id, created_at ASC);

CREATE TABLE IF NOT EXISTS growth.ads_automation_rules (
    id                              uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id                     uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    scope_type                      varchar(20)   NOT NULL DEFAULT 'SELLER'
                                    CHECK (scope_type IN ('SELLER', 'STORE', 'CAMPAIGN', 'PRODUCT')),
    scope_id                        uuid          NULL,
    rule_name                       varchar(160)  NOT NULL DEFAULT 'Default Sustainable Profit Rule',
    min_roas                        numeric(8,2)  NOT NULL DEFAULT 2.50,
    target_roas                     numeric(8,2)  NOT NULL DEFAULT 4.20,
    min_profit_margin_pct           numeric(6,2)  NOT NULL DEFAULT 12.00,
    max_ad_spend                    numeric(18,2) NOT NULL DEFAULT 15000000,
    max_budget_increase_pct         numeric(6,2)  NOT NULL DEFAULT 20.00,
    max_budget_decrease_pct         numeric(6,2)  NOT NULL DEFAULT 35.00,
    min_available_stock             integer       NOT NULL DEFAULT 15,
    max_stock_coverage_days         integer       NOT NULL DEFAULT 90,
    max_daily_budget                numeric(18,2) NOT NULL DEFAULT 1000000,
    min_data_confidence_pct         numeric(5,2)  NOT NULL DEFAULT 70.00,
    recommendation_expiration_hours integer       NOT NULL DEFAULT 24,
    approval_mode                   varchar(30)   NOT NULL DEFAULT 'MANUAL_APPROVAL'
                                    CHECK (approval_mode IN ('MANUAL_APPROVAL', 'GUARDED_AUTO')),
    is_active                       boolean       NOT NULL DEFAULT true,
    updated_by                      uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at                      timestamptz   NOT NULL DEFAULT now(),
    updated_at                      timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_rules_scope_idx ON growth.ads_automation_rules (merchant_id, scope_type, is_active);

CREATE TABLE IF NOT EXISTS growth.ads_automation_policies (
    id                               uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id                      uuid          NOT NULL UNIQUE REFERENCES identity.merchants (id) ON DELETE CASCADE,
    require_human_approval           boolean       NOT NULL DEFAULT true,
    block_on_zero_available_stock    boolean       NOT NULL DEFAULT true,
    exclude_incoming_from_available  boolean       NOT NULL DEFAULT true,
    revalidate_before_execution      boolean       NOT NULL DEFAULT true,
    hpp_spike_alert_threshold_pct    numeric(6,2)  NOT NULL DEFAULT 8.00,
    stock_drop_revalidation_pct      numeric(6,2)  NOT NULL DEFAULT 25.00,
    max_data_staleness_hours         integer       NOT NULL DEFAULT 24,
    clearance_min_post_promo_margin  numeric(6,2)  NOT NULL DEFAULT 5.00,
    publish_evaluation_to_insight    boolean       NOT NULL DEFAULT true,
    updated_by                       uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    updated_at                       timestamptz   NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS growth.ads_execution_jobs (
    id                      uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id             uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id         uuid          NULL REFERENCES commerce.seller_stores (id) ON DELETE SET NULL,
    recommendation_id       uuid          NOT NULL REFERENCES growth.ads_recommendations (id) ON DELETE CASCADE,
    approval_request_id     uuid          NOT NULL REFERENCES growth.ads_approval_requests (id) ON DELETE CASCADE,
    campaign_id             uuid          NOT NULL REFERENCES growth.ads_campaigns (id) ON DELETE CASCADE,
    operation_code          varchar(50)   NOT NULL,
    status                  varchar(35)   NOT NULL DEFAULT 'PENDING' CHECK (status IN (
                                'PENDING',
                                'VALIDATING',
                                'EXECUTED',
                                'MANUAL_ACTION_REQUIRED',
                                'BLOCKED_REVALIDATION',
                                'FAILED'
                            )),
    revalidation_passed     boolean       NOT NULL DEFAULT false,
    revalidation_summary    jsonb         NOT NULL DEFAULT '{}'::jsonb,
    request_payload         jsonb         NOT NULL DEFAULT '{}'::jsonb,
    api_response            jsonb         NOT NULL DEFAULT '{}'::jsonb,
    failure_reason          text          NOT NULL DEFAULT '',
    manual_instructions     text          NOT NULL DEFAULT '',
    executed_by             uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    started_at              timestamptz   NOT NULL DEFAULT now(),
    finished_at             timestamptz   NULL,
    created_at              timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_exec_jobs_merchant_idx ON growth.ads_execution_jobs (merchant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS growth.ads_execution_logs (
    id               uuid         PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id      uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    execution_job_id uuid         NOT NULL REFERENCES growth.ads_execution_jobs (id) ON DELETE CASCADE,
    step_no          integer      NOT NULL,
    step_code        varchar(60)  NOT NULL,
    status           varchar(20)  NOT NULL CHECK (status IN ('OK', 'WARN', 'BLOCKED', 'SKIPPED', 'MANUAL')),
    detail           text         NOT NULL,
    metadata         jsonb        NOT NULL DEFAULT '{}'::jsonb,
    logged_at        timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_exec_logs_job_idx ON growth.ads_execution_logs (execution_job_id, step_no ASC);

CREATE TABLE IF NOT EXISTS growth.ads_performance_evaluations (
    id                        uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id               uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    execution_job_id          uuid          NOT NULL UNIQUE REFERENCES growth.ads_execution_jobs (id) ON DELETE CASCADE,
    recommendation_id         uuid          NOT NULL REFERENCES growth.ads_recommendations (id) ON DELETE CASCADE,
    campaign_id               uuid          NOT NULL REFERENCES growth.ads_campaigns (id) ON DELETE CASCADE,
    evaluation_window         varchar(40)   NOT NULL DEFAULT '7D_PRE_POST',
    ad_profit_before          numeric(18,2) NOT NULL DEFAULT 0,
    ad_profit_after           numeric(18,2) NOT NULL DEFAULT 0,
    ad_profit_improvement     numeric(18,2) NOT NULL DEFAULT 0,
    roas_before               numeric(10,4) NOT NULL DEFAULT 0,
    roas_after                numeric(10,4) NOT NULL DEFAULT 0,
    roas_improvement          numeric(10,4) NOT NULL DEFAULT 0,
    ad_spend_before           numeric(18,2) NOT NULL DEFAULT 0,
    ad_spend_after            numeric(18,2) NOT NULL DEFAULT 0,
    revenue_before            numeric(18,2) NOT NULL DEFAULT 0,
    revenue_after             numeric(18,2) NOT NULL DEFAULT 0,
    inventory_turnover_before numeric(10,4) NOT NULL DEFAULT 0,
    inventory_turnover_after  numeric(10,4) NOT NULL DEFAULT 0,
    stock_available_after     integer       NOT NULL DEFAULT 0,
    budget_utilization_pct    numeric(6,2)  NOT NULL DEFAULT 0,
    outcome_verdict           varchar(30)   NOT NULL DEFAULT 'MONITORING'
                              CHECK (outcome_verdict IN ('POSITIVE_PROFIT', 'NEUTRAL', 'NEGATIVE_VARIANCE', 'MONITORING')),
    synced_to_insight_at      timestamptz   NULL,
    evaluated_at              timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_perf_eval_merchant_idx ON growth.ads_performance_evaluations (merchant_id, evaluated_at DESC);

CREATE TABLE IF NOT EXISTS growth.ads_campaign_review_tasks (
    id                    uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    task_code             varchar(40)   NOT NULL,
    merchant_id           uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id       uuid          NULL REFERENCES commerce.seller_stores (id) ON DELETE SET NULL,
    campaign_id           uuid          NOT NULL REFERENCES growth.ads_campaigns (id) ON DELETE CASCADE,
    recommendation_id     uuid          NULL REFERENCES growth.ads_recommendations (id) ON DELETE SET NULL,
    approval_request_id   uuid          NULL UNIQUE REFERENCES growth.ads_approval_requests (id) ON DELETE SET NULL,
    execution_job_id      uuid          NULL REFERENCES growth.ads_execution_jobs (id) ON DELETE SET NULL,
    product_id            uuid          NULL,
    variant_id            uuid          NULL,
    sku                   varchar(120)  NULL,
    title                 text          NOT NULL,
    pause_reason          text          NOT NULL DEFAULT '',
    bottleneck_stage      varchar(40)   NOT NULL DEFAULT 'CONVERSION'
                          CHECK (bottleneck_stage IN (
                              'VISIBILITY',
                              'TRAFFIC_APPEAL',
                              'CONVERSION',
                              'PROFITABILITY',
                              'INVENTORY_READINESS'
                          )),
    priority              varchar(20)   NOT NULL DEFAULT 'HIGH'
                          CHECK (priority IN ('CRITICAL', 'HIGH', 'MEDIUM', 'LOW')),
    status                varchar(30)   NOT NULL DEFAULT 'OPEN'
                          CHECK (status IN (
                              'OPEN',
                              'IN_REVIEW',
                              'ACTION_IN_PROGRESS',
                              'READY_TO_RELAUNCH',
                              'RELAUNCHED',
                              'ARCHIVED'
                          )),
    assigned_to           uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    review_notes          text          NOT NULL DEFAULT '',
    resolution_action     varchar(60)   NOT NULL DEFAULT '',
    checklist             jsonb         NOT NULL DEFAULT '[]'::jsonb,
    funnel_snapshot       jsonb         NOT NULL DEFAULT '{}'::jsonb,
    relaunch_daily_budget numeric(18,2) NOT NULL DEFAULT 100000,
    relaunch_roas_target  numeric(8,2)  NOT NULL DEFAULT 0,
    due_at                timestamptz   NULL,
    resolved_by           uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    resolved_at           timestamptz   NULL,
    created_by            uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at            timestamptz   NOT NULL DEFAULT now(),
    updated_at            timestamptz   NOT NULL DEFAULT now()
);
ALTER TABLE growth.ads_campaign_review_tasks ADD COLUMN IF NOT EXISTS relaunch_roas_target numeric(8,2) NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS growth_review_tasks_merchant_status_idx
    ON growth.ads_campaign_review_tasks (merchant_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS growth_review_tasks_campaign_idx
    ON growth.ads_campaign_review_tasks (merchant_id, campaign_id);

CREATE TABLE IF NOT EXISTS growth.ads_audit_logs (
    id              uuid         PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id     uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id uuid         NULL,
    actor_user_id   uuid         NULL,
    actor_type      varchar(20)  NOT NULL DEFAULT 'USER',
    action          varchar(80)  NOT NULL,
    entity_type     varchar(60)  NOT NULL,
    entity_id       varchar(100) NOT NULL DEFAULT '',
    before_state    jsonb        NOT NULL DEFAULT '{}'::jsonb,
    after_state     jsonb        NOT NULL DEFAULT '{}'::jsonb,
    source_modules  text[]       NOT NULL DEFAULT '{}'::text[],
    created_at      timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_audit_logs_merchant_idx ON growth.ads_audit_logs (merchant_id, created_at DESC);

CREATE OR REPLACE FUNCTION growth.prevent_ads_audit_logs_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'growth.ads_audit_logs bersifat append-only: operasi % dilarang', TG_OP
        USING ERRCODE = '55000';
END;
$$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_trigger
        WHERE tgrelid = to_regclass('growth.ads_audit_logs')
          AND tgname = 'ads_audit_logs_no_update_delete_trg'
    ) THEN
        CREATE TRIGGER ads_audit_logs_no_update_delete_trg
            BEFORE UPDATE OR DELETE ON growth.ads_audit_logs
            FOR EACH ROW EXECUTE FUNCTION growth.prevent_ads_audit_logs_mutation();
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_trigger
        WHERE tgrelid = to_regclass('growth.ads_audit_logs')
          AND tgname = 'ads_audit_logs_no_truncate_trg'
    ) THEN
        CREATE TRIGGER ads_audit_logs_no_truncate_trg
            BEFORE TRUNCATE ON growth.ads_audit_logs
            FOR EACH STATEMENT EXECUTE FUNCTION growth.prevent_ads_audit_logs_mutation();
    END IF;
END $$;
;

-- startup statement 73
-- Product Boost (Naikkan Produk): settings per Shopee shop, the manual order of
-- its products and every boost sent. Idempotent.
CREATE TABLE IF NOT EXISTS growth.boost_settings (
    channel_account_id uuid        PRIMARY KEY REFERENCES commerce.channel_accounts (id) ON DELETE CASCADE,
    merchant_id        uuid        NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    mode               varchar(20) NOT NULL DEFAULT 'SMART_ROTATION' CHECK (mode IN ('BEST_SELLER', 'SMART_ROTATION', 'MANUAL')),
    enabled            boolean     NOT NULL DEFAULT false,
    start_hour         smallint    NOT NULL DEFAULT 8 CHECK (start_hour BETWEEN 0 AND 23), -- WIB
    end_hour           smallint    NOT NULL DEFAULT 22 CHECK (end_hour BETWEEN 0 AND 24),
    min_stock          integer     NOT NULL DEFAULT 1 CHECK (min_stock >= 0),
    skip_loss          boolean     NOT NULL DEFAULT true,
    rest_days          smallint    NOT NULL DEFAULT 3 CHECK (rest_days BETWEEN 1 AND 14),
    next_run_at        timestamptz NOT NULL DEFAULT now(),
    last_run_at        timestamptz NULL,
    last_error         varchar(300) NOT NULL DEFAULT '',
    updated_by         uuid        NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    updated_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_boost_settings_due_idx ON growth.boost_settings (next_run_at) WHERE enabled;

CREATE TABLE IF NOT EXISTS growth.boost_priorities (
    channel_account_id uuid     NOT NULL REFERENCES growth.boost_settings (channel_account_id) ON DELETE CASCADE,
    channel_product_id uuid     NOT NULL REFERENCES inventory.channel_products (id) ON DELETE CASCADE,
    position           smallint NOT NULL,
    PRIMARY KEY (channel_account_id, channel_product_id)
);

CREATE TABLE IF NOT EXISTS growth.boost_history (
    id                 uuid         PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id        uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    channel_account_id uuid         NOT NULL REFERENCES commerce.channel_accounts (id) ON DELETE CASCADE,
    channel_product_id uuid         NULL REFERENCES inventory.channel_products (id) ON DELETE SET NULL,
    external_item_id   bigint       NOT NULL,
    product_name       varchar(300) NOT NULL,
    mode               varchar(20)  NOT NULL,
    source             varchar(10)  NOT NULL CHECK (source IN ('AUTO', 'MANUAL')), -- worker, or a click
    score              numeric(12,2) NOT NULL DEFAULT 0,
    status             varchar(10)  NOT NULL CHECK (status IN ('BOOSTED', 'REFUSED')),
    reason             varchar(300) NOT NULL DEFAULT '',
    actor_user_id      uuid         NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at         timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_boost_history_account_idx ON growth.boost_history (channel_account_id, created_at DESC);
CREATE INDEX IF NOT EXISTS growth_boost_history_product_idx ON growth.boost_history (channel_product_id, status, created_at DESC);

-- Last tick of the worker, so the page can tell when none runs.
CREATE TABLE IF NOT EXISTS growth.boost_scheduler (
    id      boolean     PRIMARY KEY DEFAULT true CHECK (id),
    seen_at timestamptz NOT NULL
);
;

-- startup statement 74
-- Promotion Engine: the Shopee promotions made here or read from Shopee. Idempotent.
CREATE TABLE IF NOT EXISTS growth.promotions (
    id                 uuid         PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id        uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    channel_account_id uuid         NOT NULL REFERENCES commerce.channel_accounts (id) ON DELETE CASCADE,
    kind               varchar(20)  NOT NULL CHECK (kind IN ('DISCOUNT', 'VOUCHER', 'BUNDLE', 'ADD_ON', 'TOP_PICKS', 'FOLLOW_PRIZE', 'FLASH_SALE')),
    external_id        bigint       NULL,
    name               varchar(150) NOT NULL DEFAULT '',
    starts_at          timestamptz  NULL, -- NULL: TOP_PICKS
    ends_at            timestamptz  NULL,
    -- SENDING: Shopee was asked, the answer is not in (a crash leaves it there).
    state              varchar(10)  NOT NULL CHECK (state IN ('SENDING', 'LIVE', 'ENDED', 'FAILED', 'UNKNOWN')),
    source             varchar(10)  NOT NULL CHECK (source IN ('PROVIO', 'SHOPEE')),
    plan               jsonb        NOT NULL DEFAULT '{}'::jsonb, -- PromoDraft
    quantity           integer      NOT NULL DEFAULT 0,
    used               integer      NOT NULL DEFAULT 0,
    problem            varchar(1000) NOT NULL DEFAULT '',
    created_by         uuid         NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at         timestamptz  NOT NULL DEFAULT now(),
    updated_at         timestamptz  NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS growth_promotions_external_uq ON growth.promotions (channel_account_id, kind, external_id) WHERE external_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS growth_promotions_account_idx ON growth.promotions (channel_account_id, created_at DESC);
;

-- startup statement 75
-- Embedded copy of 0050_PROVIO_demand_engine.up.sql applied idempotently on startup.

CREATE SCHEMA IF NOT EXISTS inventory;
CREATE SCHEMA IF NOT EXISTS procure;

CREATE TABLE IF NOT EXISTS inventory.demand_settings (
    merchant_id               uuid         PRIMARY KEY REFERENCES identity.merchants (id) ON DELETE CASCADE,
    critical_coverage_days    integer      NOT NULL DEFAULT 3  CHECK (critical_coverage_days >= 1),
    low_coverage_days         integer      NOT NULL DEFAULT 7  CHECK (low_coverage_days >= 1),
    healthy_coverage_days     integer      NOT NULL DEFAULT 14 CHECK (healthy_coverage_days >= 1),
    excess_coverage_days      integer      NOT NULL DEFAULT 60 CHECK (excess_coverage_days >= 7),
    stockout_critical_days    integer      NOT NULL DEFAULT 3  CHECK (stockout_critical_days >= 1),
    stockout_high_days        integer      NOT NULL DEFAULT 7  CHECK (stockout_high_days >= 1),
    stockout_medium_days      integer      NOT NULL DEFAULT 14 CHECK (stockout_medium_days >= 1),
    default_lead_time_days    integer      NOT NULL DEFAULT 14 CHECK (default_lead_time_days >= 1),
    force_global_lead_time    boolean      NOT NULL DEFAULT false,
    lead_time_std_days        numeric(6,2) NOT NULL DEFAULT 2.50,
    default_safety_method     varchar(35)  NOT NULL DEFAULT 'STATISTICAL'
                              CHECK (default_safety_method IN ('FIXED', 'DAYS_OF_SUPPLY', 'DEMAND_VARIABILITY', 'STATISTICAL')),
    default_service_level_pct numeric(5,2) NOT NULL DEFAULT 95.00 CHECK (default_service_level_pct BETWEEN 50 AND 99.9),
    fixed_safety_units        integer      NOT NULL DEFAULT 20 CHECK (fixed_safety_units >= 0),
    days_of_supply_safety     integer      NOT NULL DEFAULT 5  CHECK (days_of_supply_safety >= 0),
    default_forecast_method   varchar(35)  NOT NULL DEFAULT 'AUTO_BEST_FIT'
                              CHECK (default_forecast_method IN (
                                  'AUTO_BEST_FIT',
                                  'MOVING_AVERAGE',
                                  'WEIGHTED_MOVING_AVERAGE',
                                  'EXPONENTIAL_SMOOTHING',
                                  'SEASONAL_DOW',
                                  'TREND_REGRESSION'
                              )),
    attribution_window_days   integer      NOT NULL DEFAULT 7  CHECK (attribution_window_days BETWEEN 1 AND 30),
    exclude_stockout_days     boolean      NOT NULL DEFAULT true,
    stale_data_warning_hours  integer      NOT NULL DEFAULT 24 CHECK (stale_data_warning_hours >= 1),
    updated_by                uuid         NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    updated_at                timestamptz  NOT NULL DEFAULT now()
);

ALTER TABLE inventory.demand_settings
    ADD COLUMN IF NOT EXISTS force_global_lead_time boolean NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS inventory.demand_sku_configs (
    id                    uuid         PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id           uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    variant_id            uuid         NOT NULL REFERENCES inventory.product_variants (id) ON DELETE CASCADE,
    warehouse_id          uuid         NULL REFERENCES inventory.warehouses (id) ON DELETE CASCADE,
    safety_method         varchar(35)  NOT NULL DEFAULT 'STATISTICAL'
                          CHECK (safety_method IN ('FIXED', 'DAYS_OF_SUPPLY', 'DEMAND_VARIABILITY', 'STATISTICAL')),
    service_level_pct     numeric(5,2) NOT NULL DEFAULT 95.00,
    fixed_safety_units    integer      NULL,
    days_of_supply_safety integer      NULL,
    lead_time_days        integer      NULL,
    lead_time_std_days    numeric(6,2) NULL,
    forecast_method       varchar(35)  NULL,
    updated_by            uuid         NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    updated_at            timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT demand_sku_configs_uq UNIQUE NULLS NOT DISTINCT (merchant_id, variant_id, warehouse_id)
);
CREATE INDEX IF NOT EXISTS demand_sku_configs_merchant_idx ON inventory.demand_sku_configs (merchant_id, variant_id);

CREATE TABLE IF NOT EXISTS inventory.demand_forecast_snapshots (
    id                      uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id             uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    snapshot_date           date          NOT NULL DEFAULT CURRENT_DATE,
    product_id              uuid          NOT NULL REFERENCES inventory.products (id) ON DELETE CASCADE,
    variant_id              uuid          NOT NULL REFERENCES inventory.product_variants (id) ON DELETE CASCADE,
    sku                     varchar(120)  NOT NULL,
    seller_store_id         uuid          NULL REFERENCES commerce.seller_stores (id) ON DELETE SET NULL,
    warehouse_id            uuid          NULL REFERENCES inventory.warehouses (id) ON DELETE SET NULL,
    marketplace_code        varchar(40)   NOT NULL DEFAULT 'ALL',
    historical_days         integer       NOT NULL DEFAULT 30,
    horizon_days            integer       NOT NULL CHECK (horizon_days IN (7, 14, 30, 60, 90)),
    forecast_method         varchar(35)   NOT NULL,
    organic_units_hist      integer       NOT NULL DEFAULT 0,
    paid_ads_units_hist     integer       NOT NULL DEFAULT 0,
    other_attr_units_hist   integer       NOT NULL DEFAULT 0,
    unattributed_units_hist integer       NOT NULL DEFAULT 0,
    daily_forecast_rate     numeric(12,4) NOT NULL DEFAULT 0,
    predicted_units         integer       NOT NULL DEFAULT 0,
    lower_bound_units       integer       NOT NULL DEFAULT 0,
    upper_bound_units       integer       NOT NULL DEFAULT 0,
    confidence_pct          numeric(5,2)  NOT NULL DEFAULT 80.00,
    generated_at            timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT demand_forecast_snapshots_uq UNIQUE NULLS NOT DISTINCT (
        merchant_id, snapshot_date, variant_id, seller_store_id, warehouse_id, marketplace_code, horizon_days
    )
);
CREATE INDEX IF NOT EXISTS demand_forecast_snapshots_eval_idx
    ON inventory.demand_forecast_snapshots (merchant_id, snapshot_date DESC, horizon_days);

CREATE TABLE IF NOT EXISTS inventory.demand_alerts (
    id                 uuid         PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    alert_code         varchar(40)  NOT NULL,
    merchant_id        uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    product_id         uuid         NULL REFERENCES inventory.products (id) ON DELETE CASCADE,
    variant_id         uuid         NOT NULL REFERENCES inventory.product_variants (id) ON DELETE CASCADE,
    sku                varchar(120) NOT NULL,
    seller_store_id    uuid         NULL REFERENCES commerce.seller_stores (id) ON DELETE SET NULL,
    warehouse_id       uuid         NULL REFERENCES inventory.warehouses (id) ON DELETE SET NULL,
    alert_type         varchar(40)  NOT NULL CHECK (alert_type IN (
                           'HIGH_DEMAND_INCREASE',
                           'LOW_DEMAND',
                           'LOW_STOCK_COVERAGE',
                           'CRITICAL_STOCK',
                           'STOCKOUT_PREDICTED',
                           'REORDER_POINT_REACHED',
                           'SAFETY_STOCK_BREACHED',
                           'FORECAST_DEVIATION',
                           'INCOMING_STOCK_DELAYED'
                       )),
    severity           varchar(20)  NOT NULL CHECK (severity IN ('CRITICAL', 'HIGH', 'MEDIUM', 'LOW')),
    status             varchar(25)  NOT NULL DEFAULT 'NEW' CHECK (status IN (
                           'NEW',
                           'ACKNOWLEDGED',
                           'UNDER_REVIEW',
                           'ACTION_REQUIRED',
                           'RESOLVED',
                           'DISMISSED'
                       )),
    summary            text         NOT NULL,
    recommended_action text         NOT NULL,
    metadata           jsonb        NOT NULL DEFAULT '{}'::jsonb,
    assigned_to        uuid         NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    resolution_note    text         NOT NULL DEFAULT '',
    triggered_at       timestamptz  NOT NULL DEFAULT now(),
    updated_at         timestamptz  NOT NULL DEFAULT now(),
    resolved_at        timestamptz  NULL,
    CONSTRAINT demand_alerts_active_dedup_uq UNIQUE NULLS NOT DISTINCT (
        merchant_id, variant_id, warehouse_id, alert_type
    )
);
CREATE INDEX IF NOT EXISTS demand_alerts_merchant_status_idx
    ON inventory.demand_alerts (merchant_id, status, severity, triggered_at DESC);

CREATE TABLE IF NOT EXISTS procure.replenishment_recommendations (
    id                      uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    request_id              uuid          NOT NULL DEFAULT public.uuid_generate_v7(),
    request_code            varchar(40)   NOT NULL,
    recommendation_code     varchar(40)   NOT NULL,
    merchant_id             uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    product_id              uuid          NOT NULL REFERENCES inventory.products (id) ON DELETE CASCADE,
    variant_id              uuid          NOT NULL REFERENCES inventory.product_variants (id) ON DELETE CASCADE,
    sku                     varchar(120)  NOT NULL,
    seller_store_id         uuid          NULL REFERENCES commerce.seller_stores (id) ON DELETE SET NULL,
    warehouse_id            uuid          NULL REFERENCES inventory.warehouses (id) ON DELETE SET NULL,
    supplier_id             uuid          NULL REFERENCES procure.suppliers (id) ON DELETE SET NULL,
    supplier_lead_time_days integer       NOT NULL DEFAULT 14,
    available_stock         integer       NOT NULL DEFAULT 0,
    incoming_stock          integer       NOT NULL DEFAULT 0,
    safety_stock            integer       NOT NULL DEFAULT 0,
    reorder_point           integer       NOT NULL DEFAULT 0,
    forecast_daily_demand   numeric(12,4) NOT NULL DEFAULT 0,
    target_horizon_days     integer       NOT NULL DEFAULT 30,
    recommended_qty         integer       NOT NULL CHECK (recommended_qty > 0),
    estimated_unit_cost     numeric(16,2) NOT NULL DEFAULT 0,
    required_purchase_date  date          NOT NULL DEFAULT CURRENT_DATE,
    estimated_stockout_date date          NULL,
    status                  varchar(30)   NOT NULL DEFAULT 'PENDING_PROCURE_REVIEW',
    po_number               varchar(60)   NOT NULL DEFAULT '',
    rejected_reason         text          NOT NULL DEFAULT '',
    rejected_by             uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    rejected_at             timestamptz   NULL,
    notes                   text          NOT NULL DEFAULT '',
    created_by              uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at              timestamptz   NOT NULL DEFAULT now(),
    updated_at              timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT procure_replenishment_status_chk
        CHECK (status IN ('PENDING_PROCURE_REVIEW', 'REVIEWED', 'CONVERTED_TO_PO', 'REJECTED', 'DISMISSED'))
);
-- Profit priority the SKU was sent with: HIGH, MEDIUM, LOW, UNKNOWN; '' = older row.
ALTER TABLE procure.replenishment_recommendations
    ADD COLUMN IF NOT EXISTS profit_priority varchar(10) NOT NULL DEFAULT '';

ALTER TABLE procure.replenishment_recommendations
    ADD COLUMN IF NOT EXISTS request_id uuid,
    ADD COLUMN IF NOT EXISTS request_code varchar(40),
    ADD COLUMN IF NOT EXISTS po_number varchar(60) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS rejected_reason text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS rejected_by uuid NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS rejected_at timestamptz NULL;
DO $$
DECLARE
    con_rec record;
BEGIN
    FOR con_rec IN
        SELECT c.conname
        FROM pg_constraint c
        JOIN pg_class t ON t.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = t.relnamespace
        WHERE n.nspname = 'procure'
          AND t.relname = 'replenishment_recommendations'
          AND c.contype = 'c'
          AND pg_get_constraintdef(c.oid) ILIKE '%PENDING_PROCURE_REVIEW%'
          AND c.conname <> 'procure_replenishment_status_chk'
    LOOP
        EXECUTE format('ALTER TABLE procure.replenishment_recommendations DROP CONSTRAINT IF EXISTS %I', con_rec.conname);
    END LOOP;
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint c
        JOIN pg_class t ON t.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = t.relnamespace
        WHERE n.nspname = 'procure'
          AND t.relname = 'replenishment_recommendations'
          AND c.conname = 'procure_replenishment_status_chk'
    ) THEN
        ALTER TABLE procure.replenishment_recommendations
            ADD CONSTRAINT procure_replenishment_status_chk
            CHECK (status IN ('PENDING_PROCURE_REVIEW', 'REVIEWED', 'CONVERTED_TO_PO', 'REJECTED', 'DISMISSED'));
    END IF;
END $$;
WITH legacy_groups AS (
    SELECT
        merchant_id,
        status,
        notes,
        (created_at AT TIME ZONE 'Asia/Jakarta')::date AS wib_date,
        public.uuid_generate_v7() AS gen_req_id,
        ROW_NUMBER() OVER (PARTITION BY merchant_id ORDER BY MIN(created_at) ASC) AS seq_no
    FROM procure.replenishment_recommendations
    WHERE request_id IS NULL OR request_code IS NULL OR request_code = ''
    GROUP BY merchant_id, status, notes, (created_at AT TIME ZONE 'Asia/Jakarta')::date
)
UPDATE procure.replenishment_recommendations r
SET request_id   = lg.gen_req_id,
    request_code = 'REQ-' || to_char(lg.wib_date, 'YYMMDD') || '-' || LPAD(lg.seq_no::text, 4, '0')
FROM legacy_groups lg
WHERE (r.request_id IS NULL OR r.request_code IS NULL OR r.request_code = '')
  AND r.merchant_id = lg.merchant_id
  AND r.status = lg.status
  AND r.notes = lg.notes
  AND (r.created_at AT TIME ZONE 'Asia/Jakarta')::date = lg.wib_date;
ALTER TABLE procure.replenishment_recommendations
    ALTER COLUMN request_id SET DEFAULT public.uuid_generate_v7(),
    ALTER COLUMN request_id SET NOT NULL,
    ALTER COLUMN request_code SET NOT NULL;
CREATE INDEX IF NOT EXISTS procure_replenishment_recs_merchant_idx
    ON procure.replenishment_recommendations (merchant_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS procure_replenishment_recs_req_idx
    ON procure.replenishment_recommendations (merchant_id, status, request_id, created_at DESC);

CREATE TABLE IF NOT EXISTS inventory.demand_audit_logs (
    id             uuid         PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id    uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    actor_user_id  uuid         NULL,
    action         varchar(80)  NOT NULL,
    entity_type    varchar(60)  NOT NULL,
    entity_id      varchar(100) NOT NULL DEFAULT '',
    payload        jsonb        NOT NULL DEFAULT '{}'::jsonb,
    created_at     timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS demand_audit_logs_merchant_idx ON inventory.demand_audit_logs (merchant_id, created_at DESC);
;

-- startup statement 76
-- Business Performance Summary (Settings > Laporan Email): scheduled e-mail
-- reports of a merchant, and every delivery of them. Idempotent.
CREATE TABLE IF NOT EXISTS identity.business_reports (
    id           uuid         PRIMARY KEY,
    merchant_id  uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    name         varchar(100) NOT NULL,
    enabled      boolean      NOT NULL DEFAULT true,
    frequency    varchar(10)  NOT NULL CHECK (frequency IN ('DAILY', 'WEEKLY', 'MONTHLY')),
    send_hour    smallint     NOT NULL DEFAULT 7 CHECK (send_hour BETWEEN 0 AND 23), -- WIB
    weekday      smallint     NOT NULL DEFAULT 1 CHECK (weekday BETWEEN 1 AND 7),    -- 1 = Monday, WEEKLY; MONTHLY goes on the 1st
    store_ids    uuid[]       NOT NULL DEFAULT '{}',                                 -- empty = every store
    product_ids  uuid[]       NOT NULL DEFAULT '{}',                                 -- master products, empty = every product
    items        text[]       NOT NULL,
    recipients   text[]       NOT NULL,
    -- Slots before this moment are never sent: set when the report is created,
    -- switched on or rescheduled.
    active_since timestamptz  NOT NULL DEFAULT now(),
    updated_by   uuid         NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at   timestamptz  NOT NULL DEFAULT now(),
    updated_at   timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS business_reports_merchant_idx ON identity.business_reports (merchant_id);

CREATE TABLE IF NOT EXISTS identity.business_report_deliveries (
    id          uuid        PRIMARY KEY,
    merchant_id uuid        NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    report_id   uuid        NULL REFERENCES identity.business_reports (id) ON DELETE CASCADE, -- NULL: test of an unsaved report
    kind        varchar(10) NOT NULL CHECK (kind IN ('SCHEDULED', 'TEST')),
    frequency   varchar(10) NOT NULL,
    send_date   date        NOT NULL, -- WIB day of the slot (of the click, for a test)
    period_from date        NOT NULL,
    period_to   date        NOT NULL,
    status      varchar(10) NOT NULL CHECK (status IN ('SENDING', 'SENT', 'FAILED')),
    sent_to     text[]      NOT NULL DEFAULT '{}',
    failed_to   text[]      NOT NULL DEFAULT '{}',
    error       varchar(300) NOT NULL DEFAULT '',
    attempts    smallint    NOT NULL DEFAULT 1,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
-- Tables of earlier builds: the send date was missing, and the day of the month
-- and the data range could be chosen instead of following the frequency.
ALTER TABLE identity.business_reports DROP COLUMN IF EXISTS month_day, DROP COLUMN IF EXISTS data_range;
ALTER TABLE identity.business_reports ADD COLUMN IF NOT EXISTS product_ids uuid[] NOT NULL DEFAULT '{}';
-- Days in a row a product must lose money before the report alerts on it.
ALTER TABLE identity.business_reports ADD COLUMN IF NOT EXISTS loss_streak_days smallint NOT NULL DEFAULT 3;
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = 'identity' AND table_name = 'business_report_deliveries' AND column_name = 'send_date') THEN
        ALTER TABLE identity.business_report_deliveries ADD COLUMN send_date date;
        UPDATE identity.business_report_deliveries SET send_date = (created_at AT TIME ZONE 'Asia/Jakarta')::date;
        ALTER TABLE identity.business_report_deliveries ALTER COLUMN send_date SET NOT NULL;
    END IF;
END $$;
DROP INDEX IF EXISTS identity.business_report_deliveries_period_uq;
-- One scheduled delivery per day, however many workers run.
CREATE UNIQUE INDEX IF NOT EXISTS business_report_deliveries_day_uq
    ON identity.business_report_deliveries (report_id, send_date) WHERE kind = 'SCHEDULED';
CREATE INDEX IF NOT EXISTS business_report_deliveries_merchant_idx
    ON identity.business_report_deliveries (merchant_id, created_at DESC);

-- Last tick of the scheduler, so the settings page can tell when none runs.
CREATE TABLE IF NOT EXISTS identity.business_report_scheduler (
    id      boolean     PRIMARY KEY DEFAULT true CHECK (id),
    seen_at timestamptz NOT NULL
);
;

-- startup statement 77
-- Web Push: the server's VAPID key pair, the browsers that asked for notifications and
-- the last operating profit announced per merchant. Idempotent.
CREATE TABLE IF NOT EXISTS identity.webpush_keys (
    id          boolean     PRIMARY KEY DEFAULT true CHECK (id),
    public_key  bytea       NOT NULL, -- uncompressed P-256 point, 65 bytes
    private_key bytea       NOT NULL, -- P-256 scalar, 32 bytes
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS identity.push_subscriptions (
    id             uuid         PRIMARY KEY DEFAULT gen_random_uuid(),
    merchant_id    uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    user_id        uuid         NOT NULL REFERENCES identity.users (id) ON DELETE CASCADE,
    endpoint       text         NOT NULL UNIQUE,
    p256dh         text         NOT NULL,
    auth           text         NOT NULL,
    message_choice varchar(40)  NOT NULL DEFAULT 'yey',
    user_agent     varchar(300) NOT NULL DEFAULT '',
    failures       smallint     NOT NULL DEFAULT 0,
    last_sent_at   timestamptz  NULL,
    created_at     timestamptz  NOT NULL DEFAULT now(),
    updated_at     timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS push_subscriptions_member_idx ON identity.push_subscriptions (merchant_id, user_id);

-- Last profit announced, per merchant and the stores a subscriber may see ('' = all).
CREATE TABLE IF NOT EXISTS identity.push_profit_state (
    merchant_id uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    scope_key   text          NOT NULL,
    day         date          NOT NULL,
    profit      numeric(16,2) NOT NULL,
    updated_at  timestamptz   NOT NULL DEFAULT now(),
    PRIMARY KEY (merchant_id, scope_key)
);
;

-- startup statement 78
ALTER TABLE orders ADD COLUMN IF NOT EXISTS pii_scrubbed_at timestamptz NULL
;

-- startup statement 79
CREATE INDEX IF NOT EXISTS orders_pii_retention_due_idx
		 ON orders (order_date)
		 WHERE pii_scrubbed_at IS NULL
		   AND order_status IN ('COMPLETED', 'CANCELLED', 'RETURNED')
;

-- startup statement 81
DO $$
DECLARE
    pair text[];
    pairs text[][] := ARRAY[
        ARRAY['shopee_ads_daily', 'ads_daily'],
        ARRAY['shopee_ads_campaigns', 'ads_campaigns'],
        ARRAY['shopee_ads_campaign_daily', 'ads_campaign_daily'],
        ARRAY['shopee_ads_campaign_settings_daily', 'ads_campaign_settings_daily'],
        ARRAY['shopee_ads_hourly', 'ads_hourly'],
        ARRAY['shopee_ads_campaign_hourly', 'ads_campaign_hourly'],
        ARRAY['shopee_ads_hourly_days', 'ads_hourly_days'],
        ARRAY['shopee_ads_sync', 'ads_sync']
    ];
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended('schema:insight_ads', 0));

    FOREACH pair SLICE 1 IN ARRAY pairs LOOP
        IF to_regclass('insight.' || pair[1]) IS NOT NULL
           AND to_regclass('insight.' || pair[2]) IS NULL THEN
            EXECUTE format('ALTER TABLE insight.%I RENAME TO %I', pair[1], pair[2]);
        END IF;
    END LOOP;

    IF to_regclass('insight.shopee_ads_campaign_daily_date_idx') IS NOT NULL
       AND to_regclass('insight.ads_campaign_daily_date_idx') IS NULL THEN
        ALTER INDEX insight.shopee_ads_campaign_daily_date_idx RENAME TO ads_campaign_daily_date_idx;
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS insight.ads_daily (
    merchant_id        uuid          NOT NULL,
    channel_account_id uuid          NOT NULL,
    channel_code       varchar(40)   NOT NULL DEFAULT 'SHOPEE',
    date               date          NOT NULL,
    impressions        bigint        NOT NULL DEFAULT 0,
    clicks             bigint        NOT NULL DEFAULT 0,
    expense            numeric(16,2) NOT NULL DEFAULT 0,
    broad_orders       integer       NOT NULL DEFAULT 0,
    direct_orders      integer       NOT NULL DEFAULT 0,
    broad_items_sold   integer       NOT NULL DEFAULT 0,
    direct_items_sold  integer       NOT NULL DEFAULT 0,
    broad_gmv          numeric(16,2) NOT NULL DEFAULT 0,
    direct_gmv         numeric(16,2) NOT NULL DEFAULT 0,
    synced_at          timestamptz   NOT NULL DEFAULT now(),
    PRIMARY KEY (merchant_id, channel_account_id, date)
);
CREATE TABLE IF NOT EXISTS insight.ads_campaigns (
    merchant_id        uuid          NOT NULL,
    channel_account_id uuid          NOT NULL,
    channel_code       varchar(40)   NOT NULL DEFAULT 'SHOPEE',
    campaign_id        bigint        NOT NULL,
    ad_type            text,
    name               text,
    status             text,
    placement          text,
    daily_budget       numeric(16,2) NOT NULL DEFAULT 0,
    roas_target        numeric(10,2) NOT NULL DEFAULT 0,
    settings_synced    boolean       NOT NULL DEFAULT false,
    item_ids           bigint[]      NOT NULL DEFAULT '{}',
    updated_at         timestamptz   NOT NULL DEFAULT now(),
    PRIMARY KEY (merchant_id, channel_account_id, campaign_id)
);
ALTER TABLE insight.ads_campaigns ADD COLUMN IF NOT EXISTS daily_budget numeric(16,2) NOT NULL DEFAULT 0;
ALTER TABLE insight.ads_campaigns ADD COLUMN IF NOT EXISTS roas_target numeric(10,2) NOT NULL DEFAULT 0;
-- The ROAS target and budget each campaign had on a WIB day, kept from the day this
-- table exists so Profit Optimization can tell which target gave the best profit.
CREATE TABLE IF NOT EXISTS insight.ads_campaign_settings_daily (
    merchant_id        uuid          NOT NULL,
    channel_account_id uuid          NOT NULL,
    channel_code       varchar(40)   NOT NULL DEFAULT 'SHOPEE',
    campaign_id        bigint        NOT NULL,
    date               date          NOT NULL,
    roas_target        numeric(10,2) NOT NULL DEFAULT 0,
    daily_budget       numeric(16,2) NOT NULL DEFAULT 0,
    PRIMARY KEY (merchant_id, channel_account_id, campaign_id, date)
);
-- Today's settings of the campaigns already known.
INSERT INTO insight.ads_campaign_settings_daily (merchant_id, channel_account_id, campaign_id, date, roas_target, daily_budget)
SELECT merchant_id, channel_account_id, campaign_id, (now() AT TIME ZONE 'Asia/Jakarta')::date, roas_target, daily_budget
FROM insight.ads_campaigns WHERE settings_synced
ON CONFLICT DO NOTHING;
ALTER TABLE insight.ads_campaigns ADD COLUMN IF NOT EXISTS settings_synced boolean NOT NULL DEFAULT false;
CREATE TABLE IF NOT EXISTS insight.ads_campaign_daily (
    merchant_id        uuid          NOT NULL,
    channel_account_id uuid          NOT NULL,
    channel_code       varchar(40)   NOT NULL DEFAULT 'SHOPEE',
    campaign_id        bigint        NOT NULL,
    date               date          NOT NULL,
    impressions        bigint        NOT NULL DEFAULT 0,
    clicks             bigint        NOT NULL DEFAULT 0,
    expense            numeric(16,2) NOT NULL DEFAULT 0,
    broad_orders       integer       NOT NULL DEFAULT 0,
    broad_items_sold   integer       NOT NULL DEFAULT 0,
    broad_gmv          numeric(16,2) NOT NULL DEFAULT 0,
    PRIMARY KEY (merchant_id, channel_account_id, campaign_id, date)
);
CREATE INDEX IF NOT EXISTS ads_campaign_daily_date_idx ON insight.ads_campaign_daily (merchant_id, date);
-- Performance per hour of the day (WIB), for conversion by hour. A day is listed
-- in ads_hourly_days once pulled, also when it had no clicks.
CREATE TABLE IF NOT EXISTS insight.ads_hourly (
    merchant_id        uuid          NOT NULL,
    channel_account_id uuid          NOT NULL,
    channel_code       varchar(40)   NOT NULL DEFAULT 'SHOPEE',
    date               date          NOT NULL,
    hour               smallint      NOT NULL CHECK (hour BETWEEN 0 AND 23),
    impressions        bigint        NOT NULL DEFAULT 0,
    clicks             bigint        NOT NULL DEFAULT 0,
    expense            numeric(16,2) NOT NULL DEFAULT 0,
    broad_orders       integer       NOT NULL DEFAULT 0,
    broad_gmv          numeric(16,2) NOT NULL DEFAULT 0,
    PRIMARY KEY (merchant_id, channel_account_id, date, hour)
);
CREATE TABLE IF NOT EXISTS insight.ads_campaign_hourly (
    merchant_id        uuid          NOT NULL,
    channel_account_id uuid          NOT NULL,
    channel_code       varchar(40)   NOT NULL DEFAULT 'SHOPEE',
    campaign_id        bigint        NOT NULL,
    date               date          NOT NULL,
    hour               smallint      NOT NULL CHECK (hour BETWEEN 0 AND 23),
    impressions        bigint        NOT NULL DEFAULT 0,
    clicks             bigint        NOT NULL DEFAULT 0,
    expense            numeric(16,2) NOT NULL DEFAULT 0,
    broad_orders       integer       NOT NULL DEFAULT 0,
    broad_gmv          numeric(16,2) NOT NULL DEFAULT 0,
    PRIMARY KEY (merchant_id, channel_account_id, date, campaign_id, hour)
);
CREATE TABLE IF NOT EXISTS insight.ads_hourly_days (
    merchant_id        uuid        NOT NULL,
    channel_account_id uuid        NOT NULL,
    channel_code       varchar(40) NOT NULL DEFAULT 'SHOPEE',
    date               date        NOT NULL,
    synced_at          timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (merchant_id, channel_account_id, date)
);
CREATE TABLE IF NOT EXISTS insight.ads_sync (
    merchant_id        uuid        NOT NULL,
    channel_account_id uuid        NOT NULL,
    channel_code       varchar(40) NOT NULL DEFAULT 'SHOPEE',
    shop_name          text        NOT NULL DEFAULT '',
    balance            numeric(16,2),
    period_from        date,
    period_to          date,
    last_synced_at     timestamptz,
    last_error         text,
    permission_denied  boolean     NOT NULL DEFAULT false,
    PRIMARY KEY (merchant_id, channel_account_id)
);

DO $$
DECLARE
    tbl text;
BEGIN
    FOREACH tbl IN ARRAY ARRAY[
        'ads_daily',
        'ads_campaigns',
        'ads_campaign_daily',
        'ads_campaign_settings_daily',
        'ads_hourly',
        'ads_campaign_hourly',
        'ads_hourly_days',
        'ads_sync'
    ] LOOP
        IF NOT EXISTS (
            SELECT 1 FROM information_schema.columns
            WHERE table_schema = 'insight' AND table_name = tbl AND column_name = 'channel_code'
        ) THEN
            EXECUTE format('ALTER TABLE insight.%I ADD COLUMN channel_code varchar(40) NOT NULL DEFAULT ''SHOPEE''', tbl);
        END IF;
    END LOOP;
END $$;

-- The uploaded Ads CSV report (insight.ads_performance) is replaced by
-- the same columns over the Open API campaign data, so ProfitOS, RiskGuard,
-- SalesPro and the dashboard read the synced ads. One row per product campaign.
-- insight.ads_performance_between(from, to) sums the given days (ProfitOS
-- period filter); the view insight.ads_performance sums every synced day.
-- Only broad (all attributed) conversions exist per campaign, so the
-- *_langsung columns carry the broad figures.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.tables
               WHERE table_schema = 'insight' AND table_name = 'ads_performance' AND table_type = 'BASE TABLE') THEN
        DROP TABLE insight.ads_performance;
    END IF;
    CREATE OR REPLACE FUNCTION insight.ads_performance_between(p_from date, p_to date)
    RETURNS TABLE (
        id bigint, merchant_id uuid, urutan int4, nama_iklan text, status varchar, kode_produk varchar,
        mode_bidding text, penempatan_iklan text, tanggal_mulai timestamp, tanggal_selesai varchar,
        dilihat bigint, jumlah_klik bigint, persentase_klik numeric, konversi int4, konversi_langsung int4,
        tingkat_konversi numeric, tingkat_konversi_langsung numeric, biaya_per_konversi numeric,
        biaya_per_konversi_langsung numeric, produk_terjual int4, terjual_langsung int4,
        omzet_penjualan numeric, penjualan_langsung numeric, biaya numeric, efektivitas_iklan numeric,
        efektivitas_langsung numeric, acos numeric, acos_langsung numeric, voucher_amount numeric,
        vouchered_sales numeric, created_at timestamp)
    LANGUAGE sql STABLE AS $f$
    WITH agg AS (
        SELECT d.merchant_id, d.channel_account_id, d.campaign_id,
               MIN(d.date) AS first_date, MAX(d.date) AS last_date,
               SUM(d.impressions)::bigint AS views, SUM(d.clicks)::bigint AS clicks,
               SUM(d.broad_orders)::int AS orders, SUM(d.broad_items_sold)::int AS items,
               SUM(d.broad_gmv)::numeric(20,2) AS gmv, SUM(d.expense)::numeric(20,2) AS spend
        FROM insight.ads_campaign_daily d
        WHERE d.date >= p_from AND d.date <= p_to
        GROUP BY d.merchant_id, d.channel_account_id, d.campaign_id
        HAVING SUM(d.expense) > 0 OR SUM(d.broad_gmv) > 0
    )
    SELECT a.campaign_id,
           a.merchant_id,
           (ROW_NUMBER() OVER (PARTITION BY a.merchant_id ORDER BY a.spend DESC))::int4,
           COALESCE(NULLIF(c.name, ''), 'Kampanye ' || a.campaign_id),
           c.status::varchar,
           (c.item_ids[1])::text::varchar,
           c.ad_type,
           c.placement,
           a.first_date::timestamp,
           a.last_date::text::varchar,
           a.views,
           a.clicks,
           ROUND(a.clicks * 100.0 / NULLIF(a.views, 0), 4),
           a.orders,
           a.orders,
           ROUND(a.orders * 100.0 / NULLIF(a.clicks, 0), 4),
           ROUND(a.orders * 100.0 / NULLIF(a.clicks, 0), 4),
           ROUND(a.spend / NULLIF(a.orders, 0), 4),
           ROUND(a.spend / NULLIF(a.orders, 0), 4),
           a.items,
           a.items,
           a.gmv,
           a.gmv,
           a.spend,
           ROUND(a.gmv / NULLIF(a.spend, 0), 4),
           ROUND(a.gmv / NULLIF(a.spend, 0), 4),
           ROUND(a.spend * 100.0 / NULLIF(a.gmv, 0), 4),
           ROUND(a.spend * 100.0 / NULLIF(a.gmv, 0), 4),
           NULL::numeric,
           NULL::numeric,
           c.updated_at::timestamp
    FROM agg a
    LEFT JOIN insight.ads_campaigns c
           ON c.merchant_id = a.merchant_id AND c.channel_account_id = a.channel_account_id
          AND c.campaign_id = a.campaign_id
    $f$;
    CREATE OR REPLACE VIEW insight.ads_performance AS
    SELECT * FROM insight.ads_performance_between('-infinity'::date, 'infinity'::date);
END $$;
;

-- startup statement 83
CREATE SCHEMA IF NOT EXISTS affiliate;

CREATE TABLE IF NOT EXISTS affiliate.partners (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email text NOT NULL UNIQUE,
  password_hash text NOT NULL,
  full_name text NOT NULL,
  phone text NOT NULL DEFAULT '',
  referral_code text NOT NULL UNIQUE,
  commission_pct numeric(5,2) NOT NULL DEFAULT 20.00,
  bank_name text NOT NULL DEFAULT '',
  bank_account_no text NOT NULL DEFAULT '',
  bank_account_holder text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'SUSPENDED')),
  last_login_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS affiliate.sessions (
  token_hash text PRIMARY KEY,
  partner_id uuid NOT NULL REFERENCES affiliate.partners(id) ON DELETE CASCADE,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS affiliate_sessions_partner_idx ON affiliate.sessions (partner_id);
CREATE INDEX IF NOT EXISTS affiliate_sessions_expires_idx ON affiliate.sessions (expires_at);

CREATE TABLE IF NOT EXISTS affiliate.referrals (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  partner_id uuid NOT NULL REFERENCES affiliate.partners(id) ON DELETE CASCADE,
  merchant_id uuid UNIQUE,
  merchant_name text NOT NULL DEFAULT '',
  referred_email text NOT NULL,
  status text NOT NULL DEFAULT 'REGISTERED' CHECK (status IN ('REGISTERED', 'SUBSCRIBED', 'CHURNED')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS affiliate_referrals_partner_idx ON affiliate.referrals (partner_id, created_at DESC);

CREATE TABLE IF NOT EXISTS affiliate.commissions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  partner_id uuid NOT NULL REFERENCES affiliate.partners(id) ON DELETE CASCADE,
  referral_id uuid REFERENCES affiliate.referrals(id) ON DELETE SET NULL,
  invoice_no text NOT NULL DEFAULT '',
  gross_amount bigint NOT NULL DEFAULT 0,
  commission_pct numeric(5,2) NOT NULL DEFAULT 20.00,
  commission_amount bigint NOT NULL DEFAULT 0,
  status text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'APPROVED', 'PAID', 'CANCELLED')),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS affiliate_commissions_partner_idx ON affiliate.commissions (partner_id, created_at DESC);
UPDATE affiliate.commissions SET status = 'APPROVED' WHERE status = 'PAID';

CREATE TABLE IF NOT EXISTS affiliate.payouts (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  partner_id uuid NOT NULL REFERENCES affiliate.partners(id) ON DELETE CASCADE,
  amount bigint NOT NULL CHECK (amount > 0),
  bank_name text NOT NULL,
  bank_account_no text NOT NULL,
  bank_account_holder text NOT NULL,
  status text NOT NULL DEFAULT 'REQUESTED' CHECK (status IN ('REQUESTED', 'PROCESSING', 'PAID', 'REJECTED')),
  notes text NOT NULL DEFAULT '',
  requested_at timestamptz NOT NULL DEFAULT now(),
  paid_at timestamptz
);
CREATE INDEX IF NOT EXISTS affiliate_payouts_partner_idx ON affiliate.payouts (partner_id, requested_at DESC);

CREATE TABLE IF NOT EXISTS affiliate.clicks (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  partner_id uuid NOT NULL REFERENCES affiliate.partners(id) ON DELETE CASCADE,
  referral_code text NOT NULL,
  ip_hash text NOT NULL DEFAULT '',
  user_agent text NOT NULL DEFAULT '',
  landing_path text NOT NULL DEFAULT '/',
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS affiliate_clicks_partner_idx ON affiliate.clicks (partner_id, created_at DESC);
CREATE INDEX IF NOT EXISTS affiliate_clicks_dedupe_idx ON affiliate.clicks (partner_id, ip_hash, created_at DESC);

CREATE TABLE IF NOT EXISTS affiliate.audit_logs (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  partner_id uuid REFERENCES affiliate.partners(id) ON DELETE SET NULL,
  event text NOT NULL,
  metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS affiliate_audit_logs_partner_idx ON affiliate.audit_logs (partner_id, created_at DESC);

CREATE TABLE IF NOT EXISTS affiliate.password_resets (
  token_hash char(64) PRIMARY KEY,
  partner_id uuid NOT NULL REFERENCES affiliate.partners(id) ON DELETE CASCADE,
  expires_at timestamptz NOT NULL,
  used_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS affiliate_password_resets_partner_idx ON affiliate.password_resets (partner_id);
;

-- Lazy DDL that ran on first use instead of at startup.
ALTER TABLE warehouses
    ADD COLUMN IF NOT EXISTS warehouse_type varchar(30)  NOT NULL DEFAULT 'FULFILLMENT',
    ADD COLUMN IF NOT EXISTS city           varchar(120) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS address        varchar(500) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS manager_name   varchar(120) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS staff_count    integer      NOT NULL DEFAULT 0 CHECK (staff_count >= 0),
    ADD COLUMN IF NOT EXISTS capacity_units integer      NOT NULL DEFAULT 0 CHECK (capacity_units >= 0);

ALTER TABLE goods_receiving_items
    ADD COLUMN IF NOT EXISTS warehouse_id uuid,
    ADD COLUMN IF NOT EXISTS location_id uuid;

CREATE TABLE IF NOT EXISTS inventory.ai_knowledge_chunks (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    merchant_id uuid REFERENCES merchants (id) ON DELETE CASCADE,
    source_type text NOT NULL,
    source_id   text NOT NULL,
    title       text NOT NULL,
    content     text NOT NULL,
    metadata    jsonb NOT NULL DEFAULT '{}'::jsonb,
    embedding   text,
    tsv         tsvector GENERATED ALWAYS AS (
                    to_tsvector('simple', coalesce(title, '') || ' ' || coalesce(content, ''))
                ) STORED,
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS ai_knowledge_global_uq
    ON inventory.ai_knowledge_chunks (source_type, source_id) WHERE merchant_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ai_knowledge_merchant_uq
    ON inventory.ai_knowledge_chunks (merchant_id, source_type, source_id) WHERE merchant_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS ai_knowledge_tsv_idx
    ON inventory.ai_knowledge_chunks USING gin (tsv);
