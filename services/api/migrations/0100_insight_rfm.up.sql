-- 0100_insight_rfm.up.sql
--
-- RFM Analysis (PROViO Insight > Customer Intelligence).
--
-- Customers are not a table of their own here: they are derived from valid
-- orders in commerce.orders (one customer key per buyer), so no customer data
-- is duplicated. These tables only hold settings and computed results:
--   rfm_settings          scoring parameters per merchant
--   rfm_runs              one computation per filter set (cached, reused)
--   rfm_customer_scores   the per-customer R/F/M scores and segment of a run
--   rfm_segment_history   segment sizes per day of the default run (trend)
--   rfm_campaigns         segment-targeted campaigns (PROViO Growth)
--   rfm_campaign_members  the audience snapshot of a campaign and its baseline

CREATE TABLE IF NOT EXISTS insight.rfm_settings (
    merchant_id   uuid         PRIMARY KEY REFERENCES identity.merchants (id) ON DELETE CASCADE,
    method        varchar(20)  NOT NULL DEFAULT 'PERCENTILE' CHECK (method IN ('PERCENTILE', 'THRESHOLD')),
    window_days   integer      NOT NULL DEFAULT 365 CHECK (window_days BETWEEN 30 AND 1095),
    -- THRESHOLD method. Recency: days since the last order at most [r5, r4, r3, r2] for scores 5..2.
    recency_days  integer[]    NOT NULL DEFAULT '{30,60,120,240}',
    -- Frequency: at least [f2, f3, f4, f5] orders for scores 2..5.
    frequency_min integer[]    NOT NULL DEFAULT '{2,3,5,8}',
    -- Monetary: at least [m2, m3, m4, m5] rupiah of net purchases for scores 2..5.
    monetary_min  numeric[]    NOT NULL DEFAULT '{100000,300000,750000,2000000}',
    updated_at    timestamptz  NOT NULL DEFAULT now(),
    updated_by    text         NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS insight.rfm_runs (
    id           uuid         PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id  uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    params_key   text         NOT NULL,
    params       jsonb        NOT NULL DEFAULT '{}'::jsonb,
    is_default   boolean      NOT NULL DEFAULT false,
    as_of        date         NOT NULL,
    window_from  date         NOT NULL,
    window_to    date         NOT NULL,
    customers    integer      NOT NULL DEFAULT 0,
    orders       integer      NOT NULL DEFAULT 0,
    revenue      numeric(18,2) NOT NULL DEFAULT 0,
    duration_ms  integer      NOT NULL DEFAULT 0,
    computed_at  timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS rfm_runs_lookup_idx ON insight.rfm_runs (merchant_id, params_key, computed_at DESC);
CREATE INDEX IF NOT EXISTS rfm_runs_default_idx ON insight.rfm_runs (merchant_id, is_default, as_of DESC);

CREATE TABLE IF NOT EXISTS insight.rfm_customer_scores (
    run_id          uuid          NOT NULL REFERENCES insight.rfm_runs (id) ON DELETE CASCADE,
    customer_key    text          NOT NULL,
    customer_name   text          NOT NULL DEFAULT '',
    channel         text          NOT NULL DEFAULT '',
    store_name      text          NOT NULL DEFAULT '',
    orders          integer       NOT NULL,
    monetary        numeric(18,2) NOT NULL,
    first_order_at  timestamptz   NOT NULL,
    last_order_at   timestamptz   NOT NULL,
    recency_days    integer       NOT NULL,
    r               smallint      NOT NULL,
    f               smallint      NOT NULL,
    m               smallint      NOT NULL,
    segment         varchar(30)   NOT NULL,
    PRIMARY KEY (run_id, customer_key)
);
CREATE INDEX IF NOT EXISTS rfm_scores_segment_idx ON insight.rfm_customer_scores (run_id, segment);
CREATE INDEX IF NOT EXISTS rfm_scores_monetary_idx ON insight.rfm_customer_scores (run_id, monetary DESC);
CREATE INDEX IF NOT EXISTS rfm_scores_customer_idx ON insight.rfm_customer_scores (customer_key);

CREATE TABLE IF NOT EXISTS insight.rfm_segment_history (
    merchant_id  uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    as_of        date          NOT NULL,
    segment      varchar(30)   NOT NULL,
    customers    integer       NOT NULL DEFAULT 0,
    revenue      numeric(18,2) NOT NULL DEFAULT 0,
    PRIMARY KEY (merchant_id, as_of, segment)
);

CREATE TABLE IF NOT EXISTS insight.rfm_campaigns (
    id              uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id     uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    name            varchar(160)  NOT NULL,
    segment         varchar(30)   NOT NULL,
    offer           text          NOT NULL DEFAULT '',
    voucher_code    varchar(60)   NOT NULL DEFAULT '',
    channel_note    text          NOT NULL DEFAULT '',
    starts_on       date          NOT NULL,
    ends_on         date          NOT NULL,
    audience_count  integer       NOT NULL DEFAULT 0,
    created_by      text          NOT NULL DEFAULT '',
    created_at      timestamptz   NOT NULL DEFAULT now(),
    CHECK (ends_on >= starts_on)
);
CREATE INDEX IF NOT EXISTS rfm_campaigns_merchant_idx ON insight.rfm_campaigns (merchant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS insight.rfm_campaign_members (
    campaign_id       uuid          NOT NULL REFERENCES insight.rfm_campaigns (id) ON DELETE CASCADE,
    customer_key      text          NOT NULL,
    customer_name     text          NOT NULL DEFAULT '',
    PRIMARY KEY (campaign_id, customer_key)
);
