"use client";

import { useQuery } from "@tanstack/react-query";
import { ArrowRight, Barcode, CheckCircle2, ExternalLink, Package, PackageCheck } from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useEffect, useMemo, useState } from "react";
import {
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import {
  PO_RECEIVABLE,
  useGoodsReceivings,
  usePurchaseOrders,
} from "@/features/purchase/api";
import { api } from "@/lib/api/client";
import { useCan, useSession } from "@/lib/auth/session";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

type ApiOrderForPicking = {
  id: string;
  externalOrderId: string;
  channel: string;
  storeName: string;
  orderDate: string;
  canonicalStatus: string;
  items?: { sku: string; qty: number }[];
};

type InboundRow = {
  id: string;
  kind: "PO_PENDING" | "GRN_POSTED";
  docNumber: string;
  poNumber: string;
  supplier: string;
  warehouse: string;
  skuSummary: string;
  expectedQty: number;
  goodQty: number;
  damagedQty: number;
  binSummary: string;
  status: string;
  href: string;
  date: string;
};

type PickingStage = "PICKING" | "PACKING" | "COMPLETED";

type PickingRow = {
  id: string;
  orderNumber: string;
  channel: string;
  storeName: string;
  skuSummary: string;
  totalQty: number;
  orderDate: string;
  canonicalStatus: string;
  stage: PickingStage;
};

const PICKING_STORAGE_KEY = "provio-warehouse-picking-stages";

function WarehouseOpsContent() {
  const { tr } = useLocale();
  const me = useSession();
  const searchParams = useSearchParams();
  const canReadOrders = useCan("inventory:read");
  const { activeStore, selectedStoreScope } = useSellerStores();

  const [tab, setTab] = useState<"receiving" | "picking">(
    searchParams.get("tab") === "picking" ? "picking" : "receiving",
  );
  const [stageOverrides, setStageOverrides] = useState<Record<string, PickingStage>>({});
  const [toast, setToast] = useState<string | null>(null);

  useEffect(() => {
    if (searchParams.get("tab") === "picking") {
      setTab("picking");
    }
  }, [searchParams]);

  useEffect(() => {
    try {
      const raw = window.localStorage.getItem(PICKING_STORAGE_KEY);
      if (raw) {
        const parsed = JSON.parse(raw) as Record<string, PickingStage>;
        if (parsed && typeof parsed === "object") setStageOverrides(parsed);
      }
    } catch {
      // ignore storage errors
    }
  }, []);

  function setOrderStage(orderId: string, nextStage: PickingStage, orderNumber: string) {
    setStageOverrides((prev) => {
      const next = { ...prev, [orderId]: nextStage };
      try {
        window.localStorage.setItem(PICKING_STORAGE_KEY, JSON.stringify(next));
      } catch {
        // ignore storage errors
      }
      return next;
    });
    setToast(`Order ${orderNumber} dipindahkan ke tahap ${nextStage}.`);
  }

  const poQuery = usePurchaseOrders();
  const grnQuery = useGoodsReceivings();

  const storeFilterParam =
    selectedStoreScope === "NONE"
      ? undefined
      : selectedStoreScope !== "ALL"
        ? activeStore?.id || selectedStoreScope
        : undefined;

  const ordersQuery = useQuery({
    queryKey: ["unified-orders-picking", me.user_id, selectedStoreScope],
    queryFn: () =>
      api<{ items: ApiOrderForPicking[] }>("/orders", {
        query: { store_id: storeFilterParam },
      }),
    enabled: canReadOrders && selectedStoreScope !== "NONE",
  });

  const inboundRows = useMemo<InboundRow[]>(() => {
    const pendingPOs: InboundRow[] = (poQuery.data ?? [])
      .filter((po) => PO_RECEIVABLE.includes(po.status))
      .map((po) => {
        const outstandingTotal = po.items.reduce((s, it) => s + it.outstandingQty, 0);
        const acceptedTotal = po.items.reduce((s, it) => s + it.acceptedQty, 0);
        const damagedTotal = po.items.reduce((s, it) => s + it.damagedQty, 0);
        return {
          id: `po-${po.id}`,
          kind: "PO_PENDING",
          docNumber: po.poNumber,
          poNumber: po.poNumber,
          supplier: po.supplierName,
          warehouse: po.warehouseCode || "—",
          skuSummary: `${po.items.length} SKU (${po.items[0]?.sku || "—"})`,
          expectedQty: outstandingTotal,
          goodQty: acceptedTotal,
          damagedQty: damagedTotal,
          binSummary: "Menunggu Putaway",
          status: po.status,
          href: `/purchase/receiving/new?po=${po.id}`,
          date: po.expectedDeliveryDate || po.orderDate,
        };
      });

    const postedGRNs: InboundRow[] = (grnQuery.data ?? []).map((g) => {
      const whSet = Array.from(new Set(g.lines.map((l) => l.warehouseCode || g.warehouseCode).filter(Boolean)));
      const binSet = Array.from(new Set(g.lines.map((l) => l.binLocation || g.binLocation).filter(Boolean)));
      const curRec = g.lines.reduce((s, l) => s + l.currentReceived, 0);
      const curAcc = g.lines.reduce((s, l) => s + l.acceptedQty, 0);
      const curDmg = g.lines.reduce((s, l) => s + l.damagedQty, 0);
      return {
        id: `grn-${g.id}`,
        kind: "GRN_POSTED",
        docNumber: g.grnNumber,
        poNumber: g.poNumber,
        supplier: g.supplierName,
        warehouse: whSet.join(", ") || g.warehouseCode || "—",
        skuSummary: `${g.lines.length} SKU (${g.lines[0]?.sku || "—"})`,
        expectedQty: curRec,
        goodQty: curAcc,
        damagedQty: curDmg,
        binSummary: binSet.join(", ") || "Tanpa bin",
        status: g.status,
        href: `/purchase/receiving/${g.id}`,
        date: g.receivingDate,
      };
    });

    return [...pendingPOs, ...postedGRNs];
  }, [poQuery.data, grnQuery.data]);

  const pickingRows = useMemo<PickingRow[]>(() => {
    const items = ordersQuery.data?.items ?? [];
    return items
      .filter((o) => {
        const st = (o.canonicalStatus || "").toUpperCase();
        return st === "PENDING" || st === "RESERVED" || st === "READY_TO_SHIP" || st === "PROCESSING" || st === "PAID";
      })
      .slice(0, 150)
      .map((o) => {
        const itemsList = o.items ?? [];
        const totalQty = itemsList.reduce((s, it) => s + (it.qty || 1), 0);
        const firstSku = itemsList[0]?.sku || o.externalOrderId;
        const st = (o.canonicalStatus || "").toUpperCase();
        const defaultStage: PickingStage = st === "READY_TO_SHIP" ? "COMPLETED" : "PICKING";
        return {
          id: o.id,
          orderNumber: o.externalOrderId || o.id.slice(0, 8),
          channel: o.channel || "Shopee",
          storeName: o.storeName || "—",
          skuSummary: itemsList.length > 1 ? `${firstSku} (+${itemsList.length - 1} SKU)` : firstSku,
          totalQty,
          orderDate: o.orderDate,
          canonicalStatus: o.canonicalStatus,
          stage: stageOverrides[o.id] ?? defaultStage,
        };
      });
  }, [ordersQuery.data, stageOverrides]);

  const receivingColumns: TableColumn<InboundRow>[] = [
    {
      key: "docNumber",
      header: "Dokumen & Supplier",
      sortValue: (r) => r.docNumber,
      csvValue: (r) => `${r.docNumber} (${r.poNumber})`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.docNumber}</p>
          <p className="text-[11px] text-[#64748B]">
            {r.supplier} · {r.date}
          </p>
        </div>
      ),
    },
    {
      key: "skuSummary",
      header: "SKU & Gudang",
      sortValue: (r) => r.warehouse,
      csvValue: (r) => `${r.skuSummary} (${r.warehouse})`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12px] font-semibold text-[#0F172A]">{r.skuSummary}</p>
          <p className="text-[11px] text-[#64748B]">Gudang: {r.warehouse}</p>
        </div>
      ),
    },
    {
      key: "expectedQty",
      header: "Sisa / Datang",
      align: "right",
      sortValue: (r) => r.expectedQty,
      csvValue: (r) => r.expectedQty,
      render: (r) => <span className="font-semibold">{formatNumber(r.expectedQty)}</span>,
    },
    {
      key: "goodQty",
      header: "Baik / Rusak",
      align: "right",
      csvValue: (r) => `${r.goodQty} / ${r.damagedQty}`,
      render: (r) => (
        <span>
          <strong className="text-[#059669]">{formatNumber(r.goodQty)}</strong> /{" "}
          <span className="text-[#B45309]">{formatNumber(r.damagedQty)}</span>
        </span>
      ),
    },
    {
      key: "binSummary",
      header: "Lokasi Bin",
      csvValue: (r) => r.binSummary,
      render: (r) => <span className="font-mono text-[12px] font-semibold text-[#007AFF]">{r.binSummary}</span>,
    },
    {
      key: "status",
      header: "Status",
      sortValue: (r) => r.status,
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} />,
    },
    {
      key: "action",
      header: "Aksi",
      align: "right",
      render: (r) =>
        r.kind === "PO_PENDING" ? (
          <Link
            href={r.href}
            className="inline-flex items-center gap-1 rounded-lg bg-[#007AFF] px-3 py-1.5 text-[11.5px] font-semibold text-white hover:bg-[#0062CC]"
          >
            <span>Terima &amp; Putaway</span>
            <ArrowRight className="h-3.5 w-3.5" />
          </Link>
        ) : (
          <Link
            href={r.href}
            className="inline-flex items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-2.5 py-1 text-[11.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
          >
            <span>Detail GRN</span>
            <ExternalLink className="h-3 w-3" />
          </Link>
        ),
    },
  ];

  const pickingColumns: TableColumn<PickingRow>[] = [
    {
      key: "orderNumber",
      header: "Order & Toko",
      sortValue: (r) => r.orderNumber,
      csvValue: (r) => `${r.orderNumber} / ${r.storeName}`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.orderNumber}</p>
          <p className="text-[11px] text-[#64748B]">{r.storeName}</p>
        </div>
      ),
    },
    {
      key: "channel",
      header: "Channel",
      sortValue: (r) => r.channel,
      csvValue: (r) => r.channel,
      render: (r) => (
        <span className="inline-flex items-center gap-2 font-semibold">
          <ChannelBadge channel={r.channel} className="h-5 w-5 rounded-[5px]" />
          <span>{r.channel}</span>
        </span>
      ),
    },
    {
      key: "skuSummary",
      header: "SKU & Qty",
      csvValue: (r) => `${r.skuSummary} (${r.totalQty})`,
      render: (r) => (
        <span>
          <strong className="font-mono">{r.skuSummary}</strong> · {formatNumber(r.totalQty)} pcs
        </span>
      ),
    },
    {
      key: "canonicalStatus",
      header: "Status Order",
      sortValue: (r) => r.canonicalStatus,
      csvValue: (r) => r.canonicalStatus,
      render: (r) => <EnterpriseStatusBadge status={r.canonicalStatus} />,
    },
    {
      key: "stage",
      header: "Tahap Gudang",
      sortValue: (r) => r.stage,
      csvValue: (r) => r.stage,
      render: (r) => (
        <EnterpriseStatusBadge
          status={r.stage === "COMPLETED" ? "COMPLETED" : "PROCESSING"}
          label={r.stage}
        />
      ),
    },
    {
      key: "action",
      header: "Scan & Proses",
      align: "right",
      render: (r) =>
        r.stage !== "COMPLETED" ? (
          <button
            type="button"
            onClick={() => {
              const nextStage: PickingStage = r.stage === "PICKING" ? "PACKING" : "COMPLETED";
              setOrderStage(r.id, nextStage, r.orderNumber);
            }}
            className="inline-flex items-center gap-1 rounded-lg bg-[#E6F2FF] px-2.5 py-1 text-[11.5px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF]"
          >
            <Barcode className="h-3.5 w-3.5" />
            <span>{r.stage === "PICKING" ? "Selesai Pick → Pack" : "Seal & Selesai"}</span>
          </button>
        ) : (
          <span className="inline-flex items-center gap-1 text-[11.5px] font-semibold text-[#059669]">
            <CheckCircle2 className="h-3.5 w-3.5" /> Siap Kirim
          </span>
        ),
    },
  ];

  const pendingPoCount = inboundRows.filter((r) => r.kind === "PO_PENDING").length;
  const postedGrnCount = inboundRows.filter((r) => r.kind === "GRN_POSTED").length;

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={tr("inventory.rpCategory")}
        title={tr("inventory.rpTitle")}
        description={tr("inventory.rpDesc")}
        actions={
          <div className="flex flex-wrap gap-2">
            <Link
              href="/purchase/receiving/new"
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-3.5 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
            >
              <PackageCheck className="h-4 w-4" />
              <span>Terima Barang (GRN)</span>
            </Link>
            <Link
              href="/warehouse-locations"
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
            >
              <span>Lokasi Bin</span>
            </Link>
          </div>
        }
      />

      <div
        role="tablist"
        aria-label="Warehouse Operations Tabs"
        className="inline-flex rounded-xl border border-[#DCE3EE] bg-white p-1 shadow-xs"
      >
        <button
          type="button"
          role="tab"
          aria-selected={tab === "receiving"}
          onClick={() => setTab("receiving")}
          className={cn(
            "inline-flex items-center gap-2 rounded-lg px-4 py-2 text-[13px] font-semibold transition cursor-pointer",
            tab === "receiving" ? "bg-[#007AFF] text-white shadow-2xs" : "text-[#475569] hover:text-[#0F172A]",
          )}
        >
          <PackageCheck className="h-4 w-4" />
          <span>Receiving &amp; Putaway ({inboundRows.length})</span>
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={tab === "picking"}
          onClick={() => setTab("picking")}
          className={cn(
            "inline-flex items-center gap-2 rounded-lg px-4 py-2 text-[13px] font-semibold transition cursor-pointer",
            tab === "picking" ? "bg-[#007AFF] text-white shadow-2xs" : "text-[#475569] hover:text-[#0F172A]",
          )}
        >
          <Package className="h-4 w-4" />
          <span>Picking &amp; Packing ({pickingRows.length})</span>
        </button>
      </div>

      {toast && (
        <div className="flex items-center justify-between rounded-xl border border-[#BBF7D0] bg-[#F0FDF4] px-4 py-2.5 text-[13px] font-medium text-[#166534]">
          <span>{toast}</span>
          <button type="button" onClick={() => setToast(null)} className="text-xs underline">
            Tutup
          </button>
        </div>
      )}

      {tab === "receiving" ? (
        <>
          <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
            <EnterpriseKpiCard
              label={tr("inventory.rpKpiPoReady")}
              value={formatNumber(pendingPoCount)}
              subtext="Status ORDERED / PARTIAL"
              icon={<PackageCheck className="h-4 w-4" />}
              tone={pendingPoCount > 0 ? "amber" : "default"}
            />
            <EnterpriseKpiCard
              label={tr("inventory.rpKpiGrnPosted")}
              value={formatNumber(postedGrnCount)}
              subtext="Penerimaan tercatat"
            />
            <EnterpriseKpiCard
              label={tr("inventory.rpKpiAccepted")}
              value={formatNumber(
                inboundRows.filter((r) => r.kind === "GRN_POSTED").reduce((s, x) => s + x.goodQty, 0),
              )}
              tone="emerald"
            />
            <EnterpriseKpiCard
              label={tr("inventory.rpKpiRemaining")}
              value={formatNumber(
                inboundRows.filter((r) => r.kind === "PO_PENDING").reduce((s, x) => s + x.expectedQty, 0),
              )}
            />
          </div>

          <EnterpriseDataTable
            data={inboundRows}
            columns={receivingColumns}
            getRowId={(r) => r.id}
            isLoading={poQuery.isLoading || grnQuery.isLoading}
            searchMatcher={(r, q) =>
              r.docNumber.toLowerCase().includes(q) ||
              r.supplier.toLowerCase().includes(q) ||
              r.warehouse.toLowerCase().includes(q) ||
              r.skuSummary.toLowerCase().includes(q)
            }
            exportFilename="sentrix-receiving-putaway.csv"
          />
        </>
      ) : (
        <>
          <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
            <EnterpriseKpiCard
              label={tr("inventory.rpKpiOrderQueue")}
              value={formatNumber(pickingRows.length)}
              icon={<Package className="h-4 w-4" />}
            />
            <EnterpriseKpiCard
              label={tr("inventory.rpKpiPicking")}
              value={formatNumber(pickingRows.filter((x) => x.stage === "PICKING").length)}
            />
            <EnterpriseKpiCard
              label={tr("inventory.rpKpiPacking")}
              value={formatNumber(pickingRows.filter((x) => x.stage === "PACKING").length)}
              tone="amber"
            />
            <EnterpriseKpiCard
              label={tr("inventory.rpKpiReadyShip")}
              value={formatNumber(pickingRows.filter((x) => x.stage === "COMPLETED").length)}
              tone="emerald"
            />
          </div>

          <EnterpriseDataTable
            data={pickingRows}
            columns={pickingColumns}
            getRowId={(r) => r.id}
            isLoading={ordersQuery.isLoading}
            searchMatcher={(r, q) =>
              r.orderNumber.toLowerCase().includes(q) ||
              r.storeName.toLowerCase().includes(q) ||
              r.skuSummary.toLowerCase().includes(q)
            }
            exportFilename="sentrix-picking-packing.csv"
          />
        </>
      )}
    </div>
  );
}

export default function ReceivingPutawayPage() {
  return (
    <Suspense>
      <WarehouseOpsContent />
    </Suspense>
  );
}
