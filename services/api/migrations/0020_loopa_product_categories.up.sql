-- =============================================================================
-- 0020_loopa_product_categories.up.sql
-- Menyimpan master Kategori & Sub-Kategori resmi Loopa beserta kode 5 huruf (code)
-- di database Sentrix untuk pembentukan SKU Induk & SKU Variasi yang akurat.
-- =============================================================================

CREATE TABLE IF NOT EXISTS product_categories (
    id          uuid PRIMARY KEY,
    parent_id   uuid REFERENCES product_categories (id) ON DELETE CASCADE,
    code        varchar(5)   NOT NULL UNIQUE CHECK (code ~ '^[A-Z]{5}$'),
    name        varchar(150) NOT NULL,
    slug        varchar(150) NOT NULL UNIQUE,
    icon        varchar(32),
    color       varchar(16),
    level       integer      NOT NULL DEFAULT 0,
    sort_order  integer      NOT NULL DEFAULT 0,
    is_leaf     boolean      NOT NULL DEFAULT false,
    is_active   boolean      NOT NULL DEFAULT true,
    synced_at   timestamptz  NOT NULL DEFAULT now(),
    created_at  timestamptz  NOT NULL DEFAULT now(),
    updated_at  timestamptz  NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS product_categories_parent_idx
    ON product_categories (parent_id, sort_order ASC);

ALTER TABLE products
    ADD COLUMN IF NOT EXISTS category_id    uuid REFERENCES product_categories (id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS subcategory_id uuid REFERENCES product_categories (id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS subcategory    varchar(150),
    ADD COLUMN IF NOT EXISTS category_code  varchar(5);

CREATE INDEX IF NOT EXISTS products_merchant_subcategory_idx
    ON products (merchant_id, subcategory_id);
