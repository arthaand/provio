"use client";

import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, BrainCircuit, CheckCircle2, CircleSlash, Database, Loader2, ShieldCheck, Sparkles, X, XCircle } from "lucide-react";
import { useEffect } from "react";
import { createPortal } from "react-dom";
import { Bar, CartesianGrid, ComposedChart, Legend, Line, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { api, errorMessage } from "@/lib/api/client";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { cn, formatNumber } from "@/lib/utils/format";
import {
  ACTION_META,
  CLASS_META,
  METRIC_ROWS,
  RISK_META,
  STAGE_META,
  metricText,
  num,
  scoreColor,
  type ProductTrendDetail,
  type TrendProduct,
  type TrendSource,
  type TrendStage,
} from "./types";

const STAGES: TrendStage[] = ["INTRODUCTION", "GROWTH", "MATURITY", "SATURATION", "DECLINE"];

export function ScoreRing({ score, size = 48 }: { score: number; size?: number }) {
  const r = (size - 6) / 2;
  const c = 2 * Math.PI * r;
  return (
    <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} role="img" aria-label={`Skor ${score} dari 100`}>
      <circle cx={size / 2} cy={size / 2} r={r} fill="none" stroke="#E8EEFB" strokeWidth={5} />
      <circle
        cx={size / 2}
        cy={size / 2}
        r={r}
        fill="none"
        stroke={scoreColor(score)}
        strokeWidth={5}
        strokeLinecap="round"
        strokeDasharray={`${(score / 100) * c} ${c}`}
        transform={`rotate(-90 ${size / 2} ${size / 2})`}
      />
      <text x="50%" y="50%" dominantBaseline="central" textAnchor="middle" className="fill-[#0B1437] text-[13px] font-bold">
        {score}
      </text>
    </svg>
  );
}

export function ClassBadge({ value }: { value: TrendProduct["class"] }) {
  const m = CLASS_META[value];
  return <span className={cn("inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-semibold ring-1 whitespace-nowrap", m.tone)}>{m.label}</span>;
}

export function ActionBadge({ value }: { value: TrendProduct["recommendation"]["action"] }) {
  const m = ACTION_META[value];
  return <span className={cn("inline-flex items-center rounded-md px-2 py-0.5 text-[10.5px] font-bold tracking-wide whitespace-nowrap", m.tone)}>{m.label}</span>;
}

export function ConfidencePill({ value }: { value: number }) {
  const tone = value >= 70 ? "text-[#047857] bg-[#ECFDF5]" : value >= 40 ? "text-[#B45309] bg-[#FFFBEB]" : "text-[#B91C1C] bg-[#FEF2F2]";
  return (
    <span className={cn("inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-semibold whitespace-nowrap", tone)} title="Data confidence">
      <ShieldCheck className="h-3 w-3" />
      {value}%
    </span>
  );
}

