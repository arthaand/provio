-- Embedded copy of 0050_sentrix_demand_engine.up.sql applied idempotently on startup.

CREATE SCHEMA IF NOT EXISTS inventory;
CREATE SCHEMA IF NOT EXISTS procure;

CREATE TABLE IF NOT EXISTS inventory.demand_settings (
    merchant_id               uuid         PRIMARY KEY REFERENCES identity.merchants (id) ON DELETE CASCADE,
    critical_coverage_days    integer      NOT NULL DEFAULT 3  CHECK (critical_coverage_days >= 1),
    low_coverage_days         integer      NOT NULL DEFAULT 7  CHECK (low_coverage_days >= 1),
    healthy_coverage_days     integer      NOT NULL DEFAULT 14 CHECK (healthy_coverage_days >= 1),
    excess_coverage_days      integer      NOT NULL DEFAULT 60 CHECK (excess_coverage_days >= 7),
    stockout_critical_days    integer      NOT NULL DEFAULT 3  CHECK (stockout_critical_days >= 1),
    stockout_high_days        integer      NOT NULL DEFAULT 7  CHECK (stockout_high_days >= 1),
    stockout_medium_days      integer      NOT NULL DEFAULT 14 CHECK (stockout_medium_days >= 1),
    default_lead_time_days    integer      NOT NULL DEFAULT 14 CHECK (default_lead_time_days >= 1),
    force_global_lead_time    boolean      NOT NULL DEFAULT false,
    lead_time_std_days        numeric(6,2) NOT NULL DEFAULT 2.50,
    default_safety_method     varchar(35)  NOT NULL DEFAULT 'STATISTICAL'
                              CHECK (default_safety_method IN ('FIXED', 'DAYS_OF_SUPPLY', 'DEMAND_VARIABILITY', 'STATISTICAL')),
    default_service_level_pct numeric(5,2) NOT NULL DEFAULT 95.00 CHECK (default_service_level_pct BETWEEN 50 AND 99.9),
    fixed_safety_units        integer      NOT NULL DEFAULT 20 CHECK (fixed_safety_units >= 0),
    days_of_supply_safety     integer      NOT NULL DEFAULT 5  CHECK (days_of_supply_safety >= 0),
    default_forecast_method   varchar(35)  NOT NULL DEFAULT 'AUTO_BEST_FIT'
                              CHECK (default_forecast_method IN (
                                  'AUTO_BEST_FIT',
                                  'MOVING_AVERAGE',
                                  'WEIGHTED_MOVING_AVERAGE',
                                  'EXPONENTIAL_SMOOTHING',
                                  'SEASONAL_DOW',
                                  'TREND_REGRESSION'
                              )),
    attribution_window_days   integer      NOT NULL DEFAULT 7  CHECK (attribution_window_days BETWEEN 1 AND 30),
    exclude_stockout_days     boolean      NOT NULL DEFAULT true,
    stale_data_warning_hours  integer      NOT NULL DEFAULT 24 CHECK (stale_data_warning_hours >= 1),
    updated_by                uuid         NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    updated_at                timestamptz  NOT NULL DEFAULT now()
);

ALTER TABLE inventory.demand_settings
    ADD COLUMN IF NOT EXISTS force_global_lead_time boolean NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS inventory.demand_sku_configs (
    id                    uuid         PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id           uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    variant_id            uuid         NOT NULL REFERENCES inventory.product_variants (id) ON DELETE CASCADE,
    warehouse_id          uuid         NULL REFERENCES inventory.warehouses (id) ON DELETE CASCADE,
    safety_method         varchar(35)  NOT NULL DEFAULT 'STATISTICAL'
                          CHECK (safety_method IN ('FIXED', 'DAYS_OF_SUPPLY', 'DEMAND_VARIABILITY', 'STATISTICAL')),
    service_level_pct     numeric(5,2) NOT NULL DEFAULT 95.00,
    fixed_safety_units    integer      NULL,
    days_of_supply_safety integer      NULL,
    lead_time_days        integer      NULL,
    lead_time_std_days    numeric(6,2) NULL,
    forecast_method       varchar(35)  NULL,
    updated_by            uuid         NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    updated_at            timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT demand_sku_configs_uq UNIQUE NULLS NOT DISTINCT (merchant_id, variant_id, warehouse_id)
);
CREATE INDEX IF NOT EXISTS demand_sku_configs_merchant_idx ON inventory.demand_sku_configs (merchant_id, variant_id);

