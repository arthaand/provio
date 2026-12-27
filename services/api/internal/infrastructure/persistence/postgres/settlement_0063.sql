-- "Biaya Program Hemat Biaya Kirim": a fixed amount per order, charged some days after
-- it was placed. NULL: not asked yet; the worker asks Shopee again for those orders.
ALTER TABLE inventory.marketplace_fee_details ADD COLUMN IF NOT EXISTS shipping_program_fee numeric(15,2);
-- 0062 marked orders as tried today; this is a new question.
UPDATE inventory.marketplace_fee_details SET itemise_tried_at = NULL WHERE itemise_tried_at IS NOT NULL;
DROP INDEX IF EXISTS inventory.marketplace_fee_details_unitemised_idx;
CREATE INDEX IF NOT EXISTS marketplace_fee_details_unasked_idx ON inventory.marketplace_fee_details (merchant_id) WHERE shipping_program_fee IS NULL;
