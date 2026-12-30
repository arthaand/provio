-- 0080_canonical_tiktok_channel.up.sql
-- One channel code for TikTok Shop: TIKTOK_SHOP. Two rows ("TIKTOK" and
-- "TIKTOK_SHOP") existed in sales_channels and integration_providers; accounts
-- were created under TIKTOK_SHOP while SyncHub settings, dashboards and push
-- routing used TIKTOK, so TikTok accounts never showed up or got stock pushes.
-- References are moved to the TIKTOK_SHOP rows and the TIKTOK rows disabled
-- (deleted later, once nothing reads them).

INSERT INTO commerce.sales_channels (id, code, name, category, rate_limit_per_min, status)
SELECT gen_random_uuid(), 'TIKTOK_SHOP', 'TikTok Shop', 'MARKETPLACE', 600, 'ACTIVE'
WHERE NOT EXISTS (SELECT 1 FROM commerce.sales_channels WHERE code = 'TIKTOK_SHOP');

INSERT INTO commerce.integration_providers (id, code, name, status)
SELECT gen_random_uuid(), 'TIKTOK_SHOP', 'TikTok Shop Partner Center', 'ACTIVE'
WHERE NOT EXISTS (SELECT 1 FROM commerce.integration_providers WHERE code = 'TIKTOK_SHOP');

DO $$
DECLARE
    old_sc uuid;
    new_sc uuid;
    old_pv uuid;
    new_pv uuid;
BEGIN
    SELECT id INTO old_sc FROM commerce.sales_channels WHERE code = 'TIKTOK';
    SELECT id INTO new_sc FROM commerce.sales_channels WHERE code = 'TIKTOK_SHOP';
    IF old_sc IS NOT NULL THEN
        UPDATE commerce.channel_accounts       SET sales_channel_id = new_sc WHERE sales_channel_id = old_sc;
        UPDATE commerce.orders                 SET sales_channel_id = new_sc WHERE sales_channel_id = old_sc;
        UPDATE commerce.marketplace_fee_details SET sales_channel_id = new_sc WHERE sales_channel_id = old_sc;
        UPDATE commerce.sales_channels SET status = 'DISABLED' WHERE id = old_sc;
    END IF;

    SELECT id INTO old_pv FROM commerce.integration_providers WHERE code = 'TIKTOK';
    SELECT id INTO new_pv FROM commerce.integration_providers WHERE code = 'TIKTOK_SHOP';
    IF old_pv IS NOT NULL THEN
        UPDATE inventory.inventory_channels SET provider_id = new_pv WHERE provider_id = old_pv;
        -- integrations/integration_stores carry provider_id inside a composite
        -- key; they are left alone if any exist (none are created under TIKTOK:
        -- the OAuth flow always picks TIKTOK_SHOP) and reported instead.
        IF EXISTS (SELECT 1 FROM commerce.integrations WHERE provider_id = old_pv) THEN
            RAISE NOTICE 'integrations still reference provider TIKTOK; left active for manual merge';
        ELSE
            UPDATE commerce.integration_providers SET status = 'DISABLED' WHERE id = old_pv;
        END IF;
    END IF;
END $$;

-- SyncHub settings and field mappings: keep an existing TIKTOK_SHOP row,
-- otherwise rename the TIKTOK one.
UPDATE inventory.sync_settings s
SET channel_code = 'TIKTOK_SHOP'
WHERE s.channel_code = 'TIKTOK'
  AND NOT EXISTS (SELECT 1 FROM inventory.sync_settings t
                  WHERE t.merchant_id = s.merchant_id AND t.channel_code = 'TIKTOK_SHOP');
DELETE FROM inventory.sync_settings WHERE channel_code = 'TIKTOK';

UPDATE inventory.sync_field_mappings f
SET channel_code = 'TIKTOK_SHOP'
WHERE f.channel_code = 'TIKTOK'
  AND NOT EXISTS (SELECT 1 FROM inventory.sync_field_mappings t
                  WHERE t.merchant_id = f.merchant_id AND t.channel_code = 'TIKTOK_SHOP'
                    AND t.provio_field = f.provio_field);
DELETE FROM inventory.sync_field_mappings WHERE channel_code = 'TIKTOK';

UPDATE inventory.inventory_channels SET channel_code = 'TIKTOK_SHOP' WHERE channel_code = 'TIKTOK';
