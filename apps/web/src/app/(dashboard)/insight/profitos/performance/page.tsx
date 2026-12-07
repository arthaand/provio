"use client";

import Link from "next/link";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { DetailDrawer } from "@/components/enterprise/enterprise-ui";
import { DateRangeSelect, dateRangeBounds, type DateRangeValue } from "@/components/enterprise/date-range-filter";
import { Pager, SortTh, compareBy, downloadCSV, useSort } from "@/features/insight/adengine/shared";
import { useAuth } from "@/features/insight/auth-context";
import Topbar from "@/features/insight/components/Topbar";
import "@/features/insight/styles/sales.css";
import "@/features/insight/styles/ad-cost.css";
import "@/features/insight/styles/adengine.css";
import "@/features/insight/styles/profitos.css";
import "@/features/insight/styles/executive.css";

// Product Profitability: profit per product for the period and order basis
// of ProfitOS Overview (same API, so the numbers add up across pages).

type Product = {
  sku: string;
  product_name: string;
  image_url: string;
  performa_score: number;
  kinerja_produk: string;
  kinerja_iklan: string;
  revenue: number;
  profit: number;
  margin_pct: number;
  roi: number;
  return_on_cogs: number;
  roas_real: number;
  roas_impas: number;
  total_qty: number;
  freq: number;
  harga_jual_setelah_diskon: number;
  harga_satuan_cogs: number;
  cogs_cost: number;
  cogs_estimated: boolean;
  ad_cost: number;
  admin_fee_nominal: number;
  promo_nominal: number;
  shipping_nominal: number;
  processing_nominal: number;
  total_cost: number;
  contribution_pct: number;
  last_sold: string;
};
type Overview = {
  current: { from: string; to: string; days: number; revenue: number; ad_spend: number };
  products: Product[];
  data_from: string;
};
type Basis = "active" | "completed";
type SortKey = "performa_score" | "revenue" | "profit" | "margin_pct" | "total_qty" | "ad_cost" | "roas_real" | "cogs_cost" | "last_sold";
type AdGroup = "VERY" | "GOOD" | "OK" | "REVIEW" | "BAD" | "ORGANIC";
type MarginGroup = "HIGH" | "MID" | "LOW" | "LOSS";

const idr = new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 });
const idrCompact = new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", notation: "compact", maximumFractionDigits: 1 });
const num = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 0 });
const dec = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 2 });
const pct = (v: number, d = 1) => `${new Intl.NumberFormat("id-ID", { maximumFractionDigits: d }).format(v)}%`;
const dayFmt = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", year: "numeric" });
const parseDay = (iso: string) => new Date(`${iso.slice(0, 10)}T00:00:00`);

const RANGE_KEY = "provio_profitos_range";
const BASIS_KEY = "provio_profitos_basis";
const PAGE_SIZE = 20;

const fees = (p: Product) => p.admin_fee_nominal + p.promo_nominal + p.shipping_nominal + p.processing_nominal;
/** Labels without the emoji of the API. */
const clean = (s: string) => s.replace(/[^\p{L}\p{N}\s()\-–>+.,%/]/gu, "").trim();

const AD_GROUPS: { key: AdGroup; label: string; hint: string; tone: "good" | "warn" | "bad" | "muted" }[] = [
  { key: "VERY", label: "Sangat efisien", hint: "ROAS ≥ 4× titik impas", tone: "good" },
  { key: "GOOD", label: "Efisien", hint: "ROAS 3–4× titik impas", tone: "good" },
  { key: "OK", label: "Cukup", hint: "ROAS 2–3× titik impas", tone: "warn" },
  { key: "REVIEW", label: "Evaluasi", hint: "ROAS 1–2× titik impas", tone: "warn" },
  { key: "BAD", label: "Rugi iklan", hint: "ROAS di bawah titik impas", tone: "bad" },
  { key: "ORGANIC", label: "Organik", hint: "Tanpa biaya iklan", tone: "muted" },
];
const MARGIN_GROUPS: { key: MarginGroup; label: string; tone: "good" | "warn" | "bad" }[] = [
  { key: "HIGH", label: "Margin ≥ 20%", tone: "good" },
  { key: "MID", label: "Margin 10–20%", tone: "good" },
  { key: "LOW", label: "Margin 0–10%", tone: "warn" },
  { key: "LOSS", label: "Rugi", tone: "bad" },
];

