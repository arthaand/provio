-- 0074_move_order_and_integration_tables_to_commerce.up.sql
-- Moves all Store, Channel Integration, Order, Return, Settlement & Order Fulfillment
-- tables, views, and trigger functions from schema "inventory" into schema "commerce".

CREATE SCHEMA IF NOT EXISTS commerce;

DO $$
DECLARE
    tbl text;
    vw  text;
    fn  text;

    proxy_views text[] := ARRAY[
        'sales_channels',
        'seller_stores',
        'channel_accounts',
        'orders',
        'order_items',
        'marketplace_fee_details'
    ];

    commerce_tables text[] := ARRAY[
        -- Store & Channel Integrations (14)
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
        -- Orders, Returns, Order Events, Settlements & Order Fulfillment (11)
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

    commerce_functions text[] := ARRAY[
        'enforce_store_marketplace_limit',
        'sync_channel_connection_from_account'
    ];
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended('schema:domain_schemas', 0));

    -- Drop unified_sales_ledger temporarily in case it depended on any commerce proxy view.
    IF EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'commerce' AND c.relname = 'unified_sales_ledger' AND c.relkind = 'v'
    ) THEN
        DROP VIEW commerce.unified_sales_ledger;
    END IF;

    -- Drop legacy proxy views in commerce before moving the real tables into commerce.
    FOREACH vw IN ARRAY proxy_views LOOP
        IF EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'commerce' AND c.relname = vw AND c.relkind = 'v'
        ) THEN
            EXECUTE format('DROP VIEW commerce.%I', vw);
        END IF;
    END LOOP;

    -- Move Order & Integration tables from inventory (or public) to commerce.
    FOREACH tbl IN ARRAY commerce_tables LOOP
        IF to_regclass('inventory.' || quote_ident(tbl)) IS NOT NULL
           AND to_regclass('commerce.' || quote_ident(tbl)) IS NULL THEN
            EXECUTE format('ALTER TABLE inventory.%I SET SCHEMA commerce', tbl);
        ELSIF to_regclass('public.' || quote_ident(tbl)) IS NOT NULL
              AND to_regclass('commerce.' || quote_ident(tbl)) IS NULL THEN
            EXECUTE format('ALTER TABLE public.%I SET SCHEMA commerce', tbl);
        END IF;
    END LOOP;

    -- Move canonical view "stores" to commerce.
    IF EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'inventory' AND c.relname = 'stores' AND c.relkind = 'v'
    ) AND NOT EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'commerce' AND c.relname = 'stores'
    ) THEN
        ALTER VIEW inventory.stores SET SCHEMA commerce;
    END IF;

    -- Move Store & Channel Account trigger functions to commerce.
    FOREACH fn IN ARRAY commerce_functions LOOP
        IF to_regprocedure('inventory.' || quote_ident(fn) || '()') IS NOT NULL THEN
            IF to_regprocedure('commerce.' || quote_ident(fn) || '()') IS NULL THEN
                EXECUTE format('ALTER FUNCTION inventory.%I() SET SCHEMA commerce', fn);
            ELSE
                EXECUTE format('DROP FUNCTION inventory.%I()', fn);
            END IF;
        END IF;
    END LOOP;
END $$;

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

    SELECT max_marketplace_integrations INTO max_allowed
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

DO $$
BEGIN
    IF to_regclass('commerce.offline_transactions') IS NOT NULL
       AND to_regclass('commerce.orders') IS NOT NULL THEN
        EXECUTE $view$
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
            LEFT JOIN commerce.offline_transactions ot ON ot.order_id = o.id AND ot.merchant_id = o.merchant_id
        $view$;
    END IF;
END $$;
