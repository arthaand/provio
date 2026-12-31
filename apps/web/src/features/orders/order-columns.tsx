"use client";

import type { TableColumn } from "@/components/enterprise/enterprise-ui";
import { EnterpriseStatusBadge } from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { cn } from "@/lib/utils/format";
import type { OrderPanelData } from "./order-detail-panel";
import {
  CancelReason,
  logisticsInfo,
  orderGallery,
  orderProfit,
  orderStatusLabel,
  ProductThumb,
  ShipByBadge,
  StockLeftChip,
  type OrderItem,
  InstantShippingBadge,
} from "./order-details";
import { loadedProfit, OrderNetProfit } from "./order-profit";

/** What a row of the orders table shows. */
export type OrderRow = OrderPanelData & {
  idempotencyKey: string;
  sku: string;
  externalSku: string;
  productName: string;
};

type Tr = (k: string, params?: Record<string, string | number>) => string;

export function formatOrderDateTime(raw: string, locale: string = "id"): { date: string; time: string } {
  if (!raw) return { date: "—", time: "" };
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) return { date: raw, time: "" };
  const tag = locale === "en" ? "en-GB" : "id-ID";
  const date = new Intl.DateTimeFormat(tag, { day: "2-digit", month: "short", year: "numeric", timeZone: "Asia/Jakarta" }).format(d);
  const time = new Intl.DateTimeFormat(tag, { hour: "2-digit", minute: "2-digit", hour12: false, timeZone: "Asia/Jakarta" }).format(d);
  return { date, time: `${time} WIB` };
}

function itemsOf(r: OrderRow): OrderItem[] {
  return r.items?.length
    ? r.items
    : [
        {
          sku: r.sku,
          externalSku: r.externalSku,
          productName: r.productName,
          variationName: "",
          quantity: r.quantity,
          originalPrice: 0,
          dealPrice: 0,
          imageUrl: "",
        },
      ];
}

function ProductLines({ r, tr, max = 2, size = 44 }: { r: OrderRow; tr: Tr; max?: number; size?: number }) {
  const items = itemsOf(r);
  const shown = items.slice(0, max);
  const { gallery, indexOf } = orderGallery(items, r.externalOrderSn);
  return (
    <div className="min-w-0 space-y-1.5">
      {shown.map((it, i) => (
        <div key={`${it.sku}-${i}`} className="flex min-w-0 items-center gap-2.5">
          <ProductThumb
            url={it.imageUrl}
            name={it.productName}
            caption={[it.variationName, it.sku].filter(Boolean).join(" · ")}
            size={size}
            gallery={gallery}
            galleryIndex={indexOf(i)}
          />
          <div className="min-w-0">
            <p className="line-clamp-2 text-[12.5px] leading-snug font-semibold text-[#0F172A]" title={it.productName}>
              {it.productName || "—"}
            </p>
            <div className="mt-0.5 flex min-w-0 flex-wrap items-center gap-1 text-[11.5px] leading-tight">
              {it.variationName && (
                <span className="max-w-full truncate rounded bg-[#EDE9FE] px-1.5 py-px font-semibold text-[#5B21B6]">{it.variationName}</span>
              )}
              <span className="max-w-full truncate rounded bg-[#F1F5F9] px-1.5 py-px font-mono font-semibold text-[#1E293B]">
                {it.sku || it.externalSku || "—"}
              </span>
              <span className="shrink-0 rounded bg-[#007AFF] px-1.5 py-px font-bold text-white tabular-nums">×{it.quantity}</span>
            </div>
            {r.canonicalStatus === "READY_TO_SHIP" && (
              <div className="mt-0.5">
                <StockLeftChip item={it} />
              </div>
            )}
          </div>
        </div>
      ))}
      {items.length > shown.length && (
        <p className="text-[11px] font-semibold text-[#007AFF]">{tr("shipping.moreProducts", { count: items.length - shown.length })}</p>
      )}
    </div>
  );
}

