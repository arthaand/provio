"use client";

import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import Topbar from "@/features/insight/components/Topbar";
import {
  CampaignCell,
  ErrorBox,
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
  type Campaign,
  useAdEngineReport,
  useSort,
} from "@/features/insight/adengine/shared";
import "@/features/insight/styles/sales.css";
import "@/features/insight/styles/ad-cost.css";
import "@/features/insight/styles/adengine.css";

// Cost per Sale (under PROViO Growth): ad spend per item sold and per order of each
// Shopee product campaign, against the most it may cost to still break even.

type SortKey =
  | "cost_per_sale"
  | "max_cost_per_sale"
  | "cost_per_order"
  | "items_sold"
  | "spend"
  | "gmv"
  | "roas"
  | "margin_pct"
  | "profit_after_ads"
  | "ad_share";
type Filter = "all" | "over" | "under" | "no_cost";
const PAGE_SIZE = 25;

function verdict(c: Campaign): "over" | "under" | "no_cost" | "no_sale" {
  if (c.items_sold === 0) return "no_sale";
  if (c.max_cost_per_sale === null) return "no_cost";
  return c.cost_per_sale > c.max_cost_per_sale ? "over" : "under";
}

export default function CostPerSalePage() {
  const state = useAdEngineReport();
  const { report: r, loading, error, reload } = state;
  const [search, setSearch] = useState("");
  const [filter, setFilter] = useState<Filter>("all");
  const { sort, toggle } = useSort<SortKey>("spend");
  const [page, setPage] = useState(1);

  const campaigns = useMemo(() => r?.campaigns ?? [], [r]);
  const counts = useMemo(() => {
    const c = { over: 0, under: 0, no_cost: 0, overSpend: 0 };
    for (const x of campaigns) {
      const v = verdict(x);
      if (v === "over") {
        c.over++;
        c.overSpend += x.spend;
      } else if (v === "under") c.under++;
      else if (v === "no_cost") c.no_cost++;
    }
    return c;
  }, [campaigns]);

  const rows = useMemo(() => {
    const q = search.trim().toLowerCase();
    return campaigns
      .filter((c) => {
        const v = verdict(c);
        if (filter === "over" && v !== "over") return false;
        if (filter === "under" && v !== "under") return false;
        if (filter === "no_cost" && v !== "no_cost") return false;
        return (
          !q ||
          c.name.toLowerCase().includes(q) ||
          c.product_name.toLowerCase().includes(q) ||
          c.product_sku.toLowerCase().includes(q) ||
          String(c.campaign_id).includes(q)
        );
      })
      .sort(
        compareBy<Campaign>((c) => {
          const v = c[sort.key];
          if (sort.key === "cost_per_sale" && c.items_sold === 0) return null;
          return v as number | null;
        }, sort.desc),
      );
  }, [campaigns, search, filter, sort]);
  useEffect(() => setPage(1), [search, filter, sort, r]);
  const pages = Math.max(1, Math.ceil(rows.length / PAGE_SIZE));
  const visible = rows.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE);

  const t = r?.totals;
  const prodSpend = campaigns.reduce((s, c) => s + c.spend, 0);
  const prodItems = campaigns.reduce((s, c) => s + c.items_sold, 0);

  const kpis = t
    ? [
        { label: "Biaya per Produk Terjual", value: prodItems ? idr.format(prodSpend / prodItems) : "—", hint: `${num.format(prodItems)} produk dari iklan produk` },
        { label: "Biaya per Pesanan", value: t.orders ? idr.format(t.cost_per_order) : "—", hint: `${num.format(t.orders)} pesanan dari semua iklan` },
        { label: "Biaya per Klik (CPC)", value: t.clicks ? idr.format(t.cpc) : "—", hint: `${num.format(t.clicks)} klik` },
        {
          label: "Di atas Batas CPS",
          value: num.format(counts.over),
          hint: counts.over ? `Biaya ${idr.format(counts.overSpend)}: iklan rugi per produk` : "Tidak ada kampanye yang rugi per produk",
        },
        { label: "Di bawah Batas CPS", value: num.format(counts.under), hint: "Biaya per produk masih untung" },
        { label: "HPP Belum Diisi", value: num.format(counts.no_cost), hint: "Batas CPS belum bisa dihitung" },
      ]
    : [];

  function exportCSV() {
    downloadCSV(
      `cost-per-sale-${r?.from}-${r?.to}.csv`,
      ["Kampanye", "SKU", "ID Kampanye", "Produk Terjual", "Pesanan", "Biaya", "Biaya per Produk", "Batas CPS", "Biaya per Pesanan", "Omzet Iklan", "ROAS", "ROAS Impas", "Margin %", "Profit setelah Iklan", "Penjualan Produk", "Porsi Iklan %"],
      rows.map((c) => [
        c.product_name || c.name,
        c.product_sku,
        String(c.campaign_id),
        c.items_sold,
        c.orders,
        c.spend,
        c.items_sold ? c.cost_per_sale : null,
        c.max_cost_per_sale,
        c.orders ? c.cost_per_order : null,
        c.gmv,
        c.roas,
        c.break_even_roas,
        c.margin_pct,
        c.profit_after_ads,
        c.product_sales,
        c.ad_share,
      ]),
    );
  }

  return (
    <>
      <Topbar title="Cost per Sale">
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
            <div className={`pv-sales-kpis pv-ae-kpis ${loading ? "pv-adcost-kpis is-loading" : ""}`}>
              {kpis.map((k) => (
                <div key={k.label} className="pv-sales-kpi">
                  <span className="pv-sales-kpi-label">{k.label}</span>
                  <span className="pv-sales-kpi-value">{k.value}</span>
                  <span className="pv-sales-kpi-hint">{k.hint}</span>
                </div>
              ))}
            </div>

            <section className="pv-sales-card" aria-label="Biaya per penjualan per kampanye">
              <div className="pv-sales-filters">
                <label className="pv-sales-search">
                  <span className="pv-sr-only">Cari kampanye</span>
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
                    <circle cx="11" cy="11" r="7" />
                    <path d="m21 21-4.3-4.3" />
                  </svg>
                  <input type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Cari produk, SKU, atau ID kampanye" />
                </label>
                <div className="pv-adcost-presets" role="group" aria-label="Filter batas CPS">
                  {(
                    [
                      ["all", "Semua"],
                      ["over", `Di atas batas (${counts.over})`],
                      ["under", `Di bawah batas (${counts.under})`],
                      ["no_cost", `HPP belum diisi (${counts.no_cost})`],
                    ] as [Filter, string][]
                  ).map(([k, label]) => (
                    <button key={k} type="button" className={`pv-adcost-chip ${filter === k ? "is-active" : ""}`} onClick={() => setFilter(k)}>
                      {label}
                    </button>
                  ))}
                </div>
              </div>
              <div className={`pv-sales-table-wrap ${loading ? "is-loading" : ""}`}>
                <table className="pv-sales-table">
                  <thead>
                    <tr>
                      <th>Kampanye</th>
                      <SortTh k="items_sold" label="Terjual" sort={sort} onSort={toggle} title="Produk terjual dari iklan (atribusi luas)" />
                      <SortTh k="spend" label="Biaya" sort={sort} onSort={toggle} />
                      <SortTh k="cost_per_sale" label="Biaya / Produk" sort={sort} onSort={toggle} />
                      <SortTh k="max_cost_per_sale" label="Batas CPS" sort={sort} onSort={toggle} title="Harga jual rata-rata iklan × margin setelah HPP dan biaya Shopee" />
                      <SortTh k="cost_per_order" label="Biaya / Pesanan" sort={sort} onSort={toggle} />
                      <SortTh k="roas" label="ROAS" sort={sort} onSort={toggle} />
                      <SortTh k="margin_pct" label="Margin" sort={sort} onSort={toggle} title="Margin setelah HPP dan biaya Shopee, dari 180 hari penjualan selesai" />
                      <SortTh k="profit_after_ads" label="Profit setelah Iklan" sort={sort} onSort={toggle} />
                      <SortTh k="ad_share" label="Porsi Iklan" sort={sort} onSort={toggle} title="Omzet iklan ÷ penjualan Shopee produk ini (pesanan tidak batal)" />
                    </tr>
                  </thead>
                  <tbody>
                    {visible.length === 0 ? (
                      <tr>
                        <td colSpan={10} className="pv-adcost-muted" style={{ textAlign: "center", padding: 24 }}>
                          {loading ? "Memuat…" : "Tidak ada kampanye."}
                        </td>
                      </tr>
                    ) : (
                      visible.map((c) => {
                        const v = verdict(c);
                        return (
                          <tr key={c.campaign_id}>
                            <td>
                              <CampaignCell c={c} />
                            </td>
                            <td className="is-num">
                              {num.format(c.items_sold)}
                              <div className="pv-adcost-sub">{num.format(c.orders)} pesanan</div>
                            </td>
                            <td className="is-num">{idr.format(c.spend)}</td>
                            <td className={`is-num ${v === "over" ? "pv-adcost-bad" : v === "under" ? "pv-ae-good" : ""}`}>
                              {c.items_sold ? idr.format(c.cost_per_sale) : "—"}
                            </td>
                            <td className="is-num">
                              {c.max_cost_per_sale !== null ? (
                                idr.format(c.max_cost_per_sale)
                              ) : c.items_sold ? (
                                <span className="pv-adcost-sub">HPP belum diisi</span>
                              ) : (
                                "—"
                              )}
                            </td>
                            <td className="is-num">{c.orders ? idr.format(c.cost_per_order) : "—"}</td>
                            <td className="is-num">
                              {c.spend > 0 ? dec.format(c.roas) : "—"}
                              {c.break_even_roas ? <div className="pv-adcost-sub">impas {ratioText(c.break_even_roas)}</div> : null}
                            </td>
                            <td className="is-num">{pct(c.margin_pct, 1)}</td>
                            <td className={`is-num ${c.profit_after_ads !== null && c.profit_after_ads < 0 ? "pv-adcost-bad" : ""}`}>
                              {c.profit_after_ads !== null ? idr.format(c.profit_after_ads) : "—"}
                            </td>
                            <td className="is-num" title={c.product_sales ? `Penjualan produk ${idr.format(c.product_sales)}` : undefined}>
                              {c.ad_share === null ? "—" : c.ad_share >= 100 ? "≥100%" : pct(c.ad_share, 0)}
                              {c.product_sales > 0 && <div className="pv-adcost-sub">{num.format(c.product_units)} unit total</div>}
                            </td>
                          </tr>
                        );
                      })
                    )}
                  </tbody>
                </table>
              </div>
              <Pager page={page} pages={pages} setPage={setPage} />
              <p className="pv-ae-note pv-adcost-legend">
                <strong>Batas CPS</strong> adalah biaya iklan maksimal per produk terjual agar masih impas: harga jual rata-rata dari iklan ×
                margin setelah HPP dan biaya Shopee. Hijau = di bawah batas (untung), merah = di atas batas (rugi). Porsi iklan bisa ≥100%
                karena Shopee juga menghitung produk lain yang dibeli setelah klik iklan. HPP diambil dari{" "}
                <Link href="/purchase/cost" className="pv-sales-link">
                  Cost of Goods (HPP)
                </Link>
                .
              </p>
            </section>
          </>
        )}
      </div>
    </>
  );
}
