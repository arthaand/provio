-- 0074_move_order_and_integration_tables_to_commerce.down.sql
-- Moves Store, Channel Integration, and Order tables back from "commerce" to "inventory"
-- and restores the 6 commerce proxy views.

DO $$
DECLARE
    tbl text;
    fn  text;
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
    commerce_functions text[] := ARRAY[
        'enforce_store_marketplace_limit',
        'sync_channel_connection_from_account'
    ];
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended('schema:domain_schemas', 0));

    FOREACH tbl IN ARRAY commerce_tables LOOP
        IF EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'commerce' AND c.relname = tbl AND c.relkind IN ('r', 'p')
        ) AND to_regclass('inventory.' || quote_ident(tbl)) IS NULL THEN
            EXECUTE format('ALTER TABLE commerce.%I SET SCHEMA inventory', tbl);
        END IF;
    END LOOP;

    IF EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'commerce' AND c.relname = 'stores' AND c.relkind = 'v'
    ) AND NOT EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'inventory' AND c.relname = 'stores'
    ) THEN
        ALTER VIEW commerce.stores SET SCHEMA inventory;
    END IF;

    FOREACH fn IN ARRAY commerce_functions LOOP
        IF to_regprocedure('commerce.' || quote_ident(fn) || '()') IS NOT NULL
           AND to_regprocedure('inventory.' || quote_ident(fn) || '()') IS NULL THEN
            EXECUTE format('ALTER FUNCTION commerce.%I() SET SCHEMA inventory', fn);
        END IF;
    END LOOP;
END $$;

CREATE OR REPLACE VIEW commerce.sales_channels AS SELECT * FROM inventory.sales_channels;
CREATE OR REPLACE VIEW commerce.seller_stores AS SELECT * FROM inventory.seller_stores;
CREATE OR REPLACE VIEW commerce.channel_accounts AS SELECT * FROM inventory.channel_accounts;
CREATE OR REPLACE VIEW commerce.orders AS SELECT * FROM inventory.orders;
CREATE OR REPLACE VIEW commerce.order_items AS SELECT * FROM inventory.order_items;
CREATE OR REPLACE VIEW commerce.marketplace_fee_details AS SELECT * FROM inventory.marketplace_fee_details;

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
