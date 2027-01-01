"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { DateRangeSelect, dateRangeBounds } from "@/components/enterprise/date-range-filter";
import { Pager, SortTh, compareBy, downloadCSV, useSort } from "@/features/insight/adengine/shared";
import { useAuth } from "@/features/insight/auth-context";
import Topbar from "@/features/insight/components/Topbar";
import "@/features/insight/styles/sales.css";
import "@/features/insight/styles/ad-cost.css";
import "@/features/insight/styles/adengine.css";
import "@/features/insight/styles/profitos.css";
import "@/features/insight/styles/segmentation.css";
import { fetchFinanceCosts, financeFigures, productKey, rescore, rfmOfLabel, variantKey } from "@/features/insight/profitos-finance";
import { useResponsiveDateRange } from "@/features/dashboard/use-responsive-date-range";

// Performance Segmentation: products (parent) and variants (SKU) grouped by
// their performance score, for the period and order basis of ProfitOS. Revenue,
// profit and the score follow PROViO Finance (actual Shopee deductions, ads with
// PPN, Cost Management) when the user may see Finance.

type Row = {
  key: string;
  name: string;
  sub: string;
  image: string;
  score: number;
  segment: SegmentKey;
  revenue: number;
  profit: number;
  margin: number;
  qty: number;
  adCost: number;
  estimated: boolean;
  lastSold: string;
};
type ProductApi = {
  sku: string;
  product_name: string;
  image_url: string;
  performa_score: number;
  kinerja_produk: string;
  revenue: number;
  profit: number;
  margin_pct: number;
  total_qty: number;
  ad_cost: number;
  cogs_estimated: boolean;
  last_sold: string;
  total_cost: number;
  roas_real: number;
  roas_impas: number;
  rfm_label: string;
  stability: number;
};
type SkuApi = {
  sku: string;
  variation: string;
  product_name: string;
  performa_score: number;
  kinerja_produk: string;
  revenue: number;
  profit: number;
  margin_pct: number;
  total_qty: number;
  ad_cost: number;
  cogs_estimated: boolean;
  hari_terakhir_terjual: string;
  total_cost: number;
  roas_real: number;
  roas_impas?: number;
  rfm_score?: number;
  stability?: number;
};
type Overview = { current: { from: string; to: string; days: number }; products: ProductApi[]; data_from: string };
type Basis = "active" | "completed";
type Level = "parent" | "variant";
type SegmentKey = "STAR" | "BEST" | "FAV" | "STABLE" | "SLOW" | "LOW";
type SortKey = "score" | "revenue" | "profit" | "margin" | "qty" | "adCost";

const SEGMENTS: { key: SegmentKey; label: string; rule: string; action: string; tone: "good" | "warn" | "bad" | "muted" }[] = [
  { key: "STAR", label: "Produk Unggulan", rule: "10% skor teratas", action: "Jaga stok aman dan prioritaskan anggaran iklan.", tone: "good" },
  { key: "BEST", label: "Produk Terlaris", rule: "Peringkat 10–25% teratas", action: "Pertahankan harga dan ketersediaan; uji tambah iklan.", tone: "good" },
  { key: "FAV", label: "Produk Favorit", rule: "Peringkat 25–45%", action: "Dorong dengan promo atau bundling untuk naik kelas.", tone: "good" },
  { key: "STABLE", label: "Produk Stabil", rule: "Peringkat 45–70%", action: "Optimasi foto, judul, dan biaya agar margin naik.", tone: "muted" },
  { key: "SLOW", label: "Pergerakan Lambat", rule: "Peringkat 70–90%", action: "Kurangi stok ulang; evaluasi harga dan iklannya.", tone: "warn" },
  { key: "LOW", label: "Performa Rendah", rule: "10% terbawah atau rugi", action: "Hentikan iklan, cek HPP dan harga, pertimbangkan cuci gudang.", tone: "bad" },
];

function segmentOf(label: string): SegmentKey {
  if (/Unggulan/i.test(label)) return "STAR";
  if (/Terlaris/i.test(label)) return "BEST";
  if (/Favorit/i.test(label)) return "FAV";
  if (/Stabil/i.test(label)) return "STABLE";
  if (/Lambat/i.test(label)) return "SLOW";
  return "LOW";
}

