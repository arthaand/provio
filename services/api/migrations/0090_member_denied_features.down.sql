-- 0090_member_denied_features.down.sql
ALTER TABLE identity.merchant_users DROP COLUMN IF EXISTS denied_features;
