ALTER TABLE warehouses
    DROP COLUMN IF EXISTS capacity_units,
    DROP COLUMN IF EXISTS staff_count,
    DROP COLUMN IF EXISTS manager_name,
    DROP COLUMN IF EXISTS address,
    DROP COLUMN IF EXISTS city,
    DROP COLUMN IF EXISTS warehouse_type;
