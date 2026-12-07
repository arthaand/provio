DROP INDEX IF EXISTS stock_opnames_status_idx;
DROP INDEX IF EXISTS stock_opname_items_last_count_idx;
DROP INDEX IF EXISTS stock_opname_items_variant_uq;
ALTER TABLE stock_opname_items DROP COLUMN IF EXISTS variance_qty;
ALTER TABLE stock_opname_items ADD COLUMN variance_qty integer GENERATED ALWAYS AS (counted_qty - system_qty) STORED;
ALTER TABLE stock_opname_items
    DROP COLUMN IF EXISTS adjustment_entry_id, DROP COLUMN IF EXISTS adjusted_qty,
    DROP COLUMN IF EXISTS note, DROP COLUMN IF EXISTS system_qty_at_count;
ALTER TABLE stock_opnames
    DROP COLUMN IF EXISTS updated_at, DROP COLUMN IF EXISTS cancelled_at, DROP COLUMN IF EXISTS decision_note,
    DROP COLUMN IF EXISTS submitted_by, DROP COLUMN IF EXISTS submitted_at, DROP COLUMN IF EXISTS notes,
    DROP COLUMN IF EXISTS blind_count, DROP COLUMN IF EXISTS category_filter;
