"use client";

import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowDownRight,
  ArrowLeftRight,
  ArrowRight,
  ArrowUpRight,
  Building2,
  ChevronRight,
  CreditCard,
  Download,
  ExternalLink,
  FileBarChart2,
  Landmark,
  Lightbulb,
  Plus,
  RefreshCw,
  Search,
  ShieldCheck,
  TrendingUp,
  Wallet,
  X,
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
import { useLocale } from "@/lib/i18n";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useResponsiveDateRange } from "@/features/dashboard/use-responsive-date-range";

type MetricWithTrend = {
  current: number;
  previous: number;
  growth_pct: number;
  trend: "UP" | "DOWN" | "FLAT";
  positive: boolean;
};

type SummaryBreakdown = {
  gross_sales: number;
  seller_discounts: number;
  refund_and_return_total: number;
  online_net_sales: number;
  online_orders: number;
  offline_net_sales: number;
  offline_orders: number;
  total_orders: number;
  total_units: number;
  confirmed_escrow: number;
  confirmed_orders_count: number;
  pending_orders_count: number;
  cogs: number;
  marketplace_fees: number;
  commission_fees: number;
  service_fees: number;
  transaction_fees: number;
  shipping_net_cost: number;
  affiliate_fees: number;
  other_marketplace_fees: number;
  ad_spend: number;
  cost_rules_amt: number;
  posted_expenses_amt: number;
  asset_depreciation_amt: number;
  asset_maintenance_amt: number;
  loan_interest_penalty_amt: number;
  manual_cash_balance: number;
  wallet_cash_balance: number;
  manual_current_assets: number;
  recorded_current_liabilities: number;
  ongoing_po_liabilities: number;
  overdue_liabilities_count: number;
};

type SummaryCardKey =
  | "revenue"
  | "expenses"
  | "net_profit"
  | "gross_profit"
  | "total_assets"
  | "total_liabilities"
  | "total_equity"
  | "available_cash";

type DetailLine = {
  label: string;
  hint?: string;
  valueText: string;
  kind?: "normal" | "deduct" | "subtotal" | "total" | "info";
};

