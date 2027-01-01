"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, CopyCheck, ImageOff, Layers, Lock, Save } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import { EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { api, ApiError, errorMessage } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n";
import type { Product, ProductCategoryNode, Warehouse } from "@/lib/api/types";
import { combinedRules, isMarketplaceChannel, uploadToMarketplace } from "@/features/stock/marketplace-media";
import { MediaPicker, type PickedMedia } from "@/features/stock/media-picker";
import { CategoryCombobox } from "@/features/stock/category-combobox";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import {
  decodeWholesale,
  digits,
  encodeWholesale,
  filledTiersOf,
  makeTier,
  type WholesaleTier,
  WholesaleSection,
  wholesaleProblemOf,
} from "@/features/stock/wholesale-tiers";

const UOM_OPTIONS = ["PCS", "PACK", "SET", "BOX", "LUSIN"] as const;

type ProductStatus = "DRAFT" | "ACTIVE" | "INACTIVE";

type ChannelAccount = {
  id: string;
  channel_code: string;
  channel_name: string;
  shop_name: string;
  seller_store_id: string;
  connection_status: string;
};

type VariantEdit = {
  id: string;
  sku: string;
  imageUrl: string; // current image, hosted by a marketplace
  newImage: PickedMedia[]; // a replacement, uploaded on save
  variation: string;
  barcode: string;
  costPrice: string;
  originalCost: number;
  sellingPrice: string;
  weight: string;
  length: string;
  width: string;
  height: string;
  attributes: Record<string, string>; // everything stored, kept on save
};

const numText = (n: number | null | undefined) => (n === null || n === undefined ? "" : String(n));
const optInt = (raw: string): number | null => {
  const n = Math.floor(digits(raw));
  return raw.trim() === "" ? null : n;
};

