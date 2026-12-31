"use client";

import { Clock, Zap, ZoomIn } from "lucide-react";
import { useState } from "react";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";
import { ImageLightbox, type GalleryItem } from "./image-lightbox";

// What the order detail sections read from a unified order.
export type OrderDetail = {
  externalOrderSn?: string;
  canonicalStatus: string;
  cancelReason?: string;
  cancelledBy?: string;
  destinationCity: string;
  destinationZone: string;
  warehouseCode: string;
  items?: OrderItem[];
  carrier?: string;
  packageNumber?: string;
  logisticsStatus?: string;
  shipBy?: string;
};

export type OrderItem = {
  sku: string;
  externalSku: string;
  productName: string;
  variationName: string;
  quantity: number;
  originalPrice: number;
  dealPrice: number;
  imageUrl: string;
  /** HPP of one unit; 0 when unknown. */
  unitCost?: number;
  /** Available stock of the variant (all warehouses); undefined when unknown. */
  stockLeft?: number;
  /** Stock policy from the Demand module (latest forecast). */
  dailyDemand?: number;
  safetyStock?: number;
  reorderPoint?: number;
  leadTimeDays?: number;
};

// Shopee package logistics status: not arranged, awaiting the courier, on its
// way, delivered or cancelled.
export function logisticsInfo(status: string | undefined, tr: (k: string) => string): { label: string; className: string } | null {
  const s = (status ?? "").toUpperCase();
  if (!s) return null;
  if (s === "LOGISTICS_NOT_START" || s === "LOGISTICS_READY")
    return { label: tr("shipping.logisticsNotArranged"), className: "bg-[#FEF3C7] text-[#92400E]" };
  if (s === "LOGISTICS_REQUEST_CREATED" || s === "LOGISTICS_PICKUP_RETRY")
    return { label: tr("shipping.logisticsArranged"), className: "bg-[#DBEAFE] text-[#1E40AF]" };
  if (s === "LOGISTICS_PICKUP_DONE") return { label: tr("shipping.logisticsPickedUp"), className: "bg-[#E0E7FF] text-[#3730A3]" };
  if (s === "LOGISTICS_DELIVERY_DONE") return { label: tr("shipping.logisticsDelivered"), className: "bg-[#DCFCE7] text-[#166534]" };
  if (s.includes("CANCEL") || s === "LOGISTICS_INVALID" || s === "LOGISTICS_LOST")
    return { label: tr("shipping.logisticsCancelled"), className: "bg-[#FEE2E2] text-[#991B1B]" };
  return { label: s.replace("LOGISTICS_", "").replaceAll("_", " ").toLowerCase(), className: "bg-[#F1F5F9] text-[#475569]" };
}

export function needsArranging(o: { channel: string; canonicalStatus: string; logisticsStatus?: string }): boolean {
  const s = (o.logisticsStatus ?? "").toUpperCase();
  return o.channel.toLowerCase() === "shopee" && o.canonicalStatus === "READY_TO_SHIP" && (s === "" || s === "LOGISTICS_NOT_START" || s === "LOGISTICS_READY");
}

