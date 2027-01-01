"use client";

import { FileSpreadsheet } from "lucide-react";
import {
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { ProductThumb } from "@/components/ui/product-thumb";
import { useMemo } from "react";
import { formatIDR, formatIDRCompact, type MasterSkuRecord } from "@/lib/enterprise/mock-data";
import { usePurchaseStore } from "@/lib/enterprise/purchase-store";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { formatNumber } from "@/lib/utils/format";

export default function InventoryReportsPage() {
  const { t, tr } = useLocale();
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
    { key: "productName", header: t("Nama Produk", "Product Name"), sortValue: (r) => r.productName, csvValue: (r) => r.productName, render: (r) => <span className="font-semibold">{r.productName}</span> },
    { key: "warehouse", header: t("Gudang", "Warehouse"), sortValue: (r) => r.warehouse, csvValue: (r) => r.warehouse, render: (r) => <span className="font-mono text-[12px]">{r.warehouse}</span> },
    { key: "physicalStock", header: t("Fisik", "Physical"), align: "right", sortValue: (r) => r.physicalStock, csvValue: (r) => r.physicalStock, render: (r) => formatNumber(r.physicalStock) },
    { key: "availableStock", header: t("Tersedia", "Available"), align: "right", sortValue: (r) => r.availableStock, csvValue: (r) => r.availableStock, render: (r) => <strong className="text-[#059669]">{formatNumber(r.availableStock)}</strong> },
    { key: "reservedStock", header: t("Dipesan", "Reserved"), align: "right", sortValue: (r) => r.reservedStock, csvValue: (r) => r.reservedStock, render: (r) => formatNumber(r.reservedStock) },
    { key: "totalCost", header: t("Nilai Buku", "Book Value"), align: "right", sortValue: (r) => r.physicalStock * r.costPrice, csvValue: (r) => r.physicalStock * r.costPrice, render: (r) => <strong>{formatIDR(r.physicalStock * r.costPrice)}</strong> },
    { key: "status", header: "Status", sortValue: (r) => r.status, csvValue: (r) => r.status, render: (r) => <EnterpriseStatusBadge status={r.status} /> },
  ];

  // Phone layout of one SKU: photo and names, the three stock figures and its book value.
  function mobileCard(r: MasterSkuRecord) {
    return (
      <div className="flex gap-3">
        <ProductThumb url={r.imageUrl || r.parentImageUrl} className="h-12 w-12 rounded-xl" />
        <div className="min-w-0 flex-1 space-y-2">
          <div className="flex items-start justify-between gap-2">
            <div className="min-w-0">
              <p className="line-clamp-2 text-[13.5px] leading-snug font-semibold text-[#0F172A]">{r.productName}</p>
              <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px]">
                <span className="rounded-md bg-[#F1F5F9] px-1.5 py-0.5 font-mono font-semibold text-[#334155]">{r.sku}</span>
                <span className="rounded-md bg-[#EFF6FF] px-1.5 py-0.5 font-semibold text-[#1D4ED8]">{r.warehouse}</span>
              </div>
            </div>
            <EnterpriseStatusBadge status={r.status} />
          </div>
          <div className="grid grid-cols-3 overflow-hidden rounded-xl border border-[#EEF2F7] text-center">
            <div className="bg-[#ECFDF5] px-1 py-1.5">
              <p className="text-[15px] leading-tight font-bold text-[#047857] tabular-nums">{formatNumber(r.availableStock)}</p>
              <p className="text-[10px] font-semibold text-[#047857]/80">{t("tersedia", "available")}</p>
            </div>
            <div className="border-x border-[#EEF2F7] px-1 py-1.5">
              <p className="text-[15px] leading-tight font-bold text-[#0F172A] tabular-nums">{formatNumber(r.physicalStock)}</p>
              <p className="text-[10px] font-semibold text-[#64748B]">{t("fisik", "physical")}</p>
            </div>
            <div className="px-1 py-1.5">
              <p className="text-[15px] leading-tight font-bold text-[#007AFF] tabular-nums">{formatNumber(r.reservedStock)}</p>
              <p className="text-[10px] font-semibold text-[#64748B]">{t("dipesan", "reserved")}</p>
            </div>
          </div>
          <p className="text-[11.5px] text-[#64748B]">
            {t("Nilai buku", "Book value")}:{" "}
            <strong className="text-[#0F172A] tabular-nums">{formatIDR(r.physicalStock * r.costPrice)}</strong>
          </p>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-4 sm:space-y-5">
      <EnterprisePageHeader
        category={tr("sync.repInvCategory")}
        title={tr("sync.repInvTitle")}
        description={tr("sync.repInvDesc")}
      />

      <div className="grid grid-cols-2 gap-2.5 sm:gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard label={tr("sync.repInvKpiSkus")} value={formatNumber(scopedInventory.length)} icon={<FileSpreadsheet className="h-4 w-4" />} />
        <EnterpriseKpiCard label={tr("sync.repInvKpiPhysical")} value={formatNumber(scopedInventory.reduce((s, x) => s + x.physicalStock, 0))} />
        <EnterpriseKpiCard label={tr("sync.repInvKpiAvailable")} value={formatNumber(scopedInventory.reduce((s, x) => s + x.availableStock, 0))} tone="emerald" />
        <EnterpriseKpiCard label={tr("sync.repInvKpiBookValue")} value={formatIDRCompact(scopedInventory.reduce((s, x) => s + x.physicalStock * x.costPrice, 0))} />
      </div>

      <EnterpriseDataTable
        data={scopedInventory}
        columns={columns}
        getRowId={(r) => r.id}
        searchMatcher={(r, q) => r.sku.toLowerCase().includes(q) || r.productName.toLowerCase().includes(q)}
        exportFilename="PROVIO-report-inventory-position.csv"
        mobileCard={mobileCard}
      />
    </div>
  );
}
