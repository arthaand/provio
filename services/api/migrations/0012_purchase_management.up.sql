-- =============================================================================
-- 0012_purchase_management.up.sql
-- SENTRIX Purchase Management & Central Inventory Integration Schema
--
-- Ketentuan Integrasi:
--   1. Purchase Order (ORDERED) hanya menambah Incoming Stock, TIDAK menambah Physical Stock.
--   2. Goods Receiving (POSTED) memvalidasi:
--        accepted_qty = current_received_qty - damaged_qty - rejected_qty
--      Hanya accepted_qty yang masuk ke Sellable Physical & Available Stock melalui inventory_ledger.
--      Barang damaged masuk ke kolom damaged; barang rejected tidak masuk ke stok gudang.
-- =============================================================================

-- 1. Master Suppliers
CREATE TABLE IF NOT EXISTS suppliers (
    id              uuid PRIMARY KEY,
    merchant_id     uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    code            varchar(50)  NOT NULL,
    name            varchar(200) NOT NULL,
    contact_person  varchar(150) NOT NULL,
    phone           varchar(50)  NOT NULL,
    email           varchar(320) NOT NULL,
    address         text         NOT NULL,
    payment_terms   varchar(30)  NOT NULL DEFAULT 'NET_30'
                    CHECK (payment_terms IN ('COD', 'CBD', 'NET_7', 'NET_14', 'NET_30', 'NET_45', 'NET_60')),
    status          varchar(20)  NOT NULL DEFAULT 'ACTIVE'
                    CHECK (status IN ('ACTIVE', 'INACTIVE', 'BLACKLISTED')),
    notes           text,
    created_at      timestamptz  NOT NULL DEFAULT now(),
    updated_at      timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT suppliers_code_uq UNIQUE (merchant_id, code),
    CONSTRAINT suppliers_tenant_uq UNIQUE (id, merchant_id)
);
CREATE INDEX IF NOT EXISTS suppliers_merchant_status_idx ON suppliers (merchant_id, status);

-- 2. Purchase Orders (Header)
CREATE TABLE IF NOT EXISTS purchase_orders (
    id                      uuid PRIMARY KEY,
    merchant_id             uuid          NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    po_number               varchar(60)   NOT NULL,
    supplier_id             uuid          NOT NULL,
    warehouse_id            uuid          NOT NULL,
    order_date              date          NOT NULL DEFAULT CURRENT_DATE,
    expected_delivery_date  date          NOT NULL,
    subtotal                numeric(16,2) NOT NULL DEFAULT 0 CHECK (subtotal >= 0),
    discount_amount         numeric(16,2) NOT NULL DEFAULT 0 CHECK (discount_amount >= 0),
    tax_amount              numeric(16,2) NOT NULL DEFAULT 0 CHECK (tax_amount >= 0),
    shipping_cost           numeric(16,2) NOT NULL DEFAULT 0 CHECK (shipping_cost >= 0),
    total_amount            numeric(16,2) NOT NULL DEFAULT 0 CHECK (total_amount >= 0),
    attachment_name         varchar(255),
    status                  varchar(25)   NOT NULL DEFAULT 'DRAFT'
                            CHECK (status IN (
                                'DRAFT', 'PENDING_APPROVAL', 'APPROVED', 'ORDERED',
                                'PARTIALLY_RECEIVED', 'COMPLETED', 'CANCELLED'
                            )),
    notes                   text,
    created_by              uuid REFERENCES users (id),
    approved_by             uuid REFERENCES users (id),
    ordered_at              timestamptz,
    completed_at            timestamptz,
    cancelled_at            timestamptz,
    created_at              timestamptz   NOT NULL DEFAULT now(),
    updated_at              timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT purchase_orders_supplier_fk
        FOREIGN KEY (supplier_id, merchant_id) REFERENCES suppliers (id, merchant_id),
    CONSTRAINT purchase_orders_warehouse_fk
        FOREIGN KEY (warehouse_id, merchant_id) REFERENCES warehouses (id, merchant_id),
    CONSTRAINT purchase_orders_dual_control_chk
        CHECK (approved_by IS NULL OR approved_by <> created_by),
    CONSTRAINT purchase_orders_no_uq UNIQUE (merchant_id, po_number),
    CONSTRAINT purchase_orders_tenant_uq UNIQUE (id, merchant_id)
);
CREATE INDEX IF NOT EXISTS purchase_orders_status_idx ON purchase_orders (merchant_id, status, order_date DESC);

