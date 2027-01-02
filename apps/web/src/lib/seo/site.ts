// Facts about PROViO for search engines and AI assistants: page metadata,
// JSON-LD, the visible FAQ on the landing page and /llms.txt all read from
// here, so they never contradict each other or the product. Keep it true to
// what the product does today, and in step with the plans in the database
// (subscribe.plans / subscribe.token_packages) and the /pricing page.

export const SITE_URL = (process.env.NEXT_PUBLIC_SITE_URL || "https://provio.co.id").replace(/\/+$/, "");
export const SITE_NAME = "PROViO";
export const BRAND_NAME = "PROViO Business Solutions";
/** The company behind PROViO, as named in the privacy policy and terms. */
export const LEGAL_NAME = "PT Mitradata Solusi Cerdas";
export const CONTACT_EMAIL = "hello@provio.co.id";
export const OG_IMAGE = "/affiliate/promo-dashboard-mobile.png";

export const HOME_TITLE = "PROViO: Software Omnichannel Indonesia untuk Marketplace & Retail";
export const HOME_DESCRIPTION =
  "Aplikasi omnichannel dan manajemen marketplace Indonesia: sinkronisasi stok Shopee, TikTok Shop, Tokopedia dan Shopify, kelola pesanan, pembelian, iklan, dan laba rugi seller dalam satu platform. Gratis 1.500 pesanan/bulan.";

/**
 * Title and description of each public page. Search engines get one language
 * per URL and the site's language switch works in the browser only, so the
 * metadata is in Indonesian, the primary market (html lang="id"); the English
 * text is kept alongside for a future /en version of the pages.
 */
export const PAGE_META = {
  pricing: {
    title: "Harga Software Omnichannel & Manajemen Marketplace",
    description:
      "Harga PROViO: paket Free Rp0 (1.500 pesanan/bulan), Starter Rp99.000, Growth Rp179.000, dan Enterprise Rp349.000 per bulan. Hemat hingga 15% untuk 12 bulan, top up kuota pesanan mulai Rp50.000.",
    title_en: "Omnichannel & Marketplace Management Software Pricing",
    description_en:
      "PROViO pricing: Free Rp0 (1,500 orders/month), Starter Rp99,000, Growth Rp179,000, and Enterprise Rp349,000 per month. Save up to 15% on 12 months; order quota top ups from Rp50,000.",
  },
  register: {
    title: "Daftar Gratis: Aplikasi Omnichannel & Manajemen Marketplace",
    description:
      "Daftar PROViO gratis dengan akun Google: kelola stok, pesanan marketplace, dan laba rugi 1 toko dengan kuota 1.500 pesanan per bulan.",
    title_en: "Sign Up Free: Omnichannel & Marketplace Management App",
    description_en: "Sign up to PROViO free with Google: manage stock, marketplace orders, and profit & loss for one store with 1,500 orders a month.",
  },
  affiliate: {
    title: "Program Affiliate: Komisi Berulang dari Software Omnichannel",
    description:
      "Gabung Program Affiliate PROViO: rekomendasikan software omnichannel dan manajemen marketplace ke seller Indonesia dan dapatkan komisi berulang dari setiap langganan.",
    title_en: "Affiliate Program: Recurring Commission on Omnichannel Software",
    description_en: "Join the PROViO Affiliate Program: recommend omnichannel and marketplace management software to Indonesian sellers and earn recurring commission on every subscription.",
  },
  privacy: {
    title: "Kebijakan Privasi",
    description: "Kebijakan Privasi PROViO: data apa yang dikumpulkan, cara pemrosesan, keamanan, dan hak pengguna sesuai UU Pelindungan Data Pribadi.",
    title_en: "Privacy Policy",
    description_en: "PROViO Privacy Policy: what data is collected, how it is processed and secured, and users' rights under Indonesia's Personal Data Protection Law.",
  },
  terms: {
    title: "Syarat dan Ketentuan",
    description: "Syarat dan Ketentuan penggunaan layanan PROViO, software omnichannel dan manajemen marketplace.",
    title_en: "Terms and Conditions",
    description_en: "Terms and Conditions for using PROViO, the omnichannel and marketplace management software.",
  },
} as const;

/** Breadcrumb labels (schema.org BreadcrumbList), Indonesian like the metadata. */
export const CRUMB = { home: "Beranda", pricing: "Harga", privacy: "Kebijakan Privasi", terms: "Syarat dan Ketentuan" } as const;

