import type { TranslationDict } from "../types";

export const purchaseDict: TranslationDict = {
  // Overview (/purchase)
  overviewCategory: {
    id: "MANAJEMEN PEMBELIAN · PUSAT PENGADAAN",
    en: "PURCHASE MANAGEMENT · PROCUREMENT HUB",
  },
  overviewTitle: { id: "Ringkasan Pembelian", en: "Purchase Overview" },
  overviewDesc: {
    id: "Kendali pengadaan barang dari supplier hingga penerimaan gudang (GRN) yang terintegrasi otomatis ke Central Inventory dan seluruh marketplace.",
    en: "Manage procurement from suppliers through goods receiving (GRN), automatically synced with Central Inventory and all marketplaces.",
  },
  receiveGoodsBtn: { id: "Terima Barang (GRN)", en: "Receive Goods (GRN)" },
  createPoBtn: { id: "Buat Purchase Order", en: "Create Purchase Order" },
  totalPurchaseMonth: { id: "Total Pembelian Bulan Ini", en: "Total Purchase This Month" },
  totalPurchaseValue: { id: "Total Nilai Pembelian", en: "Total Purchase Value" },
  inclTaxShipping: { id: "Termasuk pajak & ongkir", en: "Including tax & shipping" },
  openPos: { id: "Purchase Order Terbuka", en: "Open Purchase Orders" },
  draftToPartial: { id: "Draft s/d Partial", en: "Draft to Partial" },
  pendingReceiving: { id: "Menunggu Penerimaan", en: "Pending Receiving" },
  recordedAsIncoming: { id: "Tercatat sbg Incoming", en: "Recorded as Incoming" },
  completedPos: { id: "PO Selesai", en: "Completed POs" },
  allInInventory: { id: "100% masuk inventori", en: "100% in inventory" },
  totalSuppliers: { id: "Total Supplier", en: "Total Suppliers" },
  activeSuppliersSub: { id: "{count} supplier aktif", en: "{count} active suppliers" },
  workflowTitle: {
    id: "Alur Integrasi Central Inventory End-to-End",
    en: "End-to-End Central Inventory Integration Workflow",
  },
  trendTitle: { id: "Tren Nilai Pembelian", en: "Purchase Value Trend" },
  trendDesc: {
    id: "Nilai pembelian bulanan ke seluruh supplier (Juta Rupiah)",
    en: "Monthly purchase value across all suppliers (Million IDR)",
  },
  fullReportLink: { id: "Laporan Lengkap →", en: "Full Report →" },
  topSuppliersTitle: { id: "Supplier Teratas", en: "Top Suppliers" },
  topSuppliersDesc: {
    id: "Berdasarkan total nilai Purchase Order aktif",
    en: "Ranked by active Purchase Order value",
  },
  allSuppliersLink: { id: "Semua Supplier →", en: "All Suppliers →" },
  recentPosTitle: { id: "Purchase Order Terbaru", en: "Recent Purchase Orders" },
  managePosLink: { id: "Kelola PO", en: "Manage POs" },
  recentGrnsTitle: { id: "Penerimaan Barang Terbaru", en: "Recent Goods Receiving" },
  openGrnsLink: { id: "Buka GRN", en: "Open GRNs" },
  outstandingPosTitle: { id: "PO Belum Diterima Penuh", en: "Outstanding Purchase Orders" },
  remainingUnits: { id: "Sisa {qty} unit", en: "{qty} units remaining" },
  receiveGoodsLink: { id: "Terima Barang →", en: "Receive Goods →" },
  sellable: { id: "layak jual", en: "sellable" },
  damagedRejectedShort: { id: "rusak/ditolak", en: "damaged/rejected" },
  syncActive: { id: "Sync aktif", en: "Sync active" },
  millionShort: { id: "Juta", en: "M" },
  purchaseValueLabel: { id: "Nilai Pembelian", en: "Purchase Value" },

  // Suppliers (/purchase/suppliers)
  suppliersCategory: {
    id: "MANAJEMEN PEMBELIAN · SUPPLIER",
    en: "PURCHASE MANAGEMENT · SUPPLIERS",
  },
  suppliersTitle: { id: "Supplier", en: "Suppliers" },
  suppliersDesc: {
    id: "Data master pemasok: termin pembayaran, kontak PIC, dan riwayat pembelian per supplier.",
    en: "Supplier master data: payment terms, contact person, and purchase history per supplier.",
  },
  addSupplierBtn: { id: "Tambah Supplier", en: "Add Supplier" },
  activeSuppliers: { id: "Supplier Aktif", en: "Active Suppliers" },
  productCategories: { id: "Kategori Produk", en: "Product Categories" },
  suppliersWithLinks: {
    id: "{count} supplier punya link produk",
    en: "{count} suppliers have product links",
  },
  totalSpendNonCancelled: {
    id: "Total Pembelian (non-batal)",
    en: "Total Spend (non-cancelled)",
  },
  supplierSearchPlaceholder: {
    id: "Cari supplier, kode, PIC, email, produk, atau kategori...",
    en: "Search supplier, code, contact, email, product, or category...",
  },
  uncategorized: { id: "Tanpa kategori", en: "Uncategorized" },
  emailAndAddress: { id: "Email & Alamat", en: "Email & Address" },
  address: { id: "Alamat", en: "Address" },
  purchaseHistory: { id: "Riwayat Pembelian", en: "Purchase History" },
  noSupplierPos: {
    id: "Belum ada Purchase Order untuk supplier ini.",
    en: "No Purchase Orders for this supplier yet.",
  },
  supplierDeleted: { id: "Supplier {name} dihapus.", en: "Supplier {name} deleted." },

  // Goods Receiving (/purchase/receiving)
  grnCategory: {
    id: "MANAJEMEN PEMBELIAN · PENERIMAAN BARANG (GRN)",
    en: "PURCHASE MANAGEMENT · GOODS RECEIVING (GRN)",
  },
  grnTitle: { id: "Penerimaan Barang (GRN)", en: "Goods Receiving" },
  grnDesc: {
    id: "Penerimaan barang dari Purchase Order. Barang layak jual masuk ke stok lewat ledger dan otomatis dikirim ke marketplace; barang rusak dan ditolak dipisahkan dari stok jual.",
    en: "Receive goods from Purchase Orders. Sellable units enter inventory via ledger and auto-sync to marketplaces; damaged and rejected units are separated from sellable stock.",
  },
  grnNoPo: { id: "No. GRN & PO", en: "GRN & PO No." },
  grnSupplierLoc: { id: "Supplier & Lokasi", en: "Supplier & Location" },
  grnReceived: { id: "Datang", en: "Received" },
  grnDamagedRejected: { id: "Rusak / Ditolak", en: "Damaged / Rejected" },
  grnAccepted: { id: "Diterima Baik", en: "Accepted" },
  grnOutstanding: { id: "Sisa PO", en: "PO Remaining" },
  grnStockSync: { id: "Stok & Sinkronisasi", en: "Stock & Sync" },
  grnPoReady: { id: "PO Siap Diterima", en: "POs Ready to Receive" },
  grnAcceptedUnits: { id: "Unit Diterima Baik", en: "Accepted Units" },
  grnIntoSellable: { id: "Masuk ke stok jual", en: "Added to sellable stock" },
  grnNotSellable: { id: "Tidak masuk stok jual", en: "Excluded from sellable stock" },
  grnWithSync: { id: "GRN dengan Sinkronisasi", en: "GRNs with Sync" },
  grnTriggersSync: {
    id: "Memicu update stok marketplace",
    en: "Triggers marketplace stock sync",
  },
  grnSearchPlaceholder: {
    id: "Cari No. GRN, PO, supplier, atau gudang...",
    en: "Search GRN No., PO, supplier, or warehouse...",
  },

  // Purchase Orders (/purchase/orders)
  poCategory: {
    id: "MANAJEMEN PEMBELIAN · PURCHASE ORDER",
    en: "PURCHASE MANAGEMENT · PURCHASE ORDERS",
  },
  poTitle: { id: "Purchase Orders", en: "Purchase Orders" },
  poDesc: {
    id: "Kelola pesanan pembelian ke supplier, persetujuan dual-control, nilai PO aktif, dan status pengiriman.",
    en: "Manage supplier purchase orders, dual-control approvals, active PO values, and delivery status.",
  },

  // HPP (/purchase/cost)
  hppCategory: {
    id: "MANAJEMEN PEMBELIAN · HARGA POKOK (HPP)",
    en: "PURCHASE MANAGEMENT · COST OF GOODS (COGS)",
  },
  hppTitle: { id: "Cost of Goods (HPP)", en: "Cost of Goods (HPP)" },
  hppDesc: {
    id: "Riwayat dan manajemen harga pokok penjualan (HPP) berdasarkan metode penilaian stok dan biaya mendarat (landed cost).",
    en: "History and management of cost of goods sold (COGS) based on costing method and landed cost.",
  },

  // Reports (/purchase/reports)
  reportsCategory: {
    id: "MANAJEMEN PEMBELIAN · ANALITIK & EKSPOR",
    en: "PURCHASE MANAGEMENT · ANALYTICS & EXPORT",
  },
  reportsTitle: { id: "Laporan Pembelian", en: "Purchase Reports" },
  reportsDesc: {
    id: "Analisis ringkasan pembelian, performa supplier, histori harga beli, dan PO belum selesai dengan ekspor Excel/CSV.",
    en: "Analyze purchase summaries, supplier performance, unit cost history, and outstanding POs with Excel/CSV export.",
  },
  tabSummary: { id: "Ringkasan Pembelian", en: "Purchase Summary" },
  tabBySupplier: { id: "Per Supplier", en: "By Supplier" },
  tabByProduct: { id: "Per Produk", en: "By Product" },
  tabByWarehouse: { id: "Per Gudang", en: "By Warehouse" },
  tabCostHistory: { id: "Riwayat Harga Beli", en: "Cost History" },
  tabOutstanding: { id: "PO Belum Selesai", en: "Outstanding POs" },
  exportExcel: { id: "Export Excel (.xls)", en: "Export Excel (.xls)" },
  dateFrom: { id: "Dari Tanggal", en: "From Date" },
  dateTo: { id: "Sampai Tanggal", en: "To Date" },
  allSuppliersOpt: { id: "Semua Supplier", en: "All Suppliers" },
  allWarehousesOpt: { id: "Semua Gudang", en: "All Warehouses" },
  allStatusesOpt: { id: "Semua Status", en: "All Statuses" },
  totalFilteredPo: { id: "Total PO (Terfilter)", en: "Total POs (Filtered)" },
  totalFilteredSpend: { id: "Total Nilai Pembelian", en: "Total Spend" },
  totalOrderedUnits: { id: "Total Unit Dipesan", en: "Total Ordered Units" },
  totalReceivedUnits: { id: "Total Unit Diterima", en: "Total Received Units" },
};
