# SENTRIX

Central Inventory Management System (CIMS) omnichannel. SENTRIX memegang
master produk dan ledger inventori pusat (immutable), mengelola reservasi stok
pesanan, alokasi per kanal, sinkronisasi stok ke Shopee, dan rekonsiliasi.

Status: inti inventori, reservasi, sinkronisasi, dan rekonsiliasi berjalan dan
teruji terhadap PostgreSQL lokal. **Belum siap production**, lihat
[Batasan](#batasan-dan-pekerjaan-berikutnya) dan ADR-001 di
[architecture.md](services/api/docs/architecture.md).

## Struktur

```text
sentrix/
├── apps/web/                 Frontend Next.js 15 (App Router, TS, Tailwind, TanStack Query, RHF, Zod, Recharts)
└── services/api/             Backend Go (Clean Architecture)
    ├── cmd/api/              HTTP API (default :5001)
    ├── cmd/worker/           Worker: push stok ke Shopee + relay outbox
    ├── cmd/sentrixctl/       CLI operator: owner pertama, daftar toko, simpan credential (sandbox)
    ├── internal/domain/      ledger, allocation, mapping, identity, synchronization, reconciliation (tanpa I/O)
    ├── internal/application/ use case: stock (master data, ledger, reservasi), identity, catalog, inventory, synchronization, reconciliation
    ├── internal/ports/       interface repository, provider, messaging
    ├── internal/infrastructure/
    │   ├── persistence/postgres/   repository provio-db (pgx)
    │   ├── providers/shopee/       v2.product.update_stock, signer HMAC-SHA256
    │   ├── providers/loopa/        baca stok dari Loopa catalog-service
    │   ├── crypto/                 vault AES-256-GCM untuk credential
    │   └── messaging/              publisher event (log, pengganti broker)
    ├── internal/interfaces/http/   router, middleware auth/RBAC/audit/CSRF, handler
    ├── migrations/           0001–0009 (up/down) + tests/tenant_isolation.sql
    └── docs/                 architecture.md, erd.md, provider-verification.md
```

## Menjalankan secara lokal

Prasyarat: Go 1.25+, Node 20+, PostgreSQL 15+ dengan database `provio-db`.

```bash
# 1. Migrasi (urut 0001..0009), contoh dengan psql
for f in services/api/migrations/000*_*.up.sql; do
  psql "$SENTRIX_DATABASE_URL" -v ON_ERROR_STOP=1 --single-transaction -f "$f"
done

# 2. Variabel lingkungan (contoh lokal; jangan pakai nilai ini di production)
export SENTRIX_DATABASE_URL='postgres://USER:PASSWORD@127.0.0.1:5432/provio-db?sslmode=disable'
export SENTRIX_COOKIE_SECURE=false        # hanya untuk HTTP lokal

# 3. Owner pertama (password dibaca dari env, bukan argumen)
cd services/api
SENTRIX_BOOTSTRAP_PASSWORD='...' go run ./cmd/sentrixctl bootstrap-owner -merchant-name "Toko Saya" -email owner@example.com

# 4. API dan frontend
go run ./cmd/api                          # http://127.0.0.1:5001
cd ../../apps/web && npm install && npm run dev   # http://127.0.0.1:5000 (proxy /api/v1 -> 5001)
```

Worker (push ke Shopee) membutuhkan konfigurasi tambahan dan menolak berjalan
tanpa semuanya:

| Variabel | Keterangan |
|---|---|
| `SENTRIX_CREDENTIAL_KEYS` | `id:base64(32 byte)[,id2:...]` untuk enkripsi credential |
| `SENTRIX_CREDENTIAL_ACTIVE_KEY` | ID kunci aktif untuk enkripsi baru |
| `SHOPEE_PARTNER_ID`, `SHOPEE_PARTNER_KEY` | credential aplikasi Shopee |
| `SHOPEE_BASE_URL` | host sandbox atau production, tanpa default |
| `LOOPA_BASE_URL`, `LOOPA_INTERNAL_KEY` | opsional di API: refresh stok dari Loopa |

### Login dengan Google (opsional)

1. Google Cloud Console → APIs & Services → Credentials → *Create OAuth client ID*,
   tipe **Web application**.
2. *Authorized redirect URI*: `http://127.0.0.1:5000/api/v1/auth/google/callback`
   (production: `https://<domain>/api/v1/auth/google/callback`).
3. Jalankan API dengan:

| Variabel | Keterangan |
|---|---|
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | dari OAuth client di atas |
| `GOOGLE_REDIRECT_URL` | sama persis dengan redirect URI yang didaftarkan |
| `GOOGLE_ALLOWED_DOMAINS` | opsional, mis. `perusahaan.co.id` (hanya akun Google Workspace domain itu) |

Tidak ada pendaftaran otomatis: email Google harus sudah menjadi user SENTRIX.
Tambahkan dengan `go run ./cmd/sentrixctl add-member -merchant <ID> -email <email-google>`.
Login pertama menautkan akun Google ke user tersebut; login berikutnya dicocokkan
lewat Google subject.

Login tidak meminta Merchant ID. Setelah login, SENTRIX membuka merchant yang
terakhir dipakai akun itu (atau merchant pertamanya). Akun dengan akses ke
beberapa merchant dapat berpindah lewat pilihan merchant di header; perpindahan
membuat sesi baru dan mencabut sesi lama. Bila Google dikonfigurasi, halaman
login hanya menampilkan tombol Google; tanpa konfigurasi Google, login email dan
password tetap tersedia.

## Pengujian

```bash
cd services/api
go test ./...                                            # unit + HTTP
SENTRIX_TEST_DATABASE_URL="$SENTRIX_DATABASE_URL" go test -race ./...   # + integrasi PostgreSQL
psql "$SENTRIX_DATABASE_URL" -f migrations/tests/tenant_isolation.sql  # pemeriksaan constraint tenant

cd ../../apps/web
npm run typecheck && npm run lint && npm run build
```

## Dokumen

- [Arsitektur, status, dan keputusan terbuka](services/api/docs/architecture.md)
- [ERD provio-db](services/api/docs/erd.md)
- [Verifikasi kontrak provider](services/api/docs/provider-verification.md)

## Batasan dan pekerjaan berikutnya

- **Dua ledger untuk SKU yang juga dikelola Loopa** sampai Loopa mengirim
  pesanan ke SENTRIX dan menerima stok dari SENTRIX (ADR-001). Belum ada API
  kanal service-to-service maupun push stok ke Loopa.
- **Batch/serial, kondisi, kepemilikan, lokasi rak** belum didukung.

- **OAuth Shopee belum ada.** Endpoint OAuth belum diverifikasi terhadap
  dokumentasi resmi. Toko sandbox didaftarkan dengan `sentrixctl`.
- **Signing Shopee belum dikonfirmasi resmi.** Formula dicocokkan dengan dua
  implementasi independen; wajib diuji di sandbox Shopee.
- **Stok live Shopee belum dibaca.** `get_model_list`, `get_item_base_info`,
  `get_item_list`, `get_item_promotion` menunggu dokumen resmi.
- **Message broker belum dipilih.** Outbox dipublikasikan ke log terstruktur.
- **Belum ada:** konsumsi event pesanan Loopa (inbox), webhook, rate limiting
  login, reset password, Redis, OpenTelemetry/Prometheus, kebijakan retensi.
