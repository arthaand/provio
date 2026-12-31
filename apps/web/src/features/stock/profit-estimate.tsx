"use client";

import { useQuery } from "@tanstack/react-query";
import { ChevronDown, Megaphone } from "lucide-react";
import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { api } from "@/lib/api/client";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";
import type { MarketplaceChannel } from "./marketplace-media";

/**
 * Profit estimate of a new product per marketplace: selling price − HPP −
 * marketplace fees (each marketplace charges differently) − ads at a simulated
 * ROAS − other costs of the store's Cost Management (per order, % of sales and
 * its fixed costs shared over the units sold). Shopee starts from the store's
 * real rates of the last 30 days in PROViO Finance; a marketplace without data
 * starts from editable defaults.
 */

export type FeeModel = {
  adminPct: number; // biaya administrasi / komisi platform, % of the price
  servicePct: number; // biaya layanan (program gratis ongkir, promo, affiliate), %
  transactionPct: number; // biaya transaksi / pembayaran, %
  perOrder: number; // biaya proses pesanan & ongkir ditanggung, Rp per order
  source: "FINANCE" | "DEFAULT";
};

/** Starting rates when PROViO Finance has no data of the marketplace; the seller edits them. */
const DEFAULT_FEES: Record<MarketplaceChannel, Omit<FeeModel, "source">> = {
  SHOPEE: { adminPct: 8, servicePct: 4, transactionPct: 0, perOrder: 1250 },
  TIKTOK_SHOP: { adminPct: 8, servicePct: 4, transactionPct: 0, perOrder: 0 },
};

const PPN = 0.11; // on ad spend

const CHANNEL_NAME: Record<MarketplaceChannel, string> = {
  SHOPEE: "Shopee",
  TIKTOK_SHOP: "TikTok Shop",
};

type CalcRates = {
  commission: number;
  service: number;
  transaction: number;
  affiliate: number;
  program: number;
  processing_per_order: number;
  shipping_per_order: number;
  return_shipping_per_order: number;
  roas: number;
};

/** Other costs from Cost Management (PROViO Finance), the same for every marketplace. */
export type OtherCosts = {
  perOrder: number; // Rp per order
  pct: number; // % of the selling price
  fixedPerUnit: number; // fixed costs per month ÷ units sold per month
  loaded: boolean; // false when Finance had no data
};

const NO_OTHER_COSTS: OtherCosts = {
  perOrder: 0,
  pct: 0,
  fixedPerUnit: 0,
  loaded: false,
};

export type ProfitLine = {
  fees: number;
  other: number;
  ads: number;
  profit: number;
  pct: number;
};

const otherCostOf = (price: number, o: OtherCosts) => o.perOrder + (price * o.pct) / 100 + o.fixedPerUnit;

/** Profit of one unit sold in one order. */
export function estimateProfit(price: number, hpp: number, fee: FeeModel, roas: number | null, other: OtherCosts = NO_OTHER_COSTS): ProfitLine {
  const fees = (price * (fee.adminPct + fee.servicePct + fee.transactionPct)) / 100 + fee.perOrder;
  const otherCost = otherCostOf(price, other);
  const ads = roas && roas > 0 ? (price / roas) * (1 + PPN) : 0;
  const profit = price - hpp - fees - otherCost - ads;
  return {
    fees,
    other: otherCost,
    ads,
    profit,
    pct: price > 0 ? (profit / price) * 100 : 0,
  };
}

/** The ROAS at which a unit makes no profit, or null when no ROAS can save it. */
export function breakEvenRoas(price: number, hpp: number, fee: FeeModel, other: OtherCosts = NO_OTHER_COSTS): number | null {
  const r = estimateProfit(price, hpp, fee, null, other);
  const room = price - hpp - r.fees - r.other;
  return room > 0 ? (price * (1 + PPN)) / room : null;
}

