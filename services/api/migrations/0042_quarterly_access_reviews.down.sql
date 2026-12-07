-- 0042_quarterly_access_reviews.down.sql

DROP TABLE IF EXISTS merchant_access_reviews;

ALTER TABLE merchant_users
    DROP COLUMN IF EXISTS last_access_reviewed_by,
    DROP COLUMN IF EXISTS last_access_reviewed_at;
