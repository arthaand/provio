-- 0080_canonical_tiktok_channel.down.sql
-- Re-enables the TIKTOK rows. References stay on TIKTOK_SHOP: older code
-- already accepted both codes for accounts and orders.
UPDATE commerce.sales_channels       SET status = 'ACTIVE' WHERE code = 'TIKTOK';
UPDATE commerce.integration_providers SET status = 'ACTIVE' WHERE code = 'TIKTOK';
UPDATE inventory.sync_settings       SET channel_code = 'TIKTOK' WHERE channel_code = 'TIKTOK_SHOP';
UPDATE inventory.sync_field_mappings SET channel_code = 'TIKTOK' WHERE channel_code = 'TIKTOK_SHOP';
