"use client";

import { Info } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { SEGMENT_COLOR, segmentLabel, type Translate } from "@/features/insight/rfm/segments";
import type { RFMSegment } from "@/features/insight/rfm/types";
import { cn } from "@/lib/utils/format";

export const CARD = "rounded-2xl border border-black/[0.06] bg-white shadow-xs dark:border-white/10";
export const CONTROL =
  "h-9 rounded-lg border border-black/[0.1] bg-white px-2.5 text-[13px] text-[#1D1D1F] outline-none focus:border-[#007AFF] focus:ring-2 focus:ring-[#007AFF]/15 dark:border-white/15";

export function money(n: number, locale: string): string {
  return new Intl.NumberFormat(locale === "en" ? "en-US" : "id-ID", {
    style: "currency",
    currency: "IDR",
    maximumFractionDigits: 0,
  }).format(n);
}

export function moneyShort(n: number, locale: string): string {
  const en = locale === "en";
  const fmt = (v: number) => v.toLocaleString(en ? "en-US" : "id-ID", { maximumFractionDigits: 1 });
  if (Math.abs(n) >= 1e9) return `Rp${fmt(n / 1e9)}${en ? "B" : " M"}`;
  if (Math.abs(n) >= 1e6) return `Rp${fmt(n / 1e6)}${en ? "M" : " jt"}`;
  if (Math.abs(n) >= 1e3) return `Rp${fmt(n / 1e3)}${en ? "k" : " rb"}`;
  return `Rp${fmt(n)}`;
}

export function num(n: number, locale: string, digits = 0): string {
  return n.toLocaleString(locale === "en" ? "en-US" : "id-ID", { maximumFractionDigits: digits });
}

export function shortDate(iso: string, locale: string): string {
  if (!iso) return "—";
  const d = new Date(iso.length === 10 ? `${iso}T00:00:00+07:00` : iso);
  if (Number.isNaN(d.getTime())) return "—";
  return d.toLocaleDateString(locale === "en" ? "en-GB" : "id-ID", { day: "numeric", month: "short", year: "numeric", timeZone: "Asia/Jakarta" });
}

export function SegmentBadge({ segment, t, className }: { segment: RFMSegment; t: Translate; className?: string }) {
  const color = SEGMENT_COLOR[segment] ?? "#8E8E93";
  return (
    <span
      className={cn("inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-[11px] font-semibold whitespace-nowrap", className)}
      style={{ backgroundColor: `${color}1F`, color }}
    >
      <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: color }} />
      {segmentLabel(segment, t)}
    </span>
  );
}

/** Small "i" button that shows an explanation on hover or tap. */
export function InfoTip({ text, label, className }: { text: string; label: string; className?: string }) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);
  return (
    <span ref={ref} className={cn("relative inline-flex", className)} onMouseEnter={() => setOpen(true)} onMouseLeave={() => setOpen(false)}>
      <button
        type="button"
        aria-label={label}
        onClick={(e) => {
          e.stopPropagation();
          setOpen((v) => !v);
        }}
        className="text-[#8E8E93] hover:text-[#007AFF]"
      >
        <Info className="h-3.5 w-3.5" />
      </button>
      {open && (
        <span
          role="tooltip"
          className="absolute top-5 left-1/2 z-40 w-64 -translate-x-1/2 rounded-xl border border-black/[0.08] bg-white p-3 text-left text-[12px] leading-relaxed font-normal text-[#3A3A3C] normal-case shadow-lg max-sm:left-auto max-sm:right-[-8px] max-sm:translate-x-0 dark:border-white/10"
        >
          {text}
        </span>
      )}
    </span>
  );
}

export function SectionTitle({ title, hint, tip, tipLabel, action }: { title: string; hint?: string; tip?: string; tipLabel?: string; action?: React.ReactNode }) {
  return (
    <div className="flex items-start justify-between gap-3 border-b border-black/[0.06] px-4 py-3 dark:border-white/10">
      <div className="min-w-0">
        <h3 className="flex items-center gap-1.5 text-[14px] font-semibold text-[#1D1D1F]">
          {title}
          {tip && <InfoTip text={tip} label={tipLabel ?? title} />}
        </h3>
        {hint && <p className="mt-0.5 text-[12px] text-[#6E6E73]">{hint}</p>}
      </div>
      {action}
    </div>
  );
}

export function EmptyState({ title, text, icon }: { title: string; text: string; icon?: React.ReactNode }) {
  return (
    <div className="flex flex-col items-center justify-center gap-2 px-6 py-12 text-center">
      {icon && <span className="flex h-11 w-11 items-center justify-center rounded-2xl bg-[#007AFF]/10 text-[#007AFF]">{icon}</span>}
      <p className="text-[14px] font-semibold text-[#1D1D1F]">{title}</p>
      <p className="max-w-sm text-[12.5px] text-[#6E6E73]">{text}</p>
    </div>
  );
}

export function Skeleton({ className }: { className?: string }) {
  return <div className={cn("animate-pulse rounded-xl bg-slate-100 dark:bg-white/10", className)} />;
}

/** Follows the app theme switch (class "dark" on <html>). */
export function useIsDark(): boolean {
  const [dark, setDark] = useState(false);
  useEffect(() => {
    const el = document.documentElement;
    const sync = () => setDark(el.classList.contains("dark"));
    sync();
    const obs = new MutationObserver(sync);
    obs.observe(el, { attributes: true, attributeFilter: ["class"] });
    return () => obs.disconnect();
  }, []);
  return dark;
}

/**
 * Lifecycle stage colours in stacking order (validated for colour-vision
 * deficiency and contrast; light and dark steps of the same hues).
 */
export const STAGE_ORDER = ["NEW", "GROWING", "LOYAL", "COOLING", "AT_RISK", "LOST"] as const;
const STAGE_LIGHT = ["#1baf7a", "#2a78d6", "#e87ba4", "#eda100", "#6250d6", "#eb6834"];
const STAGE_DARK = ["#199e70", "#3987e5", "#d55181", "#c98500", "#9085e9", "#d95926"];
export function stageColor(stage: string, dark: boolean): string {
  const i = STAGE_ORDER.indexOf(stage as (typeof STAGE_ORDER)[number]);
  return (dark ? STAGE_DARK : STAGE_LIGHT)[i < 0 ? 0 : i];
}

/** Chart inks: one series hue, recessive grid and axis text. */
export function chartInk(dark: boolean) {
  return {
    series: dark ? "#3987e5" : "#2a78d6",
    grid: dark ? "rgba(255,255,255,0.08)" : "rgba(0,0,0,0.06)",
    axis: dark ? "#c3c2b7" : "#6E6E73",
    surface: dark ? "#1a1a19" : "#ffffff",
  };
}
