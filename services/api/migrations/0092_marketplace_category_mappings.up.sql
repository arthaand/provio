-- 0092_marketplace_category_mappings.up.sql
-- Marketplace category trees (Shopee, TikTok Shop) cached from their APIs, and
-- the mapping of each PROViO master category to a marketplace category. The
-- product form preselects the mapped category per marketplace; the seller may
-- change it, and the choice is saved back as the new mapping.

CREATE TABLE IF NOT EXISTS inventory.marketplace_categories (
    channel_code       varchar(30)  NOT NULL,
    external_id        varchar(64)  NOT NULL,
    parent_external_id varchar(64)  NOT NULL DEFAULT '',
    name               varchar(255) NOT NULL,
    path               text         NOT NULL,
    is_leaf            boolean      NOT NULL DEFAULT false,
    synced_at          timestamptz  NOT NULL DEFAULT now(),
    PRIMARY KEY (channel_code, external_id)
);

CREATE INDEX IF NOT EXISTS marketplace_categories_path_idx
    ON inventory.marketplace_categories (channel_code, lower(path));

-- merchant_id NULL is a platform default; a merchant's own row wins over it.
CREATE TABLE IF NOT EXISTS inventory.category_channel_mappings (
    id                     uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    merchant_id            uuid         NULL,
    category_id            uuid         NOT NULL REFERENCES inventory.product_categories (id) ON DELETE CASCADE,
    channel_code           varchar(30)  NOT NULL,
    external_category_id   varchar(64)  NOT NULL,
    external_category_path text         NOT NULL DEFAULT '',
    updated_at             timestamptz  NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS category_channel_mappings_merchant_uq
    ON inventory.category_channel_mappings (merchant_id, category_id, channel_code) WHERE merchant_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS category_channel_mappings_default_uq
    ON inventory.category_channel_mappings (category_id, channel_code) WHERE merchant_id IS NULL;
