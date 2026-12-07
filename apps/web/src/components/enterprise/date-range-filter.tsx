"use client";

import { CalendarDays, Check, ChevronDown } from "lucide-react";
import { useEffect, useRef, useState } from "react";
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
  const last30Key = daysAgo(29);
  return (raw: string) => {
    const k = normalizeOrderDateKey(raw);
    if (range === "TODAY") return k === todayKey;
    if (range === "YESTERDAY") return k === yesterdayKey;
    if (range === "LAST_7_DAYS") return k >= last7Key && k <= todayKey;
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
  const boxRef = useRef<HTMLDivElement>(null);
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
      if (boxRef.current && !boxRef.current.contains(e.target as Node)) setOpen(false);
    }
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") setOpen(false);
    }
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open, value]);

  function choose(v: DateRangeValue) {
    onChange(v);
    setOpen(false);
  }

  const customValid = !!from && !!to && from <= to;
  const isCustom = value.startsWith("CUSTOM:");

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

      {open && (
        <div
          role="dialog"
          aria-label="Pilih rentang waktu"
          className={cn(
            "absolute top-full z-40 mt-1.5 w-[min(560px,calc(100vw-32px))] rounded-2xl border border-[#E2E8F0] bg-white p-3 shadow-xl",
            align === "start" ? "left-0" : "right-0",
          )}
        >
          <div className="grid gap-3 sm:grid-cols-[170px_1fr]">
            <div className="space-y-0.5 sm:border-r sm:border-[#F1F5F9] sm:pr-3">
              <p className="px-2 pb-1 text-[10.5px] font-bold tracking-wide text-[#94A3B8] uppercase">Cepat</p>
              {PRESETS.map((p) => (
                <button
                  key={p.value}
                  type="button"
                  onClick={() => choose(p.value)}
                  className={cn(
                    "flex w-full items-center justify-between rounded-lg px-2 py-1.5 text-left text-[12.5px] font-semibold",
                    value === p.value ? "bg-[#E6F2FF] text-[#007AFF]" : "text-[#334155] hover:bg-[#F8FAFC]",
                  )}
                >
                  {p.label}
                  {value === p.value && <Check className="h-3.5 w-3.5" />}
                </button>
              ))}
            </div>

            <div className="space-y-3">
              <div>
                <p className="pb-1.5 text-[10.5px] font-bold tracking-wide text-[#94A3B8] uppercase">Per bulan</p>
                <div className="flex max-h-[104px] flex-wrap gap-1.5 overflow-auto">
                  {months.map((ym) => {
                    const v = `MONTH:${ym}`;
                    return (
                      <button
                        key={ym}
                        type="button"
                        onClick={() => choose(v)}
                        className={cn(
                          "rounded-lg border px-2.5 py-1 text-[12px] font-semibold",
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
                  Rentang kustom{isCustom ? " · aktif" : ""}
                </p>
                <div className="flex flex-wrap items-end gap-2">
                  <label className="text-[11px] font-semibold text-[#64748B]">
                    Dari
                    <input
                      type="date"
                      value={from}
                      max={to || today}
                      onChange={(e) => setFrom(e.target.value)}
                      className="mt-0.5 block h-8 rounded-lg border border-[#DCE3EE] bg-white px-2 text-[12.5px] text-[#0F172A]"
                    />
                  </label>
                  <label className="text-[11px] font-semibold text-[#64748B]">
                    Sampai
                    <input
                      type="date"
                      value={to}
                      min={from || undefined}
                      max={today}
                      onChange={(e) => setTo(e.target.value)}
                      className="mt-0.5 block h-8 rounded-lg border border-[#DCE3EE] bg-white px-2 text-[12.5px] text-[#0F172A]"
                    />
                  </label>
                  <button
                    type="button"
                    disabled={!customValid}
                    onClick={() => choose(`CUSTOM:${from}:${to}`)}
                    className="h-8 rounded-lg bg-[#007AFF] px-3 text-[12px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-40"
                  >
                    Terapkan
                  </button>
                </div>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
