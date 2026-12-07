-- 0049_growth_campaign_review_tasks.up.sql
-- Adds Campaign Review & Recovery Task List for approved PAUSE_CAMPAIGN actions
-- along with full-funnel marketing diagnostics & relaunch governance.

CREATE TABLE IF NOT EXISTS growth.ads_campaign_review_tasks (
    id                    uuid          PRIMARY KEY DEFAULT public.uuid_generate_v7(),
    task_code             varchar(40)   NOT NULL,
    merchant_id           uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id       uuid          NULL REFERENCES sentrix.seller_stores (id) ON DELETE SET NULL,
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
