import {
  absoluteUrl,
  ADVANTAGES,
  AUDIENCES,
  CONTACT_EMAIL,
  FAQS,
  HOME_DESCRIPTION,
  LEGAL_NAME,
  MARKETPLACES,
  MODULES,
  PERIOD_DISCOUNTS,
  PLANS,
  rupiah,
  TOPUPS,
} from "@/lib/seo/site";

// /llms.txt (llmstxt.org): a plain summary of PROViO for AI assistants and
// answer engines, built from the same facts as the pages and their JSON-LD.
export const dynamic = "force-static";

function body(): string {
  const num = (n: number) => new Intl.NumberFormat("id-ID").format(n);
  const lines: string[] = [
    "# PROViO",
    "",
    `> ${HOME_DESCRIPTION}`,
    "",
    `PROViO adalah software omnichannel dan retail management buatan Indonesia (${LEGAL_NAME}) untuk seller marketplace, UMKM, brand, distributor, dan retail multi-store. Antarmuka tersedia dalam Bahasa Indonesia dan English, berjalan di browser dan dapat dipasang sebagai aplikasi (PWA) di HP dan desktop.`,
    "",
    "## Integrasi marketplace",
    "",
    `- ${MARKETPLACES.join(", ")}: katalog, stok, pesanan, dan rincian penghasilan (dana cair) tersinkron otomatis.`,
    "- Toko offline: Mini POS (kasir) di aplikasi yang sama.",
    "",
    "## Modul",
    "",
    ...MODULES.map((m) => `- **${m.name}**: ${m.body}`),
    "",
    "## Keunggulan",
    "",
    ...ADVANTAGES.map((a) => `- **${a.title}**: ${a.body}`),
    "",
    "## Untuk siapa",
    "",
    ...AUDIENCES.map((a) => `- **${a.title}**: ${a.body}`),
    "",
    "## Harga (per bulan, belum termasuk PPN 11%)",
    "",
    ...PLANS.map(
      (p) =>
        `- **${p.name}** ${p.price === 0 ? "Rp0 (gratis selamanya)" : rupiah(p.price)}: ${p.users} user, ${p.stores} toko, ${num(p.orders)} pesanan/bulan, riwayat data ${p.retentionMonths} bulan. Modul: ${p.modules.join(", ")}. Cocok untuk: ${p.audience}.`,
    ),
    `- Pembayaran di muka: ${PERIOD_DISCOUNTS}.`,
    `- Top up kuota pesanan: ${TOPUPS.map((t) => `${t.name} ${rupiah(t.price)} untuk ${num(t.orders)} pesanan`).join("; ")}.`,
    "- Pembayaran online lewat Midtrans (kartu, transfer bank/VA, QRIS, e-wallet).",
    "",
    "## Pertanyaan umum",
    "",
    ...FAQS.flatMap((f) => [`### ${f.q}`, "", f.a, ""]),
    "## Tautan",
    "",
    `- [Beranda](${absoluteUrl("/")}): ringkasan produk, integrasi, keamanan, dan FAQ`,
    `- [Harga](${absoluteUrl("/pricing")}): detail paket dan top up kuota pesanan`,
    `- [Daftar gratis](${absoluteUrl("/register")}): buat akun dengan Google`,
    `- [Program Affiliate](${absoluteUrl("/affiliate/login")}): komisi berulang untuk yang merekomendasikan PROViO`,
    `- [Kebijakan Privasi](${absoluteUrl("/privacy")})`,
    `- [Syarat dan Ketentuan](${absoluteUrl("/terms")})`,
    "",
    "## Kontak",
    "",
    `- Email: ${CONTACT_EMAIL}`,
    `- Situs: ${absoluteUrl("/")}`,
    "",
  ];
  return lines.join("\n");
}

export function GET() {
  return new Response(body(), {
    headers: { "content-type": "text/plain; charset=utf-8", "cache-control": "public, max-age=3600" },
  });
}
