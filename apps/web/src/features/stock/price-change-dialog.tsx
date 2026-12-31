"use client";

import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, ArrowRight, CheckCircle2, Loader2, Tag, X, XCircle } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { createPortal } from "react-dom";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { api, ApiError, errorMessage } from "@/lib/api/client";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";

/** A marketplace listing of the SKU (GET /finance/price-targets). */
type PriceTarget = {
  id: string;
  channel: string;
  shop_name: string;
  variant_name: string;
  external_sku: string;
  price: number;
  connected: boolean;
  supported: boolean;
};
type PushResult = { id: string; ok: boolean; error?: string };

// Marketplaces in the order sellers know them; others follow A–Z.
const CHANNEL_ORDER = ["SHOPEE", "TIKTOK_SHOP", "TOKOPEDIA", "LAZADA", "BLIBLI", "SHOPIFY"];
const CHANNEL_NAMES: Record<string, string> = {
  SHOPEE: "Shopee",
  TIKTOK_SHOP: "TikTok Shop",
  TOKOPEDIA: "Tokopedia",
  LAZADA: "Lazada",
  BLIBLI: "Blibli",
  SHOPIFY: "Shopify",
};
function channelKey(channel: string): string {
  const c = channel.trim().toUpperCase().replace(/[\s-]+/g, "_");
  return c === "TIKTOK" ? "TIKTOK_SHOP" : c;
}
function channelRank(key: string): number {
  const i = CHANNEL_ORDER.indexOf(key);
  return i < 0 ? CHANNEL_ORDER.length : i;
}
function channelLabel(key: string, raw: string): string {
  return CHANNEL_NAMES[key] ?? raw;
}

export type PriceChange = {
  variantId: string; // "" when allVariants
  sku: string; // the variant SKU, or the parent SKU when allVariants
  label: string;
  oldPrice: number; // lowest old price when allVariants
  oldMaxPrice?: number; // highest old price when allVariants
  newPrice: number;
  /** Every variant of the parent SKU gets the new price. */
  allVariants?: boolean;
};

/**
 * Confirms a selling price change before anything is saved: old → new price,
 * the estimated profit, and the marketplace listings of the SKU the new price
 * can be published to. Saving changes PROViO's price; the checked listings
 * then get it on the marketplace (POST /finance/price-update).
 */
