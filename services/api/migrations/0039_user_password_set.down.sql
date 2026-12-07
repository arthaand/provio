-- 0039_user_password_set.down.sql
ALTER TABLE users DROP COLUMN IF EXISTS password_set;
