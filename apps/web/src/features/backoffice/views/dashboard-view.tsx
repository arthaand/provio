"use client";

import { useQuery } from "@tanstack/react-query";
import { Activity, CreditCard, LifeBuoy, LogIn, RefreshCw, Store, TrendingUp, Users, Wallet } from "lucide-react";
import { Area, AreaChart, Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { EnterpriseKpiCard, EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { useIsPhone } from "@/features/dashboard/use-responsive-date-range";
import { useLocale } from "@/lib/i18n";
import { formatDateTime, formatNumber } from "@/lib/utils/format";
import { bo, boErrorMessage, formatRupiah, type Insight } from "../api";
import { MiniStat } from "../mobile-ui";
import { SectionCard } from "../ui";

const SERIES = "#007aff";
const GRID = "rgba(0,0,0,0.06)";
const AXIS = { fontSize: 11, fill: "#8e8e93" };

function ChartTip({ active, payload, label, fmt }: { active?: boolean; payload?: { value: number }[]; label?: string; fmt: (v: number) => string }) {
  if (!active || !payload?.length) return null;
  return (
    <div className="rounded-lg border border-black/[0.08] bg-white px-3 py-2 text-[12px] shadow-lg">
      <p className="text-navy-500">{label}</p>
      <p className="font-semibold text-navy-900 tabular-nums">{fmt(payload[0].value)}</p>
    </div>
  );
}

const KIND_DOT: Record<string, string> = { merchant: "bg-emerald-500", payment: "bg-[#007aff]", ticket: "bg-amber-500", admin: "bg-[#5856d6]" };

export function DashboardView() {
  const { t, locale } = useLocale();
  const isPhone = useIsPhone();
  const q = useQuery({ queryKey: ["backoffice", "insight"], queryFn: () => bo<Insight>("/insight"), refetchInterval: 60_000 });
  const d = q.data;
  const s = d?.stats;
  const en = locale === "en";

  const shortRp = (n: number) =>
    n >= 1_000_000_000
      ? `${(n / 1e9).toFixed(1)}${en ? "B" : "M"}`
      : n >= 1_000_000
        ? `${(n / 1e6).toFixed(1)}${en ? "M" : "jt"}`
        : n >= 1000
          ? `${Math.round(n / 1000)}${en ? "k" : "rb"}`
          : String(n);
  const dayLabel = (v: string) => new Date(v + "T00:00:00").toLocaleDateString(en ? "en-GB" : "id-ID", { day: "numeric", month: "short" });
  const revenue = (d?.revenue_chart ?? []).map((p) => ({ ...p, label: dayLabel(p.day) }));
  const maxShare = Math.max(1, ...(d?.plan_shares ?? []).map((p) => p.count));
  const yWidth = isPhone ? 24 : 28;

  return (
    <div className="space-y-4 sm:space-y-0">
      <EnterprisePageHeader
        category="Backoffice"
        title={t("Dashboard Insight", "Insight Dashboard")}
        description={t(
          "Ringkasan merchant, langganan, pendapatan, dan aktivitas platform PROViO.",
          "Overview of PROViO merchants, subscriptions, revenue, and platform activity.",
        )}
        actions={
          <Button
            variant="outline"
            size="sm"
            className="h-9 gap-1.5 rounded-xl max-sm:h-10 max-sm:w-full"
            onClick={() => q.refetch()}
            loading={q.isFetching}
          >
            <RefreshCw className="h-3.5 w-3.5" /> {t("Muat ulang", "Refresh")}
          </Button>
        }
      />
      {q.isError && (
        <Alert tone="error" className="mb-4">
          {boErrorMessage(q.error)}
        </Alert>
      )}

      {/* Phones: revenue headline card with the 30-day trend. */}
      <section className="relative overflow-hidden rounded-[22px] bg-gradient-to-br from-[#0f172a] via-[#1e3a8a] to-[#5856d6] p-5 text-white shadow-[0_14px_34px_-16px_rgba(30,58,138,0.8)] sm:hidden">
        <div className="pointer-events-none absolute -top-16 -right-14 h-44 w-44 rounded-full bg-white/10 blur-2xl" />
        <p className="text-[12px] font-semibold tracking-[0.08em] text-white/70 uppercase">{t("MRR · pendapatan berulang", "MRR · recurring revenue")}</p>
        <p className="mt-1 truncate text-[34px] leading-none font-bold tracking-[-0.03em] tabular-nums">{s ? formatRupiah(s.mrr) : "—"}</p>
        <div className="mt-3 grid grid-cols-2 gap-3 text-[12px]">
          <div className="rounded-xl bg-white/10 px-3 py-2">
            <p className="text-white/65">{t("30 hari", "30 days")}</p>
            <p className="mt-0.5 truncate font-semibold tabular-nums">{s ? formatRupiah(s.revenue_30d) : "—"}</p>
          </div>
          <div className="rounded-xl bg-white/10 px-3 py-2">
            <p className="text-white/65">{t("Total", "All time")}</p>
            <p className="mt-0.5 truncate font-semibold tabular-nums">{s ? formatRupiah(s.revenue_total) : "—"}</p>
          </div>
        </div>
        <div className="-mx-1 mt-4 h-[56px]">
          <ResponsiveContainer width="100%" height="100%">
            <AreaChart data={revenue} margin={{ top: 2, right: 0, left: 0, bottom: 0 }}>
              <defs>
                <linearGradient id="boDashSpark" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor="#ffffff" stopOpacity={0.4} />
                  <stop offset="100%" stopColor="#ffffff" stopOpacity={0} />
                </linearGradient>
              </defs>
              <Area type="monotone" dataKey="revenue" stroke="#ffffff" strokeWidth={2} fill="url(#boDashSpark)" isAnimationActive={false} />
            </AreaChart>
          </ResponsiveContainer>
        </div>
      </section>

      {/* Phones: the other headline figures as a 2×2. */}
      <div className="grid grid-cols-2 gap-3 sm:hidden">
        <MiniStat
          icon={<Store className="h-4 w-4" />}
          tint="bg-[#007aff]/10 text-[#007aff]"
          label={t("Merchant", "Merchants")}
          value={s ? formatNumber(s.total_merchants) : "—"}
          note={s ? t("+{n} dalam 30 hari", "+{n} in 30 days", { n: formatNumber(s.new_merchants_30d) }) : undefined}
        />
        <MiniStat
          icon={<CreditCard className="h-4 w-4" />}
          tint="bg-[#34c759]/12 text-[#1f9d45]"
          label={t("Langganan aktif", "Active plans")}
          value={s ? formatNumber(s.active_subscriptions) : "—"}
          note={s ? t("{n} habis ≤ 7 hari", "{n} end ≤ 7 days", { n: formatNumber(s.expiring_in_7d) }) : undefined}
        />
        <MiniStat
          icon={<LifeBuoy className="h-4 w-4" />}
          tint={s && s.open_tickets > 0 ? "bg-[#ff9500]/12 text-[#c76f00]" : "bg-black/[0.05] text-navy-500"}
          label={t("Tiket terbuka", "Open tickets")}
          value={s ? formatNumber(s.open_tickets) : "—"}
          note={s ? t("CSAT {v}/5", "CSAT {v}/5", { v: s.avg_csat ? s.avg_csat.toFixed(1) : "—" }) : undefined}
        />
        <MiniStat
          icon={<LogIn className="h-4 w-4" />}
          tint="bg-[#5856d6]/10 text-[#5856d6]"
          label={t("Login 1 jam", "Logins, 1 hour")}
          value={s ? formatNumber(s.logins_last_hour) : "—"}
          note={s ? t("{n} sesi aktif", "{n} active sessions", { n: formatNumber(s.active_session_users) }) : undefined}
        />
      </div>

      {/* From sm up: the KPI row. */}
      <div className="hidden grid-cols-2 gap-3 sm:grid xl:grid-cols-4">
        <EnterpriseKpiCard
          label={t("Total Merchant", "Total Merchants")}
          value={s ? formatNumber(s.total_merchants) : "—"}
          subtext={
            s
              ? t("{a} aktif · {b} ditangguhkan", "{a} active · {b} suspended", {
                  a: formatNumber(s.active_merchants),
                  b: formatNumber(s.suspended_merchants),
                })
              : undefined
          }
          trend={s ? t("+{n} / 30 hari", "+{n} / 30 days", { n: formatNumber(s.new_merchants_30d) }) : undefined}
          icon={<Store className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={t("Langganan Aktif", "Active Subscriptions")}
          value={s ? formatNumber(s.active_subscriptions) : "—"}
          subtext={
            s
              ? t("{a} trial · {b} habis ≤ 7 hari", "{a} trial · {b} end ≤ 7 days", {
                  a: formatNumber(s.trial_subscriptions),
                  b: formatNumber(s.expiring_in_7d),
                })
              : undefined
          }
          icon={<CreditCard className="h-4 w-4" />}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label={t("MRR (Pendapatan Berulang)", "MRR (Recurring Revenue)")}
          value={s ? formatRupiah(s.mrr) : "—"}
          subtext={
            s
              ? t("30 hari: {a} · total {b}", "30 days: {a} · all time {b}", { a: formatRupiah(s.revenue_30d), b: formatRupiah(s.revenue_total) })
              : undefined
          }
          icon={<Wallet className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={t("Tiket Terbuka", "Open Tickets")}
          value={s ? formatNumber(s.open_tickets) : "—"}
          subtext={
            s
              ? t("{a} pembayaran menunggu · CSAT {b}/5", "{a} payments pending · CSAT {b}/5", {
                  a: formatNumber(s.pending_payments),
                  b: s.avg_csat ? s.avg_csat.toFixed(1) : "—",
                })
              : undefined
          }
          icon={<LifeBuoy className="h-4 w-4" />}
          tone={s && s.open_tickets > 0 ? "amber" : "default"}
        />
      </div>

      <div className="grid grid-cols-1 gap-4 sm:mt-4 xl:grid-cols-3">
        <SectionCard
          title={t("Pendapatan harian (30 hari)", "Daily revenue (30 days)")}
          description={t("Transaksi berstatus lunas, per tanggal pembayaran.", "Paid transactions, by payment date.")}
          className="xl:col-span-2"
        >
          <div className="h-[200px] sm:h-[240px]">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={revenue} margin={{ top: 4, right: 4, left: isPhone ? -6 : 0, bottom: 0 }} barCategoryGap={2}>
                <CartesianGrid vertical={false} stroke={GRID} />
                <XAxis dataKey="label" tick={AXIS} tickLine={false} axisLine={false} interval="preserveStartEnd" minTickGap={isPhone ? 36 : 24} />
                <YAxis tick={AXIS} tickLine={false} axisLine={false} tickFormatter={shortRp} width={isPhone ? 40 : 48} />
                <Tooltip cursor={{ fill: "rgba(0,122,255,0.06)" }} content={<ChartTip fmt={formatRupiah} />} />
                <Bar dataKey="revenue" fill={SERIES} radius={[4, 4, 0, 0]} maxBarSize={18} />
              </BarChart>
            </ResponsiveContainer>
          </div>
        </SectionCard>

        <SectionCard
          title={t("Sebaran paket aktif", "Active plan mix")}
          description={t("Jumlah merchant per paket (aktif & trial).", "Merchants per plan (active & trial).")}
        >
          <ul className="space-y-3">
            {(d?.plan_shares ?? []).map((p) => (
              <li key={p.plan_name}>
                <div className="mb-1 flex justify-between text-[12.5px]">
                  <span className="font-medium text-navy-900">{p.plan_name}</span>
                  <span className="text-navy-500 tabular-nums">{t("{n} merchant", "{n} merchants", { n: formatNumber(p.count) })}</span>
                </div>
                <div className="h-2 rounded-full bg-surface">
                  <div
                    className="h-2 rounded-full bg-gradient-to-r from-[#007aff] to-[#5856d6]"
                    style={{ width: `${(p.count / maxShare) * 100}%`, minWidth: p.count ? 6 : 0 }}
                  />
                </div>
              </li>
            ))}
            {d && (d.plan_shares ?? []).length === 0 && <p className="text-[13px] text-navy-500">{t("Belum ada paket.", "No plans yet.")}</p>}
          </ul>
        </SectionCard>

        <SectionCard title={t("Merchant baru per hari (30 hari)", "New merchants per day (30 days)")}>
          <div className="h-[160px] sm:h-[180px]">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={revenue} margin={{ top: 4, right: 4, left: isPhone ? -8 : 0, bottom: 0 }} barCategoryGap={2}>
                <CartesianGrid vertical={false} stroke={GRID} />
                <XAxis dataKey="label" tick={AXIS} tickLine={false} axisLine={false} interval="preserveStartEnd" minTickGap={isPhone ? 36 : 24} />
                <YAxis tick={AXIS} tickLine={false} axisLine={false} allowDecimals={false} width={yWidth} />
                <Tooltip
                  cursor={{ fill: "rgba(0,122,255,0.06)" }}
                  content={<ChartTip fmt={(v) => t("{n} merchant", "{n} merchants", { n: formatNumber(v) })} />}
                />
                <Bar dataKey="new_merchants" fill="#34c759" radius={[4, 4, 0, 0]} maxBarSize={14} />
              </BarChart>
            </ResponsiveContainer>
          </div>
        </SectionCard>

        <SectionCard
          title={t("Login merchant per jam (24 jam)", "Merchant logins per hour (24 hours)")}
          description={
            s
              ? t("{a} user punya sesi aktif · {b} login dalam 1 jam terakhir", "{a} users with an active session · {b} logins in the last hour", {
                  a: formatNumber(s.active_session_users),
                  b: formatNumber(s.logins_last_hour),
                })
              : undefined
          }
          className="xl:col-span-2"
        >
          <div className="h-[160px] sm:h-[180px]">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={d?.login_chart ?? []} margin={{ top: 4, right: 4, left: isPhone ? -8 : 0, bottom: 0 }}>
                <defs>
                  <linearGradient id="boLogins" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stopColor="#5856d6" stopOpacity={0.18} />
                    <stop offset="100%" stopColor="#5856d6" stopOpacity={0} />
                  </linearGradient>
                </defs>
                <CartesianGrid vertical={false} stroke={GRID} />
                <XAxis dataKey="hour" tick={AXIS} tickLine={false} axisLine={false} interval="preserveStartEnd" minTickGap={isPhone ? 36 : 28} />
                <YAxis tick={AXIS} tickLine={false} axisLine={false} allowDecimals={false} width={yWidth} />
                <Tooltip cursor={{ stroke: "rgba(0,0,0,0.2)" }} content={<ChartTip fmt={(v) => t("{n} login", "{n} logins", { n: formatNumber(v) })} />} />
                <Area type="monotone" dataKey="logins" stroke="#5856d6" strokeWidth={2} fill="url(#boLogins)" activeDot={{ r: 4, strokeWidth: 2, stroke: "#fff" }} />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        </SectionCard>
      </div>

      <SectionCard
        title={t("Aktivitas terbaru", "Recent activity")}
        description={t("Merchant baru, pembayaran, tiket, dan tindakan admin.", "New merchants, payments, tickets, and admin actions.")}
        className="sm:mt-4"
      >
        <ul className="divide-y divide-line">
          {(d?.activities ?? []).map((a, i) => (
            <li key={i} className="flex items-start gap-3 py-2.5">
              <span className={`mt-1.5 h-2 w-2 shrink-0 rounded-full ${KIND_DOT[a.kind] ?? "bg-slate-400"}`} />
              <div className="min-w-0 flex-1">
                <div className="flex items-baseline justify-between gap-3">
                  <p className="min-w-0 text-[13px] font-medium text-navy-900 max-sm:line-clamp-2">{a.title}</p>
                  <span className="hidden shrink-0 text-[11.5px] text-navy-500 sm:inline">{formatDateTime(a.created_at)}</span>
                </div>
                <p className="truncate text-[12px] text-navy-500">{a.detail}</p>
                <p className="mt-0.5 text-[11px] text-navy-400 sm:hidden">{formatDateTime(a.created_at)}</p>
              </div>
            </li>
          ))}
          {d && (d.activities ?? []).length === 0 && (
            <li className="flex items-center gap-2 py-6 text-[13px] text-navy-500">
              <Activity className="h-4 w-4" /> {t("Belum ada aktivitas.", "No activity yet.")}
            </li>
          )}
        </ul>
      </SectionCard>
      <p className="flex items-start gap-1.5 text-[11.5px] text-navy-500 sm:mt-3">
        {s ? <Users className="mt-px h-3.5 w-3.5 shrink-0" /> : <TrendingUp className="mt-px h-3.5 w-3.5 shrink-0" />}
        <span>
          {s ? t("{n} user merchant aktif terdaftar.", "{n} active merchant users registered.", { n: formatNumber(s.total_users) }) + " " : ""}
          {t("Data diperbarui otomatis setiap menit.", "Data refreshes automatically every minute.")}
        </span>
      </p>
    </div>
  );
}
