"use client";

import { ExternalLink, Link2, Plus, Save, Trash2 } from "lucide-react";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import { EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import {
  PAYMENT_TERM_LABEL,
  PAYMENT_TERMS,
  usePurchaseMutations,
  useSupplier,
  useSuppliers,
  type PaymentTerms,
  type ProductLink,
  type SupplierInput,
  type SupplierStatus,
} from "@/features/purchase/api";
import { ParentSkuPicker } from "@/features/purchase/parent-sku-picker";
import {
  BackLink,
  ErrorBanner,
  Field,
  FormSection,
  inputCls,
  LoadingCard,
  primaryBtn,
  secondaryBtn,
  textareaCls,
} from "@/features/purchase/ui";
import { CategoryAutocomplete } from "@/features/purchase/category-autocomplete";
import { errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";

const EMPTY: SupplierInput = {
  code: "",
  name: "",
  contactPerson: "",
  phone: "",
  email: "",
  address: "",
  website: "",
  productName: "",
  productCategory: "",
  productLinks: [],
  productLinkDetails: [{ url: "", parentSku: "" }],
  paymentTerms: "NET_30",
  status: "ACTIVE",
  notes: "",
};

/** Add (no supplierId) or edit a supplier on its own page. */
export function SupplierFormView({ supplierId }: { supplierId?: string }) {
  const router = useRouter();
  const canWrite = useCan("catalog:write");
  const editing = Boolean(supplierId);
  const supplierQuery = useSupplier(supplierId);
  const suppliersQuery = useSuppliers();
  const { saveSupplier } = usePurchaseMutations();

  const [form, setForm] = useState<SupplierInput>(EMPTY);
  const [loaded, setLoaded] = useState(!editing);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Fill the form once: from the supplier being edited, or with a suggested code.
  useEffect(() => {
    if (loaded) return;
    if (editing && supplierQuery.data) {
      const s = supplierQuery.data;
      setForm({
        code: s.code,
        name: s.name,
        contactPerson: s.contactPerson,
        phone: s.phone,
        email: s.email,
        address: s.address,
        website: s.website ?? "",
        productName: s.productName ?? "",
        productCategory: s.productCategory ?? "",
        productLinks: s.productLinks ?? [],
        productLinkDetails: s.productLinkDetails?.length
          ? s.productLinkDetails
          : s.productLinks?.length
            ? s.productLinks.map((url) => ({ url, parentSku: "" }))
            : [{ url: "", parentSku: "" }],
        paymentTerms: s.paymentTerms,
        status: s.status,
        notes: s.notes,
      });
      setLoaded(true);
    }
  }, [editing, loaded, supplierQuery.data]);

  useEffect(() => {
    if (editing || form.code || !suppliersQuery.data) return;
    setForm((f) => ({ ...f, code: `SUP-${String(suppliersQuery.data.length + 1).padStart(3, "0")}` }));
  }, [editing, form.code, suppliersQuery.data]);

  function set<K extends keyof SupplierInput>(key: K, value: SupplierInput[K]) {
    setForm((f) => ({ ...f, [key]: value }));
  }

  const rows = form.productLinkDetails ?? [{ url: "", parentSku: "" }];
  function setRow(i: number, patch: Partial<ProductLink>) {
    setForm((f) => ({
      ...f,
      productLinkDetails: (f.productLinkDetails ?? [{ url: "", parentSku: "" }]).map((l, j) =>
        j === i ? { ...l, ...patch } : l,
      ),
    }));
  }

  // Categories other suppliers already use, offered next to the master.
  const usedCategories = useMemo(
    () => Array.from(new Set((suppliersQuery.data ?? []).map((s) => s.productCategory).filter(Boolean))),
    [suppliersQuery.data],
  );

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    setSaving(true);
    try {
      const saved = await saveSupplier(supplierId, {
        ...form,
        code: form.code.trim().toUpperCase(),
        productLinkDetails: rows
          .map((l) => ({ url: l.url.trim(), parentSku: l.parentSku.trim() }))
          .filter((l) => l.url || l.parentSku),
        productLinks: rows.map((l) => l.url.trim()).filter(Boolean),
      });
      const msg = editing ? `Supplier ${saved.name} diperbarui.` : `Supplier ${saved.name} ditambahkan.`;
      router.push(`/purchase/suppliers?notice=${encodeURIComponent(msg)}`);
    } catch (err) {
      setError(errorMessage(err));
      setSaving(false);
    }
  }

  if (editing && supplierQuery.isLoading) return <LoadingCard text="Memuat data supplier..." />;
  if (editing && supplierQuery.isError) {
    return (
      <div className="space-y-4">
        <BackLink href="/purchase/suppliers" label="Kembali ke Supplier" />
        <ErrorBanner message={errorMessage(supplierQuery.error)} />
      </div>
    );
  }

  return (
    <form onSubmit={(e) => void handleSubmit(e)} className="space-y-5">
      <BackLink href="/purchase/suppliers" label="Kembali ke Supplier" />
      <EnterprisePageHeader
        category="PURCHASE MANAGEMENT · SUPPLIER"
        title={editing ? `Edit Supplier ${supplierQuery.data?.name ?? ""}` : "Tambah Supplier"}
        description="Data master pemasok: produk yang dijual, kontak, termin pembayaran, dan status. Hanya kode dan nama yang wajib. Supplier berstatus selain ACTIVE tidak bisa dipakai di Purchase Order baru."
      />

      <ErrorBanner message={error} />
      {!canWrite && <ErrorBanner message="Anda tidak memiliki izin mengubah data supplier (catalog:write)." />}

      <FormSection title="Identitas Supplier">
        <div className="grid gap-4 sm:grid-cols-3">
          <Field label="Kode Supplier" required hint="Huruf besar, angka, '-' atau '_' (2-50 karakter)">
            <input
              required
              value={form.code}
              onChange={(e) => set("code", e.target.value.toUpperCase())}
              placeholder="SUP-001"
              className={`${inputCls} font-mono uppercase`}
            />
          </Field>
          <Field label="Nama Supplier" required className="sm:col-span-2">
            <input
              required
              value={form.name}
              onChange={(e) => set("name", e.target.value)}
              placeholder="PT Sumber Makmur"
              className={inputCls}
            />
          </Field>
          <Field label="Nama Produk" hint="Produk yang dijual supplier ini" className="sm:col-span-2">
            <input
              value={form.productName}
              maxLength={300}
              onChange={(e) => set("productName", e.target.value)}
              placeholder="Topi pramugari, tas wanita, aksesoris rambut"
              className={inputCls}
            />
          </Field>
          <Field label="Kategori Produk" hint="Pilih dari master kategori atau ketik baru">
            <CategoryAutocomplete
              value={form.productCategory}
              onChange={(v) => set("productCategory", v)}
              extra={usedCategories}
            />
          </Field>
        </div>
      </FormSection>

      <FormSection title="Kontak">
        <p className="-mt-1 mb-3 text-[12px] text-[#64748B]">Opsional, isi yang diketahui saja.</p>
        <div className="grid gap-4 sm:grid-cols-3">
          <Field label="Contact Person (PIC)">
            <input
              value={form.contactPerson}
              maxLength={150}
              onChange={(e) => set("contactPerson", e.target.value)}
              placeholder="Budi Santoso"
              className={inputCls}
            />
          </Field>
          <Field label="Telepon / WhatsApp">
            <input
              value={form.phone}
              maxLength={50}
              onChange={(e) => set("phone", e.target.value)}
              placeholder="+62 812-0000-0000"
              className={inputCls}
            />
          </Field>
          <Field label="Email">
            <input
              type="email"
              value={form.email}
              onChange={(e) => set("email", e.target.value)}
              placeholder="purchasing@supplier.co.id"
              className={inputCls}
            />
          </Field>
          <Field label="Alamat Website" className="sm:col-span-3">
            <input
              value={form.website}
              maxLength={300}
              onChange={(e) => set("website", e.target.value)}
              placeholder="www.supplier.co.id"
              className={inputCls}
            />
          </Field>
          <Field label="Alamat" className="sm:col-span-3">
            <textarea
              rows={2}
              maxLength={1000}
              value={form.address}
              onChange={(e) => set("address", e.target.value)}
              placeholder="Jl. Industri No. 1, Jakarta"
              className={textareaCls}
            />
          </Field>
        </div>
      </FormSection>

      <FormSection title="Link Produk">
        <p className="-mt-1 mb-3 text-[12px] text-[#64748B]">
          Masukkan link produk supplier, lalu cari SKU induk atau nama produk dan pilih hasil bergambar. Bisa lebih dari satu (maks. 20).
        </p>
        <div className="space-y-2.5">
          {rows.map((row, i) => (
            <div key={i} className="grid gap-2 rounded-xl border border-[#E8EEF5] bg-[#FBFCFE] p-2.5 sm:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)_auto]">
              <div className="flex min-w-0 items-center gap-2">
                <div className="relative min-w-0 flex-1">
                  <Link2 className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#94A3B8]" />
                  <input
                    value={row.url}
                    maxLength={500}
                    onChange={(e) => setRow(i, { url: e.target.value })}
                    placeholder="shopee.co.id/nama-toko/produk"
                    aria-label={`Link produk ${i + 1}`}
                    className={`${inputCls} pl-9`}
                  />
                </div>
                {row.url.trim() && (
                  <a
                    href={/^https?:\/\//i.test(row.url.trim()) ? row.url.trim() : `https://${row.url.trim()}`}
                    target="_blank"
                    rel="noopener noreferrer"
                    title="Buka link"
                    aria-label={`Buka link produk ${i + 1}`}
                    className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border border-[#DCE3EE] text-[#475569] hover:bg-[#F8FAFC]"
                  >
                    <ExternalLink className="h-4 w-4" />
                  </a>
                )}
              </div>
              <div className="min-w-0">
                <label className="mb-1 block text-[10.5px] font-semibold text-[#64748B]">Cari Produk / SKU Induk</label>
                <ParentSkuPicker
                  value={row.parentSku}
                  productName={row.productName}
                  productImageUrl={row.productImageUrl}
                  onChange={(sku, name, imageUrl) => setRow(i, { parentSku: sku, productName: name, productImageUrl: imageUrl })}
                  ariaLabel={`SKU induk untuk link ${i + 1}`}
                />
              </div>
              <button
                type="button"
                onClick={() =>
                  setForm((f) => {
                    const list = f.productLinkDetails ?? [];
                    return { ...f, productLinkDetails: list.length > 1 ? list.filter((_, j) => j !== i) : [{ url: "", parentSku: "" }] };
                  })
                }
                title="Hapus link"
                aria-label={`Hapus link produk ${i + 1}`}
                className="inline-flex h-9 w-9 items-center justify-center justify-self-end rounded-lg border border-[#FECACA] text-[#DC2626] hover:bg-[#FEF2F2]"
              >
                <Trash2 className="h-4 w-4" />
              </button>
            </div>
          ))}
          <button
            type="button"
            disabled={rows.length >= 20}
            onClick={() => setForm((f) => ({ ...f, productLinkDetails: [...(f.productLinkDetails ?? []), { url: "", parentSku: "" }] }))}
            className="inline-flex items-center gap-1.5 rounded-lg border border-dashed border-[#B3D7FF] px-3 py-1.5 text-[12.5px] font-semibold text-[#007AFF] hover:bg-[#F5FAFF] disabled:opacity-50"
          >
            <Plus className="h-4 w-4" /> Tambah link
          </button>
        </div>
      </FormSection>

      <FormSection title="Termin & Status">
        <div className="grid gap-4 sm:grid-cols-3">
          <Field label="Termin Pembayaran">
            <select
              value={form.paymentTerms}
              onChange={(e) => set("paymentTerms", e.target.value as PaymentTerms)}
              className={inputCls}
            >
              {PAYMENT_TERMS.map((t) => (
                <option key={t} value={t}>
                  {PAYMENT_TERM_LABEL[t]}
                </option>
              ))}
            </select>
          </Field>
          <Field label="Status">
            <select
              value={form.status}
              onChange={(e) => set("status", e.target.value as SupplierStatus)}
              className={inputCls}
            >
              <option value="ACTIVE">Active</option>
              <option value="INACTIVE">Inactive</option>
              <option value="BLACKLISTED">Blacklisted</option>
            </select>
          </Field>
          <Field label="Catatan" className="sm:col-span-3">
            <textarea
              rows={3}
              value={form.notes}
              onChange={(e) => set("notes", e.target.value)}
              placeholder="Minimum order, lead time, rekening pembayaran..."
              className={textareaCls}
            />
          </Field>
        </div>
      </FormSection>

      <div className="flex flex-wrap justify-end gap-2.5">
        <button type="button" onClick={() => router.push("/purchase/suppliers")} className={secondaryBtn}>
          Batal
        </button>
        <button type="submit" disabled={saving || !canWrite} className={primaryBtn}>
          <Save className="h-4 w-4" />
          <span>{saving ? "Menyimpan..." : editing ? "Simpan Perubahan" : "Simpan Supplier"}</span>
        </button>
      </div>
    </form>
  );
}
