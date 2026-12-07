DROP INDEX IF EXISTS reconciliation_actions_item_idx;
DROP INDEX IF EXISTS reconciliation_jobs_merchant_created_idx;
ALTER TABLE reconciliation_items DROP COLUMN IF EXISTS reason;
