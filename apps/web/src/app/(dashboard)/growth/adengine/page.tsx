"use client";

import Link from "next/link";
import { useMemo } from "react";
import Topbar from "@/features/insight/components/Topbar";
import {
  ACTIONS,
  CATEGORIES,
  CampaignCell,
  ErrorBox,
  ISSUES,
  ORDERED_CATEGORIES,
  PeriodBar,
  dec,
  delta,
  idr,
  idrCompact,
  num,
  pct,
  type Campaign,
  type Report,
  useAdEngineReport,
} from "@/features/insight/adengine/shared";
import "@/features/insight/styles/sales.css";
import "@/features/insight/styles/ad-cost.css";
import "@/features/insight/styles/adengine.css";

// AdEngine Overview (under PROViO Growth): health of the Shopee product ad campaigns
// (Ad Cost data) with their product margin, and what to do first.

type Rec = { tone: "bad" | "good" | "info"; text: React.ReactNode };

function recommendations(r: Report): Rec[] {
  const recs: Rec[] = [];
  const cs = r.campaigns;
  const by = (issue: string) => cs.filter((c) => c.issue === issue);
  const sum = (list: Campaign[], f: (c: Campaign) => number) => list.reduce((s, c) => s + f(c), 0);

  const noConv = by("NO_CONVERSION");
  if (noConv.length)
    recs.push({
      tone: "bad",
      text: (
        <>
          <strong>{noConv.length} kampanye</strong> sudah mendapat klik tetapi belum menghasilkan pesanan, menghabiskan{" "}
          <strong>{idr.format(sum(noConv, (c) => c.spend))}</strong>. Hentikan atau perbaiki harga dan halaman produknya.
        </>
      ),
    });
  const loss = by("UNPROFITABLE");
  if (loss.length)
    recs.push({
      tone: "bad",
      text: (
        <>
          <strong>{loss.length} kampanye</strong> rugi setelah HPP dan biaya Shopee (ROAS di bawah ROAS impas), total kerugian{" "}
          <strong>{idr.format(-sum(loss, (c) => c.profit_after_ads ?? 0))}</strong>. Turunkan bid atau naikkan harga.
        </>
      ),
    });
  const low = by("LOW_ROAS");
  if (low.length)
    recs.push({
      tone: "bad",
      text: (
        <>
          <strong>{low.length} kampanye</strong> ber-ROAS di bawah {dec.format(r.benchmarks.roas_low)} (kuartil bawah toko) dengan
          biaya {idr.format(sum(low, (c) => c.spend))}.
        </>
      ),
    });
  const winners = cs.filter((c) => c.category === "WINNER");
  if (winners.length)
    recs.push({
      tone: "good",
      text: (
        <>
          <strong>{winners.length} kampanye Winner</strong> (ROAS ≥ {dec.format(r.benchmarks.roas_high)} dan CVR ≥{" "}
          {pct(r.benchmarks.cvr_high)}) menghasilkan {idr.format(sum(winners, (c) => c.gmv))}. Naikkan anggarannya selama stok cukup.
        </>
      ),
    });
  const lowCtr = by("LOW_CTR");
  if (lowCtr.length)
    recs.push({
      tone: "info",
      text: (
        <>
          <strong>{lowCtr.length} kampanye</strong> ber-CTR di bawah {pct(r.benchmarks.ctr_low)}: ganti gambar utama dan judul produk
          agar lebih banyak yang klik.
        </>
      ),
    });
  if (r.other_spend > 0 && r.totals.spend > 0)
    recs.push({
      tone: "info",
      text: (
        <>
          {idr.format(r.other_spend)} ({pct((r.other_spend / r.totals.spend) * 100, 1)}) biaya iklan berasal dari iklan non-produk
          (mis. iklan toko) yang tidak dirinci per kampanye oleh Shopee.
        </>
      ),
    });
  if (cs.length > 0 && r.margin_known < cs.length)
    recs.push({
      tone: "info",
      text: (
        <>
          HPP baru diketahui untuk {r.margin_known} dari {cs.length} produk yang diiklankan, jadi profit setelah iklan dan ROAS impas
          belum lengkap. Lengkapi di{" "}
          <Link href="/purchase/cost" className="pv-sales-link">
            Cost of Goods (HPP)
          </Link>
          .
        </>
      ),
    });
  return recs;
}

