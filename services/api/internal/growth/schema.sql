-- Embedded copy of 0048_provio_growth_ads_automation.up.sql applied idempotently on startup.

CREATE SCHEMA IF NOT EXISTS growth;

ALTER TABLE identity.merchant_users
    ALTER COLUMN allowed_modules SET DEFAULT ARRAY['SENTRIX','PROCURE','INSIGHT','GROWTH']::text[];

UPDATE identity.merchant_users
SET allowed_modules = array_append(allowed_modules, 'GROWTH')
WHERE allowed_modules @> ARRAY['SENTRIX','PROCURE','INSIGHT']::text[]
  AND NOT ('GROWTH' = ANY(allowed_modules));

CREATE TABLE IF NOT EXISTS growth.ads_accounts (
    id                 uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id        uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id    uuid          NULL REFERENCES inventory.seller_stores (id) ON DELETE SET NULL,
    channel_account_id uuid          NOT NULL REFERENCES inventory.channel_accounts (id) ON DELETE CASCADE,
    channel_code       varchar(30)   NOT NULL DEFAULT 'SHOPEE',
    external_shop_id   varchar(80)   NOT NULL DEFAULT '',
    shop_name          varchar(200)  NOT NULL DEFAULT '',
    ads_credit_balance numeric(18,2) NULL,
    currency           varchar(10)   NOT NULL DEFAULT 'IDR',
    api_read_ready     boolean       NOT NULL DEFAULT false,
    api_write_ready    boolean       NOT NULL DEFAULT false,
    permission_denied  boolean       NOT NULL DEFAULT false,
    connection_status  varchar(30)   NOT NULL DEFAULT 'CONNECTED',
    last_synced_at     timestamptz   NULL,
    last_error         text          NULL,
    created_at         timestamptz   NOT NULL DEFAULT now(),
    updated_at         timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT growth_ads_accounts_channel_uq UNIQUE (merchant_id, channel_account_id)
);
CREATE INDEX IF NOT EXISTS growth_ads_accounts_store_idx ON growth.ads_accounts (merchant_id, seller_store_id);

CREATE TABLE IF NOT EXISTS growth.ads_stores (
    id                       uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id              uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id          uuid          NOT NULL REFERENCES inventory.seller_stores (id) ON DELETE CASCADE,
    store_code               varchar(60)   NOT NULL,
    store_name               varchar(200)  NOT NULL,
    monthly_marketing_budget numeric(18,2) NOT NULL DEFAULT 15000000,
    daily_budget_cap         numeric(18,2) NOT NULL DEFAULT 750000,
    target_profit_margin_pct numeric(6,2)  NOT NULL DEFAULT 15.00,
    target_roas              numeric(8,2)  NOT NULL DEFAULT 4.00,
    automation_enabled       boolean       NOT NULL DEFAULT true,
    approval_mode            varchar(30)   NOT NULL DEFAULT 'MANUAL_APPROVAL'
                             CHECK (approval_mode IN ('MANUAL_APPROVAL', 'GUARDED_AUTO')),
    last_analyzed_at         timestamptz   NULL,
    created_at               timestamptz   NOT NULL DEFAULT now(),
    updated_at               timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT growth_ads_stores_uq UNIQUE (merchant_id, seller_store_id)
);

