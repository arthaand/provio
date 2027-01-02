"use client";

import { useQueryClient } from "@tanstack/react-query";
import { CalendarClock, CreditCard, Plus, RefreshCw } from "lucide-react";
import { useMemo, useState } from "react";
import { Button } from "@/components/ui/button";
import { Field, Input, Select, Textarea } from "@/components/ui/form";
import { ConfirmDialog, EnterpriseDataTable, EnterpriseKpiCard, EnterprisePageHeader, type TableColumn } from "@/components/enterprise/enterprise-ui";
import { useLocale } from "@/lib/i18n";
import { cn, formatDateTime, formatNumber } from "@/lib/utils/format";
import { bo, formatRupiah, invoiceMethod, type MerchantRow, type Plan, type Transaction } from "../api";
import { BoStatus, Modal, statusText, useBoList, useToast } from "../ui";

// Status changes an admin may make, per current status; labels are set in the view (ID/EN).
const MOVES: Record<string, { to: Transaction["status"]; danger?: boolean }[]> = {
  PENDING: [{ to: "PAID" }, { to: "FAILED", danger: true }, { to: "CANCELLED", danger: true }],
  PAID: [{ to: "REFUNDED", danger: true }],
  FAILED: [{ to: "PENDING" }],
};

type Form = {
  merchant_id: string;
  plan_id: string;
  type: Transaction["type"];
  description: string;
  amount: number;
  payment_provider: string;
  payment_reference: string;
  status: "PAID" | "PENDING";
};

const emptyForm: Form = { merchant_id: "", plan_id: "", type: "TOPUP", description: "", amount: 0, payment_provider: "TRANSFER", payment_reference: "", status: "PAID" };

