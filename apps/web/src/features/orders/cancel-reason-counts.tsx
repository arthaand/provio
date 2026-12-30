"use client";

import { Check, ChevronDown, ListFilter, X } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";
import { cancelReasonText } from "./order-details";

type CancelledOrder = { cancelReason?: string };

/** The reason an order counts under: its translated reason, or "no reason". */
export function cancelReasonKey(o: CancelledOrder, locale: string, none: string): string {
  return cancelReasonText(o.cancelReason, locale) || none;
}

/**
 * One compact button next to Export CSV: the reason picked (or all) and how many
 * reasons there are. It opens every reason with its count and share, most
 * frequent first; picking one narrows the table. On a phone the list opens as a
 * sheet from the bottom.
 */
export function CancelReasonCounts({
  orders,
  value,
  onChange,
}: {
  orders: CancelledOrder[];
  value: string | null;
  onChange: (reason: string | null) => void;
}) {
  const { tr, locale } = useLocale();
  const [open, setOpen] = useState(false);
  const boxRef = useRef<HTMLDivElement>(null);
  const none = tr("shipping.cancelNoReason");

  const counts = useMemo(() => {
    const m = new Map<string, number>();
    for (const o of orders) {
      const k = cancelReasonKey(o, locale, none);
      m.set(k, (m.get(k) ?? 0) + 1);
    }
    return [...m.entries()].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]));
  }, [orders, locale, none]);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (!boxRef.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    document.addEventListener("mousedown", onDown);
    window.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      window.removeEventListener("keydown", onKey);
    };
  }, [open]);

  if (counts.length === 0) return null;
  const total = orders.length;
  const activeCount = value ? (counts.find(([k]) => k === value)?.[1] ?? 0) : total;
  const pick = (reason: string | null) => {
    onChange(reason);
    setOpen(false);
  };

  const row = (reason: string | null, n: number) => {
    const on = value === reason;
    const pct = total > 0 ? Math.round((n / total) * 100) : 0;
    return (
      <button
        key={reason ?? "__all"}
        type="button"
        role="option"
        aria-selected={on}
        onClick={() => pick(on && reason ? null : reason)}
        className={cn(
          "flex w-full items-start gap-2.5 rounded-lg px-2.5 py-2 text-left transition",
          on ? "bg-[#FEF2F2]" : "hover:bg-[#F8FAFC]",
        )}
      >
        <span
          className={cn(
            "mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded-full border",
            on ? "border-[#DC2626] bg-[#DC2626] text-white" : "border-[#CBD5E1]",
          )}
        >
          {on && <Check className="h-3 w-3" />}
        </span>
        <span className="min-w-0 flex-1">
          <span className="flex items-start justify-between gap-2">
            <span className={cn("text-[12.5px] leading-snug", on ? "font-bold text-[#991B1B]" : "font-medium text-[#0F172A]")}>
              {reason ?? tr("shipping.cancelReasonAll")}
            </span>
            <span className="shrink-0 text-[12px] font-bold text-[#0F172A] tabular-nums">
              {formatNumber(n)}
              {reason && <span className="ml-1 font-medium text-[#94A3B8]">{pct}%</span>}
            </span>
          </span>
          {reason && (
            <span className="mt-1 block h-1 overflow-hidden rounded-full bg-[#F1F5F9]">
              <span className="block h-full rounded-full bg-[#F87171]" style={{ width: `${Math.max(pct, 2)}%` }} />
            </span>
          )}
        </span>
      </button>
    );
  };

  return (
    <div ref={boxRef} className="relative min-w-0">
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        aria-expanded={open}
        aria-haspopup="listbox"
        title={value ?? undefined}
        className={cn(
          "inline-flex h-8 max-w-full items-center gap-1.5 rounded-md border px-2.5 text-[12.5px] font-medium shadow-xs transition",
          value
            ? "border-[#FCA5A5] bg-[#FEF2F2] text-[#991B1B]"
            : "border-black/[0.1] bg-white text-[#1D1D1F] hover:bg-black/[0.03]",
        )}
      >
        <ListFilter className="h-3.5 w-3.5 shrink-0 opacity-70" />
        <span className="shrink-0">{tr("shipping.cancelReasonTitle")}:</span>
        <span className="max-w-[160px] truncate font-bold">{value ?? tr("shipping.cancelReasonAll")}</span>
        <span className="shrink-0 rounded-full bg-[#DC2626] px-1.5 text-[11px] font-bold text-white tabular-nums">
          {formatNumber(activeCount)}
        </span>
        <ChevronDown className={cn("h-3.5 w-3.5 shrink-0 opacity-60 transition", open && "rotate-180")} />
      </button>
      {value && (
        <button
          type="button"
          onClick={() => onChange(null)}
          aria-label={tr("shipping.cancelReasonClear")}
          title={tr("shipping.cancelReasonClear")}
          className="absolute -top-1.5 -right-1.5 inline-flex h-4 w-4 items-center justify-center rounded-full bg-[#64748B] text-white shadow hover:bg-[#334155]"
        >
          <X className="h-2.5 w-2.5" />
        </button>
      )}

      {open && (
        <>
          {/* Phone: dim the page behind the bottom sheet. */}
          <div className="fixed inset-0 z-40 bg-[#0F172A]/40 sm:hidden" onClick={() => setOpen(false)} aria-hidden />
          <div
            role="listbox"
            aria-label={tr("shipping.cancelReasonTitle")}
            className="fixed inset-x-0 bottom-0 z-50 flex max-h-[75vh] flex-col rounded-t-2xl border border-black/[0.08] bg-white shadow-2xl sm:absolute sm:inset-x-auto sm:top-full sm:right-0 sm:bottom-auto sm:mt-1.5 sm:max-h-[min(440px,65vh)] sm:w-[380px] sm:rounded-xl"
          >
            <div className="flex items-center justify-between gap-2 border-b border-[#F1F5F9] px-3.5 py-2.5">
              <p className="text-[13px] font-bold text-[#0F172A]">
                {tr("shipping.cancelReasonTitle")}
                <span className="ml-1.5 font-medium text-[#64748B]">
                  · {tr("shipping.cancelReasonSummary", { reasons: formatNumber(counts.length), orders: formatNumber(total) })}
                </span>
              </p>
              <button
                type="button"
                onClick={() => setOpen(false)}
                aria-label={tr("shipping.imageClose")}
                className="inline-flex h-7 w-7 items-center justify-center rounded-full text-[#64748B] hover:bg-[#F1F5F9]"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            <div className="min-h-0 flex-1 space-y-0.5 overflow-y-auto p-1.5 pb-[max(0.375rem,env(safe-area-inset-bottom))]">
              {row(null, total)}
              <div className="mx-2.5 my-1 border-t border-dashed border-[#E2E8F0]" />
              {counts.map(([k, n]) => row(k, n))}
            </div>
          </div>
        </>
      )}
    </div>
  );
}
