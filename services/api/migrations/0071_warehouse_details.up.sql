ALTER TABLE warehouses
    ADD COLUMN IF NOT EXISTS warehouse_type varchar(30)  NOT NULL DEFAULT 'FULFILLMENT',
    ADD COLUMN IF NOT EXISTS city           varchar(120) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS address        varchar(500) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS manager_name   varchar(120) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS staff_count    integer      NOT NULL DEFAULT 0 CHECK (staff_count >= 0),
    ADD COLUMN IF NOT EXISTS capacity_units integer      NOT NULL DEFAULT 0 CHECK (capacity_units >= 0);
