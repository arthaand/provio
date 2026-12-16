"use client";

import {
  AlertTriangle,
  CheckCircle2,
  Loader2,
  Store,
  Upload,
  X,
} from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { createPortal } from "react-dom";
import {
  computePromoNetProfit,
  type CalcDefaults,
} from "@/features/growth/promo-profit-breakdown";
import { rupiah, type Overview } from "@/features/growth/promotions-api";
import { api, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils/format";

export type LosingProductWarning = Overview["warnings"][number];

type PriceTarget = {
  id: string;
  channel: string;
  channel_account_id: string;
  shop_name: string;
  product_name: string;
  variant_name: string;
  external_sku: string;
  external_product_id: string;
  external_variant_id: string;
  image_url: string;
  price: number;
  status: string;
  connected: boolean;
  supported: boolean;
};

export function LosingProductPriceModal({
  warning,
  hpp,
  economics,
  defaults,
  preferredAccountId,
  onClose,
  onUpdated,
}: {
  warning: LosingProductWarning;
  hpp: number | null;
  economics: Overview["economics"];
  defaults?: CalcDefaults;
  preferredAccountId?: string;
  onClose: () => void;
  onUpdated: () => void;
}) {
  const lookupKey = warning.product_id;
  const [targets, setTargets] = useState<PriceTarget[] | null>(null);
  const [loadError, setLoadError] = useState("");
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [price, setPrice] = useState<number>(() => Math.round(warning.safer_price || warning.break_even || warning.price));
  const [step, setStep] = useState<"choose" | "confirm" | "sending" | "done">("choose");
  const [results, setResults] = useState<Array<{ id: string; ok: boolean; error?: string }>>([]);
  const [error, setError] = useState("");

  useEffect(() => {
    let alive = true;
    api<{ items: PriceTarget[] }>("/finance/price-targets", {
      query: { sku: lookupKey },
    })
      .then((body) => {
        if (!alive) return;
        const list = body.items ?? [];
        setTargets(list);
        const eligible = list.filter((t) => t.supported && t.connected && t.status === "ACTIVE");
        const sameShop = preferredAccountId
          ? eligible.filter((t) => t.channel_account_id === preferredAccountId)
          : [];
        setPicked(new Set((sameShop.length > 0 ? sameShop : eligible).map((t) => t.id)));
      })
      .catch((err) => {
        if (alive) setLoadError(errorMessage(err) || "Listing marketplace tidak dapat dimuat");
      });
    return () => {
      alive = false;
    };
  }, [lookupKey, preferredAccountId]);

  const chosen = useMemo(
    () => (targets ?? []).filter((t) => picked.has(t.id)),
    [targets, picked],
  );

  const sim = useMemo(
    () =>
      computePromoNetProfit({
        listPrice: price,
        promoPrice: price,
        hpp: hpp ?? 0,
        qty: 1,
        unitsPerOrder: Math.max(1, defaults?.store?.units_per_order || 1),
        defaults,
        fallbackEconomics: economics,
        includeAds: true,
        includeFixed: true,
      }),
    [price, hpp, defaults, economics],
  );

  const bigChange = chosen.some(
    (t) => t.price > 0 && Math.abs(price - t.price) / t.price > 0.3,
  );

  async function sendUpdate() {
    setStep("sending");
    setError("");
    try {
      const body = await api<{
        price: number;
        results: Array<{ id: string; ok: boolean; error?: string }>;
      }>("/finance/price-update", {
        method: "POST",
        body: {
          sku: lookupKey,
          price,
          target_ids: chosen.map((t) => t.id),
        },
      });
      setResults(body.results ?? []);
      setStep("done");
      if ((body.results ?? []).some((r) => r.ok)) {
        onUpdated();
      }
    } catch (err) {
      setError(errorMessage(err) || "Harga gagal dikirim ke marketplace.");
      setStep("confirm");
    }
  }

  const labelOf = (id: string) => {
    const t = (targets ?? []).find((x) => x.id === id);
    if (!t) return id;
    const variant =
      t.variant_name && t.variant_name !== "Default" ? ` · ${t.variant_name}` : "";
    return `${t.channel} · ${t.shop_name}${variant}`;
  };

  if (typeof document === "undefined") return null;

  return createPortal(
    <div
      className="fixed inset-0 z-[140] flex items-end justify-center bg-slate-950/50 p-0 backdrop-blur-[2px] sm:items-center sm:p-4"
      role="dialog"
      aria-modal="true"
      aria-label="Update harga ke marketplace"
      onClick={() => step !== "sending" && onClose()}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="max-h-[90dvh] w-full max-w-lg overflow-y-auto rounded-t-3xl border border-[#E6ECF5] bg-white shadow-2xl sm:rounded-2xl"
      >
        {/* Header */}
        <div className="flex items-start justify-between gap-3 border-b border-[#EEF2F7] px-5 py-4">
          <div className="min-w-0">
            <h3 className="text-[15px] font-bold text-[#0F172A]">
              {step === "confirm" || step === "sending"
                ? "Konfirmasi Update Harga Marketplace"
                : "Update Harga Produk Rugi ke Marketplace"}
            </h3>
            <p className="mt-0.5 truncate text-[12px] text-[#64748B]">{warning.name}</p>
          </div>
          <button
            type="button"
            onClick={onClose}
            disabled={step === "sending"}
            aria-label="Tutup"
            className="rounded-lg p-1 text-[#64748B] hover:bg-slate-100 disabled:opacity-40"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        {/* Body */}
        <div className="space-y-4 px-5 py-4 text-[12.5px]">
          {step === "choose" && (
            <>
              {/* Quick Price Presets */}
              <div className="grid grid-cols-3 gap-2">
                <button
                  type="button"
                  onClick={() => setPrice(Math.round(warning.price))}
                  className={cn(
                    "rounded-xl border p-2.5 text-left transition",
                    price === Math.round(warning.price)
                      ? "border-rose-400 bg-rose-50"
                      : "border-[#E6ECF5] bg-[#F8FAFC] hover:border-slate-300",
                  )}
                >
                  <span className="block text-[10.5px] text-[#64748B]">Harga Sekarang</span>
                  <span className="mt-0.5 block font-mono text-[12.5px] font-bold text-rose-600 tabular-nums">
                    {rupiah(warning.price)}
                  </span>
                </button>

                <button
                  type="button"
                  onClick={() => setPrice(Math.round(warning.break_even))}
                  className={cn(
                    "rounded-xl border p-2.5 text-left transition",
                    price === Math.round(warning.break_even)
                      ? "border-[#007AFF] bg-[#EBF4FF]"
                      : "border-[#E6ECF5] bg-[#F8FAFC] hover:border-blue-300",
                  )}
                >
                  <span className="block text-[10.5px] text-[#64748B]">Minimal (Impas)</span>
                  <span className="mt-0.5 block font-mono text-[12.5px] font-bold text-[#0F172A] tabular-nums">
                    {rupiah(warning.break_even)}
                  </span>
                </button>

                <button
                  type="button"
                  onClick={() => setPrice(Math.round(warning.safer_price))}
                  className={cn(
                    "rounded-xl border p-2.5 text-left transition",
                    price === Math.round(warning.safer_price)
                      ? "border-emerald-500 bg-emerald-50"
                      : "border-[#E6ECF5] bg-[#F8FAFC] hover:border-emerald-300",
                  )}
                >
                  <span className="block text-[10.5px] text-emerald-700 font-semibold">Disarankan (+10%)</span>
                  <span className="mt-0.5 block font-mono text-[12.5px] font-bold text-emerald-700 tabular-nums">
                    {rupiah(warning.safer_price)}
                  </span>
                </button>
              </div>

              {/* Manual Price Input */}
              <label className="block">
                <span className="text-[11.5px] font-semibold text-[#334155]">Harga Jual Baru</span>
                <span className="mt-1 flex h-10 items-center overflow-hidden rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] focus-within:border-[#007AFF] focus-within:bg-white">
                  <span className="pl-3 text-[12px] font-bold text-[#64748B]">Rp</span>
                  <input
                    type="text"
                    inputMode="numeric"
                    value={price ? price.toLocaleString("id-ID") : ""}
                    onChange={(e) => {
                      const n = parseInt(e.target.value.replace(/[^0-9]/g, ""), 10);
                      setPrice(Number.isNaN(n) ? 0 : n);
                    }}
                    className="h-full min-w-0 flex-1 bg-transparent px-3 text-right font-mono text-[15px] font-bold text-[#0F172A] focus:outline-none"
                  />
                </span>
              </label>

              {/* Live Net Profit Breakdown Preview at New Price */}
              <div
                className={cn(
                  "rounded-xl border p-3 text-[11.5px]",
                  sim.netProfit >= 0
                    ? "border-emerald-200 bg-emerald-50/70"
                    : "border-rose-200 bg-rose-50/70",
                )}
              >
                <div className="flex items-center justify-between font-bold">
                  <span>Estimasi Profit Bersih / unit (setelah semua biaya)</span>
                  <span
                    className={cn(
                      "font-mono text-[13px] tabular-nums",
                      sim.netProfit >= 0 ? "text-emerald-700" : "text-rose-700",
                    )}
                  >
                    {rupiah(sim.netProfitPerUnit)} ({sim.netMarginPct.toFixed(1)}%)
                  </span>
                </div>
                <p className="mt-1 text-[10.5px] text-[#64748B] tabular-nums">
                  HPP {rupiah(sim.cogs)} · Fee Marketplace {rupiah(sim.marketplaceTotal)}
                  {sim.adsWithPPN > 0 ? ` · Iklan ${rupiah(sim.adsWithPPN)}` : ""}
                  {sim.opsOrderAndPct + sim.fixedCostShare > 0
                    ? ` · Operasional & Tetap ${rupiah(sim.opsOrderAndPct + sim.fixedCostShare)}`
                    : ""}
                </p>
              </div>

              {/* Target Marketplace Listings / Variants */}
              <div>
                <p className="mb-1.5 text-[11.5px] font-semibold text-[#334155]">
                  Pilih Listing / Variasi Marketplace yang Diperbarui
                </p>
                {loadError ? (
                  <p className="rounded-xl border border-rose-200 bg-rose-50 p-3 text-[12px] text-rose-700">
                    {loadError}
                  </p>
                ) : targets === null ? (
                  <p className="flex items-center gap-2 py-4 text-[12px] text-[#64748B]">
                    <Loader2 className="h-4 w-4 animate-spin text-[#007AFF]" />
                    Memuat listing marketplace…
                  </p>
                ) : targets.length === 0 ? (
                  <p className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-3 text-[12px] text-[#64748B]">
                    Belum ditemukan listing variasi aktif yang terhubung untuk produk ini.
                  </p>
                ) : (
                  <div className="max-h-52 divide-y divide-[#EEF2F7] overflow-y-auto rounded-xl border border-[#E6ECF5]">
                    {targets.map((t) => {
                      const canPick = t.supported && t.connected;
                      const checked = picked.has(t.id);
                      return (
                        <label
                          key={t.id}
                          className={cn(
                            "flex items-center justify-between gap-3 px-3 py-2.5",
                            canPick ? "cursor-pointer hover:bg-[#F8FAFC]" : "cursor-not-allowed opacity-55",
                          )}
                        >
                          <div className="flex min-w-0 items-center gap-2.5">
                            <input
                              type="checkbox"
                              disabled={!canPick}
                              checked={checked}
                              onChange={(e) => {
                                const next = new Set(picked);
                                if (e.target.checked) next.add(t.id);
                                else next.delete(t.id);
                                setPicked(next);
                              }}
                              className="h-4 w-4 accent-[#007AFF]"
                            />
                            <div className="min-w-0">
                              <p className="truncate text-[12px] font-semibold text-[#0F172A]">
                                {t.variant_name && t.variant_name !== "Default"
                                  ? t.variant_name
                                  : t.product_name || warning.name}
                              </p>
                              <p className="truncate text-[10.5px] text-[#64748B]">
                                <Store className="mr-1 inline h-3 w-3" />
                                {t.channel} · {t.shop_name}
                                {t.external_sku ? ` · ${t.external_sku}` : ""}
                                {!t.connected ? " (Toko terputus)" : !t.supported ? " (Belum didukung)" : ""}
                              </p>
                            </div>
                          </div>
                          <span className="shrink-0 font-mono text-[11.5px] font-semibold text-[#475569] tabular-nums">
                            {rupiah(t.price)}
                          </span>
                        </label>
                      );
                    })}
                  </div>
                )}
              </div>

              <div className="flex items-center justify-end gap-2 pt-1">
                <button
                  type="button"
                  onClick={onClose}
                  className="h-9 rounded-xl border border-[#E2E8F0] bg-white px-3.5 text-[12px] font-semibold text-[#475569] hover:bg-slate-50"
                >
                  Batal
                </button>
                <button
                  type="button"
                  disabled={chosen.length === 0 || price < 100}
                  onClick={() => setStep("confirm")}
                  className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-45"
                >
                  <Upload className="h-3.5 w-3.5" />
                  <span>Lanjut Konfirmasi ({chosen.length})</span>
                </button>
              </div>
            </>
          )}

          {(step === "confirm" || step === "sending") && (
            <div className="space-y-3">
              <div className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-3.5">
                <p className="text-[12px] text-[#64748B]">Harga baru yang akan dikirim ke marketplace:</p>
                <p className="mt-0.5 font-mono text-[20px] font-extrabold text-[#0F172A] tabular-nums">
                  {rupiah(price)}
                </p>
                <p className="mt-1 text-[11.5px] text-[#475569]">
                  Diterapkan ke <strong>{chosen.length}</strong> listing/variasi terpilih.
                </p>
              </div>

              {bigChange && (
                <div className="flex items-start gap-2 rounded-xl border border-amber-200 bg-amber-50 p-3 text-[11.5px] text-amber-800">
                  <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
                  <span>
                    Perubahan harga lebih dari 30% dibanding harga saat ini. Pastikan nominal sudah sesuai sebelum dikirim ke Shopee.
                  </span>
                </div>
              )}

              {error && (
                <p className="rounded-xl border border-rose-200 bg-rose-50 p-3 text-[12px] font-medium text-rose-700">
                  {error}
                </p>
              )}

              <div className="flex items-center justify-end gap-2 pt-1">
                <button
                  type="button"
                  disabled={step === "sending"}
                  onClick={() => setStep("choose")}
                  className="h-9 rounded-xl border border-[#E2E8F0] bg-white px-3.5 text-[12px] font-semibold text-[#475569] hover:bg-slate-50 disabled:opacity-45"
                >
                  Kembali
                </button>
                <button
                  type="button"
                  disabled={step === "sending"}
                  onClick={() => void sendUpdate()}
                  className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
                >
                  {step === "sending" ? (
                    <Loader2 className="h-3.5 w-3.5 animate-spin" />
                  ) : (
                    <Upload className="h-3.5 w-3.5" />
                  )}
                  <span>{step === "sending" ? "Mengirim ke Marketplace…" : "Update Harga Sekarang"}</span>
                </button>
              </div>
            </div>
          )}

          {step === "done" && (
            <div className="space-y-3">
              <ul className="divide-y divide-[#EEF2F7] rounded-xl border border-[#E6ECF5]">
                {results.map((r) => (
                  <li key={r.id} className="flex items-start justify-between gap-3 px-3.5 py-2.5 text-[12px]">
                    <span className="font-medium text-[#0F172A]">{labelOf(r.id)}</span>
                    {r.ok ? (
                      <span className="inline-flex shrink-0 items-center gap-1 font-semibold text-emerald-700">
                        <CheckCircle2 className="h-3.5 w-3.5" /> Berhasil ({rupiah(price)})
                      </span>
                    ) : (
                      <span className="text-right text-[11.5px] font-medium text-rose-700">
                        {r.error || "Gagal"}
                      </span>
                    )}
                  </li>
                ))}
              </ul>
              <div className="flex justify-end">
                <button
                  type="button"
                  onClick={onClose}
                  className="h-9 rounded-xl bg-[#007AFF] px-4 text-[12px] font-semibold text-white hover:bg-[#0062CC]"
                >
                  Selesai
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>,
    document.body,
  );
}
