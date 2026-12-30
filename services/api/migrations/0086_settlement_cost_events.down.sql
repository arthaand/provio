-- 0086_settlement_cost_events.down.sql
DROP TRIGGER IF EXISTS variant_cost_history_events_trg ON procure.variant_cost_history;
DROP FUNCTION IF EXISTS procure.publish_cost_change();
DROP TRIGGER IF EXISTS marketplace_fee_details_events_trg ON commerce.marketplace_fee_details;
DROP FUNCTION IF EXISTS commerce.publish_settlement_change();
