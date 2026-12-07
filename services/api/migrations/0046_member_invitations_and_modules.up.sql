-- Migration 0046: Member Email Invitations & Module-Scoped RBAC (Sentrix / Procure / Insight)

ALTER TABLE merchant_users
    ADD COLUMN IF NOT EXISTS allowed_modules text[] NOT NULL DEFAULT ARRAY['SENTRIX', 'PROCURE', 'INSIGHT']::text[];

-- Ensure non-OWNER roles never hold merchant:manage so invited users never see RBAC & Approval Settings
DELETE FROM merchant_permissions mp
USING merchant_roles mr
WHERE mp.role_id = mr.id
  AND mp.merchant_id = mr.merchant_id
  AND UPPER(mr.code) NOT IN ('OWNER', 'BUSINESS_OWNER')
  AND mp.permission = 'merchant:manage';

CREATE TABLE IF NOT EXISTS merchant_invitations (
    id            uuid         PRIMARY KEY,
    merchant_id   uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    membership_id uuid         NOT NULL REFERENCES merchant_users (id) ON DELETE CASCADE,
    user_id       uuid         NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    email         varchar(320) NOT NULL,
    token_hash    varchar(64)  NOT NULL UNIQUE,
    invited_by    uuid         NULL REFERENCES users (id) ON DELETE SET NULL,
    expires_at    timestamptz  NOT NULL,
    accepted_at   timestamptz  NULL,
    revoked_at    timestamptz  NULL,
    created_at    timestamptz  NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS merchant_invitations_membership_idx
    ON merchant_invitations (membership_id, created_at DESC);

CREATE INDEX IF NOT EXISTS merchant_invitations_merchant_idx
    ON merchant_invitations (merchant_id, created_at DESC);
