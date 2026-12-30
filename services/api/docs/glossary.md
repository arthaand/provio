# Glosarium PROViO (Ubiquitous Language)

Istilah di bawah dipakai sama di percakapan bisnis, kode, API, dan database.
Kode baru wajib memakai nama di kolom **Kode**. Nama lama di kolom
**Hindari** masih ada di kode lama dan diganti bertahap.

| Istilah bisnis | Kode | Hindari | Arti |
|---|---|---|---|
| Merchant | `merchant`, `merchant_id` | `seller`, `seller_id` (tabel lama) | Tenant/pelanggan PROViO. Semua data diisolasi per merchant. |
| Store | `seller_store`, `store_id` | — | Toko PROViO milik merchant; satu merchant bisa punya banyak store. |
| Channel | `channel` (kode di `domain/channel`) | `TIKTOK` (pakai `TIKTOK_SHOP`) | Tempat penjualan: `SHOPEE`, `TIKTOK_SHOP`, `TOKOPEDIA`, `SHOPIFY`, `LOOPA`, `LAZADA`, `WOOCOMMERCE`, `OFFLINE_POS`. |
| Channel Account | `channel_account` | `shop`, `connection` | Satu toko merchant di satu channel (mis. toko Shopee "Diamonic"). |
| Listing | `channel_product`, `channel_product_variant` | `external product` | Produk/varian sebagaimana ada di channel. |
| Produk & Varian | `product`, `product_variant` | `item`, `model` (istilah Shopee) | Master produk PROViO; varian punya SKU internal. |
| SKU internal | `sku`, `internal_sku` | — | Kode varian di PROViO (format `skuformat`). |
| Pemetaan SKU | `mapping` | — | Hubungan varian master ↔ varian listing di channel. |
| Gudang | `warehouse` | `location` (istilah Shopify) | Tempat stok fisik. |
| Ledger | `inventory_ledger` | `stock log` | Catatan pergerakan stok yang tidak bisa diubah; koreksi lewat reversal. |
| On hand / Reserved / Available | `on_hand`, `reserved`, `AvailableToSell` | `stock` (ambigu) | Fisik di gudang / ditahan pesanan / boleh dijual = on hand − reserved − safety. |
| Reservasi | `stock_reservation` | `hold` (di kode baru) | Penahanan stok untuk pesanan yang belum dikirim. |
| Pesanan | `order`, `order_item` | — | Pesanan dari channel; kunci unik = ID global platform (`external_order_sn`). |
| Nomor pesanan tampilan | `external_order_no` | — | Nomor yang dilihat pembeli, mis. Shopify `#1001`. |
| Status pesanan kanonik | `domain/order.Status` | status mentah channel | `UNPAID`, `READY_TO_SHIP`, `PROCESSED`, `SHIPPED`, `COMPLETED`, `IN_CANCEL`, `CANCELLED`, `TO_RETURN`. |
| Efek stok | `domain/order.StockEffect` | — | Arti status bagi stok: hold, commit, release (`StockEffectOf`). |
| Push stok | `PushStock`, SyncHub job | `sync` (ambigu) | Mengirim available stock PROViO ke listing channel. |
| Uang | `domain/shared.Money` | `float64` untuk perhitungan baru | Nilai uang dalam minor unit (sen) + mata uang. |
| Settlement / escrow | `marketplace_fee_details`, settlement | — | Rincian penghasilan dan potongan channel per pesanan. |
| HPP | `cost`, `costing` | — | Harga pokok penjualan per varian. |

## Konteks (bounded context) dan pemiliknya

| Konteks | Schema | Kode |
|---|---|---|
| Identity & Access | `identity` | `domain/identity`, `application/identity` |
| Inventory | `inventory` | `domain/ledger`, `application/stock`, `application/synchub` |
| Commerce & Channels | `commerce` | `commerce`, `application/channelintegration`, `infrastructure/channeladapters` |
| Procure | `procure` | `application/purchasing`, `application/hpp` |
| Insight (read model) | `insight` | `insight` |
| Finance | `finance` | `finance` |
| Growth | `growth` | `growth` |
| Backoffice, Subscribe, Affiliate | `backoffice`, `subscribe`, `affiliate` | `backoffice`, `affiliate` |
