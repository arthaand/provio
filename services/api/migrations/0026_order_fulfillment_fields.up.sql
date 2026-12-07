-- 0026: Unified Order Management keeps the fulfilment and settlement details that
-- PROViO Insight needs (SLA, processing time, couriers, cancellations, vouchers).
-- Filled by the Shopee order sync from get_order_detail and get_escrow_detail.
-- Idempotent: also applied at API startup.
ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS ship_by_at             timestamptz,
    ADD COLUMN IF NOT EXISTS shipped_at             timestamptz,
    ADD COLUMN IF NOT EXISTS cancelled_at           timestamptz,
    ADD COLUMN IF NOT EXISTS status_updated_at      timestamptz,
    ADD COLUMN IF NOT EXISTS shipping_carrier       varchar(120),
    ADD COLUMN IF NOT EXISTS cancel_reason          varchar(300),
    ADD COLUMN IF NOT EXISTS cancelled_by           varchar(40),
    ADD COLUMN IF NOT EXISTS days_to_ship           integer,
    ADD COLUMN IF NOT EXISTS estimated_shipping_fee numeric(18,2),
    ADD COLUMN IF NOT EXISTS actual_shipping_fee    numeric(18,2),
    ADD COLUMN IF NOT EXISTS weight_grams           integer,
    ADD COLUMN IF NOT EXISTS payment_method         varchar(80),
    ADD COLUMN IF NOT EXISTS buyer_username         varchar(140);

ALTER TABLE order_items
    ADD COLUMN IF NOT EXISTS weight_grams integer;

ALTER TABLE marketplace_fee_details
    ADD COLUMN IF NOT EXISTS voucher_from_seller     numeric(18,2),
    ADD COLUMN IF NOT EXISTS voucher_from_shopee     numeric(18,2),
    ADD COLUMN IF NOT EXISTS coins                   numeric(18,2),
    ADD COLUMN IF NOT EXISTS buyer_paid_shipping_fee numeric(18,2),
    ADD COLUMN IF NOT EXISTS reverse_shipping_fee    numeric(18,2);

CREATE INDEX IF NOT EXISTS orders_merchant_updated_idx ON orders (merchant_id, updated_at);
