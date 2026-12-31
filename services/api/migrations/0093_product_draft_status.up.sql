-- 0093_product_draft_status.up.sql
-- A product saved as DRAFT is kept in PROViO only: it is not posted to any
-- marketplace until it is made ACTIVE or INACTIVE.
ALTER TABLE inventory.products DROP CONSTRAINT IF EXISTS products_status_check;
ALTER TABLE inventory.products ADD CONSTRAINT products_status_check
    CHECK (status IN ('DRAFT', 'ACTIVE', 'INACTIVE', 'ARCHIVED'));
