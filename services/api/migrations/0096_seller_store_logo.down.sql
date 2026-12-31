ALTER TABLE commerce.seller_stores DROP CONSTRAINT IF EXISTS seller_stores_logo_size_chk;
ALTER TABLE commerce.seller_stores DROP COLUMN IF EXISTS logo_url;
