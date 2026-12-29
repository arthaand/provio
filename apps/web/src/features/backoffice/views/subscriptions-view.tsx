"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Ban, CheckCircle2, CreditCard, XCircle } from "lucide-react";
import { useMemo, useState } from "react";
import { Button } from "@/components/ui/button";
import { Field, Input, Select } from "@/components/ui/form";
import { ConfirmDialog, DetailDrawer, EnterpriseDataTable, EnterpriseKpiCard, EnterprisePageHeader, type TableColumn } from "@/components/enterprise/enterprise-ui";
import { formatDateTime, formatNumber } from "@/lib/utils/format";
import {
  BILLING_PERIODS,
  bo,
  daysUntil,
  formatDate,
  formatRupiah,
  periodInfo,
  periodPrice,
  type BillingPeriod,
  type ListResponse,
  type MerchantMember,
  type MerchantRow,
  type Plan,
} from "../api";
import { BoStatus, Checkbox, Modal, useBoList, useToast } from "../ui";

type AssignForm = {
  plan_id: string;
  billing_period: BillingPeriod;
  status: "ACTIVE" | "TRIAL";
  months: number;
  record_payment: boolean;
  payment_status: "PAID" | "PENDING";
  payment_provider: string;
  payment_reference: string;
};

function ExpiryCell({ m }: { m: MerchantRow }) {
  if (!m.expires_at) return <span className="text-navy-300">—</span>;
  const days = daysUntil(m.expires_at) ?? 0;
  const tone = m.subscription_status === "CANCELLED" ? "text-navy-500" : days < 0 ? "text-red-600" : days <= 7 ? "text-amber-700" : "text-navy-700";
  return (
    <div>
      <p className="text-[12.5px]">{formatDate(m.expires_at)}</p>
      <p className={`text-[11px] font-medium ${tone}`}>{days < 0 ? `lewat ${-days} hari` : `${days} hari lagi`}</p>
    </div>
  );
}