export function ProductThumb({
  url,
  name,
  caption,
  size = 44,
  gallery,
  galleryIndex = 0,
}: {
  url: string;
  name: string;
  caption?: string;
  size?: number;
  /** The order's product images, to browse in the viewer (defaults to this one). */
  gallery?: GalleryItem[];
  galleryIndex?: number;
}) {
  const { tr } = useLocale();
  const [broken, setBroken] = useState(false);
  const [open, setOpen] = useState(false);

  if (!url || broken) {
    return (
      <span
        title={tr("shipping.noImage")}
        className="flex shrink-0 items-center justify-center rounded-lg bg-[#F1F5F9] text-[13px] font-bold text-[#94A3B8]"
        style={{ width: size, height: size }}
      >
        {(name || "?").slice(0, 1).toUpperCase()}
      </span>
    );
  }
  const items: GalleryItem[] = gallery?.length ? gallery : [{ url, name, variation: caption }];
  return (
    <>
      <button
        type="button"
        title={tr("shipping.imageZoom")}
        onClick={(e) => {
          e.stopPropagation(); // the row opens on click; the image only zooms
          setOpen(true);
        }}
        className="group relative shrink-0 overflow-hidden rounded-lg border border-[#E2E8F0] bg-white transition hover:border-[#007AFF] hover:shadow-md focus:outline-none focus-visible:ring-2 focus-visible:ring-[#007AFF]"
        style={{ width: size, height: size }}
      >
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src={url}
          alt={name}
          width={size}
          height={size}
          loading="lazy"
          referrerPolicy="no-referrer"
          onError={() => setBroken(true)}
          className="h-full w-full object-cover transition group-hover:scale-105"
        />
        <span className="absolute inset-0 flex items-center justify-center bg-black/0 text-white opacity-0 transition group-hover:bg-black/25 group-hover:opacity-100">
          <ZoomIn className="h-4 w-4" />
        </span>
      </button>
      {open && <ImageLightbox items={items} start={gallery?.length ? galleryIndex : 0} onClose={() => setOpen(false)} />}
    </>
  );
}

/** The order's product images for the viewer, in line order (with an image only). */
export function orderGallery(
  items: OrderItem[],
  orderSn?: string,
): { gallery: GalleryItem[]; indexOf: (i: number) => number } {
  const gallery: GalleryItem[] = [];
  const at = new Map<number, number>();
  items.forEach((it, i) => {
    if (!it.imageUrl) return;
    at.set(i, gallery.length);
    gallery.push({
      url: it.imageUrl,
      name: it.productName,
      variation: it.variationName || undefined,
      sku: it.sku || it.externalSku || undefined,
      qty: it.quantity,
      price: it.dealPrice || undefined,
      orderSn,
    });
  });
  return { gallery, indexOf: (i) => at.get(i) ?? 0 };
}

export function formatShipBy(raw?: string, locale: string = "id"): string {
  if (!raw) return "";
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) return "";
  return new Intl.DateTimeFormat(locale === "en" ? "en-GB" : "id-ID", {
    day: "2-digit",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
    timeZone: "Asia/Jakarta",
  }).format(d);
}

/** Order status in the viewer's language (falls back to the code). */
export function orderStatusLabel(status: string, tr: (k: string) => string): string {
  return ["UNPAID", "READY_TO_SHIP", "PROCESSED", "SHIPPED", "COMPLETED", "CANCELLED", "TO_RETURN"].includes(status)
    ? tr(`shipping.status_${status}`)
    : status;
}


