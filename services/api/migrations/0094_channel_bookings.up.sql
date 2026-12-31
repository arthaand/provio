-- 0094_channel_bookings.up.sql
-- Shopee bookings ("Pesanan Kilat"): stock reserved and shipped ahead to a
-- Shopee hub under a booking_sn, before the buyer's order exists. Shopee later
-- matches a booking to an order (order_sn). Synced from v2.order.get_booking_list
-- and get_booking_detail; raw keeps everything Shopee sent.
CREATE TABLE IF NOT EXISTS commerce.channel_bookings (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    merchant_id        uuid         NOT NULL,
    seller_store_id    uuid         NULL,
    channel_account_id uuid         NOT NULL,
    booking_sn         varchar(64)  NOT NULL,
    order_sn           varchar(64)  NOT NULL DEFAULT '',
    booking_status     varchar(40)  NOT NULL DEFAULT '',
    match_status       varchar(40)  NOT NULL DEFAULT '',
    shipping_carrier   varchar(120) NOT NULL DEFAULT '',
    fulfillment_flag   varchar(60)  NOT NULL DEFAULT '',
    hub_name           varchar(255) NOT NULL DEFAULT '', -- recipient: the Shopee hub
    hub_city           varchar(120) NOT NULL DEFAULT '',
    items              jsonb        NOT NULL DEFAULT '[]'::jsonb,
    total_qty          integer      NOT NULL DEFAULT 0,
    ship_by_at         timestamptz  NULL,
    pickup_done_at     timestamptz  NULL,
    booked_at          timestamptz  NULL, -- Shopee create_time
    shopee_updated_at  timestamptz  NULL, -- Shopee update_time
    raw                jsonb        NOT NULL DEFAULT '{}'::jsonb,
    synced_at          timestamptz  NOT NULL DEFAULT now(),
    UNIQUE (channel_account_id, booking_sn)
);

CREATE INDEX IF NOT EXISTS channel_bookings_merchant_status_idx
    ON commerce.channel_bookings (merchant_id, booking_status, booked_at DESC);
