"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertCircle,
  BarChart3,
  Calculator,
  CheckCircle2,
  Coins,
  Download,
  History,
  Landmark,
  PieChart as PieIcon,
  Plus,
  RefreshCw,
  RotateCcw,
  Settings2,
  Trash2,
  TrendingUp,
  Users,
  Wallet,
} from "lucide-react";
import { useEffect, useMemo, useState } from "react";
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
import {
  DateRangeSelect,
  type DateRangeValue,
  dateRangeBounds,
  monthsOf,
} from "@/components/enterprise/date-range-filter";
import { EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { api, errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn, formatNumber } from "@/lib/utils/format";
import { useResponsiveDateRange } from "@/features/dashboard/use-responsive-date-range";

type Category = {
  id: string;
  code: string;
  name: string;
  description: string;
  percentage: number;
  priority: number;
  is_active: boolean;
  is_system: boolean;
  current_balance: number;
  total_accumulated: number;
};

type RulePolicy = {
  id: string;
  version: number;
  frequency: "DAILY" | "WEEKLY" | "MONTHLY";
  auto_enabled: boolean;
  min_profit_threshold: number;
  min_cash_reserve: number;
  basis: string;
  effective_date: string;
  created_at: string;
};

type LedgerItem = {
  id: string;
  allocation_id: string;
  allocation_date: string;
  period_label: string;
  profit_amount: number;
  category_code: string;
  category_name: string;
  entry_type: "ALLOCATION" | "REVERSAL" | "WITHDRAWAL" | "ADJUSTMENT";
  percentage: number;
  amount: number;
  status: "POSTED" | "REVERSED";
  approved_by: string;
  notes: string;
  created_at: string;
};

type DistributionItem = {
  id: string;
  recipient_name: string;
  ownership_pct: number;
  amount: number;
  status: "PENDING_APPROVAL" | "APPROVED" | "PAID" | "CANCELLED";
  approved_by: string;
  approved_at?: string;
  paid_at?: string;
  notes: string;
  created_at: string;
};

type ForecastScenario = {
  key: string;
  label: string;
  growth_multiplier: number;
  net_profit_forecast: number;
  retained_earnings_forecast: number;
  reinvestment_forecast: number;
  owner_dividend_forecast: number;
  reserve_fund_forecast: number;
  marketing_growth_forecast: number;
  by_category?: { code: string; name: string; percentage: number; amount: number }[];
};

type Overview = {
  period_from: string;
  period_to: string;
  realized_net_profit: number;
  allocated_profit: number;
  unallocated_profit: number;
  retained_earnings: number;
  reinvestment_fund: number;
  owner_dividend: number;
  reserve_fund: number;
  growth_fund: number;
  this_month_allocated: number;
  prev_month_allocated: number;
  categories: Category[];
  active_rule: RulePolicy;
  retained_earnings_detail: {
    opening_balance: number;
    current_addition: number;
    withdrawals: number;
    adjustments: number;
    closing_balance: number;
    history: LedgerItem[];
  };
  distributions: DistributionItem[];
  history: LedgerItem[];
  monthly_trend: { month: string; net_profit: number; allocated: number }[];
  forecasts: ForecastScenario[];
};

type TabKey =
  | "overview"
  | "allocation"
  | "rules"
  | "retained"
  | "distribution"
  | "history"
  | "forecast";

const TABS: { key: TabKey; label: string; icon: typeof Wallet }[] = [
  { key: "overview", label: "Profit Overview", icon: PieIcon },
  { key: "allocation", label: "Profit Allocation & Simulator", icon: Calculator },
  { key: "rules", label: "Allocation Rules", icon: Settings2 },
  { key: "retained", label: "Retained Earnings", icon: Landmark },
  { key: "distribution", label: "Profit Distribution", icon: Users },
  { key: "history", label: "Profit History", icon: History },
  { key: "forecast", label: "Profit Forecast", icon: TrendingUp },
];

const PIE_COLORS = ["#059669", "#007AFF", "#7C3AED", "#F59E0B", "#EC4899", "#0EA5E9", "#64748B"];

export function ProfitManagementView() {
  const qc = useQueryClient();
  // Hooks run unconditionally: `useCan(a) || useCan(b)` skipped the second call.
  const canWriteA = useCan("catalog:write");
  const canWriteB = useCan("integrations:write");
  const canWrite = canWriteA || canWriteB;
  const { selectedStoreScope } = useSellerStores();
  const [tab, setTab] = useState<TabKey>("overview");
  const [dateRange, setDateRange] = useResponsiveDateRange("LAST_30_DAYS");
  useEffect(() => {
    const sp = new URLSearchParams(window.location.search);
    const t = sp.get("tab") as TabKey | null;
    if (t && TABS.some((x) => x.key === t)) setTab(t);
    const dr = sp.get("date_range");
    if (dr) setDateRange(dr);
  }, [setDateRange]);
  const selectTab = (next: TabKey) => {
    setTab(next);
    if (typeof window !== "undefined") {
      const url = new URL(window.location.href);
      if (next === "overview") url.searchParams.delete("tab");
      else url.searchParams.set("tab", next);
      window.history.replaceState(null, "", url.toString());
    }
  };
  const selectDateRange = (next: DateRangeValue) => {
    setDateRange(next);
    if (typeof window !== "undefined") {
      const url = new URL(window.location.href);
      if (next === "LAST_30_DAYS") url.searchParams.delete("date_range");
      else url.searchParams.set("date_range", next);
      window.history.replaceState(null, "", url.toString());
    }
  };
  const [notice, setNotice] = useState<{ tone: "ok" | "err"; text: string } | null>(null);

  const bounds = useMemo(() => dateRangeBounds(dateRange), [dateRange]);
  const months = useMemo(() => monthsOf([]), []);

  const query = useQuery({
    queryKey: ["finance-profit-management", selectedStoreScope, bounds.from, bounds.to],
    queryFn: () =>
      api<Overview>("/finance/profit-management/overview", {
        query: { from: bounds.from, to: bounds.to },
      }),
    staleTime: 30_000,
  });

  const data = query.data;
  const refresh = () => qc.invalidateQueries({ queryKey: ["finance-profit-management"] });

  // Editable categories state
  const [catDraft, setCatDraft] = useState<Category[]>([]);
  const [newCatName, setNewCatName] = useState("");
  const [newCatDesc, setNewCatDesc] = useState("");
  const [simProfit, setSimProfit] = useState("");
  const [postAmount, setPostAmount] = useState("");
  const [postNotes, setPostNotes] = useState("");

  // Rule draft
  const [ruleFreq, setRuleFreq] = useState<"DAILY" | "WEEKLY" | "MONTHLY">("MONTHLY");
  const [ruleAuto, setRuleAuto] = useState(false);
  const [ruleMinProfit, setRuleMinProfit] = useState("0");
  const [ruleMinCash, setRuleMinCash] = useState("0");
  const [ruleEffDate, setRuleEffDate] = useState("");

  // Retained earnings mutation
  const [reType, setReType] = useState<"WITHDRAWAL" | "ADJUSTMENT">("WITHDRAWAL");
  const [reAmount, setReAmount] = useState("");
  const [reNotes, setReNotes] = useState("");

  // Distribution form
  const [distName, setDistName] = useState("");
  const [distPct, setDistPct] = useState("100");
  const [distAmount, setDistAmount] = useState("");
  const [distNotes, setDistNotes] = useState("");

  // History filter
  const [histCat, setHistCat] = useState("ALL");
  const [histStatus, setHistStatus] = useState("ALL");

  useEffect(() => {
    if (!data) return;
    setCatDraft(data.categories);
    setSimProfit(data.realized_net_profit > 0 ? String(Math.round(data.realized_net_profit)) : "0");
    setPostAmount(data.unallocated_profit > 0 ? String(Math.round(data.unallocated_profit)) : "");
    setRuleFreq(data.active_rule.frequency || "MONTHLY");
    setRuleAuto(Boolean(data.active_rule.auto_enabled));
    setRuleMinProfit(String(data.active_rule.min_profit_threshold ?? 0));
    setRuleMinCash(String(data.active_rule.min_cash_reserve ?? 0));
    setRuleEffDate(data.active_rule.effective_date || "");
  }, [data]);

  const activePctTotal = useMemo(
    () => catDraft.filter((c) => c.is_active).reduce((s, c) => s + (Number(c.percentage) || 0), 0),
    [catDraft],
  );

  const simProfitNum = Number(simProfit.replace(/[^\d]/g, "")) || 0;
  const simRows = useMemo(() => {
    const active = catDraft.filter((c) => c.is_active);
    let allocated = 0;
    return active.map((c, idx) => {
      const amount =
        idx === active.length - 1
          ? Math.max(0, simProfitNum - allocated)
          : Math.floor(simProfitNum * ((Number(c.percentage) || 0) / 100));
      if (idx < active.length - 1) allocated += amount;
      return { ...c, simAmount: amount };
    });
  }, [catDraft, simProfitNum]);

  const saveCatsMut = useMutation({
    mutationFn: () =>
      api("/finance/profit-management/categories", {
        method: "PUT",
        body: {
          categories: catDraft.map((c) => ({
            id: c.id ?? "",
            code: c.code,
            name: c.name,
            description: c.description,
            percentage: Number(c.percentage) || 0,
            priority: Number(c.priority) || 0,
            is_active: Boolean(c.is_active),
          })),
        },
      }),
    onSuccess: async () => {
      setNotice({ tone: "ok", text: "Persentase & kategori alokasi berhasil disimpan (100%)." });
      await refresh();
    },
    onError: (e) => setNotice({ tone: "err", text: errorMessage(e) }),
  });

  const deleteCatMut = useMutation({
    mutationFn: (id: string) =>
      api(`/finance/profit-management/categories/${id}`, { method: "DELETE" }),
    onSuccess: async () => {
      setNotice({ tone: "ok", text: "Kategori alokasi khusus berhasil dihapus." });
      await refresh();
    },
    onError: (e) => setNotice({ tone: "err", text: errorMessage(e) }),
  });

  const postAllocMut = useMutation({
    mutationFn: () =>
      api("/finance/profit-management/allocations", {
        method: "POST",
        body: {
          idempotency_key: `alloc-${bounds.from}-${bounds.to}-${Date.now()}`,
          period_from: bounds.from,
          period_to: bounds.to,
          period_label: `${bounds.from} s/d ${bounds.to}`,
          net_profit_amount: Number(postAmount.replace(/[^\d]/g, "")) || 0,
          notes: postNotes,
        },
      }),
    onSuccess: async () => {
      setPostNotes("");
      setNotice({ tone: "ok", text: "Alokasi profit berhasil diposting ke ledger." });
      await refresh();
    },
    onError: (e) => setNotice({ tone: "err", text: errorMessage(e) }),
  });

  const reverseAllocMut = useMutation({
    mutationFn: (allocID: string) =>
      api(`/finance/profit-management/allocations/${allocID}/reverse`, {
        method: "POST",
        body: { reason: "Reversal dari Profit History" },
      }),
    onSuccess: async () => {
      setNotice({ tone: "ok", text: "Transaksi alokasi berhasil di-reverse (jurnal balik tercatat)." });
      await refresh();
    },
    onError: (e) => setNotice({ tone: "err", text: errorMessage(e) }),
  });

  const saveRuleMut = useMutation({
    mutationFn: () =>
      api("/finance/profit-management/rules", {
        method: "PUT",
        body: {
          frequency: ruleFreq,
          auto_enabled: ruleAuto,
          min_profit_threshold: Number(ruleMinProfit.replace(/[^\d]/g, "")) || 0,
          min_cash_reserve: Number(ruleMinCash.replace(/[^\d]/g, "")) || 0,
          effective_date: ruleEffDate,
        },
      }),
    onSuccess: async () => {
      setNotice({ tone: "ok", text: "Versi aturan alokasi baru berhasil disimpan tanpa mengubah transaksi lama." });
      await refresh();
    },
    onError: (e) => setNotice({ tone: "err", text: errorMessage(e) }),
  });

  const reMut = useMutation({
    mutationFn: () =>
      api("/finance/profit-management/retained-earnings/entry", {
        method: "POST",
        body: {
          entry_type: reType,
          amount: Number(reAmount.replace(/[^\d-]/g, "")) || 0,
          notes: reNotes,
        },
      }),
    onSuccess: async () => {
      setReAmount("");
      setReNotes("");
      setNotice({ tone: "ok", text: "Mutasi Retained Earnings berhasil dicatat ke ledger." });
      await refresh();
    },
    onError: (e) => setNotice({ tone: "err", text: errorMessage(e) }),
  });

  const createDistMut = useMutation({
    mutationFn: () =>
      api("/finance/profit-management/distributions", {
        method: "POST",
        body: {
          recipient_name: distName,
          ownership_pct: Number(distPct) || 100,
          amount: Number(distAmount.replace(/[^\d]/g, "")) || 0,
          notes: distNotes,
        },
      }),
    onSuccess: async () => {
      setDistName("");
      setDistAmount("");
      setDistNotes("");
      setNotice({ tone: "ok", text: "Pengajuan Owner Dividend berhasil dibuat (Menunggu Approval)." });
      await refresh();
    },
    onError: (e) => setNotice({ tone: "err", text: errorMessage(e) }),
  });

  const approveDistMut = useMutation({
    mutationFn: (id: string) =>
      api(`/finance/profit-management/distributions/${id}/approve`, { method: "POST", body: {} }),
    onSuccess: async () => {
      setNotice({ tone: "ok", text: "Owner Dividend disetujui (APPROVED)." });
      await refresh();
    },
    onError: (e) => setNotice({ tone: "err", text: errorMessage(e) }),
  });

  const payDistMut = useMutation({
    mutationFn: (id: string) =>
      api(`/finance/profit-management/distributions/${id}/pay`, { method: "POST", body: {} }),
    onSuccess: async () => {
      setNotice({ tone: "ok", text: "Pembayaran Owner Dividend tercatat (PAID) dan saldo dividen diperbarui." });
      await refresh();
    },
    onError: (e) => setNotice({ tone: "err", text: errorMessage(e) }),
  });

  const filteredHistory = useMemo(() => {
    return (data?.history ?? []).filter(
      (h) =>
        (histCat === "ALL" || h.category_code === histCat) &&
        (histStatus === "ALL" || h.status === histStatus),
    );
  }, [data?.history, histCat, histStatus]);

  function exportHistoryCSV() {
    const header = ["Transaction ID", "Date", "Period", "Profit Amount", "Category", "Percentage", "Allocation Amount", "Entry Type", "Status", "Approved By"];
    const lines = [
      header.join(","),
      ...filteredHistory.map((h) =>
        [
          h.id,
          h.allocation_date,
          `"${h.period_label}"`,
          h.profit_amount,
          `"${h.category_name}"`,
          h.percentage,
          h.amount,
          h.entry_type,
          h.status,
          `"${h.approved_by}"`,
        ].join(","),
      ),
    ];
    const blob = new Blob([lines.join("\n")], { type: "text/csv;charset=utf-8;" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `provio-profit-history-${bounds.from}-${bounds.to}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  }

  return (
    <div className="space-y-5 pb-10">
      <EnterprisePageHeader
        category="PROVIO FINANCE · PROFIT MANAGEMENT & ALLOCATION"
        title="Profit Management"
        description="Kelola, alokasikan, pantau, dan proyeksikan distribusi laba bersih terealisasi (Reinvestment, Retained Earnings, Owner Dividend, Reserve Fund, Marketing & Growth) berbasis ledger."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <DateRangeSelect value={dateRange} onChange={selectDateRange} months={months} />
            <button
              type="button"
              onClick={() => void query.refetch()}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
            >
              <RefreshCw className={cn("h-3.5 w-3.5", query.isFetching && "animate-spin")} />
              <span>Segarkan</span>
            </button>
          </div>
        }
      />

      {/* Accounting Control Notice */}
      <div className="flex items-start gap-2.5 rounded-2xl border border-[#BAE6FD] bg-[#F0F9FF] px-4 py-3 text-[12px] text-[#0C4A6E]">
        <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
        <p>
          <strong>Prinsip Akuntansi:</strong> Dasar alokasi adalah <strong>Laba Bersih Terealisasi</strong> dari P&amp;L Finance (bukan omzet/Gross Sales). Saldo alokasi (<em>Profit Balance</em>) dicatat terpisah dari mutasi kas bank (<em>Cash Balance</em>) dan setiap transaksi bersifat <em>immutable</em> (gunakan Reversal untuk koreksi).
        </p>
      </div>

      {notice && (
        <div
          className={cn(
            "flex items-center justify-between rounded-2xl border px-4 py-3 text-[12.5px] font-semibold",
            notice.tone === "ok"
              ? "border-[#A7F3D0] bg-[#ECFDF5] text-[#065F46]"
              : "border-[#FECACA] bg-[#FEF2F2] text-[#B91C1C]",
          )}
        >
          <span className="inline-flex items-center gap-2">
            <CheckCircle2 className="h-4 w-4 shrink-0" />
            <span>{notice.text}</span>
          </span>
          <button type="button" onClick={() => setNotice(null)} className="text-[11.5px] underline">
            Tutup
          </button>
        </div>
      )}

      {/* 7-Tab Bar */}
      <div className="flex flex-wrap gap-1.5 rounded-2xl border border-[#E6ECF5] bg-white p-1.5 shadow-2xs">
        {TABS.map(({ key, label, icon: Icon }) => (
          <button
            key={key}
            type="button"
            onClick={() => selectTab(key)}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-xl px-3 py-1.5 text-[12px] font-semibold transition",
              tab === key
                ? "bg-[#059669] text-white shadow-2xs"
                : "text-[#475569] hover:bg-[#F1F5F9] hover:text-[#0F172A]",
            )}
          >
            <Icon className="h-3.5 w-3.5" />
            <span>{label}</span>
          </button>
        ))}
      </div>

      {query.isLoading || !data ? (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-10 text-center text-[13px] text-[#64748B]">
          Memuat data Profit Management…
        </div>
      ) : (
        <>
          {/* 1. PROFIT OVERVIEW */}
          {tab === "overview" && (
            <div className="space-y-5">
              <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
                <KpiCard label="Total Net Profit (Periode)" value={formatIDR(data.realized_net_profit)} tone="emerald" />
                <KpiCard label="Allocated Profit" value={formatIDR(data.allocated_profit)} tone="blue" />
                <KpiCard label="Unallocated Profit" value={formatIDR(data.unallocated_profit)} tone="amber" />
                <KpiCard label="Retained Earnings" value={formatIDR(data.retained_earnings)} />
              </div>
              <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
                {data.categories
                  .filter((c) => c.code !== "RETAINED_EARNINGS" && (c.is_active || c.current_balance !== 0))
                  .map((c) => (
                    <KpiCard key={c.id || c.code} label={`${c.name} (${c.percentage}%)`} value={formatIDR(c.current_balance)} />
                  ))}
              </div>

              <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
                <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 lg:col-span-7">
                  <div className="mb-3 flex items-center justify-between">
                    <h3 className="text-[14px] font-bold text-[#0F172A]">Tren Net Profit &amp; Alokasi Bulanan</h3>
                    <span className="text-[11.5px] text-[#64748B]">
                      Bulan ini: <strong>{formatIDRCompact(data.this_month_allocated)}</strong> · Bulan lalu: <strong>{formatIDRCompact(data.prev_month_allocated)}</strong>
                    </span>
                  </div>
                  <div className="h-60 w-full">
                    <ResponsiveContainer width="100%" height="100%">
                      <BarChart data={data.monthly_trend}>
                        <CartesianGrid strokeDasharray="3 3" stroke="#E2E8F0" />
                        <XAxis dataKey="month" tick={{ fontSize: 11 }} />
                        <YAxis tick={{ fontSize: 10.5 }} tickFormatter={(v) => formatIDRCompact(Number(v))} />
                        <Tooltip formatter={(v: unknown) => formatIDR(Number(v ?? 0))} />
                        <Bar dataKey="net_profit" name="Net Profit" fill="#059669" radius={[6, 6, 0, 0]} />
                        <Bar dataKey="allocated" name="Allocated" fill="#007AFF" radius={[6, 6, 0, 0]} />
                      </BarChart>
                    </ResponsiveContainer>
                  </div>
                </section>

                <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 lg:col-span-5">
                  <h3 className="mb-3 text-[14px] font-bold text-[#0F172A]">Distribusi Alokasi Aktif (%)</h3>
                  <div className="h-44 w-full">
                    <ResponsiveContainer width="100%" height="100%">
                      <PieChart>
                        <Pie
                          data={data.categories.filter((c) => c.is_active)}
                          dataKey="percentage"
                          nameKey="name"
                          innerRadius={45}
                          outerRadius={72}
                        >
                          {data.categories.filter((c) => c.is_active).map((c, idx) => (
                            <Cell key={c.id} fill={PIE_COLORS[idx % PIE_COLORS.length]} />
                          ))}
                        </Pie>
                        <Tooltip formatter={(v: unknown) => `${v}%`} />
                      </PieChart>
                    </ResponsiveContainer>
                  </div>
                  <div className="mt-2 space-y-1.5">
                    {data.categories.filter((c) => c.is_active).map((c, idx) => (
                      <div key={c.id} className="flex items-center justify-between text-[12px]">
                        <span className="inline-flex items-center gap-1.5 text-[#334155]">
                          <span className="h-2.5 w-2.5 rounded-full" style={{ backgroundColor: PIE_COLORS[idx % PIE_COLORS.length] }} />
                          <span>{c.name}</span>
                        </span>
                        <span className="font-mono font-bold text-[#0F172A]">{c.percentage}%</span>
                      </div>
                    ))}
                  </div>
                </section>
              </div>

              {/* Aktivitas Alokasi Terbaru */}
              <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
                <div className="mb-3 flex items-center justify-between">
                  <h3 className="text-[14px] font-bold text-[#0F172A]">Aktivitas Alokasi Terbaru</h3>
                  <button
                    type="button"
                    onClick={() => selectTab("history")}
                    className="text-[12px] font-semibold text-[#059669] hover:underline"
                  >
                    Lihat Semua Riwayat →
                  </button>
                </div>
                {data.history.length === 0 ? (
                  <p className="text-[12.5px] text-[#64748B]">Belum ada aktivitas alokasi profit yang tercatat.</p>
                ) : (
                  <div className="divide-y divide-[#F1F5F9]">
                    {data.history.slice(0, 5).map((h) => (
                      <div key={h.id} className="flex items-center justify-between gap-3 py-2 text-[12px]">
                        <div className="min-w-0">
                          <p className="truncate font-semibold text-[#0F172A]">
                            {h.category_name}{" "}
                            <span className="font-normal text-[#64748B]">· {h.entry_type} ({h.period_label})</span>
                          </p>
                          <p className="font-mono text-[11px] text-[#94A3B8]">{h.created_at}</p>
                        </div>
                        <span className={cn("shrink-0 font-mono font-bold", h.amount >= 0 ? "text-[#059669]" : "text-[#DC2626]")}>
                          {h.amount >= 0 ? "+" : ""}
                          {formatIDR(h.amount)}
                        </span>
                      </div>
                    ))}
                  </div>
                )}
              </section>
            </div>
          )}

          {/* 2. PROFIT ALLOCATION & SIMULATOR */}
          {tab === "allocation" && (
            <div className="space-y-5">
              {/* Post Realized Profit Allocation */}
              <section className="rounded-2xl border border-[#A7F3D0] bg-[#ECFDF5]/50 p-5">
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <div>
                    <h3 className="text-[14.5px] font-bold text-[#065F46]">Posting Alokasi Laba Bersih Periode</h3>
                    <p className="text-[12px] text-[#047857]">
                      Laba bersih tersedia untuk dialokasikan ({data.period_from} s/d {data.period_to}):{" "}
                      <strong className="font-mono">{formatIDR(data.unallocated_profit)}</strong>
                    </p>
                  </div>
                  {canWrite && (
                    <div className="flex flex-wrap items-center gap-2">
                      <input
                        type="text"
                        inputMode="numeric"
                        value={postAmount ? Number(postAmount.replace(/[^\d]/g, "")).toLocaleString("id-ID") : ""}
                        onChange={(e) => setPostAmount(e.target.value.replace(/[^\d]/g, ""))}
                        placeholder="Nominal alokasi (Rp)"
                        className="h-9 w-44 rounded-xl border border-[#A7F3D0] bg-white px-3 text-right font-mono text-[12.5px] font-bold text-[#0F172A]"
                      />
                      <input
                        type="text"
                        value={postNotes}
                        onChange={(e) => setPostNotes(e.target.value)}
                        placeholder="Catatan opsional…"
                        className="h-9 w-48 rounded-xl border border-[#A7F3D0] bg-white px-3 text-[12px]"
                      />
                      <button
                        type="button"
                        disabled={postAllocMut.isPending || data.unallocated_profit <= 0}
                        onClick={() => postAllocMut.mutate()}
                        className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#059669] px-4 text-[12.5px] font-semibold text-white hover:bg-[#047857] disabled:opacity-50"
                      >
                        <Coins className="h-4 w-4" />
                        <span>{postAllocMut.isPending ? "Memposting…" : "Post Allocation"}</span>
                      </button>
                    </div>
                  )}
                </div>
              </section>

              <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
                {/* Category % Configuration */}
                <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 lg:col-span-7">
                  <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                    <div>
                      <h3 className="text-[14px] font-bold text-[#0F172A]">Konfigurasi Kategori Alokasi</h3>
                      <p className="text-[11.5px] text-[#64748B]">Total persentase kategori aktif wajib tepat 100%.</p>
                    </div>
                    <span
                      className={cn(
                        "rounded-full px-3 py-1 font-mono text-[12px] font-bold",
                        Math.abs(activePctTotal - 100) < 0.01
                          ? "bg-[#ECFDF5] text-[#059669]"
                          : "bg-[#FEF2F2] text-[#DC2626]",
                      )}
                    >
                      Total: {activePctTotal.toFixed(1)}%
                    </span>
                  </div>

                  <div className="space-y-2.5">
                    {catDraft.map((c, idx) => (
                      <div key={c.id || c.code} className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[#EEF2F6] bg-[#FAFBFD] px-3.5 py-2.5">
                        <label className="flex min-w-0 flex-1 items-center gap-2.5">
                          <input
                            type="checkbox"
                            checked={c.is_active}
                            onChange={(e) =>
                              setCatDraft((prev) =>
                                prev.map((x, i) => (i === idx ? { ...x, is_active: e.target.checked } : x)),
                              )
                            }
                            className="h-4 w-4 accent-[#059669]"
                          />
                          <div className="min-w-0">
                            <p className="truncate text-[13px] font-bold text-[#0F172A]">{c.name}</p>
                            <p className="truncate text-[11px] text-[#64748B]">{c.description}</p>
                            <p className="font-mono text-[10.5px] text-[#059669]">
                              Saldo: {formatIDR(c.current_balance)} · Akumulasi: {formatIDR(c.total_accumulated)}
                            </p>
                          </div>
                        </label>
                        <div className="flex items-center gap-1.5">
                          <input
                            type="number"
                            min={0}
                            max={100}
                            step={0.5}
                            disabled={!c.is_active}
                            value={c.percentage}
                            onChange={(e) => {
                              const raw = Number(e.target.value);
                              const clamped = Number.isFinite(raw) ? Math.max(0, Math.min(100, raw)) : 0;
                              setCatDraft((prev) =>
                                prev.map((x, i) => (i === idx ? { ...x, percentage: clamped } : x)),
                              );
                            }}
                            className="h-8 w-20 rounded-lg border border-[#CBD5E1] bg-white px-2 text-right font-mono text-[12.5px] font-bold disabled:opacity-50"
                          />
                          <span className="text-[12px] font-semibold text-[#64748B]">%</span>
                          {canWrite && !c.is_system && (
                            <button
                              type="button"
                              disabled={deleteCatMut.isPending}
                              title={`Hapus kategori ${c.name}`}
                              aria-label={`Hapus kategori ${c.name}`}
                              onClick={() => {
                                if (c.id) {
                                  deleteCatMut.mutate(c.id);
                                } else {
                                  setCatDraft((prev) => prev.filter((_, i) => i !== idx));
                                }
                              }}
                              className="ml-1 inline-flex h-8 w-8 items-center justify-center rounded-lg border border-[#FECACA] bg-[#FEF2F2] text-[#DC2626] transition hover:bg-[#FEE2E2] disabled:opacity-40"
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                            </button>
                          )}
                        </div>
                      </div>
                    ))}
                  </div>

                  {Math.abs(activePctTotal - 100) > 0.01 && (
                    <div
                      role="alert"
                      className={cn(
                        "mt-3 flex items-center gap-2 rounded-xl border px-3 py-2 text-[12px] font-semibold",
                        activePctTotal > 100
                          ? "border-[#FECACA] bg-[#FEF2F2] text-[#B91C1C]"
                          : "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]",
                      )}
                    >
                      <AlertCircle className="h-4 w-4 shrink-0" />
                      <span>
                        {activePctTotal > 100
                          ? `Total persentase tidak boleh lebih dari 100% (saat ini ${activePctTotal.toFixed(1)}%). Kurangi ${(activePctTotal - 100).toFixed(1)}% agar bisa disimpan.`
                          : `Total persentase harus tepat 100% (saat ini ${activePctTotal.toFixed(1)}%). Tambahkan ${(100 - activePctTotal).toFixed(1)}% lagi agar bisa disimpan.`}
                      </span>
                    </div>
                  )}

                  {canWrite && (
                    <div className="mt-4 space-y-3 border-t border-[#F1F5F9] pt-3">
                      <div className="flex flex-wrap gap-2">
                        <input
                          value={newCatName}
                          onChange={(e) => setNewCatName(e.target.value)}
                          placeholder="Nama kategori khusus baru…"
                          className="h-9 flex-1 rounded-xl border border-[#CBD5E1] px-3 text-[12px]"
                        />
                        <input
                          value={newCatDesc}
                          onChange={(e) => setNewCatDesc(e.target.value)}
                          placeholder="Deskripsi singkat…"
                          className="h-9 flex-1 rounded-xl border border-[#CBD5E1] px-3 text-[12px]"
                        />
                        <button
                          type="button"
                          onClick={() => {
                            if (!newCatName.trim()) return;
                            setCatDraft((prev) => [
                              ...prev,
                              {
                                id: "",
                                code: `CUSTOM_${Date.now()}`,
                                name: newCatName.trim(),
                                description: newCatDesc.trim(),
                                percentage: 0,
                                priority: prev.length + 1,
                                is_active: true,
                                is_system: false,
                                current_balance: 0,
                                total_accumulated: 0,
                              },
                            ]);
                            setNewCatName("");
                            setNewCatDesc("");
                          }}
                          className="inline-flex h-9 items-center gap-1 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
                        >
                          <Plus className="h-3.5 w-3.5" /> Tambah
                        </button>
                      </div>
                      <button
                        type="button"
                        disabled={saveCatsMut.isPending || Math.abs(activePctTotal - 100) > 0.01}
                        onClick={() => saveCatsMut.mutate()}
                        className="inline-flex h-9 items-center rounded-xl bg-[#059669] px-4 text-[12.5px] font-semibold text-white hover:bg-[#047857] disabled:opacity-50"
                      >
                        {saveCatsMut.isPending ? "Menyimpan…" : "Simpan Persentase Alokasi"}
                      </button>
                    </div>
                  )}
                </section>

                {/* Interactive Simulator */}
                <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 lg:col-span-5">
                  <h3 className="mb-1 text-[14px] font-bold text-[#0F172A]">Allocation Simulator</h3>
                  <p className="mb-3 text-[11.5px] text-[#64748B]">
                    Simulasikan pembagian laba sebelum diposting ke ledger.
                  </p>
                  <label className="block">
                    <span className="text-[11.5px] font-semibold text-[#334155]">Simulasi Total Net Profit (Rp)</span>
                    <input
                      type="text"
                      inputMode="numeric"
                      value={simProfit ? Number(simProfit.replace(/[^\d]/g, "")).toLocaleString("id-ID") : ""}
                      onChange={(e) => setSimProfit(e.target.value.replace(/[^\d]/g, ""))}
                      className="mt-1 h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[14px] font-bold text-[#0F172A]"
                    />
                  </label>

                  <div className="mt-4 space-y-2">
                    {simRows.map((r) => (
                      <div key={r.code} className="flex items-center justify-between rounded-xl border border-[#EEF2F6] px-3 py-2 text-[12px]">
                        <span className="font-semibold text-[#334155]">
                          {r.name} <span className="text-[#94A3B8]">({r.percentage}%)</span>
                        </span>
                        <span className="font-mono font-bold text-[#059669]">{formatIDR(r.simAmount)}</span>
                      </div>
                    ))}
                  </div>
                </section>
              </div>

              {/* Aktivitas Alokasi Terbaru */}
              <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
                <div className="mb-3 flex items-center justify-between">
                  <h3 className="text-[14px] font-bold text-[#0F172A]">Aktivitas Alokasi Terbaru</h3>
                  <button
                    type="button"
                    onClick={() => selectTab("history")}
                    className="text-[12px] font-semibold text-[#059669] hover:underline"
                  >
                    Lihat Semua Riwayat →
                  </button>
                </div>
                {data.history.length === 0 ? (
                  <p className="text-[12.5px] text-[#64748B]">Belum ada aktivitas alokasi profit yang tercatat.</p>
                ) : (
                  <div className="divide-y divide-[#F1F5F9]">
                    {data.history.slice(0, 5).map((h) => (
                      <div key={h.id} className="flex items-center justify-between gap-3 py-2 text-[12px]">
                        <div className="min-w-0">
                          <p className="truncate font-semibold text-[#0F172A]">
                            {h.category_name}{" "}
                            <span className="font-normal text-[#64748B]">· {h.entry_type} ({h.period_label})</span>
                          </p>
                          <p className="font-mono text-[11px] text-[#94A3B8]">{h.created_at}</p>
                        </div>
                        <span className={cn("shrink-0 font-mono font-bold", h.amount >= 0 ? "text-[#059669]" : "text-[#DC2626]")}>
                          {h.amount >= 0 ? "+" : ""}
                          {formatIDR(h.amount)}
                        </span>
                      </div>
                    ))}
                  </div>
                )}
              </section>
            </div>
          )}

          {/* 3. ALLOCATION RULES */}
          {tab === "rules" && (
            <section className="max-w-2xl rounded-2xl border border-[#E6ECF5] bg-white p-5">
              <div className="mb-4 flex items-center justify-between">
                <div>
                  <h3 className="text-[14.5px] font-bold text-[#0F172A]">Kebijakan &amp; Aturan Alokasi</h3>
                  <p className="text-[12px] text-[#64748B]">
                    Aturan baru membuat versi baru dan tidak mengubah transaksi yang sudah diposting.
                  </p>
                </div>
                <span className="rounded-full bg-[#EFF6FF] px-3 py-1 font-mono text-[11.5px] font-bold text-[#007AFF]">
                  Versi v{data.active_rule.version}
                </span>
              </div>

              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                <div>
                  <label className="mb-1 block text-[12px] font-semibold text-[#334155]">Frekuensi Alokasi</label>
                  <select
                    value={ruleFreq}
                    onChange={(e) => setRuleFreq(e.target.value as "DAILY" | "WEEKLY" | "MONTHLY")}
                    className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
                  >
                    <option value="DAILY">Daily (Harian)</option>
                    <option value="WEEKLY">Weekly (Mingguan)</option>
                    <option value="MONTHLY">Monthly (Bulanan)</option>
                  </select>
                </div>
                <div>
                  <label className="mb-1 block text-[12px] font-semibold text-[#334155]">Tanggal Berlaku (Effective Date)</label>
                  <input
                    type="date"
                    value={ruleEffDate}
                    onChange={(e) => setRuleEffDate(e.target.value)}
                    className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-[12px] font-semibold text-[#334155]">Minimum Profit Threshold (Rp)</label>
                  <input
                    type="text"
                    value={Number(ruleMinProfit || 0).toLocaleString("id-ID")}
                    onChange={(e) => setRuleMinProfit(e.target.value.replace(/[^\d]/g, ""))}
                    className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[13px]"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-[12px] font-semibold text-[#334155]">Minimum Cash Reserve (Rp)</label>
                  <input
                    type="text"
                    value={Number(ruleMinCash || 0).toLocaleString("id-ID")}
                    onChange={(e) => setRuleMinCash(e.target.value.replace(/[^\d]/g, ""))}
                    className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[13px]"
                  />
                </div>
              </div>

              <label className="mt-4 flex items-center gap-2.5 rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] px-3.5 py-2.5 text-[12.5px] font-medium text-[#334155]">
                <input
                  type="checkbox"
                  checked={ruleAuto}
                  onChange={(e) => setRuleAuto(e.target.checked)}
                  className="h-4 w-4 accent-[#059669]"
                />
                <span>Aktifkan Automatic Allocation berdasarkan Realized Net Profit</span>
              </label>

              {canWrite && (
                <button
                  type="button"
                  disabled={saveRuleMut.isPending}
                  onClick={() => saveRuleMut.mutate()}
                  className="mt-4 inline-flex h-10 items-center rounded-xl bg-[#059669] px-5 text-[13px] font-semibold text-white hover:bg-[#047857] disabled:opacity-50"
                >
                  {saveRuleMut.isPending ? "Menyimpan…" : `Simpan sebagai Versi v${data.active_rule.version + 1}`}
                </button>
              )}
            </section>
          )}

          {/* 4. RETAINED EARNINGS */}
          {tab === "retained" && (
            <div className="space-y-5">
              <div className="grid grid-cols-2 gap-3 lg:grid-cols-5">
                <KpiCard label="Opening Balance" value={formatIDR(data.retained_earnings_detail.opening_balance)} />
                <KpiCard label="Current Addition" value={formatIDR(data.retained_earnings_detail.current_addition)} tone="emerald" />
                <KpiCard label="Withdrawals" value={formatIDR(data.retained_earnings_detail.withdrawals)} tone="rose" />
                <KpiCard label="Adjustments" value={formatIDR(data.retained_earnings_detail.adjustments)} />
                <KpiCard label="Closing Balance" value={formatIDR(data.retained_earnings_detail.closing_balance)} tone="blue" />
              </div>

              {data.retained_earnings_detail.history.length > 0 && (
                <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
                  <h3 className="mb-3 text-[14px] font-bold text-[#0F172A]">Grafik Pertumbuhan Laba Ditahan</h3>
                  <div className="h-48 w-full">
                    <ResponsiveContainer width="100%" height="100%">
                      <BarChart
                        data={[...data.retained_earnings_detail.history]
                          .reverse()
                          .reduce<{ date: string; saldo: number }[]>((acc, item) => {
                            const prev = acc.length > 0 ? acc[acc.length - 1].saldo : 0;
                            acc.push({ date: item.allocation_date, saldo: prev + item.amount });
                            return acc;
                          }, [])}
                      >
                        <CartesianGrid strokeDasharray="3 3" stroke="#E2E8F0" />
                        <XAxis dataKey="date" tick={{ fontSize: 10.5 }} />
                        <YAxis tick={{ fontSize: 10.5 }} tickFormatter={(v) => formatIDRCompact(Number(v))} />
                        <Tooltip formatter={(v: unknown) => formatIDR(Number(v ?? 0))} />
                        <Bar dataKey="saldo" name="Saldo Laba Ditahan" fill="#007AFF" radius={[6, 6, 0, 0]} />
                      </BarChart>
                    </ResponsiveContainer>
                  </div>
                </section>
              )}

              {canWrite && (
                <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
                  <h3 className="mb-3 text-[14px] font-bold text-[#0F172A]">Catat Mutasi Laba Ditahan</h3>
                  <div className="flex flex-wrap gap-2.5">
                    <select
                      value={reType}
                      onChange={(e) => setReType(e.target.value as "WITHDRAWAL" | "ADJUSTMENT")}
                      className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px]"
                    >
                      <option value="WITHDRAWAL">Withdrawal (Penarikan)</option>
                      <option value="ADJUSTMENT">Adjustment (Penyesuaian)</option>
                    </select>
                    <input
                      type="text"
                      value={reAmount}
                      onChange={(e) => setReAmount(e.target.value.replace(/[^\d-]/g, ""))}
                      placeholder="Nominal (Rp)"
                      className="h-9 w-44 rounded-xl border border-[#CBD5E1] px-3 font-mono text-[12.5px]"
                    />
                    <input
                      type="text"
                      value={reNotes}
                      onChange={(e) => setReNotes(e.target.value)}
                      placeholder="Keterangan mutasi…"
                      className="h-9 flex-1 rounded-xl border border-[#CBD5E1] px-3 text-[12.5px]"
                    />
                    <button
                      type="button"
                      disabled={reMut.isPending}
                      onClick={() => reMut.mutate()}
                      className="h-9 rounded-xl bg-[#059669] px-4 text-[12.5px] font-semibold text-white hover:bg-[#047857] disabled:opacity-50"
                    >
                      Catat Mutasi
                    </button>
                  </div>
                </section>
              )}

              <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
                <h3 className="mb-3 text-[14px] font-bold text-[#0F172A]">Riwayat Mutasi Retained Earnings</h3>
                <table className="w-full border-collapse text-left text-[12px]">
                  <thead className="border-b border-[#EEF2F6] text-[10.5px] font-bold uppercase text-[#64748B]">
                    <tr>
                      <th className="py-2">Tanggal</th>
                      <th className="py-2">Jenis</th>
                      <th className="py-2">Catatan</th>
                      <th className="py-2 text-right">Nominal</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#F1F5F9]">
                    {data.retained_earnings_detail.history.length === 0 ? (
                      <tr>
                        <td colSpan={4} className="py-6 text-center text-[#64748B]">Belum ada mutasi Retained Earnings.</td>
                      </tr>
                    ) : (
                      data.retained_earnings_detail.history.map((h) => (
                        <tr key={h.id}>
                          <td className="py-2 font-mono text-[#64748B]">{h.created_at}</td>
                          <td className="py-2 font-semibold text-[#0F172A]">{h.entry_type}</td>
                          <td className="py-2 text-[#475569]">{h.notes || h.period_label}</td>
                          <td className={cn("py-2 text-right font-mono font-bold", h.amount >= 0 ? "text-[#059669]" : "text-[#DC2626]")}>
                            {formatIDR(h.amount)}
                          </td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </section>
            </div>
          )}

          {/* 5. PROFIT DISTRIBUTION (OWNER DIVIDEND) */}
          {tab === "distribution" && (
            <div className="space-y-5">
              {canWrite && (
                <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
                  <h3 className="mb-1 text-[14px] font-bold text-[#0F172A]">Buat Pengajuan Distribusi Owner Dividend</h3>
                  <p className="mb-3 text-[11.5px] text-[#64748B]">
                    Saldo Owner Dividend tersedia: <strong className="font-mono text-[#059669]">{formatIDR(data.owner_dividend)}</strong>. Setiap dividen wajib melalui approval sebelum dibayar.
                  </p>
                  <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-5">
                    <input
                      value={distName}
                      onChange={(e) => setDistName(e.target.value)}
                      placeholder="Nama Penerima / Pemilik"
                      className="h-9 rounded-xl border border-[#CBD5E1] px-3 text-[12.5px] sm:col-span-2"
                    />
                    <input
                      type="number"
                      min={1}
                      max={100}
                      value={distPct}
                      onChange={(e) => setDistPct(e.target.value)}
                      placeholder="% Hak"
                      className="h-9 rounded-xl border border-[#CBD5E1] px-3 font-mono text-[12.5px]"
                    />
                    <input
                      type="text"
                      value={distAmount ? Number(distAmount.replace(/[^\d]/g, "")).toLocaleString("id-ID") : ""}
                      onChange={(e) => setDistAmount(e.target.value.replace(/[^\d]/g, ""))}
                      placeholder="Nominal (Rp)"
                      className="h-9 rounded-xl border border-[#CBD5E1] px-3 font-mono text-[12.5px]"
                    />
                    <button
                      type="button"
                      disabled={createDistMut.isPending}
                      onClick={() => createDistMut.mutate()}
                      className="h-9 rounded-xl bg-[#059669] px-4 text-[12.5px] font-semibold text-white hover:bg-[#047857] disabled:opacity-50"
                    >
                      Ajukan Dividen
                    </button>
                  </div>
                </section>
              )}

              <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
                <h3 className="mb-3 text-[14px] font-bold text-[#0F172A]">Daftar Distribusi Keuntungan Pemilik</h3>
                <table className="w-full border-collapse text-left text-[12px]">
                  <thead className="border-b border-[#EEF2F6] text-[10.5px] font-bold uppercase text-[#64748B]">
                    <tr>
                      <th className="py-2">Penerima</th>
                      <th className="py-2 text-right">Kepemilikan</th>
                      <th className="py-2 text-right">Nominal</th>
                      <th className="py-2">Status</th>
                      <th className="py-2 text-right">Aksi</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#F1F5F9]">
                    {data.distributions.length === 0 ? (
                      <tr>
                        <td colSpan={5} className="py-6 text-center text-[#64748B]">Belum ada pengajuan distribusi dividen.</td>
                      </tr>
                    ) : (
                      data.distributions.map((d) => (
                        <tr key={d.id}>
                          <td className="py-2.5">
                            <p className="font-bold text-[#0F172A]">{d.recipient_name}</p>
                            <p className="text-[11px] text-[#64748B]">{d.created_at}</p>
                          </td>
                          <td className="py-2.5 text-right font-mono">{d.ownership_pct}%</td>
                          <td className="py-2.5 text-right font-mono font-bold text-[#0F172A]">{formatIDR(d.amount)}</td>
                          <td className="py-2.5">
                            <span
                              className={cn(
                                "rounded-md px-2 py-0.5 text-[10.5px] font-bold",
                                d.status === "PAID"
                                  ? "bg-[#ECFDF5] text-[#059669]"
                                  : d.status === "APPROVED"
                                    ? "bg-[#EFF6FF] text-[#007AFF]"
                                    : "bg-[#FFFBEB] text-[#B45309]",
                              )}
                            >
                              {d.status}
                            </span>
                          </td>
                          <td className="py-2.5 text-right">
                            {canWrite && d.status === "PENDING_APPROVAL" && (
                              <button
                                type="button"
                                onClick={() => approveDistMut.mutate(d.id)}
                                className="rounded-lg bg-[#007AFF] px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-[#0062CC]"
                              >
                                Approve
                              </button>
                            )}
                            {canWrite && d.status === "APPROVED" && (
                              <button
                                type="button"
                                onClick={() => payDistMut.mutate(d.id)}
                                className="rounded-lg bg-[#059669] px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-[#047857]"
                              >
                                Tandai Dibayar
                              </button>
                            )}
                          </td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </section>
            </div>
          )}

          {/* 6. PROFIT HISTORY */}
          {tab === "history" && (
            <section className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[#EEF2F6] px-5 py-3.5">
                <div className="flex flex-wrap items-center gap-2">
                  <select
                    value={histCat}
                    onChange={(e) => setHistCat(e.target.value)}
                    className="h-8 rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-[12px]"
                  >
                    <option value="ALL">Semua Kategori</option>
                    {data.categories.map((c) => (
                      <option key={c.code} value={c.code}>{c.name}</option>
                    ))}
                  </select>
                  <select
                    value={histStatus}
                    onChange={(e) => setHistStatus(e.target.value)}
                    className="h-8 rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-[12px]"
                  >
                    <option value="ALL">Semua Status</option>
                    <option value="POSTED">POSTED</option>
                    <option value="REVERSED">REVERSED</option>
                  </select>
                </div>
                <button
                  type="button"
                  onClick={exportHistoryCSV}
                  className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[#CBD5E1] bg-white px-3 text-[12px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
                >
                  <Download className="h-3.5 w-3.5" />
                  <span>Export CSV / Excel</span>
                </button>
              </div>

              <div className="overflow-x-auto">
                <table className="w-full border-collapse text-left text-[12px]">
                  <thead className="border-b border-[#EEF2F6] bg-[#F8FAFC] text-[10.5px] font-bold uppercase text-[#64748B]">
                    <tr>
                      <th className="px-4 py-2.5">Tanggal / ID</th>
                      <th className="px-3 py-2.5">Periode</th>
                      <th className="px-3 py-2.5">Kategori</th>
                      <th className="px-3 py-2.5 text-right">%</th>
                      <th className="px-3 py-2.5 text-right">Nominal</th>
                      <th className="px-3 py-2.5">Status</th>
                      <th className="px-4 py-2.5 text-right">Aksi</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#F1F5F9]">
                    {filteredHistory.length === 0 ? (
                      <tr>
                        <td colSpan={7} className="px-4 py-8 text-center text-[#64748B]">Belum ada riwayat alokasi.</td>
                      </tr>
                    ) : (
                      filteredHistory.map((h) => (
                        <tr key={h.id} className="hover:bg-[#F8FAFC]">
                          <td className="px-4 py-2.5">
                            <p className="font-mono font-semibold text-[#0F172A]">{h.allocation_date}</p>
                            <p className="font-mono text-[10px] text-[#94A3B8]">{h.id.slice(0, 8)}…</p>
                          </td>
                          <td className="px-3 py-2.5 text-[#475569]">{h.period_label}</td>
                          <td className="px-3 py-2.5 font-semibold text-[#0F172A]">
                            {h.category_name}
                            <span className="block text-[10.5px] font-normal text-[#64748B]">{h.entry_type}</span>
                          </td>
                          <td className="px-3 py-2.5 text-right font-mono">{h.percentage}%</td>
                          <td className={cn("px-3 py-2.5 text-right font-mono font-bold", h.amount >= 0 ? "text-[#059669]" : "text-[#DC2626]")}>
                            {formatIDR(h.amount)}
                          </td>
                          <td className="px-3 py-2.5">
                            <span className={cn("rounded-md px-2 py-0.5 text-[10.5px] font-bold", h.status === "POSTED" ? "bg-[#ECFDF5] text-[#059669]" : "bg-[#FEF2F2] text-[#DC2626]")}>
                              {h.status}
                            </span>
                          </td>
                          <td className="px-4 py-2.5 text-right">
                            {canWrite && h.allocation_id && h.status === "POSTED" && h.entry_type === "ALLOCATION" && (
                              <button
                                type="button"
                                onClick={() => reverseAllocMut.mutate(h.allocation_id)}
                                className="inline-flex items-center gap-1 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-2 py-1 text-[11px] font-semibold text-[#B91C1C] hover:bg-[#FEE2E2]"
                              >
                                <RotateCcw className="h-3 w-3" /> Reverse
                              </button>
                            )}
                          </td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </div>
            </section>
          )}

          {/* 7. PROFIT FORECAST */}
          {tab === "forecast" && (
            <div className="space-y-5">
              <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
                {data.forecasts.map((f) => (
                  <section key={f.key} className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
                    <div className="flex items-center justify-between">
                      <h3 className="text-[14px] font-bold text-[#0F172A]">{f.label}</h3>
                      <BarChart3 className="h-4 w-4 text-[#059669]" />
                    </div>
                    <p className="mt-2 font-mono text-[20px] font-extrabold text-[#059669]">
                      {formatIDR(f.net_profit_forecast)}
                    </p>
                    <p className="text-[11px] text-[#64748B]">Proyeksi Net Profit Bulanan</p>
                    <dl className="mt-4 space-y-1.5 border-t border-[#F1F5F9] pt-3 text-[12px]">
                      {(f.by_category && f.by_category.length > 0
                        ? f.by_category
                        : [
                            { code: "REINVESTMENT", name: "Reinvestment", percentage: 0, amount: f.reinvestment_forecast },
                            { code: "RETAINED_EARNINGS", name: "Retained Earnings", percentage: 0, amount: f.retained_earnings_forecast },
                            { code: "OWNER_DIVIDEND", name: "Owner Dividend", percentage: 0, amount: f.owner_dividend_forecast },
                            { code: "RESERVE_FUND", name: "Reserve Fund", percentage: 0, amount: f.reserve_fund_forecast },
                            { code: "MARKETING_GROWTH", name: "Marketing & Growth", percentage: 0, amount: f.marketing_growth_forecast },
                          ]
                      ).map((cat) => (
                        <div key={cat.code} className="flex justify-between gap-2">
                          <dt className="truncate text-[#64748B]">
                            {cat.name}
                            {cat.percentage > 0 ? ` (${cat.percentage}%)` : ""}
                          </dt>
                          <dd className="shrink-0 font-mono font-bold text-[#0F172A]">{formatIDR(cat.amount)}</dd>
                        </div>
                      ))}
                    </dl>
                  </section>
                ))}
              </div>
            </div>
          )}
        </>
      )}
    </div>
  );
}

function KpiCard({
  label,
  value,
  tone,
}: {
  label: string;
  value: string;
  tone?: "emerald" | "blue" | "amber" | "rose";
}) {
  return (
    <div className="rounded-2xl border border-[#E6ECF5] bg-white px-4 py-3.5 shadow-2xs">
      <p className="text-[11px] font-semibold text-[#64748B]">{label}</p>
      <p
        className={cn(
          "mt-1 font-mono text-[16px] font-extrabold tabular-nums",
          tone === "emerald"
            ? "text-[#059669]"
            : tone === "blue"
              ? "text-[#007AFF]"
              : tone === "amber"
                ? "text-[#D97706]"
                : tone === "rose"
                  ? "text-[#DC2626]"
                  : "text-[#0F172A]",
        )}
      >
        {value}
      </p>
    </div>
  );
}
