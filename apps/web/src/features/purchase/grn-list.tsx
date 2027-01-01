"use client";

import { Plus, ShieldCheck, Truck } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import {
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import {
  PO_RECEIVABLE,
  useGoodsReceivings,
  usePurchaseOrders,
  type GoodsReceiving,
} from "@/features/purchase/api";
import { ErrorBanner } from "@/features/purchase/ui";
import { useMemo } from "react";
import { errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

const sum = (g: GoodsReceiving, f: (l: GoodsReceiving["lines"][number]) => number) =>
  g.lines.reduce((s, l) => s + f(l), 0);

export function GoodsReceivingListView() {
  const { tr } = useLocale();
  const router = useRouter();
  const canWrite = useCan("inventory:write");
  const { activeStore, visibleStores, canViewAllStores, selectedStoreScope } = useSellerStores();
  const receivingsQuery = useGoodsReceivings();
  const ordersQuery = usePurchaseOrders();

  const scopedOrders = useMemo(() => {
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

  const receivings = useMemo(() => {
    if (selectedStoreScope === "NONE") return [];
    const all = receivingsQuery.data ?? [];
    if (canViewAllStores && !activeStore) return all;
    const allowedPoIds = new Set(scopedOrders.map((o) => o.id));
    return all.filter((g) => allowedPoIds.has(g.poId));
  }, [receivingsQuery.data, selectedStoreScope, canViewAllStores, activeStore, scopedOrders]);

  const receivable = scopedOrders.filter((p) => PO_RECEIVABLE.includes(p.status));

  const columns: TableColumn<GoodsReceiving>[] = [
    {
      key: "grnNumber",
      header: tr("purchase.grnNoPo"),
      sortValue: (r) => r.createdAt,
      csvValue: (r) => `${r.grnNumber} / ${r.poNumber}`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.grnNumber}</p>
          <p className="font-mono text-[11px] text-[#007AFF]">{r.poNumber}</p>
        </div>
      ),
    },
    {
      key: "supplierName",
      header: tr("purchase.grnSupplierLoc"),
      sortValue: (r) => r.supplierName,
      csvValue: (r) => `${r.supplierName} (${r.warehouseCode} ${r.binLocation})`,
      render: (r) => (
        <div>
          <p className="font-semibold text-[#0F172A]">{r.supplierName}</p>
          <p className="font-mono text-[11.5px] text-[#64748B]">
            {r.warehouseCode}
            {r.binLocation ? ` · Bin ${r.binLocation}` : ""} · {r.receivingDate}
          </p>
        </div>
      ),
    },
    {
      key: "received",
      header: tr("purchase.grnReceived"),
      align: "right",
      sortValue: (r) => sum(r, (l) => l.currentReceived),
      csvValue: (r) => sum(r, (l) => l.currentReceived),
      render: (r) => <span className="font-semibold">{formatNumber(sum(r, (l) => l.currentReceived))}</span>,
    },
    {
      key: "damagedRejected",
      header: tr("purchase.grnDamagedRejected"),
      align: "right",
      csvValue: (r) => `${sum(r, (l) => l.damagedQty)} / ${sum(r, (l) => l.rejectedQty)}`,
      render: (r) => {
        const dmg = sum(r, (l) => l.damagedQty);
        const rej = sum(r, (l) => l.rejectedQty);
        return (
          <span className={cn("font-semibold", dmg + rej > 0 ? "text-[#DC2626]" : "text-[#64748B]")}>
            {formatNumber(dmg)} / {formatNumber(rej)}
          </span>
        );
      },
    },
    {
      key: "accepted",
      header: tr("purchase.grnAccepted"),
      align: "right",
      sortValue: (r) => sum(r, (l) => l.acceptedQty),
      csvValue: (r) => sum(r, (l) => l.acceptedQty),
      render: (r) => (
        <span className="font-extrabold text-[#059669]">+{formatNumber(sum(r, (l) => l.acceptedQty))}</span>
      ),
    },
    {
      key: "outstanding",
      header: tr("purchase.grnOutstanding"),
      align: "right",
      csvValue: (r) => sum(r, (l) => l.outstandingQty),
      render: (r) => (
        <span className="font-medium text-[#B45309]">{formatNumber(sum(r, (l) => l.outstandingQty))}</span>
      ),
    },
    {
      key: "status",
      header: tr("purchase.grnStockSync"),
      render: (r) => (
        <div>
          <EnterpriseStatusBadge status={r.status} />
          <p className="mt-0.5 font-mono text-[10.5px] text-[#64748B]">{r.ledgerEntryRef || "—"}</p>
        </div>
      ),
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={tr("purchase.grnCategory")}
        title={tr("purchase.grnTitle")}
        description={tr("purchase.grnDesc")}
        actions={
          canWrite && (
            <Link
              href="/purchase/receiving/new"
              aria-disabled={receivable.length === 0}
              className={cn(
                "inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]",
                receivable.length === 0 && "pointer-events-none opacity-50",
              )}
            >
              <Plus className="h-4 w-4" />
              <span>{tr("purchase.receiveGoodsBtn")}</span>
            </Link>
          )
        }
      />

      <ErrorBanner message={receivingsQuery.isError ? errorMessage(receivingsQuery.error) : null} />

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={tr("purchase.grnPoReady")}
          value={formatNumber(receivable.length)}
          icon={<Truck className="h-4 w-4" />}
          tone="amber"
        />
        <EnterpriseKpiCard
          label={tr("purchase.grnAcceptedUnits")}
          value={formatNumber(receivings.reduce((s, g) => s + sum(g, (l) => l.acceptedQty), 0))}
          subtext={tr("purchase.grnIntoSellable")}
          tone="emerald"
          icon={<ShieldCheck className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={tr("purchase.grnDamagedRejected")}
          value={formatNumber(receivings.reduce((s, g) => s + sum(g, (l) => l.damagedQty + l.rejectedQty), 0))}
          subtext={tr("purchase.grnNotSellable")}
          tone="red"
        />
        <EnterpriseKpiCard
          label={tr("purchase.grnWithSync")}
          value={`${formatNumber(receivings.filter((g) => g.syncTriggered).length)} / ${formatNumber(receivings.length)}`}
          subtext={tr("purchase.grnTriggersSync")}
        />
      </div>

      <EnterpriseDataTable
        autoMobileCard
        data={receivings}
        columns={columns}
        getRowId={(r) => r.id}
        isLoading={receivingsQuery.isLoading}
        searchPlaceholder={tr("purchase.grnSearchPlaceholder")}
        searchMatcher={(r, q) =>
          r.grnNumber.toLowerCase().includes(q) ||
          r.poNumber.toLowerCase().includes(q) ||
          r.supplierName.toLowerCase().includes(q) ||
          r.lines.some((l) => l.sku.toLowerCase().includes(q))
        }
        exportFilename="PROVIO-goods-receiving.csv"
        onRowClick={(r) => router.push(`/purchase/receiving/${r.id}`)}
      />
    </div>
  );
}