export default function AdEngineOverviewPage() {
  const state = useAdEngineReport();
  const { report: r, loading, error, reload } = state;
  const t = r?.totals;
  const p = r?.previous;

  const issueRows = useMemo(() => {
    if (!r) return [];
    const max = Math.max(1, ...r.issues.map((g) => g.spend));
    return r.issues.map((g) => ({ ...g, width: (g.spend / max) * 100 }));
  }, [r]);
  const cats = useMemo(() => {
    const m = new Map((r?.categories ?? []).map((g) => [g.key, g]));
    return ORDERED_CATEGORIES.filter((k) => m.has(k)).map((k) => m.get(k)!);
  }, [r]);
  const toScale = useMemo(
    () => (r?.campaigns ?? []).filter((c) => c.action === "SCALE").sort((a, b) => b.gmv - a.gmv).slice(0, 5),
    [r],
  );
  const toFix = useMemo(
    () =>
      (r?.campaigns ?? [])
        .filter((c) => c.action === "STOP" || c.action === "LOWER_BID")
        .sort((a, b) => b.spend - a.spend)
        .slice(0, 5),
    [r],
  );
  const recs = useMemo(() => (r ? recommendations(r) : []), [r]);

  const kpis = t
    ? [
        { label: "Biaya Iklan", value: idr.format(t.spend), change: delta(t.spend, p?.spend ?? 0), goodUp: false, hint: `${idr.format(r!.campaign_spend)} iklan produk` },
        { label: "Omzet dari Iklan", value: idr.format(t.gmv), change: delta(t.gmv, p?.gmv ?? 0), goodUp: true, hint: `${num.format(t.orders)} pesanan` },
        { label: "ROAS", value: t.spend > 0 ? dec.format(t.roas) : "—", change: delta(t.roas, p?.roas ?? 0), goodUp: true, hint: `ACOS ${pct(t.acos)}` },
        {
          label: "TACoS",
          value: t.tacos !== null ? pct(t.tacos) : "—",
          change: null,
          goodUp: false,
          hint: `Biaya ÷ penjualan Shopee selesai (${idrCompact.format(t.shop_sales)})`,
        },
        {
          label: "Profit setelah Iklan",
          value: r!.margin_known > 0 ? idr.format(r!.profit_after_ads) : "—",
          change: null,
          goodUp: true,
          hint: r!.margin_known > 0 ? `Dari ${r!.margin_known} kampanye yang HPP-nya diketahui` : "HPP produk belum diisi",
        },
        {
          label: "Biaya Perlu Dihentikan",
          value: idr.format(r!.wasted_spend),
          change: null,
          goodUp: false,
          hint: "Kampanye dengan rekomendasi Hentikan iklan",
        },
      ]
    : [];

  return (
    <>
      <Topbar title="AdEngine Overview" />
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
                  {k.change !== null && (
                    <span className={`pv-adcost-delta ${(k.change >= 0) === k.goodUp ? "is-good" : "is-bad"}`}>
                      {k.change >= 0 ? "▲" : "▼"} {dec.format(Math.abs(k.change))}% vs periode sebelumnya
                    </span>
                  )}
                  <span className="pv-sales-kpi-hint">{k.hint}</span>
                </div>
              ))}
            </div>

            {r && r.campaigns.length === 0 && !loading ? (
              <div className="pv-sales-empty">
                <p>Tidak ada kampanye iklan produk dengan biaya pada periode ini.</p>
              </div>
            ) : (
              <>
                <section className="pv-sales-card pv-ae-panel" aria-label="Rekomendasi">
                  <h3 className="pv-ae-card-title">Rekomendasi</h3>
                  <p className="pv-ae-card-sub">Disusun dari performa kampanye dibanding kampanye lain di toko Anda pada periode ini.</p>
                  {recs.length ? (
                    <ul className="pv-ae-recs">
                      {recs.map((x, i) => (
                        <li key={i} className={x.tone === "info" ? "" : `is-${x.tone}`}>
                          {x.text}
                        </li>
                      ))}
                    </ul>
                  ) : (
                    <p className="pv-adcost-muted">{loading ? "Memuat…" : "Tidak ada catatan khusus."}</p>
                  )}
                </section>

                <div className="pv-ae-grid-2">
                  <section className="pv-sales-card pv-ae-panel" aria-label="Biaya per masalah">
                    <h3 className="pv-ae-card-title">Biaya per kondisi kampanye</h3>
                    <p className="pv-ae-card-sub">Klik baris untuk melihat kampanyenya di Marketing Funnel.</p>
                    <div className="pv-ae-bars">
                      {issueRows.map((g) => {
                        const info = ISSUES[g.key as keyof typeof ISSUES];
                        return (
                          <Link key={g.key} href={`/growth/adengine/funnel?issue=${g.key}`} className="pv-ae-bar-row" title={info?.hint}>
                            <span className="pv-ae-bar-label">
                              <span className={`pv-ae-badge is-${info?.tone ?? "muted"}`}>{info?.label ?? g.key}</span>
                            </span>
                            <span className="pv-ae-bar-track" aria-hidden="true">
                              <span className="pv-ae-bar-fill" style={{ width: `${g.width}%`, display: "block" }} />
                            </span>
                            <span className="pv-ae-bar-value">
                              {idrCompact.format(g.spend)} · {num.format(g.count)} kampanye
                            </span>
                          </Link>
                        );
                      })}
                    </div>
                  </section>

                  <section className="pv-sales-card pv-ae-panel" aria-label="Kategori kampanye">
                    <h3 className="pv-ae-card-title">Kategori kampanye</h3>
                    <p className="pv-ae-card-sub">
                      Batas kuartil toko: ROAS {dec.format(r?.benchmarks.roas_low ?? 0)}–{dec.format(r?.benchmarks.roas_high ?? 0)}, CVR{" "}
                      {pct(r?.benchmarks.cvr_low)}–{pct(r?.benchmarks.cvr_high)}.
                    </p>
                    <div className="pv-ae-cats">
                      {cats.map((g) => {
                        const info = CATEGORIES[g.key as keyof typeof CATEGORIES];
                        return (
                          <Link key={g.key} href={`/growth/adengine/funnel?category=${g.key}`} className="pv-ae-cat" title={info?.hint}>
                            <strong>{info?.label ?? g.key}</strong>
                            <span className="pv-ae-cat-value">{num.format(g.count)}</span>
                            <span>Biaya {idrCompact.format(g.spend)}</span>
                            <span>ROAS {g.spend > 0 ? dec.format(g.gmv / g.spend) : "—"}</span>
                          </Link>
                        );
                      })}
                    </div>
                  </section>
                </div>

                <div className="pv-ae-grid-2">
                  <PriorityList
                    title="Layak ditambah anggaran"
                    sub="Winner dengan omzet iklan terbesar."
                    rows={toScale}
                    empty="Belum ada kampanye Winner pada periode ini."
                    figure={(c) => idr.format(c.gmv)}
                    figureSub={(c) => `ROAS ${dec.format(c.roas)} · CVR ${pct(c.cvr)}`}
                  />
                  <PriorityList
                    title="Perlu dihentikan atau diturunkan bid"
                    sub="Biaya terbesar dari kampanye boros."
                    rows={toFix}
                    empty="Tidak ada kampanye boros pada periode ini."
                    figure={(c) => idr.format(c.spend)}
                    figureSub={(c) => `${ACTIONS[c.action]} · ROAS ${c.spend > 0 ? dec.format(c.roas) : "—"}`}
                  />
                </div>
              </>
            )}
          </>
        )}
      </div>
    </>
  );
}

function PriorityList({
  title,
  sub,
  rows,
  empty,
  figure,
  figureSub,
}: {
  title: string;
  sub: string;
  rows: Campaign[];
  empty: string;
  figure: (c: Campaign) => string;
  figureSub: (c: Campaign) => string;
}) {
  return (
    <section className="pv-sales-card pv-ae-panel" aria-label={title}>
      <h3 className="pv-ae-card-title">{title}</h3>
      <p className="pv-ae-card-sub">{sub}</p>
      {rows.length === 0 ? (
        <p className="pv-adcost-muted">{empty}</p>
      ) : (
        <ul className="pv-ae-list">
          {rows.map((c) => (
            <li key={c.campaign_id}>
              <CampaignCell c={c} />
              <span className="pv-ae-list-figs">
                <strong>{figure(c)}</strong>
                {figureSub(c)}
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
