-- 0032: HPP (unit cost) management in PROViO Procure.
-- product_variants.cost_price stays the single HPP used by PROViO Insight,
-- stock opname and margins; this adds how it is determined and its history.
--
-- The API applies this file at every start, so each ALTER only runs when
-- something is missing: an ALTER TABLE takes an exclusive lock even when it
-- changes nothing, and would block (or deadlock with) live traffic.
CREATE TABLE IF NOT EXISTS procure.cost_settings (
    merchant_id      uuid        PRIMARY KEY REFERENCES identity.merchants (id) ON DELETE CASCADE,
    method           varchar(20) NOT NULL DEFAULT 'AVERAGE' CHECK (method IN ('AVERAGE', 'LAST_PURCHASE', 'MANUAL')),
    include_tax      boolean     NOT NULL DEFAULT true,
    include_shipping boolean     NOT NULL DEFAULT true,
    updated_by       uuid REFERENCES identity.users (id) ON DELETE SET NULL,
    updated_at       timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS procure.variant_cost_history (
    id                 uuid          PRIMARY KEY,
    merchant_id        uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    variant_id         uuid          NOT NULL REFERENCES inventory.product_variants (id) ON DELETE CASCADE,
    old_cost           numeric(15,2) NOT NULL,
    new_cost           numeric(15,2) NOT NULL,
    source             varchar(20)   NOT NULL
                       CHECK (source IN ('MANUAL', 'IMPORT', 'GRN_AVERAGE', 'GRN_LAST', 'LAST_PURCHASE')),
    reference_type     varchar(40),
    reference_id       varchar(100),
    qty                integer,
    unit_purchase_cost numeric(15,2),
    stock_before       integer,
    note               varchar(500),
    actor_id           uuid REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at         timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS variant_cost_history_time_idx ON procure.variant_cost_history (merchant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS variant_cost_history_variant_idx ON procure.variant_cost_history (merchant_id, variant_id, created_at DESC);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = 'inventory' AND table_name = 'product_variants' AND column_name = 'cost_source') THEN
        ALTER TABLE inventory.product_variants ADD COLUMN cost_source varchar(20);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = 'inventory' AND table_name = 'product_variants' AND column_name = 'cost_updated_at') THEN
        ALTER TABLE inventory.product_variants ADD COLUMN cost_updated_at timestamptz;
    END IF;
    -- Landed unit cost of each receipt line (unit price ± allocated PO
    -- discount, tax and shipping): the "last purchase cost" of a SKU.
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = 'procure' AND table_name = 'goods_receiving_items' AND column_name = 'landed_unit_cost') THEN
        ALTER TABLE procure.goods_receiving_items ADD COLUMN landed_unit_cost numeric(15,2);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_indexes WHERE schemaname = 'procure' AND indexname = 'goods_receiving_items_variant_idx') THEN
        CREATE INDEX goods_receiving_items_variant_idx ON procure.goods_receiving_items (merchant_id, variant_id);
    END IF;
    -- History outlives users: deleting a user keeps the rows, without the actor
    -- (tables created before this rule had a plain foreign key).
    IF EXISTS (SELECT 1 FROM pg_constraint
               WHERE conname = 'variant_cost_history_actor_id_fkey' AND confdeltype <> 'n') THEN
        ALTER TABLE procure.variant_cost_history DROP CONSTRAINT variant_cost_history_actor_id_fkey;
        ALTER TABLE procure.variant_cost_history ADD CONSTRAINT variant_cost_history_actor_id_fkey
            FOREIGN KEY (actor_id) REFERENCES identity.users (id) ON DELETE SET NULL;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_constraint
               WHERE conname = 'cost_settings_updated_by_fkey' AND confdeltype <> 'n') THEN
        ALTER TABLE procure.cost_settings DROP CONSTRAINT cost_settings_updated_by_fkey;
        ALTER TABLE procure.cost_settings ADD CONSTRAINT cost_settings_updated_by_fkey
            FOREIGN KEY (updated_by) REFERENCES identity.users (id) ON DELETE SET NULL;
    END IF;
END $$;
