# Context Map PROViO

Peta bounded context dan relasinya, dengan alur inti omnichannel:
**pesanan dari channel mana pun → event → reservasi stok → alokasi → push ke
semua channel lain**. Istilah mengikuti [glossary.md](glossary.md); aturan
batas modul di [adr/0002-architecture-styles.md](adr/0002-architecture-styles.md).

## Konteks

| Konteks | Jenis | Schema | Pemilik kode |
|---|---|---|---|
| Inventory | **Core** | `inventory` | `domain/ledger`, `domain/allocation`, `application/stock`, `application/synchub` |
| Commerce & Channels | **Core** | `commerce` | `domain/order`, `domain/channel`, `application/channelintegration`, `infrastructure/channeladapters`, `commerce` |
| Procure | Supporting | `procure` | `application/purchasing`, `application/hpp` |
| Identity & Access | Generic | `identity` | `domain/identity`, `application/identity` |
| Insight (read model) | Supporting | `insight` | `insight` |
| Finance | Supporting | `finance` | `finance` |
| Growth | Supporting | `growth` | `growth` |
| Demand | Supporting | `inventory` (`demand_*`) | `demand` |
| Backoffice / Subscribe / Affiliate | Generic | `backoffice`, `subscribe`, `affiliate` | `backoffice`, `affiliate` |
| Marketplace (Shopee, TikTok Shop, Tokopedia, Shopify, Loopa) | Eksternal | — | ACL: `infrastructure/providers/*` + `channeladapters` |
| Pembayaran (Midtrans), AI (Gemini, OpenAI), Web Push | Eksternal | — | Port milik konsumen (`backoffice.PaymentGateway`, `providers.ChatModel`, `rag.Embedder`, `pushnotify.PushSender`); adapter di `infrastructure/{paymentadapters,aiproviders,webpush}` |

## Relasi

Notasi: **U** = upstream (pemasok model), **D** = downstream (pemakai).

| Upstream → Downstream | Pola | Published language / mekanisme | Status |
|---|---|---|---|
| Marketplace → Commerce | **Anti-corruption layer** | Gateway port per channel di `channelintegration` (`ShopeeSession`, `ShopifyGateway`, `TikTokGateway`, `LoopaGateway`); penerjemahan payload, status, harga, katalog, escrow, dan error di `infrastructure/channeladapters/*_gateway.go`; `order.NormalizeStatus`, kode `domain/channel`; webhook diantrekan di `commerce.channel_order_events` | Ada (semua channel) |
| Pembayaran → Backoffice | **Anti-corruption layer** | `paymentadapters.Midtrans` memverifikasi tanda tangan notifikasi dan menerjemahkan status ke `PaymentStatus.Outcome` | Ada |
| Commerce → Inventory (pesanan menahan stok) | **Published events** | `OrderStatusChanged` (outbox, migrasi 0083) → `workers.OrderStockReactor` → ledger (`SALES_RESERVATION`/`SALES_COMMIT`); arti status = `domain/order.StockEffectOf` | Ada |
| Inventory → Commerce/Channels (stok ke channel) | **Published events** | `InventoryBalanceChanged` (outbox) → `synchub.LedgerEventForwarder` → push via port `synchub.ChannelAdapter`; kapabilitas `domain/channel` | Ada |
| Inventory → Commerce (data gudang) | **Open host service** | `contracts/inventory.WarehouseDirectory` | Ada (contoh pertama) |
| Procure → Inventory | Customer/Supplier | GRN memposting movement ke ledger dalam transaksi yang sama (`PostGoodsReceiving`) | Ada |
| Identity → semua | **Shared kernel (kecil)** | `merchant_id`, principal sesi, RBAC per modul | Ada |
| Commerce/Inventory/Procure → Insight | Conformist (ETL) | Batch inkremental `insight.RunBatchAll` membaca tabel sumber | Utang: ganti dengan event + read model |
| Commerce/Inventory/Insight → Finance, Growth, Demand, Reports | **Shared database** | SQL langsung ke schema lain (dibekukan oleh `archtest` `crossSchemaBaseline`) | Utang: ganti dengan `contracts/*` atau event |

## Aturan

1. Konteks downstream tidak menulis ke schema upstream.
2. Membaca konteks lain hanya lewat `contracts/<konteks>` atau event; query
   lintas schema yang ada tidak boleh bertambah (archtest) dan dikurangi
   bertahap.
3. Event diterbitkan di transaksi yang sama dengan perubahan (outbox). Setiap
   konsumen relay dibungkus `synchronization.Once` dengan nama konsumen tetap
   (inbox per konsumen), sehingga pengulangan dan replay (`provioctl
   outbox-replay`) hanya menjalankan konsumen yang belum berhasil. Konsumen
   tetap harus idempoten (kunci per event, atau pass yang idempoten seperti
   `OrderStockStore.Apply`), karena proses bisa mati di antara handler dan
   pencatatan inbox.
4. Model marketplace tidak bocor ke dalam: status, ID, dan kode channel
   dinormalisasi di ACL.
5. Sistem luar hanya dipanggil dari `infrastructure` (archtest
   `TestOutboundHTTPStaysInInfrastructure`); modul dan application memakai
   port milik mereka sendiri.
6. Ketergantungan antar-modul tidak boleh membentuk siklus (archtest
   `TestModuleGraphIsAcyclic`).
