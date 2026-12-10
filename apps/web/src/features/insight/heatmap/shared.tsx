"use client";

import {
  AlertTriangle,
  CalendarRange,
  ChevronDown,
  Info,
  Minimize2,
  Minus,
  Monitor,
  Plus,
  Store,
  type LucideIcon,
} from "lucide-react";
import { useEffect, useId, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { conversionOf, type HeatmapPeriods, type Measures } from "@/features/insight/heatmap/config";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn, formatDateTime } from "@/lib/utils/format";

// Parts shared by the Heat Map pages.

const ZOOM_STEPS = [0.5, 0.75, 1, 1.25, 1.5, 2, 3];

export const CARD = "rounded-2xl border border-[#E3EAF6] bg-white shadow-[0_1px_4px_rgba(30,64,175,0.07)]";
export const CONTROL =
  "inline-flex h-10 items-center gap-2 rounded-xl border border-[#DCE5F5] bg-white px-3 text-[13px] font-semibold text-[#0B1437] transition hover:border-[#A9C2F5] focus-visible:outline-2 focus-visible:outline-[#1652F0]";

export const NOTICE = "flex items-start gap-2 rounded-xl border border-[#FDE68A] bg-[#FFFBEB] px-3.5 py-2.5 text-[12.5px] text-[#7A4B05]";

