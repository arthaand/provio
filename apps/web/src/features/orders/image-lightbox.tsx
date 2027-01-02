"use client";

import { ChevronLeft, ChevronRight, Hash, Receipt, X, ZoomIn, ZoomOut } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

export type GalleryItem = {
  url: string;
  name: string;
  variation?: string;
  sku?: string;
  qty?: number;
  price?: number;
  orderSn?: string;
};

/**
 * Product image viewer as a centred card (not full screen): the order number,
 * a large image (click to zoom), the product's variation, SKU, quantity and
 * price as distinct chips, and the order's other products. Closes with the
 * ✕ button, the Close button, Esc, or a click outside the card.
 */
export function ImageLightbox({
  items,
  start,
  onClose,
  overlayClassName,
}: {
  items: GalleryItem[];
  start: number;
  onClose: () => void;
  /** Extra classes for the backdrop, e.g. a higher z-index when opened from another dialog. */
  overlayClassName?: string;
}) {
  const { tr } = useLocale();
  const [index, setIndex] = useState(Math.min(Math.max(start, 0), items.length - 1));
  const [zoom, setZoom] = useState(false);
  const touchX = useRef<number | null>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const item = items[index];
  const many = items.length > 1;

  const go = useCallback(
    (delta: number) => {
      setZoom(false);
      setIndex((i) => (i + delta + items.length) % items.length);
    },
    [items.length],
  );

  useEffect(() => {
    closeRef.current?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
      else if (e.key === "ArrowRight" && many) go(1);
      else if (e.key === "ArrowLeft" && many) go(-1);
    };
    window.addEventListener("keydown", onKey);
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      window.removeEventListener("keydown", onKey);
      document.body.style.overflow = prevOverflow;
    };
  }, [go, many, onClose]);

  if (!item) return null;
  const orderSn = item.orderSn ?? items[0]?.orderSn;

  return createPortal(
    <div
      role="dialog"
      aria-modal="true"
      aria-label={item.name}
      onClick={(e) => {
        e.stopPropagation();
        onClose();
      }}
      className={cn(
        "fixed inset-0 z-[100] flex items-center justify-center bg-[#0F172A]/55 p-3 backdrop-blur-[2px] sm:p-6",
        overlayClassName,
      )}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="flex max-h-[92vh] w-full max-w-[680px] flex-col overflow-hidden rounded-2xl bg-white shadow-[0_24px_70px_-15px_rgba(15,23,42,0.55)]"
      >
        {/* Header: order number, position, close */}
        <div className="flex items-center justify-between gap-3 border-b border-[#E2E8F0] px-4 py-2.5">
          <div className="flex min-w-0 items-center gap-2">
            {orderSn && (
              <span className="inline-flex min-w-0 items-center gap-1.5 rounded-lg bg-[#F1F5F9] px-2.5 py-1 text-[12px] text-[#475569]">
                <Receipt className="h-3.5 w-3.5 shrink-0 text-[#007AFF]" />
                <span className="hidden sm:inline">{tr("shipping.orderNo")}</span>
                <strong className="truncate font-mono text-[12.5px] text-[#0F172A]">{orderSn}</strong>
              </span>
            )}
            {many && (
              <span className="shrink-0 rounded-full bg-[#E0EDFF] px-2 py-0.5 text-[11.5px] font-bold text-[#007AFF] tabular-nums">
                {index + 1}/{items.length}
              </span>
            )}
          </div>
          <div className="flex shrink-0 items-center gap-1.5">
            <button
              type="button"
              onClick={() => setZoom((z) => !z)}
              aria-label={zoom ? "Zoom out" : "Zoom in"}
              className="inline-flex h-9 w-9 items-center justify-center rounded-full text-[#475569] hover:bg-[#F1F5F9]"
            >
              {zoom ? <ZoomOut className="h-4 w-4" /> : <ZoomIn className="h-4 w-4" />}
            </button>
            <button
              ref={closeRef}
              type="button"
              onClick={onClose}
              aria-label={tr("shipping.imageClose")}
              title={`${tr("shipping.imageClose")} (Esc)`}
              className="inline-flex h-10 w-10 items-center justify-center rounded-full bg-[#F1F5F9] text-[#0F172A] transition hover:bg-[#FEE2E2] hover:text-[#B91C1C] focus:outline-none focus-visible:ring-2 focus-visible:ring-[#007AFF]"
            >
              <X className="h-5 w-5" />
            </button>
          </div>
        </div>

        {/* Image */}
        <div
          className="relative flex min-h-0 flex-1 items-center justify-center bg-[#F8FAFC]"
          onTouchStart={(e) => (touchX.current = e.touches[0]?.clientX ?? null)}
          onTouchEnd={(e) => {
            const s = touchX.current;
            const end = e.changedTouches[0]?.clientX;
            touchX.current = null;
            if (s != null && end != null && Math.abs(end - s) > 50 && many) go(end < s ? 1 : -1);
          }}
        >
          <div
            onClick={() => setZoom((z) => !z)}
            className={cn("h-[min(52vh,460px)] w-full overflow-hidden", zoom ? "cursor-zoom-out overflow-auto" : "cursor-zoom-in")}
          >
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img
              key={item.url}
              src={item.url}
              alt={item.name}
              referrerPolicy="no-referrer"
              className={cn(
                "h-full w-full object-contain p-3 transition-transform duration-200",
                zoom && "origin-center scale-[1.9]",
              )}
            />
          </div>
          {many && (
            <>
              <button
                type="button"
                onClick={() => go(-1)}
                aria-label="Previous"
                className="absolute left-2 inline-flex h-10 w-10 items-center justify-center rounded-full bg-white/95 text-[#0F172A] shadow-md ring-1 ring-black/5 hover:bg-white"
              >
                <ChevronLeft className="h-5 w-5" />
              </button>
              <button
                type="button"
                onClick={() => go(1)}
                aria-label="Next"
                className="absolute right-2 inline-flex h-10 w-10 items-center justify-center rounded-full bg-white/95 text-[#0F172A] shadow-md ring-1 ring-black/5 hover:bg-white"
              >
                <ChevronRight className="h-5 w-5" />
              </button>
            </>
          )}
        </div>

        {/* Product details */}
        <div className="space-y-2.5 border-t border-[#E2E8F0] px-4 py-3">
          <p className="text-[15px] leading-snug font-bold text-[#0F172A]">{item.name}</p>
          <div className="flex flex-wrap items-center gap-1.5 text-[12px]">
            {item.variation && (
              <span className="rounded-md bg-[#EDE9FE] px-2 py-0.5 font-semibold text-[#5B21B6]">{item.variation}</span>
            )}
            {item.sku && (
              <span className="inline-flex items-center gap-1 rounded-md bg-[#F1F5F9] px-2 py-0.5 font-mono font-semibold text-[#334155]">
                <Hash className="h-3 w-3 text-[#94A3B8]" />
                {item.sku}
              </span>
            )}
            {item.qty != null && (
              <span className="rounded-md bg-[#E0EDFF] px-2 py-0.5 font-bold text-[#007AFF]">×{item.qty}</span>
            )}
            {item.price ? (
              <span className="rounded-md bg-[#DCFCE7] px-2 py-0.5 font-bold text-[#166534]">{formatIDR(item.price)}</span>
            ) : null}
          </div>

          {many && (
            <div className="flex gap-2 overflow-x-auto pt-0.5 pb-0.5 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
              {items.map((it, i) => (
                <button
                  key={`${it.url}-${i}`}
                  type="button"
                  onClick={() => {
                    setZoom(false);
                    setIndex(i);
                  }}
                  aria-label={it.name}
                  className={cn(
                    "h-12 w-12 shrink-0 overflow-hidden rounded-lg border-2 bg-white transition",
                    i === index ? "border-[#007AFF]" : "border-transparent opacity-60 hover:opacity-100",
                  )}
                >
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img src={it.url} alt="" referrerPolicy="no-referrer" className="h-full w-full object-cover" />
                </button>
              ))}
            </div>
          )}

          <button
            type="button"
            onClick={onClose}
            className="w-full rounded-xl border border-[#E2E8F0] bg-white py-2 text-[13px] font-semibold text-[#334155] hover:bg-[#F8FAFC] sm:hidden"
          >
            {tr("shipping.imageClose")}
          </button>
        </div>
      </div>
    </div>,
    document.body,
  );
}
