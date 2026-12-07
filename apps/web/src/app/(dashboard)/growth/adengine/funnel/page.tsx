"use client";

import { Fragment, useEffect, useMemo, useState } from "react";
import Topbar from "@/features/insight/components/Topbar";
import {
  ACTIONS,
  CATEGORIES,
  CampaignCell,
  ErrorBox,
  ISSUES,
  IssueBadge,
  ORDERED_CATEGORIES,
  ORDERED_ISSUES,
  Pager,
  PeriodBar,
  SortTh,
  compareBy,
  dec,
  downloadCSV,
  idr,
  num,
  pct,
  ratioText,
  type ActionKey,
  type Campaign,
  useAdEngineReport,
  useQueryParam,
  useSort,
} from "@/features/insight/adengine/shared";
import "@/features/insight/styles/sales.css";
import "@/features/insight/styles/ad-cost.css";
import "@/features/insight/styles/adengine.css";

// Marketing Funnel (under PROViO Growth): impressions → clicks → orders of the Shopee
// product ad campaigns, each scored against the shop's own quartiles with a suggested action.

type SortKey = "rank" | "score" | "impressions" | "clicks" | "ctr" | "orders" | "cvr" | "spend" | "gmv" | "roas";
const PAGE_SIZE = 25;

export default function MarketingFunnelPage() {
  const state = useAdEngineReport();
  const { report: r, loading, error, reload } = state;
  const [issue, setIssue] = useQueryParam("issue");
  const [category, setCategory] = useQueryParam("category");
  const [action, setAction] = useState("");
  const [search, setSearch] = useState("");
  const { sort, toggle } = useSort<SortKey>("rank", false);
  const [page, setPage] = useState(1);

  const rows = useMemo(() => {
    const q = search.trim().toLowerCase();
    const list = (r?.campaigns ?? []).filter(
      (c) =>
        (!issue || c.issue === issue) &&
        (!category || c.category === category) &&
        (!action || c.action === action) &&
        (!q ||
          c.name.toLowerCase().includes(q) ||
          c.product_name.toLowerCase().includes(q) ||
          c.product_sku.toLowerCase().includes(q) ||
          String(c.campaign_id).includes(q)),
    );
    return list.sort(compareBy<Campaign>((c) => c[sort.key], sort.desc));
  }, [r, issue, category, action, search, sort]);
  useEffect(() => setPage(1), [issue, category, action, search, sort, r]);
  const pages = Math.max(1, Math.ceil(rows.length / PAGE_SIZE));
  const visible = rows.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE);

  const f = useMemo(() => {
    const s = { impressions: 0, clicks: 0, orders: 0, items: 0, spend: 0, gmv: 0 };
    for (const c of rows) {
      s.impressions += c.impressions;
      s.clicks += c.clicks;
      s.orders += c.orders;
      s.items += c.items_sold;
      s.spend += c.spend;
      s.gmv += c.gmv;
    }
    return s;
  }, [rows]);
  const steps = [
    { label: "Tayangan", value: f.impressions },
    { label: "Klik", value: f.clicks },
    { label: "Pesanan", value: f.orders },
    { label: "Produk terjual", value: f.items },
  ];
  const rates = [
    { label: "CTR", value: f.impressions ? pct((f.clicks / f.impressions) * 100) : "—" },
    { label: "CVR", value: f.clicks ? pct((f.orders / f.clicks) * 100) : "—" },
    { label: "per pesanan", value: f.orders ? dec.format(f.items / f.orders) : "—" },
  ];
  const filtered = Boolean(issue || category || action || search);

  function exportCSV() {
    downloadCSV(
      `marketing-funnel-${r?.from}-${r?.to}.csv`,
      ["Rank", "Kampanye", "SKU", "ID Kampanye", "Skor", "Kondisi", "Kategori", "Tindakan", "Tayangan", "Klik", "CTR %", "Pesanan", "CVR %", "Biaya", "Omzet Iklan", "ROAS", "ROAS Impas"],
      rows.map((c) => [
        c.rank,
        c.product_name || c.name,
        c.product_sku,
        String(c.campaign_id),
        c.score,
        ISSUES[c.issue]?.label ?? c.issue,
        CATEGORIES[c.category]?.label ?? c.category,
        ACTIONS[c.action] ?? c.action,
        c.impressions,
        c.clicks,
        c.ctr,
        c.orders,
        c.cvr,
        c.spend,
        c.gmv,
        c.roas,
        c.break_even_roas,
      ]),
    );
  }

  const b = r?.benchmarks;

  return (
    <>
      <Topbar title="Marketing Funnel">
        <button type="button" className="pv-topbar-btn" onClick={exportCSV} disabled={!rows.length}>
          Ekspor CSV
        </button>
      </Topbar>
      <div className="db-content pv-sales pv-adcost">
        <PeriodBar state={state} />

        {error ? (
          <ErrorBox message={error} onRetry={reload} />
        ) : (
          <>
            <section className="pv-sales-card pv-ae-panel" aria-label="Funnel konversi">
              <h3 className="pv-ae-card-title">Funnel konversi iklan produk</h3>
              <p className="pv-ae-card-sub">
                {filtered ? `${num.format(rows.length)} kampanye sesuai filter` : `Semua ${num.format(rows.length)} kampanye iklan produk`} · biaya{" "}
                {idr.format(f.spend)} · omzet iklan {idr.format(f.gmv)} · ROAS {f.spend > 0 ? dec.format(f.gmv / f.spend) : "—"}
              </p>
              <div className={`pv-ae-flow ${loading ? "pv-adcost-kpis is-loading" : ""}`}>
                {steps.map((s, i) => (
                  <Fragment key={s.label}>
                    {i > 0 && (
                      <div className="pv-ae-arrow" aria-label={`${rates[i - 1].label} ${rates[i - 1].value}`}>
                        <strong>{rates[i - 1].value}</strong>
                        <svg width="28" height="10" viewBox="0 0 28 10" aria-hidden="true">
                          <path d="M0 5h25M21 1l4 4-4 4" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
                        </svg>
                        <span>{rates[i - 1].label}</span>
                      </div>
                    )}
                    <div className="pv-ae-step">
                      <span className="pv-ae-step-label">{s.label}</span>
                      <span className="pv-ae-step-value">{num.format(s.value)}</span>
                    </div>
                  </Fragment>
                ))}
              </div>
              {b && b.sample > 0 && (
                <div className="pv-ae-bench">
                  <span>Batas kuartil toko ({b.sample} kampanye dengan ≥30 klik):</span>
                  <span>
                    CTR <strong>{pct(b.ctr_low)}</strong>–<strong>{pct(b.ctr_high)}</strong>
                  </span>
                  <span>
                    CVR <strong>{pct(b.cvr_low)}</strong>–<strong>{pct(b.cvr_high)}</strong>
                  </span>
                  <span>
                    ROAS <strong>{dec.format(b.roas_low)}</strong>–<strong>{dec.format(b.roas_high)}</strong>
                  </span>
                </div>
              )}
            </section>

            <section className="pv-sales-card" aria-label="Kampanye">
              <div className="pv-sales-filters pv-ae-filter-row">
                <label className="pv-sales-search">
                  <span className="pv-sr-only">Cari kampanye</span>
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
                    <circle cx="11" cy="11" r="7" />
                    <path d="m21 21-4.3-4.3" />
                  </svg>
                  <input type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Cari produk, SKU, atau ID kampanye" />
                </label>
                <select className="pv-ae-select" value={issue} onChange={(e) => setIssue(e.target.value)} aria-label="Kondisi">
                  <option value="">Semua kondisi</option>
                  {ORDERED_ISSUES.map((k) => (
                    <option key={k} value={k}>
                      {ISSUES[k].label}
                    </option>
                  ))}
                </select>
                <select className="pv-ae-select" value={category} onChange={(e) => setCategory(e.target.value)} aria-label="Kategori">
                  <option value="">Semua kategori</option>
                  {ORDERED_CATEGORIES.map((k) => (
                    <option key={k} value={k}>
                      {CATEGORIES[k].label}
                    </option>
                  ))}
                </select>
                <select className="pv-ae-select" value={action} onChange={(e) => setAction(e.target.value)} aria-label="Tindakan">
                  <option value="">Semua tindakan</option>
                  {(Object.keys(ACTIONS) as ActionKey[]).map((k) => (
                    <option key={k} value={k}>
                      {ACTIONS[k]}
                    </option>
                  ))}
                </select>
                {filtered && (
                  <button
                    type="button"
                    className="pv-topbar-btn"
                    onClick={() => {
                      setIssue("");
                      setCategory("");
                      setAction("");
                      setSearch("");
                    }}
                  >
                    Reset
                  </button>
                )}
              </div>
              <div className={`pv-sales-table-wrap ${loading ? "is-loading" : ""}`}>
                <table className="pv-sales-table pv-ae-table">
                  <thead>
                    <tr>
                      <SortTh k="rank" label="#" sort={sort} onSort={toggle} ascFirst />
                      <th>Kampanye</th>
                      <SortTh k="score" label="Skor" sort={sort} onSort={toggle} title="Gabungan CTR 25%, CVR 30%, ROAS 35%, volume tayangan 10%" />
                      <th>Kondisi &amp; tindakan</th>
                      <SortTh k="clicks" label="Klik" sort={sort} onSort={toggle} title="Di bawahnya: CTR dan tayangan" />
                      <SortTh k="orders" label="Pesanan" sort={sort} onSort={toggle} title="Di bawahnya: CVR (pesanan ÷ klik)" />
                      <SortTh k="spend" label="Biaya" sort={sort} onSort={toggle} title="Di bawahnya: biaya per klik" />
                      <SortTh k="gmv" label="Omzet" sort={sort} onSort={toggle} />
                      <SortTh k="roas" label="ROAS" sort={sort} onSort={toggle} title="Di bawahnya: ROAS impas dari margin HPP" />
                    </tr>
                  </thead>
                  <tbody>
                    {visible.length === 0 ? (
                      <tr>
                        <td colSpan={9} className="pv-adcost-muted" style={{ textAlign: "center", padding: 24 }}>
                          {loading ? "Memuat…" : "Tidak ada kampanye."}
                        </td>
                      </tr>
                    ) : (
                      visible.map((c) => (
                        <tr key={c.campaign_id}>
                          <td className="is-num pv-adcost-muted">{c.rank}</td>
                          <td>
                            <CampaignCell c={c} />
                          </td>
                          <td className="is-num">
                            <span title={`Skor ${dec.format(c.score)} dari 100`}>{dec.format(c.score)}</span>
                          </td>
                          <td>
                            <IssueBadge issue={c.issue} />
                            <div className="pv-adcost-sub">
                              {ACTIONS[c.action] ?? c.action} · {CATEGORIES[c.category]?.label}
                            </div>
                          </td>
                          <td className="is-num" title={`${num.format(c.impressions)} tayangan`}>
                            {num.format(c.clicks)}
                            <div className="pv-adcost-sub">CTR {pct(c.ctr)}</div>
                          </td>
                          <td className="is-num">
                            {num.format(c.orders)}
                            <div className="pv-adcost-sub">CVR {c.clicks ? pct(c.cvr) : "—"}</div>
                          </td>
                          <td className="is-num">
                            {idr.format(c.spend)}
                            <div className="pv-adcost-sub">CPC {c.clicks ? idr.format(c.cpc) : "—"}</div>
                          </td>
                          <td className="is-num">{idr.format(c.gmv)}</td>
                          <td className={`is-num ${c.break_even_roas && c.spend > 0 && c.roas < c.break_even_roas ? "pv-adcost-bad" : ""}`}>
                            {c.spend > 0 ? dec.format(c.roas) : "—"}
                            {c.break_even_roas ? <div className="pv-adcost-sub">impas {ratioText(c.break_even_roas)}</div> : null}
                          </td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </div>
              <Pager page={page} pages={pages} setPage={setPage} />
              <p className="pv-ae-note pv-adcost-legend">
                Kondisi dan kategori dinilai terhadap kuartil kampanye toko sendiri (minimal 1.000 tayangan atau 30 klik). Pesanan memakai
                atribusi luas Shopee (broad). ROAS impas = 100 ÷ margin setelah HPP dan biaya Shopee; merah berarti iklan rugi.
              </p>
            </section>
          </>
        )}
      </div>
    </>
  );
}