export function OrderItemsSection({ order }: { order: OrderDetail }) {
  const { tr } = useLocale();
  const items = order.items ?? [];
  const { gallery, indexOf } = orderGallery(items, order.externalOrderSn);
  if (items.length === 0) return null;
  const qty = items.reduce((n, it) => n + it.quantity, 0);
  const total = items.reduce((n, it) => n + it.dealPrice * it.quantity, 0);
  return (
    <div>
      <p className="mb-2 text-[12px] font-bold uppercase text-[#475569]">{tr("shipping.itemsTitle")}</p>
      <div className="overflow-hidden rounded-xl border border-[#E2E8F0]">
        <table className="w-full text-[12px]">
          <thead className="bg-[#F8FAFC] text-left text-[11px] text-[#64748B]">
            <tr>
              <th className="px-2.5 py-2 sm:px-3">{tr("shipping.colProducts")}</th>
              <th className="px-1.5 py-2 text-right sm:px-2">{tr("shipping.colQtyShort")}</th>
              <th className="hidden px-2 py-2 text-right sm:table-cell">{tr("shipping.colPrice")}</th>
              <th className="px-2.5 py-2 text-right sm:px-3">{tr("shipping.colSubtotal")}</th>
            </tr>
          </thead>
          <tbody>
            {items.map((it, i) => (
              <tr key={`${it.sku}-${i}`} className="border-t border-[#F1F5F9] align-top">
                <td className="px-2.5 py-2 sm:px-3">
                  <div className="flex items-start gap-2 sm:gap-2.5">
                    <ProductThumb
                      url={it.imageUrl}
                      name={it.productName}
                      caption={[it.variationName, it.sku].filter(Boolean).join(" · ")}
                      size={56}
                      gallery={gallery}
                      galleryIndex={indexOf(i)}
                    />
                    <div className="min-w-0">
                      <p className="font-semibold text-[#0F172A]">{it.productName || "—"}</p>
                      {it.variationName && <p className="text-[11px] text-[#475569]">{it.variationName}</p>}
                      <p className="font-mono text-[10.5px] text-[#64748B]">
                        {it.sku || "—"}
                        {it.externalSku && it.externalSku !== it.sku ? ` · ${it.externalSku}` : ""}
                      </p>
                      {order.canonicalStatus === "READY_TO_SHIP" && (
                        <div className="mt-1">
                          <StockLeftChip item={it} />
                        </div>
                      )}
                      <p className="mt-0.5 text-[11px] text-[#475569] sm:hidden">
                        {formatIDR(it.dealPrice)}
                        {it.originalPrice > it.dealPrice && (
                          <span className="ml-1 text-[#94A3B8] line-through">{formatIDR(it.originalPrice)}</span>
                        )}
                      </p>
                    </div>
                  </div>
                </td>
                <td className="px-1.5 py-2 text-right font-bold text-[#007AFF] sm:px-2">×{it.quantity}</td>
                <td className="hidden px-2 py-2 text-right sm:table-cell">
                  {formatIDR(it.dealPrice)}
                  {it.originalPrice > it.dealPrice && (
                    <p className="text-[10.5px] text-[#94A3B8] line-through">{formatIDR(it.originalPrice)}</p>
                  )}
                </td>
                <td className="px-2.5 py-2 text-right font-semibold whitespace-nowrap text-[#0F172A] sm:px-3">
                  {formatIDR(it.dealPrice * it.quantity)}
                </td>
              </tr>
            ))}
          </tbody>
          <tfoot className="border-t border-[#E2E8F0] bg-[#F8FAFC] text-[12px] font-bold">
            <tr>
              <td className="px-3 py-2">{tr("shipping.itemsTotal", { qty })}</td>
              <td colSpan={3} className="px-3 py-2 text-right">
                {formatIDR(total)}
              </td>
            </tr>
          </tfoot>
        </table>
      </div>
    </div>
  );
}

