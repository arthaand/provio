"use client";

import { useQueryClient } from "@tanstack/react-query";
import { Pencil, Plus, SlidersHorizontal, Trash2 } from "lucide-react";
import { useMemo, useState } from "react";
import { Button } from "@/components/ui/button";
import { Field, Input, Textarea } from "@/components/ui/form";
import { ConfirmDialog, EnterpriseDataTable, EnterpriseKpiCard, EnterprisePageHeader, type TableColumn } from "@/components/enterprise/enterprise-ui";
import { cn, formatDateTime, formatNumber } from "@/lib/utils/format";
import { bo, formatRupiah, formatRupiahUnit } from "../api";
import { BoStatus, Checkbox, Modal, useBoList, useToast } from "../ui";

type TokenPackage = {
  id: string;
  code: string;
  name: string;
  description: string;
  tokens: number;
  bonus: number;
  price: number;
  is_active: boolean;
  sort_order: number;
  sold_count: number;
};
type Wallet = {
  merchant_id: string;
  merchant_name: string;
  owner_email: string;
  balance: number;
  total_topup: number;
  total_used: number;
  last_activity: string | null;
};
type Ledger = {
  id: number;
  merchant_id: string;
  merchant_name: string;
  delta: number;
  balance_after: number;
  activity: string;
  reference: string;
  notes: string;
  created_by: string;
  created_at: string;
};

type Tab = "wallets" | "packages" | "ledger";

const activityLabel = (a: string) =>
  a === "TOPUP" ? "Top up" : a === "ADJUSTMENT" ? "Penyesuaian" : a.startsWith("USAGE:") ? `Pesanan diproses · ${a.slice(6).replaceAll("_", " ")}` : a;

export function TokensView() {
  const [tab, setTab] = useState<Tab>("wallets");
  return (
    <div>
      <EnterprisePageHeader category="Bisnis" title="Kuota Pesanan" description="Sisa kuota pesanan tiap merchant, paket top up, dan riwayat seluruh pemakaian kuota." />
      <div className="mb-4 inline-flex rounded-xl bg-black/[0.05] p-1" role="tablist">
        {(
          [
            ["wallets", "Kuota Merchant"],
            ["packages", "Paket Kuota"],
            ["ledger", "Riwayat Kuota"],
          ] as const
        ).map(([k, l]) => (
          <button
            key={k}
            role="tab"
            aria-selected={tab === k}
            onClick={() => setTab(k)}
            className={cn("rounded-lg px-3.5 py-1.5 text-[13px] font-medium transition", tab === k ? "bg-white text-navy-900 shadow-sm" : "text-navy-500 hover:text-navy-900")}
          >
            {l}
          </button>
        ))}
      </div>
      {tab === "wallets" && <WalletsTab />}
      {tab === "packages" && <PackagesTab />}
      {tab === "ledger" && <LedgerTab />}
    </div>
  );
}

/* ------------------------------------------------------------ wallets */

