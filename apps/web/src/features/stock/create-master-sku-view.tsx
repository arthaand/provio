"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, CheckCircle2, CopyCheck, Layers, PackagePlus, Plus, RefreshCw, Trash2 } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import { EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { api, ApiError, errorMessage } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n";
import type { ProductCategoryNode } from "@/lib/api/types";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import {
  combinedRules,
  isMarketplaceChannel,
  MAX_PRODUCT_IMAGES,
  type MarketplaceChannel,
  uploadToMarketplace,
} from "@/features/stock/marketplace-media";
import { MediaPicker, type PickedMedia, recheckMedia } from "@/features/stock/media-picker";
import { CategoryCombobox } from "@/features/stock/category-combobox";
import { ProfitEstimatePanel, useProfitModel, VariantProfitBadges } from "@/features/stock/profit-estimate";
import { MarketplaceCategoryPicker, saveCategoryMappings, useMarketplaceCategories } from "@/features/stock/marketplace-category-picker";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import type { Warehouse } from "@/lib/api/types";
import {
  buildParentSku,
  buildVariantSku,
  skuCategoryCode,
  randomSkuSuffix,
  sanitizeSkuSuffix,
  SKU_SUFFIX_MAX,
  SKU_SUFFIX_MIN,
} from "@/lib/sku/provio-sku";

type VariantDraft = {
  id: string;
  images: PickedMedia[]; // at most one, kept in the browser until it goes to the marketplace
  variation: string;
  barcode: string;
  costPrice: string;
  sellingPrice: string;
};

const UOM_OPTIONS = ["PCS", "PACK", "SET", "BOX", "LUSIN"] as const;

/** One wholesale tier: from minQty units up, each unit costs price. */
type WholesaleTier = {
  id: string;
  minQty: string;
  maxQty: string;
  price: string;
};

const MAX_WHOLESALE_TIERS = 5;

function makeTier(index = 0): WholesaleTier {
  return {
    id: `w-${Date.now()}-${index}-${Math.random().toString(36).slice(2, 6)}`,
    minQty: "",
    maxQty: "",
    price: "",
  };
}

const digits = (raw: string) => Number(raw.replace(/[^\d.]/g, "")) || 0;

/**
 * Wholesale tiers as stored on each variant (attribute "wholesale_prices"): "10:15000;50:14000".
 * Compact because the API caps attribute values at 100 characters.
 */
function encodeWholesale(tiers: { minQty: number; maxQty: number; price: number }[]): string {
  // "10-49:90000;50-:85000": an empty maximum means no upper limit.
  return tiers.map((t) => `${t.minQty}-${t.maxQty > 0 ? t.maxQty : ""}:${t.price}`).join(";");
}

/** Every tier after the first starts right after the previous tier's maximum (max + 1). */
function chainTiers(tiers: WholesaleTier[]): WholesaleTier[] {
  return tiers.map((tier, i) => {
    if (i === 0) return tier;
    const prevMax = Math.floor(digits(tiers[i - 1].maxQty));
    const minQty = prevMax > 0 ? String(prevMax + 1) : "";
    return tier.minQty === minQty ? tier : { ...tier, minQty };
  });
}

type ProductStatus = "DRAFT" | "ACTIVE" | "INACTIVE";

type ChannelAccount = {
  id: string;
  channel_code: string;
  channel_name: string;
  shop_name: string;
  seller_store_id: string;
  seller_store_name: string;
  connection_status: string;
};

function makeVariantDraft(index = 0): VariantDraft {
  return {
    id: `v-${Date.now()}-${index}-${Math.random().toString(36).slice(2, 6)}`,
    images: [],
    variation: "",
    barcode: "",
    costPrice: "",
    sellingPrice: "",
  };
}

