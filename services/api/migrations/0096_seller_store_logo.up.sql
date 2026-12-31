-- 0096_seller_store_logo.up.sql
-- Optional store logo, stored as a small image data URL (the web app resizes it to <= 256px first).
ALTER TABLE commerce.seller_stores ADD COLUMN IF NOT EXISTS logo_url text;
ALTER TABLE commerce.seller_stores DROP CONSTRAINT IF EXISTS seller_stores_logo_size_chk;
ALTER TABLE commerce.seller_stores ADD CONSTRAINT seller_stores_logo_size_chk CHECK (logo_url IS NULL OR length(logo_url) <= 400000);
