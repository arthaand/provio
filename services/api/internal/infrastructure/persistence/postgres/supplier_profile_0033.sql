-- 0033: supplier profile. Contact details become optional; website, the
-- products a supplier sells (name, category, links) and the "Cash Lunas"
-- (CASH, paid in full) payment term are added.
-- Applied at every API start: each ALTER only runs when still needed, so a
-- start never locks the suppliers table for nothing.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema = 'procure' AND table_name = 'suppliers' AND column_name = 'contact_person' AND is_nullable = 'NO') THEN
        ALTER TABLE procure.suppliers
            ALTER COLUMN contact_person DROP NOT NULL,
            ALTER COLUMN phone DROP NOT NULL,
            ALTER COLUMN email DROP NOT NULL,
            ALTER COLUMN address DROP NOT NULL;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = 'procure' AND table_name = 'suppliers' AND column_name = 'website') THEN
        ALTER TABLE procure.suppliers
            ADD COLUMN website          varchar(300),
            ADD COLUMN product_name     varchar(300),
            ADD COLUMN product_category varchar(200),
            ADD COLUMN product_links    jsonb NOT NULL DEFAULT '[]'::jsonb;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint
                   WHERE conname = 'suppliers_payment_terms_check' AND pg_get_constraintdef(oid) LIKE '%CASH%') THEN
        ALTER TABLE procure.suppliers DROP CONSTRAINT IF EXISTS suppliers_payment_terms_check;
        ALTER TABLE procure.suppliers ADD CONSTRAINT suppliers_payment_terms_check
            CHECK (payment_terms IN ('CASH', 'COD', 'CBD', 'NET_7', 'NET_14', 'NET_30', 'NET_45', 'NET_60'));
    END IF;
END $$;
