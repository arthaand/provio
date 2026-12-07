-- 0051_performance_indexes_and_bloat_tuning.up.sql
-- Remediates PostgreSQL sequential-scan hotspots, duplicate indexes, queue table bloat,
-- Insight view store-scoping columns, and stale planner statistics (QR-01..QR-07).

-- 1. QR-01: Eliminate 1.54M sequential scans on procure.purchase_order_items
CREATE INDEX IF NOT EXISTS purchase_order_items_merchant_variant_idx
    ON procure.purchase_order_items (merchant_id, variant_id, po_id);

-- 2. QR-03: Composite indexes for high-frequency variant, catalog, stock, and order joins
CREATE INDEX IF NOT EXISTS product_variants_merchant_product_idx
    ON sentrix.product_variants (merchant_id, product_id);

CREATE INDEX IF NOT EXISTS inventory_balances_merchant_variant_idx
    ON sentrix.inventory_balances (merchant_id, variant_id, warehouse_id);

CREATE INDEX IF NOT EXISTS order_items_merchant_variant_idx
    ON sentrix.order_items (merchant_id, variant_id, order_id);

CREATE INDEX IF NOT EXISTS channel_product_mappings_merchant_variant_idx
    ON sentrix.channel_product_mappings (merchant_id, variant_id);

CREATE INDEX IF NOT EXISTS channel_sku_mappings_merchant_variant_idx
    ON sentrix.channel_sku_mappings (merchant_id, master_variant_id);

CREATE INDEX IF NOT EXISTS channel_products_merchant_master_prod_idx
    ON sentrix.channel_products (merchant_id, master_product_id);

CREATE INDEX IF NOT EXISTS channel_product_variants_merchant_master_idx
    ON sentrix.channel_product_variants (merchant_id, master_variant_id);

CREATE INDEX IF NOT EXISTS channel_product_variants_merchant_prod_idx
    ON sentrix.channel_product_variants (merchant_id, channel_product_id);

-- 3. QR-04 & QR-06: Indexes for growth.ads_approval_history & store-scoped Insight queries
CREATE INDEX IF NOT EXISTS growth_approval_history_req_idx
    ON growth.ads_approval_history (merchant_id, approval_request_id, created_at DESC);

CREATE INDEX IF NOT EXISTS insight_fol_merchant_store_created_idx
    ON insight.fact_order_lines (merchant_id, seller_store_id, created_at_wib);

CREATE INDEX IF NOT EXISTS insight_fol_merchant_order_idx
    ON insight.fact_order_lines (merchant_id, order_id);

CREATE INDEX IF NOT EXISTS orders_merchant_store_id_idx
    ON sentrix.orders (merchant_id, seller_store_id, id);

