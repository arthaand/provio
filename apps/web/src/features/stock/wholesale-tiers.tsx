"use client";

import { Plus, Trash2 } from "lucide-react";
import { useLocale } from "@/lib/i18n";

type Translate = ReturnType<typeof useLocale>["t"];

/** One wholesale tier: from minQty units up, each unit costs price. */
export type WholesaleTier = {
  id: string;
  minQty: string;
  maxQty: string;
  price: string;
};

export const MAX_WHOLESALE_TIERS = 5;

export function makeTier(index = 0): WholesaleTier {
  return {
    id: `w-${Date.now()}-${index}-${Math.random().toString(36).slice(2, 6)}`,
    minQty: "",
    maxQty: "",
    price: "",
  };
}

export const digits = (raw: string) => Number(raw.replace(/[^\d.]/g, "")) || 0;

/**
 * Wholesale tiers as stored on each variant (attribute "wholesale_prices"): "10:15000;50:14000".
 * Compact because the API caps attribute values at 100 characters.
 */
export function encodeWholesale(tiers: { minQty: number; maxQty: number; price: number }[]): string {
  // "10-49:90000;50-:85000": an empty maximum means no upper limit.
  return tiers.map((t) => `${t.minQty}-${t.maxQty > 0 ? t.maxQty : ""}:${t.price}`).join(";");
}

/** Every tier after the first starts right after the previous tier's maximum (max + 1). */
export function chainTiers(tiers: WholesaleTier[]): WholesaleTier[] {
  return tiers.map((tier, i) => {
    if (i === 0) return tier;
    const prevMax = Math.floor(digits(tiers[i - 1].maxQty));
    const minQty = prevMax > 0 ? String(prevMax + 1) : "";
    return tier.minQty === minQty ? tier : { ...tier, minQty };
  });
}

export type FilledTier = { minQty: number; maxQty: number; price: number };

/** Filled tiers, in order. A tier needs a quantity of at least 2 and a price. */
export function filledTiersOf(tiers: WholesaleTier[]): FilledTier[] {
  return (
    tiers
      .map((tier) => ({
        minQty: Math.floor(digits(tier.minQty)),
        maxQty: Math.floor(digits(tier.maxQty)),
        price: Math.round(digits(tier.price)),
      }))
      // Kept in their order: each tier starts after the previous maximum (chainTiers).
      .filter((tier) => tier.minQty > 0 || tier.maxQty > 0 || tier.price > 0)
  );
}

/** Reads tiers stored as "10-49:90000;50-:85000" (older "10:90000" works too). */
export function decodeWholesale(raw: string | undefined): WholesaleTier[] {
  const tiers = (raw ?? "")
    .split(";")
    .map((part, i) => {
      const [range, price] = part.split(":");
      if (!range || !price) return null;
      const [minQty, maxQty = ""] = range.split("-");
      return { ...makeTier(i), minQty: minQty.trim(), maxQty: maxQty.trim(), price: price.trim() };
    })
    .filter((x): x is WholesaleTier => x !== null);
  return tiers.length > 0 ? chainTiers(tiers) : [makeTier(0)];
}

/** Why the wholesale tiers cannot be saved; null when they can (or wholesale is off). */
export function wholesaleProblemOf(on: boolean, filledTiers: FilledTier[], lowestSellingPrice: number, t: Translate): string | null {
    if (!on) return null;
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

/** Section "Harga Grosir" of the Master SKU create and edit pages. */
export function WholesaleSection({
  title,
  on,
  onToggle,
  tiers,
  setTiers,
  lowestSellingPrice,
  problem,
}: {
  title: string;
  on: boolean;
  onToggle: (on: boolean) => void;
  tiers: WholesaleTier[];
  setTiers: (update: (prev: WholesaleTier[]) => WholesaleTier[]) => void;
  lowestSellingPrice: number;
  problem: string | null;
}) {
  const { t } = useLocale();
  const filledTiers = filledTiersOf(tiers);
  function updateTier(id: string, patch: Partial<WholesaleTier>) {
    setTiers((prev) => chainTiers(prev.map((tier) => (tier.id === id ? { ...tier, ...patch } : tier))));
  }
  return (
    <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
      <div className="mb-4 flex flex-wrap items-start justify-between gap-3 border-b border-[#F1F5F9] pb-3">
        <div>
          <h2 className="text-[14.5px] font-bold text-[#0F172A]">{title}</h2>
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
            checked={on}
            onChange={(e) => onToggle(e.target.checked)}
            className="h-4 w-4 rounded accent-[#007AFF]"
          />
          {t("Aktifkan harga grosir", "Enable wholesale prices")}
        </label>
      </div>

      {on ? (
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
          {problem && filledTiers.length > 0 && (
            <p role="status" className="rounded-lg bg-[#FFFBEB] px-3 py-2 text-[12px] font-semibold text-[#B45309]">
              {problem}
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
  );
}
