"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertCircle, Check, Plus, RefreshCw, ShieldCheck, X } from "lucide-react";
import { useMemo, useRef, useState } from "react";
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
import { type AdjustmentType, CreateAdjustmentDrawer } from "@/features/stock/adjustment-create-drawer";
import { useWarehouses } from "@/features/stock/queries";
import { api, errorMessage } from "@/lib/api/client";
import { useCan, useSession } from "@/lib/auth/session";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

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

const TYPE_LABELS: Record<AdjustmentType, string> = {
  CORRECTION: "Count Correction",
  RECOUNT_GAIN: "Surplus / Recount Gain",
  FOUND: "Found Stock",
  RECOUNT_LOSS: "Shrinkage / Loss",
  DAMAGE: "Warehouse Damage",
  EXPIRED_WRITEOFF: "Inventory Write-Off",
};

const TYPE_LABELS_ID: Record<AdjustmentType, string> = {
  CORRECTION: "Koreksi Hitung",
  RECOUNT_GAIN: "Surplus Hitung Ulang",
  FOUND: "Stok Ditemukan",
  RECOUNT_LOSS: "Susut / Hilang",
  DAMAGE: "Rusak di Gudang",
  EXPIRED_WRITEOFF: "Penghapusan Stok",
};

function formatDateTime(iso: string | null | undefined, locale = "id"): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString(locale === "en" ? "en-GB" : "id-ID", {
    day: "2-digit",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function StockAdjustmentView() {
  const { t, tr, locale } = useLocale();
  const typeLabel = (type: AdjustmentType) => (locale === "en" ? TYPE_LABELS : TYPE_LABELS_ID)[type] ?? type;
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
  // Several pending requests decided at once (table selection).
  const [bulkTarget, setBulkTarget] = useState<{
    rows: StockAdjustmentItem[];
    skipped: number;
    decision: "APPLIED" | "REJECTED";
    clear: () => void;
  } | null>(null);
  const [bulkProgress, setBulkProgress] = useState<{ done: number; total: number } | null>(null);
  const bulkRunning = useRef(false); // the dialog's button stays clickable while a run is going
  const [createOpen, setCreateOpen] = useState(false);
  const [toast, setToast] = useState<{ tone: "success" | "error"; text: string } | null>(null);

  async function invalidateInventoryQueries() {
    await Promise.all([
      qc.invalidateQueries({ queryKey: ["stock-adjustments"] }),
      qc.invalidateQueries({ queryKey: ["inventory-ledger"] }),
      qc.invalidateQueries({ queryKey: ["inventory-intelligence"] }),
      qc.invalidateQueries({ queryKey: ["inventory-balances"] }),
    ]);
  }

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
          text: t(
            "{no} disetujui. Stok {sku} berubah {from} → {to} pcs dan sinkronisasi stok ke channel sudah dijalankan.",
            "{no} approved. Stock of {sku} changed {from} → {to} pcs and the stock sync to the channels has started.",
            { no: updated.adjustment_no, sku: updated.sku, from: updated.system_qty, to: updated.adjusted_qty },
          ),
        });
      } else {
        setToast({
          tone: "success",
          text: t("Pengajuan {no} ({sku}) ditolak.", "Request {no} ({sku}) rejected.", { no: updated.adjustment_no, sku: updated.sku }),
        });
      }
    },
    onError: (err) => {
      setApprovalTarget(null);
      setToast({ tone: "error", text: errorMessage(err) });
    },
  });

  const blockedByDualControl = (r: StockAdjustmentItem) => policy.separate_approver && r.requested_by_id === me.user_id;

  function openBulk(selected: StockAdjustmentItem[], decision: "APPLIED" | "REJECTED", clear: () => void) {
    // Only pending requests; approving also skips the user's own requests under Dual-Control.
    const eligible = selected.filter(
      (r) => r.status === "PENDING_APPROVAL" && (decision === "REJECTED" || !blockedByDualControl(r)),
    );
    if (eligible.length === 0) {
      setToast({
        tone: "error",
        text: t(
          "Tidak ada pengajuan yang bisa diproses: pilih pengajuan berstatus Menunggu Persetujuan (dan bukan milik Anda sendiri bila Dual-Control aktif).",
          "Nothing to process: select requests pending approval (and not your own while Dual-Control is on).",
        ),
      });
      return;
    }
    setBulkTarget({ rows: eligible, skipped: selected.length - eligible.length, decision, clear });
  }

  async function runBulk(note: string) {
    if (!bulkTarget || bulkRunning.current) return;
    bulkRunning.current = true;
    const { rows: targets, decision, clear } = bulkTarget;
    const failed: string[] = [];
    setBulkProgress({ done: 0, total: targets.length });
    // One request at a time: each approval posts its own ledger entry.
    for (let i = 0; i < targets.length; i++) {
      const r = targets[i];
      try {
        await api<StockAdjustmentItem>(`/stock-adjustments/${r.id}/${decision === "APPLIED" ? "approve" : "reject"}`, {
          method: "POST",
          body: { note },
        });
      } catch (err) {
        failed.push(`${r.adjustment_no} (${errorMessage(err)})`);
      }
      setBulkProgress({ done: i + 1, total: targets.length });
    }
    await invalidateInventoryQueries();
    bulkRunning.current = false;
    setBulkProgress(null);
    setBulkTarget(null);
    clear();
    const ok = targets.length - failed.length;
    const summary =
      decision === "APPLIED"
        ? t("{n} pengajuan disetujui dan diposting ke ledger.", "{n} requests approved and posted to the ledger.", { n: ok })
        : t("{n} pengajuan ditolak.", "{n} requests rejected.", { n: ok });
    setToast({
      tone: failed.length ? "error" : "success",
      text: failed.length
        ? `${summary} ${t("{n} gagal: {list}", "{n} failed: {list}", { n: failed.length, list: failed.join(", ") })}`
        : summary,
    });
  }

  // Approve / Reject of one request; `block` makes the buttons fill a phone card.
  function rowActions(r: StockAdjustmentItem, block = false) {
    if (r.status !== "PENDING_APPROVAL") {
      return (
        <span className="text-[11.5px] text-[#64748B]">
          {r.status === "APPLIED" ? t("Teraudit di Ledger", "Audited in ledger") : t("Ditolak", "Rejected")}
        </span>
      );
    }
    if (!canApprove) {
      return <span className="text-[11px] text-[#64748B]">{t("Butuh izin approve", "Needs approve permission")}</span>;
    }
    const blocked = blockedByDualControl(r);
    const btn = cn(
      "inline-flex items-center justify-center gap-1 rounded-lg font-semibold disabled:cursor-not-allowed disabled:opacity-50",
      block ? "h-10 flex-1 text-[13px]" : "px-2.5 py-1 text-[11.5px]",
    );
    return (
      <div className={cn("items-center gap-1.5", block ? "flex w-full gap-2" : "inline-flex")} onClick={(e) => e.stopPropagation()}>
        <button
          type="button"
          disabled={blocked || decisionMutation.isPending}
          title={
            blocked
              ? t(
                  "Dual-Control aktif di Settings > Approval: harus disetujui oleh user lain",
                  "Dual-Control is on in Settings > Approval: another user must approve",
                )
              : t(
                  "Setujui & posting perubahan stok ke Ledger + sinkronkan ke Loopa",
                  "Approve & post the stock change to the ledger + sync to Loopa",
                )
          }
          onClick={() => setApprovalTarget({ row: r, decision: "APPLIED" })}
          className={cn(btn, "bg-[#DCFCE7] text-[#15803D] hover:bg-[#BBF7D0]")}
        >
          <Check className={block ? "h-4 w-4" : "h-3.5 w-3.5"} />
          <span>Approve</span>
        </button>
        <button
          type="button"
          disabled={decisionMutation.isPending}
          onClick={() => setApprovalTarget({ row: r, decision: "REJECTED" })}
          className={cn(btn, "bg-[#FEE2E2] text-[#B91C1C] hover:bg-[#FECACA]")}
        >
          <X className={block ? "h-4 w-4" : "h-3.5 w-3.5"} />
          <span>Reject</span>
        </button>
      </div>
    );
  }

  function mobileCard(r: StockAdjustmentItem) {
    const gain = r.delta_qty >= 0;
    return (
      <div className="space-y-2.5">
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            <p className="font-mono text-[12px] font-bold text-[#0F172A]">{r.adjustment_no}</p>
            <p className="text-[11px] text-[#64748B]">{formatDateTime(r.requested_at, locale)}</p>
          </div>
          <EnterpriseStatusBadge status={r.status} />
        </div>

        <div className="min-w-0">
          <p className="line-clamp-2 text-[13.5px] font-semibold leading-snug text-[#0F172A]">
            {r.product_name || r.sku}
            {r.variant_name && r.variant_name !== "Default" ? (
              <span className="font-normal text-[#475569]"> · {r.variant_name}</span>
            ) : null}
          </p>
          <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px]">
            <span className="rounded-md bg-[#F1F5F9] px-1.5 py-0.5 font-mono font-semibold text-[#334155]">{r.sku}</span>
            <span className="rounded-md bg-[#EFF6FF] px-1.5 py-0.5 font-semibold text-[#1D4ED8]">{r.warehouse_code}</span>
            <span className="text-[#64748B]">{typeLabel(r.adjustment_type)}</span>
          </div>
        </div>

        <div className="grid grid-cols-[1fr_auto] items-center gap-3 rounded-xl bg-[#F8FAFC] px-3 py-2.5">
          <div>
            <p className="text-[10.5px] font-semibold tracking-wide text-[#64748B] uppercase">{t("Stok", "Stock")}</p>
            <p className="text-[15px] font-bold text-[#0F172A] tabular-nums">
              {formatNumber(r.system_qty)}
              <span className="mx-1.5 text-[#94A3B8]">→</span>
              {formatNumber(r.adjusted_qty)}
            </p>
          </div>
          <div className="text-right">
            <span
              className={cn(
                "inline-block rounded-full px-2.5 py-0.5 text-[13px] font-bold tabular-nums",
                gain ? "bg-[#DCFCE7] text-[#047857]" : "bg-[#FEE2E2] text-[#B91C1C]",
              )}
            >
              {gain ? `+${formatNumber(r.delta_qty)}` : formatNumber(r.delta_qty)}
            </span>
            <p className="mt-0.5 text-[11px] text-[#64748B] tabular-nums">{formatIDR(r.value_impact)}</p>
          </div>
        </div>

        <p className="text-[11.5px] text-[#64748B]">
          {t("Diajukan {name}", "Requested by {name}", { name: r.requested_by || "—" })}
          {r.approved_by ? ` · ${t("Diputuskan {name}", "Decided by {name}", { name: r.approved_by })}` : ""}
        </p>
        {r.status === "PENDING_APPROVAL" && rowActions(r, true)}
      </div>
    );
  }

  const columns: TableColumn<StockAdjustmentItem>[] = [
    {
      key: "adjustmentNo",
      header: t("No. Penyesuaian", "Adjustment No"),
      sortValue: (r) => r.adjustment_no,
      csvValue: (r) => r.adjustment_no,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.adjustment_no}</p>
          <p className="text-[11px] text-[#64748B]">{formatDateTime(r.requested_at, locale)}</p>
        </div>
      ),
    },
    {
      key: "sku",
      header: t("Produk, SKU & Gudang", "Product, SKU & Warehouse"),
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
            {r.warehouse_code} · {typeLabel(r.adjustment_type)}
          </p>
        </div>
      ),
    },
    {
      key: "systemQty",
      header: t("Sistem → Hasil", "System → Adjusted"),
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
      header: t("Selisih & Nilai", "Variance & Value"),
      align: "right",
      sortValue: (r) => r.delta_qty,
      csvValue: (r) => r.delta_qty,
      render: (r) => (
        <div>
          <p className={cn("font-bold", r.delta_qty >= 0 ? "text-[#059669]" : "text-[#DC2626]")}>
            {t("{n} unit", "{n} units", { n: r.delta_qty >= 0 ? `+${formatNumber(r.delta_qty)}` : formatNumber(r.delta_qty) })}
          </p>
          <p className="text-[11px] text-[#64748B]">{formatIDR(r.value_impact)}</p>
        </div>
      ),
    },
    {
      key: "requestedBy",
      header: t("Pengaju / Penyetuju", "Requested / Decided by"),
      csvValue: (r) => `${r.requested_by} / ${r.approved_by || "Pending"}`,
      render: (r) => (
        <div className="text-[12px]">
          <p className="font-medium text-[#0F172A]">{r.requested_by || "—"}</p>
          <p className="text-[#64748B]">
            {r.approved_by
              ? t("→ {name}", "→ {name}", { name: r.approved_by })
              : r.status === "PENDING_APPROVAL"
                ? t("Menunggu persetujuan", "Awaiting approval")
                : "—"}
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
      header: t("Tindakan", "Actions"),
      align: "right",
      render: (r) => rowActions(r),
    },
  ];

  const policyLabel = !policy.enabled
    ? t("Langsung posting", "Auto-post")
    : policy.separate_approver
      ? "Dual-Control"
      : t("Approval 1 langkah", "1-step approval");
  const policySubtext = !policy.enabled
    ? t("Langsung masuk ledger saat diajukan", "Posted to the ledger when requested")
    : policy.separate_approver
      ? t("Penyetuju harus user lain", "Another user must approve")
      : t("Wajib disetujui sebelum masuk ledger", "Must be approved before the ledger");

  return (
    <div className="space-y-4 sm:space-y-5">
      <EnterprisePageHeader
        category={tr("inventory.adjCategory")}
        title={tr("inventory.adjTitle")}
        description={tr("inventory.adjDesc")}
        actions={
          <div className="flex w-full items-center gap-2 sm:w-auto">
            <button
              type="button"
              onClick={() => adjustmentsQuery.refetch()}
              disabled={adjustmentsQuery.isFetching}
              className="hidden h-9 shrink-0 items-center justify-center gap-1.5 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC] disabled:opacity-50 sm:inline-flex"
            >
              <RefreshCw className={cn("h-3.5 w-3.5", adjustmentsQuery.isFetching && "animate-spin")} />
              <span>{t("Muat ulang", "Refresh")}</span>
            </button>
            {canWrite && (
              <button
                type="button"
                onClick={() => {
                  setToast(null);
                  setCreateOpen(true);
                }}
                className="inline-flex h-10 flex-1 items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[13px] font-semibold text-white hover:bg-[#0062CC] sm:h-9 sm:flex-none sm:text-[12.5px]"
              >
                <Plus className="h-4 w-4" />
                <span>{t("Ajukan Penyesuaian Stok", "Request Stock Adjustment")}</span>
              </button>
            )}
          </div>
        }
      />

      {toast && (
        <div
          className={cn(
            "flex items-start justify-between gap-3 rounded-xl border px-3.5 py-2.5 text-[13px] font-medium sm:items-center sm:px-4",
            toast.tone === "error"
              ? "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]"
              : "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]",
          )}
        >
          <div className="flex min-w-0 items-start gap-2 sm:items-center">
            {toast.tone === "error" && <AlertCircle className="mt-0.5 h-4 w-4 shrink-0 sm:mt-0" />}
            <span className="break-words">{toast.text}</span>
          </div>
          <button type="button" onClick={() => setToast(null)} className="shrink-0 text-xs underline">
            {t("Tutup", "Close")}
          </button>
        </div>
      )}

      <div className="grid grid-cols-2 gap-2.5 sm:gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={tr("inventory.adjKpiPending")}
          value={formatNumber(rows.filter((x) => x.status === "PENDING_APPROVAL").length)}
          tone="amber"
        />
        <EnterpriseKpiCard
          label={tr("inventory.adjKpiApplied")}
          value={formatNumber(rows.filter((x) => x.status === "APPLIED").length)}
          tone="emerald"
          icon={<ShieldCheck className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={tr("inventory.adjKpiRejected")}
          value={formatNumber(rows.filter((x) => x.status === "REJECTED").length)}
        />
        <EnterpriseKpiCard
          label={tr("inventory.adjKpiPolicy")}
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
        mobileCard={mobileCard}
        floatingBulkBar
        bulkActions={
          canApprove
            ? [
                {
                  label: t("Approve terpilih", "Approve selected"),
                  onExecute: (selected, clear) => openBulk(selected, "APPLIED", clear),
                },
                {
                  label: t("Reject terpilih", "Reject selected"),
                  tone: "danger",
                  onExecute: (selected, clear) => openBulk(selected, "REJECTED", clear),
                },
              ]
            : []
        }
      />

      <ConfirmDialog
        open={!!bulkTarget}
        onClose={() => !bulkProgress && setBulkTarget(null)}
        title={
          bulkTarget?.decision === "APPLIED"
            ? t("Setujui & posting {n} pengajuan", "Approve & post {n} requests", { n: bulkTarget.rows.length })
            : t("Tolak {n} pengajuan", "Reject {n} requests", { n: bulkTarget?.rows.length ?? 0 })
        }
        description={[
          bulkTarget?.decision === "APPLIED"
            ? t(
                "Stok setiap pengajuan akan disesuaikan, dicatat ke ledger, dan disinkronkan ke channel: {list}.",
                "Stock of each request will be adjusted, recorded in the ledger, and synced to the channels: {list}.",
                { list: bulkTarget.rows.map((r) => `${r.adjustment_no} (${r.sku} ${r.delta_qty >= 0 ? "+" : ""}${r.delta_qty})`).join(", ") },
              )
            : t(
                "Pengajuan ini akan ditolak tanpa mengubah saldo stok: {list}.",
                "These requests will be rejected without changing stock balances: {list}.",
                { list: (bulkTarget?.rows ?? []).map((r) => r.adjustment_no).join(", ") },
              ),
          bulkTarget?.skipped
            ? t(
                "{n} baris terpilih dilewati (sudah diproses atau milik Anda sendiri saat Dual-Control aktif).",
                "{n} selected rows skipped (already decided, or your own while Dual-Control is on).",
                { n: bulkTarget.skipped },
              )
            : "",
        ]
          .filter(Boolean)
          .join(" ")}
        confirmLabel={
          bulkProgress
            ? t("Memproses {done}/{total}…", "Processing {done}/{total}…", bulkProgress)
            : bulkTarget?.decision === "APPLIED"
              ? t("Approve semua", "Approve all")
              : t("Reject semua", "Reject all")
        }
        tone={bulkTarget?.decision === "REJECTED" ? "danger" : "primary"}
        requireNote={bulkTarget?.decision === "REJECTED"}
        notePlaceholder={
          bulkTarget?.decision === "REJECTED"
            ? t("Wajib isi alasan penolakan (dipakai untuk semua)...", "Rejection reason, required (used for all)...")
            : t("Catatan persetujuan (opsional, dipakai untuk semua)...", "Approval note (optional, used for all)...")
        }
        onConfirm={(note) => void runBulk(note)}
      />

      <ConfirmDialog
        open={!!approvalTarget}
        onClose={() => !decisionMutation.isPending && setApprovalTarget(null)}
        title={
          approvalTarget?.decision === "APPLIED"
            ? t("Setujui & posting {no}", "Approve & post {no}", { no: approvalTarget.row.adjustment_no })
            : t("Tolak {no}", "Reject {no}", { no: approvalTarget?.row.adjustment_no ?? "" })
        }
        description={
          approvalTarget?.decision === "APPLIED"
            ? t(
                "Stok {sku} di gudang {wh} akan disesuaikan ({from} → {to}, selisih {delta} unit), dicatat ke ledger, dan otomatis disinkronkan ke channel.",
                "Stock of {sku} in warehouse {wh} will be adjusted ({from} → {to}, variance {delta} units), recorded in the ledger, and synced to the channels automatically.",
                {
                  sku: approvalTarget.row.sku,
                  wh: approvalTarget.row.warehouse_code,
                  from: approvalTarget.row.system_qty,
                  to: approvalTarget.row.adjusted_qty,
                  delta: approvalTarget.row.delta_qty >= 0 ? `+${approvalTarget.row.delta_qty}` : approvalTarget.row.delta_qty,
                },
              )
            : t(
                "Pengajuan {no} untuk {sku} akan ditolak tanpa mengubah saldo stok.",
                "Request {no} for {sku} will be rejected without changing the stock balance.",
                { no: approvalTarget?.row.adjustment_no ?? "", sku: approvalTarget?.row.sku ?? "" },
              )
        }
        confirmLabel={
          decisionMutation.isPending
            ? t("Memproses…", "Processing…")
            : approvalTarget?.decision === "APPLIED"
              ? t("Setujui & posting ke ledger", "Approve & post to the ledger")
              : t("Tolak pengajuan", "Reject request")
        }
        tone={approvalTarget?.decision === "REJECTED" ? "danger" : "primary"}
        requireNote={approvalTarget?.decision === "REJECTED"}
        notePlaceholder={
          approvalTarget?.decision === "REJECTED"
            ? t("Wajib isi alasan penolakan…", "Rejection reason, required…")
            : t("Catatan persetujuan (opsional)…", "Approval note (optional)…")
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
            <div className="rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] p-3.5">
              <div className="flex items-center justify-between gap-2">
                <p className="text-[11px] font-semibold text-[#64748B] uppercase">{t("Perubahan stok", "Stock change")}</p>
                <EnterpriseStatusBadge status={selectedRow.status} />
              </div>
              <div className="mt-2.5 grid grid-cols-3 items-center text-center">
                <div>
                  <p className="text-[20px] font-bold text-[#64748B] tabular-nums">{formatNumber(selectedRow.system_qty)}</p>
                  <p className="text-[10.5px] text-[#94A3B8]">{t("Sistem", "System")}</p>
                </div>
                <div>
                  <span
                    className={cn(
                      "inline-block rounded-full px-2.5 py-1 text-[13px] font-bold tabular-nums",
                      selectedRow.delta_qty >= 0 ? "bg-[#DCFCE7] text-[#047857]" : "bg-[#FEE2E2] text-[#B91C1C]",
                    )}
                  >
                    {selectedRow.delta_qty >= 0 ? `+${formatNumber(selectedRow.delta_qty)}` : formatNumber(selectedRow.delta_qty)} →
                  </span>
                </div>
                <div>
                  <p className="text-[20px] font-extrabold text-[#0F172A] tabular-nums">{formatNumber(selectedRow.adjusted_qty)}</p>
                  <p className="text-[10.5px] text-[#94A3B8]">{t("Hasil", "Adjusted")}</p>
                </div>
              </div>
            </div>

            <div className="space-y-2 rounded-xl border border-[#E2E8F0] p-3.5">
              <div>
                <p className="text-[11px] text-[#64748B]">{t("Produk & variasi", "Product & variation")}</p>
                <p className="font-semibold text-[#0F172A]">
                  {selectedRow.product_name || "—"}
                  {selectedRow.variant_name && selectedRow.variant_name !== "Default"
                    ? ` (${selectedRow.variant_name})`
                    : ""}
                </p>
              </div>
              <div className="grid grid-cols-2 gap-3 pt-1">
                <div>
                  <p className="text-[11px] text-[#64748B]">{t("Jenis penyesuaian", "Adjustment type")}</p>
                  <p className="font-medium text-[#0F172A]">
                    {typeLabel(selectedRow.adjustment_type)}
                  </p>
                </div>
                <div>
                  <p className="text-[11px] text-[#64748B]">{t("Dampak nilai (HPP)", "Value impact (COGS)")}</p>
                  <p className="font-medium text-[#0F172A]">{formatIDR(selectedRow.value_impact)}</p>
                </div>
                <div>
                  <p className="text-[11px] text-[#64748B]">{t("Diajukan oleh", "Requested by")}</p>
                  <p className="font-medium text-[#0F172A]">{selectedRow.requested_by || "—"}</p>
                  <p className="text-[11px] text-[#64748B]">{formatDateTime(selectedRow.requested_at, locale)}</p>
                </div>
                <div>
                  <p className="text-[11px] text-[#64748B]">{t("Diputuskan oleh", "Decided by")}</p>
                  <p className="font-medium text-[#0F172A]">{selectedRow.approved_by || "—"}</p>
                  <p className="text-[11px] text-[#64748B]">{formatDateTime(selectedRow.approved_at, locale)}</p>
                </div>
              </div>
              <div className="pt-1">
                <p className="text-[11px] text-[#64748B]">{t("Alasan & bukti", "Reason & evidence")}</p>
                <p className="mt-0.5 rounded-lg bg-[#F8FAFC] p-2.5 text-[#0F172A]">{selectedRow.reason}</p>
              </div>
              {selectedRow.decision_note && (
                <div className="pt-1">
                  <p className="text-[11px] text-[#64748B]">{t("Catatan keputusan", "Decision note")}</p>
                  <p className="mt-0.5 rounded-lg bg-[#F8FAFC] p-2.5 text-[#0F172A]">{selectedRow.decision_note}</p>
                </div>
              )}
              {selectedRow.ledger_entry_id && (
                <div className="pt-1">
                  <p className="text-[11px] text-[#64748B]">{t("ID entri ledger", "Ledger entry ID")}</p>
                  <p className="font-mono text-[12px] break-all text-[#0F172A]">{selectedRow.ledger_entry_id}</p>
                </div>
              )}
            </div>
          </div>
        )}
      </DetailDrawer>

      <CreateAdjustmentDrawer
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        warehouses={warehouses}
        approvalEnabled={policy.enabled}
        onCreated={async (created, failed) => {
          if (created.length === 0) return;
          await invalidateInventoryQueries();
          const applied = created.filter((c) => c.status === "APPLIED").length;
          const nos = created.map((c) => c.adjustment_no).join(", ");
          setToast({
            tone: failed > 0 ? "error" : "success",
            text:
              (applied === created.length
                ? t("{n} adjustment langsung diposting ke Ledger & disinkronkan ke channel: {nos}.", "{n} adjustments were posted to the Ledger & synced to the channels: {nos}.", {
                    n: created.length,
                    nos,
                  })
                : t("{n} pengajuan tersimpan dan menunggu approval: {nos}.", "{n} requests were saved and await approval: {nos}.", {
                    n: created.length,
                    nos,
                  })) + (failed > 0 ? " " + t("{n} SKU gagal.", "{n} SKUs failed.", { n: failed }) : ""),
          });
        }}
      />
    </div>
  );
}