export function OrderShippingSection({ order }: { order: OrderDetail }) {
  const { tr, locale } = useLocale();
  const info = logisticsInfo(order.logisticsStatus, tr);
  const shipBy = formatShipBy(order.shipBy, locale);
  const rows: [string, React.ReactNode][] = [
    [tr("shipping.carrier"), order.carrier || "—"],
    [tr("shipping.trackingPackage"), <span key="p" className="font-mono">{order.packageNumber || "—"}</span>],
    [tr("shipping.logisticsStatus"), info ? <span key="l" className={cn("rounded px-1.5 py-0.5 text-[11px] font-bold", info.className)}>{info.label}</span> : "—"],
    [tr("shipping.shipBy"), shipBy || "—"],
    [tr("shipping.destination"), [order.destinationCity, order.destinationZone].filter((v) => v && v !== "—" && v !== "ID").join(", ") || "—"],
    [tr("shipping.warehouse"), order.warehouseCode || "—"],
  ];
  return (
    <div>
      <p className="mb-2 text-[12px] font-bold uppercase text-[#475569]">{tr("shipping.shippingTitle")}</p>
      <dl className="grid grid-cols-2 gap-x-4 gap-y-2 rounded-xl border border-[#E2E8F0] p-3 text-[12px]">
        {rows.map(([k, v]) => (
          <div key={k}>
            <dt className="text-[11px] text-[#64748B]">{k}</dt>
            <dd className="font-semibold text-[#0F172A]">{v}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

/**
 * The ship-by deadline, red so it stands out; solid red once it has passed.
 */
// Shopee's instant / same-day services ("Instant", "Instan", "Same Day", "Sameday", GoSend,
// GrabExpress, "2 Jam", "Kilat"). Shopee sends no flag for them; the service name tells.
const INSTANT_SHIPPING = /\b(instan|instant|same\s?-?day|sameday|kilat|gosend|go-send|grab\s?express|\d+\s?jam)\b/i;

/** Whether the order goes out by an instant or same-day courier (to hand over first). */
export function isInstantShipping(carrier?: string): boolean {
  return !!carrier && INSTANT_SHIPPING.test(carrier);
}

/** "⚡ Kilat" mark of an instant or same-day shipment. */
export function InstantShippingBadge({ carrier, className }: { carrier?: string; className?: string }) {
  const { tr } = useLocale();
  if (!isInstantShipping(carrier)) return null;
  return (
    <span
      title={tr("shipping.instantHint", { carrier: carrier ?? "" })}
      className={cn(
        "inline-flex shrink-0 items-center gap-0.5 rounded-md bg-[#F97316] px-1.5 py-0.5 text-[10.5px] leading-tight font-extrabold text-white uppercase shadow-xs",
        className,
      )}
    >
      <Zap className="h-3 w-3 fill-current" />
      {tr("shipping.instant")}
    </span>
  );
}

export function ShipByBadge({ shipBy }: { shipBy?: string }) {
  const { tr, locale } = useLocale();
  const label = formatShipBy(shipBy, locale);
  if (!label || !shipBy) return null;
  const overdue = new Date(shipBy).getTime() < Date.now();
  return (
    <span
      className={cn(
        "inline-flex max-w-full items-start gap-1 rounded-md border bg-transparent px-1.5 py-0.5 text-[11px] leading-tight font-bold text-[#DC2626]",
        overdue ? "border-2 border-[#DC2626]" : "border-[#DC2626]",
      )}
    >
      <Clock className="mt-px h-3 w-3 shrink-0" />
      {overdue ? tr("shipping.shipByLate") : tr("shipping.shipBy")}: {label}
    </span>
  );
}

export type OrderProfit = {
  income: number | null; // marketplace payout after fees (escrow)
  hpp: number; // cost of the lines with a known HPP
  missingCost: boolean; // a line has no HPP
  revenue: number; // sum of deal price × qty
  profit: number | null; // income − hpp, when both are known
  margin: number | null; // profit / revenue
};

/** Profit of an order: marketplace income after fees minus HPP. */
export function orderProfit(o: { estimatedIncome: number | null; items?: OrderItem[] }): OrderProfit {
  const items = o.items ?? [];
  const hpp = items.reduce((n, it) => n + (it.unitCost ?? 0) * it.quantity, 0);
  const revenue = items.reduce((n, it) => n + it.dealPrice * it.quantity, 0);
  const missingCost = items.length === 0 || items.some((it) => !it.unitCost || it.unitCost <= 0);
  const income = o.estimatedIncome;
  const profit = income != null && !missingCost ? income - hpp : null;
  const margin = profit != null && revenue > 0 ? profit / revenue : null;
  return { income, hpp, missingCost, revenue, profit, margin };
}

/** Profit figure with margin, income and HPP; explains what is missing. */
export function ProfitBlock({
  order,
  compact = false,
}: {
  order: { estimatedIncome: number | null; incomeStatus?: string; items?: OrderItem[] };
  compact?: boolean;
}) {
  const { tr, locale } = useLocale();
  const p = orderProfit(order);
  const pct =
    p.margin != null ? `${(p.margin * 100).toLocaleString(locale === "en" ? "en-GB" : "id-ID", { maximumFractionDigits: 1 })}%` : "";
  return (
    <div
      className="flex min-w-0 flex-col items-start gap-0.5"
      title={`${tr("shipping.profitHint")}${!p.missingCost ? `\n${tr("shipping.profitHppHint", { amount: formatIDR(p.hpp) })}` : ""}`}
    >
      {p.profit != null ? (
        <p className={cn("text-[13.5px] font-extrabold", p.profit >= 0 ? "text-[#059669]" : "text-[#DC2626]")}>
          {p.profit < 0 ? "−" : ""}
          {formatIDR(Math.abs(p.profit))}
        </p>
      ) : (
        <p className="text-[13px] font-bold text-[#94A3B8]">—</p>
      )}
      {pct && (
        <span
          className={cn(
            "rounded px-1.5 py-px text-[10.5px] font-bold",
            (p.margin ?? 0) >= 0 ? "bg-[#DCFCE7] text-[#166534]" : "bg-[#FEE2E2] text-[#991B1B]",
          )}
        >
          {tr("shipping.profitMargin", { pct })}
        </span>
      )}
      {p.income == null ? (
        <span className="text-[10.5px] font-semibold text-[#B45309]">{tr("shipping.profitNoIncome")}</span>
      ) : p.missingCost ? (
        <span className="text-[10.5px] font-semibold text-[#B45309]">{tr("shipping.profitNoCost")}</span>
      ) : null}
      {!compact && p.income != null && (
        <p className="text-[10.5px] leading-tight text-[#64748B]">
          {tr("shipping.profitIncome")} {formatIDR(p.income)}
          {order.incomeStatus === "ESTIMATED" ? ` (${tr("shipping.profitEstimate")})` : ""}
          {!p.missingCost && (
            <>
              <br />
              {tr("shipping.profitHpp")} {formatIDR(p.hpp)}
            </>
          )}
        </p>
      )}
    </div>
  );
}

// Common Shopee cancellation reasons in Indonesian; others are shown as sent.
const CANCEL_REASON_ID: Record<string, string> = {
  "unpaid order": "Pesanan tidak dibayar",
  "others / change of mind": "Lainnya / berubah pikiran",
  "modify existing order (colour, size, address, voucher, etc.)": "Ingin mengubah pesanan (warna, ukuran, alamat, voucher, dll.)",
  "out of stock": "Stok habis",
  "need to change delivery address": "Perlu mengubah alamat pengiriman",
  "failed delivery": "Pengiriman gagal",
  "seller did not ship": "Penjual tidak mengirim",
  "need to modify order": "Perlu mengubah pesanan",
  others: "Lainnya",
  other: "Lainnya",
  "need to input / change voucher code": "Perlu memasukkan / mengganti kode voucher",
  "don't want to buy anymore": "Tidak ingin membeli lagi",
  "seller is not responsive to my inquiries": "Penjual tidak merespons pertanyaan",
  "payment procedure too troublesome": "Proses pembayaran terlalu rumit",
  "found cheaper elsewhere": "Menemukan harga lebih murah di tempat lain",
};

export function cancelReasonText(reason: string | undefined, locale: string): string {
  const r = (reason ?? "").trim();
  if (!r || locale === "en") return r;
  return CANCEL_REASON_ID[r.toLowerCase()] ?? r;
}

/** Why and by whom an order was cancelled. */
export function CancelReason({ reason, by }: { reason?: string; by?: string }) {
  const { tr, locale } = useLocale();
  const text = cancelReasonText(reason, locale);
  const who = (by ?? "").toLowerCase();
  if (!text && !who) return null;
  const whoLabel = ["buyer", "seller", "system"].includes(who) ? tr(`shipping.cancelBy_${who}`) : by;
  return (
    <div className="min-w-0 space-y-0.5">
      {whoLabel && (
        <span
          className={cn(
            "inline-block rounded px-1.5 py-px text-[10px] font-bold uppercase",
            who === "seller" ? "bg-[#FEE2E2] text-[#991B1B]" : who === "buyer" ? "bg-[#E0E7FF] text-[#3730A3]" : "bg-[#F1F5F9] text-[#475569]",
          )}
        >
          {whoLabel}
        </span>
      )}
      {text && <p className="text-[11.5px] leading-snug text-[#475569]">{text}</p>}
    </div>
  );
}

/**
 * The variant's stock left and where it stands against its Demand policy:
 * out or short of the order (red), below safety stock (critical, orange),
 * at or below the reorder point (reorder, amber) or safe (green). Without a
 * reorder point (no Demand forecast yet) only the count is shown.
 */
export function StockLeftChip({ item }: { item: OrderItem }) {
  const { tr, locale } = useLocale();
  const stock = item.stockLeft;
  if (stock == null) return null;
  const qty = item.quantity;
  const rop = item.reorderPoint;
  const safety = item.safetyStock;
  const rate = item.dailyDemand ?? 0;
  const cover = rate > 0 ? Math.floor(Math.max(0, stock) / rate) : null;
  const fmt = (n: number) => n.toLocaleString(locale === "en" ? "en-GB" : "id-ID", { maximumFractionDigits: 1 });

  let tone: "red" | "orange" | "amber" | "green" | "grey";
  let label: string;
  if (stock <= 0) {
    tone = "red";
    label = tr("shipping.stockOut");
  } else if (stock < qty) {
    tone = "red";
    label = tr("shipping.stockShortShort");
  } else if (safety != null && safety > 0 && stock <= safety) {
    tone = "orange";
    label = tr("shipping.stockCritical");
  } else if (rop != null && stock <= rop) {
    tone = "amber";
    label = tr("shipping.stockReorder");
  } else if (rop != null) {
    tone = "green";
    label = tr("shipping.stockSafe");
  } else {
    tone = "grey";
    label = "";
  }
  const tip = [
    tr("shipping.stockTipLeft", { count: stock }),
    rop != null ? tr("shipping.stockTipRop", { count: rop }) : tr("shipping.stockTipNoRop"),
    safety != null && safety > 0 ? tr("shipping.stockTipSafety", { count: safety }) : "",
    rate > 0 ? tr("shipping.stockTipDemand", { rate: fmt(rate) }) : "",
    cover != null ? tr("shipping.stockTipCover", { days: cover }) : "",
    rop != null && item.leadTimeDays ? tr("shipping.stockTipLead", { days: item.leadTimeDays }) : "",
  ]
    .filter(Boolean)
    .join("\n");
  const tones = {
    red: "bg-[#FEE2E2] text-[#B91C1C]",
    orange: "bg-[#FFEDD5] text-[#C2410C]",
    amber: "bg-[#FEF3C7] text-[#92400E]",
    green: "bg-[#ECFDF5] text-[#047857]",
    grey: "bg-[#F1F5F9] text-[#475569]",
  };
  const dot = { red: "bg-[#DC2626]", orange: "bg-[#EA580C]", amber: "bg-[#D97706]", green: "bg-[#059669]", grey: "bg-[#94A3B8]" };
  return (
    <span
      title={tip}
      className={cn("inline-flex max-w-full items-start gap-1 rounded px-1.5 py-px text-[10.5px] leading-snug font-bold", tones[tone])}
    >
      <span className={cn("mt-[5px] h-1.5 w-1.5 shrink-0 rounded-full", dot[tone])} />
      <span>
        {tr("shipping.stockLeftShort", { count: Math.max(0, stock) })}
        {label ? ` · ${label}` : ""}
        {cover != null && stock > 0 ? ` · ${tr("shipping.stockCoverDays", { days: cover })}` : ""}
      </span>
    </span>
  );
}