function WalletsTab() {
  const qc = useQueryClient();
  const toast = useToast();
  const wallets = useBoList<Wallet>(["token-wallets"], "/token-wallets");
  const rows = useMemo(() => wallets.data ?? [], [wallets.data]);
  const [target, setTarget] = useState<Wallet | null>(null);
  const [delta, setDelta] = useState(0);
  const [notes, setNotes] = useState("");
  const [saving, setSaving] = useState(false);

  const kpi = useMemo(
    () => ({
      balance: rows.reduce((a, w) => a + w.balance, 0),
      topup: rows.reduce((a, w) => a + w.total_topup, 0),
      used: rows.reduce((a, w) => a + w.total_used, 0),
      empty: rows.filter((w) => w.balance === 0).length,
    }),
    [rows],
  );

  async function adjust(e: React.FormEvent) {
    e.preventDefault();
    if (!target) return;
    setSaving(true);
    try {
      const r = await bo<{ balance: number }>(`/token-wallets/${target.merchant_id}/adjust`, { method: "POST", body: { delta, notes } });
      toast.success(`Saldo ${target.merchant_name} sekarang ${formatNumber(r.balance)} pesanan.`);
      setTarget(null);
      qc.invalidateQueries({ queryKey: ["backoffice"] });
    } catch (err) {
      toast.error(err);
    } finally {
      setSaving(false);
    }
  }

  const columns: TableColumn<Wallet>[] = [
    {
      key: "merchant",
      header: "Merchant",
      sortValue: (w) => w.merchant_name.toLowerCase(),
      csvValue: (w) => w.merchant_name,
      render: (w) => (
        <div>
          <p className="font-semibold text-navy-900">{w.merchant_name}</p>
          <p className="text-[11.5px] text-navy-500">{w.owner_email || "—"}</p>
        </div>
      ),
    },
    { key: "balance", header: "Sisa kuota", align: "right", sortValue: (w) => w.balance, render: (w) => <span className={cn("font-semibold tabular-nums", w.balance === 0 && "text-navy-300")}>{formatNumber(w.balance)}</span> },
    { key: "topup", header: "Total top up", align: "right", sortValue: (w) => w.total_topup, render: (w) => <span className="tabular-nums">{formatNumber(w.total_topup)}</span> },
    { key: "used", header: "Total terpakai", align: "right", sortValue: (w) => w.total_used, render: (w) => <span className="tabular-nums">{formatNumber(w.total_used)}</span> },
    { key: "last", header: "Aktivitas terakhir", sortValue: (w) => w.last_activity ?? "", csvValue: (w) => w.last_activity ?? "", render: (w) => <span className="text-[12px]">{formatDateTime(w.last_activity)}</span> },
    {
      key: "actions",
      header: "Aksi",
      align: "right",
      render: (w) => (
        <Button
          size="sm"
          variant="outline"
          onClick={() => {
            setTarget(w);
            setDelta(0);
            setNotes("");
          }}
        >
          <SlidersHorizontal className="h-3.5 w-3.5" /> Sesuaikan
        </Button>
      ),
    },
  ];

  return (
    <>
      <div className="mb-4 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <EnterpriseKpiCard label="Total sisa kuota beredar" value={formatNumber(kpi.balance)} />
        <EnterpriseKpiCard label="Total kuota dibeli" value={formatNumber(kpi.topup)} tone="emerald" />
        <EnterpriseKpiCard label="Total pesanan diproses" value={formatNumber(kpi.used)} />
        <EnterpriseKpiCard label="Merchant kuota habis" value={formatNumber(kpi.empty)} tone={kpi.empty ? "amber" : "default"} />
      </div>
      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(w) => w.merchant_id}
        isLoading={wallets.isLoading}
        error={wallets.error}
        onRetry={() => wallets.refetch()}
        searchPlaceholder="Cari merchant atau email owner…"
        searchMatcher={(w, q) => `${w.merchant_name} ${w.owner_email}`.toLowerCase().includes(q.toLowerCase())}
        filters={[{ key: "bal", label: "Kuota", options: [{ value: "HAS", label: "Masih ada kuota" }, { value: "ZERO", label: "Kuota habis" }] }]}
        filterMatcher={(w, f) => !f.bal || (f.bal === "ZERO" ? w.balance === 0 : w.balance > 0)}
        exportFilename="provio-kuota-pesanan-merchant.csv"
        emptyTitle="Belum ada merchant"
      />
      <Modal
        open={!!target}
        onClose={() => setTarget(null)}
        title={`Sesuaikan kuota pesanan · ${target?.merchant_name ?? ""}`}
        description={target ? `Sisa kuota saat ini ${formatNumber(target.balance)} pesanan. Gunakan angka negatif untuk mengurangi.` : undefined}
        footer={
          <>
            <Button variant="outline" onClick={() => setTarget(null)}>
              Batal
            </Button>
            <Button type="submit" form="adjust-form" loading={saving} disabled={!delta || !notes.trim()}>
              Simpan penyesuaian
            </Button>
          </>
        }
      >
        <form id="adjust-form" onSubmit={adjust} className="space-y-4">
          <Field label="Jumlah pesanan (+ tambah / − kurangi)" htmlFor="adj-delta" hint={target && delta ? `Kuota baru: ${formatNumber(target.balance + delta)} pesanan` : undefined}>
            <Input id="adj-delta" type="number" step={100} value={delta || ""} onChange={(e) => setDelta(Math.trunc(Number(e.target.value) || 0))} placeholder="mis. 5000 atau -1000" />
          </Field>
          <Field label="Alasan" htmlFor="adj-notes" hint="Tercatat di riwayat kuota merchant dan audit log.">
            <Textarea id="adj-notes" rows={2} required value={notes} onChange={(e) => setNotes(e.target.value)} placeholder="Bonus promo, koreksi pemakaian, kompensasi gangguan…" />
          </Field>
        </form>
      </Modal>
    </>
  );
}

