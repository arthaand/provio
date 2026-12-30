"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import {
  ArrowRight,
  BadgePercent,
  Check,
  Copy,
  MousePointerClick,
  Send,
  TrendingUp,
  Users,
  Wallet,
} from "lucide-react";
import {
  aff,
  affErrorMessage,
  formatDateID,
  formatIDR,
  type AffiliateDashboardResponse,
} from "@/features/affiliate/api";
import { AffiliateTrendApexChart } from "@/features/affiliate/trend-chart";
import {
  getTimeGreetingMeta,
  TimeGreetingIcon,
} from "@/components/brand/time-greeting-icon";

function StatusBadge({ status }: { status: string }) {
  const s = status.toUpperCase();
  const cls =
    s === "SUBSCRIBED" || s === "APPROVED" || s === "PAID"
      ? "bg-emerald-50 text-emerald-700 border-emerald-200"
      : s === "PENDING" ||
          s === "REQUESTED" ||
          s === "PROCESSING" ||
          s === "REGISTERED"
        ? "bg-amber-50 text-amber-700 border-amber-200"
        : "bg-rose-50 text-rose-700 border-rose-200";
  return (
    <span
      className={`inline-flex shrink-0 rounded-full border px-2 py-0.5 text-[10px] font-semibold sm:text-[11px] ${cls}`}
    >
      {s}
    </span>
  );
}

