-- 0098_audit_logs_retention.up.sql
-- Account audit logs (identity.audit_logs, Settings → Audit Logs) are kept for 365 days. The append-only
-- guard now also lets DELETE through, but only for rows older than 365 days AND only when the deleting
-- transaction itself sets PROVIO.allow_audit_purge = 'on' (set_config(..., true)); the daily retention job
-- does this. UPDATE (except the FK ON DELETE SET NULL case), TRUNCATE and deleting newer rows stay forbidden.
CREATE OR REPLACE FUNCTION identity.prevent_audit_logs_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    -- Allow PostgreSQL FK ON DELETE SET NULL on merchant_id/actor_user_id
    -- while keeping every audit log row and field strictly immutable.
    IF TG_OP = 'UPDATE'
       AND pg_trigger_depth() > 1
       AND (to_jsonb(NEW) - 'merchant_id' - 'actor_user_id') IS NOT DISTINCT FROM (to_jsonb(OLD) - 'merchant_id' - 'actor_user_id')
       AND (NEW.merchant_id IS NOT DISTINCT FROM OLD.merchant_id OR NEW.merchant_id IS NULL)
       AND (NEW.actor_user_id IS NOT DISTINCT FROM OLD.actor_user_id OR NEW.actor_user_id IS NULL)
    THEN
        RETURN NEW;
    END IF;
    -- Retention: the daily job removes rows older than 365 days.
    IF TG_OP = 'DELETE'
       AND current_setting('PROVIO.allow_audit_purge', true) = 'on'
       AND OLD.created_at < now() - interval '365 days'
    THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'audit_logs bersifat append-only (ISO 27001 A.8.15 / SEC-03): operasi % dilarang', TG_OP
        USING ERRCODE = '55000';
END;
$$;

-- An earlier local draft of this migration created an unused copy in the inventory schema.
DROP FUNCTION IF EXISTS inventory.prevent_audit_logs_mutation();

-- The purge scans by age only.
CREATE INDEX IF NOT EXISTS audit_logs_created_at_idx ON identity.audit_logs (created_at);
