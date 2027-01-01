"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowUp,
  BarChart3,
  Box,
  CalendarDays,
  ChevronDown,
  Coins,
  Download,
  Flame,
  Info,
  Maximize2,
  MousePointerClick,
  Percent,
  Settings2,
  ShoppingBag,
  ShoppingCart,
  Sparkles,
  TrendingDown,
  TrendingUp,
  Trophy,
  type LucideIcon,
} from "lucide-react";
import { useId, useRef, useState } from "react";
import {
  COLUMN_LABEL,
  columnsOf,
  conversionOf,
  DETAILS,
  fmt,
  gradientOf,
  hasHours,
  metricById,
  METRICS,
  PALETTES,
  PERIODS,
  ROW_LABEL,
  TABS,
  type ColumnDim,
  type HeatmapGrid,
  type HeatmapOverview,
  type Metric,
  type PaletteId,
  type RowDim,
  type ScaleMode,
} from "@/features/insight/heatmap/config";
import { ConversionPanel } from "@/features/insight/heatmap/conversion-panel";
import { HeatGrid, useHeatScale } from "@/features/insight/heatmap/heat-grid";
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
  Popover,
  rangeLabel,
  Skeleton,
  StaleNotice,
  staleSince,
  StoreSelect,
  todayISO,
  ZoomControl,
} from "@/features/insight/heatmap/shared";
import { api, errorMessage } from "@/lib/api/client";
import { useCan, useSession } from "@/lib/auth/session";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { escapeCsvCell } from "@/lib/utils/csv-sanitize";
import { useLocale } from "@/lib/i18n";
import { cn, formatDateTime, formatNumber } from "@/lib/utils/format";
import { AutoMobilePageHero } from "@/components/enterprise/mobile-page-hero";

const EXPLORE: { metric: string; title: string; text: string; row?: RowDim }[] = [
  { metric: "margin", title: "Profit Margin", text: "Margin per produk & waktu" },
  { metric: "conversion_tab", title: "Conversion Rate", text: "Konversi per tanggal & jam" },
  { metric: "stock_out", title: "Stock Movement", text: "Pergerakan stok per SKU", row: "variant" },
  { metric: "return_rate", title: "Return Rate", text: "Tingkat retur per produk" },
  { metric: "roas", title: "ROAS Iklan", text: "Efektivitas iklan per waktu" },
  { metric: "repeat_rate", title: "Customer Retention", text: "Pembeli berulang per waktu" },
  { metric: "geo_revenue", title: "Geografis", text: "Performa per wilayah" },
  { metric: "process_time", title: "Shipping", text: "Kinerja ekspedisi per hari" },
  { metric: "purchase_value", title: "Supplier", text: "Pembelian per supplier" },
];

