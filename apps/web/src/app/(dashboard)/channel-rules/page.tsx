"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowUpRight,
  Calculator,
  Pause,
  Pencil,
  Play,
  Plus,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
  SlidersHorizontal,
  Trash2,
} from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { api, errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

type ChannelAllocationRule = {
  id: string;
  merchant_id: string;
  seller_store_id?: string;
  seller_store_code?: string;
  seller_store_name?: string;
  rule_name: string;
  scope_type: "GLOBAL" | "CATEGORY" | "WAREHOUSE" | "SKU";
  scope_value: string;
  scope_label: string;
  channel_code: "ALL" | "SHOPEE" | "TIKTOK_SHOP" | "TOKOPEDIA" | "LOOPA" | "LAZADA" | "SHOPIFY";
  strategy_mode: "FULL_SHARED" | "PERCENT" | "FIXED_CAP";
  allocation_pct: number;
  max_units?: number | null;
  safety_buffer: number;
  low_stock_cutoff: number;
  priority: number;
  auto_reallocate: boolean;
  status: "ACTIVE" | "PAUSED";
  notes: string;
  created_at: string;
  updated_at: string;
};

type WarehouseOption = {
  id: string;
  code: string;
  name: string;
};

type ChannelRulesListResponse = {
  summary: {
    active_policies: number;
    paused_policies: number;
    auto_reallocate_count: number;
    max_low_stock_cutoff: number;
  };
  items: ChannelAllocationRule[];
  categories: string[];
  warehouses: WarehouseOption[];
};

type ChannelSimulationItem = {
  channel_code: string;
  channel_label: string;
  base_available: number;
  safety_buffer: number;
  buffered_stock: number;
  allocated_qty: number;
  cutoff_triggered: boolean;
  matched_rule_id?: string;
  matched_rule: string;
  strategy_summary: string;
  priority: number;
};

type ChannelSimulationResponse = {
  sku?: string;
  product_name?: string;
  category?: string;
  warehouse_code?: string;
  base_available: number;
  results: ChannelSimulationItem[];
};

const CHANNEL_DISPLAY: Record<string, { label: string; badge: string }> = {
  ALL: { label: "All Channels", badge: "Shopee" },
  SHOPEE: { label: "Shopee", badge: "Shopee" },
  TIKTOK_SHOP: { label: "TikTok Shop", badge: "TikTok Shop" },
  TOKOPEDIA: { label: "Tokopedia", badge: "Tokopedia" },
  LOOPA: { label: "Loopa", badge: "Loopa" },
  LAZADA: { label: "Lazada", badge: "Lazada" },
  SHOPIFY: { label: "Shopify", badge: "Shopify" },
};

export default function ChannelAllocationRulesPage() {
  const { locale, tr } = useLocale();
  const queryClient = useQueryClient();
  const canIntegrationsWrite = useCan("integrations:write");
  const canInventoryWrite = useCan("inventory:write");
  const canCatalogWrite = useCan("catalog:write");
  const canWrite = canIntegrationsWrite || canInventoryWrite || canCatalogWrite;
  const { visibleStores, activeStore } = useSellerStores();

  const [statusFilter, setStatusFilter] = useState<"ALL" | "ACTIVE" | "PAUSED">("ALL");
  const [channelFilter, setChannelFilter] = useState<string>("ALL_CHANNELS");
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  // Create / Edit Drawer state
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editingRule, setEditingRule] = useState<ChannelAllocationRule | null>(null);
  const [ruleName, setRuleName] = useState("");
  const [storeId, setStoreId] = useState("");
  const [channelCode, setChannelCode] = useState<ChannelAllocationRule["channel_code"]>("SHOPEE");
  const [scopeType, setScopeType] = useState<ChannelAllocationRule["scope_type"]>("GLOBAL");
  const [scopeValue, setScopeValue] = useState("");
  const [strategyMode, setStrategyMode] = useState<ChannelAllocationRule["strategy_mode"]>("PERCENT");
  const [allocationPct, setAllocationPct] = useState("70");
  const [maxUnits, setMaxUnits] = useState("");
  const [priority, setPriority] = useState("1");
  const [safetyBuffer, setSafetyBuffer] = useState("2");
  const [lowStockCutoff, setLowStockCutoff] = useState("10");
  const [autoReallocate, setAutoReallocate] = useState(true);
  const [ruleStatus, setRuleStatus] = useState<"ACTIVE" | "PAUSED">("ACTIVE");
  const [notes, setNotes] = useState("");
  const [saving, setSaving] = useState(false);

  // Row mutation state
  const [busyId, setBusyId] = useState<string | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<ChannelAllocationRule | null>(null);

  // Live Simulator state
  const [simOpen, setSimOpen] = useState(false);
  const [simSku, setSimSku] = useState("");
  const [simStock, setSimStock] = useState("100");
  const [simCategory, setSimCategory] = useState("");
  const [simWarehouse, setSimWarehouse] = useState("");
  const [simRunning, setSimRunning] = useState(false);
  const [simResult, setSimResult] = useState<ChannelSimulationResponse | null>(null);

  const rulesQuery = useQuery({
    queryKey: ["channel-allocation-rules", activeStore?.id ?? "ALL", statusFilter, channelFilter],
    queryFn: () =>
      api<ChannelRulesListResponse>("/commerce/channel-rules", {
        query: {
          status: statusFilter === "ALL" ? "" : statusFilter,
          channel: channelFilter === "ALL_CHANNELS" ? "" : channelFilter,
        },
      }),
  });

  const rules = rulesQuery.data?.items ?? [];
  const summary = rulesQuery.data?.summary ?? {
    active_policies: 0,
    paused_policies: 0,
    auto_reallocate_count: 0,
    max_low_stock_cutoff: 0,
  };
  const categories = rulesQuery.data?.categories ?? [];
  const warehouses = rulesQuery.data?.warehouses ?? [];

  function openCreateDrawer() {
    setEditingRule(null);
    setRuleName("");
    setStoreId(activeStore?.id ?? "");
    setChannelCode("SHOPEE");
    setScopeType("GLOBAL");
    setScopeValue("");
    setStrategyMode("PERCENT");
    setAllocationPct("70");
    setMaxUnits("");
    setPriority("1");
    setSafetyBuffer("2");
    setLowStockCutoff("10");
    setAutoReallocate(true);
    setRuleStatus("ACTIVE");
    setNotes("");
    setDrawerOpen(true);
  }

  function openEditDrawer(r: ChannelAllocationRule) {
    setEditingRule(r);
    setRuleName(r.rule_name);
    setStoreId(r.seller_store_id ?? "");
    setChannelCode(r.channel_code);
    setScopeType(r.scope_type);
    setScopeValue(r.scope_value);
    setStrategyMode(r.strategy_mode);
    setAllocationPct(String(r.allocation_pct));
    setMaxUnits(r.max_units != null ? String(r.max_units) : "");
    setPriority(String(r.priority));
    setSafetyBuffer(String(r.safety_buffer));
    setLowStockCutoff(String(r.low_stock_cutoff));
    setAutoReallocate(r.auto_reallocate);
    setRuleStatus(r.status);
    setNotes(r.notes ?? "");
    setDrawerOpen(true);
  }

  async function handleSaveRule(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    try {
      const parsedMax = maxUnits.trim() !== "" ? Number(maxUnits.trim()) : null;
      const body = {
        seller_store_id: storeId,
        rule_name: ruleName.trim(),
        scope_type: scopeType,
        scope_value: scopeType === "GLOBAL" ? "" : scopeValue.trim(),
        channel_code: channelCode,
        strategy_mode: strategyMode,
        allocation_pct: strategyMode === "PERCENT" ? Number(allocationPct || 0) : 100,
        max_units: parsedMax != null && !Number.isNaN(parsedMax) ? parsedMax : null,
        safety_buffer: Math.max(0, Number(safetyBuffer || 0)),
        low_stock_cutoff: Math.max(0, Number(lowStockCutoff || 0)),
        priority: Math.min(10, Math.max(1, Number(priority || 1))),
        auto_reallocate: autoReallocate,
        status: ruleStatus,
        notes: notes.trim(),
      };

      if (editingRule) {
        await api<ChannelAllocationRule>(`/commerce/channel-rules/${encodeURIComponent(editingRule.id)}`, {
          method: "PUT",
          body,
        });
      } else {
        await api<ChannelAllocationRule>("/commerce/channel-rules", {
          method: "POST",
          body,
        });
      }

      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["channel-allocation-rules"] }),
        queryClient.invalidateQueries({ queryKey: ["sync-hub-inventory"] }),
      ]);
      setDrawerOpen(false);
      setToast({
        tone: "ok",
        msg:
          locale === "en"
            ? `Allocation policy "${body.rule_name}" saved and active for SyncHub stock pushes.`
            : `Kebijakan alokasi "${body.rule_name}" berhasil disimpan dan diterapkan ke perhitungan push stok SyncHub.`,
      });
      if (simOpen) {
        void runSimulation();
      }
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setSaving(false);
    }
  }

  async function handleToggleStatus(r: ChannelAllocationRule) {
    const nextStatus = r.status === "ACTIVE" ? "PAUSED" : "ACTIVE";
    setBusyId(r.id);
    try {
      await api<ChannelAllocationRule>(`/commerce/channel-rules/${encodeURIComponent(r.id)}/status`, {
        method: "PATCH",
        body: { status: nextStatus },
      });
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["channel-allocation-rules"] }),
        queryClient.invalidateQueries({ queryKey: ["sync-hub-inventory"] }),
      ]);
      setToast({
        tone: "ok",
        msg:
          locale === "en"
            ? `Policy "${r.rule_name}" is now ${nextStatus}.`
            : `Status kebijakan "${r.rule_name}" diubah menjadi ${nextStatus}.`,
      });
      if (simOpen) void runSimulation();
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setBusyId(null);
    }
  }

  async function handleDeleteConfirmed() {
    if (!deleteTarget) return;
    setBusyId(deleteTarget.id);
    try {
      await api(`/commerce/channel-rules/${encodeURIComponent(deleteTarget.id)}`, {
        method: "DELETE",
      });
      const deletedName = deleteTarget.rule_name;
      setDeleteTarget(null);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["channel-allocation-rules"] }),
        queryClient.invalidateQueries({ queryKey: ["sync-hub-inventory"] }),
      ]);
      setToast({
        tone: "ok",
        msg:
          locale === "en"
            ? `Policy "${deletedName}" deleted.`
            : `Kebijakan "${deletedName}" berhasil dihapus.`,
      });
      if (simOpen) void runSimulation();
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setBusyId(null);
    }
  }

  async function runSimulation(e?: React.FormEvent) {
    if (e) e.preventDefault();
    setSimRunning(true);
    try {
      const stockVal = simStock.trim() !== "" ? Number(simStock.trim()) : null;
      const res = await api<ChannelSimulationResponse>("/commerce/channel-rules/simulate", {
        method: "POST",
        body: {
          sku: simSku.trim(),
          available_stock: stockVal != null && !Number.isNaN(stockVal) ? Math.max(0, stockVal) : null,
          category: simCategory.trim(),
          warehouse_code: simWarehouse.trim(),
          seller_store_id: activeStore?.id ?? "",
        },
      });
      setSimResult(res);
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setSimRunning(false);
    }
  }

  function formatStrategy(r: ChannelAllocationRule): string {
    if (r.strategy_mode === "FIXED_CAP") {
      return locale === "en"
        ? `Fixed Cap ${formatNumber(r.max_units ?? 0)} units`
        : `Fixed Cap maks. ${formatNumber(r.max_units ?? 0)} unit`;
    }
    if (r.strategy_mode === "FULL_SHARED") {
      const cap = r.max_units != null ? ` (Cap ${formatNumber(r.max_units)})` : "";
      return `100% Shared Pool${cap}`;
    }
    const cap = r.max_units != null ? ` · Cap ${formatNumber(r.max_units)}` : "";
    return `${r.allocation_pct}% Available${cap}`;
  }

  const columns: TableColumn<ChannelAllocationRule>[] = [
    {
      key: "rule_name",
      header: tr("omnichannel.colPolicyName"),
      sortValue: (r) => r.rule_name,
      csvValue: (r) => `${r.rule_name} (${r.scope_label})`,
      render: (r) => (
        <div>
          <div className="flex flex-wrap items-center gap-1.5">
            <p className="font-bold text-[#0F172A]">{r.rule_name}</p>
            <span className="rounded-md bg-[#F1F5F9] px-1.5 py-0.5 text-[10.5px] font-semibold text-[#475569]">
              {r.scope_label}
            </span>
            {r.seller_store_code ? (
              <span className="rounded-md bg-[#E6F2FF] px-1.5 py-0.5 font-mono text-[10.5px] font-bold text-[#007AFF]">
                {r.seller_store_code}
              </span>
            ) : (
              <span className="rounded-md border border-[#E2E8F0] bg-white px-1.5 py-0.5 text-[10.5px] font-medium text-[#64748B]">
                {tr("omnichannel.ruleAllStores")}
              </span>
            )}
          </div>
          {r.notes && <p className="mt-0.5 text-[11.5px] text-[#64748B]">{r.notes}</p>}
        </div>
      ),
    },
    {
      key: "channel_code",
      header: tr("omnichannel.colTargetChannel"),
      sortValue: (r) => r.channel_code,
      csvValue: (r) => CHANNEL_DISPLAY[r.channel_code]?.label ?? r.channel_code,
      render: (r) => {
        const ch = CHANNEL_DISPLAY[r.channel_code] ?? { label: r.channel_code, badge: r.channel_code };
        return (
          <span className="inline-flex items-center gap-2 font-semibold text-[#0F172A]">
            {r.channel_code === "ALL" ? (
              <span className="inline-flex h-5 w-5 items-center justify-center rounded-[5px] bg-[#E6F2FF] text-[10px] font-bold text-[#007AFF]">
                *
              </span>
            ) : (
              <ChannelBadge channel={ch.badge} className="h-5 w-5 rounded-[5px]" />
            )}
            <span>{r.channel_code === "ALL" ? tr("omnichannel.ruleAllChannels") : ch.label}</span>
          </span>
        );
      },
    },
    {
      key: "strategy_mode",
      header: tr("omnichannel.colStrategy"),
      csvValue: (r) => formatStrategy(r),
      render: (r) => (
        <div>
          <span className="font-semibold text-[#1E293B]">{formatStrategy(r)}</span>
          {r.auto_reallocate && (
            <span className="mt-0.5 block text-[11px] font-medium text-[#059669]">
              + Auto-Reallocate P1
            </span>
          )}
        </div>
      ),
    },
    {
      key: "priority",
      header: tr("omnichannel.colPriority"),
      align: "center",
      sortValue: (r) => r.priority,
      csvValue: (r) => `P${r.priority}`,
      render: (r) => (
        <span
          className={cn(
            "rounded-md px-2 py-0.5 text-[11.5px] font-bold",
            r.priority === 1
              ? "bg-[#E6F2FF] text-[#007AFF]"
              : "bg-[#F1F5F9] text-[#475569]",
          )}
        >
          P{r.priority}
        </span>
      ),
    },
    {
      key: "safety_buffer",
      header: tr("omnichannel.colSafetyBuffer"),
      csvValue: (r) => `Buffer ${r.safety_buffer} | Cutoff < ${r.low_stock_cutoff}`,
      render: (r) => (
        <div className="text-[12px]">
          <p className="font-medium text-[#334155]">
            Buffer: <strong>{formatNumber(r.safety_buffer)}</strong> unit
          </p>
          <p className="text-[11px] text-[#64748B]">
            Cutoff: {r.low_stock_cutoff > 0 ? `< ${formatNumber(r.low_stock_cutoff)} unit` : "Off"}
          </p>
        </div>
      ),
    },
    {
      key: "status",
      header: tr("omnichannel.colRuleStatus"),
      sortValue: (r) => r.status,
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} />,
    },
    {
      key: "actions",
      header: tr("omnichannel.colActions"),
      align: "right",
      render: (r) => (
        <div className="inline-flex items-center gap-1.5" onClick={(e) => e.stopPropagation()}>
          {canWrite && (
            <>
              <button
                type="button"
                disabled={busyId === r.id}
                onClick={() => openEditDrawer(r)}
                title="Edit"
                className="inline-flex h-7 items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-2.5 text-[11.5px] font-semibold text-[#1E293B] hover:bg-[#F8FAFC] disabled:opacity-50"
              >
                <Pencil className="h-3 w-3 text-[#007AFF]" />
                <span>Edit</span>
              </button>
              <button
                type="button"
                disabled={busyId === r.id}
                onClick={() => void handleToggleStatus(r)}
                title={r.status === "ACTIVE" ? "Pause" : "Activate"}
                className={cn(
                  "inline-flex h-7 items-center gap-1 rounded-lg border px-2.5 text-[11.5px] font-semibold disabled:opacity-50",
                  r.status === "ACTIVE"
                    ? "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E] hover:bg-[#FEF3C7]"
                    : "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534] hover:bg-[#DCFCE7]",
                )}
              >
                {r.status === "ACTIVE" ? (
                  <>
                    <Pause className="h-3 w-3" />
                    <span>Pause</span>
                  </>
                ) : (
                  <>
                    <Play className="h-3 w-3" />
                    <span>Activate</span>
                  </>
                )}
              </button>
              <button
                type="button"
                disabled={busyId === r.id}
                onClick={() => setDeleteTarget(r)}
                title="Delete"
                className="inline-flex h-7 w-7 items-center justify-center rounded-lg border border-[#FECACA] bg-[#FEF2F2] text-[#B91C1C] hover:bg-[#FEE2E2] disabled:opacity-50"
              >
                <Trash2 className="h-3.5 w-3.5" />
              </button>
            </>
          )}
        </div>
      ),
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={tr("omnichannel.rulesCategory")}
        title={tr("omnichannel.rulesTitle")}
        description={tr("omnichannel.rulesDesc")}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Link
              href="/sync/inventory"
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
            >
              <span>{tr("omnichannel.goToStockSyncBtn")}</span>
              <ArrowUpRight className="h-3.5 w-3.5 text-[#007AFF]" />
            </Link>
            <button
              type="button"
              onClick={() => {
                const next = !simOpen;
                setSimOpen(next);
                if (next && !simResult) {
                  void runSimulation();
                }
              }}
              className={cn(
                "inline-flex h-9 items-center gap-1.5 rounded-xl border px-3.5 text-[12.5px] font-semibold transition",
                simOpen
                  ? "border-[#007AFF]/40 bg-[#E6F2FF] text-[#007AFF]"
                  : "border-[#DCE3EE] bg-white text-[#0F172A] hover:bg-[#F8FAFC]",
              )}
            >
              <Calculator className="h-3.5 w-3.5 text-[#007AFF]" />
              <span>{tr("omnichannel.simulatorBtn")}</span>
            </button>
            {canWrite && (
              <button
                type="button"
                onClick={openCreateDrawer}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
              >
                <Plus className="h-4 w-4" />
                <span>{tr("omnichannel.createPolicyBtn")}</span>
              </button>
            )}
          </div>
        }
      />

      {toast && (
        <div
          className={cn(
            "flex items-center justify-between rounded-xl border px-4 py-2.5 text-[13px] font-medium",
            toast.tone === "ok"
              ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
              : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
          )}
        >
          <span>{toast.msg}</span>
          <button type="button" onClick={() => setToast(null)} className="ml-3 text-xs underline">
            {tr("omnichannel.close")}
          </button>
        </div>
      )}

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={tr("omnichannel.kpiActivePolicies")}
          value={formatNumber(summary.active_policies)}
          icon={<ShieldCheck className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={tr("omnichannel.kpiAutoRealloc")}
          value={
            summary.auto_reallocate_count > 0
              ? `${formatNumber(summary.auto_reallocate_count)} Active`
              : tr("omnichannel.kpiAutoReallocValue")
          }
          tone="emerald"
        />
        <EnterpriseKpiCard
          label={tr("omnichannel.kpiCutoffGuard")}
          value={summary.max_low_stock_cutoff > 0 ? `< ${formatNumber(summary.max_low_stock_cutoff)} Units` : "Off"}
          subtext={tr("omnichannel.kpiCutoffGuardSub")}
        />
        <EnterpriseKpiCard
          label={tr("omnichannel.kpiPausedPolicies")}
          value={formatNumber(summary.paused_policies)}
        />
      </div>

      {/* Live Cross-Channel Allocation Simulator */}
      {simOpen && (
        <div className="rounded-2xl border border-[#CCE4FF] bg-white p-5 shadow-xs">
          <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[#EEF2F7] pb-3.5">
            <div className="flex items-center gap-2.5">
              <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-[#E6F2FF] text-[#007AFF]">
                <SlidersHorizontal className="h-4.5 w-4.5" />
              </div>
              <div>
                <h2 className="text-[14.5px] font-bold text-[#0F172A]">{tr("omnichannel.simTitle")}</h2>
                <p className="text-[12px] text-[#64748B]">{tr("omnichannel.simSubtitle")}</p>
              </div>
            </div>
          </div>

          <form onSubmit={(e) => void runSimulation(e)} className="mt-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
            <div>
              <label className="mb-1 block text-[11.5px] font-semibold text-[#334155]">
                SKU (Opsional — ambil stok asli)
              </label>
              <input
                value={simSku}
                onChange={(e) => setSimSku(e.target.value)}
                placeholder="Contoh: SKU-001"
                className="h-9 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[12.5px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11.5px] font-semibold text-[#334155]">
                Stok Tersedia (Simulasi Unit)
              </label>
              <input
                type="number"
                min={0}
                value={simStock}
                onChange={(e) => setSimStock(e.target.value)}
                placeholder="100"
                className="h-9 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11.5px] font-semibold text-[#334155]">Kategori</label>
              <select
                value={simCategory}
                onChange={(e) => setSimCategory(e.target.value)}
                className="h-9 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px]"
              >
                <option value="">Semua / Default</option>
                {categories.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[11.5px] font-semibold text-[#334155]">Gudang</label>
              <select
                value={simWarehouse}
                onChange={(e) => setSimWarehouse(e.target.value)}
                className="h-9 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px]"
              >
                <option value="">Semua Gudang</option>
                {warehouses.map((w) => (
                  <option key={w.id} value={w.code}>
                    {w.code} — {w.name}
                  </option>
                ))}
              </select>
            </div>
            <div className="flex items-end">
              <button
                type="submit"
                disabled={simRunning}
                className="inline-flex h-9 w-full items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
              >
                <RefreshCw className={cn("h-3.5 w-3.5", simRunning && "animate-spin")} />
                <span>{tr("omnichannel.simRunBtn")}</span>
              </button>
            </div>
          </form>

          {simResult && (
            <div className="mt-4 space-y-2.5">
              {simResult.product_name && (
                <p className="text-[12px] text-[#475569]">
                  Produk: <strong className="text-[#0F172A]">{simResult.product_name}</strong> · Base Available:{" "}
                  <strong className="text-[#007AFF]">{formatNumber(simResult.base_available)} unit</strong>
                </p>
              )}
              <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                {simResult.results.map((item) => (
                  <div
                    key={item.channel_code}
                    className={cn(
                      "rounded-xl border p-3.5",
                      item.cutoff_triggered
                        ? "border-[#FECACA] bg-[#FEF2F2]/70"
                        : "border-[#E6ECF5] bg-[#FAFBFD]",
                    )}
                  >
                    <div className="flex items-center justify-between">
                      <span className="inline-flex items-center gap-2 text-[13px] font-bold text-[#0F172A]">
                        <ChannelBadge channel={item.channel_label} className="h-5 w-5 rounded-md" />
                        <span>{item.channel_label}</span>
                      </span>
                      <span className="rounded-md bg-[#E6F2FF] px-1.5 py-0.5 text-[10.5px] font-bold text-[#007AFF]">
                        P{item.priority}
                      </span>
                    </div>
                    <div className="mt-2.5 flex items-baseline justify-between">
                      <span className="text-[22px] font-extrabold text-[#0F172A]">
                        {formatNumber(item.allocated_qty)}{" "}
                        <span className="text-[12px] font-semibold text-[#64748B]">unit</span>
                      </span>
                      {item.cutoff_triggered && (
                        <span className="inline-flex items-center gap-1 rounded-md bg-[#FEE2E2] px-2 py-0.5 text-[10.5px] font-bold text-[#B91C1C]">
                          <ShieldAlert className="h-3 w-3" />
                          Cutoff Guard
                        </span>
                      )}
                    </div>
                    <p className="mt-1 truncate text-[11.5px] font-semibold text-[#334155]" title={item.matched_rule}>
                      {item.matched_rule}
                    </p>
                    <p className="text-[11px] text-[#64748B]">
                      {item.strategy_summary}
                      {item.safety_buffer > 0 ? ` · Buffer -${item.safety_buffer}` : ""}
                    </p>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      )}

      {/* Filter Bar */}
      <div className="flex flex-wrap items-center justify-between gap-2.5 rounded-2xl border border-[#E6ECF5] bg-white px-4 py-2.5 shadow-xs">
        <div className="flex flex-wrap items-center gap-1.5">
          {(["ALL", "ACTIVE", "PAUSED"] as const).map((st) => (
            <button
              key={st}
              type="button"
              onClick={() => setStatusFilter(st)}
              className={cn(
                "rounded-lg px-3 py-1.5 text-[12px] font-semibold transition",
                statusFilter === st
                  ? "bg-[#007AFF] text-white"
                  : "bg-[#F8FAFC] text-[#475569] hover:bg-[#EEF2F7]",
              )}
            >
              {st === "ALL" ? (locale === "en" ? "All Status" : "Semua Status") : st}
            </button>
          ))}
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          {[
            { code: "ALL_CHANNELS", label: locale === "en" ? "All Channels" : "Semua Channel" },
            { code: "SHOPEE", label: "Shopee" },
            { code: "TIKTOK_SHOP", label: "TikTok Shop" },
            { code: "LOOPA", label: "Loopa" },
            { code: "TOKOPEDIA", label: "Tokopedia" },
          ].map((ch) => (
            <button
              key={ch.code}
              type="button"
              onClick={() => setChannelFilter(ch.code)}
              className={cn(
                "rounded-lg px-2.5 py-1.5 text-[12px] font-semibold transition",
                channelFilter === ch.code
                  ? "bg-[#E6F2FF] text-[#007AFF] ring-1 ring-[#007AFF]/30"
                  : "text-[#64748B] hover:bg-[#F8FAFC] hover:text-[#0F172A]",
              )}
            >
              {ch.label}
            </button>
          ))}
        </div>
      </div>

      <EnterpriseDataTable
        data={rules}
        columns={columns}
        getRowId={(r) => r.id}
        isLoading={rulesQuery.isLoading}
        onRowClick={canWrite ? (r) => openEditDrawer(r) : undefined}
        searchMatcher={(r, q) =>
          r.rule_name.toLowerCase().includes(q) ||
          r.scope_label.toLowerCase().includes(q) ||
          r.channel_code.toLowerCase().includes(q) ||
          (r.seller_store_code || "").toLowerCase().includes(q)
        }
        exportFilename="provio-channel-allocation-rules.csv"
      />

      {/* Create / Edit Rule Drawer */}
      <DetailDrawer
        open={drawerOpen}
        onClose={() => !saving && setDrawerOpen(false)}
        title={editingRule ? tr("omnichannel.drawerEditRuleTitle") : tr("omnichannel.drawerCreateRuleTitle")}
        subtitle={
          locale === "en"
            ? "Stored in PostgreSQL (commerce.channel_allocation_rules) and enforced by SyncHub stock pushes"
            : "Disimpan di PostgreSQL (commerce.channel_allocation_rules) dan diterapkan otomatis saat push stok SyncHub"
        }
      >
        <form onSubmit={(e) => void handleSaveRule(e)} className="space-y-4">
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#0F172A]">
              {tr("omnichannel.ruleNameLabel")}
            </label>
            <input
              required
              maxLength={160}
              value={ruleName}
              onChange={(e) => setRuleName(e.target.value)}
              placeholder="Contoh: Shopee Main Priority 70% / TikTok Campaign Cap"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
            />
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#0F172A]">
                {tr("omnichannel.ruleStoreLabel")}
              </label>
              <select
                value={storeId}
                onChange={(e) => setStoreId(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                <option value="">{tr("omnichannel.ruleAllStores")}</option>
                {visibleStores.map((st) => (
                  <option key={st.id} value={st.id}>
                    {st.storeCode} — {st.storeName}
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#0F172A]">
                {tr("omnichannel.ruleChannelLabel")}
              </label>
              <select
                value={channelCode}
                onChange={(e) => setChannelCode(e.target.value as ChannelAllocationRule["channel_code"])}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                <option value="SHOPEE">Shopee</option>
                <option value="TIKTOK_SHOP">TikTok Shop</option>
                <option value="LOOPA">Loopa</option>
                <option value="TOKOPEDIA">Tokopedia</option>
                <option value="LAZADA">Lazada</option>
                <option value="SHOPIFY">Shopify</option>
                <option value="ALL">{tr("omnichannel.ruleAllChannels")}</option>
              </select>
            </div>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#0F172A]">
                {tr("omnichannel.ruleScopeTypeLabel")}
              </label>
              <select
                value={scopeType}
                onChange={(e) => {
                  const next = e.target.value as ChannelAllocationRule["scope_type"];
                  setScopeType(next);
                  if (next === "GLOBAL") setScopeValue("");
                  else if (next === "CATEGORY" && categories[0]) setScopeValue(categories[0]);
                  else if (next === "WAREHOUSE" && warehouses[0]) setScopeValue(warehouses[0].code);
                  else setScopeValue("");
                }}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                <option value="GLOBAL">{tr("omnichannel.ruleScopeGlobal")}</option>
                <option value="CATEGORY">{tr("omnichannel.ruleScopeCategory")}</option>
                <option value="WAREHOUSE">{tr("omnichannel.ruleScopeWarehouse")}</option>
                <option value="SKU">{tr("omnichannel.ruleScopeSku")}</option>
              </select>
            </div>

            {scopeType !== "GLOBAL" && (
              <div>
                <label className="mb-1 block text-[12px] font-semibold text-[#0F172A]">
                  {scopeType === "CATEGORY"
                    ? "Kategori *"
                    : scopeType === "WAREHOUSE"
                      ? "Kode Gudang *"
                      : "Kode SKU *"}
                </label>
                {scopeType === "CATEGORY" && categories.length > 0 ? (
                  <select
                    required
                    value={scopeValue}
                    onChange={(e) => setScopeValue(e.target.value)}
                    className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
                  >
                    <option value="">-- Pilih Kategori --</option>
                    {categories.map((c) => (
                      <option key={c} value={c}>
                        {c}
                      </option>
                    ))}
                  </select>
                ) : scopeType === "WAREHOUSE" && warehouses.length > 0 ? (
                  <select
                    required
                    value={scopeValue}
                    onChange={(e) => setScopeValue(e.target.value)}
                    className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
                  >
                    <option value="">-- Pilih Gudang --</option>
                    {warehouses.map((w) => (
                      <option key={w.id} value={w.code}>
                        {w.code} — {w.name}
                      </option>
                    ))}
                  </select>
                ) : (
                  <input
                    required
                    value={scopeValue}
                    onChange={(e) => setScopeValue(e.target.value)}
                    placeholder={scopeType === "SKU" ? "Masukkan kode SKU..." : "Masukkan nilai scope..."}
                    className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px]"
                  />
                )}
              </div>
            )}
          </div>

          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#0F172A]">
              {tr("omnichannel.ruleStrategyLabel")}
            </label>
            <select
              value={strategyMode}
              onChange={(e) => setStrategyMode(e.target.value as ChannelAllocationRule["strategy_mode"])}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
            >
              <option value="PERCENT">{tr("omnichannel.ruleStrategyPercent")}</option>
              <option value="FIXED_CAP">{tr("omnichannel.ruleStrategyFixedCap")}</option>
              <option value="FULL_SHARED">{tr("omnichannel.ruleStrategyFullShared")}</option>
            </select>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            {strategyMode === "PERCENT" && (
              <div>
                <label className="mb-1 block text-[12px] font-semibold text-[#0F172A]">
                  {tr("omnichannel.rulePctLabel")}
                </label>
                <input
                  type="number"
                  min={0}
                  max={100}
                  required
                  value={allocationPct}
                  onChange={(e) => setAllocationPct(e.target.value)}
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
                />
              </div>
            )}

            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#0F172A]">
                {strategyMode === "FIXED_CAP"
                  ? tr("omnichannel.ruleMaxUnitsRequiredLabel")
                  : tr("omnichannel.ruleMaxUnitsLabel")}
              </label>
              <input
                type="number"
                min={0}
                required={strategyMode === "FIXED_CAP"}
                value={maxUnits}
                onChange={(e) => setMaxUnits(e.target.value)}
                placeholder={strategyMode === "FIXED_CAP" ? "Contoh: 50" : "Tanpa batas maksimum"}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              />
            </div>
          </div>

          <div className="grid grid-cols-3 gap-2.5">
            <div>
              <label className="mb-1 block text-[11.5px] font-semibold text-[#0F172A]">
                {tr("omnichannel.rulePriorityLabel")}
              </label>
              <select
                value={priority}
                onChange={(e) => setPriority(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-2.5 text-[13px]"
              >
                <option value="1">P1 (Utama)</option>
                <option value="2">P2</option>
                <option value="3">P3</option>
                <option value="4">P4</option>
                <option value="5">P5</option>
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[11.5px] font-semibold text-[#0F172A]">
                {tr("omnichannel.ruleSafetyBufferLabel")}
              </label>
              <input
                type="number"
                min={0}
                value={safetyBuffer}
                onChange={(e) => setSafetyBuffer(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11.5px] font-semibold text-[#0F172A]">
                {tr("omnichannel.ruleLowCutoffLabel")}
              </label>
              <input
                type="number"
                min={0}
                value={lowStockCutoff}
                onChange={(e) => setLowStockCutoff(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              />
            </div>
          </div>

          <label className="flex cursor-pointer items-start gap-2.5 rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-3 text-[12.5px]">
            <input
              type="checkbox"
              checked={autoReallocate}
              onChange={(e) => setAutoReallocate(e.target.checked)}
              className="mt-0.5 h-4 w-4 rounded border-[#CBD5E1] text-[#007AFF]"
            />
            <span className="font-medium text-[#1E293B]">{tr("omnichannel.ruleAutoReallocLabel")}</span>
          </label>

          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#0F172A]">
              {tr("omnichannel.ruleNotesLabel")}
            </label>
            <input
              maxLength={400}
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
              placeholder="Contoh: Fokuskan sisa stok ke Shopee Flagship saat kampanye Payday"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
            />
          </div>

          <div className="flex gap-2 pt-2">
            <button
              type="button"
              disabled={saving}
              onClick={() => setDrawerOpen(false)}
              className="h-10 flex-1 rounded-xl border border-[#DCE3EE] bg-white px-4 text-[12.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
            >
              {tr("omnichannel.disconnectCancelBtn")}
            </button>
            <button
              type="submit"
              disabled={saving}
              className="h-10 flex-[1.5] rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
            >
              {saving
                ? tr("omnichannel.savingPolicyBtn")
                : editingRule
                  ? tr("omnichannel.savePolicyChangesBtn")
                  : tr("omnichannel.activatePolicyBtn")}
            </button>
          </div>
        </form>
      </DetailDrawer>

      {/* Delete Rule Confirmation Modal */}
      {deleteTarget && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4 backdrop-blur-[2px]"
          role="dialog"
          aria-modal="true"
          onClick={() => {
            if (busyId !== deleteTarget.id) setDeleteTarget(null);
          }}
        >
          <div
            className="w-full max-w-md rounded-2xl border border-[#E2E8F0] bg-white p-5 shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <h3 className="text-[15px] font-bold text-[#0F172A]">{tr("omnichannel.deleteRuleTitle")}</h3>
            <p className="mt-1.5 text-[12.5px] text-[#64748B]">
              <strong>{deleteTarget.rule_name}</strong> ({deleteTarget.scope_label}) —{" "}
              {tr("omnichannel.deleteRuleDesc")}
            </p>
            <div className="mt-5 flex justify-end gap-2">
              <button
                type="button"
                disabled={busyId === deleteTarget.id}
                onClick={() => setDeleteTarget(null)}
                className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-4 text-[12.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
              >
                {tr("omnichannel.disconnectCancelBtn")}
              </button>
              <button
                type="button"
                disabled={busyId === deleteTarget.id}
                onClick={() => void handleDeleteConfirmed()}
                className="h-9 rounded-xl bg-[#DC2626] px-4 text-[12.5px] font-semibold text-white hover:bg-[#B91C1C] disabled:opacity-60"
              >
                {tr("omnichannel.deleteConfirmBtn")}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
