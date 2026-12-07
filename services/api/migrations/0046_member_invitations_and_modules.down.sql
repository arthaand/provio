DROP TABLE IF EXISTS merchant_invitations;

ALTER TABLE merchant_users
    DROP COLUMN IF EXISTS allowed_modules;
