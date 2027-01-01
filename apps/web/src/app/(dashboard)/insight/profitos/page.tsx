"use client";

import Link from "next/link";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useAuth } from "@/features/insight/auth-context";
import Topbar from "@/features/insight/components/Topbar";
import { DateRangeSelect, dateRangeBounds, type DateRangeValue } from "@/components/enterprise/date-range-filter";
import { Pager, SortTh, compareBy, downloadCSV, useSort } from "@/features/insight/adengine/shared";
import "@/features/insight/styles/sales.css";
import "@/features/insight/styles/ad-cost.css";
import "@/features/insight/styles/adengine.css";
import "@/features/insight/styles/profitos.css";
import { useResponsiveDateRange } from "@/features/dashboard/use-responsive-date-range";

// ProfitOS Overview: profit and loss of a period calculated like PROViO Finance
// (GET /api/v1/finance/profit-overview; on the active basis the same figures as
// /finance), against the previous period of the same length. Without Finance
// access it falls back to the ProfitOS estimate (/api/v1/insight/profitos/overview).

type CostLine = { key: string; label: string; amount: number; note: string; group: string };
type Summary = {
  from: string;
  to: string;
  days: number;
  revenue: number;
  orders: number;
  units: number;
  products: number;
  costs: CostLine[];
  total_cost: number;
  profit: number;
  margin_pct: number;
  aov: number;
  ad_spend: number;
  ad_spend_products: number;
  roas: number;
  break_even_roas: number;
  tacos: number;
  return_on_cogs: number;
  cogs: number;
  cogs_estimated: number;
  products_estimated: number;
  revenue_estimated_pct: number;
};
type Product = {
  sku: string;
  product_name: string;
  revenue: number;
  profit: number;
  margin_pct: number;
  total_qty: number;
  cogs_cost: number;
  ad_cost: number;
  admin_fee_nominal: number;
  promo_nominal: number;
  shipping_nominal: number;
  processing_nominal: number;
  fees_total?: number; // every Shopee deduction (Finance)
  ops_cost?: number; // Cost Management share (Finance)
  roas_real: number;
  roas_impas: number;
  harga_satuan_cogs: number;
  cogs_estimated: boolean;
  freq: number;
  image_url: string;
};
type Daily = { tanggal: string; total_revenue: number; total_profit: number };
type Unallocated = { nama_iklan: string; sisa_biaya: number };
type Overview = {
  current: Summary;
  previous: Summary | null;
  daily: Daily[];
  products: Product[];
  unallocated_ads: Unallocated[];
  data_from: string;
  data_to: string;
  pareto: { products: number; top80: number; top80_pct: number; top_product: string; top_share: number; loss_products: number; loss_amount: number };
};
type SortKey = "revenue" | "profit" | "margin_pct" | "total_qty" | "cogs_cost" | "ad_cost" | "fees" | "roas_real";
type Filter = "all" | "loss" | "estimated";

const idr = new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 });
const idrCompact = new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", notation: "compact", maximumFractionDigits: 1 });
const num = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 0 });
const dec = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 2 });
const pct = (v: number, d = 1) => `${new Intl.NumberFormat("id-ID", { maximumFractionDigits: d }).format(v)}%`;
const dayFmt = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short" });
const parseDay = (iso: string) => new Date(`${iso}T00:00:00`);
const fees = (p: Product) => p.fees_total ?? p.admin_fee_nominal + p.promo_nominal + p.shipping_nominal + p.processing_nominal;

const RANGE_KEY = "provio_profitos_range";
const BASIS_KEY = "provio_profitos_basis";
type Basis = "active" | "completed";
const BASES: { value: Basis; label: string; hint: string }[] = [
  {
    value: "active",
    label: "Pesanan aktif",
    hint: "Pesanan yang sudah dibayar dan belum batal atau retur (perlu dikirim, dikirim, selesai). Mendekati angka penjualan Shopee, tanpa pesanan batal dan belum bayar.",
  },
  { value: "completed", label: "Pesanan selesai", hint: "Hanya pesanan berstatus Selesai: laba yang sudah pasti, tetapi pesanan beberapa hari terakhir belum masuk." },
];
const PAGE_SIZE = 20;

