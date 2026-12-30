-- 0088_read_model_events.up.sql
--
-- Domain events for the remaining facts the Insight read model follows, so
-- its scheduled batch becomes a fallback instead of the main path
-- (architecture review, domain events):
--
--   OrderChanged          an order's content changed without a status change
--                         (amounts, shipping, buyer, payment, items)
--   ProductChanged        a product or one of its variants was added, edited
--                         or removed (names, SKUs, category, prices, weight)
--   PurchaseCostChanged   a purchase order line's cost, or the PO's status or
--                         date, changed (the "last purchase cost" fallback HPP)
--
-- Status changes keep publishing OrderStatusChanged (0083), payouts
-- SettlementReceived and cost prices CostChanged (0086).
--
-- A transaction publishes one event per aggregate and type: an order import
-- that writes ten lines, or a catalog import that writes every variant of a
-- product, gives one event per order or product. Rewrites that change nothing
-- but updated_at publish nothing, so marketplace polling stays silent.
-- Nothing is published for a merchant being deleted (its cascade would
-- otherwise insert outbox rows that reference the deleted merchant).

CREATE INDEX IF NOT EXISTS outbox_events_pending_aggregate_idx
    ON inventory.outbox_events (aggregate_id) WHERE status = 'PENDING';

CREATE OR REPLACE FUNCTION inventory.publish_event_once(
    p_merchant uuid, p_aggregate_type text, p_aggregate_id uuid,
    p_event_type text, p_payload jsonb, p_same_as text[])
RETURNS void
LANGUAGE plpgsql
AS $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM identity.merchants WHERE id = p_merchant) THEN
        RETURN;
    END IF;
    -- Already published by this transaction (an event of one of p_same_as
    -- types for the same aggregate): its consumers will see every change.
    IF EXISTS (
        SELECT 1 FROM inventory.outbox_events e
        WHERE e.status = 'PENDING' AND e.aggregate_id = p_aggregate_id
          AND e.event_type = ANY (p_same_as)
          AND e.xmin = pg_current_xact_id()::xid) THEN
        RETURN;
    END IF;
    INSERT INTO inventory.outbox_events
        (id, merchant_id, aggregate_type, aggregate_id, event_type, event_version,
         correlation_id, payload, occurred_at, status, attempts, next_attempt_at)
    VALUES
        (gen_random_uuid(), p_merchant, p_aggregate_type, p_aggregate_id, p_event_type, 1,
         gen_random_uuid(), p_payload, now(), 'PENDING', 0, now());
END;
$$;

-- Orders: content changes; status changes are OrderStatusChanged. The PII
-- scrub (pii_scrubbed_at) updates the read model itself and publishes nothing.
CREATE OR REPLACE FUNCTION commerce.publish_order_change()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.order_status IS DISTINCT FROM OLD.order_status
       OR NEW.pii_scrubbed_at IS DISTINCT FROM OLD.pii_scrubbed_at
       OR (to_jsonb(NEW) - 'updated_at') = (to_jsonb(OLD) - 'updated_at') THEN
        RETURN NULL;
    END IF;
    PERFORM inventory.publish_event_once(NEW.merchant_id, 'Order', NEW.id, 'OrderChanged',
        jsonb_build_object('order_id', NEW.id, 'reason', 'order'),
        ARRAY['OrderChanged', 'OrderStatusChanged']);
    RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS orders_changed_events_trg ON commerce.orders;
CREATE TRIGGER orders_changed_events_trg
    AFTER UPDATE ON commerce.orders
    FOR EACH ROW EXECUTE FUNCTION commerce.publish_order_change();

-- Order lines: also move orders.updated_at, which is what Insight's
-- incremental load selects orders by (once per transaction).
CREATE OR REPLACE FUNCTION commerce.publish_order_items_change()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    v_order    uuid;
    v_merchant uuid;
BEGIN
    IF TG_OP = 'DELETE' THEN
        v_order := OLD.order_id; v_merchant := OLD.merchant_id;
    ELSE
        IF TG_OP = 'UPDATE' AND to_jsonb(NEW) = to_jsonb(OLD) THEN
            RETURN NULL;
        END IF;
        v_order := NEW.order_id; v_merchant := NEW.merchant_id;
    END IF;
    UPDATE commerce.orders SET updated_at = now()
    WHERE id = v_order AND merchant_id = v_merchant AND updated_at < now();
    PERFORM inventory.publish_event_once(v_merchant, 'Order', v_order, 'OrderChanged',
        jsonb_build_object('order_id', v_order, 'reason', 'items'),
        ARRAY['OrderChanged', 'OrderStatusChanged']);
    RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS order_items_changed_events_trg ON commerce.order_items;
