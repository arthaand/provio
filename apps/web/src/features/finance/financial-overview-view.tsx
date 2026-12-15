"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowDownRight,
  ArrowLeftRight,
  ArrowRight,
  ArrowUpRight,
  Building2,
  CreditCard,
  Download,
  FileBarChart2,
  Landmark,
  Lightbulb,
  Plus,
  RefreshCw,
  Search,
  ShieldCheck,
  TrendingUp,
  Wallet,
} from "lucide-react";
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Legend,
  Pie,
  PieChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { DateRangeSelect, dateRangeBounds, monthsOf } from "@/components/enterprise/date-range-filter";
import { EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { api } from "@/lib/api/client";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";

type MetricWithTrend = {
  current: number;
  previous: number;
  growth_pct: number;
  trend: "UP" | "DOWN" | "FLAT";
  positive: boolean;
};

type FinancialOverviewResponse = {
  period_from: string;
  period_to: string;
  prev_period_from: string;
  prev_period_to: string;
  days: number;
  revenue: MetricWithTrend;
  expenses: MetricWithTrend;
  gross_profit: MetricWithTrend;
  operating_profit: MetricWithTrend;
  net_profit: MetricWithTrend;
  net_margin_pct: MetricWithTrend;
  total_assets: number;
  current_assets: number;
  fixed_assets: number;
  intangible_assets: number;
  inventory_value: number;
  receivables_value: number;
  total_liabilities: number;
  current_liabilities: number;
  non_current_liabilities: number;
  overdue_liabilities: number;
  total_equity: number;
  retained_earnings: number;
  owner_capital: number;
  working_capital: number;
  total_cash_bank: number;
  available_cash: number;
  reserved_cash: number;
  pending_settlement: number;
  opening_cash_balance: number;
  cash_inflow: number;
  cash_outflow: number;
  net_cash_flow: number;
  operating_cash_flow: number;
  investing_cash_flow: number;
  financing_cash_flow: number;
  cash_burn_rate_monthly: number;
  cash_runway_months: number;
  minimum_cash_reserve: number;
  daily_performance: Array<{
    date: string;
    net_sales: number;
    cogs: number;
    marketplace_fees: number;
    ad_spend: number;
    operating_costs: number;
    net_profit: number;
  }>;
  expense_breakdown: Array<{ label: string; value: number }>;
  cash_monthly_trend: Array<{ period: string; inflow: number; outflow: number; net: number; position: number }>;
  health_score: number;
  health_ratios: Array<{
    name: string;
    group: string;
    value: number;
    unit: string;
    target: string;
    status: "HEALTHY" | "WARNING" | "CRITICAL";
    interpretation: string;
  }>;
  alerts_insights: Array<{
    kind: "ALERT" | "INSIGHT";
    priority: "CRITICAL" | "HIGH" | "MEDIUM" | "LOW";
    title: string;
    financial_impact: string;
    supporting_data: string;
    action: string;
    href: string;
  }>;
  recent_activities: Array<{
    id: string;
    date: string;
    description: string;
    category: string;
    type: string;
    amount: number;
    account: string;
    status: string;
  }>;
  cache_hit?: boolean;
};

const PIE_COLORS = ["#2563EB", "#0EA5E9", "#F59E0B", "#6366F1", "#10B981"];

function exportCSV(filename: string, headers: string[], rows: Array<Array<string | number>>) {
  const esc = (v: string | number) => `"${String(v ?? "").replace(/"/g, '""')}"`;
  const csv = [headers.map(esc).join(","), ...rows.map((r) => r.map(esc).join(","))].join("\n");
  const blob = new Blob([csv], { type: "text/csv;charset=utf-8;" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

function TrendBadge({ m, isPercent }: { m: MetricWithTrend; isPercent?: boolean }) {
  const cls =
    m.trend === "FLAT"
      ? "bg-slate-100 text-slate-600"
      : m.positive
        ? "bg-emerald-50 text-emerald-700"
        : "bg-rose-50 text-rose-700";
  return (
    <span className={`inline-flex items-center gap-0.5 rounded-full px-2 py-0.5 text-[11px] font-semibold ${cls}`}>
      {m.trend === "UP" ? <ArrowUpRight className="h-3 w-3" /> : m.trend === "DOWN" ? <ArrowDownRight className="h-3 w-3" /> : null}
      {m.growth_pct > 0 ? "+" : ""}
      {m.growth_pct}%{isPercent ? " pts" : ""}
    </span>
  );
}

export function FinancialOverviewView() {
  const { selectedStoreScope } = useSellerStores();
  const [dateRange, setDateRange] = useState<string>("LAST_30_DAYS");
  const months = useMemo(() => monthsOf([]), []);
  const [forceRefreshTick, setForceRefreshTick] = useState(0);

  // Forecast controls
  const [forecastDays, setForecastDays] = useState(30);
  const [scenario, setScenario] = useState<"OPTIMISTIC" | "NORMAL" | "PESSIMISTIC">("NORMAL");

  // Recent activities filters
  const [actSearch, setActSearch] = useState("");
  const [actType, setActType] = useState("ALL");
  const [actPage, setActPage] = useState(1);
  const pageSize = 10;

  const bounds = useMemo(() => dateRangeBounds(dateRange), [dateRange]);

  const { data, isLoading, isFetching, error } = useQuery({
    queryKey: ["finance-executive-overview", selectedStoreScope, bounds.from, bounds.to, forceRefreshTick],
    queryFn: () =>
      api<FinancialOverviewResponse>("/finance/financial-overview", {
        query: {
          from: bounds.from,
          to: bounds.to,
          ...(forceRefreshTick > 0 ? { refresh: "1" } : {}),
        },
      }),
    staleTime: 60_000,
  });

  const dailyChart = useMemo(() => {
    return (data?.daily_performance ?? []).map((d) => ({
      date: d.date.slice(5),
      revenue: Math.round(d.net_sales),
      expenses: Math.round(d.cogs + d.marketplace_fees + d.ad_spend + d.operating_costs),
      netProfit: Math.round(d.net_profit),
    }));
  }, [data]);

  const forecast = useMemo(() => {
    if (!data || data.days <= 0) return null;
    const revMult = scenario === "OPTIMISTIC" ? 1.15 : scenario === "PESSIMISTIC" ? 0.82 : 1.0;
    const expMult = scenario === "OPTIMISTIC" ? 0.95 : scenario === "PESSIMISTIC" ? 1.1 : 1.0;
    const scale = forecastDays / data.days;
    const expRev = Math.round(data.revenue.current * scale * revMult);
    const expExp = Math.round(data.expenses.current * scale * expMult);
    const expNet = expRev - expExp;
    const dailyCashNet = (data.net_cash_flow / data.days) * (scenario === "OPTIMISTIC" ? 1.15 : scenario === "PESSIMISTIC" ? 0.75 : 1.0);
    const expCash = Math.round(data.available_cash + dailyCashNet * forecastDays + data.pending_settlement);
    return {
      expectedRevenue: expRev,
      expectedExpenses: expExp,
      expectedNetProfit: expNet,
      expectedCashPosition: expCash,
      shortfall: expCash < data.minimum_cash_reserve ? data.minimum_cash_reserve - expCash : 0,
    };
  }, [data, forecastDays, scenario]);

  const filteredActivities = useMemo(() => {
    const q = actSearch.trim().toLowerCase();
    return (data?.recent_activities ?? []).filter((a) => {
      if (actType !== "ALL" && a.type !== actType) return false;
      if (q && !`${a.id} ${a.description} ${a.category} ${a.account}`.toLowerCase().includes(q)) return false;
      return true;
    });
  }, [data, actSearch, actType]);

  const pagedActivities = filteredActivities.slice((actPage - 1) * pageSize, actPage * pageSize);
  const totalPages = Math.max(1, Math.ceil(filteredActivities.length / pageSize));

  return (
    <div className="space-y-6 pb-12">
      <EnterprisePageHeader
        category="PROVIO FINANCE · EXECUTIVE COMMAND CENTER"
        title="Financial Overview"
        description="Gambaran menyeluruh kondisi keuangan perusahaan secara real-time: profitabilitas, aset, kewajiban, ekuitas, posisi kas, kesehatan rasio, dan proyeksi keuangan."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {data?.cache_hit && (
              <span className="hidden sm:inline-flex items-center rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-1 text-[11px] font-medium text-emerald-700">
                Redis Cached
              </span>
            )}
            <DateRangeSelect value={dateRange} onChange={setDateRange} months={months} />
            <button
              type="button"
              onClick={() => setForceRefreshTick((t) => t + 1)}
              className="inline-flex items-center gap-1.5 rounded-xl border border-[#E6ECF5] bg-white px-3 py-2 text-[12px] font-medium text-[#334155] hover:bg-[#F8FAFC]"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${isFetching ? "animate-spin" : ""}`} />
              Refresh
            </button>
          </div>
        }
      />

      {/* Quick Actions Bar */}
      <div className="flex flex-wrap gap-2">
        {[
          { label: "Record Inflow", href: "/finance/cash-flow?tab=inflow", icon: Plus, primary: true },
          { label: "Record Expense", href: "/finance/expenses", icon: Plus },
          { label: "Add Asset", href: "/finance/assets?tab=fixed", icon: Landmark },
          { label: "Record Liability", href: "/finance/liabilities?tab=ap", icon: CreditCard },
          { label: "Transfer Funds", href: "/finance/cash-flow?tab=position", icon: ArrowLeftRight },
          { label: "Profit & Loss", href: "/finance/profit-loss", icon: FileBarChart2 },
          { label: "Profit Management", href: "/finance/profit-management", icon: TrendingUp },
        ].map((qa) => (
          <Link
            key={qa.label}
            href={qa.href}
            className={`inline-flex items-center gap-1.5 rounded-xl px-3 py-1.5 text-[12px] font-medium transition ${
              qa.primary
                ? "bg-[#2563EB] text-white shadow-xs hover:bg-[#1D4ED8]"
                : "border border-[#E6ECF5] bg-white text-[#334155] hover:bg-[#F8FAFC]"
            }`}
          >
            <qa.icon className="h-3.5 w-3.5" />
            {qa.label}
          </Link>
        ))}
      </div>

      {isLoading ? (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-10 text-center text-[13px] text-[#64748B]">
          Mengagregasi data seluruh modul Finance...
        </div>
      ) : error ? (
        <div className="rounded-2xl border border-rose-200 bg-rose-50 p-5 text-[13px] text-rose-700">
          Gagal memuat Financial Overview: {(error as Error).message}
        </div>
      ) : null}

      {!isLoading && data && (
        <>
          {/* 1. FINANCIAL SUMMARY KPI CARDS */}
          <section className="space-y-3">
            <div className="flex items-center justify-between">
              <h2 className="text-[14px] font-semibold text-[#0F172A]">1. Financial Summary</h2>
              <span className="text-[11.5px] text-[#64748B]">
                Periode {data.period_from} s/d {data.period_to} vs {data.prev_period_from} s/d {data.prev_period_to}
              </span>
            </div>

            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
              {/* Profitability */}
              <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-2xs">
                <div className="flex items-center justify-between">
                  <p className="text-[11.5px] font-medium text-[#64748B]">Total Revenue</p>
                  <TrendBadge m={data.revenue} />
                </div>
                <p className="mt-1.5 text-[20px] font-bold text-[#0F172A]">{formatIDR(data.revenue.current)}</p>
                <p className="mt-1 text-[11px] text-[#94A3B8]">Prev: {formatIDR(data.revenue.previous)}</p>
              </div>

              <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-2xs">
                <div className="flex items-center justify-between">
                  <p className="text-[11.5px] font-medium text-[#64748B]">Total Expenses</p>
                  <TrendBadge m={data.expenses} />
                </div>
                <p className="mt-1.5 text-[20px] font-bold text-[#0F172A]">{formatIDR(data.expenses.current)}</p>
                <p className="mt-1 text-[11px] text-[#94A3B8]">Prev: {formatIDR(data.expenses.previous)}</p>
              </div>

              <div className="rounded-2xl border border-blue-200 bg-blue-50/50 p-4 shadow-2xs">
                <div className="flex items-center justify-between">
                  <p className="text-[11.5px] font-medium text-[#1D4ED8]">Net Profit</p>
                  <TrendBadge m={data.net_profit} />
                </div>
                <p className="mt-1.5 text-[20px] font-bold text-[#1D4ED8]">{formatIDR(data.net_profit.current)}</p>
                <p className="mt-1 text-[11px] text-[#475569]">Margin: <strong>{data.net_margin_pct.current}%</strong> (Prev {data.net_margin_pct.previous}%)</p>
              </div>

              <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-2xs">
                <div className="flex items-center justify-between">
                  <p className="text-[11.5px] font-medium text-[#64748B]">Gross Profit</p>
                  <TrendBadge m={data.gross_profit} />
                </div>
                <p className="mt-1.5 text-[20px] font-bold text-[#0F172A]">{formatIDR(data.gross_profit.current)}</p>
                <p className="mt-1 text-[11px] text-[#94A3B8]">Prev: {formatIDR(data.gross_profit.previous)}</p>
              </div>

              {/* Financial Position & Liquidity */}
              <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-2xs">
                <p className="text-[11.5px] font-medium text-[#64748B]">Total Assets</p>
                <p className="mt-1.5 text-[19px] font-bold text-[#0F172A]">{formatIDR(data.total_assets)}</p>
                <p className="mt-1 text-[11px] text-[#64748B]">Current: {formatIDRCompact(data.current_assets)} · Fixed: {formatIDRCompact(data.fixed_assets)}</p>
              </div>

              <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-2xs">
                <p className="text-[11.5px] font-medium text-[#64748B]">Total Liabilities</p>
                <p className="mt-1.5 text-[19px] font-bold text-[#0F172A]">{formatIDR(data.total_liabilities)}</p>
                <p className="mt-1 text-[11px] text-[#64748B]">Overdue: <span className={data.overdue_liabilities > 0 ? "font-semibold text-rose-600" : ""}>{formatIDR(data.overdue_liabilities)}</span></p>
              </div>

              <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-2xs">
                <p className="text-[11.5px] font-medium text-[#64748B]">Total Equity (Net Asset Value)</p>
                <p className="mt-1.5 text-[19px] font-bold text-emerald-700">{formatIDR(data.total_equity)}</p>
                <p className="mt-1 text-[11px] text-[#64748B]">Working Capital: {formatIDRCompact(data.working_capital)}</p>
              </div>

              <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-2xs">
                <p className="text-[11.5px] font-medium text-[#64748B]">Available Cash &amp; Net Cash Flow</p>
                <p className="mt-1.5 text-[19px] font-bold text-[#0F172A]">{formatIDR(data.available_cash)}</p>
                <p className="mt-1 text-[11px] text-[#64748B]">Net CF: {formatIDRCompact(data.net_cash_flow)} · Pending: {formatIDRCompact(data.pending_settlement)}</p>
              </div>
            </div>
          </section>

          {/* 2. FINANCIAL PERFORMANCE CHARTS */}
          <section className="grid grid-cols-1 gap-4 lg:grid-cols-3">
            <div className="lg:col-span-2 rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
              <div className="flex items-center justify-between">
                <div>
                  <h3 className="text-[14px] font-semibold text-[#0F172A]">2. Financial Performance — Revenue, Expenses &amp; Net Profit</h3>
                  <p className="text-[11.5px] text-[#64748B]">Tren performa harian selama periode berjalan</p>
                </div>
                <Link href="/finance/profit-loss" className="inline-flex items-center gap-1 text-[12px] font-medium text-[#2563EB] hover:underline">
                  Detail P&amp;L <ArrowRight className="h-3.5 w-3.5" />
                </Link>
              </div>
              <div className="mt-4 h-[250px]">
                <ResponsiveContainer width="100%" height="100%">
                  <AreaChart data={dailyChart}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#E2E8F0" />
                    <XAxis dataKey="date" tick={{ fontSize: 11 }} />
                    <YAxis tickFormatter={(v) => formatIDRCompact(v)} tick={{ fontSize: 11 }} />
                    <Tooltip formatter={(v: number) => formatIDR(v)} />
                    <Legend />
                    <Area type="monotone" dataKey="revenue" name="Revenue" stroke="#2563EB" fill="#DBEAFE" strokeWidth={2} />
                    <Area type="monotone" dataKey="expenses" name="Expenses" stroke="#F59E0B" fill="#FEF3C7" strokeWidth={1.5} />
                    <Area type="monotone" dataKey="netProfit" name="Net Profit" stroke="#10B981" fill="#D1FAE5" strokeWidth={2} />
                  </AreaChart>
                </ResponsiveContainer>
              </div>
            </div>

            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Expense Breakdown</h3>
              <p className="text-[11.5px] text-[#64748B]">Distribusi struktur biaya utama</p>
              <div className="mt-3 h-[210px]">
                <ResponsiveContainer width="100%" height="100%">
                  <PieChart>
                    <Pie data={data.expense_breakdown} dataKey="value" nameKey="label" cx="50%" cy="50%" outerRadius={75}>
                      {data.expense_breakdown.map((_, idx) => <Cell key={idx} fill={PIE_COLORS[idx % PIE_COLORS.length]} />)}
                    </Pie>
                    <Tooltip formatter={(v: number) => formatIDR(v)} />
                  </PieChart>
                </ResponsiveContainer>
              </div>
              <div className="mt-2 space-y-1 text-[11.5px]">
                {data.expense_breakdown.map((e, i) => (
                  <div key={e.label} className="flex items-center justify-between">
                    <span className="flex items-center gap-1.5 text-[#475569]">
                      <span className="h-2.5 w-2.5 rounded-full" style={{ background: PIE_COLORS[i % PIE_COLORS.length] }} />
                      {e.label}
                    </span>
                    <span className="font-semibold text-[#0F172A]">{formatIDRCompact(e.value)}</span>
                  </div>
                ))}
              </div>
            </div>
          </section>

          {/* 3. ASSETS = LIABILITIES + EQUITY & 4. CASH POSITION */}
          <section className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            {/* Balance Sheet Equation */}
            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs space-y-4">
              <div className="flex items-center justify-between">
                <div>
                  <h3 className="text-[14px] font-semibold text-[#0F172A]">3. Assets = Liabilities + Equity</h3>
                  <p className="text-[11.5px] text-[#64748B]">Persamaan neraca real-time dari Asset, Liability, &amp; Profit Management</p>
                </div>
                <div className="flex gap-2 text-[11.5px]">
                  <Link href="/finance/assets" className="text-[#2563EB] hover:underline">Assets</Link>
                  <span className="text-[#CBD5E1]">·</span>
                  <Link href="/finance/liabilities" className="text-[#2563EB] hover:underline">Liabilities</Link>
                </div>
              </div>

              <div className="grid grid-cols-3 gap-2 text-center">
                <div className="rounded-xl border border-blue-200 bg-blue-50/50 p-3">
                  <p className="text-[11px] font-medium text-[#1D4ED8]">Total Assets</p>
                  <p className="mt-1 text-[15px] font-bold text-[#0F172A]">{formatIDRCompact(data.total_assets)}</p>
                </div>
                <div className="rounded-xl border border-rose-200 bg-rose-50/40 p-3">
                  <p className="text-[11px] font-medium text-rose-700">Liabilities</p>
                  <p className="mt-1 text-[15px] font-bold text-[#0F172A]">{formatIDRCompact(data.total_liabilities)}</p>
                </div>
                <div className="rounded-xl border border-emerald-200 bg-emerald-50/40 p-3">
                  <p className="text-[11px] font-medium text-emerald-700">Equity</p>
                  <p className="mt-1 text-[15px] font-bold text-[#0F172A]">{formatIDRCompact(data.total_equity)}</p>
                </div>
              </div>

              <div className="grid grid-cols-2 gap-3 text-[12px] pt-1">
                <div className="space-y-1.5 rounded-xl bg-[#F8FAFC] p-3">
                  <p className="font-semibold text-[#0F172A]">Komponen Aset</p>
                  <div className="flex justify-between"><span>Kas &amp; Bank</span><span>{formatIDRCompact(data.total_cash_bank)}</span></div>
                  <div className="flex justify-between"><span>Persediaan (Inventory)</span><span>{formatIDRCompact(data.inventory_value)}</span></div>
                  <div className="flex justify-between"><span>Piutang Marketplace</span><span>{formatIDRCompact(data.receivables_value)}</span></div>
                  <div className="flex justify-between"><span>Fixed &amp; Intangible</span><span>{formatIDRCompact(data.fixed_assets + data.intangible_assets)}</span></div>
                </div>
                <div className="space-y-1.5 rounded-xl bg-[#F8FAFC] p-3">
                  <p className="font-semibold text-[#0F172A]">Kewajiban &amp; Ekuitas</p>
                  <div className="flex justify-between"><span>Current Liabilities</span><span>{formatIDRCompact(data.current_liabilities)}</span></div>
                  <div className="flex justify-between"><span>Non-Current Liabilities</span><span>{formatIDRCompact(data.non_current_liabilities)}</span></div>
                  <div className="flex justify-between"><span>Retained Earnings</span><span>{formatIDRCompact(data.retained_earnings)}</span></div>
                  <div className="flex justify-between"><span>Current Period Earnings</span><span>{formatIDRCompact(data.net_profit.current)}</span></div>
                </div>
              </div>
            </div>

            {/* Cash Position */}
            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs space-y-3">
              <div className="flex items-center justify-between">
                <div>
                  <h3 className="text-[14px] font-semibold text-[#0F172A]">4. Cash Position &amp; Liquidity</h3>
                  <p className="text-[11.5px] text-[#64748B]">Closing = Opening + Inflow − Outflow (terpisah dari Pending Settlement)</p>
                </div>
                <Link href="/finance/cash-flow" className="inline-flex items-center gap-1 text-[12px] font-medium text-[#2563EB] hover:underline">
                  Cash Flow <ArrowRight className="h-3.5 w-3.5" />
                </Link>
              </div>
              <div className="grid grid-cols-3 gap-2 text-[12px]">
                <div className="rounded-xl bg-[#F8FAFC] p-2.5">
                  <p className="text-[10.5px] text-[#64748B]">Available Cash</p>
                  <p className="font-bold text-emerald-700">{formatIDRCompact(data.available_cash)}</p>
                </div>
                <div className="rounded-xl bg-[#F8FAFC] p-2.5">
                  <p className="text-[10.5px] text-[#64748B]">Cash Runway</p>
                  <p className="font-bold text-[#0F172A]">{data.cash_runway_months > 0 ? `${data.cash_runway_months} bln` : "N/A"}</p>
                </div>
                <div className="rounded-xl bg-amber-50 p-2.5">
                  <p className="text-[10.5px] text-amber-800">Pending Settlement</p>
                  <p className="font-bold text-amber-900">{formatIDRCompact(data.pending_settlement)}</p>
                </div>
              </div>
              <div className="h-[175px]">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={data.cash_monthly_trend}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#E2E8F0" />
                    <XAxis dataKey="period" tick={{ fontSize: 11 }} />
                    <YAxis tickFormatter={(v) => formatIDRCompact(v)} tick={{ fontSize: 11 }} />
                    <Tooltip formatter={(v: number) => formatIDR(v)} />
                    <Bar dataKey="inflow" name="Inflow" fill="#10B981" radius={[4, 4, 0, 0]} />
                    <Bar dataKey="outflow" name="Outflow" fill="#EF4444" radius={[4, 4, 0, 0]} />
                  </BarChart>
                </ResponsiveContainer>
              </div>
            </div>
          </section>

          {/* 5 & 6. FINANCIAL HEALTH SCORE & RATIOS */}
          <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex items-center gap-3">
                <div className={`flex h-12 w-12 items-center justify-center rounded-2xl text-[18px] font-bold text-white ${data.health_score >= 75 ? "bg-emerald-600" : data.health_score >= 55 ? "bg-amber-500" : "bg-rose-600"}`}>
                  {data.health_score}
                </div>
                <div>
                  <h3 className="text-[14px] font-semibold text-[#0F172A]">5. Profitability &amp; Financial Health Indicators</h3>
                  <p className="text-[11.5px] text-[#64748B]">Financial Health Score: <strong>{data.health_score}/100</strong> (Liquidity, Solvency, Profitability, Efficiency)</p>
                </div>
              </div>
              <span className="inline-flex items-center gap-1 rounded-full border border-blue-200 bg-blue-50 px-3 py-1 text-[11.5px] font-medium text-[#1D4ED8]">
                <ShieldCheck className="h-3.5 w-3.5" /> Threshold disesuaikan bisnis e-commerce
              </span>
            </div>

            <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-4">
              {data.health_ratios.map((r) => (
                <div key={r.name} className="rounded-xl border border-[#E6ECF5] p-3">
                  <div className="flex items-center justify-between">
                    <span className="text-[11.5px] font-medium text-[#475569]">{r.name}</span>
                    <span className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${r.status === "HEALTHY" ? "bg-emerald-50 text-emerald-700" : r.status === "WARNING" ? "bg-amber-50 text-amber-700" : "bg-rose-50 text-rose-700"}`}>
                      {r.status}
                    </span>
                  </div>
                  <p className="mt-1 text-[18px] font-bold text-[#0F172A]">{r.value}{r.unit}</p>
                  <p className="text-[10.5px] text-[#94A3B8]">Target {r.target} · {r.interpretation}</p>
                </div>
              ))}
            </div>
          </section>

          {/* 7. FINANCIAL FORECAST & ALERTS/INSIGHTS */}
          <section className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            {/* Forecast Simulator */}
            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs space-y-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <h3 className="text-[14px] font-semibold text-[#0F172A]">6. Financial Forecast Simulator</h3>
                  <p className="text-[11.5px] text-[#64748B]">Proyeksi terpisah dari data aktual berdasarkan run-rate periode berjalan</p>
                </div>
                <div className="flex items-center gap-1.5">
                  <select value={forecastDays} onChange={(e) => setForecastDays(Number(e.target.value))} className="rounded-lg border border-[#E2E8F0] px-2 py-1 text-[11.5px]">
                    <option value={7}>7 Hari</option>
                    <option value={30}>30 Hari</option>
                    <option value={90}>90 Hari</option>
                    <option value={180}>6 Bulan</option>
                    <option value={365}>12 Bulan</option>
                  </select>
                  <select value={scenario} onChange={(e) => setScenario(e.target.value as "OPTIMISTIC" | "NORMAL" | "PESSIMISTIC")} className="rounded-lg border border-[#E2E8F0] px-2 py-1 text-[11.5px]">
                    <option value="PESSIMISTIC">Pessimistic</option>
                    <option value="NORMAL">Normal</option>
                    <option value="OPTIMISTIC">Optimistic</option>
                  </select>
                </div>
              </div>

              {forecast && (
                <div className="grid grid-cols-2 gap-3">
                  <div className="rounded-xl bg-[#F8FAFC] p-3">
                    <p className="text-[11px] text-[#64748B]">Expected Revenue ({forecastDays}hr)</p>
                    <p className="mt-1 text-[16px] font-bold text-[#0F172A]">{formatIDR(forecast.expectedRevenue)}</p>
                  </div>
                  <div className="rounded-xl bg-[#F8FAFC] p-3">
                    <p className="text-[11px] text-[#64748B]">Expected Expenses</p>
                    <p className="mt-1 text-[16px] font-bold text-[#0F172A]">{formatIDR(forecast.expectedExpenses)}</p>
                  </div>
                  <div className="rounded-xl bg-blue-50/60 p-3">
                    <p className="text-[11px] text-[#1D4ED8]">Expected Net Profit</p>
                    <p className={`mt-1 text-[16px] font-bold ${forecast.expectedNetProfit >= 0 ? "text-emerald-700" : "text-rose-600"}`}>{formatIDR(forecast.expectedNetProfit)}</p>
                  </div>
                  <div className="rounded-xl bg-[#F8FAFC] p-3">
                    <p className="text-[11px] text-[#64748B]">Expected Cash Position</p>
                    <p className="mt-1 text-[16px] font-bold text-[#0F172A]">{formatIDR(forecast.expectedCashPosition)}</p>
                    {forecast.shortfall > 0 && <p className="text-[10.5px] text-rose-600">Shortfall vs reserve: {formatIDRCompact(forecast.shortfall)}</p>}
                  </div>
                </div>
              )}
            </div>

            {/* Alerts & Smart Insights */}
            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs space-y-3">
              <h3 className="text-[14px] font-semibold text-[#0F172A]">7. Financial Alerts &amp; Smart Insights</h3>
              {data.alerts_insights.length === 0 ? (
                <p className="rounded-xl bg-emerald-50 p-4 text-[12.5px] text-emerald-800">
                  Tidak ada risiko keuangan kritis yang terdeteksi pada periode ini.
                </p>
              ) : (
                <div className="space-y-2.5 max-h-[240px] overflow-y-auto pr-1">
                  {data.alerts_insights.map((al, i) => (
                    <div key={i} className={`rounded-xl border p-3 text-[12px] ${al.kind === "ALERT" ? "border-rose-200 bg-rose-50/40" : "border-blue-200 bg-blue-50/40"}`}>
                      <div className="flex items-start justify-between gap-2">
                        <div className="flex items-center gap-1.5 font-semibold text-[#0F172A]">
                          {al.kind === "ALERT" ? <AlertTriangle className="h-3.5 w-3.5 text-rose-600" /> : <Lightbulb className="h-3.5 w-3.5 text-[#2563EB]" />}
                          {al.title}
                        </div>
                        <span className="rounded-full bg-white px-2 py-0.5 text-[10px] font-semibold text-[#475569] border">{al.priority}</span>
                      </div>
                      <p className="mt-1 text-[#334155]">{al.financial_impact}</p>
                      <p className="text-[11px] text-[#64748B]">{al.supporting_data}</p>
                      <Link href={al.href} className="mt-1.5 inline-flex items-center gap-1 text-[11.5px] font-medium text-[#2563EB] hover:underline">
                        {al.action} <ArrowRight className="h-3 w-3" />
                      </Link>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </section>

          {/* 8. RECENT FINANCIAL ACTIVITIES */}
          <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <h3 className="text-[14px] font-semibold text-[#0F172A]">8. Recent Financial Activities</h3>
                <p className="text-[11.5px] text-[#64748B]">Aktivitas terbaru lintas modul (Wallet, Expense, Asset, Liability, Dividen, Transfer)</p>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <div className="relative">
                  <Search className="pointer-events-none absolute left-3 top-2.5 h-3.5 w-3.5 text-[#94A3B8]" />
                  <input value={actSearch} onChange={(e) => { setActSearch(e.target.value); setActPage(1); }} placeholder="Cari transaksi..." className="rounded-xl border border-[#E2E8F0] pl-8 pr-3 py-1.5 text-[12px]" />
                </div>
                <select value={actType} onChange={(e) => { setActType(e.target.value); setActPage(1); }} className="rounded-xl border border-[#E2E8F0] px-2.5 py-1.5 text-[12px]">
                  <option value="ALL">Semua Tipe</option>
                  <option value="INCOME">Income</option>
                  <option value="EXPENSE">Expense</option>
                  <option value="ASSET">Asset</option>
                  <option value="LIABILITY">Liability</option>
                  <option value="DISTRIBUTION">Distribution</option>
                  <option value="TRANSFER">Transfer</option>
                </select>
                <button
                  type="button"
                  onClick={() =>
                    exportCSV(
                      `financial-activities-${data.period_from}.csv`,
                      ["ID", "Date", "Description", "Category", "Type", "Amount", "Account", "Status"],
                      filteredActivities.map((a) => [a.id, a.date, a.description, a.category, a.type, a.amount, a.account, a.status]),
                    )
                  }
                  className="inline-flex items-center gap-1.5 rounded-xl border border-[#E2E8F0] px-3 py-1.5 text-[12px] font-medium text-[#334155] hover:bg-[#F8FAFC]"
                >
                  <Download className="h-3.5 w-3.5" /> Export CSV
                </button>
              </div>
            </div>

            <div className="overflow-x-auto">
              <table className="w-full text-left text-[12.5px]">
                <thead className="border-b border-[#E6ECF5] text-[11px] uppercase text-[#64748B]">
                  <tr>
                    <th className="py-2 pr-3">Tanggal</th>
                    <th className="py-2 pr-3">ID &amp; Deskripsi</th>
                    <th className="py-2 pr-3">Kategori</th>
                    <th className="py-2 pr-3">Tipe</th>
                    <th className="py-2 pr-3">Akun / Sumber</th>
                    <th className="py-2 pr-3 text-right">Nominal</th>
                    <th className="py-2">Status</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#F1F5F9]">
                  {pagedActivities.length === 0 ? (
                    <tr><td colSpan={7} className="py-8 text-center text-[#64748B]">Belum ada aktivitas keuangan yang cocok.</td></tr>
                  ) : (
                    pagedActivities.map((a, idx) => (
                      <tr key={`${a.id}-${idx}`} className="hover:bg-[#F8FAFC]">
                        <td className="py-2.5 pr-3">{a.date}</td>
                        <td className="py-2.5 pr-3">
                          <div className="font-medium text-[#0F172A]">{a.description}</div>
                          <div className="font-mono text-[10.5px] text-[#94A3B8]">{a.id}</div>
                        </td>
                        <td className="py-2.5 pr-3 text-[#475569]">{a.category}</td>
                        <td className="py-2.5 pr-3 text-[11px] font-semibold text-[#2563EB]">{a.type}</td>
                        <td className="py-2.5 pr-3 text-[12px] text-[#64748B]">{a.account}</td>
                        <td className={`py-2.5 pr-3 text-right font-semibold ${a.type === "INCOME" ? "text-emerald-700" : "text-[#0F172A]"}`}>{formatIDR(a.amount)}</td>
                        <td className="py-2.5 text-[11px] font-medium">{a.status}</td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>

            <div className="flex items-center justify-between text-[12px] text-[#64748B]">
              <span>Menampilkan {pagedActivities.length} dari {filteredActivities.length} aktivitas</span>
              <div className="flex items-center gap-2">
                <button type="button" disabled={actPage <= 1} onClick={() => setActPage((p) => p - 1)} className="rounded-lg border px-2.5 py-1 disabled:opacity-40">Prev</button>
                <span>Hal {actPage} / {totalPages}</span>
                <button type="button" disabled={actPage >= totalPages} onClick={() => setActPage((p) => p + 1)} className="rounded-lg border px-2.5 py-1 disabled:opacity-40">Next</button>
              </div>
            </div>
          </section>
        </>
      )}
    </div>
  );
}
