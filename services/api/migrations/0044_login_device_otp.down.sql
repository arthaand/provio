-- 0044_login_device_otp.down.sql
DROP TABLE IF EXISTS login_otp_challenges;
DROP TABLE IF EXISTS user_trusted_devices;
DROP INDEX IF EXISTS users_username_lower_uq;
ALTER TABLE users DROP COLUMN IF EXISTS username;