function ShippingCell({ r, tr }: { r: OrderRow; tr: Tr }) {
  const info = logisticsInfo(r.logisticsStatus, tr);
  return (
    <div className="flex min-w-0 flex-col items-start gap-1">
      <div className="flex max-w-full min-w-0 flex-wrap items-center gap-1">
        <InstantShippingBadge carrier={r.carrier} />
        <p className="max-w-full truncate text-[12.5px] font-semibold text-[#0F172A]">{r.carrier || "—"}</p>
      </div>
      {info && <span className={cn("rounded px-1.5 py-0.5 text-[10.5px] font-bold", info.className)}>{info.label}</span>}
      {r.canonicalStatus === "READY_TO_SHIP" && <ShipByBadge shipBy={r.shipBy} />}
    </div>
  );
}

function StatusCell({ r, tr, withReason }: { r: OrderRow; tr: Tr; withReason?: boolean }) {
  const cancelled = r.canonicalStatus === "CANCELLED" && (r.cancelReason || r.cancelledBy);
  return (
    <div className={cn("flex min-w-0 gap-x-3 gap-y-1", withReason && cancelled ? "flex-row flex-wrap items-start" : "flex-col items-start")}>
      <div className="flex shrink-0 flex-col items-start gap-1">
        <EnterpriseStatusBadge status={r.canonicalStatus} label={orderStatusLabel(r.canonicalStatus, tr)} />
        <p className="text-[10.5px] leading-tight break-all text-[#94A3B8]">{r.externalStatus}</p>
      </div>
      {withReason && cancelled && (
        <div className="min-w-[140px] flex-1 border-l-2 border-[#FECACA] pl-2.5">
          <CancelReason reason={r.cancelReason} by={r.cancelledBy} />
        </div>
      )}
    </div>
  );
}

/**
 * Four columns that fit without horizontal scrolling: the order (number,
 * time, store), its products, shipping and status.
 */
