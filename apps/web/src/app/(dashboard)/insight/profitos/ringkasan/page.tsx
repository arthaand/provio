"use client";

import Link from "next/link";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useAuth } from "@/features/insight/auth-context";
import Topbar from "@/features/insight/components/Topbar";
import { DateRangeSelect, dateRangeBounds } from "@/components/enterprise/date-range-filter";
import "@/features/insight/styles/sales.css";
import "@/features/insight/styles/ad-cost.css";
import "@/features/insight/styles/adengine.css";
import "@/features/insight/styles/profitos.css";
import "@/features/insight/styles/executive.css";
import { useResponsiveDateRange } from "@/features/dashboard/use-responsive-date-range";

// Executive Report: one page over the PROViO Insight modules for a period.
// Money comes from the ProfitOS overview calculated like PROViO Finance
// (/api/v1/finance/profit-overview; same period and order basis as ProfitOS,
// the ProfitOS estimate without Finance access), ads from AdEngine (Shopee Ads API), operations from OpsCore and
// risks from RiskGuard.

type Summary = {
  from: string;
  to: string;
  days: number;
  revenue: number;
  orders: number;
  units: number;
  products: number;
  total_cost: number;
  profit: number;
  margin_pct: number;
  aov: number;
  ad_spend: number;
  roas: number;
  break_even_roas: number;
  tacos: number;
  cogs: number;
  products_estimated: number;
  revenue_estimated_pct: number;
};
type Overview = {
  current: Summary;
  previous: Summary | null;
  pareto: { top80: number; products: number; loss_products: number; loss_amount: number };
  data_from: string;
  products: { product_name: string; sku: string; revenue: number; profit: number; total_qty: number; cogs_estimated: boolean }[];
};
type AdCampaign = {
  campaign_id: number;
  name: string;
  product_name: string;
  status: string;
  issue: string;
  action: string;
  category: string;
  impressions: number;
  clicks: number;
  orders: number;
  spend: number;
  gmv: number;
  roas: number;
  break_even_roas: number | null;
};
type AdReport = {
  totals: { spend: number; gmv: number; roas: number; orders: number };
  categories: { key: string; count: number; spend: number }[];
  wasted_spend: number;
  benchmarks: { roas_low: number; roas_high: number };
  campaigns: AdCampaign[];
};
type OpsSummary = { avg_processing_time: number; avg_shipping_time: number; total_sla_high_risk: number; total_return_high_risk: number };
type RevenueDrop = { risk_level: string; nama_produk: string; nama_variasi: string; total_revenue: number; decline_pct: number };
type SlaRisk = { sku_induk: string; nama_produk: string; total_order: number; late_orders: number; late_rate: number; sla_status: string };
type ReturnRisk = { refund_value?: number; refund_rate_pct?: number };

type Basis = "active" | "completed";
type Tone = "bad" | "warn" | "good";
type FindingItem = { label: string; sub?: string; value: string; tone?: "bad" | "warn" };
type Finding = {
  tone: Tone;
  title: string;
  /** Why it matters (one line). */
  detail: string;
  /** What to do. */
  steps?: string;
  /** Rows that make up the finding, most important first. */
  items?: FindingItem[];
  /** Note under the rows, e.g. what needs no action. */
  note?: string;
  href: string;
  action: string;
};

/** Shopee campaign status: paused, ended or closed campaigns need no action. */
const isRunning = (status: string) => !/^(paused|ended|closed|deleted)$/i.test(status);
const campaignName = (c: AdCampaign) => c.product_name || c.name || `Kampanye ${c.campaign_id}`;

const idr = new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 });
const num = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 0 });
const dec = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 2 });
const pct = (v: number, d = 1) => `${new Intl.NumberFormat("id-ID", { maximumFractionDigits: d }).format(v)}%`;
const dayFmt = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", year: "numeric" });
const parseDay = (iso: string) => new Date(`${iso}T00:00:00`);
/** Hours as "5,3 jam", or days from two days on ("4,8 hari"). */
const duration = (hours: number) => (hours >= 48 ? `${dec.format(hours / 24)} hari` : `${dec.format(hours)} jam`);

// Shared with ProfitOS Overview so both pages show the same period.
const RANGE_KEY = "provio_profitos_range";
const BASIS_KEY = "provio_profitos_basis";

function change(cur: number, prev: number | undefined): number | null {
  if (prev === undefined || prev === 0) return null;
  const v = ((cur - prev) / Math.abs(prev)) * 100;
  return Number.isFinite(v) ? v : null;
}