// Orders are grouped by WIB days, so the period is counted in WIB as well.
const isoWIB = (d: Date) => new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Jakarta" }).format(d);
export const todayISO = () => isoWIB(new Date());
export const addDays = (iso: string, n: number) => {
  const d = new Date(`${iso}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
};
const dateLabel = (iso: string) =>
  new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", year: "numeric", timeZone: "UTC" }).format(new Date(`${iso}T00:00:00Z`));
export const rangeLabel = (from: string, to: string) => (from === to ? dateLabel(from) : `${dateLabel(from)} – ${dateLabel(to)}`);

function presets(): { label: string; from: string; to: string }[] {
  const today = todayISO();
  const monthStart = `${today.slice(0, 7)}-01`;
  const lastMonthEnd = addDays(monthStart, -1);
  return [
    { label: "7 hari terakhir", from: addDays(today, -6), to: today },
    { label: "14 hari terakhir", from: addDays(today, -13), to: today },
    { label: "30 hari terakhir", from: addDays(today, -29), to: today },
    { label: "Bulan ini", from: monthStart, to: today },
    { label: "Bulan lalu", from: `${lastMonthEnd.slice(0, 7)}-01`, to: lastMonthEnd },
    { label: "90 hari terakhir", from: addDays(today, -89), to: today },
  ];
}

// ---------------------------------------------------------------------------
// Figures
// ---------------------------------------------------------------------------

export type Change = { value: number; text: string } | null;

export const percent = (v: number) => `${v.toLocaleString("id-ID", { maximumFractionDigits: 2 })}%`;
export const signed = (v: number, unit: string) => `${v > 0 ? "+" : ""}${v.toLocaleString("id-ID", { maximumFractionDigits: 1 })}${unit}`;

/** Growth in %, or null when there is nothing sound to compare with. */
export function growth(current = 0, previous = 0, comparable: boolean): Change {
  if (!comparable || previous <= 0) return null;
  const value = ((current - previous) / previous) * 100;
  return { value, text: signed(value, "%") };
}

export function pointChange(o: HeatmapPeriods | undefined): Change {
  if (!o?.previous_ads) return null;
  const a = conversionOf(o.current);
  const b = conversionOf(o.previous_ads);
  return a === null || b === null ? null : { value: a - b, text: `${(a - b).toLocaleString("id-ID", { maximumFractionDigits: 2, signDisplay: "exceptZero" })} pp` };
}

export const coverage = (m: Measures) => (m.revenue ? percent(Math.round(((m.costed_revenue ?? 0) / m.revenue) * 100)) : "0%");

/** The last synced order when it lies in the period but days before its end, else null. */
export function staleSince(o: HeatmapPeriods): string | null {
  const day = o.last_order_at.slice(0, 10);
  return day && day >= o.from && day < addDays(o.to, -1) ? o.last_order_at : null;
}

// ---------------------------------------------------------------------------
// Parts
// ---------------------------------------------------------------------------

export function StaleNotice({ from }: { from: string | null }) {
  return (
    from && (
      <p role="status" className={NOTICE}>
        <AlertTriangle className="mt-px h-4 w-4 shrink-0" />
        Order terakhir yang tersinkron: {formatDateTime(from)}. Hari setelahnya masih kosong, sehingga total, rata-rata, dan pertumbuhan periode ini terlihat
        lebih rendah.
      </p>
    )
  );
}

/** The store scope of the whole application. */
export function StoreSelect() {
  const { selectedStoreScope, setSelectedStoreScope, visibleStores, canViewAllStores } = useSellerStores();
  return (
    <label className={cn(CONTROL, "relative pr-8")}>
      <Store className="h-4 w-4 text-[#1652F0]" />
      <select
        aria-label="Toko"
        value={selectedStoreScope}
        onChange={(e) => setSelectedStoreScope(e.target.value)}
        className="max-w-[150px] cursor-pointer appearance-none truncate bg-transparent outline-none"
      >
        {selectedStoreScope === "NONE" ? (
          <option value="NONE">Belum ada akses toko</option>
        ) : (
          <option value="ALL">{canViewAllStores ? "Semua Toko" : "Semua toko saya"}</option>
        )}
        {visibleStores.map((s) => (
          <option key={s.id} value={s.storeCode}>
            {s.storeName}
          </option>
        ))}
      </select>
      <ChevronDown className="pointer-events-none absolute right-2.5 h-4 w-4" />
    </label>
  );
}

export function Kpi({ icon: Icon, label, value, change, title, hint, highlight, sub }: { icon: LucideIcon; label: string; value?: string; change: Change; title: string; hint?: string; highlight?: boolean; sub?: string }) {
  return (
    <div className={cn(CARD, "flex items-center gap-3 p-3.5", highlight && "border-[#CFC6FF] bg-[#EEEBFF]")}>
      <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-full bg-[#EAF0FE] text-[#1652F0]">
        <Icon className="h-5.5 w-5.5" />
      </span>
      <div className="min-w-0 flex-1">
        <p className="flex items-center gap-1 text-[12.5px] text-[#22315C]">
          {label}
          {hint && (
            <span title={hint} aria-label={hint} role="img">
              <Info className="h-3.5 w-3.5 text-[#8A9ABF]" />
            </span>
          )}
        </p>
        {value === undefined ? (
          <div className="mt-1.5 h-5 w-28 animate-pulse rounded bg-[#EEF2F8]" />
        ) : (
          <p className="mt-0.5 flex flex-wrap items-center justify-between gap-x-2 gap-y-1">
            <span className="text-[18px] font-bold tracking-[-0.01em] whitespace-nowrap tabular-nums">{value}</span>
            {change && (
              <span title={title} className={cn("rounded-md px-1.5 py-0.5 text-[11.5px] font-bold whitespace-nowrap", change.value < 0 ? "bg-[#FDE8E8] text-[#B91C1C]" : "bg-[#DDF8E6] text-[#0B7A3B]")}>
                {change.value < 0 ? "▼" : "▲"} {change.text}
              </span>
            )}
          </p>
        )}
        {sub && change && <p className="mt-0.5 text-right text-[11px] text-[#44527A]">{sub}</p>}
      </div>
    </div>
  );
}

/** A button with a panel that closes on Escape and outside clicks. */
export function Popover({ button, className, align, children }: { button: ReactNode; className?: string; align: "left" | "right"; children: (close: () => void) => ReactNode }) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const outside = (e: PointerEvent) => !ref.current?.contains(e.target as Node) && setOpen(false);
    const escape = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      e.preventDefault(); // closes this panel only, not the full page around it
      setOpen(false);
    };
    document.addEventListener("pointerdown", outside);
    document.addEventListener("keydown", escape);
    return () => {
      document.removeEventListener("pointerdown", outside);
      document.removeEventListener("keydown", escape);
    };
  }, [open]);
  return (
    <div ref={ref} className="relative">
      <button type="button" aria-expanded={open} onClick={() => setOpen(!open)} className={cn(CONTROL, className)}>
        {button}
      </button>
      {open && (
        <div className={cn("absolute top-full z-40 mt-1.5 w-[280px] max-w-[calc(100vw-2rem)] rounded-xl border border-[#DCE5F5] bg-white p-3 shadow-lg", align === "right" ? "left-0 xl:right-0 xl:left-auto" : "left-0")}>
          {children(() => setOpen(false))}
        </div>
      )}
    </div>
  );
}

export function PeriodPicker({ value, onChange }: { value: { from: string; to: string }; onChange: (v: { from: string; to: string }) => void }) {
  const [draft, setDraft] = useState(value);
  useEffect(() => setDraft(value), [value]);
  const today = todayISO();
  const days = (Date.parse(draft.to) - Date.parse(draft.from)) / 86_400_000 + 1;
  const error = !(days >= 1) ? "Tanggal akhir harus setelah tanggal awal." : days > 731 ? "Maksimal dua tahun." : "";
  const input = "h-9 w-full rounded-lg border border-[#DCE5F5] px-2 text-[12.5px] focus:border-[#1652F0] focus:outline-none";
  return (
    <Popover
      align="right"
      button={
        <>
          <CalendarRange className="h-4 w-4 text-[#1652F0]" />
          {rangeLabel(value.from, value.to)}
          <ChevronDown className="h-4 w-4" />
        </>
      }
    >
      {(close) => (
        <>
          <div className="grid grid-cols-2 gap-1.5">
            {presets().map((p) => (
              <button
                key={p.label}
                type="button"
                onClick={() => {
                  onChange({ from: p.from, to: p.to });
                  close();
                }}
                className={cn("rounded-lg px-2 py-1.5 text-left text-[12.5px] font-medium", p.from === value.from && p.to === value.to ? "bg-[#1652F0] text-white" : "bg-[#F1F5FE] hover:bg-[#E4ECFD]")}
              >
                {p.label}
              </button>
            ))}
          </div>
          <div className="mt-3 grid grid-cols-2 gap-2 text-[11.5px] font-semibold text-[#44527A]">
            <label>
              Dari
              <input type="date" max={today} value={draft.from} onChange={(e) => setDraft({ ...draft, from: e.target.value })} className={input} />
            </label>
            <label>
              Sampai
              <input type="date" max={today} value={draft.to} onChange={(e) => setDraft({ ...draft, to: e.target.value })} className={input} />
            </label>
          </div>
          {error && <p className="mt-2 text-[12px] text-[#B91C1C]">{error}</p>}
          <button
            type="button"
            disabled={Boolean(error)}
            onClick={() => {
              onChange(draft);
              close();
            }}
            className="mt-3 h-9 w-full rounded-lg bg-[#1652F0] text-[12.5px] font-semibold text-white hover:bg-[#0F43CB] disabled:opacity-40"
          >
            Terapkan
          </button>
        </>
      )}
    </Popover>
  );
}

export function ZoomControl({ zoom, setZoom }: { zoom: number; setZoom: (v: number) => void }) {
  const at = ZOOM_STEPS.indexOf(zoom);
  const button = "flex h-full items-center justify-center hover:bg-[#EAF0FE] disabled:opacity-35 disabled:hover:bg-transparent focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-[#1652F0]";
  return (
    <div role="group" aria-label="Ukuran kotak" className="flex h-8 items-center overflow-hidden rounded-lg border border-[#DCE5F5] text-[#1652F0]">
      <button type="button" title="Perkecil kotak" aria-label="Perkecil kotak" disabled={at <= 0} onClick={() => setZoom(ZOOM_STEPS[at - 1])} className={cn(button, "w-8")}>
        <Minus className="h-4 w-4" />
      </button>
      <button type="button" title="Kembali ke ukuran pas" onClick={() => setZoom(1)} className={cn(button, "w-12 border-x border-[#DCE5F5] text-[11.5px] font-semibold tabular-nums")}>
        {Math.round(zoom * 100)}%
      </button>
      <button type="button" title="Perbesar kotak" aria-label="Perbesar kotak" disabled={at >= ZOOM_STEPS.length - 1} onClick={() => setZoom(ZOOM_STEPS[at + 1])} className={cn(button, "w-8")}>
        <Plus className="h-4 w-4" />
      </button>
    </div>
  );
}

/**
 * The heatmap over the whole page. A modal <dialog> sits above the app shell,
 * keeps the keyboard inside, closes on Escape and returns the focus.
 */
export function FullPage({ title, subtitle, legend, controls, onClose, children }: {
  title: string;
  subtitle: string;
  legend: ReactNode;
  controls: ReactNode;
  onClose: () => void;
  children: (zoom: number) => ReactNode;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const page = useRef<HTMLDivElement>(null);
  const titleId = useId();
  const [zoom, setZoom] = useState(1);
  const [monitor, setMonitor] = useState(false);

  useLayoutEffect(() => {
    if (!dialog.current?.open) dialog.current?.showModal();
  }, []);
  useEffect(() => {
    const sync = () => setMonitor(Boolean(page.current) && document.fullscreenElement === page.current);
    document.addEventListener("fullscreenchange", sync);
    return () => document.removeEventListener("fullscreenchange", sync);
  }, []);

  function toggleMonitor() {
    if (document.fullscreenElement) void document.exitFullscreen();
    else void page.current?.requestFullscreen?.().catch(() => undefined);
  }

  return (
    <dialog ref={dialog} onClose={onClose} aria-labelledby={titleId} className="fixed inset-0 m-0 h-dvh max-h-none w-screen max-w-none border-0 bg-white p-0 text-[#0B1437]">
      <div ref={page} className="flex h-full w-full flex-col bg-white">
        <header className="flex items-center justify-between gap-3 border-b border-[#E3EAF6] px-3 py-2.5 sm:px-4">
          <div className="min-w-0">
            <h2 id={titleId} className="truncate text-[16px] leading-tight font-bold">{title}</h2>
            <p className="truncate text-[12px] text-[#44527A]">{subtitle}</p>
          </div>
          <div className="flex shrink-0 items-center gap-2 sm:gap-3">
            {legend}
            <ZoomControl zoom={zoom} setZoom={setZoom} />
            <button
              type="button"
              onClick={toggleMonitor}
              aria-pressed={monitor}
              title={monitor ? "Keluar dari layar penuh monitor" : "Layar penuh monitor"}
              aria-label={monitor ? "Keluar dari layar penuh monitor" : "Layar penuh monitor"}
              className={cn("hidden h-8 w-8 items-center justify-center rounded-lg border border-[#DCE5F5] text-[#1652F0] hover:bg-[#EAF0FE] sm:flex", monitor && "bg-[#EAF0FE]")}
            >
              <Monitor className="h-4 w-4" />
            </button>
            <button
              type="button"
              onClick={() => dialog.current?.close()}
              title="Kembali ke ukuran semula (Esc)"
              aria-label="Kecilkan"
              className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[#1652F0] px-2.5 text-[12px] font-semibold text-white hover:bg-[#0F43CB] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#1652F0]"
            >
              <Minimize2 className="h-3.5 w-3.5" /> <span className="hidden sm:inline">Kecilkan</span>
            </button>
          </div>
        </header>
        {/* On small screens the room goes to the heatmap; its choices stay on the page. */}
        <div className="hidden flex-wrap items-end gap-3 border-b border-[#E3EAF6] bg-[#F7F9FF] px-4 py-2.5 lg:flex">{controls}</div>
        {children(zoom)}
      </div>
    </dialog>
  );
}

export function Skeleton({ lines }: { lines: number }) {
  return (
    <div className="mt-3 space-y-2.5">
      {Array.from({ length: lines }, (_, i) => (
        <div key={i} className="h-4 animate-pulse rounded bg-[#EEF2F8]" />
      ))}
    </div>
  );
}

export function Message({ title, text, onRetry, bare }: { title: string; text: string; onRetry?: () => void; bare?: boolean }) {
  return (
    <div className={cn("flex min-h-[220px] flex-col items-center justify-center px-6 py-10 text-center", !bare && CARD)}>
      <p className="text-[14px] font-bold">{title}</p>
      <p className="mt-1 max-w-md text-[12.5px] leading-relaxed text-[#5B6B8C]">{text}</p>
      {onRetry && (
        <button type="button" onClick={onRetry} className={cn(CONTROL, "mt-3")}>
          Coba lagi
        </button>
      )}
    </div>
  );
}
