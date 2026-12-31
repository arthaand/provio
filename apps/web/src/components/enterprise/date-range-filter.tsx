"use client";

import {
  CalendarDays,
  Check,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  RotateCcw,
  X,
} from "lucide-react";
import { useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

// Date range filter shared across PROViO modules (Dashboard, Finance, Commerce, Insight, Orders):
// all time, today, yesterday, last 7/14/30 days, calendar month, single date, or custom range.
// Dates are compared as local calendar days (YYYY-MM-DD).

/** "ALL" | "TODAY" | "YESTERDAY" | "LAST_7_DAYS" | "LAST_14_DAYS" | "LAST_30_DAYS" | "MONTH:YYYY-MM" | "CUSTOM:YYYY-MM-DD:YYYY-MM-DD" */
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

type RangeLocale = "id" | "en";
const intlTag = (loc: RangeLocale) => (loc === "en" ? "en-GB" : "id-ID");

export function formatMonthLabel(ym: string, loc: RangeLocale = "id"): string {
  const [y, m] = ym.split("-").map(Number);
  if (!y || !m) return ym;
  return new Intl.DateTimeFormat(intlTag(loc), { month: "long", year: "numeric" }).format(new Date(y, m - 1, 1));
}

export function formatShortMonthLabel(ym: string, loc: RangeLocale = "id"): string {
  const [y, m] = ym.split("-").map(Number);
  if (!y || !m) return ym;
  return new Intl.DateTimeFormat(intlTag(loc), { month: "short", year: "numeric" }).format(new Date(y, m - 1, 1));
}

/** Months (YYYY-MM, newest first) that occur in the dates, plus recent 6 calendar months. */
export function monthsOf(dates: Iterable<string>): string[] {
  const set = new Set<string>();
  const now = new Date();
  for (let i = 0; i < 6; i++) {
    const d = new Date(now.getFullYear(), now.getMonth() - i, 1);
    set.add(`${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`);
  }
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

type Preset = { value: DateRangeValue; label: string; shortLabel: string; labelEn: string; shortLabelEn: string };
const PRESETS: Preset[] = [
  { value: "TODAY", label: "Hari Ini", shortLabel: "Hari Ini", labelEn: "Today", shortLabelEn: "Today" },
  { value: "YESTERDAY", label: "Kemarin", shortLabel: "Kemarin", labelEn: "Yesterday", shortLabelEn: "Yesterday" },
  { value: "LAST_7_DAYS", label: "7 Hari Terakhir", shortLabel: "7 Hari", labelEn: "Last 7 Days", shortLabelEn: "7 Days" },
  { value: "LAST_14_DAYS", label: "14 Hari Terakhir", shortLabel: "14 Hari", labelEn: "Last 14 Days", shortLabelEn: "14 Days" },
  { value: "LAST_30_DAYS", label: "30 Hari Terakhir", shortLabel: "30 Hari", labelEn: "Last 30 Days", shortLabelEn: "30 Days" },
  { value: "ALL", label: "Semua Waktu", shortLabel: "Semua", labelEn: "All Time", shortLabelEn: "All" },
];

// Texts of the picker in both languages.
const TXT = {
  id: {
    weekdays: ["Sen", "Sel", "Rab", "Kam", "Jum", "Sab", "Min"],
    today: "Hari Ini",
    yesterday: "Kemarin",
    quick: "Rentang Cepat",
    pickMonth: "Pilih Bulan",
    thisMonth: "Bulan Ini",
    prevMonth: "Bulan sebelumnya",
    nextMonth: "Bulan berikutnya",
    tapEnd: "Ketuk tanggal akhir rentang…",
    tapStartEnd: "Ketuk tanggal awal & akhir",
    selected: "Rentang Terpilih",
    days: (n: number) => `${n} hari`,
    allTime: "Semua Waktu",
    pickOnCalendar: "Pilih tanggal pada kalender",
    reset30: "Reset ke 30 Hari Terakhir",
    cancel: "Batal",
    apply: "Terapkan Tanggal",
    pickRange: "Pilih rentang waktu",
    sheetTitle: "Pilih Periode Tanggal",
    sheetSub: "Pilih rentang cepat atau ketuk kalender",
    close: "Tutup pilihan tanggal",
  },
  en: {
    weekdays: ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"],
    today: "Today",
    yesterday: "Yesterday",
    quick: "Quick Ranges",
    pickMonth: "Pick a Month",
    thisMonth: "This Month",
    prevMonth: "Previous month",
    nextMonth: "Next month",
    tapEnd: "Tap the end date…",
    tapStartEnd: "Tap a start & end date",
    selected: "Selected Range",
    days: (n: number) => `${n} ${n === 1 ? "day" : "days"}`,
    allTime: "All Time",
    pickOnCalendar: "Pick dates on the calendar",
    reset30: "Reset to the last 30 days",
    cancel: "Cancel",
    apply: "Apply Dates",
    pickRange: "Choose a date range",
    sheetTitle: "Choose a Date Range",
    sheetSub: "Pick a quick range or tap the calendar",
    close: "Close date picker",
  },
} as const;

function formatDayLabel(key: string, withYear = true, loc: RangeLocale = "id"): string {
  const [y, m, d] = key.split("-").map(Number);
  if (!y || !m || !d) return key;
  return new Intl.DateTimeFormat(
    intlTag(loc),
    withYear ? { day: "numeric", month: "short", year: "numeric" } : { day: "numeric", month: "short" },
  ).format(new Date(y, m - 1, d));
}

function countInclusiveDays(from: string, to: string): number {
  const [fy, fm, fd] = from.split("-").map(Number);
  const [ty, tm, td] = to.split("-").map(Number);
  if (!fy || !fm || !fd || !ty || !tm || !td) return 0;
  const a = new Date(fy, fm - 1, fd).getTime();
  const b = new Date(ty, tm - 1, td).getTime();
  if (b < a) return 0;
  return Math.round((b - a) / 86_400_000) + 1;
}

/** Human label of a range value, e.g. "Hari Ini · 15 Des 2026". */
export function dateRangeLabel(value: DateRangeValue, now = new Date(), loc: RangeLocale = "id"): string {
  const preset = PRESETS.find((p) => p.value === value);
  const T = TXT[loc];
  if (value === "TODAY") return `${T.today} · ${formatDayLabel(toLocalDateKey(now), false, loc)}`;
  if (value === "YESTERDAY") {
    const d = new Date(now);
    d.setDate(now.getDate() - 1);
    return `${T.yesterday} · ${formatDayLabel(toLocalDateKey(d), false, loc)}`;
  }
  if (preset) return loc === "en" ? preset.labelEn : preset.label;
  if (value.startsWith("MONTH:")) return formatMonthLabel(value.slice(6), loc);
  if (value.startsWith("CUSTOM:")) {
    const [from, to] = value.slice(7).split(":");
    if (from && to && from === to) return formatDayLabel(from, true, loc);
    const sameYear = from?.slice(0, 4) === to?.slice(0, 4);
    return `${from ? formatDayLabel(from, !sameYear, loc) : "…"} – ${to ? formatDayLabel(to, true, loc) : "…"}`;
  }
  return value;
}

function formatBoundsHint(value: DateRangeValue, now = new Date(), loc: RangeLocale = "id"): string {
  if (value === "ALL" || value === "TODAY" || value === "YESTERDAY" || value.startsWith("CUSTOM:")) return "";
  const b = dateRangeBounds(value, now);
  if (!b.from || !b.to) return "";
  const sameYear = b.from.slice(0, 4) === b.to.slice(0, 4);
  return `${formatDayLabel(b.from, !sameYear, loc)} – ${formatDayLabel(b.to, false, loc)}`;
}

type CalendarCell = {
  key: string;
  day: number;
  inMonth: boolean;
  disabled: boolean;
  isToday: boolean;
};

function buildCalendarMonth(year: number, monthIdx: number, todayKey: string): CalendarCell[] {
  const firstDay = new Date(year, monthIdx, 1);
  // Monday-first index (0 = Mon ... 6 = Sun)
  const startOffset = (firstDay.getDay() + 6) % 7;
  const daysInMonth = new Date(year, monthIdx + 1, 0).getDate();
  const prevMonthDays = new Date(year, monthIdx, 0).getDate();

  const cells: CalendarCell[] = [];
  for (let i = startOffset - 1; i >= 0; i--) {
    const d = new Date(year, monthIdx - 1, prevMonthDays - i);
    const key = toLocalDateKey(d);
    cells.push({
      key,
      day: d.getDate(),
      inMonth: false,
      disabled: key > todayKey,
      isToday: key === todayKey,
    });
  }
  for (let day = 1; day <= daysInMonth; day++) {
    const d = new Date(year, monthIdx, day);
    const key = toLocalDateKey(d);
    cells.push({
      key,
      day,
      inMonth: true,
      disabled: key > todayKey,
      isToday: key === todayKey,
    });
  }
  const trailing = (7 - (cells.length % 7)) % 7;
  for (let day = 1; day <= trailing; day++) {
    const d = new Date(year, monthIdx + 1, day);
    const key = toLocalDateKey(d);
    cells.push({
      key,
      day,
      inMonth: false,
      disabled: key > todayKey,
      isToday: key === todayKey,
    });
  }
  return cells;
}

export function DateRangeSelect({
  value,
  onChange,
  months,
  className,
  align = "end",
  forceSheet = false,
  hideAllOption = false,
  showOnPhone = false,
  renderTrigger,
}: {
  value: DateRangeValue;
  onChange: (value: DateRangeValue) => void;
  months: string[];
  className?: string;
  /** Which edge of the button the panel lines up with. */
  align?: "start" | "end";
  /** Always open as a mobile bottom sheet modal (ideal for bottom navigation bars). */
  forceSheet?: boolean;
  /** Hide the "Semua Waktu" (All Time) preset option. */
  hideAllOption?: boolean;
  /**
   * Phones normally hide this picker: the period is chosen in the bottom dock instead
   * (pair it with `useResponsiveDateRange`). Set true to keep it visible on phones.
   */
  showOnPhone?: boolean;
  /** Custom trigger element replacing the default pill button. */
  renderTrigger?: (props: { open: boolean; toggle: () => void; label: string }) => ReactNode;
}) {
  const { locale } = useLocale();
  const loc: RangeLocale = locale === "en" ? "en" : "id";
  const T = TXT[loc];
  const [open, setOpen] = useState(false);
  const [sheet, setSheet] = useState(false);
  const useSheet = forceSheet || sheet;
  const boxRef = useRef<HTMLDivElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);
  const [pos, setPos] = useState<{ top: number; left: number; width: number } | null>(null);

  const now = useMemo(() => new Date(), []);
  const today = toLocalDateKey(now);
  const currentYM = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;

  // Merge passed months with recent 6 months so "Per Bulan" is always useful
  const displayMonths = useMemo(() => {
    const set = new Set<string>(months);
    for (let i = 0; i < 6; i++) {
      const d = new Date(now.getFullYear(), now.getMonth() - i, 1);
      set.add(`${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`);
    }
    return Array.from(set).sort((a, b) => b.localeCompare(a)).slice(0, 8);
  }, [months, now]);

  // Draft range inside the open calendar
  const [draftPreset, setDraftPreset] = useState<DateRangeValue>(value);
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [hoverDate, setHoverDate] = useState<string | null>(null);
  const [pickingEnd, setPickingEnd] = useState(false);

  const [viewYear, setViewYear] = useState(now.getFullYear());
  const [viewMonth, setViewMonth] = useState(now.getMonth());

  useEffect(() => {
    if (!open) return;
    setDraftPreset(value);
    setPickingEnd(false);
    setHoverDate(null);

    const b = dateRangeBounds(value);
    setFrom(b.from);
    setTo(b.to);

    const anchorKey = b.to || b.from || today;
    const [ay, am] = anchorKey.split("-").map(Number);
    if (ay && am) {
      setViewYear(ay);
      setViewMonth(am - 1);
    }

    function onDown(e: MouseEvent) {
      const target = e.target as Node;
      if (!boxRef.current?.contains(target) && !panelRef.current?.contains(target)) setOpen(false);
    }
    function onKey(e: KeyboardEvent) {
      if (e.key !== "Escape") return;
      e.stopPropagation();
      setOpen(false);
    }
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open, value, today]);

  useEffect(() => {
    const phone = window.matchMedia("(max-width: 639px)");
    const update = () => setSheet(phone.matches);
    update();
    phone.addEventListener("change", update);
    return () => phone.removeEventListener("change", update);
  }, []);

  useEffect(() => {
    if (!open || !useSheet) return;
    const before = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.body.style.overflow = before;
    };
  }, [open, useSheet]);

  useLayoutEffect(() => {
    if (!open || useSheet) {
      setPos(null);
      return;
    }

    const updatePosition = () => {
      const box = boxRef.current;
      if (!box) return;
      const rect = box.getBoundingClientRect();
      const panelWidth = Math.min(540, window.innerWidth - 24);
      const rawLeft = align === "start" ? rect.left : rect.right - panelWidth;
      const left = Math.max(12, Math.min(rawLeft, window.innerWidth - 12 - panelWidth));

      const estimatedHeight = panelRef.current?.offsetHeight || 420;
      const spaceBelow = window.innerHeight - rect.bottom - 12;
      const spaceAbove = rect.top - 12;
      const top =
        spaceBelow < estimatedHeight && spaceAbove > spaceBelow
          ? Math.max(12, rect.top - 8 - estimatedHeight)
          : Math.max(12, Math.min(rect.bottom + 8, window.innerHeight - 12 - estimatedHeight));

      setPos({ top, left, width: panelWidth });
    };

    updatePosition();
    const raf = window.requestAnimationFrame(updatePosition);
    window.addEventListener("resize", updatePosition);
    window.addEventListener("scroll", updatePosition, true);
    return () => {
      window.cancelAnimationFrame(raf);
      window.removeEventListener("resize", updatePosition);
      window.removeEventListener("scroll", updatePosition, true);
    };
  }, [open, useSheet, align]);

  function chooseImmediate(v: DateRangeValue) {
    onChange(v);
    setOpen(false);
  }

  function handleDayClick(key: string) {
    if (key > today) return;
    if (!pickingEnd || !from) {
      // First click starts a new range selection
      setFrom(key);
      setTo(key);
      setDraftPreset(`CUSTOM:${key}:${key}`);
      setPickingEnd(true);
      return;
    }
    // Second click completes the range (auto-orders earlier/later date)
    const start = key < from ? key : from;
    const end = key < from ? from : key;
    setFrom(start);
    setTo(end);
    setDraftPreset(`CUSTOM:${start}:${end}`);
    setPickingEnd(false);
  }

  function shiftMonth(delta: number) {
    const next = new Date(viewYear, viewMonth + delta, 1);
    setViewYear(next.getFullYear());
    setViewMonth(next.getMonth());
  }

  const canGoNextMonth = useMemo(() => {
    const nextFirst = new Date(viewYear, viewMonth + 1, 1);
    return toLocalDateKey(nextFirst) <= today;
  }, [viewYear, viewMonth, today]);

  const calendarCells = useMemo(
    () => buildCalendarMonth(viewYear, viewMonth, today),
    [viewYear, viewMonth, today],
  );

  // Preview range while hovering after 1st click
  const previewStart = useMemo(() => {
    if (pickingEnd && from && hoverDate && hoverDate <= today) {
      return hoverDate < from ? hoverDate : from;
    }
    return from;
  }, [pickingEnd, from, hoverDate, today]);

  const previewEnd = useMemo(() => {
    if (pickingEnd && from && hoverDate && hoverDate <= today) {
      return hoverDate < from ? from : hoverDate;
    }
    return to;
  }, [pickingEnd, from, hoverDate, today]);

  const customValid = !!from && !!to && from <= to;
  const selectedDaysCount = customValid ? countInclusiveDays(from, to) : 0;
  const boundsHint = formatBoundsHint(value, now, loc);

  const panel = (
    <div className="flex flex-col gap-3.5 sm:grid sm:grid-cols-[185px_1fr] sm:gap-4">
      {/* Left / Top Column: Presets + Monthly Chips */}
      <div className="flex flex-col justify-between gap-3 sm:border-r sm:border-[#EEF2F7] sm:pr-3.5">
        <div>
          <p className="mb-1.5 text-[10.5px] font-bold tracking-wider text-[#94A3B8] uppercase sm:px-1.5">
            {T.quick}
          </p>
          <div className="grid grid-cols-3 gap-1.5 sm:flex sm:flex-col sm:gap-0.5">
            {(hideAllOption ? PRESETS.filter((p) => p.value !== "ALL") : PRESETS).map((p) => {
              const active = draftPreset === p.value;
              return (
                <button
                  key={p.value}
                  type="button"
                  onClick={() => chooseImmediate(p.value)}
                  className={cn(
                    "flex h-9 items-center justify-center gap-1.5 rounded-xl border px-2.5 text-[12px] font-semibold transition sm:h-8 sm:w-full sm:justify-between sm:rounded-lg sm:border-transparent sm:px-2.5",
                    active
                      ? "border-[#007AFF]/35 bg-[#E6F2FF] text-[#007AFF]"
                      : "border-[#E6ECF5] bg-[#F8FAFC] text-[#334155] hover:bg-slate-100 sm:bg-transparent",
                  )}
                >
                  <span className="truncate sm:hidden">{loc === "en" ? p.shortLabelEn : p.shortLabel}</span>
                  <span className="hidden truncate sm:inline">{loc === "en" ? p.labelEn : p.label}</span>
                  {active && <Check className="hidden h-3.5 w-3.5 shrink-0 sm:inline" />}
                </button>
              );
            })}
          </div>
        </div>

        {/* Monthly Quick Selector */}
        <div>
          <p className="mb-1.5 text-[10.5px] font-bold tracking-wider text-[#94A3B8] uppercase sm:px-1.5">
            {T.pickMonth}
          </p>
          <div className="-mx-1 flex gap-1.5 overflow-x-auto px-1 pb-0.5 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden sm:mx-0 sm:grid sm:max-h-[138px] sm:grid-cols-2 sm:overflow-y-auto sm:px-0">
            {displayMonths.map((ym) => {
              const v = `MONTH:${ym}`;
              const active = draftPreset === v;
              return (
                <button
                  key={ym}
                  type="button"
                  onClick={() => chooseImmediate(v)}
                  className={cn(
                    "shrink-0 rounded-xl border px-2.5 py-1.5 text-[11.5px] font-semibold transition sm:rounded-lg sm:px-2 sm:py-1 text-center",
                    active
                      ? "border-[#007AFF] bg-[#007AFF] text-white shadow-2xs"
                      : "border-[#E6ECF5] bg-white text-[#334155] hover:border-blue-300 hover:bg-[#F8FAFC]",
                  )}
                >
                  {ym === currentYM ? T.thisMonth : formatShortMonthLabel(ym, loc)}
                </button>
              );
            })}
          </div>
        </div>
      </div>

      {/* Right / Main Area: Interactive Visual Calendar + Selected Range Footer */}
      <div className="flex flex-col justify-between">
        <div>
          {/* Calendar Month Header */}
          <div className="mb-2 flex items-center justify-between rounded-xl bg-[#F8FAFC] px-2 py-1.5">
            <button
              type="button"
              onClick={() => shiftMonth(-1)}
              aria-label={T.prevMonth}
              className="flex h-7 w-7 items-center justify-center rounded-lg border border-[#E6ECF5] bg-white text-[#334155] shadow-2xs transition hover:bg-slate-50 active:scale-95"
            >
              <ChevronLeft className="h-4 w-4" />
            </button>

            <div className="text-center">
              <p className="text-[13px] font-bold text-[#0F172A]">
                {formatMonthLabel(`${viewYear}-${String(viewMonth + 1).padStart(2, "0")}`, loc)}
              </p>
              <p className="text-[10px] font-medium text-[#64748B]">
                {pickingEnd ? T.tapEnd : T.tapStartEnd}
              </p>
            </div>

            <button
              type="button"
              disabled={!canGoNextMonth}
              onClick={() => shiftMonth(1)}
              aria-label={T.nextMonth}
              className="flex h-7 w-7 items-center justify-center rounded-lg border border-[#E6ECF5] bg-white text-[#334155] shadow-2xs transition hover:bg-slate-50 active:scale-95 disabled:opacity-35"
            >
              <ChevronRight className="h-4 w-4" />
            </button>
          </div>

          {/* Weekday Headers */}
          <div className="grid grid-cols-7 text-center text-[10.5px] font-semibold text-[#94A3B8]">
            {T.weekdays.map((wd) => (
              <span key={wd} className="py-1">
                {wd}
              </span>
            ))}
          </div>

          {/* Interactive 7-Col Day Grid */}
          <div
            className="mt-0.5 grid grid-cols-7 gap-y-1"
            onMouseLeave={() => setHoverDate(null)}
          >
            {calendarCells.map((cell) => {
              const isStart = Boolean(previewStart && cell.key === previewStart);
              const isEnd = Boolean(previewEnd && cell.key === previewEnd);
              const inRange = Boolean(
                previewStart &&
                  previewEnd &&
                  cell.key > previewStart &&
                  cell.key < previewEnd,
              );
              const isSingle = isStart && isEnd;

              return (
                <div
                  key={cell.key}
                  className={cn(
                    "relative flex h-9 items-center justify-center sm:h-8.5",
                    inRange && "bg-[#E6F2FF]",
                    isStart && !isSingle && "rounded-l-xl bg-gradient-to-r from-transparent via-[#E6F2FF] to-[#E6F2FF]",
                    isEnd && !isSingle && "rounded-r-xl bg-gradient-to-l from-transparent via-[#E6F2FF] to-[#E6F2FF]",
                  )}
                >
                  <button
                    type="button"
                    disabled={cell.disabled}
                    onMouseEnter={() => pickingEnd && setHoverDate(cell.key)}
                    onClick={() => handleDayClick(cell.key)}
                    className={cn(
                      "relative z-10 flex h-8.5 w-8.5 items-center justify-center rounded-xl text-[12.5px] font-semibold tabular-nums transition sm:h-8 sm:w-8 sm:text-[12px]",
                      cell.disabled && "cursor-not-allowed opacity-30",
                      isStart || isEnd
                        ? "bg-[#007AFF] font-bold text-white shadow-[0_2px_8px_rgba(0,122,255,0.35)]"
                        : inRange
                          ? "text-[#0051D5] hover:bg-[#CCE4FF]/60"
                          : cell.inMonth
                            ? "text-[#0F172A] hover:bg-slate-100"
                            : "text-[#94A3B8] hover:bg-slate-50",
                      cell.isToday && !isStart && !isEnd && "ring-1.5 ring-[#007AFF]/60 font-bold text-[#007AFF]",
                    )}
                  >
                    {cell.day}
                  </button>
                </div>
              );
            })}
          </div>
        </div>

        {/* Selected Range Summary & Apply Bar */}
        <div className="mt-3 flex flex-col gap-2 border-t border-[#EEF2F7] pt-3">
          <div className="flex items-center justify-between gap-2 rounded-xl border border-[#EEF2F7] bg-[#F8FAFC] px-3 py-2 text-[11.5px]">
            <div className="min-w-0">
              <span className="block text-[10px] font-semibold tracking-wide text-[#94A3B8] uppercase">
                {T.selected}
              </span>
              <span className="block truncate font-semibold text-[#0F172A]">
                {customValid
                  ? from === to
                    ? `${formatDayLabel(from, true, loc)} (${T.days(1)})`
                    : `${formatDayLabel(from, from.slice(0, 4) !== to.slice(0, 4), loc)} – ${formatDayLabel(to, true, loc)} (${T.days(selectedDaysCount)})`
                  : draftPreset === "ALL"
                    ? T.allTime
                    : T.pickOnCalendar}
              </span>
            </div>
            {(from || to) && (
              <button
                type="button"
                title={T.reset30}
                onClick={() => chooseImmediate("LAST_30_DAYS")}
                className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-[#E6ECF5] bg-white text-[#64748B] hover:text-[#0F172A]"
              >
                <RotateCcw className="h-3.5 w-3.5" />
              </button>
            )}
          </div>

          <div className="flex items-center justify-end gap-2">
            <button
              type="button"
              onClick={() => setOpen(false)}
              className="h-9 flex-1 rounded-xl border border-[#E2E8F0] bg-white px-3 text-[12.5px] font-semibold text-[#475569] transition hover:bg-slate-50 sm:h-8 sm:flex-none sm:text-[12px]"
            >
              {T.cancel}
            </button>
            <button
              type="button"
              disabled={!customValid && draftPreset !== "ALL"}
              onClick={() => {
                if (draftPreset.startsWith("CUSTOM:") && customValid) {
                  chooseImmediate(`CUSTOM:${from}:${to}`);
                } else if (customValid) {
                  chooseImmediate(draftPreset);
                } else if (draftPreset === "ALL") {
                  chooseImmediate("ALL");
                }
              }}
              className="h-9 flex-[1.4] rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white shadow-[0_2px_8px_rgba(0,122,255,0.28)] transition hover:bg-[#0062CC] disabled:opacity-40 sm:h-8 sm:flex-none sm:text-[12px]"
            >
              {T.apply}
            </button>
          </div>
        </div>
      </div>
    </div>
  );

  return (
    <div ref={boxRef} className={cn("relative", !forceSheet && !showOnPhone && "max-sm:hidden", className)}>
      {renderTrigger ? (
        renderTrigger({
          open,
          toggle: () => setOpen((o) => !o),
          label: dateRangeLabel(value, now, loc),
        })
      ) : (
        <button
          type="button"
          aria-haspopup="dialog"
          aria-expanded={open}
          onClick={() => setOpen((o) => !o)}
          className={cn(
            "group inline-flex h-9 items-center justify-between gap-2 rounded-xl border bg-white px-2.5 text-[12.5px] font-semibold text-[#0F172A] shadow-2xs transition",
            open
              ? "border-[#007AFF] ring-3 ring-[#007AFF]/12"
              : "border-[#DCE3EE] hover:border-blue-300 hover:bg-[#FAFCFF]",
          )}
        >
          <span className="flex min-w-0 items-center gap-2">
            <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-lg bg-[#E6F2FF] text-[#007AFF] transition group-hover:bg-[#007AFF] group-hover:text-white">
              <CalendarDays className="h-3.5 w-3.5" />
            </span>
            <span className="truncate whitespace-nowrap">{dateRangeLabel(value, now, loc)}</span>
            {boundsHint && (
              <span className="hidden rounded-md bg-slate-100 px-1.5 py-0.5 text-[10.5px] font-medium text-[#64748B] md:inline">
                {boundsHint}
              </span>
            )}
          </span>
          <ChevronDown className={cn("h-3.5 w-3.5 shrink-0 text-[#94A3B8] transition", open && "rotate-180 text-[#007AFF]")} />
        </button>
      )}

      {open &&
        !useSheet &&
        typeof document !== "undefined" &&
        createPortal(
          <div
            ref={panelRef}
            role="dialog"
            aria-label={T.pickRange}
            style={{
              top: pos ? `${pos.top}px` : "-9999px",
              left: pos ? `${pos.left}px` : "-9999px",
              width: pos ? `${pos.width}px` : "min(540px, calc(100vw - 24px))",
            }}
            className="fixed z-[130] max-h-[calc(100dvh-24px)] overflow-y-auto rounded-2xl border border-[#E2E8F0] bg-white p-3.5 shadow-[0_18px_48px_rgba(15,23,42,0.16)]"
          >
            {panel}
          </div>,
          document.body,
        )}

      {open &&
        useSheet &&
        createPortal(
          <div
            className="fixed inset-0 z-[130] flex items-end bg-slate-950/40 backdrop-blur-[2px]"
            onClick={() => setOpen(false)}
          >
            <div
              ref={panelRef}
              role="dialog"
              aria-modal="true"
              aria-label={T.pickRange}
              onClick={(e) => e.stopPropagation()}
              className="max-h-[90dvh] w-full overflow-y-auto overscroll-contain rounded-t-3xl border-t border-white/60 bg-white px-4 pt-2.5 pb-[max(1rem,env(safe-area-inset-bottom))] shadow-2xl"
            >
              <div className="mx-auto mb-2.5 h-1.5 w-10 rounded-full bg-slate-200" aria-hidden="true" />
              <div className="mb-3 flex items-center justify-between">
                <div>
                  <p className="text-[15px] font-bold text-[#0F172A]">{T.sheetTitle}</p>
                  <p className="text-[11.5px] text-[#64748B]">{T.sheetSub}</p>
                </div>
                <button
                  type="button"
                  onClick={() => setOpen(false)}
                  aria-label={T.close}
                  className="flex h-8 w-8 items-center justify-center rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] text-[#64748B] hover:text-[#0F172A]"
                >
                  <X className="h-4 w-4" />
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
