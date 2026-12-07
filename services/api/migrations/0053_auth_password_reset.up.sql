-- 0053_auth_password_reset.up.sql
-- Single-use 15-minute password reset tokens (stores SHA-256 hash only) for PROViO Forgot Password.

CREATE TABLE IF NOT EXISTS identity.password_reset_tokens (
    id           uuid         PRIMARY KEY,
    user_id      uuid         NOT NULL REFERENCES identity.users (id) ON DELETE CASCADE,
    email        varchar(320) NOT NULL,
    token_hash   varchar(64)  NOT NULL UNIQUE,
    requested_ip varchar(64)  NOT NULL DEFAULT '',
    user_agent   text         NOT NULL DEFAULT '',
    expires_at   timestamptz  NOT NULL,
    used_at      timestamptz  NULL,
    created_at   timestamptz  NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS password_reset_tokens_user_created_idx
    ON identity.password_reset_tokens (user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS password_reset_tokens_email_created_idx
    ON identity.password_reset_tokens (lower(email), created_at DESC);
