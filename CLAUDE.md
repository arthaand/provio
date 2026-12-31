# PROViO

Monorepo: Go API and worker in `services/api`, Next.js web app in `apps/web`.

## Multilanguage (wajib untuk setiap development baru)

PROViO dipakai dalam Bahasa Indonesia (default) dan English. Setiap teks yang dilihat pengguna di
`apps/web` harus tampil benar di kedua bahasa sejak pertama kali dibuat — bukan diterjemahkan belakangan.

**Cara menulis teks UI**

- Di komponen: `const { t, locale } = useLocale();` (dari `@/lib/i18n`), lalu
  `t("Teks Indonesia", "English text")`. Dengan angka atau nama: `t("{n} pesanan", "{n} orders", { n })`.
- Teks yang dipakai di banyak halaman: kunci kamus di `src/lib/i18n/dictionaries/*.ts`
  (`{ id: "...", en: "..." }`), dibaca dengan `tr("namespace.key")`.
- Ini berlaku untuk teks JSX, `placeholder`, `title`, `aria-label`, `alt`, label tombol/kolom/opsi,
  pesan error, toast, empty state, tooltip, isi modal, dan file yang dibuat untuk pengguna (PDF, CSV header bila perlu).
- Konstanta di level modul (daftar label, peta status): sediakan versi `en` di sampingnya dan pilih
  sesuai `locale` di dalam komponen, atau ubah menjadi fungsi yang menerima `t`.
- Teks dari backend yang berbahasa Indonesia: kirim kode/enum dari API dan beri label di frontend, atau
  terjemahkan di frontend (kamus untuk teks tetap, pola regex untuk teks berisi angka). Jangan biarkan
  halaman English menampilkan kalimat Indonesia.

**Jangan**

- Membungkus nilai logika dengan `t()`: state, nilai `===`/`switch`, `key`, `value` opsi, kunci data,
  atau label yang dicocokkan dengan data backend. Terjemahkan hanya saat ditampilkan.
- Menulis entitas HTML (`&amp;`) di dalam string `t()` — tulis `&` biasa.
- Menulis teks Indonesia langsung di JSX, walaupun "sementara".

**Pemeriksaan otomatis**

- `npm run lint:i18n` (di `apps/web`) memindai `src/**/*.tsx` dan gagal bila ada teks Indonesia baru
  yang ditulis langsung di UI. CI menjalankannya di job `web`.
- Halaman lama dicatat di `apps/web/scripts/i18n-baseline.json`. Setelah menerjemahkan halaman lama,
  jalankan `npm run lint:i18n -- --update` supaya angkanya turun. Jangan menaikkan baseline agar lolos;
  terjemahkan teksnya.
- `npm run lint:i18n -- --list <file>` menampilkan teks yang belum diterjemahkan di satu file.

**Selesai berarti**: halaman dicek dengan pemilih bahasa ID dan EN (judul, tombol, tabel, modal, pesan
kosong/error), `npm run typecheck`, `npm run lint`, dan `npm run lint:i18n` lolos.
