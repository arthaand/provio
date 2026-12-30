# ADR-002: Dua gaya arsitektur dan aturan batas modul

Status: diterima · 30 Desember 2026 · Konteks: review arsitektur
(`docs/architecture-clean-ddd-modular-review.html`). Relasi antar-konteks dan
pola integrasinya: [context-map.md](../context-map.md).

## Konteks

Backend berisi dua gaya: inti berlapis (domain → application → ports →
infrastructure/interfaces) dan paket modul dengan SQL di dalamnya (finance,
growth, insight, demand, commerce, reports, backoffice, affiliate). Tanpa
pedoman, modul baru meniru gaya yang paling cepat ditulis.

## Keputusan

1. **Gaya A (berlapis) wajib untuk konteks inti**: Inventory, Commerce &
   Channels, Procure, Identity.
   - Aturan bisnis di `internal/domain/*` (tanpa dependensi luar).
   - Use case di `internal/application/*`; akses data dan sistem luar lewat
     interface (port) yang didefinisikan di application/ports.
   - Adapter di `internal/infrastructure/*` (PostgreSQL, marketplace,
     email, dan lainnya); adapter marketplace ada di
     `infrastructure/channeladapters`.
   - Handler HTTP hanya memanggil application service.
2. **Gaya B (modul) diizinkan untuk konteks pendukung dan analitik**: Insight,
   Reports, Finance, Growth, Demand, Backoffice, Affiliate. Syaratnya:
   - Modul hanya menulis ke schema miliknya.
   - Membaca konteks lain lewat fasad modul pemilik (fungsi Go publik) atau read
     model yang dipublikasikan, bukan `SELECT` ke tabel konteks lain. Query
     lintas schema yang sudah ada dibekukan (baseline) dan dikurangi bertahap.
   - Logika yang bisa diuji tanpa DB (perhitungan, aturan) ditaruh di fungsi
     murni atau di `internal/domain`.
3. **Komposisi**: `cmd/api` dan `cmd/worker` hanya merakit dependensi. Loop latar
   belakang ada di `internal/workers` (`StartCore`) dan dipakai keduanya.
   Sakelar lintas sistem (mis. integrasi marketplace) disuntikkan ke service,
   tidak di-import dari application.
4. **Penegakan**: `services/api/archtest` (dijalankan oleh `go test ./...`)
   menolak dependensi baru application → infrastructure, pemakaian driver DB di
   paket baru di luar persistence, penambahan referensi lintas schema per modul,
   SQL di handler, dan file baru di atas 1.000 baris. Baseline hanya boleh
   mengecil.
5. **Skema dimiliki migrasi**: setiap perubahan tabel, index, fungsi, atau
   trigger ditulis sebagai migrasi bernomor di `services/api/migrations`, bukan
   dijalankan modul saat startup. Database baru lengkap hanya dari migrasi
   (0085 merekam semua yang dulu dibuat saat startup). Pengecualian: partisi
   bulanan `inventory_ledger` dibuat di runtime. Perbaikan data yang harus
   rutin (DML saja) ada di `postgres.RepairData`; seed dan konversi data
   satu kali ditulis di migrasi, bukan dijalankan ulang setiap startup
   (grant modul yang dulu berjalan setiap startup membatalkan pembatasan
   akses oleh owner). archtest `TestRuntimeDDLDoesNotGrow` menolak DDL
   runtime di luar partisi.

## Konsekuensi

- Modul baru di konteks inti butuh sedikit lebih banyak kode (port + adapter),
  tetapi teruji tanpa database dan aman diganti adapternya.
- Pelanggaran lama tetap jalan, tetapi tidak bertambah; tiap pengurangan
  diikuti penurunan angka baseline di `archtest`.
