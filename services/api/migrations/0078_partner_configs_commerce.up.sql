-- 0078_partner_configs_commerce.up.sql
-- TikTok and Shopify partner configs belong to schema commerce. Earlier code
-- created them at runtime with unqualified names, so after 0074 a second,
-- empty copy appeared in schema inventory (first in search_path) and hid the
-- commerce table. This migration owns the DDL, merges any rows from the
-- misplaced copies, and drops them.

CREATE TABLE IF NOT EXISTS commerce.tiktok_partner_configs (
    id                    uuid PRIMARY KEY,
    seller_id             uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    app_key               varchar(120) NOT NULL DEFAULT '',
    encrypted_app_secret  bytea,
    secret_nonce          bytea,
    encryption_key_id     varchar(100),
    secret_version        integer      NOT NULL DEFAULT 0 CHECK (secret_version >= 0),
    service_id            varchar(120) NOT NULL DEFAULT '',
    api_base_url          varchar(500) NOT NULL DEFAULT 'https://open-api.tiktokglobalshop.com',
    oauth_callback_url    varchar(500) NOT NULL DEFAULT '',
    updated_by            uuid REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at            timestamptz  NOT NULL DEFAULT now(),
    updated_at            timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT tiktok_partner_configs_seller_uq UNIQUE (seller_id)
);

CREATE TABLE IF NOT EXISTS commerce.shopify_partner_configs (
    id                      uuid PRIMARY KEY,
    seller_id               uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    client_id               varchar(160) NOT NULL DEFAULT '',
    encrypted_client_secret bytea,
    secret_nonce            bytea,
    encryption_key_id       varchar(100),
    secret_version          integer      NOT NULL DEFAULT 0 CHECK (secret_version >= 0),
    scopes                  varchar(600) NOT NULL DEFAULT 'read_products,write_products,read_inventory,write_inventory,read_orders,read_locations',
    api_version             varchar(32)  NOT NULL DEFAULT '2024-10',
    oauth_callback_url      varchar(500) NOT NULL DEFAULT '',
    updated_by              uuid REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at              timestamptz  NOT NULL DEFAULT now(),
    updated_at              timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT shopify_partner_configs_seller_uq UNIQUE (seller_id)
);

DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['tiktok_partner_configs', 'shopify_partner_configs'] LOOP
        IF to_regclass('inventory.' || t) IS NOT NULL THEN
            EXECUTE format(
                'INSERT INTO commerce.%1$I SELECT * FROM inventory.%1$I ON CONFLICT (seller_id) DO NOTHING', t);
            EXECUTE format('DROP TABLE inventory.%I', t);
        END IF;
    END LOOP;
END $$;

-- Channel and provider rows previously seeded at runtime.
INSERT INTO commerce.sales_channels (id, code, name, category, rate_limit_per_min, status)
SELECT gen_random_uuid(), 'TIKTOK_SHOP', 'TikTok Shop', 'MARKETPLACE', 600, 'ACTIVE'
WHERE NOT EXISTS (SELECT 1 FROM commerce.sales_channels WHERE code IN ('TIKTOK_SHOP', 'TIKTOK'));

INSERT INTO commerce.sales_channels (id, code, name, category, rate_limit_per_min, status)
SELECT gen_random_uuid(), 'SHOPIFY', 'Shopify', 'WEBSTORE', 240, 'ACTIVE'
WHERE NOT EXISTS (SELECT 1 FROM commerce.sales_channels WHERE code = 'SHOPIFY');

INSERT INTO commerce.integration_providers (id, code, name, status)
SELECT gen_random_uuid(), 'TIKTOK_SHOP', 'TikTok Shop Partner Center', 'ACTIVE'
WHERE NOT EXISTS (SELECT 1 FROM commerce.integration_providers WHERE code IN ('TIKTOK_SHOP', 'TIKTOK'));

INSERT INTO commerce.integration_providers (id, code, name, status)
SELECT gen_random_uuid(), 'SHOPIFY', 'Shopify Admin API', 'ACTIVE'
WHERE NOT EXISTS (SELECT 1 FROM commerce.integration_providers WHERE code = 'SHOPIFY');
