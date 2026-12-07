-- 0039_user_password_set.up.sql
-- Tracks whether a user has an explicitly configured local password (false for
-- accounts auto-provisioned via Google OAuth that have never set a password yet).

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS password_set boolean NOT NULL DEFAULT true;

UPDATE users u
SET password_set = false
WHERE u.created_at = u.updated_at
  AND EXISTS (SELECT 1 FROM user_identities ui WHERE ui.user_id = u.id);
