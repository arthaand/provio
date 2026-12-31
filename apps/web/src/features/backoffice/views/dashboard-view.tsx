"use client";

import { useQuery } from "@tanstack/react-query";
import { Activity, CreditCard, LifeBuoy, RefreshCw, Store, Users, Wallet } from "lucide-react";
import { Area, AreaChart, Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { EnterpriseKpiCard, EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { formatDateTime, formatNumber } from "@/lib/utils/format";
import { bo, boErrorMessage, formatRupiah, type Insight } from "../api";
import { SectionCard } from "../ui";

const SERIES = "#007aff";
const GRID = "rgba(0,0,0,0.06)";
const AXIS = { fontSize: 11, fill: "#8e8e93" };

const shortRp = (n: number) =>
  n >= 1_000_000_000 ? `${(n / 1e9).toFixed(1)}M` : n >= 1_000_000 ? `${(n / 1e6).toFixed(1)}jt` : n >= 1000 ? `${Math.round(n / 1000)}rb` : String(n);
const dayLabel = (d: string) => new Date(d + "T00:00:00").toLocaleDateString("id-ID", { day: "numeric", month: "short" });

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
  const q = useQuery({ queryKey: ["backoffice", "insight"], queryFn: () => bo<Insight>("/insight"), refetchInterval: 60_000 });
  const d = q.data;
  const s = d?.stats;

  const revenue = (d?.revenue_chart ?? []).map((p) => ({ ...p, label: dayLabel(p.day) }));
  const maxShare = Math.max(1, ...(d?.plan_shares ?? []).map((p) => p.count));

  return (
    <div>
      <EnterprisePageHeader
        category="Backoffice"
        title="Dashboard Insight"
        description="Ringkasan merchant, langganan, pendapatan, dan aktivitas platform PROViO."
        actions={
          <Button variant="outline" size="sm" onClick={() => q.refetch()} loading={q.isFetching}>
            <RefreshCw className="h-3.5 w-3.5" /> Muat ulang
          </Button>
        }
      />
      {q.isError && (
        <Alert tone="error" className="mb-4">
          {boErrorMessage(q.error)}
        </Alert>
      )}

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <EnterpriseKpiCard
          label="Total Merchant"
          value={s ? formatNumber(s.total_merchants) : "—"}
          subtext={s ? `${formatNumber(s.active_merchants)} aktif · ${formatNumber(s.suspended_merchants)} ditangguhkan` : undefined}
          trend={s ? `+${formatNumber(s.new_merchants_30d)} / 30 hari` : undefined}
          icon={<Store className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Langganan Aktif"
          value={s ? formatNumber(s.active_subscriptions) : "—"}
          subtext={s ? `${formatNumber(s.trial_subscriptions)} trial · ${formatNumber(s.expiring_in_7d)} habis ≤ 7 hari` : undefined}
          icon={<CreditCard className="h-4 w-4" />}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label="MRR (Pendapatan Berulang)"
          value={s ? formatRupiah(s.mrr) : "—"}
          subtext={s ? `30 hari: ${formatRupiah(s.revenue_30d)} · total ${formatRupiah(s.revenue_total)}` : undefined}
          icon={<Wallet className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Tiket Terbuka"
          value={s ? formatNumber(s.open_tickets) : "—"}
          subtext={s ? `${formatNumber(s.pending_payments)} pembayaran menunggu · CSAT ${s.avg_csat ? s.avg_csat.toFixed(1) : "—"}/5` : undefined}
          icon={<LifeBuoy className="h-4 w-4" />}
          tone={s && s.open_tickets > 0 ? "amber" : "default"}
        />
      </div>

      <div className="mt-4 grid grid-cols-1 gap-4 xl:grid-cols-3">
        <SectionCard title="Pendapatan harian (30 hari)" description="Transaksi berstatus lunas, per tanggal pembayaran." className="xl:col-span-2">
          <div className="h-[240px]">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={revenue} margin={{ top: 4, right: 4, left: 0, bottom: 0 }} barCategoryGap={2}>
                <CartesianGrid vertical={false} stroke={GRID} />
                <XAxis dataKey="label" tick={AXIS} tickLine={false} axisLine={false} interval="preserveStartEnd" minTickGap={24} />
                <YAxis tick={AXIS} tickLine={false} axisLine={false} tickFormatter={shortRp} width={48} />
                <Tooltip cursor={{ fill: "rgba(0,122,255,0.06)" }} content={<ChartTip fmt={formatRupiah} />} />
                <Bar dataKey="revenue" fill={SERIES} radius={[4, 4, 0, 0]} maxBarSize={18} />
              </BarChart>
            </ResponsiveContainer>
          </div>
        </SectionCard>

        <SectionCard title="Sebaran paket aktif" description="Jumlah merchant per paket (aktif & trial).">
          <ul className="space-y-3">
            {(d?.plan_shares ?? []).map((p) => (
              <li key={p.plan_name}>
                <div className="mb-1 flex justify-between text-[12.5px]">
                  <span className="font-medium text-navy-900">{p.plan_name}</span>
                  <span className="text-navy-500 tabular-nums">{formatNumber(p.count)} merchant</span>
                </div>
                <div className="h-2 rounded-full bg-surface">
                  <div className="h-2 rounded-full bg-[#007aff]" style={{ width: `${(p.count / maxShare) * 100}%`, minWidth: p.count ? 6 : 0 }} />
                </div>
              </li>
            ))}
            {d && (d.plan_shares ?? []).length === 0 && <p className="text-[13px] text-navy-500">Belum ada paket.</p>}
          </ul>
        </SectionCard>

        <SectionCard title="Merchant baru per hari (30 hari)">
          <div className="h-[180px]">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={revenue} margin={{ top: 4, right: 4, left: 0, bottom: 0 }} barCategoryGap={2}>
                <CartesianGrid vertical={false} stroke={GRID} />
                <XAxis dataKey="label" tick={AXIS} tickLine={false} axisLine={false} interval="preserveStartEnd" minTickGap={24} />
                <YAxis tick={AXIS} tickLine={false} axisLine={false} allowDecimals={false} width={28} />
                <Tooltip cursor={{ fill: "rgba(0,122,255,0.06)" }} content={<ChartTip fmt={(v) => `${formatNumber(v)} merchant`} />} />
                <Bar dataKey="new_merchants" fill={SERIES} radius={[4, 4, 0, 0]} maxBarSize={14} />
              </BarChart>
            </ResponsiveContainer>
          </div>
        </SectionCard>

        <SectionCard
          title="Login merchant per jam (24 jam)"
          description={s ? `${formatNumber(s.active_session_users)} user punya sesi aktif · ${formatNumber(s.logins_last_hour)} login dalam 1 jam terakhir` : undefined}
          className="xl:col-span-2"
        >
          <div className="h-[180px]">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={d?.login_chart ?? []} margin={{ top: 4, right: 4, left: 0, bottom: 0 }}>
                <defs>
                  <linearGradient id="boLogins" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stopColor={SERIES} stopOpacity={0.18} />
                    <stop offset="100%" stopColor={SERIES} stopOpacity={0} />
                  </linearGradient>
                </defs>
                <CartesianGrid vertical={false} stroke={GRID} />
                <XAxis dataKey="hour" tick={AXIS} tickLine={false} axisLine={false} interval="preserveStartEnd" minTickGap={28} />
                <YAxis tick={AXIS} tickLine={false} axisLine={false} allowDecimals={false} width={28} />
                <Tooltip cursor={{ stroke: "rgba(0,0,0,0.2)" }} content={<ChartTip fmt={(v) => `${formatNumber(v)} login`} />} />
                <Area type="monotone" dataKey="logins" stroke={SERIES} strokeWidth={2} fill="url(#boLogins)" activeDot={{ r: 4, strokeWidth: 2, stroke: "#fff" }} />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        </SectionCard>
      </div>

      <SectionCard title="Aktivitas terbaru" description="Merchant baru, pembayaran, tiket, dan tindakan admin." className="mt-4">
        <ul className="divide-y divide-line">
          {(d?.activities ?? []).map((a, i) => (
            <li key={i} className="flex items-start gap-3 py-2.5">
              <span className={`mt-1.5 h-2 w-2 shrink-0 rounded-full ${KIND_DOT[a.kind] ?? "bg-slate-400"}`} />
              <div className="min-w-0 flex-1">
                <p className="text-[13px] font-medium text-navy-900">{a.title}</p>
                <p className="truncate text-[12px] text-navy-500">{a.detail}</p>
              </div>
              <span className="shrink-0 text-[11.5px] text-navy-500">{formatDateTime(a.created_at)}</span>
            </li>
          ))}
          {d && (d.activities ?? []).length === 0 && (
            <li className="flex items-center gap-2 py-6 text-[13px] text-navy-500">
              <Activity className="h-4 w-4" /> Belum ada aktivitas.
            </li>
          )}
        </ul>
      </SectionCard>
      <p className="mt-3 flex items-center gap-1.5 text-[11.5px] text-navy-500">
        <Users className="h-3.5 w-3.5" /> {s ? `${formatNumber(s.total_users)} user merchant aktif terdaftar.` : ""} Data diperbarui otomatis setiap menit.
      </p>
    </div>
  );
}