-- Expose order_id and seller_store_id on Insight views so store-scoped rewrites avoid self-scans
CREATE OR REPLACE VIEW insight.orders_detail AS
SELECT f.id::int                                         AS id,
       f.merchant_id,
       f.order_sn::varchar(100)                          AS no_pesanan,
       f.status_label::varchar(100)                      AS status_pesanan,
       NULL::bpchar(1)                                   AS shipped_by_advance_fulfilment,
       f.return_label::varchar(100)                      AS status_pembatalan_pengembalian,
       NULL::varchar(100)                                AS no_resi,
       f.shipping_carrier::varchar(100)                  AS opsi_pengiriman,
       f.shipping_carrier::varchar(50)                   AS metode_pengiriman,
       f.ship_by_at_wib                                  AS batas_kirim,
       f.shipped_at_wib                                  AS waktu_pengiriman_diatur,
       f.created_at_wib                                  AS waktu_pesanan_dibuat,
       f.paid_at_wib                                     AS waktu_pembayaran,
       f.completed_at_wib                                AS waktu_pesanan_selesai,
       f.payment_method::varchar(50)                     AS metode_pembayaran,
       left(f.parent_sku, 50)::varchar(50)               AS sku_induk,
       f.product_name                                    AS nama_produk,
       left(f.sku, 50)::varchar(50)                      AS nomor_referensi_sku,
       left(f.variation_name, 100)::varchar(100)         AS nama_variasi,
       f.original_price::numeric(15,2)                   AS harga_awal,
       f.deal_price::numeric(15,2)                       AS harga_setelah_diskon,
       f.quantity                                        AS jumlah,
       f.returned_quantity                               AS returned_quantity,
       f.order_buyer_paid::numeric(15,2)                 AS dibayar_pembeli,
       (COALESCE(f.seller_discount, 0) + COALESCE(f.order_voucher_seller, 0) * COALESCE(f.line_share, 0))::numeric(15,2) AS total_diskon,
       f.seller_discount::numeric(15,2)                  AS diskon_dari_penjual,
       NULL::numeric(15,2)                               AS diskon_dari_shopee,
       f.order_voucher_seller::numeric(15,2)             AS voucher_penjual,
       f.order_voucher_shopee::numeric(15,2)             AS voucher_shopee,
       f.order_coins::numeric(15,2)                      AS cashback_koin,
       NULL::bpchar(1)                                   AS paket_diskon_flag,
       NULL::numeric(15,2)                               AS paket_diskon_shopee,
       NULL::numeric(15,2)                               AS paket_diskon_penjual,
       f.order_coins::numeric(15,2)                      AS potongan_koin_shopee,
       NULL::numeric(15,2)                               AS diskon_kartu_kredit,
       f.order_buyer_shipping_fee::numeric(15,2)         AS ongkir_dibayar_pembeli,
       f.order_shipping_rebate::numeric(15,2)            AS estimasi_potongan_ongkir,
       f.order_reverse_shipping::numeric(15,2)           AS ongkir_pengembalian,
       COALESCE(f.order_estimated_shipping, f.order_shipping_fee)::numeric(15,2) AS perkiraan_ongkir,
       f.order_buyer_paid::numeric(15,2)                 AS total_pembayaran,
       f.item_weight_grams                               AS berat_produk_gram,
       f.order_quantity                                  AS jumlah_produk_dipesan,
       f.order_weight_grams                              AS total_berat_gram,
       f.buyer_username::varchar(100)                    AS username_pembeli,
       NULL::varchar(100)                                AS nama_penerima,
       NULL::varchar(30)                                 AS no_telepon,
       NULL::text                                        AS alamat_pengiriman,
       f.city::varchar(100)                              AS kota,
       f.province::varchar(100)                          AS provinsi,
       NULL::text                                        AS catatan_pembeli,
       NULL::text                                        AS catatan,
       f.loaded_at::timestamp                            AS created_at,
       0.0::numeric                                      AS allocated_processing_fee,
       f.order_id,
       f.seller_store_id
FROM insight.fact_order_lines f
WHERE f.order_status = 'COMPLETED';

