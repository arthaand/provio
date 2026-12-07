-- SENTRIX Central Inventory: master data, saldo, ledger immutable, reservasi.
--
-- Keputusan arsitektur (menggantikan model sebelumnya): SENTRIX menjadi pemilik
-- data inventori omnichannel. Setiap perubahan stok untuk SKU yang dikelola
-- SENTRIX melewati inventory_ledger; inventory_balances adalah proyeksi saldonya.

-- ---------------------------------------------------------------------------
-- Master data
-- ---------------------------------------------------------------------------

CREATE TABLE warehouses (
    id           uuid PRIMARY KEY,
    merchant_id  uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    code         varchar(50)  NOT NULL,          -- dipakai juga sebagai warehouse_code di alokasi/sinkronisasi
    name         varchar(200) NOT NULL,
    status       varchar(20)  NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'INACTIVE')),
    created_at   timestamptz  NOT NULL DEFAULT now(),
    updated_at   timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT warehouses_code_uq UNIQUE (merchant_id, code),
    CONSTRAINT warehouses_tenant_uq UNIQUE (id, merchant_id)
);

CREATE TABLE products (
    id             uuid PRIMARY KEY,
    merchant_id    uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    internal_sku   varchar(100) NOT NULL,          -- kode produk internal (bukan ID marketplace)
    name           varchar(300) NOT NULL,
    barcode        varchar(100),
    brand          varchar(150),
    category       varchar(150),
    uom            varchar(20)  NOT NULL DEFAULT 'PCS',
    product_type   varchar(20)  NOT NULL DEFAULT 'STOCKABLE' CHECK (product_type IN ('STOCKABLE', 'NON_STOCKABLE')),
    tracking_type  varchar(20)  NOT NULL DEFAULT 'NONE' CHECK (tracking_type IN ('NONE', 'BATCH', 'SERIAL')),
    status         varchar(20)  NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'INACTIVE', 'ARCHIVED')),
    created_at     timestamptz  NOT NULL DEFAULT now(),
    updated_at     timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT products_sku_uq UNIQUE (merchant_id, internal_sku),
    CONSTRAINT products_tenant_uq UNIQUE (id, merchant_id)
);

CREATE TABLE product_variants (
    id            uuid PRIMARY KEY,
    merchant_id   uuid         NOT NULL,
    product_id    uuid         NOT NULL,
    sku           varchar(100) NOT NULL,           -- SKU inventori, unik per tenant
    barcode       varchar(100),
    attributes    jsonb        NOT NULL DEFAULT '{}'::jsonb,
    unit          varchar(20)  NOT NULL DEFAULT 'PCS',
    weight_grams  integer      CHECK (weight_grams IS NULL OR weight_grams >= 0),
    length_mm     integer      CHECK (length_mm IS NULL OR length_mm >= 0),
    width_mm      integer      CHECK (width_mm IS NULL OR width_mm >= 0),
    height_mm     integer      CHECK (height_mm IS NULL OR height_mm >= 0),
    status        varchar(20)  NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'INACTIVE', 'ARCHIVED')),
    created_at    timestamptz  NOT NULL DEFAULT now(),
    updated_at    timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT product_variants_product_fk
        FOREIGN KEY (product_id, merchant_id) REFERENCES products (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT product_variants_sku_uq UNIQUE (merchant_id, sku),
    CONSTRAINT product_variants_tenant_uq UNIQUE (id, merchant_id)
);
CREATE UNIQUE INDEX product_variants_barcode_uq ON product_variants (merchant_id, barcode) WHERE barcode IS NOT NULL;

-- ---------------------------------------------------------------------------
-- Saldo (proyeksi ledger) per gudang dan varian
-- ---------------------------------------------------------------------------

