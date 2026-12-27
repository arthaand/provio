-- What Shopee deducts besides commission, service and transaction fees. NULL in
-- processing_fee: not itemised yet; the worker asks Shopee again for those orders.
ALTER TABLE inventory.marketplace_fee_details
    ADD COLUMN IF NOT EXISTS processing_fee numeric(15,2),
    ADD COLUMN IF NOT EXISTS tax_withheld   numeric(15,2),
    ADD COLUMN IF NOT EXISTS affiliate_fee  numeric(15,2),
    ADD COLUMN IF NOT EXISTS ads_topup_fee  numeric(15,2), -- to the ads balance; not a cost
    ADD COLUMN IF NOT EXISTS itemise_tried_at timestamptz;
-- other_charges balances the order to its payout and is negative when Shopee compensates.
ALTER TABLE inventory.marketplace_fee_details DROP CONSTRAINT IF EXISTS marketplace_fee_details_other_charges_check;
CREATE INDEX IF NOT EXISTS marketplace_fee_details_unitemised_idx ON inventory.marketplace_fee_details (merchant_id) WHERE processing_fee IS NULL;