function adGroup(p: Product): AdGroup {
  const s = p.kinerja_iklan ?? "";
  if (/Organik/i.test(s) || p.ad_cost <= 0) return "ORGANIC";
  if (/Sangat Efisien/i.test(s)) return "VERY";
  if (/Efisien/i.test(s)) return "GOOD";
  if (/Cukup/i.test(s)) return "OK";
  if (/Evaluasi/i.test(s)) return "REVIEW";
  return "BAD";
}
function marginGroup(p: Product): MarginGroup {
  if (p.margin_pct >= 20) return "HIGH";
  if (p.margin_pct >= 10) return "MID";
  if (p.margin_pct > 0) return "LOW";
  return "LOSS";
}

export default function ProductProfitabilityPage() {
  const { authFetch } = useAuth();
  const [range, setRange] = useState<DateRangeValue>("LAST_30_DAYS");
  const [basis, setBasis] = useState<Basis>("active");
  const [data, setData] = useState<Overview | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const [adFilter, setAdFilter] = useState<AdGroup | null>(null);
  const [marginFilter, setMarginFilter] = useState<MarginGroup | null>(null);
  const { sort, toggle } = useSort<SortKey>("profit");
  const [page, setPage] = useState(1);
  const [selected, setSelected] = useState<Product | null>(null);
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
  }, []);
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
    try {
      const res = await authFetch(`/api/v1/insight/profitos/overview?${qs}`);
      if (!res.ok) throw new Error("Data profitabilitas tidak dapat dimuat");
      const body: Overview = await res.json();
      if (id === reqId.current) setData(body);
    } catch (err) {
      if (id === reqId.current) setError(err instanceof Error ? err.message : "Data profitabilitas tidak dapat dimuat");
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
    const stop = data?.data_from?.slice(0, 7) ?? "";
    for (let i = 0; i < 36; i++) {
      const ym = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
      out.push(ym);
      if ((stop && ym <= stop) || (!stop && i >= 11)) break;
      d.setMonth(d.getMonth() - 1);
    }
    return out;
  }, [data?.data_from]);

  const products = useMemo(() => data?.products ?? [], [data]);
  const totals = useMemo(() => {
    const t = { revenue: 0, profit: 0, loss: 0, lossCount: 0, ad: 0, estimated: 0 };
    for (const p of products) {
      t.revenue += p.revenue;
      t.profit += p.profit;
      t.ad += p.ad_cost;
      if (p.profit < 0) {
        t.loss += -p.profit;
        t.lossCount++;
      }
      if (p.cogs_estimated) t.estimated++;
    }
    return t;
  }, [products]);
  const adStats = useMemo(() => {
    const m = new Map<AdGroup, { count: number; profit: number; revenue: number }>();
    for (const p of products) {
      const g = adGroup(p);
      const v = m.get(g) ?? { count: 0, profit: 0, revenue: 0 };
      v.count++;
      v.profit += p.profit;
      v.revenue += p.revenue;
      m.set(g, v);
    }
    return m;
  }, [products]);
  const marginStats = useMemo(() => {
    const m = new Map<MarginGroup, { count: number; revenue: number }>();
    for (const p of products) {
      const g = marginGroup(p);
      const v = m.get(g) ?? { count: 0, revenue: 0 };
      v.count++;
      v.revenue += p.revenue;
      m.set(g, v);
    }
    return m;
  }, [products]);

  const rows = useMemo(() => {
    const q = search.trim().toLowerCase();
    return products
      .filter((p) => (!adFilter || adGroup(p) === adFilter) && (!marginFilter || marginGroup(p) === marginFilter))
      .filter((p) => !q || p.product_name.toLowerCase().includes(q) || p.sku.toLowerCase().includes(q))
      .sort(compareBy<Product>((p) => (sort.key === "last_sold" ? p.last_sold : p[sort.key]), sort.desc));
  }, [products, search, adFilter, marginFilter, sort]);
  useEffect(() => setPage(1), [search, adFilter, marginFilter, sort, data]);
  const pages = Math.max(1, Math.ceil(rows.length / PAGE_SIZE));
  const visible = rows.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE);
  const maxAdCount = Math.max(1, ...Array.from(adStats.values()).map((v) => v.count));
  const maxMarginCount = Math.max(1, ...Array.from(marginStats.values()).map((v) => v.count));
  const c = data?.current;

  function exportCSV() {
    downloadCSV(
      `profitabilitas-produk-${c?.from}-${c?.to}.csv`,
      ["Produk", "SKU", "Skor", "Status produk", "Efisiensi iklan", "Terjual", "Pendapatan", "HPP", "HPP perkiraan", "Iklan", "Biaya Shopee", "Laba", "Margin %", "ROAS", "ROAS impas", "Terakhir terjual"],
      rows.map((p) => [
        p.product_name,
        p.sku,
        p.performa_score,
        clean(p.kinerja_produk),
        AD_GROUPS.find((g) => g.key === adGroup(p))?.label ?? "",
        p.total_qty,
        p.revenue,
        p.cogs_cost,
        p.cogs_estimated ? "ya" : "tidak",
        p.ad_cost,
        fees(p),
        p.profit,
        p.margin_pct,
        p.ad_cost > 0 ? p.roas_real : null,
        p.ad_cost > 0 ? p.roas_impas : null,
        p.last_sold ? p.last_sold.slice(0, 10) : "",
      ]),
    );
  }

  return (
    <>
      <Topbar title="Product Profitability">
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
          {c?.from && c?.to && (
            <span>
              <strong>
                {dayFmt.format(parseDay(c.from))} – {dayFmt.format(parseDay(c.to))}
              </strong>{" "}
              · {num.format(c.days)} hari · sama dengan ProfitOS Overview. Laba per produk sebelum iklan non-produk dan biaya operasional.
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
            <div className={`pv-sales-kpis pv-pf-kpis ${loading ? "pv-adcost-kpis is-loading" : ""}`}>
              <div className="pv-sales-kpi">
                <span className="pv-sales-kpi-label">Produk Terjual</span>
                <span className="pv-sales-kpi-value">{num.format(products.length)}</span>
                <span className="pv-sales-kpi-hint">Pendapatan {idr.format(totals.revenue)}</span>
              </div>
              <div className={`pv-sales-kpi ${totals.profit < 0 ? "is-loss" : ""}`}>
                <span className="pv-sales-kpi-label">Laba Produk</span>
                <span className="pv-sales-kpi-value">{idr.format(totals.profit)}</span>
                <span className="pv-sales-kpi-hint">Margin {totals.revenue > 0 ? pct((totals.profit / totals.revenue) * 100) : "—"}</span>
              </div>
              <div className={`pv-sales-kpi ${totals.lossCount > 0 ? "is-loss" : ""}`}>
                <span className="pv-sales-kpi-label">Produk Rugi</span>
                <span className="pv-sales-kpi-value">{num.format(totals.lossCount)}</span>
                <span className="pv-sales-kpi-hint">Total rugi {idr.format(totals.loss)}</span>
              </div>
              <div className="pv-sales-kpi">
                <span className="pv-sales-kpi-label">Iklan Produk</span>
                <span className="pv-sales-kpi-value">{idr.format(totals.ad)}</span>
                <span className="pv-sales-kpi-hint">
                  {totals.estimated > 0 ? `${num.format(totals.estimated)} produk pakai HPP perkiraan` : "HPP semua produk lengkap"}
                </span>
              </div>
            </div>

            <div className="pv-ae-grid-2">
              <section className="pv-sales-card pv-ae-panel" aria-label="Efisiensi iklan">
                <h3 className="pv-ae-card-title">Efisiensi iklan per produk</h3>
                <p className="pv-ae-card-sub">ROAS produk dibanding titik impas dari marginnya. Klik untuk memfilter tabel.</p>
                <div className="pv-ae-bars">
                  {AD_GROUPS.map((g) => {
                    const v = adStats.get(g.key) ?? { count: 0, profit: 0, revenue: 0 };
                    return (
                      <button
                        key={g.key}
                        type="button"
                        title={g.hint}
                        className={`pv-ae-bar-row ${adFilter === g.key ? "is-selected" : ""}`}
                        onClick={() => setAdFilter(adFilter === g.key ? null : g.key)}
                      >
                        <span className="pv-ae-bar-label">
                          <span className={`pv-ae-badge is-${g.tone}`}>{g.label}</span>
                        </span>
                        <span className="pv-ae-bar-track" aria-hidden="true">
                          <span className="pv-ae-bar-fill" style={{ width: `${(v.count / maxAdCount) * 100}%`, display: "block" }} />
                        </span>
                        <span className="pv-ae-bar-value">
                          {num.format(v.count)} produk · laba {idrCompact.format(v.profit)}
                        </span>
                      </button>
                    );
                  })}
                </div>
              </section>
              <section className="pv-sales-card pv-ae-panel" aria-label="Sebaran margin">
                <h3 className="pv-ae-card-title">Sebaran margin bersih</h3>
                <p className="pv-ae-card-sub">Laba ÷ pendapatan per produk. Klik untuk memfilter tabel.</p>
                <div className="pv-ae-bars">
                  {MARGIN_GROUPS.map((g) => {
                    const v = marginStats.get(g.key) ?? { count: 0, revenue: 0 };
                    return (
                      <button
                        key={g.key}
                        type="button"
                        className={`pv-ae-bar-row ${marginFilter === g.key ? "is-selected" : ""}`}
                        onClick={() => setMarginFilter(marginFilter === g.key ? null : g.key)}
                      >
                        <span className="pv-ae-bar-label">
                          <span className={`pv-ae-badge is-${g.tone}`}>{g.label}</span>
                        </span>
                        <span className="pv-ae-bar-track" aria-hidden="true">
                          <span className="pv-ae-bar-fill" style={{ width: `${(v.count / maxMarginCount) * 100}%`, display: "block" }} />
                        </span>
                        <span className="pv-ae-bar-value">
                          {num.format(v.count)} produk · {idrCompact.format(v.revenue)}
                        </span>
                      </button>
                    );
                  })}
                </div>
              </section>
            </div>

            <section className="pv-sales-card" aria-label="Laba per produk">
              <div className="pv-pf-table-head">
                <h3 className="pv-ae-card-title">Laba per produk</h3>
                <p className="pv-ae-card-sub">Klik baris untuk melihat rincian biaya produk.</p>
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
                {(adFilter || marginFilter) && (
                  <button
                    type="button"
                    className="pv-topbar-btn"
                    onClick={() => {
                      setAdFilter(null);
                      setMarginFilter(null);
                    }}
                  >
                    Hapus filter ({[adFilter && AD_GROUPS.find((g) => g.key === adFilter)?.label, marginFilter && MARGIN_GROUPS.find((g) => g.key === marginFilter)?.label].filter(Boolean).join(", ")})
                  </button>
                )}
                <span className="pv-adcost-muted">{num.format(rows.length)} produk</span>
              </div>
              <div className={`pv-sales-table-wrap ${loading ? "is-loading" : ""}`}>
                <table className="pv-sales-table pv-ae-table pv-pp-table">
                  <thead>
                    <tr>
                      <th>Produk</th>
                      <SortTh k="performa_score" label="Skor" sort={sort} onSort={toggle} title="Skor performa 0–100: laba, efisiensi, kontribusi, dan kecepatan jual" />
                      <SortTh k="total_qty" label="Terjual" sort={sort} onSort={toggle} />
                      <SortTh k="revenue" label="Pendapatan" sort={sort} onSort={toggle} />
                      <SortTh k="cogs_cost" label="HPP" sort={sort} onSort={toggle} />
                      <SortTh k="ad_cost" label="Iklan" sort={sort} onSort={toggle} />
                      <SortTh k="profit" label="Laba" sort={sort} onSort={toggle} />
                      <SortTh k="margin_pct" label="Margin" sort={sort} onSort={toggle} />
                      <SortTh k="roas_real" label="ROAS" sort={sort} onSort={toggle} title="Di bawahnya ROAS impas" />
                    </tr>
                  </thead>
                  <tbody>
                    {visible.length === 0 ? (
                      <tr>
                        <td colSpan={9} className="pv-adcost-muted" style={{ textAlign: "center", padding: 24 }}>
                          {loading ? "Memuat…" : "Tidak ada produk."}
                        </td>
                      </tr>
                    ) : (
                      visible.map((p) => {
                        const g = AD_GROUPS.find((x) => x.key === adGroup(p))!;
                        return (
                          <tr key={`${p.product_name}-${p.sku}`} className="pv-pp-row" onClick={() => setSelected(p)}>
                            <td>
                              <div className="pv-ae-camp">
                                {p.image_url ? (
                                  // eslint-disable-next-line @next/next/no-img-element
                                  <img src={p.image_url} alt="" loading="lazy" className="pv-ae-thumb" />
                                ) : (
                                  <span className="pv-ae-thumb pv-pf-noimg" aria-hidden="true" />
                                )}
                                <div className="pv-ae-camp-text">
                                  <div className="pv-adcost-name pv-pf-name" title={p.product_name}>
                                    {p.product_name}
                                  </div>
                                  <div className="pv-adcost-sub">
                                    {p.sku || "—"} · {clean(p.kinerja_produk)}
                                  </div>
                                </div>
                              </div>
                            </td>
                            <td className="is-num">{dec.format(p.performa_score)}</td>
                            <td className="is-num">{num.format(p.total_qty)}</td>
                            <td className="is-num">{idr.format(p.revenue)}</td>
                            <td className="is-num">
                              {idr.format(p.cogs_cost)}
                              {p.cogs_estimated && <div className="pv-adcost-sub pv-pf-est">perkiraan 45%</div>}
                            </td>
                            <td className="is-num">
                              {p.ad_cost > 0 ? idr.format(p.ad_cost) : "—"}
                              <div className="pv-adcost-sub">
                                <span className={`pv-ae-badge is-${g.tone}`}>{g.label}</span>
                              </div>
                            </td>
                            <td className={`is-num ${p.profit < 0 ? "pv-adcost-bad" : ""}`}>{idr.format(p.profit)}</td>
                            <td className={`is-num ${p.margin_pct < 0 ? "pv-adcost-bad" : ""}`}>{pct(p.margin_pct)}</td>
                            <td className={`is-num ${p.ad_cost > 0 && p.roas_impas > 0 && p.roas_real < p.roas_impas ? "pv-adcost-bad" : ""}`}>
                              {p.ad_cost > 0 ? dec.format(p.roas_real) : <span className="pv-adcost-muted">—</span>}
                              {p.ad_cost > 0 && p.roas_impas > 0 && <div className="pv-adcost-sub">impas {dec.format(p.roas_impas)}</div>}
                            </td>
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

      <DetailDrawer
        open={selected !== null}
        onClose={() => setSelected(null)}
        title={selected?.product_name ?? ""}
        subtitle={selected ? `${selected.sku || "—"} · skor ${dec.format(selected.performa_score)} / 100` : ""}
      >
        {selected && <ProductDetail p={selected} />}
      </DetailDrawer>
    </>
  );
}

function ProductDetail({ p }: { p: Product }) {
  const g = AD_GROUPS.find((x) => x.key === adGroup(p))!;
  const lines: [string, number, string?][] = [
    ["HPP", p.cogs_cost, p.cogs_estimated ? "Perkiraan 45% dari harga jual (HPP belum diisi)" : `${idr.format(p.harga_satuan_cogs)} × ${num.format(p.total_qty)} unit`],
    ["Iklan produk", p.ad_cost, p.ad_cost > 0 ? `ROAS ${dec.format(p.roas_real)} · impas ${dec.format(p.roas_impas)}` : "Tanpa iklan"],
    ["Biaya admin Shopee", p.admin_fee_nominal],
    ["Biaya layanan & transaksi", p.promo_nominal],
    ["Program gratis ongkir", p.shipping_nominal],
    ["Biaya proses pesanan", p.processing_nominal],
  ];
  return (
    <div className="pv-scope" style={{ background: "transparent" }}>
      <div className="pv-pp-detail">
        <div className="pv-pp-detail-head">
          {p.image_url ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={p.image_url} alt="" className="pv-pp-detail-img" />
          ) : null}
          <div className="pv-pp-detail-badges">
            <span className="pv-ae-badge is-muted">{clean(p.kinerja_produk)}</span>
            <span className={`pv-ae-badge is-${g.tone}`}>{g.label}</span>
            {p.cogs_estimated && <span className="pv-ae-badge is-warn">HPP perkiraan</span>}
          </div>
        </div>

        <dl className="pv-pp-detail-kpis">
          <div>
            <dt>Pendapatan</dt>
            <dd>{idr.format(p.revenue)}</dd>
            <small>
              {idr.format(p.harga_jual_setelah_diskon)} × {num.format(p.total_qty)} unit · {num.format(p.freq)} pesanan
            </small>
          </div>
          <div>
            <dt>Laba</dt>
            <dd className={p.profit < 0 ? "is-bad" : ""}>{idr.format(p.profit)}</dd>
            <small>Margin {pct(p.margin_pct)} · ROI {pct(p.roi)}</small>
          </div>
        </dl>

        <h4>Rincian biaya</h4>
        <div className="pv-pf-pl">
          {lines.filter(([label, value]) => value > 0 || label === "HPP" || label === "Iklan produk").map(([label, value, note]) => {
            const share = p.revenue > 0 ? (value / p.revenue) * 100 : 0;
            return (
              <div key={label} className="pv-pf-pl-row pv-pp-pl-row">
                <span className="pv-pf-pl-label">
                  {label}
                  {note && <small>{note}</small>}
                </span>
                <span className="pv-pf-pl-amount">{idr.format(value)}</span>
                <span className="pv-pf-pl-pct">{pct(share)}</span>
              </div>
            );
          })}
          <div className={`pv-pf-pl-row pv-pp-pl-row is-result ${p.profit < 0 ? "is-loss" : ""}`}>
            <span className="pv-pf-pl-label">Laba produk</span>
            <span className="pv-pf-pl-amount">{idr.format(p.profit)}</span>
            <span className="pv-pf-pl-pct">{pct(p.margin_pct)}</span>
          </div>
        </div>

        <dl className="pv-pp-detail-meta">
          <div>
            <dt>Kontribusi laba</dt>
            <dd>{pct(p.contribution_pct)}</dd>
          </div>
          <div>
            <dt>Return on HPP</dt>
            <dd>{p.cogs_cost > 0 ? pct(p.return_on_cogs) : "—"}</dd>
          </div>
          <div>
            <dt>Terakhir terjual</dt>
            <dd>{p.last_sold ? dayFmt.format(parseDay(p.last_sold)) : "—"}</dd>
          </div>
        </dl>

        {p.cogs_estimated && (
          <Link href="/purchase/cost" className="pv-topbar-btn">
            Isi HPP produk ini →
          </Link>
        )}
      </div>
    </div>
  );
}
