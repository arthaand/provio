"use client";

import Link from "next/link";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { DetailDrawer } from "@/components/enterprise/enterprise-ui";
import { DateRangeSelect, dateRangeBounds } from "@/components/enterprise/date-range-filter";
import { Pager, SortTh, compareBy, downloadCSV, useSort } from "@/features/insight/adengine/shared";
import { useAuth } from "@/features/insight/auth-context";
import Topbar from "@/features/insight/components/Topbar";
import "@/features/insight/styles/sales.css";
import "@/features/insight/styles/ad-cost.css";
import "@/features/insight/styles/adengine.css";
import "@/features/insight/styles/profitos.css";
import { financeFigures, productKey, rescore, rfmOfLabel, type FinanceCost } from "@/features/insight/profitos-finance";
import "@/features/insight/styles/executive.css";
import { useResponsiveDateRange } from "@/features/dashboard/use-responsive-date-range";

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
  stability: number;
  rfm_label: string; // "r-f-m", each 0–1
  /** The /finance figures the row was rebuilt from; missing when Finance has no orders of it. */
  fin?: ProductCost;
};
type ProductCost = FinanceCost;

/** Rebuilds the ProfitOS rows from /finance and scores them the way ProfitOS does. */
function applyFinance(list: Product[], byKey: Map<string, ProductCost>): Product[] {
  const rows = list.map((p): Product => {
    const c = byKey.get(productKey(p.product_name));
    if (!c) return { ...p, fin: undefined };
    const f = financeFigures(c);
    return {
      ...p,
      ...f,
      fin: c,
      harga_jual_setelah_diskon: c.units > 0 ? c.net_sales / c.units : p.harga_jual_setelah_diskon,
      harga_satuan_cogs: c.units > 0 ? f.harga_satuan_cogs : p.harga_satuan_cogs,
    };
  });
  return rescore(rows, (p) => rfmOfLabel(p.rfm_label), (p) => p.stability);
}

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

