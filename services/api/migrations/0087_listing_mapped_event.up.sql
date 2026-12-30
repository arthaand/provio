-- 0087_listing_mapped_event.up.sql
--
-- Domain event ListingMapped (architecture review, domain events): a channel
-- listing starts to follow a PROViO variant. Published in the same
-- transaction as the mapping, whoever writes it (catalog import, Loopa
-- import, manual SKU mapping, outbound product creation).
--
-- Only a transition publishes: a new ACTIVE + sync_enabled mapping, a mapping
-- moved to another variant, or one that becomes ACTIVE or sync_enabled again.
-- Catalog pulls rewrite every mapping on each run; those rewrites publish
-- nothing. The consumer merges the events per merchant (one stock push job
-- per merchant per relay pass), so an import of thousands of listings does not
-- become thousands of jobs.

CREATE OR REPLACE FUNCTION inventory.publish_listing_mapped()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.mapping_status <> 'ACTIVE' OR NOT NEW.sync_enabled THEN
        RETURN NEW;
    END IF;
    IF TG_OP = 'UPDATE'
       AND OLD.variant_id IS NOT DISTINCT FROM NEW.variant_id
       AND OLD.mapping_status = 'ACTIVE'
       AND OLD.sync_enabled THEN
        RETURN NEW;
    END IF;

    INSERT INTO inventory.outbox_events
        (id, merchant_id, aggregate_type, aggregate_id, event_type, event_version,
         correlation_id, payload, occurred_at, status, attempts, next_attempt_at)
    VALUES
        (gen_random_uuid(), NEW.merchant_id, 'ChannelListing', NEW.id, 'ListingMapped', 1,
         gen_random_uuid(),
         jsonb_build_object(
             'mapping_id', NEW.id,
             'variant_id', NEW.variant_id,
             'channel_account_id', NEW.channel_account_id,
             'external_product_id', NEW.external_product_id,
             'external_variant_id', NEW.external_variant_id),
         now(), 'PENDING', 0, now());
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS channel_product_mappings_listing_mapped_trg ON inventory.channel_product_mappings;
CREATE TRIGGER channel_product_mappings_listing_mapped_trg
    AFTER INSERT OR UPDATE OF variant_id, mapping_status, sync_enabled
    ON inventory.channel_product_mappings
    FOR EACH ROW EXECUTE FUNCTION inventory.publish_listing_mapped();
