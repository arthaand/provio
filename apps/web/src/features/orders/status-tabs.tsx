"use client";

import { CheckCircle2, LayoutList, XCircle } from "lucide-react";
import { useEffect, useRef } from "react";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

// Order status tabs, in the order a warehouse works through them. READY_TO_SHIP
// is split by whether the Shopee shipment is arranged; PROCESSED orders are
// arranged and wait for the courier.
export type OrderStatusTab =
  | "ALL"
  | "UNPAID"
  | "KILAT" // Shopee bookings ("Pesanan Kilat"): its own data, not orders
  | "TO_ARRANGE"
  | "TO_PICKUP"
  | "SHIPPED"
  | "COMPLETED"
  | "TO_RETURN"
  | "CANCELLED";

export const ORDER_STATUS_TABS: OrderStatusTab[] = [
  "ALL",
  "UNPAID",
  "TO_ARRANGE",
  "KILAT",
  "TO_PICKUP",
  "SHIPPED",
  "COMPLETED",
  "TO_RETURN",
  "CANCELLED",
];

type StatusRow = { canonicalStatus: string; logisticsStatus?: string };

function arranged(logistics?: string): boolean {
  const s = (logistics ?? "").toUpperCase();
  return s !== "" && s !== "LOGISTICS_NOT_START" && s !== "LOGISTICS_READY";
}

/** Whether an order belongs to a tab. */
export function inStatusTab(o: StatusRow, tab: OrderStatusTab): boolean {
  switch (tab) {
    case "ALL":
      return true;
    case "UNPAID":
      return o.canonicalStatus === "UNPAID";
    case "KILAT":
      return false; // bookings are listed apart (bookings-table.tsx)
    case "TO_ARRANGE":
      return o.canonicalStatus === "READY_TO_SHIP" && !arranged(o.logisticsStatus);
    case "TO_PICKUP":
      return o.canonicalStatus === "PROCESSED" || (o.canonicalStatus === "READY_TO_SHIP" && arranged(o.logisticsStatus));
    case "SHIPPED":
      return o.canonicalStatus === "SHIPPED";
    case "COMPLETED":
      return o.canonicalStatus === "COMPLETED";
    case "TO_RETURN":
      return o.canonicalStatus === "TO_RETURN";
    case "CANCELLED":
      return o.canonicalStatus === "CANCELLED";
  }
}

