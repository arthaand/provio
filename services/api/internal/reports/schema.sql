-- Business Performance Summary (Settings > Laporan Email): scheduled e-mail
-- reports of a merchant, and every delivery of them. Idempotent.
CREATE TABLE IF NOT EXISTS identity.business_reports (
    id           uuid         PRIMARY KEY,
    merchant_id  uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    name         varchar(100) NOT NULL,
    enabled      boolean      NOT NULL DEFAULT true,
    frequency    varchar(10)  NOT NULL CHECK (frequency IN ('DAILY', 'WEEKLY', 'MONTHLY')),
    send_hour    smallint     NOT NULL DEFAULT 7 CHECK (send_hour BETWEEN 0 AND 23), -- WIB
    weekday      smallint     NOT NULL DEFAULT 1 CHECK (weekday BETWEEN 1 AND 7),    -- 1 = Monday, WEEKLY; MONTHLY goes on the 1st
    store_ids    uuid[]       NOT NULL DEFAULT '{}',                                 -- empty = every store
    product_ids  uuid[]       NOT NULL DEFAULT '{}',                                 -- master products, empty = every product
    items        text[]       NOT NULL,
    recipients   text[]       NOT NULL,
    -- Slots before this moment are never sent: set when the report is created,
    -- switched on or rescheduled.
    active_since timestamptz  NOT NULL DEFAULT now(),
    updated_by   uuid         NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at   timestamptz  NOT NULL DEFAULT now(),
    updated_at   timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS business_reports_merchant_idx ON identity.business_reports (merchant_id);

CREATE TABLE IF NOT EXISTS identity.business_report_deliveries (
    id          uuid        PRIMARY KEY,
    merchant_id uuid        NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    report_id   uuid        NULL REFERENCES identity.business_reports (id) ON DELETE CASCADE, -- NULL: test of an unsaved report
    kind        varchar(10) NOT NULL CHECK (kind IN ('SCHEDULED', 'TEST')),
    frequency   varchar(10) NOT NULL,
    send_date   date        NOT NULL, -- WIB day of the slot (of the click, for a test)
    period_from date        NOT NULL,
    period_to   date        NOT NULL,
    status      varchar(10) NOT NULL CHECK (status IN ('SENDING', 'SENT', 'FAILED')),
    sent_to     text[]      NOT NULL DEFAULT '{}',
    failed_to   text[]      NOT NULL DEFAULT '{}',
    error       varchar(300) NOT NULL DEFAULT '',
    attempts    smallint    NOT NULL DEFAULT 1,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
-- Tables of earlier builds: the send date was missing, and the day of the month
-- and the data range could be chosen instead of following the frequency.
ALTER TABLE identity.business_reports DROP COLUMN IF EXISTS month_day, DROP COLUMN IF EXISTS data_range;
ALTER TABLE identity.business_reports ADD COLUMN IF NOT EXISTS product_ids uuid[] NOT NULL DEFAULT '{}';
-- Days in a row a product must lose money before the report alerts on it.
ALTER TABLE identity.business_reports ADD COLUMN IF NOT EXISTS loss_streak_days smallint NOT NULL DEFAULT 3;
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = 'identity' AND table_name = 'business_report_deliveries' AND column_name = 'send_date') THEN
        ALTER TABLE identity.business_report_deliveries ADD COLUMN send_date date;
        UPDATE identity.business_report_deliveries SET send_date = (created_at AT TIME ZONE 'Asia/Jakarta')::date;
        ALTER TABLE identity.business_report_deliveries ALTER COLUMN send_date SET NOT NULL;
    END IF;
END $$;
DROP INDEX IF EXISTS identity.business_report_deliveries_period_uq;
-- One scheduled delivery per day, however many workers run.
CREATE UNIQUE INDEX IF NOT EXISTS business_report_deliveries_day_uq
    ON identity.business_report_deliveries (report_id, send_date) WHERE kind = 'SCHEDULED';
CREATE INDEX IF NOT EXISTS business_report_deliveries_merchant_idx
    ON identity.business_report_deliveries (merchant_id, created_at DESC);

-- Last tick of the scheduler, so the settings page can tell when none runs.
CREATE TABLE IF NOT EXISTS identity.business_report_scheduler (
    id      boolean     PRIMARY KEY DEFAULT true CHECK (id),
    seen_at timestamptz NOT NULL
);
