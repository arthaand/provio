-- 0083_order_status_events.up.sql
-- Domain event OrderStatusChanged (architecture review R6, omnichannel backbone).
-- Every order status change, from any writer (marketplace poll, webhook, POS,
-- manual import), is published to the transactional outbox in the same
-- transaction as the change. Consumers (order stock reactor today; Insight and
-- Finance later) react to the event instead of polling commerce tables.

CREATE OR REPLACE FUNCTION commerce.record_order_status_change()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    prev    text;
    channel text;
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

    SELECT code INTO channel FROM commerce.sales_channels WHERE id = NEW.sales_channel_id;

    INSERT INTO inventory.outbox_events
        (id, merchant_id, aggregate_type, aggregate_id, event_type, event_version,
         correlation_id, payload, occurred_at, status, attempts, next_attempt_at)
    VALUES
        (gen_random_uuid(), NEW.merchant_id, 'Order', NEW.id, 'OrderStatusChanged', 1,
         gen_random_uuid(),
         jsonb_build_object(
             'order_id', NEW.id,
             'channel_code', channel,
             'external_order_sn', NEW.external_order_sn,
             'previous_status', prev,
             'new_status', NEW.order_status),
         now(), 'PENDING', 0, now());
    RETURN NEW;
END;
$$;
