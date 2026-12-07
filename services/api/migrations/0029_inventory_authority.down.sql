DROP INDEX IF EXISTS sync_jobs_one_active_scheduled_uq;
DROP INDEX IF EXISTS sync_conflicts_open_inventory_uq;
ALTER TABLE sync_conflicts DROP CONSTRAINT IF EXISTS sync_conflicts_resolution_strategy_check;
ALTER TABLE sync_conflicts ADD CONSTRAINT sync_conflicts_resolution_strategy_check
    CHECK (resolution_strategy IS NULL OR resolution_strategy IN ('KEEP_SENTRIX', 'USE_SOURCE', 'MANUAL_REVIEW'));
