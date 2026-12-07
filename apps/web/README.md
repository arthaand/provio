# SENTRIX Web

Frontend Next.js 15 (App Router) untuk SENTRIX. Browser hanya berbicara dengan
origin ini; `/api/v1/*` diteruskan ke API Go (`SENTRIX_API_URL`, default
`http://127.0.0.1:5001`), sehingga cookie sesi tetap HttpOnly dan same-origin.

```bash
npm install
npm run dev          # http://127.0.0.1:5000
npm run typecheck && npm run lint && npm run build
```

Struktur: `src/app` (rute), `src/features` (tampilan per modul),
`src/components` (UI dan layout), `src/lib` (API client, auth, validasi Zod,
pratinjau alokasi). Lihat README di root proyek untuk menjalankan backend.