/** Fee settings per marketplace and the ad simulation, shared by the form and the estimate table. */
export function useProfitModel(channels: MarketplaceChannel[]) {
  const ratesQuery = useQuery({
    queryKey: ["product-form-fee-rates"],
    queryFn: () =>
      api<{
        store: CalcRates;
        costs?: {
          per_order: number;
          percentage: number;
          fixed_per_month: number;
          units_per_month: number;
        };
      }>("/finance/calculator-defaults"),
    // 30-day rates move slowly and cost a Finance breakdown on the server
    // (cached there for 10 minutes): no refetch on every focus.
    staleTime: 15 * 60_000,
    refetchOnWindowFocus: false,
    retry: false,
  });
  const [fees, setFees] = useState<Partial<Record<MarketplaceChannel, FeeModel>>>({});
  // Ads per marketplace: each runs its own campaigns at its own ROAS.
  const [ads, setAdsState] = useState<Partial<Record<MarketplaceChannel, { on: boolean; roas: number }>>>({});
  const [defaultRoas, setDefaultRoas] = useState(8);

  // Every selected marketplace gets rates once: Shopee from Finance when it has data.
  const store = ratesQuery.data?.store;
  const channelKey = channels.join(",");
  useEffect(() => {
    if (ratesQuery.isLoading) return;
    setFees((prev) => {
      const next = { ...prev };
      for (const ch of channelKey ? (channelKey.split(",") as MarketplaceChannel[]) : []) {
        if (next[ch]) continue;
        if (ch === "SHOPEE" && store && store.commission > 0) {
          next[ch] = {
            adminPct: Math.round(store.commission * 10000) / 100,
            servicePct: Math.round((store.service + store.program + store.affiliate) * 10000) / 100,
            transactionPct: Math.round(store.transaction * 10000) / 100,
            perOrder: Math.round(store.processing_per_order + store.shipping_per_order + store.return_shipping_per_order),
            source: "FINANCE",
          };
        } else {
          next[ch] = { ...DEFAULT_FEES[ch], source: "DEFAULT" };
        }
      }
      return next;
    });
  }, [channelKey, ratesQuery.isLoading, store]);

  // The store's own ROAS is the starting point of the slider.
  useEffect(() => {
    if (store && store.roas > 0) setDefaultRoas(Math.min(30, Math.max(1, Math.round(store.roas * 2) / 2)));
  }, [store]);

  const c = ratesQuery.data?.costs;
  const other: OtherCosts = c
    ? {
        perOrder: Math.round(c.per_order),
        pct: Math.round(c.percentage * 10000) / 100,
        fixedPerUnit: c.units_per_month > 0 ? Math.round(c.fixed_per_month / c.units_per_month) : 0,
        loaded: c.per_order > 0 || c.percentage > 0 || c.fixed_per_month > 0,
      }
    : NO_OTHER_COSTS;

  return {
    fees,
    other,
    setFee: (ch: MarketplaceChannel, patch: Partial<FeeModel>) =>
      setFees((prev) => ({
        ...prev,
        [ch]: {
          ...(prev[ch] ?? { ...DEFAULT_FEES[ch], source: "DEFAULT" }),
          ...patch,
        },
      })),
    adsOf: (ch: MarketplaceChannel) => ads[ch] ?? { on: false, roas: defaultRoas },
    setAds: (ch: MarketplaceChannel, patch: Partial<{ on: boolean; roas: number }>) =>
      setAdsState((prev) => ({ ...prev, [ch]: { ...(prev[ch] ?? { on: false, roas: defaultRoas }), ...patch } })),
    /** The ROAS to charge on the marketplace, or null without ads. */
    roasFor: (ch: MarketplaceChannel) => {
      const a = ads[ch];
      return a?.on ? a.roas : null;
    },
  };
}

export type ProfitModel = ReturnType<typeof useProfitModel>;

/** A small badge per marketplace for a variant row. */
export function VariantProfitBadges({
  price,
  hpp,
  channels,
  model,
}: {
  price: number;
  hpp: number;
  channels: MarketplaceChannel[];
  model: ProfitModel;
}) {
  const { t } = useLocale();
  if (price <= 0) return null;
  if (channels.length === 0) {
    return (
      <span className="rounded-md bg-[#F1F5F9] px-2 py-0.5 text-[11px] font-semibold text-[#64748B]">
        {t("Pilih marketplace untuk melihat estimasi profit", "Pick a marketplace to see the profit estimate")}
      </span>
    );
  }
  return (
    <>
      {channels.map((ch) => {
        const fee = model.fees[ch];
        if (!fee) return null;
        const r = estimateProfit(price, hpp, fee, model.roasFor(ch), model.other);
        return (
          <span
            key={ch}
            title={t("Setelah potongan marketplace, biaya lain{ads}", "After marketplace fees, other costs{ads}", {
              ads: model.roasFor(ch)
                ? t(" dan iklan ROAS {r}x", " and ads at ROAS {r}x", {
                    r: model.roasFor(ch) ?? 0,
                  })
                : "",
            })}
            className={
              r.profit <= 0
                ? "inline-flex items-center gap-1 rounded-md bg-[#FEF2F2] px-2 py-0.5 text-[11px] font-semibold text-[#B91C1C]"
                : r.pct >= 15
                  ? "inline-flex items-center gap-1 rounded-md bg-[#ECFDF5] px-2 py-0.5 text-[11px] font-semibold text-[#065F46]"
                  : "inline-flex items-center gap-1 rounded-md bg-[#FFFBEB] px-2 py-0.5 text-[11px] font-semibold text-[#B45309]"
            }
          >
            <ChannelBadge channel={CHANNEL_NAME[ch]} className="h-3.5 w-3.5 rounded" />
            {t("Est. profit", "Est. profit")} {r.pct.toFixed(1)}% ({formatIDR(Math.round(r.profit))})
          </span>
        );
      })}
    </>
  );
}

