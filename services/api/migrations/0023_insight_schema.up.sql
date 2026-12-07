-- PROViO Insight: analytics tables moved from the PROViO database (schemas
-- "shopee" and "public") into the dedicated "insight" schema of SENTRIX.
-- Every row belongs to one SENTRIX merchant (merchant_id replaces PROViO's user_id).
-- Idempotent: also applied at API startup.

CREATE SCHEMA IF NOT EXISTS insight;

-- Lookup tables for ProfitOS > Kelola Biaya -----------------------------------

CREATE TABLE IF NOT EXISTS insight.calculation_types (
    id          bigserial    PRIMARY KEY,
    code        varchar(50)  NOT NULL UNIQUE,
    name        varchar(100) NOT NULL,
    description text         NULL,
    created_at  timestamp    DEFAULT now()
);

CREATE TABLE IF NOT EXISTS insight.cost_categories (
    id          bigserial    PRIMARY KEY,
    name        varchar(100) NOT NULL UNIQUE,
    description text         NULL,
    created_at  timestamp    DEFAULT now()
);

CREATE TABLE IF NOT EXISTS insight.cost_source_types (
    id          bigserial    PRIMARY KEY,
    code        varchar(50)  NOT NULL UNIQUE,
    name        varchar(100) NOT NULL,
    description text         NULL,
    is_active   boolean      DEFAULT true,
    created_at  timestamp    DEFAULT CURRENT_TIMESTAMP,
    updated_at  timestamp    DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO insight.calculation_types (code, name, description) VALUES
    ('PER_ORDER', 'Per Order', 'Biaya dihitung setiap pesanan'),
    ('PER_MONTH', 'Per Bulan', 'Biaya dihitung bulanan'),
    ('TOTAL_REVENUE', 'Total Pendapatan', 'Biaya dihitung berdasarkan pendapatan')
ON CONFLICT (code) DO NOTHING;

INSERT INTO insight.cost_categories (name, description) VALUES
    ('Biaya Operasional', 'Biaya operasional bisnis'),
    ('Biaya Pengemasan', 'Biaya packing dan packaging'),
    ('Biaya Keuangan', 'Biaya administrasi dan transaksi keuangan'),
    ('Biaya Teknologi', 'Biaya sistem, server, aplikasi, dan tools'),
    ('Biaya Lainnya', 'Biaya di luar kategori utama'),
    ('Biaya Marketplace', 'Biaya marketplace lainnya')
ON CONFLICT (name) DO NOTHING;

INSERT INTO insight.cost_source_types (code, name, is_active) VALUES
    ('SHOPEE', 'Biaya Platform Shopee', true),
    ('INTERNAL', 'Biaya Operasional', true)
ON CONFLICT (code) DO NOTHING;

-- Operational and marketplace costs per merchant ------------------------------

CREATE TABLE IF NOT EXISTS insight.costs (
    id                  bigserial    PRIMARY KEY,
    merchant_id         uuid         NOT NULL REFERENCES public.merchants (id) ON DELETE CASCADE,
    name                varchar(150) NOT NULL,
    category_id         bigint       NOT NULL REFERENCES insight.cost_categories (id),
    calculation_type_id bigint       NOT NULL REFERENCES insight.calculation_types (id),
    value               numeric      DEFAULT 0,
    notes               text         NULL,
    is_active           boolean      DEFAULT true,
    created_at          timestamp    DEFAULT now(),
    updated_at          timestamp    DEFAULT now(),
    cost_source_type_id bigint       NULL REFERENCES insight.cost_source_types (id),
    value_type          varchar      NULL
);
CREATE INDEX IF NOT EXISTS insight_costs_merchant_idx ON insight.costs (merchant_id);

-- Shopee order export (Proses Data) -------------------------------------------

CREATE TABLE IF NOT EXISTS insight.orders_detail (
    id                             serial PRIMARY KEY,
    merchant_id                    uuid   NOT NULL REFERENCES public.merchants (id) ON DELETE CASCADE,
    no_pesanan                     varchar(100) NULL,
    status_pesanan                 varchar(100) NULL,
    shipped_by_advance_fulfilment  bpchar(1)    NULL,
    status_pembatalan_pengembalian varchar(100) NULL,
    no_resi                        varchar(100) NULL,
    opsi_pengiriman                varchar(100) NULL,
    metode_pengiriman              varchar(50)  NULL,
    batas_kirim                    timestamp    NULL,
    waktu_pengiriman_diatur        timestamp    NULL,
    waktu_pesanan_dibuat           timestamp    NULL,
    waktu_pembayaran               timestamp    NULL,
    waktu_pesanan_selesai          timestamp    NULL,
    metode_pembayaran              varchar(50)  NULL,
    sku_induk                      varchar(50)  NULL,
    nama_produk                    text         NULL,
    nomor_referensi_sku            varchar(50)  NULL,
    nama_variasi                   varchar(100) NULL,
    harga_awal                     numeric(15, 2) NULL,
    harga_setelah_diskon           numeric(15, 2) NULL,
    jumlah                         int4         NULL,
    returned_quantity              int4         NULL,
    dibayar_pembeli                numeric(15, 2) NULL,
    total_diskon                   numeric(15, 2) NULL,
    diskon_dari_penjual            numeric(15, 2) NULL,
    diskon_dari_shopee             numeric(15, 2) NULL,
    voucher_penjual                numeric(15, 2) NULL,
    voucher_shopee                 numeric(15, 2) NULL,
    cashback_koin                  numeric(15, 2) NULL,
    paket_diskon_flag              bpchar(1)    NULL,
    paket_diskon_shopee            numeric(15, 2) NULL,
    paket_diskon_penjual           numeric(15, 2) NULL,
    potongan_koin_shopee           numeric(15, 2) NULL,
    diskon_kartu_kredit            numeric(15, 2) NULL,
    ongkir_dibayar_pembeli         numeric(15, 2) NULL,
    estimasi_potongan_ongkir       numeric(15, 2) NULL,
    ongkir_pengembalian            numeric(15, 2) NULL,
    perkiraan_ongkir               numeric(15, 2) NULL,
    total_pembayaran               numeric(15, 2) NULL,
    berat_produk_gram              int4         NULL,
    jumlah_produk_dipesan          int4         NULL,
    total_berat_gram               int4         NULL,
    username_pembeli               varchar(100) NULL,
    nama_penerima                  varchar(100) NULL,
    no_telepon                     varchar(30)  NULL,
    alamat_pengiriman              text         NULL,
    kota                           varchar(100) NULL,
    provinsi                       varchar(100) NULL,
    catatan_pembeli                text         NULL,
    catatan                        text         NULL,
    created_at                     timestamp    DEFAULT now(),
    allocated_processing_fee       numeric      DEFAULT 0.0
);
CREATE INDEX IF NOT EXISTS insight_orders_merchant_created_idx ON insight.orders_detail (merchant_id, waktu_pesanan_dibuat);
CREATE INDEX IF NOT EXISTS insight_orders_merchant_order_idx ON insight.orders_detail (merchant_id, no_pesanan);
CREATE INDEX IF NOT EXISTS insight_orders_merchant_status_idx ON insight.orders_detail (merchant_id, status_pesanan);
CREATE INDEX IF NOT EXISTS insight_orders_merchant_product_idx ON insight.orders_detail (merchant_id, nama_produk, waktu_pesanan_dibuat);
CREATE INDEX IF NOT EXISTS insight_orders_merchant_variant_idx ON insight.orders_detail (merchant_id, nama_variasi, waktu_pesanan_dibuat);
CREATE INDEX IF NOT EXISTS insight_orders_merchant_sku_idx ON insight.orders_detail (merchant_id, sku_induk);
CREATE INDEX IF NOT EXISTS insight_orders_merchant_buyer_idx ON insight.orders_detail (merchant_id, username_pembeli);

-- Shopee Ads report (Proses Data) ---------------------------------------------

CREATE TABLE IF NOT EXISTS insight.ads_performance (
    id                          bigserial PRIMARY KEY,
    merchant_id                 uuid      NOT NULL REFERENCES public.merchants (id) ON DELETE CASCADE,
    urutan                      int4      NULL,
    nama_iklan                  text      NULL,
    status                      varchar(50)  NULL,
    kode_produk                 varchar(100) NULL,
    mode_bidding                text      NULL,
    penempatan_iklan            text      NULL,
    tanggal_mulai               timestamp NULL,
    tanggal_selesai             varchar(50) NULL,
    dilihat                     int8      NULL,
    jumlah_klik                 int8      NULL,
    persentase_klik             numeric(10, 4) NULL,
    konversi                    int4      NULL,
    konversi_langsung           int4      NULL,
    tingkat_konversi            numeric(10, 4) NULL,
    tingkat_konversi_langsung   numeric(10, 4) NULL,
    biaya_per_konversi          numeric(20, 4) NULL,
    biaya_per_konversi_langsung numeric(20, 4) NULL,
    produk_terjual              int4      NULL,
    terjual_langsung            int4      NULL,
    omzet_penjualan             numeric(20, 2) NULL,
    penjualan_langsung          numeric(20, 2) NULL,
    biaya                       numeric(20, 2) NULL,
    efektivitas_iklan           numeric(15, 4) NULL,
    efektivitas_langsung        numeric(15, 4) NULL,
    acos                        numeric(10, 4) NULL,
    acos_langsung               numeric(10, 4) NULL,
    voucher_amount              numeric(20, 2) NULL,
    vouchered_sales             numeric(20, 2) NULL,
    created_at                  timestamp DEFAULT now()
);
CREATE INDEX IF NOT EXISTS insight_ads_merchant_idx ON insight.ads_performance (merchant_id);

-- Product cost (Upload Produk) ------------------------------------------------

CREATE TABLE IF NOT EXISTS insight.product_cost (
    id                            serial PRIMARY KEY,
    merchant_id                   uuid   NOT NULL REFERENCES public.merchants (id) ON DELETE CASCADE,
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
