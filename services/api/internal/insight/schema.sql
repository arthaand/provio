-- PROViO Insight: analytics tables moved from the PROViO database (schemas
-- "shopee" and "public") into the dedicated "insight" schema of SENTRIX.
-- Every row belongs to one SENTRIX merchant (merchant_id replaces PROViO's user_id).
-- Idempotent: also applied at API startup.

CREATE SCHEMA IF NOT EXISTS insight;
CREATE SCHEMA IF NOT EXISTS finance;

-- Lookup & cost tables moved to PROViO Finance (schema finance) with updatable
-- compatibility views in insight.* --------------------------------------------

DO $$
DECLARE
    tbl text;
BEGIN
    FOREACH tbl IN ARRAY ARRAY['calculation_types', 'cost_categories', 'cost_source_types', 'costs'] LOOP
        IF EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'insight' AND c.relname = tbl AND c.relkind = 'r'
        ) AND NOT EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'finance' AND c.relname = tbl AND c.relkind = 'r'
        ) THEN
            EXECUTE format('ALTER TABLE insight.%I SET SCHEMA finance', tbl);
        END IF;
    END LOOP;
END $$;

CREATE TABLE IF NOT EXISTS finance.calculation_types (
    id          bigserial    PRIMARY KEY,
    code        varchar(50)  NOT NULL UNIQUE,
    name        varchar(100) NOT NULL,
    description text         NULL,
    created_at  timestamp    DEFAULT now()
);

CREATE TABLE IF NOT EXISTS finance.cost_categories (
    id          bigserial    PRIMARY KEY,
    name        varchar(100) NOT NULL UNIQUE,
    description text         NULL,
    created_at  timestamp    DEFAULT now()
);

