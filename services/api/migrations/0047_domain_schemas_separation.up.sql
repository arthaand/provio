-- ============================================================================
-- 0047: Domain Schema Separation (identity, sentrix, procure, insight)
--
-- Separates provio-db objects by business domain and feature:
--   1. identity : Authentication, Authorization, RBAC, Sessions, OAuth,
--                 Trusted-Device OTP, Email Invitations, Approval Policies,
--                 and Immutable Security Audit Logs.
--   2. sentrix  : PROViO Sentrix Omnichannel Core (Stores, Channel Accounts,
--                 Master Catalog, Multi-Warehouse Inventory, Monthly
--                 Partitioned inventory_ledger, Stock Opname, Unified Orders,
--                 Returns, Fulfillment, SyncHub, Reconciliation, Outbox/Inbox).
--   3. procure  : PROViO Procure (Suppliers, Purchase Orders, PO Items,
--                 PO Landed Costs, Goods Receivings / GRN, HPP Settings &
--                 Variant Cost History).
--   4. insight  : PROViO Insight Analytics Warehouse (fact_order_lines,
--                 dim_products, product_cost, costs, shopee_ads_*, ETL
--                 watermarks, data_quality).
--
-- Schema public is reserved strictly for PostgreSQL extensions (pgcrypto) and
-- shared utility functions (public.uuid_generate_v7()).
-- All operations use ALTER ... SET SCHEMA to preserve data, OIDs, sequences,
-- indexes, foreign keys, and triggers non-destructively and idempotently.
-- ============================================================================

CREATE SCHEMA IF NOT EXISTS identity;
CREATE SCHEMA IF NOT EXISTS sentrix;
CREATE SCHEMA IF NOT EXISTS procure;
CREATE SCHEMA IF NOT EXISTS insight;

DO $$
BEGIN
    EXECUTE format(
        'ALTER DATABASE %I SET search_path TO sentrix, identity, procure, public',
        current_database()
    );
EXCEPTION WHEN insufficient_privilege THEN
    RAISE NOTICE 'Skipping ALTER DATABASE search_path due to insufficient privilege';
END $$;

SET search_path TO sentrix, identity, procure, public;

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

    sentrix_tables text[] := ARRAY[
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
        'shipment_items',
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

    sentrix_views text[] := ARRAY[
        'stores',
        'sku_mappings',
        'channel_sync_logs',
        'stock_sync_jobs',
        'stock_sync_logs',
        'warehouse_transfers'
    ];

    sentrix_functions text[] := ARRAY[
        'enforce_store_marketplace_limit',
        'inventory_ledger_append_only',
        'inventory_ledger_global_uniqueness',
        'sync_channel_connection_from_account'
    ];
BEGIN
    -- 1. Move authentication, authorization, governance & audit tables -> identity
    FOREACH tbl IN ARRAY identity_tables LOOP
        IF to_regclass('public.' || quote_ident(tbl)) IS NOT NULL
           AND to_regclass('identity.' || quote_ident(tbl)) IS NULL THEN
            EXECUTE format('ALTER TABLE public.%I SET SCHEMA identity', tbl);
        END IF;
    END LOOP;

    -- 2. Move procurement & HPP costing tables -> procure
    FOREACH tbl IN ARRAY procure_tables LOOP
        IF to_regclass('public.' || quote_ident(tbl)) IS NOT NULL
           AND to_regclass('procure.' || quote_ident(tbl)) IS NULL THEN
            EXECUTE format('ALTER TABLE public.%I SET SCHEMA procure', tbl);
        END IF;
    END LOOP;

    -- 3. Move partitioned inventory_ledger parent + all child partitions -> sentrix
    IF to_regclass('public.inventory_ledger') IS NOT NULL
       AND to_regclass('sentrix.inventory_ledger') IS NULL THEN
        ALTER TABLE public.inventory_ledger SET SCHEMA sentrix;
    END IF;

    FOR rec IN
        SELECT child.relname AS part_name
        FROM pg_inherits i
        JOIN pg_class parent ON parent.oid = i.inhparent
        JOIN pg_namespace pn ON pn.oid = parent.relnamespace
        JOIN pg_class child ON child.oid = i.inhrelid
        JOIN pg_namespace cn ON cn.oid = child.relnamespace
        WHERE pn.nspname IN ('sentrix', 'public')
          AND parent.relname = 'inventory_ledger'
          AND cn.nspname = 'public'
    LOOP
        IF to_regclass('sentrix.' || quote_ident(rec.part_name)) IS NULL THEN
            EXECUTE format('ALTER TABLE public.%I SET SCHEMA sentrix', rec.part_name);
        END IF;
    END LOOP;

    -- 4. Move omnichannel, catalog, warehouse, inventory, order & sync tables -> sentrix
    FOREACH tbl IN ARRAY sentrix_tables LOOP
        IF to_regclass('public.' || quote_ident(tbl)) IS NOT NULL
           AND to_regclass('sentrix.' || quote_ident(tbl)) IS NULL THEN
            EXECUTE format('ALTER TABLE public.%I SET SCHEMA sentrix', tbl);
        END IF;
    END LOOP;

    -- Catch-all for any remaining non-extension application base/partitioned tables in public
    -- (excluding schema_migrations if used by external migration runners).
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
        IF to_regclass('sentrix.' || quote_ident(rec.relname)) IS NULL THEN
            EXECUTE format('ALTER TABLE public.%I SET SCHEMA sentrix', rec.relname);
        END IF;
    END LOOP;

    -- 5. Move canonical domain views into identity, procure, and sentrix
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

    FOREACH vw IN ARRAY sentrix_views LOOP
        IF EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'public' AND c.relname = vw AND c.relkind = 'v'
        ) AND NOT EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'sentrix' AND c.relname = vw
        ) THEN
            EXECUTE format('ALTER VIEW public.%I SET SCHEMA sentrix', vw);
        END IF;
    END LOOP;

    -- 6. Move domain trigger functions into identity and sentrix
    IF to_regprocedure('public.prevent_audit_logs_mutation()') IS NOT NULL THEN
        IF to_regprocedure('identity.prevent_audit_logs_mutation()') IS NULL THEN
            ALTER FUNCTION public.prevent_audit_logs_mutation() SET SCHEMA identity;
        END IF;
    END IF;

    FOREACH fn IN ARRAY sentrix_functions LOOP
        IF to_regprocedure('public.' || quote_ident(fn) || '()') IS NOT NULL THEN
            IF to_regprocedure('sentrix.' || quote_ident(fn) || '()') IS NULL THEN
                EXECUTE format('ALTER FUNCTION public.%I() SET SCHEMA sentrix', fn);
            END IF;
        END IF;
    END LOOP;
