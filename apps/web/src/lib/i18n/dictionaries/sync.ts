import type { TranslationDict } from "../types";

export const syncDict: TranslationDict = {
  // Sync Dashboard (/sync/dashboard)
  dashCategory: {
    id: "CENTRAL PRODUCT & INVENTORY MANAGEMENT HUB",
    en: "CENTRAL PRODUCT & INVENTORY MANAGEMENT HUB",
  },
  dashTitle: {
    id: "Dashboard Sinkronisasi Produk & Stok",
    en: "Product & Inventory Sync Dashboard",
  },
  dashDesc: {
    id: "Sentrix menjadi pusat otoritas tunggal untuk seluruh alur sinkronisasi katalog, pemetaan SKU, rekonsiliasi stok, dan resolusi konflik lintas channel (Shopee ↔ Sentrix ↔ Loopa).",
    en: "Single source of truth for all catalog synchronization, SKU mapping, stock reconciliation, and cross-channel conflict resolution (Shopee ↔ Sentrix ↔ Loopa).",
  },
  dashKpiMaster: { id: "Total Master Products", en: "Total Master Products" },
  dashKpiConnected: { id: "Total Connected Products", en: "Total Connected Products" },
  dashKpiNotSynced: { id: "Products Not Synced", en: "Products Not Synced" },
  dashKpiFailed: { id: "Sync Failed", en: "Sync Failed" },
  dashKpiMismatch: { id: "Inventory Mismatches", en: "Inventory Mismatches" },
  dashKpiLastSync: { id: "Last Synchronization", en: "Last Synchronization" },

  // Product Sync (/sync/products)
  prodCategory: {
    id: "PRODUCT & INVENTORY SYNC · CENTRAL CATALOG ENGINE",
    en: "PRODUCT & INVENTORY SYNC · CENTRAL CATALOG ENGINE",
  },
  prodTitle: { id: "Sinkronisasi Produk", en: "Product Synchronization" },
  prodDesc: {
    id: "Kelola sinkronisasi informasi produk, deskripsi, gambar, atribut, varian, dan SKU secara terpusat melalui Sentrix. Pilih arah Source & Destination secara eksplisit dan tinjau perubahan sebelum dijalankan.",
    en: "Manage centralized product info, descriptions, images, attributes, variants, and SKUs. Explicitly choose Source & Destination directions and review changes before running.",
  },

  // Inventory Sync (/sync/inventory)
  invCategory: {
    id: "PRODUCT & INVENTORY SYNC · CENTRAL STOCK AUTHORITY",
    en: "PRODUCT & INVENTORY SYNC · CENTRAL STOCK AUTHORITY",
  },
  invTitle: { id: "Sinkronisasi Stok", en: "Inventory Synchronization" },
  invDesc: {
    id: "Sentrix adalah satu-satunya pusat otoritas stok. Stok fisik gudang dihitung menggunakan rumus baku Sentrix sebelum dialokasikan ke Shopee, Loopa, atau seluruh channel.",
    en: "Central stock authority. Physical warehouse stock is calculated using standard formulas before being allocated to Shopee, Loopa, or other channels.",
  },

  // SKU Mapping (/sync/sku-mapping)
  mapCategory: {
    id: "PRODUCT & INVENTORY SYNC · CROSS-CHANNEL SKU REGISTRY",
    en: "PRODUCT & INVENTORY SYNC · CROSS-CHANNEL SKU REGISTRY",
  },
  mapTitle: { id: "Pemetaan SKU Lintas Kanal", en: "Cross-Channel SKU Mapping" },
  mapDesc: {
    id: "Satu Master SKU dapat memetakan banyak External SKU (mis. Shopee SP-TIE-BLK-001 & Loopa LP-TIE-BLK-001). Pencocokan otomatis hanya menggunakan kode SKU tervalidasi, tidak pernah menggabungkan berdasarkan nama produk.",
    en: "One Master SKU can map to multiple External SKUs. Auto-matching uses validated SKU codes only — never product names.",
  },
  mapKpiValidated: { id: "Validated SKU Mappings", en: "Validated SKU Mappings" },
  mapKpiUnmapped: { id: "Unmapped Channel SKUs", en: "Unmapped Channel SKUs" },
  mapKpiDuplicate: { id: "Duplicate External SKUs", en: "Duplicate External SKUs" },

  // Sync History (/sync/history)
  histCategory: {
    id: "PRODUCT & INVENTORY SYNC · AUDIT TRAIL & CONFLICT GOVERNANCE",
    en: "PRODUCT & INVENTORY SYNC · AUDIT TRAIL & CONFLICT GOVERNANCE",
  },
  histTitle: {
    id: "Riwayat Sinkronisasi & Resolusi Konflik",
    en: "Sync History & Conflict Resolution",
  },
  histDesc: {
    id: "Pantau seluruh eksekusi sinkronisasi asinkron, inspeksi data sebelum & sesudah sinkronisasi, ulangi item yang gagal secara idempoten, dan putuskan resolusi konflik otoritas data.",
    en: "Monitor async sync executions, inspect before & after payloads, idempotently retry failed items, and resolve data authority conflicts.",
  },

  // Sync Settings (/sync/settings)
  setTitle: { id: "Pengaturan Sinkronisasi", en: "Sync Settings" },
  setDesc: {
    id: "Atur cara sinkronisasi produk dan stok antara Sentrix, Shopee, Loopa, TikTok Shop, dan Tokopedia.",
    en: "Configure how products and inventory sync across Sentrix, Shopee, Loopa, TikTok Shop, and Tokopedia.",
  },

  // Reports: Inventory (/reports/inventory)
  repInvCategory: {
    id: "REPORTS · EXECUTIVE INVENTORY SNAPSHOT",
    en: "REPORTS · EXECUTIVE INVENTORY SNAPSHOT",
  },
  repInvTitle: {
    id: "Laporan Valuasi & Posisi Inventori",
    en: "Inventory Valuation & Stock Position Reports",
  },
  repInvDesc: {
    id: "Laporan posisi saldo fisik, stok siap jual, reservasi, dan nilai buku persediaan untuk penutupan buku bulanan.",
    en: "Snapshot report of physical balance, sellable stock, reservations, and book value for monthly closing.",
  },
  repInvKpiSkus: { id: "Total SKUs Reported", en: "Total SKUs Reported" },
  repInvKpiPhysical: { id: "Total Physical Units", en: "Total Physical Units" },
  repInvKpiAvailable: { id: "Total Available Units", en: "Total Available Units" },
  repInvKpiBookValue: { id: "Total Book Value", en: "Total Book Value" },

  // Reports: Movements (/reports/movements)
  repMovCategory: { id: "REPORTS · FLOW VELOCITY", en: "REPORTS · FLOW VELOCITY" },
  repMovTitle: { id: "Laporan Mutasi Stok", en: "Stock Movement Reports" },
  repMovDesc: {
    id: "Rekapitulasi pergerakan buku besar inventori (inbound, pengeluaran penjualan, dan koreksi opname) per gudang milik Seller aktif.",
    en: "Summary of inventory ledger movements (inbound, outbound sales, and opname adjustments) per active Seller warehouse.",
  },
  repMovKpiInbound: { id: "Total Inbound", en: "Total Inbound" },
  repMovKpiOutbound: { id: "Total Outbound", en: "Total Outbound" },
  repMovKpiEntries: { id: "Ledger Entries", en: "Ledger Entries" },
  repMovKpiWarehouses: { id: "Warehouses Reported", en: "Warehouses Reported" },

  // Reports: Warehouses (/reports/warehouses)
  repWhCategory: {
    id: "REPORTS · WAREHOUSE SLA & PRODUCTIVITY",
    en: "REPORTS · WAREHOUSE SLA & PRODUCTIVITY",
  },
  repWhTitle: { id: "Laporan Performa Gudang", en: "Warehouse Performance Report" },
  repWhDesc: {
    id: "Metrik saldo fisik, ketersediaan siap jual, dan reservasi pesanan per gudang milik Seller aktif.",
    en: "Physical stock balance, sellable availability, and order reservation metrics per active Seller warehouse.",
  },
  repWhKpiActive: { id: "Active Warehouses", en: "Active Warehouses" },
  repWhKpiPhysical: { id: "Total Physical Units", en: "Total Physical Units" },
  repWhKpiAvailable: { id: "Available to Sell", en: "Available to Sell" },
  repWhKpiReserved: { id: "Reserved by Orders", en: "Reserved by Orders" },

  // Logs (/logs)
  logsCategory: {
    id: "REPORTS · COMPLIANCE & SECURITY TRAIL",
    en: "REPORTS · COMPLIANCE & SECURITY TRAIL",
  },
  logsTitle: { id: "Log Audit Inventori Lengkap", en: "Complete Inventory Audit Logs" },
  logsDesc: {
    id: "Jejak audit real-time dari database untuk setiap perubahan stok, harga/HPP, persetujuan rekonsiliasi, pengaturan sinkronisasi, dan koneksi marketplace (tanpa menyimpan token/secret).",
    en: "Real-time database audit trail for every stock change, price/COGS update, reconciliation approval, sync setting, and marketplace connection (no tokens/secrets stored).",
  },
  logsKpiTotal: { id: "Total Recorded Events", en: "Total Recorded Events" },
  logsKpiUser: { id: "User Actions", en: "User Actions" },
  logsKpiSystem: { id: "System & Provider", en: "System & Provider" },
  logsKpiErrors: { id: "Denied / Error Events", en: "Denied / Error Events" },
};
