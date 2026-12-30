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

-- identity.prevent_audit_logs_mutation() is owned by migrations (0043, 0085):
-- the 0085 version lets ON DELETE SET NULL clear merchant_id/actor_user_id.
-- Redefining it here at startup used to replace that version with a stricter
-- one, which made deleting a user or merchant fail.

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