/* ------------------------------------------------------------ packages */

type PkgForm = Omit<TokenPackage, "id" | "sold_count">;
const emptyPkg: PkgForm = { code: "", name: "", description: "", tokens: 10000, bonus: 0, price: 50000, is_active: true, sort_order: 0 };

function PackagesTab() {
  const qc = useQueryClient();
  const toast = useToast();
  const pkgs = useBoList<TokenPackage>(["token-packages"], "/token-packages");
  const [editing, setEditing] = useState<TokenPackage | "new" | null>(null);
  const [form, setForm] = useState<PkgForm>(emptyPkg);
  const [saving, setSaving] = useState(false);
  const [deleting, setDeleting] = useState<TokenPackage | null>(null);

  function open(p: TokenPackage | "new") {
    setEditing(p);
    setForm(p === "new" ? emptyPkg : { code: p.code, name: p.name, description: p.description, tokens: p.tokens, bonus: p.bonus, price: p.price, is_active: p.is_active, sort_order: p.sort_order });
  }

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    try {
      if (editing === "new") await bo("/token-packages", { method: "POST", body: form });
      else if (editing) await bo(`/token-packages/${editing.id}`, { method: "PUT", body: form });
      toast.success("Paket kuota disimpan.");
      setEditing(null);
      qc.invalidateQueries({ queryKey: ["backoffice"] });
    } catch (err) {
      toast.error(err);
    } finally {
      setSaving(false);
    }
  }

  async function remove(p: TokenPackage) {
    try {
      await bo(`/token-packages/${p.id}`, { method: "DELETE" });
      toast.success(`Paket ${p.name} dihapus.`);
      qc.invalidateQueries({ queryKey: ["backoffice"] });
    } catch (err) {
      toast.error(err);
    } finally {
      setDeleting(null);
    }
  }

  const num = (k: keyof PkgForm) => (e: React.ChangeEvent<HTMLInputElement>) => setForm((f) => ({ ...f, [k]: Math.max(0, Math.trunc(Number(e.target.value) || 0)) }));
  const perOrder = (p: { price: number; tokens: number; bonus: number }) => (p.tokens + p.bonus > 0 ? p.price / (p.tokens + p.bonus) : 0);

  const columns: TableColumn<TokenPackage>[] = [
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
      key: "tokens",
      header: "Pesanan",
      align: "right",
      sortValue: (p) => p.tokens + p.bonus,
      render: (p) => (
        <div className="tabular-nums">
          <p className="font-semibold">{formatNumber(p.tokens + p.bonus)}</p>
          {p.bonus > 0 && <p className="text-[11px] text-emerald-700">+{formatNumber(p.bonus)} bonus</p>}
        </div>
      ),
    },
    { key: "price", header: "Harga", align: "right", sortValue: (p) => p.price, render: (p) => <span className="font-medium tabular-nums">{formatRupiah(p.price)}</span> },
    { key: "perk", header: "Harga / pesanan", align: "right", sortValue: (p) => perOrder(p), render: (p) => <span className="tabular-nums text-navy-500">{formatRupiahUnit(perOrder(p))}</span> },
    { key: "sold", header: "Terjual", align: "right", sortValue: (p) => p.sold_count, render: (p) => <span className="tabular-nums">{formatNumber(p.sold_count)}</span> },
    { key: "status", header: "Status", sortValue: (p) => (p.is_active ? 1 : 0), csvValue: (p) => (p.is_active ? "ACTIVE" : "INACTIVE"), render: (p) => <BoStatus status={p.is_active ? "ACTIVE" : "DISABLED"} /> },
    {
      key: "actions",
      header: "Aksi",
      align: "right",
      render: (p) => (
        <div className="flex justify-end gap-1.5" onClick={(e) => e.stopPropagation()}>
          <Button size="sm" variant="outline" onClick={() => open(p)} aria-label={`Edit ${p.name}`}>
            <Pencil className="h-3.5 w-3.5" />
          </Button>
          <Button size="sm" variant="outline" className="text-red-600" onClick={() => setDeleting(p)} aria-label={`Hapus ${p.name}`}>
            <Trash2 className="h-3.5 w-3.5" />
          </Button>
        </div>
      ),
    },
  ];

  return (
    <>
      <EnterpriseDataTable
        data={pkgs.data ?? []}
        columns={columns}
        getRowId={(p) => p.id}
        isLoading={pkgs.isLoading}
        error={pkgs.error}
        onRetry={() => pkgs.refetch()}
        onRowClick={open}
        searchPlaceholder="Cari kode atau nama paket…"
        searchMatcher={(p, q) => `${p.code} ${p.name}`.toLowerCase().includes(q.toLowerCase())}
        exportFilename="provio-paket-kuota-pesanan.csv"
        emptyTitle="Belum ada paket kuota"
        toolbarRight={
          <Button size="sm" onClick={() => open("new")}>
            <Plus className="h-4 w-4" /> Buat Paket
          </Button>
        }
      />
      <Modal
        open={editing !== null}
        onClose={() => setEditing(null)}
        title={editing === "new" ? "Buat Paket Kuota Pesanan" : "Edit Paket Kuota Pesanan"}
        description={`Harga per pesanan: ${formatRupiahUnit(perOrder(form))}`}
        wide
        footer={
          <>
            <Button variant="outline" onClick={() => setEditing(null)}>
              Batal
            </Button>
            <Button type="submit" form="pkg-form" loading={saving}>
              Simpan
            </Button>
          </>
        }
      >
        <form id="pkg-form" onSubmit={save} className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Field label="Kode" htmlFor="tp-code" hint="Huruf kapital, angka, underscore">
            <Input id="tp-code" required value={form.code} onChange={(e) => setForm({ ...form, code: e.target.value.toUpperCase() })} placeholder="PESANAN_250K" />
          </Field>
          <Field label="Nama paket" htmlFor="tp-name">
            <Input id="tp-name" required value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} placeholder="Paket Enterprise" />
          </Field>
          <div className="sm:col-span-2">
            <Field label="Deskripsi" htmlFor="tp-desc">
              <Textarea id="tp-desc" rows={2} value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })} />
            </Field>
          </div>
          <Field label="Jumlah pesanan" htmlFor="tp-tokens">
            <Input id="tp-tokens" type="number" min={1} step={1000} required value={form.tokens} onChange={num("tokens")} />
          </Field>
          <Field label="Bonus pesanan" htmlFor="tp-bonus" hint="Opsional, untuk promo">
            <Input id="tp-bonus" type="number" min={0} step={500} value={form.bonus} onChange={num("bonus")} />
          </Field>
          <Field label="Harga (Rp)" htmlFor="tp-price">
            <Input id="tp-price" type="number" min={0} step={1000} required value={form.price} onChange={num("price")} />
          </Field>
          <Field label="Urutan tampil" htmlFor="tp-sort">
            <Input id="tp-sort" type="number" min={0} value={form.sort_order} onChange={num("sort_order")} />
          </Field>
          <div className="sm:col-span-2">
            <Checkbox checked={form.is_active} onChange={(v) => setForm({ ...form, is_active: v })} label="Paket aktif" hint="Paket nonaktif tidak tampil di halaman top up merchant" />
          </div>
        </form>
      </Modal>
      <ConfirmDialog
        open={!!deleting}
        onClose={() => setDeleting(null)}
        onConfirm={() => deleting && remove(deleting)}
        title="Hapus paket kuota?"
        description={deleting ? `Paket ${deleting.name} akan dihapus. Paket yang sudah pernah dibeli tidak bisa dihapus, nonaktifkan saja.` : ""}
        confirmLabel="Hapus"
        tone="danger"
      />
    </>
  );
}

