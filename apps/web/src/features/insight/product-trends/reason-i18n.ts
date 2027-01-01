// English for the stock-aware decline reasons and evidence that the trend API
// (services/api/internal/insight/product_trend.go) writes in Indonesian. Sentences
// without a pattern are returned unchanged.

type Pattern = [RegExp, (...m: string[]) => string];

const PATTERNS: Pattern[] = [
  [
    /Permintaan turun(?: (\d+)%)? pada (\d+) hari dengan stok cukup; hari stok habis atau menipis tidak dihitung, jadi penurunan ini bukan karena stok\./g,
    (_, pct, days) =>
      `Demand fell${pct ? ` ${pct}%` : ""} over ${days} days with sufficient stock; out-of-stock and low-stock days are excluded, so this drop is not caused by stock.`,
  ],
  [
    /Penjualan turun, tetapi stok habis atau menipis pada (\d+) dari (\d+) hari(?: \((\d+) varian habis, (\d+)% permintaan\))?\. Pada hari stok cukup permintaannya tidak turun, jadi penurunan ini karena stok, bukan karena produk tidak laku\./g,
    (_, limited, total, vars, share) =>
      `Sales fell, but stock was out or running low on ${limited} of ${total} days${
        vars ? ` (${vars} variants out, ${share}% of demand)` : ""
      }. On days with sufficient stock demand did not fall, so the drop is caused by stock, not by the product failing to sell.`,
  ],
  [
    /Penjualan terlihat turun, tetapi baru (\d+) hari dengan stok cukup \(butuh (\d+)\)\. Penurunan belum bisa dipastikan bukan karena stok\./g,
    (_, days, need) =>
      `Sales look lower, but there are only ${days} days with sufficient stock (${need} needed). Stock cannot yet be ruled out as the cause.`,
  ],
  [/Penjualan sempat turun, tetapi tidak konsisten pada hari-hari stok cukup\./g, () => "Sales dipped, but not consistently on days with sufficient stock."],
  [
    /Penjualan turun dari (\d+) menjadi (\d+) unit, tetapi volumenya terlalu kecil untuk memastikan penurunan permintaan \(perbedaan ini masih bisa terjadi secara kebetulan\)\./g,
    (_, from, to) => `Sales fell from ${from} to ${to} units, but the volume is too small to confirm a drop in demand (a difference this size can happen by chance).`,
  ],
  [
    /Tidak terjual karena varian yang biasanya laku habis: stok yang ada hanya melayani (\d+)% permintaan produk ini\./g,
    (_, pct) => `No sales because the variants that usually sell are out: the remaining stock serves only ${pct}% of this product's demand.`,
  ],
  [/Tayangan iklan per hari turun (\d+)%\./g, (_, pct) => `Daily ad impressions fell ${pct}%.`],
  [/Konversi iklan turun (\d+)%\./g, (_, pct) => `Ad conversion fell ${pct}%.`],
];

const EVIDENCE_NAMES: Record<string, string> = {
  "Hari stok cukup": "Days with sufficient stock",
  "Permintaan saat stok cukup": "Demand with sufficient stock",
};

/** The reason in the page language (Indonesian stays as sent by the API). */
export function trendReason(text: string, locale: string): string {
  if (locale !== "en" || !text) return text;
  return PATTERNS.reduce((s, [re, fn]) => s.replace(re, fn as (...m: string[]) => string), text);
}

export function trendEvidence(name: string, value: string, locale: string): { name: string; value: string } {
  if (locale !== "en" || !(name in EVIDENCE_NAMES)) return { name, value };
  return { name: EVIDENCE_NAMES[name], value: value.replace(/^(\d+) dari (\d+) hari$/, "$1 of $2 days") };
}
