-- 0090_member_denied_features.up.sql
-- Per-member feature switches inside the allowed modules: the features turned
-- off for the member ("dashboard", "menu:/orders", "orders.profit", ...).
-- Empty means every feature of the allowed modules, so existing members and
-- menus added later stay visible.
ALTER TABLE identity.merchant_users
    ADD COLUMN IF NOT EXISTS denied_features text[] NOT NULL DEFAULT '{}'::text[];
