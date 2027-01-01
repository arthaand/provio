"use client";

import { Barcode, Check, X } from "lucide-react";
import { useState } from "react";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import type { MasterSkuRecord } from "@/lib/enterprise/mock-data";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";
import { type PriceChange, PriceChangeDialog } from "./price-change-dialog";

export type HppUpdate = { variant_id?: string; sku?: string; parent_sku?: string; cost_price: number };

/**
 * Detail of a product opened under its row in /products: the product's facts
 * and every variant with price, HPP (editable), estimated profit, stock and
 * marketplace listings. Replaces the side drawer.
 */
export function ProductVariantsPanel({
  variants,
  focusId,
  canWrite,
  saving,
  onSaveHpp,
  profitCell,
  statusCell,
  onPriceSaved,
}: {
  variants: MasterSkuRecord[];
  focusId?: string;
  canWrite: boolean;
  saving: boolean;
  onSaveHpp: (items: HppUpdate[]) => Promise<unknown>;
  profitCell: (price: number, hpp: number, channels: string[]) => React.ReactNode;
  statusCell: (productStatus: string | undefined, stock: MasterSkuRecord["status"]) => React.ReactNode;
  /** Called after a selling price was saved, to reload the products. */
  onPriceSaved: () => void;
}) {
  const { t } = useLocale();
  const [hpp, setHpp] = useState<Record<string, string>>({});
  const [allHpp, setAllHpp] = useState("");
  const [saved, setSaved] = useState<string | null>(null);
  const [price, setPrice] = useState<Record<string, string>>({});
  const [allPrice, setAllPrice] = useState("");
  const [confirming, setConfirming] = useState<PriceChange | null>(null);
  const first = variants[0];
  if (!first) return null;

  const parentSku = first.parentSku || first.sku;
  const draftOf = (v: MasterSkuRecord) => hpp[v.id] ?? String(v.costPrice || "");
  const changed = (v: MasterSkuRecord) => hpp[v.id] !== undefined && Number(hpp[v.id]) !== v.costPrice;
  const priceOf = (v: MasterSkuRecord) => price[v.id] ?? String(v.sellingPrice || "");
  const priceChanged = (v: MasterSkuRecord) => price[v.id] !== undefined && Number(price[v.id]) > 0 && Number(price[v.id]) !== v.sellingPrice;
  // A typed price or HPP that differs from the saved one; Batal (or Esc) puts the saved value back.
  const priceDirty = (v: MasterSkuRecord) => price[v.id] !== undefined && price[v.id] !== String(v.sellingPrice || "");
  const hppDirty = (v: MasterSkuRecord) => hpp[v.id] !== undefined && hpp[v.id] !== String(v.costPrice || "");
  const without = (rec: Record<string, string>, id: string) => {
    const next = { ...rec };
    delete next[id];
    return next;
  };
  const cancelPrice = (v: MasterSkuRecord) => setPrice((prev) => without(prev, v.id));
  const cancelHpp = (v: MasterSkuRecord) => setHpp((prev) => without(prev, v.id));

  async function saveOne(v: MasterSkuRecord) {
    const val = Number(draftOf(v));
    if (Number.isNaN(val) || val < 0) return;
    await onSaveHpp([{ variant_id: v.id, sku: v.sku, cost_price: val }]);
    setHpp((prev) => {
      const next = { ...prev };
      delete next[v.id];
      return next;
    });
    setSaved(v.id);
  }

  async function saveAll() {
    const val = Number(allHpp);
    if (!allHpp || Number.isNaN(val) || val < 0) return;
    await onSaveHpp([{ parent_sku: parentSku, cost_price: val }]);
    setHpp({});
    setAllHpp("");
    setSaved("ALL");
  }

  const allPriceValid = Number(allPrice) >= 100;
  const allHppValid = allHpp !== "" && Number(allHpp) >= 0;

  // One button for both: a selling price change is confirmed first (and may be
  // published to the marketplaces); an HPP filled alongside is saved with it.
  function applyAll() {
    if (allPriceValid) {
      const prices = variants.map((v) => v.sellingPrice);
      setConfirming({
        variantId: "",
        sku: parentSku,
        label: t("semua {n} variasi", "all {n} variants", { n: variants.length }),
        oldPrice: Math.min(...prices),
        oldMaxPrice: Math.max(...prices),
        newPrice: Math.round(Number(allPrice)),
        allVariants: true,
      });
      return;
    }
    if (allHppValid) void saveAll();
  }

  return (
    <div className="rounded-xl border border-[#E2E8F0] bg-white p-3" onClick={(e) => e.stopPropagation()}>
      {/* Product facts */}
      <div className="mb-2.5 flex flex-wrap items-center gap-x-5 gap-y-1 text-[11.5px] text-[#64748B]">
        <span>
          {t("Kategori", "Category")}:{" "}
          <span className="font-semibold text-[#0F172A]">
            {first.category}
            {first.subcategory ? ` › ${first.subcategory}` : ""}
          </span>
        </span>
        {first.brand && first.brand !== "—" && (
          <span>
            {t("Brand", "Brand")}: <span className="font-semibold text-[#0F172A]">{first.brand}</span>
          </span>
        )}
        <span>
          {t("Safety stock", "Safety stock")}: <span className="font-semibold text-[#0F172A]">{first.safetyStock}</span>
        </span>
        <span>
          {t("Reorder point", "Reorder point")}: <span className="font-semibold text-[#0F172A]">{first.reorderPoint}</span>
        </span>
        {canWrite && variants.length > 1 && (
          <span className="ml-auto inline-flex flex-wrap items-center gap-1.5 max-md:ml-0 max-md:w-full">
            <input
              type="number"
              min={100}
              step={100}
              value={allPrice}
              onChange={(e) => setAllPrice(e.target.value)}
              placeholder={t("Harga jual semua variasi", "Selling price for all variants")}
              aria-label={t("Harga jual semua variasi", "Selling price for all variants")}
              className="h-7 w-40 min-w-0 rounded-md border border-[#CBD5E1] bg-white px-2 text-right font-mono text-[12px] font-bold text-[#007AFF] max-md:w-auto max-md:flex-1"
            />
            <input
              type="number"
              min={0}
              step={100}
              value={allHpp}
              onChange={(e) => {
                setSaved(null);
                setAllHpp(e.target.value);
              }}
              placeholder={t("HPP semua variasi", "HPP for all variants")}
              aria-label={t("HPP semua variasi", "HPP for all variants")}
              className="h-7 w-36 min-w-0 rounded-md border border-[#CBD5E1] bg-white px-2 text-right font-mono text-[12px] max-md:w-auto max-md:flex-1"
            />
            <button
              type="button"
              disabled={saving || (!allPriceValid && !allHppValid) || (allPrice !== "" && !allPriceValid)}
              onClick={applyAll}
              className="h-7 rounded-md bg-[#007AFF] px-2.5 text-[11.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
            >
              {t("Terapkan ke semua", "Apply to all")}
            </button>
            {(allPrice !== "" || allHpp !== "") && (
              <button
                type="button"
                onClick={() => {
                  setAllPrice("");
                  setAllHpp("");
                }}
                aria-label={t("Batalkan isian semua variasi", "Clear the all-variants inputs")}
                title={t("Batal", "Cancel")}
                className="inline-flex h-7 w-7 items-center justify-center rounded-md border border-[#CBD5E1] bg-white text-[#64748B] hover:bg-[#F1F5F9] hover:text-[#0F172A]"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            )}
            {saved === "ALL" && <Check className="h-4 w-4 text-[#059669]" aria-label={t("Tersimpan", "Saved")} />}
          </span>
        )}
      </div>

      {/* Variants */}
      <table className="w-full table-fixed border-collapse text-left text-[12px] max-md:block">
        <thead className="max-md:hidden">
          <tr className="border-b border-[#E2E8F0] text-[10.5px] font-bold tracking-wide text-[#64748B] uppercase">
            <th className="w-[27%] py-1.5 pr-2">{t("Variasi", "Variant")}</th>
            <th className="w-[16%] py-1.5 pr-2 text-right">{t("Harga Jual", "Selling Price")}</th>
            <th className="w-[15%] py-1.5 pr-2 text-right">HPP</th>
            <th className="w-[13%] py-1.5 pr-2 text-right">{t("Est. Profit", "Est. Profit")}</th>
            <th className="w-[11%] py-1.5 pr-2 text-right">{t("Stok", "Stock")}</th>
            <th className="w-[18%] py-1.5">{t("Marketplace", "Marketplace")}</th>
          </tr>
        </thead>
        <tbody className="max-md:block max-md:space-y-2">
          {variants.map((v) => (
            <tr
              key={v.id}
              className={cn(
                "border-b border-[#F1F5F9] max-md:grid max-md:grid-cols-2 max-md:gap-x-3 max-md:gap-y-1.5 max-md:rounded-lg max-md:border max-md:border-[#E2E8F0] max-md:p-2.5",
                v.id === focusId && "bg-[#F0F7FF]",
              )}
            >
              <td className="py-2 pr-2 max-md:col-span-2 max-md:p-0">
                <div className="flex min-w-0 items-center gap-2">
                  {v.imageUrl ? (
                    // eslint-disable-next-line @next/next/no-img-element
                    <img src={v.imageUrl} alt={v.variant} loading="lazy" className="h-9 w-9 shrink-0 rounded-md border border-[#E2E8F0] object-cover" />
                  ) : (
                    <div className="h-9 w-9 shrink-0 rounded-md border border-dashed border-[#CBD5E1] bg-[#F8FAFC]" />
                  )}
                  <div className="min-w-0">
                    <p className="truncate font-semibold text-[#0F172A]">{v.variant}</p>
                    <p className="truncate font-mono text-[10.5px] text-[#64748B]">{v.sku}</p>
                    <p className="flex items-center gap-1 truncate font-mono text-[10px] text-[#94A3B8]">
                      <Barcode className="h-3 w-3 shrink-0" />
                      {v.barcode}
                    </p>
                  </div>
                  <div className="ml-auto shrink-0">{statusCell(v.productStatus, v.status)}</div>
                </div>
              </td>
              <td className="py-2 pr-2 text-right max-md:p-0 max-md:text-left">
                <span className="mb-0.5 block text-[9.5px] font-bold tracking-wide text-[#94A3B8] uppercase md:hidden">{t("Harga Jual", "Selling Price")}</span>
                {canWrite ? (
                  <div className="flex items-center justify-end gap-1 max-md:justify-start">
                    <input
                      type="number"
                      min={100}
                      step={100}
                      value={priceOf(v)}
                      onChange={(e) => setPrice((prev) => ({ ...prev, [v.id]: e.target.value }))}
                      onKeyDown={(e) => e.key === "Escape" && cancelPrice(v)}
                      aria-label={t("Harga jual {sku}", "Selling price of {sku}", { sku: v.sku })}
                      className={
                        priceDirty(v)
                          ? "h-7 w-full max-w-[110px] rounded-md border border-[#007AFF] bg-[#F0F7FF] px-1.5 text-right font-mono text-[12px] font-bold text-[#007AFF]"
                          : "h-7 w-full max-w-[110px] rounded-md border border-[#CBD5E1] bg-white px-1.5 text-right font-mono text-[12px] font-bold text-[#007AFF]"
                      }
                    />
                    {priceChanged(v) && (
                      <button
                        type="button"
                        onClick={() =>
                          setConfirming({ variantId: v.id, sku: v.sku, label: v.variant, oldPrice: v.sellingPrice, newPrice: Math.round(Number(price[v.id])) })
                        }
                        className="h-7 shrink-0 rounded-md bg-[#007AFF] px-2 text-[11px] font-semibold text-white hover:bg-[#0062CC]"
                      >
                        {t("Ubah", "Change")}
                      </button>
                    )}
                    {priceDirty(v) && (
                      <button
                        type="button"
                        onClick={() => cancelPrice(v)}
                        aria-label={t("Batalkan perubahan harga {sku}", "Cancel the price change of {sku}", { sku: v.sku })}
                        title={t("Batal (Esc)", "Cancel (Esc)")}
                        className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-md border border-[#CBD5E1] bg-white text-[#64748B] hover:bg-[#F1F5F9] hover:text-[#0F172A]"
                      >
                        <X className="h-3.5 w-3.5" />
                      </button>
                    )}
                  </div>
                ) : (
                  <span className="font-mono font-bold whitespace-nowrap text-[#007AFF]">{formatIDR(v.sellingPrice)}</span>
                )}
              </td>
              <td className="py-2 pr-2 text-right max-md:p-0 max-md:text-left">
                <span className="mb-0.5 block text-[9.5px] font-bold tracking-wide text-[#94A3B8] uppercase md:hidden">HPP</span>
                {canWrite ? (
                  <div className="flex items-center justify-end gap-1 max-md:justify-start">
                    <input
                      type="number"
                      min={0}
                      step={100}
                      value={draftOf(v)}
                      onChange={(e) => {
                        setSaved(null);
                        setHpp((prev) => ({ ...prev, [v.id]: e.target.value }));
                      }}
                      onKeyDown={(e) => e.key === "Escape" && cancelHpp(v)}
                      aria-label={t("HPP {sku}", "HPP of {sku}", { sku: v.sku })}
                      className={
                        hppDirty(v)
                          ? "h-7 w-full max-w-[110px] rounded-md border border-[#007AFF] bg-[#F0F7FF] px-1.5 text-right font-mono text-[12px]"
                          : "h-7 w-full max-w-[110px] rounded-md border border-[#CBD5E1] bg-white px-1.5 text-right font-mono text-[12px]"
                      }
                    />
                    {changed(v) && (
                      <button
                        type="button"
                        disabled={saving}
                        onClick={() => void saveOne(v)}
                        className="h-7 shrink-0 rounded-md bg-[#007AFF] px-2 text-[11px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
                      >
                        {t("Simpan", "Save")}
                      </button>
                    )}
                    {hppDirty(v) ? (
                      <button
                        type="button"
                        disabled={saving}
                        onClick={() => cancelHpp(v)}
                        aria-label={t("Batalkan perubahan HPP {sku}", "Cancel the HPP change of {sku}", { sku: v.sku })}
                        title={t("Batal (Esc)", "Cancel (Esc)")}
                        className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-md border border-[#CBD5E1] bg-white text-[#64748B] hover:bg-[#F1F5F9] hover:text-[#0F172A] disabled:opacity-50"
                      >
                        <X className="h-3.5 w-3.5" />
                      </button>
                    ) : saved === v.id ? (
                      <Check className="h-4 w-4 shrink-0 text-[#059669]" aria-label={t("Tersimpan", "Saved")} />
                    ) : null}
                  </div>
                ) : (
                  <span className="font-mono text-[#475569]">{formatIDR(v.costPrice)}</span>
                )}
              </td>
              <td className="py-2 pr-2 max-md:p-0 max-md:[&_.text-right]:text-left">
                <span className="mb-0.5 block text-[9.5px] font-bold tracking-wide text-[#94A3B8] uppercase md:hidden">{t("Est. Profit", "Est. Profit")}</span>
                {profitCell(Number(priceOf(v)) || 0, Number(draftOf(v)) || 0, v.mappings.map((m) => m.channel))}
              </td>
              <td className="py-2 pr-2 text-right max-md:p-0 max-md:text-left">
                <span className="mb-0.5 block text-[9.5px] font-bold tracking-wide text-[#94A3B8] uppercase md:hidden">{t("Stok", "Stock")}</span>
                <p className="font-mono font-bold text-[#059669]">{formatNumber(v.availableStock)}</p>
                <p className="text-[10px] whitespace-nowrap text-[#64748B]">
                  {t("fisik {n}", "on hand {n}", { n: formatNumber(v.physicalStock) })}
                  {v.reservedStock ? ` · ${t("dipesan {n}", "reserved {n}", { n: formatNumber(v.reservedStock) })}` : ""}
                </p>
                <p className="truncate font-mono text-[10px] text-[#94A3B8]">{v.warehouse}</p>
              </td>
              <td className="py-2 max-md:col-span-2 max-md:p-0">
                <span className="mb-0.5 block text-[9.5px] font-bold tracking-wide text-[#94A3B8] uppercase md:hidden">{t("Marketplace", "Marketplace")}</span>
                {v.mappings.length === 0 ? (
                  <span className="text-[11px] text-[#94A3B8]">{t("Belum terhubung", "Not linked")}</span>
                ) : (
                  <ul className="space-y-0.5">
                    {v.mappings.map((m) => (
                      <li
                        key={`${m.channel}-${m.externalProductId}-${m.externalVariantId}`}
                        title={`${t("Item", "Item")} #${m.externalProductId} · ${t("SKU seller", "Seller SKU")}: ${m.externalSku}`}
                        className="flex min-w-0 items-center gap-1.5"
                      >
                        <ChannelBadge channel={m.channel} className="h-4 w-4 shrink-0 rounded" />
                        <span className="truncate text-[11px] text-[#334155]">{m.storeName}</span>
                        <span className="ml-auto shrink-0 font-mono text-[10.5px] text-[#64748B]">{formatNumber(m.allocatedQty)}</span>
                      </li>
                    ))}
                  </ul>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {confirming && (
        <PriceChangeDialog
          change={confirming}
          profitPreview={(() => {
            const v = variants.find((x) => x.id === confirming.variantId) ?? (confirming.allVariants ? variants[0] : undefined);
            const hppForPreview = confirming.allVariants && allHppValid ? Number(allHpp) : v ? Number(draftOf(v)) || 0 : 0;
            return v ? profitCell(confirming.newPrice, hppForPreview, v.mappings.map((m) => m.channel)) : null;
          })()}
          profitFor={(newPrice) => {
            const v = variants.find((x) => x.id === confirming.variantId) ?? (confirming.allVariants ? variants[0] : undefined);
            const hppForPreview = confirming.allVariants && allHppValid ? Number(allHpp) : v ? Number(draftOf(v)) || 0 : 0;
            return v ? profitCell(newPrice, hppForPreview, v.mappings.map((m) => m.channel)) : null;
          }}
          onClose={() => setConfirming(null)}
          onSaved={() => {
            if (confirming.allVariants) {
              setPrice({});
              setAllPrice("");
              if (allHppValid) void saveAll();
            }
            setPrice((prev) => {
              const next = { ...prev };
              delete next[confirming.variantId];
              return next;
            });
            onPriceSaved();
          }}
        />
      )}
    </div>
  );
}
