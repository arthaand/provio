"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertCircle, Check, Loader2, Plus, RefreshCw, Search, ShieldCheck, X } from "lucide-react";
import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import {
  ConfirmDialog,
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { useApprovalPolicy } from "@/features/settings/approval-api";
import { useWarehouses } from "@/features/stock/queries";
import { api, errorMessage } from "@/lib/api/client";
import { useCan, useSession } from "@/lib/auth/session";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { cn, formatNumber } from "@/lib/utils/format";

type AdjustmentType =
  | "CORRECTION"
  | "RECOUNT_GAIN"
  | "FOUND"
  | "RECOUNT_LOSS"
  | "DAMAGE"
  | "EXPIRED_WRITEOFF";

type StockAdjustmentItem = {
  id: string;
  adjustment_no: string;
  warehouse_id: string;
  warehouse_code: string;
  warehouse_name: string;
  variant_id: string;
  sku: string;
  product_name: string;
  variant_name: string;
  adjustment_type: AdjustmentType;
  system_qty: number;
  adjusted_qty: number;
  delta_qty: number;
  unit_cost: number;
  value_impact: number;
  reason: string;
  decision_note: string;
  status: "PENDING_APPROVAL" | "APPLIED" | "REJECTED";
  requested_by: string;
  requested_by_id: string;
  approved_by: string;
  ledger_entry_id: string;
  requested_at: string;
  approved_at: string | null;
  applied_at: string | null;
};

type InventoryLookupRow = {
  id: string;
  sku: string;
  parent_sku: string;
  product_name: string;
  variant: string;
  warehouse_id: string;
  warehouse: string;
  physical_stock: number;
  reserved_stock: number;
  damaged_stock: number;
  available_stock: number;
  cost_price: number;
};

const TYPE_LABELS: Record<AdjustmentType, string> = {
  CORRECTION: "Count Correction",
  RECOUNT_GAIN: "Surplus / Recount Gain",
  FOUND: "Found Stock",
  RECOUNT_LOSS: "Shrinkage / Loss",
  DAMAGE: "Warehouse Damage",
  EXPIRED_WRITEOFF: "Inventory Write-Off",
};

function formatDateTime(iso: string | null | undefined): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString("id-ID", {
    day: "2-digit",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function StockAdjustmentView() {
  const qc = useQueryClient();
  const me = useSession();
  const canRead = useCan("inventory:read");
  const canWrite = useCan("inventory:write");
  const canApprove = useCan("reconciliation:approve");
  const policy = useApprovalPolicy("STOCK_ADJUSTMENT");

  const warehousesQuery = useWarehouses();
  const warehouses = useMemo(
    () => (warehousesQuery.data ?? []).filter((w) => w.status === "ACTIVE"),
    [warehousesQuery.data],
  );

  const adjustmentsQuery = useQuery({
    queryKey: ["stock-adjustments"],
    queryFn: () => api<{ items: StockAdjustmentItem[] }>("/stock-adjustments", { query: { limit: 200 } }),
    enabled: canRead,
  });
  const rows = useMemo(() => adjustmentsQuery.data?.items ?? [], [adjustmentsQuery.data]);

  const [selectedRow, setSelectedRow] = useState<StockAdjustmentItem | null>(null);
  const [approvalTarget, setApprovalTarget] = useState<{
    row: StockAdjustmentItem;
    decision: "APPLIED" | "REJECTED";
  } | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [warehouseId, setWarehouseId] = useState("");
  const [skuInput, setSkuInput] = useState("");
  const [debouncedSku, setDebouncedSku] = useState("");
  const [pickedItem, setPickedItem] = useState<InventoryLookupRow | null>(null);
  const [adjType, setAdjType] = useState<AdjustmentType>("CORRECTION");
  const [adjustedQtyText, setAdjustedQtyText] = useState("0");
  const [reason, setReason] = useState("");
  const [toast, setToast] = useState<{ tone: "success" | "error"; text: string } | null>(null);

  useEffect(() => {
    if (!warehouseId && warehouses.length > 0) {
      setWarehouseId(warehouses[0].id);
    }
  }, [warehouseId, warehouses]);

  useEffect(() => {
    const t = setTimeout(() => setDebouncedSku(skuInput.trim()), 200);
    return () => clearTimeout(t);
  }, [skuInput]);

  const lookupQuery = useQuery({
    queryKey: ["inventory-intelligence", "adj-lookup", debouncedSku],
    queryFn: () =>
      api<{ items: InventoryLookupRow[] }>("/inventory/intelligence", {
        query: { q: debouncedSku, limit: 25 },
      }),
    enabled: createOpen && canRead,
  });

  const candidateSkus = useMemo(() => {
    const raw = lookupQuery.data?.items ?? [];
    // Prefer row matching the selected warehouse when multiple warehouse balances exist for one SKU.
    const bySku = new Map<string, InventoryLookupRow>();
    for (const item of raw) {
      const key = item.sku.toUpperCase();
      const existing = bySku.get(key);
      if (!existing) {
        bySku.set(key, item);
      } else if (warehouseId && item.warehouse_id === warehouseId && existing.warehouse_id !== warehouseId) {
        bySku.set(key, item);
      }
    }
    return Array.from(bySku.values());
  }, [lookupQuery.data, warehouseId]);

  const matchedItem = useMemo(() => {
    const norm = skuInput.trim().toUpperCase();
    if (!norm) return null;
    if (pickedItem && pickedItem.sku.toUpperCase() === norm) {
      if (!warehouseId || !pickedItem.warehouse_id || pickedItem.warehouse_id === warehouseId) {
        return pickedItem;
      }
    }
    return candidateSkus.find((x) => x.sku.toUpperCase() === norm) ?? null;
  }, [skuInput, pickedItem, candidateSkus, warehouseId]);

  const currentSystemQty = useMemo(() => {
    if (!matchedItem) return null;
    if (warehouseId && matchedItem.warehouse_id && matchedItem.warehouse_id !== warehouseId) {
      return 0;
    }
    return matchedItem.physical_stock;
  }, [matchedItem, warehouseId]);

  const parsedAdjustedQty = useMemo(() => {
    if (adjustedQtyText.trim() === "") return NaN;
    const n = Number(adjustedQtyText);
    return Number.isInteger(n) && n >= 0 ? n : NaN;
  }, [adjustedQtyText]);

  const previewDelta =
    currentSystemQty !== null && !Number.isNaN(parsedAdjustedQty) ? parsedAdjustedQty - currentSystemQty : null;

  async function invalidateInventoryQueries() {
    await Promise.all([
      qc.invalidateQueries({ queryKey: ["stock-adjustments"] }),
      qc.invalidateQueries({ queryKey: ["inventory-ledger"] }),
      qc.invalidateQueries({ queryKey: ["inventory-intelligence"] }),
      qc.invalidateQueries({ queryKey: ["inventory-balances"] }),
    ]);
  }

  const createMutation = useMutation({
    mutationFn: (body: {
      warehouse_id: string;
      sku: string;
      adjustment_type: AdjustmentType;
      adjusted_qty: number;
      reason: string;
    }) => api<StockAdjustmentItem>("/stock-adjustments", { method: "POST", body }),
    onSuccess: async (created) => {
      await invalidateInventoryQueries();
      setCreateOpen(false);
      setSkuInput("");
      setPickedItem(null);
      setAdjustedQtyText("0");
      setReason("");
      if (created.status === "APPLIED") {
        setToast({
          tone: "success",
          text: `${created.adjustment_no} (${created.sku}) langsung diposting ke Ledger (${created.system_qty} → ${created.adjusted_qty} pcs) & disinkronkan ke channel.`,
        });
      } else {
        setToast({
          tone: "success",
          text: `Pengajuan ${created.adjustment_no} (${created.sku}) berhasil disimpan. Klik tombol Approve pada tabel untuk memposting ke Ledger & sinkronisasi ke Loopa.`,
        });
      }
    },
    onError: (err) => {
      setToast({ tone: "error", text: errorMessage(err) });
    },
  });

  const decisionMutation = useMutation({
    mutationFn: ({
      id,
      decision,
      note,
    }: {
      id: string;
      decision: "APPLIED" | "REJECTED";
      note: string;
    }) =>
      api<StockAdjustmentItem>(`/stock-adjustments/${id}/${decision === "APPLIED" ? "approve" : "reject"}`, {
        method: "POST",
        body: { note },
      }),
    onSuccess: async (updated, vars) => {
      await invalidateInventoryQueries();
      setApprovalTarget(null);
      if (selectedRow?.id === updated.id) {
        setSelectedRow(updated);
      }
      if (vars.decision === "APPLIED") {
        setToast({
          tone: "success",
          text: `${updated.adjustment_no} disetujui! Stok ${updated.sku} berubah ${updated.system_qty} → ${updated.adjusted_qty} pcs & sinkronisasi stok ke Loopa telah dipicu.`,
        });
      } else {
        setToast({
          tone: "success",
          text: `Pengajuan ${updated.adjustment_no} (${updated.sku}) telah ditolak.`,
        });
      }
    },
    onError: (err) => {
      setApprovalTarget(null);
      setToast({ tone: "error", text: errorMessage(err) });
    },
  });

  function submitRequest(e: React.FormEvent) {
    e.preventDefault();
    const chosenSku = skuInput.trim();
    if (!chosenSku) {
      setToast({ tone: "error", text: "Kode SKU wajib diisi." });
      return;
    }
    if (Number.isNaN(parsedAdjustedQty) || parsedAdjustedQty < 0) {
      setToast({ tone: "error", text: "Hasil hitung fisik baru harus berupa angka bulat minimal 0." });
      return;
    }
    createMutation.mutate({
      warehouse_id: warehouseId,
      sku: chosenSku,
      adjustment_type: adjType,
      adjusted_qty: parsedAdjustedQty,
      reason: reason.trim(),
    });
  }

  const columns: TableColumn<StockAdjustmentItem>[] = [
    {
      key: "adjustmentNo",
      header: "Adjustment No",
      sortValue: (r) => r.adjustment_no,
      csvValue: (r) => r.adjustment_no,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.adjustment_no}</p>
          <p className="text-[11px] text-[#64748B]">{formatDateTime(r.requested_at)}</p>
        </div>
      ),
    },
    {
      key: "sku",
      header: "Produk, SKU & Gudang",
      sortValue: (r) => r.sku,
      csvValue: (r) => `${r.sku} - ${r.product_name} (${r.warehouse_code})`,
      render: (r) => (
        <div className="max-w-[300px]">
          <p className="font-mono text-[12.5px] font-semibold text-[#0F172A]">{r.sku}</p>
          {r.product_name && (
            <p className="line-clamp-1 text-[11.5px] font-medium text-[#334155]" title={r.product_name}>
              {r.product_name}
              {r.variant_name && r.variant_name !== "Default" ? ` · ${r.variant_name}` : ""}
            </p>
          )}
          <p className="text-[11px] text-[#64748B]">
            {r.warehouse_code} · {TYPE_LABELS[r.adjustment_type] ?? r.adjustment_type}
          </p>
        </div>
      ),
    },
    {
      key: "systemQty",
      header: "System → Adjusted",
      align: "right",
      csvValue: (r) => `${r.system_qty} -> ${r.adjusted_qty}`,
      render: (r) => (
        <span className="font-medium">
          {formatNumber(r.system_qty)} → <strong>{formatNumber(r.adjusted_qty)}</strong>
        </span>
      ),
    },
    {
      key: "deltaQty",
      header: "Variance & Value",
      align: "right",
      sortValue: (r) => r.delta_qty,
      csvValue: (r) => r.delta_qty,
      render: (r) => (
        <div>
          <p className={cn("font-bold", r.delta_qty >= 0 ? "text-[#059669]" : "text-[#DC2626]")}>
            {r.delta_qty >= 0 ? `+${formatNumber(r.delta_qty)}` : formatNumber(r.delta_qty)} unit
          </p>
          <p className="text-[11px] text-[#64748B]">{formatIDR(r.value_impact)}</p>
        </div>
      ),
    },
    {
      key: "requestedBy",
      header: "Approval Chain",
      csvValue: (r) => `${r.requested_by} / ${r.approved_by || "Pending"}`,
      render: (r) => (
        <div className="text-[12px]">
          <p className="font-medium text-[#0F172A]">Req: {r.requested_by || "—"}</p>
          <p className="text-[#64748B]">
            App: {r.approved_by || (r.status === "PENDING_APPROVAL" ? "Menunggu Persetujuan" : "—")}
          </p>
        </div>
      ),
    },
    {
      key: "status",
      header: "Status",
      sortValue: (r) => r.status,
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} />,
    },
    {
      key: "actions",
      header: "Workflow",
      align: "right",
      render: (r) => {
        if (r.status !== "PENDING_APPROVAL") {
          return (
            <span className="text-[11.5px] text-[#64748B]">
              {r.status === "APPLIED" ? "Teraudit di Ledger" : "Ditolak"}
            </span>
          );
        }
        if (!canApprove) {
          return <span className="text-[11px] text-[#64748B]">Butuh izin approve</span>;
        }
        const blockedByDualControl = policy.separate_approver && r.requested_by_id === me.user_id;
        return (
          <div className="inline-flex items-center gap-1.5" onClick={(e) => e.stopPropagation()}>
            <button
              type="button"
              disabled={blockedByDualControl || decisionMutation.isPending}
              title={
                blockedByDualControl
                  ? "Dual-Control aktif di Settings > Approval: harus disetujui oleh user lain"
                  : "Setujui & posting perubahan stok ke Ledger + sinkronkan ke Loopa"
              }
              onClick={() => setApprovalTarget({ row: r, decision: "APPLIED" })}
              className="inline-flex items-center gap-1 rounded-lg bg-[#DCFCE7] px-2.5 py-1 text-[11.5px] font-semibold text-[#15803D] hover:bg-[#BBF7D0] disabled:cursor-not-allowed disabled:opacity-50"
            >
              <Check className="h-3.5 w-3.5" />
              <span>Approve</span>
            </button>
            <button
              type="button"
              disabled={decisionMutation.isPending}
              onClick={() => setApprovalTarget({ row: r, decision: "REJECTED" })}
              className="inline-flex items-center gap-1 rounded-lg bg-[#FEE2E2] px-2.5 py-1 text-[11.5px] font-semibold text-[#B91C1C] hover:bg-[#FECACA] disabled:cursor-not-allowed disabled:opacity-50"
            >
              <X className="h-3.5 w-3.5" />
              <span>Reject</span>
            </button>
          </div>
        );
      },
    },
  ];

  const policyLabel = !policy.enabled
    ? "Auto-Post"
    : policy.separate_approver
      ? "Dual-Control"
      : "1-Step Approval";
  const policySubtext = !policy.enabled
    ? "Langsung masuk ledger saat diajukan"
    : policy.separate_approver
      ? "Approver wajib berbeda user"
      : "Wajib klik Approve sebelum masuk ledger";

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="INVENTORY · LEDGER-BACKED ADJUSTMENT WORKFLOW"
        title="Stock Adjustment & Write-Off"
        description="Penyesuaian selisih stok fisik, kerusakan gudang, dan penghapusan buku (write-off) tercatat permanen di PostgreSQL Immutable Ledger serta otomatis memicu sinkronisasi stok ke Loopa."
        actions={
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => adjustmentsQuery.refetch()}
              disabled={adjustmentsQuery.isFetching}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC] disabled:opacity-50"
            >
              <RefreshCw className={cn("h-3.5 w-3.5", adjustmentsQuery.isFetching && "animate-spin")} />
              <span>Refresh</span>
            </button>
            {canWrite && (
              <button
                type="button"
                onClick={() => {
                  setToast(null);
                  setCreateOpen(true);
                }}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
              >
                <Plus className="h-4 w-4" />
                <span>Request Stock Adjustment</span>
              </button>
            )}
          </div>
        }
      />

      {toast && (
        <div
          className={cn(
            "flex items-center justify-between gap-3 rounded-xl border px-4 py-2.5 text-[13px] font-medium",
            toast.tone === "error"
              ? "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]"
              : "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]",
          )}
        >
          <div className="flex items-center gap-2">
            {toast.tone === "error" && <AlertCircle className="h-4 w-4 shrink-0" />}
            <span>{toast.text}</span>
          </div>
          <button type="button" onClick={() => setToast(null)} className="shrink-0 text-xs underline">
            Tutup
          </button>
        </div>
      )}

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label="Pending Approval"
          value={formatNumber(rows.filter((x) => x.status === "PENDING_APPROVAL").length)}
          tone="amber"
        />
        <EnterpriseKpiCard
          label="Applied Adjustments"
          value={formatNumber(rows.filter((x) => x.status === "APPLIED").length)}
          tone="emerald"
          icon={<ShieldCheck className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Rejected Requests"
          value={formatNumber(rows.filter((x) => x.status === "REJECTED").length)}
        />
        <EnterpriseKpiCard
          label="Approval Policy"
          value={policyLabel}
          subtext={policySubtext}
        />
      </div>

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(r) => r.id}
        isLoading={adjustmentsQuery.isLoading}
        onRowClick={(r) => setSelectedRow(r)}
        searchMatcher={(r, q) =>
          r.adjustment_no.toLowerCase().includes(q) ||
          r.sku.toLowerCase().includes(q) ||
          r.product_name.toLowerCase().includes(q) ||
          r.variant_name.toLowerCase().includes(q) ||
          r.reason.toLowerCase().includes(q)
        }
        exportFilename="provio-stock-adjustments.csv"
      />

      <ConfirmDialog
        open={!!approvalTarget}
        onClose={() => !decisionMutation.isPending && setApprovalTarget(null)}
        title={
          approvalTarget?.decision === "APPLIED"
            ? `Setujui & Posting ${approvalTarget.row.adjustment_no}`
            : `Tolak ${approvalTarget?.row.adjustment_no}`
        }
        description={
          approvalTarget?.decision === "APPLIED"
            ? `Stok SKU ${approvalTarget.row.sku} di gudang ${approvalTarget.row.warehouse_code} akan disesuaikan (${approvalTarget.row.system_qty} → ${approvalTarget.row.adjusted_qty}, selisih ${approvalTarget.row.delta_qty >= 0 ? `+${approvalTarget.row.delta_qty}` : approvalTarget.row.delta_qty} unit), dicatat ke Immutable Ledger, dan otomatis disinkronkan ke Loopa.`
            : `Pengajuan ${approvalTarget?.row.adjustment_no} untuk SKU ${approvalTarget?.row.sku} akan ditolak tanpa mengubah saldo stok.`
        }
        confirmLabel={
          decisionMutation.isPending
            ? "Memproses..."
            : approvalTarget?.decision === "APPLIED"
              ? "Approve & Post to Ledger"
              : "Reject Request"
        }
        tone={approvalTarget?.decision === "REJECTED" ? "danger" : "primary"}
        requireNote={approvalTarget?.decision === "REJECTED"}
        notePlaceholder={
          approvalTarget?.decision === "REJECTED"
            ? "Wajib isi alasan penolakan..."
            : "Catatan persetujuan (opsional)..."
        }
        onConfirm={(note) => {
          if (!approvalTarget || decisionMutation.isPending) return;
          decisionMutation.mutate({
            id: approvalTarget.row.id,
            decision: approvalTarget.decision,
            note,
          });
        }}
      />

      <DetailDrawer
        open={!!selectedRow}
        onClose={() => setSelectedRow(null)}
        title={selectedRow?.adjustment_no ?? ""}
        subtitle={selectedRow ? `${selectedRow.sku} · ${selectedRow.warehouse_name} (${selectedRow.warehouse_code})` : ""}
      >
        {selectedRow && (
          <div className="space-y-4 text-[13px]">
            <div className="flex items-center justify-between rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] p-3">
              <div>
                <p className="text-[11px] font-semibold uppercase text-[#64748B]">Status Dokumen</p>
                <div className="mt-1">
                  <EnterpriseStatusBadge status={selectedRow.status} />
                </div>
              </div>
              <div className="text-right">
                <p className="text-[11px] font-semibold uppercase text-[#64748B]">Perubahan Stok</p>
                <p className="mt-0.5 text-[15px] font-bold text-[#0F172A]">
                  {formatNumber(selectedRow.system_qty)} → {formatNumber(selectedRow.adjusted_qty)} pcs (
                  <span className={selectedRow.delta_qty >= 0 ? "text-[#059669]" : "text-[#DC2626]"}>
                    {selectedRow.delta_qty >= 0 ? `+${formatNumber(selectedRow.delta_qty)}` : formatNumber(selectedRow.delta_qty)}
                  </span>
                  )
                </p>
              </div>
            </div>

            <div className="space-y-2 rounded-xl border border-[#E2E8F0] p-3.5">
              <div>
                <p className="text-[11px] text-[#64748B]">Produk & Variasi</p>
                <p className="font-semibold text-[#0F172A]">
                  {selectedRow.product_name || "—"}
                  {selectedRow.variant_name && selectedRow.variant_name !== "Default"
                    ? ` (${selectedRow.variant_name})`
                    : ""}
                </p>
              </div>
              <div className="grid grid-cols-2 gap-3 pt-1">
                <div>
                  <p className="text-[11px] text-[#64748B]">Tipe Penyesuaian</p>
                  <p className="font-medium text-[#0F172A]">
                    {TYPE_LABELS[selectedRow.adjustment_type] ?? selectedRow.adjustment_type}
                  </p>
                </div>
                <div>
                  <p className="text-[11px] text-[#64748B]">Dampak Nilai (HPP)</p>
                  <p className="font-medium text-[#0F172A]">{formatIDR(selectedRow.value_impact)}</p>
                </div>
                <div>
                  <p className="text-[11px] text-[#64748B]">Diajukan Oleh</p>
                  <p className="font-medium text-[#0F172A]">{selectedRow.requested_by || "—"}</p>
                  <p className="text-[11px] text-[#64748B]">{formatDateTime(selectedRow.requested_at)}</p>
                </div>
                <div>
                  <p className="text-[11px] text-[#64748B]">Diputuskan Oleh</p>
                  <p className="font-medium text-[#0F172A]">{selectedRow.approved_by || "—"}</p>
                  <p className="text-[11px] text-[#64748B]">{formatDateTime(selectedRow.approved_at)}</p>
                </div>
              </div>
              <div className="pt-1">
                <p className="text-[11px] text-[#64748B]">Alasan & Bukti Investigasi</p>
                <p className="mt-0.5 rounded-lg bg-[#F8FAFC] p-2.5 text-[#0F172A]">{selectedRow.reason}</p>
              </div>
              {selectedRow.decision_note && (
                <div className="pt-1">
                  <p className="text-[11px] text-[#64748B]">Catatan Keputusan</p>
                  <p className="mt-0.5 rounded-lg bg-[#F8FAFC] p-2.5 text-[#0F172A]">{selectedRow.decision_note}</p>
                </div>
              )}
              {selectedRow.ledger_entry_id && (
                <div className="pt-1">
                  <p className="text-[11px] text-[#64748B]">Immutable Ledger Entry ID</p>
                  <p className="font-mono text-[12px] text-[#0F172A]">{selectedRow.ledger_entry_id}</p>
                </div>
              )}
            </div>
          </div>
        )}
      </DetailDrawer>

      <DetailDrawer
        open={createOpen}
        onClose={() => !createMutation.isPending && setCreateOpen(false)}
        title="Buat Pengajuan Stock Adjustment"
        subtitle={
          policy.enabled
            ? "Pengajuan tersimpan sebagai PENDING_APPROVAL hingga disetujui (dapat diatur di Settings > Approval)"
            : "Approval dinonaktifkan: pengajuan akan langsung diposting ke Ledger & disinkronkan ke Loopa"
        }
      >
        <form onSubmit={submitRequest} className="space-y-4">
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#0F172A]">Gudang *</label>
            <select
              required
              value={warehouseId}
              onChange={(e) => setWarehouseId(e.target.value)}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
            >
              {warehouses.length === 0 ? (
                <option value="">Memuat gudang...</option>
              ) : (
                warehouses.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.code} — {w.name}
                  </option>
                ))
              )}
            </select>
          </div>

          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#0F172A]">
              Cari / Masukkan Kode SKU *
            </label>
            <div className="relative">
              <Search className="pointer-events-none absolute left-3 top-3 h-4 w-4 text-[#64748B]" />
              <input
                required
                value={skuInput}
                onChange={(e) => {
                  setSkuInput(e.target.value);
                  if (pickedItem && pickedItem.sku.toUpperCase() !== e.target.value.trim().toUpperCase()) {
                    setPickedItem(null);
                  }
                }}
                placeholder="Contoh: SKU-DASIXO4BZP-02HI atau nama produk..."
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white pl-9 pr-3 font-mono text-[13px]"
              />
            </div>

            {matchedItem ? (
              <div className="mt-2 rounded-xl border border-[#BFDBFE] bg-[#EFF6FF] p-3 text-[12px]">
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <p className="font-mono font-bold text-[#1E3A8A]">{matchedItem.sku}</p>
                    <p className="font-medium text-[#1E40AF]">
                      {matchedItem.product_name}
                      {matchedItem.variant && matchedItem.variant !== "Default" ? ` · ${matchedItem.variant}` : ""}
                    </p>
                  </div>
                  <span className="shrink-0 rounded-lg bg-white px-2 py-0.5 font-semibold text-[#1D4ED8] shadow-xs">
                    On-Hand: {formatNumber(currentSystemQty ?? 0)} pcs
                  </span>
                </div>
                <p className="mt-1 text-[11px] text-[#3B82F6]">
                  Reserved: {formatNumber(matchedItem.reserved_stock)} · Available:{" "}
                  {formatNumber(matchedItem.available_stock)} · HPP: {formatIDR(matchedItem.cost_price)}
                </p>
              </div>
            ) : (
              skuInput.trim().length > 0 &&
              candidateSkus.length > 0 && (
                <div className="mt-1.5 max-h-48 overflow-y-auto rounded-xl border border-[#E2E8F0] bg-white shadow-sm">
                  {candidateSkus.slice(0, 10).map((item) => (
                    <button
                      key={`${item.id}-${item.warehouse_id}`}
                      type="button"
                      onClick={() => {
                        setSkuInput(item.sku);
                        setPickedItem(item);
                        const sys =
                          warehouseId && item.warehouse_id && item.warehouse_id !== warehouseId
                            ? 0
                            : item.physical_stock;
                        setAdjustedQtyText(String(sys));
                      }}
                      className="flex w-full items-center justify-between gap-2 border-b border-[#F1F5F9] px-3 py-2 text-left text-[12px] last:border-b-0 hover:bg-[#F8FAFC]"
                    >
                      <div className="min-w-0">
                        <p className="truncate font-mono font-semibold text-[#0F172A]">{item.sku}</p>
                        <p className="truncate text-[11px] text-[#64748B]">
                          {item.product_name}
                          {item.variant && item.variant !== "Default" ? ` · ${item.variant}` : ""}
                        </p>
                      </div>
                      <span className="shrink-0 font-mono text-[11.5px] font-bold text-[#0F172A]">
                        {formatNumber(
                          warehouseId && item.warehouse_id && item.warehouse_id !== warehouseId
                            ? 0
                            : item.physical_stock,
                        )}{" "}
                        pcs
                      </span>
                    </button>
                  ))}
                </div>
              )
            )}
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#0F172A]">Tipe Penyesuaian</label>
              <select
                value={adjType}
                onChange={(e) => setAdjType(e.target.value as AdjustmentType)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                <option value="CORRECTION">Count Correction (±)</option>
                <option value="RECOUNT_GAIN">Surplus / Recount Gain (+)</option>
                <option value="FOUND">Found Stock (+)</option>
                <option value="RECOUNT_LOSS">Shrinkage / Loss (-)</option>
                <option value="DAMAGE">Warehouse Damage (-)</option>
                <option value="EXPIRED_WRITEOFF">Inventory Write-Off (-)</option>
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#0F172A]">
                Hasil Hitung Fisik Baru *
              </label>
              <input
                type="number"
                min={0}
                step={1}
                required
                value={adjustedQtyText}
                onChange={(e) => setAdjustedQtyText(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              />
            </div>
          </div>

          {previewDelta !== null && (
            <div className="flex items-center justify-between rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] px-3 py-2 text-[12px]">
              <span className="text-[#475569]">
                Estimasi Perubahan: <strong>{formatNumber(currentSystemQty ?? 0)}</strong> →{" "}
                <strong>{formatNumber(parsedAdjustedQty)}</strong> pcs
              </span>
              <span
                className={cn(
                  "font-bold",
                  previewDelta > 0
                    ? "text-[#059669]"
                    : previewDelta < 0
                      ? "text-[#DC2626]"
                      : "text-[#64748B]",
                )}
              >
                {previewDelta > 0 ? `+${formatNumber(previewDelta)}` : formatNumber(previewDelta)} unit
              </span>
            </div>
          )}

          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#0F172A]">
              Alasan & Bukti Investigasi *
            </label>
            <textarea
              required
              rows={3}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              placeholder="Jelaskan penyebab selisih & nomor berita acara gudang..."
              className="w-full rounded-xl border border-[#CBD5E1] bg-white p-3 text-[13px]"
            />
          </div>

          <button
            type="submit"
            disabled={createMutation.isPending || warehouses.length === 0}
            className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC] disabled:cursor-not-allowed disabled:opacity-50"
          >
            {createMutation.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            <span>{policy.enabled ? "Kirim untuk Approval" : "Simpan & Posting ke Ledger"}</span>
          </button>

          <p className="text-center text-[11.5px] text-[#64748B]">
            Kebijakan persetujuan dapat diatur di{" "}
            <Link href="/settings" className="font-semibold text-[#007AFF] hover:underline">
              Settings &gt; Approval
            </Link>
            .
          </p>
        </form>
      </DetailDrawer>
    </div>
  );
}
