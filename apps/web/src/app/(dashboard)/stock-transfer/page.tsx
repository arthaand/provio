"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeftRight, Plus } from "lucide-react";
import { useState } from "react";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { useWarehouses } from "@/features/stock/queries";
import { api, errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { usePurchaseStore } from "@/lib/enterprise/purchase-store";
import { useLocale } from "@/lib/i18n";
import { formatNumber } from "@/lib/utils/format";

type ApiTransfer = {
  id: string;
  transfer_no: string;
  sku: string;
  product_name: string;
  source_warehouse: string;
  target_warehouse: string;
  quantity: number;
  reason: string;
  status: string;
  created_at: string;
};

export default function StockTransferPage() {
  const { t, tr, locale } = useLocale();
  const qc = useQueryClient();
  const canWrite = useCan("inventory:write");
  const { centralInventory } = usePurchaseStore();
  const warehousesQuery = useWarehouses();
  const warehouses = warehousesQuery.data ?? [];

  const transfersQuery = useQuery({
    queryKey: ["stock-transfers"],
    queryFn: () => api<{ items: ApiTransfer[] }>("/inventory/transfers"),
  });

  const [createOpen, setCreateOpen] = useState(false);
  const [sku, setSku] = useState("");
  const [fromWhId, setFromWhId] = useState("");
  const [toWhId, setToWhId] = useState("");
  const [qty, setQty] = useState(1);
  const [reason, setReason] = useState("");
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  const transferMutation = useMutation({
    mutationFn: (body: {
      from_warehouse_id: string;
      to_warehouse_id: string;
      sku: string;
      quantity: number;
      reference_id: string;
      reason: string;
      idempotency_key: string;
    }) => api("/inventory/transfers", { method: "POST", body }),
    onSuccess: async () => {
      await Promise.all([
        qc.invalidateQueries({ queryKey: ["stock-transfers"] }),
        qc.invalidateQueries({ queryKey: ["warehouses"] }),
        qc.invalidateQueries({ queryKey: ["inventory-balances"] }),
      ]);
    },
  });

  const rows = transfersQuery.data?.items ?? [];

  function openCreateDrawer() {
    setSku(centralInventory[0]?.sku ?? "");
    setFromWhId(warehouses[0]?.id ?? "");
    setToWhId(warehouses[1]?.id ?? warehouses[0]?.id ?? "");
    setQty(1);
    setReason("");
    setCreateOpen(true);
  }

  const columns: TableColumn<ApiTransfer>[] = [
    {
      key: "transfer_no",
      header: "Transfer Ref",
      sortValue: (r) => r.transfer_no,
      csvValue: (r) => r.transfer_no,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.transfer_no}</p>
          <p className="text-[11px] text-[#64748B]">{new Date(r.created_at).toLocaleString("id-ID")}</p>
        </div>
      ),
    },
    {
      key: "sku",
      header: "SKU & Product",
      sortValue: (r) => r.sku,
      csvValue: (r) => `${r.sku} - ${r.product_name}`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-semibold text-[#0F172A]">{r.sku}</p>
          <p className="max-w-[220px] truncate text-[11.5px] text-[#64748B]">{r.product_name || "—"}</p>
        </div>
      ),
    },
    {
      key: "route",
      header: "Source → Destination",
      csvValue: (r) => `${r.source_warehouse} -> ${r.target_warehouse}`,
      render: (r) => (
        <span className="font-mono text-[12.5px] font-bold text-[#007AFF]">
          {r.source_warehouse} → {r.target_warehouse || "—"}
        </span>
      ),
    },
    {
      key: "quantity",
      header: "Qty",
      align: "right",
      sortValue: (r) => r.quantity,
      csvValue: (r) => r.quantity,
      render: (r) => <span className="font-bold">{formatNumber(r.quantity)} unit</span>,
    },
    {
      key: "reason",
      header: "Catatan",
      csvValue: (r) => r.reason || "-",
      render: (r) => <span className="text-[12px] text-[#475569]">{r.reason || "—"}</span>,
    },
    {
      key: "status",
      header: "Status",
      sortValue: (r) => r.status,
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} label="COMPLETED" />,
    },
  ];

  // Phone layout of one transfer: product, the route between warehouses, quantity and note.
  function mobileCard(r: ApiTransfer) {
    return (
      <div className="space-y-2.5">
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            <p className="line-clamp-2 text-[13.5px] leading-snug font-semibold text-[#0F172A]">{r.product_name || r.sku}</p>
            <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px]">
              <span className="rounded-md bg-[#F1F5F9] px-1.5 py-0.5 font-mono font-semibold text-[#334155]">{r.sku}</span>
              <span className="font-mono text-[#94A3B8]">{r.transfer_no}</span>
            </div>
          </div>
          <EnterpriseStatusBadge status={r.status} label={t("Selesai", "Completed")} />
        </div>
        <div className="flex items-center gap-2 rounded-xl border border-[#EEF2F7] bg-[#F8FAFC] px-3 py-2">
          <span className="min-w-0 flex-1 truncate font-mono text-[12.5px] font-bold text-[#334155]">{r.source_warehouse}</span>
          <ArrowLeftRight className="h-4 w-4 shrink-0 text-[#007AFF]" />
          <span className="min-w-0 flex-1 truncate text-right font-mono text-[12.5px] font-bold text-[#007AFF]">{r.target_warehouse || "—"}</span>
          <span className="ml-1 shrink-0 rounded-full bg-[#007AFF] px-2 py-0.5 text-[12px] font-bold text-white tabular-nums">
            {formatNumber(r.quantity)}
          </span>
        </div>
        <div className="flex items-center justify-between gap-2 text-[11px] text-[#94A3B8]">
          <span className="min-w-0 truncate">{r.reason || "—"}</span>
          <span className="shrink-0">{new Date(r.created_at).toLocaleString(locale === "en" ? "en-GB" : "id-ID")}</span>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-4 sm:space-y-5">
      <EnterprisePageHeader
        category={tr("inventory.trfCategory")}
        title={tr("inventory.trfTitle")}
        description={tr("inventory.trfDesc")}
        actions={
          canWrite ? (
            <button
              type="button"
              disabled={warehouses.length < 2}
              onClick={openCreateDrawer}
              className="inline-flex h-10 w-full items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[13px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50 sm:h-9 sm:w-auto sm:text-[12.5px]"
            >
              <Plus className="h-4 w-4" />
              <span>{t("Buat Transfer Stok", "Create Stock Transfer")}</span>
            </button>
          ) : undefined
        }
      />

      {warehouses.length < 2 && !warehousesQuery.isLoading && (
        <div className="rounded-xl border border-[#FDE68A] bg-[#FFFBEB] px-4 py-2.5 text-[13px] text-[#92400E]">
          Minimal dibutuhkan <strong>2 gudang aktif</strong> di Warehouse Management untuk melakukan transfer stok antar-gudang.
        </div>
      )}

      {toast && (
        <div
          className={`flex items-start justify-between gap-3 rounded-xl border px-3.5 py-2.5 text-[13px] font-medium sm:items-center sm:px-4 ${toast.tone === "ok"
              ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
              : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]"
            }`}
        >
          <span className="min-w-0 break-words">{toast.msg}</span>
          <button type="button" onClick={() => setToast(null)} className="shrink-0 text-xs underline">
            {t("Tutup", "Close")}
          </button>
        </div>
      )}

      <div className="grid grid-cols-2 gap-2.5 sm:gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard label={tr("inventory.trfKpiTotal")} value={formatNumber(rows.length)} icon={<ArrowLeftRight className="h-4 w-4" />} />
        <EnterpriseKpiCard
          label={tr("inventory.trfKpiUnits")}
          value={formatNumber(rows.reduce((s, x) => s + x.quantity, 0))}
          tone="emerald"
        />
        <EnterpriseKpiCard label={tr("inventory.trfKpiWarehouses")} value={formatNumber(warehouses.length)} />
        <EnterpriseKpiCard label={tr("inventory.trfKpiDualLedger")} value="OUT + IN Atomic" />
      </div>

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(r) => r.id}
        isLoading={transfersQuery.isLoading}
        searchMatcher={(r, q) =>
          r.transfer_no.toLowerCase().includes(q) ||
          r.sku.toLowerCase().includes(q) ||
          r.source_warehouse.toLowerCase().includes(q) ||
          r.target_warehouse.toLowerCase().includes(q)
        }
        exportFilename="PROVIO-stock-transfers.csv"
        mobileCard={mobileCard}
      />

      <DetailDrawer open={createOpen} onClose={() => setCreateOpen(false)} title="Create Stock Transfer">
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            setToast(null);
            if (!sku.trim()) {
              setToast({ tone: "err", msg: "Pilih atau masukkan SKU terlebih dahulu." });
              return;
            }
            if (!fromWhId || !toWhId || fromWhId === toWhId) {
              setToast({ tone: "err", msg: "Gudang asal dan gudang tujuan harus berbeda." });
              return;
            }
            if (qty <= 0) {
              setToast({ tone: "err", msg: "Jumlah transfer harus lebih dari 0." });
              return;
            }
            const ref = `TRF-${Date.now().toString().slice(-6)}`;
            try {
              await transferMutation.mutateAsync({
                from_warehouse_id: fromWhId,
                to_warehouse_id: toWhId,
                sku: sku.trim(),
                quantity: qty,
                reference_id: ref,
                reason: reason.trim() || "Inter-warehouse rebalancing",
                idempotency_key: crypto.randomUUID(),
              });
              setCreateOpen(false);
              setToast({ tone: "ok", msg: `Transfer ${ref} (${sku.trim()} × ${qty}) berhasil diposting.` });
            } catch (err) {
              setToast({ tone: "err", msg: errorMessage(err) });
            }
          }}
          className="space-y-4"
        >
          <div>
            <label className="mb-1 block text-[12px] font-semibold">SKU *</label>
            <input
              list="transfer-sku-options"
              required
              value={sku}
              onChange={(e) => setSku(e.target.value)}
              placeholder="Ketik atau pilih SKU..."
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px]"
            />
            <datalist id="transfer-sku-options">
              {centralInventory.map((p) => (
                <option key={p.id} value={p.sku}>
                  {p.sku} — {p.productName} ({p.variant})
                </option>
              ))}
            </datalist>
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Dari Gudang *</label>
              <select
                required
                value={fromWhId}
                onChange={(e) => setFromWhId(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                {warehouses.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.code} — {w.name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Ke Gudang *</label>
              <select
                required
                value={toWhId}
                onChange={(e) => setToWhId(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                {warehouses.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.code} — {w.name}
                  </option>
                ))}
              </select>
            </div>
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Jumlah Transfer (unit) *</label>
            <input
              type="number"
              min={1}
              required
              value={qty}
              onChange={(e) => setQty(Math.max(1, Math.floor(Number(e.target.value))))}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Catatan (opsional)</label>
            <input
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              placeholder="Contoh: Rebalancing stok Gudang Utama ke Gudang Cabang"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
            />
          </div>
          <button
            type="submit"
            disabled={transferMutation.isPending}
            className="h-10 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
          >
            {transferMutation.isPending ? "Memproses Transfer..." : "Posting Transfer Stok"}
          </button>
        </form>
      </DetailDrawer>
    </div>
  );
}
