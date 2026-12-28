-- 0076_generalize_insight_ads_tables.up.sql
-- Generalizes marketplace-specific ads table names in schema "insight" from
-- insight.shopee_ads_* to channel-agnostic insight.ads_* tables with channel_code.

CREATE SCHEMA IF NOT EXISTS insight;

DO $$
DECLARE
    pair text[];
    pairs text[][] := ARRAY[
        ARRAY['shopee_ads_daily', 'ads_daily'],
        ARRAY['shopee_ads_campaigns', 'ads_campaigns'],
        ARRAY['shopee_ads_campaign_daily', 'ads_campaign_daily'],
        ARRAY['shopee_ads_campaign_settings_daily', 'ads_campaign_settings_daily'],
        ARRAY['shopee_ads_hourly', 'ads_hourly'],
        ARRAY['shopee_ads_campaign_hourly', 'ads_campaign_hourly'],
        ARRAY['shopee_ads_hourly_days', 'ads_hourly_days'],
        ARRAY['shopee_ads_sync', 'ads_sync']
    ];
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended('schema:insight_ads', 0));

    FOREACH pair SLICE 1 IN ARRAY pairs LOOP
        IF to_regclass('insight.' || pair[1]) IS NOT NULL
           AND to_regclass('insight.' || pair[2]) IS NULL THEN
            EXECUTE format('ALTER TABLE insight.%I RENAME TO %I', pair[1], pair[2]);
        END IF;
    END LOOP;

    IF to_regclass('insight.shopee_ads_campaign_daily_date_idx') IS NOT NULL
       AND to_regclass('insight.ads_campaign_daily_date_idx') IS NULL THEN
        ALTER INDEX insight.shopee_ads_campaign_daily_date_idx RENAME TO ads_campaign_daily_date_idx;
    END IF;
END $$;

DO $$
DECLARE
    tbl text;
BEGIN
    FOREACH tbl IN ARRAY ARRAY[
        'ads_daily',
        'ads_campaigns',
        'ads_campaign_daily',
        'ads_campaign_settings_daily',
        'ads_hourly',
        'ads_campaign_hourly',
        'ads_hourly_days',
        'ads_sync'
    ] LOOP
        IF to_regclass('insight.' || tbl) IS NOT NULL THEN
            IF NOT EXISTS (
                SELECT 1 FROM information_schema.columns
                WHERE table_schema = 'insight' AND table_name = tbl AND column_name = 'channel_code'
            ) THEN
                EXECUTE format(
                    'ALTER TABLE insight.%I ADD COLUMN channel_code varchar(40) NOT NULL DEFAULT ''SHOPEE''',
                    tbl
                );
            END IF;
        END IF;
    END LOOP;
END $$;

DO $$
BEGIN
    IF to_regclass('insight.ads_campaign_daily') IS NOT NULL
       AND to_regclass('insight.ads_campaigns') IS NOT NULL THEN
        IF EXISTS (
            SELECT 1 FROM information_schema.tables
            WHERE table_schema = 'insight' AND table_name = 'ads_performance' AND table_type = 'BASE TABLE'
        ) THEN
            DROP TABLE insight.ads_performance;
        END IF;

        CREATE OR REPLACE FUNCTION insight.ads_performance_between(p_from date, p_to date)
        RETURNS TABLE (
            id bigint, merchant_id uuid, urutan int4, nama_iklan text, status varchar, kode_produk varchar,
            mode_bidding text, penempatan_iklan text, tanggal_mulai timestamp, tanggal_selesai varchar,
            dilihat bigint, jumlah_klik bigint, persentase_klik numeric, konversi int4, konversi_langsung int4,
            tingkat_konversi numeric, tingkat_konversi_langsung numeric, biaya_per_konversi numeric,
            biaya_per_konversi_langsung numeric, produk_terjual int4, terjual_langsung int4,
            omzet_penjualan numeric, penjualan_langsung numeric, biaya numeric, efektivitas_iklan numeric,
            efektivitas_langsung numeric, acos numeric, acos_langsung numeric, voucher_amount numeric,
            vouchered_sales numeric, created_at timestamp)
        LANGUAGE sql STABLE AS $f$
        WITH agg AS (
            SELECT d.merchant_id, d.channel_account_id, d.campaign_id,
                   MIN(d.date) AS first_date, MAX(d.date) AS last_date,
                   SUM(d.impressions)::bigint AS views, SUM(d.clicks)::bigint AS clicks,
                   SUM(d.broad_orders)::int AS orders, SUM(d.broad_items_sold)::int AS items,
                   SUM(d.broad_gmv)::numeric(20,2) AS gmv, SUM(d.expense)::numeric(20,2) AS spend
            FROM insight.ads_campaign_daily d
            WHERE d.date >= p_from AND d.date <= p_to
            GROUP BY d.merchant_id, d.channel_account_id, d.campaign_id
            HAVING SUM(d.expense) > 0 OR SUM(d.broad_gmv) > 0
        )
        SELECT a.campaign_id,
               a.merchant_id,
               (ROW_NUMBER() OVER (PARTITION BY a.merchant_id ORDER BY a.spend DESC))::int4,
               COALESCE(NULLIF(c.name, ''), 'Kampanye ' || a.campaign_id),
               c.status::varchar,
               (c.item_ids[1])::text::varchar,
               c.ad_type,
               c.placement,
               a.first_date::timestamp,
               a.last_date::text::varchar,
               a.views,
               a.clicks,
               ROUND(a.clicks * 100.0 / NULLIF(a.views, 0), 4),
               a.orders,
               a.orders,
               ROUND(a.orders * 100.0 / NULLIF(a.clicks, 0), 4),
               ROUND(a.orders * 100.0 / NULLIF(a.clicks, 0), 4),
               ROUND(a.spend / NULLIF(a.orders, 0), 4),
               ROUND(a.spend / NULLIF(a.orders, 0), 4),
               a.items,
               a.items,
               a.gmv,
               a.gmv,
               a.spend,
               ROUND(a.gmv / NULLIF(a.spend, 0), 4),
               ROUND(a.gmv / NULLIF(a.spend, 0), 4),
               ROUND(a.spend * 100.0 / NULLIF(a.gmv, 0), 4),
               ROUND(a.spend * 100.0 / NULLIF(a.gmv, 0), 4),
               NULL::numeric,
               NULL::numeric,
               c.updated_at::timestamp
        FROM agg a
        LEFT JOIN insight.ads_campaigns c
               ON c.merchant_id = a.merchant_id AND c.channel_account_id = a.channel_account_id
              AND c.campaign_id = a.campaign_id
        $f$;

        CREATE OR REPLACE VIEW insight.ads_performance AS
        SELECT * FROM insight.ads_performance_between('-infinity'::date, 'infinity'::date);
    END IF;
END $$;
