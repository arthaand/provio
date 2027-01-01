"use client";

import { LineChart as TrendIcon } from "lucide-react";
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { lifecycleLabel, SEGMENT_ORDER, valueBucketLabel, type Translate } from "@/features/insight/rfm/segments";
import type { RFMDashboard, RFMDrill, RFMSegment } from "@/features/insight/rfm/types";
import {
  CARD,
  chartInk,
  EmptyState,
  money,
  moneyShort,
  num,
  SectionTitle,
  SegmentBadge,
  shortDate,
  STAGE_ORDER,
  stageColor,
  useIsDark,
} from "@/features/insight/rfm/ui";
import { cn } from "@/lib/utils/format";

type Props = { data: RFMDashboard; t: Translate; locale: string; onDrill: (d: RFMDrill) => void };

function ChartTip({ active, payload, label, render }: { active?: boolean; payload?: { payload: unknown }[]; label?: string; render: (p: unknown, label?: string) => React.ReactNode }) {
  if (!active || !payload?.length) return null;
  return (
    <div className="rounded-xl border border-black/[0.08] bg-white px-3 py-2 text-[12px] text-[#1D1D1F] shadow-lg dark:border-white/10">
      {render(payload[0].payload, label)}
    </div>
  );
}

function SegmentTable({ data, t, locale, onDrill }: Props) {
  const maxShare = Math.max(1, ...data.segments.map((s) => Math.max(s.share_customers, s.share_revenue)));
  return (
    <div className={CARD}>
      <SectionTitle
        title={t("Distribusi Segmen & Kontribusi Omset", "Segment Distribution & Revenue Contribution")}
        hint={t("Ketuk segmen untuk melihat daftar pelanggannya.", "Tap a segment to see its customers.")}
        tip={t(
          "Porsi pelanggan = jumlah pelanggan segmen ÷ semua pelanggan yang dianalisis. Porsi omset = nilai belanja segmen ÷ total nilai belanja.",
          "Customer share = segment customers ÷ all analysed customers. Revenue share = segment spend ÷ total spend.",
        )}
        tipLabel={t("Penjelasan porsi", "About shares")}
      />
      <div className="hidden grid-cols-[minmax(170px,1.3fr)_minmax(0,1.5fr)_minmax(0,1.5fr)_90px_80px_120px] gap-3 border-b border-black/[0.06] px-4 py-2 text-[11px] font-semibold tracking-wide text-[#8E8E93] uppercase md:grid dark:border-white/10">
        <span>{t("Segmen", "Segment")}</span>
        <span>{t("Pelanggan", "Customers")}</span>
        <span>{t("Omset", "Revenue")}</span>
        <span className="text-right">{t("Recency rata²", "Avg recency")}</span>
        <span className="text-right">{t("Order rata²", "Avg orders")}</span>
        <span className="text-right">{t("Nilai rata²", "Avg value")}</span>
      </div>
      <ul className="divide-y divide-black/[0.05] dark:divide-white/10">
        {data.segments.map((s) => (
          <li key={s.segment}>
            <button
              type="button"
              onClick={() => onDrill({ segment: s.segment })}
              disabled={s.customers === 0}
              className="grid w-full grid-cols-2 items-center gap-x-3 gap-y-2 px-4 py-2.5 text-left text-[12.5px] transition hover:bg-[#007AFF]/[0.04] disabled:cursor-default disabled:opacity-55 md:grid-cols-[minmax(170px,1.3fr)_minmax(0,1.5fr)_minmax(0,1.5fr)_90px_80px_120px]"
            >
              <span className="col-span-2 md:col-span-1">
                <SegmentBadge segment={s.segment} t={t} />
              </span>
              <Share
                label={t("Pelanggan", "Customers")}
                value={num(s.customers, locale)}
                pct={s.share_customers}
                max={maxShare}
                locale={locale}
              />
              <Share
                label={t("Omset", "Revenue")}
                value={moneyShort(s.revenue, locale)}
                pct={s.share_revenue}
                max={maxShare}
                locale={locale}
                muted
              />
              <span className="text-[#6E6E73] md:text-right">
                <span className="md:hidden">{t("Recency", "Recency")}: </span>
                {t("{n} hari", "{n} days", { n: num(s.avg_recency_days, locale) })}
              </span>
              <span className="text-[#6E6E73] md:text-right">
                <span className="md:hidden">{t("Order", "Orders")}: </span>
                {num(s.avg_orders, locale, 1)}
              </span>
              <span className="col-span-2 font-medium text-[#1D1D1F] tabular-nums md:col-span-1 md:text-right">
                <span className="font-normal text-[#6E6E73] md:hidden">{t("Nilai rata²", "Avg value")}: </span>
                {money(s.avg_monetary, locale)}
              </span>
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}

function Share({ label, value, pct, max, locale, muted }: { label: string; value: string; pct: number; max: number; locale: string; muted?: boolean }) {
  return (
    <span className="min-w-0">
      <span className="flex items-baseline justify-between gap-2">
        <span className="truncate font-semibold text-[#1D1D1F] tabular-nums">
          <span className="font-normal text-[#8E8E93] md:hidden">{label} </span>
          {value}
        </span>
        <span className="text-[11px] text-[#6E6E73] tabular-nums">{num(pct, locale, 1)}%</span>
      </span>
      <span className="mt-1 block h-1.5 overflow-hidden rounded-full bg-black/[0.05] dark:bg-white/10">
        <span
          className={cn("block h-full rounded-full", muted ? "bg-[#2a78d6]/55" : "bg-[#2a78d6]")}
          style={{ width: `${Math.min(100, (pct / max) * 100)}%` }}
        />
      </span>
    </span>
  );
}

function Matrix({ data, t, locale, onDrill }: Props) {
  const max = Math.max(1, ...data.matrix.map((c) => c.customers));
  const dark = useIsDark();
  return (
    <div className={CARD}>
      <SectionTitle
        title={t("Matriks Recency × Frequency", "Recency × Frequency Matrix")}
        hint={t("Semakin gelap, semakin banyak pelanggan. Ketuk sel untuk melihat pelanggannya.", "Darker means more customers. Tap a cell to see them.")}
        tip={t(
          "Baris = skor Recency (5 = paling baru belanja). Kolom = skor Frequency (5 = paling sering). Pojok kanan atas adalah pelanggan terbaik.",
          "Rows = Recency score (5 = most recent). Columns = Frequency score (5 = most frequent). The top-right corner holds the best customers.",
        )}
        tipLabel={t("Cara membaca matriks", "How to read the matrix")}
      />
      <div className="p-4">
        <div className="grid grid-cols-[28px_repeat(5,minmax(0,1fr))] gap-1">
          {[5, 4, 3, 2, 1].map((r) => (
            <Row key={r} r={r} data={data} max={max} dark={dark} t={t} locale={locale} onDrill={onDrill} />
          ))}
          <span />
          {[1, 2, 3, 4, 5].map((f) => (
            <span key={f} className="pt-1 text-center text-[11px] font-semibold text-[#8E8E93]">
              F{f}
            </span>
          ))}
        </div>
        <p className="mt-2 text-center text-[11px] text-[#8E8E93]">
          {t("Frequency → lebih sering", "Frequency → more often")} · {t("Recency ↑ lebih baru", "Recency ↑ more recent")}
        </p>
      </div>
    </div>
  );
}

function Row({ r, data, max, dark, t, locale, onDrill }: { r: number; data: RFMDashboard; max: number; dark: boolean; t: Translate; locale: string; onDrill: (d: RFMDrill) => void }) {
  return (
    <>
      <span className="flex items-center justify-center text-[11px] font-semibold text-[#8E8E93]">R{r}</span>
      {[1, 2, 3, 4, 5].map((f) => {
        const c = data.matrix.find((x) => x.r === r && x.f === f) ?? { r, f, customers: 0, revenue: 0 };
        const k = c.customers / max;
        // One blue hue, light to dark by customer count.
        const bg = c.customers === 0 ? (dark ? "rgba(255,255,255,0.04)" : "#F5F5F7") : `rgba(42,120,214,${0.12 + k * 0.78})`;
        const light = k > 0.45;
        return (
          <button
            key={f}
            type="button"
            disabled={c.customers === 0}
            onClick={() => onDrill({ r, f })}
            title={t("R{r} F{f}: {n} pelanggan · {v}", "R{r} F{f}: {n} customers · {v}", {
              r,
              f,
              n: num(c.customers, locale),
              v: money(c.revenue, locale),
            })}
            className="flex aspect-[4/3] min-h-11 flex-col items-center justify-center rounded-lg text-center transition hover:ring-2 hover:ring-[#007AFF]/50 disabled:cursor-default sm:aspect-[5/3]"
            style={{ backgroundColor: bg }}
          >
            <span className={cn("text-[13px] font-semibold tabular-nums", light ? "text-white" : "text-[#1D1D1F]")}>
              {c.customers ? num(c.customers, locale) : "·"}
            </span>
            {c.customers > 0 && (
              <span className={cn("hidden text-[10px] tabular-nums sm:block", light ? "text-white/80" : "text-[#6E6E73]")}>
                {moneyShort(c.revenue, locale)}
              </span>
            )}
          </button>
        );
      })}
    </>
  );
}

function ValueChart({ data, t, locale }: Omit<Props, "onDrill">) {
  const ink = chartInk(useIsDark());
  const rows = data.values.map((v) => ({ ...v, label: valueBucketLabel(v.key, t) }));
  return (
    <div className={CARD}>
      <SectionTitle
        title={t("Distribusi Nilai Pelanggan", "Customer Value Distribution")}
        hint={t("Jumlah pelanggan per rentang total belanja dalam periode.", "Customers per total-spend range in the period.")}
      />
      <div className="h-64 p-3">
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={rows} margin={{ top: 8, right: 8, left: -12, bottom: 0 }}>
            <CartesianGrid vertical={false} stroke={ink.grid} />
            <XAxis dataKey="label" tick={{ fontSize: 10.5, fill: ink.axis }} tickLine={false} axisLine={false} interval={0} angle={-20} textAnchor="end" height={46} />
            <YAxis tick={{ fontSize: 11, fill: ink.axis }} tickLine={false} axisLine={false} allowDecimals={false} />
            <Tooltip
              cursor={{ fill: ink.grid }}
              content={
                <ChartTip
                  render={(p) => {
                    const v = p as (typeof rows)[number];
                    return (
                      <>
                        <p className="font-semibold">{v.label}</p>
                        <p>{t("{n} pelanggan", "{n} customers", { n: num(v.customers, locale) })}</p>
                        <p className="text-[#6E6E73]">{t("Omset {v}", "Revenue {v}", { v: money(v.revenue, locale) })}</p>
                      </>
                    );
                  }}
                />
              }
            />
            <Bar dataKey="customers" fill={ink.series} radius={[4, 4, 0, 0]} maxBarSize={44} />
          </BarChart>
        </ResponsiveContainer>
      </div>
    </div>
  );
}

function stageOf(seg: RFMSegment, data: RFMDashboard): string {
  return data.lifecycle.find((l) => l.segments.includes(seg))?.stage ?? "LOST";
}

function TrendChart({ data, t, locale }: Omit<Props, "onDrill">) {
  const dark = useIsDark();
  const ink = chartInk(dark);
  const rows = data.trend.map((p) => {
    const row: Record<string, number | string> = { as_of: p.as_of, label: shortDate(p.as_of, locale) };
    for (const st of STAGE_ORDER) row[st] = 0;
    for (const seg of SEGMENT_ORDER) {
      const st = stageOf(seg, data);
      row[st] = Number(row[st]) + (p.segments[seg] ?? 0);
    }
    return row;
  });
  return (
    <div className={CARD}>
      <SectionTitle
        title={t("Tren Segmen", "Segment Trend")}
        hint={t("Jumlah pelanggan per tahap siklus hidup pada setiap perhitungan harian.", "Customers per lifecycle stage at each daily calculation.")}
        tip={t(
          "Dicatat dari perhitungan otomatis harian (semua toko, periode default). Titik akhir bulan sebelumnya diisi sekali saat fitur pertama kali aktif.",
          "Recorded from the automatic daily calculation (all stores, default period). Earlier month-end points are filled once when the feature is first used.",
        )}
        tipLabel={t("Sumber tren", "Trend source")}
      />
      {data.trend_note === "STORE_SCOPED" ? (
        <EmptyState
          icon={<TrendIcon className="h-5 w-5" />}
          title={t("Tren tersedia untuk semua toko", "Trend is available for all stores")}
          text={t("Pilih “Semua store” untuk melihat tren segmen.", "Choose “All stores” to see the segment trend.")}
        />
      ) : rows.length < 2 ? (
        <EmptyState
          icon={<TrendIcon className="h-5 w-5" />}
          title={t("Tren belum cukup data", "Not enough trend data yet")}
          text={t("Tren muncul setelah ada minimal dua titik perhitungan harian.", "The trend appears once there are at least two daily calculations.")}
        />
      ) : (
        <>
          <div className="h-64 p-3">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={rows} margin={{ top: 8, right: 8, left: -12, bottom: 0 }}>
                <CartesianGrid vertical={false} stroke={ink.grid} />
                <XAxis dataKey="label" tick={{ fontSize: 10.5, fill: ink.axis }} tickLine={false} axisLine={false} minTickGap={12} />
                <YAxis tick={{ fontSize: 11, fill: ink.axis }} tickLine={false} axisLine={false} allowDecimals={false} />
                <Tooltip
                  cursor={{ fill: ink.grid }}
                  content={
                    <ChartTip
                      render={(p) => {
                        const v = p as Record<string, number | string>;
                        return (
                          <>
                            <p className="mb-1 font-semibold">{String(v.label)}</p>
                            {[...STAGE_ORDER].reverse().map((st) => (
                              <p key={st} className="flex items-center justify-between gap-4">
                                <span className="flex items-center gap-1.5">
                                  <span className="h-2 w-2 rounded-sm" style={{ backgroundColor: stageColor(st, dark) }} />
                                  {lifecycleLabel(st, t)}
                                </span>
                                <span className="tabular-nums">{num(Number(v[st]), locale)}</span>
                              </p>
                            ))}
                          </>
                        );
                      }}
                    />
                  }
                />
                {STAGE_ORDER.map((st, i) => (
                  <Bar
                    key={st}
                    dataKey={st}
                    stackId="s"
                    fill={stageColor(st, dark)}
                    stroke={ink.surface}
                    strokeWidth={1}
                    maxBarSize={36}
                    radius={i === STAGE_ORDER.length - 1 ? [4, 4, 0, 0] : 0}
                  />
                ))}
              </BarChart>
            </ResponsiveContainer>
          </div>
          <StageLegend t={t} dark={dark} />
        </>
      )}
    </div>
  );
}

function StageLegend({ t, dark }: { t: Translate; dark: boolean }) {
  return (
    <div className="flex flex-wrap gap-x-4 gap-y-1.5 px-4 pb-4 text-[11.5px] text-[#6E6E73]">
      {STAGE_ORDER.map((st) => (
        <span key={st} className="inline-flex items-center gap-1.5">
          <span className="h-2.5 w-2.5 rounded-sm" style={{ backgroundColor: stageColor(st, dark) }} />
          {lifecycleLabel(st, t)}
        </span>
      ))}
    </div>
  );
}

function Lifecycle({ data, t, locale, onDrill }: Props) {
  const dark = useIsDark();
  const total = Math.max(1, data.kpis.customers);
  return (
    <div className={CARD}>
      <SectionTitle
        title={t("Siklus Hidup Pelanggan", "Customer Lifecycle")}
        hint={t("Segmen dikelompokkan menjadi enam tahap.", "Segments grouped into six stages.")}
      />
      <div className="p-4">
        <div className="flex h-3 gap-[2px] overflow-hidden rounded-full">
          {data.lifecycle.map((l) =>
            l.customers > 0 ? (
              <span key={l.stage} style={{ width: `${(l.customers / total) * 100}%`, backgroundColor: stageColor(l.stage, dark) }} />
            ) : null,
          )}
        </div>
        <ul className="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-2">
          {data.lifecycle.map((l) => (
            <li key={l.stage} className="rounded-xl border border-black/[0.06] p-3 dark:border-white/10">
              <div className="flex items-center justify-between gap-2">
                <span className="flex items-center gap-1.5 text-[12.5px] font-semibold text-[#1D1D1F]">
                  <span className="h-2.5 w-2.5 rounded-sm" style={{ backgroundColor: stageColor(l.stage, dark) }} />
                  {lifecycleLabel(l.stage, t)}
                </span>
                <span className="text-[12px] text-[#6E6E73] tabular-nums">{num((l.customers / total) * 100, locale, 1)}%</span>
              </div>
              <p className="mt-1 text-[12px] text-[#6E6E73]">
                {t("{n} pelanggan · {v}", "{n} customers · {v}", { n: num(l.customers, locale), v: moneyShort(l.revenue, locale) })}
              </p>
              <div className="mt-2 flex flex-wrap gap-1">
                {l.segments.map((s) => (
                  <button key={s} type="button" onClick={() => onDrill({ segment: s })}>
                    <SegmentBadge segment={s} t={t} className="hover:opacity-80" />
                  </button>
                ))}
              </div>
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}

function ScoreGuide({ data, t, locale }: Omit<Props, "onDrill">) {
  const rows = [5, 4, 3, 2, 1];
  const range = (list: { score: number; min: number; max: number }[], s: number, fmt: (n: number) => string) => {
    const x = list.find((v) => v.score === s);
    if (!x) return "—";
    return x.min === x.max ? fmt(x.min) : `${fmt(x.min)} – ${fmt(x.max)}`;
  };
  return (
    <div className={CARD}>
      <SectionTitle
        title={t("Arti Skor pada Periode Ini", "What Scores Mean in This Period")}
        hint={
          data.settings.method === "PERCENTILE"
            ? t(
                "Metode persentil: pelanggan diurutkan lalu dibagi lima kelompok. F = 1 untuk satu kali belanja.",
                "Percentile method: customers are ranked and split into five groups. F = 1 for a single order.",
              )
            : t("Metode ambang batas dari Pengaturan.", "Threshold method from Settings.")
        }
      />
      <div className="stack-table">
        <table className="w-full text-left text-[12.5px]">
          <thead className="border-b border-black/[0.06] text-[11px] text-[#8E8E93] uppercase dark:border-white/10">
            <tr>
              <th className="px-4 py-2">{t("Skor", "Score")}</th>
              <th className="px-4 py-2">{t("Recency (hari)", "Recency (days)")}</th>
              <th className="px-4 py-2">{t("Frequency (order)", "Frequency (orders)")}</th>
              <th className="px-4 py-2">{t("Monetary", "Monetary")}</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-black/[0.05] dark:divide-white/10">
            {rows.map((s) => (
              <tr key={s}>
                <td className="px-4 py-2 font-semibold text-[#1D1D1F]">{s}</td>
                <td className="px-4 py-2 tabular-nums">{range(data.thresholds.recency, s, (n) => num(n, locale))}</td>
                <td className="px-4 py-2 tabular-nums">{range(data.thresholds.frequency, s, (n) => num(n, locale))}</td>
                <td className="px-4 py-2 tabular-nums">{range(data.thresholds.monetary, s, (n) => moneyShort(n, locale))}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

export function OverviewTab(props: Props) {
  return (
    <div className="space-y-4">
      <SegmentTable {...props} />
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
        <Matrix {...props} />
        <ValueChart {...props} />
        <TrendChart {...props} />
        <Lifecycle {...props} />
      </div>
      <ScoreGuide {...props} />
    </div>
  );
}
