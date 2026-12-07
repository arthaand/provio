-- 0042_quarterly_access_reviews.up.sql
-- Implements ISO/IEC 27001:2022 Annex A.5.18 (Access Rights):
-- per-member access review timestamps and immutable quarterly access review attestations.

ALTER TABLE merchant_users
    ADD COLUMN IF NOT EXISTS last_access_reviewed_at timestamptz NULL,
    ADD COLUMN IF NOT EXISTS last_access_reviewed_by uuid NULL REFERENCES users (id) ON DELETE SET NULL;

CREATE TABLE IF NOT EXISTS merchant_access_reviews (
    id              uuid         PRIMARY KEY,
    merchant_id     uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    quarter_label   varchar(20)  NOT NULL,
    reviewed_by     uuid         NOT NULL REFERENCES users (id),
    reviewer_email  varchar(255) NOT NULL,
    total_members   integer      NOT NULL DEFAULT 0,
    owners_count    integer      NOT NULL DEFAULT 0,
    revoked_count   integer      NOT NULL DEFAULT 0,
    notes           text         NOT NULL DEFAULT '',
    member_snapshot jsonb        NOT NULL DEFAULT '[]'::jsonb,
    next_due_at     timestamptz  NOT NULL,
    reviewed_at     timestamptz  NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS merchant_access_reviews_merchant_idx
    ON merchant_access_reviews (merchant_id, reviewed_at DESC);
