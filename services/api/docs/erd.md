# SENTRIX / PROViO Enterprise Database Schema (ERD) — Multi-Schema Architecture

PostgreSQL (`provio-db`) menjadi **Single Source of Truth** untuk seluruh autentikasi & otorisasi, persediaan omnichannel, pesanan terpadu, pemenuhan gudang, pengadaan barang, dan profitabilitas. Redis hanya dipakai untuk caching dan token rate-limit terdistribusi.

## Pemisahan 5 Domain Schema PostgreSQL (Migrasi `0001`–`0048`)

Seluruh tabel aplikasi, partisi, view, dan trigger function di `provio-db` dipisahkan ke dalam **5 domain schema** sesuai fungsi dan modul produk PROViO, sedangkan schema `public` hanya menyimpan ekstensi PostgreSQL (`pgcrypto`) serta fungsi utilitas bersama (`public.uuid_generate_v7()`).

Default `search_path` database dan connection pool (`pgxpool`):
```sql
SET search_path TO inventory, identity, commerce, procure, public;
```
*(Objek analitik pada schema `insight` selalu dipanggil secara eksplisit dengan prefiks `insight.<objek>`.)*

| Schema PostgreSQL | Modul / Area Fungsional | Cakupan Utama |
|---|---|---|
| **`identity`** | **Authentication, Authorization & Governance** | Akun user, OAuth SSO, OTP perangkat baru, sesi login, organisasi tenant (`merchants`), RBAC role & permission, akses per-Store & per-Modul (`SENTRIX`, `COMMERCE`, `PROCURE`, `INSIGHT`), undangan member via email, kebijakan *dual-control approval*, review akses berkala, serta `audit_logs` *append-only*. |
| **`commerce`** | **PROViO Commerce (Stores, Integrations, Orders & POS)** | Multi-Store (`seller_stores`), koneksi marketplace & OAuth vault (`sales_channels`, `channel_accounts`, `integrations`, `integration_stores`, `integration_credentials`, `*_partner_configs`), pesanan terpadu (`orders`, `order_items`, `order_payments`, `order_status_histories`, `marketplace_fee_details`), retur (`order_returns`), *order fulfillment* (`fulfillment_orders`, `shipments`, `shipment_items`), serta Mini POS & transaksi offline (`pos_registers`, `customers`, `offline_transactions`). |
| **`inventory`** | **PROViO Inventory (Catalog, Warehouse, Stock & Sync)** | Master katalog & pemetaan SKU, multi-gudang & bin, *Inventory Engine* & `inventory_ledger` terpartisi bulanan, *Stock Opname*, *Stock Adjustment*, *SyncHub*, *Demand Engine*, rekonsiliasi 3-arah, dan *Outbox/Inbox Event Bus*. |
| **`procure`** | **PROViO Procure (Purchasing & Costing)** | Master pemasok (`suppliers`), *Purchase Order* (`purchase_orders`, `purchase_order_items`), biaya tambahan *landed cost* (`purchase_order_costs`), penerimaan barang / GRN (`goods_receivings`, `goods_receiving_items`), pengaturan metode HPP (`cost_settings`), dan histori perubahan HPP varian (`variant_cost_history`). |
| **`insight`** | **PROViO Insight (Analytics & ProfitOS)** | Data warehouse analitik (`fact_order_lines`, `dim_products`, `product_cost`), biaya operasional & potongan platform (`costs`, `cost_categories`, `calculation_types`, `cost_source_types`), sinkronisasi iklan (`ads_*`, `ads_performance`), view analitik pesanan (`orders_detail`, `orders_detail_active`), *watermark* ETL (`batch_runs`, `batch_watermarks`), dan skor kelengkapan data (`data_quality`). |
| **`growth`** | **PROViO Growth (Marketing & AI Ads Automation)** | Multi-source AI Ads Automation, Unified Intelligence Snapshots, 7 tipe rekomendasi AI + bukti lintas-modul, *Profit Optimization Intelligence*, *Human-in-the-Loop Approval Center*, *Automation Rules & Guardrail Policies*, *12-Step Execution Service*, *Performance Evaluation*, dan `ads_audit_logs` *append-only*. |
| **`public`** | **Extensions & Shared Utilities** | Hanya ekstensi `pgcrypto` dan fungsi `public.uuid_generate_v7()` (**0 tabel aplikasi**). |

---

## Rincian Tabel, View, dan Fungsi per Schema

### 1. Schema `identity` (Autentikasi, Otorisasi, RBAC & Audit)
- **Tabel Utama (16)**:
  - Autentikasi & Sesi: `users`, `user_identities`, `user_trusted_devices`, `login_otp_challenges`, `sessions`, `oauth_states`
  - Tenant, RBAC & Invitasi: `merchants`, `merchant_roles`, `merchant_permissions`, `merchant_users`, `merchant_invitations`, `merchant_access_reviews`, `seller_user_store_access`, `channel_account_permissions`
  - Governance & Audit: `approval_settings`, `audit_logs`
- **Canonical Views (5)**: `sellers`, `seller_users`, `roles`, `permissions`, `store_users`
- **Trigger Function**: `identity.prevent_audit_logs_mutation()` (menjamin `audit_logs` *append-only* sesuai ISO/IEC 27001 A.8.15).