CREATE TABLE IF NOT EXISTS growth.ads_campaigns (
    id                   uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id          uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    ads_account_id       uuid          NULL REFERENCES growth.ads_accounts (id) ON DELETE SET NULL,
    seller_store_id      uuid          NULL REFERENCES inventory.seller_stores (id) ON DELETE SET NULL,
    channel_account_id   uuid          NOT NULL,
    external_campaign_id bigint        NOT NULL,
    campaign_name        text          NOT NULL,
    ad_type              varchar(40)   NOT NULL DEFAULT 'manual',
    status               varchar(40)   NOT NULL DEFAULT 'ongoing',
    placement            varchar(60)   NOT NULL DEFAULT 'all',
    bidding_mode         varchar(40)   NOT NULL DEFAULT 'auto_bidding',
    external_item_id     varchar(80)   NULL,
    product_id           uuid          NULL REFERENCES inventory.products (id) ON DELETE SET NULL,
    primary_variant_id   uuid          NULL REFERENCES inventory.product_variants (id) ON DELETE SET NULL,
    sku                  varchar(120)  NULL,
    daily_budget         numeric(18,2) NOT NULL DEFAULT 0,
    target_roas          numeric(8,2)  NULL,
    mapping_status       varchar(20)   NOT NULL DEFAULT 'UNMAPPED'
                         CHECK (mapping_status IN ('MAPPED', 'UNMAPPED')),
    last_synced_at       timestamptz   NOT NULL DEFAULT now(),
    created_at           timestamptz   NOT NULL DEFAULT now(),
    updated_at           timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT growth_ads_campaigns_ext_uq UNIQUE (merchant_id, channel_account_id, external_campaign_id)
);
CREATE INDEX IF NOT EXISTS growth_ads_campaigns_store_idx ON growth.ads_campaigns (merchant_id, seller_store_id, status);
CREATE INDEX IF NOT EXISTS growth_ads_campaigns_product_idx ON growth.ads_campaigns (merchant_id, product_id, primary_variant_id);