CREATE TABLE IF NOT EXISTS finance.cost_source_types (
    id          bigserial    PRIMARY KEY,
    code        varchar(50)  NOT NULL UNIQUE,
    name        varchar(100) NOT NULL,
    description text         NULL,
    is_active   boolean      DEFAULT true,
    created_at  timestamp    DEFAULT CURRENT_TIMESTAMP,
    updated_at  timestamp    DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO finance.calculation_types (code, name, description) VALUES
    ('PER_ORDER', 'Per Order', 'Biaya dihitung setiap pesanan'),
    ('PER_MONTH', 'Per Bulan', 'Biaya dihitung bulanan'),
    ('TOTAL_REVENUE', 'Total Pendapatan', 'Biaya dihitung berdasarkan pendapatan')
ON CONFLICT (code) DO NOTHING;

INSERT INTO finance.cost_categories (name, description) VALUES
    ('Biaya Operasional', 'Biaya operasional bisnis'),
    ('Biaya Pengemasan', 'Biaya packing dan packaging'),
    ('Biaya Keuangan', 'Biaya administrasi dan transaksi keuangan'),
    ('Biaya Teknologi', 'Biaya sistem, server, aplikasi, dan tools'),
    ('Biaya Lainnya', 'Biaya di luar kategori utama'),
    ('Biaya Marketplace', 'Biaya marketplace lainnya')
ON CONFLICT (name) DO NOTHING;

INSERT INTO finance.cost_source_types (code, name, is_active) VALUES
    ('SHOPEE', 'Biaya Platform Shopee', true),
    ('INTERNAL', 'Biaya Operasional', true)
ON CONFLICT (code) DO NOTHING;

CREATE TABLE IF NOT EXISTS finance.costs (
    id                  bigserial    PRIMARY KEY,
    merchant_id         uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    seller_store_id     uuid         NULL,
    name                varchar(150) NOT NULL,
    category_id         bigint       NOT NULL REFERENCES finance.cost_categories (id),
    calculation_type_id bigint       NOT NULL REFERENCES finance.calculation_types (id),
    value               numeric      DEFAULT 0,
    notes               text         NULL,
    is_active           boolean      DEFAULT true,
    created_at          timestamp    DEFAULT now(),
    updated_at          timestamp    DEFAULT now(),
    cost_source_type_id bigint       NULL REFERENCES finance.cost_source_types (id),
    value_type          varchar      NULL,
    target_parent_skus  text[]       NOT NULL DEFAULT '{}'
);
CREATE INDEX IF NOT EXISTS finance_costs_merchant_idx ON finance.costs (merchant_id);
ALTER TABLE finance.costs ADD COLUMN IF NOT EXISTS seller_store_id uuid NULL;
ALTER TABLE finance.costs ADD COLUMN IF NOT EXISTS target_parent_skus text[] NOT NULL DEFAULT '{}';
DO $$ BEGIN
    ALTER TABLE finance.costs
        ADD CONSTRAINT finance_costs_seller_store_fk
        FOREIGN KEY (seller_store_id, merchant_id)
        REFERENCES sentrix.seller_stores (id, seller_id) ON DELETE CASCADE;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;
CREATE INDEX IF NOT EXISTS finance_costs_store_idx ON finance.costs (merchant_id, seller_store_id);

CREATE OR REPLACE VIEW insight.calculation_types AS SELECT * FROM finance.calculation_types;
CREATE OR REPLACE VIEW insight.cost_categories AS SELECT * FROM finance.cost_categories;
CREATE OR REPLACE VIEW insight.cost_source_types AS SELECT * FROM finance.cost_source_types;
CREATE OR REPLACE VIEW insight.costs AS SELECT * FROM finance.costs;

-- ============================================================================
-- Analytics warehouse (filled by the Insight batch from sentrix & procure schemas)
-- ============================================================================

-- Sales: one row per order item of Unified Order Management (all statuses), with
-- the order context the analyses need. Times are WIB wall-clock, as in the Shopee
-- export the PROViO queries were written for. Rebuilt per order by the batch.
CREATE TABLE IF NOT EXISTS insight.fact_order_lines (
    order_item_id            uuid         PRIMARY KEY,
    id                       bigint       GENERATED ALWAYS AS IDENTITY,
    merchant_id              uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    order_id                 uuid         NOT NULL,
    line_no                  integer      NOT NULL,
    order_sn                 varchar(100) NOT NULL,
    channel                  varchar(60)  NOT NULL,
    seller_store_id          uuid         NULL,
    store_name               varchar(200) NULL,
    order_status             varchar(30)  NOT NULL,
    external_status          varchar(40)  NULL,
    status_label             varchar(40)  NOT NULL,
    refund_status            varchar(30)  NULL,
    return_label             varchar(100) NOT NULL DEFAULT '',
    cancel_reason            varchar(300) NULL,
    cancelled_by             varchar(40)  NULL,
    created_at_wib           timestamp    NULL,
    paid_at_wib              timestamp    NULL,
    ship_by_at_wib           timestamp    NULL,
    shipped_at_wib           timestamp    NULL,
    completed_at_wib         timestamp    NULL,
    cancelled_at_wib         timestamp    NULL,
    payment_method           varchar(80)  NULL,
    shipping_carrier         varchar(120) NULL,
    buyer_username           varchar(140) NULL,
    city                     varchar(110) NULL,
    province                 varchar(110) NULL,
    product_id               uuid         NULL,
    variant_id               uuid         NULL,
    parent_sku               varchar(100) NULL,
    sku                      varchar(100) NULL,
    product_name             text         NULL,
    variation_name           varchar(200) NULL,
    category                 varchar(120) NULL,
    quantity                 integer      NOT NULL,
    returned_quantity        integer      NOT NULL DEFAULT 0,
    order_quantity           integer      NULL,
    item_weight_grams        integer      NULL,
    order_weight_grams       integer      NULL,
    original_price           numeric(18,2) NULL,
    deal_price               numeric(18,2) NULL,
    seller_discount          numeric(18,2) NULL,
    line_gross               numeric(18,2) NULL,
    line_net                 numeric(18,2) NULL,
    -- Share of this line in the order's net sales; allocation key for order-level money.
    line_share               numeric(12,8) NULL,
    order_buyer_paid         numeric(18,2) NULL,
    order_escrow             numeric(18,2) NULL,
    order_commission_fee     numeric(18,2) NULL,
    order_service_fee        numeric(18,2) NULL,
    order_transaction_fee    numeric(18,2) NULL,
    order_shipping_fee       numeric(18,2) NULL,
    order_shipping_rebate    numeric(18,2) NULL,
    order_estimated_shipping numeric(18,2) NULL,
    order_buyer_shipping_fee numeric(18,2) NULL,
    order_reverse_shipping   numeric(18,2) NULL,
    order_voucher_seller     numeric(18,2) NULL,
    order_voucher_shopee     numeric(18,2) NULL,
    order_coins              numeric(18,2) NULL,
    escrow_confirmed         boolean      NOT NULL DEFAULT false,
    source_updated_at        timestamptz  NOT NULL,
    loaded_at                timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS insight_fol_merchant_created_idx ON insight.fact_order_lines (merchant_id, created_at_wib);
CREATE INDEX IF NOT EXISTS insight_fol_merchant_order_idx ON insight.fact_order_lines (merchant_id, order_id);
CREATE INDEX IF NOT EXISTS insight_fol_merchant_store_created_idx ON insight.fact_order_lines (merchant_id, seller_store_id, created_at_wib);
CREATE INDEX IF NOT EXISTS insight_fol_merchant_status_idx ON insight.fact_order_lines (merchant_id, status_label);
CREATE INDEX IF NOT EXISTS insight_fol_merchant_product_idx ON insight.fact_order_lines (merchant_id, product_name, created_at_wib);
CREATE INDEX IF NOT EXISTS insight_fol_merchant_variant_idx ON insight.fact_order_lines (merchant_id, variation_name, created_at_wib);
CREATE INDEX IF NOT EXISTS insight_fol_merchant_sku_idx ON insight.fact_order_lines (merchant_id, sku);

-- Products: one row per Sentrix variant (master SKU).
CREATE TABLE IF NOT EXISTS insight.dim_products (
    variant_id     uuid         PRIMARY KEY,
    merchant_id    uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    product_id     uuid         NOT NULL,
    parent_sku     varchar(100) NULL,
    sku            varchar(100) NULL,
    product_name   text         NULL,
    variant_name   varchar(200) NULL,
    category       varchar(120) NULL,
    cost_price     numeric(18,2) NULL,
    -- Unit cost of the latest purchase order line of this variant (Procure).
    last_purchase_cost numeric(18,2) NULL,
    selling_price  numeric(18,2) NULL,
    weight_grams   integer      NULL,
    status         varchar(30)  NULL,
    created_at     timestamptz  NULL,
    loaded_at      timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS insight_dim_products_merchant_sku_idx ON insight.dim_products (merchant_id, sku);

-- Batch bookkeeping ----------------------------------------------------------

CREATE TABLE IF NOT EXISTS insight.batch_runs (
    id           bigint       GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    merchant_id  uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    mode         varchar(20)  NOT NULL,           -- INCREMENTAL | FULL
    trigger      varchar(20)  NOT NULL,           -- SCHEDULE | MANUAL | UPLOAD
    status       varchar(20)  NOT NULL,           -- SUCCESS | FAILED | SKIPPED
    started_at   timestamptz  NOT NULL,
    finished_at  timestamptz  NOT NULL,
    stats        jsonb        NOT NULL DEFAULT '{}'::jsonb,
    error        text         NULL
);
CREATE INDEX IF NOT EXISTS insight_batch_runs_merchant_idx ON insight.batch_runs (merchant_id, started_at DESC);

CREATE TABLE IF NOT EXISTS insight.batch_watermarks (
    merchant_id     uuid        NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    job             varchar(60) NOT NULL,
    high_watermark  timestamptz NULL,
    last_full_at    timestamptz NULL,
    updated_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (merchant_id, job)
);

-- Completeness of the source data per merchant, refreshed by every batch run.
CREATE TABLE IF NOT EXISTS insight.data_quality (
    merchant_id            uuid        PRIMARY KEY REFERENCES identity.merchants (id) ON DELETE CASCADE,
    computed_at            timestamptz NOT NULL DEFAULT now(),
    orders                 integer     NOT NULL DEFAULT 0,
    orders_completed       integer     NOT NULL DEFAULT 0,
    orders_cancelled       integer     NOT NULL DEFAULT 0,
    orders_with_ship_by    integer     NOT NULL DEFAULT 0,
    orders_need_ship_by    integer     NOT NULL DEFAULT 0,
    orders_with_shipped_at integer     NOT NULL DEFAULT 0,
    orders_need_shipped_at integer     NOT NULL DEFAULT 0,
    orders_with_carrier    integer     NOT NULL DEFAULT 0,
    orders_with_completed_at integer   NOT NULL DEFAULT 0,
    orders_with_escrow     integer     NOT NULL DEFAULT 0,
    orders_with_city       integer     NOT NULL DEFAULT 0,
    lines                  integer     NOT NULL DEFAULT 0,
    lines_with_variant     integer     NOT NULL DEFAULT 0,
    lines_with_cost        integer     NOT NULL DEFAULT 0,
    variants               integer     NOT NULL DEFAULT 0,
    variants_with_cost     integer     NOT NULL DEFAULT 0,
    ads_rows               integer     NOT NULL DEFAULT 0,
    first_order_at         timestamptz NULL,
    last_order_at          timestamptz NULL
);

-- Serving layer for the PROViO queries ------------------------------------------
-- The PROViO analyses read the columns of the Shopee order export. orders_detail
-- used to be an uploaded table; it is now a view over the completed orders of
-- fact_order_lines.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.tables
               WHERE table_schema = 'insight' AND table_name = 'orders_detail' AND table_type = 'BASE TABLE') THEN
        DROP TABLE insight.orders_detail;
    END IF;
END $$;

DROP VIEW IF EXISTS insight.orders_detail;
CREATE VIEW insight.orders_detail AS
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
-- All PROViO Insight analyses use completed ("Selesai") orders only. The fact keeps
-- every status so the warehouse stays a faithful copy of Unified Order Management.
WHERE f.order_status = 'COMPLETED';

-- Same columns over the orders that are paid and not cancelled or returned
-- (to ship, shipped, completed): ProfitOS "all active orders", closer to the
-- sales figure of Shopee Seller Center. Keep the columns in sync with
-- orders_detail above.
DROP VIEW IF EXISTS insight.orders_detail_active;
CREATE VIEW insight.orders_detail_active AS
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

-- Shopee Ads: insight.ads_performance is a view over the Shopee Ads Open API data
-- (Ad Cost), created by EnsureAdsCostSchema after the shopee_ads_* tables.

-- Product cost (HPP per variant, filled by the batch) ------------------------

CREATE TABLE IF NOT EXISTS insight.product_cost (
    id                            serial PRIMARY KEY,
    merchant_id                   uuid   NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    code                          text   NULL,
    name                          text   NULL,
    parent_sku                    text   NULL,
    variation_sku                 text   NULL,
    cogs                          numeric(12, 2) NULL,
    admin_fee_pct                 numeric(5, 2)  NULL,
    promo_service_fee_pct         numeric(5, 2)  NULL,
    free_shipping_service_fee_pct numeric(5, 2)  NULL,
    notes                         text      NULL,
    is_active                     boolean   DEFAULT true,
    created_at                    timestamp DEFAULT CURRENT_TIMESTAMP,
    updated_at                    timestamp DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS insight_product_cost_merchant_idx ON insight.product_cost (merchant_id);
CREATE INDEX IF NOT EXISTS insight_product_cost_parent_idx ON insight.product_cost (merchant_id, parent_sku);
CREATE INDEX IF NOT EXISTS insight_product_cost_variation_idx ON insight.product_cost (merchant_id, variation_sku);

-- Product cost rows are written by the batch (source SENTRIX); UPLOAD rows of the
-- removed Product Upload are deleted by the batch. SENTRIX rows come from the
-- variant cost price or the latest purchase order unit cost.
ALTER TABLE insight.product_cost
    ADD COLUMN IF NOT EXISTS source     varchar(20) NOT NULL DEFAULT 'UPLOAD',
    ADD COLUMN IF NOT EXISTS variant_id uuid NULL;
CREATE UNIQUE INDEX IF NOT EXISTS insight_product_cost_sentrix_uq
    ON insight.product_cost (merchant_id, variant_id) WHERE source = 'SENTRIX';

-- Replaced by the batch bookkeeping above.
DROP TABLE IF EXISTS insight.sales_sync_state;