export function OrderStatusTabs({
  rows,
  value,
  onChange,
  kilatCount = 0,
  bookingCounts = {},
  counts: serverCounts,
}: {
  rows: StatusRow[];
  value: OrderStatusTab;
  onChange: (tab: OrderStatusTab) => void;
  /** Kilat bookings still to handle (to arrange or awaiting pickup). */
  kilatCount?: number;
  /** Kilat bookings shown under other tabs (shipped, completed, cancelled), added to their counts. */
  bookingCounts?: Partial<Record<OrderStatusTab, number>>;
  /** Order counts per tab from the server (GET /orders/summary); rows are counted when absent. */
  counts?: Partial<Record<OrderStatusTab, number>>;
}) {
  const { tr } = useLocale();
  // On a phone the tab strip scrolls: keep the selected tab in view.
  const strip = useRef<HTMLDivElement>(null);
  useEffect(() => {
    strip.current?.querySelector<HTMLElement>('[aria-selected="true"]')?.scrollIntoView({ block: "nearest", inline: "center", behavior: "smooth" });
  }, [value]);
  const counts = Object.fromEntries(ORDER_STATUS_TABS.map((t) => [t, rows.filter((r) => inStatusTab(r, t)).length])) as Record<
    OrderStatusTab,
    number
  >;
  if (serverCounts) {
    for (const t of ORDER_STATUS_TABS) counts[t] = serverCounts[t] ?? 0;
  }
  counts.KILAT = kilatCount;
  for (const [tab, n] of Object.entries(bookingCounts) as [OrderStatusTab, number][]) {
    if (tab !== "KILAT") counts[tab] += n;
  }
  // To arrange: red (the seller must act); awaiting pickup: green (ready, the
  // courier comes); returns: amber.
  const urgent: OrderStatusTab[] = ["TO_ARRANGE"];
  const ready: OrderStatusTab[] = ["TO_PICKUP"];
  const attention: OrderStatusTab[] = ["TO_RETURN"];
  const kilat: OrderStatusTab[] = ["KILAT"];
  // History tabs need no count: only the tabs of work still to do show one.
  const uncounted: OrderStatusTab[] = ["ALL", "COMPLETED", "CANCELLED"];
  const tabIcon: Partial<Record<OrderStatusTab, React.ComponentType<{ className?: string }>>> = {
    ALL: LayoutList,
    COMPLETED: CheckCircle2,
    CANCELLED: XCircle,
  };
  // Phones: a card of two rows (5 + 4 tabs), the count big above its label.
  const tone = (t: OrderStatusTab, n: number) =>
    kilat.includes(t) && n > 0
      ? { count: "text-[#EA580C]", dot: "bg-[#F97316]" }
      : urgent.includes(t) && n > 0
        ? { count: "text-[#DC2626]", dot: "bg-[#DC2626]" }
        : ready.includes(t) && n > 0
          ? { count: "text-[#16A34A]", dot: "bg-[#16A34A]" }
          : attention.includes(t) && n > 0
            ? { count: "text-[#B45309]", dot: "bg-[#F59E0B]" }
            : { count: n > 0 ? "text-[#1D1D1F]" : "text-[#AEAEB2]", dot: "" };
  const phoneTabs = (
    <div
      role="tablist"
      aria-label={tr("shipping.tabsLabel")}
      className="grid grid-cols-5 gap-1 rounded-2xl border border-black/[0.06] bg-white p-1.5 shadow-[0_2px_10px_-4px_rgba(15,23,42,0.12)] sm:hidden"
    >
      {ORDER_STATUS_TABS.map((t) => {
        const active = value === t;
        const n = counts[t];
        const c = tone(t, n);
        return (
          <button
            key={t}
            type="button"
            role="tab"
            aria-selected={active}
            onClick={() => onChange(t)}
            className={cn(
              "relative flex min-w-0 flex-col items-center justify-start gap-0.5 rounded-xl px-0.5 pt-1.5 pb-1.5 transition active:scale-[0.96]",
              active
                ? "bg-gradient-to-b from-[#1A8CFF] to-[#007AFF] shadow-[0_4px_12px_-4px_rgba(0,122,255,0.6)]"
                : "hover:bg-[#F2F2F7]",
            )}
          >
            {c.dot && !active && !uncounted.includes(t) && (
              <span aria-hidden="true" className={cn("absolute top-1 right-1.5 h-1.5 w-1.5 rounded-full", c.dot)} />
            )}
            {uncounted.includes(t) ? (
              (() => {
                const Icon = tabIcon[t] ?? LayoutList;
                return (
                  <span className="flex h-[17px] items-center">
                    <Icon className={cn("h-[17px] w-[17px]", active ? "text-white" : "text-[#8E8E93]")} />
                  </span>
                );
              })()
            ) : (
              <span className={cn("text-[17px] leading-none font-bold tabular-nums", active ? "text-white" : c.count)}>{formatNumber(n)}</span>
            )}
            <span
              className={cn(
                "line-clamp-2 w-full text-center text-[10px] leading-[1.15] font-semibold [overflow-wrap:anywhere]",
                active ? "text-white/95" : "text-[#6E6E73]",
              )}
            >
              {tr(`shipping.tab_${t}`)}
            </span>
          </button>
        );
      })}
    </div>
  );
  return (
    <>
    {phoneTabs}
    <div
      ref={strip}
      role="tablist"
      aria-label={tr("shipping.tabsLabel")}
      // Tablets wrap onto a second line; desktops keep one row.
      className="hidden flex-wrap gap-x-1 gap-y-1 border-b border-[#E2E8F0] sm:flex lg:flex-nowrap lg:gap-x-0 xl:gap-x-1"
    >
      {ORDER_STATUS_TABS.map((t) => {
        const active = value === t;
        const n = counts[t];
        return (
          <button
            key={t}
            type="button"
            role="tab"
            aria-selected={active}
            onClick={() => onChange(t)}
            className={cn(
              "-mb-px flex shrink-0 items-center gap-1.5 whitespace-nowrap border-b-2 px-2 py-2 text-[12.5px] font-semibold transition sm:px-3 sm:py-2.5 sm:text-[13px] lg:px-2 xl:px-3",
              active
                ? "border-[#007AFF] text-[#007AFF]"
                : "border-transparent text-[#475569] hover:text-[#0F172A]",
            )}
          >
            {tr(`shipping.tab_${t}`)}
            {!uncounted.includes(t) && (
            <span
              className={cn(
                "min-w-[22px] rounded-full px-1.5 py-0.5 text-center text-[11px] font-bold",
                kilat.includes(t)
                  ? n > 0
                    ? "bg-[#F97316] text-white shadow-[0_1px_4px_rgba(249,115,22,0.35)]"
                    : "bg-[#FFEDD5] text-[#C2410C]"
                  : urgent.includes(t) && n > 0
                    ? "bg-[#DC2626] text-white shadow-[0_1px_4px_rgba(220,38,38,0.35)]"
                    : ready.includes(t) && n > 0
                      ? "bg-[#16A34A] text-white shadow-[0_1px_4px_rgba(22,163,74,0.35)]"
                      : active
                        ? "bg-[#007AFF] text-white"
                        : attention.includes(t) && n > 0
                          ? "bg-[#FEF3C7] text-[#92400E]"
                          : "bg-[#F1F5F9] text-[#64748B]",
              )}
            >
              {formatNumber(n)}
            </span>
            )}
          </button>
        );
      })}
    </div>
    </>
  );
}
