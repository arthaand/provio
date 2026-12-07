-- =============================================================================
-- 0017_loopa_partner_configs.up.sql
-- Penyimpanan Terenkripsi (AES-256-GCM) Kredensial Partner Loopa (sentrix-providers)
--
-- Menyimpan Base URL Loopa sentrix-providers (:8078), Partner ID, dan Partner Key
-- terenkripsi AEAD AES-256-GCM dengan AAD terikat ke (seller_id, version).
-- Plaintext Partner Key tidak pernah disimpan atau dikembalikan ke browser.
-- =============================================================================

CREATE TABLE IF NOT EXISTS loopa_partner_configs (
    id                        uuid PRIMARY KEY,
    seller_id                 uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    provider_base_url         varchar(500) NOT NULL DEFAULT 'http://localhost:8078',
    partner_id                varchar(120) NOT NULL DEFAULT 'LP-SENTRIX-001',
    encrypted_partner_key     bytea,
    key_nonce                 bytea,
    encryption_key_id         varchar(100),
    key_version               integer      NOT NULL DEFAULT 0 CHECK (key_version >= 0),
    updated_by                uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at                timestamptz  NOT NULL DEFAULT now(),
    updated_at                timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT loopa_partner_configs_seller_uq UNIQUE (seller_id)
);
