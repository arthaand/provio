import type { TranslationDict } from "../types";

export const demandDict: TranslationDict = {
  // Coverage & Stockout tabs
  tabCoverage: { id: "Cakupan Stok (Stock Coverage)", en: "Stock Coverage" },
  tabStockout: { id: "Prediksi Habis Stok (Stockout)", en: "Stockout Prediction" },

  // Dead Stock (/intelligence/dead-stock)
  deadCategory: {
    id: "DEMAND ENGINE · INVENTORY INTELLIGENCE",
    en: "DEMAND ENGINE · INVENTORY INTELLIGENCE",
  },
  deadTitle: { id: "Analisis Dead Stock", en: "Dead Stock Analysis" },
  deadDesc: {
    id: "Identifikasi persediaan tidak bergerak (≥60 hari) yang mengikat modal kerja dengan filter lengkap per gudang, aging, kategori, brand, stok, dan modal tertahan.",
    en: "Identify slow-moving inventory (≥60 days) tying up working capital with full filters by warehouse, aging, category, brand, stock, and locked capital.",
  },
  deadKpiAging: { id: "Avg Aging", en: "Avg Aging" },
  deadKpiHoldingCost: { id: "Est. Holding Cost / Bln", en: "Est. Holding Cost / Mo" },

  // Valuation (/intelligence/valuation)
  valCategory: {
    id: "DEMAND ENGINE · INVENTORY INTELLIGENCE",
    en: "DEMAND ENGINE · INVENTORY INTELLIGENCE",
  },
  valTitle: { id: "Valuasi Persediaan", en: "Inventory Valuation" },
  valDesc: {
    id: "Perhitungan nilai buku persediaan berdasarkan metode Weighted Average Cost (WAC) maupun First-In First-Out (FIFO) dengan filter lengkap.",
    en: "Inventory book value calculation using Weighted Average Cost (WAC) or First-In First-Out (FIFO) with comprehensive filters.",
  },
  valKpiDamaged: { id: "Damaged / Write-Off Reserve", en: "Damaged / Write-Off Reserve" },
};