type SummaryCardDetailConfig = {
  title: string;
  subtitle: string;
  headline: string;
  trend?: MetricWithTrend;
  prevLabel?: string;
  formula: string;
  rows: DetailLine[];
  href: string;
  hrefLabel: string;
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
  po_cash_outflow?: number;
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
  summary_breakdown?: SummaryBreakdown;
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
  const { t, locale } = useLocale();
  const bt = (text: string) => backendText(text, locale);
  const { selectedStoreScope } = useSellerStores();
  const [dateRange, setDateRange] = useResponsiveDateRange("LAST_30_DAYS");
  const months = useMemo(() => monthsOf([]), []);
  const [forceRefreshTick, setForceRefreshTick] = useState(0);
  const [selectedCard, setSelectedCard] = useState<SummaryCardKey | null>(null);

  useEffect(() => {
    if (!selectedCard) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setSelectedCard(null);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [selectedCard]);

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
    staleTime: 2 * 60_000,
    placeholderData: (prev) => prev,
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
        category="PROViO FINANCE · EXECUTIVE COMMAND CENTER"
        title="Financial Overview"
        description={t("Gambaran menyeluruh kondisi keuangan perusahaan secara real-time: profitabilitas, aset, kewajiban, ekuitas, posisi kas, kesehatan rasio, dan proyeksi keuangan.", "A real-time view of the company's finances: profitability, assets, liabilities, equity, cash position, ratio health and financial projections.")}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {data?.cache_hit && (
              <span className="hidden sm:inline-flex items-center rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-1 text-[11px] font-medium text-emerald-700">
                Cached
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
          {t("Mengagregasi data seluruh modul Finance...", "Aggregating data from every Finance module...")}
        </div>
      ) : error ? (
        <div className="rounded-2xl border border-rose-200 bg-rose-50 p-5 text-[13px] text-rose-700">
          {t("Gagal memuat Financial Overview", "Could not load the Financial Overview")}: {(error as Error).message}
        </div>
      ) : null}

      {!isLoading && data && (
        <>
          {/* 1. FINANCIAL SUMMARY KPI CARDS */}
          <section className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <h2 className="text-[14px] font-semibold text-[#0F172A]">1. Financial Summary</h2>
                <span className="rounded-full bg-slate-100 px-2 py-0.5 text-[10.5px] font-medium text-[#64748B]">
                  {t("Klik kartu untuk rincian", "Click a card for details")}
                </span>
              </div>
              <span className="text-[11.5px] text-[#64748B]">
                {t("Periode {a} s/d {b} vs {c} s/d {d}", "Period {a} to {b} vs {c} to {d}", {
                  a: data.period_from,
                  b: data.period_to,
                  c: data.prev_period_from,
                  d: data.prev_period_to,
                })}
              </span>
            </div>

            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
              {/* Profitability */}
              <button
                type="button"
                onClick={() => setSelectedCard("revenue")}
                className="group rounded-2xl border border-[#E6ECF5] bg-white p-4 text-left shadow-2xs transition hover:border-blue-300 hover:shadow-sm cursor-pointer"
              >
                <div className="flex items-center justify-between">
                  <p className="text-[11.5px] font-medium text-[#64748B] group-hover:text-[#1D4ED8]">Total Revenue</p>
                  <TrendBadge m={data.revenue} />
                </div>
                <p className="mt-1.5 text-[20px] font-bold text-[#0F172A]">{formatIDR(data.revenue.current)}</p>
                <div className="mt-1 flex items-center justify-between text-[11px] text-[#94A3B8]">
                  <span>Prev: {formatIDR(data.revenue.previous)}</span>
                  <ChevronRight className="h-3.5 w-3.5 text-[#94A3B8] transition group-hover:translate-x-0.5 group-hover:text-[#2563EB]" />
                </div>
              </button>

              <button
                type="button"
                onClick={() => setSelectedCard("expenses")}
                className="group rounded-2xl border border-[#E6ECF5] bg-white p-4 text-left shadow-2xs transition hover:border-blue-300 hover:shadow-sm cursor-pointer"
              >
                <div className="flex items-center justify-between">
                  <p className="text-[11.5px] font-medium text-[#64748B] group-hover:text-[#1D4ED8]">Total Expenses</p>
                  <TrendBadge m={data.expenses} />
                </div>
                <p className="mt-1.5 text-[20px] font-bold text-[#0F172A]">{formatIDR(data.expenses.current)}</p>
                <div className="mt-1 flex items-center justify-between text-[11px] text-[#94A3B8]">
                  <span>Prev: {formatIDR(data.expenses.previous)}</span>
                  <ChevronRight className="h-3.5 w-3.5 text-[#94A3B8] transition group-hover:translate-x-0.5 group-hover:text-[#2563EB]" />
                </div>
              </button>

              <button
                type="button"
                onClick={() => setSelectedCard("net_profit")}
                className="group rounded-2xl border border-blue-200 bg-blue-50/50 p-4 text-left shadow-2xs transition hover:border-blue-400 hover:bg-blue-50/80 hover:shadow-sm cursor-pointer"
              >
                <div className="flex items-center justify-between">
                  <p className="text-[11.5px] font-medium text-[#1D4ED8]">Net Profit</p>
                  <TrendBadge m={data.net_profit} />
                </div>
                <p className="mt-1.5 text-[20px] font-bold text-[#1D4ED8]">{formatIDR(data.net_profit.current)}</p>
                <div className="mt-1 flex items-center justify-between text-[11px] text-[#475569]">
                  <span>Margin: <strong>{data.net_margin_pct.current}%</strong> (Prev {data.net_margin_pct.previous}%)</span>
                  <ChevronRight className="h-3.5 w-3.5 text-[#2563EB] transition group-hover:translate-x-0.5" />
                </div>
              </button>

              <button
                type="button"
                onClick={() => setSelectedCard("gross_profit")}
                className="group rounded-2xl border border-[#E6ECF5] bg-white p-4 text-left shadow-2xs transition hover:border-blue-300 hover:shadow-sm cursor-pointer"
              >
                <div className="flex items-center justify-between">
                  <p className="text-[11.5px] font-medium text-[#64748B] group-hover:text-[#1D4ED8]">Gross Profit</p>
                  <TrendBadge m={data.gross_profit} />
                </div>
                <p className="mt-1.5 text-[20px] font-bold text-[#0F172A]">{formatIDR(data.gross_profit.current)}</p>
                <div className="mt-1 flex items-center justify-between text-[11px] text-[#94A3B8]">
                  <span>Prev: {formatIDR(data.gross_profit.previous)}</span>
                  <ChevronRight className="h-3.5 w-3.5 text-[#94A3B8] transition group-hover:translate-x-0.5 group-hover:text-[#2563EB]" />
                </div>
              </button>

              {/* Financial Position & Liquidity */}
              <button
                type="button"
                onClick={() => setSelectedCard("total_assets")}
                className="group rounded-2xl border border-[#E6ECF5] bg-white p-4 text-left shadow-2xs transition hover:border-blue-300 hover:shadow-sm cursor-pointer"
              >
                <div className="flex items-center justify-between">
                  <p className="text-[11.5px] font-medium text-[#64748B] group-hover:text-[#1D4ED8]">Total Assets</p>
                  <ChevronRight className="h-3.5 w-3.5 text-[#94A3B8] transition group-hover:translate-x-0.5 group-hover:text-[#2563EB]" />
                </div>
                <p className="mt-1.5 text-[19px] font-bold text-[#0F172A]">{formatIDR(data.total_assets)}</p>
                <p className="mt-1 text-[11px] text-[#64748B]">Current: {formatIDRCompact(data.current_assets)} · Fixed: {formatIDRCompact(data.fixed_assets)}</p>
              </button>

              <button
                type="button"
                onClick={() => setSelectedCard("total_liabilities")}
                className="group rounded-2xl border border-[#E6ECF5] bg-white p-4 text-left shadow-2xs transition hover:border-blue-300 hover:shadow-sm cursor-pointer"
              >
                <div className="flex items-center justify-between">
                  <p className="text-[11.5px] font-medium text-[#64748B] group-hover:text-[#1D4ED8]">Total Liabilities</p>
                  <ChevronRight className="h-3.5 w-3.5 text-[#94A3B8] transition group-hover:translate-x-0.5 group-hover:text-[#2563EB]" />
                </div>
                <p className="mt-1.5 text-[19px] font-bold text-[#0F172A]">{formatIDR(data.total_liabilities)}</p>
                <p className="mt-1 text-[11px] text-[#64748B]">Overdue: <span className={data.overdue_liabilities > 0 ? "font-semibold text-rose-600" : ""}>{formatIDR(data.overdue_liabilities)}</span></p>
              </button>

              <button
                type="button"
                onClick={() => setSelectedCard("total_equity")}
                className="group rounded-2xl border border-[#E6ECF5] bg-white p-4 text-left shadow-2xs transition hover:border-blue-300 hover:shadow-sm cursor-pointer"
              >
                <div className="flex items-center justify-between">
                  <p className="text-[11.5px] font-medium text-[#64748B] group-hover:text-[#1D4ED8]">Total Equity (Net Asset Value)</p>
                  <ChevronRight className="h-3.5 w-3.5 text-[#94A3B8] transition group-hover:translate-x-0.5 group-hover:text-[#2563EB]" />
                </div>
                <p className="mt-1.5 text-[19px] font-bold text-emerald-700">{formatIDR(data.total_equity)}</p>
                <p className="mt-1 text-[11px] text-[#64748B]">Working Capital: {formatIDRCompact(data.working_capital)}</p>
              </button>

              <button
                type="button"
                onClick={() => setSelectedCard("available_cash")}
                className="group rounded-2xl border border-[#E6ECF5] bg-white p-4 text-left shadow-2xs transition hover:border-blue-300 hover:shadow-sm cursor-pointer"
              >
                <div className="flex items-center justify-between">
                  <p className="text-[11.5px] font-medium text-[#64748B] group-hover:text-[#1D4ED8]">Available Cash &amp; Net Cash Flow</p>
                  <ChevronRight className="h-3.5 w-3.5 text-[#94A3B8] transition group-hover:translate-x-0.5 group-hover:text-[#2563EB]" />
                </div>
                <p className="mt-1.5 text-[19px] font-bold text-[#0F172A]">{formatIDR(data.available_cash)}</p>
                <p className="mt-1 text-[11px] text-[#64748B]">Net CF: {formatIDRCompact(data.net_cash_flow)} · Pending: {formatIDRCompact(data.pending_settlement)}</p>
                <p className="mt-0.5 text-[11px] text-[#64748B]">PO (Cash): <span className="font-semibold text-[#0F172A]">{formatIDR(data.po_cash_outflow ?? 0)}</span></p>
              </button>
            </div>
          </section>

          {/* 2. FINANCIAL PERFORMANCE CHARTS */}
          <section className="grid grid-cols-1 gap-4 lg:grid-cols-3">
            <div className="lg:col-span-2 rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
              <div className="flex items-center justify-between">
                <div>
                  <h3 className="text-[14px] font-semibold text-[#0F172A]">2. Financial Performance — Revenue, Expenses &amp; Net Profit</h3>
                  <p className="text-[11.5px] text-[#64748B]">{t("Tren performa harian selama periode berjalan", "Daily performance trend over the current period")}</p>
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
              <p className="text-[11.5px] text-[#64748B]">{t("Distribusi struktur biaya utama", "Distribution of the main cost structure")}</p>
              <div className="mt-3 h-[210px]">
                <ResponsiveContainer width="100%" height="100%">
                  <PieChart>
                    <Pie data={data.expense_breakdown.map((e) => ({ ...e, label: bt(e.label) }))} dataKey="value" nameKey="label" cx="50%" cy="50%" outerRadius={75}>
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
                      {bt(e.label)}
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
                  <p className="text-[11.5px] text-[#64748B]">{t("Persamaan neraca real-time dari Asset, Liability, & Profit Management", "Real-time balance equation from Asset, Liability & Profit Management")}</p>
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
                  <p className="font-semibold text-[#0F172A]">{t("Komponen Aset", "Asset Components")}</p>
                  <div className="flex justify-between"><span>{t("Kas & Bank", "Cash & Bank")}</span><span>{formatIDRCompact(data.total_cash_bank)}</span></div>
                  <div className="flex justify-between"><span>{t("Persediaan (Inventory)", "Inventory")}</span><span>{formatIDRCompact(data.inventory_value)}</span></div>
                  <div className="flex justify-between"><span>{t("Piutang Marketplace", "Marketplace Receivables")}</span><span>{formatIDRCompact(data.receivables_value)}</span></div>
                  <div className="flex justify-between"><span>Fixed &amp; Intangible</span><span>{formatIDRCompact(data.fixed_assets + data.intangible_assets)}</span></div>
                </div>
                <div className="space-y-1.5 rounded-xl bg-[#F8FAFC] p-3">
                  <p className="font-semibold text-[#0F172A]">{t("Kewajiban & Ekuitas", "Liabilities & Equity")}</p>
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
                  <p className="text-[11.5px] text-[#64748B]">{t("Closing = Opening + Inflow − Outflow (terpisah dari Pending Settlement)", "Closing = Opening + Inflow − Outflow (separate from Pending Settlement)")}</p>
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
                  <p className="font-bold text-[#0F172A]">{data.cash_runway_months > 0 ? `${data.cash_runway_months} ${t("bln", "mo")}` : "N/A"}</p>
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
                  <p className="text-[10.5px] text-[#94A3B8]">Target {r.target} · {bt(r.interpretation)}</p>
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
                  <p className="text-[11.5px] text-[#64748B]">{t("Proyeksi terpisah dari data aktual berdasarkan run-rate periode berjalan", "A projection kept apart from actual data, based on the current period's run-rate")}</p>
                </div>
                <div className="flex items-center gap-1.5">
                  <select value={forecastDays} onChange={(e) => setForecastDays(Number(e.target.value))} className="rounded-lg border border-[#E2E8F0] px-2 py-1 text-[11.5px]">
                    <option value={7}>{t("7 Hari", "7 Days")}</option>
                    <option value={30}>{t("30 Hari", "30 Days")}</option>
                    <option value={90}>{t("90 Hari", "90 Days")}</option>
                    <option value={180}>{t("6 Bulan", "6 Months")}</option>
                    <option value={365}>{t("12 Bulan", "12 Months")}</option>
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
                  {t("Tidak ada risiko keuangan kritis yang terdeteksi pada periode ini.", "No critical financial risk detected in this period.")}
                </p>
              ) : (
                <div className="space-y-2.5 max-h-[240px] overflow-y-auto pr-1">
                  {data.alerts_insights.map((al, i) => (
                    <div key={i} className={`rounded-xl border p-3 text-[12px] ${al.kind === "ALERT" ? "border-rose-200 bg-rose-50/40" : "border-blue-200 bg-blue-50/40"}`}>
                      <div className="flex items-start justify-between gap-2">
                        <div className="flex items-center gap-1.5 font-semibold text-[#0F172A]">
                          {al.kind === "ALERT" ? <AlertTriangle className="h-3.5 w-3.5 text-rose-600" /> : <Lightbulb className="h-3.5 w-3.5 text-[#2563EB]" />}
                          {bt(al.title)}
                        </div>
                        <span className="rounded-full bg-white px-2 py-0.5 text-[10px] font-semibold text-[#475569] border">{al.priority}</span>
                      </div>
                      <p className="mt-1 text-[#334155]">{bt(al.financial_impact)}</p>
                      <p className="text-[11px] text-[#64748B]">{bt(al.supporting_data)}</p>
                      <Link href={al.href} className="mt-1.5 inline-flex items-center gap-1 text-[11.5px] font-medium text-[#2563EB] hover:underline">
                        {bt(al.action)} <ArrowRight className="h-3 w-3" />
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
                <p className="text-[11.5px] text-[#64748B]">{t("Aktivitas terbaru lintas modul (Wallet, Expense, Asset, Liability, Dividen, Transfer)", "Latest activity across modules (Wallet, Expense, Asset, Liability, Dividend, Transfer)")}</p>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <div className="relative">
                  <Search className="pointer-events-none absolute left-3 top-2.5 h-3.5 w-3.5 text-[#94A3B8]" />
                  <input value={actSearch} onChange={(e) => { setActSearch(e.target.value); setActPage(1); }} placeholder={t("Cari transaksi...", "Search transactions...")} className="rounded-xl border border-[#E2E8F0] pl-8 pr-3 py-1.5 text-[12px]" />
                </div>
                <select value={actType} onChange={(e) => { setActType(e.target.value); setActPage(1); }} className="rounded-xl border border-[#E2E8F0] px-2.5 py-1.5 text-[12px]">
                  <option value="ALL">{t("Semua Tipe", "All Types")}</option>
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
                    <th className="py-2 pr-3">{t("Tanggal", "Date")}</th>
                    <th className="py-2 pr-3">{t("ID & Deskripsi", "ID & Description")}</th>
                    <th className="py-2 pr-3">{t("Kategori", "Category")}</th>
                    <th className="py-2 pr-3">{t("Tipe", "Type")}</th>
                    <th className="py-2 pr-3">{t("Akun / Sumber", "Account / Source")}</th>
                    <th className="py-2 pr-3 text-right">{t("Nominal", "Amount")}</th>
                    <th className="py-2">Status</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#F1F5F9]">
                  {pagedActivities.length === 0 ? (
                    <tr><td colSpan={7} className="py-8 text-center text-[#64748B]">{t("Belum ada aktivitas keuangan yang cocok.", "No matching financial activity yet.")}</td></tr>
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
              <span>{t("Menampilkan {n} dari {total} aktivitas", "Showing {n} of {total} activities", { n: pagedActivities.length, total: filteredActivities.length })}</span>
              <div className="flex items-center gap-2">
                <button type="button" disabled={actPage <= 1} onClick={() => setActPage((p) => p - 1)} className="rounded-lg border px-2.5 py-1 disabled:opacity-40">Prev</button>
                <span>Hal {actPage} / {totalPages}</span>
                <button type="button" disabled={actPage >= totalPages} onClick={() => setActPage((p) => p + 1)} className="rounded-lg border px-2.5 py-1 disabled:opacity-40">Next</button>
              </div>
            </div>
          </section>

          {selectedCard && (
            <SummaryCardDetailModal
              cardKey={selectedCard}
              data={data}
              onClose={() => setSelectedCard(null)}
            />
          )}
        </>
      )}
    </div>
  );
}

// The Financial Overview API writes its ratio notes, alerts and cost labels in Indonesian
// (services/api/internal/finance/financial_overview.go). In English they are translated here:
// fixed texts by lookup, texts with numbers by pattern. Anything unknown is shown as sent.
const BACKEND_TEXT_EN: Record<string, string> = {
  "Kemampuan aset lancar menutup kewajiban jangka pendek": "Ability of current assets to cover short-term liabilities",
  "Likuiditas cepat tanpa mengandalkan penjualan stok": "Quick liquidity without relying on selling stock",
  "Cakupan kas tunai terhadap utang lancar": "Cash coverage of current debt",
  "Proporsi aset yang dibiayai oleh kewajiban": "Share of assets financed by liabilities",
  "Rasio utang terhadap ekuitas perusahaan": "Debt relative to the company's equity",
  "Margin laba kotor setelah HPP & biaya marketplace": "Gross margin after COGS & marketplace fees",
  "Persentase laba bersih operasional dari omzet": "Net operating profit as a share of revenue",
  "Efektivitas aset menghasilkan laba periode ini": "How well assets generated profit this period",
  "Tingkat imbal hasil atas ekuitas bersih": "Return on net equity",
  "Kecepatan perputaran persediaan dalam periode": "How fast inventory turned over in the period",
  "Efisiensi aset menghasilkan pendapatan": "How efficiently assets generated revenue",
  "Terdapat Kewajiban Jatuh Tempo (Overdue)": "Overdue Liabilities Found",
  "Segera jadwalkan pembayaran melalui Liability Payments": "Schedule payment soon via Liability Payments",
  "Saldo Kas Tersedia di Bawah Minimum Cash Reserve": "Available Cash Below the Minimum Cash Reserve",
  "Tarik saldo marketplace yang sudah cair & tahan pengeluaran non-prioritas": "Withdraw released marketplace balances & hold non-priority spending",
  "Pendapatan Meningkat tetapi Laba Bersih Menurun": "Revenue Up but Net Profit Down",
  "Audit kenaikan biaya iklan, diskon, atau biaya admin marketplace di Profit & Loss": "Audit the rise in ad costs, discounts or marketplace admin fees in Profit & Loss",
  "Persediaan Menyerap Sebagian Besar Modal Kerja": "Inventory Ties Up Most of the Working Capital",
  "Percepat penjualan slow-moving stock melalui promosi bundle di Growth": "Speed up slow-moving stock with bundle promotions in Growth",
  "Profitabilitas Membaik Dibanding Periode Sebelumnya": "Profitability Improved Over the Previous Period",
  "Alokasikan sebagian laba bersih ke Reserve Fund & Reinvestment di Profit Management": "Allocate part of net profit to the Reserve Fund & Reinvestment in Profit Management",
  "Biaya Marketplace": "Marketplace Fees",
  "Iklan & Promosi": "Advertising & Promotion",
  "Biaya Operasional & Rules": "Operating Costs & Rules",
  "Penyusutan, Maintenance & Bunga": "Depreciation, Maintenance & Interest",
};

const BACKEND_PATTERNS_EN: [RegExp, string][] = [
  [/^Total overdue (.+) berisiko denda keterlambatan$/, "Total overdue $1 at risk of late penalties"],
  [/^(\d+) kewajiban melewati jatuh tempo di Liability Management$/, "$1 liabilities past due in Liability Management"],
  [/^Cash Runway saat ini (.+) bulan \(Burn Rate (.+)\/bln\)$/, "Current cash runway $1 months (burn rate $2/mo)"],
  [/^Revenue \+(.+) namun Net Profit (.+) dibanding periode sebelumnya$/, "Revenue +$1 but net profit $2 versus the previous period"],
  [/^Net Margin turun dari (.+) ke (.+)$/, "Net margin fell from $1 to $2"],
  [/^Nilai stok (.+) \((.+) dari total aset\)$/, "Stock value $1 ($2 of total assets)"],
  [/^Inventory Turnover periode ini (.+)$/, "Inventory turnover this period $1"],
  [/^Net Profit tumbuh \+(.+) menjadi (.+)$/, "Net profit grew +$1 to $2"],
  [/^Net Margin (.+) \(sebelumnya (.+)\)$/, "Net margin $1 (previously $2)"],
];

function backendText(text: string, locale: string): string {
  if (locale !== "en" || !text) return text;
  const exact = BACKEND_TEXT_EN[text];
  if (exact) return exact;
  for (const [re, rep] of BACKEND_PATTERNS_EN) {
    if (re.test(text)) return text.replace(re, rep);
  }
  return text;
}

type Translate = (idText: string, enText: string, params?: Record<string, string | number>) => string;

function buildSummaryCardDetail(cardKey: SummaryCardKey, data: FinancialOverviewResponse, t: Translate): SummaryCardDetailConfig {
  const b = data.summary_breakdown;
  const periodText = t("Periode {from} s/d {to}", "Period {from} to {to}", { from: data.period_from, to: data.period_to });
  const findExp = (label: string) => data.expense_breakdown.find((e) => e.label === label)?.value ?? 0;

  const cogs = b?.cogs ?? findExp("HPP / COGS");
  const mpFees = b?.marketplace_fees ?? findExp("Biaya Marketplace");
  const adSpend = b?.ad_spend ?? findExp("Iklan & Promosi");
  const opRulesAndPosted = b ? b.cost_rules_amt + b.posted_expenses_amt : findExp("Biaya Operasional & Rules");
  const deprMaintInterest = b
    ? b.asset_depreciation_amt + b.asset_maintenance_amt + b.loan_interest_penalty_amt
    : findExp("Penyusutan, Maintenance & Bunga");

  switch (cardKey) {
    case "revenue": {
      const gross = b?.gross_sales ?? data.revenue.current;
      const disc = b?.seller_discounts ?? 0;
      const refund = b?.refund_and_return_total ?? 0;
      const rows: DetailLine[] = [
        { label: t("Penjualan Kotor (Gross Sales)", "Gross Sales"), hint: b ? `${b.total_orders.toLocaleString("id-ID")} ${t("pesanan", "orders")} · ${b.total_units.toLocaleString("id-ID")} unit` : t("Total nilai barang sebelum diskon penjual", "Total value of goods before seller discounts"), valueText: formatIDR(gross) },
        { label: t("Diskon Penjual (Seller Discounts)", "Seller Discounts"), hint: t("Potongan harga yang ditanggung toko", "Price cuts borne by the store"), valueText: `- ${formatIDR(disc)}`, kind: "deduct" },
        { label: t("Refund & Retur Berjalan", "Refunds & Returns in Progress"), hint: t("Pengembalian dana & pesanan status TO_RETURN", "Refunds & orders with status TO_RETURN"), valueText: `- ${formatIDR(refund)}`, kind: "deduct" },
        { label: "Total Revenue (Net Sales)", hint: t("Penjualan bersih periode terpilih", "Net sales of the selected period"), valueText: formatIDR(data.revenue.current), kind: "total" },
      ];
      if (b) {
        rows.push(
          { label: t("Penjualan Online (Marketplace)", "Online Sales (Marketplace)"), hint: `${b.online_orders.toLocaleString("id-ID")} ${t("pesanan online", "online orders")}`, valueText: formatIDR(b.online_net_sales), kind: "info" },
          { label: t("Penjualan Offline / POS", "Offline Sales / POS"), hint: `${b.offline_orders.toLocaleString("id-ID")} ${t("transaksi offline", "offline transactions")}`, valueText: formatIDR(b.offline_net_sales), kind: "info" },
          { label: t("Escrow Sudah Cair (Confirmed)", "Escrow Released (Confirmed)"), hint: `${b.confirmed_orders_count.toLocaleString("id-ID")} ${t("pesanan terverifikasi", "verified orders")}`, valueText: formatIDR(b.confirmed_escrow), kind: "info" },
          { label: t("Estimasi Belum Cair (Pending Settlement)", "Estimated Not Yet Released (Pending Settlement)"), hint: `${b.pending_orders_count.toLocaleString("id-ID")} ${t("pesanan belum settled", "orders not yet settled")}`, valueText: formatIDR(data.pending_settlement), kind: "info" },
        );
      }
      return {
        title: "Total Revenue (Net Sales)",
        subtitle: periodText,
        headline: formatIDR(data.revenue.current),
        trend: data.revenue,
        prevLabel: `${t("Periode sebelumnya ({from} s/d {to})", "Previous period ({from} to {to})", { from: data.prev_period_from, to: data.prev_period_to })}: ${formatIDR(data.revenue.previous)}`,
        formula: t("Total Revenue = Gross Sales − Diskon Penjual − Refund & Retur", "Total Revenue = Gross Sales − Seller Discounts − Refunds & Returns"),
        rows,
        href: "/finance/profit-loss",
        hrefLabel: t("Buka Detail Profit & Loss", "Open Profit & Loss Details"),
      };
    }

    case "expenses": {
      const rows: DetailLine[] = [
        { label: "HPP / COGS", hint: t("Harga pokok unit terjual (dikurangi retur layak jual)", "Cost of units sold (less resellable returns)"), valueText: formatIDR(cogs) },
        { label: t("Biaya Admin & Layanan Marketplace", "Marketplace Admin & Service Fees"), hint: b ? `${t("Komisi", "Commission")} ${formatIDRCompact(b.commission_fees)} · ${t("Layanan", "Service")} ${formatIDRCompact(b.service_fees)} · ${t("Transaksi", "Transaction")} ${formatIDRCompact(b.transaction_fees)} · ${t("Ongkir/Lainnya", "Shipping/Other")} ${formatIDRCompact(b.shipping_net_cost + b.affiliate_fees + b.other_marketplace_fees)}` : t("Komisi, biaya layanan, transaksi & selisih ongkir", "Commission, service, transaction & shipping difference"), valueText: formatIDR(mpFees) },
        { label: t("Iklan & Promosi (Ad Spend)", "Advertising & Promotion (Ad Spend)"), hint: t("Pengeluaran iklan marketplace termasuk pajak iklan", "Marketplace ad spend including ad tax"), valueText: formatIDR(adSpend) },
      ];
      if (b) {
        rows.push(
          { label: t("Aturan Biaya Otomatis (Cost Rules)", "Automatic Cost Rules"), hint: t("Alokasi biaya per order, persentase omzet, atau bulanan", "Cost allocated per order, as a share of revenue, or monthly"), valueText: formatIDR(b.cost_rules_amt) },
          { label: t("Beban Operasional Tercatat (Expense Ledger)", "Recorded Operating Expenses (Expense Ledger)"), hint: t("Pengeluaran berstatus POSTED di Expense Ledger", "Expenses with status POSTED in the Expense Ledger"), valueText: formatIDR(b.posted_expenses_amt) },
          { label: t("Penyusutan, Maintenance Aset & Bunga Pinjaman", "Depreciation, Asset Maintenance & Loan Interest"), hint: `${t("Penyusutan", "Depreciation")} ${formatIDRCompact(b.asset_depreciation_amt)} · Maint. ${formatIDRCompact(b.asset_maintenance_amt)} · ${t("Bunga/Denda", "Interest/Penalty")} ${formatIDRCompact(b.loan_interest_penalty_amt)}`, valueText: formatIDR(deprMaintInterest) },
        );
      } else {
        rows.push(
          { label: t("Biaya Operasional & Rules", "Operating Costs & Rules"), valueText: formatIDR(opRulesAndPosted) },
          { label: t("Penyusutan, Maintenance & Bunga", "Depreciation, Maintenance & Interest"), valueText: formatIDR(deprMaintInterest) },
        );
      }
      rows.push({ label: "Total Expenses", hint: t("Total seluruh beban P&L periode berjalan", "All P&L expenses of the current period"), valueText: formatIDR(data.expenses.current), kind: "total" });
      return {
        title: "Total Expenses",
        subtitle: periodText,
        headline: formatIDR(data.expenses.current),
        trend: data.expenses,
        prevLabel: `${t("Periode sebelumnya", "Previous period")}: ${formatIDR(data.expenses.previous)}`,
        formula: t("Total Expenses = COGS + Biaya Marketplace + Iklan + Cost Rules + Beban Operasional + Penyusutan/Maintenance/Bunga", "Total Expenses = COGS + Marketplace Fees + Ads + Cost Rules + Operating Expenses + Depreciation/Maintenance/Interest"),
        rows,
        href: "/finance/profit-loss",
        hrefLabel: t("Buka Detail Profit & Loss", "Open Profit & Loss Details"),
      };
    }

    case "gross_profit": {
      const grossMarginPct = data.revenue.current > 0 ? ((data.gross_profit.current / data.revenue.current) * 100).toFixed(1) : "0.0";
      return {
        title: t("Gross Profit (Laba Kotor)", "Gross Profit"),
        subtitle: periodText,
        headline: formatIDR(data.gross_profit.current),
        trend: data.gross_profit,
        prevLabel: `${t("Periode sebelumnya", "Previous period")}: ${formatIDR(data.gross_profit.previous)} · ${t("Gross Margin saat ini", "Current gross margin")}: ${grossMarginPct}%`,
        formula: t("Gross Profit = Total Revenue − HPP (COGS) − Biaya Marketplace", "Gross Profit = Total Revenue − COGS − Marketplace Fees"),
        rows: [
          { label: "Total Revenue (Net Sales)", hint: t("Penjualan bersih setelah diskon & retur", "Net sales after discounts & returns"), valueText: formatIDR(data.revenue.current) },
          { label: "HPP / COGS", hint: t("Modal pokok barang terjual", "Cost of goods sold"), valueText: `- ${formatIDR(cogs)}`, kind: "deduct" },
          { label: t("Biaya Marketplace", "Marketplace Fees"), hint: t("Potongan komisi, layanan, transaksi & ongkir", "Commission, service, transaction & shipping deductions"), valueText: `- ${formatIDR(mpFees)}`, kind: "deduct" },
          { label: "Gross Profit", hint: t("Gross Margin {pct}% dari Net Sales", "Gross margin {pct}% of net sales", { pct: grossMarginPct }), valueText: formatIDR(data.gross_profit.current), kind: "total" },
        ],
        href: "/finance/profit-loss",
        hrefLabel: t("Buka Detail Profit & Loss", "Open Profit & Loss Details"),
      };
    }

    case "net_profit": {
      return {
        title: t("Net Profit (Laba Bersih Operasional)", "Net Profit (Operating)"),
        subtitle: periodText,
        headline: formatIDR(data.net_profit.current),
        trend: data.net_profit,
        prevLabel: `${t("Periode sebelumnya", "Previous period")}: ${formatIDR(data.net_profit.previous)} · Net Margin: ${data.net_margin_pct.current}% (Prev ${data.net_margin_pct.previous}%)`,
        formula: t("Net Profit = Gross Profit − Iklan − Cost Rules − Beban Operasional − Penyusutan/Maintenance/Bunga", "Net Profit = Gross Profit − Ads − Cost Rules − Operating Expenses − Depreciation/Maintenance/Interest"),
        rows: [
          { label: "Total Revenue (Net Sales)", valueText: formatIDR(data.revenue.current) },
          { label: t("HPP / COGS & Biaya Marketplace", "COGS & Marketplace Fees"), hint: `COGS ${formatIDRCompact(cogs)} + Fee MP ${formatIDRCompact(mpFees)}`, valueText: `- ${formatIDR(cogs + mpFees)}`, kind: "deduct" },
          { label: "Gross Profit", valueText: formatIDR(data.gross_profit.current), kind: "subtotal" },
          { label: t("Iklan & Promosi (Ad Spend)", "Advertising & Promotion (Ad Spend)"), valueText: `- ${formatIDR(adSpend)}`, kind: "deduct" },
          { label: t("Cost Rules & Beban Operasional", "Cost Rules & Operating Expenses"), hint: b ? `Rules ${formatIDRCompact(b.cost_rules_amt)} + Ledger ${formatIDRCompact(b.posted_expenses_amt)}` : t("Biaya operasional toko", "Store operating costs"), valueText: `- ${formatIDR(opRulesAndPosted)}`, kind: "deduct" },
          { label: t("Penyusutan, Maintenance & Bunga Pinjaman", "Depreciation, Maintenance & Loan Interest"), valueText: `- ${formatIDR(deprMaintInterest)}`, kind: "deduct" },
          { label: "Net Profit", hint: `Net Margin ${data.net_margin_pct.current}%`, valueText: formatIDR(data.net_profit.current), kind: "total" },
        ],
        href: "/finance/profit-management",
        hrefLabel: t("Kelola Alokasi Laba (Profit Management)", "Manage Profit Allocation (Profit Management)"),
      };
    }

    case "total_assets": {
      const manualCur = b?.manual_current_assets ?? Math.max(0, data.current_assets - (data.total_cash_bank + data.pending_settlement + data.inventory_value));
      const rows: DetailLine[] = [];
      if (b) {
        rows.push(
          { label: t("Kas & Rekening Bank Manual", "Manual Cash & Bank Accounts"), hint: t("Saldo aktif dari finance.cash_accounts", "Active balance from finance.cash_accounts"), valueText: formatIDR(b.manual_cash_balance) },
          { label: t("Saldo Wallet Marketplace", "Marketplace Wallet Balance"), hint: t("Saldo terakhir toko terhubung (finance.wallet_transactions)", "Latest balance of connected stores (finance.wallet_transactions)"), valueText: formatIDR(b.wallet_cash_balance) },
        );
      } else {
        rows.push({ label: t("Total Kas & Bank", "Total Cash & Bank"), hint: t("Kas manual + saldo wallet marketplace", "Manual cash + marketplace wallet balance"), valueText: formatIDR(data.total_cash_bank) });
      }
      rows.push(
        { label: t("Piutang Pencairan (Pending Settlement)", "Settlement Receivables (Pending Settlement)"), hint: t("Estimasi escrow order aktif periode ini yang belum cair", "Estimated escrow of this period's active orders not yet released"), valueText: formatIDR(data.pending_settlement) },
        { label: t("Nilai Persediaan (Inventory Value)", "Inventory Value"), hint: t("(Stok on_hand + incoming) × HPP varian", "(on_hand + incoming stock) × variant COGS"), valueText: formatIDR(data.inventory_value) },
        { label: t("Aset Lancar Manual Lainnya", "Other Manual Current Assets"), hint: t("Aset kelas CURRENT di Asset Management", "Assets of class CURRENT in Asset Management"), valueText: formatIDR(manualCur) },
        { label: t("Sub-total Current Assets (Aset Lancar)", "Sub-total Current Assets"), valueText: formatIDR(data.current_assets), kind: "subtotal" },
        { label: t("Aset Tetap (Fixed Assets)", "Fixed Assets"), hint: t("Nilai buku bersih (Net Book Value) aset kelas FIXED", "Net book value of FIXED assets"), valueText: formatIDR(data.fixed_assets) },
        { label: t("Aset Tak Berwujud (Intangible Assets)", "Intangible Assets"), hint: t("Nilai buku bersih aset kelas INTANGIBLE", "Net book value of INTANGIBLE assets"), valueText: formatIDR(data.intangible_assets) },
        { label: "Total Assets", hint: "Current Assets + Fixed Assets + Intangible Assets", valueText: formatIDR(data.total_assets), kind: "total" },
      );
      return {
        title: t("Total Assets (Rincian Aset)", "Total Assets (Breakdown)"),
        subtitle: t("Posisi neraca real-time", "Real-time balance sheet position"),
        headline: formatIDR(data.total_assets),
        formula: t("Total Assets = (Kas & Wallet + Pending Settlement + Persediaan + Aset Lancar Manual) + Fixed Assets + Intangible Assets", "Total Assets = (Cash & Wallet + Pending Settlement + Inventory + Manual Current Assets) + Fixed Assets + Intangible Assets"),
        rows,
        href: "/finance/assets",
        hrefLabel: t("Buka Asset Management", "Open Asset Management"),
      };
    }

    case "total_liabilities": {
      const recCur = b?.recorded_current_liabilities ?? data.current_liabilities;
      const poCur = b?.ongoing_po_liabilities ?? 0;
      const rows: DetailLine[] = [
        { label: t("Kewajiban Jangka Pendek Tercatat", "Recorded Current Liabilities"), hint: t("Hutang usaha/pinjaman kelas CURRENT di Liability Management", "Payables/loans of class CURRENT in Liability Management"), valueText: formatIDR(recCur) },
      ];
      if (b) {
        rows.push({ label: t("PO Tempo Berjalan (Auto-sync AP)", "Open Credit POs (Auto-sync AP)"), hint: t("Purchase Order non-CASH berstatus APPROVED / ORDERED / PARTIALLY_RECEIVED", "Non-CASH purchase orders with status APPROVED / ORDERED / PARTIALLY_RECEIVED"), valueText: formatIDR(poCur) });
      }
      rows.push(
        { label: "Sub-total Current Liabilities", valueText: formatIDR(data.current_liabilities), kind: "subtotal" },
        { label: t("Non-Current Liabilities (Jangka Panjang)", "Non-Current Liabilities (Long-term)"), hint: t("Pinjaman & kewajiban kelas NON_CURRENT", "Loans & liabilities of class NON_CURRENT"), valueText: formatIDR(data.non_current_liabilities) },
        { label: "Total Liabilities", valueText: formatIDR(data.total_liabilities), kind: "total" },
        {
          label: t("Kewajiban Melewati Jatuh Tempo (Overdue)", "Overdue Liabilities"),
          hint: b ? t("{n} kewajiban melewati due date", "{n} liabilities past due", { n: b.overdue_liabilities_count }) : t("Bagian dari kewajiban di atas yang sudah jatuh tempo", "The part of the liabilities above that is past due"),
          valueText: formatIDR(data.overdue_liabilities),
          kind: "info",
        },
      );
      return {
        title: t("Total Liabilities (Kewajiban & Hutang)", "Total Liabilities (Obligations & Debt)"),
        subtitle: t("Posisi kewajiban aktif (belum lunas)", "Active (unpaid) liabilities"),
        headline: formatIDR(data.total_liabilities),
        formula: t("Total Liabilities = Current Liabilities (termasuk PO Tempo berjalan) + Non-Current Liabilities", "Total Liabilities = Current Liabilities (including open credit POs) + Non-Current Liabilities"),
        rows,
        href: "/finance/liabilities",
        hrefLabel: t("Buka Liability Management", "Open Liability Management"),
      };
    }

    case "total_equity": {
      return {
        title: "Total Equity (Net Asset Value)",
        subtitle: t("Kekayaan bersih perusahaan (Assets − Liabilities)", "The company's net worth (Assets − Liabilities)"),
        headline: formatIDR(data.total_equity),
        formula: t("Total Equity = Total Assets − Total Liabilities = Modal & Akumulasi + Retained Earnings + Laba Periode Berjalan", "Total Equity = Total Assets − Total Liabilities = Capital & Accumulation + Retained Earnings + Current Period Earnings"),
        rows: [
          { label: "Total Assets", hint: t("Seluruh aset lancar & non-lancar", "All current & non-current assets"), valueText: formatIDR(data.total_assets) },
          { label: "Total Liabilities", hint: t("Seluruh kewajiban jangka pendek & panjang", "All short- & long-term liabilities"), valueText: `- ${formatIDR(data.total_liabilities)}`, kind: "deduct" },
          { label: "Total Equity (Net Asset Value)", valueText: formatIDR(data.total_equity), kind: "total" },
          { label: t("Modal Pemilik & Akumulasi Ekuitas Awal", "Owner's Capital & Opening Equity"), hint: t("Selisih ekuitas di luar laba ditahan & laba periode ini", "Equity apart from retained earnings & this period's earnings"), valueText: formatIDR(data.owner_capital), kind: "info" },
          { label: t("Laba Ditahan (Retained Earnings)", "Retained Earnings"), hint: t("Alokasi RETAINED_EARNINGS di Profit Management", "RETAINED_EARNINGS allocation in Profit Management"), valueText: formatIDR(data.retained_earnings), kind: "info" },
          { label: t("Laba Bersih Periode Berjalan", "Current Period Net Profit"), hint: periodText, valueText: formatIDR(data.net_profit.current), kind: "info" },
          { label: t("Modal Kerja Bersih (Working Capital)", "Net Working Capital"), hint: "Current Assets − Current Liabilities", valueText: formatIDR(data.working_capital), kind: "info" },
        ],
        href: "/finance/profit-management",
        hrefLabel: t("Buka Profit Management", "Open Profit Management"),
      };
    }

    case "available_cash": {
      const poCash = data.po_cash_outflow ?? 0;
      const rows: DetailLine[] = [];
      if (b) {
        rows.push(
          { label: t("Saldo Kas & Bank Manual", "Manual Cash & Bank Balance"), hint: t("Rekening kas/bank aktif", "Active cash/bank accounts"), valueText: formatIDR(b.manual_cash_balance) },
          { label: t("Saldo Wallet Marketplace", "Marketplace Wallet Balance"), hint: t("Saldo aktif siap tarik di marketplace", "Active balance ready to withdraw on the marketplace"), valueText: formatIDR(b.wallet_cash_balance) },
        );
      }
      rows.push(
        { label: t("Total Kas & Bank", "Total Cash & Bank"), valueText: formatIDR(data.total_cash_bank), kind: "subtotal" },
        { label: t("Dana Dicadangkan (Reserved Cash)", "Reserved Cash"), hint: t("Saldo yang dikunci/dicadangkan pada akun kas", "Balance locked/reserved on cash accounts"), valueText: `- ${formatIDR(data.reserved_cash)}`, kind: "deduct" },
        { label: t("Available Cash (Kas Siap Pakai)", "Available Cash (Ready to Use)"), valueText: formatIDR(data.available_cash), kind: "total" },
        { label: t("Cash Inflow (Arus Kas Masuk Periode Ini)", "Cash Inflow (This Period)"), hint: periodText, valueText: formatIDR(data.cash_inflow), kind: "info" },
        { label: t("Cash Outflow (Arus Kas Keluar Periode Ini)", "Cash Outflow (This Period)"), hint: `${t("Termasuk PO (Cash)", "Including PO (Cash)")}: ${formatIDR(poCash)}`, valueText: `- ${formatIDR(data.cash_outflow)}`, kind: "info" },
        { label: t("Pembelian PO (Cash / CBD)", "PO Purchases (Cash / CBD)"), hint: t("Bagian dari Cash Outflow untuk pembelian stok tunai", "The part of cash outflow spent on cash stock purchases"), valueText: formatIDR(poCash), kind: "info" },
        { label: "Net Cash Flow (Inflow − Outflow)", hint: `Operating ${formatIDRCompact(data.operating_cash_flow)} · Investing ${formatIDRCompact(data.investing_cash_flow)} · Financing ${formatIDRCompact(data.financing_cash_flow)}`, valueText: formatIDR(data.net_cash_flow), kind: "info" },
        { label: t("Pending Settlement (Belum Masuk Kas)", "Pending Settlement (Not Yet in Cash)"), hint: t("Estimasi pencairan marketplace yang masih ditahan escrow", "Estimated marketplace payouts still held in escrow"), valueText: formatIDR(data.pending_settlement), kind: "info" },
        { label: "Target Minimum Cash Reserve (1.5× Burn Rate)", hint: `Burn Rate ${formatIDR(data.cash_burn_rate_monthly)}/${t("bln", "mo")} · Runway ${data.cash_runway_months} ${t("bln", "mo")}`, valueText: formatIDR(data.minimum_cash_reserve), kind: "info" },
      );
      return {
        title: "Available Cash & Net Cash Flow",
        subtitle: periodText,
        headline: formatIDR(data.available_cash),
        formula: t("Available Cash = Total Kas & Bank − Reserved Cash · Net CF = Cash Inflow − Cash Outflow", "Available Cash = Total Cash & Bank − Reserved Cash · Net CF = Cash Inflow − Cash Outflow"),
        rows,
        href: "/finance/cash-flow",
        hrefLabel: t("Buka Cash Flow Management", "Open Cash Flow Management"),
      };
    }
  }
}

function SummaryCardDetailModal({
  cardKey,
  data,
  onClose,
}: {
  cardKey: SummaryCardKey;
  data: FinancialOverviewResponse;
  onClose: () => void;
}) {
  const { t } = useLocale();
  const cfg = buildSummaryCardDetail(cardKey, data, t);

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-[2px]"
      onClick={onClose}
    >
      <div
        className="relative flex max-h-[88vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white shadow-xl"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div className="flex items-start justify-between gap-3 border-b border-[#E6ECF5] px-6 py-4">
          <div>
            <p className="text-[11px] font-semibold tracking-wide text-[#2563EB] uppercase">
              Financial Summary Detail · {cfg.subtitle}
            </p>
            <h3 className="mt-0.5 text-[17px] font-bold text-[#0F172A]">{cfg.title}</h3>
            <div className="mt-1.5 flex flex-wrap items-center gap-2">
              <span className="text-[22px] font-extrabold text-[#0F172A]">{cfg.headline}</span>
              {cfg.trend && <TrendBadge m={cfg.trend} />}
            </div>
            {cfg.prevLabel && <p className="mt-1 text-[11.5px] text-[#64748B]">{cfg.prevLabel}</p>}
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label={t("Tutup detail", "Close details")}
            className="rounded-xl border border-[#E6ECF5] p-1.5 text-[#64748B] hover:bg-slate-50 hover:text-[#0F172A]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        {/* Body */}
        <div className="flex-1 space-y-4 overflow-y-auto px-6 py-4">
          <div className="rounded-xl border border-blue-100 bg-blue-50/60 px-3.5 py-2.5 text-[12px] text-[#1E3A8A]">
            <span className="font-semibold">{t("Rumus:", "Formula:")} </span>
            {cfg.formula}
          </div>

          <div className="divide-y divide-[#EEF2F7] rounded-xl border border-[#E6ECF5]">
            {cfg.rows.map((r, idx) => {
              const isTotal = r.kind === "total";
              const isSubtotal = r.kind === "subtotal";
              const isDeduct = r.kind === "deduct";
              const isInfo = r.kind === "info";
              return (
                <div
                  key={`${r.label}-${idx}`}
                  className={`flex items-center justify-between gap-4 px-4 py-2.5 text-[12.5px] ${
                    isTotal
                      ? "bg-slate-900 text-white"
                      : isSubtotal
                        ? "bg-[#F8FAFC] font-semibold text-[#0F172A]"
                        : isInfo
                          ? "bg-slate-50/60 text-[#475569]"
                          : "bg-white text-[#0F172A]"
                  }`}
                >
                  <div className="min-w-0">
                    <p className={isTotal || isSubtotal ? "font-semibold" : "font-medium"}>
                      {isInfo ? `• ${r.label}` : r.label}
                    </p>
                    {r.hint && (
                      <p className={`mt-0.5 text-[11px] ${isTotal ? "text-slate-300" : "text-[#64748B]"}`}>
                        {r.hint}
                      </p>
                    )}
                  </div>
                  <span
                    className={`shrink-0 font-mono text-[13px] ${
                      isTotal
                        ? "font-bold text-white"
                        : isDeduct
                          ? "font-semibold text-rose-600"
                          : "font-semibold"
                    }`}
                  >
                    {r.valueText}
                  </span>
                </div>
              );
            })}
          </div>
        </div>

        {/* Footer */}
        <div className="flex items-center justify-between border-t border-[#E6ECF5] bg-[#F8FAFC] px-6 py-3">
          <button
            type="button"
            onClick={onClose}
            className="rounded-xl border border-[#CBD5E1] bg-white px-3.5 py-1.5 text-[12px] font-medium text-[#334155] hover:bg-slate-50"
          >
            {t("Tutup", "Close")}
          </button>
          <Link
            href={cfg.href}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[#2563EB] px-4 py-1.5 text-[12px] font-semibold text-white hover:bg-[#1D4ED8]"
          >
            {cfg.hrefLabel}
            <ExternalLink className="h-3.5 w-3.5" />
          </Link>
        </div>
      </div>
    </div>
  );
}