const numInput =
  "h-7 w-full rounded-md border border-[#CBD5E1] bg-white px-1.5 text-right font-mono text-[11.5px] focus:border-[#007AFF] focus:outline-none";

const fmtPct = (v: number) => `${Math.round(v * 100) / 100}%`;

/** Estimated profit per variant and marketplace, with the ad simulation; fee details fold away. */
export function ProfitEstimatePanel({
  variants,
  channels,
  model,
}: {
  variants: { label: string; price: number; hpp: number }[];
  channels: MarketplaceChannel[];
  model: ProfitModel;
}) {
  const { t } = useLocale();
  const priced = useMemo(() => variants.filter((v) => v.price > 0), [variants]);
  const [editing, setEditing] = useState<MarketplaceChannel | null>(null);
  if (channels.length === 0) return null;
  const o = model.other;

  return (
    <div className="mt-4 rounded-xl border border-[#E2E8F0] bg-white p-3.5">
      <div>
        <h3 className="text-[13px] font-bold text-[#0F172A]">{t("Estimasi Profit per Marketplace", "Profit Estimate per Marketplace")}</h3>
      </div>

      {priced.length === 0 ? (
        <p className="mt-2 text-[12px] text-[#64748B]">
          {t("Isi harga jual variasi untuk melihat estimasi.", "Fill in a variant's selling price to see the estimate.")}
        </p>
      ) : (
        <div className="mt-3 grid grid-cols-1 gap-2.5 md:grid-cols-2">
          {channels.map((ch) => {
            const fee = model.fees[ch];
            if (!fee) return null;
            const feePct = fee.adminPct + fee.servicePct + fee.transactionPct;
            const field = (key: "adminPct" | "servicePct" | "transactionPct" | "perOrder", label: string) => (
              <label className="block">
                <span className="mb-0.5 block text-[10px] font-semibold text-[#64748B]">{label}</span>
                <input
                  type="number"
                  min={0}
                  step={key === "perOrder" ? 50 : 0.1}
                  value={fee[key]}
                  onChange={(e) =>
                    model.setFee(ch, {
                      [key]: Math.max(0, Number(e.target.value) || 0),
                    })
                  }
                  className={numInput}
                />
              </label>
            );
            return (
              <div key={ch} className="rounded-lg border border-[#E2E8F0] p-2.5">
                <div className="mb-1.5 flex items-center gap-2">
                  <ChannelBadge channel={CHANNEL_NAME[ch]} className="h-5 w-5 rounded-md" />
                  <span className="text-[12.5px] font-bold text-[#0F172A]">{CHANNEL_NAME[ch]}</span>
                  <span
                    className={fee.source === "FINANCE" ? "text-[10.5px] font-semibold text-[#047857]" : "text-[10.5px] font-semibold text-[#B45309]"}
                  >
                    {fee.source === "FINANCE" ? t("tarif riil 30 hari", "real 30-day rates") : t("tarif perkiraan", "estimated rates")}
                  </span>
                </div>

                <ul className="divide-y divide-[#F1F5F9]">
                  {priced.map((v) => {
                    const r = estimateProfit(v.price, v.hpp, fee, model.roasFor(ch), o);
                    const be = breakEvenRoas(v.price, v.hpp, fee, o);
                    const tip = [
                      `${t("Harga jual", "Price")} ${formatIDR(v.price)}`,
                      `HPP −${formatIDR(v.hpp)}`,
                      `${t("Potongan marketplace", "Marketplace fees")} −${formatIDR(Math.round(r.fees))}`,
                      `${t("Biaya lain", "Other costs")} −${formatIDR(Math.round(r.other))}`,
                      ...(r.ads > 0 ? [`${t("Iklan", "Ads")} −${formatIDR(Math.round(r.ads))}`] : []),
                      be
                        ? t("ROAS impas {r}x", "Break-even ROAS {r}x", {
                            r: be.toFixed(1),
                          })
                        : t("Rugi tanpa iklan", "Loss without ads"),
                    ].join("\n");
                    const good = r.profit > 0;
                    return (
                      <li key={v.label} title={tip} className="flex items-baseline justify-between gap-2 py-1.5">
                        <span className="min-w-0 truncate text-[12px] text-[#334155]">{v.label}</span>
                        <span className="shrink-0 text-right">
                          <span
                            className={good ? "font-mono text-[14px] font-bold text-[#047857]" : "font-mono text-[14px] font-bold text-[#B91C1C]"}
                          >
                            {formatIDR(Math.round(r.profit))}
                          </span>
                          <span
                            className={good ? "ml-1.5 text-[11px] font-semibold text-[#047857]" : "ml-1.5 text-[11px] font-semibold text-[#B91C1C]"}
                          >
                            {r.pct.toFixed(1)}%
                          </span>
                        </span>
                      </li>
                    );
                  })}
                </ul>

                <div className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-[10.5px] text-[#64748B]">
                  <span>
                    {t("Potongan", "Fees")} {fmtPct(feePct)}
                    {fee.perOrder > 0 ? ` + ${formatIDR(fee.perOrder)}` : ""}
                  </span>
                  <span aria-hidden>·</span>
                  <span>
                    {t("Biaya lain", "Other costs")}{" "}
                    {o.loaded ? (
                      [
                        o.pct > 0 ? fmtPct(o.pct) : "",
                        o.perOrder > 0 ? formatIDR(o.perOrder) : "",
                        o.fixedPerUnit > 0
                          ? t("{v}/unit tetap", "{v}/unit fixed", {
                              v: formatIDR(o.fixedPerUnit),
                            })
                          : "",
                      ]
                        .filter(Boolean)
                        .join(" + ")
                    ) : (
                      <Link href="/finance/costs" className="font-semibold text-[#007AFF] hover:underline">
                        {t("belum diatur", "not set")}
                      </Link>
                    )}
                  </span>
                  <button
                    type="button"
                    onClick={() => setEditing((cur) => (cur === ch ? null : ch))}
                    aria-expanded={editing === ch}
                    className="ml-auto inline-flex items-center gap-0.5 font-semibold text-[#007AFF] hover:underline"
                  >
                    {t("Ubah potongan", "Edit fees")}
                    <ChevronDown className={editing === ch ? "h-3 w-3 rotate-180" : "h-3 w-3"} />
                  </button>
                </div>
                {editing === ch && (
                  <div className="mt-2 grid grid-cols-4 gap-1.5 rounded-md bg-[#F8FAFC] p-2">
                    {field("adminPct", t("Admin %", "Admin %"))}
                    {field("servicePct", t("Layanan %", "Service %"))}
                    {field("transactionPct", t("Transaksi %", "Transaction %"))}
                    {field("perOrder", t("Per pesanan Rp", "Per order Rp"))}
                  </div>
                )}
                <div className="mt-2 flex flex-wrap items-center gap-2 border-t border-[#F1F5F9] pt-2">
                  <label className="inline-flex cursor-pointer items-center gap-1.5 text-[11.5px] font-semibold text-[#334155]">
                    <input
                      type="checkbox"
                      checked={model.adsOf(ch).on}
                      onChange={(e) => model.setAds(ch, { on: e.target.checked })}
                      className="h-3.5 w-3.5 rounded accent-[#007AFF]"
                    />
                    <Megaphone className="h-3.5 w-3.5 text-[#007AFF]" />
                    {t("Iklan", "Ads")}
                  </label>
                  <input
                    type="range"
                    min={1}
                    max={30}
                    step={0.5}
                    value={model.adsOf(ch).roas}
                    disabled={!model.adsOf(ch).on}
                    onChange={(e) => model.setAds(ch, { roas: Number(e.target.value) })}
                    aria-label={t("ROAS iklan {ch}", "{ch} ad ROAS", { ch: CHANNEL_NAME[ch] })}
                    title={t("Biaya iklan = harga ÷ ROAS + PPN 11%", "Ad cost = price ÷ ROAS + 11% VAT")}
                    className="h-1.5 min-w-[110px] flex-1 accent-[#007AFF] disabled:opacity-40"
                  />
                  <span
                    className={
                      model.adsOf(ch).on
                        ? "w-[72px] text-right font-mono text-[12px] font-bold text-[#0F172A]"
                        : "w-[72px] text-right font-mono text-[12px] text-[#94A3B8]"
                    }
                  >
                    {t("ROAS {r}x", "ROAS {r}x", { r: model.adsOf(ch).roas.toFixed(1) })}
                  </span>
                </div>
              </div>
            );
          })}
        </div>
      )}
      {priced.some((v) => v.hpp <= 0) && (
        <p className="mt-1.5 text-[11px] text-[#B45309]">
          {t("HPP variasi masih kosong, jadi profit terlihat lebih besar.", "A variant's COGS is empty, so the profit looks higher.")}
        </p>
      )}
    </div>
  );
}