export function HeatmapView({ initialConversion = false }: { initialConversion?: boolean }) {
  const { tr } = useLocale();
  const me = useSession();
  const canInventory = useCan("inventory:read");
  const { activeStore, selectedStoreScope } = useSellerStores();

  const navRef = useRef<HTMLElement>(null);
  const [conversion, setConversion] = useState(initialConversion);
  const [period, setPeriod] = useState(() => ({ from: addDays(todayISO(), -13), to: todayISO() }));
  const [metricId, setMetricId] = useState("revenue");
  const [rowDim, setRowDim] = useState<RowDim>("product");
  const [wantedColumn, setColumnDim] = useState<ColumnDim>("day");
  const [limit, setLimit] = useState(10);
  const [palette, setPalette] = useState<PaletteId>("spectrum");
  const [mode, setMode] = useState<ScaleMode>("rank");
  const [zoom, setZoom] = useState(1);
  const [expanded, setExpanded] = useState(false);

  const metric = metricById(metricId);
  // Data without hours falls back to days; the choice returns with the next hourly heatmap.
  const columnDim = columnsOf(metric.source).includes(wantedColumn) ? wantedColumn : "week";
  // Stock and purchasing follow the inventory permission, as in the API.
  const metrics = METRICS.filter((m) => canInventory || (m.source !== "stock" && m.source !== "purchase"));
  const tabs = TABS.filter((t) => t.id === "conversion" || metrics.some((m) => m.tab === t.id));
  const tabMetrics = metrics.filter((m) => m.tab === metric.tab);

  /** The Conversion Rate tab has its own view; the address keeps it linkable. */
  function showConversion(on: boolean) {
    setConversion(on);
    window.history.replaceState(null, "", on ? "/insight/heatmap?tab=conversion" : "/insight/heatmap");
  }

  function choose(next: Metric, row?: RowDim) {
    if (conversion) showConversion(false);
    setMetricId(next.id);
    setRowDim(row ?? (next.rows.includes(rowDim) && next.tab === metric.tab ? rowDim : next.rows[0]));
  }

  const noStore = selectedStoreScope === "NONE";
  const storeId = selectedStoreScope !== "ALL" && !noStore ? activeStore?.id || selectedStoreScope : undefined;
  const scope = { from: period.from, to: period.to, store_id: storeId };
  const gridParams = { ...scope, source: metric.source, row: rowDim, column: columnDim, rank: metric.rank, limit };

  const overviewQuery = useQuery({
    queryKey: ["provio-heatmap-overview", me.user_id, me.merchant_id, selectedStoreScope, scope],
    queryFn: () => api<HeatmapOverview>("/insight/heatmap/overview", { query: scope }),
    enabled: !noStore && !conversion,
  });
  const gridQuery = useQuery({
    queryKey: ["provio-heatmap", me.user_id, me.merchant_id, selectedStoreScope, gridParams],
    queryFn: async () => ({ grid: await api<HeatmapGrid>("/insight/heatmap", { query: gridParams }), metricId: metric.id, rowDim, columnDim }),
    enabled: !noStore && !conversion,
    placeholderData: keepPreviousData,
  });

  const o = overviewQuery.data;
  // While another heatmap loads, the previous grid stays (dimmed) with its own metric.
  const shown = gridQuery.data;
  const grid = shown?.grid;
  const shownMetric = metricById(shown && gridQuery.isPlaceholderData ? shown.metricId : metric.id);
  const scale = useHeatScale(grid, shownMetric, mode, palette);

  function exportCSV() {
    if (!grid) return;
    const columns = grid.groups.flatMap((g) => g.columns);
    const details = DETAILS[metric.source];
    const lines = [
      [ROW_LABEL[rowDim], "Kode", "Waktu", metric.label, ...details.map((d) => d.label)],
      ...grid.cells.map((c) => [grid.rows[c.r].label, grid.rows[c.r].sub, columns[c.c].title, fmt(metric.value(c.m), metric.format), ...details.map((d) => d.text(c.m))]),
    ];
    const blob = new Blob(["﻿" + lines.map((l) => l.map((v) => escapeCsvCell(v)).join(",")).join("\n")], { type: "text/csv;charset=utf-8" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = `heatmap-${metric.id}-${rowDim}-${grid.from}-${grid.to}.csv`;
    a.click();
    URL.revokeObjectURL(a.href);
  }

  const staleFrom = o ? staleSince(o) : null;
  const vsPrevious = o ? `vs ${rangeLabel(o.previous_from, o.previous_to)}` : "";
  const revenueGrowth = growth(o?.current.revenue, o?.previous?.revenue, Boolean(o?.previous));

  const controls = (metricOptions: SelectOptions) => (
    <div className="grid grid-cols-2 items-end gap-2.5 sm:flex sm:flex-wrap sm:gap-3">
      <Select icon={BarChart3} label="Jenis Heatmap" value={metric.id} onChange={(v) => choose(metricById(v))} options={metricOptions} />
      <Select icon={Box} label="Dimensi Baris (Y)" value={rowDim} onChange={(v) => setRowDim(v as RowDim)} options={metric.rows.map((r) => [r, ROW_LABEL[r]])} />
      <Select icon={CalendarDays} label="Dimensi Kolom (X)" value={columnDim} onChange={(v) => setColumnDim(v as ColumnDim)} options={columnsOf(metric.source).map((c) => [c, COLUMN_LABEL[c]])} />
      <div className="col-span-2 min-w-0 sm:col-span-1">
        <p className="mb-1.5 text-[12px] font-semibold text-[#22315C]">Periode</p>
        <div className="flex h-10 w-full items-center rounded-xl border border-[#DCE5F5] bg-[#F1F5FE] p-0.5 sm:inline-flex sm:w-auto">
          {PERIODS.map((p) => {
            const off = p.column === "day" && !hasHours(metric.source);
            return (
              <button
                key={p.column}
                type="button"
                disabled={off}
                aria-pressed={columnDim === p.column}
                title={off ? "Data ini hanya tersedia per hari, tanpa jam" : COLUMN_LABEL[p.column]}
                onClick={() => setColumnDim(p.column)}
                className={cn(
                  "h-full flex-1 rounded-[10px] px-3.5 text-[12.5px] font-semibold transition disabled:cursor-not-allowed disabled:opacity-40 sm:flex-none",
                  columnDim === p.column ? "bg-[#1652F0] text-white" : "text-[#22315C] hover:bg-white",
                )}
              >
                {p.label}
              </button>
            );
          })}
        </div>
      </div>
      <DisplaySettings limit={limit} setLimit={setLimit} palette={palette} setPalette={setPalette} mode={mode} setMode={setMode} />
    </div>
  );

  const legendText = (v: number) => (shownMetric.compact ?? shownMetric.format)(v);

  /** The grid with its loading, empty and error states, in the card or filling the page. */
  const heatmap = (fill: boolean, size: number) => {
    if (gridQuery.isError) return <Message bare title="Heatmap gagal dimuat" text={errorMessage(gridQuery.error)} onRetry={() => void gridQuery.refetch()} />;
    if (!grid || !shown) return <div className={cn("animate-pulse bg-[#EEF2F8]", fill ? "flex-1" : "h-[560px]")} aria-label="Memuat heatmap" />;
    const stale = gridQuery.isPlaceholderData;
    if (grid.rows.length === 0 && !stale) return <Message bare title={`Belum ada data ${metric.label}`} text={emptyText(metric, Boolean(storeId), period)} />;
    return (
      <div className={cn("transition-opacity", fill && "flex min-h-0 flex-1 flex-col", stale && "opacity-50")} aria-busy={stale}>
        <HeatGrid
          grid={grid}
          metric={shownMetric}
          row={stale ? shown.rowDim : rowDim}
          column={stale ? shown.columnDim : columnDim}
          color={scale.color}
          zoom={size}
          fill={fill}
        />
        <p className={cn("px-3 py-2 text-[11.5px] text-[#5B6B8C]", fill && "border-t border-[#E3EAF6]")}>
          {grid.total_rows > grid.rows.length
            ? `Menampilkan ${grid.rows.length} teratas dari ${formatNumber(grid.total_rows)} baris. `
            : `${formatNumber(grid.total_rows)} baris. `}
          {[grid.note, shownMetric.hint].filter(Boolean).join(" ")}
          {fill && staleFrom && ` Order tersinkron sampai ${formatDateTime(staleFrom)}.`}
        </p>
      </div>
    );
  };

  const nav = (
    <nav ref={navRef} aria-label="Kategori heatmap" className="flex scroll-mt-16 gap-2 overflow-x-auto pb-1">
      {tabs.map((t) => {
        const on = t.id === (conversion ? "conversion" : metric.tab);
        return (
          <button
            key={t.id}
            type="button"
            aria-pressed={on}
            onClick={() => !on && (t.id === "conversion" ? showConversion(true) : choose(metrics.find((m) => m.tab === t.id)!))}
            className={cn(
              "inline-flex h-11 flex-1 items-center justify-center gap-2 rounded-xl px-4 text-[13px] font-semibold whitespace-nowrap transition focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-[#0B1437]",
              on ? "bg-[#1652F0] text-white" : "border border-[#E3EAF6] bg-[#F1F5FE] text-[#22315C] hover:bg-[#E4ECFD]",
            )}
          >
            <t.icon className="h-4.5 w-4.5 shrink-0" />
            {t.label}
          </button>
        );
      })}
    </nav>
  );

  return (
    <div className="space-y-4 text-[#0B1437]">
      <AutoMobilePageHero title={tr("insight.heatmapTitle")} />
      <header className="flex flex-col justify-between gap-4 xl:flex-row xl:items-center">
        <div className="flex items-center gap-3 max-sm:sr-only">
          <Flame className="h-11 w-11 shrink-0 fill-[#6D3BFF] text-[#4F2BEA]" strokeWidth={1.4} aria-hidden />
          <div>
            <h1 className="text-[23px] leading-tight font-bold tracking-[-0.02em] sm:text-[26px]">{tr("insight.heatmapTitle")}</h1>
            <p className="mt-0.5 text-[13px] leading-relaxed text-[#44527A]">
              {tr("insight.heatmapDesc")}
            </p>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <PeriodPicker value={period} onChange={setPeriod} />
          <StoreSelect />
          {!conversion && (
            <>
              <button type="button" onClick={exportCSV} disabled={!grid?.cells.length || gridQuery.isPlaceholderData} title="Unduh CSV" aria-label="Unduh CSV" className={cn(CONTROL, "w-10 justify-center px-0 text-[#1652F0] disabled:opacity-40")}>
                <Download className="h-4.5 w-4.5" />
              </button>
              <button
                type="button"
                onClick={() => setExpanded(true)}
                disabled={noStore}
                title="Perbesar heatmap satu halaman penuh"
                aria-label="Perbesar heatmap satu halaman penuh"
                className={cn(CONTROL, "w-10 justify-center px-0 text-[#1652F0] disabled:opacity-40")}
              >
                <Maximize2 className="h-4.5 w-4.5" />
              </button>
            </>
          )}
        </div>
      </header>

      {noStore ? (
        <Message title="Belum ada akses toko" text="Minta pemilik akun memberi Anda akses ke minimal satu toko." />
      ) : (
        <>
          {conversion ? (
            <ConversionPanel period={period} setPeriod={setPeriod} nav={nav} />
          ) : (
            <>
              {overviewQuery.isError ? (
                <Message title="Ringkasan gagal dimuat" text={errorMessage(overviewQuery.error)} onRetry={() => void overviewQuery.refetch()} />
              ) : (
                <section aria-label="Ringkasan periode" className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-5">
                  <Kpi icon={ShoppingCart} label="Revenue" value={o && formatIDR(o.current.revenue ?? 0)} change={revenueGrowth} title={vsPrevious} />
                  <Kpi
                    icon={Coins}
                    label="Profit"
                    value={o && formatIDR(o.current.profit ?? 0)}
                    change={growth(o?.current.profit, o?.previous?.profit, Boolean(o?.previous))}
                    title={vsPrevious}
                    hint={o && `Sebelum iklan & operasional. HPP tersedia untuk ${coverage(o.current)} revenue.`}
                  />
                  <Kpi
                    icon={Percent}
                    label="Konversi Iklan"
                    value={o && fmt(conversionOf(o.current), percent)}
                    change={pointChange(o)}
                    title={vsPrevious}
                    hint="Order iklan ÷ klik iklan Shopee."
                  />
                  <Kpi icon={ShoppingBag} label="Total Order" value={o && formatNumber(o.current.orders ?? 0)} change={growth(o?.current.orders, o?.previous?.orders, Boolean(o?.previous))} title={vsPrevious} />
                  <Kpi
                    icon={MousePointerClick}
                    label="Klik Iklan"
                    value={o && formatNumber(o.current.clicks ?? 0)}
                    change={growth(o?.current.clicks, o?.previous_ads?.clicks, Boolean(o?.previous_ads))}
                    title={vsPrevious}
                    hint="Jumlah pengunjung toko belum tersedia dari Shopee, jadi yang ditampilkan adalah klik iklan."
                  />
                </section>
              )}

              <StaleNotice from={staleFrom} />

              {nav}

              <section className="space-y-3">
                {controls(tabMetrics.map((m) => [m.id, m.label]))}

                <div className="grid grid-cols-1 items-start gap-3 xl:grid-cols-[minmax(0,1fr)_330px]">
                  <div className={cn(CARD, "min-w-0 overflow-hidden")}>
                    <div className="flex items-center justify-between gap-3 border-b border-[#E3EAF6] py-2 pr-2 pl-3">
                      <h2 className="min-w-0 truncate text-[13.5px] font-bold">Heatmap {metric.label}</h2>
                      <div className="flex shrink-0 items-center gap-2">
                        <ZoomControl zoom={zoom} setZoom={setZoom} />
                        <button
                          type="button"
                          onClick={() => setExpanded(true)}
                          title="Perbesar heatmap satu halaman penuh"
                          className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[#1652F0] px-2.5 text-[12px] font-semibold text-white hover:bg-[#0F43CB] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#1652F0]"
                        >
                          <Maximize2 className="h-3.5 w-3.5" /> Perbesar
                        </button>
                      </div>
                    </div>
                    {heatmap(false, zoom)}
                  </div>

                  <aside className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-1">
                    <div className={cn(CARD, "p-4")}>
                      <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#1652F0]">
                        <Sparkles className="h-5 w-5 text-[#6D3BFF]" /> Insight Otomatis
                      </h2>
                      {!o ? (
                        <Skeleton lines={4} />
                      ) : o.insights.length === 0 ? (
                        <p className="mt-3 text-[12.5px] text-[#5B6B8C]">Belum ada pola yang bisa disimpulkan dari periode ini.</p>
                      ) : (
                        <ul className="mt-3 space-y-2.5">
                          {o.insights.map((i) => (
                            <li key={i.text} className="flex gap-2 text-[12.5px] leading-snug">
                              <InsightIcon tone={i.tone} />
                              <span>{i.text}</span>
                            </li>
                          ))}
                        </ul>
                      )}
                    </div>
                    <div className={cn(CARD, "p-4")}>
                      <h2 className="flex items-center gap-2 text-[15px] font-bold">
                        <Trophy className="h-5 w-5 text-[#1652F0]" /> Top Performa (Profit)
                      </h2>
                      {!o ? (
                        <Skeleton lines={3} />
                      ) : o.top_products.length === 0 ? (
                        <p className="mt-3 text-[12.5px] text-[#5B6B8C]">Belum ada produk dengan profit pada periode ini.</p>
                      ) : (
                        <ol className="mt-2 divide-y divide-[#E9EEF8]">
                          {o.top_products.map((p, i) => (
                            <li key={p.sku + p.name} className="flex items-center gap-3 py-2 text-[12.5px]">
                              <span className={cn("flex h-6 w-6 shrink-0 items-center justify-center rounded-full text-[11.5px] font-bold", i === 0 ? "bg-[#FACC15]" : "bg-[#DDE3F0]")}>{i + 1}</span>
                              <span className="min-w-0 flex-1 truncate" title={p.name}>{p.name}</span>
                              <span className="font-semibold tabular-nums">{formatIDR(p.profit)}</span>
                            </li>
                          ))}
                        </ol>
                      )}
                    </div>
                  </aside>
                </div>
              </section>

              <section className={cn(CARD, "grid gap-x-6 gap-y-4 p-4 lg:grid-cols-[minmax(220px,300px)_minmax(0,1fr)]")}>
                <div>
                  <h2 className="text-[13px] font-bold">Skala Intensitas ({shownMetric.label})</h2>
                  <div className="mt-2 h-5 rounded-full" style={{ background: gradientOf(palette) }} />
                  <div className="mt-1 flex justify-between gap-2 text-[11.5px] text-[#44527A]">
                    <span>Rendah{scale.count > 0 && ` · ${legendText(scale.min)}`}</span>
                    <span>Tinggi{scale.count > 0 && ` · ${legendText(scale.max)}`}</span>
                  </div>
                  <p className="mt-1.5 flex items-center gap-1.5 text-[11.5px] text-[#5B6B8C]">
                    <span className="h-3 w-3 rounded-sm border border-[#D5DEEE] bg-[#EEF2F8]" /> Tidak ada aktivitas
                  </p>
                </div>
                <dl className="grid grid-cols-2 gap-4 border-[#E3EAF6] md:grid-cols-3 lg:border-l lg:pl-6 2xl:grid-cols-5">
                  <Stat icon={ShoppingBag} label="Puncak Revenue" loading={!o} value={o?.peak_revenue && formatIDR(o.peak_revenue.value)} sub={o?.peak_revenue?.label} />
                  <Stat icon={Percent} label="Puncak Konversi Iklan" loading={!o} value={o?.peak_conversion && percent(o.peak_conversion.value)} sub={o?.peak_conversion?.label} />
                  <Stat icon={ShoppingCart} label="Puncak Order" loading={!o} value={o?.peak_orders && formatNumber(o.peak_orders.value)} sub={o?.peak_orders?.label} />
                  <Stat icon={BarChart3} label="Rata-rata Harian" loading={!o} value={o && formatIDR(o.daily_revenue)} sub={o && `revenue, ${o.days} hari`} />
                  <Stat
                    icon={revenueGrowth && revenueGrowth.value < 0 ? TrendingDown : TrendingUp}
                    label="Pertumbuhan Revenue"
                    loading={!o}
                    value={revenueGrowth?.text}
                    tone={revenueGrowth ? (revenueGrowth.value < 0 ? "text-[#C81E1E]" : "text-[#0B7A3B]") : undefined}
                    sub={o?.previous ? vsPrevious : "Data pembanding belum lengkap"}
                  />
                </dl>
              </section>
            </>
          )}

          <section className={cn(CARD, "p-4")}>
            <h2 className="text-[16px] font-bold">Jelajahi Heat Map Lainnya</h2>
            <div className="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5 2xl:grid-cols-9">
              {EXPLORE.filter((x) => x.metric === "conversion_tab" || metrics.some((m) => m.id === x.metric)).map((x, i) => {
                const target = metricById(x.metric);
                const toConversion = x.metric === "conversion_tab";
                const Icon = TABS.find((t) => t.id === (toConversion ? "conversion" : target.tab))!.icon;
                return (
                  <button
                    key={x.metric}
                    type="button"
                    onClick={() => {
                      if (toConversion) showConversion(true);
                      else choose(target, x.row);
                      // After the render: the tabs move when the view changes.
                      setTimeout(() => navRef.current?.scrollIntoView({ behavior: "smooth", block: "start" }), 0);
                    }}
                    className="flex flex-col rounded-xl border border-[#E3EAF6] p-2.5 text-left transition hover:border-[#1652F0] hover:bg-[#F7F9FF] focus-visible:outline-2 focus-visible:outline-[#1652F0]"
                  >
                    <Swatch palette={palette} seed={i} icon={Icon} />
                    <span className="mt-2 block text-[12.5px] font-bold">{x.title}</span>
                    <span className="block text-[11.5px] leading-snug text-[#5B6B8C]">{x.text}</span>
                  </button>
                );
              })}
            </div>
          </section>

        </>
      )}

      {expanded && !noStore && !conversion && (
        <FullPage
          title={`Heatmap ${metric.label}`}
          subtitle={`${rangeLabel(period.from, period.to)} · ${activeStore?.storeName ?? "Semua toko"}`}
          legend={
            <div className="hidden w-[240px] md:block">
              <div className="h-2.5 rounded-full" style={{ background: gradientOf(palette) }} />
              <div className="mt-0.5 flex justify-between text-[11px] text-[#44527A]">
                <span>{scale.count > 0 ? legendText(scale.min) : "Rendah"}</span>
                <span>{scale.count > 0 ? legendText(scale.max) : "Tinggi"}</span>
              </div>
            </div>
          }
          controls={
            <>
              {controls(tabs.filter((t) => t.id !== "conversion").map((t) => ({ label: t.label, options: metrics.filter((m) => m.tab === t.id).map((m) => [m.id, m.label]) })))}
              <PeriodPicker value={period} onChange={setPeriod} />
            </>
          }
          onClose={() => setExpanded(false)}
        >
          {(size) => heatmap(true, size)}
        </FullPage>
      )}
    </div>
  );
}

function emptyText(metric: Metric, storeSelected: boolean, period: { from: string; to: string }): string {
  if (metric.tab === "geo") return "Data order yang tersinkron tidak memuat provinsi dan kota pembeli. Heatmap ini terisi otomatis begitu data wilayah tersedia.";
  if (metric.source === "stock" && storeSelected) return "Mutasi stok dicatat terpusat, bukan per toko. Pilih Semua Toko untuk melihatnya.";
  return `Tidak ada aktivitas pada ${rangeLabel(period.from, period.to)}. Coba periode atau toko lain.`;
}

function Stat({ icon: Icon, label, value, sub, tone, loading }: { icon: LucideIcon; label: string; value?: string | null; sub?: string; tone?: string; loading: boolean }) {
  return (
    <div className="flex gap-2.5">
      <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-[#EAF0FE] text-[#1652F0]">
        <Icon className="h-4.5 w-4.5" />
      </span>
      <div className="min-w-0">
        <dt className="text-[12px] text-[#22315C]">{label}</dt>
        <dd className={cn("text-[15px] font-bold tabular-nums", tone)}>{loading ? "…" : value || "—"}</dd>
        {sub && <dd className="text-[11.5px] text-[#5B6B8C]">{sub}</dd>}
      </div>
    </div>
  );
}

type SelectOptions = ([string, string] | { label: string; options: [string, string][] })[];

function Select({ icon: Icon, label, value, onChange, options }: { icon: LucideIcon; label: string; value: string; onChange: (v: string) => void; options: SelectOptions }) {
  const id = useId();
  const option = ([v, text]: [string, string]) => (
    <option key={v} value={v}>
      {text}
    </option>
  );
  return (
    <div className="min-w-0">
      <label htmlFor={id} className="mb-1.5 block truncate text-[12px] font-semibold text-[#22315C]">
        {label}
      </label>
      <div className="relative">
        <Icon className="pointer-events-none absolute top-3 left-3 h-4 w-4 text-[#1652F0]" />
        <select id={id} value={value} onChange={(e) => onChange(e.target.value)} className={cn(CONTROL, "w-full cursor-pointer appearance-none pr-8 pl-9 sm:w-[205px]")}>
          {options.map((o) =>
            Array.isArray(o) ? (
              option(o)
            ) : (
              <optgroup key={o.label} label={o.label}>
                {o.options.map(option)}
              </optgroup>
            ),
          )}
        </select>
        <ChevronDown className="pointer-events-none absolute top-3 right-2.5 h-4 w-4" />
      </div>
    </div>
  );
}

function DisplaySettings({ limit, setLimit, palette, setPalette, mode, setMode }: {
  limit: number;
  setLimit: (v: number) => void;
  palette: PaletteId;
  setPalette: (v: PaletteId) => void;
  mode: ScaleMode;
  setMode: (v: ScaleMode) => void;
}) {
  const option = (on: boolean) => cn("rounded-lg border px-2.5 py-1.5 text-[12px] font-semibold", on ? "border-[#1652F0] bg-[#EAF0FE] text-[#1652F0]" : "border-[#DCE5F5] hover:bg-[#F7F9FF]");
  const heading = "mb-1.5 text-[11.5px] font-semibold text-[#44527A]";
  return (
    <Popover
      align="left"
      className="bg-[#F1F5FE]"
      button={
        <>
          <Settings2 className="h-4 w-4" /> Pengaturan Tampilan
        </>
      }
    >
      {() => (
        <div className="space-y-3">
          <div>
            <p className={heading}>Jumlah baris</p>
            <div className="flex gap-1.5">
              {[5, 10, 20, 50].map((n) => (
                <button key={n} type="button" aria-pressed={limit === n} onClick={() => setLimit(n)} className={option(limit === n)}>
                  {n}
                </button>
              ))}
            </div>
          </div>
          <div>
            <p className={heading}>Sebaran warna</p>
            <div className="flex gap-1.5">
              <button type="button" aria-pressed={mode === "rank"} onClick={() => setMode("rank")} className={option(mode === "rank")}>
                Merata
              </button>
              <button type="button" aria-pressed={mode === "linear"} onClick={() => setMode("linear")} className={option(mode === "linear")}>
                Sesuai nilai
              </button>
            </div>
            <p className="mt-1.5 text-[11.5px] leading-snug text-[#5B6B8C]">
              {mode === "rank" ? "Warna menurut peringkat nilai, agar pola produk kecil tetap terlihat." : "Warna sebanding dengan besar nilai. Produk terlaris mendominasi."}
            </p>
          </div>
          <div>
            <p className={heading}>Palet</p>
            <div className="space-y-1.5">
              {(Object.keys(PALETTES) as PaletteId[]).map((p) => (
                <button key={p} type="button" aria-pressed={palette === p} onClick={() => setPalette(p)} className={cn(option(palette === p), "flex w-full items-center gap-2 text-left")}>
                  <span className="h-3.5 w-14 rounded-full" style={{ background: gradientOf(p) }} />
                  {PALETTES[p].label}
                </button>
              ))}
            </div>
          </div>
        </div>
      )}
    </Popover>
  );
}

function InsightIcon({ tone }: { tone: "positive" | "warning" | "info" }) {
  if (tone === "warning") return <AlertTriangle className="mt-px h-4 w-4 shrink-0 text-[#D97706]" aria-label="Perhatian" />;
  if (tone === "info") return <Info className="mt-px h-4 w-4 shrink-0 text-[#1652F0]" aria-label="Info" />;
  return (
    <span className="mt-px flex h-4 w-4 shrink-0 items-center justify-center rounded-full bg-[#CFF5DC] text-[#0B7A3B]">
      <ArrowUp className="h-3 w-3" strokeWidth={3} aria-label="Positif" />
    </span>
  );
}

/** Decorative pattern of an explore card; it does not show data. */
function Swatch({ palette, seed, icon: Icon }: { palette: PaletteId; seed: number; icon: LucideIcon }) {
  const { stops } = PALETTES[palette];
  return (
    <span aria-hidden className="relative block">
      <span className="grid grid-cols-9 gap-px overflow-hidden rounded-md">
        {Array.from({ length: 36 }, (_, i) => {
          const wobble = ((i * 7 + seed * 5) % 4) - 1.5;
          const at = Math.round(((i % 9) / 8) * (stops.length - 1) + wobble * 0.45);
          return <span key={i} className="h-3" style={{ backgroundColor: stops[Math.min(stops.length - 1, Math.max(0, at))] }} />;
        })}
      </span>
      <span className="absolute -top-1 -left-1 flex h-7 w-7 items-center justify-center rounded-lg bg-white text-[#4F2BEA] shadow-sm">
        <Icon className="h-4 w-4" />
      </span>
    </span>
  );
}
