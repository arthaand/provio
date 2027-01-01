// Header text of every PROViO Insight page. Titles match the sidebar labels so
// the page header, the PROViO toolbar and the menu always name a page the same way.

export const INSIGHT_MODULES: Record<string, { name: string; color: string }> = {
  PROVIO: { name: "PROViO Inventory", color: "#007AFF" },
  insight: { name: "PROViO Insight", color: "#AF52DE" },
  salespro: { name: "PROViO SalesPro", color: "#007AFF" },
  opscore: { name: "PROViO OpsCore", color: "#FF9500" },
  adengine: { name: "PROViO Growth · AdEngine", color: "#0284C7" },
  growth: { name: "PROViO Growth · AdEngine", color: "#0284C7" },
  profitos: { name: "PROViO ProfitOS", color: "#34C759" },
  riskguard: { name: "PROViO RiskGuard", color: "#FF3B30" },
};

const PAGES: Record<string, [string, string]> = {
  "/insight": ["Performance Dashboard", "Ringkasan performa penjualan dari data Shopee yang sudah Anda proses."],

  "/insight/salespro": ["SalesPro Overview", "Visualisasi kinerja dan insight penjualan."],
  "/insight/salespro/sku-velocity": ["SKU Velocity", "Analisis terpadu kecepatan perputaran penjualan SKU induk dan SKU variasi."],
  "/insight/salespro/moving-induk": ["SKU Velocity", "Analisis terpadu kecepatan perputaran penjualan SKU induk dan SKU variasi."],
  "/insight/salespro/moving-variasi": ["SKU Velocity", "Analisis terpadu kecepatan perputaran penjualan SKU induk dan SKU variasi."],
  "/insight/salespro/terlaris-variasi": ["Best-Selling Variants", "Variasi produk dengan penjualan tertinggi."],
  "/insight/salespro/range-harga": ["Price Distribution", "Sebaran transaksi berdasarkan rentang harga."],
  "/insight/salespro/sku-performance": ["SKU Performance", "Analisis terpadu omzet, unit terjual, kontribusi pendapatan, retur, dan SLA proses SKU induk & variasi."],
  "/insight/salespro/performa-induk": ["SKU Performance", "Analisis terpadu omzet, unit terjual, kontribusi pendapatan, retur, dan SLA proses SKU induk & variasi."],
  "/insight/salespro/performa-variasi": ["SKU Performance", "Analisis terpadu omzet, unit terjual, kontribusi pendapatan, retur, dan SLA proses SKU induk & variasi."],
  "/insight/salespro/performa-produk": ["SKU Performance", "Analisis terpadu omzet, unit terjual, kontribusi pendapatan, retur, dan SLA proses SKU induk & variasi."],

  "/insight/opscore": ["OpsCore Overview", "Efisiensi operasional dan analisis risiko SLA."],
  "/insight/opscore/sla-risk": ["SLA Risk Alerts", "Produk yang sering terlambat dikirim dan berisiko terkena penalti."],
  "/insight/opscore/returns": ["City Return Rate", "Analisis pengembalian barang berdasarkan kota tujuan."],
  "/insight/opscore/processing": ["Processing Time", "Waktu proses P95 per produk dan rata-rata pengiriman ke setiap kota."],

  "/growth/adengine": ["AdEngine Overview", "Kesehatan kampanye Iklan Shopee, profit setelah HPP, dan prioritas tindakan."],
  "/growth/adengine/funnel": ["Marketing Funnel", "Tayangan → klik → pesanan setiap kampanye, dengan skor dan rekomendasi tindakan."],
  "/growth/ad-cost": ["Ad Cost", "Biaya dan performa Iklan Shopee, ditarik langsung dari Shopee Open API."],
  "/growth/adengine/cost-per-sale": ["Cost per Sale", "Biaya iklan per produk terjual dibanding batas impas dari margin HPP."],
  "/insight/adengine": ["AdEngine Overview", "Kesehatan kampanye Iklan Shopee, profit setelah HPP, dan prioritas tindakan."],
  "/insight/adengine/funnel": ["Marketing Funnel", "Tayangan → klik → pesanan setiap kampanye, dengan skor dan rekomendasi tindakan."],
  "/insight/ad-cost": ["Ad Cost", "Biaya dan performa Iklan Shopee, ditarik langsung dari Shopee Open API."],
  "/insight/adengine/cost-per-sale": ["Cost per Sale", "Biaya iklan per produk terjual dibanding batas impas dari margin HPP."],

  "/insight/product-trends": ["Product Trend Intelligence", "Potensi pasar setiap produk: pertumbuhan permintaan, profit, persaingan, dan risiko stok."],
  "/insight/loyalty-analysis": ["Loyalty Analysis", "Analisis perilaku belanja pelanggan berdasarkan riwayat transaksi, frekuensi pembelian, dan nilai belanja."],
  "/insight/profitos": ["ProfitOS Overview", "Insight profit dan optimasi performa bisnis."],
  "/insight/profitos/ringkasan": ["Executive Report", "Tinjauan performa finansial, operasional, pemasaran, dan risiko bisnis."],
  "/insight/profitos/performance": ["Product Profitability", "Profit per unit, efisiensi iklan, dan skor performa setiap produk."],
  "/insight/profitos/clustering": ["Performance Segmentation", "Segmentasi produk induk dan SKU variasi berdasarkan performa finansial."],
  "/insight/profitos/portfolio": ["Product Portfolio", "Pemetaan portofolio produk dan profitabilitasnya."],
  "/insight/profitos/biaya": ["Cost Management", "Kelola biaya operasional dan biaya marketplace yang masuk ke perhitungan profit."],
  "/insight/profitos/kalkulator": ["Profit Calculator", "Simulasi margin, ROI, dan harga jual sebelum produk dipasarkan."],
  "/finance/costs": ["Cost Management", "Kelola aturan biaya operasional, bulanan, dan per pesanan pada schema finance."],
  "/growth/calculator": ["Profit Calculator", "Simulasi margin, HPP, komisi marketplace, ROI, dan harga jual SKU."],

  "/insight/riskguard": ["RiskGuard Overview", "Mitigasi risiko strategis dan pengawasan operasional."],
  "/insight/riskguard/returns": ["Product Return Risk", "Produk yang menggerus pendapatan karena tingkat refund yang tinggi."],
  "/insight/riskguard/cities": ["City Risk Analysis", "Wilayah dengan tingkat retur tinggi untuk strategi logistik per kota."],
  "/insight/riskguard/sales-trend": ["Sales Trend & Revenue Drop", "Pantau perubahan momentum penjualan per kuintil dan deteksi produk unggulan yang mengalami penurunan omset."],
  "/insight/riskguard/revenue-drop": ["Sales Trend & Revenue Drop", "Pantau perubahan momentum penjualan per kuintil dan deteksi produk unggulan yang mengalami penurunan omset."],
  "/insight/riskguard/days-clustering": ["Sales Cycle Segmentation", "Segmentasi produk berdasarkan aktivitas dan jumlah hari sejak penjualan terakhir."],
  "/insight/riskguard/sla": ["SLA Alerts", "Produk dengan keterlambatan pengiriman kritis, untuk mencegah penalti marketplace."],
};

// Emoji and trademark marks are dropped from titles passed by a page.
const DECORATION = /[\p{Extended_Pictographic}\u{FE0F}\u{200D}\u{2122}]/gu;

export function cleanTitle(text?: string | null): string {
  return String(text || "").replace(DECORATION, "").replace(/\s+/g, " ").trim();
}

/** Header text for a pathname, falling back to what the page passed in. */
export function insightPageMeta(
  pathname?: string | null,
  fallbackTitle?: string,
  fallbackSubtitle?: string,
) {
  const rootSeg = (pathname || "").split("/")[1];
  const segment = (pathname || "").split("/")[2];
  const moduleInfo =
    rootSeg === "growth" || segment === "adengine" || pathname === "/insight/ad-cost"
      ? INSIGHT_MODULES.adengine
      : (INSIGHT_MODULES[segment] ?? INSIGHT_MODULES.insight);
  const entry = pathname ? PAGES[pathname] : undefined;
  return {
    module: moduleInfo,
    title: entry?.[0] ?? cleanTitle(fallbackTitle),
    subtitle: entry?.[1] ?? fallbackSubtitle ?? "",
  };
}
