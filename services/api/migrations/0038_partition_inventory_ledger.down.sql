-- 0038_partition_inventory_ledger.down.sql
-- No-op down migration to protect append-only production ledger partitions from destructive collapse.
SELECT 1;
