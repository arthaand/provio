import type { TranslationDict } from "../types";

export const insightDict: TranslationDict = {
  // Channel Performance (/reports/channels)
  channelsCategory: {
    id: "REPORTS · OMNICHANNEL ANALYTICS",
    en: "REPORTS · OMNICHANNEL ANALYTICS",
  },
  channelsTitle: { id: "Laporan Performa Channel", en: "Channel Performance Report" },
  channelsDesc: {
    id: "Evaluasi penjualan bersih 30 hari, volume unit terjual, pemetaan SKU, dan kesehatan koneksi API lintas channel.",
    en: "Evaluate 30-day net sales, units sold, SKU mapping coverage, and API health across all connected channels.",
  },
  channelsKpiActive: { id: "Active Channels", en: "Active Channels" },
  channelsKpiGmv: { id: "Total 30d GMV", en: "Total 30d GMV" },
  channelsKpiOrders: { id: "Total 30d Orders", en: "Total 30d Orders" },
  channelsKpiMapped: { id: "Mapped SKUs", en: "Mapped SKUs" },

  // Consolidated Analytics (/consolidated)
  consCategory: {
    id: "ANALYTICS · CONSOLIDATED MULTI-STORE",
    en: "ANALYTICS · CONSOLIDATED MULTI-STORE",
  },
  consTitle: {
    id: "Analitik Konsolidasi Multi-Store",
    en: "Consolidated Multi-Store Analytics",
  },
  consDesc: {
    id: "Ringkasan penjualan, pesanan, retur, dan nilai inventori terpadu lintas seluruh Store, channel, dan gudang tanpa double-counting.",
    en: "Unified overview of sales, orders, returns, and inventory value across all Stores, channels, and warehouses with zero double-counting.",
  },

  // Order Health Performance (/insight/order-performance)
  orderPerfCategory: {
    id: "PROViO INSIGHT · OMNICHANNEL OPERATIONAL HEALTH",
    en: "PROViO INSIGHT · OMNICHANNEL OPERATIONAL HEALTH",
  },
  orderPerfTitle: { id: "Order Health Performance", en: "Order Health Performance" },
  orderPerfDesc: {
    id: "Pusat pemantauan performa operasional pesanan: pembatalan, keterlambatan kirim, SLA, retur, dan dampak finansialnya.",
    en: "Central monitoring for order operational health: cancellations, late shipments, SLA compliance, returns, and financial impact.",
  },

  // Heat Map (/insight/heatmap)
  heatmapTitle: { id: "Heat Map Analytics", en: "Heat Map Analytics" },
  heatmapDesc: {
    id: "Visualisasi intensitas penjualan, margin, konversi, dan pergerakan stok per produk, hari, dan jam.",
    en: "Visualize intensity of sales, margin, conversion, and stock movement across products, days, and hours.",
  },

  // Product Trends (/insight/product-trends)
  trendsTitle: { id: "Product Trend Intelligence", en: "Product Trend Intelligence" },
  trendsDesc: {
    id: "Deteksi dini produk yang naik daun, melambat, musiman, atau berisiko dead stock beserta rekomendasi tindakan.",
    en: "Early detection of rising, slowing, seasonal, or dead-stock-risk products with actionable recommendations.",
  },

  // Revenue & Profit (/insight/revenue-profit)
  revProfitTitle: { id: "Revenue & Profit Analytics", en: "Revenue & Profit Analytics" },

  // Topbar / Insight shared titles (also picked up by translateUI reverse map)
  tbDashboardPerforma: { id: "Dashboard Performa", en: "Performance Dashboard" },
  tbDashboardPerformaSub: {
    id: "Ringkasan performa penjualan produk",
    en: "Product sales performance summary",
  },
  tbSalesProSub: {
    id: "Visualisasi Kinerja & Insight Penjualan",
    en: "Sales Performance & Insight Visualization",
  },
  tbOpsCoreSub: {
    id: "Efisiensi Operasional & Analisa Risiko SLA",
    en: "Operational Efficiency & SLA Risk Analysis",
  },
  tbSlaRisk: { id: "Peringatan Risiko SLA 🚨", en: "SLA Risk Alert 🚨" },
  tbSlaRiskSub: {
    id: "Deteksi produk yang sering telat kirim dan beresiko penalti.",
    en: "Detect products frequently shipped late and at risk of penalties.",
  },
  tbReturnRateCity: { id: "Return Rate per Kota 📦↩️", en: "Return Rate by City 📦↩️" },
  tbReturnRateCitySub: {
    id: "Analisa pengembalian barang berdasarkan wilayah geografis.",
    en: "Analyze product returns by geographic region.",
  },
  tbProcessingTime: {
    id: "Waktu Proses dan Pengiriman ⏱️",
    en: "Processing & Shipping Time ⏱️",
  },
  tbProcessingTimeSub: {
    id: "Analisa P95 per produk dan rata-rata pengiriman ke berbagai kota.",
    en: "P95 analysis per product and average shipping time across cities.",
  },
  tbRiskGuardSub: {
    id: "Mitigasi Risiko Strategis & Pengawasan Operasional",
    en: "Strategic Risk Mitigation & Operational Oversight",
  },
  tbDaysClustering: {
    id: "Segmentasi Siklus Penjualan",
    en: "Sales Cycle Segmentation",
  },
  tbDaysClusteringSub: {
    id: "Segmentasi produk berdasarkan tingkat aktivitas dan recency (jumlah hari sejak penjualan terakhir).",
    en: "Segment products by activity level and recency (days since last sale).",
  },

  // page-meta.ts titles & subtitles (bidirectional ID <-> EN)
  pmInsightSub: {
    id: "Ringkasan performa penjualan dari data Shopee yang sudah Anda proses.",
    en: "Sales performance summary from your processed Shopee data.",
  },
  pmSalesProTitle: { id: "Ringkasan SalesPro", en: "SalesPro Overview" },
  pmSalesProSub: {
    id: "Visualisasi kinerja dan insight penjualan.",
    en: "Sales performance visualization and insights.",
  },
  pmSkuVelocityTitle: { id: "Kecepatan SKU", en: "SKU Velocity" },
  pmSkuVelocitySub: {
    id: "Analisis terpadu kecepatan perputaran penjualan SKU induk dan SKU variasi.",
    en: "Unified analysis of parent and variant SKU sales velocity.",
  },
  pmBestVariantsSub: {
    id: "Variasi produk dengan penjualan tertinggi.",
    en: "Top-performing product variations by sales volume.",
  },
  pmPriceDistSub: {
    id: "Sebaran transaksi berdasarkan rentang harga.",
    en: "Transaction distribution across price ranges.",
  },
  pmSkuPerfSub: {
    id: "Analisis terpadu omzet, unit terjual, kontribusi pendapatan, retur, dan SLA proses SKU induk & variasi.",
    en: "Unified analysis of revenue, units sold, share, returns, and SLA processing for parent and variant SKUs.",
  },
  pmOpsCoreSub: {
    id: "Efisiensi operasional dan analisis risiko SLA.",
    en: "Operational efficiency and SLA risk analysis.",
  },
  pmSlaRiskSub: {
    id: "Produk yang sering terlambat dikirim dan berisiko terkena penalti.",
    en: "Products frequently shipped late and at risk of penalties.",
  },
  pmCityReturnSub: {
    id: "Analisis pengembalian barang berdasarkan kota tujuan.",
    en: "Analyze product returns by destination city.",
  },
  pmProcessingSub: {
    id: "Waktu proses P95 per produk dan rata-rata pengiriman ke setiap kota.",
    en: "P95 processing time per product and average delivery time by city.",
  },
  pmAdEngineSub: {
    id: "Kesehatan kampanye Iklan Shopee, profit setelah HPP, dan prioritas tindakan.",
    en: "Shopee Ads campaign health, profit after COGS, and priority actions.",
  },
  pmFunnelSub: {
    id: "Tayangan → klik → pesanan setiap kampanye, dengan skor dan rekomendasi tindakan.",
    en: "Impressions → clicks → orders per campaign with scoring and action recommendations.",
  },
  pmAdCostSub: {
    id: "Biaya dan performa Iklan Shopee, ditarik langsung dari Shopee Open API.",
    en: "Shopee Ads cost and performance pulled directly from Shopee Open API.",
  },
  pmCpsSub: {
    id: "Biaya iklan per produk terjual dibanding batas impas dari margin HPP.",
    en: "Ad cost per unit sold compared against break-even COGS margin.",
  },
  pmProductTrendsSub: {
    id: "Potensi pasar setiap produk: pertumbuhan permintaan, profit, persaingan, dan risiko stok.",
    en: "Market potential per product: demand growth, profit, competition, and stock risk.",
  },
  pmProfitOSSub: {
    id: "Insight profit dan optimasi performa bisnis.",
    en: "Profit insights and business performance optimization.",
  },
  pmExecReportSub: {
    id: "Tinjauan performa finansial, operasional, pemasaran, dan risiko bisnis.",
    en: "Overview of financial, operational, marketing, and business risk performance.",
  },
  pmProdProfitSub: {
    id: "Profit per unit, efisiensi iklan, dan skor performa setiap produk.",
    en: "Profit per unit, ad efficiency, and performance score for each product.",
  },
  pmSegPerfSub: {
    id: "Segmentasi produk induk dan SKU variasi berdasarkan performa finansial.",
    en: "Segment parent products and variant SKUs by financial performance.",
  },
  pmPortfolioSub: {
    id: "Pemetaan portofolio produk dan profitabilitasnya.",
    en: "Product portfolio mapping and profitability breakdown.",
  },
  pmRiskGuardSub: {
    id: "Mitigasi risiko strategis dan pengawasan operasional.",
    en: "Strategic risk mitigation and operational oversight.",
  },
  pmReturnRiskSub: {
    id: "Produk yang menggerus pendapatan karena tingkat refund yang tinggi.",
    en: "Products eroding revenue due to high refund rates.",
  },
  pmCityRiskSub: {
    id: "Wilayah dengan tingkat retur tinggi untuk strategi logistik per kota.",
    en: "High-return regions to guide city-level logistics strategy.",
  },
  pmSalesTrendSub: {
    id: "Kecepatan penjualan per kuintil untuk mendeteksi produk yang mulai menurun.",
    en: "Sales velocity across quintiles to detect declining products.",
  },
  pmRevDropSub: {
    id: "Produk unggulan yang mengalami penurunan pendapatan tajam.",
    en: "Top products experiencing sharp revenue decline.",
  },
  pmDaysClusterSub: {
    id: "Segmentasi produk berdasarkan aktivitas dan jumlah hari sejak penjualan terakhir.",
    en: "Segment products by activity level and days since last sale.",
  },
  pmSlaAlertsSub: {
    id: "Produk dengan keterlambatan pengiriman kritis, untuk mencegah penalti marketplace.",
    en: "Products with critical shipping delays to prevent marketplace penalties.",
  },

  // Topbar Download menu & PDF modal
  downloadBtn: { id: "Unduh", en: "Download" },
  preparingBtn: { id: "Menyiapkan…", en: "Preparing…" },
  downloadPng: { id: "Gambar (PNG)", en: "Image (PNG)" },
  downloadPngHint: { id: "Tangkapan layar laporan ini.", en: "Screenshot of this report." },
  downloadPdf: { id: "Dokumen (PDF)", en: "Document (PDF)" },
  downloadPdfHint: { id: "Ekspor dengan opsi kata sandi.", en: "Export with optional password." },
  pdfSecurityTitle: { id: "Keamanan Dokumen PDF", en: "PDF Document Security" },
  pdfSecurityDesc: {
    id: "Lindungi laporan eksekutif Anda dengan sandi.",
    en: "Protect your executive report with a password.",
  },
  pdfNoPassword: { id: "Tanpa Password", en: "No Password" },
  pdfNoPasswordDesc: {
    id: "Dokumen dapat dibuka langsung oleh siapa saja.",
    en: "Anyone can open the document directly.",
  },
  pdfWithPassword: { id: "Proteksi Password", en: "Password Protection" },
  pdfWithPasswordDesc: {
    id: "Memerlukan kata sandi untuk membuka dokumen PDF.",
    en: "Requires a password to open the PDF document.",
  },
  pdfPasswordLabel: { id: "Kata Sandi PDF", en: "PDF Password" },
  pdfPasswordPlaceholder: {
    id: "Masukkan password dokumen...",
    en: "Enter document password...",
  },
  pdfPasswordWarn: {
    id: "⚠️ Simpan password Anda! Dokumen tidak dapat dibuka jika lupa password.",
    en: "⚠️ Save your password! The document cannot be opened if forgotten.",
  },
  pdfCancel: { id: "Batal", en: "Cancel" },
  pdfExport: { id: "Ekspor PDF", en: "Export PDF" },
};
