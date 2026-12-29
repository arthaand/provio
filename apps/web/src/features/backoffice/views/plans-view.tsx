"use client";

import { useQueryClient } from "@tanstack/react-query";
import { Pencil, Plus, Trash2 } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Field, Input, Textarea } from "@/components/ui/form";
import {
  ConfirmDialog,
  EnterpriseDataTable,
  EnterprisePageHeader,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { formatNumber } from "@/lib/utils/format";
import {
  bo,
  formatRupiah,
  PROVIO_MODULES,
  type Plan,
  moduleLabel,
  periodPrice,
  retentionLabel,
} from "../api";
import { BoStatus, Checkbox, Modal, useBoList, useToast } from "../ui";
import { RetentionPanel } from "./retention-panel";

type Form = {
  code: string;
  name: string;
  description: string;
  price_monthly: number;
  price_yearly: number;
  price_quarterly: number;
  price_semiannual: number;
  max_users: number;
  max_stores: number;
  max_orders_monthly: number;
  retention_months: number;
  retention_months: number;
  modules: string[];
  is_active: boolean;
  sort_order: number;
};

const empty: Form = {
  code: "",
  name: "",
  description: "",
  price_monthly: 0,
  price_yearly: 0,
  price_quarterly: 0,
  price_semiannual: 0,
  max_users: 0,
  max_stores: 0,
  max_orders_monthly: 0,
  retention_months: 0,
  retention_months: 0,
  modules: ["SENTRIX"],
  is_active: true,
  sort_order: 0,
};

const limit = (n: number) => (n === 0 ? "Tanpa batas" : formatNumber(n));

export function PlansView() {
  const qc = useQueryClient();
  const toast = useToast();
  const plans = useBoList<Plan>(["plans"], "/plans");
  const [editing, setEditing] = useState<Plan | "new" | null>(null);
  const [form, setForm] = useState<Form>(empty);
  const [saving, setSaving] = useState(false);
  const [deleting, setDeleting] = useState<Plan | null>(null);

  function open(p: Plan | "new") {
    setEditing(p);
    // Send only the editable fields: the API rejects unknown keys (id, subscriber_count, timestamps).
    setForm(
      p === "new"
        ? empty
        : {
            code: p.code,
            name: p.name,
            description: p.description,
            price_monthly: p.price_monthly,
            price_yearly: p.price_yearly,
            price_quarterly: p.price_quarterly,
            price_semiannual: p.price_semiannual,
            max_users: p.max_users,
            max_stores: p.max_stores,
            max_orders_monthly: p.max_orders_monthly,
            retention_months: p.retention_months,
            retention_months: p.retention_months,
            modules: p.modules,
            is_active: p.is_active,
            sort_order: p.sort_order,
          },
    );
  }

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    try {
      if (editing === "new") await bo("/plans", { method: "POST", body: form });
      else if (editing)
        await bo(`/plans/${editing.id}`, { method: "PUT", body: form });
      toast.success(editing === "new" ? "Paket dibuat." : "Paket diperbarui.");
      setEditing(null);
      qc.invalidateQueries({ queryKey: ["backoffice"] });
    } catch (err) {
      toast.error(err);
    } finally {
      setSaving(false);
    }
  }

  async function remove(p: Plan) {
    try {
      await bo(`/plans/${p.id}`, { method: "DELETE" });
      toast.success(`Paket ${p.name} dihapus.`);
      qc.invalidateQueries({ queryKey: ["backoffice"] });
    } catch (err) {
      toast.error(err);
    } finally {
      setDeleting(null);
    }
  }

  const columns: TableColumn<Plan>[] = [
    {
      key: "name",
      header: "Paket",
      sortValue: (p) => p.sort_order,
      csvValue: (p) => `${p.code} ${p.name}`,
      render: (p) => (
        <div>
          <p className="font-semibold text-navy-900">{p.name}</p>
          <p className="text-[11.5px] text-navy-500">{p.code}</p>
        </div>
      ),
    },
    {
      key: "monthly",
      header: "Harga / bulan",
      align: "right",
      sortValue: (p) => p.price_monthly,
      render: (p) => (
        <span className="font-medium tabular-nums">
          {formatRupiah(p.price_monthly)}
        </span>
      ),
    },
    {
      key: "periods",
      header: "3 bln / 6 bln / 1 thn",
      align: "right",
      sortValue: (p) => periodPrice(p, "YEARLY"),
      csvValue: (p) =>
        `${periodPrice(p, "QUARTERLY")} / ${periodPrice(p, "SEMIANNUAL")} / ${periodPrice(p, "YEARLY")}`,
      render: (p) => (
        <div className="text-[12px] tabular-nums">
          {(["QUARTERLY", "SEMIANNUAL", "YEARLY"] as const).map((per) => {
            const auto =
              (per === "QUARTERLY"
                ? p.price_quarterly
                : per === "SEMIANNUAL"
                  ? p.price_semiannual
                  : p.price_yearly) <= 0;
            return (
              <p key={per} className={auto ? "text-navy-500" : "text-navy-900"}>
                {formatRupiah(periodPrice(p, per))}
                {auto && p.price_monthly > 0 ? " (otomatis)" : ""}
              </p>
            );
          })}
        </div>
      ),
    },
    {
      key: "limits",
      header: "Limit",
      csvValue: (p) =>
        `users ${p.max_users} stores ${p.max_stores} orders/month ${p.max_orders_monthly}`,
      render: (p) => (
        <div className="text-[12px] text-navy-700">
          <p>User: {limit(p.max_users)}</p>
          <p>Toko: {limit(p.max_stores)}</p>
          <p>
            {p.price_monthly > 0 ||
            p.price_yearly > 0 ||
            p.price_quarterly > 0 ||
            p.price_semiannual > 0
              ? "Kuota gratis/bln"
              : "Maks. pesanan/bln"}
            : {limit(p.max_orders_monthly)}
          </p>
          <p>Riwayat disimpan: {retentionLabel(p.retention_months)}</p>
          <p>
            Riwayat:{" "}
            {p.retention_months ? `${p.retention_months} bln` : "selamanya"}
          </p>
        </div>
      ),
    },
    {
      key: "modules",
      header: "Modul",
      csvValue: (p) => p.modules.join(" "),
      render: (p) => (
        <div className="flex max-w-[260px] flex-wrap gap-1">
          {p.modules.map((m) => (
            <span
              key={m}
              className="rounded-md bg-surface px-1.5 py-0.5 text-[10.5px] font-semibold text-navy-700"
            >
              {moduleLabel(m)}
            </span>
          ))}
        </div>
      ),
    },
    {
      key: "subs",
      header: "Pelanggan",
      align: "right",
      sortValue: (p) => p.subscriber_count,
      render: (p) => (
        <span className="tabular-nums">{formatNumber(p.subscriber_count)}</span>
      ),
    },
    {
      key: "status",
      header: "Status",
      sortValue: (p) => (p.is_active ? 1 : 0),
      csvValue: (p) => (p.is_active ? "ACTIVE" : "INACTIVE"),
      render: (p) => <BoStatus status={p.is_active ? "ACTIVE" : "DISABLED"} />,
    },
    {
      key: "actions",
      header: "Aksi",
      align: "right",
      render: (p) => (
        <div
          className="flex justify-end gap-1.5"
          onClick={(e) => e.stopPropagation()}
        >
          <Button
            size="sm"
            variant="outline"
            onClick={() => open(p)}
            aria-label={`Edit ${p.name}`}
          >
            <Pencil className="h-3.5 w-3.5" />
          </Button>
          <Button
            size="sm"
            variant="outline"
            onClick={() => setDeleting(p)}
            aria-label={`Hapus ${p.name}`}
            className="text-red-600"
          >
            <Trash2 className="h-3.5 w-3.5" />
          </Button>
        </div>
      ),
    },
  ];

  const num = (k: keyof Form) => (e: React.ChangeEvent<HTMLInputElement>) =>
    setForm((f) => ({ ...f, [k]: Math.max(0, Number(e.target.value) || 0) }));

  return (
    <div>
      <EnterprisePageHeader
        category="Bisnis"
        title="Paket & Harga"
        description="Atur paket langganan PROViO: harga bulanan/tahunan, limit user & toko, dan modul yang didapat."
        actions={
          <Button onClick={() => open("new")}>
            <Plus className="h-4 w-4" /> Buat Paket
          </Button>
        }
      />
      <EnterpriseDataTable
        data={plans.data ?? []}
        columns={columns}
        getRowId={(p) => p.id}
        isLoading={plans.isLoading}
        error={plans.error}
        onRetry={() => plans.refetch()}
        onRowClick={(p) => open(p)}
        searchPlaceholder="Cari kode atau nama paket…"
        searchMatcher={(p, q) =>
          `${p.code} ${p.name}`.toLowerCase().includes(q.toLowerCase())
        }
        filters={[
          {
            key: "status",
            label: "Status",
            options: [
              { value: "ACTIVE", label: "Aktif" },
              { value: "INACTIVE", label: "Nonaktif" },
            ],
          },
        ]}
        filterMatcher={(p, f) =>
          !f.status || (f.status === "ACTIVE") === p.is_active
        }
        exportFilename="provio-paket.csv"
        emptyTitle="Belum ada paket"
      />

      <Modal
        open={editing !== null}
        onClose={() => setEditing(null)}
        title={
          editing === "new"
            ? "Buat Paket Baru"
            : `Edit Paket ${editing ? editing.name : ""}`
        }
        description="Limit 0 berarti tanpa batas."
        wide
        footer={
          <>
            <Button variant="outline" onClick={() => setEditing(null)}>
              Batal
            </Button>
            <Button type="submit" form="plan-form" loading={saving}>
              Simpan
            </Button>
          </>
        }
      >
        <form
          id="plan-form"
          onSubmit={save}
          className="grid grid-cols-1 gap-4 sm:grid-cols-2"
        >
          <Field
            label="Kode paket"
            htmlFor="p-code"
            hint="Huruf kapital, angka, underscore"
          >
            <Input
              id="p-code"
              required
              value={form.code}
              onChange={(e) =>
                setForm({ ...form, code: e.target.value.toUpperCase() })
              }
              placeholder="GROWTH"
            />
          </Field>
          <Field label="Nama paket" htmlFor="p-name">
            <Input
              id="p-name"
              required
              value={form.name}
              onChange={(e) => setForm({ ...form, name: e.target.value })}
              placeholder="Growth"
            />
          </Field>
          <div className="sm:col-span-2">
            <Field label="Deskripsi" htmlFor="p-desc">
              <Textarea
                id="p-desc"
                rows={2}
                value={form.description}
                onChange={(e) =>
                  setForm({ ...form, description: e.target.value })
                }
              />
            </Field>
          </div>
          <Field label="Harga bulanan (Rp)" htmlFor="p-pm">
            <Input
              id="p-pm"
              type="number"
              min={0}
              step={1000}
              value={form.price_monthly}
              onChange={num("price_monthly")}
            />
          </Field>
          <Field
            label="Harga 3 bulan (Rp)"
            htmlFor="p-pq"
            hint={`0 = otomatis ${formatRupiah(form.price_monthly * 3)}`}
          >
            <Input
              id="p-pq"
              type="number"
              min={0}
              step={1000}
              value={form.price_quarterly}
              onChange={num("price_quarterly")}
            />
          </Field>
          <Field
            label="Harga 6 bulan (Rp)"
            htmlFor="p-ps"
            hint={`0 = otomatis ${formatRupiah(form.price_monthly * 6)}`}
          >
            <Input
              id="p-ps"
              type="number"
              min={0}
              step={1000}
              value={form.price_semiannual}
              onChange={num("price_semiannual")}
            />
          </Field>
          <Field
            label="Harga 1 tahun (Rp)"
            htmlFor="p-py"
            hint={`0 = otomatis ${formatRupiah(form.price_monthly * 12)}`}
          >
            <Input
              id="p-py"
              type="number"
              min={0}
              step={1000}
              value={form.price_yearly}
              onChange={num("price_yearly")}
            />
          </Field>
          <Field label="Maks. user" htmlFor="p-mu">
            <Input
              id="p-mu"
              type="number"
              min={0}
              value={form.max_users}
              onChange={num("max_users")}
            />
          </Field>
          <Field label="Maks. toko" htmlFor="p-ms">
            <Input
              id="p-ms"
              type="number"
              min={0}
              value={form.max_stores}
              onChange={num("max_stores")}
            />
          </Field>
          <Field
            label="Pesanan / bulan"
            htmlFor="p-mo"
            hint="Paket berbayar: kuota gratis per bulan, lebihnya memakai kuota top up. Paket gratis: batas maksimum. 0 = tanpa batas."
          >
            <Input
              id="p-mo"
              type="number"
              min={0}
              step={100}
              value={form.max_orders_monthly}
              onChange={num("max_orders_monthly")}
            />
          </Field>
          <Field
            label="Masa simpan riwayat (bulan)"
            htmlFor="p-rt"
            hint="Pesanan selesai/batal, mutasi stok, dan log lebih tua dari ini dihapus job harian. 0 = selamanya."
          >
            <Input
              id="p-rt"
              type="number"
              min={0}
              max={120}
              value={form.retention_months}
              onChange={num("retention_months")}
            />
          </Field>
          <Field
            label="Masa simpan riwayat (bulan)"
            htmlFor="p-rt"
            hint={`Pesanan selesai/batal, mutasi stok, dan log lebih tua dari ini dihapus otomatis. 0 = selamanya. Sekarang: ${retentionLabel(form.retention_months)}`}
          >
            <Input
              id="p-rt"
              type="number"
              min={0}
              max={120}
              value={form.retention_months}
              onChange={num("retention_months")}
            />
          </Field>
          <Field label="Urutan tampil" htmlFor="p-so">
            <Input
              id="p-so"
              type="number"
              min={0}
              value={form.sort_order}
              onChange={num("sort_order")}
            />
          </Field>
          <div className="flex items-end">
            <Checkbox
              checked={form.is_active}
              onChange={(v) => setForm({ ...form, is_active: v })}
              label="Paket aktif"
              hint="Paket nonaktif tidak bisa dipilih untuk langganan baru"
            />
          </div>
          <div className="sm:col-span-2">
            <p className="mb-2 text-sm font-medium text-navy-700">
              Modul PROViO
            </p>
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
              {PROVIO_MODULES.map((m) => (
                <Checkbox
                  key={m.code}
                  label={m.label}
                  checked={form.modules.includes(m.code)}
                  onChange={(v) =>
                    setForm((f) => ({
                      ...f,
                      modules: v
                        ? [...f.modules, m.code]
                        : f.modules.filter((x) => x !== m.code),
                    }))
                  }
                />
              ))}
            </div>
          </div>
        </form>
      </Modal>

      <ConfirmDialog
        open={deleting !== null}
        onClose={() => setDeleting(null)}
        onConfirm={() => deleting && remove(deleting)}
        title="Hapus paket?"
        description={
          deleting
            ? `Paket ${deleting.name} akan dihapus permanen. Paket yang masih dipakai langganan tidak bisa dihapus.`
            : ""
        }
        confirmLabel="Hapus"
        tone="danger"
      />

      <RetentionPanel />
    </div>
  );
}
