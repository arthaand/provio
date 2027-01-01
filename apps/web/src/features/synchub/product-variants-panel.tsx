"use client";

import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, ChevronDown, Info, Layers, LoaderCircle } from "lucide-react";
import { useState } from "react";
import { EnterpriseStatusBadge } from "@/components/enterprise/enterprise-ui";
import { ProductThumb } from "@/features/purchase/ui";
import type { SyncableProductRow } from "@/features/synchub/types";
import { api } from "@/lib/api/client";
import { formatIDR } from "@/lib/enterprise/mock-data";
import type { ApiInventoryIntelligenceRow } from "@/lib/enterprise/use-server-inventory";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

type CatalogVariant = {
  id: string;
  sku: string;
  image_url?: string;
  attributes?: Record<string, string> | null;
  status?: string;
  weight_grams?: number;
  length_mm?: number;
  width_mm?: number;
  height_mm?: number;
};

type CatalogProduct = {
  id: string;
  name: string;
  image_url?: string;
  brand?: string;
  category?: string;
  subcategory?: string;
  uom?: string;
  variants?: CatalogVariant[];
};

/** "N varian ▾" marker; the whole product row opens or closes the details. */
export function VariantBadge({ count, open, className }: { count: number; open: boolean; className?: string }) {
  const { t } = useLocale();
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1 rounded-md border px-1.5 py-0.5 text-[11px] font-semibold transition",
        open ? "border-[#007AFF] bg-[#E6F2FF] text-[#007AFF]" : "border-[#DCE3EE] bg-white text-[#475569]",
        className,
      )}
    >
      {t("{n} varian", "{n} variants", { n: formatNumber(count) })}
      <ChevronDown className={cn("h-3 w-3 transition-transform", open && "rotate-180")} />
    </span>
  );
}

/**
 * Details of one master product, opened from its row: the product data that a sync can update (name,
 * description, photos, category, attributes, variants, SKU, status, selling price) and one row per variant
 * with photo, variation, SKU, price, stock and status. Catalogue data comes from GET /products/{id};
 * price and stock per SKU (summed over warehouses) from the inventory view.
 */