CREATE OR REPLACE VIEW insight.orders_detail_active AS
SELECT f.id::int                                         AS id,
       f.merchant_id,
       f.order_sn::varchar(100)                          AS no_pesanan,
       f.status_label::varchar(100)                      AS status_pesanan,
       NULL::bpchar(1)                                   AS shipped_by_advance_fulfilment,
       f.return_label::varchar(100)                      AS status_pembatalan_pengembalian,
       NULL::varchar(100)                                AS no_resi,
       f.shipping_carrier::varchar(100)                  AS opsi_pengiriman,
       f.shipping_carrier::varchar(50)                   AS metode_pengiriman,
       f.ship_by_at_wib                                  AS batas_kirim,
       f.shipped_at_wib                                  AS waktu_pengiriman_diatur,
       f.created_at_wib                                  AS waktu_pesanan_dibuat,
       f.paid_at_wib                                     AS waktu_pembayaran,
       f.completed_at_wib                                AS waktu_pesanan_selesai,
       f.payment_method::varchar(50)                     AS metode_pembayaran,
       left(f.parent_sku, 50)::varchar(50)               AS sku_induk,
       f.product_name                                    AS nama_produk,
       left(f.sku, 50)::varchar(50)                      AS nomor_referensi_sku,
       left(f.variation_name, 100)::varchar(100)         AS nama_variasi,
       f.original_price::numeric(15,2)                   AS harga_awal,
       f.deal_price::numeric(15,2)                       AS harga_setelah_diskon,
       f.quantity                                        AS jumlah,
       f.returned_quantity                               AS returned_quantity,
       f.order_buyer_paid::numeric(15,2)                 AS dibayar_pembeli,
       (COALESCE(f.seller_discount, 0) + COALESCE(f.order_voucher_seller, 0) * COALESCE(f.line_share, 0))::numeric(15,2) AS total_diskon,
       f.seller_discount::numeric(15,2)                  AS diskon_dari_penjual,
       NULL::numeric(15,2)                               AS diskon_dari_shopee,
       f.order_voucher_seller::numeric(15,2)             AS voucher_penjual,
       f.order_voucher_shopee::numeric(15,2)             AS voucher_shopee,
       f.order_coins::numeric(15,2)                      AS cashback_koin,
       NULL::bpchar(1)                                   AS paket_diskon_flag,
       NULL::numeric(15,2)                               AS paket_diskon_shopee,
       NULL::numeric(15,2)                               AS paket_diskon_penjual,
       f.order_coins::numeric(15,2)                      AS potongan_koin_shopee,
       NULL::numeric(15,2)                               AS diskon_kartu_kredit,
       f.order_buyer_shipping_fee::numeric(15,2)         AS ongkir_dibayar_pembeli,
       f.order_shipping_rebate::numeric(15,2)            AS estimasi_potongan_ongkir,
       f.order_reverse_shipping::numeric(15,2)           AS ongkir_pengembalian,
       COALESCE(f.order_estimated_shipping, f.order_shipping_fee)::numeric(15,2) AS perkiraan_ongkir,
       f.order_buyer_paid::numeric(15,2)                 AS total_pembayaran,
       f.item_weight_grams                               AS berat_produk_gram,
       f.order_quantity                                  AS jumlah_produk_dipesan,
       f.order_weight_grams                              AS total_berat_gram,
       f.buyer_username::varchar(100)                    AS username_pembeli,
       NULL::varchar(100)                                AS nama_penerima,
       NULL::varchar(30)                                 AS no_telepon,
       NULL::text                                        AS alamat_pengiriman,
       f.city::varchar(100)                              AS kota,
       f.province::varchar(100)                          AS provinsi,
       NULL::text                                        AS catatan_pembeli,
       NULL::text                                        AS catatan,
       f.loaded_at::timestamp                            AS created_at,
       0.0::numeric                                      AS allocated_processing_fee,
       f.order_id,
       f.seller_store_id
FROM insight.fact_order_lines f
WHERE f.order_status IN ('COMPLETED', 'PROCESSED', 'READY_TO_SHIP', 'SHIPPED');

-- 4. QR-05: Drop 100% duplicate index on sentrix.orders (orders_merchant_date_idx already covers (merchant_id, order_date DESC))
DROP INDEX IF EXISTS sentrix.orders_merchant_order_date_idx;

-- 5. QR-02: Aggressive autovacuum & retention compaction on queue table sentrix.sync_job_items
ALTER TABLE sentrix.sync_job_items SET (
    autovacuum_vacuum_scale_factor = 0.02,
    autovacuum_analyze_scale_factor = 0.02,
    autovacuum_vacuum_cost_limit = 1000
);

UPDATE sentrix.sync_job_items
SET before_data = '{}'::jsonb,
    after_data  = '{}'::jsonb
WHERE status IN ('SUCCEEDED', 'SKIPPED', 'CANCELLED')
  AND updated_at < now() - interval '7 days'
  AND (before_data <> '{}'::jsonb OR after_data <> '{}'::jsonb);
