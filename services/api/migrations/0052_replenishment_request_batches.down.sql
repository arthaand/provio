-- 0052_replenishment_request_batches.down.sql

DROP INDEX IF EXISTS procure.procure_replenishment_recs_req_idx;

ALTER TABLE procure.replenishment_recommendations
    DROP COLUMN IF EXISTS rejected_at,
    DROP COLUMN IF EXISTS rejected_by,
    DROP COLUMN IF EXISTS rejected_reason,
    DROP COLUMN IF EXISTS po_number,
    DROP COLUMN IF EXISTS request_code,
    DROP COLUMN IF EXISTS request_id;
