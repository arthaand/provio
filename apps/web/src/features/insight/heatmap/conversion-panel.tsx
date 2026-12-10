"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import {
  BarChart3,
  CalendarClock,
  CalendarDays,
  ChevronDown,
  Clock,
  Coins,
  Download,
  Filter,
  Info,
  Layers,
  Lightbulb,
  Maximize2,
  MousePointerClick,
  Package,
  ShoppingCart,
  Target,
  type LucideIcon,
} from "lucide-react";
import { useMemo, useState, type ReactNode } from "react";
import { conversionOf, fmt, gradientOf, tickScale, type HeatmapPeriods } from "@/features/insight/heatmap/config";
import { cellOf, ConversionMatrix, MIN_CLICKS, rateOf, rateText, type Count, type MatrixCell, type MatrixRow, type Mode } from "@/features/insight/heatmap/conversion-matrix";
import {
  addDays,
  CARD,
  CONTROL,
  coverage,
  FullPage,
  growth,
  Kpi,
  Message,
  percent,
  PeriodPicker,
  pointChange,
  rangeLabel,
  Skeleton,
  StaleNotice,
  staleSince,
  ZoomControl,
} from "@/features/insight/heatmap/shared";
import { api, errorMessage } from "@/lib/api/client";
import { useSession } from "@/lib/auth/session";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { escapeCsvCell } from "@/lib/utils/csv-sanitize";
import { cn, formatNumber } from "@/lib/utils/format";

// Contract of /api/v1/insight/heatmap/conversion (services/api/internal/insight/conversion.go).
type Ranked = { label: string; value: number };
type ConversionRow = Count & { key: string; label: string; sub: string; image_url: string; days: Count[] };
type ConversionReport = HeatmapPeriods & {
  note: string;
  categories: string[];
  daily: (Count & { date: string; has_hours: boolean; hours: Count[] })[];
  hourly_days: number;
  click_days: number;
  by_category: ConversionRow[];
  by_product: ConversionRow[];
  products: number;
  top_hours: Ranked[];
  top_days: Ranked[];
  insights: { tone: string; text: string }[];
};

type ViewId = "grid" | "hour" | "day" | "category" | "product";
const VIEWS: { id: ViewId; label: string; icon: LucideIcon }[] = [
  { id: "grid", label: "Heat Map (Tanggal × Jam)", icon: CalendarDays },
  { id: "hour", label: "Per Jam (Rata-rata)", icon: BarChart3 },
  { id: "day", label: "Per Hari", icon: CalendarClock },
  { id: "category", label: "Per Kategori", icon: Layers },
  { id: "product", label: "Per Produk", icon: Package },
];

