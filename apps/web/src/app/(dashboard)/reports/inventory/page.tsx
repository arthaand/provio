"use client";

import { FileSpreadsheet } from "lucide-react";
import {
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { useMemo } from "react";
import { formatIDR, formatIDRCompact, type MasterSkuRecord } from "@/lib/enterprise/mock-data";
import { usePurchaseStore } from "@/lib/enterprise/purchase-store";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { formatNumber } from "@/lib/utils/format";

export default function InventoryReportsPage() {
  const { centralInventory } = usePurchaseStore();
  const { activeStore, visibleStores, canViewAllStores, resolveStoreForAccountName } = useSellerStores();

  const scopedInventory = useMemo(() => {
    const visibleCodes = new Set(visibleStores.map((s) => s.storeCode));
    return centralInventory.filter((item) => {
      if (!canViewAllStores) {
        const ownerCode = resolveStoreForAccountName(item.mappings[0]?.storeName ?? "", item.sku).storeCode;
        if (!visibleCodes.has(ownerCode)) return false;
      }
      if (activeStore) {
        if (item.mappings.length === 0) return false;
        const matchesStore = item.mappings.some(
          (m) => resolveStoreForAccountName(m.storeName, item.sku).storeCode === activeStore.storeCode,
        );
        if (!matchesStore) return false;
      }
      return true;
    });
  }, [centralInventory, activeStore, visibleStores, canViewAllStores, resolveStoreForAccountName]);
  const columns: TableColumn<MasterSkuRecord>[] = [
    { key: "sku", header: "SKU", sortValue: (r) => r.sku, csvValue: (r) => r.sku, render: (r) => <span className="font-mono font-bold">{r.sku}</span> },
    { key: "productName", header: "Product Name", sortValue: (r) => r.productName, csvValue: (r) => r.productName, render: (r) => <span className="font-semibold">{r.productName}</span> },
    { key: "warehouse", header: "Warehouse", sortValue: (r) => r.warehouse, csvValue: (r) => r.warehouse, render: (r) => <span className="font-mono text-[12px]">{r.warehouse}</span> },
    { key: "physicalStock", header: "Physical", align: "right", sortValue: (r) => r.physicalStock, csvValue: (r) => r.physicalStock, render: (r) => formatNumber(r.physicalStock) },
    { key: "availableStock", header: "Available", align: "right", sortValue: (r) => r.availableStock, csvValue: (r) => r.availableStock, render: (r) => <strong className="text-[#059669]">{formatNumber(r.availableStock)}</strong> },
    { key: "reservedStock", header: "Reserved", align: "right", sortValue: (r) => r.reservedStock, csvValue: (r) => r.reservedStock, render: (r) => formatNumber(r.reservedStock) },
    { key: "totalCost", header: "Book Value", align: "right", sortValue: (r) => r.physicalStock * r.costPrice, csvValue: (r) => r.physicalStock * r.costPrice, render: (r) => <strong>{formatIDR(r.physicalStock * r.costPrice)}</strong> },
    { key: "status", header: "Status", sortValue: (r) => r.status, csvValue: (r) => r.status, render: (r) => <EnterpriseStatusBadge status={r.status} /> },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="REPORTS · EXECUTIVE INVENTORY SNAPSHOT"
        title="Inventory Valuation & Stock Position Reports"
        description="Laporan posisi saldo fisik, stok siap jual, reservasi, dan nilai buku persediaan untuk penutupan buku bulanan."
      />

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard label="Total SKUs Reported" value={formatNumber(scopedInventory.length)} icon={<FileSpreadsheet className="h-4 w-4" />} />
        <EnterpriseKpiCard label="Total Physical Units" value={formatNumber(scopedInventory.reduce((s, x) => s + x.physicalStock, 0))} />
        <EnterpriseKpiCard label="Total Available Units" value={formatNumber(scopedInventory.reduce((s, x) => s + x.availableStock, 0))} tone="emerald" />
        <EnterpriseKpiCard label="Total Book Value" value={formatIDRCompact(scopedInventory.reduce((s, x) => s + x.physicalStock * x.costPrice, 0))} />
      </div>

      <EnterpriseDataTable
        data={scopedInventory}
        columns={columns}
        getRowId={(r) => r.id}
        searchMatcher={(r, q) => r.sku.toLowerCase().includes(q) || r.productName.toLowerCase().includes(q)}
        exportFilename="sentrix-report-inventory-position.csv"
      />
    </div>
  );
}