export function SubscriptionsView() {
  const qc = useQueryClient();
  const toast = useToast();
  const merchants = useBoList<MerchantRow>(["merchants"], "/merchants");
  const plans = useBoList<Plan>(["plans"], "/plans");
  const [selected, setSelected] = useState<MerchantRow | null>(null);
  const [assignFor, setAssignFor] = useState<MerchantRow | null>(null);
  const [form, setForm] = useState<AssignForm | null>(null);
  const [saving, setSaving] = useState(false);
  const [statusAction, setStatusAction] = useState<{ m: MerchantRow; status: "ACTIVE" | "SUSPENDED" } | null>(null);
  const [cancelFor, setCancelFor] = useState<MerchantRow | null>(null);

  const members = useQuery({
    queryKey: ["backoffice", "merchant-members", selected?.id],
    queryFn: async () => (await bo<ListResponse<MerchantMember>>(`/merchants/${selected!.id}/members`)).data,
    enabled: !!selected,
  });

  const activePlans = (plans.data ?? []).filter((p) => p.is_active);
  const rows = useMemo(() => merchants.data ?? [], [merchants.data]);
  const kpi = useMemo(
    () => ({
      total: rows.length,
      subscribed: rows.filter((r) => r.subscription_status === "ACTIVE").length,
      trial: rows.filter((r) => r.subscription_status === "TRIAL").length,
      none: rows.filter((r) => !r.subscription_status || r.subscription_status === "EXPIRED" || r.subscription_status === "CANCELLED").length,
    }),
    [rows],
  );

  const refresh = () => qc.invalidateQueries({ queryKey: ["backoffice"] });

  function openAssign(m: MerchantRow) {
    setAssignFor(m);
    setForm({
      plan_id: m.plan_id && activePlans.some((p) => p.id === m.plan_id) ? m.plan_id : (activePlans[0]?.id ?? ""),
      billing_period: m.billing_period ?? "MONTHLY",
      status: "ACTIVE",
      months: 0,
      record_payment: true,
      payment_status: "PAID",
      payment_provider: "TRANSFER",
      payment_reference: "",
    });
  }

  const plan = activePlans.find((p) => p.id === form?.plan_id);
  const periodMonths = form ? periodInfo(form.billing_period).months : 1;
  const months = form ? form.months || periodMonths : 1;
  // Whole periods at the period price, a remainder by the month (same rule as the API).
  const amount =
    plan && form
      ? periodPrice(plan, form.billing_period) * Math.floor(months / periodMonths) + plan.price_monthly * (months % periodMonths)
      : 0;

  async function assign(e: React.FormEvent) {
    e.preventDefault();
    if (!assignFor || !form) return;
    setSaving(true);
    try {
      await bo(`/merchants/${assignFor.id}/subscription`, { method: "PUT", body: form });
      toast.success(`Paket ${plan?.name ?? ""} diterapkan ke ${assignFor.name}.`);
      setAssignFor(null);
      setSelected(null);
      refresh();
    } catch (err) {
      toast.error(err);
    } finally {
      setSaving(false);
    }
  }

  async function changeStatus(note: string) {
    if (!statusAction) return;
    try {
      await bo(`/merchants/${statusAction.m.id}/status`, { method: "PUT", body: { status: statusAction.status, reason: note } });
      toast.success(statusAction.status === "SUSPENDED" ? `${statusAction.m.name} ditangguhkan. Semua sesi login dicabut.` : `${statusAction.m.name} diaktifkan kembali.`);
      setSelected(null);
      refresh();
    } catch (err) {
      toast.error(err);
    } finally {
      setStatusAction(null);
    }
  }

  async function cancel() {
    if (!cancelFor) return;
    try {
      await bo(`/merchants/${cancelFor.id}/subscription`, { method: "DELETE" });
      toast.success(`Langganan ${cancelFor.name} dibatalkan.`);
      setSelected(null);
      refresh();
    } catch (err) {
      toast.error(err);
    } finally {
      setCancelFor(null);
    }
  }

  const columns: TableColumn<MerchantRow>[] = [
    {
      key: "merchant",
      header: "Merchant",
      sortValue: (m) => m.name.toLowerCase(),
      csvValue: (m) => m.name,
      render: (m) => (
        <div className="max-w-[240px]">
          <p className="truncate font-semibold text-navy-900">{m.name}</p>
          <p className="truncate text-[11.5px] text-navy-500">{m.owner_email || "—"}</p>
        </div>
      ),
    },
    { key: "status", header: "Akun", sortValue: (m) => m.status, csvValue: (m) => m.status, render: (m) => <BoStatus status={m.status} /> },
    {
      key: "plan",
      header: "Paket",
      sortValue: (m) => m.plan_name ?? "",
      csvValue: (m) => m.plan_name ?? "",
      render: (m) =>
        m.plan_name ? (
          <div>
            <p className="font-medium text-navy-900">{m.plan_name}</p>
            <p className="text-[11px] text-navy-500">{periodInfo(m.billing_period).label}</p>
          </div>
        ) : (
          <span className="text-[12px] text-navy-300">Belum berlangganan</span>
        ),
    },
    { key: "sub", header: "Langganan", sortValue: (m) => m.subscription_status ?? "", csvValue: (m) => m.subscription_status ?? "", render: (m) => <BoStatus status={m.subscription_status} /> },
    { key: "expires", header: "Berakhir", sortValue: (m) => m.expires_at ?? "", csvValue: (m) => m.expires_at ?? "", render: (m) => <ExpiryCell m={m} /> },
    {
      key: "usage",
      header: "User / Toko",
      align: "right",
      sortValue: (m) => m.member_count,
      csvValue: (m) => `${m.member_count}/${m.store_count}`,
      render: (m) => (
        <span className="tabular-nums">
          {formatNumber(m.member_count)} / {formatNumber(m.store_count)}
        </span>
      ),
    },
    { key: "paid", header: "Total dibayar", align: "right", sortValue: (m) => m.total_paid, render: (m) => <span className="tabular-nums">{formatRupiah(m.total_paid)}</span> },
    { key: "login", header: "Login terakhir", sortValue: (m) => m.last_login_at ?? "", csvValue: (m) => m.last_login_at ?? "", render: (m) => <span className="text-[12px]">{formatDateTime(m.last_login_at)}</span> },
    { key: "joined", header: "Bergabung", sortValue: (m) => m.created_at, csvValue: (m) => m.created_at, render: (m) => <span className="text-[12px]">{formatDate(m.created_at)}</span> },
  ];

  return (
    <div>
      <EnterprisePageHeader
        category="Bisnis"
        title="User & Langganan"
        description="Semua merchant PROViO beserta paket langganan, masa aktif, jumlah user, dan status akun."
      />
      <div className="mb-4 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <EnterpriseKpiCard label="Total merchant" value={formatNumber(kpi.total)} />
        <EnterpriseKpiCard label="Berlangganan aktif" value={formatNumber(kpi.subscribed)} tone="emerald" />
        <EnterpriseKpiCard label="Trial" value={formatNumber(kpi.trial)} />
        <EnterpriseKpiCard label="Tanpa langganan aktif" value={formatNumber(kpi.none)} tone={kpi.none ? "amber" : "default"} />
      </div>

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(m) => m.id}
        isLoading={merchants.isLoading}
        error={merchants.error}
        onRetry={() => merchants.refetch()}
        onRowClick={setSelected}
        searchPlaceholder="Cari nama merchant atau email owner…"
        searchMatcher={(m, q) => `${m.name} ${m.owner_email}`.toLowerCase().includes(q.toLowerCase())}
        filters={[
          { key: "status", label: "Status akun", options: [{ value: "ACTIVE", label: "Aktif" }, { value: "SUSPENDED", label: "Ditangguhkan" }, { value: "CLOSED", label: "Ditutup" }] },
          {
            key: "sub",
            label: "Langganan",
            options: [
              { value: "ACTIVE", label: "Aktif" },
              { value: "TRIAL", label: "Trial" },
              { value: "EXPIRED", label: "Kedaluwarsa" },
              { value: "CANCELLED", label: "Dibatalkan" },
              { value: "NONE", label: "Belum berlangganan" },
            ],
          },
          { key: "plan", label: "Paket", options: (plans.data ?? []).map((p) => ({ value: p.id, label: p.name })) },
        ]}
        filterMatcher={(m, f) =>
          (!f.status || m.status === f.status) &&
          (!f.sub || (f.sub === "NONE" ? !m.subscription_status : m.subscription_status === f.sub)) &&
          (!f.plan || m.plan_id === f.plan)
        }
        exportFilename="provio-merchant-langganan.csv"
        emptyTitle="Belum ada merchant"
      />

      <DetailDrawer
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected?.name ?? ""}
        subtitle={selected?.owner_email}
        badge={selected ? <BoStatus status={selected.status} /> : undefined}
        footer={
          selected && (
            <>
              {selected.status === "ACTIVE" ? (
                <Button variant="outline" className="text-red-600" onClick={() => setStatusAction({ m: selected, status: "SUSPENDED" })}>
                  <Ban className="h-4 w-4" /> Tangguhkan
                </Button>
              ) : (
                <Button variant="outline" onClick={() => setStatusAction({ m: selected, status: "ACTIVE" })}>
                  <CheckCircle2 className="h-4 w-4" /> Aktifkan
                </Button>
              )}
              {selected.subscription_status && selected.subscription_status !== "CANCELLED" && (
                <Button variant="outline" onClick={() => setCancelFor(selected)}>
                  <XCircle className="h-4 w-4" /> Batalkan langganan
                </Button>
              )}
              <Button onClick={() => openAssign(selected)}>
                <CreditCard className="h-4 w-4" /> Atur paket
              </Button>
            </>
          )
        }
      >
        {selected && (
          <>
            <dl className="grid grid-cols-2 gap-x-4 gap-y-3">
              {[
                ["Paket", selected.plan_name ?? "—"],
                ["Status langganan", <BoStatus key="s" status={selected.subscription_status} />],
                ["Periode", selected.billing_period ? periodInfo(selected.billing_period).label : "—"],
                ["Mulai", formatDate(selected.started_at)],
                ["Berakhir", formatDate(selected.expires_at)],
                ["Total dibayar", formatRupiah(selected.total_paid)],
                ["User / Toko", `${selected.member_count} / ${selected.store_count}`],
                ["Login terakhir", formatDateTime(selected.last_login_at)],
                ["Bergabung", formatDate(selected.created_at)],
                ["Merchant ID", <code key="id" className="text-[11px] break-all">{selected.id}</code>],
              ].map(([k, v], i) => (
                <div key={i}>
                  <dt className="text-[11px] font-semibold tracking-wide text-navy-500 uppercase">{k}</dt>
                  <dd className="mt-0.5 text-navy-900">{v}</dd>
                </div>
              ))}
            </dl>
            <div>
              <h3 className="mb-2 text-[13px] font-semibold text-navy-900">Anggota tim</h3>
              <ul className="divide-y divide-line rounded-xl border border-line">
                {(members.data ?? []).map((u) => (
                  <li key={u.email} className="flex items-center justify-between gap-3 px-3 py-2">
                    <div className="min-w-0">
                      <p className="truncate text-[13px] text-navy-900">{u.email}</p>
                      <p className="text-[11px] text-navy-500">{u.role_name}</p>
                    </div>
                    <BoStatus status={u.status === "INVITED" ? "PENDING" : u.status} />
                  </li>
                ))}
                {members.isLoading && <li className="px-3 py-3 text-[12px] text-navy-500">Memuat…</li>}
                {members.data?.length === 0 && <li className="px-3 py-3 text-[12px] text-navy-500">Tidak ada anggota.</li>}
              </ul>
            </div>
          </>
        )}
      </DetailDrawer>

      <Modal
        open={!!assignFor && !!form}
        onClose={() => setAssignFor(null)}
        title={`Atur paket · ${assignFor?.name ?? ""}`}
        description="Menggantikan langganan saat ini. Masa aktif dihitung mulai hari ini."
        footer={
          <>
            <Button variant="outline" onClick={() => setAssignFor(null)}>
              Batal
            </Button>
            <Button type="submit" form="assign-form" loading={saving} disabled={!form?.plan_id}>
              Terapkan paket
            </Button>
          </>
        }
      >
        {form && (
          <form id="assign-form" onSubmit={assign} className="space-y-4">
            <Field label="Paket" htmlFor="a-plan">
              <Select id="a-plan" value={form.plan_id} onChange={(e) => setForm({ ...form, plan_id: e.target.value })} required>
                {activePlans.length === 0 && <option value="">Tidak ada paket aktif</option>}
                {activePlans.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name} — {formatRupiah(p.price_monthly)}/bln · {formatRupiah(periodPrice(p, "YEARLY"))}/thn
                  </option>
                ))}
              </Select>
            </Field>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Periode tagihan" htmlFor="a-period">
                <Select id="a-period" value={form.billing_period} onChange={(e) => setForm({ ...form, billing_period: e.target.value as AssignForm["billing_period"], months: 0 })}>
                  {BILLING_PERIODS.map((p) => (
                    <option key={p.value} value={p.value}>
                      {p.label}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Status" htmlFor="a-status">
                <Select id="a-status" value={form.status} onChange={(e) => setForm({ ...form, status: e.target.value as AssignForm["status"] })}>
                  <option value="ACTIVE">Aktif (berbayar)</option>
                  <option value="TRIAL">Trial (gratis)</option>
                </Select>
              </Field>
            </div>
            <Field label="Durasi (bulan)" htmlFor="a-months" hint={`Kosongkan/0 = 1 periode (${periodMonths} bulan)`}>
              <Input id="a-months" type="number" min={0} max={60} value={form.months} onChange={(e) => setForm({ ...form, months: Math.min(60, Math.max(0, Number(e.target.value) || 0)) })} />
            </Field>

            {form.status === "ACTIVE" && (
              <div className="space-y-3 rounded-xl border border-line bg-surface/50 p-3">
                <Checkbox
                  checked={form.record_payment}
                  onChange={(v) => setForm({ ...form, record_payment: v })}
                  label={`Catat invoice ${formatRupiah(amount)}`}
                  hint={`${months} bulan · masuk ke menu Transaksi`}
                />
                {form.record_payment && (
                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                    <Field label="Status bayar" htmlFor="a-ps">
                      <Select id="a-ps" value={form.payment_status} onChange={(e) => setForm({ ...form, payment_status: e.target.value as AssignForm["payment_status"] })}>
                        <option value="PAID">Lunas</option>
                        <option value="PENDING">Menunggu</option>
                      </Select>
                    </Field>
                    <Field label="Metode" htmlFor="a-pp">
                      <Select id="a-pp" value={form.payment_provider} onChange={(e) => setForm({ ...form, payment_provider: e.target.value })}>
                        {["TRANSFER", "QRIS", "VIRTUAL_ACCOUNT", "CREDIT_CARD", "MANUAL"].map((p) => (
                          <option key={p} value={p}>
                            {p.replace("_", " ")}
                          </option>
                        ))}
                      </Select>
                    </Field>
                    <Field label="No. referensi" htmlFor="a-ref">
                      <Input id="a-ref" value={form.payment_reference} onChange={(e) => setForm({ ...form, payment_reference: e.target.value })} placeholder="opsional" />
                    </Field>
                  </div>
                )}
              </div>
            )}
          </form>
        )}
      </Modal>

      <ConfirmDialog
        open={!!statusAction}
        onClose={() => setStatusAction(null)}
        onConfirm={changeStatus}
        title={statusAction?.status === "SUSPENDED" ? "Tangguhkan merchant?" : "Aktifkan merchant?"}
        description={
          statusAction?.status === "SUSPENDED"
            ? `Semua user ${statusAction.m.name} langsung keluar dan tidak bisa login sampai diaktifkan kembali.`
            : `User ${statusAction?.m.name ?? ""} bisa login kembali.`
        }
        confirmLabel={statusAction?.status === "SUSPENDED" ? "Tangguhkan" : "Aktifkan"}
        tone={statusAction?.status === "SUSPENDED" ? "danger" : "primary"}
        requireNote={statusAction?.status === "SUSPENDED"}
        notePlaceholder="Alasan penangguhan (dicatat di audit log)…"
      />
      <ConfirmDialog
        open={!!cancelFor}
        onClose={() => setCancelFor(null)}
        onConfirm={cancel}
        title="Batalkan langganan?"
        description={`Langganan ${cancelFor?.name ?? ""} ditandai dibatalkan. Akun merchant tetap aktif.`}
        confirmLabel="Batalkan langganan"
        tone="danger"
      />
    </div>
  );
}