export function ProductVariantsPanel({ product }: { product: SyncableProductRow }) {
  const { t } = useLocale();
  const [fullDesc, setFullDesc] = useState(false);
  const catalog = useQuery({
    queryKey: ["catalog", "product", product.product_id],
    queryFn: () => api<CatalogProduct>(`/products/${product.product_id}`),
    staleTime: 60_000,
  });
  const stock = useQuery({
    queryKey: ["sync-hub", "variant-stock", product.product_id, product.master_sku],
    queryFn: () =>
      api<{ items: ApiInventoryIntelligenceRow[] }>(
        `/inventory/intelligence?limit=250&q=${encodeURIComponent(product.master_sku)}`,
      ),
    staleTime: 30_000,
  });

  const bySku = new Map<string, { variant: string; price: number; available: number }>();
  for (const r of stock.data?.items ?? []) {
    if (r.product_id !== product.product_id) continue;
    const cur = bySku.get(r.sku);
    if (cur) cur.available += r.available_stock;
    else bySku.set(r.sku, { variant: r.variant, price: r.selling_price, available: r.available_stock });
  }

  const cat = catalog.data;
  const catalogVariants = cat?.variants ?? [];
  const rows =
    catalogVariants.length > 0
      ? catalogVariants.map((v) => ({
          key: v.id,
          sku: v.sku,
          image: v.image_url || cat?.image_url || product.image_url,
          attrs: Object.values(v.attributes ?? {})
            .map((val) => String(val ?? "").trim())
            .filter(Boolean)
            .join(" / "),
          status: v.status || "ACTIVE",
          info: bySku.get(v.sku),
        }))
      : [...bySku.entries()].map(([sku, info]) => ({
          key: sku,
          sku,
          image: product.image_url,
          attrs: "",
          status: "ACTIVE",
          info,
        }));

  // Summaries for the info list.
  const photos = [...new Set([cat?.image_url || product.image_url, ...catalogVariants.map((v) => v.image_url)].filter(Boolean))] as string[];
  const attrKeys = [...new Set(catalogVariants.flatMap((v) => Object.keys(v.attributes ?? {})))];
  const prices = rows.map((r) => r.info?.price ?? 0).filter((n) => n > 0);
  const minPrice = prices.length ? Math.min(...prices) : product.selling_price;
  const maxPrice = prices.length ? Math.max(...prices) : product.selling_price;
  const totalStock = rows.reduce((s, r) => s + (r.info?.available ?? 0), 0);
  const first = catalogVariants.find((v) => v.weight_grams || v.length_mm);
  const attrParts = [
    (cat?.brand || product.brand) && t("Merek {v}", "Brand {v}", { v: cat?.brand || product.brand }),
    first?.weight_grams ? t("Berat {v} g", "Weight {v} g", { v: formatNumber(first.weight_grams) }) : "",
    first?.length_mm && first?.width_mm && first?.height_mm
      ? `${formatNumber(first.length_mm / 10)} × ${formatNumber(first.width_mm / 10)} × ${formatNumber(first.height_mm / 10)} cm`
      : "",
    cat?.uom ? t("Satuan {v}", "Unit {v}", { v: cat.uom }) : "",
  ].filter(Boolean) as string[];
  const desc = (product.description || "").trim();

  const loading = catalog.isLoading || stock.isLoading;
  const dash = <span className="text-[#94A3B8]">—</span>;

  const info: { label: string; hint: string; value: React.ReactNode }[] = [
    { label: t("Nama produk", "Product name"), hint: t("Judul & info utama produk", "Title & main product info"), value: product.name },
    {
      label: t("Deskripsi", "Description"),
      hint: t("Deskripsi lengkap listing", "Full listing description"),
      value: desc ? (
        <span>
          <span className={cn("whitespace-pre-line", !fullDesc && "line-clamp-3")}>{desc}</span>
          {desc.length > 160 && (
            <button
              type="button"
              onClick={() => setFullDesc((v) => !v)}
              className="mt-0.5 block text-[11px] font-semibold text-[#007AFF] hover:underline"
            >
              {fullDesc ? t("Tampilkan lebih sedikit", "Show less") : t("Lihat selengkapnya", "Show more")}
            </button>
          )}
        </span>
      ) : (
        dash
      ),
    },
    {
      label: t("Foto produk", "Product images"),
      hint: t("Foto utama & foto varian", "Main & variant photos"),
      value: photos.length ? (
        <span className="flex flex-wrap items-center gap-1.5">
          {photos.slice(0, 6).map((src) => (
            <ProductThumb key={src} src={src} alt={product.name} size={36} />
          ))}
          {photos.length > 6 && <span className="text-[11px] font-semibold text-[#64748B]">+{photos.length - 6}</span>}
        </span>
      ) : (
        dash
      ),
    },
    {
      label: t("Kategori", "Category"),
      hint: t("Kategori produk", "Product category"),
      value: [cat?.category || product.category, cat?.subcategory].filter(Boolean).join(" › ") || dash,
    },
    {
      label: t("Atribut", "Attributes"),
      hint: t("Merek, spesifikasi, dimensi & berat", "Brand, specs, dimensions & weight"),
      value: attrParts.length ? attrParts.join(" · ") : dash,
    },
    {
      label: t("Varian", "Variants"),
      hint: t("Struktur varian warna/ukuran", "Colour/size variant structure"),
      value: (
        <span>
          {t("{n} varian", "{n} variants", { n: formatNumber(rows.length || product.variants_count) })}
          {attrKeys.length > 0 && <span className="text-[#64748B]"> · {attrKeys.join(", ")}</span>}
        </span>
      ),
    },
    {
      label: "SKU",
      hint: t("SKU induk & varian. Di Shopee disamakan dengan SKU PROViO lalu dicek ulang.", "Parent & variant SKUs. On Shopee they are set to the PROViO SKU, then re-checked."),
      value: (
        <span>
          <span className="font-mono text-[#007AFF]">{product.master_sku}</span>
          <span className="text-[#64748B]"> · {t("{n} SKU varian", "{n} variant SKUs", { n: formatNumber(rows.length) })}</span>
        </span>
      ),
    },
    {
      label: t("Status produk", "Product status"),
      hint: t("Aktif / nonaktif / draf", "Active / inactive / draft"),
      value: <EnterpriseStatusBadge status={product.status || "ACTIVE"} />,
    },
    {
      label: t("Harga jual", "Selling price"),
      hint: t("Harga jual per SKU, mengikuti aturan konflik", "Price per SKU, following the conflict rules"),
      value: (
        <span className="inline-flex flex-wrap items-center gap-1.5 font-semibold text-[#0F172A]">
          {minPrice === maxPrice ? formatIDR(minPrice) : `${formatIDR(minPrice)} – ${formatIDR(maxPrice)}`}
          {product.has_price_conflict && (
            <span className="inline-flex items-center gap-1 rounded-full bg-[#FEF3C7] px-1.5 py-px text-[10.5px] font-semibold text-[#B45309]">
              <AlertTriangle className="h-3 w-3" />
              {t("Harga beda antar kanal", "Prices differ across channels")}
            </span>
          )}
        </span>
      ),
    },
  ];

  return (
    <div className="grid gap-3 lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]" onClick={(e) => e.stopPropagation()}>
      {/* Product information, one row per field */}
      <section className="overflow-hidden rounded-xl border border-[#E6ECF5] bg-white">
        <h3 className="flex items-center gap-1.5 border-b border-[#EEF2F7] bg-[#F8FAFC] px-3 py-2 text-[12px] font-bold text-[#0F172A]">
          <Info className="h-3.5 w-3.5 text-[#007AFF]" />
          {t("Informasi produk", "Product information")}
        </h3>
        <dl className="divide-y divide-[#EEF2F7]">
          {info.map((row) => (
            <div key={row.label} className="grid grid-cols-[minmax(0,2fr)_minmax(0,3fr)] gap-3 px-3 py-2">
              <dt className="min-w-0">
                <p className="text-[12px] font-semibold text-[#334155]">{row.label}</p>
                <p className="text-[10.5px] leading-snug text-[#94A3B8]">{row.hint}</p>
              </dt>
              <dd className="min-w-0 self-center text-[12px] break-words text-[#0F172A]">{row.value}</dd>
            </div>
          ))}
        </dl>
      </section>

      {/* Variants, one row each */}
      <section className="overflow-hidden rounded-xl border border-[#E6ECF5] bg-white">
        <h3 className="flex items-center justify-between gap-2 border-b border-[#EEF2F7] bg-[#F8FAFC] px-3 py-2 text-[12px] font-bold text-[#0F172A]">
          <span className="flex items-center gap-1.5">
            <Layers className="h-3.5 w-3.5 text-[#007AFF]" />
            {t("Varian ({n})", "Variants ({n})", { n: formatNumber(rows.length) })}
          </span>
          {!loading && rows.length > 0 && (
            <span className="text-[11px] font-medium text-[#64748B]">
              {t("Total stok", "Total stock")} <b className="text-[#059669]">{formatNumber(totalStock)}</b>
            </span>
          )}
        </h3>
        {loading ? (
          <p className="flex items-center gap-2 px-3 py-4 text-[12px] text-[#64748B]">
            <LoaderCircle className="h-3.5 w-3.5 animate-spin text-[#007AFF]" />
            {t("Memuat varian...", "Loading variants...")}
          </p>
        ) : rows.length === 0 ? (
          <p className="px-3 py-4 text-[12px] text-[#64748B]">
            {catalog.isError && stock.isError
              ? t("Varian gagal dimuat.", "Could not load variants.")
              : t("Produk ini belum punya varian.", "This product has no variants yet.")}
          </p>
        ) : (
          <>
            <div className="hidden grid-cols-[40px_minmax(0,1.3fr)_minmax(0,1.2fr)_100px_64px_80px] gap-3 border-b border-[#EEF2F7] px-3 py-1.5 text-[10.5px] font-bold tracking-wide text-[#94A3B8] uppercase sm:grid">
              <span />
              <span>{t("Variasi", "Variation")}</span>
              <span>SKU</span>
              <span className="text-right">{t("Harga", "Price")}</span>
              <span className="text-right">{t("Stok", "Stock")}</span>
              <span className="text-right">Status</span>
            </div>
            <ul className="max-h-[420px] divide-y divide-[#EEF2F7] overflow-y-auto">
              {rows.map((v) => {
                const name = v.info?.variant?.trim() || v.attrs || t("Tanpa variasi", "No variation");
                const available = v.info?.available;
                return (
                  <li
                    key={v.key}
                    className="grid grid-cols-[40px_minmax(0,1fr)_auto] items-center gap-3 px-3 py-2 hover:bg-[#F8FAFC] sm:grid-cols-[40px_minmax(0,1.3fr)_minmax(0,1.2fr)_100px_64px_80px]"
                  >
                    <ProductThumb src={v.image} alt={v.sku} size={40} />
                    <div className="min-w-0">
                      <p className="truncate text-[12.5px] font-semibold text-[#0F172A]" title={name}>
                        {name}
                      </p>
                      <p className="truncate font-mono text-[10.5px] text-[#64748B] sm:hidden">{v.sku}</p>
                    </div>
                    <p className="hidden truncate font-mono text-[11.5px] text-[#475569] sm:block" title={v.sku}>
                      {v.sku}
                    </p>
                    <div className="text-right sm:contents">
                      <p className="text-[12.5px] font-semibold text-[#0F172A] sm:text-right">{v.info ? formatIDR(v.info.price) : "—"}</p>
                      <p
                        className={cn(
                          "text-[11.5px] font-bold sm:text-right sm:text-[12.5px]",
                          available === undefined ? "text-[#94A3B8]" : available > 0 ? "text-[#059669]" : "text-[#DC2626]",
                        )}
                      >
                        <span className="font-normal text-[#64748B] sm:hidden">{t("Stok", "Stock")} </span>
                        {available === undefined ? "—" : formatNumber(available)}
                      </p>
                      <span className="hidden justify-end sm:flex">
                        <EnterpriseStatusBadge status={v.status} />
                      </span>
                    </div>
                  </li>
                );
              })}
            </ul>
          </>
        )}
      </section>
    </div>
  );
}
