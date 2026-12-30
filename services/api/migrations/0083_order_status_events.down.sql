-- 0083_order_status_events.down.sql
-- Restores the 0081 trigger function (history only, no outbox event).
CREATE OR REPLACE FUNCTION commerce.record_order_status_change()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    prev text;
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NEW.order_status IS NOT DISTINCT FROM OLD.order_status THEN
            RETURN NEW;
        END IF;
        prev := OLD.order_status;
    END IF;
    INSERT INTO commerce.order_status_histories
        (id, seller_id, order_id, previous_status, new_status, external_status,
         triggered_by, transition_allowed, occurred_at)
    VALUES
        (gen_random_uuid(), NEW.merchant_id, NEW.id, prev, NEW.order_status, NEW.external_status,
         'SYSTEM', commerce.order_transition_allowed(prev, NEW.order_status),
         COALESCE(NEW.external_update_time, NEW.status_updated_at, now()));
    RETURN NEW;
END;
$$;
DELETE FROM inventory.outbox_events WHERE event_type = 'OrderStatusChanged' AND status = 'PENDING';