export function RecommendationPanel({ p }: { p: TrendProduct }) {
  const rec = p.recommendation;
  return (
    <section className="rounded-2xl border border-[#D6E2FB] bg-gradient-to-br from-[#F5F8FF] to-white p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="flex items-center gap-2 text-[13px] font-bold text-[#0B1437]">
          <BrainCircuit className="h-4.5 w-4.5 text-[#1652F0]" /> AI Recommendation
        </p>
        <div className="flex items-center gap-2">
          <ConfidencePill value={rec.confidence} />
          <span className={cn("text-[11.5px] font-semibold", RISK_META[rec.risk].tone)}>{RISK_META[rec.risk].label}</span>
        </div>
      </div>
      <div className="mt-3 flex items-center gap-2">
        <ActionBadge value={rec.action} />
        <span className="text-[12px] text-[#44527A]">{ACTION_META[rec.action].text}</span>
      </div>
      <p className="mt-2 text-[13px] leading-relaxed text-[#0B1437]">{rec.reason}</p>
      <ul className="mt-3 grid gap-1.5 sm:grid-cols-2">
        {rec.indicators.map((i) => (
          <li key={i.name} className="flex items-center justify-between gap-2 rounded-lg bg-white px-2.5 py-1.5 text-[12px] ring-1 ring-[#E3EAF6]">
            <span className="flex items-center gap-1.5 text-[#44527A]">
              {i.positive ? <CheckCircle2 className="h-3.5 w-3.5 text-[#10B981]" /> : <CircleSlash className="h-3.5 w-3.5 text-[#94A3B8]" />}
              {i.name}
            </span>
            <span className="font-semibold text-[#0B1437] tabular-nums">{i.value}</span>
          </li>
        ))}
      </ul>
      <p className="mt-3 flex items-start gap-1.5 text-[11.5px] leading-relaxed text-[#5B6B8C]">
        <AlertTriangle className="mt-px h-3.5 w-3.5 shrink-0 text-[#F59E0B]" />
        {rec.risk_note}
      </p>
      <p className="mt-1.5 text-[11px] text-[#7A88A8]">Disusun otomatis dari aturan atas data toko: pertumbuhan, margin, persaingan, dan risiko stok, bukan dari omzet saja.</p>
    </section>
  );
}

export function SourceList({ items, title }: { items: TrendSource[]; title: string }) {
  return (
    <div>
      <p className="mb-2 text-[12px] font-bold tracking-wide text-[#44527A] uppercase">{title}</p>
      <ul className="space-y-1.5">
        {items.map((s) => (
          <li key={s.name} className="flex items-start gap-2 text-[12px]">
            {s.available ? <CheckCircle2 className="mt-px h-3.5 w-3.5 shrink-0 text-[#10B981]" /> : <XCircle className="mt-px h-3.5 w-3.5 shrink-0 text-[#CBD5E1]" />}
            <span>
              <span className={cn("font-semibold", s.available ? "text-[#0B1437]" : "text-[#7A88A8]")}>{s.name}</span>
              <span className="text-[#5B6B8C]"> · {s.detail}</span>
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

const shortDate = (iso: string) => new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", timeZone: "UTC" }).format(new Date(`${iso}T00:00:00Z`));

export function TrendChart({ data, height = 260 }: { data: ProductTrendDetail["daily"]; height?: number }) {
  const firstForecast = data.find((d) => d.forecast)?.date;
  const rows = data.map((d) => ({
    date: d.date,
    actual: d.forecast ? null : d.units,
    forecast: d.forecast ? d.units : null,
    profit: d.forecast ? null : d.profit,
  }));
  return (
    <div style={{ height }}>
      <ResponsiveContainer width="100%" height="100%">
        <ComposedChart data={rows} margin={{ top: 8, right: 8, left: -12, bottom: 0 }}>
          <CartesianGrid stroke="#EEF2FA" vertical={false} />
          <XAxis dataKey="date" tickFormatter={shortDate} tick={{ fontSize: 10.5, fill: "#5B6B8C" }} minTickGap={22} tickLine={false} axisLine={{ stroke: "#E3EAF6" }} />
          <YAxis yAxisId="u" tick={{ fontSize: 10.5, fill: "#5B6B8C" }} tickLine={false} axisLine={false} allowDecimals={false} />
          <YAxis yAxisId="p" orientation="right" hide />
          <Tooltip
            labelFormatter={(v) => shortDate(String(v))}
            formatter={(value, name) => {
              if (value === null || value === undefined) return ["—", name];
              return name === "Laba" ? [formatIDR(Number(value)), name] : [`${num(Number(value), 1)} unit`, name];
            }}
            contentStyle={{ borderRadius: 12, border: "1px solid #E3EAF6", fontSize: 12 }}
          />
          <Legend wrapperStyle={{ fontSize: 11.5 }} />
          <Bar yAxisId="u" dataKey="actual" name="Unit terjual" fill="#1652F0" radius={[3, 3, 0, 0]} maxBarSize={14} />
          <Line yAxisId="u" dataKey="forecast" name="Perkiraan" stroke="#0EA5E9" strokeDasharray="5 4" strokeWidth={2} dot={false} connectNulls />
          <Line yAxisId="p" dataKey="profit" name="Laba" stroke="#10B981" strokeWidth={1.6} dot={false} connectNulls />
          {firstForecast && <ReferenceLine yAxisId="u" x={firstForecast} stroke="#94A3B8" strokeDasharray="3 3" label={{ value: "Perkiraan", fontSize: 10, fill: "#64748B", position: "insideTopRight" }} />}
        </ComposedChart>
      </ResponsiveContainer>
    </div>
  );
}

export function DetailPanel({
  product,
  period,
  storeKey,
  storeId,
  market,
  onClose,
}: {
  product: TrendProduct;
  period: number;
  storeKey: string;
  storeId?: string;
  market: TrendSource[];
  onClose: () => void;
}) {
  const query = useQuery({
    queryKey: ["provio-product-trend", product.product_id, period, storeKey],
    queryFn: () => api<ProductTrendDetail>(`/insight/product-trends/${product.product_id}`, { query: { period, store_id: storeId } }),
  });
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    const before = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      window.removeEventListener("keydown", onKey);
      document.body.style.overflow = before;
    };
  }, [onClose]);
  const p = query.data?.product ?? product;
  const f = p.forecast;
  const stageIndex = STAGES.indexOf(p.stage);

  return createPortal(
    <div className="fixed inset-0 z-[110] flex justify-end bg-slate-950/40" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <aside role="dialog" aria-modal="true" aria-label={`Product Detail Intelligence: ${p.name}`} className="flex h-full w-full max-w-[880px] flex-col bg-[#F7F9FE] shadow-2xl">
        <header className="flex items-start gap-3 border-b border-[#E3EAF6] bg-white px-5 py-4">
          {p.image_url ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={p.image_url} alt="" className="h-14 w-14 shrink-0 rounded-xl object-cover ring-1 ring-[#E3EAF6]" />
          ) : (
            <span className="h-14 w-14 shrink-0 rounded-xl bg-[#EEF3FF]" />
          )}
          <div className="min-w-0 flex-1">
            <p className="text-[11px] font-bold tracking-wide text-[#1652F0] uppercase">Product Detail Intelligence</p>
            <h2 className="line-clamp-2 text-[16px] leading-snug font-bold text-[#0B1437]">{p.name}</h2>
            <p className="mt-0.5 text-[11.5px] text-[#5B6B8C]">
              {[p.sku, p.category, p.stores.join(", "), p.channels.join(", ")].filter(Boolean).join(" · ")}
            </p>
          </div>
          <button type="button" onClick={onClose} aria-label="Tutup" className="-mr-1 flex h-10 w-10 items-center justify-center rounded-xl text-[#5B6B8C] hover:bg-[#F1F5FE]">
            <X className="h-5 w-5" />
          </button>
        </header>

        <div className="flex-1 space-y-4 overflow-y-auto p-4 sm:p-5">
          <div className="grid gap-3 sm:grid-cols-[auto_1fr]">
            <div className="flex items-center gap-3 rounded-2xl bg-white p-4 ring-1 ring-[#E3EAF6]">
              <ScoreRing score={p.score} size={72} />
              <div className="space-y-1.5">
                <p className="text-[11px] font-semibold text-[#5B6B8C]">Product Trend Score</p>
                <ClassBadge value={p.class} />
                <ConfidencePill value={p.confidence} />
              </div>
            </div>
            <div className="rounded-2xl bg-white p-4 ring-1 ring-[#E3EAF6]">
              <p className="text-[11px] font-semibold text-[#5B6B8C]">Product Lifecycle</p>
              <ol className="mt-2 grid grid-cols-5 gap-1">
                {STAGES.map((s, i) => (
                  <li key={s} className="text-center">
                    <span className={cn("block h-1.5 rounded-full", i <= stageIndex ? "bg-[#1652F0]" : "bg-[#E3EAF6]")} />
                    <span className={cn("mt-1.5 block text-[10.5px] font-semibold", s === p.stage ? "text-[#1652F0]" : "text-[#94A3B8]")}>{STAGE_META[s].label}</span>
                  </li>
                ))}
              </ol>
              <p className="mt-2 text-[12px] text-[#44527A]">
                {STAGE_META[p.stage].text}
                {p.first_sale ? ` · terjual pertama ${shortDate(p.first_sale)}` : " · belum pernah terjual"}
              </p>
            </div>
          </div>

          <RecommendationPanel p={p} />

          <section className="rounded-2xl bg-white p-4 ring-1 ring-[#E3EAF6]">
            <div className="mb-2 flex items-center justify-between">
              <p className="text-[13px] font-bold text-[#0B1437]">Trend Analytics</p>
              <p className="text-[11px] text-[#5B6B8C]">Unit harian, laba, dan perkiraan 30 hari</p>
            </div>
            {query.isLoading ? (
              <div className="flex h-[260px] items-center justify-center gap-2 text-[12.5px] text-[#5B6B8C]">
                <Loader2 className="h-4 w-4 animate-spin" /> Memuat grafik…
              </div>
            ) : query.isError ? (
              <p className="py-10 text-center text-[12.5px] text-[#B91C1C]">{errorMessage(query.error)}</p>
            ) : (
              <TrendChart data={query.data?.daily ?? []} />
            )}
          </section>

          <section className="grid gap-2.5 sm:grid-cols-3">
            {METRIC_ROWS.map((row) => {
              const m = p.metrics[row.key];
              return (
                <div key={row.key} className="rounded-xl bg-white p-3 ring-1 ring-[#E3EAF6]">
                  <p className="text-[11px] font-semibold text-[#5B6B8C]">{row.label}</p>
                  <p className={cn("mt-1 text-[16px] font-bold tabular-nums", m.value === null ? "text-[#94A3B8]" : "text-[#0B1437]")}>{metricText(m, row.format)}</p>
                  {m.label && <p className="text-[11.5px] font-semibold text-[#1652F0]">{m.label}</p>}
                  <p className="mt-1 text-[10.5px] leading-snug text-[#7A88A8]">
                    {m.source}
                    {m.note ? ` · ${m.note}` : ""}
                  </p>
                </div>
              );
            })}
          </section>

          <section className="rounded-2xl bg-white p-4 ring-1 ring-[#E3EAF6]">
            <p className="mb-3 flex items-center gap-2 text-[13px] font-bold text-[#0B1437]">
              <Sparkles className="h-4 w-4 text-[#1652F0]" /> Forecasting
            </p>
            <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
              {[
                ["Permintaan 7 hari", `${num(f.units_7, 1)} unit`],
                ["Permintaan 30 hari", `${num(f.units_30, 1)} unit`],
                ["Permintaan 90 hari", `${num(f.units_90, 1)} unit`],
                ["Omzet 30 hari", formatIDR(f.revenue_30)],
                ["Laba 30 hari", f.profit_30 === null ? "HPP belum lengkap" : formatIDR(f.profit_30)],
                ["Stok sekarang", `${formatNumber(p.stock)} unit`],
                ["Saran beli", f.recommend_stock > 0 ? `${formatNumber(f.recommend_stock)} unit` : "Stok cukup"],
                [
                  "Potensi dead stock",
                  f.dead_stock_units > 0 ? `${formatNumber(f.dead_stock_units)} unit${f.dead_stock_value ? ` · ${formatIDR(f.dead_stock_value)}` : ""}` : "Tidak ada",
                ],
              ].map(([k, v]) => (
                <div key={k} className="rounded-xl bg-[#F7F9FE] p-2.5">
                  <p className="text-[10.5px] font-semibold text-[#5B6B8C]">{k}</p>
                  <p className="mt-0.5 text-[13.5px] font-bold text-[#0B1437] tabular-nums">{v}</p>
                </div>
              ))}
            </div>
            <p className="mt-2.5 text-[11px] leading-relaxed text-[#7A88A8]">
              {f.method} Saran beli menutup 14 hari pengiriman + 30 hari penjualan + 7 hari cadangan. Dead stock = stok melebihi perkiraan 90 hari.
            </p>
          </section>

          <section className="grid gap-4 rounded-2xl bg-white p-4 ring-1 ring-[#E3EAF6] lg:grid-cols-2">
            <div>
              <p className="mb-2 text-[12px] font-bold tracking-wide text-[#44527A] uppercase">Penjualan per toko & marketplace</p>
              {(query.data?.by_store ?? []).length === 0 ? (
                <p className="text-[12px] text-[#7A88A8]">{query.isLoading ? "Memuat…" : "Tidak ada penjualan di periode ini."}</p>
              ) : (
                <ul className="space-y-1.5">
                  {query.data!.by_store.map((s) => (
                    <li key={`${s.name}-${s.channel}`} className="flex items-center justify-between gap-2 text-[12px]">
                      <span className="text-[#0B1437]">
                        {s.name} <span className="text-[#7A88A8]">· {s.channel}</span>
                      </span>
                      <span className="font-semibold tabular-nums">
                        {formatNumber(s.units)} unit · {formatIDR(s.revenue)}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </div>
            <SourceList items={market} title="Market Intelligence" />
          </section>

          <p className="flex items-start gap-1.5 px-1 text-[11px] text-[#7A88A8]">
            <Database className="mt-px h-3.5 w-3.5 shrink-0" /> Data confidence {p.confidence}%: {p.confidence_note}.
          </p>
        </div>
      </aside>
    </div>,
    document.body,
  );
}
