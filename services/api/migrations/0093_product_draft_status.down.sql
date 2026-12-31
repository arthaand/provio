UPDATE inventory.products SET status = 'INACTIVE' WHERE status = 'DRAFT';
ALTER TABLE inventory.products DROP CONSTRAINT IF EXISTS products_status_check;
ALTER TABLE inventory.products ADD CONSTRAINT products_status_check
    CHECK (status IN ('ACTIVE', 'INACTIVE', 'ARCHIVED'));