/** Edit page of a Master SKU (/products/{id}/edit). SKU codes stay as they are: marketplace mappings, the ledger and reports use them. */
export function EditMasterSkuView({ productId }: { productId: string }) {
  const { t } = useLocale();
  const router = useRouter();
  const qc = useQueryClient();
  const { activeStore } = useSellerStores();

  const productQuery = useQuery({
    queryKey: ["product", productId],
    queryFn: () => api<Product>(`/products/${productId}`),
  });
  const categoriesQuery = useQuery({
    queryKey: ["product-categories"],
    queryFn: () => api<{ items: ProductCategoryNode[] }>("/categories"),
  });
  const warehousesQuery = useQuery({
    queryKey: ["warehouses", "product-form"],
    queryFn: () => api<{ items: Warehouse[] }>("/warehouses", { query: { limit: 100 } }),
    staleTime: 60_000,
  });
  // A new photo is hosted by a connected marketplace store (PROViO keeps only URLs).
  const accountsQuery = useQuery({
    queryKey: ["product-publish-accounts"],
    queryFn: () => api<{ items: ChannelAccount[] }>("/integrations/channel-accounts", { query: { store_id: "" } }),
    staleTime: 60_000,
  });

  const productCategories = useMemo(() => categoriesQuery.data?.items ?? [], [categoriesQuery.data]);
  const warehouses = useMemo(() => (warehousesQuery.data?.items ?? []).filter((w) => w.status !== "INACTIVE"), [warehousesQuery.data]);
  const hostAccount = useMemo(() => {
    const connected = (accountsQuery.data?.items ?? []).filter(
      (a) => a.connection_status === "CONNECTED" && isMarketplaceChannel(a.channel_code),
    );
    const mine = connected.filter((a) => !activeStore || a.seller_store_id === activeStore.id);
    const pool = mine.length > 0 ? mine : connected;
    return pool.find((a) => a.channel_code === "SHOPEE") ?? pool[0] ?? null;
  }, [accountsQuery.data, activeStore]);
  const imageRules = useMemo(
    () => combinedRules(hostAccount && isMarketplaceChannel(hostAccount.channel_code) ? [hostAccount.channel_code] : ["SHOPEE", "TIKTOK_SHOP"], "IMAGE"),
    [hostAccount],
  );

  const [loaded, setLoaded] = useState(false);
  const [productName, setProductName] = useState("");
  const [brand, setBrand] = useState("");
  const [uom, setUom] = useState("PCS");
  const [selectedCatId, setSelectedCatId] = useState("");
  const [selectedSubId, setSelectedSubId] = useState("");
  const [coverUrl, setCoverUrl] = useState("");
  const [newCover, setNewCover] = useState<PickedMedia[]>([]);
  const [variants, setVariants] = useState<VariantEdit[]>([]);
  const [wholesaleOn, setWholesaleOn] = useState(false);
  const [tiers, setTiers] = useState<WholesaleTier[]>(() => [makeTier(0)]);
  const [safetyStock, setSafetyStock] = useState("0");
  const [reorderPoint, setReorderPoint] = useState("0");
  const [warehouse, setWarehouse] = useState("");
  const [productStatus, setProductStatus] = useState<ProductStatus>("ACTIVE");
  const [applied, setApplied] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  const [uploadStatus, setUploadStatus] = useState<string | null>(null);

  // Fills the form once, when the product arrives.
  useEffect(() => {
    const p = productQuery.data;
    if (!p || loaded) return;
    const first = p.variants[0]?.attributes ?? {};
    setProductName(p.name);
    setBrand(p.brand || "");
    setUom(p.uom || "PCS");
    setSelectedCatId(p.category_id || "");
    setSelectedSubId(p.subcategory_id || "");
    setCoverUrl(p.image_url || "");
    setVariants(
      p.variants.map((v) => {
        const attrs = { ...(v.attributes ?? {}) };
        return {
          id: v.id,
          sku: v.sku,
          imageUrl: v.image_url || "",
          newImage: [],
          variation: attrs.variation && attrs.variation !== "Default" ? attrs.variation : "",
          barcode: v.barcode || "",
          costPrice: attrs.cost_price && attrs.cost_price !== "0" ? attrs.cost_price : "",
          originalCost: Number(attrs.cost_price) || 0,
          sellingPrice: attrs.selling_price && attrs.selling_price !== "0" ? attrs.selling_price : "",
          weight: numText(v.weight_grams),
          length: numText(v.length_mm),
          width: numText(v.width_mm),
          height: numText(v.height_mm),
          attributes: attrs,
        };
      }),
    );
    setWholesaleOn(!!first.wholesale_prices);
    setTiers(decodeWholesale(first.wholesale_prices));
    setSafetyStock(first.safety_stock ?? "0");
    setReorderPoint(first.reorder_point ?? "0");
    setWarehouse(first.warehouse ?? "");
    setProductStatus((["DRAFT", "ACTIVE", "INACTIVE"] as const).find((s) => s === p.status) ?? "ACTIVE");
    setLoaded(true);
  }, [productQuery.data, loaded]);

  // A product without a stored warehouse gets the store's primary one (else the first).
  useEffect(() => {
    if (!loaded || warehouses.length === 0 || warehouses.some((w) => w.code === warehouse)) return;
    const primary = warehouses.find((w) => w.code === activeStore?.primaryWarehouse);
    setWarehouse((primary ?? warehouses[0]).code);
  }, [loaded, warehouses, warehouse, activeStore]);

  const activeCategory = useMemo(() => productCategories.find((c) => c.id === selectedCatId) ?? null, [productCategories, selectedCatId]);
  const activeSubcategories = useMemo(() => activeCategory?.subcategories ?? [], [activeCategory]);
  const activeSubcategory = useMemo(() => activeSubcategories.find((s) => s.id === selectedSubId) ?? null, [activeSubcategories, selectedSubId]);

  const filledTiers = useMemo(() => filledTiersOf(tiers), [tiers]);
  const lowestSellingPrice = useMemo(() => {
    const prices = variants.map((v) => digits(v.sellingPrice)).filter((n) => n > 0);
    return prices.length > 0 ? Math.min(...prices) : 0;
  }, [variants]);
  const wholesaleProblem = () => wholesaleProblemOf(wholesaleOn, filledTiers, lowestSellingPrice, t);

  const saveMutation = useMutation({
    mutationFn: (body: Record<string, unknown>) => api<Product>(`/products/${productId}`, { method: "PUT", body }),
  });
  const costMutation = useMutation({
    mutationFn: (items: { variant_id: string; cost_price: number }[]) =>
      api("/products/variants/cost-price", { method: "PUT", body: { items } }),
  });

  function updateVariant(id: string, patch: Partial<VariantEdit>) {
    setVariants((prev) => prev.map((v) => (v.id === id ? { ...v, ...patch } : v)));
  }

  function applyToAll(field: "costPrice" | "sellingPrice", value: string) {
    setVariants((prev) => prev.map((v) => ({ ...v, [field]: value })));
    setApplied(field);
    window.setTimeout(() => setApplied((cur) => (cur === field ? null : cur)), 1800);
  }

  async function submit() {
    setFormError(null);
    const name = productName.trim();
    if (!name) return setFormError(t("Nama produk wajib diisi.", "Product name is required."));
    if (!activeCategory) return setFormError(t("Pilih Kategori PROViO.", "Pick a PROViO category."));
    if (activeSubcategories.length > 0 && !activeSubcategory) return setFormError(t("Pilih Sub-Kategori PROViO.", "Pick a PROViO sub-category."));
    const wholesaleError = wholesaleProblem();
    if (wholesaleError) return setFormError(wholesaleError);

    // New photos go to a connected marketplace store first.
    const pending = [...newCover, ...variants.flatMap((v) => v.newImage)];
    if (pending.some((m) => m.error)) {
      return setFormError(
        t(
          "Ada foto yang belum memenuhi aturan marketplace. Ganti file yang ditandai merah.",
          "Some photos break the marketplace rules. Replace the files marked in red.",
        ),
      );
    }
    let cover = coverUrl;
    const variantImage = new Map<string, string>();
    if (pending.length > 0) {
      if (!hostAccount) {
        return setFormError(
          t(
            "Foto baru diunggah ke toko Shopee atau TikTok Shop. Hubungkan toko di Integrasi Marketplace terlebih dahulu.",
            "New photos are uploaded to a Shopee or TikTok Shop store. Connect a store in Marketplace Integration first.",
          ),
        );
      }
      try {
        let done = 0;
        const step = () =>
          setUploadStatus(
            t("Mengunggah ke {shop}… {done}/{total}", "Uploading to {shop}… {done}/{total}", {
              shop: hostAccount.shop_name || hostAccount.channel_name,
              done,
              total: pending.length,
            }),
          );
        step();
        if (newCover[0]) {
          cover = (await uploadToMarketplace(newCover[0].file, hostAccount.id, "IMAGE")).url;
          done++;
          step();
        }
        for (const v of variants) {
          if (v.newImage[0]) {
            variantImage.set(v.id, (await uploadToMarketplace(v.newImage[0].file, hostAccount.id, "IMAGE", true)).url);
            done++;
            step();
          }
        }
      } catch (err) {
        setUploadStatus(null);
        return setFormError(
          err instanceof ApiError && err.code === "marketplace_integration_disabled"
            ? t(
                "Integrasi marketplace sedang nonaktif di lingkungan ini, jadi foto tidak bisa diunggah.",
                "Marketplace integration is off in this environment, so photos cannot be uploaded.",
              )
            : `${t("Gagal mengunggah ke marketplace", "Upload to the marketplace failed")}: ${errorMessage(err)}`,
        );
      }
      setUploadStatus(null);
    }

    const wholesale = wholesaleOn ? encodeWholesale(filledTiers) : "";
    const body = {
      name,
      brand: brand.trim(),
      barcode: variants[0]?.barcode.trim() ?? "",
      category: activeCategory.name,
      subcategory: activeSubcategory?.name ?? "",
      category_id: activeCategory.id,
      subcategory_id: activeSubcategory?.id ?? "",
      category_code: activeSubcategory?.code || activeCategory.code || "",
      uom,
      image_url: cover,
      status: productStatus,
      variants: variants.map((v, idx) => {
        // Stored attributes (marketplace categories, posting channels, …) are kept; edited ones replace theirs.
        const attributes: Record<string, string> = {
          ...v.attributes,
          variation: v.variation.trim() || (variants.length === 1 ? "Default" : `Varian ${idx + 1}`),
          selling_price: String(Math.round(digits(v.sellingPrice))),
          cost_price: String(Math.round(digits(v.costPrice))),
          warehouse,
          safety_stock: String(Math.floor(digits(safetyStock))),
          reorder_point: String(Math.floor(digits(reorderPoint))),
        };
        if (brand.trim()) attributes.brand = brand.trim();
        else delete attributes.brand;
        if (wholesale) attributes.wholesale_prices = wholesale;
        else delete attributes.wholesale_prices;
        return {
          id: v.id,
          barcode: v.barcode.trim(),
          image_url: variantImage.get(v.id) ?? v.imageUrl,
          unit: uom,
          attributes,
          weight_grams: optInt(v.weight),
          length_mm: optInt(v.length),
          width_mm: optInt(v.width),
          height_mm: optInt(v.height),
        };
      }),
    };

    try {
      await saveMutation.mutateAsync(body);
      // A changed cost price also goes through the cost history (HPP).
      const costChanges = variants
        .map((v) => ({ variant_id: v.id, cost_price: Math.round(digits(v.costPrice)) }))
        .filter((c, i) => c.cost_price !== variants[i].originalCost);
      if (costChanges.length > 0) await costMutation.mutateAsync(costChanges);
      void qc.invalidateQueries({ queryKey: ["products"] });
      void qc.invalidateQueries({ queryKey: ["product", productId] });
      void qc.invalidateQueries({ queryKey: ["catalog-products"] });
      void qc.invalidateQueries({ queryKey: ["inventory"] });
      void qc.invalidateQueries({ queryKey: ["sync-hub"] });
      router.push("/products");
    } catch (err) {
      setFormError(errorMessage(err));
    }
  }

  const product = productQuery.data;
  const saving = saveMutation.isPending || costMutation.isPending || !!uploadStatus;
  const inputCls = "h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px] focus:border-[#007AFF] focus:outline-none";
  const smallInputCls = "h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-[12.5px] focus:border-[#007AFF] focus:outline-none";
  const labelCls = "mb-1.5 block text-[12px] font-semibold text-[#1E293B]";
  const smallLabelCls = "mb-1 block text-[11.5px] font-semibold text-[#334155]";

  const backLink = (
    <Link
      href="/products"
      className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#1E293B] hover:bg-[#F8FAFC]"
    >
      <ArrowLeft className="h-4 w-4" />
      <span>{t("Kembali ke Produk", "Back to Products")}</span>
    </Link>
  );

  if (productQuery.isError) {
    const notFound = productQuery.error instanceof ApiError && productQuery.error.status === 404;
    return (
      <div className="mx-auto max-w-5xl space-y-5 pb-10">
        <EnterprisePageHeader
          category="CATALOG & MASTER DATA"
          title={t("Ubah Master SKU", "Edit Master SKU")}
          description={t("Perbarui data produk dan variasinya.", "Update the product and its variants.")}
          actions={backLink}
        />
        <div className="rounded-2xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[13px] font-semibold text-[#B91C1C]">
          {notFound ? t("Produk tidak ditemukan.", "Product not found.") : errorMessage(productQuery.error)}
        </div>
      </div>
    );
  }

  if (!product || !loaded) {
    return (
      <div className="mx-auto max-w-5xl space-y-5 pb-10">
        <EnterprisePageHeader
          category="CATALOG & MASTER DATA"
          title={t("Ubah Master SKU", "Edit Master SKU")}
          description={t("Perbarui data produk dan variasinya.", "Update the product and its variants.")}
          actions={backLink}
        />
        <p className="rounded-2xl border border-[#E6ECF5] bg-white px-4 py-6 text-center text-[13px] text-[#64748B]">
          {t("Memuat produk…", "Loading product…")}
        </p>
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-5xl space-y-5 pb-10">
      <EnterprisePageHeader
        category="CATALOG & MASTER DATA"
        title={t("Ubah Master SKU", "Edit Master SKU")}
        description={t(
          "Perbarui data produk dan variasinya. Kode SKU Induk dan SKU Variasi tidak berubah.",
          "Update the product and its variants. The Parent SKU and Variant SKU codes stay the same.",
        )}
        actions={backLink}
      />

      {formError && (
        <div className="rounded-2xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[13px] font-semibold text-[#B91C1C]">{formError}</div>
      )}

      <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-[#CCE4FF] bg-[#EFF6FF] px-4 py-3.5 text-[12.5px] text-[#003D80]">
        <div className="flex flex-wrap items-center gap-x-5 gap-y-1">
          <span>
            {t("SKU Induk", "Parent SKU")}:{" "}
            <strong className="rounded-md bg-white px-2 py-0.5 font-mono text-[13px] text-[#0F172A] shadow-2xs">{product.internal_sku}</strong>
          </span>
          <span>
            {t("Total Variasi", "Total Variants")}:{" "}
            <strong className="font-mono text-[#007AFF]">{t("{n} variasi", "{n} variants", { n: variants.length })}</strong>
          </span>
        </div>
        <span className="inline-flex items-center gap-1 text-[11.5px] text-[#1D4ED8]">
          <Lock className="h-3.5 w-3.5" />
          {t("Kode SKU terkunci karena dipakai mapping marketplace, ledger & laporan.", "SKU codes are locked: marketplace mappings, the ledger & reports use them.")}
        </span>
      </div>

      <form
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
        className="space-y-5"
      >
        {/* 1. Product identity */}
        <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 border-b border-[#F1F5F9] pb-3">
            <h2 className="text-[14.5px] font-bold text-[#0F172A]">{t("1. Identitas Produk", "1. Product Identity")}</h2>
            <p className="text-[12px] text-[#64748B]">
              {t(
                "Mengganti kategori tidak mengubah kode SKU yang sudah ada.",
                "Changing the category does not change the existing SKU codes.",
              )}
            </p>
          </div>

          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <div>
              <label className={labelCls}>
                {t("Kategori PROViO", "PROViO Category")} <span className="text-[#DC2626]">*</span>
              </label>
              <CategoryCombobox
                level="root"
                options={productCategories.filter((c) => c.is_active !== false).map((c) => ({ id: c.id, name: c.name, code: c.code }))}
                value={activeCategory?.id ?? ""}
                onChange={(id) => {
                  setSelectedCatId(id);
                  setSelectedSubId("");
                }}
                disabled={categoriesQuery.isLoading}
                placeholder={categoriesQuery.isLoading ? t("Memuat kategori…", "Loading categories…") : t("Pilih Kategori", "Pick a category")}
                ariaLabel={t("Kategori PROViO", "PROViO Category")}
              />
            </div>
            <div>
              <label className={labelCls}>
                {t("Sub-Kategori PROViO", "PROViO Sub-category")} <span className="text-[#DC2626]">*</span>
              </label>
              <CategoryCombobox
                level="leaf"
                parentId={activeCategory?.id}
                options={activeSubcategories.filter((c) => c.is_active !== false).map((c) => ({ id: c.id, name: c.name, code: c.code }))}
                value={activeSubcategory?.id ?? ""}
                onChange={setSelectedSubId}
                disabled={!activeCategory}
                placeholder={activeCategory ? t("Pilih Sub-Kategori", "Pick a sub-category") : t("Pilih kategori dahulu", "Pick a category first")}
                ariaLabel={t("Sub-Kategori PROViO", "PROViO Sub-category")}
              />
            </div>
            <div>
              <label className={labelCls}>{t("SKU Induk", "Parent SKU")}</label>
              <div className="flex h-10 items-center gap-2 rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] px-3 font-mono text-[13px] font-bold text-[#475569]">
                <Lock className="h-3.5 w-3.5 shrink-0 text-[#94A3B8]" />
                <span className="truncate">{product.internal_sku}</span>
              </div>
            </div>
            <div>
              <label className={labelCls}>
                {t("Nama Produk", "Product Name")} <span className="text-[#DC2626]">*</span>
              </label>
              <input required maxLength={300} value={productName} onChange={(e) => setProductName(e.target.value)} className={inputCls} />
            </div>
            <div>
              <label className={labelCls}>{t("Brand / Merek (Opsional)", "Brand (Optional)")}</label>
              <input
                maxLength={120}
                value={brand}
                onChange={(e) => setBrand(e.target.value)}
                placeholder={t("mis. nama brand Anda", "e.g. your brand name")}
                className={inputCls}
              />
            </div>
            <div>
              <label className={labelCls}>{t("Satuan (UOM)", "Unit (UOM)")}</label>
              <select value={uom} onChange={(e) => setUom(e.target.value)} className={`${inputCls} bg-white`}>
                {[...new Set([...UOM_OPTIONS, uom])].map((unit) => (
                  <option key={unit} value={unit}>
                    {unit}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div className="mt-5 border-t border-[#F1F5F9] pt-4">
            <p className="mb-1.5 text-[12px] font-semibold text-[#1E293B]">{t("Foto Utama Produk", "Product Cover Photo")}</p>
            <div className="flex flex-wrap items-start gap-4">
              <CurrentPhoto url={coverUrl} onRemove={coverUrl ? () => setCoverUrl("") : undefined} />
              <div className="min-w-0 flex-1">
                <MediaPicker
                  kind="IMAGE"
                  max={1}
                  items={newCover}
                  onChange={setNewCover}
                  rules={imageRules}
                  emptyRulesText=""
                  label={coverUrl ? t("Ganti foto utama", "Replace the cover photo") : t("Tambah foto utama", "Add a cover photo")}
                />
              </div>
            </div>
            <p className="mt-2 text-[11px] text-[#64748B]">
              {hostAccount
                ? t("Foto baru diunggah ke {shop} saat disimpan. PROViO hanya menyimpan URL-nya.", "New photos are uploaded to {shop} on save. PROViO keeps only their URLs.", {
                    shop: hostAccount.shop_name || hostAccount.channel_name,
                  })
                : t(
                    "Foto baru perlu toko Shopee atau TikTok Shop yang terhubung. Foto yang ada tetap dipakai.",
                    "New photos need a connected Shopee or TikTok Shop store. The current photos stay.",
                  )}
            </p>
          </div>
        </section>

        {/* 2. Variants */}
        <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 border-b border-[#F1F5F9] pb-3">
            <h2 className="inline-flex items-center gap-1.5 text-[14.5px] font-bold text-[#0F172A]">
              <Layers className="h-4 w-4 text-[#007AFF]" />
              <span>{t("2. Variasi Produk, Barcode & Harga", "2. Product Variants, Barcode & Price")}</span>
            </h2>
            <p className="text-[12px] text-[#64748B]">
              {t(
                "Ubah detail tiap variasi. Variasi baru dibuat lewat Buat Master SKU; kode SKU Variasi tetap.",
                "Edit each variant's details. New variants are made with Create Master SKU; Variant SKU codes stay.",
              )}
            </p>
          </div>

          <div className="space-y-3">
            {variants.map((v, idx) => (
              <div key={v.id} className="rounded-xl border border-[#E2E8F0] bg-[#FAFBFD] p-3.5">
                <div className="mb-2.5 flex flex-wrap items-center gap-2 text-[12px]">
                  <span className="rounded-md bg-[#E2E8F0] px-2 py-0.5 font-bold text-[#334155]">#{idx + 1}</span>
                  <span className="inline-flex items-center gap-1 font-mono font-bold text-[#007AFF]">
                    <Lock className="h-3 w-3 text-[#94A3B8]" />
                    {v.sku}
                  </span>
                </div>

                <div className="flex flex-col gap-3 sm:flex-row sm:items-start">
                  <div className="shrink-0">
                    <span className={smallLabelCls}>{t("Foto Variasi", "Variant Photo")}</span>
                    <div className="flex items-start gap-2">
                      {v.newImage.length === 0 && (
                        <CurrentPhoto small url={v.imageUrl} onRemove={v.imageUrl ? () => updateVariant(v.id, { imageUrl: "" }) : undefined} />
                      )}
                      <MediaPicker
                        kind="IMAGE"
                        hideRules
                        max={1}
                        compact
                        items={v.newImage}
                        onChange={(next) => updateVariant(v.id, { newImage: next })}
                        rules={imageRules}
                        emptyRulesText=""
                        label={v.imageUrl ? t("Ganti foto variasi", "Replace the variant photo") : t("Tambah foto variasi", "Add a variant photo")}
                      />
                    </div>
                  </div>
                  <div className="grid min-w-0 flex-1 grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
                    <div>
                      <label className={smallLabelCls}>{t("Atribut Variasi", "Variant Attributes")}</label>
                      <input
                        maxLength={100}
                        value={v.variation}
                        onChange={(e) => updateVariant(v.id, { variation: e.target.value })}
                        placeholder={t("Hitam, XL (kosong = Default)", "Black, XL (empty = Default)")}
                        className={smallInputCls}
                      />
                    </div>
                    <div>
                      <label className={smallLabelCls}>Barcode (EAN/UPC)</label>
                      <input
                        maxLength={100}
                        value={v.barcode}
                        onChange={(e) => updateVariant(v.id, { barcode: e.target.value })}
                        className={`${smallInputCls} font-mono`}
                      />
                    </div>
                    <PriceInput
                      label={t("Harga Modal / HPP (Rp)", "Cost Price / COGS (Rp)")}
                      value={v.costPrice}
                      onChange={(costPrice) => updateVariant(v.id, { costPrice })}
                      showApply={variants.length > 1}
                      applied={applied === "costPrice"}
                      onApply={() => applyToAll("costPrice", v.costPrice)}
                    />
                    <PriceInput
                      label={t("Harga Jual (Rp)", "Selling Price (Rp)")}
                      value={v.sellingPrice}
                      onChange={(sellingPrice) => updateVariant(v.id, { sellingPrice })}
                      showApply={variants.length > 1}
                      applied={applied === "sellingPrice"}
                      onApply={() => applyToAll("sellingPrice", v.sellingPrice)}
                    />
                    {(
                      [
                        ["weight", t("Berat (gram)", "Weight (grams)")],
                        ["length", t("Panjang (mm)", "Length (mm)")],
                        ["width", t("Lebar (mm)", "Width (mm)")],
                        ["height", t("Tinggi (mm)", "Height (mm)")],
                      ] as const
                    ).map(([field, label]) => (
                      <div key={field}>
                        <label className={smallLabelCls}>{label}</label>
                        <input
                          type="number"
                          min={0}
                          value={v[field]}
                          onChange={(e) => updateVariant(v.id, { [field]: e.target.value })}
                          className={`${smallInputCls} text-right font-mono`}
                        />
                      </div>
                    ))}
                  </div>
                </div>
              </div>
            ))}
          </div>
        </section>

        <WholesaleSection
          title={t("3. Harga Grosir", "3. Wholesale Prices")}
          on={wholesaleOn}
          onToggle={setWholesaleOn}
          tiers={tiers}
          setTiers={setTiers}
          lowestSellingPrice={lowestSellingPrice}
          problem={wholesaleProblem()}
        />

        {/* 4. Stock & warehouse */}
        <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 border-b border-[#F1F5F9] pb-3">
            <h2 className="text-[14.5px] font-bold text-[#0F172A]">{t("4. Pengaturan Stok & Gudang", "4. Stock & Warehouse Settings")}</h2>
          </div>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <div>
              <label className={labelCls}>Safety Stock</label>
              <input type="number" min={0} value={safetyStock} onChange={(e) => setSafetyStock(e.target.value)} className={`${inputCls} font-mono`} />
            </div>
            <div>
              <label className={labelCls}>Reorder Point</label>
              <input type="number" min={0} value={reorderPoint} onChange={(e) => setReorderPoint(e.target.value)} className={`${inputCls} font-mono`} />
            </div>
            <div>
              <label className={labelCls}>{t("Gudang Default", "Default Warehouse")}</label>
              <select
                value={warehouse}
                onChange={(e) => setWarehouse(e.target.value)}
                disabled={warehouses.length === 0}
                className={`${inputCls} bg-white disabled:bg-[#F8FAFC]`}
              >
                {warehouses.length === 0 && (
                  <option value="">
                    {warehousesQuery.isLoading ? t("Memuat gudang…", "Loading warehouses…") : t("Belum ada gudang", "No warehouse yet")}
                  </option>
                )}
                {warehouses.map((w) => (
                  <option key={w.id} value={w.code}>
                    {w.code} · {w.name}
                  </option>
                ))}
              </select>
            </div>
          </div>
        </section>

        {/* 5. Status */}
        <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 className="text-[14.5px] font-bold text-[#0F172A]">{t("5. Status Produk", "5. Product Status")}</h2>
              <p className="text-[12px] text-[#64748B]">
                {productStatus === "DRAFT"
                  ? t("Draft hanya disimpan di PROViO.", "A draft is kept in PROViO only.")
                  : productStatus === "ACTIVE"
                    ? t("Produk aktif dan bisa dijual.", "The product is active and can be sold.")
                    : t("Produk nonaktif dan tidak ditampilkan untuk dibeli.", "The product is inactive and not shown for sale.")}
              </p>
            </div>
            <div role="radiogroup" aria-label={t("Status Produk", "Product Status")} className="inline-flex rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] p-1">
              {(
                [
                  ["DRAFT", t("Draft", "Draft")],
                  ["ACTIVE", t("Aktif", "Active")],
                  ["INACTIVE", t("Nonaktif", "Inactive")],
                ] as [ProductStatus, string][]
              ).map(([value, label]) => (
                <button
                  key={value}
                  type="button"
                  role="radio"
                  aria-checked={productStatus === value}
                  onClick={() => setProductStatus(value)}
                  className={
                    productStatus === value
                      ? "rounded-lg bg-white px-3.5 py-1.5 text-[12.5px] font-bold text-[#007AFF] shadow-2xs"
                      : "rounded-lg px-3.5 py-1.5 text-[12.5px] font-semibold text-[#64748B] hover:text-[#0F172A]"
                  }
                >
                  {label}
                </button>
              ))}
            </div>
          </div>
        </section>

        {uploadStatus && (
          <p role="status" className="rounded-xl border border-[#BAE6FD] bg-[#F0F9FF] px-4 py-2.5 text-[12.5px] font-semibold text-[#0369A1]">
            {uploadStatus}
          </p>
        )}

        <div className="flex flex-wrap items-center justify-end gap-2.5">
          <Link
            href="/products"
            className="inline-flex h-10 items-center justify-center rounded-xl border border-[#CBD5E1] bg-white px-4 text-[13px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
          >
            {t("Batal", "Cancel")}
          </Link>
          <button
            type="submit"
            disabled={saving}
            className="inline-flex h-10 items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-5 text-[13px] font-semibold text-white shadow-2xs hover:bg-[#0062CC] disabled:opacity-50"
          >
            <Save className="h-4 w-4" />
            <span>{saving ? t("Menyimpan…", "Saving…") : t("Simpan Perubahan", "Save Changes")}</span>
          </button>
        </div>
      </form>
    </div>
  );
}

function CurrentPhoto({ url, onRemove, small = false }: { url: string; onRemove?: () => void; small?: boolean }) {
  const { t } = useLocale();
  const size = small ? "h-16 w-16" : "h-24 w-24";
  return (
    <div className="flex flex-col items-center gap-1">
      {url ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img src={url} alt={t("Foto saat ini", "Current photo")} className={`${size} rounded-xl border border-[#E2E8F0] object-cover`} />
      ) : (
        <div className={`${size} flex items-center justify-center rounded-xl border border-dashed border-[#CBD5E1] bg-[#F8FAFC] text-[#94A3B8]`}>
          <ImageOff className="h-5 w-5" aria-label={t("Belum ada foto", "No photo yet")} />
        </div>
      )}
      {onRemove && (
        <button type="button" onClick={onRemove} className="text-[11px] font-semibold text-[#DC2626] hover:underline">
          {t("Hapus", "Remove")}
        </button>
      )}
    </div>
  );
}

function PriceInput({
  label,
  value,
  onChange,
  showApply,
  applied,
  onApply,
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  showApply: boolean;
  applied: boolean;
  onApply: () => void;
}) {
  const { t } = useLocale();
  return (
    <div>
      <label className="mb-1 block text-[11.5px] font-semibold text-[#334155]">{label}</label>
      <input
        type="number"
        min={0}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-right font-mono text-[12.5px] focus:border-[#007AFF] focus:outline-none"
      />
      {showApply && (
        <button
          type="button"
          onClick={onApply}
          disabled={!value}
          title={t("Salin nilai variasi ini ke semua variasi", "Copy this variant's value to every variant")}
          className="mt-1 inline-flex items-center gap-1 text-[11px] font-semibold text-[#0369A1] hover:underline disabled:cursor-not-allowed disabled:text-[#94A3B8] disabled:no-underline"
        >
          <CopyCheck className="h-3 w-3" />
          {applied ? t("Diterapkan ke semua", "Applied to all") : t("Terapkan ke semua", "Apply to all")}
        </button>
      )}
    </div>
  );
}
