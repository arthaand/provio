"use client";

import { Zap } from "lucide-react";
import { EnterpriseDataTable, type TableColumn } from "@/components/enterprise/enterprise-ui";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";
import { formatShipBy, ProductThumb, ShipByBadge } from "./order-details";

/** A Shopee booking ("Pesanan Kilat") from GET /orders/bookings. */
export type ShopeeBooking = {
  id: string;
  bookingSn: string;
  orderSn: string;
  status: string; // READY_TO_SHIP | PROCESSED | SHIPPED | MATCHED | CANCELLED
  matchStatus: string;
  carrier: string;
  fulfillmentFlag: string;
  hubName: string;
  hubCity: string;
  items: { item_id: number; name: string; sku: string; model_name: string; model_sku: string; quantity: number; image_url: string }[];
  totalQty: number;
  shipBy?: string;
  pickupDoneAt?: string;
  bookedAt?: string;
  sellerStoreCode: string;
  sellerStoreName: string;
  storeName: string;
};

/** Bookings the seller still handles: to arrange, or awaiting the courier. */
export const isActiveBooking = (b: Pick<ShopeeBooking, "status">) => b.status === "READY_TO_SHIP" || b.status === "PROCESSED";

const STATUS_ORDER = ["READY_TO_SHIP", "PROCESSED", "SHIPPED", "MATCHED", "CANCELLED"];

const statusClass: Record<string, string> = {
  READY_TO_SHIP: "bg-[#FEE2E2] text-[#B91C1C]",
  PROCESSED: "bg-[#DCFCE7] text-[#166534]",
  SHIPPED: "bg-[#DBEAFE] text-[#1E40AF]",
  MATCHED: "bg-[#EDE9FE] text-[#5B21B6]",
  CANCELLED: "bg-[#F1F5F9] text-[#64748B]",
};

