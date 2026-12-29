"use client";

import { Fragment, useEffect, useMemo, useState } from "react";
import {
  ArrowRight,
  ChevronRight,
  Eye,
  Filter,
  MousePointerClick,
  PackageCheck,
  ShoppingBag,
} from "lucide-react";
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
    {
      label: "Tayangan",
      sub: "Impresi iklan",
      value: f.impressions,
      icon: Eye,
      barCls: "from-[#0B2A6B] via-[#1342A3] to-[#2563EB]",
      softCls: "bg-blue-50 text-blue-700 border-blue-200/80",
      iconCls: "bg-blue-600 text-white",
      share: 100,
    },
    {
      label: "Klik",
      sub: "Pengunjung tertarik",
      value: f.clicks,
      icon: MousePointerClick,
      barCls: "from-sky-600 to-cyan-500",
      softCls: "bg-cyan-50 text-cyan-800 border-cyan-200/80",
      iconCls: "bg-sky-600 text-white",
      share: f.impressions > 0 ? Math.max(16, Math.min(82, (Math.log10(f.clicks + 1) / Math.log10(f.impressions + 1)) * 96)) : 0,
    },
    {
      label: "Pesanan",
      sub: "Transaksi masuk",
      value: f.orders,
      icon: ShoppingBag,
      barCls: "from-indigo-600 to-violet-500",
      softCls: "bg-indigo-50 text-indigo-800 border-indigo-200/80",
      iconCls: "bg-indigo-600 text-white",
      share: f.impressions > 0 ? Math.max(12, Math.min(68, (Math.log10(f.orders + 1) / Math.log10(f.impressions + 1)) * 92)) : 0,
    },
    {
      label: "Produk terjual",
      sub: "Total unit dibeli",
      value: f.items,
      icon: PackageCheck,
      barCls: "from-emerald-600 to-teal-500",
      softCls: "bg-emerald-50 text-emerald-800 border-emerald-200/80",
      iconCls: "bg-emerald-600 text-white",
      share: f.impressions > 0 ? Math.max(12, Math.min(72, (Math.log10(f.items + 1) / Math.log10(f.impressions + 1)) * 92)) : 0,
    },
  ];
  const roasVal = f.spend > 0 ? f.gmv / f.spend : 0;
  const overallCr = f.impressions > 0 ? pct((f.orders / f.impressions) * 100) : "—";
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
            <section
              className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-sm sm:p-5"
              aria-label="Funnel konversi"
            >
              {/* Header + KPI Summary Pills */}
              <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
                <div className="flex min-w-0 items-center gap-3">
                  <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-gradient-to-br from-[#0B2A6B] via-[#1342A3] to-[#1D63DC] text-white shadow-sm shadow-blue-900/20">
                    <Filter className="h-4 w-4" />
                  </span>
                  <div className="min-w-0">
                    <h3 className="text-[15px] font-extrabold tracking-tight text-slate-900">
                      Funnel konversi iklan produk
                    </h3>
                    <p className="truncate text-xs text-slate-500">
                      {filtered
                        ? `${num.format(rows.length)} kampanye sesuai filter`
                        : `Semua ${num.format(rows.length)} kampanye iklan produk`}{" "}
                      · Konversi akhir <span className="font-semibold text-slate-700">{overallCr}</span>
                    </p>
                  </div>
                </div>

                <div className="flex flex-wrap items-center gap-2 text-xs">
                  <div className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5">
                    <span className="text-slate-500">Biaya </span>
                    <strong className="font-bold text-slate-900 tabular-nums">{idr.format(f.spend)}</strong>
                  </div>
                  <div className="rounded-xl border border-blue-200 bg-blue-50/70 px-3 py-1.5">
                    <span className="text-blue-700">Omzet Iklan </span>
                    <strong className="font-bold text-blue-900 tabular-nums">{idr.format(f.gmv)}</strong>
                  </div>
                  <div
                    className={`rounded-xl border px-3 py-1.5 ${
                      roasVal >= 3
                        ? "border-emerald-200 bg-emerald-50 text-emerald-800"
                        : roasVal >= 1.5
                          ? "border-amber-200 bg-amber-50 text-amber-800"
                          : "border-slate-200 bg-slate-50 text-slate-700"
                    }`}
                  >
                    <span>ROAS </span>
                    <strong className="font-extrabold tabular-nums">
                      {f.spend > 0 ? `${dec.format(roasVal)}×` : "—"}
                    </strong>
                  </div>
                </div>
              </div>

              {/* Modern 4-Stage Visual Funnel */}
              <div
                className={`mt-5 flex flex-col gap-3 lg:flex-row lg:items-stretch lg:gap-0 ${
                  loading ? "opacity-60" : ""
                }`}
              >
                {steps.map((s, i) => {
                  const Icon = s.icon;
                  return (
                    <Fragment key={s.label}>
                      {i > 0 && (
                        <div
                          className="flex shrink-0 items-center justify-center lg:w-[88px] lg:flex-col lg:px-1"
                          aria-label={`${rates[i - 1].label} ${rates[i - 1].value}`}
                        >
                          <div className="flex items-center gap-1.5 rounded-full border border-slate-200 bg-slate-50 px-2.5 py-1 shadow-xs lg:flex-col lg:gap-0.5 lg:rounded-xl lg:px-2 lg:py-1.5">
                            <span className="text-[10px] font-bold uppercase tracking-wider text-slate-400">
                              {rates[i - 1].label}
                            </span>
                            <div className="flex items-center gap-0.5 text-xs font-extrabold text-slate-900 tabular-nums">
                              <span>{rates[i - 1].value}</span>
                              <ArrowRight className="hidden h-3 w-3 text-blue-600 lg:inline" />
                              <ChevronRight className="h-3.5 w-3.5 text-blue-600 lg:hidden" />
                            </div>
                          </div>
                        </div>
                      )}

                      <div className="group relative flex flex-1 flex-col justify-between overflow-hidden rounded-2xl border border-slate-200/90 bg-gradient-to-b from-white to-slate-50/80 p-3.5 transition hover:border-blue-300 hover:shadow-md">
                        <div className="flex items-center justify-between gap-2">
                          <div className="flex items-center gap-2">
                            <span
                              className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-lg shadow-xs ${s.iconCls}`}
                            >
                              <Icon className="h-3.5 w-3.5" />
                            </span>
                            <div>
                              <div className="text-xs font-bold leading-tight text-slate-900">
                                {s.label}
                              </div>
                              <div className="text-[10px] text-slate-400">{s.sub}</div>
                            </div>
                          </div>
                          <span
                            className={`rounded-full border px-2 py-0.5 text-[10px] font-bold ${s.softCls}`}
                          >
                            #{i + 1}
                          </span>
                        </div>

                        <div className="mt-3 text-2xl font-extrabold tracking-tight text-slate-900 tabular-nums">
                          {num.format(s.value)}
                        </div>

                        {/* Visual funnel bar */}
                        <div className="mt-3 h-2 w-full overflow-hidden rounded-full bg-slate-200/80">
                          <div
                            className={`h-full rounded-full bg-gradient-to-r transition-all duration-500 ${s.barCls}`}
                            style={{ width: `${s.value > 0 ? s.share : 0}%` }}
                          />
                        </div>
                      </div>
                    </Fragment>
                  );
                })}
              </div>

              {b && b.sample > 0 && (
                <div className="mt-4 flex flex-wrap items-center gap-2 border-t border-slate-100 pt-3 text-[11px] text-slate-500">
                  <span className="font-medium">
                    Batas kuartil toko ({b.sample} kampanye ≥30 klik):
                  </span>
                  <span className="rounded-lg bg-slate-50 px-2.5 py-1 border border-slate-200/80">
                    CTR <strong className="text-slate-900">{pct(b.ctr_low)}</strong>–
                    <strong className="text-slate-900">{pct(b.ctr_high)}</strong>
                  </span>
                  <span className="rounded-lg bg-slate-50 px-2.5 py-1 border border-slate-200/80">
                    CVR <strong className="text-slate-900">{pct(b.cvr_low)}</strong>–
                    <strong className="text-slate-900">{pct(b.cvr_high)}</strong>
                  </span>
                  <span className="rounded-lg bg-slate-50 px-2.5 py-1 border border-slate-200/80">
                    ROAS <strong className="text-slate-900">{dec.format(b.roas_low)}</strong>–
                    <strong className="text-slate-900">{dec.format(b.roas_high)}</strong>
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