CREATE TABLE inventory_balances (
    id             uuid PRIMARY KEY,
    merchant_id    uuid        NOT NULL,
    warehouse_id   uuid        NOT NULL,
    variant_id     uuid        NOT NULL,
    on_hand        integer     NOT NULL DEFAULT 0 CHECK (on_hand >= 0),
    reserved       integer     NOT NULL DEFAULT 0 CHECK (reserved >= 0),
    damaged        integer     NOT NULL DEFAULT 0 CHECK (damaged >= 0),
    incoming       integer     NOT NULL DEFAULT 0 CHECK (incoming >= 0),
    safety_stock   integer     NOT NULL DEFAULT 0 CHECK (safety_stock >= 0),  -- kebijakan, bukan pergerakan
    version        bigint      NOT NULL DEFAULT 0,                             -- jumlah entri ledger
    last_entry_id  uuid,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT inventory_balances_warehouse_fk
        FOREIGN KEY (warehouse_id, merchant_id) REFERENCES warehouses (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT inventory_balances_variant_fk
        FOREIGN KEY (variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT inventory_balances_uq UNIQUE (merchant_id, warehouse_id, variant_id)
);

-- ---------------------------------------------------------------------------
-- Ledger immutable
-- ---------------------------------------------------------------------------

CREATE TABLE inventory_ledger (
    id                 uuid PRIMARY KEY,
    merchant_id        uuid         NOT NULL,
    warehouse_id       uuid         NOT NULL,
    variant_id         uuid         NOT NULL,
    movement_type      varchar(40)  NOT NULL CHECK (movement_type IN (
                           'OPENING_BALANCE', 'PURCHASE_RECEIPT', 'SALES_RESERVATION', 'SALES_COMMIT',
                           'RESERVATION_RELEASE', 'CUSTOMER_RETURN', 'SUPPLIER_RETURN', 'STOCK_ADJUSTMENT',
                           'STOCK_TRANSFER_OUT', 'STOCK_TRANSFER_IN', 'STOCK_DAMAGE', 'STOCK_LOSS',
                           'STOCK_FOUND', 'STOCK_COUNT_ADJUSTMENT')),
    quantity           integer      NOT NULL CHECK (quantity > 0),
    on_hand_delta      integer      NOT NULL,
    reserved_delta     integer      NOT NULL,
    damaged_delta      integer      NOT NULL,
    incoming_delta     integer      NOT NULL,
    on_hand_after      integer      NOT NULL,
    reserved_after     integer      NOT NULL,
    damaged_after      integer      NOT NULL,
    reference_type     varchar(50)  NOT NULL,
    reference_id       varchar(100) NOT NULL,
    idempotency_key    varchar(200) NOT NULL,
    actor_type         varchar(20)  NOT NULL CHECK (actor_type IN ('USER', 'SYSTEM', 'CHANNEL')),
    actor_id           varchar(100),
    reason             varchar(500),
    reverses_entry_id  uuid REFERENCES inventory_ledger (id),
    correlation_id     uuid,
    created_at         timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT inventory_ledger_warehouse_fk
        FOREIGN KEY (warehouse_id, merchant_id) REFERENCES warehouses (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT inventory_ledger_variant_fk
        FOREIGN KEY (variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT inventory_ledger_idempotency_uq UNIQUE (merchant_id, idempotency_key)
);
CREATE INDEX inventory_ledger_variant_idx ON inventory_ledger (merchant_id, variant_id, created_at DESC);
CREATE INDEX inventory_ledger_reference_idx ON inventory_ledger (merchant_id, reference_type, reference_id);
CREATE INDEX inventory_ledger_merchant_time_idx ON inventory_ledger (merchant_id, created_at DESC, id DESC);

-- Ledger tidak boleh diubah atau dihapus. Satu-satunya pengecualian adalah
-- penghapusan data tenant yang disengaja (retensi/offboarding), yang harus
-- mengaktifkan setting sesi sentrix.allow_ledger_purge di transaksinya sendiri.
CREATE FUNCTION inventory_ledger_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND current_setting('sentrix.allow_ledger_purge', true) = 'on' THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'inventory_ledger is append-only: % is not allowed; post a reversal or adjustment instead', TG_OP
        USING ERRCODE = 'restrict_violation';
END
$$;

CREATE TRIGGER inventory_ledger_no_update_delete
    BEFORE UPDATE OR DELETE ON inventory_ledger
    FOR EACH ROW EXECUTE FUNCTION inventory_ledger_append_only();

CREATE TRIGGER inventory_ledger_no_truncate
    BEFORE TRUNCATE ON inventory_ledger
    FOR EACH STATEMENT EXECUTE FUNCTION inventory_ledger_append_only();

-- ---------------------------------------------------------------------------
-- Reservasi stok
-- ---------------------------------------------------------------------------

CREATE TABLE stock_reservations (
    id                    uuid PRIMARY KEY,
    merchant_id           uuid         NOT NULL,
    warehouse_id          uuid         NOT NULL,
    variant_id            uuid         NOT NULL,
    order_ref             varchar(100) NOT NULL,
    channel_code          varchar(50)  NOT NULL,
    integration_store_id  uuid,
    quantity              integer      NOT NULL CHECK (quantity > 0),
    status                varchar(20)  NOT NULL DEFAULT 'PENDING'
                          CHECK (status IN ('PENDING', 'COMMITTED', 'RELEASED', 'EXPIRED')),
    expires_at            timestamptz  NOT NULL,
    idempotency_key       varchar(200) NOT NULL,
    created_at            timestamptz  NOT NULL DEFAULT now(),
    updated_at            timestamptz  NOT NULL DEFAULT now(),
    finished_at           timestamptz,
    CONSTRAINT stock_reservations_warehouse_fk
        FOREIGN KEY (warehouse_id, merchant_id) REFERENCES warehouses (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT stock_reservations_variant_fk
        FOREIGN KEY (variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT stock_reservations_store_fk
        FOREIGN KEY (integration_store_id, merchant_id) REFERENCES integration_stores (id, merchant_id),
    CONSTRAINT stock_reservations_idempotency_uq UNIQUE (merchant_id, idempotency_key),
    CONSTRAINT stock_reservations_tenant_uq UNIQUE (id, merchant_id)
);
CREATE INDEX stock_reservations_expiry_idx ON stock_reservations (expires_at) WHERE status = 'PENDING';
CREATE INDEX stock_reservations_order_idx ON stock_reservations (merchant_id, order_ref);

-- ---------------------------------------------------------------------------
-- Snapshot menjadi proyeksi ledger untuk SKU yang dikelola SENTRIX
-- ---------------------------------------------------------------------------

ALTER TABLE inventory_snapshots DROP CONSTRAINT inventory_snapshots_source_check;
ALTER TABLE inventory_snapshots ADD CONSTRAINT inventory_snapshots_source_check
    CHECK (source IN ('LOOPA_API', 'MANUAL', 'RECONCILIATION', 'LEDGER'));
