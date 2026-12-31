"use client";

import { ChevronLeft, ChevronRight, PackagePlus, Plus, ShoppingCart, X } from "lucide-react";
import { useEffect, useState, type ReactNode } from "react";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

/** Clamps paging over a client-side list and returns to page 1 whenever `resetKey` changes. */
export function usePaged<T>(items: T[], pageSize: number, resetKey: string) {
  const [page, setPage] = useState(1);
  useEffect(() => setPage(1), [resetKey]);
  const pages = Math.max(1, Math.ceil(items.length / pageSize));
  const safePage = Math.min(page, pages);
  const start = (safePage - 1) * pageSize;
  return {
    page: safePage,
    pages,
    setPage,
    from: items.length === 0 ? 0 : start + 1,
    to: Math.min(start + pageSize, items.length),
    total: items.length,
    slice: items.slice(start, start + pageSize),
  };
}

export function PosCatalogPager({
  page,
  pages,
  from,
  to,
  total,
  onPage,
}: {
  page: number;
  pages: number;
  from: number;
  to: number;
  total: number;
  onPage: (page: number) => void;
}) {
  const { tr } = useLocale();
  if (total === 0) return null;
  const btn =
    "inline-flex h-8 w-8 items-center justify-center rounded-lg border border-[#DCE3EE] bg-white text-[#475569] transition hover:bg-[#F8FAFC] disabled:opacity-40";
  return (
    <div className="mt-3 flex items-center justify-between gap-2 text-[12px] text-[#64748B]">
      <span className="tabular-nums">
        {tr("commerce.posPageRange", { from: formatNumber(from), to: formatNumber(to), total: formatNumber(total) })}
      </span>
      {pages > 1 && (
        <div className="flex items-center gap-1.5">
          <button type="button" className={btn} disabled={page <= 1} onClick={() => onPage(page - 1)} aria-label={tr("commerce.posPrevPage")}>
            <ChevronLeft className="h-4 w-4" />
          </button>
          <span className="min-w-[72px] text-center font-semibold text-[#0F172A] tabular-nums">
            {tr("commerce.posPageOf", { page, pages })}
          </span>
          <button type="button" className={btn} disabled={page >= pages} onClick={() => onPage(page + 1)} aria-label={tr("commerce.posNextPage")}>
            <ChevronRight className="h-4 w-4" />
          </button>
        </div>
      )}
    </div>
  );
}

/** One compact catalog row for phones: thumbnail, name, price, stock and an add/qty chip. */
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
  inCartQty?: number;
  onAdd: () => void;
}) {
  const { tr } = useLocale();
  return (
    <button
      type="button"
      onClick={onAdd}
      className={cn(
        "flex w-full items-center gap-3 py-2.5 text-left active:bg-[#FFF7ED]",
        inCartQty ? "bg-[#FFF7ED]/60" : "",
      )}
    >
      {imageUrl ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img src={imageUrl} alt={name} loading="lazy" className="h-11 w-11 shrink-0 rounded-lg border border-[#E2E8F0] bg-white object-cover" />
      ) : (
        <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] text-[#94A3B8]">
          <PackagePlus className="h-4 w-4" />
        </span>
      )}
      <div className="min-w-0 flex-1">
        <p className="truncate text-[13px] font-semibold text-[#0F172A]">{name}</p>
        <p className="truncate text-[11px] text-[#64748B]">
          {variant ? `${variant} · ` : ""}
          <span className={stock > 0 ? "text-[#059669]" : "text-[#DC2626]"}>
            {tr("commerce.posStock")} {formatNumber(stock)}
          </span>
          <span className="font-mono text-[#94A3B8]"> · {sku}</span>
        </p>
      </div>
      <div className="flex shrink-0 items-center gap-2">
        <span className="font-mono text-[12.5px] font-bold text-[#0F172A] tabular-nums">
          {price > 0 ? formatIDR(price) : "–"}
        </span>
        <span
          className={cn(
            "inline-flex h-7 min-w-7 items-center justify-center rounded-full px-1.5 text-[11.5px] font-bold",
            inCartQty ? "bg-[#EA580C] text-white" : "border border-[#FDBA74] text-[#EA580C]",
          )}
        >
          {inCartQty ? `${inCartQty}×` : <Plus className="h-3.5 w-3.5" />}
        </span>
      </div>
    </button>
  );
}

/** Fixed bar above the phone bottom nav: item count, total, and a button that opens the checkout sheet. */
export function PosMobileCheckoutBar({ units, total, onOpen }: { units: number; total: number; onOpen: () => void }) {
  const { tr } = useLocale();
  const empty = units === 0;
  return (
    <div className="fixed inset-x-3 bottom-[calc(76px+env(safe-area-inset-bottom))] z-40 md:hidden">
      <button
        type="button"
        onClick={onOpen}
        className={cn(
          "flex h-12 w-full items-center gap-3 rounded-2xl px-4 text-left shadow-[0_8px_24px_rgba(15,23,42,0.18)] transition active:scale-[0.99]",
          empty ? "bg-white text-[#64748B] ring-1 ring-[#E2E8F0]" : "bg-[#0F172A] text-white",
        )}
      >
        <span className="relative">
          <ShoppingCart className="h-5 w-5" />
          {!empty && (
            <span className="absolute -top-1.5 -right-2 rounded-full bg-[#EA580C] px-1 text-[10px] leading-4 font-bold text-white">
              {units}
            </span>
          )}
        </span>
        <span className="flex-1 truncate text-[13px] font-semibold">
          {empty ? tr("commerce.posMEmptyBar") : tr("commerce.posMCartBar", { count: formatNumber(units) })}
        </span>
        {!empty && <span className="font-mono text-[14px] font-extrabold tabular-nums">{formatIDR(total)}</span>}
        {!empty && (
          <span className="rounded-xl bg-[#EA580C] px-3 py-1.5 text-[12.5px] font-bold text-white">{tr("commerce.posMPay")}</span>
        )}
      </button>
    </div>
  );
}

/**
 * On phones the checkout panel lives in a bottom sheet; from md up the children render in place unchanged.
 */
export function PosCheckoutSheet({ open, onClose, children }: { open: boolean; onClose: () => void; children: ReactNode }) {
  const { tr } = useLocale();
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  return (
    <div
      className={cn(
        "max-md:fixed max-md:inset-0 max-md:z-[120] max-md:flex max-md:flex-col max-md:justify-end max-md:bg-slate-950/45",
        !open && "max-md:hidden",
      )}
      role={open ? "dialog" : undefined}
      aria-modal={open ? true : undefined}
    >
      <div className="max-md:flex-1" onClick={onClose} aria-hidden="true" />
      <div className="max-md:flex max-md:max-h-[90dvh] max-md:flex-col max-md:rounded-t-[20px] max-md:bg-white">
        <div className="flex items-center justify-between border-b border-[#EEF2F7] px-4 py-3 md:hidden">
          <span className="text-[15px] font-bold text-[#0F172A]">{tr("commerce.posMCheckoutTitle")}</span>
          <button
            type="button"
            onClick={onClose}
            aria-label={tr("commerce.posMClose")}
            className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-[#F1F5F9] text-[#475569]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
        <div className="max-md:overflow-y-auto max-md:overscroll-contain max-md:pb-[env(safe-area-inset-bottom)]">{children}</div>
      </div>
    </div>
  );
}