export function orderColumns(tr: Tr, locale: string, opts: { cancelled?: boolean; profit?: boolean } = {}): TableColumn<OrderRow>[] {
  const cols: TableColumn<OrderRow>[] = [
    {
      key: "order",
      header: tr("shipping.colOrder"),
      width: "22%",
      sortValue: (r) => (r.orderDate ? new Date(r.orderDate).getTime() || 0 : 0),
      csvValue: (r) => {
        const dt = formatOrderDateTime(r.orderDate, locale);
        return `${r.externalOrderSn} | ${dt.date} ${dt.time} | ${r.sellerStoreCode} ${r.channel} (${r.channelAccountName})`;
      },
      render: (r) => {
        const dt = formatOrderDateTime(r.orderDate, locale);
        return (
          <div className="flex min-w-0 items-start gap-2.5">
            <ChannelBadge channel={r.channel} className="mt-0.5 h-7 w-7 shrink-0 rounded-md" />
            <div className="min-w-0">
              <p className="truncate font-mono text-[12.5px] font-bold text-[#0F172A]" title={r.externalOrderSn}>
                {r.externalOrderSn}
              </p>
              <p className="text-[11px] text-[#64748B]">
                {dt.date} · {dt.time}
              </p>
              <p className="mt-0.5 flex min-w-0 items-center gap-1 text-[11px] text-[#64748B]">
                <span className="shrink-0 rounded-sm bg-[#E6F2FF] px-1 py-px font-mono text-[10px] font-bold text-[#007AFF]">
                  {r.sellerStoreCode}
                </span>
                <span className="truncate">{r.channelAccountName}</span>
              </p>
            </div>
          </div>
        );
      },
    },
    {
      key: "products",
      header: tr("shipping.colProducts"),
      sortValue: (r) => r.items?.[0]?.productName ?? r.productName,
      csvValue: (r) =>
        itemsOf(r)
          .map((it) => `${it.productName}${it.variationName ? ` (${it.variationName})` : ""} [${it.sku}] x${it.quantity}`)
          .join("; "),
      render: (r) => <ProductLines r={r} tr={tr} />,
    },
    {
      key: "shipping",
      header: tr("shipping.colShipping"),
      width: "18%",
      sortValue: (r) => r.shipBy ?? "",
      csvValue: (r) => [r.carrier, r.packageNumber, r.logisticsStatus, r.shipBy].filter(Boolean).join(" | "),
      render: (r) => <ShippingCell r={r} tr={tr} />,
    },
    {
      key: "status",
      // In the Cancelled tab the reason sits to the right of the status, in
      // the room of the profit column (no profit on a cancelled order).
      header: opts.cancelled ? `${tr("shipping.colStatus")} · ${tr("shipping.cancelReasonTitle")}` : tr("shipping.colStatus"),
      width: opts.cancelled ? "28%" : "13%",
      sortValue: (r) => r.canonicalStatus,
      csvValue: (r) => `${r.canonicalStatus} (${r.externalStatus})${r.cancelReason ? ` | ${r.cancelledBy ?? ""}: ${r.cancelReason}` : ""}`,
      render: (r) => <StatusCell r={r} tr={tr} withReason={opts.cancelled} />,
    },
    {
      key: "profit",
      header: tr("shipping.colProfit"),
      width: "15%",
      sortValue: (r) => loadedProfit(r.id) ?? orderProfit(r).profit ?? Number.NEGATIVE_INFINITY,
      csvValue: (r) => {
        const p = orderProfit(r);
        return `${loadedProfit(r.id) ?? p.profit ?? ""} | income ${p.income ?? ""} | hpp ${p.missingCost ? "" : p.hpp}`;
      },
      render: (r) => <OrderNetProfit order={r} />,
    },
  ];
  // No profit on a cancelled order, nor for a member with profit turned off.
  return opts.cancelled || opts.profit === false ? cols.filter((c) => c.key !== "profit") : cols;
}

/** One order as a card (mobile). */
export function OrderMobileCard({ r, tr, locale }: { r: OrderRow; tr: Tr; locale: string }) {
  const dt = formatOrderDateTime(r.orderDate, locale);
  const info = logisticsInfo(r.logisticsStatus, tr);
  return (
    <div className="space-y-2.5">
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <ChannelBadge channel={r.channel} className="h-6 w-6 shrink-0 rounded-md" />
          <div className="min-w-0">
            <p className="truncate font-mono text-[13px] font-bold text-[#0F172A]">{r.externalOrderSn}</p>
            <p className="truncate text-[11px] text-[#64748B]">
              {dt.date} · {dt.time} · {r.sellerStoreCode}
            </p>
          </div>
        </div>
        <EnterpriseStatusBadge status={r.canonicalStatus} label={orderStatusLabel(r.canonicalStatus, tr)} />
      </div>
      <ProductLines r={r} tr={tr} size={48} />
      {r.canonicalStatus === "CANCELLED" && (r.cancelReason || r.cancelledBy) && (
        <div className="rounded-lg border-l-2 border-[#FECACA] bg-[#FEF2F2] px-2.5 py-1.5">
          <CancelReason reason={r.cancelReason} by={r.cancelledBy} />
        </div>
      )}
      <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
        <InstantShippingBadge carrier={r.carrier} />
        {r.carrier && <span className="font-semibold text-[#0F172A]">{r.carrier}</span>}
        {info && <span className={cn("rounded px-1.5 py-0.5 text-[10.5px] font-bold", info.className)}>{info.label}</span>}
        {r.canonicalStatus === "READY_TO_SHIP" && <ShipByBadge shipBy={r.shipBy} />}
        <span className="ml-auto">
          <OrderNetProfit order={r} compact />
        </span>
      </div>
    </div>
  );
}