/** Months (YYYY-MM, newest first) from the first order month to this month; 12 when unknown. */
function pickerMonths(firstOrder: string): string[] {
  const out: string[] = [];
  const d = new Date();
  d.setDate(1);
  const stop = firstOrder ? firstOrder.slice(0, 7) : "";
  for (let i = 0; i < 36; i++) {
    const ym = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
    out.push(ym);
    if ((stop && ym <= stop) || (!stop && i >= 11)) break;
    d.setMonth(d.getMonth() - 1);
  }
  return out;
}

function change(cur: number, prev: number | undefined): number | null {
  if (prev === undefined || prev === 0) return null;
  const v = ((cur - prev) / Math.abs(prev)) * 100;
  return Number.isFinite(v) ? v : null;
}

function Delta({ value, goodUp, label }: { value: number | null; goodUp: boolean; label: string }) {
  if (value === null) return null;
  return (
    <span className={`pv-adcost-delta ${(value >= 0) === goodUp ? "is-good" : "is-bad"}`}>
      {value >= 0 ? "▲" : "▼"} {new Intl.NumberFormat("id-ID", { maximumFractionDigits: Math.abs(value) >= 100 ? 0 : 1 }).format(Math.abs(value))}
      {label === "poin" ? " poin" : "%"}
    </span>
  );
}

type Unit = "day" | "week" | "month";
const monthFmt = new Intl.DateTimeFormat("id-ID", { month: "short", year: "2-digit" });
const monthLongFmt = new Intl.DateTimeFormat("id-ID", { month: "long", year: "numeric" });
const localKey = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;

/** Days up to two months; longer periods (all time) by week, past a year by month. */
function bucketTrend(days: Daily[]): { unit: Unit; points: Daily[] } {
  if (days.length <= 62) return { unit: "day", points: days };
  const unit: Unit = days.length <= 400 ? "week" : "month";
  const map = new Map<string, Daily>();
  for (const d of days) {
    const dt = parseDay(d.tanggal);
    let key: string;
    if (unit === "week") {
      dt.setDate(dt.getDate() - ((dt.getDay() + 6) % 7)); // Monday
      key = localKey(dt);
    } else {
      key = `${d.tanggal.slice(0, 7)}-01`;
    }
    const b = map.get(key) ?? { tanggal: key, total_revenue: 0, total_profit: 0 };
    b.total_revenue += d.total_revenue;
    b.total_profit += d.total_profit;
    map.set(key, b);
  }
  return { unit, points: Array.from(map.values()).sort((a, b) => a.tanggal.localeCompare(b.tanggal)) };
}

/** Keep short-period charts on a continuous calendar axis, including zero-sale days. */
function fillDailyRange(days: Daily[], from: string, to: string): Daily[] {
  if (!from || !to) return days;
  const first = parseDay(from);
  const last = parseDay(to);
  const count = Math.floor((last.getTime() - first.getTime()) / 86_400_000) + 1;
  if (count < 1 || count > 62) return days;

  const byDate = new Map(days.map((day) => [day.tanggal, day]));
  return Array.from({ length: count }, (_, i) => {
    const date = new Date(first);
    date.setDate(first.getDate() + i);
    const key = localKey(date);
    return byDate.get(key) ?? { tanggal: key, total_revenue: 0, total_profit: 0 };
  });
}

function pointLabel(iso: string, unit: Unit, long = false): string {
  const d = parseDay(iso);
  if (unit === "month") return long ? monthLongFmt.format(d) : monthFmt.format(d);
  if (unit === "week" && long) {
    const end = new Date(d);
    end.setDate(d.getDate() + 6);
    return `${dayFmt.format(d)} – ${dayFmt.format(end)}`;
  }
  return dayFmt.format(d);
}

