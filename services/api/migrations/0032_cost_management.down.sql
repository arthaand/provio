DROP INDEX IF EXISTS goods_receiving_items_variant_idx;
ALTER TABLE goods_receiving_items DROP COLUMN IF EXISTS landed_unit_cost;
ALTER TABLE product_variants DROP COLUMN IF EXISTS cost_updated_at, DROP COLUMN IF EXISTS cost_source;
DROP TABLE IF EXISTS variant_cost_history;
DROP TABLE IF EXISTS cost_settings;