CREATE TABLE IF NOT EXISTS inventory.demand_forecast_snapshots (
    id                      uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id             uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    snapshot_date           date          NOT NULL DEFAULT CURRENT_DATE,
    product_id              uuid          NOT NULL REFERENCES inventory.products (id) ON DELETE CASCADE,
    variant_id              uuid          NOT NULL REFERENCES inventory.product_variants (id) ON DELETE CASCADE,
    sku                     varchar(120)  NOT NULL,
    seller_store_id         uuid          NULL REFERENCES inventory.seller_stores (id) ON DELETE SET NULL,
    warehouse_id            uuid          NULL REFERENCES inventory.warehouses (id) ON DELETE SET NULL,
    marketplace_code        varchar(40)   NOT NULL DEFAULT 'ALL',
    historical_days         integer       NOT NULL DEFAULT 30,
    horizon_days            integer       NOT NULL CHECK (horizon_days IN (7, 14, 30, 60, 90)),
    forecast_method         varchar(35)   NOT NULL,
    organic_units_hist      integer       NOT NULL DEFAULT 0,
    paid_ads_units_hist     integer       NOT NULL DEFAULT 0,
    other_attr_units_hist   integer       NOT NULL DEFAULT 0,
    unattributed_units_hist integer       NOT NULL DEFAULT 0,
    daily_forecast_rate     numeric(12,4) NOT NULL DEFAULT 0,
    predicted_units         integer       NOT NULL DEFAULT 0,
    lower_bound_units       integer       NOT NULL DEFAULT 0,
    upper_bound_units       integer       NOT NULL DEFAULT 0,
    confidence_pct          numeric(5,2)  NOT NULL DEFAULT 80.00,
    generated_at            timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT demand_forecast_snapshots_uq UNIQUE NULLS NOT DISTINCT (
        merchant_id, snapshot_date, variant_id, seller_store_id, warehouse_id, marketplace_code, horizon_days
    )
);
CREATE INDEX IF NOT EXISTS demand_forecast_snapshots_eval_idx
    ON inventory.demand_forecast_snapshots (merchant_id, snapshot_date DESC, horizon_days);

