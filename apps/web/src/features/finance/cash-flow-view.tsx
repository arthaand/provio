"use client";

import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowDownLeft,
  ArrowLeftRight,
  ArrowUpRight,
  Building2,
  CheckCircle2,
  Download,
  FileBarChart2,
  FileText,
  Landmark,
  LayoutDashboard,
  PieChart as PieChartIcon,
  Plus,
  RefreshCw,
  Search,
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
  Legend,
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
import { useResponsiveDateRange } from "@/features/dashboard/use-responsive-date-range";

type CashTab =
  | "overview"
  | "inflow"
  | "outflow"
  | "transactions"
  | "position"
  | "accounts"
  | "forecast"
  | "budget"
  | "reconciliation"
  | "reports";

type CashAccount = {
  id: string;
  account_name: string;
  account_number_masked: string;
  bank_name: string;
  account_type: string;
  opening_balance: number;
  current_balance: number;
  available_balance: number;
  reserved_balance: number;
  currency: string;
  is_active: boolean;
  is_synced?: boolean;
  updated_at: string;
};

type CashTx = {
  id: string;
  tx_code: string;
  tx_date: string;
  direction: "INFLOW" | "OUTFLOW" | "TRANSFER";
  activity_type: "OPERATING" | "INVESTING" | "FINANCING" | "INTERNAL_TRANSFER";
  category: string;
  description: string;
  counterparty: string;
  reference_number: string;
  payment_method: string;
  account_id: string;
  account_name: string;
  destination_account_id: string;
  destination_account_name: string;
  amount: number;
  transfer_fee: number;
  currency: string;
  status: string;
  is_reconciled: boolean;
  source_module?: string;
  notes: string;
};

type CashFlowOverviewResponse = {
  period_from: string;
  period_to: string;
  kpis: {
    total_cash_inflow: number;
    total_cash_outflow: number;
    net_cash_flow: number;
    opening_cash_balance: number;
    closing_cash_balance: number;
    available_cash: number;
    reserved_cash: number;
    pending_settlement: number;
    operating_cash_flow: number;
    investing_cash_flow: number;
    financing_cash_flow: number;
    inflow_count: number;
    outflow_count: number;
    avg_daily_inflow: number;
    avg_daily_outflow: number;
    cash_burn_rate_monthly: number;
    cash_runway_months: number;
    free_cash_flow: number;
    cash_flow_margin_pct: number;
    upcoming_payments_30d: number;
    expected_receivables: number;
    minimum_cash_reserve: number;
  };
  indirect_summary: {
    net_profit: number;
    depreciation_add_back: number;
    working_capital_adj: number;
    operating_cf_indirect: number;
    investing_cf: number;
    financing_cf: number;
    net_change_in_cash: number;
  };
  accounts: CashAccount[];
  transactions: CashTx[];
  budgets: Array<{
    id: string;
    period_ym: string;
    direction: string;
    activity_type: string;
    category: string;
    department: string;
    planned_amount: number;
    actual_amount: number;
    variance: number;
    variance_pct: number;
    notes: string;
  }>;
  reconciliations: Array<{
    id: string;
    account_id: string;
    account_name: string;
    reconciliation_date: string;
    book_balance: number;
    bank_statement_balance: number;
    difference: number;
    matched_count: number;
    unmatched_count: number;
    status: string;
    notes: string;
    confirmed_by: string;
  }>;
  monthly_trend: Array<{ period: string; inflow: number; outflow: number; net: number; position: number }>;
  composition: Array<{ category: string; direction: string; activity_type: string; amount: number }>;
  cache_hit?: boolean;
};

const TABS: Array<{ key: CashTab; label: string; icon: typeof LayoutDashboard }> = [
  { key: "overview", label: "Cash Flow Overview", icon: LayoutDashboard },
  { key: "inflow", label: "Cash Inflow", icon: ArrowDownLeft },
  { key: "outflow", label: "Cash Outflow", icon: ArrowUpRight },
  { key: "transactions", label: "Cash Transactions", icon: ArrowLeftRight },
  { key: "position", label: "Cash Position", icon: Wallet },
  { key: "accounts", label: "Bank & Cash Accounts", icon: Landmark },
  { key: "forecast", label: "Cash Forecast", icon: TrendingUp },
  { key: "budget", label: "Cash Budget", icon: PieChartIcon },
  { key: "reconciliation", label: "Reconciliation", icon: CheckCircle2 },
  { key: "reports", label: "Reports", icon: FileBarChart2 },
];

const INFLOW_CATEGORIES: Record<string, string[]> = {
  OPERATING: ["Sales Revenue", "Marketplace Settlement", "Customer Payments", "Accounts Receivable Collection", "Service Revenue", "Other Operating Receipts"],
  INVESTING: ["Sale of Fixed Assets", "Investment Returns", "Other Investment Proceeds"],
  FINANCING: ["Owner Capital Injection", "Loan Proceeds", "Additional Paid-in Capital", "Other Financing Receipts"],
};

const OUTFLOW_CATEGORIES: Record<string, string[]> = {
  OPERATING: ["Supplier Payments", "Inventory Purchases", "Employee Salaries", "Operational Expenses", "Advertising & Marketing", "Rent & Utilities", "Shipping & Logistics", "Marketplace Fees", "Tax Payments", "Interest Payments", "Other Operating Payments"],
  INVESTING: ["Fixed Asset Purchases", "Equipment Purchases", "Property Purchases", "Software & Technology Investments", "Other Investment Payments"],
  FINANCING: ["Loan Principal Repayment", "Owner Dividend", "Owner Withdrawals", "Capital Repayment", "Other Financing Payments"],
};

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

