DROP INDEX IF EXISTS sentrix.marketplace_fee_details_unitemised_idx;
UPDATE sentrix.marketplace_fee_details SET other_charges = 0 WHERE processing_fee IS NOT NULL;
ALTER TABLE sentrix.marketplace_fee_details
    DROP COLUMN IF EXISTS processing_fee, DROP COLUMN IF EXISTS tax_withheld, DROP COLUMN IF EXISTS affiliate_fee,
    DROP COLUMN IF EXISTS ads_topup_fee, DROP COLUMN IF EXISTS itemise_tried_at;
ALTER TABLE sentrix.marketplace_fee_details ADD CONSTRAINT marketplace_fee_details_other_charges_check CHECK (other_charges >= 0);
