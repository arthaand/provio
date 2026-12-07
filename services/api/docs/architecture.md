# SENTRIX — Arsitektur

Dokumen ini menggambarkan kondisi kode saat ini. Kontrak provider dan bukti
verifikasinya ada di [provider-verification.md](provider-verification.md).

## 0. Keputusan arsitektur: SENTRIX sebagai Central Inventory (ADR-001)

**Konteks.** Spesifikasi awal menetapkan Loopa sebagai pemilik inventory ledger
dan melarang SENTRIX menjadi sumber kebenaran kedua. Master prompt CIMS
menggantinya: SENTRIX menjadi pemilik data inventori omnichannel dengan ledger
pusat, dan semua perubahan stok melewati Inventory Core SENTRIX.

**Keputusan.**

- SKU yang terdaftar di master produk SENTRIX (`product_variants`) **dikelola
  ledger**: stoknya hanya berubah lewat `inventory_ledger`. Snapshot manual dan
  refresh dari Loopa ditolak untuk SKU tersebut (`ErrPrecondition`).
- SKU yang belum terdaftar tetap berjalan dalam **mode observasi** (model lama):
  snapshot manual atau dari Loopa. Ini jalur migrasi, bukan model akhir.
- Loopa, Shopee, dan kanal lain menjadi **kanal**: menerima stok yang
  dipublikasikan dan mengirim pesanan (reservasi) ke SENTRIX.

**Konsekuensi yang belum terselesaikan.**

- `loopa/catalog-service` masih memiliki ledger dan reservasinya sendiri. Untuk
  SKU yang dikelola di kedua sistem akan ada dua ledger sampai Loopa mengirim
  pesanannya ke SENTRIX (`POST /api/v1/reservations`) dan menerima stok dari
  SENTRIX. Itu membutuhkan perubahan di Loopa (di luar lingkup SENTRIX) dan
  autentikasi service-to-service untuk kanal (belum dibuat).
- Push stok ke Loopa (`POST /api/v1/inventory/stock` di catalog-service) belum
  diimplementasikan; semantik endpoint itu perlu diverifikasi dulu.

## 1. Prinsip

1. **Single source of truth**: ledger SENTRIX untuk SKU yang dikelola; saldo
   (`inventory_balances`) adalah proyeksi ledger.
2. **Ledger immutable**: trigger database menolak `UPDATE`, `DELETE`, `TRUNCATE`.
   Koreksi memakai reversal (satu kali per entri, dijaga unique index) atau adjustment.
   Penghapusan data tenant hanya lewat purge eksplisit (`sentrix.allow_ledger_purge`).
3. **Idempotent**: setiap movement dan reservasi wajib `idempotency_key`
   (unik per tenant). Pengulangan mengembalikan hasil yang sama (`replayed`).
4. **Atomik**: saldo dikunci `SELECT ... FOR UPDATE` dalam urutan tetap; movement,
   saldo, proyeksi, dan event outbox ditulis dalam satu transaksi.
5. **Reservation-based**: penjualan melewati reserve → commit/release/expire.
6. **Event-driven**: perubahan saldo menerbitkan `InventoryBalanceChanged` lewat
   outbox; konsumen idempotent dengan deduplikasi inbox.
7. **Isolasi tenant**: foreign key komposit `(id, merchant_id)`; filter tenant dari sesi.
8. **Integrasi terverifikasi**: hanya kontrak yang terverifikasi yang aktif.
   SENTRIX tidak mengakses database Loopa/Shopee.

## 2. Komponen

```mermaid
flowchart TB
    subgraph SENTRIX
        WEB[apps/web · Next.js]
        API[cmd/api · REST /api/v1]
        WORKER[cmd/worker]
        DB[(provio-db)]
    end
    WEB -->|proxy, cookie HttpOnly| API
    API -->|master data, movement, reservasi| CORE[Inventory Core + Ledger]
    CORE --> DB
    CORE -->|outbox: InventoryBalanceChanged| WORKER
    WORKER -->|channel updater + inbox| SYNC[sync job]
    WORKER -->|v2.product.update_stock| SHP[Shopee]
    WORKER -->|expire reservasi| CORE
    API -.->|mode observasi: baca stok| LOOPA[Loopa catalog-service]
```

## 3. Bounded context dan lokasi kode

| Context (master prompt) | Domain | Application | Endpoint |
|---|---|---|---|
| Master data (produk, varian, gudang) | — | `application/stock` | `/warehouses`, `/products` |
| Inventory Core + Ledger + Movement | `domain/ledger` | `application/stock` | `/inventory/movements`, `/inventory/transfers`, `/inventory/ledger`, `/inventory/balances` |
| Stock Reservation / Order Inventory | `domain/ledger` | `application/stock` | `/reservations` |
| Returns Inventory | `CUSTOMER_RETURN`, `SUPPLIER_RETURN` | `application/stock` | `/inventory/movements` |
| Stock Allocation | `domain/allocation` | `application/inventory` | `/inventory/{sku}/allocations` |
| Channel Integration / Sync | `domain/synchronization` | `application/synchronization` | `/synchronizations`, `/sync-logs` |
| Reconciliation | `domain/reconciliation` | `application/reconciliation` | `/reconciliations` |
| Notification | — | belum dibuat | — |

