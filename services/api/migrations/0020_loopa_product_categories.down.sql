DROP INDEX IF EXISTS products_merchant_subcategory_idx;
ALTER TABLE products
    DROP COLUMN IF EXISTS category_code,
    DROP COLUMN IF EXISTS subcategory,
    DROP COLUMN IF EXISTS subcategory_id,
    DROP COLUMN IF EXISTS category_id;
DROP TABLE IF EXISTS product_categories;
