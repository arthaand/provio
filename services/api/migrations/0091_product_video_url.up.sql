-- 0091_product_video_url.up.sql
-- The product video is hosted by the marketplace it was uploaded to (Shopee
-- Media Space); PROViO keeps only its URL, never the file.
ALTER TABLE inventory.products ADD COLUMN IF NOT EXISTS video_url text;