CREATE TABLE IF NOT EXISTS inventory.demand_alerts (
    id                 uuid         PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    alert_code         varchar(40)  NOT NULL,
    merchant_id        uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    product_id         uuid         NULL REFERENCES inventory.products (id) ON DELETE CASCADE,
    variant_id         uuid         NOT NULL REFERENCES inventory.product_variants (id) ON DELETE CASCADE,
    sku                varchar(120) NOT NULL,
    seller_store_id    uuid         NULL REFERENCES inventory.seller_stores (id) ON DELETE SET NULL,
    warehouse_id       uuid         NULL REFERENCES inventory.warehouses (id) ON DELETE SET NULL,
    alert_type         varchar(40)  NOT NULL CHECK (alert_type IN (
                           'HIGH_DEMAND_INCREASE',
                           'LOW_DEMAND',
                           'LOW_STOCK_COVERAGE',
                           'CRITICAL_STOCK',
                           'STOCKOUT_PREDICTED',
                           'REORDER_POINT_REACHED',
                           'SAFETY_STOCK_BREACHED',
                           'FORECAST_DEVIATION',
                           'INCOMING_STOCK_DELAYED'
                       )),
    severity           varchar(20)  NOT NULL CHECK (severity IN ('CRITICAL', 'HIGH', 'MEDIUM', 'LOW')),
    status             varchar(25)  NOT NULL DEFAULT 'NEW' CHECK (status IN (
                           'NEW',
                           'ACKNOWLEDGED',
                           'UNDER_REVIEW',
                           'ACTION_REQUIRED',
                           'RESOLVED',
                           'DISMISSED'
                       )),
    summary            text         NOT NULL,
    recommended_action text         NOT NULL,
    metadata           jsonb        NOT NULL DEFAULT '{}'::jsonb,
    assigned_to        uuid         NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    resolution_note    text         NOT NULL DEFAULT '',
    triggered_at       timestamptz  NOT NULL DEFAULT now(),
    updated_at         timestamptz  NOT NULL DEFAULT now(),
    resolved_at        timestamptz  NULL,
    CONSTRAINT demand_alerts_active_dedup_uq UNIQUE NULLS NOT DISTINCT (
        merchant_id, variant_id, warehouse_id, alert_type
    )
);
CREATE INDEX IF NOT EXISTS demand_alerts_merchant_status_idx
    ON inventory.demand_alerts (merchant_id, status, severity, triggered_at DESC);

CREATE TABLE IF NOT EXISTS procure.replenishment_recommendations (
    id                      uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    request_id              uuid          NOT NULL DEFAULT public.uuid_generate_v7(),
    request_code            varchar(40)   NOT NULL,
    recommendation_code     varchar(40)   NOT NULL,
    merchant_id             uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    product_id              uuid          NOT NULL REFERENCES inventory.products (id) ON DELETE CASCADE,
    variant_id              uuid          NOT NULL REFERENCES inventory.product_variants (id) ON DELETE CASCADE,
    sku                     varchar(120)  NOT NULL,
    seller_store_id         uuid          NULL REFERENCES inventory.seller_stores (id) ON DELETE SET NULL,
    warehouse_id            uuid          NULL REFERENCES inventory.warehouses (id) ON DELETE SET NULL,
    supplier_id             uuid          NULL REFERENCES procure.suppliers (id) ON DELETE SET NULL,
    supplier_lead_time_days integer       NOT NULL DEFAULT 14,
    available_stock         integer       NOT NULL DEFAULT 0,
    incoming_stock          integer       NOT NULL DEFAULT 0,
    safety_stock            integer       NOT NULL DEFAULT 0,
    reorder_point           integer       NOT NULL DEFAULT 0,
    forecast_daily_demand   numeric(12,4) NOT NULL DEFAULT 0,
    target_horizon_days     integer       NOT NULL DEFAULT 30,
    recommended_qty         integer       NOT NULL CHECK (recommended_qty > 0),
    estimated_unit_cost     numeric(16,2) NOT NULL DEFAULT 0,
    required_purchase_date  date          NOT NULL DEFAULT CURRENT_DATE,
    estimated_stockout_date date          NULL,
    status                  varchar(30)   NOT NULL DEFAULT 'PENDING_PROCURE_REVIEW',
    po_number               varchar(60)   NOT NULL DEFAULT '',
    rejected_reason         text          NOT NULL DEFAULT '',
    rejected_by             uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    rejected_at             timestamptz   NULL,
    notes                   text          NOT NULL DEFAULT '',
    created_by              uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at              timestamptz   NOT NULL DEFAULT now(),
    updated_at              timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT procure_replenishment_status_chk
        CHECK (status IN ('PENDING_PROCURE_REVIEW', 'REVIEWED', 'CONVERTED_TO_PO', 'REJECTED', 'DISMISSED'))
);
-- Profit priority the SKU was sent with: HIGH, MEDIUM, LOW, UNKNOWN; '' = older row.
ALTER TABLE procure.replenishment_recommendations
    ADD COLUMN IF NOT EXISTS profit_priority varchar(10) NOT NULL DEFAULT '';