/** Revenue (bars) and net profit (line) per day, week or month on one Rupiah axis. */
function TrendChart({ days, unit }: { days: Daily[]; unit: Unit }) {
  const [hover, setHover] = useState<number | null>(null);
  const W = 900;
  const H = 240;
  const padL = 64;
  const padB = 22;
  const top = 10;
  const plotW = W - padL - 8;
  const plotH = H - padB - top;
  const max = Math.max(1, ...days.map((d) => Math.max(d.total_revenue, d.total_profit)));
  const min = Math.min(0, ...days.map((d) => d.total_profit));
  const y = (v: number) => top + ((max - v) / (max - min)) * plotH;
  const slot = plotW / Math.max(1, days.length);
  const barW = Math.max(2, Math.min(26, slot - 3));
  const ticks = [min, 0, max / 2, max].filter((v, i, a) => a.indexOf(v) === i);
  const labelEvery = Math.max(1, Math.ceil(days.length / 10));
  const linePts = days.map((d, i) => `${padL + i * slot + slot / 2},${y(d.total_profit)}`).join(" ");
  const h = hover !== null ? days[hover] : null;

  return (
    <div className="pv-adcost-chart" onMouseLeave={() => setHover(null)}>
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label="Pendapatan dan laba bersih" preserveAspectRatio="none">
        {ticks.map((t) => (
          <g key={t}>
            <line x1={padL} x2={W - 8} y1={y(t)} y2={y(t)} className={t === 0 ? "pv-pf-zero" : "pv-adcost-grid"} />
            <text x={padL - 8} y={y(t) + 4} textAnchor="end" className="pv-adcost-axis">
              {idrCompact.format(t)}
            </text>
          </g>
        ))}
        {days.map((d, i) => {
          const x = padL + i * slot + (slot - barW) / 2;
          const yt = y(Math.max(0, d.total_revenue));
          const bh = y(0) - yt;
          const r = Math.min(4, barW / 2, Math.max(0, bh));
          return (
            <g key={d.tanggal} onMouseEnter={() => setHover(i)}>
              <rect x={padL + i * slot} y={top} width={slot} height={plotH} fill="transparent" />
              {bh > 0 && (
                <path
                  d={`M${x},${y(0)} V${yt + r} Q${x},${yt} ${x + r},${yt} H${x + barW - r} Q${x + barW},${yt} ${x + barW},${yt + r} V${y(0)} Z`}
                  className={`pv-pf-bar ${hover === i ? "is-hover" : ""}`}
                />
              )}
              {i % labelEvery === 0 && (
                <text x={padL + i * slot + slot / 2} y={H - 6} textAnchor="middle" className="pv-adcost-axis">
                  {pointLabel(d.tanggal, unit)}
                </text>
              )}
            </g>
          );
        })}
        <polyline points={linePts} className="pv-pf-line" />
        {days.map((d, i) => (
          <circle key={d.tanggal} cx={padL + i * slot + slot / 2} cy={y(d.total_profit)} r={hover === i ? 5 : 3} className="pv-pf-dot" />
        ))}
      </svg>
      {h && hover !== null && (
        <div className="pv-adcost-tip" style={{ left: `${((padL + hover * slot + slot / 2) / W) * 100}%` }} role="status">
          <strong>{unit === "week" ? `Minggu ${pointLabel(h.tanggal, unit, true)}` : pointLabel(h.tanggal, unit, true)}</strong>
          <span>Pendapatan {idr.format(h.total_revenue)}</span>
          <span>Laba bersih {idr.format(h.total_profit)}</span>
          <span>Margin {h.total_revenue > 0 ? pct((h.total_profit / h.total_revenue) * 100) : "—"}</span>
        </div>
      )}
    </div>
  );
}