END $$;

-- 7. Ensure trigger functions use explicit schema qualification so trigger
--    execution is deterministic regardless of caller search_path.

CREATE OR REPLACE FUNCTION identity.prevent_audit_logs_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs bersifat append-only (ISO 27001 A.8.15 / SEC-03): operasi % dilarang', TG_OP
        USING ERRCODE = '55000';
END;
$$;

CREATE OR REPLACE FUNCTION sentrix.inventory_ledger_append_only()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'DELETE' AND current_setting('sentrix.allow_ledger_purge', true) = 'on' THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'inventory_ledger is append-only: % is not allowed; post a reversal or adjustment instead', TG_OP
        USING ERRCODE = 'restrict_violation';
END;
$$;

CREATE OR REPLACE FUNCTION sentrix.inventory_ledger_global_uniqueness()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended(NEW.merchant_id::text || '|idem|' || NEW.idempotency_key, 0));
    IF EXISTS (
        SELECT 1 FROM sentrix.inventory_ledger
        WHERE merchant_id = NEW.merchant_id
          AND idempotency_key = NEW.idempotency_key
    ) THEN
        RAISE EXCEPTION 'duplicate key value violates unique constraint "inventory_ledger_idempotency_uq"'
            USING ERRCODE = 'unique_violation', CONSTRAINT = 'inventory_ledger_idempotency_uq';
    END IF;

    IF NEW.reverses_entry_id IS NOT NULL THEN
        PERFORM pg_advisory_xact_lock(hashtextextended(NEW.reverses_entry_id::text, 1));
        IF NOT EXISTS (SELECT 1 FROM sentrix.inventory_ledger WHERE id = NEW.reverses_entry_id) THEN
            RAISE EXCEPTION 'insert or update on table "inventory_ledger" violates foreign key constraint "inventory_ledger_reverses_entry_id_fkey"'
                USING ERRCODE = 'foreign_key_violation', CONSTRAINT = 'inventory_ledger_reverses_entry_id_fkey';
        END IF;
        IF EXISTS (SELECT 1 FROM sentrix.inventory_ledger WHERE reverses_entry_id = NEW.reverses_entry_id) THEN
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
            SELECT 1 FROM sentrix.inventory_ledger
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

CREATE OR REPLACE FUNCTION sentrix.enforce_store_marketplace_limit()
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
    FROM sentrix.seller_stores
    WHERE id = NEW.seller_store_id AND seller_id = NEW.merchant_id;

    SELECT count(*) INTO current_cnt
    FROM sentrix.channel_accounts
    WHERE seller_store_id = NEW.seller_store_id
      AND id <> COALESCE(NEW.id, '00000000-0000-0000-0000-000000000000'::uuid);

    IF max_allowed IS NOT NULL AND current_cnt >= max_allowed THEN
        RAISE EXCEPTION 'Store marketplace integration limit (%) exceeded for store %', max_allowed, NEW.seller_store_id
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;

CREATE OR REPLACE FUNCTION sentrix.sync_channel_connection_from_account()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    ch_code varchar(50);
    ext_id  varchar(120);
BEGIN
    SELECT code INTO ch_code FROM sentrix.sales_channels WHERE id = NEW.sales_channel_id;
    ext_id := regexp_replace(NEW.account_identifier, '^(shop_id|store_id):', '');

    INSERT INTO sentrix.channel_connections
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