### 2. Schema `inventory` (PROViO Inventory — Omnichannel, Catalog, Inventory & Orders)
- **Tabel Utama & Partisi**:
  - **Store & Integrasi Kanal**: `seller_stores`, `store_settings`, `store_warehouses`, `sales_channels`, `channel_accounts`, `channel_connections`, `integrations`, `integration_providers`, `integration_capabilities`, `integration_stores`, `integration_credentials`, `shopee_partner_configs`, `loopa_partner_configs`
  - **Katalog & Pemetaan SKU**: `product_categories`, `products`, `product_variants`, `product_images`, `product_attributes`, `product_bundles`, `channel_products`, `channel_product_variants`, `channel_product_mappings`, `channel_sku_mappings`, `external_product_mappings`, `external_variant_mappings`, `external_sku_mappings`
  - **Gudang & Inventory Engine**: `warehouses`, `warehouse_locations`, `inventory_balances`, `inventory_items`, `inventory_ledger` *(partitioned by range `created_at` + partisi bulanan `inventory_ledger_YYYY_MM` & `inventory_ledger_default`)*, `inventory_reservations`, `stock_reservations`, `inventory_allocations`, `stock_allocations`, `inventory_channels`, `inventory_snapshots`, `channel_inventory_snapshots`, `inventory_forecasts`, `inventory_transfers`, `inventory_transfer_items`, `stock_movements`, `stock_adjustments`, `stock_opnames`, `stock_opname_items`, `stock_reconciliations`, `inventory_audit_logs`
  - **Pesanan Terpadu, Retur & Fulfillment**: `orders`, `order_items`, `order_payments`, `order_status_histories`, `order_returns`, `order_stock_deduction_state`, `channel_order_events`, `marketplace_fee_details`, `fulfillment_orders`, `shipments`, `shipment_items`
  - **SyncHub, Rekonsiliasi & Async Event Bus**: `sync_settings`, `sync_field_mappings`, `sync_jobs`, `sync_job_items`, `sync_attempts`, `sync_logs`, `sync_conflicts`, `sync_quarantine`, `sync_dead_letter_queue`, `inventory_sync_states`, `reconciliation_jobs`, `reconciliation_items`, `reconciliation_actions`, `report_jobs`, `report_snapshots`, `outbox_events`, `inbox_events`, `dead_letter_events`
- **Canonical Views (6)**: `stores`, `sku_mappings`, `channel_sync_logs`, `stock_sync_jobs`, `stock_sync_logs`, `warehouse_transfers`
- **Trigger Functions (4)**: `commerce.enforce_store_marketplace_limit()`, `inventory.inventory_ledger_append_only()`, `inventory.inventory_ledger_global_uniqueness()`, `commerce.sync_channel_connection_from_account()`

### 3. Schema `procure` (PROViO Procure — Purchasing, GRN & HPP)
- **Tabel Utama (8)**: `suppliers`, `purchase_orders`, `purchase_order_items`, `purchase_order_costs`, `goods_receivings`, `goods_receiving_items`, `cost_settings`, `variant_cost_history`
- **Canonical Views (3)**: `goods_receipts`, `goods_receipt_items`, `supplier_price_histories`

### 4. Schema `insight` (PROViO Insight — ProfitOS, Biaya, Ads & Data Warehouse)
- **Tabel Utama (14)**: `fact_order_lines`, `dim_products`, `product_cost`, `costs`, `cost_categories`, `calculation_types`, `cost_source_types`, `ads_daily`, `ads_campaigns`, `ads_campaign_daily`, `ads_sync`, `batch_runs`, `batch_watermarks`, `data_quality`
- **Views & Fungsi Analitik**: `insight.orders_detail`, `insight.orders_detail_active`, `insight.ads_performance`, `insight.ads_performance_between(date, date)`

### 5. Schema `growth` (PROViO Growth — Marketing & AI Ads Automation)
- **Tabel Utama (16, UUIDv7 & Tenant-Isolated)**: `ads_accounts`, `ads_stores`, `ads_campaigns`, `ads_campaign_snapshots`, `ads_intelligence_snapshots`, `ads_recommendations`, `ads_recommendation_evidence`, `ads_recommendation_actions`, `ads_approval_requests`, `ads_approval_history`, `ads_automation_rules`, `ads_automation_policies`, `ads_execution_jobs`, `ads_execution_logs`, `ads_performance_evaluations`, `ads_audit_logs`
- **Trigger Function**: `growth.prevent_ads_audit_logs_mutation()` (menjamin `growth.ads_audit_logs` *append-only*).

---

## Prinsip Utama Hierarki Bisnis & Invarian Stok

**One Seller (`identity.merchants`) → Multiple Stores (`commerce.seller_stores`) → Multiple Channels (`commerce.channel_accounts`) → Multiple Shared Warehouses (`inventory.warehouses`)**

$$\text{Sellable Stock} = \text{on\_hand} - \text{damaged} - \text{quarantined} - \text{locked}$$

$$\text{Available Stock} = \max\bigl(0,\ \text{Sellable Stock} - \text{reserved} - \text{safety\_stock}\bigr)$$

- **Allocated Stock** (`inventory.stock_allocations`) adalah jatah distribusi dari *Available Stock* ke masing-masing kanal dan **tidak mengurangi saldo fisik dua kali**.
- **Ledger Immutable** (`inventory.inventory_ledger`) dilindungi trigger `BEFORE UPDATE OR DELETE OR TRUNCATE`; koreksi wajib melalui jurnal pembalikan (`reverses_entry_id`) atau penyesuaian berpersetujuan ganda (`identity.approval_settings`).
