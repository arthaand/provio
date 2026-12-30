"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Edit3, FileSpreadsheet, Plus, Trash2 } from "lucide-react";
import { useMemo, useState } from "react";
import {
  ConfirmDialog,
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { api, errorMessage } from "@/lib/api/client";
import { useCan, useSession } from "@/lib/auth/session";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { formatNumber } from "@/lib/utils/format";

type CostCategory = { id: number; name: string };

type ExpenseEntry = {
  id: string;
  entry_code: string;
  merchant_id: string;
  seller_store_id: string;
  store_code: string;
  store_name: string;
  category_id: number;
  category_name: string;
  entry_date: string;
  title: string;
  vendor: string;
  payment_method: string;
  amount: number;
  status: "DRAFT" | "POSTED" | "VOID";
  reference_no: string;
  notes: string;
  created_by_email: string;
};

type ExpenseDraft = {
  id: string | null;
  seller_store_id: string;
  category_id: number | "";
  entry_date: string;
  title: string;
  vendor: string;
  payment_method: string;
  amount: string;
  status: "DRAFT" | "POSTED" | "VOID";
  reference_no: string;
  notes: string;
};

const PAYMENT_METHODS = [
  { value: "BANK_TRANSFER", label: "Transfer Bank" },
  { value: "VIRTUAL_ACCOUNT", label: "Virtual Account" },
  { value: "CORPORATE_CARD", label: "Kartu Korporat" },
  { value: "PETTY_CASH", label: "Kas Kecil (Petty Cash)" },
  { value: "MARKETPLACE_BALANCE", label: "Potong Saldo Marketplace" },
];

export default function FinanceExpensesPage() {
  const me = useSession();
  const queryClient = useQueryClient();
  // Hooks run unconditionally: `useCan(a) || useCan(b)` skipped the second call.
  const canWriteA = useCan("catalog:write");
  const canWriteB = useCan("integrations:write");
  const canWrite = canWriteA || canWriteB;
  const { activeStore, visibleStores, canViewAllStores, selectedStoreScope } = useSellerStores();

  const [draft, setDraft] = useState<ExpenseDraft | null>(null);
  const [removing, setRemoving] = useState<ExpenseEntry | null>(null);
  const [formErr, setFormErr] = useState<string | null>(null);
  const [statusFilter, setStatusFilter] = useState<string>("ALL");

  const storeParam =
    selectedStoreScope === "NONE"
      ? "00000000-0000-0000-0000-000000000000"
      : selectedStoreScope !== "ALL"
        ? activeStore?.id || selectedStoreScope
        : undefined;

  const categoriesQuery = useQuery({
    queryKey: ["provio-finance-cost-categories"],
    queryFn: () => api<CostCategory[]>("/finance/costs/categories"),
  });

  const expensesQuery = useQuery({
    queryKey: ["provio-finance-expenses", me.user_id, selectedStoreScope, statusFilter],
    queryFn: () =>
      api<{ items: ExpenseEntry[] }>("/finance/expenses", {
        query: {
          status: statusFilter !== "ALL" ? statusFilter : undefined,
          store_id: storeParam,
        },
      }),
    enabled: selectedStoreScope !== "NONE",
  });

  const categories = categoriesQuery.data ?? [];
  const items = expensesQuery.data?.items ?? [];

  const totals = useMemo(() => {
    let posted = 0;
    let draftAmt = 0;
    let postedCnt = 0;
    for (const it of items) {
      if (it.status === "POSTED") {
        posted += it.amount;
        postedCnt++;
      } else if (it.status === "DRAFT") {
        draftAmt += it.amount;
      }
    }
    return { posted, draftAmt, postedCnt };
  }, [items]);

  const saveMut = useMutation({
    mutationFn: async (d: ExpenseDraft) => {
      const amt = Number(d.amount.replace(/[^\d.]/g, ""));
      if (!d.title.trim()) throw new Error("Judul pengeluaran wajib diisi.");
      if (!d.category_id) throw new Error("Pilih kategori biaya.");
      if (!(amt > 0)) throw new Error("Nominal harus lebih dari Rp 0.");
      if (!canViewAllStores && !d.seller_store_id) {
        throw new Error("Pilih Store yang diizinkan pada akun Anda.");
      }
      const body = {
        seller_store_id: d.seller_store_id,
        category_id: Number(d.category_id),
        entry_date: d.entry_date,
        title: d.title.trim(),
        vendor: d.vendor.trim(),
        payment_method: d.payment_method,
        amount: amt,
        status: d.status,
        reference_no: d.reference_no.trim(),
        notes: d.notes.trim(),
      };
      if (d.id) {
        return api<ExpenseEntry>(`/finance/expenses/${d.id}`, { method: "PUT", body });
      }
      return api<ExpenseEntry>("/finance/expenses", { method: "POST", body });
    },
    onSuccess: () => {
      setDraft(null);
      setFormErr(null);
      void queryClient.invalidateQueries({ queryKey: ["provio-finance-expenses"] });
      void queryClient.invalidateQueries({ queryKey: ["provio-finance-overview"] });
    },
    onError: (err) => {
      setFormErr(err instanceof Error ? err.message : errorMessage(err));
    },
  });

  const deleteMut = useMutation({
    mutationFn: (id: string) => api(`/finance/expenses/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      setRemoving(null);
      void queryClient.invalidateQueries({ queryKey: ["provio-finance-expenses"] });
      void queryClient.invalidateQueries({ queryKey: ["provio-finance-overview"] });
    },
  });

  function openNew() {
    setFormErr(null);
    setDraft({
      id: null,
      seller_store_id: activeStore?.id ?? (!canViewAllStores ? (visibleStores[0]?.id ?? "") : ""),
      category_id: categories[0]?.id ?? "",
      entry_date: new Date().toISOString().slice(0, 10),
      title: "",
      vendor: "",
      payment_method: "BANK_TRANSFER",
      amount: "",
      status: "POSTED",
      reference_no: "",
      notes: "",
    });
  }

  function openEdit(r: ExpenseEntry) {
    setFormErr(null);
    setDraft({
      id: r.id,
      seller_store_id: r.seller_store_id,
      category_id: r.category_id,
      entry_date: r.entry_date,
      title: r.title,
      vendor: r.vendor,
      payment_method: r.payment_method || "BANK_TRANSFER",
      amount: String(r.amount),
      status: r.status,
      reference_no: r.reference_no,
      notes: r.notes,
    });
  }

  const columns: TableColumn<ExpenseEntry>[] = [
    {
      key: "code",
      header: "Kode & Tanggal",
      sortValue: (r) => r.entry_date,
      csvValue: (r) => `${r.entry_code} (${r.entry_date})`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12px] font-bold text-[#0F172A]">{r.entry_code}</p>
          <p className="text-[11px] text-[#64748B]">{r.entry_date}</p>
        </div>
      ),
    },
    {
      key: "title",
      header: "Rincian Pengeluaran",
      sortValue: (r) => r.title,
      csvValue: (r) => `${r.title} (${r.vendor})`,
      render: (r) => (
        <div>
          <p className="font-semibold text-[#0F172A]">{r.title}</p>
          <p className="text-[11px] text-[#64748B]">
            {r.vendor || "Internal"}
            {r.reference_no ? ` · Ref: ${r.reference_no}` : ""}
          </p>
        </div>
      ),
    },
    {
      key: "store",
      header: "Store & Kategori",
      sortValue: (r) => r.category_name,
      csvValue: (r) => `${r.store_code || "ALL"} | ${r.category_name}`,
      render: (r) => (
        <div>
          <p className="text-[12px] font-semibold text-[#334155]">{r.category_name}</p>
          <p className="text-[11px] text-[#64748B]">
            {r.store_code ? `${r.store_code} · ${r.store_name}` : "Semua Store (Umum)"}
          </p>
        </div>
      ),
    },
    {
      key: "amount",
      header: "Nominal",
      align: "right",
      sortValue: (r) => r.amount,
      csvValue: (r) => r.amount,
      render: (r) => <strong className="font-mono text-[#0F172A]">{formatIDR(r.amount)}</strong>,
    },
    {
      key: "status",
      header: "Status",
      align: "center",
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} />,
    },
    {
      key: "actions",
      header: "Aksi",
      align: "right",
      render: (r) =>
        canWrite ? (
          <div className="inline-flex items-center gap-1.5">
            <button
              type="button"
              onClick={() => openEdit(r)}
              className="inline-flex items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-2.5 py-1 text-[11.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
            >
              <Edit3 className="h-3.5 w-3.5" />
              <span>Ubah</span>
            </button>
            <button
              type="button"
              onClick={() => setRemoving(r)}
              className="inline-flex items-center gap-1 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-2.5 py-1 text-[11.5px] font-semibold text-[#B91C1C] hover:bg-[#FEE2E2]"
            >
              <Trash2 className="h-3.5 w-3.5" />
            </button>
          </div>
        ) : null,
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="PROVIO FINANCE · OPERATIONAL EXPENSE LEDGER"
        title="Expense Ledger (Jurnal Pengeluaran)"
        description="Pencatatan pengeluaran aktual non-pesanan (invoice vendor, biaya operasional insidental, ekspedisi, perlengkapan gudang, pajak) pada schema finance."
        actions={
          canWrite && (
            <button
              type="button"
              onClick={openNew}
              disabled={selectedStoreScope === "NONE"}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#059669] px-4 text-[12.5px] font-semibold text-white hover:bg-[#047857] disabled:opacity-50"
            >
              <Plus className="h-4 w-4" />
              <span>Catat Pengeluaran</span>
            </button>
          )
        }
      />

      <section className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
        <EnterpriseKpiCard
          label="Total Pengeluaran Posted"
          value={formatIDRCompact(totals.posted)}
          subtext={`${formatNumber(totals.postedCnt)} jurnal dibukukan ke P&L`}
          icon={<FileSpreadsheet className="h-4 w-4" />}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label="Draft Menunggu Posting"
          value={formatIDRCompact(totals.draftAmt)}
          subtext="Belum masuk pengurang laba bersih"
          icon={<FileSpreadsheet className="h-4 w-4" />}
          tone="amber"
        />
        <EnterpriseKpiCard
          label="Total Entri Tercatat"
          value={formatNumber(items.length)}
          subtext="Tersimpan di finance.expense_entries"
          icon={<FileSpreadsheet className="h-4 w-4" />}
        />
      </section>

      <div className="flex flex-wrap items-center gap-1.5">
        {["ALL", "POSTED", "DRAFT", "VOID"].map((st) => (
          <button
            key={st}
            type="button"
            onClick={() => setStatusFilter(st)}
            className={`rounded-xl px-3 py-1.5 text-[12px] font-semibold ${
              statusFilter === st
                ? "bg-[#059669] text-white"
                : "bg-white text-[#475569] ring-1 ring-[#E2E8F0] hover:bg-[#F8FAFC]"
            }`}
          >
            {st === "ALL" ? "Semua Status" : st}
          </button>
        ))}
      </div>

      <EnterpriseDataTable
        data={items}
        columns={columns}
        getRowId={(r) => r.id}
        exportFilename="provio-finance-expenses"
        isLoading={expensesQuery.isLoading}
        emptyTitle="Belum ada jurnal pengeluaran tercatat."
      />

      <DetailDrawer
        open={draft !== null}
        onClose={() => !saveMut.isPending && setDraft(null)}
        title={draft?.id ? "Ubah Jurnal Pengeluaran" : "Catat Pengeluaran Baru"}
        subtitle="Tersimpan langsung pada tabel finance.expense_entries sesuai cakupan Store."
        footer={
          <div className="flex w-full gap-2">
            <button
              type="button"
              disabled={saveMut.isPending}
              onClick={() => draft && saveMut.mutate(draft)}
              className="inline-flex h-10 flex-1 items-center justify-center rounded-xl bg-[#059669] px-4 text-[13px] font-semibold text-white hover:bg-[#047857] disabled:opacity-60"
            >
              {saveMut.isPending ? "Menyimpan…" : "Simpan Jurnal"}
            </button>
            <button
              type="button"
              disabled={saveMut.isPending}
              onClick={() => setDraft(null)}
              className="inline-flex h-10 items-center justify-center rounded-xl border border-[#CBD5E1] px-4 text-[13px] font-semibold text-[#334155]"
            >
              Batal
            </button>
          </div>
        }
      >
        {draft && (
          <div className="space-y-4 text-[13px]">
            {formErr && <p className="rounded-xl bg-[#FEF2F2] px-3 py-2 text-[#B91C1C]">{formErr}</p>}

            <label className="block space-y-1">
              <span className="font-semibold text-[#334155]">Judul Pengeluaran</span>
              <input
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3"
                value={draft.title}
                onChange={(e) => setDraft({ ...draft, title: e.target.value })}
                placeholder="mis. Pembelian Kardus & Bubble Wrap Gudang"
              />
            </label>

            <div className="grid grid-cols-2 gap-3">
              <label className="block space-y-1">
                <span className="font-semibold text-[#334155]">Store</span>
                <select
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3"
                  value={draft.seller_store_id}
                  onChange={(e) => setDraft({ ...draft, seller_store_id: e.target.value })}
                >
                  {canViewAllStores && <option value="">Semua Store (Umum)</option>}
                  {visibleStores.map((st) => (
                    <option key={st.id} value={st.id}>
                      {st.storeCode} · {st.storeName}
                    </option>
                  ))}
                </select>
              </label>

              <label className="block space-y-1">
                <span className="font-semibold text-[#334155]">Kategori Biaya</span>
                <select
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3"
                  value={draft.category_id}
                  onChange={(e) => setDraft({ ...draft, category_id: e.target.value ? Number(e.target.value) : "" })}
                >
                  <option value="">Pilih kategori</option>
                  {categories.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </select>
              </label>
            </div>

            <div className="grid grid-cols-2 gap-3">
              <label className="block space-y-1">
                <span className="font-semibold text-[#334155]">Tanggal</span>
                <input
                  type="date"
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3"
                  value={draft.entry_date}
                  onChange={(e) => setDraft({ ...draft, entry_date: e.target.value })}
                />
              </label>

              <label className="block space-y-1">
                <span className="font-semibold text-[#334155]">Nominal (Rp)</span>
                <input
                  inputMode="numeric"
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-right font-mono"
                  value={draft.amount}
                  onChange={(e) => setDraft({ ...draft, amount: e.target.value.replace(/[^\d]/g, "") })}
                  placeholder="250000"
                />
              </label>
            </div>

            <div className="grid grid-cols-2 gap-3">
              <label className="block space-y-1">
                <span className="font-semibold text-[#334155]">Vendor / Penerima</span>
                <input
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3"
                  value={draft.vendor}
                  onChange={(e) => setDraft({ ...draft, vendor: e.target.value })}
                  placeholder="Opsional"
                />
              </label>

              <label className="block space-y-1">
                <span className="font-semibold text-[#334155]">Metode Pembayaran</span>
                <select
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3"
                  value={draft.payment_method}
                  onChange={(e) => setDraft({ ...draft, payment_method: e.target.value })}
                >
                  {PAYMENT_METHODS.map((pm) => (
                    <option key={pm.value} value={pm.value}>
                      {pm.label}
                    </option>
                  ))}
                </select>
              </label>
            </div>

            <div className="grid grid-cols-2 gap-3">
              <label className="block space-y-1">
                <span className="font-semibold text-[#334155]">No. Referensi / Invoice</span>
                <input
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3"
                  value={draft.reference_no}
                  onChange={(e) => setDraft({ ...draft, reference_no: e.target.value })}
                  placeholder="INV-..."
                />
              </label>

              <label className="block space-y-1">
                <span className="font-semibold text-[#334155]">Status Jurnal</span>
                <select
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3"
                  value={draft.status}
                  onChange={(e) => setDraft({ ...draft, status: e.target.value as ExpenseDraft["status"] })}
                >
                  <option value="POSTED">POSTED (Masuk P&amp;L)</option>
                  <option value="DRAFT">DRAFT</option>
                  <option value="VOID">VOID (Dibatalkan)</option>
                </select>
              </label>
            </div>

            <label className="block space-y-1">
              <span className="font-semibold text-[#334155]">Catatan</span>
              <textarea
                className="min-h-[72px] w-full rounded-xl border border-[#CBD5E1] p-3"
                value={draft.notes}
                onChange={(e) => setDraft({ ...draft, notes: e.target.value })}
                placeholder="Catatan tambahan"
              />
            </label>
          </div>
        )}
      </DetailDrawer>

      <ConfirmDialog
        open={removing !== null}
        onClose={() => setRemoving(null)}
        onConfirm={() => removing && deleteMut.mutate(removing.id)}
        title="Hapus jurnal pengeluaran?"
        description={removing ? `${removing.entry_code} (${removing.title}) akan dihapus dari finance.expense_entries.` : ""}
        confirmLabel="Hapus"
        tone="danger"
      />
    </div>
  );
}
