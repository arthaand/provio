-- 0052_replenishment_request_batches.up.sql
-- Groups Demand Engine -> PROViO Procure replenishment recommendations by submission request
-- (1 request = 1 summary row with N SKUs), tracks converted PO number, and adds REJECTED workflow.

ALTER TABLE procure.replenishment_recommendations
    ADD COLUMN IF NOT EXISTS request_id uuid,
    ADD COLUMN IF NOT EXISTS request_code varchar(40),
    ADD COLUMN IF NOT EXISTS po_number varchar(60) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS rejected_reason text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS rejected_by uuid NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS rejected_at timestamptz NULL;

-- Expand status CHECK constraint to include REJECTED idempotently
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

-- Backfill legacy single-row items into grouped request batches so existing pending SKUs form clean 1-row requests
WITH legacy_groups AS (
    SELECT
        merchant_id,
        status,
        notes,
        (created_at AT TIME ZONE 'Asia/Jakarta')::date AS wib_date,
        MIN(created_at) AS first_at,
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

CREATE INDEX IF NOT EXISTS procure_replenishment_recs_req_idx
    ON procure.replenishment_recommendations (merchant_id, status, request_id, created_at DESC);
