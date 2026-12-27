import type { TranslationDict } from "../types";

export const growthDict: TranslationDict = {
  // Shell shared labels
  badgeGrowth: {
    id: "PROViO Growth · Otomasi Iklan",
    en: "PROViO Growth · Ads Automation",
  },
  badgeWorkflow: {
    id: "AI → Persetujuan Manusia → Eksekusi → Evaluasi",
    en: "AI → Human Approval → Execution → Evaluation",
  },
  menuAriaLabel: { id: "Menu Otomasi Iklan", en: "Ads Automation Menu" },
  noStoreAccess: { id: "Belum Ada Akses Store", en: "No Store Access" },
  allAllowedStores: {
    id: "Semua Store Diizinkan ({count} Store)",
    en: "All Allowed Stores ({count} Stores)",
  },
  allStores: { id: "Semua Store", en: "All Stores" },
  daySuffix: { id: "{days}H", en: "{days}D" },
  tabAiRecs: { id: "Rekomendasi AI", en: "AI Recommendations" },
  tabApprovals: { id: "Pusat Persetujuan", en: "Approval Center" },

  // Growth page titles & subtitles (bidirectional via translateUI in GrowthShell)
  overviewTitle: {
    id: "Ringkasan Pemasaran & Otomasi Iklan",
    en: "Marketing & Ads Automation Overview",
  },
  overviewSub: {
    id: "Optimasi iklan Shopee berbasis Multi-Source AI Intelligence untuk mencapai Maximum Sustainable Profit.",
    en: "Optimize Shopee Ads with Multi-Source AI Intelligence for maximum sustainable profit.",
  },
  salesAnalysisTitle: {
    id: "Analisis Penjualan & Perbandingan Periode",
    en: "Sales Analysis & Period Comparison",
  },
  salesAnalysisSub: {
    id: "Bandingkan performa penjualan dua periode tanggal (misal Jul / Okt vs Des), dan bedah dampak beda jumlah hari, volume order vs AOV, SKU habis stok, serta Iklan Shopee.",
    en: "Compare sales performance across two date periods and analyze day-count, order volume vs AOV, stockout SKUs, and Shopee Ads impact.",
  },
  shopeeAdsTitle: {
    id: "Matriks Multi-Sumber Iklan Shopee",
    en: "Shopee Ads Multi-Source Matrix",
  },
  shopeeAdsSub: {
    id: "Performa kampanye iklan Shopee yang digabungkan secara exact-ID dengan HPP Final PROViO Procure dan Ketersediaan Stok PROViO Inventory.",
    en: "Shopee Ads campaign performance joined by exact ID with final COGS from PROViO Procure and stock availability from PROViO Inventory.",
  },
  boostSub: {
    id: "Naikkan posisi produk di Shopee, gratis. Tiap toko punya 5 slot, dan satu produk menempatinya sekitar 4 jam.",
    en: "Boost product visibility on Shopee for free. Each shop has 5 slots lasting around 4 hours per product.",
  },
  promotionsSub: {
    id: "Promo Shopee yang dihitung dari profit sebenarnya: setelah semua potongan Shopee, HPP, dan biaya kemasan.",
    en: "Shopee promotions calculated from true profit: after all marketplace fees, COGS, and packaging costs.",
  },
  recommendationsTitle: {
    id: "Mesin Rekomendasi AI",
    en: "AI Recommendations Engine",
  },
  recommendationsSub: {
    id: "Rekomendasi optimasi iklan berbasis 4 dimensi (Advertising Efficiency, Product Profitability, Inventory Readiness, Business Growth Opportunity).",
    en: "Ad optimization recommendations across 4 dimensions: advertising efficiency, product profitability, inventory readiness, and growth opportunity.",
  },
  approvalsTitle: {
    id: "Pusat Persetujuan Human-in-the-Loop",
    en: "Human-in-the-Loop Approval Center",
  },
  approvalsSub: {
    id: "Seluruh rekomendasi iklan wajib melewati persetujuan manusia beserta validasi kesegaran data & ketersediaan stok sebelum dieksekusi.",
    en: "Every ad recommendation requires human approval plus data freshness and stock availability validation before execution.",
  },
  profitOptTitle: {
    id: "Intelijen Optimasi Profit",
    en: "Profit Optimization Intelligence",
  },
  profitOptSub: {
    id: "Simulasi alokasi budget iklan antarkampanye, dan riwayat harga, ROAS, serta profit per produk untuk menemukan kombinasi paling menguntungkan.",
    en: "Simulate ad budget allocation across campaigns and review price, ROAS, and profit history per product.",
  },
  reviewTasksSub: {
    id: "Daftar tindak lanjut kampanye yang di-pause beserta evaluasi lengkap 4 tahap Marketing Funnel, unit economics HPP, kesiapan stok, dan rekomendasi perbaikan sebelum relaunch.",
    en: "Follow-up queue for paused campaigns with 4-stage funnel evaluation, COGS unit economics, stock readiness, and relaunch recommendations.",
  },
  rulesTitle: {
    id: "Aturan Otomasi & Ambang Batas",
    en: "Automation Rules & Thresholds",
  },
  rulesSub: {
    id: "Aturan profitabilitas, batas ROAS, batas kenaikan budget, dan ketersediaan stok minimum yang dapat disesuaikan per Seller atau Store.",
    en: "Configurable profitability rules, ROAS limits, budget cap increments, and minimum stock thresholds per Seller or Store.",
  },
  executionsTitle: {
    id: "Riwayat Eksekusi & Evaluasi Performa",
    en: "Execution History & Performance Evaluation",
  },
  executionsSub: {
    id: "Jejak 12-tahap Execution Service (revalidasi live Insight, Procure, Sentrix & Expiration) serta pengukuran hasil kembali ke PROViO Insight.",
    en: "12-stage Execution Service audit trail with live revalidation and post-execution outcome tracking.",
  },
  settingsTitle: {
    id: "Pengaturan & Tata Kelola PROViO Growth",
    en: "PROViO Growth Settings & Governance",
  },
  settingsSub: {
    id: "Konfigurasi koneksi Shopee Ads, guardrail keselamatan AI, dan jejak audit append-only.",
    en: "Configure Shopee Ads connections, AI safety guardrails, and append-only audit trails.",
  },

  // Profit Calculator (/growth/calculator)
  calcCategory: {
    id: "PROVIO GROWTH · SIMULATOR UNIT ECONOMICS & HARGA",
    en: "PROVIO GROWTH · UNIT ECONOMICS & PRICING SIMULATOR",
  },
  calcTitle: { id: "Kalkulator Profit & Margin", en: "Profit & Margin Calculator" },
  calcDesc: {
    id: "Simulasi struktur harga jual, HPP, potongan biaya marketplace, alokasi iklan, sensitivitas margin, dan titik harga ideal untuk Single SKU maupun Multi-Variasi.",
    en: "Simulate selling prices, COGS, marketplace fees, ad allocation, margin sensitivity, and ideal price points for single or multi-variant SKUs.",
  },

  // Growth Overview (/growth)
  ovLoading: {
    id: "Memuat Unified Intelligence Context (Insight + Procure + Sentrix)...",
    en: "Loading Unified Intelligence Context (Insight + Procure + Sentrix)...",
  },
  ovLoadError: {
    id: "Gagal memuat PROViO Growth Overview:",
    en: "Failed to load PROViO Growth Overview:",
  },
  ovBannerEyebrow: {
    id: "Arsitektur Maximum Sustainable Profit · Periode {period}",
    en: "Maximum Sustainable Profit Architecture · Period {period}",
  },
  ovBannerDescPrefix: { id: "AI menganalisis", en: "AI analyzes" },
  ovBannerDescMid: { id: "kampanye Shopee Ads (", en: "Shopee Ads campaigns (" },
  ovBannerDescSuffix: {
    id: "terpetakan exact-ID ke HPP Procure & Gudang Sentrix). Semua perubahan wajib disetujui manusia sebelum dieksekusi.",
    en: "mapped by exact ID to Procure COGS & Sentrix Warehouse). All changes require human approval before execution.",
  },
  ovRunAiBtn: { id: "Jalankan Analisis AI", en: "Run AI Analysis" },
  ovProfitCalcBtn: { id: "Kalkulator Profit", en: "Profit Calculator" },
  ovApprovalCenterBtn: {
    id: "Pusat Persetujuan ({count})",
    en: "Approval Center ({count})",
  },
  ovQuickAdEngineDesc: {
    id: "Kesehatan kampanye iklan Shopee, profit setelah HPP, dan prioritas tindakan.",
    en: "Shopee Ads campaign health, profit after COGS, and priority actions.",
  },
  ovQuickFunnelDesc: {
    id: "Analisis tayangan → klik → pesanan per kampanye beserta skor kuartil toko.",
    en: "Impressions → clicks → orders analysis per campaign with store quartile score.",
  },
  ovQuickCpsDesc: {
    id: "Biaya iklan per produk terjual dibanding batas impas (CPS) dari margin HPP.",
    en: "Ad cost per unit sold versus break-even (CPS) limit from COGS margin.",
  },
  ovQuickAdCostDesc: {
    id: "Rincian biaya harian & sinkronisasi langsung kampanye dari Shopee Open API.",
    en: "Daily cost breakdown & direct campaign sync from Shopee Open API.",
  },
  ovKpiAdProfit: { id: "Profit Iklan Aktual", en: "Actual Advertising Profit" },
  ovKpiAdProfitSub: {
    id: "Setelah HPP Final Procure, fee platform & biaya iklan",
    en: "After final Procure COGS, platform fees & ad spend",
  },
  ovKpiUplift: {
    id: "Potensi Profit Uplift (14H)",
    en: "Potential Profit Uplift (14D)",
  },
  ovKpiUpliftSub: {
    id: "Dari {count} rekomendasi AI menunggu approval",
    en: "From {count} AI recommendations awaiting approval",
  },
  ovKpiAdSpend: { id: "Belanja Iklan & Blended ROAS", en: "Ad Spend & Blended ROAS" },
  ovKpiCampaigns: { id: "Kampanye Aktif & Rugi", en: "Active & Loss-Making Campaigns" },
  ovKpiCampaignsSub: {
    id: "{count} kampanye merugi terdeteksi",
    en: "{count} loss-making campaigns detected",
  },
  ovKpiRisk: { id: "Risiko Stok & Alert HPP", en: "Stock Risk & COGS Alert" },
  ovKpiRiskValue: { id: "{stock} Stok · {hpp} HPP", en: "{stock} Stock · {hpp} COGS" },
  ovKpiRiskSub: {
    id: "{count} tindakan telah dieksekusi",
    en: "{count} actions executed",
  },
  ovAdaptersTitle: {
    id: "Multi-Source Intelligence Integration Layer",
    en: "Multi-Source Intelligence Integration Layer",
  },
  ovAdaptersDesc: {
    id: "Kepemilikan data tegas: Analytics dari PROViO Insight · HPP & Landed Cost dari PROViO Procure · Available Stock dari PROViO Inventory",
    en: "Clear data ownership: Analytics from PROViO Insight · COGS & Landed Cost from PROViO Procure · Available Stock from PROViO Inventory",
  },
  ovAdaptersBadge: {
    id: "Zero Logic Duplication · Exact-ID Joined",
    en: "Zero Logic Duplication · Exact-ID Joined",
  },
  ovConnected: { id: "TERHUBUNG · {freshness}", en: "CONNECTED · {freshness}" },
  ovUnavailable: { id: "TIDAK TERSEDIA", en: "UNAVAILABLE" },
  ovCompleteness: { id: "Kelengkapan {pct}%", en: "Completeness {pct}%" },
  ovChartTitle: {
    id: "Tren Harian Ad Revenue, Ad Spend & Advertising Profit",
    en: "Daily Trend: Ad Revenue, Ad Spend & Advertising Profit",
  },
  ovChartDesc: {
    id: "Sumber: PROViO Insight (shopee_ads_campaign_daily) + Margin Kontribusi HPP Procure",
    en: "Source: PROViO Insight (shopee_ads_campaign_daily) + Procure COGS Contribution Margin",
  },
  ovChartEmpty: {
    id: "Belum ada data harian iklan pada rentang ini.",
    en: "No daily ads data available in this date range.",
  },
  ovDistTitle: {
    id: "Distribusi Rekomendasi AI Aktif",
    en: "Active AI Recommendation Distribution",
  },
  ovViewAll: { id: "Lihat Semua →", en: "View All →" },
  ovTopRecTitle: {
    id: "Rekomendasi Prioritas Tertinggi (Menunggu Human Approval)",
    en: "Top Priority Recommendations (Awaiting Human Approval)",
  },
  ovTopRecDesc: {
    id: "Setiap rekomendasi menampilkan hanya modul sumber yang benar-benar digunakan dalam keputusan AI",
    en: "Each recommendation displays only the source modules actually used in the AI decision",
  },
  ovSimProfitOpt: {
    id: "Simulasi Optimasi Profit",
    en: "Profit Optimization Simulation",
  },
  ovTopRecEmptyPrefix: { id: "Belum ada rekomendasi aktif. Klik", en: "No active recommendations yet. Click" },
  ovTopRecEmptySuffix: {
    id: "untuk menganalisis portofolio kampanye Shopee Ads.",
    en: "to analyze your Shopee Ads campaign portfolio.",
  },
  ovReviewApprove: { id: "Tinjau & Setujui", en: "Review & Approve" },
  ovFlowTitle: { id: "Alur Bisnis Closed-Loop", en: "Closed-Loop Business Flow" },
  ovFlow1: {
    id: "1. PROViO Insight + Procure + Sentrix",
    en: "1. PROViO Insight + Procure + Sentrix",
  },
  ovFlow2: {
    id: "2. Unified Intelligence Context",
    en: "2. Unified Intelligence Context",
  },
  ovFlow3: {
    id: "3. AI Recommendation & Profit Engine",
    en: "3. AI Recommendation & Profit Engine",
  },
  ovFlow4: {
    id: "4. Pusat Persetujuan Manusia",
    en: "4. Human Approval Center",
  },
  ovFlow5: {
    id: "5. Revalidasi Kebijakan & Eksekusi Shopee",
    en: "5. Policy Revalidation & Shopee Execution",
  },
  ovFlow6: {
    id: "6. Evaluasi Performa → PROViO Insight",
    en: "6. Performance Evaluation → PROViO Insight",
  },
};
