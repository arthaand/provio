ALTER TABLE insight.costs
    ADD COLUMN IF NOT EXISTS seller_store_id uuid NULL;

DO $$ BEGIN
    ALTER TABLE insight.costs
        ADD CONSTRAINT insight_costs_seller_store_fk
        FOREIGN KEY (seller_store_id, merchant_id)
        REFERENCES seller_stores (id, seller_id) ON DELETE CASCADE;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE INDEX IF NOT EXISTS insight_costs_store_idx
    ON insight.costs (merchant_id, seller_store_id);
