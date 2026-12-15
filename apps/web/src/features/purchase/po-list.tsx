"use client";

import { Edit3, Eye, FileDown, Loader2, Plus, Truck } from "lucide-react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useMemo, useState } from "react";
import {
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { PO_EDITABLE, PO_RECEIVABLE, usePurchaseOrders, useSuppliers, type PurchaseOrder } from "@/features/purchase/api";
import { downloadPurchaseOrderPDF } from "@/features/purchase/po-pdf";
import { ReplenishmentRequestsPanel } from "@/features/purchase/replenishment-requests-panel";
import { ErrorBanner, ProductThumb } from "@/features/purchase/ui";
import { errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn, formatNumber } from "@/lib/utils/format";

const STATUS_OPTIONS = [
  { value: "DRAFT", label: "Draft" },
  { value: "PENDING_APPROVAL", label: "Pending Approval" },
  { value: "APPROVED", label: "Approved" },
  { value: "ORDERED", label: "Ordered" },
  { value: "PARTIALLY_RECEIVED", label: "Partially Received" },
  { value: "COMPLETED", label: "Completed" },
  { value: "CANCELLED", label: "Cancelled" },
];

const linkBtn =
  "inline-flex items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-2 py-1 text-[11.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC]";

export function PurchaseOrderListView() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const canWrite = useCan("inventory:write");
  const { activeStore, visibleStores, canViewAllStores, selectedStoreScope } = useSellerStores();
  const ordersQuery = usePurchaseOrders();
  const suppliersQuery = useSuppliers();
  const [statusTab, setStatusTab] = useState<string>("ALL");
  const supplierById = useMemo(
    () => new Map((suppliersQuery.data ?? []).map((s) => [s.id, s])),
    [suppliersQuery.data],
  );
  const [downloadingId, setDownloadingId] = useState<string | null>(null);
  const [pdfError, setPdfError] = useState<string | null>(null);

  async function handleDownloadPDF(po: PurchaseOrder) {
    setDownloadingId(po.id);
    setPdfError(null);
    try {
      await downloadPurchaseOrderPDF(po, supplierById.get(po.supplierId));
    } catch (err) {
      setPdfError(`Gagal mengunduh PDF ${po.poNumber}: ${errorMessage(err)}`);
    } finally {
      setDownloadingId((cur) => (cur === po.id ? null : cur));
    }
  }
  const orders = useMemo(() => {
    if (selectedStoreScope === "NONE") return [];
    const all = ordersQuery.data ?? [];
    const allowedIds = new Set(visibleStores.map((s) => s.id));
    const allowedCodes = new Set(visibleStores.map((s) => s.storeCode.toUpperCase()));
    return all.filter((o) => {
      if (!canViewAllStores) {
        const ok =
          (o.storeId && allowedIds.has(o.storeId)) ||
          (o.storeCode && allowedCodes.has(o.storeCode.toUpperCase()));
        if (!ok) return false;
      }
      if (!activeStore) return true;
      if (o.storeId === activeStore.id || o.storeCode === activeStore.storeCode) return true;
      return canViewAllStores && !o.storeId && !o.storeCode;
    });
  }, [ordersQuery.data, activeStore, visibleStores, canViewAllStores, selectedStoreScope]);
  const [notice, setNotice] = useState<string | null>(searchParams.get("notice"));

  const warehouseCodes = useMemo(() => [...new Set(orders.map((o) => o.warehouseCode))].sort(), [orders]);
  const storeFilterOptions = useMemo(
    () => [
      ...(canViewAllStores ? [{ value: "GENERAL_ALL", label: "Semua Store (Umum)" }] : []),
      ...visibleStores.map((st) => ({ value: st.id, label: `${st.storeCode} — ${st.storeName}` })),
    ],
    [visibleStores, canViewAllStores],
  );
  const count = (s: PurchaseOrder["status"]) => orders.filter((p) => p.status === s).length;
  const activeValue = orders.filter((p) => p.status !== "CANCELLED").reduce((s, p) => s + p.totalAmount, 0);

  const columns: TableColumn<PurchaseOrder>[] = [
    {
      key: "poNumber",
      header: "No. PO & Tanggal",
      sortValue: (r) => r.createdAt,
      csvValue: (r) => `${r.poNumber} (${r.orderDate})`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.poNumber}</p>
          <p className="text-[11px] text-[#64748B]">
            Order {r.orderDate} · Tiba {r.expectedDeliveryDate}
          </p>
        </div>
      ),
    },
    {
      key: "orderReference",
      header: "Referensi Order",
      sortValue: (r) => r.orderReference,
      csvValue: (r) => r.orderReference,
      render: (r) =>
        r.orderReference ? (
          <p className="max-w-[170px] truncate font-mono text-[12px] font-semibold text-[#334155]" title={r.orderReference}>
            {r.orderReference}
          </p>
        ) : (
          <span className="text-[#94A3B8]">—</span>
        ),
    },
    {
      key: "supplierName",
      header: "Supplier, Store & Gudang",
      sortValue: (r) => r.supplierName,
      csvValue: (r) => `${r.supplierName} | ${r.storeCode || "SEMUA STORE"} | ${r.warehouseCode}`,
      render: (r) => (
        <div>
          <p className="font-semibold text-[#0F172A]">{r.supplierName}</p>
          <div className="mt-0.5 flex flex-wrap items-center gap-1.5 text-[11px]">
            <span className="rounded-md bg-[#F1F5F9] px-1.5 py-0.5 font-semibold text-[#334155]">
              {r.storeId ? `${r.storeCode} · ${r.storeName}` : "Semua Store"}
            </span>
            <span className="font-mono font-semibold text-[#007AFF]">{r.warehouseCode}</span>
          </div>
        </div>
      ),
    },
    {
      key: "items",
      header: "Produk & Qty",
      align: "right",
      sortValue: (r) => r.items.reduce((s, i) => s + i.orderedQty, 0),
      csvValue: (r) => r.items.reduce((s, i) => s + i.orderedQty, 0),
      render: (r) => {
        const ordered = r.items.reduce((s, i) => s + i.orderedQty, 0);
        const accepted = r.items.reduce((s, i) => s + i.acceptedQty, 0);
        const parentGroups = new Map<string, { key: string; parentSku: string; productName: string; imageUrl?: string; variantCount: number }>();
        for (const it of r.items) {
          const p = it.parentSku?.trim();
          const key = p ? p.toLowerCase() : `name:${(it.productName || it.sku).trim().toLowerCase()}`;
          const img = it.parentImageUrl || it.imageUrl;
          const existing = parentGroups.get(key);
          if (!existing) {
            parentGroups.set(key, {
              key,
              parentSku: p || it.sku,
              productName: it.productName,
              imageUrl: img,
              variantCount: 1,
            });
          } else {
            existing.variantCount += 1;
            if (!existing.imageUrl && img) existing.imageUrl = img;
          }
        }
        const parentSkuCount = parentGroups.size;
        const parentImages = Array.from(parentGroups.values()).filter((g) => g.imageUrl);
        const previewImages = parentImages.slice(0, 4);
        const extraImages = Math.max(0, parentImages.length - 4);
        return (
          <div className="inline-flex items-center justify-end gap-2.5">
            {previewImages.length > 0 && (
              <div className="flex shrink-0 items-center gap-1" aria-label={`Gambar SKU Induk ${r.poNumber}`}>
                {previewImages.map((g) => (
                  <span
                    key={g.key}
                    title={`${g.parentSku} — ${g.productName} (${g.variantCount} variasi)`}
                    className="inline-flex"
                  >
                    <ProductThumb src={g.imageUrl} alt={g.productName || g.parentSku} size={32} />
                  </span>
                ))}
                {extraImages > 0 && (
                  <span
                    title={`+${extraImages} SKU Induk lainnya`}
                    className="inline-flex h-8 min-w-7 items-center justify-center rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] px-1.5 text-[10.5px] font-bold text-[#64748B] tabular-nums"
                  >
                    +{extraImages}
                  </span>
                )}
              </div>
            )}
            <div className="text-right">
              <p className="font-bold text-[#0F172A] tabular-nums">{formatNumber(ordered)} unit</p>
              <p className="text-[11px] text-[#64748B] tabular-nums">
                {formatNumber(parentSkuCount)} SKU Induk · {formatNumber(r.items.length)} SKU · Diterima {formatNumber(accepted)}
              </p>
            </div>
          </div>
        );
      },
    },
    {
      key: "totalAmount",
      header: "Total",
      align: "right",
      sortValue: (r) => r.totalAmount,
      csvValue: (r) => r.totalAmount,
      render: (r) => (
        <span className="inline-flex flex-col items-end">
          <span className="font-extrabold text-[#0F172A]">{formatIDR(r.totalAmount)}</span>
          {(r.additionalCostTotal ?? 0) > 0 && (
            <span className="text-[11px] font-medium text-[#64748B]">+ {formatIDR(r.additionalCostTotal)} biaya tambahan</span>
          )}
        </span>
      ),
    },
    {
      key: "status",
      header: "Status",
      sortValue: (r) => r.status,
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} />,
    },
    {
      key: "actions",
      header: "Aksi",
      align: "right",
      render: (r) => (
        <div className="inline-flex flex-wrap items-center justify-end gap-1.5" onClick={(e) => e.stopPropagation()}>
          <button
            type="button"
            disabled={downloadingId === r.id}
            onClick={() => void handleDownloadPDF(r)}
            title={`Unduh PDF ${r.poNumber}`}
            aria-label={`Unduh PDF ${r.poNumber}`}
            className={`${linkBtn} cursor-pointer disabled:cursor-wait disabled:opacity-60`}
          >
            {downloadingId === r.id ? <Loader2 className="h-3 w-3 animate-spin" /> : <FileDown className="h-3 w-3" />}
            <span>PDF</span>
          </button>
          <Link href={`/purchase/orders/${r.id}`} className={linkBtn}>
            <Eye className="h-3 w-3" />
            <span>Detail</span>
          </Link>
          {canWrite && PO_EDITABLE.includes(r.status) && (
            <Link href={`/purchase/orders/${r.id}/edit`} className={linkBtn}>
              <Edit3 className="h-3 w-3" />
              <span>Edit</span>
            </Link>
          )}
          {canWrite && PO_RECEIVABLE.includes(r.status) && (
            <Link
              href={`/purchase/receiving/new?po=${r.id}`}
              className="inline-flex items-center gap-1 rounded-lg bg-[#007AFF] px-2 py-1 text-[11.5px] font-semibold text-white hover:bg-[#0062CC]"
            >
              <Truck className="h-3 w-3" />
              <span>Terima</span>
            </Link>
          )}
        </div>
      ),
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="PURCHASE MANAGEMENT · PURCHASE ORDERS"
        title="Purchase Orders"
        description="Buat PO multi-produk, ajukan approval (disetujui user lain), kirim ke supplier, lalu terima barang. PO yang sudah dikirim dicatat sebagai incoming stock; stok fisik bertambah saat barang diterima."
        actions={
          canWrite && (
            <Link
              href="/purchase/orders/new"
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
            >
              <Plus className="h-4 w-4" />
              <span>Buat Purchase Order</span>
            </Link>
          )
        }
      />

      <ReplenishmentRequestsPanel />

      {notice && (
        <div className="flex items-center justify-between rounded-xl border border-[#BBF7D0] bg-[#F0FDF4] px-4 py-2.5 text-[13px] font-medium text-[#166534]">
          <span>{notice}</span>
          <button type="button" onClick={() => setNotice(null)} className="text-xs underline">
            Tutup
          </button>
        </div>
      )}
      <ErrorBanner message={ordersQuery.isError ? errorMessage(ordersQuery.error) : pdfError} />

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-5">
        <EnterpriseKpiCard label="Total PO" value={formatNumber(orders.length)} />
        <EnterpriseKpiCard label="Menunggu Approval" value={formatNumber(count("PENDING_APPROVAL"))} tone="amber" />
        <EnterpriseKpiCard label="Dikirim (Incoming)" value={formatNumber(count("ORDERED"))} />
        <EnterpriseKpiCard label="Diterima Sebagian" value={formatNumber(count("PARTIALLY_RECEIVED"))} tone="amber" />
        <EnterpriseKpiCard label="Nilai PO Aktif" value={formatIDRCompact(activeValue)} tone="emerald" />
      </div>

      {/* Status Tabs */}
      <div
        role="tablist"
        aria-label="Filter status Purchase Order"
        className="flex flex-wrap items-center gap-1.5 rounded-2xl border border-[#E6ECF5] bg-white p-1.5 shadow-2xs"
      >
        {[{ value: "ALL", label: "Semua" }, ...STATUS_OPTIONS].map((tab) => {
          const active = statusTab === tab.value;
          const tabCount = tab.value === "ALL" ? orders.length : count(tab.value as PurchaseOrder["status"]);
          return (
            <button
              key={tab.value}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => setStatusTab(tab.value)}
              className={cn(
                "inline-flex items-center gap-1.5 rounded-xl px-3 py-1.5 text-[12px] font-semibold transition",
                active
                  ? "bg-[#007AFF] text-white shadow-2xs"
                  : "text-[#475569] hover:bg-[#F1F5F9] hover:text-[#0F172A]",
              )}
            >
              <span>{tab.label}</span>
              <span
                className={cn(
                  "rounded-full px-1.5 py-0.5 font-mono text-[10.5px] font-bold tabular-nums",
                  active ? "bg-white/20 text-white" : "bg-[#F1F5F9] text-[#64748B]",
                )}
              >
                {formatNumber(tabCount)}
              </span>
            </button>
          );
        })}
      </div>

      <EnterpriseDataTable
        data={statusTab === "ALL" ? orders : orders.filter((o) => o.status === statusTab)}
        columns={columns}
        getRowId={(r) => r.id}
        isLoading={ordersQuery.isLoading}
        searchPlaceholder="Cari nomor PO, referensi order, supplier, store, SKU, atau gudang..."
        searchMatcher={(r, q) =>
          r.poNumber.toLowerCase().includes(q) ||
          r.orderReference.toLowerCase().includes(q) ||
          r.supplierName.toLowerCase().includes(q) ||
          r.warehouseCode.toLowerCase().includes(q) ||
          (r.storeCode || "semua store").toLowerCase().includes(q) ||
          (r.storeName || "").toLowerCase().includes(q) ||
          r.items.some((i) => i.sku.toLowerCase().includes(q) || i.productName.toLowerCase().includes(q))
        }
        filters={[
          { key: "storeScope", label: "Peruntukan Store", options: storeFilterOptions },
          { key: "warehouse", label: "Gudang", options: warehouseCodes.map((c) => ({ value: c, label: c })) },
        ]}
        filterMatcher={(r, f) => {
          if (f.storeScope && f.storeScope !== "ALL") {
            if (f.storeScope === "GENERAL_ALL" && r.storeId !== "") return false;
            if (f.storeScope !== "GENERAL_ALL" && r.storeId !== f.storeScope) return false;
          }
          if (f.warehouse && f.warehouse !== "ALL" && r.warehouseCode !== f.warehouse) return false;
          return true;
        }}
        exportFilename="sentrix-purchase-orders.csv"
        onRowClick={(r) => router.push(`/purchase/orders/${r.id}`)}
      />
    </div>
  );
}
