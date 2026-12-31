"use client";

import { Check, ChevronDown, Code2, Copy, Package, Printer, RotateCcw, TrendingUp, Wallet, X, XCircle } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { EnterpriseStatusBadge } from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { api } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n";
import type { ShippingDoc } from "@/lib/print/print-job";
import { cn, formatNumber } from "@/lib/utils/format";
import { ArrangeShipmentPanel, type ArrangedShipment } from "./arrange-shipment-panel";
import { inStatusTab } from "./status-tabs";
import {
  CancelReason,
  logisticsInfo,
  needsArranging,
  OrderItemsSection,
  OrderShippingSection,
  orderStatusLabel,
  type OrderDetail,
  InstantShippingBadge,
} from "./order-details";
import { OrderNetProfit } from "./order-profit";
import { FEATURE_ORDER_PROFIT, useFeature } from "@/lib/auth/features";

export type OrderPanelData = OrderDetail & {
  id: string;
  externalOrderSn: string;
  externalStatus: string;
  sellerStoreCode: string;
  sellerStoreName: string;
  channel: string;
  channelAccountName: string;
  paymentMethod: string;
  orderDate: string;
  buyerPaidAmount: number;
  estimatedIncome: number | null;
  incomeStatus: "CONFIRMED" | "ESTIMATED";
  reservationStatus: string;
  quantity: number;
  rawPayload?: Record<string, unknown> | null;
  history: { at: string; status: string; actor: string; note: string }[];
};

function formatWhen(raw: string, locale: string): string {
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) return raw || "—";
  return new Intl.DateTimeFormat(locale === "en" ? "en-GB" : "id-ID", {
    day: "2-digit",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
    timeZone: "Asia/Jakarta",
  }).format(d);
}

function Stat({
  icon,
  label,
  value,
  sub,
  tone = "slate",
}: {
  icon: React.ReactNode;
  label: string;
  value: React.ReactNode;
  sub?: React.ReactNode;
  tone?: "slate" | "blue" | "emerald" | "violet";
}) {
  const tones = {
    slate: "bg-[#F1F5F9] text-[#475569]",
    blue: "bg-[#E0EDFF] text-[#007AFF]",
    emerald: "bg-[#DCFCE7] text-[#059669]",
    violet: "bg-[#EDE9FE] text-[#7C3AED]",
  };
  return (
    <div className="flex items-start gap-3 rounded-xl border border-[#E2E8F0] bg-white p-2.5 sm:p-3">
      <span className={cn("hidden h-9 w-9 shrink-0 items-center justify-center rounded-lg sm:flex", tones[tone])}>{icon}</span>
      <div className="min-w-0">
        <p className="text-[11px] font-medium text-[#64748B]">{label}</p>
        <p className="text-[14px] font-extrabold break-words text-[#0F172A] sm:text-[15px]">{value}</p>
        {sub ? <p className="text-[11px] break-words text-[#64748B]">{sub}</p> : null}
      </div>
    </div>
  );
}

/**
 * The detail of one order, shown inline under its row on the orders page:
 * header with actions, key figures, products, shipping (with arranging the
 * Shopee shipment), status history, and the raw marketplace payload on demand.
 */
