-- 0043_audit_logs_append_only.down.sql
DROP TRIGGER IF EXISTS audit_logs_no_truncate_trg ON audit_logs;
DROP TRIGGER IF EXISTS audit_logs_no_update_delete_trg ON audit_logs;
DROP FUNCTION IF EXISTS prevent_audit_logs_mutation();
DROP INDEX IF EXISTS audit_logs_action_time_idx;