ALTER TABLE procure.replenishment_recommendations
    ADD COLUMN IF NOT EXISTS request_id uuid,
    ADD COLUMN IF NOT EXISTS request_code varchar(40),
    ADD COLUMN IF NOT EXISTS po_number varchar(60) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS rejected_reason text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS rejected_by uuid NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS rejected_at timestamptz NULL;
DO $$
DECLARE
    con_rec record;
BEGIN
    FOR con_rec IN
        SELECT c.conname
        FROM pg_constraint c
        JOIN pg_class t ON t.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = t.relnamespace
        WHERE n.nspname = 'procure'
          AND t.relname = 'replenishment_recommendations'
          AND c.contype = 'c'
          AND pg_get_constraintdef(c.oid) ILIKE '%PENDING_PROCURE_REVIEW%'
          AND c.conname <> 'procure_replenishment_status_chk'
    LOOP
        EXECUTE format('ALTER TABLE procure.replenishment_recommendations DROP CONSTRAINT IF EXISTS %I', con_rec.conname);
    END LOOP;
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint c
        JOIN pg_class t ON t.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = t.relnamespace
        WHERE n.nspname = 'procure'
          AND t.relname = 'replenishment_recommendations'
          AND c.conname = 'procure_replenishment_status_chk'
    ) THEN
        ALTER TABLE procure.replenishment_recommendations
            ADD CONSTRAINT procure_replenishment_status_chk
            CHECK (status IN ('PENDING_PROCURE_REVIEW', 'REVIEWED', 'CONVERTED_TO_PO', 'REJECTED', 'DISMISSED'));
    END IF;
END $$;
WITH legacy_groups AS (
    SELECT
        merchant_id,
        status,
        notes,
        (created_at AT TIME ZONE 'Asia/Jakarta')::date AS wib_date,
        public.uuid_generate_v7() AS gen_req_id,
        ROW_NUMBER() OVER (PARTITION BY merchant_id ORDER BY MIN(created_at) ASC) AS seq_no
    FROM procure.replenishment_recommendations
    WHERE request_id IS NULL OR request_code IS NULL OR request_code = ''
    GROUP BY merchant_id, status, notes, (created_at AT TIME ZONE 'Asia/Jakarta')::date
)
UPDATE procure.replenishment_recommendations r
SET request_id   = lg.gen_req_id,
    request_code = 'REQ-' || to_char(lg.wib_date, 'YYMMDD') || '-' || LPAD(lg.seq_no::text, 4, '0')
FROM legacy_groups lg
WHERE (r.request_id IS NULL OR r.request_code IS NULL OR r.request_code = '')
  AND r.merchant_id = lg.merchant_id
  AND r.status = lg.status
  AND r.notes = lg.notes
  AND (r.created_at AT TIME ZONE 'Asia/Jakarta')::date = lg.wib_date;
ALTER TABLE procure.replenishment_recommendations
    ALTER COLUMN request_id SET DEFAULT public.uuid_generate_v7(),
    ALTER COLUMN request_id SET NOT NULL,
    ALTER COLUMN request_code SET NOT NULL;
CREATE INDEX IF NOT EXISTS procure_replenishment_recs_merchant_idx
    ON procure.replenishment_recommendations (merchant_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS procure_replenishment_recs_req_idx
    ON procure.replenishment_recommendations (merchant_id, status, request_id, created_at DESC);

CREATE TABLE IF NOT EXISTS inventory.demand_audit_logs (
    id             uuid         PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id    uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    actor_user_id  uuid         NULL,
    action         varchar(80)  NOT NULL,
    entity_type    varchar(60)  NOT NULL,
    entity_id      varchar(100) NOT NULL DEFAULT '',
    payload        jsonb        NOT NULL DEFAULT '{}'::jsonb,
    created_at     timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS demand_audit_logs_merchant_idx ON inventory.demand_audit_logs (merchant_id, created_at DESC);
