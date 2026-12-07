DROP INDEX IF EXISTS orders_merchant_updated_idx;
ALTER TABLE marketplace_fee_details
    DROP COLUMN IF EXISTS voucher_from_seller, DROP COLUMN IF EXISTS voucher_from_shopee, DROP COLUMN IF EXISTS coins,
    DROP COLUMN IF EXISTS buyer_paid_shipping_fee, DROP COLUMN IF EXISTS reverse_shipping_fee;
ALTER TABLE order_items DROP COLUMN IF EXISTS weight_grams;
ALTER TABLE orders
    DROP COLUMN IF EXISTS ship_by_at, DROP COLUMN IF EXISTS shipped_at, DROP COLUMN IF EXISTS cancelled_at,
    DROP COLUMN IF EXISTS status_updated_at, DROP COLUMN IF EXISTS shipping_carrier, DROP COLUMN IF EXISTS cancel_reason,
    DROP COLUMN IF EXISTS cancelled_by, DROP COLUMN IF EXISTS days_to_ship, DROP COLUMN IF EXISTS estimated_shipping_fee,
    DROP COLUMN IF EXISTS actual_shipping_fee, DROP COLUMN IF EXISTS weight_grams, DROP COLUMN IF EXISTS payment_method,
    DROP COLUMN IF EXISTS buyer_username;
