"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useAuth } from "@/features/insight/auth-context";
import Topbar from "@/features/insight/components/Topbar";
import "@/features/insight/styles/sales.css";
import "@/features/insight/styles/ad-cost.css";

// Ad Cost (under PROViO Growth): Shopee Ads (Iklan Shopee) spend and performance,
// pulled from the Shopee Open API (v2.ads) every hour by the API.

type Totals = {
  spend: number;
  gmv: number;
  direct_gmv: number;
  orders: number;
  items_sold: number;
  impressions: number;
  clicks: number;
  roas: number;
  acos: number;
  ctr: number;
  cpc: number;
  cost_per_order: number;
  shop_sales: number;
  tacos: number | null;
};
type Day = { date: string; spend: number; gmv: number; orders: number; clicks: number; impressions: number; roas: number };
type Campaign = {
  campaign_id: number;
  name: string;
  ad_type: string;
  placement: string;
  status: string;
  spend: number;
  gmv: number;
  orders: number;
  clicks: number;
  impressions: number;
  roas: number;
  acos: number;
  shop_name: string;
};
type Shop = {
  channel_account_id: string;
  shop_name: string;
  balance: number | null;
  last_synced_at: string | null;
  last_error: string;
  permission_denied: boolean;
};
type Report = {
  from: string;
  to: string;
  totals: Totals;
  previous: Totals;
  daily: Day[];
  campaigns: Campaign[];
  shops: Shop[];
  campaign_spend: number;
  other_spend: number;
};
type SortKey = "spend" | "gmv" | "roas" | "acos" | "orders" | "clicks";

const idr = new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 });
const idrCompact = new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", notation: "compact", maximumFractionDigits: 1 });
const num = new Intl.NumberFormat("id-ID");
const dec = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 2 });
const dayFmt = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short" });
const dateTime = new Intl.DateTimeFormat("id-ID", {
  timeZone: "Asia/Jakarta",
  day: "numeric",
  month: "short",
  hour: "2-digit",
  minute: "2-digit",
});

const PRESETS = [
  { days: 7, label: "7 hari" },
  { days: 30, label: "30 hari" },
  { days: 90, label: "90 hari" },
];
const PAGE_SIZE = 25;

