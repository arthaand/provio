import type { TranslationDict } from "../types";

export const inventoryDict: TranslationDict = {
  // Master SKU (/products)
  productsCategory: { id: "INVENTORY · MASTER CATALOG", en: "INVENTORY · MASTER CATALOG" },
  productsTitle: { id: "Master SKU Management", en: "Master SKU Management" },
  productsDesc: {
    id: "Pusat katalog satu pintu (Single SKU Identity) dengan dukungan varian, bundle BOM, barcode, harga pokok, dan pemetaan 1-ke-banyak listing marketplace.",
    en: "Single SKU identity catalog hub with variant support, BOM bundles, barcodes, unit cost (COGS), and 1-to-many marketplace listing mapping.",
  },
  productsKpiTotal: { id: "Master SKUs Terdaftar", en: "Registered Master SKUs" },
  productsKpiBundle: { id: "Bundle / Kit SKUs", en: "Bundle / Kit SKUs" },
  productsKpiMapped: { id: "Total Listing Terpetakan", en: "Total Mapped Listings" },
  productsKpiLowStock: { id: "SKU di Bawah Reorder Point", en: "SKUs Below Reorder Point" },

  // Inventory (/inventory)
  invKpiPhysical: { id: "Physical Stock", en: "Physical Stock" },
  invKpiAvailable: { id: "Available Stock", en: "Available Stock" },
  invKpiReserved: { id: "Reserved Stock", en: "Reserved Stock" },
  invKpiAllocated: { id: "Allocated Quota", en: "Allocated Quota" },
  invKpiDamaged: { id: "Damaged & Quarantined", en: "Damaged & Quarantined" },

  // Allocation (/allocation)
  allocCategory: { id: "INVENTORY · SMART ALLOCATION ENGINE", en: "INVENTORY · SMART ALLOCATION ENGINE" },
  allocTitle: { id: "Smart Stock Allocation", en: "Smart Stock Allocation" },
  allocDesc: {
    id: "Bagi stok tersedia antar-channel secara presisi dengan aturan Manual, Persentase, Kuantitas Tetap, Dinamis, Prioritas Kanal, Buffer, dan Realokasi Otomatis.",
    en: "Precisely split available stock across channels using Manual, Percentage, Fixed Qty, Dynamic, Channel Priority, Buffer, and Auto-Reallocation rules.",
  },
  allocKpiSellable: { id: "Total Sellable Stock", en: "Total Sellable Stock" },
  allocKpiSafety: { id: "Safety + Buffer Stock", en: "Safety + Buffer Stock" },
  allocKpiPool: { id: "Allocatable Pool", en: "Allocatable Pool" },
  allocKpiAllocated: { id: "Allocated to Channels", en: "Allocated to Channels" },
  allocKpiUnallocated: { id: "Unallocated Reserve", en: "Unallocated Reserve" },

  // Reservations (/reservations)
  resCategory: { id: "INVENTORY · RESERVATION ENGINE", en: "INVENTORY · RESERVATION ENGINE" },
  resTitle: { id: "Stock Reservation", en: "Stock Reservation" },
  resDesc: {
    id: "Stok yang ditahan untuk pesanan yang belum dikirim. Pesanan marketplace ditahan dan dilepas otomatis mengikuti status pesanan; reservasi manual bisa dibuat untuk pesanan di luar marketplace.",
    en: "Stock held for unshipped orders. Marketplace orders are reserved and released automatically with order status; manual reservations can be created for offline orders.",
  },
  resKpiActive: { id: "Reservasi aktif", en: "Active reservations" },
  resKpiHeld: { id: "Unit ditahan", en: "Units held" },
  resKpiCommitted: { id: "Committed (dikirim)", en: "Committed (shipped)" },
  resKpiReleased: { id: "Dilepas / kedaluwarsa", en: "Released / expired" },

  // Ledger (/ledger)
  ledgerCategory: { id: "INVENTORY · IMMUTABLE STOCK LEDGER", en: "INVENTORY · IMMUTABLE STOCK LEDGER" },
  ledgerTitle: {
    id: "Mutasi Stok (Append-Only Ledger)",
    en: "Stock Movement (Append-Only Ledger)",
  },
  ledgerDesc: {
    id: "Jurnal mutasi inventori abadi yang dilindungi trigger database anti-edit/hapus. Setiap perubahan saldo wajib memiliki referensi dokumen dan aktor yang teraudit.",
    en: "Immutable inventory movement journal protected by database anti-edit/delete triggers. Every balance change requires a document reference and audited actor.",
  },
  ledgerKpiIntegrity: { id: "Ledger Integrity", en: "Ledger Integrity" },
  ledgerKpiEntries: { id: "Total Entries", en: "Total Entries" },
  ledgerKpiInbound: { id: "Inbound Units", en: "Inbound Units" },
  ledgerKpiOutbound: { id: "Outbound Units", en: "Outbound Units" },

  // Stock Adjustment (/stock-adjustment)
  adjCategory: {
    id: "INVENTORY · LEDGER-BACKED ADJUSTMENT WORKFLOW",
    en: "INVENTORY · LEDGER-BACKED ADJUSTMENT WORKFLOW",
  },
  adjTitle: { id: "Stock Adjustment & Write-Off", en: "Stock Adjustment & Write-Off" },
  adjDesc: {
    id: "Penyesuaian selisih stok fisik, kerusakan gudang, dan penghapusan buku (write-off) tercatat permanen di PostgreSQL Immutable Ledger serta otomatis memicu sinkronisasi stok ke Loopa.",
    en: "Physical stock discrepancy adjustments, warehouse damage, and write-offs are permanently recorded in the PostgreSQL Immutable Ledger and auto-trigger stock sync.",
  },
  adjKpiPending: { id: "Pending Approval", en: "Pending Approval" },
  adjKpiApplied: { id: "Applied Adjustments", en: "Applied Adjustments" },
  adjKpiRejected: { id: "Rejected Requests", en: "Rejected Requests" },
  adjKpiPolicy: { id: "Approval Policy", en: "Approval Policy" },

  // Reconciliation (/reconciliation)
  reconCategory: { id: "INVENTORY · 3-WAY RECONCILIATION", en: "INVENTORY · 3-WAY RECONCILIATION" },
  reconTitle: { id: "Stock Reconciliation", en: "Stock Reconciliation" },
  reconDesc: {
    id: "Bandingkan Internal Inventory, Marketplace Inventory, dan Physical Warehouse Stock. Koreksi selisih wajib melalui investigasi dan persetujuan.",
    en: "Compare Internal Inventory, Marketplace Inventory, and Physical Warehouse Stock. Discrepancy corrections require investigation and approval.",
  },
  reconKpiTotal: { id: "Total Mapped Variants", en: "Total Mapped Variants" },
  reconKpiDiscrepancies: { id: "Page Discrepancies", en: "Page Discrepancies" },
  reconKpiMatched: { id: "Page Matched", en: "Page Matched" },
  reconKpiAutoOverwrite: { id: "Auto-Overwrite", en: "Auto-Overwrite" },

  // Stock Opname (/stock-opname)
  opnameCategory: { id: "INVENTORY · CYCLE COUNTING & AUDIT", en: "INVENTORY · CYCLE COUNTING & AUDIT" },
  opnameTitle: { id: "Stock Opname", en: "Stock Opname" },
  opnameDesc: {
    id: "Hitung fisik stok per gudang tanpa menghentikan operasional. Selisih dihitung terhadap stok saat SKU dihitung, lalu diposting ke ledger setelah disetujui.",
    en: "Physical cycle counting per warehouse without halting operations. Variances are calculated against snapshot stock and posted to the ledger after approval.",
  },
  opnameKpiCounting: { id: "Sedang dihitung", en: "Counting" },
  opnameKpiPending: { id: "Menunggu persetujuan", en: "Pending approval" },
  opnameKpiDone: { id: "Selesai", en: "Completed" },
  opnameKpiVarianceValue: { id: "Nilai selisih diposting", en: "Posted variance value" },

  // Warehouses (/warehouses)
  whCategory: { id: "WAREHOUSE · MULTI-NODE NETWORK", en: "WAREHOUSE · MULTI-NODE NETWORK" },
  whTitle: { id: "Warehouse Management", en: "Warehouse Management" },
  whDesc: {
    id: "Visibilitas penuh kapasitas penyimpanan, tim operasional, dan ketersediaan stok per pusat fulfillment, hub distribusi, maupun toko ritel.",
    en: "Full visibility into storage capacity, operations teams, and stock availability across fulfillment centers, distribution hubs, and retail stores.",
  },
  whKpiActive: { id: "Active Warehouses", en: "Active Warehouses" },
  whKpiCapacity: { id: "Total Capacity", en: "Total Capacity" },
  whKpiStaff: { id: "Warehouse Staff", en: "Warehouse Staff" },
  whKpiStock: { id: "Network Available Stock", en: "Network Available Stock" },

  // Warehouse Locations (/warehouse-locations)
  locCategory: { id: "WAREHOUSE · RACK & BIN TOPOLOGY", en: "WAREHOUSE · RACK & BIN TOPOLOGY" },
  locTitle: {
    id: "Lokasi Gudang & Bin (Zone / Rack / Bin)",
    en: "Warehouse Locations (Zone / Rack / Bin)",
  },
  locDesc: {
    id: "Pemetaan lokasi penyimpanan presisi untuk mempercepat alur Putaway dan meminimalkan jarak jalan staf saat Wave Picking.",
    en: "Precision storage location mapping to accelerate putaway workflows and minimize walking distance during wave picking.",
  },
  locKpiRegistered: { id: "Registered Bins", en: "Registered Bins" },
  locKpiPicking: { id: "Picking Face Bins", en: "Picking Face Bins" },
  locKpiQuarantine: { id: "Quarantine Bins", en: "Quarantine Bins" },
  locKpiFull: { id: "Full Capacity Bins", en: "Full Capacity Bins" },

  // Stock Transfer (/stock-transfer)
  trfCategory: {
    id: "WAREHOUSE · INTER-WAREHOUSE LOGISTICS",
    en: "WAREHOUSE · INTER-WAREHOUSE LOGISTICS",
  },
  trfTitle: { id: "Stock Transfer", en: "Stock Transfer" },
  trfDesc: {
    id: "Pindahkan stok antar-gudang secara atomik (STOCK_TRANSFER_OUT + STOCK_TRANSFER_IN) dan otomatis perbarui alokasi marketplace.",
    en: "Transfer stock between warehouses atomically (STOCK_TRANSFER_OUT + STOCK_TRANSFER_IN) and automatically update marketplace allocations.",
  },
  trfKpiTotal: { id: "Total Transfers", en: "Total Transfers" },
  trfKpiUnits: { id: "Total Unit Dipindah", en: "Total Units Transferred" },
  trfKpiWarehouses: { id: "Gudang Terdaftar", en: "Registered Warehouses" },
  trfKpiDualLedger: { id: "Dual-Ledger Posting", en: "Dual-Ledger Posting" },

  // Receiving, Putaway & Picking (/receiving-putaway)
  rpCategory: {
    id: "WAREHOUSE · INBOUND & OUTBOUND OPERATIONS",
    en: "WAREHOUSE · INBOUND & OUTBOUND OPERATIONS",
  },
  rpTitle: { id: "Receiving, Putaway & Picking", en: "Receiving, Putaway & Picking" },
  rpDesc: {
    id: "Pantau PO siap terima & riwayat putaway gudang, serta kelola antrean picking & packing pesanan dari semua channel.",
    en: "Track POs ready to receive, putaway history, and manage picking & packing queues across all channels.",
  },
  rpKpiPoReady: { id: "PO Siap Diterima", en: "POs Ready to Receive" },
  rpKpiGrnPosted: { id: "GRN Diposting", en: "Posted GRNs" },
  rpKpiAccepted: { id: "Total Diterima Baik", en: "Total Accepted" },
  rpKpiRemaining: { id: "Total Sisa PO", en: "Total PO Remaining" },
  rpKpiOrderQueue: { id: "Antrean Order", en: "Order Queue" },
  rpKpiPicking: { id: "Tahap Picking", en: "Picking Stage" },
  rpKpiPacking: { id: "Tahap Packing", en: "Packing Stage" },
  rpKpiReadyShip: { id: "Siap Kirim", en: "Ready to Ship" },

  // Fulfillment (/fulfillment)
  fulCategory: {
    id: "FULFILLMENT ENGINE · INTELLIGENT SHARED-WAREHOUSE ROUTING",
    en: "FULFILLMENT ENGINE · INTELLIGENT SHARED-WAREHOUSE ROUTING",
  },
  fulTitle: { id: "Fulfillment & Warehouse Routing", en: "Fulfillment & Warehouse Routing" },
  fulDesc: {
    id: "Penugasan gudang otomatis berdasarkan Stock Availability, Store Priority, Fulfillment Cost, dan Shipping Destination — mendukung Partial / Split Fulfillment lintas gudang bersama.",
    en: "Automated warehouse assignment based on Stock Availability, Store Priority, Fulfillment Cost, and Shipping Destination — supporting Partial / Split Fulfillment across shared warehouses.",
  },
  fulKpiActive: { id: "Active Fulfillment Orders", en: "Active Fulfillment Orders" },
  fulKpiPickPack: { id: "Picking & Packing", en: "Picking & Packing" },
  fulKpiShipped: { id: "Shipped / Delivered", en: "Shipped / Delivered" },
  fulKpiSplit: { id: "Split Shipments", en: "Split Shipments" },
};
