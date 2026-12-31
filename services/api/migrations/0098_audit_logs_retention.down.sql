-- 0098_audit_logs_retention.down.sql — back to the guard without the retention DELETE.
CREATE OR REPLACE FUNCTION identity.prevent_audit_logs_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'UPDATE'
       AND pg_trigger_depth() > 1
       AND (to_jsonb(NEW) - 'merchant_id' - 'actor_user_id') IS NOT DISTINCT FROM (to_jsonb(OLD) - 'merchant_id' - 'actor_user_id')
       AND (NEW.merchant_id IS NOT DISTINCT FROM OLD.merchant_id OR NEW.merchant_id IS NULL)
       AND (NEW.actor_user_id IS NOT DISTINCT FROM OLD.actor_user_id OR NEW.actor_user_id IS NULL)
    THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'audit_logs bersifat append-only (ISO 27001 A.8.15 / SEC-03): operasi % dilarang', TG_OP
        USING ERRCODE = '55000';
END;
$$;

DROP INDEX IF EXISTS identity.audit_logs_created_at_idx;