export const KEYWORDS = [
  "software omnichannel Indonesia",
  "aplikasi omnichannel Indonesia",
  "aplikasi manajemen marketplace",
  "software manajemen marketplace",
  "aplikasi integrasi marketplace",
  "software retail management Indonesia",
  "aplikasi manajemen stok marketplace",
  "software manajemen pesanan",
  "aplikasi omnichannel untuk UMKM",
  "software omnichannel enterprise",
  "aplikasi integrasi Shopee Tokopedia TikTok Shop",
  "aplikasi sinkronisasi stok marketplace",
  "aplikasi manajemen banyak toko online",
  "software pengelolaan pesanan marketplace",
  "aplikasi laporan laba rugi seller",
  "software manajemen distributor Indonesia",
  "aplikasi retail multi-store",
  "software procurement bisnis",
];

export const MARKETPLACES = ["Shopee", "TikTok Shop", "Tokopedia", "Shopify"];

/** Public plans (monthly price in rupiah, before 11% VAT). */
export const PLANS = [
  { code: "FREE", name: "Free", price: 0, users: 1, stores: 1, orders: 1500, retentionMonths: 2,
    modules: ["Inventory", "Commerce & pesanan", "Finance (laba rugi)"], audience: "UMKM yang baru mulai, 1 toko" },
  { code: "STARTER", name: "Starter", price: 99000, users: 3, stores: 2, orders: 2500, retentionMonths: 6,
    modules: ["Inventory", "Commerce & pesanan", "Procure (pembelian)", "Finance (laba rugi)"], audience: "Seller bertumbuh dengan tim kecil" },
  { code: "GROWTH", name: "Growth", price: 179000, users: 10, stores: 5, orders: 5000, retentionMonths: 12,
    modules: ["Inventory", "Commerce & pesanan", "Procure (pembelian)", "Growth (iklan & promo)", "Finance (laba rugi)"], audience: "Multi-toko dengan iklan aktif" },
  { code: "ENTERPRISE", name: "Enterprise", price: 349000, users: 20, stores: 10, orders: 10000, retentionMonths: 24,
    modules: ["Inventory", "Commerce & pesanan", "Procure (pembelian)", "Insight analitik", "Growth (iklan & promo)", "Finance (laba rugi)", "Email Business Performance Summary"],
    audience: "Brand, distributor dan bisnis multi-store" },
] as const;

export const TOPUPS = [
  { name: "Paket 50K", price: 50000, orders: 1000 },
  { name: "Paket 100K", price: 100000, orders: 2000 },
  { name: "Paket 200K", price: 200000, orders: 5000 },
];

export const PERIOD_DISCOUNTS = "3 bulan hemat 5%, 6 bulan hemat 10%, 12 bulan hemat 15%";

export const MODULES = [
  { name: "PROViO Inventory", body: "Satu sumber data stok untuk semua gudang dan channel, sinkronisasi stok otomatis ke marketplace, stock opname, transfer, dan peramalan kebutuhan stok." },
  { name: "PROViO Commerce", body: "Pesanan marketplace, kasir toko (Mini POS) dan penjualan offline dalam satu daftar: atur pengiriman, cetak resi dan label massal, retur, dan alokasi stok per channel." },
  { name: "PROViO Procure", body: "Purchase Order, persetujuan dua orang (dual control), supplier, dan penerimaan barang yang langsung menambah stok dan memperbarui HPP." },
  { name: "PROViO Insight", body: "Analisis omzet, profit, dan performa per produk, channel, dan waktu, RFM pelanggan, heat map, dan deteksi risiko penjualan serta retur." },
  { name: "PROViO Growth", body: "Pantau biaya dan hasil Shopee Ads, rekomendasi optimasi, product boost terjadwal, dan promosi." },
  { name: "PROViO Finance", body: "Laba rugi dari penjualan kotor sampai laba bersih, dana cair marketplace (escrow), potongan marketplace, biaya operasional, dan PPN 11%." },
];

