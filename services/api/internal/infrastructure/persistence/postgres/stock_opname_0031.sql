-- 0031: working stock opname (cycle count / full count) on the tables of 0011.
-- The variance of an item is measured against on_hand at the moment the item
-- was counted (system_qty_at_count), so orders shipped while the warehouse is
-- counting do not show up as false differences. Approval posts the variance as
-- STOCK_COUNT_ADJUSTMENT through the Inventory Engine.
ALTER TABLE inventory.stock_opnames
    ADD COLUMN IF NOT EXISTS category_filter varchar(200),
    ADD COLUMN IF NOT EXISTS blind_count     boolean      NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS notes           varchar(500),
    ADD COLUMN IF NOT EXISTS submitted_at    timestamptz,
    ADD COLUMN IF NOT EXISTS submitted_by    uuid REFERENCES identity.users (id),
    ADD COLUMN IF NOT EXISTS decision_note   varchar(500),
    ADD COLUMN IF NOT EXISTS cancelled_at    timestamptz,
    ADD COLUMN IF NOT EXISTS updated_at      timestamptz  NOT NULL DEFAULT now();

ALTER TABLE inventory.stock_opname_items
    ADD COLUMN IF NOT EXISTS system_qty_at_count integer,
    ADD COLUMN IF NOT EXISTS note                varchar(300),
    ADD COLUMN IF NOT EXISTS adjusted_qty        integer,
    ADD COLUMN IF NOT EXISTS adjustment_entry_id uuid;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'inventory' AND table_name = 'stock_opname_items' AND column_name = 'variance_qty'
          AND generation_expression LIKE '%system_qty_at_count%') THEN
        ALTER TABLE inventory.stock_opname_items DROP COLUMN IF EXISTS variance_qty;
        ALTER TABLE inventory.stock_opname_items ADD COLUMN variance_qty integer
            GENERATED ALWAYS AS (counted_qty - COALESCE(system_qty_at_count, system_qty)) STORED;
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS stock_opname_items_variant_uq ON inventory.stock_opname_items (opname_id, variant_id);
CREATE INDEX IF NOT EXISTS stock_opname_items_last_count_idx ON inventory.stock_opname_items (merchant_id, variant_id, counted_at DESC);
CREATE INDEX IF NOT EXISTS stock_opnames_status_idx ON inventory.stock_opnames (merchant_id, status, started_at DESC);
