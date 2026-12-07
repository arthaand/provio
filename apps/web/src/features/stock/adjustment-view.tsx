"use client";

import { Check, Plus, ShieldCheck, X } from "lucide-react";
import { useState } from "react";
import {
  ConfirmDialog,
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import {
  formatIDR,
  INITIAL_ADJUSTMENTS,
  type StockAdjustmentRecord,
} from "@/lib/enterprise/mock-data";
import { usePurchaseStore } from "@/lib/enterprise/purchase-store";
import { cn, formatNumber } from "@/lib/utils/format";

export function StockAdjustmentView() {
  const { centralInventory } = usePurchaseStore();
  const [rows, setRows] = useState<StockAdjustmentRecord[]>(INITIAL_ADJUSTMENTS);
  const [approvalTarget, setApprovalTarget] = useState<{
    row: StockAdjustmentRecord;
    decision: "APPLIED" | "REJECTED";
  } | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [sku, setSku] = useState("");
  const [adjType, setAdjType] = useState<StockAdjustmentRecord["type"]>("CORRECTION");
  const [adjustedQty, setAdjustedQty] = useState(0);
  const [reason, setReason] = useState("");
  const [toast, setToast] = useState<string | null>(null);

  function submitRequest(e: React.FormEvent) {
    e.preventDefault();
    const chosenSku = sku.trim() || centralInventory[0]?.sku;
    if (!chosenSku) return;
    const target = centralInventory.find((s) => s.sku === chosenSku);
    const sysQty = target?.physicalStock ?? 0;
    const delta = adjustedQty - sysQty;
    const rec: StockAdjustmentRecord = {
      id: `adj-${Date.now()}`,
      adjustmentNo: `ADJ-${new Date().getFullYear()}${String(new Date().getMonth() + 1).padStart(2, "0")}-${String(rows.length + 1).padStart(4, "0")}`,
      sku: target?.sku ?? chosenSku,
      productName: target?.productName ?? chosenSku,
      warehouse: target?.warehouse ?? "—",
      type: adjType,
      systemQty: sysQty,
      adjustedQty,
      deltaQty: delta,
      valueImpact: delta * (target?.costPrice ?? 0),
      reason: reason.trim() || "Koreksi selisih audit fisik gudang",
      requestedBy: "Operator Gudang",
      approvedBy: null,
      status: "PENDING_APPROVAL",
      createdAt: "Baru saja",
    };
    setRows((prev) => [rec, ...prev]);
    setCreateOpen(false);
    setReason("");
    setToast(`Pengajuan ${rec.adjustmentNo} dibuat dan menunggu persetujuan Manager (Dual-Control Approval).`);
  }

  const columns: TableColumn<StockAdjustmentRecord>[] = [
    {
      key: "adjustmentNo",
      header: "Adjustment No",
      sortValue: (r) => r.adjustmentNo,
      csvValue: (r) => r.adjustmentNo,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.adjustmentNo}</p>
          <p className="text-[11px] text-[#64748B]">{r.createdAt}</p>
        </div>
      ),
    },
    {
      key: "sku",
      header: "SKU & Warehouse",
      sortValue: (r) => r.sku,
      csvValue: (r) => `${r.sku} (${r.warehouse})`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-semibold text-[#0F172A]">{r.sku}</p>
          <p className="text-[11.5px] text-[#64748B]">{r.warehouse} · {r.type}</p>
        </div>
      ),
    },
    {
      key: "systemQty",
      header: "System → Adjusted",
      align: "right",
      csvValue: (r) => `${r.systemQty} -> ${r.adjustedQty}`,
      render: (r) => (
        <span className="font-medium">
          {formatNumber(r.systemQty)} → <strong>{formatNumber(r.adjustedQty)}</strong>
        </span>
      ),
    },
    {
      key: "deltaQty",
      header: "Variance & Value",
      align: "right",
      sortValue: (r) => r.deltaQty,
      csvValue: (r) => r.deltaQty,
      render: (r) => (
        <div>
          <p className={cn("font-bold", r.deltaQty >= 0 ? "text-[#059669]" : "text-[#DC2626]")}>
            {r.deltaQty >= 0 ? `+${r.deltaQty}` : r.deltaQty} unit
          </p>
          <p className="text-[11px] text-[#64748B]">{formatIDR(r.valueImpact)}</p>
        </div>
      ),
    },
    {
      key: "requestedBy",
      header: "Approval Chain",
      csvValue: (r) => `${r.requestedBy} / ${r.approvedBy ?? "Pending"}`,
      render: (r) => (
        <div className="text-[12px]">
          <p className="font-medium text-[#0F172A]">Req: {r.requestedBy}</p>
          <p className="text-[#64748B]">App: {r.approvedBy ?? "Menunggu Manager"}</p>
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
      render: (r) =>
        r.status === "PENDING_APPROVAL" ? (
          <div className="inline-flex gap-1.5" onClick={(e) => e.stopPropagation()}>
            <button
              type="button"
              onClick={() => setApprovalTarget({ row: r, decision: "APPLIED" })}
              className="inline-flex items-center gap-1 rounded-lg bg-[#DCFCE7] px-2.5 py-1 text-[11.5px] font-semibold text-[#15803D] hover:bg-[#BBF7D0]"
            >
              <Check className="h-3.5 w-3.5" />
              <span>Approve</span>
            </button>
            <button
              type="button"
              onClick={() => setApprovalTarget({ row: r, decision: "REJECTED" })}
              className="inline-flex items-center gap-1 rounded-lg bg-[#FEE2E2] px-2.5 py-1 text-[11.5px] font-semibold text-[#B91C1C] hover:bg-[#FECACA]"
            >
              <X className="h-3.5 w-3.5" />
              <span>Reject</span>
            </button>
          </div>
        ) : (
          <span className="text-[11.5px] text-[#64748B]">Teraudit</span>
        ),
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="INVENTORY · DUAL-CONTROL APPROVAL WORKFLOW"
        title="Stock Adjustment & Write-Off"
        description="Penyesuaian selisih stok, kerusakan, dan penghapusan buku (write-off) wajib melewati alur persetujuan dua pihak (Requester ≠ Approver)."
        actions={
          <button
            type="button"
            onClick={() => setCreateOpen(true)}
            className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
          >
            <Plus className="h-4 w-4" />
            <span>Request Stock Adjustment</span>
          </button>
        }
      />

      {toast && (
        <div className="flex items-center justify-between rounded-xl border border-[#BBF7D0] bg-[#F0FDF4] px-4 py-2.5 text-[13px] font-medium text-[#166534]">
          <span>{toast}</span>
          <button type="button" onClick={() => setToast(null)} className="text-xs underline">
            Tutup
          </button>
        </div>
      )}

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard label="Pending Approval" value={formatNumber(rows.filter((x) => x.status === "PENDING_APPROVAL").length)} tone="amber" />
        <EnterpriseKpiCard label="Applied Adjustments" value={formatNumber(rows.filter((x) => x.status === "APPLIED").length)} tone="emerald" icon={<ShieldCheck className="h-4 w-4" />} />
        <EnterpriseKpiCard label="Rejected Requests" value={formatNumber(rows.filter((x) => x.status === "REJECTED").length)} />
        <EnterpriseKpiCard label="Dual-Control Policy" value="Enforced" subtext="approved_by <> requested_by" />
      </div>

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(r) => r.id}
        searchMatcher={(r, q) => r.adjustmentNo.toLowerCase().includes(q) || r.sku.toLowerCase().includes(q)}
        exportFilename="sentrix-stock-adjustments.csv"
      />

      <ConfirmDialog
        open={!!approvalTarget}
        onClose={() => setApprovalTarget(null)}
        title={
          approvalTarget?.decision === "APPLIED"
            ? `Setujui & Posting ${approvalTarget.row.adjustmentNo}`
            : `Tolak ${approvalTarget?.row.adjustmentNo}`
        }
        description={`Perubahan sebesar ${approvalTarget?.row.deltaQty} unit pada SKU ${approvalTarget?.row.sku} akan dicatat permanen pada Immutable Ledger dan Audit Trail.`}
        confirmLabel={approvalTarget?.decision === "APPLIED" ? "Approve & Post to Ledger" : "Reject Request"}
        tone={approvalTarget?.decision === "REJECTED" ? "danger" : "primary"}
        requireNote
        onConfirm={(note) => {
          if (!approvalTarget) return;
          setRows((prev) =>
            prev.map((r) =>
              r.id === approvalTarget.row.id
                ? {
                    ...r,
                    status: approvalTarget.decision,
                    approvedBy: `Inventory Manager (${note.slice(0, 24)})`,
                  }
                : r,
            ),
          );
          setApprovalTarget(null);
          setToast("Keputusan persetujuan tercatat di inventory_audit_logs.");
        }}
      />

      <DetailDrawer
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title="Buat Pengajuan Stock Adjustment"
        subtitle="Pengajuan akan berstatus PENDING_APPROVAL hingga disetujui Inventory/Finance Manager"
      >
        <form onSubmit={submitRequest} className="space-y-4">
          <div>
            <label className="mb-1 block text-[12px] font-semibold">SKU *</label>
            <input
              required
              value={sku}
              onChange={(e) => setSku(e.target.value)}
              placeholder="Masukkan kode SKU..."
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px]"
            />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Tipe Penyesuaian</label>
              <select
                value={adjType}
                onChange={(e) => setAdjType(e.target.value as StockAdjustmentRecord["type"])}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                <option value="CORRECTION">Count Correction</option>
                <option value="RECOUNT_GAIN">Surplus / Found</option>
                <option value="RECOUNT_LOSS">Shrinkage / Loss</option>
                <option value="DAMAGE">Warehouse Damage</option>
                <option value="EXPIRED_WRITEOFF">Inventory Write-Off</option>
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Hasil Hitung Fisik Baru *</label>
              <input
                type="number"
                min={0}
                required
                value={adjustedQty}
                onChange={(e) => setAdjustedQty(Number(e.target.value))}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
              />
            </div>
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Alasan & Bukti Investigasi *</label>
            <textarea
              required
              rows={3}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              placeholder="Jelaskan penyebab selisih & nomor berita acara gudang..."
              className="w-full rounded-xl border border-[#CBD5E1] p-3 text-[13px]"
            />
          </div>
          <button
            type="submit"
            className="h-10 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC]"
          >
            Kirim untuk Approval
          </button>
        </form>
      </DetailDrawer>
    </div>
  );
}
