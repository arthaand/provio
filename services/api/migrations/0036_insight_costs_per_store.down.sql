DROP INDEX IF EXISTS insight_costs_store_idx;
ALTER TABLE insight.costs DROP CONSTRAINT IF EXISTS insight_costs_seller_store_fk;
ALTER TABLE insight.costs DROP COLUMN IF EXISTS seller_store_id;