export default function AffiliateDashboardPage() {
  const [data, setData] = useState<AffiliateDashboardResponse | null>(null);
  const [days, setDays] = useState<7 | 14 | 30>(14);
  const [chartLoading, setChartLoading] = useState(false);
  const [error, setError] = useState("");
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    setChartLoading(true);
    aff<AffiliateDashboardResponse>("/dashboard", {
      query: { days: String(days) },
    })
      .then(setData)
      .catch((err) => setError(affErrorMessage(err)))
      .finally(() => setChartLoading(false));
  }, [days]);

  const referralLink =
    typeof window !== "undefined" && data
      ? `${window.location.origin}/?invite=${encodeURIComponent(data.partner.referral_code)}`
      : "";

  function copyLink() {
    if (!referralLink) return;
    navigator.clipboard?.writeText(referralLink);
    setCopied(true);
    setTimeout(() => setCopied(false), 1800);
  }

  if (error) {
    return (
      <div className="rounded-xl border border-rose-200 bg-rose-50 p-4 text-sm text-rose-700">
        {error}
      </div>
    );
  }
  if (!data) {
    return (
      <div className="text-sm text-slate-500">
        Memuat ringkasan dashboard...
      </div>
    );
  }

  const { partner, stats } = data;
  const greeting = getTimeGreetingMeta();

  return (
    <div className="space-y-4 sm:space-y-6">
      {/* Greeting header */}
      <div className="flex flex-col gap-3 rounded-2xl border border-slate-200/80 bg-white p-4 shadow-sm sm:flex-row sm:items-center sm:justify-between sm:p-5">
        <div className="flex min-w-0 items-center gap-3 sm:gap-3.5">
          <div className="shrink-0">
            <TimeGreetingIcon period={greeting.period} />
          </div>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="text-[11px] font-semibold text-brand-600">
                {greeting.text}
              </span>
              <span className="text-slate-300">•</span>
              <span className="inline-flex items-center gap-1 rounded-full bg-emerald-50 px-2 py-0.5 text-[10px] font-semibold text-emerald-700 border border-emerald-200/70">
                <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                Partner Aktif
              </span>
            </div>
            <h1 className="mt-0.5 truncate text-xl font-extrabold tracking-tight text-slate-900 sm:text-2xl">
              Halo, {partner.full_name}
            </h1>
            <p className="mt-0.5 text-xs text-slate-500 sm:text-sm">
              Pantau performa referral dan saldo komisi affiliate Anda di sini.
            </p>
          </div>
        </div>

        <div className="hidden shrink-0 text-right sm:block">
          <div className="text-[11px] font-medium uppercase tracking-wider text-slate-400">
            Rate Komisi
          </div>
          <div className="mt-0.5 text-lg font-extrabold text-brand-600">
            {partner.commission_pct}%
          </div>
          <div className="text-[11px] text-slate-500">
            {new Intl.DateTimeFormat("id-ID", {
              weekday: "short",
              day: "numeric",
              month: "short",
              year: "numeric",
            }).format(new Date())}
          </div>
        </div>
      </div>

      {/* Referral link hero card */}
      <div className="rounded-2xl bg-gradient-to-br from-[#0062cc] via-[#007aff] to-[#40a0ff] p-4 text-white shadow-md sm:p-6">
        <div className="flex flex-col gap-3.5 md:flex-row md:items-center md:justify-between">
          <div className="min-w-0 flex-1">
            <div className="inline-flex items-center gap-1.5 rounded-full bg-white/15 px-2.5 py-0.5 text-[10px] font-semibold uppercase tracking-wider text-sky-100 backdrop-blur sm:text-[11px]">
              Link Referral • Komisi {partner.commission_pct}%
            </div>
            <div className="mt-2.5 flex flex-col gap-2 sm:flex-row sm:items-center">
              <code className="block w-full truncate rounded-xl bg-white/15 px-3 py-2.5 font-mono text-xs text-white backdrop-blur sm:w-auto sm:max-w-md sm:py-2 sm:text-sm">
                {referralLink}
              </code>
              <div className="grid grid-cols-2 gap-2 sm:flex sm:shrink-0">
                <button
                  onClick={copyLink}
                  className="inline-flex items-center justify-center gap-1.5 rounded-xl bg-[#ffffff] px-3.5 py-2.5 text-xs font-semibold text-[#0062cc] shadow-sm transition hover:bg-[#eef6ff] active:scale-[0.98] sm:py-2"
                >
                  {copied ? (
                    <Check className="h-4 w-4 text-emerald-600" />
                  ) : (
                    <Copy className="h-4 w-4" />
                  )}
                  {copied ? "Disalin!" : "Salin Link"}
                </button>
                <Link
                  href="/affiliate/payouts"
                  className="inline-flex items-center justify-center gap-1.5 rounded-xl border border-white/30 bg-white/10 px-3.5 py-2.5 text-xs font-semibold text-white backdrop-blur transition hover:bg-white/20 md:hidden"
                >
                  Tarik Saldo
                  <ArrowRight className="h-3.5 w-3.5" />
                </Link>
              </div>
            </div>
          </div>
          <Link
            href="/affiliate/payouts"
            className="hidden shrink-0 items-center gap-1.5 rounded-xl border border-white/30 bg-white/10 px-4 py-2 text-xs font-semibold text-white backdrop-blur transition hover:bg-white/20 md:inline-flex"
          >
            Tarik Saldo
            <ArrowRight className="h-3.5 w-3.5" />
          </Link>
        </div>
      </div>

      {/* KPI cards — mobile 2-col bento with Saldo Siap Tarik highlighted */}
      <div className="grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-5">
        <div className="col-span-2 rounded-2xl border border-emerald-200 bg-emerald-50/50 p-4 shadow-sm lg:col-span-1 lg:order-5">
          <div className="flex items-center justify-between text-xs font-medium text-emerald-700">
            <span>Saldo Siap Tarik</span>
            <span className="flex h-7 w-7 items-center justify-center rounded-lg bg-emerald-500/15 text-emerald-600">
              <Wallet className="h-4 w-4" />
            </span>
          </div>
          <div className="mt-2 text-2xl font-bold tracking-tight text-emerald-800 lg:text-xl">
            {formatIDR(stats.available_balance)}
          </div>
          <div className="mt-1 text-[11px] text-emerald-700/80">
            Sudah dicairkan: {formatIDR(stats.total_paid_out)}
          </div>
        </div>

        <div className="rounded-2xl border border-slate-200 bg-white p-3.5 shadow-sm sm:p-4 lg:order-1">
          <div className="flex items-center justify-between text-[11px] font-medium text-slate-500 sm:text-xs">
            <span>Total Klik</span>
            <MousePointerClick className="h-4 w-4 text-cyan-500" />
          </div>
          <div className="mt-2 text-xl font-bold text-slate-900 sm:text-2xl">
            {new Intl.NumberFormat("id-ID").format(stats.total_clicks ?? 0)}
          </div>
          <div className="mt-1 truncate text-[11px] text-slate-500">
            Kunjungan link
          </div>
        </div>

        <div className="rounded-2xl border border-slate-200 bg-white p-3.5 shadow-sm sm:p-4 lg:order-2">
          <div className="flex items-center justify-between text-[11px] font-medium text-slate-500 sm:text-xs">
            <span>Total Referral</span>
            <Users className="h-4 w-4 text-brand-500" />
          </div>
          <div className="mt-2 text-xl font-bold text-slate-900 sm:text-2xl">
            {stats.total_referrals}
          </div>
          <div className="mt-1 truncate text-[11px] text-slate-500">
            {stats.active_subscribers} aktif
            {stats.total_clicks > 0
              ? ` • ${((stats.total_referrals / stats.total_clicks) * 100).toFixed(1)}%`
              : ""}
          </div>
        </div>

        <div className="rounded-2xl border border-slate-200 bg-white p-3.5 shadow-sm sm:p-4 lg:order-3">
          <div className="flex items-center justify-between text-[11px] font-medium text-slate-500 sm:text-xs">
            <span>Total Komisi</span>
            <BadgePercent className="h-4 w-4 text-brand-500" />
          </div>
          <div className="mt-2 truncate text-lg font-bold text-slate-900 sm:text-2xl lg:text-xl">
            {formatIDR(stats.total_commission)}
          </div>
          <div className="mt-1 truncate text-[11px] text-slate-500">
            Akumulasi non-batal
          </div>
        </div>

        <div className="rounded-2xl border border-slate-200 bg-white p-3.5 shadow-sm sm:p-4 lg:order-4">
          <div className="flex items-center justify-between text-[11px] font-medium text-slate-500 sm:text-xs">
            <span>Total Pencairan</span>
            <Send className="h-4 w-4 text-brand-500" />
          </div>
          <div className="mt-2 truncate text-lg font-bold text-slate-900 sm:text-2xl lg:text-xl">
            {formatIDR(stats.total_paid_out)}
          </div>
          <div className="mt-1 truncate text-[11px] text-slate-500">
            Sudah ditransfer
          </div>
        </div>
      </div>

      {/* Trend Chart Card (PROViO Finance style) */}
      <section className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm sm:p-5">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex min-w-0 items-center gap-2.5">
            <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-brand-50 text-brand-500 sm:h-9 sm:w-9">
              <TrendingUp className="h-4 w-4" />
            </div>
            <div className="min-w-0">
              <h2 className="truncate text-sm font-bold text-slate-900">
                <span className="sm:hidden">
                  Tren Klik, Referral &amp; Komisi
                </span>
                <span className="hidden sm:inline">
                  PROViO Affiliate · Tren Klik, Referral &amp; Komisi
                </span>
              </h2>
              <p className="truncate text-[11px] text-slate-500">
                {days} hari terakhir ({stats.daily_trend?.[0]?.date ?? "-"} s/d{" "}
                {stats.daily_trend?.[stats.daily_trend.length - 1]?.date ?? "-"}
                )
              </p>
            </div>
          </div>

          <div className="inline-flex w-fit rounded-xl border border-slate-200 bg-slate-50 p-0.5 text-[11px] font-semibold">
            {([7, 14, 30] as const).map((d) => (
              <button
                key={d}
                type="button"
                onClick={() => setDays(d)}
                className={`min-h-9 min-w-11 rounded-lg px-3 py-1.5 transition sm:min-h-0 sm:min-w-0 sm:px-2.5 sm:py-1 ${
                  days === d
                    ? "bg-white text-brand-600 shadow-sm"
                    : "text-slate-500 hover:text-slate-800"
                }`}
              >
                {d}H
              </button>
            ))}
          </div>
        </div>

        <AffiliateTrendApexChart
          data={stats.daily_trend ?? []}
          isLoading={chartLoading && (stats.daily_trend?.length ?? 0) === 0}
        />

        <div className="mt-3 flex flex-wrap gap-1.5 border-t border-slate-100 pt-2.5 text-[11px] sm:gap-2">
          <Link
            href="/affiliate/referrals"
            className="inline-flex min-h-9 items-center rounded-lg bg-slate-50 px-3 py-1.5 font-medium text-slate-700 transition hover:bg-slate-100 sm:min-h-0 sm:px-2.5 sm:py-1"
          >
            Referral ({stats.total_referrals})
          </Link>
          <Link
            href="/affiliate/commissions"
            className="inline-flex min-h-9 items-center rounded-lg bg-slate-50 px-3 py-1.5 font-medium text-slate-700 transition hover:bg-slate-100 sm:min-h-0 sm:px-2.5 sm:py-1"
          >
            Komisi ({formatIDR(stats.total_commission)})
          </Link>
          <Link
            href="/affiliate/payouts"
            className="inline-flex min-h-9 items-center rounded-lg bg-slate-50 px-3 py-1.5 font-medium text-slate-700 transition hover:bg-slate-100 sm:min-h-0 sm:px-2.5 sm:py-1"
          >
            Pencairan ({formatIDR(stats.available_balance)})
          </Link>
        </div>
      </section>

      {/* Recent lists */}
      <div className="grid grid-cols-1 gap-4 sm:gap-6 lg:grid-cols-2">
        <div className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm sm:p-5">
          <div className="mb-3 flex items-center justify-between">
            <h2 className="text-sm font-semibold text-slate-900">
              Referral Terbaru
            </h2>
            <Link
              href="/affiliate/referrals"
              className="-my-2 -mr-2 inline-flex min-h-9 items-center px-2 text-xs font-medium text-brand-500 hover:underline"
            >
              Lihat semua
            </Link>
          </div>
          {stats.recent_referrals.length === 0 ? (
            <p className="py-6 text-center text-xs text-slate-400">
              Belum ada merchant yang mendaftar melalui link Anda.
            </p>
          ) : (
            <div className="divide-y divide-slate-100">
              {stats.recent_referrals.map((r) => (
                <div
                  key={r.id}
                  className="flex items-center justify-between gap-3 py-2.5 text-sm"
                >
                  <div className="min-w-0">
                    <div className="truncate text-sm font-medium text-slate-900">
                      {r.merchant_name}
                    </div>
                    <div className="truncate text-xs text-slate-500">
                      {formatDateID(r.created_at)}
                    </div>
                  </div>
                  <StatusBadge status={r.status} />
                </div>
              ))}
            </div>
          )}
        </div>

        <div className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm sm:p-5">
          <div className="mb-3 flex items-center justify-between">
            <h2 className="text-sm font-semibold text-slate-900">
              Komisi Terbaru
            </h2>
            <Link
              href="/affiliate/commissions"
              className="-my-2 -mr-2 inline-flex min-h-9 items-center px-2 text-xs font-medium text-brand-500 hover:underline"
            >
              Lihat semua
            </Link>
          </div>
          {stats.recent_commissions.length === 0 ? (
            <p className="py-6 text-center text-xs text-slate-400">
              Belum ada komisi yang tercatat.
            </p>
          ) : (
            <div className="divide-y divide-slate-100">
              {stats.recent_commissions.map((c) => (
                <div
                  key={c.id}
                  className="flex items-center justify-between gap-3 py-2.5 text-sm"
                >
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5">
                      <span className="truncate text-sm font-semibold text-slate-900">
                        {formatIDR(c.commission_amount)}
                      </span>
                      {(c.commission_seq ?? 0) > 0 &&
                        c.status !== "CANCELLED" && (
                          <span className="shrink-0 rounded-full border border-brand-200 bg-brand-50 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-brand-600 tabular-nums">
                            Ke-{c.commission_seq}/{c.max_commissions || 50}
                          </span>
                        )}
                    </div>
                    <div className="truncate text-xs text-slate-500">
                      {c.merchant_name && c.merchant_name !== "-"
                        ? `${c.merchant_name} • `
                        : ""}
                      {c.invoice_no || "Transaksi"} •{" "}
                      {formatDateID(c.transaction_at || c.created_at)}
                    </div>
                  </div>
                  <StatusBadge status={c.status} />
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
