"use client";

import { useQueryClient } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { useMemo, useState } from "react";
import { Button } from "@/components/ui/button";
import { Field, Input, Select, Textarea } from "@/components/ui/form";
import { ConfirmDialog, EnterpriseDataTable, EnterpriseKpiCard, EnterprisePageHeader, type TableColumn } from "@/components/enterprise/enterprise-ui";
import { formatDateTime, formatNumber } from "@/lib/utils/format";
import { bo, formatRupiah, invoiceMethod, type MerchantRow, type Plan, type Transaction } from "../api";
import { BoStatus, Modal, statusText, useBoList, useToast } from "../ui";

const MOVES: Record<string, { to: Transaction["status"]; label: string; danger?: boolean }[]> = {
  PENDING: [
    { to: "PAID", label: "Tandai lunas" },
    { to: "FAILED", label: "Gagal", danger: true },
    { to: "CANCELLED", label: "Batalkan", danger: true },
  ],
  PAID: [{ to: "REFUNDED", label: "Refund", danger: true }],
  FAILED: [{ to: "PENDING", label: "Buka ulang" }],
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
  const qc = useQueryClient();
  const toast = useToast();
  const txs = useBoList<Transaction>(["transactions"], "/transactions");
  const merchants = useBoList<MerchantRow>(["merchants"], "/merchants");
  const plans = useBoList<Plan>(["plans"], "/plans");
  const [creating, setCreating] = useState(false);
  const [form, setForm] = useState<Form>(emptyForm);
  const [saving, setSaving] = useState(false);
  const [move, setMove] = useState<{ t: Transaction; to: Transaction["status"]; label: string; danger?: boolean } | null>(null);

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

  const columns: TableColumn<Transaction>[] = [
    {
      key: "invoice",
      header: "Invoice",
      sortValue: (t) => t.invoice_no,
      render: (t) => (
        <div>
          <p className="font-mono text-[12px] font-semibold text-navy-900">{t.invoice_no}</p>
          <p className="max-w-[220px] truncate text-[11.5px] text-navy-500">{t.description || t.plan_name || "—"}</p>
        </div>
      ),
    },
    { key: "merchant", header: "Merchant", sortValue: (t) => t.merchant_name, render: (t) => <span className="font-medium text-navy-900">{t.merchant_name}</span> },
    { key: "type", header: "Tipe", sortValue: (t) => t.type, csvValue: (t) => t.type, render: (t) => <BoStatus status={t.type} /> },
    { key: "amount", header: "Nominal", align: "right", sortValue: (t) => t.amount, render: (t) => <span className="font-semibold tabular-nums">{formatRupiah(t.amount)}</span> },
    {
      key: "provider",
      header: "Pembayaran",
      sortValue: (t) => invoiceMethod(t),
      csvValue: (t) => `${invoiceMethod(t)} ${t.payment_reference}`,
      render: (t) => (
        <div>
          <p className="text-[12px] font-medium">{invoiceMethod(t)}</p>
          {t.payment_provider === "MIDTRANS" && <p className="text-[10.5px] text-navy-500">via Midtrans</p>}
          {t.payment_reference && <code className="text-[10.5px] text-navy-500">{t.payment_reference}</code>}
        </div>
      ),
    },
    { key: "status", header: "Status", sortValue: (t) => t.status, csvValue: (t) => t.status, render: (t) => <BoStatus status={t.status} /> },
    {
      key: "date",
      header: "Tanggal",
      sortValue: (t) => t.created_at,
      csvValue: (t) => t.created_at,
      render: (t) => (
        <div className="text-[12px]">
          <p>{formatDateTime(t.created_at)}</p>
          {t.paid_at && <p className="text-[11px] text-emerald-700">Lunas {formatDateTime(t.paid_at)}</p>}
        </div>
      ),
    },
    {
      key: "actions",
      header: "Aksi",
      align: "right",
      render: (t) => (
        <div className="flex justify-end gap-1.5">
          {t.payment_provider === "MIDTRANS" && t.status === "PENDING" && (
            <Button size="sm" variant="outline" onClick={() => refreshMidtrans(t)}>
              Cek Midtrans
            </Button>
          )}
          {(MOVES[t.status] ?? []).map((m) => (
            <Button key={m.to} size="sm" variant="outline" className={m.danger ? "text-red-600" : ""} onClick={() => setMove({ t, ...m })}>
              {m.label}
            </Button>
          ))}
        </div>
      ),
    },
  ];

  return (
    <div>
      <EnterprisePageHeader
        category="Bisnis"
        title="Transaksi Pembayaran"
        description="Invoice langganan, perpanjangan, top-up, dan refund dari seluruh merchant."
        actions={
          <Button onClick={() => setCreating(true)}>
            <Plus className="h-4 w-4" /> Catat Transaksi
          </Button>
        }
      />
      <div className="mb-4 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <EnterpriseKpiCard label="Total lunas" value={formatRupiah(kpi.paid)} subtext={`${formatNumber(kpi.paidCount)} transaksi`} tone="emerald" />
        <EnterpriseKpiCard label="Menunggu pembayaran" value={formatRupiah(kpi.pending)} subtext={`${formatNumber(kpi.pendingCount)} invoice`} tone={kpi.pendingCount ? "amber" : "default"} />
        <EnterpriseKpiCard label="Refund" value={formatRupiah(kpi.refunded)} />
        <EnterpriseKpiCard label="Gagal" value={formatNumber(kpi.failed)} tone={kpi.failed ? "red" : "default"} />
      </div>

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(t) => t.id}
        isLoading={txs.isLoading}
        error={txs.error}
        onRetry={() => txs.refetch()}
        searchPlaceholder="Cari invoice, merchant, atau referensi…"
        searchMatcher={(t, q) => `${t.invoice_no} ${t.merchant_name} ${t.payment_reference} ${t.description}`.toLowerCase().includes(q.toLowerCase())}
        filters={[
          { key: "status", label: "Status", options: ["PENDING", "PAID", "FAILED", "REFUNDED", "CANCELLED"].map((s) => ({ value: s, label: statusText(s) })) },
          { key: "type", label: "Tipe", options: ["SUBSCRIPTION", "RENEWAL", "UPGRADE", "TOPUP", "REFUND"].map((s) => ({ value: s, label: statusText(s) })) },
        ]}
        filterMatcher={(t, f) => (!f.status || t.status === f.status) && (!f.type || t.type === f.type)}
        exportFilename="provio-transaksi.csv"
        emptyTitle="Belum ada transaksi"
        emptyDescription="Transaksi muncul saat paket diterapkan ke merchant atau dicatat manual."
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
        description={move ? `${move.t.invoice_no} (${formatRupiah(move.t.amount)}) akan diubah dari ${statusText(move.t.status)} menjadi ${statusText(move.to)}.` : ""}
        confirmLabel={move?.label}
        tone={move?.danger ? "danger" : "primary"}
      />
    </div>
  );
}
