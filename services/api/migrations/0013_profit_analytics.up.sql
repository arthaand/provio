-- =============================================================================
-- 0013_profit_analytics.up.sql
-- SENTRIX Profit Analytics, Shopee Escrow Reconciliation & Cost Management
--
-- Prinsip Akurasi:
--   1. Gross Sales = Harga jual sebelum diskon penjual.
--   2. Net Sales   = Gross Sales - Seller Discounts - Seller-funded Refunds (tanpa double counting).
--   3. COGS memakai snapshot harga modal historis (FIFO / WAC) saat transaksi terjadi,
--      sehingga perubahan harga beli di masa depan TIDAK mengubah histori profit masa lalu.
--   4. Pencairan dana (Escrow / Payout) direkonsiliasi terpisah dan BUKAN dianggap profit.
--   5. Transaksi yang biaya escrow-nya belum final ditandai ESTIMATED; setelah terverifikasi API -> CONFIRMED.
-- =============================================================================

-- 1. Orders, Order Items & Returns (Sumber Transaksi & Retur Omnichannel)
CREATE TABLE IF NOT EXISTS orders (
    id                  uuid PRIMARY KEY,
    merchant_id         uuid          NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    sales_channel_id    uuid          NOT NULL REFERENCES sales_channels (id),
    channel_account_id  uuid,
    warehouse_id        uuid,
    external_order_sn   varchar(120)  NOT NULL,
    order_status        varchar(30)   NOT NULL
                        CHECK (order_status IN ('UNPAID', 'READY_TO_SHIP', 'PROCESSED', 'SHIPPED', 'COMPLETED', 'IN_CANCEL', 'CANCELLED', 'TO_RETURN')),
    refund_status       varchar(30)   NOT NULL DEFAULT 'NONE'
                        CHECK (refund_status IN ('NONE', 'REQUESTED', 'PARTIAL_REFUNDED', 'FULL_REFUNDED')),
    currency            varchar(10)   NOT NULL DEFAULT 'IDR',
    buyer_paid_amount   numeric(16,2) NOT NULL DEFAULT 0 CHECK (buyer_paid_amount >= 0),
    order_date          timestamptz   NOT NULL,
    completed_at        timestamptz,
    created_at          timestamptz   NOT NULL DEFAULT now(),
    updated_at          timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT orders_channel_acc_fk
        FOREIGN KEY (channel_account_id, merchant_id) REFERENCES channel_accounts (id, merchant_id) ON DELETE SET NULL,
    CONSTRAINT orders_wh_fk
        FOREIGN KEY (warehouse_id, merchant_id) REFERENCES warehouses (id, merchant_id) ON DELETE SET NULL,
    CONSTRAINT orders_external_sn_uq UNIQUE (sales_channel_id, external_order_sn),
    CONSTRAINT orders_tenant_uq UNIQUE (id, merchant_id)
);
CREATE INDEX IF NOT EXISTS orders_merchant_date_idx ON orders (merchant_id, order_date DESC);

