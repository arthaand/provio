"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import Link from "next/link";
import { useAuth } from "@/features/insight/auth-context";
import { escapeCsvCell } from "@/lib/utils/csv-sanitize";

// Shared pieces of the AdEngine pages (Overview, Marketing Funnel, Cost per
// Sale). All read GET /api/v1/insight/adengine/report: Shopee product ad
// campaigns synced from the Shopee Ads Open API (Ad Cost) joined with the
// SENTRIX product, its sales and its margin after HPP.

export type Totals = {
  spend: number;
  gmv: number;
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

export type Campaign = {
  campaign_id: number;
  name: string;
  status: string;
  ad_type: string;
  placement: string;
  item_id: number;
  product_id: string;
  product_sku: string;
  product_name: string;
  image_url: string;
  impressions: number;
  clicks: number;
  orders: number;
  items_sold: number;
  spend: number;
  gmv: number;
  ctr: number;
  cvr: number;
  roas: number;
  acos: number;
  cpc: number;
  cost_per_order: number;
  cost_per_sale: number;
  product_sales: number;
  product_units: number;
  ad_share: number | null;
  margin_pct: number | null;
  break_even_roas: number | null;
  max_cost_per_sale: number | null;
  profit_after_ads: number | null;
  score: number;
  rank: number;
  issue: IssueKey;
  severity: "HIGH" | "MEDIUM" | "LOW";
  category: CategoryKey;
  action: ActionKey;
};

export type Group = { key: string; count: number; spend: number; gmv: number };

export type Report = {
  from: string;
  to: string;
  totals: Totals;
  previous: Totals;
  campaign_spend: number;
  other_spend: number;
  benchmarks: { ctr_low: number; ctr_high: number; cvr_low: number; cvr_high: number; roas_low: number; roas_high: number; sample: number };
  issues: Group[];
  categories: Group[];
  wasted_spend: number;
  profit_after_ads: number;
  margin_known: number;
  margin_known_spend: number;
  campaigns: Campaign[];
  shops: { shop_name: string; balance: number | null; last_synced_at: string | null; last_error: string; permission_denied: boolean }[];
};

export type IssueKey = "NO_CLICK" | "NO_CONVERSION" | "UNPROFITABLE" | "LOW_ROAS" | "LOW_CTR" | "LOW_CVR" | "LOW_DATA" | "HEALTHY";
export type CategoryKey = "WINNER" | "HIDDEN_GEM" | "CLICK_TRAP" | "WASTE" | "AVERAGE" | "LOW_DATA";
export type ActionKey = "SCALE" | "STOP" | "FIX_CREATIVE" | "IMPROVE_PRODUCT" | "LOWER_BID" | "OPTIMIZE" | "MONITOR";

export const ISSUES: Record<IssueKey, { label: string; hint: string; tone: "bad" | "warn" | "good" | "muted" }> = {
  NO_CONVERSION: { label: "Tanpa konversi", hint: "Banyak klik tetapi belum ada pesanan.", tone: "bad" },
  UNPROFITABLE: { label: "Rugi setelah HPP", hint: "ROAS di bawah titik impas dari margin produk.", tone: "bad" },
  NO_CLICK: { label: "Tanpa klik", hint: "Tayangan banyak tetapi tidak ada klik.", tone: "bad" },
  LOW_ROAS: { label: "ROAS rendah", hint: "ROAS di kuartil bawah kampanye toko.", tone: "warn" },
  LOW_CTR: { label: "CTR rendah", hint: "Persentase klik di kuartil bawah: gambar/judul kurang menarik.", tone: "warn" },
  LOW_CVR: { label: "CVR rendah", hint: "Klik jarang jadi pesanan: cek harga, ulasan, deskripsi.", tone: "warn" },
  LOW_DATA: { label: "Data belum cukup", hint: "Tayangan dan klik masih terlalu sedikit untuk dinilai.", tone: "muted" },
  HEALTHY: { label: "Sehat", hint: "Tidak ada masalah menonjol.", tone: "good" },
};

export const CATEGORIES: Record<CategoryKey, { label: string; hint: string }> = {
  WINNER: { label: "Winner", hint: "ROAS dan CVR di kuartil atas: layak ditambah anggaran." },
  HIDDEN_GEM: { label: "Hidden Gem", hint: "CTR rendah tetapi yang klik banyak membeli: perbaiki gambar/judul." },
  CLICK_TRAP: { label: "Click Trap", hint: "Banyak klik tetapi jarang membeli." },
  WASTE: { label: "Boros", hint: "Biaya tidak sebanding hasil: hentikan atau turunkan bid." },
  AVERAGE: { label: "Rata-rata", hint: "Performa di tengah-tengah kampanye toko." },
  LOW_DATA: { label: "Data belum cukup", hint: "Belum cukup tayangan/klik untuk dinilai." },
};

export const ACTIONS: Record<ActionKey, string> = {
  SCALE: "Naikkan anggaran",
  STOP: "Hentikan iklan",
  LOWER_BID: "Turunkan bid",
  FIX_CREATIVE: "Perbaiki gambar & judul",
  IMPROVE_PRODUCT: "Perbaiki harga/halaman produk",
  OPTIMIZE: "Optimasi kata kunci",
  MONITOR: "Pantau dulu",
};

export const ORDERED_ISSUES: IssueKey[] = ["NO_CONVERSION", "UNPROFITABLE", "NO_CLICK", "LOW_ROAS", "LOW_CTR", "LOW_CVR", "LOW_DATA", "HEALTHY"];
export const ORDERED_CATEGORIES: CategoryKey[] = ["WINNER", "HIDDEN_GEM", "AVERAGE", "CLICK_TRAP", "WASTE", "LOW_DATA"];

export const idr = new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 });
export const idrCompact = new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", notation: "compact", maximumFractionDigits: 1 });
export const num = new Intl.NumberFormat("id-ID");
export const dec = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 2 });
const dateTime = new Intl.DateTimeFormat("id-ID", { timeZone: "Asia/Jakarta", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

export function pct(v: number | null | undefined, digits = 2) {
  if (v === null || v === undefined || !Number.isFinite(v)) return "—";
  return `${new Intl.NumberFormat("id-ID", { maximumFractionDigits: digits }).format(v)}%`;
}
export function ratioText(v: number | null | undefined) {
  return v === null || v === undefined || !Number.isFinite(v) || v === 0 ? "—" : dec.format(v);
}
export function delta(cur: number, prev: number): number | null {
  if (!prev) return null;
  const d = ((cur - prev) / prev) * 100;
  return Number.isFinite(d) ? d : null;
}

function todayWIB(): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Jakarta" }).format(new Date());
}
function shiftDays(iso: string, d: number): string {
  const t = new Date(`${iso}T00:00:00Z`);
  t.setUTCDate(t.getUTCDate() + d);
  return t.toISOString().slice(0, 10);
}

const PRESETS = [7, 30, 90];
const PERIOD_KEY = "provio_adengine_period";

/** Period (shared by the AdEngine pages through sessionStorage) and the report. */
export function useAdEngineReport() {
  const { authFetch } = useAuth();
  const [period, setPeriod] = useState<{ from: string; to: string; preset: number | null }>(() => {
    const t = todayWIB();
    return { from: shiftDays(t, -29), to: t, preset: 30 };
  });
  const [report, setReport] = useState<Report | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const reqId = useRef(0);

  useEffect(() => {
    try {
      const saved = JSON.parse(sessionStorage.getItem(PERIOD_KEY) ?? "null");
      if (saved?.preset) {
        // A preset follows today, not the day it was picked.
        const t = todayWIB();
        setPeriod({ from: shiftDays(t, -(saved.preset - 1)), to: t, preset: saved.preset });
      } else if (saved?.from && saved?.to) setPeriod({ from: saved.from, to: saved.to, preset: null });
    } catch {
      /* storage unavailable */
    }
  }, []);

  const update = (p: { from: string; to: string; preset: number | null }) => {
    setPeriod(p);
    try {
      sessionStorage.setItem(PERIOD_KEY, JSON.stringify(p));
    } catch {
      /* storage unavailable */
    }
  };
  function applyPreset(days: number) {
    const t = todayWIB();
    update({ from: shiftDays(t, -(days - 1)), to: t, preset: days });
  }

  const load = useCallback(async () => {
    const id = ++reqId.current;
    setLoading(true);
    setError(null);
    try {
      const res = await authFetch(`/api/v1/insight/adengine/report?from=${period.from}&to=${period.to}`);
      if (!res.ok) {
        let msg = "Gagal memuat analisis AdEngine";
        try {
          const b = await res.json();
          if (typeof b?.error === "string") msg = b.error;
        } catch {
          /* not JSON */
        }
        throw new Error(msg);
      }
      const body: Report = await res.json();
      if (id === reqId.current) setReport(body);
    } catch (err) {
      if (id === reqId.current) setError(err instanceof Error ? err.message : "Gagal memuat analisis AdEngine");
    } finally {
      if (id === reqId.current) setLoading(false);
    }
  }, [authFetch, period.from, period.to]);

  useEffect(() => {
    load();
  }, [load]);

  return {
    report,
    loading,
    error,
    reload: load,
    period,
    applyPreset,
    setFrom: (from: string) => update({ ...period, from, preset: null }),
    setTo: (to: string) => update({ ...period, to, preset: null }),
  };
}

/** Period presets and dates, plus the data source line. */
export function PeriodBar({ state }: { state: ReturnType<typeof useAdEngineReport> }) {
  const { period, applyPreset, setFrom, setTo, report } = state;
  const shop = report?.shops[0];
  return (
    <>
      <div className={`pv-sales-sync ${!report || report.shops.length === 0 || shop?.permission_denied || shop?.last_error ? "is-pending" : ""}`}>
        <span className="pv-sales-sync-dot" aria-hidden="true" />
        <div className="pv-sales-sync-text">
          <strong>
            {!report
              ? "Memuat…"
              : report.shops.length === 0
                ? "Belum ada data iklan Shopee"
                : shop?.permission_denied
                  ? `${shop.shop_name}: aplikasi belum diberi izin Ads API`
                  : `Sumber: Iklan Shopee ${report.shops.map((s) => s.shop_name).join(", ")} (Shopee Open API)`}
          </strong>
          <span>
            Digabung dengan produk, penjualan, dan HPP di SENTRIX
            {shop?.last_synced_at ? ` · data iklan diperbarui ${dateTime.format(new Date(shop.last_synced_at))}` : ""} ·{" "}
            <Link href="/growth/ad-cost" className="pv-sales-link">
              Ad Cost
            </Link>
          </span>
        </div>
      </div>
      <div className="pv-sales-filters pv-adcost-period">
        <div className="pv-adcost-presets" role="group" aria-label="Periode">
          {PRESETS.map((d) => (
            <button key={d} type="button" className={`pv-adcost-chip ${period.preset === d ? "is-active" : ""}`} onClick={() => applyPreset(d)}>
              {d} hari
            </button>
          ))}
        </div>
        <label className="pv-sales-date">
          <span>Dari</span>
          <input type="date" value={period.from} max={period.to} onChange={(e) => e.target.value && setFrom(e.target.value)} />
        </label>
        <label className="pv-sales-date">
          <span>Sampai</span>
          <input type="date" value={period.to} min={period.from} max={todayWIB()} onChange={(e) => e.target.value && setTo(e.target.value)} />
        </label>
      </div>
    </>
  );
}

export function ErrorBox({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div className="pv-sales-empty is-error">
      <p>{message}</p>
      <button type="button" className="pv-topbar-btn" onClick={onRetry}>
        Coba lagi
      </button>
    </div>
  );
}

/** Campaign cell: product image, name and SKU / campaign id. */
export function CampaignCell({ c }: { c: Campaign }) {
  const name = c.product_name || c.name || `Kampanye ${c.campaign_id}`;
  return (
    <div className="pv-ae-camp">
      {c.image_url ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img src={c.image_url} alt="" loading="lazy" className="pv-ae-thumb" />
      ) : (
        <span className="pv-ae-thumb" aria-hidden="true" />
      )}
      <div className="pv-ae-camp-text">
        <div className="pv-adcost-name" title={c.name || name}>
          {name}
        </div>
        <div className="pv-adcost-sub">
          {c.product_sku ? `${c.product_sku} · ` : ""}#{c.campaign_id}
          {c.status ? ` · ${c.status}` : ""}
        </div>
      </div>
    </div>
  );
}

