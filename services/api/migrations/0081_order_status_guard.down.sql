-- 0081_order_status_guard.down.sql
DROP TRIGGER IF EXISTS orders_status_history_trg ON commerce.orders;
DROP FUNCTION IF EXISTS commerce.record_order_status_change();
DROP FUNCTION IF EXISTS commerce.order_transition_allowed(text, text);
DROP INDEX IF EXISTS commerce.order_status_histories_rejected_idx;
DROP INDEX IF EXISTS commerce.order_status_histories_order_idx;
ALTER TABLE commerce.order_status_histories DROP COLUMN IF EXISTS transition_allowed;
ALTER TABLE commerce.orders DROP COLUMN IF EXISTS external_update_time;
