# Verifikasi Kontrak Provider

Spesifikasi mewajibkan setiap endpoint diverifikasi sebelum dipakai. Tabel ini
mencatat sumber verifikasi tiap kontrak. Status di sini sama dengan isi
`integration_capabilities` (migrasi `0006`).

## Shopee

| Kemampuan | Endpoint | Status | Sumber |
|---|---|---|---|
| STOCK_UPDATE | `POST /api/v2/product/update_stock` | **SUPPORTED** | Dokumen resmi `v2.product.update_stock` yang diberikan pemilik proyek (parameter, response, dan tabel error code) |
| Signing | HMAC-SHA256 | **Belum resmi** | Dicocokkan dengan dua implementasi independen (lihat di bawah). Wajib dikonfirmasi di sandbox |
| OAUTH | `auth_partner`, `token/get`, `access_token/get` | VERIFICATION_REQUIRED | Belum ada dokumen resmi |
| PRODUCT_LIST | `product.get_item_list` | VERIFICATION_REQUIRED | Hanya sumber pihak ketiga |
| STOCK_READ | `product.get_item_base_info`, `product.get_model_list` | VERIFICATION_REQUIRED | Hanya sumber pihak ketiga |
| PROMOTION_STOCK_READ | `product.get_item_promotion` | VERIFICATION_REQUIRED | Hanya sumber pihak ketiga |
| WEBHOOK | — | VERIFICATION_REQUIRED | — |
| PRODUCT_SKU_UPDATE | `product.update_item` (`item_sku`), `product.update_model` (`model[].model_id`, `model[].model_sku`) | VERIFICATION_REQUIRED | Hanya sumber pihak ketiga. Diimbangi verifikasi hasil: setelah update, `get_model_list` dibaca ulang dan push gagal bila ada `model_sku` yang tidak sama |

### update_stock: hal yang diterapkan dari dokumen resmi

- Satu `item_id` per panggilan; `stock_list` 1–50 model; `model_id` 0 untuk item tanpa model.
- Hanya `seller_stock` yang diperbarui. `location_id` wajib bila toko punya beberapa gudang.
- Total stok harus ≥ reserved stock (termasuk stok promosi).
- Response HTTP 200 bisa berisi error atau `failure_list` per model; `-` berarti kosong.
- Satu error code (`error_param`, `error_auth`) dipakai untuk beberapa penyebab, jadi
  klasifikasi juga membaca teks pesan. Lihat `providers/shopee/stock.go`.

### update_model: cara SENTRIX memakainya

- Dipakai Product Sync Sentrix → Shopee bila field `sku` dipilih, setelah `update_item` mengirim `item_sku`.
- Hanya `model_sku` yang dikirim; maksimal 50 model per panggilan (dipecah bila lebih), SKU 1–100 karakter.
- Item tanpa model (`model_id` 0) cukup memakai `item_sku`.
- Karena bentuk response belum diverifikasi, keberhasilan ditentukan dengan membaca ulang
  `get_model_list`. Mapping (`channel_product_mappings.external_sku`) hanya diubah untuk model
  yang SKU-nya terbukti sudah tersimpan di Shopee. Lihat `synchub/adapters.go` (`pushShopeeVariantSKUs`).

### Signing (VERIFIKASI)

`hex(HMAC-SHA256(partner_key, partner_id + api_path + timestamp + access_token + shop_id))`,
`api_path` termasuk `/api/v2`. Sumber pembanding:

1. Loopa `integrations/shopee-providers/internal/infrastructure/signing/hmac_sha256.go`
   (kode milik Loopa, dengan test).
2. Pustaka pihak ketiga `github.com/Naputt1/go-shopee-v2` (`goshopee.go`, `makeSignature`).

Keduanya identik. Uji end-to-end lokal memakai server tiruan yang menghitung
ulang tanda tangan secara independen, tetapi itu tidak menggantikan uji sandbox.

Dokumentasi `open.shopee.com` tidak bisa diambil dari lingkungan pengembangan ini.
Kredensial akun developer Shopee tidak dipakai oleh agen pengembang.

## Loopa

Kontrak diverifikasi dengan membaca kode Loopa (`/Users/mac/Antigravity/loopa`),
tanpa mengubahnya. Kontrak rancangan di spesifikasi (`/v1/inventory/reservations`,
dll.) **tidak** dipakai karena tidak sama dengan API yang ada.

| Kemampuan | Endpoint | Status | Sumber |
|---|---|---|---|
| STOCK_READ | `GET /api/v1/inventory/stock/{sku_id}` | **SUPPORTED** | `services/catalog-service/delivery/http/inventory_handler.go` |
| STOCK_RESERVATION | `POST /internal/v1/reservations[/:order_id/commit\|release\|restock\|lifecycle]` | VERIFICATION_REQUIRED | `reservation_handler.go`. Ada di Loopa, tetapi belum dipakai SENTRIX: reservasi pesanan dilakukan Loopa sendiri |
| ORDER_EVENTS | — | VERIFICATION_REQUIRED | Kontrak event pesanan belum ditemukan |

Detail yang diterapkan:

- `sku_id` = `ProductSKU.id` (UUID) = `loopa_variant_id` di pemetaan SENTRIX;
  `sku_code` = SKU inventori.
- Autentikasi: header `X-Internal-Key` (kunci bersama). Ini lebih lemah dari
  rekomendasi spesifikasi (OAuth2 client credentials / mTLS); keputusan terbuka.
- Dengan kunci internal, response berisi `domain.Inventory` lengkap
  (`on_hand`, `reserved`, `available`, `store_id`, ...). Tanpa kunci hanya `available`.
- SKU tanpa baris inventori dijawab HTTP 200 `{"quantity":0,...}` tanpa `sku_id`.
  SENTRIX memperlakukannya sebagai **tidak terkonfirmasi**, bukan stok nol.
- SENTRIX menolak data Loopa bila `store_id` berbeda dari `loopa_store_id` di pemetaan.
- Batch `POST /api/v1/inventory/stock/batch` (maks. 500) mengembalikan
  `max(quantity − reserved_quantity, 0)`; belum dipakai.
