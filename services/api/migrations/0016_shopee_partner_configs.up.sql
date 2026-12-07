-- =============================================================================
-- 0016_shopee_partner_configs.up.sql
-- Penyimpanan Terenkripsi (AES-256-GCM) Kredensial Partner Shopee di Database
--
-- Mendukung penyimpanan Live Partner ID & Live API Partner Key (serta Test/Staging)
-- per Seller secara terenkripsi menggunakan AEAD AES-256-GCM dan AAD terikat ke
-- (seller_id, environment, version). Plaintext Partner Key tidak pernah disimpan.
-- =============================================================================

CREATE TABLE IF NOT EXISTS shopee_partner_configs (
    id                            uuid PRIMARY KEY,
    seller_id                     uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    active_environment            varchar(20)  NOT NULL DEFAULT 'PRODUCTION'
                                  CHECK (active_environment IN ('STAGING', 'PRODUCTION')),
    staging_partner_id            bigint       CHECK (staging_partner_id IS NULL OR staging_partner_id > 0),
    staging_encrypted_key         bytea,
    staging_key_nonce             bytea,
    staging_encryption_key_id     varchar(100),
    staging_key_version           integer      NOT NULL DEFAULT 0 CHECK (staging_key_version >= 0),
    production_partner_id         bigint       CHECK (production_partner_id IS NULL OR production_partner_id > 0),
    production_encrypted_key      bytea,
    production_key_nonce          bytea,
    production_encryption_key_id  varchar(100),
    production_key_version        integer      NOT NULL DEFAULT 0 CHECK (production_key_version >= 0),
    oauth_callback_url            varchar(500),
    updated_by                    uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at                    timestamptz  NOT NULL DEFAULT now(),
    updated_at                    timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT shopee_partner_configs_seller_uq UNIQUE (seller_id)
);

CREATE INDEX IF NOT EXISTS shopee_partner_configs_env_idx
    ON shopee_partner_configs (seller_id, active_environment);