-- 3. Purchase Order Line Items
CREATE TABLE IF NOT EXISTS purchase_order_items (
    id               uuid PRIMARY KEY,
    merchant_id      uuid          NOT NULL,
    po_id            uuid          NOT NULL,
    variant_id       uuid          NOT NULL,
    sku              varchar(100)  NOT NULL,
    ordered_qty      integer       NOT NULL CHECK (ordered_qty > 0),
    accepted_qty     integer       NOT NULL DEFAULT 0 CHECK (accepted_qty >= 0),
    damaged_qty      integer       NOT NULL DEFAULT 0 CHECK (damaged_qty >= 0),
    rejected_qty     integer       NOT NULL DEFAULT 0 CHECK (rejected_qty >= 0),
    outstanding_qty  integer       GENERATED ALWAYS AS (GREATEST(ordered_qty - accepted_qty, 0)) STORED,
    unit_cost        numeric(15,2) NOT NULL CHECK (unit_cost >= 0),
    discount_amount  numeric(15,2) NOT NULL DEFAULT 0 CHECK (discount_amount >= 0),
    tax_amount       numeric(15,2) NOT NULL DEFAULT 0 CHECK (tax_amount >= 0),
    line_total       numeric(16,2) NOT NULL CHECK (line_total >= 0),
    created_at       timestamptz   NOT NULL DEFAULT now(),
    updated_at       timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT purchase_order_items_po_fk
        FOREIGN KEY (po_id, merchant_id) REFERENCES purchase_orders (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT purchase_order_items_var_fk
        FOREIGN KEY (variant_id, merchant_id) REFERENCES product_variants (id, merchant_id),
    CONSTRAINT purchase_order_items_uq UNIQUE (po_id, variant_id),
    CONSTRAINT purchase_order_items_tenant_uq UNIQUE (id, merchant_id)
);

-- 4. Goods Receivings / GRN (Header)
CREATE TABLE IF NOT EXISTS goods_receivings (
    id                uuid PRIMARY KEY,
    merchant_id       uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    grn_number        varchar(60)  NOT NULL,
    po_id             uuid         NOT NULL,
    supplier_id       uuid         NOT NULL,
    warehouse_id      uuid         NOT NULL,
    location_id       uuid,
    receiving_date    date         NOT NULL DEFAULT CURRENT_DATE,
    photo_urls        jsonb        NOT NULL DEFAULT '[]'::jsonb,
    status            varchar(20)  NOT NULL DEFAULT 'DRAFT'
                      CHECK (status IN ('DRAFT', 'POSTED', 'CANCELLED')),
    notes             text,
    received_by       uuid REFERENCES users (id),
    posted_at         timestamptz,
    created_at        timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT goods_receivings_po_fk
        FOREIGN KEY (po_id, merchant_id) REFERENCES purchase_orders (id, merchant_id),
    CONSTRAINT goods_receivings_supplier_fk
        FOREIGN KEY (supplier_id, merchant_id) REFERENCES suppliers (id, merchant_id),
    CONSTRAINT goods_receivings_wh_fk
        FOREIGN KEY (warehouse_id, merchant_id) REFERENCES warehouses (id, merchant_id),
    CONSTRAINT goods_receivings_loc_fk
        FOREIGN KEY (location_id, merchant_id) REFERENCES warehouse_locations (id, merchant_id),
    CONSTRAINT goods_receivings_no_uq UNIQUE (merchant_id, grn_number),
    CONSTRAINT goods_receivings_tenant_uq UNIQUE (id, merchant_id)
);
CREATE INDEX IF NOT EXISTS goods_receivings_po_idx ON goods_receivings (merchant_id, po_id);

-- 5. Goods Receiving Line Items
--    Invarian: accepted_qty = current_received_qty - damaged_qty - rejected_qty (>= 0)
--    Hanya accepted_qty yang diposting ke Sellable Physical Stock & Available Stock.
CREATE TABLE IF NOT EXISTS goods_receiving_items (
    id                       uuid PRIMARY KEY,
    merchant_id              uuid         NOT NULL,
    grn_id                   uuid         NOT NULL,
    po_item_id               uuid         NOT NULL,
    variant_id               uuid         NOT NULL,
    sku                      varchar(100) NOT NULL,
    barcode                  varchar(100),
    ordered_qty              integer      NOT NULL CHECK (ordered_qty > 0),
    previously_received_qty  integer      NOT NULL DEFAULT 0 CHECK (previously_received_qty >= 0),
    current_received_qty     integer      NOT NULL CHECK (current_received_qty >= 0),
    damaged_qty              integer      NOT NULL DEFAULT 0 CHECK (damaged_qty >= 0),
    rejected_qty             integer      NOT NULL DEFAULT 0 CHECK (rejected_qty >= 0),
    accepted_qty             integer      GENERATED ALWAYS AS (current_received_qty - damaged_qty - rejected_qty) STORED,
    outstanding_qty          integer      NOT NULL DEFAULT 0 CHECK (outstanding_qty >= 0),
    ledger_entry_id          uuid REFERENCES inventory_ledger (id),
    created_at               timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT goods_receiving_items_grn_fk
        FOREIGN KEY (grn_id, merchant_id) REFERENCES goods_receivings (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT goods_receiving_items_po_item_fk
        FOREIGN KEY (po_item_id, merchant_id) REFERENCES purchase_order_items (id, merchant_id),
    CONSTRAINT goods_receiving_items_var_fk
        FOREIGN KEY (variant_id, merchant_id) REFERENCES product_variants (id, merchant_id),
    CONSTRAINT goods_receiving_items_valid_qty_chk
        CHECK (current_received_qty >= damaged_qty + rejected_qty)
);