/** Why PROViO: each point is a capability the product has today. */
export const ADVANTAGES = [
  { title: "Profit per pesanan, bukan sekadar omzet", body: "Setiap pesanan dihitung laba bersihnya setelah potongan marketplace, HPP, biaya iklan, dan PPN 11%, dan bisa dipantau real-time dari HP.", title_en: "Profit per order, not just revenue", body_en: "Every order's net profit after marketplace fees, COGS, ad spend, and 11% VAT, monitored in real time from your phone." },
  { title: "Satu stok untuk semua channel", body: "Stok Shopee, TikTok Shop, Tokopedia, Shopify, gudang, dan toko offline bersumber dari satu ledger, lalu dikirim otomatis ke semua marketplace.", title_en: "One stock for every channel", body_en: "Shopee, TikTok Shop, Tokopedia, Shopify, warehouse, and offline store stock come from one ledger and are pushed automatically to every marketplace." },
  { title: "Ledger stok yang bisa diaudit", body: "Mutasi stok tidak bisa diedit atau dihapus, hanya dikoreksi dengan entri baru, sehingga setiap angka stok bisa ditelusuri ke sumbernya.", title_en: "An auditable stock ledger", body_en: "Stock movements cannot be edited or deleted, only corrected with new entries, so every stock figure traces back to its source." },
  { title: "Operasional sampai pembelian", body: "Pesanan, gudang, kasir, Purchase Order dengan persetujuan, dan penerimaan barang berada di satu sistem yang sama, bukan aplikasi terpisah.", title_en: "From operations to purchasing", body_en: "Orders, warehouses, POS, Purchase Orders with approvals, and goods receiving live in one system, not separate apps." },
  { title: "Harga berbasis kuota pesanan", body: "Mulai gratis 1.500 pesanan/bulan; paket berbayar mulai Rp99.000/bulan, dan kuota bisa ditambah lewat top up tanpa harus naik paket.", title_en: "Order-quota pricing", body_en: "Start free with 1,500 orders a month; paid plans from Rp99,000/month, and extra order quota can be topped up without changing plans." },
  { title: "Kontrol akses dan keamanan", body: "Hak akses per peran, per modul, dan per toko, audit log, persetujuan dua orang untuk PO, kredensial marketplace terenkripsi, dan masuk dengan Google.", title_en: "Access control and security", body_en: "Permissions per role, module, and store, audit logs, two-person approval for POs, encrypted marketplace credentials, and Google sign-in." },
  { title: "Dua bahasa dan siap di HP", body: "Antarmuka Bahasa Indonesia dan English, dapat dipasang sebagai aplikasi (PWA) di HP dan desktop.", title_en: "Bilingual and mobile-ready", body_en: "Indonesian and English interface, installable as an app (PWA) on phones and desktops." },
];

export const AUDIENCES = [
  { title: "UMKM & seller online", title_en: "SMEs & online sellers",
    body: "Mulai gratis untuk 1 toko: stok, pesanan, dan laba rugi tanpa spreadsheet.",
    body_en: "Start free with one store: stock, orders, and profit & loss without spreadsheets." },
  { title: "Brand & distributor", title_en: "Brands & distributors",
    body: "Banyak toko dan gudang, pembelian ke supplier dengan persetujuan, dan HPP yang selalu terbarui.",
    body_en: "Multiple stores and warehouses, supplier purchasing with approvals, and always up-to-date COGS." },
  { title: "Retail multi-store & enterprise", title_en: "Multi-store retail & enterprise",
    body: "Hingga 10 toko dan 20 user per paket, analitik Insight, dan riwayat data 2 tahun.",
    body_en: "Up to 10 stores and 20 users per plan, Insight analytics, and 2 years of data history." },
];

export type Faq = { q: string; a: string; q_en: string; a_en: string };

