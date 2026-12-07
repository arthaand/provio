-- 0044_login_device_otp.up.sql
-- Adds username login support on users + trusted browser/device tokens + email OTP challenges
-- when logging in with Email/Username + Password from an unrecognized device.

ALTER TABLE users ADD COLUMN IF NOT EXISTS username varchar(100);

-- Backfill unique usernames from email local-part for existing users without a username.
WITH candidates AS (
    SELECT id,
           lower(regexp_replace(split_part(email, '@', 1), '[^a-zA-Z0-9._-]', '', 'g')) AS base_uname,
           row_number() OVER (
               PARTITION BY lower(regexp_replace(split_part(email, '@', 1), '[^a-zA-Z0-9._-]', '', 'g'))
               ORDER BY created_at ASC, id ASC
           ) AS rn
    FROM users
    WHERE username IS NULL OR btrim(username) = ''
)
UPDATE users u
SET username = CASE
    WHEN c.base_uname = '' THEN 'user_' || substr(replace(u.id::text, '-', ''), 1, 8)
    WHEN c.rn = 1 AND NOT EXISTS (
        SELECT 1 FROM users ex WHERE ex.id <> u.id AND lower(ex.username) = c.base_uname
    ) THEN c.base_uname
    ELSE c.base_uname || '_' || substr(replace(u.id::text, '-', ''), 1, 4)
END
FROM candidates c
WHERE u.id = c.id;

CREATE UNIQUE INDEX IF NOT EXISTS users_username_lower_uq
    ON users (lower(username))
    WHERE username IS NOT NULL AND btrim(username) <> '';

CREATE TABLE IF NOT EXISTS user_trusted_devices (
    id                uuid PRIMARY KEY,
    user_id           uuid         NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    device_token_hash varchar(64)  NOT NULL,
    device_label      varchar(160) NOT NULL DEFAULT 'Browser',
    user_agent        text         NOT NULL DEFAULT '',
    last_ip           varchar(64)  NOT NULL DEFAULT '',
    trusted_at        timestamptz  NOT NULL DEFAULT now(),
    last_used_at      timestamptz  NOT NULL DEFAULT now(),
    expires_at        timestamptz  NOT NULL,
    revoked_at        timestamptz,
    CONSTRAINT user_trusted_devices_user_token_uq UNIQUE (user_id, device_token_hash)
);
CREATE INDEX IF NOT EXISTS user_trusted_devices_lookup_idx
    ON user_trusted_devices (user_id, device_token_hash)
    WHERE revoked_at IS NULL;

CREATE TABLE IF NOT EXISTS login_otp_challenges (
    id           uuid PRIMARY KEY,
    user_id      uuid         NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    merchant_id  uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    email        varchar(320) NOT NULL,
    otp_hash     varchar(64)  NOT NULL,
    device_label varchar(160) NOT NULL DEFAULT 'Browser',
    user_agent   text         NOT NULL DEFAULT '',
    client_ip    varchar(64)  NOT NULL DEFAULT '',
    attempts     integer      NOT NULL DEFAULT 0,
    max_attempts integer      NOT NULL DEFAULT 5,
    resend_count integer      NOT NULL DEFAULT 0,
    last_sent_at timestamptz  NOT NULL DEFAULT now(),
    expires_at   timestamptz  NOT NULL,
    consumed_at  timestamptz,
    created_at   timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS login_otp_challenges_user_created_idx
    ON login_otp_challenges (user_id, created_at DESC);
