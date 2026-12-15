"use client";

import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Activity,
  Banknote,
  CalendarClock,
  Clock,
  CreditCard,
  Download,
  FileBarChart2,
  FileText,
  Landmark,
  LayoutDashboard,
  Plus,
  Receipt,
  RefreshCw,
  Scale,
  Wallet,
  X,
} from "lucide-react";
import {
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Pie,
  PieChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { api } from "@/lib/api/client";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";

type LiabilityTab =
  | "overview"
  | "ap"
  | "short_term"
  | "long_term"
  | "loans"
  | "tax"
  | "accrued"
  | "installments"
  | "payments"
  | "reports";

type LiabilityType = "AP" | "SHORT_TERM" | "LONG_TERM" | "LOAN" | "TAX" | "ACCRUED";

type LiabilityItem = {
  id: string;
  liability_code: string;
  liability_class: "CURRENT" | "NON_CURRENT";
  liability_type: LiabilityType;
  category: string;
  name: string;
  creditor_name: string;
  invoice_number: string;
  po_number: string;
  grn_number: string;
  contract_number: string;
  issue_date: string;
  due_date: string;
  maturity_date: string;
  tax_period: string;
  accrual_period: string;
  original_amount: number;
  paid_amount: number;
  outstanding_amount: number;
  interest_rate: number;
  interest_method: string;
  tenure_months: number;
  monthly_installment: number;
  payment_frequency: string;
  payment_terms: string;
  priority: string;
  collateral_info: string;
  notes: string;
  status: string;
  days_overdue: number;
  aging_bucket: string;
  is_synced?: boolean;
};

type InstallmentItem = {
  id: string;
  liability_id: string;
  liability_code: string;
  liability_name: string;
  creditor_name: string;
  installment_no: number;
  due_date: string;
  principal_amount: number;
  interest_amount: number;
  total_amount: number;
  paid_amount: number;
  outstanding_amount: number;
  status: string;
};

type LiabilityOverviewResponse = {
  kpis: {
    total_liabilities: number;
    current_liabilities: number;
    non_current_liabilities: number;
    total_outstanding_debt: number;
    total_paid_this_month: number;
    overdue_liabilities: number;
    upcoming_payments: number;
    next_payment_due: string;
    active_count: number;
    due_soon_count: number;
    overdue_count: number;
  };
  health: {
    current_ratio: number;
    quick_ratio: number;
    debt_to_equity: number;
    debt_ratio: number;
    working_capital: number;
    total_debt: number;
    total_assets_ref: number;
    estimated_equity: number;
  };
  liabilities: LiabilityItem[];
  installments: InstallmentItem[];
  payments: Array<{
    id: string;
    liability_id: string;
    liability_code: string;
    liability_name: string;
    creditor_name: string;
    payment_date: string;
    payment_method: string;
    bank_account: string;
    principal_paid: number;
    interest_paid: number;
    penalty_paid: number;
    total_paid: number;
    reference_number: string;
    status: string;
    notes: string;
  }>;
  journals: Array<{
    id: string;
    journal_ref: string;
    entry_date: string;
    account_debit: string;
    account_credit: string;
    amount: number;
    entity_type: string;
    description: string;
  }>;
  composition: Array<{ label: string; value: number; count: number }>;
  ap_aging_summary: Array<{ label: string; value: number; count: number }>;
  maturity_profile: Array<{ label: string; value: number; count: number }>;
  payment_trend: Array<{ period: string; value: number }>;
  liability_trend: Array<{ period: string; value: number }>;
  cash_accounts?: Array<{ id: string; account_name: string; bank_name: string; current_balance: number; currency: string }>;
  cache_hit?: boolean;
  cached_at?: string;
};

const TABS: Array<{ key: LiabilityTab; label: string; icon: typeof LayoutDashboard }> = [
  { key: "overview", label: "Liability Overview", icon: LayoutDashboard },
  { key: "ap", label: "Accounts Payable", icon: Receipt },
  { key: "short_term", label: "Short-term", icon: Clock },
  { key: "long_term", label: "Long-term", icon: Scale },
  { key: "loans", label: "Loans & Borrowings", icon: Landmark },
  { key: "tax", label: "Tax Liabilities", icon: FileText },
  { key: "accrued", label: "Accrued Expenses", icon: Activity },
  { key: "installments", label: "Installments", icon: CalendarClock },
  { key: "payments", label: "Payments", icon: Banknote },
  { key: "reports", label: "Reports & Ledger", icon: FileBarChart2 },
];

const CATEGORIES_BY_TYPE: Record<LiabilityType, string[]> = {
  AP: ["Supplier Invoice", "Vendor Services", "Marketplace Logistics", "Packaging Supplier"],
  SHORT_TERM: [
    "Short-term Loans",
    "Current Portion of Long-term Debt",
    "Salary Payables",
    "Employee Benefits Payables",
    "Interest Payables",
    "Other Current Liabilities",
  ],
  LONG_TERM: [
    "Bank Loans",
    "Business Loans",
    "Long-term Borrowings",
    "Vehicle Financing",
    "Equipment Financing",
    "Lease Liabilities",
    "Other Long-term Liabilities",
  ],
  LOAN: ["Bank Loan (KUR / KMK)", "Working Capital Loan", "Equipment Loan", "Vehicle Financing", "Shareholder Loan"],
  TAX: ["VAT Payable / PPN", "Income Tax Payable (PPh 21/23)", "Withholding Tax", "Corporate Income Tax (PPh Badan)", "Other Tax Payables"],
  ACCRUED: ["Salary Accrual", "Electricity Accrual", "Internet Accrual", "Rent Accrual", "Service Accrual", "Interest Accrual", "Other Accrued Expenses"],
};

const PIE_COLORS = ["#2563EB", "#0EA5E9", "#6366F1", "#F59E0B", "#EF4444", "#10B981"];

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

function StatusBadge({ status }: { status: string }) {
  const map: Record<string, string> = {
    PAID: "bg-emerald-50 text-emerald-700 border-emerald-200",
    APPROVED: "bg-blue-50 text-blue-700 border-blue-200",
    PARTIALLY_PAID: "bg-sky-50 text-sky-700 border-sky-200",
    UNPAID: "bg-slate-100 text-slate-600 border-slate-200",
    OVERDUE: "bg-rose-50 text-rose-700 border-rose-200",
    CANCELLED: "bg-slate-100 text-slate-500 border-slate-200 line-through",
  };
  return (
    <span className={`inline-flex items-center rounded-full border px-2 py-0.5 text-[11px] font-medium ${map[status] ?? "bg-slate-100 text-slate-600 border-slate-200"}`}>
      {status}
    </span>
  );
}

export function LiabilityManagementView() {
  const qc = useQueryClient();
  const { selectedStoreScope } = useSellerStores();
  const [activeTab, setActiveTab] = useState<LiabilityTab>("overview");
  const [notice, setNotice] = useState<string | null>(null);
  const [forceRefreshTick, setForceRefreshTick] = useState(0);

  // Create Liability Modal
  const [showCreateModal, setShowCreateModal] = useState(false);
  const [formType, setFormType] = useState<LiabilityType>("AP");
  const [formCategory, setFormCategory] = useState("Supplier Invoice");
  const [formName, setFormName] = useState("");
  const [formCreditor, setFormCreditor] = useState("");
  const [formInvoice, setFormInvoice] = useState("");
  const [formPO, setFormPO] = useState("");
  const [formGRN, setFormGRN] = useState("");
  const [formContract, setFormContract] = useState("");
  const [formIssueDate, setFormIssueDate] = useState(() => new Date().toISOString().slice(0, 10));
  const [formDueDate, setFormDueDate] = useState(() => new Date(Date.now() + 30 * 86400000).toISOString().slice(0, 10));
  const [formAmount, setFormAmount] = useState("");
  const [formRate, setFormRate] = useState("0");
  const [formMethod, setFormMethod] = useState("NONE");
  const [formTenure, setFormTenure] = useState("0");
  const [formTerms, setFormTerms] = useState("NET 30");
  const [formPriority, setFormPriority] = useState("MEDIUM");
  const [formTaxPeriod, setFormTaxPeriod] = useState(() => new Date().toISOString().slice(0, 7));
  const [formCollateral, setFormCollateral] = useState("");
  const [formNotes, setFormNotes] = useState("");

  // Payment Form (shared by Payments tab & quick Pay button)
  const [payLiabilityId, setPayLiabilityId] = useState("");
  const [payInstallmentId, setPayInstallmentId] = useState("");
  const [payDate, setPayDate] = useState(() => new Date().toISOString().slice(0, 10));
  const [payMethod, setPayMethod] = useState("BANK_TRANSFER");
  const [payCashAccountId, setPayCashAccountId] = useState("");
  const [payBank, setPayBank] = useState("");
  const [payPrincipal, setPayPrincipal] = useState("");
  const [payInterest, setPayInterest] = useState("0");
  const [payPenalty, setPayPenalty] = useState("0");
  const [payRef, setPayRef] = useState("");
  const [payNotes, setPayNotes] = useState("");

  useEffect(() => {
    const t = new URLSearchParams(window.location.search).get("tab") as LiabilityTab | null;
    if (t && TABS.some((x) => x.key === t)) {
      setActiveTab(t);
    }
  }, []);

  const selectTab = (tab: LiabilityTab) => {
    setActiveTab(tab);
    const url = new URL(window.location.href);
    url.searchParams.set("tab", tab);
    window.history.replaceState({}, "", url.toString());
  };

  const { data, isLoading, isFetching, error } = useQuery({
    queryKey: ["finance-liabilities-overview", selectedStoreScope, forceRefreshTick],
    queryFn: () =>
      api<LiabilityOverviewResponse>("/finance/liabilities/overview", {
        query: forceRefreshTick > 0 ? { refresh: "1" } : undefined,
      }),
    staleTime: 60_000,
  });

  const invalidate = () => qc.invalidateQueries({ queryKey: ["finance-liabilities-overview"] });

  const openCreateModal = (type: LiabilityType) => {
    setFormType(type);
    setFormCategory(CATEGORIES_BY_TYPE[type][0]);
    setFormName("");
    setFormCreditor("");
    setFormInvoice("");
    setFormPO("");
    setFormGRN("");
    setFormContract("");
    setFormAmount("");
    setFormRate(type === "LOAN" || type === "LONG_TERM" ? "10" : "0");
    setFormMethod(type === "LOAN" || type === "LONG_TERM" ? "ANNUITY" : "NONE");
    setFormTenure(type === "LOAN" || type === "LONG_TERM" ? "12" : "0");
    setFormNotes("");
    setShowCreateModal(true);
  };

  const openQuickPay = (l: LiabilityItem, inst?: InstallmentItem) => {
    setPayLiabilityId(l.id);
    setPayInstallmentId(inst ? inst.id : "");
    setPayPrincipal(String(inst ? inst.principal_amount : l.outstanding_amount));
    setPayInterest(String(inst ? inst.interest_amount : 0));
    setPayPenalty("0");
    setPayRef("");
    setPayNotes(inst ? `Pembayaran cicilan #${inst.installment_no}` : `Pembayaran ${l.liability_code}`);
    selectTab("payments");
  };

  const createMut = useMutation({
    mutationFn: () =>
      api("/finance/liabilities", {
        method: "POST",
        body: {
          liability_class: formType === "LONG_TERM" || formType === "LOAN" ? "NON_CURRENT" : "CURRENT",
          liability_type: formType,
          category: formCategory,
          name: formName.trim(),
          creditor_name: formCreditor.trim(),
          invoice_number: formInvoice.trim(),
          po_number: formPO.trim(),
          grn_number: formGRN.trim(),
          contract_number: formContract.trim(),
          issue_date: formIssueDate,
          due_date: formDueDate,
          tax_period: formType === "TAX" ? formTaxPeriod : "",
          accrual_period: formType === "ACCRUED" ? formTaxPeriod : "",
          original_amount: Number(formAmount) || 0,
          interest_rate: Number(formRate) || 0,
          interest_method: formMethod,
          tenure_months: Number(formTenure) || 0,
          payment_terms: formTerms,
          priority: formPriority,
          collateral_info: formCollateral.trim(),
          notes: formNotes.trim(),
        },
      }),
    onSuccess: () => {
      setShowCreateModal(false);
      setNotice("Kewajiban berhasil dicatat beserta jurnal double-entry (dan jadwal cicilan jika ada tenor).");
      invalidate();
    },
    onError: (e: Error) => setNotice(`Gagal mencatat kewajiban: ${e.message}`),
  });

  const payMut = useMutation({
    mutationFn: () =>
      api(`/finance/liabilities/${payLiabilityId}/payments`, {
        method: "POST",
        body: {
          installment_id: payInstallmentId,
          cash_account_id: payCashAccountId,
          idempotency_key: `pay-${payLiabilityId}-${payInstallmentId || "manual"}-${Date.now()}`,
          payment_date: payDate,
          payment_method: payMethod,
          bank_account: payBank.trim(),
          principal_paid: Number(payPrincipal) || 0,
          interest_paid: Number(payInterest) || 0,
          penalty_paid: Number(payPenalty) || 0,
          reference_number: payRef.trim(),
          notes: payNotes.trim(),
        },
      }),
    onSuccess: () => {
      setPayPrincipal("");
      setPayInterest("0");
      setPayPenalty("0");
      setPayInstallmentId("");
      setNotice("Pembayaran kewajiban berhasil diposting beserta jurnal (pokok & bunga dipisah).");
      invalidate();
    },
    onError: (e: Error) => setNotice(`Gagal memposting pembayaran: ${e.message}`),
  });

  const cancelMut = useMutation({
    mutationFn: (id: string) =>
      api(`/finance/liabilities/${id}/cancel`, {
        method: "POST",
        body: { reason: "Reversal oleh pengguna" },
      }),
    onSuccess: () => {
      setNotice("Kewajiban berhasil di-reverse & dibatalkan.");
      invalidate();
    },
    onError: (e: Error) => setNotice(`Gagal membatalkan: ${e.message}`),
  });

  const liabilities = data?.liabilities ?? [];
  const activeLiabilities = useMemo(() => liabilities.filter((l) => !l.is_synced && l.status !== "PAID" && l.status !== "CANCELLED"), [liabilities]);
  const apItems = useMemo(() => liabilities.filter((l) => l.liability_type === "AP"), [liabilities]);
  const shortTermItems = useMemo(() => liabilities.filter((l) => l.liability_class === "CURRENT"), [liabilities]);
  const longTermItems = useMemo(() => liabilities.filter((l) => l.liability_class === "NON_CURRENT"), [liabilities]);
  const loanItems = useMemo(() => liabilities.filter((l) => l.liability_type === "LOAN"), [liabilities]);
  const taxItems = useMemo(() => liabilities.filter((l) => l.liability_type === "TAX"), [liabilities]);
  const accruedItems = useMemo(() => liabilities.filter((l) => l.liability_type === "ACCRUED"), [liabilities]);

  const k = data?.kpis;
  const h = data?.health;

  return (
    <div className="space-y-5 pb-10">
      <EnterprisePageHeader
        title="Liability Management"
        description="Kelola utang supplier (AP), kewajiban jangka pendek & panjang, pinjaman & cicilan otomatis, pajak, biaya akrual, pembayaran, dan rasio kesehatan keuangan."
        actions={
          <div className="flex items-center gap-2">
            {data?.cache_hit && (
              <span className="hidden sm:inline-flex items-center rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-1 text-[11px] font-medium text-emerald-700">
                Redis Cached
              </span>
            )}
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
              onClick={() => openCreateModal("AP")}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[#2563EB] px-3.5 py-2 text-[12px] font-semibold text-white shadow-xs hover:bg-[#1D4ED8]"
            >
              <Plus className="h-3.5 w-3.5" />
              Catat Kewajiban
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
          Memuat data Liability Management...
        </div>
      ) : error ? (
        <div className="rounded-2xl border border-rose-200 bg-rose-50 p-5 text-[13px] text-rose-700">
          Gagal memuat data Liability Management: {(error as Error).message}
        </div>
      ) : null}

      {/* TAB 1: LIABILITY OVERVIEW */}
      {!isLoading && activeTab === "overview" && k && h && (
        <div className="space-y-5">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
            {[
              { label: "Total Outstanding Debt", value: formatIDR(k.total_outstanding_debt), sub: `${k.active_count} kewajiban aktif`, highlight: true },
              { label: "Current Liabilities (≤12 Bln)", value: formatIDR(k.current_liabilities), sub: "AP, Pajak, Akrual, Utang Jangka Pendek" },
              { label: "Non-Current Liabilities (>12 Bln)", value: formatIDR(k.non_current_liabilities), sub: "Pinjaman Bank, Leasing, Jangka Panjang" },
              { label: "Total Paid This Month", value: formatIDR(k.total_paid_this_month), sub: "Total pembayaran bulan berjalan" },
              { label: "Overdue Liabilities", value: formatIDR(k.overdue_liabilities), sub: `${k.overdue_count} kewajiban terlambat`, danger: k.overdue_liabilities > 0 },
              { label: "Upcoming Payments (30 Hari)", value: formatIDR(k.upcoming_payments), sub: `${k.due_soon_count} jatuh tempo segera` },
              { label: "Next Payment Due", value: k.next_payment_due || "Tidak ada", sub: "Tanggal jatuh tempo terdekat" },
              { label: "Working Capital", value: formatIDR(h.working_capital), sub: "Current Assets − Current Liabilities" },
            ].map((card) => (
              <div
                key={card.label}
                className={`rounded-2xl border p-4 shadow-2xs ${
                  card.danger
                    ? "border-rose-200 bg-rose-50/50"
                    : card.highlight
                      ? "border-blue-200 bg-blue-50/50"
                      : "border-[#E6ECF5] bg-white"
                }`}
              >
                <p className="text-[11.5px] font-medium text-[#64748B]">{card.label}</p>
                <p className={`mt-1 text-[20px] font-bold tracking-tight ${card.danger ? "text-rose-700" : card.highlight ? "text-[#1D4ED8]" : "text-[#0F172A]"}`}>
                  {card.value}
                </p>
                <p className="mt-1 text-[11px] text-[#64748B]">{card.sub}</p>
              </div>
            ))}
          </div>

          {/* Financial Health Indicators */}
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
            <h3 className="text-[14px] font-semibold text-[#0F172A]">Financial Health Indicators (Terintegrasi Asset Management)</h3>
            <p className="text-[11.5px] text-[#64748B]">Rasio likuiditas & solvabilitas dihitung otomatis dari Total Aset ({formatIDR(h.total_assets_ref)}) vs Total Kewajiban ({formatIDR(h.total_debt)}).</p>
            <div className="mt-4 grid grid-cols-2 gap-3 sm:grid-cols-4">
              <div className="rounded-xl border border-[#F1F5F9] bg-[#F8FAFC] p-3">
                <p className="text-[11px] text-[#64748B]">Current Ratio</p>
                <p className="mt-1 text-[18px] font-bold text-[#0F172A]">{h.current_ratio > 0 ? `${h.current_ratio}x` : "N/A"}</p>
              </div>
              <div className="rounded-xl border border-[#F1F5F9] bg-[#F8FAFC] p-3">
                <p className="text-[11px] text-[#64748B]">Quick Ratio</p>
                <p className="mt-1 text-[18px] font-bold text-[#0F172A]">{h.quick_ratio > 0 ? `${h.quick_ratio}x` : "N/A"}</p>
              </div>
              <div className="rounded-xl border border-[#F1F5F9] bg-[#F8FAFC] p-3">
                <p className="text-[11px] text-[#64748B]">Debt-to-Equity (DER)</p>
                <p className="mt-1 text-[18px] font-bold text-[#0F172A]">{h.debt_to_equity}x</p>
              </div>
              <div className="rounded-xl border border-[#F1F5F9] bg-[#F8FAFC] p-3">
                <p className="text-[11px] text-[#64748B]">Debt Ratio</p>
                <p className="mt-1 text-[18px] font-bold text-[#0F172A]">{h.debt_ratio}%</p>
              </div>
            </div>
          </div>

          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Liability Composition</h3>
              <p className="text-[11.5px] text-[#64748B]">Distribusi sisa utang berdasarkan jenis kewajiban</p>
              <div className="mt-4 h-[230px]">
                <ResponsiveContainer width="100%" height="100%">
                  <PieChart>
                    <Pie data={data?.composition ?? []} dataKey="value" nameKey="label" cx="50%" cy="50%" outerRadius={80} label={(e) => e.label}>
                      {(data?.composition ?? []).map((_, idx) => <Cell key={idx} fill={PIE_COLORS[idx % PIE_COLORS.length]} />)}
                    </Pie>
                    <Tooltip formatter={(v: number) => formatIDR(v)} />
                  </PieChart>
                </ResponsiveContainer>
              </div>
            </div>

            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Debt Maturity Profile</h3>
              <p className="text-[11.5px] text-[#64748B]">Jadwal jatuh tempo sisa kewajiban</p>
              <div className="mt-4 h-[230px]">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={data?.maturity_profile ?? []}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#E2E8F0" />
                    <XAxis dataKey="label" tick={{ fontSize: 11 }} />
                    <YAxis tickFormatter={(v) => formatIDRCompact(v)} tick={{ fontSize: 11 }} />
                    <Tooltip formatter={(v: number) => formatIDR(v)} />
                    <Bar dataKey="value" fill="#2563EB" radius={[6, 6, 0, 0]} />
                  </BarChart>
                </ResponsiveContainer>
              </div>
            </div>

            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Payment Trend (6 Bulan)</h3>
              <p className="text-[11.5px] text-[#64748B]">Tren total pembayaran kewajiban per bulan</p>
              <div className="mt-4 h-[220px]">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={data?.payment_trend ?? []}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#E2E8F0" />
                    <XAxis dataKey="period" tick={{ fontSize: 11 }} />
                    <YAxis tickFormatter={(v) => formatIDRCompact(v)} tick={{ fontSize: 11 }} />
                    <Tooltip formatter={(v: number) => formatIDR(v)} />
                    <Bar dataKey="value" fill="#10B981" radius={[6, 6, 0, 0]} />
                  </BarChart>
                </ResponsiveContainer>
              </div>
            </div>

            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Liability Trend (6 Bulan)</h3>
              <p className="text-[11.5px] text-[#64748B]">Akumulasi sisa kewajiban berdasarkan tanggal penerbitan</p>
              <div className="mt-4 h-[220px]">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={data?.liability_trend ?? []}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#E2E8F0" />
                    <XAxis dataKey="period" tick={{ fontSize: 11 }} />
                    <YAxis tickFormatter={(v) => formatIDRCompact(v)} tick={{ fontSize: 11 }} />
                    <Tooltip formatter={(v: number) => formatIDR(v)} />
                    <Bar dataKey="value" fill="#6366F1" radius={[6, 6, 0, 0]} />
                  </BarChart>
                </ResponsiveContainer>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* TAB 2: ACCOUNTS PAYABLE + AP AGING */}
      {!isLoading && activeTab === "ap" && (
        <div className="space-y-5">
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
            <h3 className="text-[14px] font-semibold text-[#0F172A]">AP Aging Summary (Umur Utang Supplier)</h3>
            <div className="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-5">
              {(data?.ap_aging_summary ?? []).map((b) => (
                <div key={b.label} className="rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] p-3">
                  <p className="text-[11px] font-medium text-[#64748B]">{b.label}</p>
                  <p className="mt-1 text-[15px] font-bold text-[#0F172A]">{formatIDR(b.value)}</p>
                  <p className="text-[11px] text-[#94A3B8]">{b.count} invoice</p>
                </div>
              ))}
            </div>
          </div>

          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
            <div className="mb-4 flex items-center justify-between">
              <div>
                <h3 className="text-[14px] font-semibold text-[#0F172A]">Accounts Payable (Utang Supplier)</h3>
                <p className="text-[12px] text-[#64748B]">Invoice supplier, link PO/GRN, anti duplikasi nomor invoice, dan pembayaran parsial/penuh.</p>
              </div>
              <button type="button" onClick={() => openCreateModal("AP")} className="inline-flex items-center gap-1.5 rounded-xl bg-[#2563EB] px-3 py-1.5 text-[12px] font-semibold text-white hover:bg-[#1D4ED8]">
                <Plus className="h-3.5 w-3.5" /> Record Supplier Invoice
              </button>
            </div>
            <LiabilityTable items={apItems} onPay={(l) => openQuickPay(l)} onCancel={(id) => cancelMut.mutate(id)} emptyText="Belum ada utang supplier (AP) tercatat." />
          </div>
        </div>
      )}

      {/* TAB 3: SHORT-TERM LIABILITIES */}
      {!isLoading && activeTab === "short_term" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 flex items-center justify-between">
            <div>
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Short-term Liabilities (Kewajiban Jangka Pendek ≤12 Bulan)</h3>
              <p className="text-[12px] text-[#64748B]">Termasuk AP, utang gaji, pajak, akrual, dan pinjaman jangka pendek.</p>
            </div>
            <button type="button" onClick={() => openCreateModal("SHORT_TERM")} className="inline-flex items-center gap-1.5 rounded-xl bg-[#2563EB] px-3 py-1.5 text-[12px] font-semibold text-white hover:bg-[#1D4ED8]">
              <Plus className="h-3.5 w-3.5" /> Tambah Short-term
            </button>
          </div>
          <LiabilityTable items={shortTermItems} onPay={(l) => openQuickPay(l)} onCancel={(id) => cancelMut.mutate(id)} emptyText="Belum ada kewajiban jangka pendek." />
        </div>
      )}

      {/* TAB 4: LONG-TERM LIABILITIES */}
      {!isLoading && activeTab === "long_term" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 flex items-center justify-between">
            <div>
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Long-term Liabilities (Kewajiban Jangka Panjang &gt;12 Bulan)</h3>
              <p className="text-[12px] text-[#64748B]">Pinjaman bank, pembiayaan kendaraan/peralatan, dan kewajiban sewa (lease).</p>
            </div>
            <button type="button" onClick={() => openCreateModal("LONG_TERM")} className="inline-flex items-center gap-1.5 rounded-xl bg-[#2563EB] px-3 py-1.5 text-[12px] font-semibold text-white hover:bg-[#1D4ED8]">
              <Plus className="h-3.5 w-3.5" /> Tambah Long-term
            </button>
          </div>
          <LiabilityTable items={longTermItems} onPay={(l) => openQuickPay(l)} onCancel={(id) => cancelMut.mutate(id)} emptyText="Belum ada kewajiban jangka panjang." />
        </div>
      )}

      {/* TAB 5: LOANS & BORROWINGS */}
      {!isLoading && activeTab === "loans" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 flex items-center justify-between">
            <div>
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Loans & Borrowings (Pinjaman)</h3>
              <p className="text-[12px] text-[#64748B]">Mendukung bunga Flat, Effective, Annuity, & Fixed dengan jadwal cicilan otomatis.</p>
            </div>
            <button type="button" onClick={() => openCreateModal("LOAN")} className="inline-flex items-center gap-1.5 rounded-xl bg-[#2563EB] px-3 py-1.5 text-[12px] font-semibold text-white hover:bg-[#1D4ED8]">
              <Plus className="h-3.5 w-3.5" /> Add New Loan
            </button>
          </div>
          <LiabilityTable items={loanItems} onPay={(l) => openQuickPay(l)} onCancel={(id) => cancelMut.mutate(id)} emptyText="Belum ada pinjaman tercatat." />
        </div>
      )}

      {/* TAB 6: TAX LIABILITIES */}
      {!isLoading && activeTab === "tax" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 flex items-center justify-between">
            <div>
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Tax Liabilities (Utang Pajak)</h3>
              <p className="text-[12px] text-[#64748B]">PPN/VAT Payable, PPh 21/23, Withholding Tax, dan PPh Badan per masa pajak.</p>
            </div>
            <button type="button" onClick={() => openCreateModal("TAX")} className="inline-flex items-center gap-1.5 rounded-xl bg-[#2563EB] px-3 py-1.5 text-[12px] font-semibold text-white hover:bg-[#1D4ED8]">
              <Plus className="h-3.5 w-3.5" /> Catat Utang Pajak
            </button>
          </div>
          <LiabilityTable items={taxItems} onPay={(l) => openQuickPay(l)} onCancel={(id) => cancelMut.mutate(id)} emptyText="Belum ada kewajiban pajak tercatat." />
        </div>
      )}

      {/* TAB 7: ACCRUED EXPENSES */}
      {!isLoading && activeTab === "accrued" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 flex items-center justify-between">
            <div>
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Accrued Expenses (Biaya yang Masih Harus Dibayar)</h3>
              <p className="text-[12px] text-[#64748B]">Akrual gaji, listrik, internet, sewa, jasa, dan bunga yang sudah terjadi namun belum dibayar.</p>
            </div>
            <button type="button" onClick={() => openCreateModal("ACCRUED")} className="inline-flex items-center gap-1.5 rounded-xl bg-[#2563EB] px-3 py-1.5 text-[12px] font-semibold text-white hover:bg-[#1D4ED8]">
              <Plus className="h-3.5 w-3.5" /> Record Accrued Expense
            </button>
          </div>
          <LiabilityTable items={accruedItems} onPay={(l) => openQuickPay(l)} onCancel={(id) => cancelMut.mutate(id)} emptyText="Belum ada accrued expense tercatat." />
        </div>
      )}

      {/* TAB 8: INSTALLMENT MANAGEMENT */}
      {!isLoading && activeTab === "installments" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <h3 className="mb-1 text-[14px] font-semibold text-[#0F172A]">Jadwal Cicilan Otomatis (Installment Management)</h3>
          <p className="mb-4 text-[12px] text-[#64748B]">Dibuat otomatis saat mencatat pinjaman/kewajiban bertenor. Klik Bayar untuk langsung mengisi pokok & bunga.</p>
          <div className="overflow-x-auto">
            <table className="w-full text-left text-[12.5px]">
              <thead className="border-b border-[#E6ECF5] text-[11px] uppercase text-[#64748B]">
                <tr>
                  <th className="py-2 pr-3">Jatuh Tempo</th>
                  <th className="py-2 pr-3">Pinjaman / Kreditur</th>
                  <th className="py-2 pr-3">Cicilan #</th>
                  <th className="py-2 pr-3 text-right">Pokok</th>
                  <th className="py-2 pr-3 text-right">Bunga</th>
                  <th className="py-2 pr-3 text-right">Total</th>
                  <th className="py-2 pr-3 text-right">Sisa</th>
                  <th className="py-2 pr-3">Status</th>
                  <th className="py-2 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#F1F5F9]">
                {(data?.installments ?? []).length === 0 ? (
                  <tr><td colSpan={9} className="py-8 text-center text-[#64748B]">Belum ada jadwal cicilan. Tambahkan pinjaman dengan tenor bulan &gt; 0 untuk membuat jadwal otomatis.</td></tr>
                ) : (
                  (data?.installments ?? []).map((inst) => {
                    const parent = liabilities.find((l) => l.id === inst.liability_id);
                    return (
                      <tr key={inst.id}>
                        <td className="py-2.5 pr-3 font-medium">{inst.due_date}</td>
                        <td className="py-2.5 pr-3">
                          <div className="font-medium text-[#0F172A]">{inst.liability_name}</div>
                          <div className="text-[11px] text-[#64748B]">{inst.creditor_name} · {inst.liability_code}</div>
                        </td>
                        <td className="py-2.5 pr-3">#{inst.installment_no}</td>
                        <td className="py-2.5 pr-3 text-right">{formatIDR(inst.principal_amount)}</td>
                        <td className="py-2.5 pr-3 text-right text-amber-700">{formatIDR(inst.interest_amount)}</td>
                        <td className="py-2.5 pr-3 text-right font-semibold">{formatIDR(inst.total_amount)}</td>
                        <td className="py-2.5 pr-3 text-right font-semibold text-[#2563EB]">{formatIDR(inst.outstanding_amount)}</td>
                        <td className="py-2.5 pr-3"><StatusBadge status={inst.status} /></td>
                        <td className="py-2.5 text-right">
                          {inst.status !== "PAID" && parent && (
                            <button
                              type="button"
                              onClick={() => openQuickPay(parent, inst)}
                              className="rounded-lg bg-[#2563EB] px-2.5 py-1 text-[11.5px] font-medium text-white hover:bg-[#1D4ED8]"
                            >
                              Bayar
                            </button>
                          )}
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {/* TAB 9: LIABILITY PAYMENTS */}
      {!isLoading && activeTab === "payments" && (
        <div className="grid grid-cols-1 gap-5 lg:grid-cols-3">
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs space-y-3">
            <h3 className="text-[14px] font-semibold text-[#0F172A]">Catat Pembayaran Kewajiban</h3>
            <p className="text-[11.5px] text-[#64748B]">Pembayaran pokok mengurangi saldo utang (Balance Sheet), sedangkan bunga & denda masuk ke Finance Costs (P&amp;L).</p>
            <select
              value={payLiabilityId}
              onChange={(e) => {
                setPayLiabilityId(e.target.value);
                setPayInstallmentId("");
                const found = activeLiabilities.find((x) => x.id === e.target.value);
                if (found) setPayPrincipal(String(found.outstanding_amount));
              }}
              className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]"
            >
              <option value="">Pilih Kewajiban Aktif...</option>
              {activeLiabilities.map((l) => (
                <option key={l.id} value={l.id}>{l.liability_code} — {l.name} (Sisa: {formatIDR(l.outstanding_amount)})</option>
              ))}
            </select>
            <div className="grid grid-cols-2 gap-2">
              <div>
                <label className="text-[11px] text-[#64748B]">Tanggal Bayar</label>
                <input type="date" value={payDate} onChange={(e) => setPayDate(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-2.5 py-1.5 text-[12px]" />
              </div>
              <div>
                <label className="text-[11px] text-[#64748B]">Metode</label>
                <select value={payMethod} onChange={(e) => setPayMethod(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-2.5 py-1.5 text-[12px]">
                  <option value="BANK_TRANSFER">Bank Transfer</option>
                  <option value="CASH">Cash</option>
                  <option value="VIRTUAL_ACCOUNT">Virtual Account</option>
                  <option value="AUTO_DEBIT">Auto Debit</option>
                </select>
              </div>
            </div>
            <select
              value={payCashAccountId}
              onChange={(e) => {
                setPayCashAccountId(e.target.value);
                const acc = (data?.cash_accounts ?? []).find((a) => a.id === e.target.value);
                if (acc) setPayBank(acc.account_name);
              }}
              className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]"
            >
              <option value="">Pilih Rekening Cash Flow (Auto-Potong Saldo)...</option>
              {(data?.cash_accounts ?? []).map((a) => (
                <option key={a.id} value={a.id}>
                  {a.account_name} ({formatIDR(a.current_balance)})
                </option>
              ))}
            </select>
            <input placeholder="Atau tulis nama Bank / Kas manual" value={payBank} onChange={(e) => setPayBank(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <div className="grid grid-cols-3 gap-2">
              <div>
                <label className="text-[11px] text-[#64748B]">Pokok (Rp)</label>
                <input type="number" value={payPrincipal} onChange={(e) => setPayPrincipal(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-2.5 py-1.5 text-[12px]" />
              </div>
              <div>
                <label className="text-[11px] text-[#64748B]">Bunga (Rp)</label>
                <input type="number" value={payInterest} onChange={(e) => setPayInterest(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-2.5 py-1.5 text-[12px]" />
              </div>
              <div>
                <label className="text-[11px] text-[#64748B]">Denda (Rp)</label>
                <input type="number" value={payPenalty} onChange={(e) => setPayPenalty(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-2.5 py-1.5 text-[12px]" />
              </div>
            </div>
            <input placeholder="No. Referensi Transfer / Bukti Bayar" value={payRef} onChange={(e) => setPayRef(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <textarea placeholder="Catatan pembayaran..." value={payNotes} onChange={(e) => setPayNotes(e.target.value)} rows={2} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <button
              type="button"
              disabled={!payLiabilityId || payMut.isPending}
              onClick={() => payMut.mutate()}
              className="w-full rounded-xl bg-[#2563EB] py-2 text-[12.5px] font-semibold text-white hover:bg-[#1D4ED8] disabled:opacity-50"
            >
              {payMut.isPending ? "Memproses..." : `Post Pembayaran (${formatIDR((Number(payPrincipal) || 0) + (Number(payInterest) || 0) + (Number(payPenalty) || 0))})`}
            </button>
          </div>

          <div className="lg:col-span-2 rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
            <h3 className="mb-3 text-[14px] font-semibold text-[#0F172A]">Riwayat Pembayaran Kewajiban</h3>
            <div className="overflow-x-auto">
              <table className="w-full text-left text-[12.5px]">
                <thead className="border-b border-[#E6ECF5] text-[11px] uppercase text-[#64748B]">
                  <tr>
                    <th className="py-2 pr-3">Tanggal</th>
                    <th className="py-2 pr-3">Kewajiban / Kreditur</th>
                    <th className="py-2 pr-3">Bank / Ref</th>
                    <th className="py-2 pr-3 text-right">Pokok</th>
                    <th className="py-2 pr-3 text-right">Bunga/Denda</th>
                    <th className="py-2 text-right">Total Bayar</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#F1F5F9]">
                  {(data?.payments ?? []).length === 0 ? (
                    <tr><td colSpan={6} className="py-8 text-center text-[#64748B]">Belum ada pembayaran kewajiban tercatat.</td></tr>
                  ) : (
                    (data?.payments ?? []).map((p) => (
                      <tr key={p.id}>
                        <td className="py-2.5 pr-3">{p.payment_date}</td>
                        <td className="py-2.5 pr-3">
                          <div className="font-medium text-[#0F172A]">{p.liability_name}</div>
                          <div className="text-[11px] text-[#64748B]">{p.creditor_name} · {p.liability_code}</div>
                        </td>
                        <td className="py-2.5 pr-3 text-[11.5px] text-[#475569]">{p.bank_account || p.payment_method} {p.reference_number ? `(${p.reference_number})` : ""}</td>
                        <td className="py-2.5 pr-3 text-right">{formatIDR(p.principal_paid)}</td>
                        <td className="py-2.5 pr-3 text-right text-amber-700">{formatIDR(p.interest_paid + p.penalty_paid)}</td>
                        <td className="py-2.5 text-right font-semibold text-emerald-700">{formatIDR(p.total_paid)}</td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}

      {/* TAB 10: REPORTS & LEDGER */}
      {!isLoading && activeTab === "reports" && (
        <div className="space-y-5">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {[
              { title: "Liability Summary Report", desc: "Seluruh kewajiban, nilai awal, terbayar, dan sisa utang", headers: ["Code", "Class", "Type", "Category", "Name", "Creditor", "Due Date", "Original", "Paid", "Outstanding", "Status"], rows: liabilities.map((l) => [l.liability_code, l.liability_class, l.liability_type, l.category, l.name, l.creditor_name, l.due_date, l.original_amount, l.paid_amount, l.outstanding_amount, l.status]) },
              { title: "AP Aging Report", desc: "Umur utang supplier (Current, 1-30, 31-60, 61-90, >90 hari)", headers: ["Code", "Supplier", "Invoice No", "PO No", "Issue Date", "Due Date", "Outstanding", "Days Overdue", "Aging Bucket"], rows: apItems.map((l) => [l.liability_code, l.creditor_name, l.invoice_number, l.po_number, l.issue_date, l.due_date, l.outstanding_amount, l.days_overdue, l.aging_bucket]) },
              { title: "Overdue Liability Report", desc: "Daftar seluruh kewajiban yang sudah melewati jatuh tempo", headers: ["Code", "Type", "Name", "Creditor", "Due Date", "Days Overdue", "Outstanding"], rows: liabilities.filter((l) => l.days_overdue > 0).map((l) => [l.liability_code, l.liability_type, l.name, l.creditor_name, l.due_date, l.days_overdue, l.outstanding_amount]) },
              { title: "Loan & Installment Schedule Report", desc: "Jadwal cicilan pokok & bunga seluruh pinjaman", headers: ["Code", "Loan", "Installment #", "Due Date", "Principal", "Interest", "Total", "Outstanding", "Status"], rows: (data?.installments ?? []).map((i) => [i.liability_code, i.liability_name, i.installment_no, i.due_date, i.principal_amount, i.interest_amount, i.total_amount, i.outstanding_amount, i.status]) },
              { title: "Liability Payment & Interest Report", desc: "Riwayat pembayaran pokok, bunga, dan denda", headers: ["Date", "Code", "Liability", "Method", "Bank", "Principal", "Interest", "Penalty", "Total Paid", "Ref"], rows: (data?.payments ?? []).map((p) => [p.payment_date, p.liability_code, p.liability_name, p.payment_method, p.bank_account, p.principal_paid, p.interest_paid, p.penalty_paid, p.total_paid, p.reference_number]) },
              { title: "Double-Entry Liability Ledger", desc: "Jurnal akuntansi otomatis (Balance Sheet, P&L, Cash Flow)", headers: ["Date", "Ref", "Type", "Debit", "Credit", "Amount", "Description"], rows: (data?.journals ?? []).map((j) => [j.entry_date, j.journal_ref, j.entity_type, j.account_debit, j.account_credit, j.amount, j.description]) },
            ].map((rep) => (
              <div key={rep.title} className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-2xs">
                <div>
                  <div className="flex items-center gap-2 text-[#2563EB]">
                    <FileText className="h-4 w-4" />
                    <h4 className="text-[13px] font-semibold text-[#0F172A]">{rep.title}</h4>
                  </div>
                  <p className="mt-1 text-[11.5px] text-[#64748B]">{rep.desc}</p>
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

          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
            <h3 className="mb-3 text-[14px] font-semibold text-[#0F172A]">Jurnal Akuntansi Kewajiban (Double-Entry Ledger)</h3>
            <div className="overflow-x-auto">
              <table className="w-full text-left text-[12.5px]">
                <thead className="border-b border-[#E6ECF5] text-[11px] uppercase text-[#64748B]">
                  <tr>
                    <th className="py-2 pr-3">Tanggal</th>
                    <th className="py-2 pr-3">Ref Jurnal</th>
                    <th className="py-2 pr-3">Akun Debit</th>
                    <th className="py-2 pr-3">Akun Kredit</th>
                    <th className="py-2 pr-3 text-right">Nominal</th>
                    <th className="py-2">Keterangan</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#F1F5F9]">
                  {(data?.journals ?? []).length === 0 ? (
                    <tr><td colSpan={6} className="py-6 text-center text-[#64748B]">Belum ada jurnal kewajiban.</td></tr>
                  ) : (
                    (data?.journals ?? []).map((j) => (
                      <tr key={j.id}>
                        <td className="py-2.5 pr-3">{j.entry_date}</td>
                        <td className="py-2.5 pr-3 font-mono text-[11px] text-[#2563EB]">{j.journal_ref}</td>
                        <td className="py-2.5 pr-3 font-medium text-[#0F172A]">{j.account_debit}</td>
                        <td className="py-2.5 pr-3 text-[#475569]">{j.account_credit}</td>
                        <td className="py-2.5 pr-3 text-right font-semibold">{formatIDR(j.amount)}</td>
                        <td className="py-2.5 text-[#64748B]">{j.description}</td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}

      {/* CREATE LIABILITY MODAL */}
      {showCreateModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4">
          <div className="max-h-[90vh] w-full max-w-2xl overflow-y-auto rounded-2xl bg-white p-6 shadow-xl space-y-4">
            <div className="flex items-center justify-between border-b border-[#E6ECF5] pb-3">
              <div className="flex items-center gap-2">
                <CreditCard className="h-4 w-4 text-[#2563EB]" />
                <h3 className="text-[15px] font-semibold text-[#0F172A]">Catat Kewajiban Baru</h3>
              </div>
              <button type="button" onClick={() => setShowCreateModal(false)} className="text-[#64748B] hover:text-[#0F172A]">
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Jenis Kewajiban</label>
                <select
                  value={formType}
                  onChange={(e) => {
                    const t = e.target.value as LiabilityType;
                    setFormType(t);
                    setFormCategory(CATEGORIES_BY_TYPE[t][0]);
                    if (t === "LOAN" || t === "LONG_TERM") {
                      setFormMethod("ANNUITY");
                      if (formTenure === "0") setFormTenure("12");
                    } else {
                      setFormMethod("NONE");
                      setFormTenure("0");
                    }
                  }}
                  className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]"
                >
                  <option value="AP">Accounts Payable (Utang Supplier)</option>
                  <option value="SHORT_TERM">Short-term Liability</option>
                  <option value="LONG_TERM">Long-term Liability</option>
                  <option value="LOAN">Loan / Borrowing (Pinjaman)</option>
                  <option value="TAX">Tax Liability (Utang Pajak)</option>
                  <option value="ACCRUED">Accrued Expense (Biaya Akrual)</option>
                </select>
              </div>
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Kategori</label>
                <select value={formCategory} onChange={(e) => setFormCategory(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]">
                  {CATEGORIES_BY_TYPE[formType].map((c) => <option key={c} value={c}>{c}</option>)}
                </select>
              </div>
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Nama Kewajiban *</label>
                <input value={formName} onChange={(e) => setFormName(e.target.value)} placeholder="Contoh: Invoice Bahan Baku / KUR BCA" className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
              </div>
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Kreditur / Supplier / Bank</label>
                <input value={formCreditor} onChange={(e) => setFormCreditor(e.target.value)} placeholder="Nama Supplier / Bank / DJP" className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
              </div>
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Nominal Kewajiban (Rp) *</label>
                <input type="number" value={formAmount} onChange={(e) => setFormAmount(e.target.value)} placeholder="25000000" className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
              </div>
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Prioritas</label>
                <select value={formPriority} onChange={(e) => setFormPriority(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]">
                  <option value="CRITICAL">CRITICAL</option>
                  <option value="HIGH">HIGH</option>
                  <option value="MEDIUM">MEDIUM</option>
                  <option value="LOW">LOW</option>
                </select>
              </div>
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Tanggal Terbit / Mulai</label>
                <input type="date" value={formIssueDate} onChange={(e) => setFormIssueDate(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
              </div>
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Tanggal Jatuh Tempo</label>
                <input type="date" value={formDueDate} onChange={(e) => setFormDueDate(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
              </div>

              {formType === "AP" && (
                <>
                  <div>
                    <label className="text-[11.5px] font-medium text-[#475569]">No. Invoice Supplier (Unik)</label>
                    <input value={formInvoice} onChange={(e) => setFormInvoice(e.target.value)} placeholder="INV-2026-001" className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
                  </div>
                  <div className="grid grid-cols-2 gap-2">
                    <div>
                      <label className="text-[11.5px] font-medium text-[#475569]">No. PO</label>
                      <input value={formPO} onChange={(e) => setFormPO(e.target.value)} placeholder="PO-001" className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
                    </div>
                    <div>
                      <label className="text-[11.5px] font-medium text-[#475569]">Termin</label>
                      <input value={formTerms} onChange={(e) => setFormTerms(e.target.value)} placeholder="NET 30" className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
                    </div>
                  </div>
                </>
              )}

              {(formType === "LOAN" || formType === "LONG_TERM") && (
                <>
                  <div>
                    <label className="text-[11.5px] font-medium text-[#475569]">Metode Bunga</label>
                    <select value={formMethod} onChange={(e) => setFormMethod(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]">
                      <option value="ANNUITY">Annuity (Anuitas)</option>
                      <option value="FLAT">Flat Interest</option>
                      <option value="EFFECTIVE">Effective Interest</option>
                      <option value="FIXED">Fixed Installment</option>
                      <option value="NONE">Tanpa Bunga</option>
                    </select>
                  </div>
                  <div className="grid grid-cols-2 gap-2">
                    <div>
                      <label className="text-[11.5px] font-medium text-[#475569]">Bunga (%/Thn)</label>
                      <input type="number" step="0.1" value={formRate} onChange={(e) => setFormRate(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
                    </div>
                    <div>
                      <label className="text-[11.5px] font-medium text-[#475569]">Tenor (Bulan)</label>
                      <input type="number" value={formTenure} onChange={(e) => setFormTenure(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
                    </div>
                  </div>
                  <div>
                    <label className="text-[11.5px] font-medium text-[#475569]">No. Kontrak</label>
                    <input value={formContract} onChange={(e) => setFormContract(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
                  </div>
                  <div>
                    <label className="text-[11.5px] font-medium text-[#475569]">Info Agunan / Collateral</label>
                    <input value={formCollateral} onChange={(e) => setFormCollateral(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
                  </div>
                </>
              )}

              {(formType === "TAX" || formType === "ACCRUED") && (
                <div>
                  <label className="text-[11.5px] font-medium text-[#475569]">Periode Pajak / Akrual</label>
                  <input type="month" value={formTaxPeriod} onChange={(e) => setFormTaxPeriod(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
                </div>
              )}
            </div>

            <div>
              <label className="text-[11.5px] font-medium text-[#475569]">Catatan</label>
              <textarea value={formNotes} onChange={(e) => setFormNotes(e.target.value)} rows={2} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            </div>

            <div className="flex justify-end gap-2 pt-2">
              <button type="button" onClick={() => setShowCreateModal(false)} className="rounded-xl border border-[#E2E8F0] px-4 py-2 text-[12.5px] font-medium text-[#475569]">
                Batal
              </button>
              <button
                type="button"
                disabled={!formName.trim() || !(Number(formAmount) > 0) || createMut.isPending}
                onClick={() => createMut.mutate()}
                className="rounded-xl bg-[#2563EB] px-4 py-2 text-[12.5px] font-semibold text-white hover:bg-[#1D4ED8] disabled:opacity-50"
              >
                {createMut.isPending ? "Menyimpan..." : "Simpan Kewajiban"}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

function LiabilityTable({
  items,
  onPay,
  onCancel,
  emptyText,
}: {
  items: LiabilityItem[];
  onPay: (l: LiabilityItem) => void;
  onCancel: (id: string) => void;
  emptyText: string;
}) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left text-[12.5px]">
        <thead className="border-b border-[#E6ECF5] text-[11px] uppercase text-[#64748B]">
          <tr>
            <th className="py-2 pr-3">Kode</th>
            <th className="py-2 pr-3">Kewajiban & Kreditur</th>
            <th className="py-2 pr-3">Jatuh Tempo</th>
            <th className="py-2 pr-3 text-right">Nilai Awal</th>
            <th className="py-2 pr-3 text-right">Terbayar</th>
            <th className="py-2 pr-3 text-right">Sisa Kewajiban</th>
            <th className="py-2 pr-3">Status</th>
            <th className="py-2 text-right">Aksi</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-[#F1F5F9]">
          {items.length === 0 ? (
            <tr><td colSpan={8} className="py-8 text-center text-[#64748B]">{emptyText}</td></tr>
          ) : (
            items.map((l) => (
              <tr key={l.id} className="hover:bg-[#F8FAFC]">
                <td className="py-2.5 pr-3 font-mono text-[11.5px] text-[#2563EB]">{l.liability_code}</td>
                <td className="py-2.5 pr-3">
                  <div className="font-medium text-[#0F172A]">{l.name}</div>
                  <div className="text-[11px] text-[#64748B]">
                    {l.creditor_name || l.category}
                    {l.invoice_number ? ` · Inv ${l.invoice_number}` : ""}
                    {l.tenure_months > 0 ? ` · ${l.tenure_months} bln (${l.interest_rate}% ${l.interest_method})` : ""}
                  </div>
                </td>
                <td className="py-2.5 pr-3">
                  <div className={l.days_overdue > 0 ? "font-semibold text-rose-600" : "text-[#475569]"}>{l.due_date}</div>
                  {l.days_overdue > 0 && <div className="text-[10.5px] text-rose-500">Terlambat {l.days_overdue} hari</div>}
                </td>
                <td className="py-2.5 pr-3 text-right">{formatIDR(l.original_amount)}</td>
                <td className="py-2.5 pr-3 text-right text-emerald-700">{formatIDR(l.paid_amount)}</td>
                <td className="py-2.5 pr-3 text-right font-semibold text-[#0F172A]">{formatIDR(l.outstanding_amount)}</td>
                <td className="py-2.5 pr-3">
                  <StatusBadge status={l.status} />
                  {l.is_synced && (
                    <span className="ml-1.5 rounded-full bg-blue-50 px-1.5 py-0.5 text-[10px] font-medium text-[#2563EB]">
                      Synced PO
                    </span>
                  )}
                </td>
                <td className="py-2.5 text-right space-x-1.5">
                  {!l.is_synced && l.status !== "PAID" && l.status !== "CANCELLED" && (
                    <button
                      type="button"
                      onClick={() => onPay(l)}
                      className="rounded-lg bg-[#2563EB] px-2.5 py-1 text-[11.5px] font-medium text-white hover:bg-[#1D4ED8]"
                    >
                      Bayar
                    </button>
                  )}
                  {!l.is_synced && l.paid_amount === 0 && l.status !== "CANCELLED" && (
                    <button
                      type="button"
                      onClick={() => onCancel(l.id)}
                      className="rounded-lg border border-[#E2E8F0] px-2 py-1 text-[11px] text-[#64748B] hover:bg-rose-50 hover:text-rose-600"
                    >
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
