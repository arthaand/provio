-- 0087_listing_mapped_event.down.sql
DROP TRIGGER IF EXISTS channel_product_mappings_listing_mapped_trg ON inventory.channel_product_mappings;
DROP FUNCTION IF EXISTS inventory.publish_listing_mapped();