export function IssueBadge({ issue }: { issue: IssueKey }) {
  const i = ISSUES[issue] ?? ISSUES.HEALTHY;
  return (
    <span className={`pv-ae-badge is-${i.tone}`} title={i.hint}>
      {i.label}
    </span>
  );
}

export function useSort<K extends string>(initial: K, desc = true) {
  const [sort, setSort] = useState<{ key: K; desc: boolean }>({ key: initial, desc });
  const toggle = (key: K, ascFirst = false) => setSort((s) => (s.key === key ? { key, desc: !s.desc } : { key, desc: !ascFirst }));
  return { sort, toggle };
}

export function SortTh<K extends string>({
  k,
  label,
  sort,
  onSort,
  ascFirst,
  title,
}: {
  k: K;
  label: string;
  sort: { key: K; desc: boolean };
  onSort: (k: K, ascFirst?: boolean) => void;
  ascFirst?: boolean;
  title?: string;
}) {
  const active = sort.key === k;
  return (
    <th className="is-num" title={title} aria-sort={active ? (sort.desc ? "descending" : "ascending") : undefined}>
      <button type="button" className={`pv-adcost-sort ${active ? "is-active" : ""}`} onClick={() => onSort(k, ascFirst)}>
        {label}
        {active ? (sort.desc ? " ↓" : " ↑") : ""}
      </button>
    </th>
  );
}