export function CreateMasterSkuView() {
  const { t } = useLocale();
  const router = useRouter();
  const qc = useQueryClient();

  const categoriesQuery = useQuery({
    queryKey: ["product-categories"],
    queryFn: () => api<{ items: ProductCategoryNode[] }>("/categories"),
  });
  const productCategories = useMemo(() => categoriesQuery.data?.items ?? [], [categoriesQuery.data]);

  const [skuSuffix, setSkuSuffix] = useState("");
  // The random suffix is made in the browser only, so the server HTML matches the first client render.
  useEffect(() => setSkuSuffix((cur) => cur || randomSkuSuffix(5)), []);
  const [productName, setProductName] = useState("");
  const [brand, setBrand] = useState("");
  const [uom, setUom] = useState<string>("PCS");
  const [selectedCatId, setSelectedCatId] = useState("");
  const [selectedSubId, setSelectedSubId] = useState("");
  const [safetyStock, setSafetyStock] = useState("20");
  const [reorderPoint, setReorderPoint] = useState("50");
  const [warehouse, setWarehouse] = useState("");
  const [variants, setVariants] = useState<VariantDraft[]>(() => [makeVariantDraft(0)]);
  const [wholesaleOn, setWholesaleOn] = useState(false);
  const [tiers, setTiers] = useState<WholesaleTier[]>(() => [makeTier(0)]);
  const [applied, setApplied] = useState<string | null>(null);
  const [productImages, setProductImages] = useState<PickedMedia[]>([]);
  const [productVideo, setProductVideo] = useState<PickedMedia[]>([]);
  const [targetAccounts, setTargetAccounts] = useState<string[]>([]);
  const [productStatus, setProductStatus] = useState<ProductStatus>("ACTIVE");
  const [uploadStatus, setUploadStatus] = useState<string | null>(null);

  // Marketplace stores the product is posted to; only connected ones can be picked.
  const accountsQuery = useQuery({
    queryKey: ["product-publish-accounts"],
    queryFn: () =>
      api<{ items: ChannelAccount[] }>("/integrations/channel-accounts", {
        query: { store_id: "" },
      }),
    staleTime: 60_000,
  });
  // The stores offered follow the store picked in the header ("all stores" offers every one).
  const { activeStore } = useSellerStores();
  // Real warehouses of the seller; the store's primary one (else the first) is the default.
  const warehousesQuery = useQuery({
    queryKey: ["warehouses", "product-form"],
    queryFn: () => api<{ items: Warehouse[] }>("/warehouses", { query: { limit: 100 } }),
    staleTime: 60_000,
  });
  const warehouses = useMemo(() => (warehousesQuery.data?.items ?? []).filter((w) => w.status !== "INACTIVE"), [warehousesQuery.data]);
  useEffect(() => {
    if (warehouses.length === 0 || warehouses.some((w) => w.code === warehouse)) return;
    const primary = warehouses.find((w) => w.code === activeStore?.primaryWarehouse);
    setWarehouse((primary ?? warehouses[0]).code);
  }, [warehouses, warehouse, activeStore]);
  const marketplaceAccounts = useMemo(
    () =>
      (accountsQuery.data?.items ?? []).filter((a) => isMarketplaceChannel(a.channel_code) && (!activeStore || a.seller_store_id === activeStore.id)),
    [accountsQuery.data, activeStore],
  );
  // Switching the header store drops picks that belong to another store.
  useEffect(() => {
    setTargetAccounts((prev) => prev.filter((id) => marketplaceAccounts.some((a) => a.id === id)));
  }, [marketplaceAccounts]);
  const connectedAccounts = marketplaceAccounts.filter((a) => a.connection_status === "CONNECTED");
  const selectedChannels = useMemo(
    () =>
      [...new Set(marketplaceAccounts.filter((a) => targetAccounts.includes(a.id)).map((a) => a.channel_code))].filter(
        isMarketplaceChannel,
      ) as MarketplaceChannel[],
    [marketplaceAccounts, targetAccounts],
  );
  // Files must fit every selected marketplace; before a pick, Shopee and TikTok Shop both.
  const ruleChannels: MarketplaceChannel[] = selectedChannels.length > 0 ? selectedChannels : ["SHOPEE", "TIKTOK_SHOP"];
  const ruleKey = ruleChannels.join(",");
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const imageRules = useMemo(() => combinedRules(ruleChannels, "IMAGE"), [ruleKey]);
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const videoRules = useMemo(
    () =>
      combinedRules(
        ruleChannels.filter((c) => c === "SHOPEE"),
        "VIDEO",
      ),
    [ruleKey],
  );
  const canVideo = selectedChannels.length === 0 || selectedChannels.includes("SHOPEE");

  // A change of marketplaces changes the rules: check the picked files again.
  useEffect(() => {
    let alive = true;
    void (async () => {
      const [imgs, vids] = await Promise.all([
        recheckMedia(productImages, "IMAGE", imageRules, t),
        recheckMedia(productVideo, "VIDEO", videoRules, t),
      ]);
      const vars = await Promise.all(
        variants.map(async (v) => ({
          ...v,
          images: await recheckMedia(v.images, "IMAGE", imageRules, t),
        })),
      );
      if (!alive) return;
      setProductImages(imgs);
      setProductVideo(vids);
      setVariants(vars);
    })();
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [imageRules, videoRules]);
  const [formError, setFormError] = useState<string | null>(null);
  const [successMsg, setSuccessMsg] = useState<string | null>(null);

  const activeCategory = useMemo(() => productCategories.find((c) => c.id === selectedCatId) ?? null, [productCategories, selectedCatId]);
  const activeSubcategories = useMemo(() => activeCategory?.subcategories ?? [], [activeCategory]);
  const activeSubcategory = useMemo(() => activeSubcategories.find((s) => s.id === selectedSubId) ?? null, [activeSubcategories, selectedSubId]);
  const profitModel = useProfitModel(selectedChannels);
  const marketCats = useMarketplaceCategories(activeCategory?.id ?? "", activeSubcategory?.id ?? "", selectedChannels);

  const activeCategoryCode = useMemo(() => {
    if (activeSubcategory?.code) return activeSubcategory.code;
    if (activeCategory?.code) return activeCategory.code;
    return skuCategoryCode(activeCategory?.name || "GEN");
  }, [activeCategory, activeSubcategory]);

  const skuPrefix = `SKU-${activeCategoryCode}`;
  const computedParentSku = useMemo(
    () => buildParentSku(activeCategoryCode, skuSuffix || "00000", productName || "PRODUK"),
    [activeCategoryCode, skuSuffix, productName],
  );

  const createMutation = useMutation({
    mutationFn: (payload: Record<string, unknown>) => api("/products", { method: "POST", body: payload }),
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

  /** Copies one variant's cost or selling price to every variant. */
  function applyToAll(field: "costPrice" | "sellingPrice", value: string) {
    setVariants((prev) => prev.map((v) => ({ ...v, [field]: value })));
    setApplied(field);
    window.setTimeout(() => setApplied((cur) => (cur === field ? null : cur)), 1800);
  }

  function updateTier(id: string, patch: Partial<WholesaleTier>) {
    setTiers((prev) => chainTiers(prev.map((tier) => (tier.id === id ? { ...tier, ...patch } : tier))));
  }

  // Filled tiers, by quantity. A tier needs a quantity of at least 2 and a price.
  const filledTiers = useMemo(
    () =>
      tiers
        .map((tier) => ({
          minQty: Math.floor(digits(tier.minQty)),
          maxQty: Math.floor(digits(tier.maxQty)),
          price: Math.round(digits(tier.price)),
        }))
        // Kept in their order: each tier starts after the previous maximum (chainTiers).
        .filter((tier) => tier.minQty > 0 || tier.maxQty > 0 || tier.price > 0),
    [tiers],
  );
  const lowestSellingPrice = useMemo(() => {
    const prices = variants.map((v) => digits(v.sellingPrice)).filter((n) => n > 0);
    return prices.length > 0 ? Math.min(...prices) : 0;
  }, [variants]);

  /** Why the wholesale tiers cannot be saved; null when they can (or wholesale is off). */
  function wholesaleProblem(): string | null {
    if (!wholesaleOn) return null;
    if (filledTiers.length === 0)
      return t(
        "Isi minimal satu tingkat harga grosir, atau matikan harga grosir.",
        "Fill in at least one wholesale tier, or turn wholesale pricing off.",
      );
    for (let i = 0; i < filledTiers.length; i++) {
      const tier = filledTiers[i];
      if (i > 0 && tier.minQty <= 0) {
        return t(
          "Isi maksimal beli tingkat {n}; minimal beli tingkat {next} dihitung otomatis darinya.",
          "Fill in the maximum of tier {n}; the minimum of tier {next} is derived from it.",
          { n: i, next: i + 1 },
        );
      }
      if (tier.minQty < 2) return t("Minimal beli harga grosir paling sedikit 2 unit.", "The wholesale minimum must be at least 2 units.");
      if (tier.price <= 0) return t("Setiap tingkat harga grosir perlu harga per unit.", "Every wholesale tier needs a unit price.");
      const last = i === filledTiers.length - 1;
      if (tier.maxQty > 0 && tier.maxQty < tier.minQty) {
        return t("Maksimal beli tingkat {n} harus sama atau lebih besar dari minimalnya.", "The maximum of tier {n} must be at least its minimum.", {
          n: i + 1,
        });
      }
      if (!last && tier.maxQty <= 0) {
        return t(
          "Isi maksimal beli tingkat {n}; hanya tingkat terakhir yang boleh tanpa batas.",
          "Fill in the maximum of tier {n}; only the last tier may have no limit.",
          { n: i + 1 },
        );
      }
      const prev = filledTiers[i - 1];
      if (prev && tier.minQty <= prev.maxQty) {
        return t(
          "Tingkat {n} tumpang tindih: minimal belinya harus lebih dari maksimal tingkat sebelumnya ({m}).",
          "Tier {n} overlaps: its minimum must be above the previous maximum ({m}).",
          { n: i + 1, m: prev.maxQty },
        );
      }
      if (prev && tier.minQty === prev.minQty)
        return t("Minimal beli tiap tingkat harga grosir harus berbeda.", "Each wholesale tier needs a different minimum quantity.");
      if (prev && tier.price >= prev.price)
        return t("Harga grosir harus makin murah untuk jumlah beli yang lebih besar.", "Wholesale prices must drop as the quantity grows.");
    }
    if (lowestSellingPrice > 0 && filledTiers[0].price >= lowestSellingPrice) {
      return t("Harga grosir harus lebih murah dari harga jual.", "Wholesale prices must be below the selling price.");
    }
    return null;
  }

  async function submit(andAddAnother: boolean) {
    setFormError(null);
    setSuccessMsg(null);
    const trimmedName = productName.trim();
    if (!trimmedName) {
      setFormError(t("Nama produk wajib diisi.", "Product name is required."));
      return;
    }
    if (skuSuffix.trim().length < SKU_SUFFIX_MIN) {
      setFormError(
        t("Suffix SKU Induk minimal {n} karakter (A–Z / 0–9).", "The parent SKU suffix needs at least {n} characters (A–Z / 0–9).", {
          n: SKU_SUFFIX_MIN,
        }),
      );
      return;
    }

    if (!activeCategory) {
      setFormError(t("Pilih Kategori PROViO.", "Pick a PROViO category."));
      return;
    }
    if (activeSubcategories.length > 0 && !activeSubcategory) {
      setFormError(t("Pilih Sub-Kategori PROViO.", "Pick a PROViO sub-category."));
      return;
    }

    const wholesaleError = wholesaleProblem();
    if (wholesaleError) {
      setFormError(wholesaleError);
      return;
    }
    const wholesale = wholesaleOn ? encodeWholesale(filledTiers) : "";

    // A draft stays in PROViO: no marketplace, so no media upload (PROViO keeps no files).
    // Active and inactive products are posted, only to connected stores.
    const posting = productStatus !== "DRAFT";
    const targets = posting ? connectedAccounts.filter((a) => targetAccounts.includes(a.id)) : [];
    let imageURLs: string[] = [];
    let videoURL = "";
    const variantImageURL = new Map<string, string>();
    if (posting) {
      // Posting to a marketplace is mandatory, and only to connected stores.
      if (targets.length === 0) {
        setFormError(
          connectedAccounts.length === 0
            ? t(
                "Hubungkan toko Shopee atau TikTok Shop terlebih dahulu di Integrasi Marketplace.",
                "Connect a Shopee or TikTok Shop store first in Marketplace Integration.",
              )
            : t("Pilih minimal satu toko marketplace tujuan posting.", "Pick at least one marketplace store to post to."),
        );
        return;
      }
      if (marketCats.missing.length > 0) {
        setFormError(
          t("Pilih kategori untuk {ch} di bagian Posting ke Marketplace.", "Pick a category for {ch} under Post to Marketplace.", {
            ch: marketCats.missing.map((c) => (c === "SHOPEE" ? "Shopee" : "TikTok Shop")).join(", "),
          }),
        );
        return;
      }
      if (productImages.length === 0) {
        setFormError(t("Tambahkan minimal satu foto produk.", "Add at least one product photo."));
        return;
      }
      const noPhoto = variants.findIndex((v) => v.images.length === 0);
      if (noPhoto >= 0) {
        setFormError(
          t("Foto Variasi wajib diisi: {name} belum punya foto.", "A Variant Photo is required: {name} has no photo.", {
            name: variants[noPhoto].variation.trim() || t("Variasi {n}", "Variant {n}", { n: noPhoto + 1 }),
          }),
        );
        return;
      }
      const allMedia = [...productImages, ...productVideo, ...variants.flatMap((v) => v.images)];
      if (allMedia.some((m) => m.error)) {
        setFormError(
          t(
            "Ada foto atau video yang belum memenuhi aturan marketplace. Ganti file yang ditandai merah.",
            "Some photos or videos break the marketplace rules. Replace the files marked in red.",
          ),
        );
        return;
      }
      if (productVideo.length > 0 && !canVideo) {
        setFormError(
          t(
            "Video hanya bisa diunggah ke Shopee. Pilih toko Shopee atau hapus videonya.",
            "Videos can only be uploaded to Shopee. Pick a Shopee store or remove the video.",
          ),
        );
        return;
      }
      // The files are hosted by one selected store (Shopee first); PROViO keeps only their URLs.
      const host = targets.find((a) => a.channel_code === "SHOPEE") ?? targets[0];
      try {
        const total = allMedia.length;
        let done = 0;
        const step = () =>
          setUploadStatus(
            t("Mengunggah ke {shop}… {done}/{total}", "Uploading to {shop}… {done}/{total}", {
              shop: host.shop_name || host.channel_name,
              done,
              total,
            }),
          );
        step();
        for (const m of productImages) {
          imageURLs.push((await uploadToMarketplace(m.file, host.id, "IMAGE")).url);
          done++;
          step();
        }
        for (const m of productVideo) {
          videoURL = (await uploadToMarketplace(m.file, host.id, "VIDEO")).url;
          done++;
          step();
        }
        for (const v of variants) {
          if (v.images[0]) {
            variantImageURL.set(v.id, (await uploadToMarketplace(v.images[0].file, host.id, "IMAGE", true)).url);
            done++;
            step();
          }
        }
      } catch (err) {
        setUploadStatus(null);
        setFormError(
          err instanceof ApiError && err.code === "marketplace_integration_disabled"
            ? t(
                "Integrasi marketplace sedang nonaktif di lingkungan ini, jadi foto tidak bisa diunggah.",
                "Marketplace integration is off in this environment, so photos cannot be uploaded.",
              )
            : `${t("Gagal mengunggah ke marketplace", "Upload to the marketplace failed")}: ${errorMessage(err)}`,
        );
        return;
      }
      setUploadStatus(null);
    }
    imageURLs = imageURLs.filter(Boolean);
    const publishChannels = [...new Set(targets.map((a) => a.channel_code))].join(",");

    const normalizedVariants = variants.map((v, idx) => {
      const variationLabel = v.variation.trim() || (variants.length === 1 ? "Default" : `Varian ${idx + 1}`);
      const variantSku = buildVariantSku(computedParentSku, variationLabel);
      const costNum = Number(v.costPrice.replace(/[^\d.]/g, "")) || 0;
      const sellNum = Number(v.sellingPrice.replace(/[^\d.]/g, "")) || 0;
      return {
        sku: variantSku,
        barcode: v.barcode.trim() || `89970124${String(Date.now() + idx).slice(-5)}`,
        image_url: variantImageURL.get(v.id) ?? "",
        unit: uom,
        attributes: {
          variation: variationLabel,
          selling_price: String(sellNum),
          cost_price: String(costNum),
          ...(brand.trim() ? { brand: brand.trim() } : {}),
          warehouse,
          safety_stock: String(Number(safetyStock) || 0),
          reorder_point: String(Number(reorderPoint) || 0),
          ...(wholesale ? { wholesale_prices: wholesale } : {}),
          ...(posting ? { publish_channels: publishChannels } : {}),
          ...(posting && marketCats.encoded ? { marketplace_categories: marketCats.encoded } : {}),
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
        image_urls: imageURLs,
        video_url: videoURL,
        status: productStatus,
        variants: normalizedVariants,
      });
      // The picked marketplace categories become the mapping of the PROViO
      // (sub)category, so the next product of it gets them preselected.
      const mappingCategoryId = activeSubcategory?.id || activeCategory?.id;
      let mappingWarning = "";
      if (posting && mappingCategoryId) {
        try {
          await saveCategoryMappings(
            mappingCategoryId,
            selectedChannels.filter((ch) => marketCats.choices[ch]).map((ch) => ({ channel: ch, id: marketCats.choices[ch]!.id })),
          );
          void qc.invalidateQueries({ queryKey: ["category-mappings"] });
        } catch (err) {
          mappingWarning = ` ${t("Mapping kategori marketplace belum tersimpan", "The marketplace category mapping was not saved")}: ${errorMessage(err)}`;
        }
      }

      if (andAddAnother) {
        setSuccessMsg(
          t("Master SKU {sku} ({n} variasi) berhasil dibuat.", "Master SKU {sku} ({n} variants) created.", {
            sku: computedParentSku,
            n: normalizedVariants.length,
          }) + mappingWarning,
        );
        setSkuSuffix(randomSkuSuffix(5));
        setProductName("");
        setVariants([makeVariantDraft(0)]);
        setWholesaleOn(false);
        setTiers([makeTier(0)]);
        setProductImages([]);
        setProductVideo([]);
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
        category="CATALOG & MASTER DATA"
        title={t("Buat Master SKU", "Create Master SKU")}
        description={t(
          "Buat SKU Induk dengan format SKU-{fmt} dan turunkan satu atau beberapa SKU Variasi secara otomatis.",
          "Create a Parent SKU in the SKU-{fmt} format and derive one or more Variant SKUs automatically.",
          { fmt: "{KATEGORI5}{SUFFIX}" },
        )}
        actions={
          <Link
            href="/products"
            className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#1E293B] hover:bg-[#F8FAFC]"
          >
            <ArrowLeft className="h-4 w-4" />
            <span>{t("Kembali ke Produk", "Back to Products")}</span>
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
            {t("Lihat Daftar Produk →", "View Product List →")}
          </Link>
        </div>
      )}

      {formError && (
        <div className="rounded-2xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[13px] font-semibold text-[#B91C1C]">{formError}</div>
      )}

      {/* Live Preview Strip */}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-[#CCE4FF] bg-[#EFF6FF] px-4 py-3.5 text-[12.5px] text-[#003D80]">
        <div className="flex flex-wrap items-center gap-x-5 gap-y-1">
          <span>
            SKU Induk:{" "}
            <strong className="rounded-md bg-white px-2 py-0.5 font-mono text-[13px] text-[#0F172A] shadow-2xs">{computedParentSku}</strong>
          </span>
          <span>
            Total Variasi: <strong className="font-mono text-[#007AFF]">{variants.length} variasi</strong>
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
        {/* Section 1: Identitas Produk */}
        <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 border-b border-[#F1F5F9] pb-3">
            <h2 className="text-[14.5px] font-bold text-[#0F172A]">{t("1. Identitas Produk", "1. Product Identity")}</h2>
            <p className="text-[12px] text-[#64748B]">
              {t(
                "Pilih kategori PROViO terlebih dahulu agar prefix kode SKU Induk terbentuk otomatis.",
                "Pick a PROViO category first so the Parent SKU code prefix is generated automatically.",
              )}
            </p>
          </div>

          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <div>
              <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">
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
              <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">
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
              <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">
                {t("SKU Induk", "Parent SKU")} <span className="text-[#DC2626]">*</span>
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
                  onChange={(e) => setSkuSuffix(sanitizeSkuSuffix(e.target.value))}
                  placeholder="7K2QA"
                  className="h-full min-w-0 flex-1 px-3 font-mono text-[13px] font-bold uppercase focus:outline-none"
                />
                <span className="px-2 font-mono text-[11px] text-[#64748B]">
                  {skuSuffix.length}/{SKU_SUFFIX_MAX}
                </span>
                <button
                  type="button"
                  onClick={() => setSkuSuffix(randomSkuSuffix(5))}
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
                {t("Nama Produk", "Product Name")} <span className="text-[#DC2626]">*</span>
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
              <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">{t("Brand / Merek (Opsional)", "Brand (Optional)")}</label>
              <input
                value={brand}
                onChange={(e) => setBrand(e.target.value)}
                placeholder={t("mis. nama brand Anda", "e.g. your brand name")}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px] focus:border-[#007AFF] focus:outline-none"
              />
            </div>

            <div>
              <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">Satuan (UOM)</label>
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
          {/* Product photos and video: checked here, hosted by the marketplace on save */}
          <div className="mt-5 grid grid-cols-1 gap-5 border-t border-[#F1F5F9] pt-4 lg:grid-cols-[2fr_1fr]">
            <div>
              <p className="mb-1.5 text-[12px] font-semibold text-[#1E293B]">
                {t("Foto Produk", "Product Photos")} <span className="text-[#DC2626]">*</span>
                <span className="ml-1.5 font-normal text-[#64748B]">
                  {t("(maks. {n}, foto pertama jadi foto utama)", "(up to {n}, the first is the cover)", { n: MAX_PRODUCT_IMAGES })}
                </span>
              </p>
              <MediaPicker
                kind="IMAGE"
                max={MAX_PRODUCT_IMAGES}
                items={productImages}
                onChange={setProductImages}
                rules={imageRules}
                emptyRulesText=""
                label={t("Tambah foto produk", "Add product photos")}
              />
            </div>
            <div>
              <p className="mb-1.5 text-[12px] font-semibold text-[#1E293B]">
                {t("Video Produk", "Product Video")}{" "}
                <span className="font-normal text-[#64748B]">{t("(opsional, 1 video)", "(optional, 1 video)")}</span>
              </p>
              {canVideo ? (
                <MediaPicker
                  kind="VIDEO"
                  max={1}
                  items={productVideo}
                  onChange={setProductVideo}
                  rules={videoRules}
                  emptyRulesText=""
                  label={t("Tambah video produk", "Add a product video")}
                />
              ) : (
                <p className="rounded-lg bg-[#F8FAFC] px-3 py-2 text-[11.5px] text-[#64748B]">
                  {t(
                    "Video saat ini hanya bisa diunggah ke Shopee. Pilih toko Shopee di bagian Posting ke Marketplace.",
                    "Videos can only be uploaded to Shopee for now. Pick a Shopee store under Post to Marketplace.",
                  )}
                </p>
              )}
            </div>
          </div>
          <p className="mt-2 text-[11px] text-[#64748B]">
            {t(
              "Foto dan video diperiksa sesuai aturan marketplace yang dipilih, lalu diunggah langsung ke marketplace saat disimpan. PROViO hanya menyimpan URL-nya.",
              "Photos and videos are checked against the selected marketplaces' rules and uploaded straight to the marketplace on save. PROViO keeps only their URLs.",
            )}
          </p>
        </section>

        {/* Section 2: Variasi, Barcode & Harga */}
        <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 flex flex-wrap items-center justify-between gap-2 border-b border-[#F1F5F9] pb-3">
            <div>
              <h2 className="inline-flex items-center gap-1.5 text-[14.5px] font-bold text-[#0F172A]">
                <Layers className="h-4 w-4 text-[#007AFF]" />
                <span>{t("2. Variasi Produk, Barcode & Harga", "2. Product Variants, Barcode & Price")}</span>
              </h2>
              <p className="text-[12px] text-[#64748B]">
                {t(
                  "Tambahkan satu atau beberapa variasi (pisahkan atribut dengan koma, mis.",
                  "Add one or more variants (separate attributes with commas, e.g.",
                )}{" "}
                <code className="font-mono">{t("Hitam, XL", "Black, XL")}</code>
                ).
              </p>
            </div>
            <button
              type="button"
              onClick={addVariant}
              className="inline-flex h-8 items-center gap-1 rounded-lg border border-[#BAE6FD] bg-[#F0F9FF] px-3 text-[12px] font-semibold text-[#0369A1] hover:bg-[#E0F2FE]"
            >
              <Plus className="h-3.5 w-3.5" />
              <span>{t("Tambah Variasi", "Add Variant")}</span>
            </button>
          </div>

          <div className="space-y-3">
            {variants.map((v, idx) => {
              const label = v.variation.trim() || (variants.length === 1 ? "Default" : `Varian ${idx + 1}`);
              const derivedSku = buildVariantSku(computedParentSku, label);
              const costNum = Number(v.costPrice.replace(/[^\d.]/g, "")) || 0;
              const sellNum = Number(v.sellingPrice.replace(/[^\d.]/g, "")) || 0;

              return (
                <div key={v.id} className="rounded-xl border border-[#E2E8F0] bg-[#FAFBFD] p-3.5">
                  <div className="mb-2.5 flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-2 text-[12px]">
                      <span className="rounded-md bg-[#E2E8F0] px-2 py-0.5 font-bold text-[#334155]">#{idx + 1}</span>
                      <span className="font-mono font-bold text-[#007AFF]">{derivedSku}</span>
                      <VariantProfitBadges price={sellNum} hpp={costNum} channels={selectedChannels} model={profitModel} />
                    </div>
                    {variants.length > 1 && (
                      <button
                        type="button"
                        onClick={() => removeVariant(v.id)}
                        className="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-[11.5px] font-semibold text-[#DC2626] hover:bg-[#FEF2F2]"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                        <span>{t("Hapus", "Remove")}</span>
                      </button>
                    )}
                  </div>

                  <div className="flex flex-col gap-3 sm:flex-row sm:items-start">
                    <div className="shrink-0">
                      <span className="mb-1 block text-[11.5px] font-semibold text-[#334155]">
                        {t("Foto Variasi", "Variant Photo")} <span className="text-[#DC2626]">*</span>
                      </span>
                      <MediaPicker
                        kind="IMAGE"
                        hideRules
                        max={1}
                        compact
                        items={v.images}
                        onChange={(next) => updateVariant(v.id, { images: next })}
                        rules={imageRules}
                        emptyRulesText=""
                        label={t("Tambah foto variasi", "Add a variant photo")}
                      />
                    </div>
                    <div className="grid min-w-0 flex-1 grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
                      <div>
                        <label className="mb-1 block text-[11.5px] font-semibold text-[#334155]">{t("Atribut Variasi", "Variant Attributes")}</label>
                        <input
                          value={v.variation}
                          onChange={(e) => updateVariant(v.id, { variation: e.target.value })}
                          placeholder={t("Hitam, XL (kosong = Default)", "Black, XL (empty = Default)")}
                          className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-[12.5px] focus:border-[#007AFF] focus:outline-none"
                        />
                      </div>
                      <div>
                        <label className="mb-1 block text-[11.5px] font-semibold text-[#334155]">Barcode (EAN/UPC)</label>
                        <input
                          value={v.barcode}
                          onChange={(e) => updateVariant(v.id, { barcode: e.target.value })}
                          placeholder={t("Otomatis jika kosong", "Automatic when empty")}
                          className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-2.5 font-mono text-[12.5px] focus:border-[#007AFF] focus:outline-none"
                        />
                      </div>
                      <div>
                        <label className="mb-1 block text-[11.5px] font-semibold text-[#334155]">
                          {t("Harga Modal / HPP (Rp)", "Cost Price / COGS (Rp)")}
                        </label>
                        <input
                          type="number"
                          min={0}
                          value={v.costPrice}
                          onChange={(e) => updateVariant(v.id, { costPrice: e.target.value })}
                          placeholder="75000"
                          className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-right font-mono text-[12.5px] focus:border-[#007AFF] focus:outline-none"
                        />
                        {variants.length > 1 && (
                          <button
                            type="button"
                            onClick={() => applyToAll("costPrice", v.costPrice)}
                            disabled={!v.costPrice}
                            title={t("Salin nilai variasi ini ke semua variasi", "Copy this variant's value to every variant")}
                            className="mt-1 inline-flex items-center gap-1 text-[11px] font-semibold text-[#0369A1] hover:underline disabled:cursor-not-allowed disabled:text-[#94A3B8] disabled:no-underline"
                          >
                            <CopyCheck className="h-3 w-3" />
                            {applied === "costPrice" ? t("Diterapkan ke semua", "Applied to all") : t("Terapkan ke semua", "Apply to all")}
                          </button>
                        )}
                      </div>
                      <div>
                        <label className="mb-1 block text-[11.5px] font-semibold text-[#334155]">{t("Harga Jual (Rp)", "Selling Price (Rp)")}</label>
                        <input
                          type="number"
                          min={0}
                          value={v.sellingPrice}
                          onChange={(e) =>
                            updateVariant(v.id, {
                              sellingPrice: e.target.value,
                            })
                          }
                          placeholder="169000"
                          className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-right font-mono text-[12.5px] focus:border-[#007AFF] focus:outline-none"
                        />
                        {variants.length > 1 && (
                          <button
                            type="button"
                            onClick={() => applyToAll("sellingPrice", v.sellingPrice)}
                            disabled={!v.sellingPrice}
                            title={t("Salin nilai variasi ini ke semua variasi", "Copy this variant's value to every variant")}
                            className="mt-1 inline-flex items-center gap-1 text-[11px] font-semibold text-[#0369A1] hover:underline disabled:cursor-not-allowed disabled:text-[#94A3B8] disabled:no-underline"
                          >
                            <CopyCheck className="h-3 w-3" />
                            {applied === "sellingPrice" ? t("Diterapkan ke semua", "Applied to all") : t("Terapkan ke semua", "Apply to all")}
                          </button>
                        )}
                      </div>
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        </section>

        {/* Section 3: Wholesale prices */}
        <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 flex flex-wrap items-start justify-between gap-3 border-b border-[#F1F5F9] pb-3">
            <div>
              <h2 className="text-[14.5px] font-bold text-[#0F172A]">{t("3. Harga Grosir", "3. Wholesale Prices")}</h2>
              <p className="text-[12px] text-[#64748B]">
                {t(
                  "Harga per unit yang lebih murah untuk pembelian dalam jumlah banyak. Berlaku untuk semua variasi.",
                  "Lower unit prices for buying in bulk. Applies to every variant.",
                )}
              </p>
            </div>
            <label className="inline-flex cursor-pointer items-center gap-2 text-[12.5px] font-semibold text-[#334155]">
              <input
                type="checkbox"
                checked={wholesaleOn}
                onChange={(e) => setWholesaleOn(e.target.checked)}
                className="h-4 w-4 rounded accent-[#007AFF]"
              />
              {t("Aktifkan harga grosir", "Enable wholesale prices")}
            </label>
          </div>

          {wholesaleOn ? (
            <div className="space-y-2.5">
              <div className="hidden grid-cols-[1fr_1fr_1fr_auto] gap-3 px-1 text-[11.5px] font-semibold text-[#334155] sm:grid">
                <span>{t("Minimal beli (unit)", "Minimum quantity (units)")}</span>
                <span>{t("Maksimal beli (unit)", "Maximum quantity (units)")}</span>
                <span>{t("Harga per unit (Rp)", "Unit price (Rp)")}</span>
                <span className="w-8" />
              </div>
              {tiers.map((tier, idx) => {
                const price = digits(tier.price);
                const saving =
                  lowestSellingPrice > 0 && price > 0 && price < lowestSellingPrice
                    ? ((lowestSellingPrice - price) / lowestSellingPrice) * 100
                    : null;
                return (
                  <div
                    key={tier.id}
                    className="grid grid-cols-1 gap-2 rounded-xl border border-[#E2E8F0] bg-[#FAFBFD] p-3 sm:grid-cols-[1fr_1fr_1fr_auto] sm:items-center sm:gap-3 sm:border-0 sm:bg-transparent sm:p-0"
                  >
                    <label className="block">
                      <span className="mb-1 block text-[11.5px] font-semibold text-[#334155] sm:hidden">
                        {t("Minimal beli (unit)", "Minimum quantity (units)")}
                      </span>
                      <input
                        type="number"
                        min={2}
                        step={1}
                        value={tier.minQty}
                        onChange={(e) => updateTier(tier.id, { minQty: e.target.value })}
                        readOnly={idx > 0}
                        placeholder={idx > 0 ? t("Maks. sebelumnya + 1", "Previous max + 1") : String((idx + 1) * 10)}
                        title={idx > 0 ? t("Otomatis: maksimal beli tingkat sebelumnya + 1", "Automatic: the previous tier's maximum + 1") : undefined}
                        aria-label={t("Minimal beli tingkat {n}", "Minimum quantity of tier {n}", { n: idx + 1 })}
                        className={
                          idx > 0
                            ? "h-9 w-full cursor-not-allowed rounded-lg border border-[#E2E8F0] bg-[#F1F5F9] px-2.5 text-right font-mono text-[12.5px] text-[#475569] focus:outline-none"
                            : "h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-right font-mono text-[12.5px] focus:border-[#007AFF] focus:outline-none"
                        }
                      />
                    </label>
                    <label className="block">
                      <span className="mb-1 block text-[11.5px] font-semibold text-[#334155] sm:hidden">
                        {t("Maksimal beli (unit)", "Maximum quantity (units)")}
                      </span>
                      <input
                        type="number"
                        min={2}
                        step={1}
                        value={tier.maxQty}
                        onChange={(e) => updateTier(tier.id, { maxQty: e.target.value })}
                        placeholder={idx === tiers.length - 1 ? t("Tanpa batas", "No limit") : String((idx + 2) * 10 - 1)}
                        aria-label={t("Maksimal beli tingkat {n}", "Maximum quantity of tier {n}", { n: idx + 1 })}
                        className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-right font-mono text-[12.5px] focus:border-[#007AFF] focus:outline-none"
                      />
                    </label>
                    <label className="block">
                      <span className="mb-1 block text-[11.5px] font-semibold text-[#334155] sm:hidden">
                        {t("Harga per unit (Rp)", "Unit price (Rp)")}
                      </span>
                      <input
                        type="number"
                        min={0}
                        value={tier.price}
                        onChange={(e) => updateTier(tier.id, { price: e.target.value })}
                        placeholder={lowestSellingPrice > 0 ? String(Math.round(lowestSellingPrice * (1 - 0.05 * (idx + 1)))) : "150000"}
                        aria-label={t("Harga per unit tingkat {n}", "Unit price of tier {n}", { n: idx + 1 })}
                        className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-right font-mono text-[12.5px] focus:border-[#007AFF] focus:outline-none"
                      />
                      {saving !== null && (
                        <span className="mt-0.5 block text-right text-[11px] font-semibold text-[#065F46]">
                          {t("Hemat {pct}% dari harga jual", "{pct}% below the selling price", { pct: saving.toFixed(1) })}
                        </span>
                      )}
                    </label>
                    <button
                      type="button"
                      onClick={() => setTiers((prev) => (prev.length <= 1 ? [makeTier(0)] : chainTiers(prev.filter((x) => x.id !== tier.id))))}
                      aria-label={t("Hapus tingkat {n}", "Remove tier {n}", {
                        n: idx + 1,
                      })}
                      title={t("Hapus tingkat", "Remove tier")}
                      className="inline-flex h-9 w-8 items-center justify-center justify-self-end rounded-lg text-[#DC2626] hover:bg-[#FEF2F2]"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                );
              })}
              <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
                <button
                  type="button"
                  onClick={() =>
                    // The next tier starts right after the last one's maximum.
                    setTiers((prev) => chainTiers([...prev, makeTier(prev.length)]))
                  }
                  disabled={tiers.length >= MAX_WHOLESALE_TIERS}
                  className="inline-flex h-8 items-center gap-1 rounded-lg border border-[#BAE6FD] bg-[#F0F9FF] px-3 text-[12px] font-semibold text-[#0369A1] hover:bg-[#E0F2FE] disabled:opacity-50"
                >
                  <Plus className="h-3.5 w-3.5" />
                  {t("Tambah tingkat", "Add tier")}
                </button>
                <span className="text-[11px] text-[#64748B]">
                  {t(
                    "Maksimal {n} tingkat, tidak boleh tumpang tindih. Kosongkan maksimal tingkat terakhir untuk tanpa batas.",
                    "Up to {n} tiers, without overlaps. Leave the last tier's maximum empty for no limit.",
                    { n: MAX_WHOLESALE_TIERS },
                  )}
                </span>
              </div>
              {wholesaleProblem() && filledTiers.length > 0 && (
                <p role="status" className="rounded-lg bg-[#FFFBEB] px-3 py-2 text-[12px] font-semibold text-[#B45309]">
                  {wholesaleProblem()}
                </p>
              )}
            </div>
          ) : (
            <p className="text-[12.5px] text-[#64748B]">
              {t(
                "Harga grosir tidak aktif. Semua pembeli membayar harga jual variasi.",
                "Wholesale pricing is off. Every buyer pays the variant's selling price.",
              )}
            </p>
          )}
        </section>

        {/* Section 4: Pengaturan Stok & Gudang */}
        <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="mb-4 border-b border-[#F1F5F9] pb-3">
            <h2 className="text-[14.5px] font-bold text-[#0F172A]">{t("4. Pengaturan Stok & Gudang", "4. Stock & Warehouse Settings")}</h2>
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
              <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">{t("Gudang Default", "Default Warehouse")}</label>
              <select
                value={warehouse}
                onChange={(e) => setWarehouse(e.target.value)}
                disabled={warehouses.length === 0}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] focus:border-[#007AFF] focus:outline-none disabled:bg-[#F8FAFC]"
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
              {!warehousesQuery.isLoading && warehouses.length === 0 && (
                <Link href="/warehouses" className="mt-1 inline-block text-[11.5px] font-semibold text-[#007AFF] hover:underline">
                  {t("Tambah gudang di Warehouse Management", "Add a warehouse in Warehouse Management")}
                </Link>
              )}
            </div>
          </div>
        </section>

        {/* Section 5: Product status; a draft is not posted to any marketplace */}
        <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 className="text-[14.5px] font-bold text-[#0F172A]">{t("5. Status Produk", "5. Product Status")}</h2>
              <p className="text-[12px] text-[#64748B]">
                {productStatus === "DRAFT"
                  ? t(
                      "Draft hanya disimpan di PROViO dan tidak diposting ke marketplace. Foto & video belum diunggah; tambahkan saat produk diaktifkan.",
                      "A draft is kept in PROViO only and is not posted to any marketplace. Photos & videos are not uploaded yet; add them when the product goes live.",
                    )
                  : productStatus === "ACTIVE"
                    ? t(
                        "Produk diposting ke marketplace dan langsung bisa dibeli.",
                        "The product is posted to the marketplaces and can be bought right away.",
                      )
                    : t(
                        "Produk diposting ke marketplace tetapi belum ditampilkan untuk dibeli.",
                        "The product is posted to the marketplaces but not shown for sale yet.",
                      )}
              </p>
            </div>
            <div
              role="radiogroup"
              aria-label={t("Status Produk", "Product Status")}
              className="inline-flex rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] p-1"
            >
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

        {/* Section 6: Post to marketplace (mandatory unless the product is a draft) */}
        {productStatus !== "DRAFT" && (
          <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
            <div className="mb-3 border-b border-[#F1F5F9] pb-3">
              <h2 className="text-[14.5px] font-bold text-[#0F172A]">
                {t("6. Posting ke Marketplace", "6. Post to Marketplace")} <span className="text-[#DC2626]">*</span>
              </h2>
              <p className="text-[12px] text-[#64748B]">
                {t(
                  "Pilih minimal satu toko. Hanya toko Shopee dan TikTok Shop yang sudah terkoneksi yang bisa dipilih.",
                  "Pick at least one store. Only connected Shopee and TikTok Shop stores can be picked.",
                )}{" "}
                {activeStore
                  ? t("Menampilkan toko marketplace milik store {store}.", "Showing the marketplace stores of store {store}.", {
                      store: activeStore.storeName,
                    })
                  : t("Menampilkan toko marketplace dari semua store.", "Showing the marketplace stores of all stores.")}
              </p>
            </div>
            {accountsQuery.isLoading ? (
              <p className="text-[12.5px] text-[#64748B]">{t("Memuat toko marketplace…", "Loading marketplace stores…")}</p>
            ) : marketplaceAccounts.length === 0 ? (
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[#FDE68A] bg-[#FFFBEB] px-3.5 py-3 text-[12.5px] font-semibold text-[#92400E]">
                <span>{t("Belum ada toko Shopee atau TikTok Shop yang terhubung.", "No Shopee or TikTok Shop store is connected yet.")}</span>
                <Link href="/integrations" className="rounded-lg bg-[#B45309] px-3 py-1.5 text-[12px] font-semibold text-white hover:bg-[#92400E]">
                  {t("Hubungkan Marketplace", "Connect a Marketplace")}
                </Link>
              </div>
            ) : (
              <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                {marketplaceAccounts.map((a) => {
                  const connected = a.connection_status === "CONNECTED";
                  const on = targetAccounts.includes(a.id);
                  return (
                    <label
                      key={a.id}
                      className={
                        !connected
                          ? "flex cursor-not-allowed items-center gap-2.5 rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] px-3 py-2.5 opacity-70"
                          : on
                            ? "flex cursor-pointer items-center gap-2.5 rounded-xl border border-[#007AFF] bg-[#F0F7FF] px-3 py-2.5"
                            : "flex cursor-pointer items-center gap-2.5 rounded-xl border border-[#E2E8F0] bg-white px-3 py-2.5 hover:border-[#93C5FD]"
                      }
                    >
                      <input
                        type="checkbox"
                        checked={on}
                        disabled={!connected}
                        onChange={(e) => setTargetAccounts((prev) => (e.target.checked ? [...prev, a.id] : prev.filter((x) => x !== a.id)))}
                        className="h-4 w-4 rounded accent-[#007AFF]"
                      />
                      <ChannelBadge channel={a.channel_name || a.channel_code} className="h-6 w-6 shrink-0 rounded-md" />
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-[13px] font-semibold text-[#0F172A]">{a.shop_name || a.channel_name}</span>
                        <span className="block truncate text-[11px] text-[#64748B]">
                          {a.channel_name}
                          {a.seller_store_name ? ` · ${a.seller_store_name}` : ""}
                        </span>
                      </span>
                      {!connected && (
                        <span className="shrink-0 rounded-full bg-[#FEF3C7] px-2 py-0.5 text-[10.5px] font-bold text-[#92400E]">
                          {t("Belum terkoneksi", "Not connected")}
                        </span>
                      )}
                    </label>
                  );
                })}
              </div>
            )}
            {selectedChannels.length > 0 && (
              <div className="mt-4 space-y-2">
                <p className="text-[12px] font-semibold text-[#334155]">
                  {t(
                    "Kategori marketplace dipilih otomatis dari mapping kategori PROViO dan bisa diubah.",
                    "Marketplace categories are preselected from the PROViO category mapping and can be changed.",
                  )}
                </p>
                <div className="grid grid-cols-1 gap-2 md:grid-cols-2">
                  {selectedChannels.map((ch) => (
                    <MarketplaceCategoryPicker
                      key={ch}
                      channel={ch}
                      value={marketCats.choices[ch]}
                      suggestion={marketCats.suggestions.find((x) => x.channel_code === ch)}
                      catalogCount={marketCats.counts[ch] ?? 0}
                      provioCategoryName={[activeCategory?.name, activeSubcategory?.name].filter(Boolean).join(" > ")}
                      onChange={(c) => marketCats.setChoice(ch, c)}
                    />
                  ))}
                </div>
              </div>
            )}
            <ProfitEstimatePanel
              channels={selectedChannels}
              model={profitModel}
              variants={variants.map((v, idx) => ({
                label: v.variation.trim() || (variants.length === 1 ? "Default" : t("Varian {n}", "Variant {n}", { n: idx + 1 })),
                price: digits(v.sellingPrice),
                hpp: digits(v.costPrice),
              }))}
            />
            {marketplaceAccounts.length > 0 && connectedAccounts.length === 0 && (
              <p className="mt-2 text-[12px] font-semibold text-[#B45309]">
                {t("Semua toko marketplace belum terkoneksi.", "None of the marketplace stores is connected.")}{" "}
                <Link href="/integrations" className="underline">
                  {t("Sambungkan di Integrasi Marketplace", "Connect them in Marketplace Integration")}
                </Link>
              </p>
            )}
          </section>
        )}

        {uploadStatus && (
          <p role="status" className="rounded-xl border border-[#BAE6FD] bg-[#F0F9FF] px-4 py-2.5 text-[12.5px] font-semibold text-[#0369A1]">
            {uploadStatus}
          </p>
        )}

        {/* Footer Actions */}
        <div className="flex flex-wrap items-center justify-end gap-2.5">
          <Link
            href="/products"
            className="inline-flex h-10 items-center justify-center rounded-xl border border-[#CBD5E1] bg-white px-4 text-[13px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
          >
            {t("Batal", "Cancel")}
          </Link>
          <button
            type="button"
            disabled={createMutation.isPending || !!uploadStatus}
            onClick={() => void submit(true)}
            className="inline-flex h-10 items-center justify-center rounded-xl border border-[#BAE6FD] bg-[#F0F9FF] px-4 text-[13px] font-semibold text-[#0369A1] hover:bg-[#E0F2FE] disabled:opacity-50"
          >
            {t("Simpan & Tambah Lagi", "Save & Add Another")}
          </button>
          <button
            type="submit"
            disabled={createMutation.isPending || !!uploadStatus}
            className="inline-flex h-10 items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-5 text-[13px] font-semibold text-white shadow-2xs hover:bg-[#0062CC] disabled:opacity-50"
          >
            <PackagePlus className="h-4 w-4" />
            <span>{createMutation.isPending || uploadStatus ? t("Menyimpan…", "Saving…") : t("Simpan Master SKU", "Save Master SKU")}</span>
          </button>
        </div>
      </form>
    </div>
  );
}
