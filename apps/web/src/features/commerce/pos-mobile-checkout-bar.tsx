"use client";

import { ChevronRight, PackagePlus, Plus, ShoppingCart, X } from "lucide-react";
import { useEffect, type ReactNode } from "react";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

/**
 * Phone-only (< md) pieces of the Mini POS. On wider screens the page keeps its two-column layout;
 * on phones the cart becomes a bar above the bottom nav that opens the checkout as a sheet.
 */

/** Offset that keeps fixed POS UI clear of the app shell's mobile bottom nav (58px + safe area). */
const ABOVE_BOTTOM_NAV = "bottom-[calc(66px+env(safe-area-inset-bottom))]";

export function PosMobileItemRow({
  name,
  variant,
  sku,
  price,
  stock,
  imageUrl,
  inCartQty,
  onAdd,
}: {
  name: string;
  variant?: string;
  sku: string;
  price: number;
  stock: number;
  imageUrl?: string;
  inCartQty: number;
  onAdd: () => void;
}) {
  const { tr } = useLocale();
  return (
    <button
      type="button"
      onClick={onAdd}
      className={cn(
        "flex w-full items-center gap-3 px-1 py-2.5 text-left transition active:bg-[#FFF7ED]",
        inCartQty > 0 && "bg-[#FFF7ED]/60",
      )}
    >
      {imageUrl ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img
          src={imageUrl}
          alt={name}
          loading="lazy"
          className="h-11 w-11 shrink-0 rounded-lg border border-[#E2E8F0] bg-white object-cover"
        />
      ) : (
        <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-lg bg-[#F1F5F9] text-[#94A3B8]">
          <PackagePlus className="h-4 w-4" />
        </span>
      )}
      <div className="min-w-0 flex-1">
        <p className="truncate text-[13px] font-semibold text-[#0F172A]">{name}</p>
        <p className="truncate text-[11px] text-[#64748B]">
          {variant ? `${variant} · ` : ""}
          <span className={stock > 0 ? "" : "font-semibold text-[#DC2626]"}>
            {tr("commerce.posStock")} {formatNumber(stock)}
          </span>
          <span className="text-[#CBD5E1]"> · </span>
          <span className="font-mono">{sku}</span>
        </p>
      </div>
      <div className="flex shrink-0 items-center gap-2">
        <span className="font-mono text-[12.5px] font-bold text-[#0F172A] tabular-nums">
          {price > 0 ? formatIDR(price) : "—"}
        </span>
        <span
          className={cn(
            "flex h-7 min-w-7 items-center justify-center rounded-full px-1.5 text-[11px] font-bold",
            inCartQty > 0 ? "bg-[#EA580C] text-white" : "bg-[#FFF7ED] text-[#EA580C]",
          )}
        >
          {inCartQty > 0 ? inCartQty : <Plus className="h-3.5 w-3.5" />}
        </span>
      </div>
    </button>
  );
}

export function PosMobileCheckoutBar({
  units,
  total,
  onOpen,
}: {
  units: number;
  total: number;
  onOpen: () => void;
}) {
  const { tr } = useLocale();
  const empty = units === 0;
  return (
    <div className={cn("fixed inset-x-3 z-40 md:hidden", ABOVE_BOTTOM_NAV)}>
      <button
        type="button"
        onClick={onOpen}
        disabled={empty}
        className="flex h-12 w-full items-center gap-3 rounded-2xl bg-[#0F172A] pr-2 pl-4 text-white shadow-[0_8px_24px_rgba(15,23,42,0.28)] transition active:scale-[0.99] disabled:bg-[#334155]"
      >
        <span className="relative">
          <ShoppingCart className="h-[18px] w-[18px]" />
          {!empty && (
            <span className="absolute -top-2 -right-2.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-[#EA580C] px-1 text-[9.5px] font-bold">
              {units}
            </span>
          )}
        </span>
        <span className="min-w-0 flex-1 text-left">
          {empty ? (
            <span className="text-[12.5px] text-white/70">{tr("commerce.posMEmptyBar")}</span>
          ) : (
            <>
              <span className="block text-[10.5px] leading-tight text-white/60">
                {tr("commerce.posMCartBar", { count: formatNumber(units) })}
              </span>
              <span className="block font-mono text-[15px] leading-tight font-extrabold tabular-nums">
                {formatIDR(total)}
              </span>
            </>
          )}
        </span>
        <span
          className={cn(
            "inline-flex h-9 items-center gap-0.5 rounded-xl px-3.5 text-[13px] font-bold",
            empty ? "bg-white/10 text-white/50" : "bg-[#EA580C]",
          )}
        >
          {tr("commerce.posMPay")}
          <ChevronRight className="h-4 w-4" />
        </span>
      </button>
    </div>
  );
}

/**
 * Wraps the checkout panel. From md up it renders the panel in place; on phones it hides it until
 * `open`, then shows it as a bottom sheet over the page.
 */
export function PosMobileCheckoutSheet({
  open,
  onClose,
  className,
  children,
}: {
  open: boolean;
  onClose: () => void;
  className?: string;
  children: ReactNode;
}) {
  const { tr } = useLocale();

  useEffect(() => {
    if (!open) return;
    const isPhone = window.matchMedia("(max-width: 767.98px)").matches;
    if (!isPhone) return;
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => {
      document.body.style.overflow = prev;
      window.removeEventListener("keydown", onKey);
    };
  }, [open, onClose]);

  return (
    <div
      className={cn(
        className,
        open
          ? "max-md:fixed max-md:inset-0 max-md:z-[140] max-md:flex max-md:flex-col max-md:justify-end max-md:bg-slate-950/45"
          : "max-md:hidden",
      )}
      role={open ? "dialog" : undefined}
      aria-modal={open ? true : undefined}
      aria-label={open ? tr("commerce.posMCheckoutTitle") : undefined}
    >
      <button
        type="button"
        aria-label={tr("commerce.posMClose")}
        onClick={onClose}
        className="hidden max-md:block max-md:min-h-10 max-md:flex-1"
      />
      <div className="max-md:flex max-md:max-h-[90dvh] max-md:flex-col max-md:rounded-t-[20px] max-md:bg-white max-md:shadow-2xl">
        <div className="hidden items-center justify-between border-b border-[#F1F5F9] px-4 py-3 max-md:flex">
          <span className="text-[15px] font-bold text-[#0F172A]">{tr("commerce.posMCheckoutTitle")}</span>
          <button
            type="button"
            onClick={onClose}
            aria-label={tr("commerce.posMClose")}
            className="flex h-8 w-8 items-center justify-center rounded-full bg-[#F1F5F9] text-[#475569]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
        <div className="max-md:overflow-y-auto max-md:overscroll-contain max-md:pb-[max(1rem,env(safe-area-inset-bottom))]">
          {children}
        </div>
      </div>
    </div>
  );
}
