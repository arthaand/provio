-- 0076_generalize_insight_ads_tables.down.sql
DO $$
DECLARE
    pair text[];
    pairs text[][] := ARRAY[
        ARRAY['ads_daily', 'shopee_ads_daily'],
        ARRAY['ads_campaigns', 'shopee_ads_campaigns'],
        ARRAY['ads_campaign_daily', 'shopee_ads_campaign_daily'],
        ARRAY['ads_campaign_settings_daily', 'shopee_ads_campaign_settings_daily'],
        ARRAY['ads_hourly', 'shopee_ads_hourly'],
        ARRAY['ads_campaign_hourly', 'shopee_ads_campaign_hourly'],
        ARRAY['ads_hourly_days', 'shopee_ads_hourly_days'],
        ARRAY['ads_sync', 'shopee_ads_sync']
    ];
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended('schema:insight_ads', 0));

    FOREACH pair SLICE 1 IN ARRAY pairs LOOP
        IF to_regclass('insight.' || pair[1]) IS NOT NULL
           AND to_regclass('insight.' || pair[2]) IS NULL THEN
            EXECUTE format('ALTER TABLE insight.%I RENAME TO %I', pair[1], pair[2]);
        END IF;
    END LOOP;

    IF to_regclass('insight.ads_campaign_daily_date_idx') IS NOT NULL
       AND to_regclass('insight.shopee_ads_campaign_daily_date_idx') IS NULL THEN
        ALTER INDEX insight.ads_campaign_daily_date_idx RENAME TO shopee_ads_campaign_daily_date_idx;
    END IF;
END $$;