export function CashFlowView() {
  const qc = useQueryClient();
  const { selectedStoreScope } = useSellerStores();
  const [activeTab, setActiveTab] = useState<CashTab>("overview");
  const [dateRange, setDateRange] = useResponsiveDateRange("LAST_30_DAYS");
  const months = useMemo(() => monthsOf([]), []);
  const [forceRefreshTick, setForceRefreshTick] = useState(0);
  const [notice, setNotice] = useState<string | null>(null);
  const [txSearch, setTxSearch] = useState("");

  // Transaction Modal
  const [showTxModal, setShowTxModal] = useState(false);
  const [txDir, setTxDir] = useState<"INFLOW" | "OUTFLOW" | "TRANSFER">("INFLOW");
  const [txActivity, setTxActivity] = useState<"OPERATING" | "INVESTING" | "FINANCING">("OPERATING");
  const [txCat, setTxCat] = useState("Marketplace Settlement");
  const [txDate, setTxDate] = useState(() => new Date().toISOString().slice(0, 10));
  const [txAccountId, setTxAccountId] = useState("");
  const [txDestAccountId, setTxDestAccountId] = useState("");
  const [txAmount, setTxAmount] = useState("");
  const [txFee, setTxFee] = useState("0");
  const [txCounterparty, setTxCounterparty] = useState("");
  const [txRef, setTxRef] = useState("");
  const [txMethod, setTxMethod] = useState("BANK_TRANSFER");
  const [txDesc, setTxDesc] = useState("");

  // Account Form (Create / Edit)
  const [editingAccId, setEditingAccId] = useState<string | null>(null);
  const [accName, setAccName] = useState("");
  const [accNum, setAccNum] = useState("");
  const [accBank, setAccBank] = useState("");
  const [accType, setAccType] = useState("OPERATIONAL_BANK");
  const [accOpening, setAccOpening] = useState("0");
  const [accReserved, setAccReserved] = useState("0");

  // Forecast Controls
  const [forecastDays, setForecastDays] = useState(30);
  const [forecastScenario, setForecastScenario] = useState<"OPTIMISTIC" | "NORMAL" | "PESSIMISTIC">("NORMAL");

  // Budget Form
  const [bPeriod, setBPeriod] = useState(() => new Date().toISOString().slice(0, 7));
  const [bDir, setBDir] = useState<"INFLOW" | "OUTFLOW">("OUTFLOW");
  const [bCat, setBCat] = useState("Inventory Purchases");
  const [bDept, setBDept] = useState("Operasional");
  const [bPlanned, setBPlanned] = useState("");

  // Reconciliation Form
  const [reconAccountId, setReconAccountId] = useState("");
  const [reconDate, setReconDate] = useState(() => new Date().toISOString().slice(0, 10));
  const [reconBankBal, setReconBankBal] = useState("");
  const [reconNotes, setReconNotes] = useState("");

  useEffect(() => {
    const t = new URLSearchParams(window.location.search).get("tab") as CashTab | null;
    if (t && TABS.some((x) => x.key === t)) {
      setActiveTab(t);
    }
  }, []);

  const selectTab = (tab: CashTab) => {
    setActiveTab(tab);
    const url = new URL(window.location.href);
    url.searchParams.set("tab", tab);
    window.history.replaceState({}, "", url.toString());
  };

  const bounds = useMemo(() => dateRangeBounds(dateRange), [dateRange]);

  const { data, isLoading, isFetching, error } = useQuery({
    queryKey: ["finance-cash-flow", selectedStoreScope, bounds.from, bounds.to, forceRefreshTick],
    queryFn: () =>
      api<CashFlowOverviewResponse>("/finance/cash-flow/overview", {
        query: {
          from: bounds.from,
          to: bounds.to,
          ...(forceRefreshTick > 0 ? { refresh: "1" } : {}),
        },
      }),
    staleTime: 60_000,
  });

  const invalidate = () => qc.invalidateQueries({ queryKey: ["finance-cash-flow"] });

  const openTxModal = (dir: "INFLOW" | "OUTFLOW" | "TRANSFER") => {
    setTxDir(dir);
    setTxActivity("OPERATING");
    setTxCat(dir === "INFLOW" ? INFLOW_CATEGORIES.OPERATING[0] : dir === "OUTFLOW" ? OUTFLOW_CATEGORIES.OPERATING[0] : "Internal Fund Transfer");
    setTxAmount("");
    setTxFee("0");
    setTxCounterparty("");
    setTxRef("");
    setTxDesc("");
    if ((data?.accounts ?? []).length > 0 && !txAccountId) {
      setTxAccountId(data!.accounts[0].id);
    }
    setShowTxModal(true);
  };

  const createTxMut = useMutation({
    mutationFn: () =>
      api("/finance/cash-flow/transactions", {
        method: "POST",
        body: {
          idempotency_key: `cf-${txDir}-${Date.now()}`,
          tx_date: txDate,
          direction: txDir,
          activity_type: txDir === "TRANSFER" ? "INTERNAL_TRANSFER" : txActivity,
          category: txDir === "TRANSFER" ? "Internal Fund Transfer" : txCat,
          description: txDesc.trim(),
          counterparty: txCounterparty.trim(),
          reference_number: txRef.trim(),
          payment_method: txMethod,
          account_id: txAccountId,
          destination_account_id: txDir === "TRANSFER" ? txDestAccountId : "",
          amount: Number(txAmount) || 0,
          transfer_fee: Number(txFee) || 0,
          status: "POSTED",
        },
      }),
    onSuccess: () => {
      setShowTxModal(false);
      setNotice("Transaksi kas berhasil diposting dan saldo rekening diperbarui.");
      invalidate();
    },
    onError: (e: Error) => setNotice(`Gagal mencatat transaksi: ${e.message}`),
  });

  const reverseTxMut = useMutation({
    mutationFn: (id: string) => api(`/finance/cash-flow/transactions/${id}/reverse`, { method: "POST" }),
    onSuccess: () => {
      setNotice("Transaksi berhasil di-reverse dan saldo rekening dikembalikan.");
      invalidate();
    },
    onError: (e: Error) => setNotice(`Gagal reverse transaksi: ${e.message}`),
  });

  const resetAccountForm = () => {
    setEditingAccId(null);
    setAccName("");
    setAccNum("");
    setAccBank("");
    setAccType("OPERATIONAL_BANK");
    setAccOpening("0");
    setAccReserved("0");
  };

  const startEditAccount = (a: CashAccount) => {
    setEditingAccId(a.id);
    setAccName(a.account_name);
    setAccNum("");
    setAccBank(a.bank_name);
    setAccType(a.account_type);
    setAccOpening(String(a.opening_balance));
    setAccReserved(String(a.reserved_balance));
  };

  const saveAccMut = useMutation({
    mutationFn: () => {
      const payload = {
        account_name: accName.trim(),
        account_number: accNum.trim(),
        bank_name: accBank.trim(),
        account_type: accType,
        opening_balance: Number(accOpening) || 0,
        reserved_balance: Number(accReserved) || 0,
        currency: "IDR",
      };
      if (editingAccId) {
        return api(`/finance/cash-flow/accounts/${editingAccId}`, { method: "PUT", body: payload });
      }
      return api("/finance/cash-flow/accounts", { method: "POST", body: payload });
    },
    onSuccess: () => {
      const wasEdit = !!editingAccId;
      resetAccountForm();
      setNotice(wasEdit ? "Rekening bank / kas berhasil diperbarui." : "Rekening bank / kas berhasil ditambahkan.");
      invalidate();
    },
    onError: (e: Error) => setNotice(`Gagal menyimpan rekening: ${e.message}`),
  });

  const deleteAccMut = useMutation({
    mutationFn: (id: string) => api(`/finance/cash-flow/accounts/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      resetAccountForm();
      setNotice("Rekening berhasil dihapus / dinonaktifkan.");
      invalidate();
    },
    onError: (e: Error) => setNotice(`Gagal menghapus rekening: ${e.message}`),
  });

  const saveBudgetMut = useMutation({
    mutationFn: () =>
      api("/finance/cash-flow/budgets", {
        method: "POST",
        body: {
          period_ym: bPeriod,
          direction: bDir,
          activity_type: "OPERATING",
          category: bCat.trim(),
          department: bDept.trim(),
          planned_amount: Number(bPlanned) || 0,
        },
      }),
    onSuccess: () => {
      setBPlanned("");
      setNotice("Anggaran arus kas berhasil disimpan.");
      invalidate();
    },
    onError: (e: Error) => setNotice(`Gagal menyimpan anggaran: ${e.message}`),
  });

  const toggleReconMut = useMutation({
    mutationFn: ({ id, reconciled }: { id: string; reconciled: boolean }) =>
      api(`/finance/cash-flow/transactions/${id}/reconcile`, {
        method: "POST",
        body: { reconciled },
      }),
    onSuccess: () => invalidate(),
  });

  const confirmReconMut = useMutation({
    mutationFn: () =>
      api("/finance/cash-flow/reconciliations", {
        method: "POST",
        body: {
          account_id: reconAccountId,
          reconciliation_date: reconDate,
          bank_statement_balance: Number(reconBankBal) || 0,
          notes: reconNotes.trim(),
        },
      }),
    onSuccess: () => {
      setReconBankBal("");
      setReconNotes("");
      setNotice("Rekonsiliasi bank berhasil dikonfirmasi dan dicatat ke audit log.");
      invalidate();
    },
    onError: (e: Error) => setNotice(`Gagal konfirmasi rekonsiliasi: ${e.message}`),
  });

  const accounts = data?.accounts ?? [];
  const txs = data?.transactions ?? [];
  const inflows = useMemo(() => txs.filter((t) => t.direction === "INFLOW"), [txs]);
  const outflows = useMemo(() => txs.filter((t) => t.direction === "OUTFLOW"), [txs]);
  const filteredTxs = useMemo(() => {
    const q = txSearch.trim().toLowerCase();
    if (!q) return txs;
    return txs.filter((t) => `${t.tx_code} ${t.category} ${t.counterparty} ${t.description} ${t.account_name}`.toLowerCase().includes(q));
  }, [txs, txSearch]);

  const k = data?.kpis;
  const ind = data?.indirect_summary;

  // Dynamic Cash Forecast Simulation (Optimistic / Normal / Pessimistic)
  const forecastSeries = useMemo(() => {
    if (!k) return [];
    const inMult = forecastScenario === "OPTIMISTIC" ? 1.15 : forecastScenario === "PESSIMISTIC" ? 0.8 : 1.0;
    const outMult = forecastScenario === "OPTIMISTIC" ? 0.92 : forecastScenario === "PESSIMISTIC" ? 1.15 : 1.0;
    const dailyIn = k.avg_daily_inflow * inMult + (k.expected_receivables / Math.max(14, forecastDays));
    const dailyOut = k.avg_daily_outflow * outMult + (k.upcoming_payments_30d / Math.max(30, forecastDays));
    const steps = Math.min(12, Math.max(4, Math.ceil(forecastDays / (forecastDays <= 30 ? 5 : 15))));
    const stepDays = forecastDays / steps;
    let bal = k.available_cash;
    const pts = [{ label: "Hari Ini", balance: Math.round(bal), inflow: 0, outflow: 0 }];
    for (let i = 1; i <= steps; i++) {
      const inf = dailyIn * stepDays;
      const outf = dailyOut * stepDays;
      bal += inf - outf;
      pts.push({
        label: `+${Math.round(i * stepDays)} hr`,
        balance: Math.round(bal),
        inflow: Math.round(inf),
        outflow: Math.round(outf),
      });
    }
    return pts;
  }, [k, forecastDays, forecastScenario]);

  const minProjectedBalance = useMemo(() => {
    if (forecastSeries.length === 0) return 0;
    return Math.min(...forecastSeries.map((p) => p.balance));
  }, [forecastSeries]);

  return (
    <div className="space-y-5 pb-10">
      <EnterprisePageHeader
        title="Cash Flow Management"
        description="Pantau arus kas masuk & keluar (Operating, Investing, Financing), posisi kas/bank, transfer internal, proyeksi likuiditas, anggaran, dan rekonsiliasi bank."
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
            <button
              type="button"
              onClick={() => openTxModal("INFLOW")}
              className="inline-flex items-center gap-1.5 rounded-xl bg-emerald-600 px-3 py-2 text-[12px] font-semibold text-white hover:bg-emerald-700"
            >
              <Plus className="h-3.5 w-3.5" /> Inflow
            </button>
            <button
              type="button"
              onClick={() => openTxModal("OUTFLOW")}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[#2563EB] px-3 py-2 text-[12px] font-semibold text-white hover:bg-[#1D4ED8]"
            >
              <Plus className="h-3.5 w-3.5" /> Outflow
            </button>
          </div>
        }
      />

      {notice && (
        <div className="flex items-center justify-between rounded-xl border border-blue-200 bg-blue-50 px-4 py-2.5 text-[12.5px] text-blue-800">
          <span>{notice}</span>
          <button type="button" onClick={() => setNotice(null)} className="text-blue-600 hover:text-blue-900">
            <X className="h-4 w-4" />
          </button>
        </div>
      )}

      {/* 10 Internal Tabs */}
      <div className="flex flex-wrap gap-1.5 rounded-2xl border border-[#E6ECF5] bg-white p-1.5 shadow-2xs">
        {TABS.map(({ key, label, icon: Icon }) => (
          <button
            key={key}
            type="button"
            onClick={() => selectTab(key)}
            className={`inline-flex items-center gap-1.5 rounded-xl px-3 py-1.5 text-[12px] font-medium transition ${
              activeTab === key
                ? "bg-[#2563EB] text-white shadow-xs"
                : "text-[#475569] hover:bg-[#F1F5F9] hover:text-[#0F172A]"
            }`}
          >
            <Icon className="h-3.5 w-3.5" />
            {label}
          </button>
        ))}
      </div>

      {isLoading ? (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-10 text-center text-[13px] text-[#64748B]">
          Memuat data Cash Flow Management...
        </div>
      ) : error ? (
        <div className="rounded-2xl border border-rose-200 bg-rose-50 p-5 text-[13px] text-rose-700">
          Gagal memuat data Cash Flow: {(error as Error).message}
        </div>
      ) : null}

      {/* TAB 1: OVERVIEW */}
      {!isLoading && activeTab === "overview" && k && (
        <div className="space-y-5">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
            {[
              { label: "Total Cash Inflow", value: formatIDR(k.total_cash_inflow), sub: `${k.inflow_count} transaksi · Avg ${formatIDR(k.avg_daily_inflow)}/hr`, tone: "emerald" },
              { label: "Total Cash Outflow", value: formatIDR(k.total_cash_outflow), sub: `${k.outflow_count} transaksi · Avg ${formatIDR(k.avg_daily_outflow)}/hr`, tone: "rose" },
              { label: "Net Cash Flow", value: formatIDR(k.net_cash_flow), sub: `Margin arus kas: ${k.cash_flow_margin_pct}%`, tone: "blue" },
              { label: "Available Cash (Bank & Kas)", value: formatIDR(k.available_cash), sub: `Closing: ${formatIDR(k.closing_cash_balance)} · Reserved: ${formatIDR(k.reserved_cash)}` },
              { label: "Operating Cash Flow", value: formatIDR(k.operating_cash_flow), sub: `Free Cash Flow (FCF): ${formatIDR(k.free_cash_flow)}` },
              { label: "Investing & Financing CF", value: `${formatIDRCompact(k.investing_cash_flow)} / ${formatIDRCompact(k.financing_cash_flow)}`, sub: "Investing CF / Financing CF" },
              { label: "Cash Burn Rate & Runway", value: k.cash_runway_months > 0 ? `${k.cash_runway_months} Bulan` : "N/A", sub: `Burn rate: ${formatIDR(k.cash_burn_rate_monthly)}/bln` },
              { label: "Pending Settlement vs Tagihan 30hr", value: formatIDR(k.pending_settlement), sub: `Tagihan 30hr: ${formatIDR(k.upcoming_payments_30d)} (terpisah dari kas bank)` },
            ].map((card) => (
              <div
                key={card.label}
                className={`rounded-2xl border p-4 shadow-2xs ${
                  card.tone === "blue"
                    ? "border-blue-200 bg-blue-50/50"
                    : card.tone === "emerald"
                      ? "border-emerald-200 bg-emerald-50/30"
                      : card.tone === "rose"
                        ? "border-rose-200 bg-rose-50/30"
                        : "border-[#E6ECF5] bg-white"
                }`}
              >
                <p className="text-[11.5px] font-medium text-[#64748B]">{card.label}</p>
                <p className="mt-1 text-[19px] font-bold tracking-tight text-[#0F172A]">{card.value}</p>
                <p className="mt-1 text-[11px] text-[#64748B]">{card.sub}</p>
              </div>
            ))}
          </div>

          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Cash Flow Trend (Inflow vs Outflow)</h3>
              <p className="text-[11.5px] text-[#64748B]">Perbandingan arus kas masuk dan keluar 6 bulan terakhir (tanpa internal transfer)</p>
              <div className="mt-4 h-[240px]">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={data?.monthly_trend ?? []}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#E2E8F0" />
                    <XAxis dataKey="period" tick={{ fontSize: 11 }} />
                    <YAxis tickFormatter={(v) => formatIDRCompact(v)} tick={{ fontSize: 11 }} />
                    <Tooltip formatter={(v: number) => formatIDR(v)} />
                    <Legend />
                    <Bar dataKey="inflow" name="Cash Inflow" fill="#10B981" radius={[4, 4, 0, 0]} />
                    <Bar dataKey="outflow" name="Cash Outflow" fill="#EF4444" radius={[4, 4, 0, 0]} />
                  </BarChart>
                </ResponsiveContainer>
              </div>
            </div>

            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Cash Position Trend</h3>
              <p className="text-[11.5px] text-[#64748B]">Perkembangan saldo kas & bank perusahaan 6 bulan terakhir</p>
              <div className="mt-4 h-[240px]">
                <ResponsiveContainer width="100%" height="100%">
                  <AreaChart data={data?.monthly_trend ?? []}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#E2E8F0" />
                    <XAxis dataKey="period" tick={{ fontSize: 11 }} />
                    <YAxis tickFormatter={(v) => formatIDRCompact(v)} tick={{ fontSize: 11 }} />
                    <Tooltip formatter={(v: number) => formatIDR(v)} />
                    <Area type="monotone" dataKey="position" name="Saldo Kas" stroke="#2563EB" fill="#DBEAFE" strokeWidth={2} />
                  </AreaChart>
                </ResponsiveContainer>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* TAB 2: CASH INFLOW */}
      {!isLoading && activeTab === "inflow" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 flex items-center justify-between">
            <div>
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Cash Inflow (Arus Kas Masuk)</h3>
              <p className="text-[12px] text-[#64748B]">Operating (Sales, Settlement, AR), Investing (Penjualan Aset), dan Financing (Modal, Pinjaman).</p>
            </div>
            <button type="button" onClick={() => openTxModal("INFLOW")} className="inline-flex items-center gap-1.5 rounded-xl bg-emerald-600 px-3 py-1.5 text-[12px] font-semibold text-white hover:bg-emerald-700">
              <Plus className="h-3.5 w-3.5" /> Record Cash Inflow
            </button>
          </div>
          <CashTxTable items={inflows} onReverse={(id) => reverseTxMut.mutate(id)} emptyText="Belum ada transaksi kas masuk." />
        </div>
      )}

      {/* TAB 3: CASH OUTFLOW */}
      {!isLoading && activeTab === "outflow" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 flex items-center justify-between">
            <div>
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Cash Outflow (Arus Kas Keluar)</h3>
              <p className="text-[12px] text-[#64748B]">Supplier, Gaji, Iklan, Pajak, Pembelian Aset, Pembayaran Pokok Pinjaman, dan Dividen.</p>
            </div>
            <button type="button" onClick={() => openTxModal("OUTFLOW")} className="inline-flex items-center gap-1.5 rounded-xl bg-[#2563EB] px-3 py-1.5 text-[12px] font-semibold text-white hover:bg-[#1D4ED8]">
              <Plus className="h-3.5 w-3.5" /> Record Cash Outflow
            </button>
          </div>
          <CashTxTable items={outflows} onReverse={(id) => reverseTxMut.mutate(id)} emptyText="Belum ada transaksi kas keluar." />
        </div>
      )}

      {/* TAB 4: ALL TRANSACTIONS */}
      {!isLoading && activeTab === "transactions" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="relative">
              <Search className="pointer-events-none absolute left-3 top-2.5 h-3.5 w-3.5 text-[#94A3B8]" />
              <input value={txSearch} onChange={(e) => setTxSearch(e.target.value)} placeholder="Cari kode, kategori, pihak, rekening..." className="rounded-xl border border-[#E2E8F0] pl-8 pr-3 py-1.5 text-[12.5px]" />
            </div>
            <div className="flex items-center gap-2">
              <button type="button" onClick={() => openTxModal("TRANSFER")} className="inline-flex items-center gap-1.5 rounded-xl border border-[#E2E8F0] px-3 py-1.5 text-[12px] font-medium text-[#334155] hover:bg-[#F8FAFC]">
                <ArrowLeftRight className="h-3.5 w-3.5" /> Internal Transfer
              </button>
              <button
                type="button"
                onClick={() =>
                  exportCSV(
                    `cash-transactions-${bounds.from}.csv`,
                    ["Code", "Date", "Direction", "Activity", "Category", "Counterparty", "Account", "Amount", "Status", "Reconciled"],
                    filteredTxs.map((t) => [t.tx_code, t.tx_date, t.direction, t.activity_type, t.category, t.counterparty, t.account_name, t.amount, t.status, t.is_reconciled ? "YES" : "NO"]),
                  )
                }
                className="inline-flex items-center gap-1.5 rounded-xl border border-[#E2E8F0] px-3 py-1.5 text-[12px] font-medium text-[#334155] hover:bg-[#F8FAFC]"
              >
                <Download className="h-3.5 w-3.5" /> Export CSV
              </button>
            </div>
          </div>
          <CashTxTable items={filteredTxs} onReverse={(id) => reverseTxMut.mutate(id)} emptyText="Belum ada transaksi kas." />
        </div>
      )}

      {/* TAB 5: CASH POSITION */}
      {!isLoading && activeTab === "position" && k && (
        <div className="space-y-5">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <div className="rounded-2xl border border-blue-200 bg-blue-50/50 p-4">
              <p className="text-[11.5px] text-[#64748B]">Book / Bank Balance (Total)</p>
              <p className="mt-1 text-[20px] font-bold text-[#1D4ED8]">{formatIDR(k.closing_cash_balance)}</p>
              <p className="mt-1 text-[11px] text-[#64748B]">Opening {formatIDR(k.opening_cash_balance)} + Net {formatIDR(k.net_cash_flow)}</p>
            </div>
            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4">
              <p className="text-[11.5px] text-[#64748B]">Available Cash (Siap Pakai)</p>
              <p className="mt-1 text-[20px] font-bold text-emerald-700">{formatIDR(k.available_cash)}</p>
              <p className="mt-1 text-[11px] text-[#64748B]">Book Balance − Reserved Cash</p>
            </div>
            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4">
              <p className="text-[11.5px] text-[#64748B]">Reserved / Restricted Cash</p>
              <p className="mt-1 text-[20px] font-bold text-[#0F172A]">{formatIDR(k.reserved_cash)}</p>
              <p className="mt-1 text-[11px] text-[#64748B]">Dana cadangan yang dikunci di rekening</p>
            </div>
            <div className="rounded-2xl border border-amber-200 bg-amber-50/50 p-4">
              <p className="text-[11.5px] text-amber-800">Pending Marketplace Settlement</p>
              <p className="mt-1 text-[20px] font-bold text-amber-900">{formatIDR(k.pending_settlement)}</p>
              <p className="mt-1 text-[11px] text-amber-700">Belum cair — dipisah dari saldo kas bank</p>
            </div>
          </div>

          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs flex flex-wrap items-center justify-between gap-3">
            <div>
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Internal Fund Transfer (Antar Rekening)</h3>
              <p className="text-[12px] text-[#64748B]">Pemindahan dana antar bank/kas/petty cash tidak dihitung sebagai inflow atau outflow eksternal perusahaan.</p>
            </div>
            <button type="button" onClick={() => openTxModal("TRANSFER")} className="inline-flex items-center gap-1.5 rounded-xl bg-[#2563EB] px-4 py-2 text-[12px] font-semibold text-white hover:bg-[#1D4ED8]">
              <ArrowLeftRight className="h-3.5 w-3.5" /> Buat Transfer Antar Rekening
            </button>
          </div>
        </div>
      )}

      {/* TAB 6: BANK & CASH ACCOUNTS */}
      {!isLoading && activeTab === "accounts" && (
        <div className="grid grid-cols-1 gap-5 lg:grid-cols-3">
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs space-y-3">
            <div className="flex items-center justify-between">
              <h3 className="text-[14px] font-semibold text-[#0F172A]">
                {editingAccId ? "Edit Rekening Bank / Kas" : "Tambah Rekening Bank / Kas"}
              </h3>
              {editingAccId && (
                <button type="button" onClick={resetAccountForm} className="text-[11.5px] font-medium text-[#64748B] hover:text-[#0F172A]">
                  Batal Edit
                </button>
              )}
            </div>
            <input placeholder="Nama Rekening (mis. BCA Operasional)" value={accName} onChange={(e) => setAccName(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <input placeholder="Nama Bank (BCA / Mandiri / Kas)" value={accBank} onChange={(e) => setAccBank(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <input placeholder={editingAccId ? "Nomor Rekening Baru (kosongkan jika tetap)" : "Nomor Rekening (akan di-mask)"} value={accNum} onChange={(e) => setAccNum(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <select value={accType} onChange={(e) => setAccType(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]">
              <option value="MAIN_BANK">Main Bank Account</option>
              <option value="OPERATIONAL_BANK">Operational Bank Account</option>
              <option value="SAVINGS">Savings Account</option>
              <option value="CASH_ON_HAND">Cash on Hand</option>
              <option value="PETTY_CASH">Petty Cash</option>
              <option value="PAYMENT_GATEWAY">Payment Gateway Balance</option>
              <option value="MARKETPLACE_SETTLEMENT">Marketplace Settlement Balance</option>
            </select>
            <div className="grid grid-cols-2 gap-2">
              <div>
                <label className="text-[11px] text-[#64748B]">Saldo Awal (Rp)</label>
                <input type="number" value={accOpening} onChange={(e) => setAccOpening(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-2.5 py-1.5 text-[12px]" />
              </div>
              <div>
                <label className="text-[11px] text-[#64748B]">Reserved (Rp)</label>
                <input type="number" value={accReserved} onChange={(e) => setAccReserved(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-2.5 py-1.5 text-[12px]" />
              </div>
            </div>
            <button type="button" disabled={!accName.trim() || saveAccMut.isPending} onClick={() => saveAccMut.mutate()} className="w-full rounded-xl bg-[#2563EB] py-2 text-[12.5px] font-semibold text-white hover:bg-[#1D4ED8] disabled:opacity-50">
              {saveAccMut.isPending ? "Menyimpan..." : editingAccId ? "Simpan Perubahan" : "Simpan Rekening"}
            </button>
          </div>

          <div className="lg:col-span-2 grid grid-cols-1 gap-3 sm:grid-cols-2">
            {accounts.length === 0 ? (
              <div className="sm:col-span-2 rounded-2xl border border-[#E6ECF5] bg-white p-8 text-center text-[13px] text-[#64748B]">
                Belum ada rekening bank atau kas. Tambahkan rekening pertama di form sebelah kiri.
              </div>
            ) : (
              accounts.map((a) => (
                <div key={a.id} className={`rounded-2xl border p-4 shadow-2xs space-y-2 ${editingAccId === a.id ? "border-[#2563EB] bg-blue-50/30" : "border-[#E6ECF5] bg-white"}`}>
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <p className="text-[13.5px] font-semibold text-[#0F172A]">{a.account_name}</p>
                      <p className="text-[11.5px] text-[#64748B]">{a.bank_name || a.account_type} · {a.account_number_masked || "No Acc"}</p>
                    </div>
                    <div className="flex items-center gap-1.5">
                      <span className="rounded-full bg-blue-50 px-2 py-0.5 text-[10.5px] font-medium text-[#2563EB]">{a.currency}</span>
                      {!a.is_synced && (
                        <>
                          <button
                            type="button"
                            onClick={() => startEditAccount(a)}
                            className="rounded-lg border border-[#E2E8F0] bg-white px-2 py-0.5 text-[11px] font-medium text-[#334155] hover:bg-[#F1F5F9]"
                          >
                            Edit
                          </button>
                          <button
                            type="button"
                            onClick={() => deleteAccMut.mutate(a.id)}
                            className="rounded-lg border border-[#E2E8F0] bg-white px-2 py-0.5 text-[11px] font-medium text-rose-600 hover:bg-rose-50"
                          >
                            Hapus
                          </button>
                        </>
                      )}
                    </div>
                  </div>
                  <div className="pt-2 border-t border-[#F1F5F9]">
                    <p className="text-[11px] text-[#64748B]">Current Balance</p>
                    <p className="text-[18px] font-bold text-[#0F172A]">{formatIDR(a.current_balance)}</p>
                    <div className="mt-1 flex justify-between text-[11px] text-[#64748B]">
                      <span>Available: <strong className="text-emerald-700">{formatIDR(a.available_balance)}</strong></span>
                      <span>Reserved: {formatIDR(a.reserved_balance)}</span>
                    </div>
                  </div>
                </div>
              ))
            )}
          </div>
        </div>
      )}

      {/* TAB 7: CASH FORECAST */}
      {!isLoading && activeTab === "forecast" && k && (
        <div className="space-y-5">
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <h3 className="text-[14px] font-semibold text-[#0F172A]">Cash Forecast Simulator (Proyeksi Arus Kas)</h3>
                <p className="text-[12px] text-[#64748B]">Memproyeksikan saldo kas berdasarkan rata-rata arus kas aktual, pending settlement, dan tagihan kewajiban 30 hari.</p>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <select value={forecastDays} onChange={(e) => setForecastDays(Number(e.target.value))} className="rounded-xl border border-[#E2E8F0] px-3 py-1.5 text-[12px]">
                  <option value={7}>7 Hari</option>
                  <option value={14}>14 Hari</option>
                  <option value={30}>30 Hari</option>
                  <option value={60}>60 Hari</option>
                  <option value={90}>90 Hari</option>
                  <option value={180}>6 Bulan</option>
                  <option value={365}>12 Bulan</option>
                </select>
                <div className="flex rounded-xl border border-[#E2E8F0] p-0.5 text-[12px]">
                  {(["PESSIMISTIC", "NORMAL", "OPTIMISTIC"] as const).map((sc) => (
                    <button
                      key={sc}
                      type="button"
                      onClick={() => setForecastScenario(sc)}
                      className={`rounded-lg px-2.5 py-1 font-medium ${forecastScenario === sc ? "bg-[#2563EB] text-white" : "text-[#475569]"}`}
                    >
                      {sc}
                    </button>
                  ))}
                </div>
              </div>
            </div>

            {minProjectedBalance < k.minimum_cash_reserve && (
              <div className="flex items-center gap-2 rounded-xl border border-amber-200 bg-amber-50 px-4 py-2.5 text-[12.5px] text-amber-800">
                <AlertTriangle className="h-4 w-4 shrink-0" />
                <span>Peringatan Likuiditas: Proyeksi saldo minimum ({formatIDR(minProjectedBalance)}) berada di bawah Minimum Cash Reserve ({formatIDR(k.minimum_cash_reserve)}).</span>
              </div>
            )}

            <div className="h-[270px]">
              <ResponsiveContainer width="100%" height="100%">
                <AreaChart data={forecastSeries}>
                  <CartesianGrid strokeDasharray="3 3" stroke="#E2E8F0" />
                  <XAxis dataKey="label" tick={{ fontSize: 11 }} />
                  <YAxis tickFormatter={(v) => formatIDRCompact(v)} tick={{ fontSize: 11 }} />
                  <Tooltip formatter={(v: number) => formatIDR(v)} />
                  <Area type="monotone" dataKey="balance" name="Proyeksi Saldo Kas" stroke="#2563EB" fill="#DBEAFE" strokeWidth={2} />
                </AreaChart>
              </ResponsiveContainer>
            </div>
          </div>
        </div>
      )}

      {/* TAB 8: CASH BUDGET */}
      {!isLoading && activeTab === "budget" && (
        <div className="grid grid-cols-1 gap-5 lg:grid-cols-3">
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs space-y-3">
            <h3 className="text-[14px] font-semibold text-[#0F172A]">Buat Anggaran Arus Kas</h3>
            <input type="month" value={bPeriod} onChange={(e) => setBPeriod(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <select value={bDir} onChange={(e) => setBDir(e.target.value as "INFLOW" | "OUTFLOW")} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]">
              <option value="OUTFLOW">Planned Outflow</option>
              <option value="INFLOW">Planned Inflow</option>
            </select>
            <input placeholder="Kategori (harus sama dengan kategori transaksi)" value={bCat} onChange={(e) => setBCat(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <input placeholder="Departemen / Cabang" value={bDept} onChange={(e) => setBDept(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <input type="number" placeholder="Nominal Anggaran (Rp)" value={bPlanned} onChange={(e) => setBPlanned(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <button type="button" disabled={!bCat.trim() || saveBudgetMut.isPending} onClick={() => saveBudgetMut.mutate()} className="w-full rounded-xl bg-[#2563EB] py-2 text-[12.5px] font-semibold text-white hover:bg-[#1D4ED8] disabled:opacity-50">
              Simpan Anggaran
            </button>
          </div>

          <div className="lg:col-span-2 rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
            <h3 className="mb-3 text-[14px] font-semibold text-[#0F172A]">Budget vs Actual Arus Kas</h3>
            <div className="overflow-x-auto">
              <table className="w-full text-left text-[12.5px]">
                <thead className="border-b border-[#E6ECF5] text-[11px] uppercase text-[#64748B]">
                  <tr>
                    <th className="py-2 pr-3">Periode</th>
                    <th className="py-2 pr-3">Kategori & Dept</th>
                    <th className="py-2 pr-3 text-right">Planned</th>
                    <th className="py-2 pr-3 text-right">Actual</th>
                    <th className="py-2 text-right">Variance</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#F1F5F9]">
                  {(data?.budgets ?? []).length === 0 ? (
                    <tr><td colSpan={5} className="py-8 text-center text-[#64748B]">Belum ada anggaran arus kas.</td></tr>
                  ) : (
                    (data?.budgets ?? []).map((b) => (
                      <tr key={b.id}>
                        <td className="py-2.5 pr-3 font-medium">{b.period_ym}</td>
                        <td className="py-2.5 pr-3">
                          <div className="font-medium text-[#0F172A]">{b.category} <span className="text-[10.5px] text-[#64748B]">({b.direction})</span></div>
                          <div className="text-[11px] text-[#94A3B8]">{b.department}</div>
                        </td>
                        <td className="py-2.5 pr-3 text-right">{formatIDR(b.planned_amount)}</td>
                        <td className="py-2.5 pr-3 text-right font-semibold">{formatIDR(b.actual_amount)}</td>
                        <td className={`py-2.5 text-right font-semibold ${b.variance > 0 && b.direction === "OUTFLOW" ? "text-rose-600" : "text-emerald-700"}`}>
                          {formatIDR(b.variance)} ({b.variance_pct}%)
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}

      {/* TAB 9: CASH RECONCILIATION */}
      {!isLoading && activeTab === "reconciliation" && (
        <div className="space-y-5">
          <div className="grid grid-cols-1 gap-5 lg:grid-cols-3">
            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs space-y-3">
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Konfirmasi Rekonsiliasi Bank</h3>
              <select value={reconAccountId} onChange={(e) => setReconAccountId(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]">
                <option value="">Pilih Rekening...</option>
                {accounts.map((a) => <option key={a.id} value={a.id}>{a.account_name} (Book: {formatIDR(a.current_balance)})</option>)}
              </select>
              <input type="date" value={reconDate} onChange={(e) => setReconDate(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
              <input type="number" placeholder="Saldo Rekening Koran / Bank Statement (Rp)" value={reconBankBal} onChange={(e) => setReconBankBal(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
              <textarea placeholder="Catatan rekonsiliasi..." value={reconNotes} onChange={(e) => setReconNotes(e.target.value)} rows={2} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
              <button type="button" disabled={!reconAccountId || confirmReconMut.isPending} onClick={() => confirmReconMut.mutate()} className="w-full rounded-xl bg-[#2563EB] py-2 text-[12.5px] font-semibold text-white hover:bg-[#1D4ED8] disabled:opacity-50">
                Konfirmasi Rekonsiliasi
              </button>
            </div>

            <div className="lg:col-span-2 rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
              <h3 className="mb-3 text-[14px] font-semibold text-[#0F172A]">Matching Transaksi (Centang yang Sesuai Mutasi Bank)</h3>
              <div className="max-h-[300px] overflow-y-auto">
                <table className="w-full text-left text-[12px]">
                  <thead className="border-b border-[#E6ECF5] text-[11px] uppercase text-[#64748B]">
                    <tr>
                      <th className="py-2 pr-2">Match</th>
                      <th className="py-2 pr-2">Tanggal</th>
                      <th className="py-2 pr-2">Kategori & Rekening</th>
                      <th className="py-2 text-right">Nominal</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#F1F5F9]">
                    {txs.filter((t) => t.status === "POSTED" && (!t.source_module || t.source_module === "MANUAL")).slice(0, 50).map((t) => (
                      <tr key={t.id}>
                        <td className="py-2 pr-2">
                          <input
                            type="checkbox"
                            checked={t.is_reconciled}
                            onChange={(e) => toggleReconMut.mutate({ id: t.id, reconciled: e.target.checked })}
                            className="h-4 w-4 rounded border-slate-300 text-[#2563EB]"
                          />
                        </td>
                        <td className="py-2 pr-2">{t.tx_date}</td>
                        <td className="py-2 pr-2"><span className="font-medium">{t.category}</span> · <span className="text-[#64748B]">{t.account_name || "-"}</span></td>
                        <td className={`py-2 text-right font-semibold ${t.direction === "INFLOW" ? "text-emerald-700" : "text-rose-600"}`}>
                          {t.direction === "INFLOW" ? "+" : "-"}{formatIDR(t.amount)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          </div>

          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
            <h3 className="mb-3 text-[14px] font-semibold text-[#0F172A]">Riwayat Rekonsiliasi Bank</h3>
            <div className="overflow-x-auto">
              <table className="w-full text-left text-[12.5px]">
                <thead className="border-b border-[#E6ECF5] text-[11px] uppercase text-[#64748B]">
                  <tr>
                    <th className="py-2 pr-3">Tanggal</th>
                    <th className="py-2 pr-3">Rekening</th>
                    <th className="py-2 pr-3 text-right">Book Balance</th>
                    <th className="py-2 pr-3 text-right">Bank Statement</th>
                    <th className="py-2 pr-3 text-right">Selisih</th>
                    <th className="py-2">Status</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#F1F5F9]">
                  {(data?.reconciliations ?? []).length === 0 ? (
                    <tr><td colSpan={6} className="py-6 text-center text-[#64748B]">Belum ada riwayat rekonsiliasi.</td></tr>
                  ) : (
                    (data?.reconciliations ?? []).map((r) => (
                      <tr key={r.id}>
                        <td className="py-2.5 pr-3">{r.reconciliation_date}</td>
                        <td className="py-2.5 pr-3 font-medium">{r.account_name}</td>
                        <td className="py-2.5 pr-3 text-right">{formatIDR(r.book_balance)}</td>
                        <td className="py-2.5 pr-3 text-right">{formatIDR(r.bank_statement_balance)}</td>
                        <td className={`py-2.5 pr-3 text-right font-semibold ${r.difference === 0 ? "text-emerald-700" : "text-rose-600"}`}>{formatIDR(r.difference)}</td>
                        <td className="py-2.5 text-[11.5px] font-medium">{r.status}</td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}

      {/* TAB 10: REPORTS (DIRECT & INDIRECT STATEMENT) */}
      {!isLoading && activeTab === "reports" && k && ind && (
        <div className="space-y-5">
          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            {/* Direct Method Statement */}
            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs space-y-2.5 text-[12.5px]">
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Cash Flow Statement — Direct Method</h3>
              <p className="text-[11.5px] text-[#64748B]">Periode {data?.period_from} s/d {data?.period_to}</p>
              <div className="flex justify-between border-b border-[#F1F5F9] py-1.5"><span>Operating Cash Flow</span><span className="font-semibold">{formatIDR(k.operating_cash_flow)}</span></div>
              <div className="flex justify-between border-b border-[#F1F5F9] py-1.5"><span>Investing Cash Flow</span><span className="font-semibold">{formatIDR(k.investing_cash_flow)}</span></div>
              <div className="flex justify-between border-b border-[#F1F5F9] py-1.5"><span>Financing Cash Flow</span><span className="font-semibold">{formatIDR(k.financing_cash_flow)}</span></div>
              <div className="flex justify-between pt-2 text-[13.5px] font-bold text-[#1D4ED8]"><span>Net Change in Cash</span><span>{formatIDR(k.net_cash_flow)}</span></div>
            </div>

            {/* Indirect Method Statement */}
            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs space-y-2.5 text-[12.5px]">
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Cash Flow Statement — Indirect Method</h3>
              <p className="text-[11.5px] text-[#64748B]">Rekonsiliasi Laba Bersih (Finance P&amp;L) ke Arus Kas Aktual</p>
              <div className="flex justify-between border-b border-[#F1F5F9] py-1.5"><span>Net Profit (P&amp;L)</span><span className="font-semibold">{formatIDR(ind.net_profit)}</span></div>
              <div className="flex justify-between border-b border-[#F1F5F9] py-1.5"><span>(+) Depreciation &amp; Amortization (Non-Cash)</span><span className="font-semibold">{formatIDR(ind.depreciation_add_back)}</span></div>
              <div className="flex justify-between border-b border-[#F1F5F9] py-1.5"><span>Working Capital &amp; Timing Adjustments</span><span className="font-semibold">{formatIDR(ind.working_capital_adj)}</span></div>
              <div className="flex justify-between pt-2 text-[13.5px] font-bold text-[#1D4ED8]"><span>Operating Cash Flow (Indirect)</span><span>{formatIDR(ind.operating_cf_indirect)}</span></div>
            </div>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {[
              { title: "Cash Flow Transactions Report", headers: ["Code", "Date", "Direction", "Activity", "Category", "Counterparty", "Account", "Amount", "Status"], rows: txs.map((t) => [t.tx_code, t.tx_date, t.direction, t.activity_type, t.category, t.counterparty, t.account_name, t.amount, t.status]) },
              { title: "Bank & Cash Position Report", headers: ["Account Name", "Bank", "Number", "Type", "Opening", "Current", "Reserved", "Available"], rows: accounts.map((a) => [a.account_name, a.bank_name, a.account_number_masked, a.account_type, a.opening_balance, a.current_balance, a.reserved_balance, a.available_balance]) },
              { title: "Budget vs Actual Report", headers: ["Period", "Direction", "Category", "Department", "Planned", "Actual", "Variance", "Variance %"], rows: (data?.budgets ?? []).map((b) => [b.period_ym, b.direction, b.category, b.department, b.planned_amount, b.actual_amount, b.variance, b.variance_pct]) },
            ].map((rep) => (
              <div key={rep.title} className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-2xs">
                <div className="flex items-center gap-2 text-[#2563EB]">
                  <FileText className="h-4 w-4" />
                  <h4 className="text-[13px] font-semibold text-[#0F172A]">{rep.title}</h4>
                </div>
                <button
                  type="button"
                  onClick={() => exportCSV(`${rep.title.toLowerCase().replace(/[^a-z0-9]+/g, "-")}.csv`, rep.headers, rep.rows)}
                  className="mt-4 inline-flex items-center justify-center gap-1.5 rounded-xl border border-[#E2E8F0] py-1.5 text-[12px] font-medium text-[#334155] hover:bg-[#F8FAFC]"
                >
                  <Download className="h-3.5 w-3.5" /> Export CSV ({rep.rows.length} baris)
                </button>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* RECORD INFLOW / OUTFLOW / TRANSFER MODAL */}
      {showTxModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4">
          <div className="max-h-[90vh] w-full max-w-xl overflow-y-auto rounded-2xl bg-white p-6 shadow-xl space-y-4">
            <div className="flex items-center justify-between border-b border-[#E6ECF5] pb-3">
              <div className="flex items-center gap-2">
                <Building2 className="h-4 w-4 text-[#2563EB]" />
                <h3 className="text-[15px] font-semibold text-[#0F172A]">
                  {txDir === "INFLOW" ? "Record Cash Inflow" : txDir === "OUTFLOW" ? "Record Cash Outflow" : "Internal Fund Transfer"}
                </h3>
              </div>
              <button type="button" onClick={() => setShowTxModal(false)} className="text-[#64748B] hover:text-[#0F172A]">
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Tanggal Transaksi</label>
                <input type="date" value={txDate} onChange={(e) => setTxDate(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
              </div>
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Nominal (Rp) *</label>
                <input type="number" value={txAmount} onChange={(e) => setTxAmount(e.target.value)} placeholder="5000000" className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
              </div>

              {txDir !== "TRANSFER" && (
                <>
                  <div>
                    <label className="text-[11.5px] font-medium text-[#475569]">Aktivitas Arus Kas</label>
                    <select
                      value={txActivity}
                      onChange={(e) => {
                        const act = e.target.value as "OPERATING" | "INVESTING" | "FINANCING";
                        setTxActivity(act);
                        setTxCat((txDir === "INFLOW" ? INFLOW_CATEGORIES : OUTFLOW_CATEGORIES)[act][0]);
                      }}
                      className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]"
                    >
                      <option value="OPERATING">Operating Activities</option>
                      <option value="INVESTING">Investing Activities</option>
                      <option value="FINANCING">Financing Activities</option>
                    </select>
                  </div>
                  <div>
                    <label className="text-[11.5px] font-medium text-[#475569]">Kategori</label>
                    <select value={txCat} onChange={(e) => setTxCat(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]">
                      {(txDir === "INFLOW" ? INFLOW_CATEGORIES : OUTFLOW_CATEGORIES)[txActivity].map((c) => <option key={c} value={c}>{c}</option>)}
                    </select>
                  </div>
                </>
              )}

              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">{txDir === "INFLOW" ? "Rekening Tujuan" : "Rekening Sumber"}</label>
                <select value={txAccountId} onChange={(e) => setTxAccountId(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]">
                  <option value="">-- Pilih Rekening --</option>
                  {accounts.filter((a) => !a.is_synced).map((a) => <option key={a.id} value={a.id}>{a.account_name} ({formatIDR(a.current_balance)})</option>)}
                </select>
              </div>

              {txDir === "TRANSFER" ? (
                <>
                  <div>
                    <label className="text-[11.5px] font-medium text-[#475569]">Rekening Tujuan Transfer</label>
                    <select value={txDestAccountId} onChange={(e) => setTxDestAccountId(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]">
                      <option value="">-- Pilih Tujuan --</option>
                      {accounts.filter((a) => !a.is_synced).map((a) => <option key={a.id} value={a.id}>{a.account_name}</option>)}
                    </select>
                  </div>
                  <div>
                    <label className="text-[11.5px] font-medium text-[#475569]">Biaya Admin Transfer (Rp)</label>
                    <input type="number" value={txFee} onChange={(e) => setTxFee(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
                  </div>
                </>
              ) : (
                <div>
                  <label className="text-[11.5px] font-medium text-[#475569]">{txDir === "INFLOW" ? "Sumber / Pengirim" : "Penerima / Payee"}</label>
                  <input value={txCounterparty} onChange={(e) => setTxCounterparty(e.target.value)} placeholder="Shopee / Supplier / Karyawan" className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
                </div>
              )}

              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">No. Referensi</label>
                <input value={txRef} onChange={(e) => setTxRef(e.target.value)} placeholder="TRF-001" className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
              </div>
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Metode Pembayaran</label>
                <select value={txMethod} onChange={(e) => setTxMethod(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]">
                  <option value="BANK_TRANSFER">Bank Transfer</option>
                  <option value="CASH">Cash</option>
                  <option value="QRIS">QRIS / E-Wallet</option>
                  <option value="VIRTUAL_ACCOUNT">Virtual Account</option>
                </select>
              </div>
            </div>

            <div>
              <label className="text-[11.5px] font-medium text-[#475569]">Deskripsi</label>
              <textarea value={txDesc} onChange={(e) => setTxDesc(e.target.value)} rows={2} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            </div>

            <div className="flex justify-end gap-2 pt-2">
              <button type="button" onClick={() => setShowTxModal(false)} className="rounded-xl border border-[#E2E8F0] px-4 py-2 text-[12.5px] font-medium text-[#475569]">Batal</button>
              <button
                type="button"
                disabled={!(Number(txAmount) > 0) || createTxMut.isPending}
                onClick={() => createTxMut.mutate()}
                className="rounded-xl bg-[#2563EB] px-4 py-2 text-[12.5px] font-semibold text-white hover:bg-[#1D4ED8] disabled:opacity-50"
              >
                {createTxMut.isPending ? "Menyimpan..." : "Simpan Transaksi"}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

function CashTxTable({ items, onReverse, emptyText }: { items: CashTx[]; onReverse: (id: string) => void; emptyText: string }) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left text-[12.5px]">
        <thead className="border-b border-[#E6ECF5] text-[11px] uppercase text-[#64748B]">
          <tr>
            <th className="py-2 pr-3">Tanggal</th>
            <th className="py-2 pr-3">Kode & Kategori</th>
            <th className="py-2 pr-3">Aktivitas</th>
            <th className="py-2 pr-3">Rekening</th>
            <th className="py-2 pr-3">Pihak / Ket</th>
            <th className="py-2 pr-3 text-right">Nominal</th>
            <th className="py-2 pr-3">Status</th>
            <th className="py-2 text-right">Aksi</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-[#F1F5F9]">
          {items.length === 0 ? (
            <tr><td colSpan={8} className="py-8 text-center text-[#64748B]">{emptyText}</td></tr>
          ) : (
            items.map((t) => (
              <tr key={t.id} className="hover:bg-[#F8FAFC]">
                <td className="py-2.5 pr-3">{t.tx_date}</td>
                <td className="py-2.5 pr-3">
                  <div className="font-medium text-[#0F172A]">{t.category}</div>
                  <div className="font-mono text-[10.5px] text-[#64748B]">{t.tx_code}</div>
                </td>
                <td className="py-2.5 pr-3 text-[11.5px] text-[#475569]">{t.activity_type}</td>
                <td className="py-2.5 pr-3 text-[12px]">
                  {t.account_name || "-"}
                  {t.direction === "TRANSFER" && t.destination_account_name ? ` → ${t.destination_account_name}` : ""}
                </td>
                <td className="py-2.5 pr-3 text-[11.5px] text-[#64748B]">{t.counterparty || t.description || "-"}</td>
                <td className={`py-2.5 pr-3 text-right font-semibold ${t.direction === "INFLOW" ? "text-emerald-700" : t.direction === "OUTFLOW" ? "text-rose-600" : "text-[#2563EB]"}`}>
                  {t.direction === "INFLOW" ? "+" : t.direction === "OUTFLOW" ? "-" : ""}{formatIDR(t.amount)}
                </td>
                <td className="py-2.5 pr-3 text-[11px] font-medium">
                  {t.status}
                  {t.source_module && t.source_module !== "MANUAL" && (
                    <span className="ml-1.5 rounded-full bg-blue-50 px-1.5 py-0.5 text-[10px] text-[#2563EB]">
                      {t.source_module.replace("_", " ")}
                    </span>
                  )}
                </td>
                <td className="py-2.5 text-right">
                  {t.status !== "REVERSED" && (!t.source_module || t.source_module === "MANUAL") && (
                    <button type="button" onClick={() => onReverse(t.id)} className="rounded-lg border border-[#E2E8F0] px-2 py-1 text-[11px] text-[#64748B] hover:bg-rose-50 hover:text-rose-600">
                      Reverse
                    </button>
                  )}
                </td>
              </tr>
            ))
          )}
        </tbody>
      </table>
    </div>
  );
}