function Delta({ value, goodUp }: { value: number | null; goodUp: boolean }) {
  if (value === null) return null;
  return (
    <span className={`pv-adcost-delta ${(value >= 0) === goodUp ? "is-good" : "is-bad"}`}>
      {value >= 0 ? "▲" : "▼"} {new Intl.NumberFormat("id-ID", { maximumFractionDigits: Math.abs(value) >= 100 ? 0 : 1 }).format(Math.abs(value))}%
    </span>
  );
}

async function getJSON<T>(authFetch: (u: string) => Promise<Response>, url: string): Promise<T | null> {
  try {
    const r = await authFetch(url);
    return r.ok ? ((await r.json()) as T) : null;
  } catch {
    return null;
  }
}

export default function ExecutiveReportPage() {
  const { authFetch } = useAuth();
  const [range, setRange] = useResponsiveDateRange("LAST_30_DAYS");
  const [basis, setBasis] = useState<Basis>("active");
  const [ov, setOv] = useState<Overview | null>(null);
  const [finance, setFinance] = useState(true);
  const [ads, setAds] = useState<AdReport | null>(null);
  const [ops, setOps] = useState<OpsSummary | null>(null);
  const [sla, setSla] = useState<SlaRisk[]>([]);
  const [drops, setDrops] = useState<RevenueDrop[] | null>(null);
  const [returns, setReturns] = useState<ReturnRisk[] | null>(null);
  const [loading, setLoading] = useState(true);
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
    const { from, to } = dateRangeBounds(range);
    const qs = new URLSearchParams();
    if (from) qs.set("from", from);
    if (to) qs.set("to", to);
    const adQs = new URLSearchParams(qs);
    qs.set("basis", basis);
    // Finance first; without Finance access, the ProfitOS estimate.
    const money = async (): Promise<[Overview | null, boolean]> => {
      const f = await getJSON<Overview>(authFetch, `/api/v1/finance/profit-overview?${qs}`);
      if (f) return [f, true];
      return [await getJSON<Overview>(authFetch, `/api/v1/insight/profitos/overview?${qs}`), false];
    };
    const [[o, fromFinance], a, s, d, r, sl] = await Promise.all([
      money(),
      getJSON<AdReport>(authFetch, `/api/v1/insight/adengine/report?${adQs}`),
      getJSON<OpsSummary>(authFetch, "/api/v1/insight/opscore/summary"),
      getJSON<RevenueDrop[]>(authFetch, "/api/v1/insight/riskguard/revenue-drop"),
      getJSON<ReturnRisk[]>(authFetch, "/api/v1/insight/riskguard/returns"),
      getJSON<SlaRisk[]>(authFetch, "/api/v1/insight/opscore/sla-risk"),
    ]);
    if (id !== reqId.current) return;
    setOv(o);
    setFinance(fromFinance);
    setAds(a);
    setOps(s);
    setDrops(Array.isArray(d) ? d : []);
    setReturns(Array.isArray(r) ? r : []);
    setSla(Array.isArray(sl) ? sl : []);
    setLoading(false);
  }, [authFetch, range, basis]);
  useEffect(() => {
    load();
  }, [load]);

  // Months with orders, newest first (the period picker).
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

  const c = ov?.current;
  const prevRaw = ov?.previous ?? undefined;
  const p = prevRaw && c && prevRaw.orders >= Math.max(10, c.orders * 0.25) ? prevRaw : undefined;

  const risk = useMemo(() => {
    const list = drops ?? [];
    const critical = list.filter((x) => /CRITICAL|🟥/.test(x.risk_level ?? "")).length;
    const warning = list.filter((x) => /WARNING|HIGH|🟨|🟧/.test(x.risk_level ?? "")).length;
    const refund = (returns ?? []).reduce((s, x) => s + (x.refund_value ?? 0), 0);
    return { critical, warning, total: list.length, refund };
  }, [drops, returns]);
  const adCats = useMemo(() => new Map((ads?.categories ?? []).map((x) => [x.key, x])), [ads]);
  // Spend of running campaigns with clicks but no order (ended ones need no action).
  const stopNow = useMemo(
    () => (ads?.campaigns ?? []).filter((x) => x.action === "STOP" && isRunning(x.status)).reduce((acc, x) => acc + x.spend, 0),
    [ads],
  );

  // Findings: what needs attention, most serious first, plus what works.
  // Each carries the rows behind it so the plan can be acted on directly.
  const findings = useMemo<Finding[]>(() => {
    if (!c) return [];
    const f: Finding[] = [];
    const sum = <T,>(list: T[], v: (x: T) => number) => list.reduce((acc, x) => acc + v(x), 0);

    if (c.revenue > 0 && c.profit < 0)
      f.push({
        tone: "bad",
        title: `Rugi bersih ${idr.format(-c.profit)}`,
        detail: `Biaya ${pct((c.total_cost / c.revenue) * 100)} dari pendapatan.`,
        steps: "Buka laba rugi untuk melihat biaya terbesar; produk rugi ada di tabel laba per produk.",
        href: "/insight/profitos",
        action: "Lihat laba rugi",
      });
    else if (c.revenue > 0 && c.margin_pct < 10)
      f.push({
        tone: "warn",
        title: `Margin bersih tipis (${pct(c.margin_pct)})`,
        detail: "Di bawah 10%: cek HPP, harga jual, dan biaya iklan.",
        href: "/insight/profitos",
        action: "Lihat laba rugi",
      });
    if (c.ad_spend > 0 && c.break_even_roas > 0 && c.roas < c.break_even_roas)
      f.push({
        tone: "bad",
        title: `ROAS ${dec.format(c.roas)} di bawah titik impas ${dec.format(c.break_even_roas)}`,
        detail: `Iklan ${idr.format(c.ad_spend)} belum menutup biayanya.`,
        href: "/growth/adengine",
        action: "Buka AdEngine",
      });

    const camps = ads?.campaigns ?? [];
    // Campaigns that got clicks but no order: stop the ones still running.
    const noConv = camps.filter((x) => x.action === "STOP");
    const noConvRunning = noConv.filter((x) => isRunning(x.status)).sort((a, b) => b.spend - a.spend);
    const noConvEnded = noConv.filter((x) => !isRunning(x.status));
    if (noConvRunning.length > 0)
      f.push({
        tone: "warn",
        title: `${num.format(noConvRunning.length)} kampanye aktif belum menghasilkan pesanan (${idr.format(sum(noConvRunning, (x) => x.spend))})`,
        detail: `Mendapat ${num.format(sum(noConvRunning, (x) => x.clicks))} klik tetapi 0 pesanan pada periode ini.`,
        steps:
          "Jeda kampanye ini di Shopee Seller Center › Iklan Shopee. Sebelum dinyalakan lagi, cek harga dibanding pesaing, foto utama, ulasan, dan stok variasi.",
        items: noConvRunning.slice(0, 6).map((x) => ({
          label: campaignName(x),
          sub: `${num.format(x.clicks)} klik · ${num.format(x.impressions)} tayangan · 0 pesanan`,
          value: idr.format(x.spend),
          tone: "bad",
        })),
        note:
          noConvEnded.length > 0
            ? `${num.format(noConvEnded.length)} kampanye lain tanpa pesanan (${idr.format(sum(noConvEnded, (x) => x.spend))}) sudah dijeda atau berakhir, jadi tidak perlu tindakan.`
            : undefined,
        href: "/growth/adengine/funnel?issue=NO_CONVERSION",
        action: "Lihat di AdEngine",
      });
    else if (noConvEnded.length > 0)
      f.push({
        tone: "good",
        title: `Kampanye tanpa pesanan sudah berakhir (${idr.format(sum(noConvEnded, (x) => x.spend))})`,
        detail: `${num.format(noConvEnded.length)} kampanye tanpa pesanan pada periode ini sudah tidak berjalan.`,
        href: "/growth/adengine/funnel?issue=NO_CONVERSION",
        action: "Lihat di AdEngine",
      });

    // Running campaigns with a weak ROAS: lower the bid.
    const lowRoasAll = camps.filter((x) => x.action === "LOWER_BID");
    const lowRoas = lowRoasAll.filter((x) => isRunning(x.status)).sort((a, b) => b.spend - a.spend);
    const lowRoasIdle = lowRoasAll.filter((x) => !isRunning(x.status));
    if (lowRoas.length > 0)
      f.push({
        tone: lowRoas.some((x) => x.break_even_roas !== null && x.roas < x.break_even_roas) ? "bad" : "warn",
        title: `${num.format(lowRoas.length)} kampanye aktif ber-ROAS rendah (${idr.format(sum(lowRoas, (x) => x.spend))})`,
        detail: `ROAS di bawah ${dec.format(ads?.benchmarks.roas_low ?? 0)} (kuartil bawah toko) atau di bawah titik impas produknya.`,
        steps: "Turunkan bid atau anggaran harian 20–30%, matikan kata kunci yang mahal tanpa pesanan, lalu pantau 7 hari.",
        items: lowRoas.slice(0, 6).map((x) => ({
          label: campaignName(x),
          sub: `ROAS ${dec.format(x.roas)}${x.break_even_roas ? ` · impas ${dec.format(x.break_even_roas)}` : ""} · ${num.format(x.orders)} pesanan · omzet ${idr.format(x.gmv)}`,
          value: idr.format(x.spend),
          tone: x.break_even_roas !== null && x.roas < x.break_even_roas ? "bad" : "warn",
        })),
        note:
          lowRoasIdle.length > 0
            ? `${num.format(lowRoasIdle.length)} kampanye ber-ROAS rendah lain (${idr.format(sum(lowRoasIdle, (x) => x.spend))}) sudah dijeda atau berakhir.`
            : undefined,
        href: "/growth/adengine/funnel?issue=LOW_ROAS",
        action: "Lihat di AdEngine",
      });

    if (sla.length > 0 || (ops && ops.total_sla_high_risk > 0)) {
      // The high-risk products first (the ones OpsCore counts), worst rate first.
      const high = sla.filter((x) => /high|🚨/i.test(x.sla_status ?? ""));
      const list = [...(high.length > 0 ? high : sla)].sort((a, b) => b.late_rate - a.late_rate || b.late_orders - a.late_orders);
      const n = ops?.total_sla_high_risk || list.length;
      f.push({
        tone: n > 5 ? "bad" : "warn",
        title: `${num.format(n)} produk berisiko telat kirim (SLA)`,
        detail: ops ? `Rata-rata pesanan diproses ${duration(ops.avg_processing_time)} sebelum dikirim.` : "Pesanan sering melewati batas kirim Shopee.",
        steps: "Pastikan stok produk ini ada di gudang dan kemas pesanannya lebih dulu; keterlambatan menurunkan performa toko dan bisa terkena penalti.",
        items: list.slice(0, 6).map((x) => ({
          label: x.nama_produk,
          sub: `${x.sku_induk} · ${num.format(x.late_orders)} dari ${num.format(x.total_order)} pesanan telat`,
          value: pct(x.late_rate, 0),
          tone: x.late_rate >= 50 ? "bad" : "warn",
        })),
        href: "/insight/opscore/sla-risk",
        action: "Buka OpsCore",
      });
    }

    const critical = (drops ?? []).filter((x) => /CRITICAL|🟥/.test(x.risk_level ?? "")).sort((a, b) => b.total_revenue - a.total_revenue);
    if (critical.length > 0)
      f.push({
        tone: critical.length > 3 ? "bad" : "warn",
        title: `${num.format(critical.length)} variasi penjualannya turun tajam`,
        detail: "Penjualan beberapa minggu terakhir jauh di bawah sebelumnya (status kritis RiskGuard).",
        steps: "Cek stok variasi (habis?), perubahan harga pesaing, dan apakah iklannya berhenti. Mulai dari variasi dengan omzet terbesar.",
        items: critical.slice(0, 6).map((x) => ({
          label: x.nama_produk,
          sub: x.nama_variasi ? `Variasi ${x.nama_variasi} · omzet ${idr.format(x.total_revenue)}` : `Omzet ${idr.format(x.total_revenue)}`,
          value: pct(x.decline_pct, 0),
          tone: "bad",
        })),
        href: "/insight/riskguard/revenue-drop",
        action: "Buka RiskGuard",
      });

    if (c.products_estimated > 0) {
      const est = (ov?.products ?? []).filter((x) => x.cogs_estimated).sort((a, b) => b.revenue - a.revenue);
      f.push({
        tone: "warn",
        title: `HPP belum diisi untuk ${num.format(c.products_estimated)} produk`,
        detail: finance
          ? `${pct(c.revenue_estimated_pct, 0)} penjualan bersih HPP-nya dihitung Rp0 seperti di Finance, jadi laba terlihat lebih besar dari sebenarnya.`
          : `${pct(c.revenue_estimated_pct, 0)} pendapatan memakai HPP perkiraan 45%, jadi laba belum pasti.`,
        steps: "Isi HPP mulai dari produk dengan pendapatan terbesar; laba di ProfitOS langsung diperbarui setelah disimpan.",
        items: est.slice(0, 6).map((x) => ({
          label: x.product_name,
          sub: `${x.sku || "—"} · ${num.format(x.total_qty)} terjual`,
          value: idr.format(x.revenue),
        })),
        href: "/purchase/cost",
        action: "Lengkapi HPP",
      });
    }

    const winners = camps.filter((x) => x.category === "WINNER" && isRunning(x.status)).sort((a, b) => b.gmv - a.gmv);
    if (winners.length > 0)
      f.push({
        tone: "good",
        title: `${num.format(winners.length)} kampanye Winner layak ditambah anggaran`,
        detail: `ROAS ≥ ${dec.format(ads?.benchmarks.roas_high ?? 0)} dan konversi di kuartil atas toko.`,
        steps: "Naikkan anggaran harian 20–30% secara bertahap selama ROAS bertahan dan stok cukup.",
        items: winners.slice(0, 6).map((x) => ({
          label: campaignName(x),
          sub: `ROAS ${dec.format(x.roas)} · ${num.format(x.orders)} pesanan · biaya ${idr.format(x.spend)}`,
          value: idr.format(x.gmv),
        })),
        href: "/growth/adengine/funnel?category=WINNER",
        action: "Lihat di AdEngine",
      });
    if (c.revenue > 0 && c.profit > 0 && c.margin_pct >= 10)
      f.push({
        tone: "good",
        title: `Laba bersih ${idr.format(c.profit)} (margin ${pct(c.margin_pct)})`,
        detail: "Profitabilitas periode ini sehat.",
        href: "/insight/profitos",
        action: "Lihat laba rugi",
      });
    const order: Record<Tone, number> = { bad: 0, warn: 1, good: 2 };
    return f.sort((a, b) => order[a.tone] - order[b.tone]);
  }, [c, ads, ops, sla, drops, ov, finance]);

  const status: Tone = findings.some((x) => x.tone === "bad") ? "bad" : findings.some((x) => x.tone === "warn") ? "warn" : "good";
  const statusCopy = {
    bad: { label: "Berisiko", text: "Ada masalah yang perlu ditangani segera." },
    warn: { label: "Perlu perhatian", text: "Bisnis berjalan, tetapi ada hal yang perlu dioptimasi." },
    good: { label: "Sehat", text: "Tidak ada masalah menonjol pada periode ini." },
  }[status];
  const issues = findings.filter((x) => x.tone !== "good");

  return (
    <>
      <Topbar title="Executive Report">
        <DateRangeSelect
          value={range}
          onChange={(v) => {
            setRange(v);
            remember(RANGE_KEY, v);
          }}
          months={months}
        />
      </Topbar>
      <div className="db-content pv-sales pv-adcost pv-pf pv-ex">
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
              · {num.format(c.days)} hari · sama dengan ProfitOS Overview
              {prevRaw && !p ? ` · perbandingan disembunyikan (periode sebelumnya hanya ${num.format(prevRaw.orders)} pesanan)` : ""}
            </span>
          )}
        </div>

        {!c && loading ? (
          <div className="pv-sales-empty">
            <p>Mengumpulkan ringkasan performa bisnis…</p>
          </div>
        ) : !c ? (
          <div className="pv-sales-empty is-error">
            <p>Ringkasan tidak dapat dimuat.</p>
            <button type="button" className="pv-topbar-btn" onClick={load}>
              Coba lagi
            </button>
          </div>
        ) : (
          <div className={loading ? "pv-adcost-kpis is-loading pv-ex-body" : "pv-ex-body"}>
            {/* Health */}
            <section className={`pv-ex-health is-${status}`} aria-label="Status bisnis">
              <div className="pv-ex-health-main">
                <span className="pv-ex-health-dot" aria-hidden="true" />
                <div>
                  <span className="pv-ex-health-label">Status bisnis</span>
                  <h2>{statusCopy.label}</h2>
                  <p>{statusCopy.text}</p>
                </div>
              </div>
              <ul className="pv-ex-health-list">
                {issues.length === 0 ? (
                  <li className="is-good">Semua indikator utama dalam batas wajar.</li>
                ) : (
                  issues.slice(0, 4).map((x) => (
                    <li key={x.title} className={`is-${x.tone}`}>
                      {x.title}
                    </li>
                  ))
                )}
                {issues.length > 4 && <li className="is-more">+{issues.length - 4} lainnya di rencana tindakan</li>}
              </ul>
            </section>

            {/* KPIs */}
            <div className="pv-sales-kpis pv-pf-kpis">
              <div className="pv-sales-kpi">
                <span className="pv-sales-kpi-label">{finance ? "Penjualan Bersih" : "Pendapatan"}</span>
                <span className="pv-sales-kpi-value">{idr.format(c.revenue)}</span>
                <Delta value={change(c.revenue, p?.revenue)} goodUp />
                <span className="pv-sales-kpi-hint">{num.format(c.units)} produk terjual</span>
              </div>
              <div className={`pv-sales-kpi ${c.profit < 0 ? "is-loss" : ""}`}>
                <span className="pv-sales-kpi-label">Laba Bersih</span>
                <span className="pv-sales-kpi-value">{idr.format(c.profit)}</span>
                <Delta value={change(c.profit, p?.profit)} goodUp />
                <span className="pv-sales-kpi-hint">Margin {pct(c.margin_pct)}</span>
              </div>
              <div className="pv-sales-kpi">
                <span className="pv-sales-kpi-label">{finance ? "Biaya Iklan (+PPN)" : "Biaya Iklan"}</span>
                <span className="pv-sales-kpi-value">{idr.format(c.ad_spend)}</span>
                <Delta value={change(c.ad_spend, p?.ad_spend)} goodUp={false} />
                <span className="pv-sales-kpi-hint">
                  ROAS {c.roas > 0 ? dec.format(c.roas) : "—"} · TACoS {c.revenue > 0 ? pct(c.tacos) : "—"}
                </span>
              </div>
              <div className="pv-sales-kpi">
                <span className="pv-sales-kpi-label">Pesanan</span>
                <span className="pv-sales-kpi-value">{num.format(c.orders)}</span>
                <Delta value={change(c.orders, p?.orders)} goodUp />
                <span className="pv-sales-kpi-hint">Rata-rata {idr.format(c.aov)} per pesanan</span>
              </div>
            </div>

            {/* Modules */}
            <div className="pv-ex-modules">
              <ModuleCard
                name="SalesPro"
                tag="Penjualan"
                href="/insight/salespro"
                rows={[
                  [finance ? "Penjualan bersih" : "Pendapatan", idr.format(c.revenue)],
                  ["Pesanan", num.format(c.orders)],
                  ["Rata-rata pesanan", idr.format(c.aov)],
                  ["Produk 80% omzet", `${num.format(ov!.pareto.top80)} / ${num.format(ov!.pareto.products)}`],
                ]}
              />
              <ModuleCard
                name="ProfitOS"
                tag="Profitabilitas"
                href="/insight/profitos"
                rows={[
                  ["Laba bersih", idr.format(c.profit), c.profit < 0 ? "bad" : undefined],
                  ["Margin bersih", pct(c.margin_pct), c.margin_pct < 10 ? "warn" : undefined],
                  ["Produk rugi", num.format(ov!.pareto.loss_products), ov!.pareto.loss_products > 0 ? "warn" : undefined],
                  [finance ? "Tanpa HPP" : "HPP perkiraan", `${num.format(c.products_estimated)} produk`, c.products_estimated > 0 ? "warn" : undefined],
                ]}
              />
              <ModuleCard
                name="AdEngine"
                tag="Iklan Shopee"
                href="/growth/adengine"
                rows={
                  ads
                    ? [
                        ["Biaya iklan (sebelum PPN)", idr.format(ads.totals.spend)],
                        ["ROAS iklan", ads.totals.spend > 0 ? dec.format(ads.totals.roas) : "—"],
                        ["Kampanye Winner", num.format(adCats.get("WINNER")?.count ?? 0)],
                        ["Perlu dijeda", idr.format(stopNow), stopNow > 0 ? "warn" : undefined],
                      ]
                    : [["Data iklan", "Tidak tersedia"]]
                }
              />
              <ModuleCard
                name="OpsCore"
                tag="Operasional"
                href="/insight/opscore"
                note="Seluruh data pesanan"
                rows={
                  ops
                    ? [
                        ["Proses pesanan", duration(ops.avg_processing_time)],
                        ["Pengiriman", duration(ops.avg_shipping_time)],
                        ["Produk berisiko SLA", num.format(ops.total_sla_high_risk), ops.total_sla_high_risk > 0 ? "warn" : undefined],
                        ["Kota retur tinggi", num.format(ops.total_return_high_risk), ops.total_return_high_risk > 0 ? "warn" : undefined],
                      ]
                    : [["Data operasional", "Tidak tersedia"]]
                }
              />
              <ModuleCard
                name="RiskGuard"
                tag="Risiko"
                href="/insight/riskguard"
                note="Seluruh data pesanan"
                rows={[
                  ["Penurunan kritis", `${num.format(risk.critical)} variasi`, risk.critical > 0 ? "bad" : undefined],
                  ["Perlu dipantau", `${num.format(risk.warning)} variasi`, risk.warning > 0 ? "warn" : undefined],
                  ["Variasi dianalisis", num.format(risk.total)],
                  ["Nilai refund", idr.format(risk.refund)],
                ]}
              />
            </div>

            {/* Action plan */}
            <section className="pv-sales-card pv-ae-panel" aria-label="Rencana tindakan">
              <h3 className="pv-ae-card-title">Rencana tindakan</h3>
              <p className="pv-ae-card-sub">Diurutkan dari yang paling mendesak. Klik baris untuk melihat rincian dan langkahnya.</p>
              {findings.length === 0 ? (
                <p className="pv-adcost-muted">Belum ada catatan untuk periode ini.</p>
              ) : (
                <ol className="pv-ex-actions">
                  {findings.map((x, i) => {
                    const hasDetail = Boolean(x.items?.length || x.steps || x.note);
                    const head = (
                      <>
                        <span className="pv-ex-actions-no">{i + 1}</span>
                        <div className="pv-ex-actions-text">
                          <strong>{x.title}</strong>
                          <span>{x.detail}</span>
                        </div>
                        {hasDetail && <span className="pv-ex-actions-toggle" aria-hidden="true" />}
                      </>
                    );
                    return (
                      <li key={x.title} className={`is-${x.tone}`}>
                        {hasDetail ? (
                          <details open={i === 0 && x.tone !== "good"}>
                            <summary>{head}</summary>
                            <div className="pv-ex-actions-body">
                              {x.steps && (
                                <p className="pv-ex-actions-steps">
                                  <b>Yang perlu dilakukan:</b> {x.steps}
                                </p>
                              )}
                              {x.items && x.items.length > 0 && (
                                <ul className="pv-ex-actions-items">
                                  {x.items.map((it) => (
                                    <li key={it.label + (it.sub ?? "")}>
                                      <div>
                                        <span className="pv-ex-item-label" title={it.label}>
                                          {it.label}
                                        </span>
                                        {it.sub && <span className="pv-ex-item-sub">{it.sub}</span>}
                                      </div>
                                      <span className={`pv-ex-item-value ${it.tone ? `is-${it.tone}` : ""}`}>{it.value}</span>
                                    </li>
                                  ))}
                                </ul>
                              )}
                              {x.note && <p className="pv-ex-actions-note">{x.note}</p>}
                              <Link href={x.href} className="pv-topbar-btn">
                                {x.action} →
                              </Link>
                            </div>
                          </details>
                        ) : (
                          <div className="pv-ex-actions-row">
                            {head}
                            <Link href={x.href} className="pv-topbar-btn">
                              {x.action}
                            </Link>
                          </div>
                        )}
                      </li>
                    );
                  })}
                </ol>
              )}
            </section>
          </div>
        )}
      </div>
    </>
  );
}

function ModuleCard({
  name,
  tag,
  href,
  rows,
  note,
}: {
  name: string;
  tag: string;
  href: string;
  rows: [string, string, ("bad" | "warn")?][];
  note?: string;
}) {
  return (
    <section className="pv-sales-card pv-ae-panel pv-ex-module" aria-label={name}>
      <div className="pv-ex-module-head">
        <div>
          <span className="pv-ex-module-tag">{tag}</span>
          <h3 className="pv-ae-card-title">{name}</h3>
        </div>
        <Link href={href} className="pv-sales-link">
          Buka →
        </Link>
      </div>
      <dl className="pv-ex-module-rows">
        {rows.map(([label, value, tone]) => (
          <div key={label}>
            <dt>{label}</dt>
            <dd className={tone ? `is-${tone}` : ""}>{value}</dd>
          </div>
        ))}
      </dl>
      {note && <p className="pv-ex-module-note">{note}</p>}
    </section>
  );
}