## 4. Metrik dan rumus stok

| Metrik | Definisi |
|---|---|
| On Hand | stok fisik layak jual tercatat di gudang |
| Reserved | bagian On Hand yang ditahan reservasi PENDING |
| Damaged | stok rusak, **tidak** termasuk On Hand |
| Incoming | stok dalam penerimaan, tidak termasuk On Hand (belum ada movement yang memakainya) |
| Safety Stock | kebijakan per gudang+varian, bukan movement |
| **Available to Sell** | `max(0, OnHand − Reserved − SafetyStock)` |
| Oversold | `max(0, Reserved − OnHand)` — terjadi bila stok hilang setelah direservasi |

Contoh spesifikasi: 100 − 10 − 5 = 85.

Pengaruh movement terhadap bucket: `domain/ledger/ledger.go` (`DeltasFor`).
Contoh: `SALES_COMMIT` = OnHand −q, Reserved −q; `STOCK_DAMAGE` = OnHand −q, Damaged +q.
`SALES_RESERVATION`, `SALES_COMMIT`, `RESERVATION_RELEASE` hanya lewat mesin reservasi;
`STOCK_TRANSFER_IN/OUT` hanya lewat transfer (pasangan atomik, hanya stok bebas
`OnHand − Reserved`). `OPENING_BALANCE` hanya boleh sebagai entri pertama.

## 5. Mesin reservasi

New order → validasi → kunci saldo → `CanReserve` (tanpa reservasi sebagian) →
entri `SALES_RESERVATION` + baris reservasi → proyeksi + event → worker membuat
push ke kanal.

Status: `PENDING` → `COMMITTED` (SALES_COMMIT) | `RELEASED` | `EXPIRED`
(RESERVATION_RELEASE). Master prompt terpotong setelah `PENDING`; status lain
mengikuti siklus reserve/commit/release standar. Transisi berulang ke status yang
sama adalah no-op; transisi dari status final ditolak. Worker melepas reservasi
yang lewat `expires_at` (default 30 menit, maks. 7 hari).

Uji konkurensi: 20 reservasi paralel @5 unit pada stok tersedia 85 → tepat 17 berhasil.

## 6. Publikasi stok ke kanal

Perubahan saldo → proyeksi `inventory_snapshots` (sumber `LEDGER`) → event →
`ChannelStockUpdater` → `RequestStockPush` (idempotent). Kuantitas memakai
**alokasi efektif**: bila stok turun di bawah alokasi yang dikonfigurasi, setiap
kanal diturunkan proporsional (floor) sehingga total publikasi tidak pernah
melebihi stok. Validasi konfigurasi alokasi tetap menolak over-allocation.

Detail job sinkronisasi (lease, serialisasi per SKU, retry, konflik) sama seperti
sebelumnya; lihat `infrastructure/persistence/postgres/sync.go`.

## 7. Keamanan

- Password PBKDF2-SHA256 600k; sesi token acak, hash disimpan; cookie
  `HttpOnly`/`SameSite=Strict`/`Secure`; CSRF via wajib JSON.
- RBAC default deny. Izin baru: `catalog:read`, `catalog:write` (master data);
  movement dan reservasi memakai `inventory:write`.
- Credential AES-256-GCM dengan AAD per tenant/toko/versi; error transport tanpa URL.
- Audit untuk setiap mutasi terautentikasi (termasuk 403); ledger menyimpan aktor
  dan alasan setiap pergerakan.

## 8. Status

| Area | Status |
|---|---|
| Master produk/varian/gudang | Selesai, teruji |
| Ledger immutable + movement + transfer + reversal | Selesai, teruji (termasuk trigger DB) |
| Reservasi + expiry + konkurensi | Selesai, teruji |
| Proyeksi ke alokasi/sinkronisasi + event → push kanal | Selesai, teruji |
| Pemetaan, alokasi, sinkronisasi Shopee, rekonsiliasi | Selesai (fase sebelumnya) |
| Frontend (16 halaman) | Typecheck, lint, build, uji render dengan sesi nyata. Belum diuji di browser sungguhan |
| Batch/serial, kondisi, kepemilikan, lokasi rak | Belum; produk dengan tracking BATCH/SERIAL ditolak |
| API kanal (service-to-service) untuk Loopa/POS/website | Belum |
| Push stok ke Loopa; Loopa mengirim pesanan ke SENTRIX | Belum (lihat ADR-001) |
| OAuth Shopee, baca stok live Shopee | Menunggu dokumen resmi |
| Notification Service, Redis, broker, OTel/Prometheus, rate limit login | Belum |

