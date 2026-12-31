"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { DateRangeSelect, dateRangeBounds } from "@/components/enterprise/date-range-filter";
import { downloadCSV } from "@/features/insight/adengine/shared";
import { useAuth } from "@/features/insight/auth-context";
import Topbar from "@/features/insight/components/Topbar";
import "@/features/insight/styles/sales.css";
import "@/features/insight/styles/ad-cost.css";
import "@/features/insight/styles/adengine.css";
import "@/features/insight/styles/profitos.css";
import { fetchFinanceCosts, financeFigures, productKey, variantKey } from "@/features/insight/profitos-finance";
import "@/features/insight/styles/portfolio.css";
import { useResponsiveDateRange } from "@/features/dashboard/use-responsive-date-range";

// Product Portfolio: every product (or variant) placed by revenue (x) and net
// profit margin (y) for the period and order basis of ProfitOS; dot size is
// the profit. The quadrants split at the median revenue and median margin of
// the merchant's own products; the break-even line (margin 0) is drawn too.
// Revenue and profit follow PROViO Finance (actual Shopee deductions, ads with
// PPN, Cost Management) when the user may see Finance.

type Item = {
  key: string;
  name: string;
  sub: string;
  image: string;
  revenue: number;
  profit: number;
  margin: number;
  qty: number;
  adCost: number;
  /** HPP missing (Finance counts it Rp0) or estimated: the margin is not real yet. */
  estimated: boolean;
};
type ProductApi = {
  sku: string;
  product_name: string;
  image_url: string;
  revenue: number;
  profit: number;
  margin_pct: number;
  total_qty: number;
  ad_cost: number;
  cogs_estimated: boolean;
};
type SkuApi = {
  sku: string;
  variation: string;
  product_name: string;
  revenue: number;
  profit: number;
  margin_pct: number;
  total_qty: number;
  ad_cost: number;
  cogs_estimated: boolean;
};
type Overview = { current: { from: string; to: string; days: number }; products: ProductApi[]; data_from: string };
type Basis = "active" | "completed";
type Level = "parent" | "variant";
type QuadKey = "STAR" | "POTENTIAL" | "VOLUME" | "REVIEW";

const QUADS: Record<QuadKey, { label: string; nick: string; rule: string; action: string; color: string; tone: "good" | "warn" | "bad" | "muted" }> = {
  STAR: {
    label: "Bintang",
    nick: "Stars",
    rule: "Pendapatan tinggi · margin tinggi",
    action: "Jaga stok dan harga; produk ini penopang utama laba.",
    color: "#1f9d55",
    tone: "good",
  },
  POTENTIAL: {
    label: "Potensial",
    nick: "Question Marks",
    rule: "Pendapatan rendah · margin tinggi",
    action: "Laba per penjualan bagus: dorong dengan iklan atau promo agar volumenya naik.",
    color: "#007aff",
    tone: "muted",
  },
  VOLUME: {
    label: "Penggerak Volume",
    nick: "Cash Cows",
    rule: "Pendapatan tinggi · margin rendah",
    action: "Laku tetapi tipis: cek HPP, harga jual, dan biaya iklannya.",
    color: "#e07b00",
    tone: "warn",
  },
  REVIEW: {
    label: "Perlu Evaluasi",
    nick: "Dogs",
    rule: "Pendapatan rendah · margin rendah",
    action: "Evaluasi: hentikan iklan, kurangi stok, atau cuci gudang bila terus rugi.",
    color: "#8e8e93",
    tone: "bad",
  },
};
const ORDER: QuadKey[] = ["STAR", "POTENTIAL", "VOLUME", "REVIEW"];

const idr = new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 });
const idrCompact = new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", notation: "compact", maximumFractionDigits: 1 });
const num = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 0 });
const pct = (v: number, d = 1) => `${new Intl.NumberFormat("id-ID", { maximumFractionDigits: d }).format(v)}%`;
const dayFmt = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", year: "numeric" });
const parseDay = (iso: string) => new Date(`${iso.slice(0, 10)}T00:00:00`);
const nameKey = (s: string) => s.toLowerCase().replace(/\s*\[[^\]]+\]/g, "").replace(/[^a-z0-9]/g, "");
/** Signed log scale: keeps losses visible and spreads small values. */
const slog = (v: number) => Math.sign(v) * Math.log10(1 + Math.abs(v));

