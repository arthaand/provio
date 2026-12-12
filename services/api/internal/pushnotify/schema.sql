-- Web Push: the server's VAPID key pair, the browsers that asked for notifications and
-- the last operating profit announced per merchant. Idempotent.
CREATE TABLE IF NOT EXISTS identity.webpush_keys (
    id          boolean     PRIMARY KEY DEFAULT true CHECK (id),
    public_key  bytea       NOT NULL, -- uncompressed P-256 point, 65 bytes
    private_key bytea       NOT NULL, -- P-256 scalar, 32 bytes
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS identity.push_subscriptions (
    id             uuid         PRIMARY KEY DEFAULT gen_random_uuid(),
    merchant_id    uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    user_id        uuid         NOT NULL REFERENCES identity.users (id) ON DELETE CASCADE,
    endpoint       text         NOT NULL UNIQUE,
    p256dh         text         NOT NULL,
    auth           text         NOT NULL,
    message_choice varchar(40)  NOT NULL DEFAULT 'yey',
    user_agent     varchar(300) NOT NULL DEFAULT '',
    failures       smallint     NOT NULL DEFAULT 0,
    last_sent_at   timestamptz  NULL,
    created_at     timestamptz  NOT NULL DEFAULT now(),
    updated_at     timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS push_subscriptions_member_idx ON identity.push_subscriptions (merchant_id, user_id);

-- Last profit announced, per merchant and the stores a subscriber may see ('' = all).
CREATE TABLE IF NOT EXISTS identity.push_profit_state (
    merchant_id uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    scope_key   text          NOT NULL,
    day         date          NOT NULL,
    profit      numeric(16,2) NOT NULL,
    updated_at  timestamptz   NOT NULL DEFAULT now(),
    PRIMARY KEY (merchant_id, scope_key)
);
