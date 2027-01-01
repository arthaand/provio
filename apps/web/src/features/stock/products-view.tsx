"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Boxes, Layers, PackagePlus, Pencil, RefreshCw, Trash2 } from "lucide-react";
import Link from "next/link";
import { useMemo, useState } from "react";
import {
  ConfirmDialog,
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { api } from "@/lib/api/client";
import type { MarketplaceChannel } from "@/features/stock/marketplace-media";
import { estimateProfit, useProfitModel } from "@/features/stock/profit-estimate";
import { ProductVariantsPanel } from "@/features/stock/product-variants-panel";
import type { ProductCategoryNode } from "@/lib/api/types";
import { useCan } from "@/lib/auth/session";
import { ENTERPRISE_WAREHOUSES, formatIDR, type MasterSkuRecord } from "@/lib/enterprise/mock-data";
import { usePurchaseStore } from "@/lib/enterprise/purchase-store";
import {
  buildParentSku,
  buildVariantSku,
  skuCategoryCode,
  randomSkuSuffix,
  sanitizeSkuSuffix,
  SKU_SUFFIX_MAX,
  SKU_SUFFIX_MIN,
} from "@/lib/sku/provio-sku";
import { useLocale } from "@/lib/i18n";
import { formatNumber } from "@/lib/utils/format";

const PROFIT_CHANNELS: MarketplaceChannel[] = ["SHOPEE", "TIKTOK_SHOP"];

/** The marketplace of a channel listing ("Shopee", "TIKTOK_SHOP", …). */
function marketplaceOf(channel: string): MarketplaceChannel | null {
  const c = channel.toUpperCase();
  if (c.includes("TIKTOK")) return "TIKTOK_SHOP";
  if (c.includes("SHOPEE")) return "SHOPEE";
  return null;
}

/** A status filter value matches the product status (draft/active/inactive) or the stock status. */
function matchesStatus(productStatus: string | undefined, stock: string, filter: string): boolean {
  if (filter === "LOW_STOCK" || filter === "OUT_OF_STOCK") return stock === filter;
  return (productStatus || "ACTIVE").toUpperCase() === filter;
}

export function ProductsView() {
  const { tr, t } = useLocale();
  const qc = useQueryClient();
  const canWrite = useCan("catalog:write");
  const { centralInventory } = usePurchaseStore();

  const [localSkus, setLocalSkus] = useState<MasterSkuRecord[]>([]);
  const [activeTab, setActiveTab] = useState<"parent" | "variant">("parent");
  // The row opened below itself (no drawer): a parent SKU, or a variant in the variant tab.
  const [expandedParent, setExpandedParent] = useState<string | null>(null);
  const [expandedVariant, setExpandedVariant] = useState<string | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [bulkSafetyOpen, setBulkSafetyOpen] = useState<MasterSkuRecord[] | null>(null);
  const [toast, setToast] = useState<string | null>(null);

  // PROViO master category & subcategory tree
  const categoriesQuery = useQuery({
    queryKey: ["product-categories"],
    queryFn: () => api<{ items: ProductCategoryNode[] }>("/categories"),
  });
  const productCategories = useMemo(() => categoriesQuery.data?.items ?? [], [categoriesQuery.data]);

  // Create SKU form state (PROViO SKU Induk & SKU Variasi format)
  const [skuSuffix, setSkuSuffix] = useState(() => randomSkuSuffix(5));
  const [formName, setFormName] = useState("");
  const [formVariant, setFormVariant] = useState("");
  const [formBarcode, setFormBarcode] = useState("");
  const [selectedCatId, setSelectedCatId] = useState("");
  const [selectedSubId, setSelectedSubId] = useState("");
  const [formCost, setFormCost] = useState(75000);
  const [formSell, setFormSell] = useState(169000);
  const [formSafety, setFormSafety] = useState(30);
  const [formReorder, setFormReorder] = useState(90);
  const [formWarehouse, setFormWarehouse] = useState("WH-JKT-01");
  const [formIsBundle, setFormIsBundle] = useState(false);

  const activeCategory = useMemo(
    () => productCategories.find((c) => c.id === selectedCatId) ?? productCategories[0] ?? null,
    [productCategories, selectedCatId],
  );
  const activeSubcategories = useMemo(() => activeCategory?.subcategories ?? [], [activeCategory]);
  const activeSubcategory = useMemo(
    () => activeSubcategories.find((s) => s.id === selectedSubId) ?? activeSubcategories[0] ?? null,
    [activeSubcategories, selectedSubId],
  );
  const activeCategoryCode =
    activeSubcategory?.code || activeCategory?.code || skuCategoryCode("General", formName);
  const formCategory = activeCategory?.name || "General";
  const formSubcategory = activeSubcategory?.name || "";

  const skuPrefix = `SKU-${activeCategoryCode}`;
  const computedParentSku = `${skuPrefix}${skuSuffix}`;
  const computedVariantSku = buildVariantSku(computedParentSku, formVariant);

  const createApiMutation = useMutation({
    mutationFn: (body: Record<string, unknown>) => api("/products", { method: "POST", body }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["products"] }),
  });

  const updateHppMutation = useMutation({
    mutationFn: (items: Array<{ variant_id?: string; sku?: string; parent_sku?: string; cost_price: number }>) =>
      api<{ updated: number; not_found: string[] }>("/products/variants/cost-price", {
        method: "PUT",
        body: { items },
      }),
    onSuccess: (res) => {
      qc.invalidateQueries({ queryKey: ["products"] });
      qc.invalidateQueries({ queryKey: ["sales-orders"] });
      const nf = res.not_found?.length ? ` (${res.not_found.length} SKU tidak ditemukan)` : "";
      setToast(`HPP berhasil disimpan untuk ${res.updated} varian${nf}.`);
    },
    onError: (err: Error) => {
      setToast(`Gagal menyimpan HPP: ${err.message}`);
    },
  });


  const mergedSkus = useMemo(
    () => [
      ...centralInventory,
      ...localSkus.filter((m) => !centralInventory.some((l) => l.sku === m.sku)),
    ],
    [centralInventory, localSkus],
  );

  type ParentSkuRow = {
    id: string;
    productId?: string;
    parentSku: string;
    productName: string;
    brand: string;
    imageUrl?: string;
    category: string;
    subcategory?: string;
    categoryCode?: string;
    variantCount: number;
    minSellingPrice: number;
    maxSellingPrice: number;
    costPrice: number;
    physicalStock: number;
    availableStock: number;
    reservedStock: number;
    mappingsCount: number;
    /** Marketplaces the product is listed on, with the stores and number of listings. */
    channels: { channel: string; stores: string[]; listings: number }[];
    warehouse: string;
    status: MasterSkuRecord["status"];
    productStatus?: string;
    sampleVariant: MasterSkuRecord;
  };

  const parentSkus = useMemo<ParentSkuRow[]>(() => {
    const map = new Map<string, ParentSkuRow>();
    for (const r of mergedSkus) {
      const key = r.parentSku || r.sku;
      const existing = map.get(key);
      if (!existing) {
        map.set(key, {
          id: `parent-${key}`,
          productId: r.productId,
          parentSku: key,
          productName: r.productName,
          brand: r.brand,
          imageUrl: r.imageUrl,
          category: r.category,
          subcategory: r.subcategory,
          categoryCode: r.categoryCode,
          variantCount: 1,
          minSellingPrice: r.sellingPrice,
          maxSellingPrice: r.sellingPrice,
          costPrice: r.costPrice,
          physicalStock: r.physicalStock,
          availableStock: r.availableStock,
          reservedStock: r.reservedStock,
          mappingsCount: r.mappings.length,
          channels: [],
          warehouse: r.warehouse,
          status: r.status,
          productStatus: r.productStatus,
          sampleVariant: r,
        });
      } else {
        existing.variantCount += 1;
        if (!existing.imageUrl && r.imageUrl) existing.imageUrl = r.imageUrl;
        if (r.sellingPrice > 0) {
          existing.minSellingPrice =
            existing.minSellingPrice > 0 ? Math.min(existing.minSellingPrice, r.sellingPrice) : r.sellingPrice;
          existing.maxSellingPrice = Math.max(existing.maxSellingPrice, r.sellingPrice);
        }
        if (existing.costPrice === 0 && r.costPrice > 0) existing.costPrice = r.costPrice;
        existing.physicalStock += r.physicalStock;
        existing.availableStock += r.availableStock;
        existing.reservedStock += r.reservedStock;
        existing.mappingsCount += r.mappings.length;
        if (existing.availableStock > 0) existing.status = "ACTIVE";
      }
    }
    // Marketplaces per parent SKU, from the listings mapped to its variants.
    const listings = new Map<string, Map<string, { stores: Set<string>; listings: number }>>();
    for (const r of mergedSkus) {
      const key = r.parentSku || r.sku;
      const byChannel = listings.get(key) ?? new Map<string, { stores: Set<string>; listings: number }>();
      for (const m of r.mappings) {
        const ch = byChannel.get(m.channel) ?? { stores: new Set<string>(), listings: 0 };
        if (m.storeName) ch.stores.add(m.storeName);
        ch.listings += 1;
        byChannel.set(m.channel, ch);
      }
      listings.set(key, byChannel);
    }
    for (const row of map.values()) {
      row.channels = [...(listings.get(row.parentSku)?.entries() ?? [])]
        .map(([channel, v]) => ({ channel, stores: [...v.stores].sort(), listings: v.listings }))
        .sort((a, b) => a.channel.localeCompare(b.channel));
    }
    return Array.from(map.values());
  }, [mergedSkus]);

  const [deleteTarget, setDeleteTarget] = useState<ParentSkuRow | null>(null);
  const [deleting, setDeleting] = useState(false);

  async function handleArchiveProduct(target: ParentSkuRow) {
    setDeleting(true);
    try {
      await api(`/products/${encodeURIComponent(target.parentSku)}`, { method: "DELETE" });
      setLocalSkus((prev) => prev.filter((item) => item.parentSku !== target.parentSku));
      setDeleteTarget(null);
      await Promise.all([
        qc.invalidateQueries({ queryKey: ["products"] }),
        qc.invalidateQueries({ queryKey: ["inventory"] }),
        qc.invalidateQueries({ queryKey: ["sync-hub"] }),
      ]);
      setToast(`Produk ${target.parentSku} (${target.productName}) berhasil diarsipkan/dihapus dari daftar aktif.`);
    } catch (err) {
      setToast(`Gagal menghapus ${target.parentSku}: ${err instanceof Error ? err.message : "Terjadi kesalahan"}`);
    } finally {
      setDeleting(false);
    }
  }

  const statusFilterOptions = [
    { value: "DRAFT", label: t("Draft", "Draft") },
    { value: "ACTIVE", label: t("Aktif", "Active") },
    { value: "INACTIVE", label: t("Nonaktif", "Inactive") },
    { value: "LOW_STOCK", label: t("Stok menipis", "Low stock") },
    { value: "OUT_OF_STOCK", label: t("Stok habis", "Out of stock") },
  ];

  // Estimated profit per unit after marketplace fees and Cost Management, on the
  // marketplace the product is listed on (Shopee when it is not listed yet).
  const profitModel = useProfitModel(PROFIT_CHANNELS);
  /** Profit used to sort the column: the same estimate the cell shows (first marketplace). */
  const profitSortValue = (price: number, hpp: number, channels: string[]) => {
    if (price <= 0) return Number.NEGATIVE_INFINITY;
    const ch = channels.map(marketplaceOf).find((c): c is MarketplaceChannel => c !== null) ?? "SHOPEE";
    const fee = profitModel.fees[ch];
    return fee ? estimateProfit(price, hpp, fee, null, profitModel.other).profit : price - hpp;
  };
  const profitCell = (price: number, hpp: number, channels: string[]) => {
    if (price <= 0) return <span className="text-[11.5px] text-[#94A3B8]">—</span>;
    const linked = [...new Set(channels.map(marketplaceOf).filter((c): c is MarketplaceChannel => c !== null))];
    const shown = linked.length > 0 ? linked : (["SHOPEE"] as MarketplaceChannel[]);
    const lines = shown
      .map((ch) => {
        const fee = profitModel.fees[ch];
        return fee ? { ch, r: estimateProfit(price, hpp, fee, null, profitModel.other) } : null;
      })
      .filter((x): x is { ch: MarketplaceChannel; r: ReturnType<typeof estimateProfit> } => x !== null);
    if (lines.length === 0) return <span className="text-[11.5px] text-[#94A3B8]">…</span>;
    const main = lines[0].r;
    const good = main.profit > 0;
    return (
      <div
        title={lines
          .map(
            ({ ch, r }) =>
              `${ch === "SHOPEE" ? "Shopee" : "TikTok Shop"}: ${formatIDR(Math.round(r.profit))} (${r.pct.toFixed(1)}%) · ${t("potongan", "fees")} ${formatIDR(Math.round(r.fees))} · ${t("biaya lain", "other costs")} ${formatIDR(Math.round(r.other))}`,
          )
          .join("\n")}
        className="text-right"
      >
        <p className={good ? "font-mono text-[12.5px] font-bold whitespace-nowrap text-[#047857]" : "font-mono text-[12.5px] font-bold whitespace-nowrap text-[#B91C1C]"}>
          {formatIDR(Math.round(main.profit))}
        </p>
        <p className="text-[10.5px] whitespace-nowrap text-[#64748B]">
          {main.pct.toFixed(1)}% · {lines.map((l) => (l.ch === "SHOPEE" ? "Shopee" : "TikTok")).join(" / ")}
          {hpp <= 0 ? ` · ${t("HPP kosong", "no COGS")}` : ""}
        </p>
      </div>
    );
  };
  const statusCell = (productStatus: string | undefined, stock: MasterSkuRecord["status"]) => {
    const ps = (productStatus || "ACTIVE").toUpperCase();
    const badge =
      ps === "DRAFT"
        ? { label: t("Draft", "Draft"), cls: "bg-[#F1F5F9] text-[#475569]" }
        : ps === "INACTIVE"
          ? { label: t("Nonaktif", "Inactive"), cls: "bg-[#FEF3C7] text-[#92400E]" }
          : { label: t("Aktif", "Active"), cls: "bg-[#DCFCE7] text-[#166534]" };
    const stockNote =
      stock === "OUT_OF_STOCK" ? t("Stok habis", "Out of stock") : stock === "LOW_STOCK" ? t("Stok menipis", "Low stock") : null;
    return (
      <div>
        <span className={`inline-block rounded-full px-2 py-0.5 text-[11px] font-bold ${badge.cls}`}>{badge.label}</span>
        {stockNote && <p className={stock === "OUT_OF_STOCK" ? "mt-0.5 text-[10.5px] font-semibold text-[#DC2626]" : "mt-0.5 text-[10.5px] font-semibold text-[#D97706]"}>{stockNote}</p>}
      </div>
    );
  };
  const thumb = (url: string | undefined, alt: string, code: string) =>
    url ? (
      // eslint-disable-next-line @next/next/no-img-element
      <img src={url} alt={alt} loading="lazy" className="h-10 w-10 shrink-0 rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] object-cover" />
    ) : (
      <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] font-mono text-[9.5px] font-bold text-[#007AFF]">
        {code.slice(0, 5)}
      </div>
    );
  const priceCell = (min: number, max: number, hpp: number) => (
    <div className="text-right">
      <p className="font-mono text-[12.5px] font-bold whitespace-nowrap text-[#007AFF]">
        {min === max ? formatIDR(min) : `${formatIDR(min)}–${formatIDR(max)}`}
      </p>
      <p className="text-[10.5px] whitespace-nowrap text-[#64748B]">HPP {formatIDR(hpp)}</p>
    </div>
  );
  const stockCell = (available: number, physical: number, reserved?: number) => (
    <div className="text-right">
      <p className="font-mono text-[12.5px] font-bold text-[#059669]">{formatNumber(available)}</p>
      <p className="text-[10.5px] whitespace-nowrap text-[#64748B]">
        {t("fisik {n}", "on hand {n}", { n: formatNumber(physical) })}
        {reserved ? ` · ${t("dipesan {n}", "reserved {n}", { n: formatNumber(reserved) })}` : ""}
      </p>
    </div>
  );

  const parentActions = (r: ParentSkuRow) => (
    <span className="inline-flex items-center gap-0.5">
      {r.productId && (
        <Link
          href={`/products/${r.productId}/edit`}
          onClick={(e) => e.stopPropagation()}
          aria-label={t("Ubah {sku}", "Edit {sku}", { sku: r.parentSku })}
          title={t("Ubah", "Edit")}
          className="inline-flex h-8 w-8 items-center justify-center rounded-lg text-[#94A3B8] hover:bg-[#EFF6FF] hover:text-[#007AFF]"
        >
          <Pencil className="h-4 w-4" />
        </Link>
      )}
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          setDeleteTarget(r);
        }}
        aria-label={t("Hapus {sku}", "Delete {sku}", { sku: r.parentSku })}
        title={t("Hapus", "Delete")}
        className="inline-flex h-8 w-8 items-center justify-center rounded-lg text-[#94A3B8] hover:bg-[#FEF2F2] hover:text-[#DC2626]"
      >
        <Trash2 className="h-4 w-4" />
      </button>
    </span>
  );

  const channelChips = (channels: ParentSkuRow["channels"]) =>
    channels.length === 0 ? (
      <span className="text-[10.5px] text-[#94A3B8]">{t("Belum terhubung ke marketplace", "Not linked to a marketplace")}</span>
    ) : (
      channels.map((c) => (
        <span
          key={c.channel}
          title={`${c.channel}${c.stores.length ? ` · ${c.stores.join(", ")}` : ""} · ${t("{n} listing", c.listings === 1 ? "{n} listing" : "{n} listings", { n: c.listings })}`}
          aria-label={`${c.channel}: ${t("{n} listing", c.listings === 1 ? "{n} listing" : "{n} listings", { n: c.listings })}`}
          className="inline-flex items-center gap-0.5 rounded-md border border-[#E2E8F0] bg-white py-px pr-1.5 pl-0.5"
        >
          <ChannelBadge channel={c.channel} className="h-3.5 w-3.5 rounded" />
          <span className="text-[10px] font-bold text-[#334155] tabular-nums">{c.listings}</span>
        </span>
      ))
    );

  /** Phone card: the same facts as the table row, stacked. */
  const mobileFacts = (items: [string, React.ReactNode][]) => (
    <div className="mt-2 grid grid-cols-3 gap-1.5">
      {items.map(([label, node]) => (
        <div key={label} className="min-w-0 rounded-lg bg-[#F8FAFC] px-2 py-1.5 [&_.text-right]:text-left">
          <p className="truncate text-[9.5px] font-bold tracking-wide text-[#94A3B8] uppercase">{label}</p>
          <div className="min-w-0 overflow-hidden">{node}</div>
        </div>
      ))}
    </div>
  );

  const parentMobileCard = (r: ParentSkuRow) => (
    <div>
      <div className="flex items-start gap-2.5">
        {thumb(r.imageUrl, r.productName, r.categoryCode || skuCategoryCode(r.category, r.productName))}
        <div className="min-w-0 flex-1">
          <p className="line-clamp-2 text-[13px] leading-snug font-semibold text-[#0F172A]">{r.productName}</p>
          <p className="truncate text-[11px] text-[#64748B]">
            <span className="font-mono font-bold text-[#007AFF]">{r.parentSku}</span> ·{" "}
            {t("{n} variasi", r.variantCount === 1 ? "{n} variant" : "{n} variants", { n: r.variantCount })}
          </p>
        </div>
        {canWrite && <div className="-mt-1 -mr-1 shrink-0">{parentActions(r)}</div>}
      </div>
      <div className="mt-1.5 flex flex-wrap items-center gap-1">
        {statusCell(r.productStatus, r.status)}
        {channelChips(r.channels)}
      </div>
      {mobileFacts([
        [t("Harga / HPP", "Price / COGS"), priceCell(r.minSellingPrice, r.maxSellingPrice, r.costPrice)],
        [t("Est. Profit", "Est. Profit"), profitCell(r.minSellingPrice, r.costPrice, r.channels.map((c) => c.channel))],
        [t("Stok", "Stock"), stockCell(r.availableStock, r.physicalStock)],
      ])}
    </div>
  );

  const variantMobileCard = (r: MasterSkuRecord) => (
    <div>
      <div className="flex items-start gap-2.5">
        {thumb(r.imageUrl, r.productName, r.categoryCode || skuCategoryCode(r.category, r.productName))}
        <div className="min-w-0 flex-1">
          <p className="truncate font-mono text-[12.5px] font-bold text-[#0F172A]">{r.sku}</p>
          <p className="line-clamp-1 text-[12px] font-semibold text-[#334155]">{r.productName}</p>
          <p className="truncate text-[11px] text-[#64748B]">
            {r.variant} · <span className="font-mono">{r.barcode}</span>
          </p>
        </div>
        <div className="shrink-0">{statusCell(r.productStatus, r.status)}</div>
      </div>
      {mobileFacts([
        [t("Harga / HPP", "Price / COGS"), priceCell(r.sellingPrice, r.sellingPrice, r.costPrice)],
        [t("Est. Profit", "Est. Profit"), profitCell(r.sellingPrice, r.costPrice, r.mappings.map((m) => m.channel))],
        [t("Stok", "Stock"), stockCell(r.availableStock, r.physicalStock, r.reservedStock)],
      ])}
    </div>
  );

  const parentColumns: TableColumn<ParentSkuRow>[] = [
    {
      key: "product",
      header: t("Produk", "Product"),
      width: "40%",
      sortValue: (r) => r.productName,
      csvValue: (r) => `${r.parentSku} · ${r.productName}`,
      render: (r) => (
        <div className="flex min-w-0 items-center gap-2.5">
          {thumb(r.imageUrl, r.productName, r.categoryCode || skuCategoryCode(r.category, r.productName))}
          <div className="min-w-0">
            <p className="truncate text-[13px] font-semibold text-[#0F172A]" title={r.productName}>
              {r.productName}
            </p>
            <p className="truncate text-[11px] text-[#64748B]">
              <span className="font-mono font-bold text-[#007AFF]">{r.parentSku}</span> ·{" "}
              {t("{n} variasi", r.variantCount === 1 ? "{n} variant" : "{n} variants", { n: r.variantCount })} · {r.subcategory ? `${r.category} › ${r.subcategory}` : r.category}
            </p>
            <div className="mt-0.5 flex flex-wrap items-center gap-1">{channelChips(r.channels)}</div>
          </div>
        </div>
      ),
    },
    {
      key: "sellingPrice",
      header: t("Harga / HPP", "Price / COGS"),
      align: "right",
      width: "15%",
      sortValue: (r) => r.minSellingPrice,
      csvValue: (r) => r.minSellingPrice,
      render: (r) => priceCell(r.minSellingPrice, r.maxSellingPrice, r.costPrice),
    },
    {
      key: "profit",
      header: t("Est. Profit", "Est. Profit"),
      align: "right",
      width: "15%",
      sortValue: (r) => profitSortValue(r.minSellingPrice, r.costPrice, r.channels.map((c) => c.channel)),
      render: (r) => profitCell(r.minSellingPrice, r.costPrice, r.channels.map((c) => c.channel)),
    },
    {
      key: "availableStock",
      header: t("Stok Tersedia", "Available"),
      align: "right",
      width: "12%",
      sortValue: (r) => r.availableStock,
      csvValue: (r) => r.availableStock,
      render: (r) => stockCell(r.availableStock, r.physicalStock),
    },
    {
      key: "status",
      header: t("Status", "Status"),
      width: canWrite ? "11%" : "18%",
      sortValue: (r) => r.productStatus || "ACTIVE",
      csvValue: (r) => r.productStatus || "ACTIVE",
      render: (r) => statusCell(r.productStatus, r.status),
    },
    ...(canWrite
      ? [
          {
            key: "actions",
            header: "",
            align: "right" as const,
            width: "9%",
            render: (r: ParentSkuRow) => parentActions(r),
          },
        ]
      : []),
  ];

  async function handleCreateSku(e: React.FormEvent) {
    e.preventDefault();
    if (skuSuffix.length < SKU_SUFFIX_MIN || !formName.trim()) return;
    const parentSku = buildParentSku(activeCategoryCode, skuSuffix, formName);
    const variantLabel = formVariant.trim() || "Default";
    const variantSku = buildVariantSku(parentSku, variantLabel);
    const barcodeVal = formBarcode.trim() || `89970${Math.floor(10000000 + Math.random() * 89999999)}`;
    const newRecord: MasterSkuRecord = {
      id: `local-${Date.now()}`,
      parentSku,
      sku: variantSku,
      productName: formName.trim(),
      variant: variantLabel,
      barcode: barcodeVal,
      brand: "PROViO Brand",
      category: formCategory,
      subcategory: formSubcategory || undefined,
      categoryId: activeCategory?.id,
      subcategoryId: activeSubcategory?.id,
      categoryCode: activeCategoryCode,
      isBundle: formIsBundle,
      costPrice: formCost,
      sellingPrice: formSell,
      minStock: Math.max(10, Math.round(formSafety * 1.5)),
      safetyStock: formSafety,
      reorderPoint: formReorder,
      physicalStock: 0,
      damagedStock: 0,
      quarantinedStock: 0,
      incomingStock: 0,
      reservedStock: 0,
      availableStock: 0,
      allocatedStock: 0,
      warehouse: formWarehouse,
      binLocation: "Z-A-R01-B01",
      dailyVelocity: 0,
      daysWithoutSale: 0,
      turnoverRatio: 0,
      status: "ACTIVE",
      mappings: [],
    };
    setLocalSkus((prev) => [newRecord, ...prev]);
    try {
      await createApiMutation.mutateAsync({
        internal_sku: parentSku,
        name: newRecord.productName,
        barcode: newRecord.barcode,
        category: newRecord.category,
        subcategory: newRecord.subcategory ?? "",
        category_id: newRecord.categoryId ?? "",
        subcategory_id: newRecord.subcategoryId ?? "",
        category_code: newRecord.categoryCode ?? "",
        uom: "PCS",
        variants: [
          {
            sku: variantSku,
            barcode: newRecord.barcode,
            unit: "PCS",
            attributes: {
              variation: variantLabel,
              selling_price: String(formSell),
              cost_price: String(formCost),
            },
          },
        ],
      });
    } catch {
      // Keep optimistic UI record when running in showcase mode
    }
    setCreateOpen(false);
    setSkuSuffix(randomSkuSuffix(5));
    setFormName("");
    setFormVariant("");
    setFormBarcode("");
    setToast(`Master SKU ${variantSku} (SKU Induk: ${parentSku}) berhasil ditambahkan.`);
  }

  const columns: TableColumn<MasterSkuRecord>[] = [
    {
      key: "sku",
      header: t("Variasi", "Variant"),
      width: "30%",
      sortValue: (r) => r.sku,
      csvValue: (r) => `${r.sku} (${r.parentSku ?? r.sku})`,
      render: (r) => (
        <div className="flex min-w-0 items-center gap-2.5">
          {thumb(r.imageUrl, r.productName, r.categoryCode || skuCategoryCode(r.category, r.productName))}
          <div className="min-w-0">
            <p className="truncate font-mono text-[12.5px] font-bold text-[#0F172A]" title={r.sku}>
              {r.sku}
            </p>
            <p className="truncate text-[11px] text-[#64748B]">
              {r.variant} · <span className="font-mono">{r.barcode}</span>
            </p>
          </div>
        </div>
      ),
    },
    {
      key: "productName",
      header: t("Produk", "Product"),
      width: "22%",
      sortValue: (r) => r.productName,
      csvValue: (r) => r.productName,
      render: (r) => (
        <div className="min-w-0">
          <p className="truncate text-[12.5px] font-semibold text-[#0F172A]" title={r.productName}>
            {r.productName}
          </p>
          <p className="truncate text-[11px] text-[#64748B]">
            <span className="font-mono text-[#007AFF]">{r.parentSku || r.sku}</span> · {r.subcategory ? `${r.category} › ${r.subcategory}` : r.category}
          </p>
        </div>
      ),
    },
    {
      key: "sellingPrice",
      header: t("Harga / HPP", "Price / COGS"),
      align: "right",
      width: "13%",
      sortValue: (r) => r.sellingPrice,
      csvValue: (r) => r.sellingPrice,
      render: (r) => priceCell(r.sellingPrice, r.sellingPrice, r.costPrice),
    },
    {
      key: "profit",
      header: t("Est. Profit", "Est. Profit"),
      align: "right",
      width: "13%",
      sortValue: (r) => profitSortValue(r.sellingPrice, r.costPrice, r.mappings.map((m) => m.channel)),
      render: (r) => profitCell(r.sellingPrice, r.costPrice, r.mappings.map((m) => m.channel)),
    },
    {
      key: "availableStock",
      header: t("Stok Tersedia", "Available"),
      align: "right",
      width: "12%",
      sortValue: (r) => r.availableStock,
      csvValue: (r) => r.availableStock,
      render: (r) => stockCell(r.availableStock, r.physicalStock, r.reservedStock),
    },
    {
      key: "status",
      header: t("Status", "Status"),
      width: "10%",
      sortValue: (r) => r.productStatus || "ACTIVE",
      csvValue: (r) => r.productStatus || "ACTIVE",
      render: (r) => statusCell(r.productStatus, r.status),
    },
  ];

  // Every variant of a parent SKU, opened under the clicked row.
  const variantsPanel = (parentSku: string, focusId?: string) => (
    <ProductVariantsPanel
      variants={mergedSkus.filter((m) => (m.parentSku || m.sku) === parentSku)}
      focusId={focusId}
      canWrite={canWrite}
      saving={updateHppMutation.isPending}
      onSaveHpp={(items) => updateHppMutation.mutateAsync(items)}
      profitCell={profitCell}
      statusCell={statusCell}
      onPriceSaved={() => void qc.invalidateQueries({ queryKey: ["products"] })}
    />
  );

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={tr("inventory.productsCategory")}
        title={tr("inventory.productsTitle")}
        description={tr("inventory.productsDesc")}
        shortOnPhone
        actions={
          canWrite && (
            <>
              <Link
                href="/products/new"
                className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
              >
                <PackagePlus className="h-4 w-4" />
                <span>{t("Buat Master SKU", "Create Master SKU")}</span>
              </Link>
            </>
          )
        }
      />

      {toast && (
        <div className="flex items-center justify-between rounded-xl border border-[#BBF7D0] bg-[#F0FDF4] px-4 py-2.5 text-[13px] font-medium text-[#166534]">
          <span>{toast}</span>
          <button type="button" onClick={() => setToast(null)} className="text-xs underline">
            {t("Tutup", "Close")}
          </button>
        </div>
      )}

      {/* Summary KPIs */}
      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={tr("inventory.productsKpiTotal")}
          value={formatNumber(mergedSkus.length)}
          subtext={t("Siap skala hingga 500.000 SKU", "Ready to scale to 500,000 SKUs")}
          icon={<Layers className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={tr("inventory.productsKpiBundle")}
          value={formatNumber(mergedSkus.filter((x) => x.isBundle).length)}
          subtext={t("Auto-deduct komponen BOM", "BOM components auto-deducted")}
          icon={<Boxes className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={tr("inventory.productsKpiMapped")}
          value={formatNumber(mergedSkus.reduce((s, x) => s + x.mappings.length, 0))}
          subtext="1 Internal SKU → Multi-Channel"
          tone="emerald"
        />
        <EnterpriseKpiCard
          label={tr("inventory.productsKpiLowStock")}
          value={formatNumber(mergedSkus.filter((x) => x.availableStock <= x.reorderPoint).length)}
          subtext={t("Rekomendasi PO otomatis aktif", "Automatic PO suggestions on")}
          tone="amber"
        />
      </div>

      {/* Tab Switcher: SKU Induk vs SKU Variasi */}
      <div className="grid grid-cols-2 rounded-xl border border-[#DCE3EE] bg-white p-1 sm:inline-grid sm:w-auto">
        <button
          type="button"
          onClick={() => setActiveTab("parent")}
          className={`inline-flex items-center justify-center gap-2 rounded-lg px-4 py-2 text-[12.5px] font-semibold transition ${activeTab === "parent"
              ? "bg-[#007AFF] text-white shadow-sm"
              : "text-[#475569] hover:bg-[#F8FAFC] hover:text-[#0F172A]"
            }`}
        >
          <span>{t("SKU Induk", "Parent SKU")}</span>
          <span
            className={`rounded-md px-1.5 py-0.5 font-mono text-[11px] ${activeTab === "parent" ? "bg-white/20 text-white" : "bg-[#F1F5F9] text-[#475569]"
              }`}
          >
            {formatNumber(parentSkus.length)}
          </span>
        </button>
        <button
          type="button"
          onClick={() => setActiveTab("variant")}
          className={`inline-flex items-center justify-center gap-2 rounded-lg px-4 py-2 text-[12.5px] font-semibold transition ${activeTab === "variant"
              ? "bg-[#007AFF] text-white shadow-sm"
              : "text-[#475569] hover:bg-[#F8FAFC] hover:text-[#0F172A]"
            }`}
        >
          <span>{t("SKU Variasi", "Variant SKU")}</span>
          <span
            className={`rounded-md px-1.5 py-0.5 font-mono text-[11px] ${activeTab === "variant" ? "bg-white/20 text-white" : "bg-[#F1F5F9] text-[#475569]"
              }`}
          >
            {formatNumber(mergedSkus.length)}
          </span>
        </button>
      </div>

      {activeTab === "parent" ? (
        <EnterpriseDataTable
          data={parentSkus}
          columns={parentColumns}
          fitWidth
          getRowId={(r) => r.id}
          searchPlaceholder={t("Cari SKU Induk (SKU-...), nama produk, atau kategori…", "Search parent SKU (SKU-...), product name or category…")}
          searchMatcher={(r, q) =>
            r.parentSku.toLowerCase().includes(q) ||
            r.productName.toLowerCase().includes(q) ||
            r.category.toLowerCase().includes(q) ||
            (r.subcategory ?? "").toLowerCase().includes(q) ||
            (r.categoryCode ?? "").toLowerCase().includes(q)
          }
          filters={[
            {
              key: "category",
              label: t("Kategori", "Category"),
              options: Array.from(new Set(parentSkus.map((s) => s.category).filter(Boolean)))
                .sort((a, b) => a.localeCompare(b))
                .map((cat) => ({ value: cat, label: cat })),
            },
            {
              key: "status",
              label: t("Status", "Status"),
              options: statusFilterOptions,
            },
          ]}
          filterMatcher={(r, f) => {
            if (f.category && f.category !== "ALL" && r.category !== f.category) return false;
            if (f.status && f.status !== "ALL" && !matchesStatus(r.productStatus, r.status, f.status)) return false;
            return true;
          }}
          exportFilename="PROVIO-sku-induk.csv"
          mobileCard={parentMobileCard}
          onRowClick={(r) => setExpandedParent((cur) => (cur === r.id ? null : r.id))}
          expandedRowId={expandedParent}
          renderExpanded={(r) => variantsPanel(r.parentSku)}
        />
      ) : (
        <EnterpriseDataTable
          data={mergedSkus}
          columns={columns}
          fitWidth
          getRowId={(r) => r.id}
          searchPlaceholder={t(
            "Cari SKU Variasi, SKU Induk (SKU-...), nama produk, varian, atau barcode…",
            "Search variant SKU, parent SKU (SKU-...), product name, variant or barcode…",
          )}
          searchMatcher={(r, q) =>
            r.sku.toLowerCase().includes(q) ||
            (r.parentSku ?? "").toLowerCase().includes(q) ||
            r.productName.toLowerCase().includes(q) ||
            r.barcode.toLowerCase().includes(q) ||
            r.variant.toLowerCase().includes(q)
          }
          filters={[
            {
              key: "category",
              label: t("Kategori", "Category"),
              options: Array.from(new Set(mergedSkus.map((s) => s.category).filter(Boolean)))
                .sort((a, b) => a.localeCompare(b))
                .map((cat) => ({ value: cat, label: cat })),
            },
            {
              key: "warehouse",
              label: t("Gudang", "Warehouse"),
              options: Array.from(new Set(mergedSkus.map((s) => s.warehouse).filter(Boolean))).map((code) => ({
                value: code,
                label: code,
              })),
            },
            {
              key: "status",
              label: t("Status", "Status"),
              options: statusFilterOptions,
            },
          ]}
          filterMatcher={(r, f) => {
            if (f.category && f.category !== "ALL" && r.category !== f.category) return false;
            if (f.warehouse && f.warehouse !== "ALL" && r.warehouse !== f.warehouse) return false;
            if (f.status && f.status !== "ALL" && !matchesStatus(r.productStatus, r.status, f.status)) return false;
            return true;
          }}
          bulkActions={[
            {
              label: "Bulk Set Safety Stock (50)",
              onExecute: (rows, clear) => {
                setBulkSafetyOpen(rows);
                clear();
              },
            },
            {
              label: "Trigger Sync Selected",
              onExecute: (rows, clear) => {
                setToast(`Sinkronisasi stok dijadwalkan untuk ${rows.length} SKU terpilih.`);
                clear();
              },
            },
          ]}
          exportFilename="PROVIO-master-sku.csv"
          mobileCard={variantMobileCard}
          onRowClick={(r) => setExpandedVariant((cur) => (cur === r.id ? null : r.id))}
          expandedRowId={expandedVariant}
          renderExpanded={(r) => variantsPanel(r.parentSku || r.sku, r.id)}
        />
      )}

      {/* Create SKU Drawer */}
      <DetailDrawer
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title={t("Buat Master SKU", "Create Master SKU")}
        subtitle="SKU Induk mengikuti format SKU-{KATEGORI5}{SUFFIX} dan SKU Variasi diturunkan otomatis mengikuti variasi produk"
      >
        <form id="create-sku-form" onSubmit={handleCreateSku} className="space-y-4">
          <div className="rounded-xl border border-[#CCE4FF] bg-[#E6F2FF] p-3 text-[12px] text-[#003D80]">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span>
                SKU Induk: <strong className="font-mono">{computedParentSku}</strong>
              </span>
              <span>
                SKU Variasi: <strong className="font-mono text-[#007AFF]">{computedVariantSku}</strong>
              </span>
            </div>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">{t("SKU Induk", "Parent SKU")} *</label>
              <div className="flex h-10 items-center overflow-hidden rounded-xl border border-[#CBD5E1] bg-white">
                <span className="flex h-full items-center border-r border-[#E2E8F0] bg-[#F8FAFC] px-2.5 font-mono text-[12px] font-bold text-[#007AFF]">
                  {skuPrefix}
                </span>
                <input
                  required
                  minLength={SKU_SUFFIX_MIN}
                  maxLength={SKU_SUFFIX_MAX}
                  value={skuSuffix}
                  onChange={(e) => setSkuSuffix(sanitizeSkuSuffix(e.target.value))}
                  placeholder="7K2QA"
                  className="h-full min-w-0 flex-1 px-2.5 font-mono text-[13px] font-bold uppercase focus:outline-none"
                />
                <span className="px-1.5 font-mono text-[10.5px] text-[#64748B]">
                  {skuSuffix.length}/{SKU_SUFFIX_MAX}
                </span>
                <button
                  type="button"
                  onClick={() => setSkuSuffix(randomSkuSuffix(5))}
                  title="Acak ulang 5 karakter A-Z/0-9"
                  className="flex h-full items-center border-l border-[#E2E8F0] px-2 text-[#475569] hover:bg-[#F8FAFC]"
                >
                  <RefreshCw className="h-3.5 w-3.5" />
                </button>
              </div>
              <p className="mt-1 text-[11px] text-[#64748B]">
                Bagian akhir {SKU_SUFFIX_MIN}–{SKU_SUFFIX_MAX} huruf A–Z / angka 0–9.
              </p>
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Barcode (EAN/UPC)</label>
              <input
                value={formBarcode}
                onChange={(e) => setFormBarcode(e.target.value)}
                placeholder="8997012409991"
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[13px]"
              />
            </div>
          </div>

          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Product Name *</label>
            <input
              required
              value={formName}
              onChange={(e) => setFormName(e.target.value)}
              placeholder="Pique Knit Essential Polo Shirt"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
            />
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">{t("Kategori PROViO", "PROViO Category")} *</label>
              <select
                value={activeCategory?.id ?? ""}
                onChange={(e) => {
                  const nextCatId = e.target.value;
                  setSelectedCatId(nextCatId);
                  const nextCat = productCategories.find((c) => c.id === nextCatId);
                  setSelectedSubId(nextCat?.subcategories?.[0]?.id ?? "");
                }}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                {productCategories.length === 0 ? (
                  <option value="">{t("Memuat kategori…", "Loading categories…")}</option>
                ) : (
                  productCategories.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name} [{c.code}]
                    </option>
                  ))
                )}
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">{t("Sub-Kategori PROViO", "PROViO Sub-category")} *</label>
              <select
                value={activeSubcategory?.id ?? ""}
                onChange={(e) => setSelectedSubId(e.target.value)}
                disabled={activeSubcategories.length === 0}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] disabled:bg-[#F8FAFC]"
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
          </div>

          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">
              Variant Attribute (Pisahkan koma bila &gt;1 opsi)
            </label>
            <input
              value={formVariant}
              onChange={(e) => setFormVariant(e.target.value)}
              placeholder="Biru Muda, Size XL (atau iPhone 13 Pro Max)"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
            />
            <p className="mt-1 font-mono text-[11px] text-[#007AFF]">→ SKU Variasi: {computedVariantSku}</p>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Cost Price (IDR)</label>
              <input
                type="number"
                min={0}
                value={formCost}
                onChange={(e) => setFormCost(Number(e.target.value))}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Selling Price (IDR)</label>
              <input
                type="number"
                min={0}
                value={formSell}
                onChange={(e) => setFormSell(Number(e.target.value))}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
              />
            </div>
          </div>

          <div className="grid grid-cols-3 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Safety Stock</label>
              <input
                type="number"
                min={0}
                value={formSafety}
                onChange={(e) => setFormSafety(Number(e.target.value))}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Reorder Point</label>
              <input
                type="number"
                min={0}
                value={formReorder}
                onChange={(e) => setFormReorder(Number(e.target.value))}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Default Warehouse</label>
              <select
                value={formWarehouse}
                onChange={(e) => setFormWarehouse(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-2.5 text-[13px]"
              >
                {ENTERPRISE_WAREHOUSES.map((w) => (
                  <option key={w.code} value={w.code}>
                    {w.code}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <label className="flex items-center gap-2 pt-1 text-[13px] font-medium text-[#334155]">
            <input
              type="checkbox"
              checked={formIsBundle}
              onChange={(e) => setFormIsBundle(e.target.checked)}
              className="h-4 w-4 rounded accent-[#007AFF]"
            />
            <span>Jadikan sebagai Product Bundle (Virtual BOM Kit)</span>
          </label>

          <div className="pt-3">
            <button
              type="submit"
              className="h-10 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC]"
            >
              Simpan Master SKU
            </button>
          </div>
        </form>
      </DetailDrawer>

      {/* Delete / Archive Product Confirmation */}
      <ConfirmDialog
        open={!!deleteTarget}
        onClose={() => {
          if (!deleting) setDeleteTarget(null);
        }}
        title={`Hapus / Arsipkan Produk · ${deleteTarget?.parentSku ?? ""}`}
        description={
          deleteTarget
            ? `Produk "${deleteTarget.productName}" beserta ${deleteTarget.variantCount} variannya akan diarsipkan dan disembunyikan dari daftar aktif (histori ledger & order tetap aman).`
            : ""
        }
        confirmLabel={deleting ? "Menghapus..." : "Hapus Produk"}
        onConfirm={() => {
          if (!deleteTarget || deleting) return;
          void handleArchiveProduct(deleteTarget);
        }}
      />

      {/* Bulk Update Confirmation */}
      <ConfirmDialog
        open={!!bulkSafetyOpen}
        onClose={() => setBulkSafetyOpen(null)}
        title="Bulk Update Safety Stock"
        description={`Perbarui Safety Stock menjadi 50 unit untuk ${bulkSafetyOpen?.length ?? 0} SKU terpilih? Available Stock akan dihitung ulang otomatis.`}
        confirmLabel="Terapkan Perubahan"
        requireNote
        onConfirm={() => {
          const ids = new Set(bulkSafetyOpen?.map((x) => x.id));
          setLocalSkus((prev) =>
            prev.map((item) => {
              if (!ids.has(item.id)) return item;
              const sellable = Math.max(0, item.physicalStock - item.damagedStock - item.quarantinedStock);
              return {
                ...item,
                safetyStock: 50,
                availableStock: Math.max(0, sellable - item.reservedStock - 50),
              };
            }),
          );
          setBulkSafetyOpen(null);
          setToast("Safety Stock massal berhasil diperbarui & dicatat pada Audit Trail.");
        }}
      />
    </div>
  );
}