export function TransactionsView() {
  const { t: tr } = useLocale();
  const moveLabel = (to: Transaction["status"]) =>
    ({
      PAID: tr("Tandai lunas", "Mark paid"),
      FAILED: tr("Gagal", "Failed"),
      CANCELLED: tr("Batalkan", "Cancel"),
      REFUNDED: tr("Refund", "Refund"),
      PENDING: tr("Buka ulang", "Reopen"),
    })[to] ?? to;
  const qc = useQueryClient();
  const toast = useToast();
  const txs = useBoList<Transaction>(["transactions"], "/transactions");
  const merchants = useBoList<MerchantRow>(["merchants"], "/merchants");
  const plans = useBoList<Plan>(["plans"], "/plans");
  const [creating, setCreating] = useState(false);
  const [form, setForm] = useState<Form>(emptyForm);
  const [saving, setSaving] = useState(false);
  const [move, setMove] = useState<{ t: Transaction; to: Transaction["status"]; label: string; danger?: boolean } | null>(null);
  const startMove = (t: Transaction, m: { to: Transaction["status"]; danger?: boolean }) => setMove({ t, ...m, label: moveLabel(m.to) });

  const rows = useMemo(() => txs.data ?? [], [txs.data]);
  const kpi = useMemo(() => {
    const sum = (st: string) => rows.filter((t) => t.status === st).reduce((a, t) => a + t.amount, 0);
    return {
      paid: sum("PAID"),
      paidCount: rows.filter((t) => t.status === "PAID").length,
      pending: sum("PENDING"),
      pendingCount: rows.filter((t) => t.status === "PENDING").length,
      refunded: sum("REFUNDED"),
      failed: rows.filter((t) => t.status === "FAILED").length,
    };
  }, [rows]);

  async function create(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    try {
      await bo("/transactions", { method: "POST", body: form });
      toast.success("Transaksi dicatat.");
      setCreating(false);
      setForm(emptyForm);
      qc.invalidateQueries({ queryKey: ["backoffice"] });
    } catch (err) {
      toast.error(err);
    } finally {
      setSaving(false);
    }
  }

  async function refreshMidtrans(t: Transaction) {
    try {
      const r = await bo<{ status: string }>(`/transactions/${encodeURIComponent(t.invoice_no)}/refresh`, { method: "POST" });
      toast.success(`${t.invoice_no}: status Midtrans ${statusText(r.status)}.`);
      qc.invalidateQueries({ queryKey: ["backoffice"] });
    } catch (err) {
      toast.error(err);
    }
  }

  async function applyMove() {
    if (!move) return;
    try {
      await bo(`/transactions/${move.t.id}/status`, { method: "PUT", body: { status: move.to } });
      toast.success(`${move.t.invoice_no} → ${statusText(move.to)}.`);
      qc.invalidateQueries({ queryKey: ["backoffice"] });
    } catch (err) {
      toast.error(err);
    } finally {
      setMove(null);
    }
  }

  /** The actions of a transaction: Midtrans check and the allowed status changes. */
  const actionsOf = (t: Transaction, className?: string) => (
    <>
      {t.payment_provider === "MIDTRANS" && t.status === "PENDING" && (
        <Button size="sm" variant="outline" className={className} onClick={() => refreshMidtrans(t)}>
          <RefreshCw className="h-3.5 w-3.5" />
          {tr("Cek Midtrans", "Check Midtrans")}
        </Button>
      )}
      {(MOVES[t.status] ?? []).map((m) => (
        <Button key={m.to} size="sm" variant="outline" className={cn(className, m.danger && "text-red-600")} onClick={() => startMove(t, m)}>
          {moveLabel(m.to)}
        </Button>
      ))}
    </>
  );

  // Five columns of fixed width: the table fits the screen without horizontal scrolling.
  const columns: TableColumn<Transaction>[] = [
    {
      key: "invoice",
      header: tr("Invoice & merchant", "Invoice & merchant"),
      width: "30%",
      sortValue: (t) => t.invoice_no,
      csvValue: (t) => `${t.invoice_no} | ${t.merchant_name} | ${t.description || t.plan_name || ""}`,
      render: (t) => (
        <div className="min-w-0">
          <p className="truncate font-medium text-navy-900">{t.merchant_name}</p>
          <p className="truncate font-mono text-[11.5px] text-navy-500">{t.invoice_no}</p>
          <p className="truncate text-[11.5px] text-navy-400">{t.description || t.plan_name || "—"}</p>
        </div>
      ),
    },
    {
      key: "amount",
      header: tr("Nominal", "Amount"),
      align: "right",
      width: "16%",
      sortValue: (t) => t.amount,
      csvValue: (t) => `${t.amount} | ${t.type}`,
      render: (t) => (
        <div className="flex flex-col items-end gap-1">
          <span className="font-semibold tabular-nums">{formatRupiah(t.amount)}</span>
          <BoStatus status={t.type} />
        </div>
      ),
    },
    {
      key: "provider",
      header: tr("Pembayaran", "Payment"),
      width: "16%",
      sortValue: (t) => invoiceMethod(t),
      csvValue: (t) => `${invoiceMethod(t)} ${t.payment_reference}`,
      render: (t) => (
        <div className="min-w-0">
          <p className="truncate text-[12px] font-medium">{invoiceMethod(t)}</p>
          {t.payment_provider === "MIDTRANS" && <p className="text-[10.5px] text-navy-500">via Midtrans</p>}
          {t.payment_reference && <code className="block truncate text-[10.5px] text-navy-500">{t.payment_reference}</code>}
        </div>
      ),
    },
    {
      key: "status",
      header: tr("Status & tanggal", "Status & date"),
      width: "18%",
      sortValue: (t) => t.created_at,
      csvValue: (t) => `${t.status} | ${t.created_at}${t.paid_at ? ` | ${t.paid_at}` : ""}`,
      render: (t) => (
        <div className="space-y-1 text-[12px]">
          <BoStatus status={t.status} />
          <p className="text-navy-600">{formatDateTime(t.created_at)}</p>
          {t.paid_at && <p className="text-[11px] text-emerald-700">{tr("Lunas {d}", "Paid {d}", { d: formatDateTime(t.paid_at) })}</p>}
        </div>
      ),
    },
    {
      key: "actions",
      header: tr("Aksi", "Actions"),
      align: "right",
      width: "20%",
      render: (t) => <div className="flex flex-wrap justify-end gap-1.5">{actionsOf(t)}</div>,
    },
  ];

  /** Phones: one card per transaction, nothing to scroll sideways. */
  const mobileCard = (t: Transaction) => (
    <div className="space-y-2.5">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="truncate text-[14px] font-semibold text-navy-900">{t.merchant_name}</p>
          <p className="truncate font-mono text-[11.5px] text-navy-500">{t.invoice_no}</p>
        </div>
        <div className="shrink-0 text-right">
          <p className="text-[15px] font-bold text-navy-900 tabular-nums">{formatRupiah(t.amount)}</p>
          <div className="mt-1 flex justify-end">
            <BoStatus status={t.status} />
          </div>
        </div>
      </div>
      {(t.description || t.plan_name) && <p className="line-clamp-2 text-[12.5px] text-navy-600">{t.description || t.plan_name}</p>}
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5 rounded-xl bg-[#F8FAFC] px-3 py-2 text-[11.5px] text-navy-600">
        <BoStatus status={t.type} />
        <span className="inline-flex items-center gap-1">
          <CreditCard className="h-3.5 w-3.5 text-navy-400" />
          {invoiceMethod(t)}
          {t.payment_provider === "MIDTRANS" && <span className="text-navy-400">· Midtrans</span>}
        </span>
        <span className="inline-flex items-center gap-1">
          <CalendarClock className="h-3.5 w-3.5 text-navy-400" />
          {formatDateTime(t.created_at)}
        </span>
        {t.paid_at && <span className="text-emerald-700">{tr("Lunas {d}", "Paid {d}", { d: formatDateTime(t.paid_at) })}</span>}
        {t.payment_reference && <code className="w-full truncate text-[10.5px] text-navy-500">{t.payment_reference}</code>}
      </div>
      {Boolean((MOVES[t.status]?.length ?? 0) > 0 || (t.payment_provider === "MIDTRANS" && t.status === "PENDING")) && (
        <div className="grid grid-cols-2 gap-2">{actionsOf(t, "h-10 w-full justify-center rounded-xl")}</div>
      )}
    </div>
  );

  return (
    <div>
      <EnterprisePageHeader
        category={tr("Bisnis", "Business")}
        title={tr("Transaksi Pembayaran", "Payment Transactions")}
        description={tr(
          "Invoice langganan, perpanjangan, top-up, dan refund dari seluruh merchant.",
          "Subscription, renewal, top-up, and refund invoices across all merchants.",
        )}
        actions={
          <Button onClick={() => setCreating(true)} className="max-sm:h-11 max-sm:w-full max-sm:rounded-xl">
            <Plus className="h-4 w-4" /> {tr("Catat Transaksi", "Record Transaction")}
          </Button>
        }
      />
      <div className="mb-4 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={tr("Total lunas", "Total paid")}
          value={formatRupiah(kpi.paid)}
          subtext={tr("{n} transaksi", "{n} transactions", { n: formatNumber(kpi.paidCount) })}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label={tr("Menunggu pembayaran", "Awaiting payment")}
          value={formatRupiah(kpi.pending)}
          subtext={tr("{n} invoice", "{n} invoices", { n: formatNumber(kpi.pendingCount) })}
          tone={kpi.pendingCount ? "amber" : "default"}
        />
        <EnterpriseKpiCard label={tr("Refund", "Refunds")} value={formatRupiah(kpi.refunded)} />
        <EnterpriseKpiCard label={tr("Gagal", "Failed")} value={formatNumber(kpi.failed)} tone={kpi.failed ? "red" : "default"} />
      </div>

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(t) => t.id}
        mobileCard={mobileCard}
        fitWidth
        isLoading={txs.isLoading}
        error={txs.error}
        onRetry={() => txs.refetch()}
        searchPlaceholder={tr("Cari invoice, merchant, atau referensi…", "Search invoice, merchant, or reference…")}
        searchMatcher={(t, q) => `${t.invoice_no} ${t.merchant_name} ${t.payment_reference} ${t.description}`.toLowerCase().includes(q.toLowerCase())}
        filters={[
          { key: "status", label: tr("Status", "Status"), options: ["PENDING", "PAID", "FAILED", "REFUNDED", "CANCELLED"].map((s) => ({ value: s, label: statusText(s) })) },
          { key: "type", label: tr("Tipe", "Type"), options: ["SUBSCRIPTION", "RENEWAL", "UPGRADE", "TOPUP", "REFUND"].map((s) => ({ value: s, label: statusText(s) })) },
        ]}
        filterMatcher={(t, f) => (!f.status || t.status === f.status) && (!f.type || t.type === f.type)}
        exportFilename="provio-transaksi.csv"
        emptyTitle={tr("Belum ada transaksi", "No transactions yet")}
        emptyDescription={tr(
          "Transaksi muncul saat paket diterapkan ke merchant atau dicatat manual.",
          "Transactions appear when a plan is applied to a merchant or recorded manually.",
        )}
      />

      <Modal
        open={creating}
        onClose={() => setCreating(false)}
        title="Catat Transaksi Manual"
        description="Untuk pembayaran di luar alur paket, misalnya top-up atau penyesuaian."
        footer={
          <>
            <Button variant="outline" onClick={() => setCreating(false)}>
              Batal
            </Button>
            <Button type="submit" form="tx-form" loading={saving}>
              Simpan
            </Button>
          </>
        }
      >
        <form id="tx-form" onSubmit={create} className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div className="sm:col-span-2">
            <Field label="Merchant" htmlFor="t-m">
              <Select id="t-m" required value={form.merchant_id} onChange={(e) => setForm({ ...form, merchant_id: e.target.value })}>
                <option value="">Pilih merchant…</option>
                {(merchants.data ?? []).map((m) => (
                  <option key={m.id} value={m.id}>
                    {m.name} {m.owner_email ? `(${m.owner_email})` : ""}
                  </option>
                ))}
              </Select>
            </Field>
          </div>
          <Field label="Tipe" htmlFor="t-type">
            <Select id="t-type" value={form.type} onChange={(e) => setForm({ ...form, type: e.target.value as Form["type"] })}>
              {["TOPUP", "SUBSCRIPTION", "RENEWAL", "UPGRADE", "REFUND"].map((s) => (
                <option key={s} value={s}>
                  {statusText(s)}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Paket (opsional)" htmlFor="t-plan">
            <Select id="t-plan" value={form.plan_id} onChange={(e) => setForm({ ...form, plan_id: e.target.value })}>
              <option value="">—</option>
              {(plans.data ?? []).map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Nominal (Rp)" htmlFor="t-amt">
            <Input id="t-amt" type="number" min={0} step={1000} required value={form.amount} onChange={(e) => setForm({ ...form, amount: Math.max(0, Number(e.target.value) || 0) })} />
          </Field>
          <Field label="Status" htmlFor="t-st">
            <Select id="t-st" value={form.status} onChange={(e) => setForm({ ...form, status: e.target.value as Form["status"] })}>
              <option value="PAID">Lunas</option>
              <option value="PENDING">Menunggu</option>
            </Select>
          </Field>
          <Field label="Metode" htmlFor="t-pp">
            <Select id="t-pp" value={form.payment_provider} onChange={(e) => setForm({ ...form, payment_provider: e.target.value })}>
              {["TRANSFER", "QRIS", "VIRTUAL_ACCOUNT", "CREDIT_CARD", "MANUAL"].map((p) => (
                <option key={p} value={p}>
                  {p.replace("_", " ")}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="No. referensi" htmlFor="t-ref">
            <Input id="t-ref" value={form.payment_reference} onChange={(e) => setForm({ ...form, payment_reference: e.target.value })} />
          </Field>
          <div className="sm:col-span-2">
            <Field label="Keterangan" htmlFor="t-desc">
              <Textarea id="t-desc" rows={2} value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })} />
            </Field>
          </div>
        </form>
      </Modal>

      <ConfirmDialog
        open={!!move}
        onClose={() => setMove(null)}
        onConfirm={applyMove}
        title={`${move?.label ?? ""}?`}
        description={
          move
            ? tr("{inv} ({amt}) akan diubah dari {from} menjadi {to}.", "{inv} ({amt}) will change from {from} to {to}.", {
                inv: move.t.invoice_no,
                amt: formatRupiah(move.t.amount),
                from: statusText(move.t.status),
                to: statusText(move.to),
              })
            : ""
        }
        confirmLabel={move?.label}
        tone={move?.danger ? "danger" : "primary"}
      />
    </div>
  );
}