function median(values: number[]): number {
  if (values.length === 0) return 0;
  const s = [...values].sort((a, b) => a - b);
  const m = Math.floor(s.length / 2);
  return s.length % 2 ? s[m] : (s[m - 1] + s[m]) / 2;
}

const RANGE_KEY = "provio_profitos_range";
const BASIS_KEY = "provio_profitos_basis";
const LIST_SIZE = 6;

/** Revenue (x, log) vs net margin (y, %) scatter with quadrants; size = profit. */
function PortfolioChart({
  items,
  quadOf,
  medRevenue,
  medMargin,
  focus,
}: {
  items: Item[];
  quadOf: (i: Item) => QuadKey;
  medRevenue: number;
  medMargin: number;
  focus: QuadKey | null;
}) {
  const [hover, setHover] = useState<Item | null>(null);
  const W = 960;
  const H = 440;
  const padL = 70;
  const padR = 16;
  const padT = 16;
  const padB = 36;
  const xs = items.map((i) => slog(Math.max(1, i.revenue)));
  // Margins are clamped to ±100% so one outlier does not flatten the rest.
  const clampM = (m: number) => Math.max(-100, Math.min(100, m));
  const ys = items.map((i) => clampM(i.margin));
  const xMin = Math.min(...xs, slog(medRevenue)) - 0.15;
  const xMax = Math.max(...xs, slog(medRevenue)) + 0.15;
  const yMin = Math.floor(Math.min(...ys, 0, medMargin) / 10) * 10 - 5;
  const yMax = Math.ceil(Math.max(...ys, 0, medMargin) / 10) * 10 + 5;
  const x = (v: number) => padL + ((slog(Math.max(1, v)) - xMin) / (xMax - xMin || 1)) * (W - padL - padR);
  const y = (m: number) => padT + (1 - (clampM(m) - yMin) / (yMax - yMin || 1)) * (H - padT - padB);
  const maxProfit = Math.max(1, ...items.map((i) => Math.abs(i.profit)));
  const radius = (i: Item) => 3.5 + 9 * Math.sqrt(Math.abs(i.profit) / maxProfit);
  const mx = x(medRevenue);
  const my = y(medMargin);
  const zeroY = y(0);

  // Axis ticks at powers of ten (and their negatives for losses).
  const xTicks: number[] = [];
  for (let p = Math.ceil(xMin); p <= Math.floor(xMax); p++) xTicks.push(10 ** p);
  const yTicks: number[] = [];
  const step = yMax - yMin > 80 ? 20 : 10;
  for (let t = Math.ceil(yMin / step) * step; t <= yMax; t += step) yTicks.push(t);

  const quadRect = (q: QuadKey) => {
    const left = q === "STAR" || q === "VOLUME" ? mx : padL;
    const right = q === "STAR" || q === "VOLUME" ? W - padR : mx;
    const top = q === "STAR" || q === "POTENTIAL" ? padT : my;
    const bottom = q === "STAR" || q === "POTENTIAL" ? my : H - padB;
    return { left, top, width: Math.max(0, right - left), height: Math.max(0, bottom - top) };
  };

  return (
    <div className="pv-pt-chart" onMouseLeave={() => setHover(null)}>
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label="Kuadran pendapatan dan laba bersih">
        {ORDER.map((q) => {
          const r = quadRect(q);
          return (
            <g key={q}>
              <rect x={r.left} y={r.top} width={r.width} height={r.height} fill={QUADS[q].color} opacity={focus && focus !== q ? 0.02 : 0.06} />
              <text
                x={q === "STAR" || q === "VOLUME" ? r.left + r.width - 10 : r.left + 10}
                y={q === "STAR" || q === "POTENTIAL" ? r.top + 18 : r.top + r.height - 10}
                textAnchor={q === "STAR" || q === "VOLUME" ? "end" : "start"}
                className="pv-pt-quad-label"
                fill={QUADS[q].color}
              >
                {QUADS[q].label.toUpperCase()}
              </text>
            </g>
          );
        })}
        {xTicks.map((t) => (
          <g key={`x${t}`}>
            <line x1={x(t)} x2={x(t)} y1={padT} y2={H - padB} className="pv-adcost-grid" />
            <text x={x(t)} y={H - padB + 16} textAnchor="middle" className="pv-adcost-axis">
              {idrCompact.format(t)}
            </text>
          </g>
        ))}
        {yTicks.map((t) => (
          <g key={`y${t}`}>
            {t !== 0 && <line x1={padL} x2={W - padR} y1={y(t)} y2={y(t)} className="pv-adcost-grid" />}
            <text x={padL - 8} y={y(t) + 4} textAnchor="end" className="pv-adcost-axis">
              {t}%
            </text>
          </g>
        ))}
        {/* Break-even and the median split lines */}
        <line x1={padL} x2={W - padR} y1={zeroY} y2={zeroY} className="pv-pt-zero" />
        <line x1={mx} x2={mx} y1={padT} y2={H - padB} className="pv-pt-median" />
        <line x1={padL} x2={W - padR} y1={my} y2={my} className="pv-pt-median" />
        <text x={W - padR - 4} y={zeroY - 5} textAnchor="end" className="pv-pt-line-label">
          impas (margin 0%)
        </text>
        <text x={mx + 4} y={H - padB - 6} className="pv-pt-line-label">
          median pendapatan
        </text>
        {items.map((i) => {
          const q = quadOf(i);
          const dim = focus !== null && focus !== q;
          const loss = i.profit < 0;
          return (
            <circle
              key={i.key}
              cx={x(i.revenue)}
              cy={y(i.margin)}
              r={radius(i) + (hover?.key === i.key ? 2 : 0)}
              fill={i.estimated ? "#fff" : loss ? "#ff3b30" : QUADS[q].color}
              opacity={dim ? 0.12 : 0.85}
              stroke={i.estimated ? (loss ? "#ff3b30" : QUADS[q].color) : "#fff"}
              strokeWidth={i.estimated ? 1.8 : 1.5}
              onMouseEnter={() => setHover(i)}
            />
          );
        })}
        <text x={(padL + W - padR) / 2} y={H - 4} textAnchor="middle" className="pv-adcost-axis">
          Pendapatan (skala log)
        </text>
        <text x={14} y={(padT + H - padB) / 2} textAnchor="middle" className="pv-adcost-axis" transform={`rotate(-90 14 ${(padT + H - padB) / 2})`}>
          Margin laba bersih
        </text>
      </svg>
      {hover && (
        <div
          className="pv-adcost-tip"
          style={{ left: `${(x(hover.revenue) / W) * 100}%`, top: `${Math.max(0, (y(hover.margin) / H) * 100 - 2)}%`, transform: "translate(-50%, -110%)" }}
          role="status"
        >
          <strong>{hover.name}</strong>
          <span>{QUADS[quadOf(hover)].label}</span>
          <span>Pendapatan {idr.format(hover.revenue)}</span>
          {hover.estimated && <span>HPP belum lengkap: margin belum pasti</span>}
          <span>
            Laba {idr.format(hover.profit)} · margin {pct(hover.margin)}
          </span>
          <span>
            {num.format(hover.qty)} terjual · iklan {hover.adCost > 0 ? idr.format(hover.adCost) : "—"}
          </span>
        </div>
      )}
    </div>
  );
}