CREATE TABLE IF NOT EXISTS growth.ads_campaign_snapshots (
    id                 uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id        uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    campaign_id        uuid          NOT NULL REFERENCES growth.ads_campaigns (id) ON DELETE CASCADE,
    snapshot_reason    varchar(40)   NOT NULL DEFAULT 'ANALYSIS',
    analysis_period    varchar(40)   NOT NULL,
    status             varchar(40)   NOT NULL,
    daily_budget       numeric(18,2) NOT NULL DEFAULT 0,
    bidding_mode       varchar(40)   NOT NULL DEFAULT '',
    ad_spend           numeric(18,2) NOT NULL DEFAULT 0,
    ad_revenue         numeric(18,2) NOT NULL DEFAULT 0,
    impressions        bigint        NOT NULL DEFAULT 0,
    clicks             bigint        NOT NULL DEFAULT 0,
    orders             integer       NOT NULL DEFAULT 0,
    roas               numeric(10,4) NOT NULL DEFAULT 0,
    captured_at        timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_campaign_snapshots_camp_idx ON growth.ads_campaign_snapshots (campaign_id, captured_at DESC);

CREATE TABLE IF NOT EXISTS growth.ads_intelligence_snapshots (
    id                   uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id          uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id      uuid          NULL REFERENCES inventory.seller_stores (id) ON DELETE SET NULL,
    campaign_id          uuid          NULL REFERENCES growth.ads_campaigns (id) ON DELETE SET NULL,
    product_id           uuid          NULL,
    variant_id           uuid          NULL,
    sku                  varchar(120)  NULL,
    insight_snapshot_id  varchar(100)  NOT NULL,
    procure_snapshot_id  varchar(100)  NULL,
    sentric_snapshot_id  varchar(100)  NULL,
    source_module        varchar(60)   NOT NULL DEFAULT 'UNIFIED_INTELLIGENCE_CONTEXT',
    source_data_version  varchar(40)   NOT NULL DEFAULT 'v1.0',
    data_timestamp       timestamptz   NOT NULL DEFAULT now(),
    analysis_period      varchar(40)   NOT NULL,
    insight_connected    boolean       NOT NULL DEFAULT true,
    procure_connected    boolean       NOT NULL DEFAULT false,
    sentric_connected    boolean       NOT NULL DEFAULT false,
    freshness_status     varchar(20)   NOT NULL DEFAULT 'FRESH'
                         CHECK (freshness_status IN ('FRESH', 'AGING', 'STALE')),
    completeness_pct     numeric(5,2)  NOT NULL DEFAULT 100.00,
    context_digest       jsonb         NOT NULL DEFAULT '{}'::jsonb,
    created_at           timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_intel_snapshots_merchant_idx ON growth.ads_intelligence_snapshots (merchant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS growth.ads_recommendations (
    id                       uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    recommendation_code      varchar(40)   NOT NULL,
    merchant_id              uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id          uuid          NULL REFERENCES inventory.seller_stores (id) ON DELETE SET NULL,
    campaign_id              uuid          NOT NULL REFERENCES growth.ads_campaigns (id) ON DELETE CASCADE,
    product_id               uuid          NULL,
    variant_id               uuid          NULL,
    sku                      varchar(120)  NULL,
    intelligence_snapshot_id uuid          NOT NULL REFERENCES growth.ads_intelligence_snapshots (id) ON DELETE RESTRICT,
    campaign_snapshot_id     uuid          NULL REFERENCES growth.ads_campaign_snapshots (id) ON DELETE SET NULL,
    recommendation_type      varchar(40)   NOT NULL CHECK (recommendation_type IN (
                                 'INCREASE_BUDGET',
                                 'DECREASE_BUDGET',
                                 'PAUSE_CAMPAIGN',
                                 'INVENTORY_CLEARANCE_CAMPAIGN',
                                 'HIGH_MARGIN_PRIORITIZATION',
                                 'PROCUREMENT_COST_ALERT',
                                 'STOCK_AWARE_OPTIMIZATION'
                             )),
    action_type              varchar(40)   NOT NULL,
    priority                 varchar(20)   NOT NULL CHECK (priority IN ('CRITICAL', 'HIGH', 'MEDIUM', 'LOW')),
    risk_level               varchar(20)   NOT NULL CHECK (risk_level IN ('LOW', 'MEDIUM', 'HIGH', 'CRITICAL')),
    confidence_pct           numeric(5,2)  NOT NULL DEFAULT 85.00,
    status                   varchar(30)   NOT NULL DEFAULT 'PENDING_APPROVAL' CHECK (status IN (
                                 'PENDING_APPROVAL',
                                 'APPROVED',
                                 'REJECTED',
                                 'REVISION_REQUESTED',
                                 'EXECUTED',
                                 'MANUAL_ACTION_REQUIRED',
                                 'EXPIRED',
                                 'SUPERSEDED'
                             )),
    insight_used             boolean       NOT NULL DEFAULT true,
    procure_used             boolean       NOT NULL DEFAULT false,
    sentric_used             boolean       NOT NULL DEFAULT false,
    current_daily_budget     numeric(18,2) NOT NULL DEFAULT 0,
    proposed_daily_budget    numeric(18,2) NOT NULL DEFAULT 0,
    budget_delta_pct         numeric(8,2)  NOT NULL DEFAULT 0,
    expected_ad_spend        numeric(18,2) NOT NULL DEFAULT 0,
    expected_revenue         numeric(18,2) NOT NULL DEFAULT 0,
    expected_ad_profit       numeric(18,2) NOT NULL DEFAULT 0,
    expected_profit_delta    numeric(18,2) NOT NULL DEFAULT 0,
    breakeven_roas           numeric(10,4) NULL,
    actual_roas              numeric(10,4) NULL,
    business_problem         text          NOT NULL,
    root_cause               text          NOT NULL,
    opportunity              text          NOT NULL,
    proposed_action          text          NOT NULL,
    expected_impact          text          NOT NULL,
    risk_assessment          text          NOT NULL,
    analysis_period          varchar(40)   NOT NULL,
    expires_at               timestamptz   NOT NULL,
    created_at               timestamptz   NOT NULL DEFAULT now(),
    updated_at               timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_recommendations_merchant_idx ON growth.ads_recommendations (merchant_id, status, priority, created_at DESC);
CREATE INDEX IF NOT EXISTS growth_recommendations_store_idx ON growth.ads_recommendations (merchant_id, seller_store_id, created_at DESC);

CREATE TABLE IF NOT EXISTS growth.ads_recommendation_evidence (
    id                 uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id        uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    recommendation_id  uuid          NOT NULL REFERENCES growth.ads_recommendations (id) ON DELETE CASCADE,
    source_module      varchar(30)   NOT NULL CHECK (source_module IN (
                           'PROVIO_INSIGHT',
                           'PROVIO_PROCURE',
                           'PROVIO_SENTRIX',
                           'SHOPEE_ADS'
                       )),
    metric_key         varchar(60)   NOT NULL,
    metric_label       varchar(120)  NOT NULL,
    metric_value       varchar(160)  NOT NULL,
    numeric_value      numeric(20,4) NULL,
    unit               varchar(24)   NOT NULL DEFAULT '',
    availability       varchar(20)   NOT NULL DEFAULT 'AVAILABLE'
                       CHECK (availability IN ('AVAILABLE', 'UNAVAILABLE')),
    source_snapshot_id varchar(100)  NOT NULL DEFAULT '',
    data_freshness     varchar(20)   NOT NULL DEFAULT 'FRESH',
    analysis_period    varchar(40)   NOT NULL DEFAULT '',
    source_updated_at  timestamptz   NULL,
    created_at         timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_rec_evidence_rec_idx ON growth.ads_recommendation_evidence (recommendation_id, source_module);

CREATE TABLE IF NOT EXISTS growth.ads_recommendation_actions (
    id                uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id       uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    recommendation_id uuid          NOT NULL REFERENCES growth.ads_recommendations (id) ON DELETE CASCADE,
    operation_code    varchar(50)   NOT NULL,
    target_entity     varchar(40)   NOT NULL DEFAULT 'CAMPAIGN',
    target_id         varchar(100)  NOT NULL,
    current_config    jsonb         NOT NULL DEFAULT '{}'::jsonb,
    proposed_config   jsonb         NOT NULL DEFAULT '{}'::jsonb,
    guardrail_notes   text          NOT NULL DEFAULT '',
    created_at        timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_rec_actions_rec_idx ON growth.ads_recommendation_actions (recommendation_id);

CREATE TABLE IF NOT EXISTS growth.ads_approval_requests (
    id                      uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id             uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id         uuid          NULL REFERENCES inventory.seller_stores (id) ON DELETE SET NULL,
    recommendation_id       uuid          NOT NULL UNIQUE REFERENCES growth.ads_recommendations (id) ON DELETE CASCADE,
    campaign_id             uuid          NOT NULL REFERENCES growth.ads_campaigns (id) ON DELETE CASCADE,
    status                  varchar(30)   NOT NULL DEFAULT 'PENDING' CHECK (status IN (
                                'PENDING',
                                'APPROVED',
                                'REJECTED',
                                'REVISION_REQUESTED',
                                'EXPIRED',
                                'BLOCKED_REVALIDATION'
                            )),
    priority                varchar(20)   NOT NULL DEFAULT 'MEDIUM',
    risk_level              varchar(20)   NOT NULL DEFAULT 'MEDIUM',
    estimated_profit_impact numeric(18,2) NOT NULL DEFAULT 0,
    inventory_impact        text          NOT NULL DEFAULT '',
    risk_assessment         text          NOT NULL DEFAULT '',
    revalidation_required   boolean       NOT NULL DEFAULT false,
    revalidation_reason     text          NOT NULL DEFAULT '',
    last_revalidated_at     timestamptz   NULL,
    requested_by            uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    decided_by              uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    decision_note           text          NOT NULL DEFAULT '',
    decided_at              timestamptz   NULL,
    expires_at              timestamptz   NOT NULL,
    created_at              timestamptz   NOT NULL DEFAULT now(),
    updated_at              timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_approvals_status_idx ON growth.ads_approval_requests (merchant_id, status, created_at DESC);

CREATE TABLE IF NOT EXISTS growth.ads_approval_history (
    id                  uuid         PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id         uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    approval_request_id uuid         NOT NULL REFERENCES growth.ads_approval_requests (id) ON DELETE CASCADE,
    recommendation_id   uuid         NOT NULL REFERENCES growth.ads_recommendations (id) ON DELETE CASCADE,
    action              varchar(40)  NOT NULL,
    from_status         varchar(30)  NOT NULL DEFAULT '',
    to_status           varchar(30)  NOT NULL,
    actor_user_id       uuid         NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    actor_email         varchar(255) NOT NULL DEFAULT 'SYSTEM',
    note                text         NOT NULL DEFAULT '',
    snapshot_state      jsonb        NOT NULL DEFAULT '{}'::jsonb,
    created_at          timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_approval_hist_req_idx ON growth.ads_approval_history (approval_request_id, created_at ASC);

CREATE TABLE IF NOT EXISTS growth.ads_automation_rules (
    id                              uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id                     uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    scope_type                      varchar(20)   NOT NULL DEFAULT 'SELLER'
                                    CHECK (scope_type IN ('SELLER', 'STORE', 'CAMPAIGN', 'PRODUCT')),
    scope_id                        uuid          NULL,
    rule_name                       varchar(160)  NOT NULL DEFAULT 'Default Sustainable Profit Rule',
    min_roas                        numeric(8,2)  NOT NULL DEFAULT 2.50,
    target_roas                     numeric(8,2)  NOT NULL DEFAULT 4.20,
    min_profit_margin_pct           numeric(6,2)  NOT NULL DEFAULT 12.00,
    max_ad_spend                    numeric(18,2) NOT NULL DEFAULT 15000000,
    max_budget_increase_pct         numeric(6,2)  NOT NULL DEFAULT 20.00,
    max_budget_decrease_pct         numeric(6,2)  NOT NULL DEFAULT 35.00,
    min_available_stock             integer       NOT NULL DEFAULT 15,
    max_stock_coverage_days         integer       NOT NULL DEFAULT 90,
    max_daily_budget                numeric(18,2) NOT NULL DEFAULT 1000000,
    min_data_confidence_pct         numeric(5,2)  NOT NULL DEFAULT 70.00,
    recommendation_expiration_hours integer       NOT NULL DEFAULT 24,
    approval_mode                   varchar(30)   NOT NULL DEFAULT 'MANUAL_APPROVAL'
                                    CHECK (approval_mode IN ('MANUAL_APPROVAL', 'GUARDED_AUTO')),
    is_active                       boolean       NOT NULL DEFAULT true,
    updated_by                      uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at                      timestamptz   NOT NULL DEFAULT now(),
    updated_at                      timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_rules_scope_idx ON growth.ads_automation_rules (merchant_id, scope_type, is_active);

CREATE TABLE IF NOT EXISTS growth.ads_automation_policies (
    id                               uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id                      uuid          NOT NULL UNIQUE REFERENCES identity.merchants (id) ON DELETE CASCADE,
    require_human_approval           boolean       NOT NULL DEFAULT true,
    block_on_zero_available_stock    boolean       NOT NULL DEFAULT true,
    exclude_incoming_from_available  boolean       NOT NULL DEFAULT true,
    revalidate_before_execution      boolean       NOT NULL DEFAULT true,
    hpp_spike_alert_threshold_pct    numeric(6,2)  NOT NULL DEFAULT 8.00,
    stock_drop_revalidation_pct      numeric(6,2)  NOT NULL DEFAULT 25.00,
    max_data_staleness_hours         integer       NOT NULL DEFAULT 24,
    clearance_min_post_promo_margin  numeric(6,2)  NOT NULL DEFAULT 5.00,
    publish_evaluation_to_insight    boolean       NOT NULL DEFAULT true,
    updated_by                       uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    updated_at                       timestamptz   NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS growth.ads_execution_jobs (
    id                      uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id             uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id         uuid          NULL REFERENCES inventory.seller_stores (id) ON DELETE SET NULL,
    recommendation_id       uuid          NOT NULL REFERENCES growth.ads_recommendations (id) ON DELETE CASCADE,
    approval_request_id     uuid          NOT NULL REFERENCES growth.ads_approval_requests (id) ON DELETE CASCADE,
    campaign_id             uuid          NOT NULL REFERENCES growth.ads_campaigns (id) ON DELETE CASCADE,
    operation_code          varchar(50)   NOT NULL,
    status                  varchar(35)   NOT NULL DEFAULT 'PENDING' CHECK (status IN (
                                'PENDING',
                                'VALIDATING',
                                'EXECUTED',
                                'MANUAL_ACTION_REQUIRED',
                                'BLOCKED_REVALIDATION',
                                'FAILED'
                            )),
    revalidation_passed     boolean       NOT NULL DEFAULT false,
    revalidation_summary    jsonb         NOT NULL DEFAULT '{}'::jsonb,
    request_payload         jsonb         NOT NULL DEFAULT '{}'::jsonb,
    api_response            jsonb         NOT NULL DEFAULT '{}'::jsonb,
    failure_reason          text          NOT NULL DEFAULT '',
    manual_instructions     text          NOT NULL DEFAULT '',
    executed_by             uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    started_at              timestamptz   NOT NULL DEFAULT now(),
    finished_at             timestamptz   NULL,
    created_at              timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_exec_jobs_merchant_idx ON growth.ads_execution_jobs (merchant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS growth.ads_execution_logs (
    id               uuid         PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id      uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    execution_job_id uuid         NOT NULL REFERENCES growth.ads_execution_jobs (id) ON DELETE CASCADE,
    step_no          integer      NOT NULL,
    step_code        varchar(60)  NOT NULL,
    status           varchar(20)  NOT NULL CHECK (status IN ('OK', 'WARN', 'BLOCKED', 'SKIPPED', 'MANUAL')),
    detail           text         NOT NULL,
    metadata         jsonb        NOT NULL DEFAULT '{}'::jsonb,
    logged_at        timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_exec_logs_job_idx ON growth.ads_execution_logs (execution_job_id, step_no ASC);

CREATE TABLE IF NOT EXISTS growth.ads_performance_evaluations (
    id                        uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id               uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    execution_job_id          uuid          NOT NULL UNIQUE REFERENCES growth.ads_execution_jobs (id) ON DELETE CASCADE,
    recommendation_id         uuid          NOT NULL REFERENCES growth.ads_recommendations (id) ON DELETE CASCADE,
    campaign_id               uuid          NOT NULL REFERENCES growth.ads_campaigns (id) ON DELETE CASCADE,
    evaluation_window         varchar(40)   NOT NULL DEFAULT '7D_PRE_POST',
    ad_profit_before          numeric(18,2) NOT NULL DEFAULT 0,
    ad_profit_after           numeric(18,2) NOT NULL DEFAULT 0,
    ad_profit_improvement     numeric(18,2) NOT NULL DEFAULT 0,
    roas_before               numeric(10,4) NOT NULL DEFAULT 0,
    roas_after                numeric(10,4) NOT NULL DEFAULT 0,
    roas_improvement          numeric(10,4) NOT NULL DEFAULT 0,
    ad_spend_before           numeric(18,2) NOT NULL DEFAULT 0,
    ad_spend_after            numeric(18,2) NOT NULL DEFAULT 0,
    revenue_before            numeric(18,2) NOT NULL DEFAULT 0,
    revenue_after             numeric(18,2) NOT NULL DEFAULT 0,
    inventory_turnover_before numeric(10,4) NOT NULL DEFAULT 0,
    inventory_turnover_after  numeric(10,4) NOT NULL DEFAULT 0,
    stock_available_after     integer       NOT NULL DEFAULT 0,
    budget_utilization_pct    numeric(6,2)  NOT NULL DEFAULT 0,
    outcome_verdict           varchar(30)   NOT NULL DEFAULT 'MONITORING'
                              CHECK (outcome_verdict IN ('POSITIVE_PROFIT', 'NEUTRAL', 'NEGATIVE_VARIANCE', 'MONITORING')),
    synced_to_insight_at      timestamptz   NULL,
    evaluated_at              timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_perf_eval_merchant_idx ON growth.ads_performance_evaluations (merchant_id, evaluated_at DESC);

CREATE TABLE IF NOT EXISTS growth.ads_campaign_review_tasks (
    id                    uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    task_code             varchar(40)   NOT NULL,
    merchant_id           uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id       uuid          NULL REFERENCES inventory.seller_stores (id) ON DELETE SET NULL,
    campaign_id           uuid          NOT NULL REFERENCES growth.ads_campaigns (id) ON DELETE CASCADE,
    recommendation_id     uuid          NULL REFERENCES growth.ads_recommendations (id) ON DELETE SET NULL,
    approval_request_id   uuid          NULL UNIQUE REFERENCES growth.ads_approval_requests (id) ON DELETE SET NULL,
    execution_job_id      uuid          NULL REFERENCES growth.ads_execution_jobs (id) ON DELETE SET NULL,
    product_id            uuid          NULL,
    variant_id            uuid          NULL,
    sku                   varchar(120)  NULL,
    title                 text          NOT NULL,
    pause_reason          text          NOT NULL DEFAULT '',
    bottleneck_stage      varchar(40)   NOT NULL DEFAULT 'CONVERSION'
                          CHECK (bottleneck_stage IN (
                              'VISIBILITY',
                              'TRAFFIC_APPEAL',
                              'CONVERSION',
                              'PROFITABILITY',
                              'INVENTORY_READINESS'
                          )),
    priority              varchar(20)   NOT NULL DEFAULT 'HIGH'
                          CHECK (priority IN ('CRITICAL', 'HIGH', 'MEDIUM', 'LOW')),
    status                varchar(30)   NOT NULL DEFAULT 'OPEN'
                          CHECK (status IN (
                              'OPEN',
                              'IN_REVIEW',
                              'ACTION_IN_PROGRESS',
                              'READY_TO_RELAUNCH',
                              'RELAUNCHED',
                              'ARCHIVED'
                          )),
    assigned_to           uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    review_notes          text          NOT NULL DEFAULT '',
    resolution_action     varchar(60)   NOT NULL DEFAULT '',
    checklist             jsonb         NOT NULL DEFAULT '[]'::jsonb,
    funnel_snapshot       jsonb         NOT NULL DEFAULT '{}'::jsonb,
    relaunch_daily_budget numeric(18,2) NOT NULL DEFAULT 100000,
    relaunch_roas_target  numeric(8,2)  NOT NULL DEFAULT 0,
    due_at                timestamptz   NULL,
    resolved_by           uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    resolved_at           timestamptz   NULL,
    created_by            uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at            timestamptz   NOT NULL DEFAULT now(),
    updated_at            timestamptz   NOT NULL DEFAULT now()
);
ALTER TABLE growth.ads_campaign_review_tasks ADD COLUMN IF NOT EXISTS relaunch_roas_target numeric(8,2) NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS growth_review_tasks_merchant_status_idx
    ON growth.ads_campaign_review_tasks (merchant_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS growth_review_tasks_campaign_idx
    ON growth.ads_campaign_review_tasks (merchant_id, campaign_id);

CREATE TABLE IF NOT EXISTS growth.ads_audit_logs (
    id              uuid         PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    merchant_id     uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id uuid         NULL,
    actor_user_id   uuid         NULL,
    actor_type      varchar(20)  NOT NULL DEFAULT 'USER',
    action          varchar(80)  NOT NULL,
    entity_type     varchar(60)  NOT NULL,
    entity_id       varchar(100) NOT NULL DEFAULT '',
    before_state    jsonb        NOT NULL DEFAULT '{}'::jsonb,
    after_state     jsonb        NOT NULL DEFAULT '{}'::jsonb,
    source_modules  text[]       NOT NULL DEFAULT '{}'::text[],
    created_at      timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS growth_audit_logs_merchant_idx ON growth.ads_audit_logs (merchant_id, created_at DESC);

CREATE OR REPLACE FUNCTION growth.prevent_ads_audit_logs_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'growth.ads_audit_logs bersifat append-only: operasi % dilarang', TG_OP
        USING ERRCODE = '55000';
END;
$$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_trigger
        WHERE tgrelid = to_regclass('growth.ads_audit_logs')
          AND tgname = 'ads_audit_logs_no_update_delete_trg'
    ) THEN
        CREATE TRIGGER ads_audit_logs_no_update_delete_trg
            BEFORE UPDATE OR DELETE ON growth.ads_audit_logs
            FOR EACH ROW EXECUTE FUNCTION growth.prevent_ads_audit_logs_mutation();
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_trigger
        WHERE tgrelid = to_regclass('growth.ads_audit_logs')
          AND tgname = 'ads_audit_logs_no_truncate_trg'
    ) THEN
        CREATE TRIGGER ads_audit_logs_no_truncate_trg
            BEFORE TRUNCATE ON growth.ads_audit_logs
            FOR EACH STATEMENT EXECUTE FUNCTION growth.prevent_ads_audit_logs_mutation();
    END IF;
END $$;
