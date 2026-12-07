DROP INDEX IF EXISTS inventory_reservations_active_exp_idx;
DROP INDEX IF EXISTS inventory_ledger_order_deduct_uq;
DROP INDEX IF EXISTS sync_jobs_stale_processing_idx;

ALTER TABLE sync_jobs
    DROP COLUMN IF EXISTS locked_until,
    DROP COLUMN IF EXISTS locked_by;