const idr = new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 });
const idrCompact = new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", notation: "compact", maximumFractionDigits: 1 });
const num = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 0 });
const dec = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 1 });
const pct = (v: number, d = 1) => `${new Intl.NumberFormat("id-ID", { maximumFractionDigits: d }).format(v)}%`;
const dayFmt = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", year: "numeric" });
const parseDay = (iso: string) => new Date(`${iso.slice(0, 10)}T00:00:00`);
const nameKey = (s: string) => s.toLowerCase().replace(/\s*\[[^\]]+\]/g, "").replace(/[^a-z0-9]/g, "");

const RANGE_KEY = "provio_profitos_range";
const BASIS_KEY = "provio_profitos_basis";
const PAGE_SIZE = 20;

export default function SegmentationPage() {
  const { authFetch } = useAuth();
  const [range, setRange] = useResponsiveDateRange("LAST_30_DAYS");
  const [basis, setBasis] = useState<Basis>("active");
  const [level, setLevel] = useState<Level>("parent");
  const [ov, setOv] = useState<Overview | null>(null);
  const [skus, setSkus] = useState<SkuApi[] | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [segment, setSegment] = useState<SegmentKey | null>(null);
  const [search, setSearch] = useState("");
  const { sort, toggle } = useSort<SortKey>("score");
  const [page, setPage] = useState(1);
  const reqId = useRef(0);
  const [finance, setFinance] = useState(false);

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
      // Figures from /finance, scored again the way ProfitOS scores.
      if (fp) {
        o.products = rescore(
          o.products.map((p) => {
            const c = fp.get(productKey(p.product_name));
            return c ? { ...p, ...financeFigures(c) } : p;
          }),
          (p) => rfmOfLabel(p.rfm_label),
          (p) => p.stability,
        );
      }
      let variants = Array.isArray(s) ? s : [];
      if (fv) {
        variants = rescore(
          variants.map((v) => {
            const c = fv.get(variantKey(v.product_name, v.sku));
            return { roas_impas: 0, ...v, ...(c ? financeFigures(c) : {}) } as SkuApi & { roas_impas: number };
          }),
          (v) => v.rfm_score ?? 0,
          (v) => v.stability ?? 0,
        );
      }
      setOv(o);
      setSkus(variants);
      setFinance(!!fp);
    } catch {
      if (id === reqId.current) setError("Data segmentasi tidak dapat dimuat");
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

  const allRows = useMemo<Row[]>(() => {
    if (level === "parent") {
      return (ov?.products ?? []).map((p) => ({
        key: `${p.product_name}|${p.sku}`,
        name: p.product_name,
        sub: p.sku || "—",
        image: p.image_url,
        score: p.performa_score,
        segment: segmentOf(p.kinerja_produk),
        revenue: p.revenue,
        profit: p.profit,
        margin: p.margin_pct,
        qty: p.total_qty,
        adCost: p.ad_cost,
        estimated: p.cogs_estimated,
        lastSold: p.last_sold,
      }));
    }
    // Variants carry the image of their product.
    const images = new Map((ov?.products ?? []).map((p) => [nameKey(p.product_name), p.image_url]));
    return (skus ?? []).map((v) => ({
      key: `${v.sku}|${v.variation}|${v.product_name}`,
      name: v.variation && v.variation !== "Default" ? v.variation : v.product_name,
      sub: `${v.sku || "—"} · ${v.product_name}`,
      image: images.get(nameKey(v.product_name)) ?? "",
      score: v.performa_score,
      segment: segmentOf(v.kinerja_produk),
      revenue: v.revenue,
      profit: v.profit,
      margin: v.margin_pct,
      qty: v.total_qty,
      adCost: v.ad_cost,
      estimated: v.cogs_estimated,
      lastSold: "",
    }));
  }, [level, ov, skus]);

  const stats = useMemo(() => {
    const m = new Map<SegmentKey, { count: number; revenue: number; profit: number }>();
    let revenue = 0;
    for (const r of allRows) {
      const v = m.get(r.segment) ?? { count: 0, revenue: 0, profit: 0 };
      v.count++;
      v.revenue += r.revenue;
      v.profit += r.profit;
      m.set(r.segment, v);
      revenue += r.revenue;
    }
    return { bySegment: m, revenue };
  }, [allRows]);

  const rows = useMemo(() => {
    const q = search.trim().toLowerCase();
    return allRows
      .filter((r) => !segment || r.segment === segment)
      .filter((r) => !q || r.name.toLowerCase().includes(q) || r.sub.toLowerCase().includes(q))
      .sort(compareBy<Row>((r) => r[sort.key], sort.desc));
  }, [allRows, segment, search, sort]);
  useEffect(() => setPage(1), [segment, search, sort, level, ov]);
  const pages = Math.max(1, Math.ceil(rows.length / PAGE_SIZE));
  const visible = rows.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE);
  const c = ov?.current;
  const unit = level === "parent" ? "produk" : "variasi";
  const active = segment ? SEGMENTS.find((s) => s.key === segment) : null;

  function exportCSV() {
    downloadCSV(
      `segmentasi-${level === "parent" ? "produk" : "variasi"}-${c?.from}-${c?.to}.csv`,
      ["Nama", "SKU / produk", "Skor", "Segmen", "Terjual", "Pendapatan", "Laba", "Margin %", "Iklan", finance ? "Tanpa HPP" : "HPP perkiraan"],
      rows.map((r) => [r.name, r.sub, r.score, SEGMENTS.find((s) => s.key === r.segment)?.label ?? "", r.qty, r.revenue, r.profit, r.margin, r.adCost, r.estimated ? "ya" : "tidak"]),
    );
  }

  return (
    <>
      <Topbar title="Performance Segmentation">
        <DateRangeSelect
          value={range}
          onChange={(v) => {
            setRange(v);
            remember(RANGE_KEY, v);
          }}
          months={months}
        />
        <button type="button" className="pv-topbar-btn" onClick={exportCSV} disabled={!rows.length}>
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
            <div className={`pv-sg-grid ${loading ? "pv-adcost-kpis is-loading" : ""}`}>
              {SEGMENTS.map((s) => {
                const v = stats.bySegment.get(s.key) ?? { count: 0, revenue: 0, profit: 0 };
                const share = stats.revenue > 0 ? (v.revenue / stats.revenue) * 100 : 0;
                return (
                  <button
                    key={s.key}
                    type="button"
                    className={`pv-sg-card is-${s.tone} ${segment === s.key ? "is-selected" : ""}`}
                    onClick={() => setSegment(segment === s.key ? null : s.key)}
                    aria-pressed={segment === s.key}
                  >
                    <span className="pv-sg-card-head">
                      <span className={`pv-ae-badge is-${s.tone}`}>{s.label}</span>
                      <span className="pv-sg-rule">{s.rule}</span>
                    </span>
                    <span className="pv-sg-count">
                      {num.format(v.count)} <small>{unit}</small>
                    </span>
                    <span className="pv-sg-share" aria-hidden="true">
                      <span style={{ width: `${Math.min(100, share)}%` }} />
                    </span>
                    <span className="pv-sg-meta">
                      {pct(share, 0)} pendapatan · {idrCompact.format(v.revenue)}
                    </span>
                    <span className={`pv-sg-meta ${v.profit < 0 ? "is-bad" : ""}`}>Laba {idrCompact.format(v.profit)}</span>
                  </button>
                );
              })}
            </div>

            {active && (
              <div className={`pv-sg-advice is-${active.tone}`}>
                <strong>
                  {active.label} · {num.format(stats.bySegment.get(active.key)?.count ?? 0)} {unit}
                </strong>
                <span>Saran: {active.action}</span>
              </div>
            )}

            <section className="pv-sales-card" aria-label="Daftar">
              <div className="pv-pf-table-head">
                <h3 className="pv-ae-card-title">
                  {active ? active.label : `Semua ${unit}`} ({num.format(rows.length)})
                </h3>
                <p className="pv-ae-card-sub">
                  Skor 0–100 menggabungkan margin, efisiensi iklan dan biaya, kontribusi laba, kecepatan jual, serta kebaruan, frekuensi, dan nilai
                  penjualan (RFM). Segmen ditentukan dari peringkat skor di antara produk toko sendiri; produk yang rugi selalu masuk Performa Rendah. Klik kartu segmen untuk memfilter.
                </p>
              </div>
              <div className="pv-sales-filters pv-ae-filter-row">
                <label className="pv-sales-search">
                  <span className="pv-sr-only">Cari</span>
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
                    <circle cx="11" cy="11" r="7" />
                    <path d="m21 21-4.3-4.3" />
                  </svg>
                  <input type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder={`Cari ${unit} atau SKU`} />
                </label>
                {segment && (
                  <button type="button" className="pv-topbar-btn" onClick={() => setSegment(null)}>
                    Tampilkan semua segmen
                  </button>
                )}
              </div>
              <div className={`pv-sales-table-wrap ${loading ? "is-loading" : ""}`}>
                <table className="stack-table pv-sales-table pv-ae-table">
                  <thead>
                    <tr>
                      <th>{level === "parent" ? "Produk" : "Variasi"}</th>
                      <SortTh k="score" label="Skor" sort={sort} onSort={toggle} />
                      <th>Segmen</th>
                      <SortTh k="qty" label="Terjual" sort={sort} onSort={toggle} />
                      <SortTh k="revenue" label="Pendapatan" sort={sort} onSort={toggle} />
                      <SortTh k="adCost" label="Iklan" sort={sort} onSort={toggle} />
                      <SortTh k="profit" label="Laba" sort={sort} onSort={toggle} />
                      <SortTh k="margin" label="Margin" sort={sort} onSort={toggle} />
                    </tr>
                  </thead>
                  <tbody>
                    {visible.length === 0 ? (
                      <tr>
                        <td colSpan={8} className="pv-adcost-muted" style={{ textAlign: "center", padding: 24 }}>
                          {loading ? "Memuat…" : `Tidak ada ${unit}.`}
                        </td>
                      </tr>
                    ) : (
                      visible.map((r) => {
                        const s = SEGMENTS.find((x) => x.key === r.segment)!;
                        return (
                          <tr key={r.key}>
                            <td>
                              <div className="pv-ae-camp">
                                {r.image ? (
                                  // eslint-disable-next-line @next/next/no-img-element
                                  <img src={r.image} alt="" loading="lazy" className="pv-ae-thumb" />
                                ) : (
                                  <span className="pv-ae-thumb pv-pf-noimg" aria-hidden="true" />
                                )}
                                <div className="pv-ae-camp-text">
                                  <div className="pv-adcost-name pv-pf-name" title={r.name}>
                                    {r.name}
                                  </div>
                                  <div className="pv-adcost-sub pv-sg-sub" title={r.sub}>
                                    {r.sub}
                                    {r.estimated && <span className="pv-pf-est"> · {finance ? "HPP belum diisi" : "HPP perkiraan"}</span>}
                                  </div>
                                </div>
                              </div>
                            </td>
                            <td className="is-num">
                              <span className="pv-sg-score">
                                <span className="pv-ae-score-track" aria-hidden="true">
                                  <span className="pv-ae-score-fill" style={{ width: `${Math.min(100, r.score)}%`, display: "block" }} />
                                </span>
                                {dec.format(r.score)}
                              </span>
                            </td>
                            <td>
                              <span className={`pv-ae-badge is-${s.tone}`}>{s.label}</span>
                            </td>
                            <td className="is-num">{num.format(r.qty)}</td>
                            <td className="is-num">{idr.format(r.revenue)}</td>
                            <td className="is-num">{r.adCost > 0 ? idr.format(r.adCost) : <span className="pv-adcost-muted">Organik</span>}</td>
                            <td className={`is-num ${r.profit < 0 ? "pv-adcost-bad" : ""}`}>{idr.format(r.profit)}</td>
                            <td className={`is-num ${r.margin < 0 ? "pv-adcost-bad" : ""}`}>{pct(r.margin)}</td>
                          </tr>
                        );
                      })
                    )}
                  </tbody>
                </table>
              </div>
              <Pager page={page} pages={pages} setPage={setPage} />
            </section>
          </>
        )}
      </div>
    </>
  );
}