CREATE TRIGGER order_items_changed_events_trg
    AFTER INSERT OR UPDATE OR DELETE ON commerce.order_items
    FOR EACH ROW EXECUTE FUNCTION commerce.publish_order_items_change();

-- Catalog: products and variants, one event per product.
CREATE OR REPLACE FUNCTION inventory.publish_product_change()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    v_product  uuid;
    v_merchant uuid;
BEGIN
    IF TG_OP = 'UPDATE' AND (to_jsonb(NEW) - 'updated_at') = (to_jsonb(OLD) - 'updated_at') THEN
        RETURN NULL;
    END IF;
    -- Separate statements per table: PL/pgSQL plans a statement when it first
    -- runs, so products never plans a reference to product_id.
    IF TG_TABLE_NAME = 'products' AND TG_OP = 'DELETE' THEN
        v_merchant := OLD.merchant_id; v_product := OLD.id;
    ELSIF TG_TABLE_NAME = 'products' THEN
        v_merchant := NEW.merchant_id; v_product := NEW.id;
    ELSIF TG_OP = 'DELETE' THEN
        v_merchant := OLD.merchant_id; v_product := OLD.product_id;
    ELSE
        v_merchant := NEW.merchant_id; v_product := NEW.product_id;
    END IF;
    PERFORM inventory.publish_event_once(v_merchant, 'Product', v_product, 'ProductChanged',
        jsonb_build_object('product_id', v_product, 'source', TG_TABLE_NAME, 'operation', TG_OP),
        ARRAY['ProductChanged']);
    RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS products_changed_events_trg ON inventory.products;
CREATE TRIGGER products_changed_events_trg
    AFTER INSERT OR UPDATE OR DELETE ON inventory.products
    FOR EACH ROW EXECUTE FUNCTION inventory.publish_product_change();

DROP TRIGGER IF EXISTS product_variants_changed_events_trg ON inventory.product_variants;
CREATE TRIGGER product_variants_changed_events_trg
    AFTER INSERT OR UPDATE OR DELETE ON inventory.product_variants
    FOR EACH ROW EXECUTE FUNCTION inventory.publish_product_change();

-- Purchase costs: one event per purchase order.
CREATE OR REPLACE FUNCTION procure.publish_purchase_cost_change()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    v_po       uuid;
    v_merchant uuid;
BEGIN
    IF TG_TABLE_NAME = 'purchase_orders' THEN
        IF NEW.status IS NOT DISTINCT FROM OLD.status AND NEW.order_date IS NOT DISTINCT FROM OLD.order_date THEN
            RETURN NULL;
        END IF;
        v_po := NEW.id; v_merchant := NEW.merchant_id;
    ELSIF TG_OP = 'DELETE' THEN
        v_po := OLD.po_id; v_merchant := OLD.merchant_id;
    ELSE
        IF TG_OP = 'UPDATE' AND NEW.unit_cost IS NOT DISTINCT FROM OLD.unit_cost
           AND NEW.variant_id IS NOT DISTINCT FROM OLD.variant_id THEN
            RETURN NULL;
        END IF;
        v_po := NEW.po_id; v_merchant := NEW.merchant_id;
    END IF;
    PERFORM inventory.publish_event_once(v_merchant, 'PurchaseOrder', v_po, 'PurchaseCostChanged',
        jsonb_build_object('po_id', v_po, 'source', TG_TABLE_NAME, 'operation', TG_OP),
        ARRAY['PurchaseCostChanged']);
    RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS purchase_order_items_cost_events_trg ON procure.purchase_order_items;
CREATE TRIGGER purchase_order_items_cost_events_trg
    AFTER INSERT OR UPDATE OR DELETE ON procure.purchase_order_items
    FOR EACH ROW EXECUTE FUNCTION procure.publish_purchase_cost_change();

DROP TRIGGER IF EXISTS purchase_orders_cost_events_trg ON procure.purchase_orders;
CREATE TRIGGER purchase_orders_cost_events_trg
    AFTER UPDATE ON procure.purchase_orders
    FOR EACH ROW EXECUTE FUNCTION procure.publish_purchase_cost_change();