function todayWIB(): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Jakarta" }).format(new Date());
}
function shiftDays(iso: string, delta: number): string {
  const d = new Date(`${iso}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + delta);
  return d.toISOString().slice(0, 10);
}
function parseDay(iso: string) {
  return new Date(`${iso}T00:00:00Z`);
}
function delta(cur: number, prev: number): number | null {
  if (!prev) return null;
  return ((cur - prev) / prev) * 100;
}
function placementLabel(p: string): string {
  const m: Record<string, string> = { search: "Pencarian", discovery: "Rekomendasi", all: "Semua", targeting: "Targeting" };
  return m[p] ?? (p || "—");
}

async function readError(res: Response, fallback: string) {
  try {
    const body = await res.json();
    return typeof body?.error === "string" ? body.error : fallback;
  } catch {
    return fallback;
  }
}

function SpendChart({ days }: { days: Day[] }) {
  const [hover, setHover] = useState<number | null>(null);
  const max = Math.max(1, ...days.map((d) => d.spend));
  const W = 900;
  const H = 220;
  const padL = 56;
  const padB = 22;
  const plotW = W - padL - 8;
  const plotH = H - padB - 8;
  const slot = plotW / Math.max(1, days.length);
  const barW = Math.max(2, Math.min(28, slot - 2));
  const ticks = [0, 0.5, 1].map((f) => f * max);
  const labelEvery = Math.max(1, Math.ceil(days.length / 10));
  const h = hover !== null ? days[hover] : null;

  return (
    <div className="pv-adcost-chart" onMouseLeave={() => setHover(null)}>
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label="Biaya iklan per hari" preserveAspectRatio="none">
        {ticks.map((t) => {
          const y = 8 + plotH - (t / max) * plotH;
          return (
            <g key={t}>
              <line x1={padL} x2={W - 8} y1={y} y2={y} className="pv-adcost-grid" />
              <text x={padL - 8} y={y + 4} textAnchor="end" className="pv-adcost-axis">
                {idrCompact.format(t)}
              </text>
            </g>
          );
        })}
        {days.map((d, i) => {
          const bh = (d.spend / max) * plotH;
          const x = padL + i * slot + (slot - barW) / 2;
          const y = 8 + plotH - bh;
          const r = Math.min(4, barW / 2, bh);
          return (
            <g key={d.date} onMouseEnter={() => setHover(i)}>
              <rect x={padL + i * slot} y={8} width={slot} height={plotH} fill="transparent" />
              {bh > 0 && (
                <path
                  d={`M${x},${8 + plotH} V${y + r} Q${x},${y} ${x + r},${y} H${x + barW - r} Q${x + barW},${y} ${x + barW},${y + r} V${8 + plotH} Z`}
                  className={`pv-adcost-bar ${hover === i ? "is-hover" : ""}`}
                />
              )}
              {i % labelEvery === 0 && (
                <text x={padL + i * slot + slot / 2} y={H - 6} textAnchor="middle" className="pv-adcost-axis">
                  {dayFmt.format(parseDay(d.date))}
                </text>
              )}
            </g>
          );
        })}
      </svg>
      {h && hover !== null && (
        <div
          className="pv-adcost-tip"
          style={{ left: `${((padL + hover * slot + slot / 2) / W) * 100}%` }}
          role="status"
        >
          <strong>{dayFmt.format(parseDay(h.date))}</strong>
          <span>Biaya {idr.format(h.spend)}</span>
          <span>Omzet iklan {idr.format(h.gmv)}</span>
          <span>
            ROAS {h.spend > 0 ? dec.format(h.roas) : "—"} · {num.format(h.orders)} pesanan
          </span>
          <span>
            {num.format(h.clicks)} klik · {num.format(h.impressions)} tayangan
          </span>
        </div>
      )}
    </div>
  );
}

export default function AdCostPage() {
  const { authFetch } = useAuth();
  const [preset, setPreset] = useState<number | null>(30);
  const [to, setTo] = useState(() => todayWIB());
  const [from, setFrom] = useState(() => shiftDays(todayWIB(), -29));
  const [report, setReport] = useState<Report | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [syncing, setSyncing] = useState(false);
  const [notice, setNotice] = useState<{ type: "success" | "error"; text: string } | null>(null);
  const [search, setSearch] = useState("");
  const [sort, setSort] = useState<{ key: SortKey; desc: boolean }>({ key: "spend", desc: true });
  const [page, setPage] = useState(1);
  const requestId = useRef(0);

  function applyPreset(days: number) {
    const t = todayWIB();
    setPreset(days);
    setTo(t);
    setFrom(shiftDays(t, -(days - 1)));
  }

  const load = useCallback(async () => {
    const id = ++requestId.current;
    setLoading(true);
    setError(null);
    try {
      const res = await authFetch(`/api/v1/insight/ad-cost?from=${from}&to=${to}`);
      if (!res.ok) throw new Error(await readError(res, "Gagal memuat data biaya iklan"));
      const body: Report = await res.json();
      if (id === requestId.current) setReport(body);
    } catch (err) {
      if (id === requestId.current) setError(err instanceof Error ? err.message : "Gagal memuat data biaya iklan");
    } finally {
      if (id === requestId.current) setLoading(false);
    }
  }, [authFetch, from, to]);

  useEffect(() => {
    load();
  }, [load]);
  useEffect(() => setPage(1), [search, sort, from, to]);

  async function syncNow() {
    setSyncing(true);
    setNotice(null);
    const span = Math.round((parseDay(to).getTime() - parseDay(from).getTime()) / 86_400_000) + 1;
    const days = Math.min(180, Math.max(14, span + (parseDay(todayWIB()).getTime() - parseDay(to).getTime()) / 86_400_000));
    try {
      const res = await authFetch("/api/v1/insight/ad-cost/sync", { method: "POST", body: JSON.stringify({ days: Math.round(days) }) });
      if (!res.ok) throw new Error(await readError(res, "Gagal menarik data iklan dari Shopee"));
      const body = await res.json();
      const denied = (body.shops ?? []).filter((s: { permission_denied: boolean }) => s.permission_denied).length;
      setNotice(
        denied > 0
          ? { type: "error", text: `${denied} toko belum memberi izin Ads API ke aplikasi. Hubungkan ulang toko Shopee dengan izin iklan.` }
          : { type: "success", text: `Data iklan Shopee ${body.from} s.d. ${body.to} diperbarui (${num.format(body.campaigns)} kampanye).` },
      );
      await load();
    } catch (err) {
      setNotice({ type: "error", text: err instanceof Error ? err.message : "Gagal menarik data iklan dari Shopee" });
    } finally {
      setSyncing(false);
    }
  }

  const t = report?.totals;
  const p = report?.previous;

  const campaigns = useMemo(() => {
    const q = search.trim().toLowerCase();
    const list = (report?.campaigns ?? []).filter(
      (c) => !q || c.name.toLowerCase().includes(q) || String(c.campaign_id).includes(q),
    );
    const dir = sort.desc ? -1 : 1;
    return [...list].sort((a, b) => (a[sort.key] - b[sort.key]) * dir);
  }, [report, search, sort]);
  const pages = Math.max(1, Math.ceil(campaigns.length / PAGE_SIZE));
  const visible = campaigns.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE);

  function sortBy(key: SortKey) {
    setSort((s) => (s.key === key ? { key, desc: !s.desc } : { key, desc: key !== "acos" }));
  }
  function SortTh({ k, label }: { k: SortKey; label: string }) {
    const active = sort.key === k;
    return (
      <th className="is-num">
        <button type="button" className={`pv-adcost-sort ${active ? "is-active" : ""}`} onClick={() => sortBy(k)}>
          {label}
          {active ? (sort.desc ? " ↓" : " ↑") : ""}
        </button>
      </th>
    );
  }

  const kpis = t
    ? [
        { label: "Biaya Iklan", value: idr.format(t.spend), change: delta(t.spend, p?.spend ?? 0), goodWhenUp: false },
        { label: "Omzet dari Iklan", value: idr.format(t.gmv), change: delta(t.gmv, p?.gmv ?? 0), goodWhenUp: true },
        { label: "ROAS", value: t.spend > 0 ? dec.format(t.roas) : "—", hint: "Omzet iklan ÷ biaya", change: delta(t.roas, p?.roas ?? 0), goodWhenUp: true },
        { label: "ACOS", value: t.gmv > 0 ? `${dec.format(t.acos)}%` : "—", hint: "Biaya ÷ omzet iklan", change: delta(t.acos, p?.acos ?? 0), goodWhenUp: false },
        {
          label: "TACoS",
          value: t.tacos !== null ? `${dec.format(t.tacos)}%` : "—",
          hint: `Biaya ÷ penjualan Shopee selesai (${idrCompact.format(t.shop_sales)})`,
          change: null,
          goodWhenUp: false,
        },
        {
          label: "Pesanan dari Iklan",
          value: num.format(t.orders),
          hint: t.orders > 0 ? `${idr.format(t.cost_per_order)} per pesanan` : undefined,
          change: delta(t.orders, p?.orders ?? 0),
          goodWhenUp: true,
        },
        { label: "Klik", value: num.format(t.clicks), hint: t.clicks > 0 ? `CPC ${idr.format(t.cpc)}` : undefined, change: delta(t.clicks, p?.clicks ?? 0), goodWhenUp: true },
        { label: "Tayangan", value: num.format(t.impressions), hint: `CTR ${dec.format(t.ctr)}%`, change: delta(t.impressions, p?.impressions ?? 0), goodWhenUp: true },
      ]
    : [];

  const shop = report?.shops[0];
  const totalSpend = t?.spend ?? 0;

  return (
    <>
      <Topbar title="Ad Cost">
        <button type="button" className="pv-topbar-btn pv-topbar-btn--primary" onClick={syncNow} disabled={syncing}>
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" className={syncing ? "pv-spin" : undefined}>
            <path d="M21 12a9 9 0 1 1-3-6.7L21 8" />
            <path d="M21 3v5h-5" />
          </svg>
          {syncing ? "Menarik data…" : "Tarik dari Shopee"}
        </button>
      </Topbar>

      <div className="db-content pv-sales pv-adcost">
        <div className={`pv-sales-sync ${shop?.permission_denied || shop?.last_error ? "is-pending" : ""}`}>
          <span className="pv-sales-sync-dot" aria-hidden="true" />
          <div className="pv-sales-sync-text">
            <strong>
              {!report
                ? "Memuat status…"
                : report.shops.length === 0
                  ? "Belum ada data iklan: tarik dari Shopee atau tunggu sinkronisasi otomatis"
                  : shop?.permission_denied
                    ? `${shop.shop_name}: aplikasi belum diberi izin Ads API`
                    : report.shops
                        .map((s) => `${s.shop_name}${s.balance !== null ? ` · saldo iklan ${idr.format(s.balance)}` : ""}`)
                        .join(" · ")}
            </strong>
            <span>
              Sumber: Shopee Open API (Iklan Shopee) · otomatis setiap jam untuk 14 hari terakhir
              {shop?.last_synced_at ? ` · terakhir ${dateTime.format(new Date(shop.last_synced_at))}` : ""}
            </span>
            {shop?.last_error && !shop.permission_denied && <span className="pv-sales-sync-error">{shop.last_error}</span>}
          </div>
        </div>

        {notice && (
          <div className={`pv-sales-notice is-${notice.type}`} role="status">
            {notice.text}
          </div>
        )}

        <div className="pv-sales-filters pv-adcost-period">
          <div className="pv-adcost-presets" role="group" aria-label="Periode">
            {PRESETS.map((pr) => (
              <button
                key={pr.days}
                type="button"
                className={`pv-adcost-chip ${preset === pr.days ? "is-active" : ""}`}
                onClick={() => applyPreset(pr.days)}
              >
                {pr.label}
              </button>
            ))}
          </div>
          <label className="pv-sales-date">
            <span>Dari</span>
            <input type="date" value={from} max={to} onChange={(e) => { setFrom(e.target.value); setPreset(null); }} />
          </label>
          <label className="pv-sales-date">
            <span>Sampai</span>
            <input type="date" value={to} min={from} max={todayWIB()} onChange={(e) => { setTo(e.target.value); setPreset(null); }} />
          </label>
          <span className="pv-adcost-compare">Perubahan dibanding periode sebelumnya dengan panjang yang sama</span>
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
            <div className={`pv-sales-kpis pv-adcost-kpis ${loading ? "is-loading" : ""}`}>
              {kpis.map((k) => (
                <div key={k.label} className="pv-sales-kpi">
                  <span className="pv-sales-kpi-label">{k.label}</span>
                  <span className="pv-sales-kpi-value">{k.value}</span>
                  {k.change !== null && k.change !== undefined && Number.isFinite(k.change) && (
                    <span className={`pv-adcost-delta ${(k.change >= 0) === k.goodWhenUp ? "is-good" : "is-bad"}`}>
                      {k.change >= 0 ? "▲" : "▼"} {dec.format(Math.abs(k.change))}%
                    </span>
                  )}
                  {k.hint && <span className="pv-sales-kpi-hint">{k.hint}</span>}
                </div>
              ))}
            </div>

            <section className="pv-sales-card pv-adcost-panel" aria-label="Biaya iklan per hari">
              <div className="pv-adcost-head">
                <h3>Biaya iklan per hari</h3>
                {report && totalSpend > 0 && (
                  <span className="pv-adcost-split">
                    Iklan produk {idr.format(report.campaign_spend)} ({dec.format((report.campaign_spend / totalSpend) * 100)}%)
                    {report.other_spend > 0 && ` · iklan lainnya (mis. iklan toko) ${idr.format(report.other_spend)}`}
                  </span>
                )}
              </div>
              {report && report.daily.some((d) => d.spend > 0) ? (
                <SpendChart days={report.daily} />
              ) : (
                <p className="pv-adcost-muted">{loading ? "Memuat…" : "Tidak ada biaya iklan pada periode ini."}</p>
              )}
            </section>

            <section className="pv-sales-card" aria-label="Kampanye iklan">
              <div className="pv-sales-filters">
                <label className="pv-sales-search">
                  <span className="pv-sr-only">Cari kampanye</span>
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
                    <circle cx="11" cy="11" r="7" />
                    <path d="m21 21-4.3-4.3" />
                  </svg>
                  <input type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Cari nama atau ID kampanye" />
                </label>
                <span className="pv-adcost-muted">{num.format(campaigns.length)} kampanye dengan biaya atau omzet</span>
              </div>
              <div className={`pv-sales-table-wrap ${loading ? "is-loading" : ""}`}>
                <table className="pv-sales-table">
                  <thead>
                    <tr>
                      <th>Kampanye</th>
                      <th>Jenis</th>
                      <SortTh k="spend" label="Biaya" />
                      <th className="is-num">Porsi</th>
                      <SortTh k="gmv" label="Omzet" />
                      <SortTh k="roas" label="ROAS" />
                      <SortTh k="acos" label="ACOS" />
                      <SortTh k="orders" label="Pesanan" />
                      <SortTh k="clicks" label="Klik" />
                    </tr>
                  </thead>
                  <tbody>
                    {visible.length === 0 ? (
                      <tr>
                        <td colSpan={9} className="pv-adcost-muted" style={{ textAlign: "center", padding: "24px" }}>
                          {loading ? "Memuat…" : "Tidak ada kampanye."}
                        </td>
                      </tr>
                    ) : (
                      visible.map((c) => (
                        <tr key={c.campaign_id}>
                          <td>
                            <div className="pv-adcost-name" title={c.name}>
                              {c.name || `Kampanye ${c.campaign_id}`}
                            </div>
                            <div className="pv-adcost-sub">
                              #{c.campaign_id}
                              {c.status ? ` · ${c.status}` : ""}
                            </div>
                          </td>
                          <td>
                            <span className="pv-adcost-tag">{c.ad_type === "auto" ? "Otomatis" : c.ad_type === "manual" ? "Manual" : c.ad_type || "—"}</span>
                            <div className="pv-adcost-sub">{placementLabel(c.placement)}</div>
                          </td>
                          <td className="is-num">{idr.format(c.spend)}</td>
                          <td className="is-num">{totalSpend > 0 ? `${dec.format((c.spend / totalSpend) * 100)}%` : "—"}</td>
                          <td className="is-num">{idr.format(c.gmv)}</td>
                          <td className={`is-num ${c.spend > 0 && c.roas < 1 ? "pv-adcost-bad" : c.spend > 0 && c.roas < 3 ? "pv-adcost-warn" : ""}`}>
                            {c.spend > 0 ? dec.format(c.roas) : "—"}
                          </td>
                          <td className="is-num">{c.gmv > 0 ? `${dec.format(c.acos)}%` : "—"}</td>
                          <td className="is-num">{num.format(c.orders)}</td>
                          <td className="is-num">{num.format(c.clicks)}</td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </div>
              {pages > 1 && (
                <div className="pv-adcost-pager">
                  <button type="button" className="pv-topbar-btn" disabled={page <= 1} onClick={() => setPage(page - 1)}>
                    Sebelumnya
                  </button>
                  <span>
                    {page} / {pages}
                  </span>
                  <button type="button" className="pv-topbar-btn" disabled={page >= pages} onClick={() => setPage(page + 1)}>
                    Berikutnya
                  </button>
                </div>
              )}
              <p className="pv-adcost-muted pv-adcost-legend">
                ROAS di bawah 1 (merah) berarti biaya iklan lebih besar dari omzetnya; di bawah 3 (kuning) perlu ditinjau.
              </p>
            </section>
          </>
        )}
      </div>
    </>
  );
}
