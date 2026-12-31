-- 0091_product_video_url.down.sql
ALTER TABLE inventory.products DROP COLUMN IF EXISTS video_url;
