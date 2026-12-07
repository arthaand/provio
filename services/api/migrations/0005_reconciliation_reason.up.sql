-- Alasan status rekonsiliasi per item (mengapa MISMATCHED / NEEDS_REVIEW).
ALTER TABLE reconciliation_items ADD COLUMN reason varchar(300);
CREATE INDEX reconciliation_jobs_merchant_created_idx ON reconciliation_jobs (merchant_id, created_at DESC);
CREATE INDEX reconciliation_actions_item_idx ON reconciliation_actions (item_id);