export default function ProfitOSOverviewPage() {
  const { authFetch } = useAuth();
  const [range, setRange] = useResponsiveDateRange("LAST_30_DAYS");
  const [data, setData] = useState<Overview | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const [filter, setFilter] = useState<Filter>("all");
  const { sort, toggle } = useSort<SortKey>("profit");
  const [page, setPage] = useState(1);
  const reqId = useRef(0);

  const [basis, setBasis] = useState<Basis>("active");
  const [finance, setFinance] = useState(true);
  useEffect(() => {
    try {
      const saved = sessionStorage.getItem(RANGE_KEY);
      if (saved) setRange(saved);
      const b = sessionStorage.getItem(BASIS_KEY);
      if (b === "active" || b === "completed") setBasis(b);
    } catch {
      /* storage unavailable */
    }
  }, [setRange]);
  function changeBasis(v: Basis) {
    setBasis(v);
    try {
      sessionStorage.setItem(BASIS_KEY, v);
    } catch {
      /* storage unavailable */
    }
  }
  function changeRange(v: DateRangeValue) {
    setRange(v);
    try {
      sessionStorage.setItem(RANGE_KEY, v);
    } catch {
      /* storage unavailable */
    }
  }

  const load = useCallback(async () => {
    const id = ++reqId.current;
    const { from, to } = dateRangeBounds(range);
    setLoading(true);
    setError(null);
    try {
      const qs = new URLSearchParams();
      if (from) qs.set("from", from);
      if (to) qs.set("to", to);
      qs.set("basis", basis);
      let res = await authFetch(`/api/v1/finance/profit-overview?${qs.toString()}`);
      const fromFinance = res.status !== 403 && res.status !== 404;
      if (!fromFinance) res = await authFetch(`/api/v1/insight/profitos/overview?${qs.toString()}`);
      if (!res.ok) {
        let msg = "Gagal memuat ProfitOS";
        try {
          const b = await res.json();
          if (typeof b?.error === "string") msg = b.error;
        } catch {
          /* not JSON */
        }
        throw new Error(msg);
      }
      const body: Overview = await res.json();
      if (id === reqId.current) {
        setData(body);
        setFinance(fromFinance);
      }
    } catch (err) {
      if (id === reqId.current) setError(err instanceof Error ? err.message : "Gagal memuat ProfitOS");
    } finally {
      if (id === reqId.current) setLoading(false);
    }
  }, [authFetch, range, basis]);
  useEffect(() => {
    load();
  }, [load]);

  const c = data?.current;
  // The previous period is compared only when it has enough orders; with the
  // order history starting inside it the percentages mean nothing.
  const prevRaw = data?.previous ?? undefined;
  const comparable = !!prevRaw && !!c && prevRaw.orders >= Math.max(10, c.orders * 0.25);
  const p = comparable ? prevRaw : undefined;
  const [firstOrder, setFirstOrder] = useState("");
  useEffect(() => {
    if (data?.data_from) setFirstOrder(data.data_from);
  }, [data]);
  const months = useMemo(() => pickerMonths(firstOrder), [firstOrder]);
  const trend = useMemo(
    () => bucketTrend(fillDailyRange(data?.daily ?? [], data?.current?.from ?? "", data?.current?.to ?? "")),
    [data],
  );

  const rows = useMemo(() => {
    const q = search.trim().toLowerCase();
    return (data?.products ?? [])
      .filter((x) => (filter === "loss" ? x.profit < 0 : filter === "estimated" ? x.cogs_estimated : true))
      .filter((x) => !q || x.product_name.toLowerCase().includes(q) || x.sku.toLowerCase().includes(q))
      .sort(compareBy<Product>((x) => (sort.key === "fees" ? fees(x) : x[sort.key]), sort.desc));
  }, [data, search, filter, sort]);
  useEffect(() => setPage(1), [search, filter, sort, data]);
  const pages = Math.max(1, Math.ceil(rows.length / PAGE_SIZE));
  const visible = rows.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE);
  const lossCount = (data?.products ?? []).filter((x) => x.profit < 0).length;
  const estCount = (data?.products ?? []).filter((x) => x.cogs_estimated).length;

  function exportCSV() {
    downloadCSV(
      `profitos-${c?.from}-${c?.to}.csv`,
      ["Produk", "SKU", "Terjual", "Pendapatan", "HPP", "HPP perkiraan", "Iklan", "Biaya Shopee", "Laba", "Margin %", "ROAS"],
      rows.map((x) => [x.product_name, x.sku, x.total_qty, x.revenue, x.cogs_cost, x.cogs_estimated ? "ya" : "tidak", x.ad_cost, fees(x), x.profit, x.margin_pct, x.roas_real]),
    );
  }

  const compareLabel = "";
  const kpis = c
    ? [
        { label: finance ? "Penjualan Bersih" : "Pendapatan", value: idr.format(c.revenue), change: change(c.revenue, p?.revenue), goodUp: true, hint: `${num.format(c.units)} produk terjual` },
        { label: basis === "active" ? "Pesanan Aktif" : "Pesanan Selesai", value: num.format(c.orders), change: change(c.orders, p?.orders), goodUp: true, hint: `Rata-rata ${idr.format(c.aov)} per pesanan` },
        { label: "Total Biaya", value: idr.format(c.total_cost), change: change(c.total_cost, p?.total_cost), goodUp: false, hint: `${pct(c.revenue > 0 ? (c.total_cost / c.revenue) * 100 : 0)} dari pendapatan` },
        {
          label: "Laba Bersih",
          value: idr.format(c.profit),
          change: change(c.profit, p?.profit),
          goodUp: true,
          hint: `Margin ${pct(c.margin_pct)}`,
          tone: c.profit < 0 ? "is-loss" : "",
        },
      ]
    : [];

  return (
    <>
      <Topbar title="ProfitOS Overview">
        <DateRangeSelect value={range} onChange={changeRange} months={months} align="start" />
        <Link href="/insight/revenue-profit" className="pv-topbar-btn">
          Revenue &amp; Profit Comparison
        </Link>
        <button type="button" className="pv-topbar-btn" onClick={exportCSV} disabled={!rows.length}>
          Ekspor CSV
        </button>
      </Topbar>
      <div className="db-content pv-sales pv-adcost pv-pf">
        <div className="pv-pf-basis">
          <div className="pv-adcost-presets" role="group" aria-label="Basis pesanan">
            {BASES.map((b) => (
              <button
                key={b.value}
                type="button"
                title={b.hint}
                className={`pv-adcost-chip ${basis === b.value ? "is-active" : ""}`}
                onClick={() => changeBasis(b.value)}
              >
                {b.label}
              </button>
            ))}
          </div>
          <span>{BASES.find((b) => b.value === basis)?.hint}</span>
        </div>

        <div className="pv-pf-period">
          {c?.from && c?.to && (
            <span>
              {range === "ALL" && <strong>Semua waktu: </strong>}
              <strong>
                {dayFmt.format(parseDay(c.from))} – {dayFmt.format(parseDay(c.to))} {parseDay(c.to).getFullYear()}
              </strong>{" "}
              · {num.format(c.days)} hari · {basis === "active" ? "pesanan aktif" : "pesanan selesai"}
              {range === "ALL" && " · dari pesanan pertama sampai terakhir; iklan dan biaya dihitung pada rentang yang sama"}
            </span>
          )}
          {prevRaw && (
            <span>
              {comparable
                ? `Perubahan dibanding ${dayFmt.format(parseDay(prevRaw.from))} – ${dayFmt.format(parseDay(prevRaw.to))}`
                : `Perbandingan disembunyikan: periode sebelumnya hanya ${num.format(prevRaw.orders)} pesanan`}
            </span>
          )}
        </div>

        {c && c.products_estimated > 0 && (
          <div className="pv-pf-callout" role="note">
            <span className="pv-pf-callout-icon" aria-hidden="true">!</span>
            <p>
              <strong>
                HPP belum diisi untuk {num.format(c.products_estimated)} dari {num.format(c.products)} produk ({pct(c.revenue_estimated_pct, 0)} pendapatan).
              </strong>{" "}
              {finance
                ? "HPP-nya dihitung Rp0 seperti di PROViO Finance, jadi laba terlihat lebih besar dari sebenarnya."
                : "Untuk sementara HPP-nya diperkirakan 45% dari harga jual, jadi laba bisa berbeda dari sebenarnya."}
            </p>
            <Link href="/purchase/cost" className="pv-topbar-btn">
              Lengkapi HPP
            </Link>
          </div>
        )}

        {error ? (
          <div className="pv-sales-empty is-error">
            <p>{error}</p>
            <button type="button" className="pv-topbar-btn" onClick={load}>
              Coba lagi
            </button>
          </div>
        ) : (
          <>
            <div className={`pv-sales-kpis pv-pf-kpis ${loading ? "pv-adcost-kpis is-loading" : ""}`}>
              {kpis.map((k) => (
                <div key={k.label} className={`pv-sales-kpi ${k.tone ?? ""}`}>
                  <span className="pv-sales-kpi-label">{k.label}</span>
                  <span className="pv-sales-kpi-value">{k.value}</span>
                  <Delta value={k.change} goodUp={k.goodUp} label={compareLabel} />
                  <span className="pv-sales-kpi-hint">{k.hint}</span>
                </div>
              ))}
            </div>

            {c && c.revenue === 0 && !loading && (
              <div className="pv-pf-no-orders" role="status">
                Tidak ada {basis === "active" ? "pesanan aktif" : "pesanan selesai"} pada periode ini. Ringkasan tetap ditampilkan dengan nilai nol.
              </div>
            )}
            {c && (
              <>
                  <div className="pv-pf-grid">
                    <section className="pv-sales-card pv-ae-panel" aria-label="Laba rugi">
                      <h3 className="pv-ae-card-title">Laba rugi</h3>
                      <p className="pv-ae-card-sub">Dari pendapatan ke laba bersih; batang menunjukkan porsi dari pendapatan.</p>
                      <div className="pv-pf-pl">
                        <div className="pv-pf-pl-row is-total">
                          <span className="pv-pf-pl-label">{finance ? "Penjualan bersih" : "Pendapatan"}</span>
                          <span className="pv-pf-pl-bar" aria-hidden="true">
                            <span style={{ width: "100%" }} />
                          </span>
                          <span className="pv-pf-pl-amount">{idr.format(c.revenue)}</span>
                          <span className="pv-pf-pl-pct">100%</span>
                        </div>
                        {c.costs.map((x) => {
                          const share = c.revenue > 0 ? (x.amount / c.revenue) * 100 : 0;
                          return (
                            <div key={x.key} className="pv-pf-pl-row">
                              <span className="pv-pf-pl-label">
                                − {x.label}
                                {x.note && <small>{x.note}</small>}
                              </span>
                              <span className="pv-pf-pl-bar is-cost" aria-hidden="true">
                                <span style={{ width: `${Math.min(100, share)}%` }} />
                              </span>
                              <span className="pv-pf-pl-amount">{idr.format(x.amount)}</span>
                              <span className="pv-pf-pl-pct">{pct(share)}</span>
                            </div>
                          );
                        })}
                        <div className={`pv-pf-pl-row is-result ${c.profit < 0 ? "is-loss" : ""}`}>
                          <span className="pv-pf-pl-label">= Laba bersih</span>
                          <span className="pv-pf-pl-bar" aria-hidden="true">
                            <span style={{ width: `${Math.min(100, Math.abs(c.margin_pct))}%` }} />
                          </span>
                          <span className="pv-pf-pl-amount">{idr.format(c.profit)}</span>
                          <span className="pv-pf-pl-pct">{pct(c.margin_pct)}</span>
                        </div>
                      </div>
                      <p className="pv-ae-note pv-pf-manage">
                        Tambahkan biaya operasional (gaji, packing, sewa) di{" "}
                        <Link href="/finance/costs" className="pv-sales-link">
                          PROViO Finance · Cost Management
                        </Link>
                        .
                      </p>
                    </section>

                    <section className="pv-sales-card pv-ae-panel" aria-label="Rasio">
                      <h3 className="pv-ae-card-title">Rasio</h3>
                      <p className="pv-ae-card-sub">Kesehatan laba dan efisiensi iklan periode ini.</p>
                      <dl className="pv-pf-ratios">
                        <div>
                          <dt>Margin bersih</dt>
                          <dd className={c.margin_pct < 0 ? "is-bad" : ""}>
                            {pct(c.margin_pct)}
                            <Delta value={p && Math.abs(p.margin_pct) <= 100 ? c.margin_pct - p.margin_pct : null} goodUp label="poin" />
                          </dd>
                          <small>Laba bersih ÷ pendapatan</small>
                        </div>
                        <div>
                          <dt>ROAS</dt>
                          <dd className={c.break_even_roas > 0 && c.roas > 0 && c.roas < c.break_even_roas ? "is-bad" : ""}>
                            {c.roas > 0 ? dec.format(c.roas) : "—"}
                          </dd>
                          <small>
                            {finance ? "Penjualan bersih ÷ iklan sebelum PPN" : "Pendapatan ÷ iklan"} · impas di{" "}
                            {c.break_even_roas > 0 ? dec.format(c.break_even_roas) : "—"}
                          </small>
                        </div>
                        <div>
                          <dt>TACoS</dt>
                          <dd>{c.revenue > 0 ? pct(c.tacos) : "—"}</dd>
                          <small>Iklan ÷ pendapatan</small>
                        </div>
                        <div>
                          <dt>Return on HPP</dt>
                          <dd className={c.return_on_cogs < 0 ? "is-bad" : ""}>{c.cogs > 0 ? pct(c.return_on_cogs) : "—"}</dd>
                          <small>Laba bersih ÷ HPP</small>
                        </div>
                        <div>
                          <dt>Produk rugi</dt>
                          <dd className={data!.pareto.loss_products > 0 ? "is-bad" : ""}>{num.format(data!.pareto.loss_products)}</dd>
                          <small>Total rugi {idr.format(data!.pareto.loss_amount)}</small>
                        </div>
                        <div>
                          <dt>Konsentrasi</dt>
                          <dd>{num.format(data!.pareto.top80)} produk</dd>
                          <small>
                            Menghasilkan 80% pendapatan ({pct(data!.pareto.top80_pct, 0)} dari {num.format(data!.pareto.products)} produk)
                          </small>
                        </div>
                      </dl>
                    </section>
                  </div>

                  <section className="pv-sales-card pv-ae-panel" aria-label="Tren harian">
                    <div className="pv-adcost-head">
                      <h3>Pendapatan dan laba bersih per {trend.unit === "day" ? "hari" : trend.unit === "week" ? "minggu" : "bulan"}</h3>
                      <span className="pv-pf-legend">
                        <span className="pv-pf-key is-bar" /> Pendapatan
                        <span className="pv-pf-key is-line" /> Laba bersih
                      </span>
                    </div>
                    {data!.daily.length > 0 ? (
                      <TrendChart days={trend.points} unit={trend.unit} />
                    ) : (
                      <p className="pv-adcost-muted">Tidak ada data harian.</p>
                    )}
                    <p className="pv-ae-note pv-pf-chart-note">
                      {finance && basis === "active"
                        ? "Laba harian sama dengan grafik PROViO Finance: penjualan bersih − HPP − potongan Shopee − iklan − biaya operasional hari itu."
                        : finance
                          ? "Laba di grafik = penjualan bersih − HPP − potongan Shopee − iklan produk − biaya operasional pesanan selesai. Iklan tanpa penjualan hanya masuk ke total periode."
                          : "Laba di grafik = pendapatan − HPP − biaya Shopee − iklan produk. Iklan non-produk dan biaya operasional hanya masuk ke total periode."}
                    </p>
                  </section>

                  <section className="pv-sales-card" aria-label="Laba per produk">
                    <div className="pv-pf-table-head">
                      <h3 className="pv-ae-card-title">Laba per produk</h3>
                      <p className="pv-ae-card-sub">
                        {finance
                          ? "Seperti PROViO Finance: Biaya Shopee = semua potongan Shopee pada pesanannya; laba juga dikurangi iklan produk (dengan PPN) dan biaya operasional. ROAS merah berarti iklan produk itu di bawah titik impas."
                          : "Biaya Shopee = admin, layanan, dan proses pesanan. ROAS merah berarti iklan produk itu di bawah titik impas."}
                      </p>
                    </div>
                    <div className="pv-sales-filters pv-ae-filter-row">
                      <label className="pv-sales-search">
                        <span className="pv-sr-only">Cari produk</span>
                        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
                          <circle cx="11" cy="11" r="7" />
                          <path d="m21 21-4.3-4.3" />
                        </svg>
                        <input type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Cari produk atau SKU" />
                      </label>
                      <div className="pv-adcost-presets" role="group" aria-label="Filter produk">
                        {(
                          [
                            ["all", `Semua (${num.format(data!.products.length)})`],
                            ["loss", `Rugi (${num.format(lossCount)})`],
                            ["estimated", `${finance ? "Tanpa HPP" : "HPP perkiraan"} (${num.format(estCount)})`],
                          ] as [Filter, string][]
                        ).map(([k, label]) => (
                          <button key={k} type="button" className={`pv-adcost-chip ${filter === k ? "is-active" : ""}`} onClick={() => setFilter(k)}>
                            {label}
                          </button>
                        ))}
                      </div>
                    </div>
                    <div className={`pv-sales-table-wrap ${loading ? "is-loading" : ""}`}>
                      <table className="stack-table pv-sales-table pv-ae-table">
                        <thead>
                          <tr>
                            <th>Produk</th>
                            <SortTh k="total_qty" label="Terjual" sort={sort} onSort={toggle} />
                            <SortTh k="revenue" label="Pendapatan" sort={sort} onSort={toggle} />
                            <SortTh k="cogs_cost" label="HPP" sort={sort} onSort={toggle} />
                            <SortTh k="ad_cost" label="Iklan" sort={sort} onSort={toggle} />
                            <SortTh k="fees" label="Biaya Shopee" sort={sort} onSort={toggle} title="Admin, layanan, ongkir, dan proses pesanan" />
                            <SortTh k="profit" label="Laba" sort={sort} onSort={toggle} />
                            <SortTh k="margin_pct" label="Margin" sort={sort} onSort={toggle} />
                            <SortTh k="roas_real" label="ROAS" sort={sort} onSort={toggle} title="Pendapatan ÷ iklan produk; di bawahnya ROAS impas" />
                          </tr>
                        </thead>
                        <tbody>
                          {visible.length === 0 ? (
                            <tr>
                              <td colSpan={9} className="pv-adcost-muted" style={{ textAlign: "center", padding: 24 }}>
                                Tidak ada produk.
                              </td>
                            </tr>
                          ) : (
                            visible.map((x) => (
                              <tr key={`${x.product_name}-${x.sku}`}>
                                <td>
                                  <div className="pv-ae-camp">
                                    {x.image_url ? (
                                      // eslint-disable-next-line @next/next/no-img-element
                                      <img src={x.image_url} alt="" loading="lazy" className="pv-ae-thumb" />
                                    ) : (
                                      <span className="pv-ae-thumb pv-pf-noimg" aria-hidden="true" />
                                    )}
                                    <div className="pv-ae-camp-text">
                                      <div className="pv-adcost-name pv-pf-name" title={x.product_name}>
                                        {x.product_name}
                                      </div>
                                      <div className="pv-adcost-sub">
                                        {x.sku || "—"} · {num.format(x.freq)} pesanan
                                      </div>
                                    </div>
                                  </div>
                                </td>
                                <td className="is-num">{num.format(x.total_qty)}</td>
                                <td className="is-num">{idr.format(x.revenue)}</td>
                                <td className="is-num">
                                  {idr.format(x.cogs_cost)}
                                  <div className={`pv-adcost-sub ${x.cogs_estimated ? "pv-pf-est" : ""}`}>
                                    {x.cogs_estimated ? (finance ? "HPP belum diisi" : "perkiraan 45%") : `${idr.format(x.harga_satuan_cogs)}/unit`}
                                  </div>
                                </td>
                                <td className="is-num">{x.ad_cost > 0 ? idr.format(x.ad_cost) : "—"}</td>
                                <td className="is-num">{idr.format(fees(x))}</td>
                                <td className={`is-num ${x.profit < 0 ? "pv-adcost-bad" : ""}`}>{idr.format(x.profit)}</td>
                                <td className={`is-num ${x.margin_pct < 0 ? "pv-adcost-bad" : ""}`}>{pct(x.margin_pct)}</td>
                                <td className={`is-num ${x.ad_cost > 0 && x.roas_impas > 0 && x.roas_real < x.roas_impas ? "pv-adcost-bad" : ""}`}>
                                  {x.ad_cost > 0 ? dec.format(x.roas_real) : <span className="pv-adcost-muted">Organik</span>}
                                  {x.ad_cost > 0 && x.roas_impas > 0 && <div className="pv-adcost-sub">impas {dec.format(x.roas_impas)}</div>}
                                </td>
                              </tr>
                            ))
                          )}
                        </tbody>
                      </table>
                    </div>
                    <Pager page={page} pages={pages} setPage={setPage} />
                  </section>

                  {data!.unallocated_ads.length > 0 && (
                    <section className="pv-sales-card pv-ae-panel" aria-label="Iklan tanpa penjualan">
                      <h3 className="pv-ae-card-title">Iklan tanpa penjualan ({num.format(data!.unallocated_ads.length)})</h3>
                      <p className="pv-ae-card-sub">
                        {finance
                          ? "Iklan (dengan PPN) yang produknya tidak terjual di hari iklannya, serta iklan toko. Biayanya masuk ke total iklan, tidak ke laba per produk."
                          : "Kampanye yang berbiaya pada periode ini tetapi produknya tidak punya pesanan pada basis ini. Biayanya tetap masuk ke total iklan."}
                      </p>
                      <ul className="pv-ae-list">
                        {data!.unallocated_ads.slice(0, 8).map((a) => (
                          <li key={a.nama_iklan}>
                            <span className="pv-adcost-name pv-pf-name">{a.nama_iklan}</span>
                            <span className="pv-ae-list-figs">
                              <strong>{idr.format(a.sisa_biaya)}</strong>
                            </span>
                          </li>
                        ))}
                      </ul>
                    </section>
                  )}
              </>
            )}
          </>
        )}
      </div>
    </>
  );
}
