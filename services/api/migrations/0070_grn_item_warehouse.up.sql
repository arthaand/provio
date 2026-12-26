ALTER TABLE goods_receiving_items
    ADD COLUMN IF NOT EXISTS warehouse_id uuid,
    ADD COLUMN IF NOT EXISTS location_id uuid;
