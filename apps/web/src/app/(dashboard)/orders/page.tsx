"use client";

import { useQuery } from "@tanstack/react-query";
import { Printer, RefreshCw } from "lucide-react";
import { useMemo, useState } from "react";
import { ConfirmDialog, EnterpriseDataTable, EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { dateRangeBounds, dateRangeMatcher, DateRangeSelect, monthsOf, type DateRangeValue } from "@/components/enterprise/date-range-filter";
import { api } from "@/lib/api/client";
import { useCan, useSession } from "@/lib/auth/session";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { openShippingPrint, type ShippingDoc } from "@/lib/print/print-job";
import { type ArrangeShipmentsResult } from "@/features/orders/arrange-shipment-panel";
import { orderColumns, OrderMobileCard } from "@/features/orders/order-columns";
import { OrderDetailPanel } from "@/features/orders/order-detail-panel";
import { FEATURE_ORDER_PROFIT, useFeature } from "@/lib/auth/features";
import { CancelReasonCounts, cancelReasonKey } from "@/features/orders/cancel-reason-counts";
import { OrderProfitPeriod, type ProfitPeriod } from "@/features/orders/order-profit";
import { type ChannelFilter, matchesChannel, ReadyToShipCards } from "@/features/orders/ready-to-ship-cards";
import { inStatusTab, OrderStatusTabs, type OrderStatusTab } from "@/features/orders/status-tabs";
import { needsArranging, type OrderItem } from "@/features/orders/order-details";
import { BookingsTable, isActiveBooking, type ShopeeBooking } from "@/features/orders/bookings-table";
import { cn, formatNumber } from "@/lib/utils/format";

type CanonicalOrderStatus = "UNPAID" | "READY_TO_SHIP" | "PROCESSED" | "SHIPPED" | "COMPLETED" | "CANCELLED" | "TO_RETURN";

type UnifiedOrderRecord = {
  id: string;
  externalOrderSn: string;
  idempotencyKey: string;
  sellerStoreCode: string;
  sellerStoreName: string;
  channel: string;
  channelAccountName: string;
  externalStatus: string;
  canonicalStatus: CanonicalOrderStatus;
  reservationStatus: "RESERVED" | "COMMITTED" | "RELEASED" | "MAPPING_REQUIRED";
  warehouseCode: string;
  destinationCity: string;
  destinationZone: string;
  sku: string;
  externalSku: string;
  productName: string;
  quantity: number;
  buyerPaidAmount: number;
  /** Shopee escrow_amount (Estimasi Penghasilan); null until the escrow detail is synced. */
  estimatedIncome: number | null;
  incomeStatus: "CONFIRMED" | "ESTIMATED";
  paymentMethod: string;
  orderDate: string;
  rawPayload: Record<string, unknown>;
  items?: OrderItem[];
  carrier?: string;
  packageNumber?: string;
  logisticsStatus?: string;
  shipBy?: string;
  cancelReason?: string;
  cancelledBy?: string;
  history: { at: string; status: string; actor: string; note: string }[];
};

// Same limit as the API (commerce.MaxShippingLabels).
const MAX_PRINT = 200;
// Same limit as the API (channelintegration.MaxShipmentsPerRequest).
const MAX_ARRANGE = 50;
// AUTO: pickup where Shopee offers it, else drop-off (per order).
type ArrangeMethod = "AUTO" | "PICKUP" | "DROPOFF";
// Courier filter value for orders without a courier yet.
const NO_CARRIER = "__NONE__";

export default function UnifiedOrdersPage() {
  const { tr, locale } = useLocale();
  const me = useSession();
  const canRead = useCan("integrations:read");
  const { activeStore, selectedStoreScope, matchesActiveStoreScope } = useSellerStores();
  const [localOverrides, setLocalOverrides] = useState<Record<string, Partial<UnifiedOrderRecord>>>({});
  // The order whose detail is open inline under its row (accordion).
  const [expandedId, setExpandedId] = useState<string | null>(null);
  // Unified Orders opens on today's orders.
  // Unified Orders opens on the last 7 days.
  const [dateRange, setDateRange] = useState<DateRangeValue>("LAST_7_DAYS");
  // Opens on the orders still to arrange: the work of the day.
  const [statusTab, setStatusTab] = useState<OrderStatusTab>("TO_ARRANGE");
  // Shopee bookings ("Pesanan Kilat"): their own list, synced from Shopee by the worker.
  const bookingsQuery = useQuery({
    queryKey: ["shopee-bookings", selectedStoreScope],
    queryFn: () => api<{ items: ShopeeBooking[] }>("/orders/bookings"),
    refetchInterval: 60_000,
  });
  const kilatActive = useMemo(() => (bookingsQuery.data?.items ?? []).filter(isActiveBooking).length, [bookingsQuery.data]);
  const [channelFilter, setChannelFilter] = useState<ChannelFilter>(null);
  const [cancelReason, setCancelReason] = useState<string | null>(null);
  // Bulk arrange waiting for the user's confirmation (an in-app dialog: browsers
  // embedded in IDEs block window.confirm and answer "cancel" silently).
  const [pendingArrange, setPendingArrange] = useState<{
    ids: string[];
    skipped: number;
    method: ArrangeMethod;
    clear: () => void;
  } | null>(null);
  const [arranging, setArranging] = useState(false);
  const [banner, setBanner] = useState<{
    tone: "ok" | "warn";
    msg: string;
  } | null>(null);

  const storeFilterParam =
    selectedStoreScope === "NONE"
      ? "00000000-0000-0000-0000-000000000000"
      : selectedStoreScope !== "ALL"
        ? activeStore?.id || selectedStoreScope
        : undefined;

  const ordersQuery = useQuery({
    queryKey: ["unified-orders", me.user_id, selectedStoreScope],
    queryFn: () =>
      api<{ items: Array<Omit<UnifiedOrderRecord, "history">> }>("/orders", {
        query: { store_id: storeFilterParam },
      }),
    enabled: canRead && selectedStoreScope !== "NONE",
  });

  const lastUpdatedText = useMemo(() => {
    if (!ordersQuery.dataUpdatedAt) return "";
    return new Intl.DateTimeFormat("id-ID", {
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
      hour12: false,
    }).format(new Date(ordersQuery.dataUpdatedAt));
  }, [ordersQuery.dataUpdatedAt]);

  const orders = useMemo<UnifiedOrderRecord[]>(() => {
    return (ordersQuery.data?.items ?? []).map((item) => {
      const ov = localOverrides[item.id];
      return {
        ...item,
        ...ov,
        history: ov?.history ?? [
          {
            at: item.orderDate,
            status: item.canonicalStatus,
            actor: item.channel,
            note: tr("shipping.historyMarketplace", {
              channel: item.channel,
              status: item.externalStatus,
            }),
          },
        ],
      };
    });
  }, [ordersQuery.data, localOverrides, tr]);

  const availableMonths = useMemo(() => monthsOf(orders.map((o) => o.orderDate)), [orders]);

  // Store scope, date range and the channel picked on a card apply to the tabs and the table.
  const scopedOrders = useMemo(() => {
    const inRange = dateRangeMatcher(dateRange);
    return orders.filter((o) => matchesActiveStoreScope(o.sellerStoreCode) && inRange(o.orderDate) && matchesChannel(o.channel, channelFilter));
  }, [orders, matchesActiveStoreScope, dateRange, channelFilter]);

  // Net profit per order is computed as on the dashboard, for this date range and store.
  const profitPeriod = useMemo<ProfitPeriod>(() => {
    const b = dateRangeBounds(dateRange);
    const store = selectedStoreScope === "ALL" ? "ALL" : selectedStoreScope !== "NONE" ? activeStore?.id || selectedStoreScope : undefined;
    return { ...b, store };
  }, [dateRange, selectedStoreScope, activeStore?.id]);

  // The selected store's orders of every date: what is still to ship.
  const storeOrders = useMemo(() => orders.filter((o) => matchesActiveStoreScope(o.sellerStoreCode)), [orders, matchesActiveStoreScope]);

  // The table shows the active status tab; the tab counts use scopedOrders.
  const statusOrders = useMemo(() => scopedOrders.filter((o) => inStatusTab(o, statusTab)), [scopedOrders, statusTab]);
  // In the Cancelled tab a reason picked from the counts narrows the table.
  const tabOrders = useMemo(() => {
    if (statusTab !== "CANCELLED" || !cancelReason) return statusOrders;
    const none = tr("shipping.cancelNoReason");
    return statusOrders.filter((o) => cancelReasonKey(o, locale, none) === cancelReason);
  }, [statusOrders, statusTab, cancelReason, tr, locale]);

  // Couriers of the orders in the tab, most orders first, for the courier filter next to the search.
  const carrierOptions = useMemo(() => {
    const counts = new Map<string, number>();
    let none = 0;
    for (const o of tabOrders) {
      const c = o.carrier?.trim();
      if (c) counts.set(c, (counts.get(c) ?? 0) + 1);
      else none++;
    }
    const opts = [...counts.entries()]
      .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
      .map(([c, n]) => ({ value: c, label: `${c} (${formatNumber(n)})` }));
    if (none > 0) opts.push({ value: NO_CARRIER, label: `${tr("shipping.carrierNone")} (${formatNumber(none)})` });
    return opts;
  }, [tabOrders, tr]);

  // Orders that can go to the courier now.
  const readyToShip = useMemo(
    () => scopedOrders.filter((o) => o.canonicalStatus === "READY_TO_SHIP" || o.canonicalStatus === "PROCESSED"),
    [scopedOrders],
  );

  function printShipping(orderIds: string[], doc: ShippingDoc): boolean {
    if (orderIds.length > MAX_PRINT) {
      setBanner({
        tone: "warn",
        msg: tr("shipping.tooMany", { max: MAX_PRINT, count: orderIds.length }),
      });
      return false;
    }
    if (!openShippingPrint(orderIds, doc)) {
      setBanner({ tone: "warn", msg: tr("shipping.popupBlocked") });
      return false;
    }
    return true;
  }

  // Bulk arrange: Shopee orders that still need it, after an explicit confirm
  // (the request changes the orders at Shopee).
  function arrangeBulk(rows: UnifiedOrderRecord[], method: ArrangeMethod, clear: () => void) {
    const ids = rows.filter(needsArranging).map((r) => r.id);
    if (ids.length === 0) {
      setBanner({
        tone: "warn",
        msg: tr("shipping.bulkArrangeResult", { ok: 0, fail: rows.length }),
      });
      return;
    }
    if (ids.length > MAX_ARRANGE) {
      setBanner({
        tone: "warn",
        msg: tr("shipping.bulkArrangeTooMany", {
          max: MAX_ARRANGE,
          count: ids.length,
        }),
      });
      return;
    }
    setPendingArrange({ ids, skipped: rows.length - ids.length, method, clear });
  }

  async function runBulkArrange() {
    const job = pendingArrange;
    if (!job) return;
    setPendingArrange(null);
    setArranging(true);
    setBanner({ tone: "ok", msg: tr("shipping.arranging") });
    try {
      const res = await api<ArrangeShipmentsResult>("/orders/arrange-shipment", {
        method: "POST",
        body: { order_ids: job.ids, method: job.method },
      });
      const ok = res.results.filter((r) => r.ok).length;
      const failed = res.results.filter((r) => !r.ok);
      // The same reason for many orders is shown once, with how many it hit.
      const reasons = new Map<string, string[]>();
      for (const r of failed) reasons.set(r.detail, [...(reasons.get(r.detail) ?? []), r.order_sn]);
      const detail = [...reasons.entries()]
        .slice(0, 3)
        .map(([why, sns]) => `${why} (${sns.length > 2 ? `${sns.slice(0, 2).join(", ")} +${sns.length - 2}` : sns.join(", ")})`)
        .join(" · ");
      setBanner({
        tone: failed.length || job.skipped || res.missing ? "warn" : "ok",
        msg: `${tr("shipping.bulkArrangeResult", { ok, fail: failed.length + job.skipped + (res.missing ?? 0) })}${detail ? ` ${detail}` : ""}`,
      });
      if (ok > 0) job.clear();
      void ordersQuery.refetch();
    } catch (err: unknown) {
      setBanner({
        tone: "warn",
        msg: tr("shipping.arrangedFail", {
          detail: err instanceof Error ? err.message : String(err),
        }),
      });
    } finally {
      setArranging(false);
    }
  }

  function handleCancelOrder(orderId: string) {
    const target = orders.find((o) => o.id === orderId);
    if (!target) return;
    setLocalOverrides((prev) => ({
      ...prev,
      [orderId]: {
        canonicalStatus: "CANCELLED",
        externalStatus: "CANCELLED",
        reservationStatus: "RELEASED",
        history: [
          {
            at: new Date().toISOString(),
            status: "CANCELLED",
            actor: "PROViO",
            note: tr("shipping.historyCancelled", { qty: target.quantity }),
          },
          ...target.history,
        ],
      },
    }));
    setExpandedId(null);
    setBanner({
      tone: "warn",
      msg: tr("commerce.cancelBannerMsg"),
    });
  }

  // Four columns that fit without horizontal scrolling (cards on mobile).
  const showProfit = useFeature(FEATURE_ORDER_PROFIT);
  const columns = useMemo(
    () => orderColumns(tr, locale, { cancelled: statusTab === "CANCELLED", profit: showProfit }),
    [tr, locale, statusTab, showProfit],
  );

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={
          activeStore
            ? tr("commerce.ordersCategoryStore", {
                code: activeStore.storeCode,
              })
            : tr("commerce.ordersCategoryAll")
        }
        title={tr("commerce.ordersTitle")}
        description={tr("commerce.ordersDesc")}
        actions={
          <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto sm:justify-end">
            <DateRangeSelect value={dateRange} onChange={setDateRange} months={availableMonths} />
            <div className="flex shrink-0 items-center gap-2">
              <button
                type="button"
                onClick={() =>
                  printShipping(
                    readyToShip.map((o) => o.id),
                    "labels",
                  )
                }
                disabled={readyToShip.length === 0}
                title={tr("shipping.printReadyTitle", { max: MAX_PRINT })}
                className="inline-flex h-9 shrink-0 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] font-semibold whitespace-nowrap text-[#0F172A] transition hover:bg-[#F8FAFC] disabled:opacity-50"
              >
                <Printer className="h-4 w-4" />
                <span>
                  {tr("shipping.printReady", {
                    count: formatNumber(readyToShip.length),
                  })}
                </span>
              </button>
              <button
                type="button"
                onClick={() => void ordersQuery.refetch()}
                disabled={ordersQuery.isFetching}
                aria-label={tr("commerce.reloadOrders")}
                title={lastUpdatedText ? `${tr("commerce.reloadOrders")} · ${lastUpdatedText}` : tr("commerce.reloadOrders")}
                className="inline-flex h-9 w-9 items-center justify-center rounded-xl border border-[#DCE3EE] bg-white text-[#475569] transition hover:bg-[#F8FAFC] hover:text-[#0F172A] disabled:opacity-60"
              >
                <RefreshCw className={cn("h-4 w-4", ordersQuery.isFetching && "animate-spin")} />
              </button>
            </div>
          </div>
        }
      />

      {banner && (
        <div
          className={cn(
            "flex items-center justify-between rounded-xl border px-4 py-2.5 text-[12.5px] font-medium",
            banner.tone === "ok" ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]" : "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]",
          )}
        >
          <span>{banner.msg}</span>
          <button type="button" onClick={() => setBanner(null)} className="ml-3 text-xs underline">
            {tr("commerce.close")}
          </button>
        </div>
      )}

      {/* Orders to ship, in total and per connected marketplace (all dates). */}
      <ReadyToShipCards orders={storeOrders} active={channelFilter} onSelect={setChannelFilter} />

      <OrderStatusTabs
        rows={scopedOrders}
        value={statusTab}
        onChange={(tab) => {
          setStatusTab(tab);
          setCancelReason(null);
        }}
        kilatCount={kilatActive}
      />

      {statusTab === "KILAT" ? (
        <BookingsTable bookings={bookingsQuery.data?.items ?? []} isLoading={bookingsQuery.isLoading} error={bookingsQuery.error} />
      ) : (
        <OrderProfitPeriod value={profitPeriod}>
          <EnterpriseDataTable
            data={tabOrders}
            floatingBulkBar
            filters={[{ key: "carrier", label: tr("shipping.carrierFilter"), options: carrierOptions }]}
            filterMatcher={(r, f) => {
              const want = f.carrier;
              if (!want || want === "ALL") return true;
              const c = r.carrier?.trim() ?? "";
              return want === NO_CARRIER ? c === "" : c === want;
            }}
            toolbarRight={
              statusTab === "CANCELLED" ? <CancelReasonCounts orders={statusOrders} value={cancelReason} onChange={setCancelReason} /> : undefined
            }
            columns={columns}
            getRowId={(r) => r.id}
            searchPlaceholder={tr("commerce.ordersSearchPlaceholder")}
            searchMatcher={(r, q) =>
              r.externalOrderSn.toLowerCase().includes(q) ||
              r.sku.toLowerCase().includes(q) ||
              r.sellerStoreCode.toLowerCase().includes(q) ||
              r.channel.toLowerCase().includes(q) ||
              (r.packageNumber ?? "").toLowerCase().includes(q) ||
              (r.items ?? []).some(
                (it) =>
                  it.productName.toLowerCase().includes(q) ||
                  it.variationName.toLowerCase().includes(q) ||
                  it.sku.toLowerCase().includes(q) ||
                  it.externalSku.toLowerCase().includes(q),
              )
            }
            bulkActions={[
              // Labels and the courier handover follow the arranged shipment: not on "to arrange".
              ...(statusTab !== "TO_ARRANGE"
                ? [
                    {
                      label: tr("shipping.bulkLabels"),
                      onExecute: (rows: UnifiedOrderRecord[], clear: () => void) => {
                        if (
                          printShipping(
                            rows.map((r) => r.id),
                            "labels",
                          )
                        )
                          clear();
                      },
                    },
                    {
                      label: tr("shipping.bulkManifest"),
                      onExecute: (rows: UnifiedOrderRecord[], clear: () => void) => {
                        if (
                          printShipping(
                            rows.map((r) => r.id),
                            "manifest",
                          )
                        )
                          clear();
                      },
                    },
                  ]
                : []),
              // Arranging only fits orders still to arrange: not offered on the other tabs
              // (awaiting pickup, shipped, completed, returns, cancelled, unpaid).
              ...(statusTab === "TO_ARRANGE" || statusTab === "ALL"
                ? [
                    {
                      label: tr("shipping.bulkArrangeAuto"),
                      onExecute: (rows: UnifiedOrderRecord[], clear: () => void) => {
                        if (!arranging) arrangeBulk(rows, "AUTO", clear);
                      },
                    },
                    {
                      label: tr("shipping.bulkArrangePickup"),
                      onExecute: (rows: UnifiedOrderRecord[], clear: () => void) => {
                        if (!arranging) arrangeBulk(rows, "PICKUP", clear);
                      },
                    },
                    {
                      label: tr("shipping.bulkArrangeDropoff"),
                      onExecute: (rows: UnifiedOrderRecord[], clear: () => void) => {
                        if (!arranging) arrangeBulk(rows, "DROPOFF", clear);
                      },
                    },
                  ]
                : []),
              // The official airway bill exists once the shipment is arranged: only on that tab.
              ...(statusTab === "TO_PICKUP"
                ? [
                    {
                      label: tr("shipping.bulkAwb"),
                      onExecute: (rows: UnifiedOrderRecord[], clear: () => void) => {
                        if (
                          printShipping(
                            rows.map((r) => r.id),
                            "awb",
                          )
                        )
                          clear();
                      },
                    },
                  ]
                : []),
            ]}
            exportFilename="PROVIO-unified-orders.csv"
            onRowClick={(r) => setExpandedId((cur) => (cur === r.id ? null : r.id))}
            expandedRowId={expandedId}
            fitWidth
            mobileCard={(r) => <OrderMobileCard r={r} tr={tr} locale={locale} />}
            renderExpanded={(r) => (
              <OrderDetailPanel
                order={r}
                onClose={() => setExpandedId(null)}
                onPrint={(doc) => printShipping([r.id], doc)}
                onCancel={() => handleCancelOrder(r.id)}
                onArranged={(res) => {
                  if (res.ok) void ordersQuery.refetch();
                }}
              />
            )}
          />
        </OrderProfitPeriod>
      )}
      <ConfirmDialog
        open={!!pendingArrange}
        onClose={() => setPendingArrange(null)}
        onConfirm={() => void runBulkArrange()}
        title={tr("shipping.arrangeConfirm")}
        description={
          pendingArrange
            ? tr("shipping.bulkArrangeConfirm", {
                count: pendingArrange.ids.length,
                method:
                  pendingArrange.method === "AUTO"
                    ? tr("shipping.methodAuto")
                    : pendingArrange.method === "PICKUP"
                      ? tr("shipping.methodPickup")
                      : tr("shipping.methodDropoff"),
              }) + (pendingArrange.skipped > 0 ? ` ${tr("shipping.bulkArrangeSkipped", { count: pendingArrange.skipped })}` : "")
            : ""
        }
        confirmLabel={tr("shipping.arrangeConfirm")}
      />
    </div>
  );
}
