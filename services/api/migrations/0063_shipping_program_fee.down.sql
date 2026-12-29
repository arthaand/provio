DROP INDEX IF EXISTS PROVIO.marketplace_fee_details_unasked_idx;
ALTER TABLE PROVIO.marketplace_fee_details DROP COLUMN IF EXISTS shipping_program_fee;
CREATE INDEX IF NOT EXISTS marketplace_fee_details_unitemised_idx ON PROVIO.marketplace_fee_details (merchant_id) WHERE processing_fee IS NULL;