const fees = (p: Product) => (p.fin ? p.fin.fees.total : p.admin_fee_nominal + p.promo_nominal + p.shipping_nominal + p.processing_nominal);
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
  const [range, setRange] = useResponsiveDateRange("LAST_30_DAYS");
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
  // false: Finance could not be read (no access), the rows keep the ProfitOS estimate.
  const [finance, setFinance] = useState<boolean | null>(null);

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
    try {
      // The rows are rebuilt from /finance: actual deductions, ads with PPN and Cost Management.
      const [res, costRes] = await Promise.all([
        authFetch(`/api/v1/insight/profitos/overview?${qs}`),
        authFetch(`/api/v1/finance/product-costs?${qs}`).catch(() => null),
      ]);
      if (!res.ok) throw new Error("Data profitabilitas tidak dapat dimuat");
      const body: Overview = await res.json();
      let fromFinance = false;
      if (costRes?.ok) {
        const costs: { items: ProductCost[] } = await costRes.json();
        body.products = applyFinance(body.products, new Map(costs.items.map((i) => [i.key, i])));
        fromFinance = true;
      }
      if (id === reqId.current) {
        setData(body);
        setFinance(fromFinance);
      }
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
      ["Produk", "SKU", "Skor", "Status produk", "Efisiensi iklan", "Terjual", "Pendapatan", "HPP", "HPP belum lengkap", "Iklan (termasuk PPN)", "Potongan marketplace", "Biaya per pesanan", "Bagian biaya tetap", "Laba", "Margin %", "ROAS", "ROAS impas", "Terakhir terjual"],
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
        p.fin?.per_order ?? 0,
        p.fin?.fixed ?? 0,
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
              · {num.format(c.days)} hari · {finance === false
                ? "perkiraan tarif ProfitOS (rincian Finance tidak dapat dibaca dengan akses Anda)."
                : "dihitung seperti Finance: potongan aktual Shopee, iklan produk + PPN, packing, dan bagian biaya tetap. Iklan produk yang tidak terjual hari itu tidak dibebankan ke produk."}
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
                  {totals.estimated > 0 ? `${num.format(totals.estimated)} produk HPP-nya belum lengkap` : "HPP semua produk lengkap"}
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
                <table className="stack-table pv-sales-table pv-ae-table pv-pp-table">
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
                              {p.cogs_estimated && <div className="pv-adcost-sub pv-pf-est">{p.fin ? "HPP belum lengkap" : "perkiraan 45%"}</div>}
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

/** The /finance profit and loss of the product: actual deductions per order. */
function FinanceBreakdown({ p }: { p: Product }) {
  const c = p.fin;
  if (!c) return <p className="pv-pp-note">Belum ada pesanan produk ini di Finance untuk periode ini, jadi angkanya perkiraan ProfitOS.</p>;
  const f = c.fees;
  const base = Math.max(1, c.net_sales);
  type Row = { label: string; value: number; note?: string; kind?: "total" | "sub" | "result" | "plain" };
  const rows: Row[] = [
    { label: "Penjualan kotor", value: c.gross_sales, kind: "plain", note: `${num.format(c.units)} unit · ${num.format(c.orders)} pesanan` },
    { label: "Diskon seller", value: -c.discount },
    { label: "Refund", value: -c.refund },
    { label: "Penjualan bersih", value: c.net_sales, kind: "total" },
    { label: "HPP", value: -c.cogs, note: c.missing_hpp ? "Sebagian unit belum punya HPP" : "Dikurangi barang retur layak jual" },
    { label: "Potongan biaya marketplace", value: -f.total },
    ...(
      [
        ["Biaya Administrasi", f.commission],
        ["Biaya Layanan (program)", f.service],
        ["Biaya Transaksi (pembayaran)", f.transaction],
        ["Ongkir ditanggung seller", f.shipping],
        ["Ongkir Retur", f.return_shipping],
        ["Komisi Affiliate", f.affiliate],
        ["Program Hemat Biaya Kirim", f.program],
        ["Proses Pesanan", f.processing],
        ["Pajak", f.tax],
        ["Voucher Toko", f.voucher],
        [f.other < 0 ? "Kompensasi & penyesuaian Shopee" : "Biaya Lainnya", f.other],
      ] as [string, number][]
    )
      .filter(([label, v]) => v !== 0 || label === "Komisi Affiliate" || label === "Program Hemat Biaya Kirim")
      .map(([label, v]) => ({ label, value: -v, kind: "sub" as const })),
    { label: "Iklan produk", value: -c.ads, note: c.ads > 0 ? `Termasuk PPN 11% ${idr.format(c.ads_tax)}` : "Tanpa iklan" },
    ...(c.per_order > 0 ? [{ label: "Biaya per pesanan", value: -c.per_order, note: "Packing dan biaya per pesanan lain dari Cost Management" }] : []),
    ...(c.fixed !== 0 ? [{ label: "Bagian biaya tetap & pengeluaran", value: -c.fixed, note: "Gaji, sewa, dan pengeluaran, dibagi menurut penjualan bersih" }] : []),
    { label: "Laba bersih", value: c.profit, kind: "result" },
  ];
  return (
    <>
      <div className="pv-pf-pl">
        {rows.map((row) => (
          <div
            key={row.label}
            className={`pv-pf-pl-row pv-pp-pl-row ${row.kind === "result" ? `is-result ${c.profit < 0 ? "is-loss" : ""}` : ""}`}
            style={row.kind === "sub" ? { paddingLeft: 18, fontSize: 12, opacity: 0.85 } : row.kind === "total" ? { fontWeight: 700 } : undefined}
          >
            <span className="pv-pf-pl-label">
              {row.label}
              {row.note && <small>{row.note}</small>}
            </span>
            <span className="pv-pf-pl-amount">{idr.format(row.value || 0)}</span>
            <span className="pv-pf-pl-pct">{row.kind === "result" ? pct(c.margin_pct) : row.kind === "plain" ? "" : pct((Math.abs(row.value) / base) * 100)}</span>
          </div>
        ))}
      </div>
      <p className="pv-pp-note">
        Dihitung seperti halaman Finance: potongan aktual Shopee per pesanan dibagi ke produk sesuai nilainya, iklan produk termasuk PPN, dan biaya dari
        Cost Management.{c.unsettled > 0 ? ` ${num.format(c.unsettled)} pesanan belum selesai, jadi sebagian potongan (misalnya Komisi Affiliate) bisa menyusul.` : ""}
      </p>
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
            {p.cogs_estimated && <span className="pv-ae-badge is-warn">{p.fin ? "HPP belum lengkap" : "HPP perkiraan"}</span>}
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
            <dt>Laba bersih</dt>
            <dd className={p.profit < 0 ? "is-bad" : ""}>{idr.format(p.profit)}</dd>
            <small>Margin {pct(p.margin_pct)} · ROI {pct(p.roi)}</small>
          </div>
        </dl>

        <h4>Rincian biaya</h4>
        <FinanceBreakdown p={p} />
        {!p.fin && (<>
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
            <span className="pv-pf-pl-label">Laba produk (perkiraan)</span>
            <span className="pv-pf-pl-amount">{idr.format(p.profit)}</span>
            <span className="pv-pf-pl-pct">{pct(p.margin_pct)}</span>
          </div>
        </div>
        </>)}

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
