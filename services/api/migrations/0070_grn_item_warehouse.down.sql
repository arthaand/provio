ALTER TABLE goods_receiving_items
    DROP COLUMN IF EXISTS location_id,
    DROP COLUMN IF EXISTS warehouse_id;
