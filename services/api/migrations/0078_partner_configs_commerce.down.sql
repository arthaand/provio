-- 0078_partner_configs_commerce.down.sql
-- Code before 0078 reads these tables unqualified with search_path starting at
-- schema inventory, so rolling back restores copies there. The commerce tables
-- and their rows are kept, so nothing is lost.
CREATE TABLE IF NOT EXISTS inventory.tiktok_partner_configs
    (LIKE commerce.tiktok_partner_configs INCLUDING ALL);
INSERT INTO inventory.tiktok_partner_configs SELECT * FROM commerce.tiktok_partner_configs
ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS inventory.shopify_partner_configs
    (LIKE commerce.shopify_partner_configs INCLUDING ALL);
INSERT INTO inventory.shopify_partner_configs SELECT * FROM commerce.shopify_partner_configs
ON CONFLICT DO NOTHING;