/** Shown on the landing page and published as FAQPage: answers lead with the fact. */
export const FAQS: Faq[] = [
  {
    q: "Apa itu PROViO?",
    a: "PROViO adalah software omnichannel Indonesia untuk seller marketplace, brand, distributor, dan retail multi-store. Stok, pesanan, pembelian, iklan, dan laba rugi dari semua channel penjualan dikelola dalam satu platform.",
    q_en: "What is PROViO?",
    a_en: "PROViO is an Indonesian omnichannel software for marketplace sellers, brands, distributors, and multi-store retail. Stock, orders, purchasing, ads, and profit & loss from every sales channel are managed in one platform.",
  },
  {
    q: "Marketplace apa saja yang terintegrasi dengan PROViO?",
    a: "PROViO terintegrasi dengan Shopee (Shopee Open Platform), TikTok Shop dan Tokopedia (Partner Center), serta Shopify. Penjualan toko offline dicatat lewat Mini POS di aplikasi yang sama.",
    q_en: "Which marketplaces does PROViO integrate with?",
    a_en: "PROViO integrates with Shopee (Shopee Open Platform), TikTok Shop and Tokopedia (Partner Center), and Shopify. Offline store sales are recorded with the Mini POS in the same app.",
  },
  {
    q: "Bagaimana PROViO menyinkronkan stok antar marketplace?",
    a: "Semua barang masuk, keluar, dan terjual dicatat di satu ledger stok. Setiap perubahan stok dikirim otomatis ke semua toko marketplace yang terhubung, sehingga tidak perlu mengubah stok satu per satu di setiap toko.",
    q_en: "How does PROViO sync stock across marketplaces?",
    a_en: "Every receipt, deduction, and sale is recorded in one stock ledger. Each stock change is pushed automatically to every connected marketplace store, so there is no need to update stock store by store.",
  },
  {
    q: "Apakah PROViO cocok untuk UMKM?",
    a: "Ya. Paket Free gratis selamanya untuk 1 toko dan 1 user dengan kuota 1.500 pesanan per bulan, termasuk manajemen stok, pesanan marketplace, dan laporan laba rugi.",
    q_en: "Is PROViO suitable for SMEs?",
    a_en: "Yes. The Free plan is free forever for one store and one user with 1,500 orders a month, including stock management, marketplace orders, and profit & loss reports.",
  },
  {
    q: "Apakah ada paket untuk enterprise dan bisnis multi-store?",
    a: "Ada. Paket Enterprise (Rp349.000/bulan) mencakup 20 user, 10 toko, 10.000 pesanan per bulan, semua modul termasuk Insight analitik, riwayat data 2 tahun, dan email Business Performance Summary otomatis.",
    q_en: "Is there a plan for enterprise and multi-store businesses?",
    a_en: "Yes. The Enterprise plan (Rp349,000/month) covers 20 users, 10 stores, 10,000 orders a month, every module including Insight analytics, 2 years of data history, and automatic Business Performance Summary e-mails.",
  },
  {
    q: "Bisakah PROViO membuat laporan laba rugi seller marketplace?",
    a: "Bisa. PROViO Finance menghitung laba rugi dari penjualan kotor sampai laba bersih, termasuk potongan marketplace, dana cair (escrow), HPP, biaya iklan, biaya operasional, dan PPN 11%, sampai ke laba per pesanan.",
    q_en: "Can PROViO produce profit & loss reports for marketplace sellers?",
    a_en: "Yes. PROViO Finance calculates profit & loss from gross sales to net profit, including marketplace fees, settlements (escrow), COGS, ad spend, operating expenses, and 11% VAT, down to profit per order.",
  },
  {
    q: "Apakah PROViO bisa dipakai distributor untuk pembelian ke supplier?",
    a: "Bisa. PROViO Procure mengelola Purchase Order, persetujuan oleh pengguna selain pembuatnya, supplier, dan penerimaan barang yang langsung menambah stok dan memperbarui HPP. Tersedia mulai paket Starter.",
    q_en: "Can distributors use PROViO for supplier purchasing?",
    a_en: "Yes. PROViO Procure handles Purchase Orders, approval by someone other than the creator, suppliers, and goods receiving that adds stock and updates COGS. Available from the Starter plan.",
  },
  {
    q: "Berapa harga PROViO?",
    a: "Free Rp0 (1.500 pesanan/bulan), Starter Rp99.000/bulan (2.500 pesanan), Growth Rp179.000/bulan (5.000 pesanan), dan Enterprise Rp349.000/bulan (10.000 pesanan), belum termasuk PPN 11%. Pembayaran 3, 6, dan 12 bulan hemat 5%, 10%, dan 15%. Kuota pesanan bisa ditambah mulai Rp50.000 untuk 1.000 pesanan.",
    q_en: "How much does PROViO cost?",
    a_en: "Free Rp0 (1,500 orders/month), Starter Rp99,000/month (2,500 orders), Growth Rp179,000/month (5,000 orders), and Enterprise Rp349,000/month (10,000 orders), excluding 11% VAT. Paying for 3, 6, or 12 months saves 5%, 10%, or 15%. Extra order quota starts at Rp50,000 for 1,000 orders.",
  },
  {
    q: "Bagaimana keamanan data di PROViO?",
    a: "Akses diatur per peran, per modul, dan per toko; setiap perubahan penting tercatat di audit log; mutasi stok tidak bisa dihapus; token marketplace disimpan terenkripsi; dan pengguna bisa masuk dengan akun Google.",
    q_en: "How is data secured in PROViO?",
    a_en: "Access is controlled per role, module, and store; every important change is recorded in an audit log; stock movements cannot be deleted; marketplace tokens are stored encrypted; and users can sign in with Google.",
  },
];

export function absoluteUrl(path = "/"): string {
  return SITE_URL + (path.startsWith("/") ? path : "/" + path);
}

export function rupiah(n: number): string {
  return "Rp" + new Intl.NumberFormat("id-ID").format(n);
}
