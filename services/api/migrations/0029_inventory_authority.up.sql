-- 0029: SENTRIX is the stock authority (audit F-01..F-04).
-- Channel catalog syncs no longer overwrite balances; differences become
-- INVENTORY_MISMATCH conflicts, closed automatically (AUTO_MATCHED) when the
-- channel matches SENTRIX again. One open mismatch per variant per account.
ALTER TABLE sync_conflicts DROP CONSTRAINT IF EXISTS sync_conflicts_resolution_strategy_check;
ALTER TABLE sync_conflicts ADD CONSTRAINT sync_conflicts_resolution_strategy_check
    CHECK (resolution_strategy IS NULL OR resolution_strategy IN ('KEEP_SENTRIX', 'USE_SOURCE', 'MANUAL_REVIEW', 'AUTO_MATCHED'));
CREATE UNIQUE INDEX IF NOT EXISTS sync_conflicts_open_inventory_uq
    ON sync_conflicts (merchant_id, channel_account_id, variant_id)
    WHERE conflict_type = 'INVENTORY_MISMATCH' AND status IN ('OPEN', 'MANUAL_REVIEW');

-- F-02: the scheduler stacked FULL jobs (8,121 items each) faster than they
-- finished, delaying order-driven (EVENT) pushes for hours. The backlog is
-- cancelled (the scheduler enqueues a fresh FULL push on its next tick) and at
-- most one scheduled job per merchant may be active from now on.
UPDATE sync_job_items i SET status = 'CANCELLED', updated_at = now()
FROM sync_jobs j
WHERE i.job_id = j.id AND i.status = 'PENDING'
  AND j.trigger_type = 'SCHEDULED' AND j.status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED')
  AND j.created_at < now() - interval '30 minutes';
UPDATE sync_jobs SET status = 'CANCELLED', finished_at = now(), locked_until = NULL, updated_at = now()
WHERE trigger_type = 'SCHEDULED' AND status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED')
  AND created_at < now() - interval '30 minutes';
-- Concurrent ticks (several API instances) leave only the newest active job.
UPDATE sync_job_items i SET status = 'CANCELLED', updated_at = now()
FROM sync_jobs j
WHERE i.job_id = j.id AND i.status = 'PENDING'
  AND j.trigger_type = 'SCHEDULED' AND j.status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED')
  AND EXISTS (SELECT 1 FROM sync_jobs n WHERE n.merchant_id = j.merchant_id AND n.trigger_type = 'SCHEDULED'
              AND n.status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED') AND (n.created_at, n.id) > (j.created_at, j.id));
UPDATE sync_jobs j SET status = 'CANCELLED', finished_at = now(), locked_until = NULL, updated_at = now()
WHERE j.trigger_type = 'SCHEDULED' AND j.status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED')
  AND EXISTS (SELECT 1 FROM sync_jobs n WHERE n.merchant_id = j.merchant_id AND n.trigger_type = 'SCHEDULED'
              AND n.status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED') AND (n.created_at, n.id) > (j.created_at, j.id));
CREATE UNIQUE INDEX IF NOT EXISTS sync_jobs_one_active_scheduled_uq
    ON sync_jobs (merchant_id)
    WHERE trigger_type = 'SCHEDULED' AND status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED');