export function OrderDetailPanel({
  order,
  onClose,
  onPrint,
  onCancel,
  onArranged,
}: {
  order: OrderPanelData;
  onClose: () => void;
  onPrint: (doc: ShippingDoc) => void;
  onCancel: () => void;
  onArranged: (r: ArrangedShipment) => void;
}) {
  const { tr, locale } = useLocale();
  const showProfit = useFeature(FEATURE_ORDER_PROFIT);
  const [showRaw, setShowRaw] = useState(false);
  // The raw marketplace payload is heavy: the list leaves it out, it loads when opened.
  const rawQuery = useQuery({
    queryKey: ["order-raw", order.id],
    queryFn: () => api<{ rawPayload: Record<string, unknown> }>(`/orders/${order.id}/raw`),
    enabled: showRaw && !order.rawPayload,
    staleTime: 5 * 60_000,
  });
  const [copied, setCopied] = useState(false);
  const items = order.items ?? [];
  const qty = items.length ? items.reduce((n, it) => n + it.quantity, 0) : order.quantity;
  const logistics = logisticsInfo(order.logisticsStatus, tr);
  const printable = !["UNPAID", "CANCELLED", "TO_RETURN"].includes(order.canonicalStatus);
  const isShopee = order.channel.toLowerCase() === "shopee";

  const copySn = () => {
    void navigator.clipboard?.writeText(order.externalOrderSn).then(() => {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    });
  };

  return (
    <section
      onClick={(e) => e.stopPropagation()}
      className="overflow-hidden rounded-2xl border border-[#CFE0FF] bg-gradient-to-b from-white to-[#F8FAFC] shadow-[0_8px_30px_-12px_rgba(15,23,42,0.25)]"
    >
      {/* Header */}
      <header className="flex flex-wrap items-start justify-between gap-3 border-b border-[#E2E8F0] bg-white px-3 py-3 sm:px-4 sm:py-3.5">
        <div className="flex min-w-0 items-start gap-3">
          <ChannelBadge channel={order.channel} className="mt-0.5 h-9 w-9 rounded-lg" />
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h3 className="font-mono text-[16px] font-extrabold tracking-tight text-[#0F172A]">{order.externalOrderSn}</h3>
              <button
                type="button"
                onClick={copySn}
                title={tr("shipping.copySn")}
                className="inline-flex h-6 items-center gap-1 rounded-md border border-[#E2E8F0] px-1.5 text-[11px] text-[#64748B] hover:bg-[#F8FAFC]"
              >
                {copied ? <Check className="h-3 w-3 text-[#059669]" /> : <Copy className="h-3 w-3" />}
                {copied ? tr("shipping.copied") : null}
              </button>
              <EnterpriseStatusBadge status={order.canonicalStatus} label={orderStatusLabel(order.canonicalStatus, tr)} />
              <InstantShippingBadge carrier={order.carrier} className="rounded-full px-2 text-[11px]" />
              {logistics && <span className={cn("rounded-full px-2 py-0.5 text-[11px] font-bold", logistics.className)}>{logistics.label}</span>}
            </div>
            <p className="mt-0.5 text-[12px] text-[#64748B]">
              <span className="rounded-sm bg-[#E6F2FF] px-1.5 py-0.5 font-mono text-[10.5px] font-bold text-[#007AFF]">{order.sellerStoreCode}</span>{" "}
              {order.sellerStoreName || order.channelAccountName} · {order.channelAccountName} ·{" "}
              {tr("shipping.orderedAt", { at: formatWhen(order.orderDate, locale) })}
            </p>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {printable && (
            <>
              <button
                type="button"
                onClick={() => onPrint("labels")}
                className="inline-flex items-center gap-1.5 rounded-lg bg-[#0F172A] px-3 py-1.5 text-[12px] font-semibold text-white hover:bg-[#1E293B]"
              >
                <Printer className="h-3.5 w-3.5" />
                {tr("shipping.printOne")}
              </button>
              <button
                type="button"
                onClick={() => onPrint("manifest")}
                className="inline-flex items-center gap-1.5 rounded-lg border border-[#DCE3EE] bg-white px-3 py-1.5 text-[12px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
              >
                <Printer className="h-3.5 w-3.5" />
                {tr("shipping.printOneManifest")}
              </button>
              {/* The official airway bill exists once the shipment is arranged (awaiting pickup). */}
              {isShopee && inStatusTab(order, "TO_PICKUP") && (
                <button
                  type="button"
                  onClick={() => onPrint("awb")}
                  className="inline-flex items-center gap-1.5 rounded-lg border border-[#FDBA74] bg-[#FFF7ED] px-3 py-1.5 text-[12px] font-semibold text-[#C2410C] hover:bg-[#FFEDD5]"
                >
                  <Printer className="h-3.5 w-3.5" />
                  {tr("shipping.printOneAwb")}
                </button>
              )}
            </>
          )}
          <button
            type="button"
            onClick={onClose}
            aria-label={tr("shipping.detailClose")}
            title={tr("shipping.detailClose")}
            className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-[#DCE3EE] bg-white text-[#475569] hover:bg-[#F1F5F9]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      </header>

      <div className="space-y-4 p-3 sm:p-4">
        {order.canonicalStatus === "CANCELLED" && (order.cancelReason || order.cancelledBy) && (
          <div className="flex items-start gap-3 rounded-xl border border-[#FECACA] bg-[#FEF2F2] p-3">
            <XCircle className="mt-0.5 h-4 w-4 shrink-0 text-[#DC2626]" />
            <div className="min-w-0">
              <p className="mb-1 text-[11px] font-bold uppercase text-[#991B1B]">{tr("shipping.cancelReasonTitle")}</p>
              <CancelReason reason={order.cancelReason} by={order.cancelledBy} />
            </div>
          </div>
        )}

        {/* Key figures */}
        <div className={cn("grid grid-cols-2 gap-3", showProfit ? "lg:grid-cols-4" : "lg:grid-cols-3")}>
          <Stat
            icon={<Wallet className="h-4 w-4" />}
            tone="blue"
            label={tr("shipping.statBuyerPaid")}
            value={formatIDR(order.buyerPaidAmount)}
            sub={order.paymentMethod ? tr("shipping.paidVia", { method: order.paymentMethod }) : undefined}
          />
          <Stat
            icon={<Wallet className="h-4 w-4" />}
            tone="emerald"
            label={tr("shipping.statIncome")}
            value={order.estimatedIncome == null ? "—" : formatIDR(order.estimatedIncome)}
            sub={order.incomeStatus === "CONFIRMED" ? tr("shipping.incomeConfirmed") : tr("shipping.incomeEstimated")}
          />
          <Stat
            icon={<Package className="h-4 w-4" />}
            tone="violet"
            label={tr("shipping.statItems")}
            value={tr("shipping.statItemsValue", { qty: formatNumber(qty) })}
            sub={tr("shipping.statItemsSub", { count: items.length || 1 })}
          />
          {showProfit && (
            <div className="rounded-xl border border-[#E2E8F0] bg-white p-2.5 sm:p-3">
              <p className="mb-0.5 flex items-center gap-1.5 text-[11px] font-medium text-[#64748B]">
                <TrendingUp className="h-3.5 w-3.5 text-[#059669]" />
                {tr("shipping.profitLabel")}
              </p>
              <OrderNetProfit order={order} />
            </div>
          )}
        </div>

        {/* Products | shipping */}
        <div className="grid gap-4 xl:grid-cols-5">
          <div className="xl:col-span-3">
            <OrderItemsSection order={order} />
          </div>
          <div className="space-y-3 xl:col-span-2">
            <OrderShippingSection order={order} />
            {needsArranging(order) && <ArrangeShipmentPanel key={order.id} orderId={order.id} onArranged={onArranged} />}
          </div>
        </div>

        {/* History | cancel */}
        <div className="grid gap-4 xl:grid-cols-5">
          <div className="xl:col-span-3">
            <p className="mb-2 flex items-center gap-1.5 text-[12px] font-bold uppercase text-[#475569]">
              <RotateCcw className="h-3.5 w-3.5 text-[#007AFF]" />
              {tr("shipping.timelineTitle")}
            </p>
            <ol className="space-y-2.5 rounded-xl border border-[#E2E8F0] bg-white p-3 text-[12px]">
              {order.history.map((h, idx) => (
                <li key={`${h.at}-${idx}`} className="relative pl-5">
                  <span
                    className={cn(
                      "absolute top-1 left-0 h-2.5 w-2.5 rounded-full ring-4",
                      idx === 0 ? "bg-[#007AFF] ring-[#DBEAFE]" : "bg-[#CBD5E1] ring-[#F1F5F9]",
                    )}
                  />
                  <div className="flex flex-wrap items-center justify-between gap-x-3">
                    <strong className="text-[#0F172A]">{orderStatusLabel(h.status, tr)}</strong>
                    <span className="text-[11px] text-[#64748B]">
                      {formatWhen(h.at, locale)} · {h.actor}
                    </span>
                  </div>
                  <p className="text-[#475569]">{h.note}</p>
                </li>
              ))}
            </ol>
          </div>
          {order.canonicalStatus === "READY_TO_SHIP" && (
            <div className="xl:col-span-2">
              <div className="flex h-full flex-col justify-between gap-3 rounded-xl border border-[#FEE2E2] bg-[#FEF2F2] p-3.5 text-[12px]">
                <span className="text-[#991B1B]">{tr("commerce.cancelReleaseConfirm")}</span>
                <button
                  type="button"
                  onClick={onCancel}
                  className="inline-flex w-fit items-center gap-1 rounded-lg bg-[#DC2626] px-3 py-1.5 font-semibold text-white hover:bg-[#B91C1C]"
                >
                  <XCircle className="h-3.5 w-3.5" />
                  {tr("commerce.cancelReleaseBtn")}
                </button>
              </div>
            </div>
          )}
        </div>

        {/* Raw payload, hidden by default */}
        <div className="rounded-xl border border-dashed border-[#CBD5E1] bg-white">
          <button
            type="button"
            onClick={() => setShowRaw((v) => !v)}
            aria-expanded={showRaw}
            className="flex w-full items-center justify-between gap-2 px-3.5 py-2.5 text-left text-[12px] font-semibold text-[#475569] hover:text-[#0F172A]"
          >
            <span className="flex items-center gap-1.5">
              <Code2 className="h-3.5 w-3.5 text-[#007AFF]" />
              {showRaw ? tr("shipping.rawHide") : tr("shipping.rawShow")}
            </span>
            <ChevronDown className={cn("h-4 w-4 transition-transform", showRaw && "rotate-180")} />
          </button>
          {showRaw && (
            <div className="border-t border-[#E2E8F0] p-3">
              <p className="mb-2 text-[11px] text-[#64748B]">{tr("shipping.rawNote")}</p>
              <pre className="max-h-[420px] overflow-auto rounded-lg bg-[#0F172A] p-3.5 font-mono text-[11.5px] text-[#E2E8F0]">
                {rawQuery.isLoading ? tr("shipping.loading") : JSON.stringify(rawQuery.data?.rawPayload ?? order.rawPayload ?? {}, null, 2)}
              </pre>
            </div>
          )}
        </div>
      </div>
    </section>
  );
}
