-- =============================================================================
-- 0069_tiktok_partner_configs.up.sql
-- Penyimpanan Terenkripsi (AES-256-GCM) Kredensial TikTok Shop Partner Center
-- =============================================================================

CREATE TABLE IF NOT EXISTS tiktok_partner_configs (
    id                    uuid PRIMARY KEY,
    seller_id             uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    app_key               varchar(120) NOT NULL DEFAULT '',
    encrypted_app_secret  bytea,
    secret_nonce          bytea,
    encryption_key_id     varchar(100),
    secret_version        integer      NOT NULL DEFAULT 0 CHECK (secret_version >= 0),
    service_id            varchar(120) NOT NULL DEFAULT '',
    api_base_url          varchar(500) NOT NULL DEFAULT 'https://open-api.tiktokglobalshop.com',
    oauth_callback_url    varchar(500) NOT NULL DEFAULT '',
    updated_by            uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at            timestamptz  NOT NULL DEFAULT now(),
    updated_at            timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT tiktok_partner_configs_seller_uq UNIQUE (seller_id)
);

INSERT INTO sales_channels (id, code, name, category, rate_limit_per_min, status)
SELECT gen_random_uuid(), 'TIKTOK_SHOP', 'TikTok Shop', 'MARKETPLACE', 600, 'ACTIVE'
WHERE NOT EXISTS (SELECT 1 FROM sales_channels WHERE code IN ('TIKTOK_SHOP', 'TIKTOK'));

INSERT INTO integration_providers (id, code, name, status)
SELECT gen_random_uuid(), 'TIKTOK_SHOP', 'TikTok Shop Partner Center', 'ACTIVE'
WHERE NOT EXISTS (SELECT 1 FROM integration_providers WHERE code IN ('TIKTOK_SHOP', 'TIKTOK'));