/** Nullable numbers sort last whatever the direction. */
export function compareBy<T>(get: (row: T) => number | string | null, desc: boolean) {
  return (a: T, b: T) => {
    const x = get(a);
    const y = get(b);
    if (x === null && y === null) return 0;
    if (x === null) return 1;
    if (y === null) return -1;
    const r = typeof x === "string" ? x.localeCompare(String(y), "id") : x - (y as number);
    return desc ? -r : r;
  };
}

export function Pager({ page, pages, setPage }: { page: number; pages: number; setPage: (p: number) => void }) {
  if (pages <= 1) return null;
  return (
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
  );
}

/** Downloads rows as a CSV file (semicolon separated for Indonesian Excel). */
export function downloadCSV(filename: string, header: string[], rows: (string | number | null)[][]) {
  const cell = (v: string | number | null) => {
    if (v === null || v === undefined) return "";
    if (typeof v === "number") {
      const formatted = String(Math.round(v * 100) / 100).replace(".", ",");
      return /[";\n]/.test(formatted) ? `"${formatted.replace(/"/g, '""')}"` : formatted;
    }
    return escapeCsvCell(v, ";");
  };
  const csv = "﻿" + [header, ...rows].map((r) => r.map(cell).join(";")).join("\n");
  const url = URL.createObjectURL(new Blob([csv], { type: "text/csv;charset=utf-8" }));
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

/** Reads ?key= from the address bar (client only; avoids a Suspense boundary). */
export function useQueryParam(key: string): [string, (v: string) => void] {
  const [value, setValue] = useState("");
  useEffect(() => {
    setValue(new URLSearchParams(window.location.search).get(key) ?? "");
  }, [key]);
  const set = (v: string) => {
    setValue(v);
    const url = new URL(window.location.href);
    if (v) url.searchParams.set(key, v);
    else url.searchParams.delete(key);
    window.history.replaceState(null, "", url.toString());
  };
  return [value, set];
}
