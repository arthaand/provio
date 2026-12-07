-- Seller-chosen channel account display names survive OAuth reconnects.
ALTER TABLE channel_accounts ADD COLUMN IF NOT EXISTS name_locked boolean NOT NULL DEFAULT false;