CREATE TABLE IF NOT EXISTS order_items (
    id                uuid PRIMARY KEY,
    merchant_id       uuid          NOT NULL,
    order_id          uuid          NOT NULL,
    product_id        uuid,
    variant_id        uuid,
    external_sku      varchar(120),
    internal_sku      varchar(100),
    product_name      varchar(300)  NOT NULL,
    variation_name    varchar(200),
    quantity          integer       NOT NULL CHECK (quantity > 0),
    original_price    numeric(15,2) NOT NULL CHECK (original_price >= 0),
    deal_price        numeric(15,2) NOT NULL CHECK (deal_price >= 0),
    seller_discount   numeric(15,2) NOT NULL DEFAULT 0 CHECK (seller_discount >= 0),
    created_at        timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT order_items_order_fk
        FOREIGN KEY (order_id, merchant_id) REFERENCES orders (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT order_items_product_fk
        FOREIGN KEY (product_id, merchant_id) REFERENCES products (id, merchant_id) ON DELETE SET NULL,
    CONSTRAINT order_items_variant_fk
        FOREIGN KEY (variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE SET NULL,
    CONSTRAINT order_items_tenant_uq UNIQUE (id, merchant_id)
);

CREATE TABLE IF NOT EXISTS returns (
    id                      uuid PRIMARY KEY,
    merchant_id             uuid          NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    order_id                uuid          NOT NULL,
    return_sn               varchar(120)  NOT NULL,
    seller_funded_refund    numeric(15,2) NOT NULL DEFAULT 0 CHECK (seller_funded_refund >= 0),
    platform_funded_refund  numeric(15,2) NOT NULL DEFAULT 0 CHECK (platform_funded_refund >= 0),
    return_handling_cost    numeric(15,2) NOT NULL DEFAULT 0 CHECK (return_handling_cost >= 0),
    status                  varchar(30)   NOT NULL DEFAULT 'ACCEPTED'
                            CHECK (status IN ('REQUESTED', 'ACCEPTED', 'DISPUTED', 'CANCELLED')),
    occurred_at             timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT returns_order_fk
        FOREIGN KEY (order_id, merchant_id) REFERENCES orders (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT returns_sn_uq UNIQUE (merchant_id, return_sn),
    CONSTRAINT returns_tenant_uq UNIQUE (id, merchant_id)
);

-- 2. Historical Product Cost History (Sumber COGS dari Purchase Management & Ledger)
CREATE TABLE IF NOT EXISTS product_cost_history (
    id                 uuid PRIMARY KEY,
    merchant_id        uuid          NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    product_id         uuid,
    variant_id         uuid          NOT NULL,
    purchase_order_id  uuid,
    ledger_entry_id    uuid REFERENCES inventory_ledger (id),
    costing_method     varchar(20)   NOT NULL CHECK (costing_method IN ('WAC', 'FIFO')),
    quantity           integer       NOT NULL CHECK (quantity > 0),
    unit_cost          numeric(15,2) NOT NULL CHECK (unit_cost >= 0),
    effective_from     timestamptz   NOT NULL DEFAULT now(),
    created_at         timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT product_cost_history_prod_fk
        FOREIGN KEY (product_id, merchant_id) REFERENCES products (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT product_cost_history_var_fk
        FOREIGN KEY (variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT product_cost_history_po_fk
        FOREIGN KEY (purchase_order_id, merchant_id) REFERENCES purchase_orders (id, merchant_id) ON DELETE SET NULL
);
CREATE INDEX IF NOT EXISTS product_cost_history_lookup_idx
    ON product_cost_history (merchant_id, variant_id, effective_from DESC);

-- 3. Expense Categories, Business Expenses & Advertising Costs
CREATE TABLE IF NOT EXISTS expense_categories (
    id           uuid PRIMARY KEY,
    merchant_id  uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    code         varchar(40)  NOT NULL
                 CHECK (code IN ('ADVERTISING', 'PACKAGING', 'SHIPPING', 'OPERATIONAL', 'RETURN_HANDLING', 'OTHER')),
    name         varchar(100) NOT NULL,
    is_direct    boolean      NOT NULL DEFAULT false,
    created_at   timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT expense_categories_code_uq UNIQUE (merchant_id, code),
    CONSTRAINT expense_categories_tenant_uq UNIQUE (id, merchant_id)
);

CREATE TABLE IF NOT EXISTS business_expenses (
    id                  uuid PRIMARY KEY,
    merchant_id         uuid          NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    category_code       varchar(40)   NOT NULL
                        CHECK (category_code IN ('ADVERTISING', 'PACKAGING', 'SHIPPING', 'OPERATIONAL', 'RETURN_HANDLING', 'OTHER')),
    expense_date        date          NOT NULL,
    amount              numeric(16,2) NOT NULL CHECK (amount >= 0),
    allocation_method   varchar(30)   NOT NULL DEFAULT 'DIRECT'
                        CHECK (allocation_method IN ('DIRECT', 'NET_SALES_RATIO', 'ORDER_COUNT')),
    related_order_id    uuid,
    related_variant_id  uuid,
    sales_channel_id    uuid REFERENCES sales_channels (id),
    channel_account_id  uuid,
    attachment_name     varchar(255),
    notes               varchar(500),
    created_by          uuid REFERENCES users (id),
    created_at          timestamptz   NOT NULL DEFAULT now(),
    updated_at          timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT business_expenses_order_fk
        FOREIGN KEY (related_order_id, merchant_id) REFERENCES orders (id, merchant_id) ON DELETE SET NULL,
    CONSTRAINT business_expenses_var_fk
        FOREIGN KEY (related_variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE SET NULL,
    CONSTRAINT business_expenses_acc_fk
        FOREIGN KEY (channel_account_id, merchant_id) REFERENCES channel_accounts (id, merchant_id) ON DELETE SET NULL,
    CONSTRAINT business_expenses_tenant_uq UNIQUE (id, merchant_id)
);
CREATE INDEX IF NOT EXISTS business_expenses_date_idx ON business_expenses (merchant_id, expense_date DESC);

CREATE TABLE IF NOT EXISTS advertising_costs (
    id                  uuid PRIMARY KEY,
    merchant_id         uuid          NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    sales_channel_id    uuid          NOT NULL REFERENCES sales_channels (id),
    channel_account_id  uuid,
    variant_id          uuid,
    campaign_name       varchar(200)  NOT NULL,
    spend_date          date          NOT NULL,
    ad_spend            numeric(16,2) NOT NULL CHECK (ad_spend >= 0),
    attributed_orders   integer       NOT NULL DEFAULT 0 CHECK (attributed_orders >= 0),
    source              varchar(20)   NOT NULL DEFAULT 'MANUAL' CHECK (source IN ('API', 'MANUAL', 'IMPORT')),
    created_at          timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT advertising_costs_acc_fk
        FOREIGN KEY (channel_account_id, merchant_id) REFERENCES channel_accounts (id, merchant_id) ON DELETE SET NULL,
    CONSTRAINT advertising_costs_var_fk
        FOREIGN KEY (variant_id, merchant_id) REFERENCES product_variants (id, merchant_id) ON DELETE SET NULL
);

-- 4. Marketplace Fee Details (Data Aktual API Escrow / Income)
CREATE TABLE IF NOT EXISTS marketplace_fee_details (
    id                       uuid PRIMARY KEY,
    merchant_id              uuid          NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    order_id                 uuid          NOT NULL,
    sales_channel_id         uuid          NOT NULL REFERENCES sales_channels (id),
    source_endpoint          varchar(80)   NOT NULL, -- get_escrow_detail, get_income_detail, ...
    commission_fee           numeric(15,2) NOT NULL DEFAULT 0 CHECK (commission_fee >= 0),
    service_fee              numeric(15,2) NOT NULL DEFAULT 0 CHECK (service_fee >= 0),
    seller_transaction_fee   numeric(15,2) NOT NULL DEFAULT 0 CHECK (seller_transaction_fee >= 0),
    seller_discount          numeric(15,2) NOT NULL DEFAULT 0 CHECK (seller_discount >= 0),
    shipping_fee             numeric(15,2) NOT NULL DEFAULT 0 CHECK (shipping_fee >= 0),
    shipping_rebate          numeric(15,2) NOT NULL DEFAULT 0 CHECK (shipping_rebate >= 0),
    seller_shipping_net      numeric(15,2) GENERATED ALWAYS AS (GREATEST(shipping_fee - shipping_rebate, 0)) STORED,
    other_charges            numeric(15,2) NOT NULL DEFAULT 0 CHECK (other_charges >= 0),
    refund_amount            numeric(15,2) NOT NULL DEFAULT 0 CHECK (refund_amount >= 0),
    escrow_amount            numeric(16,2),
    actual_payout_amount     numeric(16,2),
    verification_status      varchar(20)   NOT NULL DEFAULT 'CONFIRMED'
                             CHECK (verification_status IN ('ESTIMATED', 'CONFIRMED')),
    synced_at                timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT marketplace_fee_details_order_fk
        FOREIGN KEY (order_id, merchant_id) REFERENCES orders (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT marketplace_fee_details_order_uq UNIQUE (order_id)
);

-- 5. Profit Transactions, Items & Cost Breakdowns (Snapshot Immutable pada Saat Perhitungan)
CREATE TABLE IF NOT EXISTS profit_transactions (
    id                      uuid PRIMARY KEY,
    merchant_id             uuid          NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    order_id                uuid          NOT NULL,
    sales_channel_id        uuid          NOT NULL REFERENCES sales_channels (id),
    channel_account_id      uuid,
    return_id               uuid,
    costing_method          varchar(20)   NOT NULL CHECK (costing_method IN ('WAC', 'FIFO')),
    gross_sales             numeric(16,2) NOT NULL CHECK (gross_sales >= 0),
    seller_discounts        numeric(16,2) NOT NULL DEFAULT 0 CHECK (seller_discounts >= 0),
    seller_funded_refunds   numeric(16,2) NOT NULL DEFAULT 0 CHECK (seller_funded_refunds >= 0),
    net_sales               numeric(16,2) NOT NULL,
    total_cogs              numeric(16,2) NOT NULL DEFAULT 0 CHECK (total_cogs >= 0),
    gross_profit            numeric(16,2) NOT NULL,
    marketplace_fees        numeric(16,2) NOT NULL DEFAULT 0 CHECK (marketplace_fees >= 0),
    advertising_cost        numeric(16,2) NOT NULL DEFAULT 0 CHECK (advertising_cost >= 0),
    shipping_expenses       numeric(16,2) NOT NULL DEFAULT 0 CHECK (shipping_expenses >= 0),
    direct_other_expenses   numeric(16,2) NOT NULL DEFAULT 0 CHECK (direct_other_expenses >= 0),
    contribution_profit     numeric(16,2) NOT NULL, -- Profit per order sebelum overhead bersama
    allocated_overhead      numeric(16,2) NOT NULL DEFAULT 0 CHECK (allocated_overhead >= 0),
    net_profit              numeric(16,2) NOT NULL, -- Setelah alokasi overhead
    net_profit_margin_pct   numeric(8,2)  NOT NULL DEFAULT 0,
    escrow_amount           numeric(16,2),          -- Hanya untuk rekonsiliasi kas, BUKAN profit
    actual_payout_amount    numeric(16,2),
    verification_status     varchar(20)   NOT NULL DEFAULT 'ESTIMATED'
                            CHECK (verification_status IN ('ESTIMATED', 'CONFIRMED')),
    reconciliation_status   varchar(20)   NOT NULL DEFAULT 'PENDING'
                            CHECK (reconciliation_status IN ('PENDING', 'MATCHED', 'DISCREPANCY')),
    calculated_at           timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT profit_transactions_order_fk
        FOREIGN KEY (order_id, merchant_id) REFERENCES orders (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT profit_transactions_acc_fk
        FOREIGN KEY (channel_account_id, merchant_id) REFERENCES channel_accounts (id, merchant_id) ON DELETE SET NULL,
    CONSTRAINT profit_transactions_ret_fk
        FOREIGN KEY (return_id, merchant_id) REFERENCES returns (id, merchant_id) ON DELETE SET NULL,
    CONSTRAINT profit_transactions_order_uq UNIQUE (order_id),
    CONSTRAINT profit_transactions_tenant_uq UNIQUE (id, merchant_id)
);
CREATE INDEX IF NOT EXISTS profit_transactions_merchant_calc_idx
    ON profit_transactions (merchant_id, verification_status, calculated_at DESC);

CREATE TABLE IF NOT EXISTS profit_transaction_items (
    id                    uuid PRIMARY KEY,
    merchant_id           uuid          NOT NULL,
    profit_transaction_id uuid          NOT NULL,
    order_item_id         uuid          NOT NULL,
    product_id            uuid,
    variant_id            uuid,
    sku                   varchar(100)  NOT NULL,
    quantity_sold         integer       NOT NULL CHECK (quantity_sold > 0),
    unit_selling_price    numeric(15,2) NOT NULL CHECK (unit_selling_price >= 0),
    seller_discount       numeric(15,2) NOT NULL DEFAULT 0 CHECK (seller_discount >= 0),
    historical_unit_cost  numeric(15,2) NOT NULL CHECK (historical_unit_cost >= 0), -- Snapshot HPP saat transaksi
    line_cogs             numeric(16,2) NOT NULL CHECK (line_cogs >= 0),
    line_gross_profit     numeric(16,2) NOT NULL,
    CONSTRAINT profit_transaction_items_pt_fk
        FOREIGN KEY (profit_transaction_id, merchant_id) REFERENCES profit_transactions (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT profit_transaction_items_oi_fk
        FOREIGN KEY (order_item_id, merchant_id) REFERENCES order_items (id, merchant_id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS profit_cost_breakdowns (
    id                    uuid PRIMARY KEY,
    merchant_id           uuid          NOT NULL,
    profit_transaction_id uuid          NOT NULL,
    cost_group            varchar(40)   NOT NULL
                          CHECK (cost_group IN ('COGS', 'MARKETPLACE_FEE', 'ADVERTISING', 'SHIPPING', 'PACKAGING', 'RETURN_HANDLING', 'OVERHEAD_ALLOCATION', 'OTHER')),
    component_code        varchar(60)   NOT NULL,
    amount                numeric(15,2) NOT NULL CHECK (amount >= 0),
    is_estimated          boolean       NOT NULL DEFAULT false,
    source_reference      varchar(120),
    CONSTRAINT profit_cost_breakdowns_pt_fk
        FOREIGN KEY (profit_transaction_id, merchant_id) REFERENCES profit_transactions (id, merchant_id) ON DELETE CASCADE
);

-- 6. Profit Calculation Logs & Shopee Order/Escrow Sync Jobs
CREATE TABLE IF NOT EXISTS profit_calculation_logs (
    id                    uuid PRIMARY KEY,
    merchant_id           uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    profit_transaction_id uuid,
    trigger_source        varchar(40)  NOT NULL, -- ORDER_WEBHOOK, ESCROW_SYNC, COST_ALLOCATION, MANUAL_RECALC
    formula_version       varchar(20)  NOT NULL DEFAULT 'v1.0',
    verification_before   varchar(20),
    verification_after    varchar(20)  NOT NULL,
    detail                jsonb        NOT NULL DEFAULT '{}'::jsonb,
    created_at            timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT profit_calculation_logs_pt_fk
        FOREIGN KEY (profit_transaction_id, merchant_id) REFERENCES profit_transactions (id, merchant_id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS profit_sync_jobs (
    id                  uuid PRIMARY KEY,
    merchant_id         uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    sales_channel_id    uuid         NOT NULL REFERENCES sales_channels (id),
    channel_account_id  uuid,
    job_type            varchar(40)  NOT NULL
                        CHECK (job_type IN ('ORDER_SYNC', 'ESCROW_SYNC', 'INCOME_STATEMENT_SYNC', 'HISTORICAL_IMPORT')),
    range_from          timestamptz  NOT NULL,
    range_to            timestamptz  NOT NULL,
    status              varchar(25)  NOT NULL DEFAULT 'PENDING'
                        CHECK (status IN ('PENDING', 'RUNNING', 'SUCCEEDED', 'PARTIALLY_FAILED', 'FAILED')),
    idempotency_key     varchar(200) NOT NULL,
    orders_fetched      integer      NOT NULL DEFAULT 0,
    escrows_confirmed   integer      NOT NULL DEFAULT 0,
    attempt_count       integer      NOT NULL DEFAULT 0,
    max_attempts        integer      NOT NULL DEFAULT 5,
    next_attempt_at     timestamptz,
    error_summary       varchar(500),
    created_at          timestamptz  NOT NULL DEFAULT now(),
    finished_at         timestamptz,
    CONSTRAINT profit_sync_jobs_acc_fk
        FOREIGN KEY (channel_account_id, merchant_id) REFERENCES channel_accounts (id, merchant_id) ON DELETE SET NULL,
    CONSTRAINT profit_sync_jobs_idem_uq UNIQUE (merchant_id, idempotency_key)
);
