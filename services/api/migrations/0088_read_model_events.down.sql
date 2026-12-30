-- 0088_read_model_events.down.sql
DROP TRIGGER IF EXISTS purchase_orders_cost_events_trg ON procure.purchase_orders;
DROP TRIGGER IF EXISTS purchase_order_items_cost_events_trg ON procure.purchase_order_items;
DROP FUNCTION IF EXISTS procure.publish_purchase_cost_change();
DROP TRIGGER IF EXISTS product_variants_changed_events_trg ON inventory.product_variants;
DROP TRIGGER IF EXISTS products_changed_events_trg ON inventory.products;
DROP FUNCTION IF EXISTS inventory.publish_product_change();
DROP TRIGGER IF EXISTS order_items_changed_events_trg ON commerce.order_items;
DROP FUNCTION IF EXISTS commerce.publish_order_items_change();
DROP TRIGGER IF EXISTS orders_changed_events_trg ON commerce.orders;
DROP FUNCTION IF EXISTS commerce.publish_order_change();
DROP FUNCTION IF EXISTS inventory.publish_event_once(uuid, text, uuid, text, jsonb, text[]);
DROP INDEX IF EXISTS inventory.outbox_events_pending_aggregate_idx;
