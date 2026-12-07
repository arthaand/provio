-- 0043_audit_logs_append_only.up.sql
-- Enforces forensic immutability (append-only) on audit_logs (OWASP A09 & ISO/IEC 27001:2022 A.8.15 / SEC-03).

CREATE OR REPLACE FUNCTION prevent_audit_logs_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs bersifat append-only (ISO 27001 A.8.15 / SEC-03): operasi % dilarang', TG_OP
        USING ERRCODE = '55000';
END;
$$;

DROP TRIGGER IF EXISTS audit_logs_no_update_delete_trg ON audit_logs;
CREATE TRIGGER audit_logs_no_update_delete_trg
    BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW
    EXECUTE FUNCTION prevent_audit_logs_mutation();

DROP TRIGGER IF EXISTS audit_logs_no_truncate_trg ON audit_logs;
CREATE TRIGGER audit_logs_no_truncate_trg
    BEFORE TRUNCATE ON audit_logs
    FOR EACH STATEMENT
    EXECUTE FUNCTION prevent_audit_logs_mutation();

CREATE INDEX IF NOT EXISTS audit_logs_action_time_idx ON audit_logs (action, created_at DESC);
