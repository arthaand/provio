"use client";

import { ArrowLeftRight, CheckCircle2, Plus, Truck } from "lucide-react";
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
  INITIAL_TRANSFERS,
  type StockTransferRecord,
} from "@/lib/enterprise/mock-data";
import { usePurchaseStore } from "@/lib/enterprise/purchase-store";
import { formatNumber } from "@/lib/utils/format";

export default function StockTransferPage() {
  const { centralInventory } = usePurchaseStore();
  const [rows, setRows] = useState<StockTransferRecord[]>(INITIAL_TRANSFERS);
  const [approveTarget, setApproveTarget] = useState<StockTransferRecord | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [sku, setSku] = useState("");
  const [src, setSrc] = useState("WH-01");
  const [dst, setDst] = useState("WH-02");
  const [qty, setQty] = useState(1);
  const [toast, setToast] = useState<string | null>(null);

  const columns: TableColumn<StockTransferRecord>[] = [
    {
      key: "transferNo",
      header: "Transfer Order",
      sortValue: (r) => r.transferNo,
      csvValue: (r) => r.transferNo,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.transferNo}</p>
          <p className="text-[11px] text-[#64748B]">{r.createdAt}</p>
        </div>
      ),
    },
    {
      key: "sku",
      header: "SKU & Product",
      sortValue: (r) => r.sku,
      csvValue: (r) => `${r.sku} - ${r.productName}`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-semibold text-[#0F172A]">{r.sku}</p>
          <p className="max-w-[200px] truncate text-[11.5px] text-[#64748B]">{r.productName}</p>
        </div>
      ),
    },
    {
      key: "route",
      header: "Source → Destination",
      csvValue: (r) => `${r.sourceWarehouse} -> ${r.targetWarehouse}`,
      render: (r) => (
        <span className="font-mono text-[12.5px] font-bold text-[#007AFF]">
          {r.sourceWarehouse} → {r.targetWarehouse}
        </span>
      ),
    },
    {
      key: "qty",
      header: "Qty",
      align: "right",
      sortValue: (r) => r.qty,
      csvValue: (r) => r.qty,
      render: (r) => <span className="font-bold">{formatNumber(r.qty)} unit</span>,
    },
    {
      key: "eta",
      header: "ETA / Approval",
      csvValue: (r) => r.eta,
      render: (r) => (
        <div>
          <p className="font-medium text-[#0F172A]">{r.eta}</p>
          <p className="text-[11px] text-[#64748B]">{r.approvedBy ? `App: ${r.approvedBy}` : `Req: ${r.requestedBy}`}</p>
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
      key: "action",
      header: "Workflow",
      align: "right",
      render: (r) =>
        r.status === "PENDING_APPROVAL" ? (
          <button
            type="button"
            onClick={() => setApproveTarget(r)}
            className="inline-flex items-center gap-1 rounded-lg bg-[#E6F2FF] px-2.5 py-1 text-[11.5px] font-semibold text-[#007AFF]"
          >
            <Truck className="h-3.5 w-3.5" />
            <span>Approve & Ship</span>
          </button>
        ) : r.status === "IN_TRANSIT" ? (
          <button
            type="button"
            onClick={() => {
              setRows((prev) => prev.map((x) => (x.id === r.id ? { ...x, status: "RECEIVED", eta: "Selesai" } : x)));
              setToast(`Transfer ${r.transferNo} diterima di ${r.targetWarehouse} (STOCK_TRANSFER_IN tercatat).`);
            }}
            className="inline-flex items-center gap-1 rounded-lg bg-[#DCFCE7] px-2.5 py-1 text-[11.5px] font-semibold text-[#15803D]"
          >
            <CheckCircle2 className="h-3.5 w-3.5" />
            <span>Confirm Receipt</span>
          </button>
        ) : (
          <span className="text-[11.5px] text-[#64748B]">Completed</span>
        ),
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="WAREHOUSE · INTER-WAREHOUSE LOGISTICS"
        title="Stock Transfer"
        description="Rebalancing stok antar-gudang dengan alur persetujuan, pelacakan In-Transit Stock, dan penerimaan atomik."
        actions={
          <button
            type="button"
            onClick={() => setCreateOpen(true)}
            className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
          >
            <Plus className="h-4 w-4" />
            <span>Create Stock Transfer</span>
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
        <EnterpriseKpiCard label="In-Transit Units" value={formatNumber(rows.filter((x) => x.status === "IN_TRANSIT").reduce((s, x) => s + x.qty, 0))} icon={<ArrowLeftRight className="h-4 w-4" />} />
        <EnterpriseKpiCard label="Received Transfers" value={formatNumber(rows.filter((x) => x.status === "RECEIVED").length)} tone="emerald" />
        <EnterpriseKpiCard label="Dual-Ledger Posting" value="OUT + IN Atomic" />
      </div>

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(r) => r.id}
        searchMatcher={(r, q) => r.transferNo.toLowerCase().includes(q) || r.sku.toLowerCase().includes(q)}
        exportFilename="sentrix-stock-transfers.csv"
      />

      <ConfirmDialog
        open={!!approveTarget}
        onClose={() => setApproveTarget(null)}
        title={`Approve & Dispatch ${approveTarget?.transferNo ?? ""}`}
        description={`Potong ${approveTarget?.qty} unit dari ${approveTarget?.sourceWarehouse} dan pindahkan ke status IN_TRANSIT menuju ${approveTarget?.targetWarehouse}?`}
        confirmLabel="Approve & Dispatch"
        requireNote
        onConfirm={() => {
          if (!approveTarget) return;
          setRows((prev) =>
            prev.map((x) =>
              x.id === approveTarget.id ? { ...x, status: "IN_TRANSIT", approvedBy: "Warehouse Manager" } : x,
            ),
          );
          setApproveTarget(null);
          setToast("Transfer disetujui & STOCK_TRANSFER_OUT telah dicatat ke ledger.");
        }}
      />

      <DetailDrawer open={createOpen} onClose={() => setCreateOpen(false)} title="Create Inter-Warehouse Transfer">
        <form
          onSubmit={(e) => {
            e.preventDefault();
            const chosenSku = sku.trim().toUpperCase();
            if (!chosenSku || src.trim() === dst.trim()) return;
            const found = centralInventory.find((s) => s.sku === chosenSku);
            setRows((prev) => [
              {
                id: `trf-${Date.now()}`,
                transferNo: `TRF-${new Date().getFullYear()}${String(new Date().getMonth() + 1).padStart(2, "0")}-${String(prev.length + 1).padStart(4, "0")}`,
                sku: found?.sku ?? chosenSku,
                productName: found?.productName ?? chosenSku,
                sourceWarehouse: src.trim().toUpperCase(),
                targetWarehouse: dst.trim().toUpperCase(),
                qty,
                status: "PENDING_APPROVAL",
                requestedBy: "User",
                approvedBy: null,
                eta: "—",
                createdAt: new Date().toLocaleTimeString("id-ID"),
              },
              ...prev,
            ]);
            setCreateOpen(false);
          }}
          className="space-y-4"
        >
          <div>
            <label className="mb-1 block text-[12px] font-semibold">SKU *</label>
            <input required value={sku} onChange={(e) => setSku(e.target.value)} placeholder="Masukkan kode SKU..." className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px]" />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Gudang Asal *</label>
              <input required value={src} onChange={(e) => setSrc(e.target.value)} className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px]" />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Gudang Tujuan *</label>
              <input required value={dst} onChange={(e) => setDst(e.target.value)} className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px]" />
            </div>
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Quantity *</label>
            <input type="number" min={1} value={qty} onChange={(e) => setQty(Number(e.target.value))} className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]" />
          </div>
          <button type="submit" className="h-10 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC]">
            Ajukan Transfer Antar-Gudang
          </button>
        </form>
      </DetailDrawer>
    </div>
  );
}
