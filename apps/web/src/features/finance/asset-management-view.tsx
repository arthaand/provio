"use client";

import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowLeftRight,
  Building2,
  Calculator,
  Download,
  FileBarChart2,
  FileText,
  Landmark,
  Layers,
  LayoutDashboard,
  Plus,
  RefreshCw,
  Search,
  Sparkles,
  Trash2,
  Wallet,
  Wrench,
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

type AssetTab =
  | "overview"
  | "current"
  | "fixed"
  | "intangible"
  | "register"
  | "depreciation"
  | "maintenance"
  | "transfers"
  | "disposal"
  | "reports";

type AssetItem = {
  id: string;
  asset_code: string;
  asset_class: "CURRENT" | "FIXED" | "INTANGIBLE";
  category: string;
  name: string;
  description: string;
  acquisition_date: string;
  purchase_cost: number;
  acquisition_cost: number;
  useful_life_months: number;
  residual_value: number;
  depreciation_method: string;
  depreciation_start_date: string;
  accumulated_depreciation: number;
  net_book_value: number;
  fair_value?: number | null;
  monthly_depreciation: number;
  annual_depreciation: number;
  location: string;
  department: string;
  responsible_person: string;
  condition: string;
  status: string;
  warranty_expires_at: string;
  expiration_date: string;
  license_info: string;
  ownership_info: string;
  total_maintenance_cost: number;
  next_maintenance_date: string;
  created_at: string;
};

type AssetOverviewResponse = {
  kpis: {
    total_assets_count: number;
    total_current_assets: number;
    total_fixed_assets: number;
    total_intangible_assets: number;
    total_asset_value: number;
    accumulated_depreciation: number;
    net_book_value: number;
    asset_growth_pct: number;
    active_count: number;
    inactive_count: number;
    maintenance_count: number;
    disposed_count: number;
    expiring_soon_count: number;
    needs_maintenance_count: number;
  };
  synced_current_assets: {
    cash_and_bank_balance: number;
    inventory_on_hand_value: number;
    inventory_in_transit_value: number;
    marketplace_receivables: number;
    total_synced_value: number;
    synced_at: string;
  };
  assets: AssetItem[];
  depreciation_logs: Array<{
    id: string;
    asset_id: string;
    asset_code: string;
    asset_name: string;
    period_ym: string;
    depreciation_amount: number;
    accumulated_after: number;
    nbv_after: number;
    method: string;
    journal_ref: string;
    created_at: string;
  }>;
  maintenances: Array<{
    id: string;
    asset_id: string;
    asset_code: string;
    asset_name: string;
    maintenance_type: string;
    maintenance_date: string;
    next_maintenance_date: string;
    cost: number;
    provider: string;
    notes: string;
  }>;
  transfers: Array<{
    id: string;
    asset_id: string;
    asset_code: string;
    asset_name: string;
    previous_location: string;
    new_location: string;
    previous_department: string;
    new_department: string;
    previous_pic: string;
    new_pic: string;
    transfer_date: string;
    reason: string;
    approved_by: string;
  }>;
  disposals: Array<{
    id: string;
    asset_id: string;
    asset_code: string;
    asset_name: string;
    disposal_type: string;
    disposal_date: string;
    original_cost: number;
    accumulated_depreciation: number;
    net_book_value: number;
    disposal_value: number;
    gain_loss: number;
    approval_status: string;
    approved_by: string;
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
  allocation_by_location: Array<{ label: string; value: number; count: number }>;
  allocation_by_department: Array<{ label: string; value: number; count: number }>;
  depreciation_trend: Array<{ period: string; value: number }>;
  growth_trend: Array<{ period: string; value: number }>;
  cache_hit?: boolean;
  cached_at?: string;
};

const TABS: Array<{ key: AssetTab; label: string; icon: typeof LayoutDashboard }> = [
  { key: "overview", label: "Asset Overview", icon: LayoutDashboard },
  { key: "current", label: "Current Assets", icon: Wallet },
  { key: "fixed", label: "Fixed Assets", icon: Building2 },
  { key: "intangible", label: "Intangible Assets", icon: Sparkles },
  { key: "register", label: "Asset Register", icon: Layers },
  { key: "depreciation", label: "Depreciation", icon: Calculator },
  { key: "maintenance", label: "Maintenance", icon: Wrench },
  { key: "transfers", label: "Transfers", icon: ArrowLeftRight },
  { key: "disposal", label: "Disposal", icon: Trash2 },
  { key: "reports", label: "Reports & Ledger", icon: FileBarChart2 },
];

const CATEGORIES_BY_CLASS: Record<"CURRENT" | "FIXED" | "INTANGIBLE", string[]> = {
  CURRENT: [
    "Cash on Hand",
    "Bank Balance",
    "Petty Cash",
    "Cash Equivalents",
    "Customer Receivables",
    "Payment Gateway Receivables",
    "Prepaid Expenses",
    "Tax Receivables",
    "Short-term Deposits",
    "Other Current Assets",
  ],
  FIXED: [
    "Land",
    "Building",
    "Vehicles",
    "Machinery & Equipment",
    "Office Equipment",
    "Computer & IT Equipment",
    "Furniture & Fixtures",
    "Warehouse Equipment",
    "Other Fixed Assets",
  ],
  INTANGIBLE: [
    "Software & Applications",
    "Software Licenses",
    "Patents",
    "Trademarks",
    "Copyrights",
    "Domain Names",
    "Other Intangible Assets",
  ],
};

const PIE_COLORS = ["#2563EB", "#0EA5E9", "#6366F1", "#10B981", "#F59E0B", "#64748B"];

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
    ACTIVE: "bg-emerald-50 text-emerald-700 border-emerald-200",
    INACTIVE: "bg-slate-100 text-slate-600 border-slate-200",
    MAINTENANCE: "bg-amber-50 text-amber-700 border-amber-200",
    DISPOSED: "bg-rose-50 text-rose-700 border-rose-200",
  };
  return (
    <span className={`inline-flex items-center rounded-full border px-2 py-0.5 text-[11px] font-medium ${map[status] ?? "bg-slate-100 text-slate-600 border-slate-200"}`}>
      {status}
    </span>
  );
}

