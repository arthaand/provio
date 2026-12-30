-- 0081_order_status_guard.up.sql
-- Order status guard and history (T1.6).
--  * orders.external_update_time: the marketplace's own update time of the
--    snapshot stored; upserts only overwrite when the incoming snapshot is not
--    older (out-of-order webhooks and re-polls can no longer move status back).
--  * Every status change, from any writer, is recorded in
--    commerce.order_status_histories by trigger.
--  * Shadow mode for the state machine: transition_allowed records whether
--    domain/order.CanTransition would accept the change. Nothing is rejected
--    yet; rows with transition_allowed = false are reviewed before enforcing.

ALTER TABLE commerce.orders
    ADD COLUMN IF NOT EXISTS external_update_time timestamptz;

UPDATE commerce.orders
SET external_update_time = status_updated_at
WHERE external_update_time IS NULL AND status_updated_at IS NOT NULL;

ALTER TABLE commerce.order_status_histories
    ADD COLUMN IF NOT EXISTS transition_allowed boolean;

CREATE INDEX IF NOT EXISTS order_status_histories_order_idx
    ON commerce.order_status_histories (order_id, occurred_at);
CREATE INDEX IF NOT EXISTS order_status_histories_rejected_idx
    ON commerce.order_status_histories (seller_id, occurred_at)
    WHERE transition_allowed = false;

-- Mirror of domain/order.CanTransition (kept in sync by a Go test).
CREATE OR REPLACE FUNCTION commerce.order_transition_allowed(from_status text, to_status text)
RETURNS boolean
LANGUAGE sql
IMMUTABLE
AS $$
    SELECT CASE
        WHEN from_status IS NULL OR from_status = '' OR from_status = to_status THEN true
        WHEN from_status = 'UNPAID'        THEN to_status IN ('READY_TO_SHIP', 'IN_CANCEL', 'CANCELLED')
        WHEN from_status = 'READY_TO_SHIP' THEN to_status IN ('PROCESSED', 'SHIPPED', 'IN_CANCEL', 'CANCELLED')
        WHEN from_status = 'PROCESSED'     THEN to_status IN ('SHIPPED', 'IN_CANCEL', 'CANCELLED')
        WHEN from_status = 'IN_CANCEL'     THEN to_status IN ('CANCELLED', 'READY_TO_SHIP', 'PROCESSED')
        WHEN from_status = 'SHIPPED'       THEN to_status IN ('COMPLETED', 'TO_RETURN')
        WHEN from_status = 'COMPLETED'     THEN to_status IN ('TO_RETURN')
        ELSE false
    END
$$;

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

DROP TRIGGER IF EXISTS orders_status_history_trg ON commerce.orders;
CREATE TRIGGER orders_status_history_trg
    AFTER INSERT OR UPDATE OF order_status ON commerce.orders
    FOR EACH ROW EXECUTE FUNCTION commerce.record_order_status_change();
