-- 0030: complete stock lifecycle (audit P1: F-02, F-04, F-05, F-06, F-07, F-10).

-- F-05: order lines whose goods come back (marketplace return or failed
-- delivery). Receiving posts CUSTOMER_RETURN (and STOCK_DAMAGE for damaged
-- units) through the Inventory Engine.
CREATE TABLE IF NOT EXISTS commerce.order_returns (
    id              uuid         PRIMARY KEY,
    merchant_id     uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    order_id        uuid         NOT NULL REFERENCES commerce.orders (id) ON DELETE CASCADE,
    variant_id      uuid         NOT NULL REFERENCES inventory.product_variants (id) ON DELETE CASCADE,
    warehouse_id    uuid         REFERENCES inventory.warehouses (id),
    channel_code    varchar(30)  NOT NULL,
    order_sn        varchar(100) NOT NULL,
    source          varchar(20)  NOT NULL CHECK (source IN ('RETURN', 'FAILED_DELIVERY')),
    qty_expected    integer      NOT NULL CHECK (qty_expected > 0),
    qty_sellable    integer      NOT NULL DEFAULT 0 CHECK (qty_sellable >= 0),
    qty_damaged     integer      NOT NULL DEFAULT 0 CHECK (qty_damaged >= 0),
    status          varchar(20)  NOT NULL DEFAULT 'AWAITING' CHECK (status IN ('AWAITING', 'RECEIVED', 'CLOSED')),
    commit_entry_id uuid,
    note            varchar(500),
    handled_by      varchar(100),
    handled_at      timestamptz,
    created_at      timestamptz  NOT NULL DEFAULT now(),
    updated_at      timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT order_returns_line_uq UNIQUE (merchant_id, order_id, variant_id),
    CONSTRAINT order_returns_qty_ck CHECK (qty_sellable + qty_damaged <= qty_expected)
);
CREATE INDEX IF NOT EXISTS order_returns_status_idx ON commerce.order_returns (merchant_id, status, created_at DESC);

-- F-10: a SKU whose push to a channel fails permanently is skipped by
-- automatic jobs until retry_after (or until a push succeeds).
CREATE TABLE IF NOT EXISTS inventory.sync_quarantine (
    id              uuid         PRIMARY KEY,
    merchant_id     uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    variant_id      uuid         NOT NULL,
    channel_code    varchar(30)  NOT NULL,
    internal_sku    varchar(120) NOT NULL,
    error_code      varchar(60)  NOT NULL,
    error_message   text         NOT NULL,
    failure_count   integer      NOT NULL DEFAULT 1,
    first_failed_at timestamptz  NOT NULL DEFAULT now(),
    last_failed_at  timestamptz  NOT NULL DEFAULT now(),
    retry_after     timestamptz  NOT NULL,
    status          varchar(20)  NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'RELEASED')),
    released_at     timestamptz,
    release_reason  varchar(200),
    released_by     varchar(100),
    created_at      timestamptz  NOT NULL DEFAULT now(),
    updated_at      timestamptz  NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS sync_quarantine_active_uq
    ON inventory.sync_quarantine (merchant_id, variant_id, channel_code) WHERE status = 'ACTIVE';

-- F-07: order status webhooks queued for processing, with the channel's
-- update_time to drop events older than the stored order.
CREATE TABLE IF NOT EXISTS commerce.channel_order_events (
    id                uuid         PRIMARY KEY,
    merchant_id       uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    channel_code      varchar(30)  NOT NULL,
    external_shop_id  varchar(60)  NOT NULL,
    external_event_id varchar(200) NOT NULL,
    order_sn          varchar(100) NOT NULL,
    event_status      varchar(40),
    event_update_time timestamptz,
    received_at       timestamptz  NOT NULL DEFAULT now(),
    status            varchar(20)  NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'PROCESSED', 'STALE', 'FAILED')),
    attempts          integer      NOT NULL DEFAULT 0,
    last_error        text,
    processed_at      timestamptz,
    CONSTRAINT channel_order_events_uq UNIQUE (channel_code, external_event_id)
);
CREATE INDEX IF NOT EXISTS channel_order_events_pending_idx
    ON commerce.channel_order_events (received_at) WHERE status = 'PENDING';