export default function PortfolioPage() {
  const { authFetch } = useAuth();
  const [range, setRange] = useResponsiveDateRange("LAST_30_DAYS");
  const [basis, setBasis] = useState<Basis>("active");
  const [level, setLevel] = useState<Level>("parent");
  const [ov, setOv] = useState<Overview | null>(null);
  const [skus, setSkus] = useState<SkuApi[] | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const [focus, setFocus] = useState<QuadKey | null>(null);
  const [pages, setPages] = useState<Record<QuadKey, number>>({ STAR: 1, POTENTIAL: 1, VOLUME: 1, REVIEW: 1 });
  const reqId = useRef(0);

  useEffect(() => {
    try {
      const r = sessionStorage.getItem(RANGE_KEY);
      if (r) setRange(r);
      const b = sessionStorage.getItem(BASIS_KEY);
      if (b === "active" || b === "completed") setBasis(b);
    } catch {
      /* storage unavailable */
    }
  }, [setRange]);
  const remember = (key: string, v: string) => {
    try {
      sessionStorage.setItem(key, v);
    } catch {
      /* storage unavailable */
    }
  };

  const load = useCallback(async () => {
    const id = ++reqId.current;
    setLoading(true);
    setError(null);
    const { from, to } = dateRangeBounds(range);
    const qs = new URLSearchParams({ basis });
    if (from) qs.set("from", from);
    if (to) qs.set("to", to);
    const skuQs = new URLSearchParams(qs);
    skuQs.set("status", basis === "active" ? "Semua Pesanan" : "Selesai");
    try {
      const [o, s, fp, fv] = await Promise.all([
        authFetch(`/api/v1/insight/profitos/overview?${qs}`).then((r) => (r.ok ? (r.json() as Promise<Overview>) : Promise.reject(new Error("overview")))),
        authFetch(`/api/v1/insight/profitos/sku-performance?${skuQs}`).then((r) => (r.ok ? (r.json() as Promise<SkuApi[]>) : null)),
        fetchFinanceCosts(authFetch, qs),
        fetchFinanceCosts(authFetch, qs, "variant"),
      ]);
      if (id !== reqId.current) return;
      // Figures from /finance where the user may see them.
      if (fp) {
        o.products = o.products.map((p) => {
          const c = fp.get(productKey(p.product_name));
          return c ? { ...p, ...financeFigures(c) } : p;
        });
      }
      let variants = Array.isArray(s) ? s : [];
      if (fv) {
        variants = variants.map((v) => {
          const c = fv.get(variantKey(v.product_name, v.sku));
          return c ? { ...v, ...financeFigures(c) } : v;
        });
      }
      setOv(o);
      setSkus(variants);
    } catch {
      if (id === reqId.current) setError("Data portofolio tidak dapat dimuat");
    } finally {
      if (id === reqId.current) setLoading(false);
    }
  }, [authFetch, range, basis]);
  useEffect(() => {
    load();
  }, [load]);

  const months = useMemo(() => {
    const out: string[] = [];
    const d = new Date();
    d.setDate(1);
    const stop = ov?.data_from?.slice(0, 7) ?? "";
    for (let i = 0; i < 36; i++) {
      const ym = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
      out.push(ym);
      if ((stop && ym <= stop) || (!stop && i >= 11)) break;
      d.setMonth(d.getMonth() - 1);
    }
    return out;
  }, [ov?.data_from]);

  const items = useMemo<Item[]>(() => {
    if (level === "parent")
      return (ov?.products ?? [])
        .filter((p) => p.revenue > 0)
        .map((p) => ({
          key: `${p.product_name}|${p.sku}`,
          name: p.product_name,
          sub: p.sku || "—",
          image: p.image_url,
          revenue: p.revenue,
          profit: p.profit,
          margin: p.margin_pct,
          qty: p.total_qty,
          adCost: p.ad_cost,
          estimated: p.cogs_estimated,
        }));
    const images = new Map((ov?.products ?? []).map((p) => [nameKey(p.product_name), p.image_url]));
    return (skus ?? [])
      .filter((v) => v.revenue > 0)
      .map((v) => ({
        key: `${v.sku}|${v.variation}|${v.product_name}`,
        name: v.variation && v.variation !== "Default" ? `${v.variation} · ${v.product_name}` : v.product_name,
        sub: v.sku || "—",
        image: images.get(nameKey(v.product_name)) ?? "",
        revenue: v.revenue,
        profit: v.profit,
        margin: v.margin_pct,
        qty: v.total_qty,
        adCost: v.ad_cost,
        estimated: v.cogs_estimated,
      }));
  }, [level, ov, skus]);

  // Splits come from all items, so a search does not move the quadrants.
  const medRevenue = useMemo(() => median(items.map((i) => i.revenue)), [items]);
  // The margin split uses products with a real HPP: an estimated HPP gives
  // every product the same margin and would pull the median onto it.
  const costed = useMemo(() => items.filter((i) => !i.estimated), [items]);
  const medMargin = useMemo(() => median((costed.length >= 10 ? costed : items).map((i) => i.margin)), [costed, items]);
  const quadOf = useCallback(
    (i: Item): QuadKey => {
      const highRev = i.revenue >= medRevenue;
      const highMargin = i.margin >= medMargin && i.profit > 0;
      return highRev ? (highMargin ? "STAR" : "VOLUME") : highMargin ? "POTENTIAL" : "REVIEW";
    },
    [medRevenue, medMargin],
  );
  const shown = useMemo(() => {
    const q = search.trim().toLowerCase();
    return q ? items.filter((i) => i.name.toLowerCase().includes(q) || i.sub.toLowerCase().includes(q)) : items;
  }, [items, search]);
  const groups = useMemo(() => {
    const g: Record<QuadKey, Item[]> = { STAR: [], POTENTIAL: [], VOLUME: [], REVIEW: [] };
    for (const i of shown) g[quadOf(i)].push(i);
    g.STAR.sort((a, b) => b.profit - a.profit);
    g.POTENTIAL.sort((a, b) => b.margin - a.margin);
    g.VOLUME.sort((a, b) => a.margin - b.margin);
    g.REVIEW.sort((a, b) => a.profit - b.profit);
    return g;
  }, [shown, quadOf]);
  useEffect(() => setPages({ STAR: 1, POTENTIAL: 1, VOLUME: 1, REVIEW: 1 }), [search, level, ov]);

  const totalRevenue = items.reduce((s, i) => s + i.revenue, 0);
  const totalProfit = items.reduce((s, i) => s + i.profit, 0);
  const sumOf = (list: Item[], f: (i: Item) => number) => list.reduce((s, i) => s + f(i), 0);
  const losses = items.filter((i) => i.profit < 0);
  const c = ov?.current;
  const unit = level === "parent" ? "produk" : "variasi";

  function exportCSV() {
    downloadCSV(
      `portofolio-${level === "parent" ? "produk" : "variasi"}-${c?.from}-${c?.to}.csv`,
      ["Nama", "SKU", "Kuadran", "Pendapatan", "Laba", "Margin %", "Terjual", "Iklan"],
      shown.map((i) => [i.name, i.sub, QUADS[quadOf(i)].label, i.revenue, i.profit, i.margin, i.qty, i.adCost]),
    );
  }

  return (
    <>
      <Topbar title="Product Portfolio">
        <DateRangeSelect
          value={range}
          onChange={(v) => {
            setRange(v);
            remember(RANGE_KEY, v);
          }}
          months={months}
        />
        <button type="button" className="pv-topbar-btn" onClick={exportCSV} disabled={!shown.length}>
          Ekspor CSV
        </button>
      </Topbar>
      <div className="db-content pv-sales pv-adcost pv-pf">
        <div className="pv-pf-basis">
          <div className="pv-adcost-presets" role="group" aria-label="Basis pesanan">
            {(
              [
                ["active", "Pesanan aktif"],
                ["completed", "Pesanan selesai"],
              ] as [Basis, string][]
            ).map(([k, label]) => (
              <button
                key={k}
                type="button"
                className={`pv-adcost-chip ${basis === k ? "is-active" : ""}`}
                onClick={() => {
                  setBasis(k);
                  remember(BASIS_KEY, k);
                }}
              >
                {label}
              </button>
            ))}
          </div>
          <div className="pv-adcost-presets" role="group" aria-label="Tingkat">
            {(
              [
                ["parent", "Produk induk"],
                ["variant", "Variasi (SKU)"],
              ] as [Level, string][]
            ).map(([k, label]) => (
              <button key={k} type="button" className={`pv-adcost-chip ${level === k ? "is-active" : ""}`} onClick={() => setLevel(k)}>
                {label}
              </button>
            ))}
          </div>
          {c?.from && c?.to && (
            <span>
              <strong>
                {dayFmt.format(parseDay(c.from))} – {dayFmt.format(parseDay(c.to))}
              </strong>{" "}
              · {num.format(c.days)} hari · sama dengan ProfitOS Overview
            </span>
          )}
        </div>

        {error ? (
          <div className="pv-sales-empty is-error">
            <p>{error}</p>
            <button type="button" className="pv-topbar-btn" onClick={load}>
              Coba lagi
            </button>
          </div>
        ) : (
          <>
            <section className={`pv-sales-card pv-ae-panel ${loading ? "pv-adcost-kpis is-loading" : ""}`} aria-label="Portfolio intelligence">
              <div className="pv-pt-head">
                <div>
                  <span className="pv-pt-tag">PORTFOLIO INTELLIGENCE</span>
                  <h3 className="pv-ae-card-title">
                    Kuadran pendapatan vs margin laba bersih ({level === "parent" ? "produk induk" : "variasi"})
                  </h3>
                  <p className="pv-ae-card-sub">
                    Garis putus-putus membagi {num.format(items.length)} {unit} pada median pendapatan ({idr.format(medRevenue)}) dan median margin (
                    {pct(medMargin)}, dari produk yang HPP-nya sudah diisi). Besar titik = besar laba; titik merah = rugi; titik berlubang = HPP
                    belum lengkap sehingga marginnya belum pasti.
                  </p>
                </div>
                <label className="pv-sales-search pv-pt-search">
                  <span className="pv-sr-only">Cari</span>
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
                    <circle cx="11" cy="11" r="7" />
                    <path d="m21 21-4.3-4.3" />
                  </svg>
                  <input type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder={`Cari ${unit}`} />
                </label>
              </div>
              {shown.length === 0 ? (
                <p className="pv-adcost-muted">{loading ? "Memuat…" : `Tidak ada ${unit} pada periode ini.`}</p>
              ) : (
                <PortfolioChart items={shown} quadOf={quadOf} medRevenue={medRevenue} medMargin={medMargin} focus={focus} />
              )}
              <div className="pv-pt-legend">
                {ORDER.map((q) => (
                  <button
                    key={q}
                    type="button"
                    className={`pv-pt-legend-item ${focus === q ? "is-active" : ""}`}
                    onClick={() => setFocus(focus === q ? null : q)}
                  >
                    <span className="pv-pt-dot" style={{ background: QUADS[q].color }} />
                    {QUADS[q].label} <small>({QUADS[q].nick})</small> · {num.format(groups[q].length)}
                  </button>
                ))}
                <span className="pv-pt-legend-item is-static">
                  <span className="pv-pt-dot" style={{ background: "#ff3b30" }} />
                  Rugi · {num.format(losses.length)}
                </span>
                <span className="pv-pt-legend-item is-static">
                  <span className="pv-pt-dot is-hollow" />
                  HPP belum lengkap · {num.format(items.length - costed.length)}
                </span>
              </div>
            </section>

            <div className="pv-pt-diag">
              <strong>Diagnosis portofolio</strong>
              <span>
                {groups.STAR.length > 0 &&
                  `${num.format(groups.STAR.length)} ${unit} Bintang menyumbang ${pct(totalProfit > 0 ? (sumOf(groups.STAR, (i) => i.profit) / totalProfit) * 100 : 0, 0)} laba. `}
                {groups.VOLUME.length > 0 &&
                  `${num.format(groups.VOLUME.length)} ${unit} laku tetapi marginnya di bawah median (${idrCompact.format(sumOf(groups.VOLUME, (i) => i.revenue))} pendapatan) — perbaiki margin. `}
                {groups.POTENTIAL.length > 0 &&
                  `${num.format(groups.POTENTIAL.length)} ${unit} bermargin tinggi tetapi penjualannya masih kecil — kandidat untuk didorong${
                    groups.POTENTIAL.some((i) => i.estimated)
                      ? ` (${num.format(groups.POTENTIAL.filter((i) => i.estimated).length)} di antaranya HPP-nya belum lengkap; isi HPP dulu agar posisinya pasti)`
                      : ""
                  }. `}
                {losses.length > 0 && `${num.format(losses.length)} ${unit} rugi total ${idr.format(-sumOf(losses, (i) => i.profit))}.`}
                {totalRevenue > 0 && ` Total pendapatan ${idrCompact.format(totalRevenue)}, laba ${idrCompact.format(totalProfit)}.`}
              </span>
            </div>

            <div className="pv-pt-quads">
              {ORDER.map((q) => {
                const list = groups[q];
                const pg = pages[q];
                const pageCount = Math.max(1, Math.ceil(list.length / LIST_SIZE));
                const slice = list.slice((pg - 1) * LIST_SIZE, pg * LIST_SIZE);
                return (
                  <section key={q} className={`pv-sales-card pv-ae-panel pv-pt-quad ${focus === q ? "is-focus" : ""}`} aria-label={QUADS[q].label}>
                    <div className="pv-pt-quad-head">
                      <span className="pv-pt-dot" style={{ background: QUADS[q].color }} />
                      <div>
                        <h3 className="pv-ae-card-title">
                          {QUADS[q].label} <small>({QUADS[q].nick})</small>
                        </h3>
                        <p className="pv-ae-card-sub">{QUADS[q].rule}</p>
                      </div>
                      <span className="pv-pt-quad-count">{num.format(list.length)}</span>
                    </div>
                    <div className="pv-pt-quad-stats">
                      <span>
                        Pendapatan <b>{idrCompact.format(sumOf(list, (i) => i.revenue))}</b> ({pct(totalRevenue > 0 ? (sumOf(list, (i) => i.revenue) / totalRevenue) * 100 : 0, 0)})
                      </span>
                      <span>
                        Laba <b className={sumOf(list, (i) => i.profit) < 0 ? "is-bad" : ""}>{idrCompact.format(sumOf(list, (i) => i.profit))}</b>
                      </span>
                    </div>
                    <p className="pv-pt-action">{QUADS[q].action}</p>
                    {slice.length === 0 ? (
                      <p className="pv-adcost-muted">Tidak ada {unit}.</p>
                    ) : (
                      <ul className="pv-ae-list">
                        {slice.map((i) => (
                          <li key={i.key}>
                            <div className="pv-ae-camp">
                              {i.image ? (
                                // eslint-disable-next-line @next/next/no-img-element
                                <img src={i.image} alt="" loading="lazy" className="pv-ae-thumb" />
                              ) : (
                                <span className="pv-ae-thumb pv-pf-noimg" aria-hidden="true" />
                              )}
                              <div className="pv-ae-camp-text">
                                <div className="pv-adcost-name" title={i.name}>
                                  {i.name}
                                </div>
                                <div className="pv-adcost-sub">
                                  {i.sub} · {num.format(i.qty)} terjual
                                </div>
                              </div>
                            </div>
                            <span className="pv-ae-list-figs">
                              <strong className={i.profit < 0 ? "pv-adcost-bad" : ""}>{idr.format(i.profit)}</strong>
                              {idrCompact.format(i.revenue)} · {pct(i.margin)}
                            </span>
                          </li>
                        ))}
                      </ul>
                    )}
                    {pageCount > 1 && (
                      <div className="pv-adcost-pager">
                        <button type="button" className="pv-topbar-btn" disabled={pg <= 1} onClick={() => setPages((p) => ({ ...p, [q]: pg - 1 }))}>
                          ‹
                        </button>
                        <span>
                          {pg} / {pageCount}
                        </span>
                        <button
                          type="button"
                          className="pv-topbar-btn"
                          disabled={pg >= pageCount}
                          onClick={() => setPages((p) => ({ ...p, [q]: pg + 1 }))}
                        >
                          ›
                        </button>
                      </div>
                    )}
                  </section>
                );
              })}
            </div>
          </>
        )}
      </div>
    </>
  );
}
