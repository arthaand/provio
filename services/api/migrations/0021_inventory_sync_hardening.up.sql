-- =============================================================================
-- 0021_inventory_sync_hardening.up.sql
-- Hardening P0/P1 dari Enterprise Omnichannel Inventory Synchronization Review:
--   1. Multi-node worker leasing & stale-job recovery pada sync_jobs
--   2. Duplicate stock deduction guard pada inventory_ledger untuk marketplace orders
--   3. Index TTL sweeper untuk inventory_reservations kadaluarsa
-- =============================================================================

ALTER TABLE sync_jobs
    ADD COLUMN IF NOT EXISTS locked_by    text,
    ADD COLUMN IF NOT EXISTS locked_until timestamptz;

CREATE INDEX IF NOT EXISTS sync_jobs_stale_processing_idx
    ON sync_jobs (status, locked_until)
    WHERE status = 'PROCESSING';

CREATE UNIQUE INDEX IF NOT EXISTS inventory_ledger_order_deduct_uq
    ON inventory_ledger (merchant_id, reference_type, reference_id, variant_id, movement_type)
    WHERE reference_type IN ('MARKETPLACE_ORDER', 'SHOPEE_ORDER', 'LOOPA_ORDER')
      AND movement_type IN ('SALES_RESERVATION', 'SALES_COMMIT');

CREATE INDEX IF NOT EXISTS inventory_reservations_active_exp_idx
    ON inventory_reservations (status, expires_at)
    WHERE status = 'ACTIVE' AND expires_at IS NOT NULL;