/* ------------------------------------------------------------ ledger */

function LedgerTab() {
  const ledger = useBoList<Ledger>(["token-ledger"], "/token-ledger");
  const columns: TableColumn<Ledger>[] = [
    { key: "time", header: "Waktu", sortValue: (e) => e.created_at, csvValue: (e) => e.created_at, render: (e) => <span className="text-[12px]">{formatDateTime(e.created_at)}</span> },
    { key: "merchant", header: "Merchant", sortValue: (e) => e.merchant_name, render: (e) => <span className="font-medium text-navy-900">{e.merchant_name}</span> },
    {
      key: "activity",
      header: "Aktivitas",
      sortValue: (e) => e.activity,
      csvValue: (e) => e.activity,
      render: (e) => (
        <div className="max-w-[320px] whitespace-normal">
          <p className="font-medium">{activityLabel(e.activity)}</p>
          {(e.reference || e.notes) && <p className="text-[11.5px] text-navy-500">{[e.reference, e.notes].filter(Boolean).join(" · ")}</p>}
        </div>
      ),
    },
    {
      key: "delta",
      header: "Pesanan",
      align: "right",
      sortValue: (e) => e.delta,
      render: (e) => (
        <span className={cn("font-semibold tabular-nums", e.delta > 0 ? "text-emerald-700" : "text-navy-900")}>
          {e.delta > 0 ? "+" : "−"}
          {formatNumber(Math.abs(e.delta))}
        </span>
      ),
    },
    { key: "after", header: "Sisa kuota setelah", align: "right", sortValue: (e) => e.balance_after, render: (e) => <span className="tabular-nums">{formatNumber(e.balance_after)}</span> },
    { key: "by", header: "Oleh", sortValue: (e) => e.created_by, render: (e) => <span className="text-[12px] text-navy-500">{e.created_by || "sistem"}</span> },
  ];
  return (
    <EnterpriseDataTable
      data={ledger.data ?? []}
      columns={columns}
      getRowId={(e) => String(e.id)}
      isLoading={ledger.isLoading}
      error={ledger.error}
      onRetry={() => ledger.refetch()}
      searchPlaceholder="Cari merchant, invoice, atau catatan…"
      searchMatcher={(e, q) => `${e.merchant_name} ${e.reference} ${e.notes} ${e.activity}`.toLowerCase().includes(q.toLowerCase())}
      filters={[
        {
          key: "kind",
          label: "Jenis",
          options: [
            { value: "TOPUP", label: "Top up" },
            { value: "USAGE", label: "Pesanan diproses" },
            { value: "ADJUSTMENT", label: "Penyesuaian" },
          ],
        },
      ]}
      filterMatcher={(e, f) => !f.kind || e.activity === f.kind || e.activity.startsWith(f.kind + ":")}
      exportFilename="provio-riwayat-kuota-pesanan.csv"
      defaultPageSize={20}
      emptyTitle="Belum ada riwayat kuota"
    />
  );
}