const PALETTE = "spectrum";
const WEEKDAYS = ["Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu", "Minggu"];
const HOURS = Array.from({ length: 24 }, (_, h) => h);
const hourLabel = (h: number) => `${String(h).padStart(2, "0")}:00 – ${String(h + 1).padStart(2, "0")}:00`;
const day = (iso: string, options: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat("id-ID", { ...options, timeZone: "UTC" }).format(new Date(`${iso}T00:00:00Z`));
const shortDay = (iso: string) => day(iso, { day: "numeric", month: "short" });
const fullDay = (iso: string) => day(iso, { weekday: "long", day: "numeric", month: "short", year: "numeric" });
/** Monday = 0. */
const weekday = (iso: string) => (new Date(`${iso}T00:00:00Z`).getUTCDay() + 6) % 7;

const add = (a: Count, b: Count): Count => ({ clicks: a.clicks + b.clicks, ad_orders: a.ad_orders + b.ad_orders, orders: a.orders + b.orders });
const sum = (list: Count[]) => list.reduce(add, { clicks: 0, ad_orders: 0, orders: 0 });

type Table = { head: string; columns: string[]; rows: MatrixRow[]; average: string; minCell: number; labelWidth: number; rowHeight: number; storeOrders: boolean };

function tableOf(d: ConversionReport, view: ViewId, mode: Mode): Table {
  if (view === "day") {
    const weeks = new Map<string, (MatrixCell | null)[]>();
    for (const x of d.daily) {
      const monday = addDays(x.date, -weekday(x.date));
      if (!weeks.has(monday)) weeks.set(monday, Array.from({ length: 7 }, () => null));
      weeks.get(monday)![weekday(x.date)] = { ...x, title: fullDay(x.date), caption: shortDay(x.date) };
    }
    return {
      head: "Minggu",
      columns: WEEKDAYS,
      average: "Rata-rata CR",
      minCell: 78,
      labelWidth: 132,
      rowHeight: 66,
      storeOrders: true,
      rows: [...weeks].map(([monday, cells]) => ({
        key: monday,
        label: `${shortDay(monday)} – ${shortDay(addDays(monday, 6))}`,
        total: sum(cells.filter((c) => c !== null)),
        cells,
      })),
    };
  }
  if (view === "category" || view === "product") {
    const list = view === "category" ? d.by_category : d.by_product;
    return {
      head: view === "category" ? "Kategori" : "Produk (SKU Induk)",
      columns: d.daily.map((x) => shortDay(x.date)),
      average: "Rata-rata CR",
      minCell: 46,
      labelWidth: 220,
      rowHeight: 46,
      storeOrders: false,
      rows: list.map((r) => ({
        key: r.key,
        label: r.label,
        sub: view === "product" ? r.sub || "Iklan tanpa SKU terhubung" : `${formatNumber(r.clicks)} klik`,
        image: r.image_url,
        total: r,
        cells: r.days.map((c, i) => ({ ...c, title: fullDay(d.daily[i].date) })),
      })),
    };
  }
  return {
    head: "Tanggal",
    columns: HOURS.map((h) => String(h).padStart(2, "0")),
    average: "Rata-rata CR",
    minCell: 27,
    labelWidth: 104,
    rowHeight: 34,
    storeOrders: true,
    rows: d.daily.map((x) => ({
      key: x.date,
      label: day(x.date, { weekday: "short", day: "numeric", month: "short" }),
      total: x,
      cells: x.hours.map((c, h) => ({ ...c, title: `${day(x.date, { day: "numeric", month: "short", year: "numeric" })}, ${hourLabel(h)}`, noClicks: mode === "orders" || !x.has_hours })),
    })),
  };
}

/** Each hour over the whole period: conversion, or store orders per active day. */
function hoursOf(d: ConversionReport, mode: Mode) {
  const activeDays = d.daily.filter((x) => x.orders > 0).length;
  return HOURS.map((h) => {
    const count = sum(d.daily.filter((x) => mode === "orders" || x.has_hours).map((x) => x.hours[h]));
    const value = mode === "orders" ? (activeDays > 0 ? count.orders / activeDays : null) : cellOf(count, mode);
    return { h, count, value };
  });
}

const decimal = (v: number) => v.toLocaleString("id-ID", { maximumFractionDigits: 1 });

/** The Conversion Rate tab of the Heat Map; `nav` is the page's category tabs. */
export function ConversionPanel({ period, setPeriod, nav }: { period: { from: string; to: string }; setPeriod: (v: { from: string; to: string }) => void; nav: ReactNode }) {
  const me = useSession();
  const { activeStore, selectedStoreScope } = useSellerStores();
  const [category, setCategory] = useState("");
  const [view, setView] = useState<ViewId>("grid");
  const [zoom, setZoom] = useState(1);
  const [expanded, setExpanded] = useState(false);

  const noStore = selectedStoreScope === "NONE";
  const params = {
    from: period.from,
    to: period.to,
    category: category || undefined,
    store_id: selectedStoreScope !== "ALL" && !noStore ? activeStore?.id || selectedStoreScope : undefined,
  };
  const query = useQuery({
    queryKey: ["provio-heatmap-conversion", me.user_id, me.merchant_id, selectedStoreScope, params],
    queryFn: () => api<ConversionReport>("/insight/heatmap/conversion", { query: params }),
    enabled: !noStore,
    placeholderData: keepPreviousData,
  });
  const d = query.data;

  // Clicks per hour come from Shopee with the hourly sync. Until then the two
  // hourly views show store orders, never a guessed conversion.
  const hourly = view === "grid" || view === "hour";
  const mode: Mode = hourly && d?.hourly_days === 0 ? "orders" : "conversion";
  const table = useMemo(() => (d && view !== "hour" ? tableOf(d, view, mode) : null), [d, view, mode]);
  const hours = useMemo(() => (d && view === "hour" ? hoursOf(d, mode) : null), [d, view, mode]);
  const values = useMemo(() => {
    if (hours) return hours.map((x) => x.value).filter((v) => v !== null);
    return (table?.rows ?? []).flatMap((r) => r.cells.map((c) => (c ? cellOf(c, mode) : null))).filter((v) => v !== null);
  }, [table, hours, mode]);
  const scale = useMemo(() => tickScale(values, PALETTE, mode === "orders" && view === "grid"), [values, mode, view]);
  const legendTitle = mode === "conversion" ? "Conversion Rate (%)" : view === "hour" ? "Pesanan toko per hari" : "Jumlah pesanan toko";
  const tick = (v: number) => (mode === "conversion" ? percent(v) : decimal(v));

  function exportCSV() {
    if (!d) return;
    const head = ["Klik Iklan", "Pesanan Iklan", "Conversion Rate (%)", "Pesanan Toko"];
    // A count that is unknown stays empty instead of 0.
    const line = (c: Count, clicks = true, orders = true) => [clicks ? c.clicks : "", clicks ? c.ad_orders : "", clicks ? (rateOf(c)?.toFixed(2) ?? "") : "", orders ? c.orders : ""];
    const lines: unknown[][] = table
      ? [[table.head, "Kode", "Waktu", ...head], ...table.rows.flatMap((r) => r.cells.flatMap((c) => (c ? [[r.label, view === "product" ? (r.sub ?? "") : "", c.title, ...line(c, !c.noClicks, table.storeOrders)]] : [])))]
      : [["Jam", ...head], ...(hours ?? []).map((x) => [hourLabel(x.h), ...line(x.count, mode === "conversion")])];
    const blob = new Blob(["﻿" + lines.map((l) => l.map((v) => escapeCsvCell(v)).join(",")).join("\n")], { type: "text/csv;charset=utf-8" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = `conversion-${view}-${d.from}-${d.to}.csv`;
    a.click();
    URL.revokeObjectURL(a.href);
  }

  const vs = d ? `vs ${rangeLabel(d.previous_from, d.previous_to)}` : "";
  const ads = d?.previous_ads;

  const tabs = (
    <nav aria-label="Tampilan conversion rate" className="flex max-w-full gap-2 overflow-x-auto pb-1">
      {VIEWS.map((v) => (
        <button
          key={v.id}
          type="button"
          aria-pressed={view === v.id}
          onClick={() => setView(v.id)}
          className={cn(
            "inline-flex h-10 shrink-0 items-center gap-2 rounded-xl px-4 text-[13px] font-semibold whitespace-nowrap transition focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-[#0B1437]",
            view === v.id ? "border border-[#1652F0] bg-[#EAF0FE] text-[#1652F0]" : "border border-[#E3EAF6] bg-white text-[#22315C] hover:bg-[#F7F9FF]",
          )}
        >
          <v.icon className="h-4.5 w-4.5" />
          {v.label}
        </button>
      ))}
    </nav>
  );

  const chart = (fill: boolean, size: number) => {
    if (query.isError) return <Message bare title="Conversion rate gagal dimuat" text={errorMessage(query.error)} onRetry={() => void query.refetch()} />;
    if (!d) return <div className={cn("animate-pulse bg-[#EEF2F8]", fill ? "flex-1" : "h-[520px]")} aria-label="Memuat conversion rate" />;
    if (values.length === 0)
      return (
        <Message
          bare
          title="Belum ada data conversion rate"
          text={`Tidak ada iklan dengan minimal ${MIN_CLICKS} klik pada ${rangeLabel(d.from, d.to)}${category ? ` untuk kategori ${category}` : ""}. Coba periode, toko, atau kategori lain.`}
        />
      );
    const notes = [
      d.note,
      view === "product" && d.products > d.by_product.length && `Menampilkan ${d.by_product.length} produk dengan klik terbanyak dari ${formatNumber(d.products)}.`,
      hourly && mode === "conversion" && d.hourly_days < d.click_days && `Klik per jam tersedia untuk ${d.hourly_days} dari ${d.click_days} hari; sisanya sedang ditarik bertahap dari Shopee.`,
      "Conversion rate = pesanan dari iklan ÷ klik iklan Shopee.",
    ].filter(Boolean);
    return (
      <div className={cn("transition-opacity", fill && "flex min-h-0 flex-1 flex-col", query.isPlaceholderData && "opacity-50")} aria-busy={query.isPlaceholderData}>
        {table && <ConversionMatrix {...table} mode={mode} scale={scale} zoom={size} fill={fill} />}
        {hours && (
          <HourBars
            fill={fill}
            zoom={size}
            hours={hours.map((x) => ({
              label: String(x.h).padStart(2, "0"),
              value: x.value,
              text: x.value === null ? "—" : mode === "conversion" ? rateText(x.value) : decimal(x.value),
              title:
                mode === "conversion"
                  ? `${hourLabel(x.h)}: ${formatNumber(x.count.ad_orders)} pesanan dari ${formatNumber(x.count.clicks)} klik iklan`
                  : `${hourLabel(x.h)}: ${formatNumber(x.count.orders)} pesanan toko selama periode ini`,
            }))}
            color={scale.color}
          />
        )}
        <p className="border-t border-[#E3EAF6] px-3 py-2 text-[11.5px] text-[#5B6B8C]">{notes.join(" ")}</p>
      </div>
    );
  };

  const legend = (
    <>
      <div className="h-full min-h-2.5 rounded-full" style={{ background: gradientOf(PALETTE) }} />
      <div className="mt-1 flex justify-between text-[11px] text-[#44527A] tabular-nums">
        {scale.ticks.map((t, i) => (
          <span key={i}>{i === 0 ? `≤ ${tick(t)}` : i === scale.ticks.length - 1 ? `≥ ${tick(t)}` : tick(t)}</span>
        ))}
      </div>
    </>
  );

  return (
    <>

          <section aria-label="Ringkasan periode" className={cn("grid grid-cols-1 gap-3 transition-opacity sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-5", query.isPlaceholderData && "opacity-50")}>
            <Kpi
              icon={MousePointerClick}
              label="Total Klik Iklan"
              value={d && formatNumber(d.current.clicks ?? 0)}
              change={growth(d?.current.clicks, ads?.clicks, Boolean(ads))}
              title={vs}
              sub={vs}
              hint="Shopee tidak membagikan jumlah pengunjung toko, jadi kunjungan diukur dari klik iklan."
            />
            <Kpi
              icon={ShoppingCart}
              label="Pesanan dari Iklan"
              value={d && formatNumber(d.current.ad_orders ?? 0)}
              change={growth(d?.current.ad_orders, ads?.ad_orders, Boolean(ads))}
              title={vs}
              sub={vs}
              hint={d && `Pesanan dalam 7 hari setelah klik iklan, menurut Shopee. Seluruh pesanan toko pada periode ini: ${formatNumber(d.current.orders ?? 0)}.`}
            />
            <Kpi icon={Filter} label="Conversion Rate" value={d && fmt(conversionOf(d.current), percent)} change={pointChange(d)} title={vs} sub={vs} highlight hint="Pesanan dari iklan ÷ klik iklan." />
            <Kpi icon={Coins} label="Revenue Toko" value={d && formatIDR(d.current.revenue ?? 0)} change={growth(d?.current.revenue, d?.previous?.revenue, Boolean(d?.previous))} title={vs} sub={vs} hint="Semua penjualan, termasuk yang bukan dari iklan." />
            <Kpi
              icon={Target}
              label="Profit Toko"
              value={d && formatIDR(d.current.profit ?? 0)}
              change={growth(d?.current.profit, d?.previous?.profit, Boolean(d?.previous))}
              title={vs}
              sub={vs}
              hint={d && `Sebelum iklan & operasional. HPP tersedia untuk ${coverage(d.current)} revenue.`}
            />
          </section>

          <StaleNotice from={d ? staleSince(d) : null} />
          {mode === "orders" && values.length > 0 && (
            <p role="status" className="flex items-start gap-2 rounded-xl border border-[#BFD3FE] bg-[#EFF4FF] px-3.5 py-2.5 text-[12.5px] text-[#1E3A8A]">
              <Info className="mt-px h-4 w-4 shrink-0" />
              <span>
                <strong>Klik iklan per jam belum tersinkron dari Shopee.</strong> Sementara ini warna menunjukkan jumlah pesanan toko per jam, dan kolom Rata-rata CR tetap
                conversion rate harian. Tampilan berganti ke conversion rate per jam setelah sinkronisasi iklan berikutnya.
              </span>
            </p>
          )}

          {nav}

          <div className="flex flex-wrap items-center justify-between gap-3">
            {tabs}
            <div className="flex items-center gap-2">
              <label className={cn(CONTROL, "relative pr-8")}>
                <Layers className="h-4 w-4 text-[#1652F0]" />
                <select aria-label="Kategori" value={category} onChange={(e) => setCategory(e.target.value)} className="max-w-[150px] cursor-pointer appearance-none truncate bg-transparent outline-none">
                  <option value="">Semua Kategori</option>
                  {[...new Set([...(d?.categories ?? []), ...(category ? [category] : [])])].map((c) => (
                    <option key={c} value={c}>
                      {c}
                    </option>
                  ))}
                </select>
                <ChevronDown className="pointer-events-none absolute right-2.5 h-4 w-4" />
              </label>
              <button type="button" onClick={exportCSV} disabled={!values.length || query.isPlaceholderData} title="Unduh CSV" aria-label="Unduh CSV" className={cn(CONTROL, "w-10 justify-center px-0 text-[#1652F0] disabled:opacity-40")}>
                <Download className="h-4.5 w-4.5" />
              </button>
            </div>
          </div>

          <div className="grid grid-cols-1 items-start gap-3 xl:grid-cols-[minmax(0,1fr)_300px]">
            <section className={cn(CARD, "min-w-0 overflow-hidden")}>
              <div className="flex items-center justify-between gap-3 border-b border-[#E3EAF6] py-2 pr-2 pl-3">
                <h2 className="min-w-0 truncate text-[13.5px] font-bold">{mode === "orders" ? "Pesanan Toko per Jam" : VIEWS.find((v) => v.id === view)!.label}</h2>
                <div className="flex shrink-0 items-center gap-2">
                  <ZoomControl zoom={zoom} setZoom={setZoom} />
                  <button
                    type="button"
                    onClick={() => setExpanded(true)}
                    title="Perbesar satu halaman penuh"
                    className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[#1652F0] px-2.5 text-[12px] font-semibold text-white hover:bg-[#0F43CB] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#1652F0]"
                  >
                    <Maximize2 className="h-3.5 w-3.5" /> Perbesar
                  </button>
                </div>
              </div>
              {chart(false, zoom)}
            </section>
            <aside className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-1">
              <Ranking
                icon={Clock}
                title={d?.hourly_days === 0 ? "Pesanan Terbanyak (Jam)" : "CR Tertinggi (Jam)"}
                items={d?.top_hours}
                text={(v) => (d?.hourly_days === 0 ? formatNumber(v) : rateText(v))}
                empty="Belum ada jam dengan klik yang cukup."
              />
              <Ranking icon={CalendarDays} title="CR Tertinggi (Hari)" items={d?.top_days} text={rateText} empty="Belum ada hari dengan klik yang cukup." />
            </aside>
          </div>

          <div className="grid grid-cols-1 gap-3 lg:grid-cols-[minmax(300px,2fr)_3fr]">
            <section className={cn(CARD, "p-4")}>
              <h2 className="text-[13.5px] font-bold">{legendTitle}</h2>
              <div className="mt-3">
                <div className="h-6">{values.length > 0 && legend}</div>
              </div>
              <p className="mt-6 flex items-center gap-1.5 text-[11.5px] text-[#5B6B8C]">
                <span className="h-3 w-3 shrink-0 rounded-sm border border-[#D5DEEE] bg-[#EEF2F8]" />
                {mode === "orders" ? "Tidak ada pesanan" : `Tidak ada data, atau kurang dari ${MIN_CLICKS} klik`}
              </p>
            </section>
            <section className="rounded-2xl border border-[#D9DEFF] bg-[#EEF0FF] p-4">
              <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#1652F0]">
                <Lightbulb className="h-5 w-5" /> Insight
              </h2>
              {!d ? (
                <Skeleton lines={3} />
              ) : d.insights.length === 0 ? (
                <p className="mt-2 text-[12.5px] text-[#44527A]">Belum ada pola yang bisa disimpulkan dari periode ini.</p>
              ) : (
                <ul className="mt-2 list-disc space-y-1 pl-8 text-[13px] leading-relaxed">
                  {d.insights.map((i) => (
                    <li key={i.text}>{i.text}</li>
                  ))}
                </ul>
              )}
            </section>
          </div>
      {expanded && (
        <FullPage
          title={mode === "orders" ? "Pesanan Toko per Jam" : "Conversion Rate Heat Map"}
          subtitle={[d ? rangeLabel(d.from, d.to) : "", activeStore?.storeName ?? "Semua toko", category].filter(Boolean).join(" · ")}
          legend={<div className="hidden w-[270px] md:block">{values.length > 0 && legend}</div>}
          controls={
            <>
              {tabs}
              <PeriodPicker value={period} onChange={setPeriod} />
            </>
          }
          onClose={() => setExpanded(false)}
        >
          {(size) => chart(true, size)}
        </FullPage>
      )}
    </>
  );
}

function HourBars({ hours, color, fill, zoom }: { hours: { label: string; value: number | null; text: string; title: string }[]; color: (v: number) => string; fill: boolean; zoom: number }) {
  const max = Math.max(...hours.map((h) => h.value ?? 0));
  return (
    <div className={cn("overflow-x-auto px-3 pt-4 pb-2", fill && "min-h-0 flex-1")}>
      <ol className={cn("flex gap-1", fill ? "h-full" : "h-[420px]")} style={{ minWidth: hours.length * 38 * zoom, width: `${100 * Math.max(1, zoom)}%` }}>
        {hours.map((h) => (
          <li key={h.label} title={h.title} aria-label={h.title} className="flex h-full min-w-0 flex-1 flex-col items-center gap-1">
            <span className="flex w-full min-h-0 flex-1 flex-col items-center justify-end">
              <span className="mb-1 text-[10.5px] font-semibold tabular-nums">{h.text}</span>
              <span className="w-full rounded-t-md" style={{ height: `${max > 0 ? ((h.value ?? 0) / max) * 88 : 0}%`, backgroundColor: h.value === null ? "#EEF2F8" : color(h.value) }} />
            </span>
            <span className="text-[12px] font-bold">{h.label}</span>
          </li>
        ))}
      </ol>
    </div>
  );
}

function Ranking({ icon: Icon, title, items, text, empty }: { icon: LucideIcon; title: string; items?: Ranked[]; text: (v: number) => string; empty: string }) {
  return (
    <section className={cn(CARD, "p-4")}>
      <h2 className="flex items-center gap-2 text-[15px] font-bold">
        <Icon className="h-5 w-5 text-[#1652F0]" /> {title}
      </h2>
      {!items ? (
        <Skeleton lines={3} />
      ) : items.length === 0 ? (
        <p className="mt-3 text-[12.5px] text-[#5B6B8C]">{empty}</p>
      ) : (
        <ol className="mt-2 divide-y divide-[#E9EEF8]">
          {items.map((x, i) => (
            <li key={x.label} className="flex items-center gap-3 py-2 text-[13px]">
              <span className={cn("flex h-6 w-6 shrink-0 items-center justify-center rounded-full text-[11.5px] font-bold", i === 0 ? "bg-[#FACC15]" : "bg-[#DDE3F0]")}>{i + 1}</span>
              <span className="flex-1">{x.label}</span>
              <span className="font-bold tabular-nums">{text(x.value)}</span>
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}
