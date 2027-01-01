"use client";

import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, BrainCircuit, CheckCircle2, CircleSlash, Database, LifeBuoy, Loader2, PackageSearch, ShieldCheck, Sparkles, X, XCircle } from "lucide-react";
import { useEffect } from "react";
import { createPortal } from "react-dom";
import { Bar, CartesianGrid, ComposedChart, Legend, Line, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { trendEvidence, trendReason } from "@/features/insight/product-trends/reason-i18n";
import { api, errorMessage } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { cn, formatNumber } from "@/lib/utils/format";
import {
  ACTION_META,
  AVAIL_META,
  CLASS_META,
  RECOVERY_META,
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

export function RecoveryBadge({ value }: { value: NonNullable<TrendProduct["recovery"]>["action"] }) {
  return (
    <span className="inline-flex items-center gap-1 rounded-md bg-[#EAF1FF] px-1.5 py-0.5 text-[10px] font-bold tracking-wide whitespace-nowrap text-[#1652F0]">
      <LifeBuoy className="h-3 w-3" />
      {RECOVERY_META[value].label}
    </span>
  );
}

/** Product Health Decision Engine: availability first, then demand, then the status. */
export function HealthDecision({ p, period }: { p: TrendProduct; period: number }) {
  const { locale } = useLocale();
  const av = p.availability;
  const steps = [
    {
      title: "1. Cek ketersediaan stok",
      result: AVAIL_META[av.status].label,
      tone: AVAIL_META[av.status].tone,
      text:
        av.status === "OUT_OF_STOCK"
          ? "Stok habis: penjualan tidak bisa terjadi, jadi tidak dibaca sebagai turunnya permintaan."
          : av.status === "UNKNOWN"
            ? "Belum ada catatan stok untuk produk ini."
            : av.status === "PARTIAL_STOCK"
            ? `${num(av.current_stock)} unit tersedia, tetapi ${av.variants_out} dari ${av.variants_total} varian habis (${num(av.out_share_pct ?? 0, 0)}% permintaan).`
            : `${num(av.current_stock)} unit tersedia${av.rate_pct !== null ? `, ${num(av.rate_pct, 0)}% hari periode ini tersedia` : ""}.`,
    },
    {
      title: "2. Analisis permintaan",
      result: CLASS_META[p.demand_status].label,
      tone: "text-[#1652F0]",
      text: av.demand_in_stock !== null ? `${num(av.demand_in_stock, 2)} unit/hari pada hari-hari stok tersedia.` : "Permintaan belum terukur.",
    },
    { title: "3. Kondisi produk", result: CLASS_META[p.class].label, tone: "text-[#0B1437]", text: trendReason(p.class_reason, locale) },
  ];
  return (
    <section className="rounded-2xl bg-white p-4 ring-1 ring-[#E3EAF6]">
      <p className="mb-3 flex items-center gap-2 text-[13px] font-bold text-[#0B1437]">
        <PackageSearch className="h-4.5 w-4.5 text-[#1652F0]" /> Product Health Decision
        <span className="ml-auto text-[11px] font-medium text-[#7A88A8]">Periode {period} hari</span>
      </p>
      <ol className="grid gap-2 md:grid-cols-3">
        {steps.map((s) => (
          <li key={s.title} className="rounded-xl bg-[#F7F9FE] p-3">
            <p className="text-[11px] font-semibold text-[#5B6B8C]">{s.title}</p>
            <p className={cn("mt-0.5 text-[14px] font-bold", s.tone)}>{s.result}</p>
            <p className="mt-1 text-[11.5px] leading-relaxed text-[#44527A]">{s.text}</p>
          </li>
        ))}
      </ol>
      {p.evidence.length > 0 && (
        <ul className="mt-3 flex flex-wrap gap-1.5">
          {p.evidence.map((e) => {
            const shown = trendEvidence(e.name, e.value, locale);
            return (
              <li key={e.name} className="rounded-full bg-white px-2.5 py-1 text-[11px] ring-1 ring-[#E3EAF6]">
                <span className="text-[#5B6B8C]">{shown.name}: </span>
                <span className={cn("font-semibold", e.positive ? "text-[#047857]" : "text-[#0B1437]")}>{shown.value}</span>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}

export function AvailabilityPanel({ p }: { p: TrendProduct }) {
  const av = p.availability;
  const items: [string, string][] = [
    ["Stok sekarang", `${num(av.current_stock)} unit${av.safety_stock ? ` · safety ${num(av.safety_stock)}` : ""}`],
    ["Stock availability rate", av.rate_pct === null ? "—" : `${num(av.rate_pct, 0)}%`],
    ...(av.variants_total > 1
      ? ([
          ["Ketersediaan varian", av.variant_rate_pct === null ? "—" : `${num(av.variant_rate_pct, 0)}% permintaan terlayani`],
          ["Varian habis", `${av.variants_out} dari ${av.variants_total}${av.out_share_pct ? ` · ${num(av.out_share_pct, 0)}% permintaan` : ""}`],
        ] as [string, string][])
      : []),
    ["In-stock days", `${av.in_stock_days} hari`],
    ["Out-of-stock days", `${av.out_of_stock_days} hari`],
    ["Permintaan saat stok ada", av.demand_in_stock === null ? "Belum terukur" : `${num(av.demand_in_stock, 2)} unit/hari`],
    ["Inventory coverage", av.cover_days === null ? "—" : `${num(av.cover_days, 0)} hari`],
    ["Lost sales (perkiraan)", av.lost_units > 0 ? `${num(av.lost_units, 1)} unit` : "Tidak ada"],
    ["Potential revenue loss", av.lost_revenue > 0 ? formatIDR(av.lost_revenue) : "Rp 0"],
  ];
  return (
    <section className="rounded-2xl bg-white p-4 ring-1 ring-[#E3EAF6]">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <p className="text-[13px] font-bold text-[#0B1437]">Product Availability</p>
        <span className={cn("text-[12px] font-bold", AVAIL_META[av.status].tone)}>{AVAIL_META[av.status].label}</span>
      </div>
      <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
        {items.map(([k, v]) => (
          <div key={k} className="rounded-xl bg-[#F7F9FE] p-2.5">
            <p className="text-[10.5px] font-semibold text-[#5B6B8C]">{k}</p>
            <p className="mt-0.5 text-[13.5px] font-bold text-[#0B1437] tabular-nums">{v}</p>
          </div>
        ))}
      </div>
      {av.variants && av.variants.length > 0 && <VariantTable variants={av.variants} total={av.variants_total} />}
      <p className="mt-2.5 text-[11px] leading-relaxed text-[#7A88A8]">
        Dari ledger gudang{av.known_since ? ` sejak ${av.known_since}` : ""}. {av.unknown_days > 0 ? `${av.unknown_days} hari periode ini belum punya catatan stok. ` : ""}
        Lost sales = hari stok habis × permintaan saat stok tersedia{av.variants_total > 1 ? ", dihitung per varian (permintaan produk × porsi penjualan varian)" : ""}. Saran isi ulang: {av.replenish > 0 ? `${num(av.replenish)} unit` : "stok cukup"}
        {av.variants_total > 1 ? ", dijumlahkan dari kebutuhan tiap varian karena stok varian lain tidak menggantikannya" : ""}.
      </p>
    </section>
  );
}

function VariantTable({ variants, total }: { variants: NonNullable<TrendProduct["availability"]["variants"]>; total: number }) {
  return (
    <div className="mt-3 overflow-x-auto rounded-xl ring-1 ring-[#E3EAF6]">
      <table className="stack-table w-full min-w-[640px] text-[12px]">
        <thead className="bg-[#F7F9FE] text-left text-[10.5px] font-bold tracking-wide text-[#5B6B8C] uppercase">
          <tr>
            <th className="px-2.5 py-2">Varian</th>
            <th className="px-2 py-2 text-right">Porsi permintaan</th>
            <th className="px-2 py-2 text-right">Stok</th>
            <th className="px-2 py-2">Status</th>
            <th className="px-2 py-2 text-right">Hari habis</th>
            <th className="px-2 py-2 text-right">Penjualan hilang</th>
            <th className="px-2 py-2 text-right">Isi ulang</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-[#EEF2FA]">
          {variants.map((v) => (
            <tr key={v.variant_id}>
              <td className="max-w-[220px] px-2.5 py-1.5">
                <p className="truncate font-semibold text-[#0B1437]" title={v.name || v.sku}>{v.name || v.sku}</p>
                {v.name && <p className="truncate text-[10.5px] text-[#7A88A8]">{v.sku}</p>}
              </td>
              <td className="px-2 py-1.5 text-right tabular-nums">{num(v.share_pct, 1)}%</td>
              <td className="px-2 py-1.5 text-right tabular-nums">
                {num(v.stock)}
                {v.cover_days !== null && <span className="block text-[10.5px] text-[#7A88A8]">{num(v.cover_days, 0)} hari</span>}
              </td>
              <td className={cn("px-2 py-1.5 font-semibold", AVAIL_META[v.status].tone)}>{AVAIL_META[v.status].label}</td>
              <td className="px-2 py-1.5 text-right tabular-nums">{v.out_of_stock_days}</td>
              <td className="px-2 py-1.5 text-right tabular-nums">{v.lost_revenue > 0 ? formatIDR(v.lost_revenue) : "—"}</td>
              <td className="px-2 py-1.5 text-right font-semibold tabular-nums text-[#1652F0]">{v.replenish > 0 ? num(v.replenish) : "—"}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {total > variants.length && <p className="px-2.5 py-1.5 text-[11px] text-[#7A88A8]">Menampilkan {variants.length} dari {total} varian, diurutkan dari porsi permintaan terbesar.</p>}
    </div>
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
      {p.recovery && (
        <div className="mt-3 rounded-xl border border-[#C7D7FE] bg-white p-3">
          <p className="flex items-center gap-2 text-[11.5px] font-bold text-[#0B1437]">
            Product Recovery <RecoveryBadge value={p.recovery.action} />
          </p>
          <p className="mt-1 text-[12px] leading-relaxed text-[#44527A]">{p.recovery.reason}</p>
        </div>
      )}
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
    stock: d.forecast ? null : d.stock,
  }));
  return (
    <div style={{ height }}>
      <ResponsiveContainer width="100%" height="100%">
        <ComposedChart data={rows} margin={{ top: 8, right: 8, left: -12, bottom: 0 }}>
          <CartesianGrid stroke="#EEF2FA" vertical={false} />
          <XAxis dataKey="date" tickFormatter={shortDate} tick={{ fontSize: 10.5, fill: "#5B6B8C" }} minTickGap={22} tickLine={false} axisLine={{ stroke: "#E3EAF6" }} />
          <YAxis yAxisId="u" tick={{ fontSize: 10.5, fill: "#5B6B8C" }} tickLine={false} axisLine={false} allowDecimals={false} />
          <YAxis yAxisId="p" orientation="right" hide />
          <YAxis yAxisId="s" orientation="right" tick={{ fontSize: 10.5, fill: "#94A3B8" }} tickLine={false} axisLine={false} allowDecimals={false} width={36} />
          <Tooltip
            labelFormatter={(v) => shortDate(String(v))}
            formatter={(value, name) => {
              if (value === null || value === undefined) return ["—", name];
              if (name === "Laba") return [formatIDR(Number(value)), name];
              return [`${num(Number(value), name === "Stok" ? 0 : 1)} unit`, name];
            }}
            contentStyle={{ borderRadius: 12, border: "1px solid #E3EAF6", fontSize: 12 }}
          />
          <Legend wrapperStyle={{ fontSize: 11.5 }} />
          <Bar yAxisId="u" dataKey="actual" name="Unit terjual" fill="#1652F0" radius={[3, 3, 0, 0]} maxBarSize={14} />
          <Line yAxisId="u" dataKey="forecast" name="Perkiraan" stroke="#0EA5E9" strokeDasharray="5 4" strokeWidth={2} dot={false} connectNulls />
          <Line yAxisId="p" dataKey="profit" name="Laba" stroke="#10B981" strokeWidth={1.6} dot={false} connectNulls />
          <Line yAxisId="s" dataKey="stock" name="Stok" type="stepAfter" stroke="#94A3B8" strokeWidth={1.4} dot={false} />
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
  const stageIndex = p.stage ? STAGES.indexOf(p.stage) : -1;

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
                    <span className={cn("block h-1.5 rounded-full", stageIndex >= 0 && i <= stageIndex ? "bg-[#1652F0]" : "bg-[#E3EAF6]")} />
                    <span className={cn("mt-1.5 block text-[10.5px] font-semibold", s === p.stage ? "text-[#1652F0]" : "text-[#94A3B8]")}>{STAGE_META[s].label}</span>
                  </li>
                ))}
              </ol>
              <p className="mt-2 text-[12px] text-[#44527A]">
                {p.stage ? STAGE_META[p.stage].text : "Tahap belum dapat ditentukan: penjualan terlalu sedikit"}
                {p.first_sale ? ` · terjual pertama ${shortDate(p.first_sale)}` : " · belum pernah terjual"}
              </p>
            </div>
          </div>

          <HealthDecision p={p} period={period} />

          <RecommendationPanel p={p} />

          <AvailabilityPanel p={p} />

          <section className="rounded-2xl bg-white p-4 ring-1 ring-[#E3EAF6]">
            <div className="mb-2 flex items-center justify-between">
              <p className="text-[13px] font-bold text-[#0B1437]">Trend Analytics</p>
              <p className="text-[11px] text-[#5B6B8C]">Unit harian, laba, stok, dan perkiraan 30 hari</p>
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
