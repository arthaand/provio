"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowLeft,
  CheckCircle2,
  Layers,
  PackagePlus,
  Plus,
  RefreshCw,
  Trash2,
} from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMemo, useState } from "react";
import { EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { api, errorMessage } from "@/lib/api/client";
import type { LoopaCategoryNode } from "@/lib/api/types";
import { ENTERPRISE_WAREHOUSES, formatIDR } from "@/lib/enterprise/mock-data";
import {
  buildLoopaParentSku,
  buildLoopaVariantSku,
  loopaCategoryCode,
  randomLoopaSuffix,
  sanitizeLoopaSuffix,
  SKU_SUFFIX_MAX,
  SKU_SUFFIX_MIN,
} from "@/lib/sku/loopa-sku";

type VariantDraft = {
  id: string;
  variation: string;
  barcode: string;
  costPrice: string;
  sellingPrice: string;
};

const UOM_OPTIONS = ["PCS", "PACK", "SET", "BOX", "LUSIN"] as const;

function makeVariantDraft(index = 0): VariantDraft {
  return {
    id: `v-${Date.now()}-${index}-${Math.random().toString(36).slice(2, 6)}`,
    variation: "",
    barcode: "",
    costPrice: "",
    sellingPrice: "",
  };
}

export function CreateMasterSkuView() {
  const router = useRouter();
  const qc = useQueryClient();

  const categoriesQuery = useQuery({
    queryKey: ["loopa-categories"],
    queryFn: () => api<{ items: LoopaCategoryNode[] }>("/categories"),
  });
  const loopaCategories = useMemo(() => categoriesQuery.data?.items ?? [], [categoriesQuery.data]);

  const [skuSuffix, setSkuSuffix] = useState(() => randomLoopaSuffix(5));
  const [productName, setProductName] = useState("");
  const [brand, setBrand] = useState("");
  const [uom, setUom] = useState<string>("PCS");
  const [selectedCatId, setSelectedCatId] = useState("");
  const [selectedSubId, setSelectedSubId] = useState("");
  const [safetyStock, setSafetyStock] = useState("20");
  const [reorderPoint, setReorderPoint] = useState("50");
  const [warehouse, setWarehouse] = useState(ENTERPRISE_WAREHOUSES[0]?.code ?? "WH-JKT-01");
  const [isBundle, setIsBundle] = useState(false);
  const [variants, setVariants] = useState<VariantDraft[]>(() => [makeVariantDraft(0)]);
  const [formError, setFormError] = useState<string | null>(null);
  const [successMsg, setSuccessMsg] = useState<string | null>(null);

  const activeCategory = useMemo(
    () => loopaCategories.find((c) => c.id === selectedCatId) ?? loopaCategories[0] ?? null,
    [loopaCategories, selectedCatId],
  );
  const activeSubcategories = useMemo(
    () => activeCategory?.subcategories ?? [],
    [activeCategory],
  );
  const activeSubcategory = useMemo(
    () => activeSubcategories.find((s) => s.id === selectedSubId) ?? activeSubcategories[0] ?? null,
    [activeSubcategories, selectedSubId],
  );

  const activeCategoryCode = useMemo(() => {
    if (activeSubcategory?.code) return activeSubcategory.code;
    if (activeCategory?.code) return activeCategory.code;
    return loopaCategoryCode(activeCategory?.name || "GEN");
  }, [activeCategory, activeSubcategory]);

  const skuPrefix = `SKU-${activeCategoryCode}`;
  const computedParentSku = useMemo(
    () => buildLoopaParentSku(activeCategoryCode, skuSuffix, productName || "PRODUK"),
    [activeCategoryCode, skuSuffix, productName],
  );

  const createMutation = useMutation({
    mutationFn: (payload: Record<string, unknown>) =>
      api("/products", { method: "POST", body: payload }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["products"] });
      void qc.invalidateQueries({ queryKey: ["catalog-products"] });
    },
  });

  function updateVariant(id: string, patch: Partial<VariantDraft>) {
    setVariants((prev) => prev.map((v) => (v.id === id ? { ...v, ...patch } : v)));
  }

  function addVariant() {
    setVariants((prev) => [...prev, makeVariantDraft(prev.length)]);
  }

  function removeVariant(id: string) {
    setVariants((prev) => (prev.length <= 1 ? prev : prev.filter((v) => v.id !== id)));
  }

  async function submit(andAddAnother: boolean) {
    setFormError(null);
    setSuccessMsg(null);
    const trimmedName = productName.trim();
    if (!trimmedName) {
      setFormError("Nama produk wajib diisi.");
      return;
    }
    if (skuSuffix.trim().length < SKU_SUFFIX_MIN) {
      setFormError(`Suffix SKU Induk minimal ${SKU_SUFFIX_MIN} karakter (A–Z / 0–9).`);
      return;
    }

    const normalizedVariants = variants.map((v, idx) => {
      const variationLabel = v.variation.trim() || (variants.length === 1 ? "Default" : `Varian ${idx + 1}`);
      const variantSku = buildLoopaVariantSku(computedParentSku, variationLabel);
      const costNum = Number(v.costPrice.replace(/[^\d.]/g, "")) || 0;
      const sellNum = Number(v.sellingPrice.replace(/[^\d.]/g, "")) || 0;
      return {
        sku: variantSku,
        barcode: v.barcode.trim() || `89970124${String(Date.now() + idx).slice(-5)}`,
        unit: uom,
        attributes: {
          variation: variationLabel,
          selling_price: String(sellNum),
          cost_price: String(costNum),
          ...(brand.trim() ? { brand: brand.trim() } : {}),
          warehouse,
          safety_stock: String(Number(safetyStock) || 0),
          reorder_point: String(Number(reorderPoint) || 0),
          is_bundle: isBundle ? "true" : "false",
        },
      };
    });

    try {
      await createMutation.mutateAsync({
        internal_sku: computedParentSku,
        name: trimmedName,
        barcode: normalizedVariants[0]?.barcode ?? "",
        category: activeCategory?.name ?? "Umum",
        subcategory: activeSubcategory?.name ?? "",
        category_id: activeCategory?.id ?? "",
        subcategory_id: activeSubcategory?.id ?? "",
        category_code: activeCategoryCode,
        uom,
        variants: normalizedVariants,
      });

      if (andAddAnother) {
        setSuccessMsg(`Master SKU ${computedParentSku} (${normalizedVariants.length} variasi) berhasil dibuat.`);
        setSkuSuffix(randomLoopaSuffix(5));
        setProductName("");
        setVariants([makeVariantDraft(0)]);
      } else {
        router.push("/products");
      }
    } catch (err) {
      setFormError(errorMessage(err));
    }
  }

  return (
    <div className="mx-auto max-w-5xl space-y-5 pb-10">
      <EnterprisePageHeader
        category="CATALOG & MASTER DATA · FORMAT LOOPA"
        title="Create Master SKU (Format Loopa)"
        description="Buat SKU Induk dengan format SKU-{KATEGORI5}{SUFFIX} dan turunkan satu atau beberapa SKU Variasi secara otomatis."
        actions={
          <Link
            href="/products"
            className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#1E293B] hover:bg-[#F8FAFC]"
          >
            <ArrowLeft className="h-4 w-4" />
            <span>Kembali ke Produk</span>
          </Link>
        }
      />

      {successMsg && (
        <div className="flex items-center justify-between rounded-2xl border border-[#A7F3D0] bg-[#ECFDF5] px-4 py-3 text-[13px] font-semibold text-[#065F46]">
          <span className="inline-flex items-center gap-2">
            <CheckCircle2 className="h-4 w-4 shrink-0" />
            <span>{successMsg}</span>
          </span>
          <Link href="/products" className="text-[12px] underline">
            Lihat Daftar Produk →
          </Link>
        </div>
      )}

      {formError && (
        <div className="rounded-2xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[13px] font-semibold text-[#B91C1C]">
          {formError}
        </div>
      )}

      {/* Live Preview Strip */}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-[#CCE4FF] bg-[#EFF6FF] px-4 py-3.5 text-[12.5px] text-[#003D80]">
        <div className="flex flex-wrap items-center gap-x-5 gap-y-1">
          <span>
            SKU Induk:{" "}
            <strong className="rounded-md bg-white px-2 py-0.5 font-mono text-[13px] text-[#0F172A] shadow-2xs">
              {computedParentSku}
            </strong>
          </span>
          <span>
            Total Variasi:{" "}
            <strong className="font-mono text-[#007AFF]">{variants.length} variasi</strong>
          </span>
        </div>
        <span className="text-[11.5px] text-[#1D4ED8]">
          Format otomatis: <code className="font-mono font-semibold">SKU-[KATEGORI][SUFFIX]-[VARIAN]</code>
        </span>
      </div>

      <form
        onSubmit={(e) => {
          e.preventDefault();
          void submit(false);
        }}
        className="space-y-5"
      >
        {/* Section 1: Identitas Produk & Format Loopa */}
        <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 border-b border-[#F1F5F9] pb-3">
            <h2 className="text-[14.5px] font-bold text-[#0F172A]">1. Identitas Produk &amp; Format Loopa</h2>
            <p className="text-[12px] text-[#64748B]">
              Pilih kategori Loopa terlebih dahulu agar prefix kode SKU Induk terbentuk otomatis.
            </p>
          </div>

          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <div>
              <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">
                Kategori Loopa <span className="text-[#DC2626]">*</span>
              </label>
              <select
                value={activeCategory?.id ?? ""}
                onChange={(e) => {
                  const nextCatId = e.target.value;
                  setSelectedCatId(nextCatId);
                  const nextCat = loopaCategories.find((c) => c.id === nextCatId);
                  setSelectedSubId(nextCat?.subcategories?.[0]?.id ?? "");
                }}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] focus:border-[#007AFF] focus:outline-none"
              >
                {loopaCategories.length === 0 ? (
                  <option value="">Memuat kategori Loopa…</option>
                ) : (
                  loopaCategories.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name} [{c.code}]
                    </option>
                  ))
                )}
              </select>
            </div>

            <div>
              <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">
                Sub-Kategori Loopa <span className="text-[#DC2626]">*</span>
              </label>
              <select
                value={activeSubcategory?.id ?? ""}
                onChange={(e) => setSelectedSubId(e.target.value)}
                disabled={activeSubcategories.length === 0}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] focus:border-[#007AFF] focus:outline-none disabled:bg-[#F8FAFC]"
              >
                {activeSubcategories.length === 0 ? (
                  <option value="">Tidak ada sub-kategori</option>
                ) : (
                  activeSubcategories.map((s) => (
                    <option key={s.id} value={s.id}>
                      {s.name} [{s.code}]
                    </option>
                  ))
                )}
              </select>
            </div>

            <div>
              <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">
                SKU Induk (Format Loopa) <span className="text-[#DC2626]">*</span>
              </label>
              <div className="flex h-10 items-center overflow-hidden rounded-xl border border-[#CBD5E1] bg-white focus-within:border-[#007AFF]">
                <span className="flex h-full items-center border-r border-[#E2E8F0] bg-[#F8FAFC] px-3 font-mono text-[12px] font-bold text-[#007AFF]">
                  {skuPrefix}
                </span>
                <input
                  required
                  minLength={SKU_SUFFIX_MIN}
                  maxLength={SKU_SUFFIX_MAX}
                  value={skuSuffix}
                  onChange={(e) => setSkuSuffix(sanitizeLoopaSuffix(e.target.value))}
                  placeholder="7K2QA"
                  className="h-full min-w-0 flex-1 px-3 font-mono text-[13px] font-bold uppercase focus:outline-none"
                />
                <span className="px-2 font-mono text-[11px] text-[#64748B]">
                  {skuSuffix.length}/{SKU_SUFFIX_MAX}
                </span>
                <button
                  type="button"
                  onClick={() => setSkuSuffix(randomLoopaSuffix(5))}
                  title="Acak ulang 5 karakter A-Z/0-9"
                  className="flex h-full items-center border-l border-[#E2E8F0] px-2.5 text-[#475569] hover:bg-[#F8FAFC]"
                >
                  <RefreshCw className="h-3.5 w-3.5" />
                </button>
              </div>
              <p className="mt-1 text-[11px] text-[#64748B]">
                Bagian akhir {SKU_SUFFIX_MIN}–{SKU_SUFFIX_MAX} huruf A–Z / angka 0–9.
              </p>
            </div>

            <div>
              <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">
                Nama Produk <span className="text-[#DC2626]">*</span>
              </label>
              <input
                required
                value={productName}
                onChange={(e) => setProductName(e.target.value)}
                placeholder="mis. Pique Knit Essential Polo Shirt"
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px] focus:border-[#007AFF] focus:outline-none"
              />
            </div>

            <div>
              <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">
                Brand / Merek (Opsional)
              </label>
              <input
                value={brand}
                onChange={(e) => setBrand(e.target.value)}
                placeholder="mis. Loopa Essentials"
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px] focus:border-[#007AFF] focus:outline-none"
              />
            </div>

            <div>
              <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">
                Satuan (UOM)
              </label>
              <select
                value={uom}
                onChange={(e) => setUom(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] focus:border-[#007AFF] focus:outline-none"
              >
                {UOM_OPTIONS.map((unit) => (
                  <option key={unit} value={unit}>
                    {unit}
                  </option>
                ))}
              </select>
            </div>
          </div>
        </section>

        {/* Section 2: Variasi, Barcode & Harga */}
        <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 flex flex-wrap items-center justify-between gap-2 border-b border-[#F1F5F9] pb-3">
            <div>
              <h2 className="inline-flex items-center gap-1.5 text-[14.5px] font-bold text-[#0F172A]">
                <Layers className="h-4 w-4 text-[#007AFF]" />
                <span>2. Variasi Produk, Barcode &amp; Harga</span>
              </h2>
              <p className="text-[12px] text-[#64748B]">
                Tambahkan satu atau beberapa variasi (pisahkan atribut dengan koma, mis. <code className="font-mono">Hitam, XL</code>).
              </p>
            </div>
            <button
              type="button"
              onClick={addVariant}
              className="inline-flex h-8 items-center gap-1 rounded-lg border border-[#BAE6FD] bg-[#F0F9FF] px-3 text-[12px] font-semibold text-[#0369A1] hover:bg-[#E0F2FE]"
            >
              <Plus className="h-3.5 w-3.5" />
              <span>Tambah Variasi</span>
            </button>
          </div>

          <div className="space-y-3">
            {variants.map((v, idx) => {
              const label = v.variation.trim() || (variants.length === 1 ? "Default" : `Varian ${idx + 1}`);
              const derivedSku = buildLoopaVariantSku(computedParentSku, label);
              const costNum = Number(v.costPrice.replace(/[^\d.]/g, "")) || 0;
              const sellNum = Number(v.sellingPrice.replace(/[^\d.]/g, "")) || 0;
              const marginPct = sellNum > 0 && costNum > 0 ? ((sellNum - costNum) / sellNum) * 100 : null;

              return (
                <div
                  key={v.id}
                  className="rounded-xl border border-[#E2E8F0] bg-[#FAFBFD] p-3.5"
                >
                  <div className="mb-2.5 flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-2 text-[12px]">
                      <span className="rounded-md bg-[#E2E8F0] px-2 py-0.5 font-bold text-[#334155]">
                        #{idx + 1}
                      </span>
                      <span className="font-mono font-bold text-[#007AFF]">{derivedSku}</span>
                      {marginPct !== null && (
                        <span
                          className={
                            marginPct >= 20
                              ? "rounded-md bg-[#ECFDF5] px-2 py-0.5 text-[11px] font-semibold text-[#065F46]"
                              : "rounded-md bg-[#FFFBEB] px-2 py-0.5 text-[11px] font-semibold text-[#B45309]"
                          }
                        >
                          Est. Margin Kotor {marginPct.toFixed(1)}% ({formatIDR(sellNum - costNum)})
                        </span>
                      )}
                    </div>
                    {variants.length > 1 && (
                      <button
                        type="button"
                        onClick={() => removeVariant(v.id)}
                        className="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-[11.5px] font-semibold text-[#DC2626] hover:bg-[#FEF2F2]"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                        <span>Hapus</span>
                      </button>
                    )}
                  </div>

                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
                    <div>
                      <label className="mb-1 block text-[11.5px] font-semibold text-[#334155]">
                        Atribut Variasi
                      </label>
                      <input
                        value={v.variation}
                        onChange={(e) => updateVariant(v.id, { variation: e.target.value })}
                        placeholder="Hitam, XL (kosong = Default)"
                        className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-[12.5px] focus:border-[#007AFF] focus:outline-none"
                      />
                    </div>
                    <div>
                      <label className="mb-1 block text-[11.5px] font-semibold text-[#334155]">
                        Barcode (EAN/UPC)
                      </label>
                      <input
                        value={v.barcode}
                        onChange={(e) => updateVariant(v.id, { barcode: e.target.value })}
                        placeholder="Otomatis jika kosong"
                        className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-2.5 font-mono text-[12.5px] focus:border-[#007AFF] focus:outline-none"
                      />
                    </div>
                    <div>
                      <label className="mb-1 block text-[11.5px] font-semibold text-[#334155]">
                        Harga Modal / HPP (Rp)
                      </label>
                      <input
                        type="number"
                        min={0}
                        value={v.costPrice}
                        onChange={(e) => updateVariant(v.id, { costPrice: e.target.value })}
                        placeholder="75000"
                        className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-right font-mono text-[12.5px] focus:border-[#007AFF] focus:outline-none"
                      />
                    </div>
                    <div>
                      <label className="mb-1 block text-[11.5px] font-semibold text-[#334155]">
                        Harga Jual (Rp)
                      </label>
                      <input
                        type="number"
                        min={0}
                        value={v.sellingPrice}
                        onChange={(e) => updateVariant(v.id, { sellingPrice: e.target.value })}
                        placeholder="169000"
                        className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-right font-mono text-[12.5px] focus:border-[#007AFF] focus:outline-none"
                      />
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        </section>

        {/* Section 3: Pengaturan Stok & Gudang */}
        <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 border-b border-[#F1F5F9] pb-3">
            <h2 className="text-[14.5px] font-bold text-[#0F172A]">3. Pengaturan Stok &amp; Gudang</h2>
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <div>
              <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">Safety Stock</label>
              <input
                type="number"
                min={0}
                value={safetyStock}
                onChange={(e) => setSafetyStock(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[13px] focus:border-[#007AFF] focus:outline-none"
              />
            </div>
            <div>
              <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">Reorder Point</label>
              <input
                type="number"
                min={0}
                value={reorderPoint}
                onChange={(e) => setReorderPoint(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[13px] focus:border-[#007AFF] focus:outline-none"
              />
            </div>
            <div>
              <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">Default Warehouse</label>
              <select
                value={warehouse}
                onChange={(e) => setWarehouse(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] focus:border-[#007AFF] focus:outline-none"
              >
                {ENTERPRISE_WAREHOUSES.map((w) => (
                  <option key={w.code} value={w.code}>
                    {w.code} · {w.name}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <label className="mt-4 flex items-center gap-2.5 rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] px-3.5 py-2.5 text-[13px] font-medium text-[#334155]">
            <input
              type="checkbox"
              checked={isBundle}
              onChange={(e) => setIsBundle(e.target.checked)}
              className="h-4 w-4 rounded accent-[#007AFF]"
            />
            <span>Jadikan sebagai Product Bundle (Virtual BOM Kit)</span>
          </label>
        </section>

        {/* Footer Actions */}
        <div className="flex flex-wrap items-center justify-end gap-2.5">
          <Link
            href="/products"
            className="inline-flex h-10 items-center justify-center rounded-xl border border-[#CBD5E1] bg-white px-4 text-[13px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
          >
            Batal
          </Link>
          <button
            type="button"
            disabled={createMutation.isPending}
            onClick={() => void submit(true)}
            className="inline-flex h-10 items-center justify-center rounded-xl border border-[#BAE6FD] bg-[#F0F9FF] px-4 text-[13px] font-semibold text-[#0369A1] hover:bg-[#E0F2FE] disabled:opacity-50"
          >
            Simpan &amp; Tambah Lagi
          </button>
          <button
            type="submit"
            disabled={createMutation.isPending}
            className="inline-flex h-10 items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-5 text-[13px] font-semibold text-white shadow-2xs hover:bg-[#0062CC] disabled:opacity-50"
          >
            <PackagePlus className="h-4 w-4" />
            <span>{createMutation.isPending ? "Menyimpan…" : "Simpan Master SKU"}</span>
          </button>
        </div>
      </form>
    </div>
  );
}