export function BookingsTable({ bookings, isLoading, error }: { bookings: ShopeeBooking[]; isLoading: boolean; error: unknown }) {
  const { tr, locale } = useLocale();
  const statusLabel = (s: string) => (STATUS_ORDER.includes(s) ? tr(`shipping.kilatStatus_${s}`) : s);
  // What the seller still handles first (to arrange, awaiting pickup), then the newest.
  const sorted = [...bookings].sort(
    (a, b) => STATUS_ORDER.indexOf(a.status) - STATUS_ORDER.indexOf(b.status) || (b.bookedAt ?? "").localeCompare(a.bookedAt ?? ""),
  );
  const counts = new Map<string, number>();
  for (const b of bookings) counts.set(b.status, (counts.get(b.status) ?? 0) + 1);

  const columns: TableColumn<ShopeeBooking>[] = [
    {
      key: "booking",
      header: tr("shipping.kilatColBooking"),
      width: "20%",
      sortValue: (b) => b.bookedAt ?? "",
      csvValue: (b) => b.bookingSn,
      render: (b) => (
        <div className="min-w-0">
          <p className="flex items-center gap-1 font-mono text-[12.5px] font-bold text-[#0F172A]">
            <Zap className="h-3.5 w-3.5 shrink-0 fill-[#F97316] text-[#F97316]" />
            <span className="truncate">{b.bookingSn}</span>
          </p>
          <p className="truncate text-[11px] text-[#64748B]">
            {b.storeName || b.sellerStoreName}
            {b.sellerStoreCode ? ` · ${b.sellerStoreCode}` : ""}
          </p>
          {b.bookedAt && <p className="text-[10.5px] text-[#94A3B8]">{tr("shipping.kilatBooked", { date: formatShipBy(b.bookedAt, locale) })}</p>}
        </div>
      ),
    },
    {
      key: "products",
      header: tr("shipping.kilatColProducts"),
      width: "27%",
      csvValue: (b) => b.items.map((i) => `${i.name} ${i.model_name} x${i.quantity}`).join("; "),
      render: (b) => (
        <div className="space-y-1">
          {b.items.slice(0, 2).map((it) => (
            <div key={`${it.item_id}-${it.model_sku}-${it.model_name}`} className="flex min-w-0 items-center gap-2">
              <ProductThumb url={it.image_url} name={it.name} size={36} />
              <div className="min-w-0">
                <p className="truncate text-[12px] font-semibold text-[#0F172A]">{it.name}</p>
                <p className="truncate text-[11px] text-[#64748B]">
                  {[it.model_name, it.model_sku || it.sku].filter(Boolean).join(" · ")} · ×{it.quantity}
                </p>
              </div>
            </div>
          ))}
          {b.items.length > 2 && <p className="text-[11px] text-[#64748B]">{tr("shipping.moreProducts", { count: b.items.length - 2 })}</p>}
        </div>
      ),
    },
    {
      key: "status",
      header: tr("shipping.kilatColStatus"),
      width: "13%",
      sortValue: (b) => STATUS_ORDER.indexOf(b.status),
      csvValue: (b) => b.status,
      render: (b) => (
        <div>
          <span className={cn("inline-block rounded-full px-2 py-0.5 text-[11px] font-bold", statusClass[b.status] ?? "bg-[#F1F5F9] text-[#475569]")}>
            {statusLabel(b.status)}
          </span>
          <p className="mt-0.5 text-[11px] text-[#64748B]">{tr("shipping.kilatQty", { n: formatNumber(b.totalQty) })}</p>
        </div>
      ),
    },
    {
      key: "hub",
      header: tr("shipping.kilatColHub"),
      width: "14%",
      csvValue: (b) => `${b.hubName} ${b.hubCity}`,
      render: (b) => (
        <div className="min-w-0">
          <p className="truncate text-[12px] font-semibold text-[#0F172A]" title={b.hubName}>
            {b.hubName || "—"}
          </p>
          <p className="truncate text-[11px] text-[#64748B]">{b.hubCity}</p>
        </div>
      ),
    },
    {
      key: "shipping",
      header: tr("shipping.kilatColShipping"),
      width: "12%",
      sortValue: (b) => b.shipBy ?? "",
      csvValue: (b) => [b.carrier, b.shipBy].filter(Boolean).join(" | "),
      render: (b) => (
        <div className="min-w-0 space-y-0.5">
          <p className="truncate text-[12px] font-semibold text-[#0F172A]">{b.carrier || "—"}</p>
          {isActiveBooking(b) && <ShipByBadge shipBy={b.shipBy} />}
          {b.pickupDoneAt && (
            <p className="text-[10.5px] text-[#64748B]">{tr("shipping.kilatPickedUp", { date: formatShipBy(b.pickupDoneAt, locale) })}</p>
          )}
        </div>
      ),
    },
    {
      key: "order",
      header: tr("shipping.kilatColOrder"),
      width: "14%",
      csvValue: (b) => b.orderSn,
      render: (b) =>
        b.orderSn ? (
          <span className="font-mono text-[12px] font-semibold break-all text-[#5B21B6]">{b.orderSn}</span>
        ) : (
          <span className="text-[11px] text-[#94A3B8]">{tr("shipping.kilatNotMatched")}</span>
        ),
    },
  ];

  return (
    <div className="space-y-2">
      <p className="rounded-xl border border-[#FED7AA] bg-[#FFF7ED] px-3.5 py-2 text-[12px] text-[#9A3412]">{tr("shipping.kilatIntro")}</p>
      <EnterpriseDataTable
        data={sorted}
        columns={columns}
        fitWidth
        getRowId={(b) => b.id}
        isLoading={isLoading}
        error={error}
        emptyTitle={error ? tr("shipping.kilatLoadError") : tr("shipping.kilatEmpty")}
        searchPlaceholder={tr("shipping.kilatSearch")}
        searchMatcher={(b, q) =>
          b.bookingSn.toLowerCase().includes(q) ||
          b.orderSn.toLowerCase().includes(q) ||
          b.items.some((i) => i.name.toLowerCase().includes(q) || i.model_sku.toLowerCase().includes(q) || i.sku.toLowerCase().includes(q))
        }
        filters={[
          {
            key: "status",
            label: tr("shipping.kilatStatusFilter"),
            options: STATUS_ORDER.filter((s) => counts.has(s)).map((s) => ({
              value: s,
              label: `${statusLabel(s)} (${formatNumber(counts.get(s) ?? 0)})`,
            })),
          },
        ]}
        filterMatcher={(b, f) => !f.status || f.status === "ALL" || b.status === f.status}
        exportFilename="PROVIO-pesanan-kilat.csv"
      />
    </div>
  );
}
