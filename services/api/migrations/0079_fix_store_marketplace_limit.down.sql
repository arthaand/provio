-- 0079_fix_store_marketplace_limit.down.sql
-- Intentionally a no-op: the previous function referenced a column that does
-- not exist, and restoring it would break every new channel account again.
SELECT 1;