Port default: web `5000`, API `5001` (8080 dan 8071–8095 dipakai layanan Loopa di mesin pengembangan).

## 9. PROViO Insight (modul analitik dari PROViO)

Modul analitik PROViO (SalesPro, OpsCore, AdEngine, ProfitOS, RiskGuard, Proses Data, Upload Produk) dipindahkan ke SENTRIX sebagai workspace **PROViO Insight**.

- **Database:** skema terpisah `insight` (migrasi `0023_insight_schema`, juga diterapkan idempoten saat API start): `orders_detail`, `ads_performance` (view atas data Shopee Ads Open API `shopee_ads_*`; upload CSV iklan dihapus), `product_cost`, `costs`, `cost_categories`, `calculation_types`, `cost_source_types`. Kolom `user_id` PROViO diganti `merchant_id uuid` (FK `merchants`, `ON DELETE CASCADE`).
- **Backend:** `internal/insight` (SQL PROViO dipertahankan). `TenantDB` membungkus setiap tabel `insight.*` dengan subquery `WHERE merchant_id = …` dari konteks; query tanpa merchant UUID yang valid ditolak. Route `/api/v1/insight/*` (baca: `integrations:read`, tulis/upload: `integrations:write`). Hanya `/api/v1/insight/etl/upload` dan `/api/v1/insight/product-cost/upload` yang menerima `multipart/form-data`, dan wajib header `X-Requested-With: XMLHttpRequest`.
- **Frontend:** halaman PROViO di `apps/web/src/app/(dashboard)/insight/**` (JS asli), jembatan auth `features/insight/auth-context.js` (sesi SENTRIX, bukan JWT PROViO), CSS PROViO di-scope ke `.pv-scope` (`scripts/scope-insight-css.cjs`).
- **Batch analitik (gudang data `insight`):** `internal/insight/batch.go` mengisi `insight.dim_products` (product_variants/products + harga PO terakhir), `insight.fact_order_lines` (semua pesanan Unified Order Management: satu baris per item, label status ekspor Shopee, waktu WIB, ongkir, voucher, escrow, dan `line_share` untuk alokasi), biaya produk `insight.product_cost` (sumber `SENTRIX` dari harga modal Master SKU / PO terakhir; baris `UPLOAD` dari Upload Produk selalu menang), dan `insight.data_quality` (kelengkapan data). `insight.orders_detail` kini **view** di atas `fact_order_lines` dengan kolom ekspor Shopee yang dibaca query PROViO, dan **hanya memuat pesanan berstatus Selesai (`COMPLETED`)**: semua analitik PROViO Insight memakai pesanan selesai saja, sementara fact tetap menyimpan semua status. Jalan otomatis tiap 2 menit (incremental per `orders.updated_at`, watermark di `insight.batch_watermarks`) dan muat ulang penuh tiap 6 jam; satu transaksi + advisory lock per merchant; riwayat di `insight.batch_runs` (30 hari). API: `GET /api/v1/insight/batch/status`, `POST /api/v1/insight/batch/run` (`{"mode":"INCREMENTAL"|"FULL"}`). Halaman Penjualan menampilkan status batch dan panel Kelengkapan Data.
- **Pengayaan Unified Order (migrasi `0026`):** sync Shopee kini meminta `shipping_carrier`, `pickup_done_time`, `package_list`, `cancel_by`, `buyer_cancel_reason`, `estimated_shipping_fee`, `actual_shipping_fee`, `order_chargeable_weight_gram` (plus `ship_by_date`, `days_to_ship`, `update_time`) dari `get_order_detail` dan voucher/koin/ongkir dari `get_escrow_detail`, disimpan di kolom baru `orders`, `order_items.weight_grams`, `marketplace_fee_details`. Batas 500 pesanan per sinkronisasi historis dinaikkan ke 20.000 (dulu pesanan > 15 hari tidak pernah ikut). Tidak tersedia dengan izin aplikasi Shopee saat ini: nomor resi, data retur rinci, alamat (disamarkan), data iklan (tetap unggah CSV).
- **Data lama:** `sentrixctl import-provio-insight -list` lalu `-provio-user ID -merchant UUID [-dry-run]` (butuh `PROVIO_DATABASE_URL`).
- **Tidak dipindahkan:** fitur SaaS PROViO (billing/Midtrans, kuota, topup, backoffice, blog, tiket, feedback, login/registrasi PROViO). SENTRIX memakai akun, peran, dan pengaturan miliknya sendiri.

## 10. Profit Analytics dihapus

Menu Profit Analytics (`/profit/*`) beserta tabelnya (`profit_*`, `business_expenses`, `expense_categories`, `advertising_costs`, `product_cost_history`, `returns`; migrasi `0025`) dihapus. Analisis profit ada di PROViO Insight (ProfitOS). Data penjualan untuk Consolidated Analytics, Stores, dan Purchase kini dari `GET /api/v1/sales/orders` (hook `useSalesOrders`).
