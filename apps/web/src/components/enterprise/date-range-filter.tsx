"use client";

import { CalendarDays, Check, ChevronDown, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { cn } from "@/lib/utils/format";

// Date range filter shared by Consolidated Seller Analytics and Unified Orders:
// all time, today, yesterday, last 7/30 days, one calendar month, or a custom
// range. Dates are compared as local calendar days (YYYY-MM-DD).

/** "ALL" | "TODAY" | "YESTERDAY" | "LAST_7_DAYS" | "LAST_30_DAYS" | "MONTH:YYYY-MM" | "CUSTOM:YYYY-MM-DD:YYYY-MM-DD" */
export type DateRangeValue = string;

export function toLocalDateKey(d: Date): string {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}

/** Calendar day of an order date ("2026-11-30", "2026-11-30 07:15" or ISO). */
export function normalizeOrderDateKey(raw: string): string {
  if (!raw) return "";
  if (/^\d{4}-\d{2}-\d{2}$/.test(raw)) return raw;
  const d = new Date(raw.includes(" ") && !raw.includes("T") ? raw.replace(" ", "T") : raw);
  if (Number.isNaN(d.getTime())) return raw.slice(0, 10);
  return toLocalDateKey(d);
}

export function formatMonthLabel(ym: string): string {
  const [y, m] = ym.split("-").map(Number);
  if (!y || !m) return ym;
  return new Intl.DateTimeFormat("id-ID", { month: "long", year: "numeric" }).format(new Date(y, m - 1, 1));
}

/** Months (YYYY-MM, newest first) that occur in the dates, plus the current month. */
export function monthsOf(dates: Iterable<string>): string[] {
  const set = new Set<string>();
  const now = new Date();
  set.add(`${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`);
  for (const raw of dates) {
    const k = normalizeOrderDateKey(raw);
    if (k.length >= 7) set.add(k.slice(0, 7));
  }
  return Array.from(set).sort((a, b) => b.localeCompare(a));
}

/** Returns a predicate telling whether an order date falls inside the range. */
export function dateRangeMatcher(range: DateRangeValue, now = new Date()): (raw: string) => boolean {
  if (range === "ALL") return () => true;
  const todayKey = toLocalDateKey(now);
  const daysAgo = (n: number) => {
    const d = new Date(now);
    d.setDate(now.getDate() - n);
    return toLocalDateKey(d);
  };
  const yesterdayKey = daysAgo(1);
  const last7Key = daysAgo(6);
  const last14Key = daysAgo(13);
  const last30Key = daysAgo(29);
  return (raw: string) => {
    const k = normalizeOrderDateKey(raw);
    if (range === "TODAY") return k === todayKey;
    if (range === "YESTERDAY") return k === yesterdayKey;
    if (range === "LAST_7_DAYS") return k >= last7Key && k <= todayKey;
    if (range === "LAST_14_DAYS") return k >= last14Key && k <= todayKey;
    if (range === "LAST_30_DAYS") return k >= last30Key && k <= todayKey;
    if (range.startsWith("MONTH:")) return k.slice(0, 7) === range.slice(6);
    if (range.startsWith("CUSTOM:")) {
      const [from, to] = range.slice(7).split(":");
      return (!from || k >= from) && (!to || k <= to);
    }
    return true;
  };
}

/** The range as calendar days for an API (inclusive); both empty for all time. */
export function dateRangeBounds(range: DateRangeValue, now = new Date()): { from: string; to: string } {
  const daysAgo = (n: number) => {
    const d = new Date(now);
    d.setDate(now.getDate() - n);
    return toLocalDateKey(d);
  };
  const today = toLocalDateKey(now);
  if (range === "TODAY") return { from: today, to: today };
  if (range === "YESTERDAY") return { from: daysAgo(1), to: daysAgo(1) };
  if (range === "LAST_7_DAYS") return { from: daysAgo(6), to: today };
  if (range === "LAST_14_DAYS") return { from: daysAgo(13), to: today };
  if (range === "LAST_30_DAYS") return { from: daysAgo(29), to: today };
  if (range.startsWith("MONTH:")) {
    const [y, m] = range.slice(6).split("-").map(Number);
    if (y && m) return { from: toLocalDateKey(new Date(y, m - 1, 1)), to: toLocalDateKey(new Date(y, m, 0)) };
  }
  if (range.startsWith("CUSTOM:")) {
    const [from = "", to = ""] = range.slice(7).split(":");
    return { from, to };
  }
  return { from: "", to: "" };
}

const PRESETS: { value: DateRangeValue; label: string }[] = [
  { value: "TODAY", label: "Hari Ini" },
  { value: "YESTERDAY", label: "Kemarin" },
  { value: "LAST_7_DAYS", label: "7 Hari Terakhir" },
  { value: "LAST_14_DAYS", label: "14 Hari Terakhir" },
  { value: "LAST_30_DAYS", label: "30 Hari Terakhir" },
  { value: "ALL", label: "Semua Waktu" },
];

function formatDayLabel(key: string): string {
  const [y, m, d] = key.split("-").map(Number);
  if (!y || !m || !d) return key;
  return new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", year: "numeric" }).format(new Date(y, m - 1, d));
}

/** Human label of a range value, e.g. "Hari Ini · 5 Des 2026". */
export function dateRangeLabel(value: DateRangeValue, now = new Date()): string {
  const preset = PRESETS.find((p) => p.value === value);
  if (value === "TODAY") return `Hari Ini · ${formatDayLabel(toLocalDateKey(now))}`;
  if (value === "YESTERDAY") {
    const d = new Date(now);
    d.setDate(now.getDate() - 1);
    return `Kemarin · ${formatDayLabel(toLocalDateKey(d))}`;
  }
  if (preset) return preset.label;
  if (value.startsWith("MONTH:")) return formatMonthLabel(value.slice(6));
  if (value.startsWith("CUSTOM:")) {
    const [from, to] = value.slice(7).split(":");
    if (from && to && from === to) return formatDayLabel(from);
    return `${from ? formatDayLabel(from) : "…"} – ${to ? formatDayLabel(to) : "…"}`;
  }
  return value;
}

export function DateRangeSelect({
  value,
  onChange,
  months,
  className,
  align = "end",
}: {
  value: DateRangeValue;
  onChange: (value: DateRangeValue) => void;
  months: string[];
  className?: string;
  /** Which edge of the button the panel lines up with. */
  align?: "start" | "end";
}) {
  const [open, setOpen] = useState(false);
  // On a phone the panel is a sheet at the bottom of the screen, outside whatever holds
  // the button: next to it, it would run off the screen or be cut off by a pop-up.
  const [sheet, setSheet] = useState(false);
  const boxRef = useRef<HTMLDivElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);
  const today = toLocalDateKey(new Date());
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");

  useEffect(() => {
    if (!open) return;
    // Prefill the custom range from the current value.
    if (value.startsWith("CUSTOM:")) {
      const [f, t] = value.slice(7).split(":");
      setFrom(f ?? "");
      setTo(t ?? "");
    } else {
      setFrom("");
      setTo("");
    }
    function onDown(e: MouseEvent) {
      const target = e.target as Node;
      if (!boxRef.current?.contains(target) && !panelRef.current?.contains(target)) setOpen(false);
    }
    function onKey(e: KeyboardEvent) {
      if (e.key !== "Escape") return;
      e.stopPropagation(); // closes the panel only, not the pop-up it was opened from
      setOpen(false);
    }
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open, value]);

  useEffect(() => {
    const phone = window.matchMedia("(max-width: 639px)");
    const update = () => setSheet(phone.matches);
    update();
    phone.addEventListener("change", update);
    return () => phone.removeEventListener("change", update);
  }, []);

  // The page behind the sheet stays where it is.
  useEffect(() => {
    if (!open || !sheet) return;
    const before = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.body.style.overflow = before;
    };
  }, [open, sheet]);

  function choose(v: DateRangeValue) {
    onChange(v);
    setOpen(false);
  }

  const customValid = !!from && !!to && from <= to;
  const isCustom = value.startsWith("CUSTOM:");

  const panel = (
    <div className="grid gap-3 sm:grid-cols-[170px_1fr]">
      <div className="grid grid-cols-2 gap-2 sm:block sm:space-y-0.5 sm:border-r sm:border-[#F1F5F9] sm:pr-3">
        <p className="col-span-2 text-[11px] sm:px-2 sm:pb-1 sm:text-[10.5px] font-bold tracking-wide text-[#94A3B8] uppercase">Cepat</p>
        {PRESETS.map((p) => (
          <button
            key={p.value}
            type="button"
            onClick={() => choose(p.value)}
            className={cn(
              "flex h-11 w-full items-center justify-between rounded-lg border px-3 text-left text-[13.5px] font-semibold sm:h-auto sm:border-0 sm:px-2 sm:py-1.5 sm:text-[12.5px]",
              value === p.value ? "border-[#007AFF] bg-[#E6F2FF] text-[#007AFF]" : "border-[#E2E8F0] text-[#334155] hover:bg-[#F8FAFC]",
            )}
          >
            {p.label}
            {value === p.value && <Check className="h-3.5 w-3.5" />}
          </button>
        ))}
      </div>

      <div className="space-y-3">
        <div className={cn(months.length === 0 && "hidden")}>
          <p className="pb-1.5 text-[10.5px] font-bold tracking-wide text-[#94A3B8] uppercase">Per bulan</p>
          <div className="flex max-h-[148px] flex-wrap gap-2 overflow-auto sm:max-h-[104px] sm:gap-1.5">
            {months.map((ym) => {
              const v = `MONTH:${ym}`;
              return (
                <button
                  key={ym}
                  type="button"
                  onClick={() => choose(v)}
                  className={cn(
                    "h-11 rounded-lg border px-3 text-[13.5px] font-semibold sm:h-auto sm:px-2.5 sm:py-1 sm:text-[12px]",
                    value === v
                      ? "border-[#007AFF] bg-[#007AFF] text-white"
                      : "border-[#E2E8F0] text-[#334155] hover:bg-[#F8FAFC]",
                  )}
                >
                  {formatMonthLabel(ym)}
                </button>
              );
            })}
          </div>
        </div>

        <div className="rounded-xl bg-[#F8FAFC] p-2.5">
          <p className="pb-1.5 text-[10.5px] font-bold tracking-wide text-[#94A3B8] uppercase">
            Pilih satu tanggal{isCustom && from && from === to ? " · aktif" : ""}
          </p>
          <div className="flex items-center gap-2">
            <input
              type="date"
              aria-label="Pilih satu tanggal"
              value={from && from === to ? from : ""}
              max={today}
              onChange={(e) => {
                const picked = e.target.value;
                if (picked) {
                  setFrom(picked);
                  setTo(picked);
                  choose(`CUSTOM:${picked}:${picked}`);
                }
              }}
              className="h-11 min-w-0 flex-1 appearance-none rounded-lg border border-[#DCE3EE] bg-white px-2.5 text-[16px] text-[#0F172A] sm:h-8 sm:appearance-auto sm:text-[12.5px]"
            />
          </div>
        </div>

        <div className="rounded-xl bg-[#F8FAFC] p-2.5">
          <p className="pb-1.5 text-[10.5px] font-bold tracking-wide text-[#94A3B8] uppercase">
            Rentang kustom{isCustom && from !== to ? " · aktif" : ""}
          </p>
          <div className="grid grid-cols-2 items-end gap-2 sm:flex sm:flex-wrap">
            <label className="min-w-0 text-[12px] font-semibold sm:text-[11px] text-[#64748B]">
              Dari
              <input
                type="date"
                value={from}
                max={to || today}
                onChange={(e) => setFrom(e.target.value)}
                className="mt-0.5 block h-11 w-full min-w-0 appearance-none rounded-lg border border-[#DCE3EE] bg-white px-2 text-[16px] text-[#0F172A] sm:h-8 sm:w-auto sm:appearance-auto sm:text-[12.5px]"
              />
            </label>
            <label className="min-w-0 text-[12px] font-semibold sm:text-[11px] text-[#64748B]">
              Sampai
              <input
                type="date"
                value={to}
                min={from || undefined}
                max={today}
                onChange={(e) => setTo(e.target.value)}
                className="mt-0.5 block h-11 w-full min-w-0 appearance-none rounded-lg border border-[#DCE3EE] bg-white px-2 text-[16px] text-[#0F172A] sm:h-8 sm:w-auto sm:appearance-auto sm:text-[12.5px]"
              />
            </label>
            <button
              type="button"
              disabled={!customValid}
              onClick={() => choose(`CUSTOM:${from}:${to}`)}
              className="col-span-2 h-11 rounded-lg bg-[#007AFF] px-3 text-[14px] sm:h-8 sm:text-[12px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-40"
            >
              Terapkan
            </button>
          </div>
        </div>
      </div>
    </div>
  );

  return (
    <div ref={boxRef} className={cn("relative", className)}>
      <button
        type="button"
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
        className={cn(
          "inline-flex h-9 items-center gap-2 rounded-xl border bg-white px-3 text-[12.5px] font-semibold text-[#0F172A] transition",
          open ? "border-[#007AFF] ring-2 ring-[#007AFF]/15" : "border-[#DCE3EE] hover:bg-[#F8FAFC]",
        )}
      >
        <CalendarDays className="h-4 w-4 text-[#007AFF]" />
        <span className="whitespace-nowrap">{dateRangeLabel(value)}</span>
        <ChevronDown className={cn("h-3.5 w-3.5 text-[#94A3B8] transition", open && "rotate-180")} />
      </button>

      {open && !sheet && (
        <div
          ref={panelRef}
          role="dialog"
          aria-label="Pilih rentang waktu"
          className={cn(
            "absolute top-full z-40 mt-1.5 w-[min(560px,calc(100vw-32px))] rounded-2xl border border-[#E2E8F0] bg-white p-3 shadow-xl",
            align === "start" ? "left-0" : "right-0",
          )}
        >
          {panel}
        </div>
      )}
      {open &&
        sheet &&
        createPortal(
          <div className="fixed inset-0 z-[130] flex items-end bg-slate-950/45">
            <div
              ref={panelRef}
              role="dialog"
              aria-modal="true"
              aria-label="Pilih rentang waktu"
              className="max-h-[88dvh] w-full overflow-y-auto overscroll-contain rounded-t-3xl bg-white px-4 pt-3 pb-[max(1rem,env(safe-area-inset-bottom))] shadow-2xl"
            >
              <div className="mb-2 flex items-center justify-between">
                <p className="text-[15px] font-bold text-[#0F172A]">Pilih tanggal</p>
                <button
                  type="button"
                  onClick={() => setOpen(false)}
                  aria-label="Tutup pilihan tanggal"
                  className="-mr-2 flex h-11 w-11 items-center justify-center rounded-xl text-[#64748B]"
                >
                  <X className="h-5 w-5" />
                </button>
              </div>
              {panel}
            </div>
          </div>,
          document.body,
        )}
    </div>
  );
}