export function AssetManagementView() {
  const qc = useQueryClient();
  const { selectedStoreScope } = useSellerStores();
  const [activeTab, setActiveTab] = useState<AssetTab>("overview");
  const [notice, setNotice] = useState<string | null>(null);

  // Register filters
  const [search, setSearch] = useState("");
  const [filterClass, setFilterClass] = useState("ALL");
  const [filterStatus, setFilterStatus] = useState("ALL");
  const [page, setPage] = useState(1);
  const pageSize = 15;

  // Add/Edit Asset Modal
  const [showAssetModal, setShowAssetModal] = useState(false);
  const [editingAsset, setEditingAsset] = useState<AssetItem | null>(null);
  const [formClass, setFormClass] = useState<"CURRENT" | "FIXED" | "INTANGIBLE">("FIXED");
  const [formCategory, setFormCategory] = useState("Computer & IT Equipment");
  const [formCode, setFormCode] = useState("");
  const [formName, setFormName] = useState("");
  const [formDesc, setFormDesc] = useState("");
  const [formAcqDate, setFormAcqDate] = useState(() => new Date().toISOString().slice(0, 10));
  const [formCost, setFormCost] = useState("");
  const [formLifeMonths, setFormLifeMonths] = useState("60");
  const [formResidual, setFormResidual] = useState("0");
  const [formMethod, setFormMethod] = useState("STRAIGHT_LINE");
  const [formLocation, setFormLocation] = useState("");
  const [formDepartment, setFormDepartment] = useState("");
  const [formPIC, setFormPIC] = useState("");
  const [formCondition, setFormCondition] = useState("GOOD");
  const [formExpiration, setFormExpiration] = useState("");
  const [formLicense, setFormLicense] = useState("");

  // Depreciation form
  const [deprPeriod, setDeprPeriod] = useState(() => new Date().toISOString().slice(0, 7));

  // Maintenance form
  const [maintAssetId, setMaintAssetId] = useState("");
  const [maintType, setMaintType] = useState("PREVENTIVE");
  const [maintDate, setMaintDate] = useState(() => new Date().toISOString().slice(0, 10));
  const [maintNextDate, setMaintNextDate] = useState("");
  const [maintCost, setMaintCost] = useState("");
  const [maintProvider, setMaintProvider] = useState("");
  const [maintNotes, setMaintNotes] = useState("");

  // Transfer form
  const [trAssetId, setTrAssetId] = useState("");
  const [trLocation, setTrLocation] = useState("");
  const [trDept, setTrDept] = useState("");
  const [trPIC, setTrPIC] = useState("");
  const [trDate, setTrDate] = useState(() => new Date().toISOString().slice(0, 10));
  const [trReason, setTrReason] = useState("");

  // Disposal form
  const [dispAssetId, setDispAssetId] = useState("");
  const [dispType, setDispType] = useState("SALE");
  const [dispDate, setDispDate] = useState(() => new Date().toISOString().slice(0, 10));
  const [dispValue, setDispValue] = useState("0");
  const [dispNotes, setDispNotes] = useState("");

  useEffect(() => {
    const t = new URLSearchParams(window.location.search).get("tab") as AssetTab | null;
    if (t && TABS.some((x) => x.key === t)) {
      setActiveTab(t);
    }
  }, []);

  const selectTab = (tab: AssetTab) => {
    setActiveTab(tab);
    const url = new URL(window.location.href);
    url.searchParams.set("tab", tab);
    window.history.replaceState({}, "", url.toString());
  };

  const [forceRefreshTick, setForceRefreshTick] = useState(0);
  const { data, isLoading, isFetching, error } = useQuery({
    queryKey: ["finance-assets-overview", selectedStoreScope, forceRefreshTick],
    queryFn: () =>
      api<AssetOverviewResponse>("/finance/assets/overview", {
        query: forceRefreshTick > 0 ? { refresh: "1" } : undefined,
      }),
    staleTime: 60_000,
  });

  const invalidate = () => qc.invalidateQueries({ queryKey: ["finance-assets-overview"] });

  const openCreateModal = (cls: "CURRENT" | "FIXED" | "INTANGIBLE") => {
    setEditingAsset(null);
    setFormClass(cls);
    setFormCategory(CATEGORIES_BY_CLASS[cls][0]);
    setFormCode("");
    setFormName("");
    setFormDesc("");
    setFormAcqDate(new Date().toISOString().slice(0, 10));
    setFormCost("");
    setFormLifeMonths(cls === "CURRENT" ? "0" : "60");
    setFormResidual("0");
    setFormMethod(cls === "CURRENT" ? "NONE" : "STRAIGHT_LINE");
    setFormLocation("");
    setFormDepartment("");
    setFormPIC("");
    setFormCondition("GOOD");
    setFormExpiration("");
    setFormLicense("");
    setShowAssetModal(true);
  };

  const openEditModal = (a: AssetItem) => {
    setEditingAsset(a);
    setFormClass(a.asset_class);
    setFormCategory(a.category);
    setFormCode(a.asset_code);
    setFormName(a.name);
    setFormDesc(a.description);
    setFormAcqDate(a.acquisition_date);
    setFormCost(String(a.acquisition_cost));
    setFormLifeMonths(String(a.useful_life_months));
    setFormResidual(String(a.residual_value));
    setFormMethod(a.depreciation_method);
    setFormLocation(a.location);
    setFormDepartment(a.department);
    setFormPIC(a.responsible_person);
    setFormCondition(a.condition);
    setFormExpiration(a.expiration_date);
    setFormLicense(a.license_info);
    setShowAssetModal(true);
  };

  const saveAssetMut = useMutation({
    mutationFn: async () => {
      const payload = {
        asset_code: formCode.trim(),
        asset_class: formClass,
        category: formCategory,
        name: formName.trim(),
        description: formDesc.trim(),
        acquisition_date: formAcqDate,
        purchase_cost: Number(formCost) || 0,
        acquisition_cost: Number(formCost) || 0,
        useful_life_months: Number(formLifeMonths) || 0,
        residual_value: Number(formResidual) || 0,
        depreciation_method: formMethod,
        location: formLocation.trim(),
        department: formDepartment.trim(),
        responsible_person: formPIC.trim(),
        condition: formCondition,
        status: editingAsset ? editingAsset.status : "ACTIVE",
        expiration_date: formExpiration,
        license_info: formLicense.trim(),
      };
      if (editingAsset) {
        return api(`/finance/assets/${editingAsset.id}`, { method: "PUT", body: JSON.stringify(payload) });
      }
      return api("/finance/assets", { method: "POST", body: JSON.stringify(payload) });
    },
    onSuccess: () => {
      setShowAssetModal(false);
      setNotice(editingAsset ? "Aset berhasil diperbarui." : "Aset baru berhasil dicatat beserta jurnal perolehan.");
      invalidate();
    },
    onError: (e: Error) => setNotice(`Gagal menyimpan aset: ${e.message}`),
  });

  const deprMut = useMutation({
    mutationFn: () =>
      api<{ processed_count: number; total_depreciation: number }>("/finance/assets/depreciate", {
        method: "POST",
        body: JSON.stringify({ period_ym: deprPeriod }),
      }),
    onSuccess: (res) => {
      setNotice(
        res.processed_count > 0
          ? `Penyusutan periode ${deprPeriod} diposting untuk ${res.processed_count} aset (Total ${formatIDR(res.total_depreciation)}).`
          : `Tidak ada aset baru yang perlu disusutkan untuk periode ${deprPeriod} (sudah diposting atau nilai residu tercapai).`,
      );
      invalidate();
    },
    onError: (e: Error) => setNotice(`Gagal menjalankan penyusutan: ${e.message}`),
  });

  const maintMut = useMutation({
    mutationFn: () =>
      api(`/finance/assets/${maintAssetId}/maintenance`, {
        method: "POST",
        body: JSON.stringify({
          maintenance_type: maintType,
          maintenance_date: maintDate,
          next_maintenance_date: maintNextDate,
          cost: Number(maintCost) || 0,
          provider: maintProvider.trim(),
          notes: maintNotes.trim(),
        }),
      }),
    onSuccess: () => {
      setMaintCost("");
      setMaintProvider("");
      setMaintNotes("");
      setNotice("Riwayat pemeliharaan aset berhasil dicatat.");
      invalidate();
    },
    onError: (e: Error) => setNotice(`Gagal mencatat pemeliharaan: ${e.message}`),
  });

  const transferMut = useMutation({
    mutationFn: () =>
      api(`/finance/assets/${trAssetId}/transfer`, {
        method: "POST",
        body: JSON.stringify({
          new_location: trLocation.trim(),
          new_department: trDept.trim(),
          new_pic: trPIC.trim(),
          transfer_date: trDate,
          reason: trReason.trim(),
        }),
      }),
    onSuccess: () => {
      setTrLocation("");
      setTrDept("");
      setTrPIC("");
      setTrReason("");
      setNotice("Perpindahan aset berhasil dicatat.");
      invalidate();
    },
    onError: (e: Error) => setNotice(`Gagal memindahkan aset: ${e.message}`),
  });

  const disposeMut = useMutation({
    mutationFn: () =>
      api(`/finance/assets/${dispAssetId}/dispose`, {
        method: "POST",
        body: JSON.stringify({
          disposal_type: dispType,
          disposal_date: dispDate,
          disposal_value: Number(dispValue) || 0,
          notes: dispNotes.trim(),
        }),
      }),
    onSuccess: () => {
      setDispAssetId("");
      setDispValue("0");
      setDispNotes("");
      setNotice("Pelepasan aset & jurnal laba/rugi pelepasan berhasil diposting.");
      invalidate();
    },
    onError: (e: Error) => setNotice(`Gagal melepas aset: ${e.message}`),
  });

  const assets = data?.assets ?? [];
  const activeAssets = useMemo(() => assets.filter((a) => a.status !== "DISPOSED"), [assets]);
  const currentAssets = useMemo(() => assets.filter((a) => a.asset_class === "CURRENT"), [assets]);
  const fixedAssets = useMemo(() => assets.filter((a) => a.asset_class === "FIXED"), [assets]);
  const intangibleAssets = useMemo(() => assets.filter((a) => a.asset_class === "INTANGIBLE"), [assets]);

  const filteredRegister = useMemo(() => {
    const q = search.trim().toLowerCase();
    return assets.filter((a) => {
      if (filterClass !== "ALL" && a.asset_class !== filterClass) return false;
      if (filterStatus !== "ALL" && a.status !== filterStatus) return false;
      if (q && !`${a.asset_code} ${a.name} ${a.category} ${a.location} ${a.responsible_person}`.toLowerCase().includes(q)) {
        return false;
      }
      return true;
    });
  }, [assets, search, filterClass, filterStatus]);

  const pagedRegister = filteredRegister.slice((page - 1) * pageSize, page * pageSize);
  const totalPages = Math.max(1, Math.ceil(filteredRegister.length / pageSize));

  const selectedDisposeAsset = activeAssets.find((a) => a.id === dispAssetId);
  const previewGainLoss = selectedDisposeAsset ? (Number(dispValue) || 0) - selectedDisposeAsset.net_book_value : 0;

  const k = data?.kpis;
  const synced = data?.synced_current_assets;

  return (
    <div className="space-y-5 pb-10">
      <EnterprisePageHeader
        title="Asset Management"
        description="Kelola aset lancar, aset tetap, aset tidak berwujud, penyusutan otomatis, pemeliharaan, transfer, pelepasan, dan jurnal akuntansi."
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
              onClick={() => openCreateModal("FIXED")}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[#2563EB] px-3.5 py-2 text-[12px] font-semibold text-white shadow-xs hover:bg-[#1D4ED8]"
            >
              <Plus className="h-3.5 w-3.5" />
              Tambah Aset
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
          Memuat data Asset Management...
        </div>
      ) : error ? (
        <div className="rounded-2xl border border-rose-200 bg-rose-50 p-5 text-[13px] text-rose-700">
          Gagal memuat data Asset Management: {(error as Error).message}
        </div>
      ) : null}

      {/* TAB 1: ASSET OVERVIEW */}
      {!isLoading && activeTab === "overview" && k && (
        <div className="space-y-5">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
            {[
              { label: "Total Asset Value (Gross)", value: formatIDR(k.total_asset_value), sub: `${k.total_assets_count} aset tercatat + synced` },
              { label: "Net Book Value (NBV)", value: formatIDR(k.net_book_value), sub: `Growth ${k.asset_growth_pct >= 0 ? "+" : ""}${k.asset_growth_pct}% MoM`, highlight: true },
              { label: "Total Current Assets", value: formatIDR(k.total_current_assets), sub: "Kas, Bank, Piutang, Persediaan" },
              { label: "Total Fixed Assets", value: formatIDR(k.total_fixed_assets), sub: "Nilai buku aset tetap" },
              { label: "Total Intangible Assets", value: formatIDR(k.total_intangible_assets), sub: "Software, Lisensi, Merek" },
              { label: "Accumulated Depreciation", value: formatIDR(k.accumulated_depreciation), sub: "Akumulasi penyusutan & amortisasi" },
              { label: "Aset Aktif / Maintenance", value: `${k.active_count} / ${k.maintenance_count}`, sub: `Tidak aktif: ${k.inactive_count} · Dilepas: ${k.disposed_count}` },
              { label: "Perlu Perhatian", value: `${k.expiring_soon_count + k.needs_maintenance_count} aset`, sub: `Expiring: ${k.expiring_soon_count} · Maintenance: ${k.needs_maintenance_count}` },
            ].map((card) => (
              <div
                key={card.label}
                className={`rounded-2xl border p-4 shadow-2xs ${
                  card.highlight ? "border-blue-200 bg-blue-50/50" : "border-[#E6ECF5] bg-white"
                }`}
              >
                <p className="text-[11.5px] font-medium text-[#64748B]">{card.label}</p>
                <p className={`mt-1 text-[20px] font-bold tracking-tight ${card.highlight ? "text-[#1D4ED8]" : "text-[#0F172A]"}`}>
                  {card.value}
                </p>
                <p className="mt-1 text-[11px] text-[#64748B]">{card.sub}</p>
              </div>
            ))}
          </div>

          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            {/* Asset Composition */}
            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Asset Composition</h3>
              <p className="text-[11.5px] text-[#64748B]">Distribusi nilai buku berdasarkan kelas aset</p>
              <div className="mt-4 h-[230px]">
                <ResponsiveContainer width="100%" height="100%">
                  <PieChart>
                    <Pie data={data?.composition ?? []} dataKey="value" nameKey="label" cx="50%" cy="50%" outerRadius={80} label={(e) => e.label}>
                      {(data?.composition ?? []).map((_, idx) => (
                        <Cell key={idx} fill={PIE_COLORS[idx % PIE_COLORS.length]} />
                      ))}
                    </Pie>
                    <Tooltip formatter={(v: number) => formatIDR(v)} />
                  </PieChart>
                </ResponsiveContainer>
              </div>
            </div>

            {/* Asset Growth Trend */}
            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Asset Growth (6 Bulan)</h3>
              <p className="text-[11.5px] text-[#64748B]">Pertumbuhan nilai perolehan aset bulanan</p>
              <div className="mt-4 h-[230px]">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={data?.growth_trend ?? []}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#E2E8F0" />
                    <XAxis dataKey="period" tick={{ fontSize: 11 }} />
                    <YAxis tickFormatter={(v) => formatIDRCompact(v)} tick={{ fontSize: 11 }} />
                    <Tooltip formatter={(v: number) => formatIDR(v)} />
                    <Bar dataKey="value" fill="#2563EB" radius={[6, 6, 0, 0]} />
                  </BarChart>
                </ResponsiveContainer>
              </div>
            </div>

            {/* Asset Depreciation Trend */}
            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Asset Depreciation Trend</h3>
              <p className="text-[11.5px] text-[#64748B]">Beban penyusutan & amortisasi bulanan yang diposting</p>
              <div className="mt-4 h-[220px]">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={data?.depreciation_trend ?? []}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#E2E8F0" />
                    <XAxis dataKey="period" tick={{ fontSize: 11 }} />
                    <YAxis tickFormatter={(v) => formatIDRCompact(v)} tick={{ fontSize: 11 }} />
                    <Tooltip formatter={(v: number) => formatIDR(v)} />
                    <Bar dataKey="value" fill="#0EA5E9" radius={[6, 6, 0, 0]} />
                  </BarChart>
                </ResponsiveContainer>
              </div>
            </div>

            {/* Asset Allocation by Location */}
            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Asset Allocation by Location</h3>
              <p className="text-[11.5px] text-[#64748B]">Distribusi nilai buku aset berdasarkan lokasi operasional</p>
              <div className="mt-4 space-y-2.5">
                {(data?.allocation_by_location ?? []).length === 0 ? (
                  <p className="text-[12px] text-[#64748B]">Belum ada aset yang dialokasikan ke lokasi.</p>
                ) : (
                  (data?.allocation_by_location ?? []).slice(0, 6).map((loc) => (
                    <div key={loc.label} className="flex items-center justify-between rounded-xl border border-[#F1F5F9] bg-[#F8FAFC] px-3 py-2 text-[12.5px]">
                      <span className="font-medium text-[#0F172A]">{loc.label} <span className="text-[#64748B]">({loc.count})</span></span>
                      <span className="font-semibold text-[#2563EB]">{formatIDR(loc.value)}</span>
                    </div>
                  ))
                )}
              </div>
            </div>
          </div>
        </div>
      )}

      {/* TAB 2: CURRENT ASSETS */}
      {!isLoading && activeTab === "current" && synced && (
        <div className="space-y-5">
          <div className="rounded-2xl border border-blue-200 bg-blue-50/40 p-5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h3 className="text-[14px] font-semibold text-[#0F172A]">Tersinkronisasi Otomatis dari Modul Sumber (Anti Double-Counting)</h3>
                <p className="text-[12px] text-[#475569]">Persediaan disinkronkan dari Inventory Management dan Piutang Marketplace dari Escrow Finance.</p>
              </div>
              <span className="rounded-full bg-white px-3 py-1 text-[11px] font-medium text-[#2563EB] border border-blue-200">
                Total Synced: {formatIDR(synced.total_synced_value)}
              </span>
            </div>
            <div className="mt-4 grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-4">
              <div className="rounded-xl border border-[#E6ECF5] bg-white p-4">
                <p className="text-[11.5px] text-[#64748B]">Cash, Bank &amp; Marketplace Wallet</p>
                <p className="mt-1 text-[18px] font-bold text-emerald-700">{formatIDR(synced.cash_and_bank_balance)}</p>
                <p className="mt-0.5 text-[11px] text-[#64748B]">Sumber: Cash Flow Accounts &amp; Wallet Toko</p>
              </div>
              <div className="rounded-xl border border-[#E6ECF5] bg-white p-4">
                <p className="text-[11.5px] text-[#64748B]">Merchandise Inventory (On-Hand)</p>
                <p className="mt-1 text-[18px] font-bold text-[#0F172A]">{formatIDR(synced.inventory_on_hand_value)}</p>
                <p className="mt-0.5 text-[11px] text-[#64748B]">Sumber: Sentrix Inventory Balances × HPP</p>
              </div>
              <div className="rounded-xl border border-[#E6ECF5] bg-white p-4">
                <p className="text-[11.5px] text-[#64748B]">Inventory in Transit (Incoming PO)</p>
                <p className="mt-1 text-[18px] font-bold text-[#0F172A]">{formatIDR(synced.inventory_in_transit_value)}</p>
                <p className="mt-0.5 text-[11px] text-[#64748B]">Sumber: Incoming Stock × HPP</p>
              </div>
              <div className="rounded-xl border border-[#E6ECF5] bg-white p-4">
                <p className="text-[11.5px] text-[#64748B]">Marketplace Receivables (Pending Escrow)</p>
                <p className="mt-1 text-[18px] font-bold text-[#0F172A]">{formatIDR(synced.marketplace_receivables)}</p>
                <p className="mt-0.5 text-[11px] text-[#64748B]">Sumber: Finance Escrow & Settlements</p>
              </div>
            </div>
          </div>

          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
            <div className="mb-4 flex items-center justify-between">
              <div>
                <h3 className="text-[14px] font-semibold text-[#0F172A]">Kas, Bank, Piutang & Aset Lancar Lainnya</h3>
                <p className="text-[12px] text-[#64748B]">Catat saldo Cash on Hand, Bank Balance, Petty Cash, Prepaid Expenses, dan Deposit.</p>
              </div>
              <button
                type="button"
                onClick={() => openCreateModal("CURRENT")}
                className="inline-flex items-center gap-1.5 rounded-xl bg-[#2563EB] px-3 py-1.5 text-[12px] font-semibold text-white hover:bg-[#1D4ED8]"
              >
                <Plus className="h-3.5 w-3.5" /> Tambah Current Asset
              </button>
            </div>
            <AssetTable items={currentAssets} onEdit={openEditModal} emptyText="Belum ada aset lancar manual. Klik Tambah Current Asset untuk mencatat Kas/Bank/Prepaid." />
          </div>
        </div>
      )}

      {/* TAB 3: FIXED ASSETS */}
      {!isLoading && activeTab === "fixed" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 flex items-center justify-between">
            <div>
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Fixed Assets (Aset Tetap)</h3>
              <p className="text-[12px] text-[#64748B]">Tanah, Bangunan, Kendaraan, Mesin, Peralatan Kantor, IT, Furniture, dan Peralatan Gudang.</p>
            </div>
            <button
              type="button"
              onClick={() => openCreateModal("FIXED")}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[#2563EB] px-3 py-1.5 text-[12px] font-semibold text-white hover:bg-[#1D4ED8]"
            >
              <Plus className="h-3.5 w-3.5" /> Tambah Fixed Asset
            </button>
          </div>
          <AssetTable items={fixedAssets} onEdit={openEditModal} emptyText="Belum ada aset tetap tercatat." />
        </div>
      )}

      {/* TAB 4: INTANGIBLE ASSETS */}
      {!isLoading && activeTab === "intangible" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 flex items-center justify-between">
            <div>
              <h3 className="text-[14px] font-semibold text-[#0F172A]">Intangible Assets (Aset Tidak Berwujud)</h3>
              <p className="text-[12px] text-[#64748B]">Software, Lisensi, Paten, Merek Dagang, Hak Cipta, dan Nama Domain beserta jadwal amortisasi.</p>
            </div>
            <button
              type="button"
              onClick={() => openCreateModal("INTANGIBLE")}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[#2563EB] px-3 py-1.5 text-[12px] font-semibold text-white hover:bg-[#1D4ED8]"
            >
              <Plus className="h-3.5 w-3.5" /> Tambah Intangible Asset
            </button>
          </div>
          <AssetTable items={intangibleAssets} onEdit={openEditModal} emptyText="Belum ada aset tidak berwujud tercatat." />
        </div>
      )}

      {/* TAB 5: ASSET REGISTER */}
      {!isLoading && activeTab === "register" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex flex-wrap items-center gap-2">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3 top-2.5 h-3.5 w-3.5 text-[#94A3B8]" />
                <input
                  value={search}
                  onChange={(e) => { setSearch(e.target.value); setPage(1); }}
                  placeholder="Cari kode, nama, lokasi, PIC..."
                  className="rounded-xl border border-[#E2E8F0] pl-8 pr-3 py-1.5 text-[12.5px] focus:border-[#2563EB] focus:outline-none"
                />
              </div>
              <select
                value={filterClass}
                onChange={(e) => { setFilterClass(e.target.value); setPage(1); }}
                className="rounded-xl border border-[#E2E8F0] px-3 py-1.5 text-[12.5px]"
              >
                <option value="ALL">Semua Kelas</option>
                <option value="CURRENT">Current Assets</option>
                <option value="FIXED">Fixed Assets</option>
                <option value="INTANGIBLE">Intangible Assets</option>
              </select>
              <select
                value={filterStatus}
                onChange={(e) => { setFilterStatus(e.target.value); setPage(1); }}
                className="rounded-xl border border-[#E2E8F0] px-3 py-1.5 text-[12.5px]"
              >
                <option value="ALL">Semua Status</option>
                <option value="ACTIVE">ACTIVE</option>
                <option value="INACTIVE">INACTIVE</option>
                <option value="MAINTENANCE">MAINTENANCE</option>
                <option value="DISPOSED">DISPOSED</option>
              </select>
            </div>
            <button
              type="button"
              onClick={() =>
                exportCSV(
                  `asset-register-${new Date().toISOString().slice(0, 10)}.csv`,
                  ["Asset Code", "Class", "Category", "Name", "Acquisition Date", "Acquisition Cost", "Accumulated Depreciation", "Net Book Value", "Location", "Department", "PIC", "Condition", "Status"],
                  filteredRegister.map((a) => [a.asset_code, a.asset_class, a.category, a.name, a.acquisition_date, a.acquisition_cost, a.accumulated_depreciation, a.net_book_value, a.location, a.department, a.responsible_person, a.condition, a.status]),
                )
              }
              className="inline-flex items-center gap-1.5 rounded-xl border border-[#E2E8F0] bg-white px-3 py-1.5 text-[12px] font-medium text-[#334155] hover:bg-[#F8FAFC]"
            >
              <Download className="h-3.5 w-3.5" /> Export Excel (CSV)
            </button>
          </div>
          <AssetTable items={pagedRegister} onEdit={openEditModal} emptyText="Tidak ada aset yang cocok dengan filter." />
          <div className="flex items-center justify-between text-[12px] text-[#64748B]">
            <span>Menampilkan {pagedRegister.length} dari {filteredRegister.length} aset</span>
            <div className="flex items-center gap-2">
              <button type="button" disabled={page <= 1} onClick={() => setPage((p) => p - 1)} className="rounded-lg border px-2.5 py-1 disabled:opacity-40">Prev</button>
              <span>Hal {page} / {totalPages}</span>
              <button type="button" disabled={page >= totalPages} onClick={() => setPage((p) => p + 1)} className="rounded-lg border px-2.5 py-1 disabled:opacity-40">Next</button>
            </div>
          </div>
        </div>
      )}

      {/* TAB 6: DEPRECIATION */}
      {!isLoading && activeTab === "depreciation" && (
        <div className="space-y-5">
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
            <div className="flex flex-wrap items-end justify-between gap-4">
              <div>
                <h3 className="text-[14px] font-semibold text-[#0F172A]">Jalankan Penyusutan & Amortisasi Bulanan</h3>
                <p className="text-[12px] text-[#64748B]">Otomatis menghitung Straight Line, Declining Balance, atau Double Declining serta memposting jurnal double-entry (idempotent per periode).</p>
              </div>
              <div className="flex items-center gap-2">
                <input
                  type="month"
                  value={deprPeriod}
                  onChange={(e) => setDeprPeriod(e.target.value)}
                  className="rounded-xl border border-[#E2E8F0] px-3 py-1.5 text-[12.5px]"
                />
                <button
                  type="button"
                  disabled={deprMut.isPending}
                  onClick={() => deprMut.mutate()}
                  className="rounded-xl bg-[#2563EB] px-4 py-2 text-[12px] font-semibold text-white hover:bg-[#1D4ED8] disabled:opacity-50"
                >
                  {deprMut.isPending ? "Memproses..." : "Post Penyusutan"}
                </button>
              </div>
            </div>
          </div>

          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
            <h3 className="mb-3 text-[14px] font-semibold text-[#0F172A]">Riwayat Jurnal Penyusutan & Amortisasi</h3>
            <div className="overflow-x-auto">
              <table className="w-full text-left text-[12.5px]">
                <thead className="border-b border-[#E6ECF5] text-[11px] uppercase text-[#64748B]">
                  <tr>
                    <th className="py-2 pr-3">Periode</th>
                    <th className="py-2 pr-3">Aset</th>
                    <th className="py-2 pr-3">Metode</th>
                    <th className="py-2 pr-3 text-right">Beban Penyusutan</th>
                    <th className="py-2 pr-3 text-right">Akumulasi Setelah</th>
                    <th className="py-2 pr-3 text-right">NBV Setelah</th>
                    <th className="py-2">Ref Jurnal</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#F1F5F9]">
                  {(data?.depreciation_logs ?? []).length === 0 ? (
                    <tr><td colSpan={7} className="py-6 text-center text-[#64748B]">Belum ada penyusutan yang diposting.</td></tr>
                  ) : (
                    (data?.depreciation_logs ?? []).map((d) => (
                      <tr key={d.id}>
                        <td className="py-2.5 pr-3 font-medium">{d.period_ym}</td>
                        <td className="py-2.5 pr-3"><span className="font-medium text-[#0F172A]">{d.asset_name}</span> <span className="text-[11px] text-[#64748B]">({d.asset_code})</span></td>
                        <td className="py-2.5 pr-3 text-[11.5px]">{d.method}</td>
                        <td className="py-2.5 pr-3 text-right font-semibold text-rose-600">{formatIDR(d.depreciation_amount)}</td>
                        <td className="py-2.5 pr-3 text-right">{formatIDR(d.accumulated_after)}</td>
                        <td className="py-2.5 pr-3 text-right font-semibold text-[#2563EB]">{formatIDR(d.nbv_after)}</td>
                        <td className="py-2.5 font-mono text-[11px] text-[#64748B]">{d.journal_ref}</td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}

      {/* TAB 7: MAINTENANCE */}
      {!isLoading && activeTab === "maintenance" && (
        <div className="grid grid-cols-1 gap-5 lg:grid-cols-3">
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs space-y-3">
            <h3 className="text-[14px] font-semibold text-[#0F172A]">Catat Pemeliharaan Aset</h3>
            <select value={maintAssetId} onChange={(e) => setMaintAssetId(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]">
              <option value="">Pilih Aset...</option>
              {activeAssets.map((a) => <option key={a.id} value={a.id}>{a.asset_code} — {a.name}</option>)}
            </select>
            <select value={maintType} onChange={(e) => setMaintType(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]">
              <option value="PREVENTIVE">Preventive Maintenance</option>
              <option value="CORRECTIVE">Corrective Maintenance</option>
            </select>
            <div className="grid grid-cols-2 gap-2">
              <div>
                <label className="text-[11px] text-[#64748B]">Tanggal Servis</label>
                <input type="date" value={maintDate} onChange={(e) => setMaintDate(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-2.5 py-1.5 text-[12px]" />
              </div>
              <div>
                <label className="text-[11px] text-[#64748B]">Jadwal Berikutnya</label>
                <input type="date" value={maintNextDate} onChange={(e) => setMaintNextDate(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-2.5 py-1.5 text-[12px]" />
              </div>
            </div>
            <input type="number" placeholder="Biaya Maintenance (Rp)" value={maintCost} onChange={(e) => setMaintCost(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <input placeholder="Vendor / Penyedia Jasa" value={maintProvider} onChange={(e) => setMaintProvider(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <textarea placeholder="Catatan pemeliharaan..." value={maintNotes} onChange={(e) => setMaintNotes(e.target.value)} rows={2} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <button
              type="button"
              disabled={!maintAssetId || maintMut.isPending}
              onClick={() => maintMut.mutate()}
              className="w-full rounded-xl bg-[#2563EB] py-2 text-[12.5px] font-semibold text-white hover:bg-[#1D4ED8] disabled:opacity-50"
            >
              Simpan Pemeliharaan
            </button>
          </div>

          <div className="lg:col-span-2 rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
            <h3 className="mb-3 text-[14px] font-semibold text-[#0F172A]">Riwayat Pemeliharaan</h3>
            <div className="overflow-x-auto">
              <table className="w-full text-left text-[12.5px]">
                <thead className="border-b border-[#E6ECF5] text-[11px] uppercase text-[#64748B]">
                  <tr>
                    <th className="py-2 pr-3">Tanggal</th>
                    <th className="py-2 pr-3">Aset</th>
                    <th className="py-2 pr-3">Tipe</th>
                    <th className="py-2 pr-3">Provider</th>
                    <th className="py-2 pr-3 text-right">Biaya</th>
                    <th className="py-2">Berikutnya</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#F1F5F9]">
                  {(data?.maintenances ?? []).length === 0 ? (
                    <tr><td colSpan={6} className="py-6 text-center text-[#64748B]">Belum ada riwayat pemeliharaan.</td></tr>
                  ) : (
                    (data?.maintenances ?? []).map((m) => (
                      <tr key={m.id}>
                        <td className="py-2.5 pr-3">{m.maintenance_date}</td>
                        <td className="py-2.5 pr-3 font-medium">{m.asset_name}</td>
                        <td className="py-2.5 pr-3 text-[11.5px]">{m.maintenance_type}</td>
                        <td className="py-2.5 pr-3">{m.provider || "-"}</td>
                        <td className="py-2.5 pr-3 text-right font-semibold">{formatIDR(m.cost)}</td>
                        <td className="py-2.5 text-[#64748B]">{m.next_maintenance_date || "-"}</td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}

      {/* TAB 8: TRANSFERS */}
      {!isLoading && activeTab === "transfers" && (
        <div className="grid grid-cols-1 gap-5 lg:grid-cols-3">
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs space-y-3">
            <h3 className="text-[14px] font-semibold text-[#0F172A]">Pindahkan Aset</h3>
            <select value={trAssetId} onChange={(e) => setTrAssetId(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]">
              <option value="">Pilih Aset...</option>
              {activeAssets.map((a) => <option key={a.id} value={a.id}>{a.asset_code} — {a.name} ({a.location || "No Loc"})</option>)}
            </select>
            <input placeholder="Lokasi Baru (Gudang/Cabang)" value={trLocation} onChange={(e) => setTrLocation(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <input placeholder="Departemen Baru" value={trDept} onChange={(e) => setTrDept(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <input placeholder="Penanggung Jawab (PIC) Baru" value={trPIC} onChange={(e) => setTrPIC(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <input type="date" value={trDate} onChange={(e) => setTrDate(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <textarea placeholder="Alasan perpindahan..." value={trReason} onChange={(e) => setTrReason(e.target.value)} rows={2} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <button
              type="button"
              disabled={!trAssetId || transferMut.isPending}
              onClick={() => transferMut.mutate()}
              className="w-full rounded-xl bg-[#2563EB] py-2 text-[12.5px] font-semibold text-white hover:bg-[#1D4ED8] disabled:opacity-50"
            >
              Catat Perpindahan
            </button>
          </div>

          <div className="lg:col-span-2 rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
            <h3 className="mb-3 text-[14px] font-semibold text-[#0F172A]">Riwayat Perpindahan Aset</h3>
            <div className="overflow-x-auto">
              <table className="w-full text-left text-[12.5px]">
                <thead className="border-b border-[#E6ECF5] text-[11px] uppercase text-[#64748B]">
                  <tr>
                    <th className="py-2 pr-3">Tanggal</th>
                    <th className="py-2 pr-3">Aset</th>
                    <th className="py-2 pr-3">Dari → Ke Lokasi</th>
                    <th className="py-2 pr-3">PIC Baru</th>
                    <th className="py-2">Alasan</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#F1F5F9]">
                  {(data?.transfers ?? []).length === 0 ? (
                    <tr><td colSpan={5} className="py-6 text-center text-[#64748B]">Belum ada riwayat perpindahan aset.</td></tr>
                  ) : (
                    (data?.transfers ?? []).map((t) => (
                      <tr key={t.id}>
                        <td className="py-2.5 pr-3">{t.transfer_date}</td>
                        <td className="py-2.5 pr-3 font-medium">{t.asset_name}</td>
                        <td className="py-2.5 pr-3">{t.previous_location || "-"} → <span className="font-semibold text-[#2563EB]">{t.new_location || "-"}</span></td>
                        <td className="py-2.5 pr-3">{t.new_pic || "-"}</td>
                        <td className="py-2.5 text-[#64748B]">{t.reason || "-"}</td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}

      {/* TAB 9: DISPOSAL */}
      {!isLoading && activeTab === "disposal" && (
        <div className="grid grid-cols-1 gap-5 lg:grid-cols-3">
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs space-y-3">
            <h3 className="text-[14px] font-semibold text-[#0F172A]">Pelepasan Aset (Asset Disposal)</h3>
            <select value={dispAssetId} onChange={(e) => setDispAssetId(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]">
              <option value="">Pilih Aset Aktif...</option>
              {activeAssets.map((a) => <option key={a.id} value={a.id}>{a.asset_code} — {a.name} (NBV: {formatIDR(a.net_book_value)})</option>)}
            </select>
            <select value={dispType} onChange={(e) => setDispType(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]">
              <option value="SALE">Asset Sale (Penjualan)</option>
              <option value="WRITE_OFF">Asset Write-off (Penghapusan)</option>
              <option value="DONATION">Asset Donation (Hibah)</option>
              <option value="RETIREMENT">Asset Retirement (Pensiun)</option>
              <option value="LOSS">Asset Loss (Kehilangan)</option>
            </select>
            <input type="date" value={dispDate} onChange={(e) => setDispDate(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <input type="number" placeholder="Nilai Pelepasan / Harga Jual (Rp)" value={dispValue} onChange={(e) => setDispValue(e.target.value)} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            {selectedDisposeAsset && (
              <div className="rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] p-3 text-[12px] space-y-1">
                <div className="flex justify-between"><span>Net Book Value:</span><span className="font-semibold">{formatIDR(selectedDisposeAsset.net_book_value)}</span></div>
                <div className="flex justify-between">
                  <span>Estimasi {previewGainLoss >= 0 ? "Laba" : "Rugi"} Pelepasan:</span>
                  <span className={`font-bold ${previewGainLoss >= 0 ? "text-emerald-600" : "text-rose-600"}`}>{formatIDR(previewGainLoss)}</span>
                </div>
              </div>
            )}
            <textarea placeholder="Catatan pelepasan..." value={dispNotes} onChange={(e) => setDispNotes(e.target.value)} rows={2} className="w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            <button
              type="button"
              disabled={!dispAssetId || disposeMut.isPending}
              onClick={() => disposeMut.mutate()}
              className="w-full rounded-xl bg-rose-600 py-2 text-[12.5px] font-semibold text-white hover:bg-rose-700 disabled:opacity-50"
            >
              Proses Pelepasan & Post Jurnal
            </button>
          </div>

          <div className="lg:col-span-2 rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
            <h3 className="mb-3 text-[14px] font-semibold text-[#0F172A]">Riwayat Pelepasan Aset</h3>
            <div className="overflow-x-auto">
              <table className="w-full text-left text-[12.5px]">
                <thead className="border-b border-[#E6ECF5] text-[11px] uppercase text-[#64748B]">
                  <tr>
                    <th className="py-2 pr-3">Tanggal</th>
                    <th className="py-2 pr-3">Aset</th>
                    <th className="py-2 pr-3">Tipe</th>
                    <th className="py-2 pr-3 text-right">NBV</th>
                    <th className="py-2 pr-3 text-right">Nilai Pelepasan</th>
                    <th className="py-2 text-right">Laba / Rugi</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#F1F5F9]">
                  {(data?.disposals ?? []).length === 0 ? (
                    <tr><td colSpan={6} className="py-6 text-center text-[#64748B]">Belum ada aset yang dilepas.</td></tr>
                  ) : (
                    (data?.disposals ?? []).map((d) => (
                      <tr key={d.id}>
                        <td className="py-2.5 pr-3">{d.disposal_date}</td>
                        <td className="py-2.5 pr-3 font-medium">{d.asset_name}</td>
                        <td className="py-2.5 pr-3 text-[11.5px]">{d.disposal_type}</td>
                        <td className="py-2.5 pr-3 text-right">{formatIDR(d.net_book_value)}</td>
                        <td className="py-2.5 pr-3 text-right">{formatIDR(d.disposal_value)}</td>
                        <td className={`py-2.5 text-right font-semibold ${d.gain_loss >= 0 ? "text-emerald-600" : "text-rose-600"}`}>{formatIDR(d.gain_loss)}</td>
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
              { title: "Asset Summary & Valuation Report", desc: "Seluruh aset, nilai perolehan, akumulasi penyusutan & NBV", rows: assets.map((a) => [a.asset_code, a.asset_class, a.name, a.acquisition_cost, a.accumulated_depreciation, a.net_book_value, a.status]), headers: ["Code", "Class", "Name", "Acquisition Cost", "Accumulated Depr", "NBV", "Status"] },
              { title: "Depreciation Report", desc: "Riwayat jurnal penyusutan & amortisasi seluruh periode", rows: (data?.depreciation_logs ?? []).map((d) => [d.period_ym, d.asset_code, d.asset_name, d.method, d.depreciation_amount, d.nbv_after, d.journal_ref]), headers: ["Period", "Code", "Asset", "Method", "Depreciation", "NBV After", "Journal Ref"] },
              { title: "Asset Maintenance Report", desc: "Biaya pemeliharaan preventif & korektif per aset", rows: (data?.maintenances ?? []).map((m) => [m.maintenance_date, m.asset_code, m.asset_name, m.maintenance_type, m.provider, m.cost]), headers: ["Date", "Code", "Asset", "Type", "Provider", "Cost"] },
              { title: "Asset Movement / Transfer Report", desc: "Audit perpindahan lokasi, departemen, dan PIC", rows: (data?.transfers ?? []).map((t) => [t.transfer_date, t.asset_code, t.asset_name, t.previous_location, t.new_location, t.new_pic, t.reason]), headers: ["Date", "Code", "Asset", "From", "To", "New PIC", "Reason"] },
              { title: "Asset Disposal Report", desc: "Laporan penjualan, penghapusan, dan laba/rugi pelepasan", rows: (data?.disposals ?? []).map((d) => [d.disposal_date, d.asset_code, d.asset_name, d.disposal_type, d.net_book_value, d.disposal_value, d.gain_loss]), headers: ["Date", "Code", "Asset", "Type", "NBV", "Disposal Value", "Gain/Loss"] },
              { title: "Double-Entry Accounting Ledger", desc: "Jurnal akuntansi otomatis (Balance Sheet, P&L, Cash Flow)", rows: (data?.journals ?? []).map((j) => [j.entry_date, j.journal_ref, j.entity_type, j.account_debit, j.account_credit, j.amount, j.description]), headers: ["Date", "Ref", "Type", "Debit", "Credit", "Amount", "Description"] },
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
            <h3 className="mb-3 text-[14px] font-semibold text-[#0F172A]">Jurnal Akuntansi Aset (Double-Entry Ledger)</h3>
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
                    <tr><td colSpan={6} className="py-6 text-center text-[#64748B]">Belum ada jurnal akuntansi aset.</td></tr>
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

      {/* ADD / EDIT ASSET MODAL */}
      {showAssetModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4">
          <div className="max-h-[90vh] w-full max-w-2xl overflow-y-auto rounded-2xl bg-white p-6 shadow-xl space-y-4">
            <div className="flex items-center justify-between border-b border-[#E6ECF5] pb-3">
              <div className="flex items-center gap-2">
                <Landmark className="h-4 w-4 text-[#2563EB]" />
                <h3 className="text-[15px] font-semibold text-[#0F172A]">
                  {editingAsset ? `Edit Aset (${editingAsset.asset_code})` : "Tambah Aset Baru"}
                </h3>
              </div>
              <button type="button" onClick={() => setShowAssetModal(false)} className="text-[#64748B] hover:text-[#0F172A]">
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Kelas Aset</label>
                <select
                  disabled={!!editingAsset}
                  value={formClass}
                  onChange={(e) => {
                    const cls = e.target.value as "CURRENT" | "FIXED" | "INTANGIBLE";
                    setFormClass(cls);
                    setFormCategory(CATEGORIES_BY_CLASS[cls][0]);
                    if (cls === "CURRENT") {
                      setFormMethod("NONE");
                      setFormLifeMonths("0");
                    } else if (formMethod === "NONE") {
                      setFormMethod("STRAIGHT_LINE");
                      setFormLifeMonths("60");
                    }
                  }}
                  className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]"
                >
                  <option value="CURRENT">Current Assets (Aset Lancar)</option>
                  <option value="FIXED">Fixed Assets (Aset Tetap)</option>
                  <option value="INTANGIBLE">Intangible Assets (Aset Tidak Berwujud)</option>
                </select>
              </div>
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Kategori</label>
                <select value={formCategory} onChange={(e) => setFormCategory(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]">
                  {CATEGORIES_BY_CLASS[formClass].map((c) => <option key={c} value={c}>{c}</option>)}
                </select>
              </div>
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Nama Aset *</label>
                <input value={formName} onChange={(e) => setFormName(e.target.value)} placeholder="Contoh: MacBook Pro M3 / Rekening BCA" className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
              </div>
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Kode Aset (Opsional, auto-generate)</label>
                <input disabled={!!editingAsset} value={formCode} onChange={(e) => setFormCode(e.target.value)} placeholder="FIX-202612-0001" className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
              </div>
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Tanggal Perolehan</label>
                <input type="date" value={formAcqDate} onChange={(e) => setFormAcqDate(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
              </div>
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Harga Perolehan / Saldo (Rp) *</label>
                <input type="number" value={formCost} onChange={(e) => setFormCost(e.target.value)} placeholder="12000000" className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
              </div>
              {formClass !== "CURRENT" && (
                <>
                  <div>
                    <label className="text-[11.5px] font-medium text-[#475569]">Metode Penyusutan / Amortisasi</label>
                    <select value={formMethod} onChange={(e) => setFormMethod(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]">
                      <option value="STRAIGHT_LINE">Straight Line</option>
                      <option value="DECLINING_BALANCE">Declining Balance (150%)</option>
                      <option value="DOUBLE_DECLINING">Double Declining (200%)</option>
                      <option value="UNITS_OF_PRODUCTION">Units of Production</option>
                      <option value="NONE">Tidak Disusutkan (Tanah, dll)</option>
                    </select>
                  </div>
                  <div className="grid grid-cols-2 gap-2">
                    <div>
                      <label className="text-[11.5px] font-medium text-[#475569]">Umur (Bulan)</label>
                      <input type="number" value={formLifeMonths} onChange={(e) => setFormLifeMonths(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
                    </div>
                    <div>
                      <label className="text-[11.5px] font-medium text-[#475569]">Nilai Residu (Rp)</label>
                      <input type="number" value={formResidual} onChange={(e) => setFormResidual(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
                    </div>
                  </div>
                </>
              )}
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Lokasi</label>
                <input value={formLocation} onChange={(e) => setFormLocation(e.target.value)} placeholder="Gudang Utama / Kantor Pusat" className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
              </div>
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Departemen</label>
                <input value={formDepartment} onChange={(e) => setFormDepartment(e.target.value)} placeholder="Operasional / Finance / IT" className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
              </div>
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Penanggung Jawab (PIC)</label>
                <input value={formPIC} onChange={(e) => setFormPIC(e.target.value)} placeholder="Nama PIC" className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
              </div>
              <div>
                <label className="text-[11.5px] font-medium text-[#475569]">Kondisi</label>
                <select value={formCondition} onChange={(e) => setFormCondition(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]">
                  <option value="GOOD">GOOD</option>
                  <option value="FAIR">FAIR</option>
                  <option value="POOR">POOR</option>
                  <option value="DAMAGED">DAMAGED</option>
                </select>
              </div>
              {formClass === "INTANGIBLE" && (
                <>
                  <div>
                    <label className="text-[11.5px] font-medium text-[#475569]">Tanggal Kadaluarsa Lisensi/Domain</label>
                    <input type="date" value={formExpiration} onChange={(e) => setFormExpiration(e.target.value)} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
                  </div>
                  <div>
                    <label className="text-[11.5px] font-medium text-[#475569]">Info Lisensi / Kepemilikan</label>
                    <input value={formLicense} onChange={(e) => setFormLicense(e.target.value)} placeholder="No. Lisensi / Registrar" className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
                  </div>
                </>
              )}
            </div>

            <div>
              <label className="text-[11.5px] font-medium text-[#475569]">Deskripsi</label>
              <textarea value={formDesc} onChange={(e) => setFormDesc(e.target.value)} rows={2} className="mt-1 w-full rounded-xl border border-[#E2E8F0] px-3 py-2 text-[12.5px]" />
            </div>

            <div className="flex justify-end gap-2 pt-2">
              <button type="button" onClick={() => setShowAssetModal(false)} className="rounded-xl border border-[#E2E8F0] px-4 py-2 text-[12.5px] font-medium text-[#475569]">
                Batal
              </button>
              <button
                type="button"
                disabled={!formName.trim() || saveAssetMut.isPending}
                onClick={() => saveAssetMut.mutate()}
                className="rounded-xl bg-[#2563EB] px-4 py-2 text-[12.5px] font-semibold text-white hover:bg-[#1D4ED8] disabled:opacity-50"
              >
                {saveAssetMut.isPending ? "Menyimpan..." : "Simpan Aset"}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

function AssetTable({ items, onEdit, emptyText }: { items: AssetItem[]; onEdit: (a: AssetItem) => void; emptyText: string }) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left text-[12.5px]">
        <thead className="border-b border-[#E6ECF5] text-[11px] uppercase text-[#64748B]">
          <tr>
            <th className="py-2 pr-3">Kode</th>
            <th className="py-2 pr-3">Nama Aset & Kategori</th>
            <th className="py-2 pr-3">Tgl Perolehan</th>
            <th className="py-2 pr-3 text-right">Harga Perolehan</th>
            <th className="py-2 pr-3 text-right">Akum. Penyusutan</th>
            <th className="py-2 pr-3 text-right">Net Book Value</th>
            <th className="py-2 pr-3">Lokasi / PIC</th>
            <th className="py-2 pr-3">Status</th>
            <th className="py-2 text-right">Aksi</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-[#F1F5F9]">
          {items.length === 0 ? (
            <tr><td colSpan={9} className="py-8 text-center text-[#64748B]">{emptyText}</td></tr>
          ) : (
            items.map((a) => (
              <tr key={a.id} className="hover:bg-[#F8FAFC]">
                <td className="py-2.5 pr-3 font-mono text-[11.5px] text-[#2563EB]">{a.asset_code}</td>
                <td className="py-2.5 pr-3">
                  <div className="font-medium text-[#0F172A]">{a.name}</div>
                  <div className="text-[11px] text-[#64748B]">{a.category}</div>
                </td>
                <td className="py-2.5 pr-3 text-[#475569]">{a.acquisition_date}</td>
                <td className="py-2.5 pr-3 text-right">{formatIDR(a.acquisition_cost)}</td>
                <td className="py-2.5 pr-3 text-right text-rose-600">{formatIDR(a.accumulated_depreciation)}</td>
                <td className="py-2.5 pr-3 text-right font-semibold text-[#0F172A]">{formatIDR(a.net_book_value)}</td>
                <td className="py-2.5 pr-3 text-[11.5px] text-[#475569]">
                  <div>{a.location || "-"}</div>
                  <div className="text-[#94A3B8]">{a.responsible_person || "-"}</div>
                </td>
                <td className="py-2.5 pr-3"><StatusBadge status={a.status} /></td>
                <td className="py-2.5 text-right">
                  {a.status !== "DISPOSED" && (
                    <button
                      type="button"
                      onClick={() => onEdit(a)}
                      className="rounded-lg border border-[#E2E8F0] px-2.5 py-1 text-[11.5px] font-medium text-[#334155] hover:bg-[#F1F5F9]"
                    >
                      Edit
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
