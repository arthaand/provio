"use client";

import { ChevronDown, Info, Truck, Zap } from "lucide-react";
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

/**
 * The orders tab a booking shows under: to arrange -> "Kilat"; arranged -> Awaiting pickup;
 * sent to the hub -> Shipped; matched to a buyer's order -> Completed;
 * cancelled -> Cancelled. Shopee has no return status for bookings.
 */
export function bookingTab(b: Pick<ShopeeBooking, "status">): "KILAT" | "TO_PICKUP" | "SHIPPED" | "COMPLETED" | "CANCELLED" | null {
  switch (b.status) {
    case "READY_TO_SHIP":
      return "KILAT";
    case "PROCESSED":
      return "TO_PICKUP";
    case "SHIPPED":
      return "SHIPPED";
    case "MATCHED":
      return "COMPLETED";
    case "CANCELLED":
      return "CANCELLED";
  }
  return null;
}

const STATUS_ORDER = ["READY_TO_SHIP", "PROCESSED", "SHIPPED", "MATCHED", "CANCELLED"];

const statusClass: Record<string, string> = {
  READY_TO_SHIP: "bg-[#FEE2E2] text-[#B91C1C]",
  PROCESSED: "bg-[#DCFCE7] text-[#166534]",
  SHIPPED: "bg-[#DBEAFE] text-[#1E40AF]",
  MATCHED: "bg-[#EDE9FE] text-[#5B21B6]",
  CANCELLED: "bg-[#F1F5F9] text-[#64748B]",
};

export function BookingsTable({
  bookings,
  isLoading,
  error,
  asSection = false,
  onArrange,
  onPrintAwb,
  arranging = false,
}: {
  bookings: ShopeeBooking[];
  isLoading: boolean;
  error: unknown;
  /** Shown under the orders of another tab: a heading instead of the intro, no status filter. */
  asSection?: boolean;
  /** Arranges the shipment of these bookings (to arrange only); shown as row and bulk actions. */
  onArrange?: (rows: ShopeeBooking[], clear: () => void) => void;
  /** Prints the Shopee airway bill (resi) of arranged bookings; shows the row checkboxes. */
  onPrintAwb?: (rows: ShopeeBooking[], clear: () => void) => void;
  arranging?: boolean;
}) {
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
          {onArrange && b.status === "READY_TO_SHIP" && (
            <button
              type="button"
              disabled={arranging}
              onClick={(e) => {
                e.stopPropagation();
                onArrange([b], () => undefined);
              }}
              className="mt-1 inline-flex items-center gap-1 rounded-lg bg-[#EA580C] px-2 py-1 text-[11px] font-semibold text-white hover:bg-[#C2410C] disabled:opacity-50"
            >
              <Truck className="h-3 w-3" />
              {tr("shipping.kilatArrange")}
            </button>
          )}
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
      {asSection ? (
        <h3 className="flex items-center gap-1.5 pt-2 text-[13.5px] font-bold text-[#0F172A]">
          <Zap className="h-4 w-4 fill-[#F97316] text-[#F97316]" />
          {tr("shipping.tab_KILAT")}
          <span className="rounded-full bg-[#F97316] px-1.5 py-0.5 text-[11px] font-bold text-white">{formatNumber(bookings.length)}</span>
        </h3>
      ) : (
        <details className="group rounded-xl border border-[#FED7AA] bg-[#FFF7ED] px-3.5 py-2 text-[12px] text-[#9A3412]">
          <summary className="flex cursor-pointer list-none items-center gap-1.5 font-semibold select-none [&::-webkit-details-marker]:hidden">
            <Info className="h-3.5 w-3.5 shrink-0" />
            {tr("shipping.kilatAbout")}
            <ChevronDown className="ml-auto h-3.5 w-3.5 transition group-open:rotate-180" />
          </summary>
          <p className="mt-1.5">{tr("shipping.kilatIntro")}</p>
        </details>
      )}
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
        filters={
          asSection
            ? []
            : [
                {
                  key: "status",
                  label: tr("shipping.kilatStatusFilter"),
                  options: STATUS_ORDER.filter((s) => counts.has(s)).map((s) => ({
                    value: s,
                    label: `${statusLabel(s)} (${formatNumber(counts.get(s) ?? 0)})`,
                  })),
                },
              ]
        }
        filterMatcher={(b, f) => !f.status || f.status === "ALL" || b.status === f.status}
        exportFilename="PROVIO-pesanan-kilat.csv"
        floatingBulkBar
        bulkActions={[
          ...(onArrange
            ? [
                {
                  label: tr("shipping.kilatArrangeBulk"),
                  onExecute: (rows: ShopeeBooking[], clear: () => void) => {
                    const ready = rows.filter((r) => r.status === "READY_TO_SHIP");
                    if (ready.length && !arranging) onArrange(ready, clear);
                  },
                },
              ]
            : []),
          ...(onPrintAwb
            ? [
                {
                  label: tr("shipping.bulkAwb"),
                  onExecute: (rows: ShopeeBooking[], clear: () => void) => {
                    // Shopee issues the airway bill once the booking is arranged.
                    const printable = rows.filter((r) => r.status === "PROCESSED" || r.status === "SHIPPED");
                    if (printable.length) onPrintAwb(printable, clear);
                  },
                },
              ]
            : []),
        ]}
        mobileCard={(b) => <BookingMobileCard b={b} statusLabel={statusLabel} onArrange={onArrange} arranging={arranging} />}
      />
    </div>
  );
}

