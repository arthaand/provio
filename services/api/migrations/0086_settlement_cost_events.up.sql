-- 0086_settlement_cost_events.up.sql
--
-- Domain events for two facts other contexts act on (architecture review,
-- domain events), published in the same transaction as the change, whoever
-- writes it (marketplace sync, escrow itemising, POS, cost updates, GRN):
--
--   SettlementReceived  a marketplace confirmed what it pays out for an order
--   CostChanged         a variant's cost price (HPP) changed
--
-- A fee change also moves orders.updated_at: Insight reloads the orders whose
-- updated_at moved, and settlements of older orders (escrow itemising)
-- used to stay stale in Insight until its 6-hourly full refresh.

CREATE OR REPLACE FUNCTION commerce.publish_settlement_change()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    -- Syncs rewrite rows unchanged (only synced_at moves): no event then.
    IF TG_OP = 'UPDATE'
       AND (to_jsonb(NEW) - 'synced_at' - 'itemise_tried_at') IS NOT DISTINCT FROM (to_jsonb(OLD) - 'synced_at' - 'itemise_tried_at') THEN
        RETURN NEW;
    END IF;

    UPDATE commerce.orders SET updated_at = now()
    WHERE id = NEW.order_id AND merchant_id = NEW.merchant_id;

    IF NEW.verification_status = 'CONFIRMED'
       AND (TG_OP = 'INSERT'
            OR OLD.verification_status IS DISTINCT FROM 'CONFIRMED'
            OR OLD.escrow_amount IS DISTINCT FROM NEW.escrow_amount) THEN
        INSERT INTO inventory.outbox_events
            (id, merchant_id, aggregate_type, aggregate_id, event_type, event_version,
             correlation_id, payload, occurred_at, status, attempts, next_attempt_at)
        VALUES
            (gen_random_uuid(), NEW.merchant_id, 'Order', NEW.order_id, 'SettlementReceived', 1,
             gen_random_uuid(),
             jsonb_build_object(
                 'order_id', NEW.order_id,
                 'escrow_amount', NEW.escrow_amount,
                 'source_endpoint', NEW.source_endpoint),
             now(), 'PENDING', 0, now());
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS marketplace_fee_details_events_trg ON commerce.marketplace_fee_details;
CREATE TRIGGER marketplace_fee_details_events_trg
    AFTER INSERT OR UPDATE ON commerce.marketplace_fee_details
    FOR EACH ROW EXECUTE FUNCTION commerce.publish_settlement_change();

CREATE OR REPLACE FUNCTION procure.publish_cost_change()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    INSERT INTO inventory.outbox_events
        (id, merchant_id, aggregate_type, aggregate_id, event_type, event_version,
         correlation_id, payload, occurred_at, status, attempts, next_attempt_at)
    VALUES
        (gen_random_uuid(), NEW.merchant_id, 'Variant', NEW.variant_id, 'CostChanged', 1,
         gen_random_uuid(),
         jsonb_build_object(
             'variant_id', NEW.variant_id,
             'old_cost', NEW.old_cost,
             'new_cost', NEW.new_cost,
             'source', NEW.source,
             'reference_type', NEW.reference_type,
             'reference_id', NEW.reference_id),
         now(), 'PENDING', 0, now());
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS variant_cost_history_events_trg ON procure.variant_cost_history;
CREATE TRIGGER variant_cost_history_events_trg
    AFTER INSERT ON procure.variant_cost_history
    FOR EACH ROW
    WHEN (NEW.new_cost IS DISTINCT FROM NEW.old_cost)
    EXECUTE FUNCTION procure.publish_cost_change();