export function PriceChangeDialog({
  change: initial,
  profitPreview,
  profitFor,
  onClose,
  onSaved,
}: {
  change: PriceChange;
  profitPreview: React.ReactNode;
  /** The estimated profit at a price; when given, it follows the price edited in the popup. */
  profitFor?: (price: number) => React.ReactNode;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = useLocale();
  // The new price can still be edited in the popup before saving.
  const [priceText, setPriceText] = useState(String(initial.newPrice));
  const editedPrice = Math.round(Number(priceText));
  const priceValid = Number.isFinite(editedPrice) && editedPrice >= 100 && editedPrice <= 1_000_000_000;
  const change: PriceChange = { ...initial, newPrice: priceValid ? editedPrice : initial.newPrice };
  const targetsQuery = useQuery({
    queryKey: ["price-targets", change.sku],
    queryFn: () => api<{ items: PriceTarget[] }>("/finance/price-targets", { query: { sku: change.sku } }),
    retry: false,
  });
  const targets = useMemo(() => targetsQuery.data?.items ?? [], [targetsQuery.data]);
  const publishable = (x: PriceTarget) => x.connected && x.supported;
  const [picked, setPicked] = useState<string[] | null>(null);
  const chosen = picked ?? targets.filter(publishable).map((x) => x.id);
  const [step, setStep] = useState<"confirm" | "saving" | "done">("confirm");
  const [saveError, setSaveError] = useState<string | null>(null);
  const [results, setResults] = useState<PushResult[]>([]);
  const [pushError, setPushError] = useState<string | null>(null);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && step !== "saving" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose, step]);

  const diff = change.newPrice - change.oldPrice;
  const diffPct = change.oldPrice > 0 ? (diff / change.oldPrice) * 100 : 0;
  const noAccess = targetsQuery.error instanceof ApiError && (targetsQuery.error.status === 403 || targetsQuery.error.status === 404);

  async function confirm() {
    setStep("saving");
    setSaveError(null);
    try {
      await api("/products/variants/selling-price", {
        method: "PUT",
        body: {
          items: [
            change.allVariants
              ? { parent_sku: change.sku, selling_price: change.newPrice }
              : { variant_id: change.variantId, sku: change.sku, selling_price: change.newPrice },
          ],
        },
      });
    } catch (err) {
      setSaveError(errorMessage(err));
      setStep("confirm");
      return;
    }
    onSaved();
    if (chosen.length > 0) {
      try {
        const res = await api<{ results: PushResult[] }>("/finance/price-update", {
          method: "POST",
          body: { sku: change.sku, price: change.newPrice, target_ids: chosen },
        });
        setResults(res.results);
      } catch (err) {
        setPushError(
          err instanceof ApiError && err.code === "marketplace_integration_disabled"
            ? t("Integrasi marketplace sedang nonaktif di lingkungan ini.", "Marketplace integration is off in this environment.")
            : errorMessage(err),
        );
      }
    }
    setStep("done");
  }

  const nameOf = (id: string) => {
    const x = targets.find((tg) => tg.id === id);
    return x ? `${x.shop_name}${x.variant_name ? ` · ${x.variant_name}` : ""}` : id;
  };
  const publishableIds = targets.filter(publishable).map((x) => x.id);
  const allPicked = publishableIds.length > 0 && publishableIds.every((id) => chosen.includes(id));
  const priceRange = !!change.oldMaxPrice && change.oldMaxPrice !== change.oldPrice;
  const okCount = results.filter((r) => r.ok).length;
  // Listings grouped by marketplace (Shopee, TikTok Shop, … then the rest A–Z), each by shop and variant.
  const groups = useMemo(() => {
    const byChannel = new Map<string, PriceTarget[]>();
    for (const x of targets) {
      const key = channelKey(x.channel);
      byChannel.set(key, [...(byChannel.get(key) ?? []), x]);
    }
    return [...byChannel.entries()]
      .sort(([a], [b]) => channelRank(a) - channelRank(b) || a.localeCompare(b))
      .map(([key, items]) => ({
        key,
        channel: items[0].channel,
        items: [...items].sort((a, b) => a.shop_name.localeCompare(b.shop_name) || (a.variant_name || "").localeCompare(b.variant_name || "")),
      }));
  }, [targets]);
  const order = new Map(groups.flatMap((g) => g.items).map((x, i) => [x.id, i] as const));
  const sortedResults = [...results].sort((a, b) => (order.get(a.id) ?? 1e9) - (order.get(b.id) ?? 1e9));

  if (typeof document === "undefined") return null;
  // Rendered on <body> so no table row, scroll area or sticky header can cover or clip it.
  return createPortal(
    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby="price-change-title"
      className="fixed inset-0 z-[200] flex items-center justify-center bg-[#0F172A]/50 p-4 backdrop-blur-[1px]"
      onClick={() => step !== "saving" && onClose()}
    >
      <div className="flex max-h-[90vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl bg-white shadow-2xl" onClick={(e) => e.stopPropagation()}>
        {/* Header */}
        <div className="flex items-start gap-3 px-5 pt-4 pb-3">
          <span
            className={
              step === "done"
                ? "flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-[#DCFCE7] text-[#15803D]"
                : "flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-[#E6F2FF] text-[#007AFF]"
            }
          >
            {step === "done" ? <CheckCircle2 className="h-5 w-5" /> : <Tag className="h-4.5 w-4.5" />}
          </span>
          <div className="min-w-0 flex-1">
            <h2 id="price-change-title" className="text-[15px] font-bold text-[#0F172A]">
              {step === "done" ? t("Harga jual diperbarui", "Selling price updated") : t("Konfirmasi Ubah Harga Jual", "Confirm Selling Price Change")}
            </h2>
            <p className="mt-0.5 flex min-w-0 items-center gap-1.5 text-[12px] text-[#64748B]">
              <span className="truncate">{change.label}</span>
              <span className="shrink-0 rounded bg-[#F1F5F9] px-1.5 py-px font-mono text-[10.5px] text-[#475569]">{change.sku}</span>
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            disabled={step === "saving"}
            aria-label={t("Tutup", "Close")}
            className="-mt-1 -mr-1 rounded-lg p-1.5 text-[#94A3B8] hover:bg-[#F1F5F9] hover:text-[#0F172A] disabled:opacity-40"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 pb-4">
          {/* Old → new */}
          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-[1fr_auto_1fr_1fr] sm:items-stretch">
            <div className="rounded-xl border border-[#E2E8F0] px-3.5 py-2.5">
              <p className="text-[10.5px] font-semibold tracking-wide text-[#94A3B8] uppercase">{t("Harga lama", "Old price")}</p>
              <p className="mt-0.5 truncate font-mono text-[15px] text-[#64748B] line-through">
                {priceRange ? `${formatIDR(change.oldPrice)}–${formatIDR(change.oldMaxPrice ?? 0)}` : formatIDR(change.oldPrice)}
              </p>
              {priceRange && <p className="text-[11px] text-[#94A3B8]">{t("Berlaku untuk {label}", "Applies to {label}", { label: change.label })}</p>}
            </div>
            <div className="hidden items-center sm:flex">
              <ArrowRight className="h-4 w-4 text-[#CBD5E1]" />
            </div>
            <div className="rounded-xl border border-[#BFDBFE] bg-[#F0F7FF] px-3.5 py-2.5">
              <p className="text-[10.5px] font-semibold tracking-wide text-[#3B82F6] uppercase">{t("Harga baru", "New price")}</p>
              {step === "confirm" ? (
                <div className="mt-0.5 flex items-center gap-1 rounded-lg border border-[#93C5FD] bg-white px-2 focus-within:border-[#007AFF] focus-within:ring-2 focus-within:ring-[#BFDBFE]">
                  <span className="font-mono text-[13px] font-semibold text-[#64748B]">Rp</span>
                  <input
                    type="number"
                    min={100}
                    step={100}
                    autoFocus
                    value={priceText}
                    onChange={(e) => setPriceText(e.target.value)}
                    aria-label={t("Harga baru", "New price")}
                    className="h-8 w-full min-w-0 bg-transparent text-right font-mono text-[17px] font-bold text-[#007AFF] focus:outline-none"
                  />
                </div>
              ) : (
                <p className="mt-0.5 truncate font-mono text-[18px] leading-tight font-bold text-[#007AFF]">{formatIDR(change.newPrice)}</p>
              )}
              {!priceValid && (
                <p className="text-[11px] font-semibold text-[#B91C1C]">{t("Harga Rp100 – Rp1.000.000.000", "Price Rp100 – Rp1,000,000,000")}</p>
              )}
              {priceValid && !priceRange && (
                <p className={diff >= 0 ? "text-[11px] font-semibold text-[#047857]" : "text-[11px] font-semibold text-[#B91C1C]"}>
                  {diff >= 0 ? "+" : "−"}
                  {formatIDR(Math.abs(diff))} ({diffPct >= 0 ? "+" : ""}
                  {diffPct.toFixed(1)}%)
                </p>
              )}
            </div>
            <div className="rounded-xl border border-[#E2E8F0] px-3.5 py-2.5">
              <p className="text-[10.5px] font-semibold tracking-wide text-[#94A3B8] uppercase">{t("Est. profit / unit", "Est. profit / unit")}</p>
              <div className="mt-0.5 [&>div]:text-left">{profitFor ? profitFor(change.newPrice) : profitPreview}</div>
            </div>
          </div>

          {step !== "done" ? (
            <div>
              <div className="mb-2 flex items-center justify-between">
                <p className="text-[12.5px] font-bold text-[#0F172A]">
                  {t("Publish ke marketplace", "Publish to marketplaces")}
                  {publishableIds.length > 0 && (
                    <span className="ml-1.5 font-normal text-[#64748B]">
                      {t("{n}/{m} dipilih", "{n}/{m} selected", { n: chosen.length, m: publishableIds.length })}
                    </span>
                  )}
                </p>
                {publishableIds.length > 1 && (
                  <button
                    type="button"
                    onClick={() => setPicked(allPicked ? [] : publishableIds)}
                    className="text-[11.5px] font-semibold text-[#007AFF] hover:underline"
                  >
                    {allPicked ? t("Kosongkan", "Clear") : t("Pilih semua", "Select all")}
                  </button>
                )}
              </div>
              {targetsQuery.isLoading ? (
                <p className="flex items-center gap-1.5 rounded-lg bg-[#F8FAFC] px-3 py-2.5 text-[12px] text-[#64748B]">
                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                  {t("Memuat listing marketplace…", "Loading marketplace listings…")}
                </p>
              ) : noAccess ? (
                <p className="rounded-lg bg-[#FFFBEB] px-3 py-2.5 text-[11.5px] text-[#92400E]">
                  {t(
                    "Publish harga ke marketplace membutuhkan modul PROViO Growth atau Finance. Harga tetap disimpan di PROViO.",
                    "Publishing prices to marketplaces needs the PROViO Growth or Finance module. The price is still saved in PROViO.",
                  )}
                </p>
              ) : targets.length === 0 ? (
                <p className="rounded-lg bg-[#F8FAFC] px-3 py-2.5 text-[11.5px] text-[#64748B]">
                  {t("SKU ini belum punya listing marketplace. Harga hanya disimpan di PROViO.", "This SKU has no marketplace listing yet. The price is saved in PROViO only.")}
                </p>
              ) : (
                <div className="max-h-[42vh] space-y-2.5 overflow-y-auto pr-0.5">
                  {groups.map((g) => {
                    const ids = g.items.filter(publishable).map((x) => x.id);
                    const picked = ids.filter((id) => chosen.includes(id)).length;
                    const allIn = ids.length > 0 && picked === ids.length;
                    return (
                      <section key={g.key} className="overflow-hidden rounded-xl border border-[#E2E8F0]">
                        <div className="flex items-center gap-2 border-b border-[#F1F5F9] bg-[#F8FAFC] px-3 py-1.5">
                          <ChannelBadge channel={g.channel} className="h-5 w-5 shrink-0 rounded" />
                          <span className="text-[12.5px] font-bold text-[#0F172A]">{channelLabel(g.key, g.channel)}</span>
                          <span className="text-[11px] text-[#64748B]">
                            {t("{n} listing", g.items.length === 1 ? "{n} listing" : "{n} listings", { n: g.items.length })}
                            {ids.length > 0 ? ` · ${t("{p} dipilih", "{p} selected", { p: picked })}` : ""}
                          </span>
                          {ids.length > 1 && (
                            <button
                              type="button"
                              onClick={() => setPicked(allIn ? chosen.filter((id) => !ids.includes(id)) : [...new Set([...chosen, ...ids])])}
                              className="ml-auto text-[11px] font-semibold text-[#007AFF] hover:underline"
                            >
                              {allIn ? t("Kosongkan", "Clear") : t("Pilih semua", "Select all")}
                            </button>
                          )}
                        </div>
                        <ul className="divide-y divide-[#F1F5F9]">
                          {g.items.map((x) => {
                            const ok = publishable(x);
                            return (
                              <li key={x.id}>
                                <label
                                  className={
                                    ok
                                      ? "grid cursor-pointer grid-cols-[auto_1fr_auto] items-center gap-3 px-3 py-2 hover:bg-[#F8FAFC]"
                                      : "grid cursor-not-allowed grid-cols-[auto_1fr_auto] items-center gap-3 px-3 py-2 opacity-60"
                                  }
                                >
                                  <input
                                    type="checkbox"
                                    disabled={!ok}
                                    checked={ok && chosen.includes(x.id)}
                                    onChange={(e) => setPicked(e.target.checked ? [...chosen, x.id] : chosen.filter((id) => id !== x.id))}
                                    className="h-4 w-4 rounded accent-[#007AFF]"
                                  />
                                  <span className="min-w-0">
                                    <span className="block truncate text-[12.5px] font-semibold text-[#0F172A]">{x.shop_name}</span>
                                    <span className="block truncate text-[11px] text-[#64748B]">{x.variant_name || x.external_sku}</span>
                                  </span>
                                  <span className="text-right">
                                    {ok ? (
                                      <span className="flex items-center justify-end gap-1.5 font-mono text-[11.5px]">
                                        <span className="text-[#94A3B8] line-through">{formatIDR(x.price)}</span>
                                        <ArrowRight className="h-3 w-3 text-[#CBD5E1]" />
                                        <span className="font-semibold text-[#007AFF]">{formatIDR(change.newPrice)}</span>
                                      </span>
                                    ) : (
                                      <>
                                        <span className="block font-mono text-[11.5px] text-[#475569]">{formatIDR(x.price)}</span>
                                        <span className="block text-[10px] font-semibold text-[#B45309]">
                                          {!x.connected ? t("Belum terhubung", "Not connected") : t("Belum didukung", "Not supported")}
                                        </span>
                                      </>
                                    )}
                                  </span>
                                </label>
                              </li>
                            );
                          })}
                        </ul>
                      </section>
                    );
                  })}
                </div>
              )}
              {chosen.length > 0 && (
                <p className="mt-2.5 flex items-start gap-2 rounded-lg bg-[#FFFBEB] px-3 py-2 text-[11.5px] text-[#92400E]">
                  <AlertTriangle className="mt-px h-3.5 w-3.5 shrink-0" />
                  {t(
                    "Harga di {n} listing marketplace akan langsung berubah dan terlihat pembeli.",
                    "The price of {n} marketplace listing(s) changes right away and is visible to buyers.",
                    { n: chosen.length },
                  )}
                </p>
              )}
              {saveError && <p className="mt-2.5 rounded-lg bg-[#FEF2F2] px-3 py-2 text-[12px] font-semibold text-[#B91C1C]">{saveError}</p>}
            </div>
          ) : (
            <div className="space-y-2">
              <p className="flex items-center gap-2 rounded-lg bg-[#F0FDF4] px-3 py-2 text-[12.5px] font-semibold text-[#15803D]">
                <CheckCircle2 className="h-4 w-4 shrink-0" />
                {t("Harga jual di PROViO tersimpan.", "The selling price is saved in PROViO.")}
              </p>
              {pushError && (
                <p className="flex items-start gap-2 rounded-lg bg-[#FEF2F2] px-3 py-2 text-[12px] font-semibold text-[#B91C1C]">
                  <XCircle className="mt-px h-4 w-4 shrink-0" />
                  {t("Publish ke marketplace gagal", "Publishing to the marketplaces failed")}: {pushError}
                </p>
              )}
              {results.length > 0 && (
                <div className="rounded-xl border border-[#E2E8F0]">
                  <p className="border-b border-[#F1F5F9] px-3 py-1.5 text-[11.5px] font-semibold text-[#475569]">
                    {t("Publish: {ok} dari {n} listing berhasil", "Publish: {ok} of {n} listings succeeded", { ok: okCount, n: results.length })}
                  </p>
                  <ul className="max-h-40 divide-y divide-[#F1F5F9] overflow-y-auto">
                    {sortedResults.map((r) => (
                      <li key={r.id} className="flex items-start gap-2 px-3 py-1.5 text-[12px]">
                        {r.ok ? (
                          <CheckCircle2 className="mt-px h-3.5 w-3.5 shrink-0 text-[#15803D]" />
                        ) : (
                          <XCircle className="mt-px h-3.5 w-3.5 shrink-0 text-[#B91C1C]" />
                        )}
                        <span className="min-w-0">
                          <span className="font-semibold text-[#0F172A]">{nameOf(r.id)}</span>
                          <span className={r.ok ? "block text-[11px] text-[#15803D]" : "block text-[11px] text-[#B91C1C]"}>
                            {r.ok ? t("Harga terkirim", "Price sent") : r.error}
                          </span>
                        </span>
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </div>
          )}
        </div>

        {/* Footer */}
        <div className="flex flex-col-reverse gap-2 border-t border-[#F1F5F9] bg-[#F8FAFC] px-5 py-3 sm:flex-row sm:justify-end">
          {step === "done" ? (
            <button type="button" onClick={onClose} className="h-9 rounded-lg bg-[#007AFF] px-5 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]">
              {t("Selesai", "Done")}
            </button>
          ) : (
            <>
              <button
                type="button"
                onClick={onClose}
                disabled={step === "saving"}
                className="h-9 rounded-lg border border-[#CBD5E1] bg-white px-4 text-[12.5px] font-semibold text-[#334155] hover:bg-[#F1F5F9] disabled:opacity-50"
              >
                {t("Batal", "Cancel")}
              </button>
              <button
                type="button"
                onClick={() => void confirm()}
                disabled={step === "saving" || targetsQuery.isLoading || !priceValid}
                className="inline-flex h-9 items-center justify-center gap-1.5 rounded-lg bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
              >
                {step === "saving" && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
                {chosen.length > 0
                  ? t("Simpan & Publish ke {n} listing", "Save & Publish to {n} listing(s)", { n: chosen.length })
                  : t("Simpan di PROViO", "Save in PROViO")}
              </button>
            </>
          )}
        </div>
      </div>
    </div>,
    document.body,
  );
}