/** One booking as a card on phones: number, status, product, destination, deadline, action. */
function BookingMobileCard({
  b,
  statusLabel,
  onArrange,
  arranging,
}: {
  b: ShopeeBooking;
  statusLabel: (s: string) => string;
  onArrange?: (rows: ShopeeBooking[], clear: () => void) => void;
  arranging: boolean;
}) {
  const { tr } = useLocale();
  const first = b.items[0];
  return (
    <div className="space-y-2 p-3">
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <p className="flex items-center gap-1 font-mono text-[12.5px] font-bold text-[#0F172A]">
            <Zap className="h-3.5 w-3.5 shrink-0 fill-[#F97316] text-[#F97316]" />
            <span className="truncate">{b.bookingSn}</span>
          </p>
          <p className="truncate text-[11px] text-[#64748B]">{b.storeName || b.sellerStoreName}</p>
        </div>
        <span className={cn("shrink-0 rounded-full px-2 py-0.5 text-[10.5px] font-bold", statusClass[b.status] ?? "bg-[#F1F5F9] text-[#475569]")}>
          {statusLabel(b.status)}
        </span>
      </div>
      {first && (
        <div className="flex min-w-0 items-center gap-2">
          <ProductThumb url={first.image_url} name={first.name} size={40} />
          <div className="min-w-0">
            <p className="line-clamp-2 text-[12px] font-semibold text-[#0F172A]">{first.name}</p>
            <p className="truncate text-[11px] text-[#64748B]">
              {[first.model_name, first.model_sku || first.sku].filter(Boolean).join(" · ")} · ×{first.quantity}
              {b.items.length > 1 ? ` · ${tr("shipping.moreProducts", { count: b.items.length - 1 })}` : ""}
            </p>
          </div>
        </div>
      )}
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-[#475569]">
        <span className="truncate">{b.hubName}</span>
        <span className="font-semibold text-[#0F172A]">{b.carrier}</span>
        {isActiveBooking(b) && <ShipByBadge shipBy={b.shipBy} />}
        {b.orderSn && <span className="font-mono font-semibold text-[#5B21B6]">{b.orderSn}</span>}
      </div>
      {onArrange && b.status === "READY_TO_SHIP" && (
        <button
          type="button"
          disabled={arranging}
          onClick={(e) => {
            e.stopPropagation();
            onArrange([b], () => undefined);
          }}
          className="inline-flex w-full items-center justify-center gap-1.5 rounded-lg bg-[#EA580C] px-3 py-2 text-[12px] font-semibold text-white hover:bg-[#C2410C] disabled:opacity-50"
        >
          <Truck className="h-3.5 w-3.5" />
          {tr("shipping.kilatArrange")}
        </button>
      )}
    </div>
  );
}
