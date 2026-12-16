"use client";

import { useQuery } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowRight,
  Calculator,
  Check,
  CheckCircle2,
  ChevronDown,
  Coins,
  Percent,
  Search,
  ShieldCheck,
  Sparkles,
} from "lucide-react";
import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { rupiah, type Overview, type PromoDraft, type PromoProduct } from "@/features/growth/promotions-api";
import { ProductThumb } from "@/features/purchase/ui";
import { api } from "@/lib/api/client";
import { cn, formatNumber } from "@/lib/utils/format";

export type CalcRates = {
  commission: number;
  service: number;
  transaction: number;
  affiliate: number;
  program: number;
  tax: number;
  voucher: number;
  other: number;
  processing_per_order: number;
  shipping_per_order: number;
  return_shipping_per_order: number;
  units_per_order: number;
  roas: number;
  price: number;
  units: number;
  hpp: number;
};

export type CalcDefaults = {
  from: string;
  to: string;
  store: CalcRates;
  product: CalcRates | null;
  costs: {
    per_order: number;
    percentage: number;
    fixed_per_month: number;
    units_per_month: number;
    orders_per_month: number;
  };
  ppn: number;
};

export function useStoreCalcDefaults(enabled = true) {
  return useQuery({
    queryKey: ["growth-promo-calc-defaults"],
    queryFn: () => api<CalcDefaults>("/finance/calculator-defaults"),
    enabled,
    staleTime: 2 * 60_000,
  });
}

export type PromoNetBreakdown = {
  listPrice: number;
  discountAmt: number;
  promoPrice: number;
  qty: number;
  unitsPerOrder: number;
  grossRevenue: number;
  promoDiscountTotal: number;
  netSales: number;
  cogs: number;
  mpCommission: number;
  mpService: number;
  mpTransaction: number;
  mpAffiliateProgram: number;
  mpOtherPct: number;
  mpPerOrderFees: number;
  marketplaceTotal: number;
  adsWithPPN: number;
  opsOrderAndPct: number;
  fixedCostShare: number;
  totalDeductions: number;
  netProfit: number;
  netProfitPerUnit: number;
  netMarginPct: number;
  roiHppPct: number | null;
};

export function computePromoNetProfit({
  listPrice,
  promoPrice,
  hpp,
  qty = 1,
  unitsPerOrder = 1,
  defaults,
  fallbackEconomics,
  includeAds = true,
  includeFixed = true,
}: {
  listPrice: number;
  promoPrice: number;
  hpp: number;
  qty?: number;
  unitsPerOrder?: number;
  defaults?: CalcDefaults;
  fallbackEconomics?: Overview["economics"];
  includeAds?: boolean;
  includeFixed?: boolean;
}): PromoNetBreakdown {
  const safeQty = Math.max(1, qty);
  const safeUpo = Math.max(1, unitsPerOrder);
  const orders = safeQty / safeUpo;
  const cleanList = Math.max(0, listPrice);
  const cleanPromo = Math.max(0, promoPrice);
  const discountPerUnit = Math.max(0, cleanList - cleanPromo);

  const grossRevenue = cleanList * safeQty;
  const promoDiscountTotal = discountPerUnit * safeQty;
  const netSales = cleanPromo * safeQty;
  const cogs = Math.max(0, hpp) * safeQty;

  let mpCommission = 0;
  let mpService = 0;
  let mpTransaction = 0;
  let mpAffiliateProgram = 0;
  let mpOtherPct = 0;
  let mpPerOrderFees = 0;
  let adsWithPPN = 0;
  let opsOrderAndPct = 0;
  let fixedCostShare = 0;

  if (defaults?.store) {
    const s = defaults.store;
    const ppn = defaults.ppn > 0 ? defaults.ppn : 0.11;
    mpCommission = netSales * ((s.commission || 0) / 100);
    mpService = netSales * ((s.service || 0) / 100);
    mpTransaction = netSales * ((s.transaction || 0) / 100);
    mpAffiliateProgram = netSales * (((s.affiliate || 0) + (s.program || 0)) / 100);
    mpOtherPct = netSales * (((s.tax || 0) + (s.voucher || 0) + (s.other || 0)) / 100);
    mpPerOrderFees =
      orders *
      ((s.processing_per_order || 0) +
        (s.shipping_per_order || 0) +
        (s.return_shipping_per_order || 0));

    if (includeAds && s.roas > 0) {
      adsWithPPN = (netSales / s.roas) * (1 + ppn);
    }

    opsOrderAndPct =
      orders * (defaults.costs?.per_order || 0) +
      netSales * ((defaults.costs?.percentage || 0) / 100);

    if (includeFixed && (defaults.costs?.units_per_month || 0) > 0) {
      fixedCostShare =
        ((defaults.costs.fixed_per_month || 0) / defaults.costs.units_per_month) * safeQty;
    }
  } else if (fallbackEconomics) {
    const feeRate = Math.max(0, 1 - fallbackEconomics.payout_rate);
    mpCommission = netSales * feeRate;
    mpPerOrderFees = orders * (fallbackEconomics.fixed_fee || 0);
    opsOrderAndPct = orders * (fallbackEconomics.order_cost || 0);
  }

  const marketplaceTotal =
    mpCommission + mpService + mpTransaction + mpAffiliateProgram + mpOtherPct + mpPerOrderFees;
  const totalDeductions =
    cogs + marketplaceTotal + adsWithPPN + opsOrderAndPct + fixedCostShare;
  const netProfit = netSales - totalDeductions;
  const netProfitPerUnit = netProfit / safeQty;
  const netMarginPct = netSales > 0 ? (netProfit / netSales) * 100 : 0;
  const roiHppPct = cogs > 0 ? (netProfit / cogs) * 100 : null;

  return {
    listPrice: cleanList,
    discountAmt: discountPerUnit,
    promoPrice: cleanPromo,
    qty: safeQty,
    unitsPerOrder: safeUpo,
    grossRevenue,
    promoDiscountTotal,
    netSales,
    cogs,
    mpCommission,
    mpService,
    mpTransaction,
    mpAffiliateProgram,
    mpOtherPct,
    mpPerOrderFees,
    marketplaceTotal,
    adsWithPPN,
    opsOrderAndPct,
    fixedCostShare,
    totalDeductions,
    netProfit,
    netProfitPerUnit,
    netMarginPct,
    roiHppPct,
  };
}

/** Compact expandable / inline breakdown card for PromoEditor & RecommendationCard */
export function PromoDraftNetProfitCard({
  draft,
  products,
  economics,
  defaults,
  isDark = false,
}: {
  draft: PromoDraft;
  products: PromoProduct[];
  economics: Overview["economics"];
  defaults?: CalcDefaults;
  isDark?: boolean;
}) {
  const [showDetails, setShowDetails] = useState(false);
  const [includeAds, setIncludeAds] = useState(true);
  const [includeFixed, setIncludeFixed] = useState(true);

  const selected = useMemo(() => {
    const ids =
      draft.kind === "ADD_ON" && draft.add_on_ids.length > 0
        ? draft.add_on_ids
        : draft.product_ids;
    const byId = new Map(products.map((p) => [p.id, p]));
    const picked = ids.map((id) => byId.get(id)).filter((p): p is PromoProduct => Boolean(p));
    if (picked.length > 0) return picked;
    if (draft.kind === "VOUCHER" || draft.kind === "FOLLOW_PRIZE") {
      return products.filter((p) => p.cost !== null && p.price > 0).slice(0, 10);
    }
    return [];
  }, [draft, products]);

  const summary = useMemo(() => {
    const withHpp = selected.filter((p) => p.cost !== null && p.price > 0);
    if (withHpp.length === 0) return null;

    const avgList = withHpp.reduce((s, p) => s + p.price, 0) / withHpp.length;
    const avgHpp = withHpp.reduce((s, p) => s + (p.cost ?? 0), 0) / withHpp.length;
    const isVoucher = draft.kind === "VOUCHER" || draft.kind === "FOLLOW_PRIZE";
    const isBundle = draft.kind === "BUNDLE";
    const unitsInOrder = isBundle
      ? Math.max(2, draft.min_items || 2)
      : isVoucher && draft.min_spend > avgList && avgList > 0
        ? Math.max(1, Math.ceil(draft.min_spend / avgList))
        : Math.max(1, defaults?.store?.units_per_order || 1);

    let promoUnit = avgList;
    if (draft.kind === "TOP_PICKS") {
      promoUnit = avgList;
    } else if (isVoucher) {
      const orderSub = avgList * unitsInOrder;
      const rawOff =
        draft.percent > 0
          ? Math.min(
              orderSub * (draft.percent / 100),
              draft.max_amount > 0 ? draft.max_amount : Infinity,
            )
          : draft.amount;
      promoUnit = Math.max(0, avgList - rawOff / unitsInOrder);
    } else if (draft.amount > 0) {
      promoUnit = Math.max(0, avgList - (isBundle ? draft.amount / unitsInOrder : draft.amount));
    } else if (draft.percent > 0) {
      promoUnit = avgList * (1 - draft.percent / 100);
    }

    const before = computePromoNetProfit({
      listPrice: avgList,
      promoPrice: avgList,
      hpp: avgHpp,
      qty: unitsInOrder,
      unitsPerOrder: unitsInOrder,
      defaults,
      fallbackEconomics: economics,
      includeAds,
      includeFixed,
    });
    const after = computePromoNetProfit({
      listPrice: avgList,
      promoPrice: promoUnit,
      hpp: avgHpp,
      qty: unitsInOrder,
      unitsPerOrder: unitsInOrder,
      defaults,
      fallbackEconomics: economics,
      includeAds,
      includeFixed,
    });

    const breakEvenLiftPct =
      before.netProfitPerUnit > 0 && after.netProfitPerUnit > 0 && after.netProfitPerUnit < before.netProfitPerUnit
        ? (before.netProfitPerUnit / after.netProfitPerUnit - 1) * 100
        : null;

    return {
      count: withHpp.length,
      missingCount: selected.length - withHpp.length,
      unitsInOrder,
      before,
      after,
      breakEvenLiftPct,
    };
  }, [selected, draft, defaults, economics, includeAds, includeFixed]);

  if (!summary) return null;

  const { before, after, unitsInOrder, breakEvenLiftPct } = summary;
  const profitable = after.netProfit >= 0;
  const muted = isDark ? "text-slate-400" : "text-slate-500";
  const heading = isDark ? "text-slate-100" : "text-slate-900";

  return (
    <div
      className={cn(
        "mt-3.5 overflow-hidden rounded-xl border text-[12px]",
        isDark ? "border-slate-800 bg-slate-950/60" : "border-slate-200/90 bg-slate-50/75",
      )}
    >
      <button
        type="button"
        onClick={() => setShowDetails((v) => !v)}
        className="flex w-full items-center justify-between gap-2 px-3.5 py-2.5 text-left transition hover:opacity-95"
      >
        <div className="flex min-w-0 items-center gap-2">
          <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-lg bg-[#007AFF]/12 text-[#007AFF]">
            <Calculator className="h-3.5 w-3.5" />
          </span>
          <div className="min-w-0">
            <span className={cn("block truncate font-semibold", heading)}>
              Laba Bersih Setelah Semua Biaya
            </span>
            <span className={cn("block truncate text-[10.5px]", muted)}>
              {unitsInOrder > 1 ? `Per pesanan (${Math.round(unitsInOrder)} item)` : "Estimasi per unit"} · Margin {after.netMarginPct.toFixed(1)}%
            </span>
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          <span
            className={cn(
              "rounded-lg px-2.5 py-1 text-[12px] font-bold tabular-nums",
              profitable
                ? isDark
                  ? "bg-emerald-500/15 text-emerald-300"
                  : "bg-emerald-100/90 text-emerald-800"
                : isDark
                  ? "bg-rose-500/15 text-rose-300"
                  : "bg-rose-100 text-rose-800",
            )}
          >
            {rupiah(after.netProfit)}
          </span>
          <ChevronDown
            className={cn("h-3.5 w-3.5 transition-transform", muted, showDetails && "rotate-180")}
          />
        </div>
      </button>

      {showDetails && (
        <div
          className={cn(
            "space-y-2.5 border-t px-3.5 py-3",
            isDark ? "border-slate-800" : "border-slate-200/80",
          )}
        >
          <div className="flex flex-wrap items-center gap-1.5">
            <MiniTogglePill
              active={includeAds}
              onClick={() => setIncludeAds((v) => !v)}
              label="Iklan + PPN"
              isDark={isDark}
            />
            <MiniTogglePill
              active={includeFixed}
              onClick={() => setIncludeFixed((v) => !v)}
              label="Biaya Tetap & Gaji"
              isDark={isDark}
            />
          </div>

          <div className="space-y-1 text-[11.5px] tabular-nums">
            <Row label="Harga Normal" val={rupiah(after.grossRevenue)} muted={muted} heading={heading} />
            {after.promoDiscountTotal > 0 && (
              <Row
                label="Potongan Promo / Diskon"
                val={`−${rupiah(after.promoDiscountTotal)}`}
                tone="amber"
                muted={muted}
                heading={heading}
              />
            )}
            <Row
              label="Penjualan Bersih"
              val={rupiah(after.netSales)}
              bold
              muted={muted}
              heading={heading}
            />
            <div className={cn("my-1.5 border-t border-dashed", isDark ? "border-slate-800" : "border-slate-200")} />
            <Row label="HPP (Modal Produk)" val={`−${rupiah(after.cogs)}`} tone="deduct" muted={muted} heading={heading} />
            <Row
              label="Biaya Marketplace Shopee"
              hint={
                defaults?.store
                  ? `Komisi ${defaults.store.commission.toFixed(1)}% · Layanan ${defaults.store.service.toFixed(1)}% · Transaksi ${defaults.store.transaction.toFixed(1)}%`
                  : undefined
              }
              val={`−${rupiah(after.marketplaceTotal)}`}
              tone="deduct"
              muted={muted}
              heading={heading}
            />
            {includeAds && after.adsWithPPN > 0 && (
              <Row
                label="Alokasi Iklan + PPN 11%"
                val={`−${rupiah(after.adsWithPPN)}`}
                tone="deduct"
                muted={muted}
                heading={heading}
              />
            )}
            {after.opsOrderAndPct > 0 && (
              <Row
                label="Kemasan & Biaya Per Pesanan"
                val={`−${rupiah(after.opsOrderAndPct)}`}
                tone="deduct"
                muted={muted}
                heading={heading}
              />
            )}
            {includeFixed && after.fixedCostShare > 0 && (
              <Row
                label="Alokasi Gaji & Biaya Tetap"
                val={`−${rupiah(after.fixedCostShare)}`}
                tone="deduct"
                muted={muted}
                heading={heading}
              />
            )}
          </div>

          <div
            className={cn(
              "flex flex-wrap items-center justify-between gap-2 rounded-xl border px-3 py-2",
              profitable
                ? isDark
                  ? "border-emerald-500/25 bg-emerald-950/35"
                  : "border-emerald-200 bg-emerald-50/90"
                : isDark
                  ? "border-rose-500/25 bg-rose-950/35"
                  : "border-rose-200 bg-rose-50/90",
            )}
          >
            <div>
              <p className={cn("text-[11.5px] font-bold", heading)}>
                Laba Bersih Akhir{" "}
                <span className={cn("font-normal", muted)}>
                  (Normal {rupiah(before.netProfit)})
                </span>
              </p>
              <p className={cn("text-[10.5px]", muted)}>
                {after.roiHppPct !== null ? `ROI HPP ${after.roiHppPct.toFixed(1)}%` : "Margin bersih"}
                {breakEvenLiftPct !== null
                  ? ` · Impas di +${Math.ceil(breakEvenLiftPct)}% volume`
                  : ""}
              </p>
            </div>
            <p
              className={cn(
                "text-[14px] font-extrabold tabular-nums",
                profitable
                  ? isDark
                    ? "text-emerald-300"
                    : "text-emerald-700"
                  : isDark
                    ? "text-rose-300"
                    : "text-rose-700",
              )}
            >
              {rupiah(after.netProfit)}
            </p>
          </div>
        </div>
      )}
    </div>
  );
}

/** Dedicated interactive Simulator Tab ("Kalkulasi Profit & Biaya") inside /growth/promotions */
export function PromoProfitSimulatorPanel({
  overview,
  isDark,
  onCreatePromoFromSim,
}: {
  overview: Overview;
  isDark: boolean;
  onCreatePromoFromSim: (draft: Partial<PromoDraft> & { kind: "DISCOUNT" | "BUNDLE" | "VOUCHER" }) => void;
}) {
  const defaultsQuery = useStoreCalcDefaults(true);
  const defaults = defaultsQuery.data;

  const [productSort, setProductSort] = useState<"BEST" | "DEAD">("BEST");
  const [search, setSearch] = useState("");
  const [discountMode, setDiscountMode] = useState<"PCT" | "IDR">("PCT");
  const [discountVal, setDiscountVal] = useState<number>(10);
  const [qtyPerOrder, setQtyPerOrder] = useState<number>(1);
  const [targetMonthlyUnits, setTargetMonthlyUnits] = useState<number>(30);
  const [includeAds, setIncludeAds] = useState(true);
  const [includeFixed, setIncludeFixed] = useState(true);

  const sortedProducts = useMemo(() => {
    const list = [...overview.products];
    if (productSort === "DEAD") {
      const valOf = (p: PromoProduct) => p.stock * (p.cost && p.cost > 0 ? p.cost : p.price);
      const isDead = (p: PromoProduct) => p.stock > 0 && p.units_30d === 0;
      return list.sort(
        (a, b) =>
          Number(isDead(b)) - Number(isDead(a)) ||
          valOf(b) - valOf(a) ||
          Number(b.cost !== null) - Number(a.cost !== null),
      );
    }
    return list.sort(
      (a, b) => Number(b.cost !== null) - Number(a.cost !== null) || b.units_30d - a.units_30d,
    );
  }, [overview.products, productSort]);

  const [selectedId, setSelectedId] = useState<string>(() => sortedProducts[0]?.id ?? "");

  useEffect(() => {
    if (!selectedId && sortedProducts[0]) {
      setSelectedId(sortedProducts[0].id);
    }
  }, [selectedId, sortedProducts]);

  const activeProduct = useMemo(
    () =>
      overview.products.find((p) => p.id === selectedId) ??
      sortedProducts[0] ??
      null,
    [overview.products, sortedProducts, selectedId],
  );

  const filteredProducts = useMemo(() => {
    const q = search.trim().toLowerCase();
    const base = q
      ? sortedProducts.filter((p) => `${p.name} ${p.sku}`.toLowerCase().includes(q))
      : sortedProducts;
    return base.slice(0, 35);
  }, [sortedProducts, search]);

  const listPrice = activeProduct?.price ?? defaults?.store?.price ?? 100_000;
  const hpp = activeProduct?.cost ?? defaults?.store?.hpp ?? 0;
  const promoPrice =
    discountMode === "PCT"
      ? Math.max(0, Math.round(listPrice * (1 - Math.min(95, Math.max(0, discountVal)) / 100)))
      : Math.max(0, listPrice - Math.max(0, discountVal));

  const effectiveDiscountPct =
    listPrice > 0 ? Math.max(0, ((listPrice - promoPrice) / listPrice) * 100) : 0;

  const normalOrder = computePromoNetProfit({
    listPrice,
    promoPrice: listPrice,
    hpp,
    qty: qtyPerOrder,
    unitsPerOrder: qtyPerOrder,
    defaults,
    fallbackEconomics: overview.economics,
    includeAds,
    includeFixed,
  });

  const promoOrder = computePromoNetProfit({
    listPrice,
    promoPrice,
    hpp,
    qty: qtyPerOrder,
    unitsPerOrder: qtyPerOrder,
    defaults,
    fallbackEconomics: overview.economics,
    includeAds,
    includeFixed,
  });

  // Compute break-even max safe discount % (where netProfit >= 0)
  const maxSafeDiscount = useMemo(() => {
    if (listPrice <= 0 || hpp <= 0) return null;
    let bestPct = 0;
    let minPrice = listPrice;
    for (let pct = 0; pct <= 85; pct++) {
      const candidatePrice = Math.round(listPrice * (1 - pct / 100));
      const res = computePromoNetProfit({
        listPrice,
        promoPrice: candidatePrice,
        hpp,
        qty: qtyPerOrder,
        unitsPerOrder: qtyPerOrder,
        defaults,
        fallbackEconomics: overview.economics,
        includeAds,
        includeFixed,
      });
      if (res.netProfit >= 0) {
        bestPct = pct;
        minPrice = candidatePrice;
      } else {
        break;
      }
    }
    return { pct: bestPct, minPrice };
  }, [listPrice, hpp, qtyPerOrder, defaults, overview.economics, includeAds, includeFixed]);

  const monthlyProjectedProfit = promoOrder.netProfitPerUnit * Math.max(1, targetMonthlyUnits);
  const normalMonthlyProfit = normalOrder.netProfitPerUnit * Math.max(1, activeProduct?.units_30d || targetMonthlyUnits);
  const breakEvenUnits =
    promoOrder.netProfitPerUnit > 0 && normalOrder.netProfitPerUnit > 0
      ? Math.ceil(
          ((activeProduct?.units_30d || targetMonthlyUnits) * normalOrder.netProfitPerUnit) /
            promoOrder.netProfitPerUnit,
        )
      : null;

  const profitDeltaPerOrder = promoOrder.netProfit - normalOrder.netProfit;
  const profitable = promoOrder.netProfit >= 0;

  // Composition bar shares (% of Net Sales, or % of Total Cost+Sales if loss)
  const composition = useMemo(() => {
    const denom = Math.max(1, promoOrder.netSales, promoOrder.totalDeductions);
    const cogsPct = Math.min(100, Math.max(0, (promoOrder.cogs / denom) * 100));
    const mpPct = Math.min(100, Math.max(0, (promoOrder.marketplaceTotal / denom) * 100));
    const opsAdsPct = Math.min(
      100,
      Math.max(
        0,
        ((promoOrder.adsWithPPN + promoOrder.opsOrderAndPct + promoOrder.fixedCostShare) / denom) *
          100,
      ),
    );
    const profitPct = promoOrder.netProfit > 0 ? Math.max(0, (promoOrder.netProfit / denom) * 100) : 0;
    return { cogsPct, mpPct, opsAdsPct, profitPct };
  }, [promoOrder]);

  const card = cn(
    "rounded-2xl border",
    isDark ? "border-slate-800 bg-slate-900/75" : "border-slate-200 bg-white",
  );
  const subCard = cn(
    "rounded-xl border",
    isDark ? "border-slate-800 bg-slate-950/55" : "border-slate-200/80 bg-slate-50/70",
  );
  const heading = isDark ? "text-slate-100" : "text-slate-900";
  const muted = isDark ? "text-slate-400" : "text-slate-500";
  const inputCls = cn(
    "h-10 w-full rounded-xl border px-3 text-[13px] font-semibold tabular-nums transition focus:border-[#007AFF] focus:outline-none",
    isDark
      ? "border-slate-700 bg-slate-950 text-slate-100"
      : "border-slate-200 bg-white text-slate-900",
  );

  return (
    <div className="space-y-4">
      {/* Top 4-Card Executive Summary Strip */}
      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        {/* KPI 1: Harga Promo */}
        <div className={cn(card, "p-4")}>
          <div className="flex items-center justify-between gap-2">
            <span className={cn("text-[11.5px] font-medium", muted)}>
              Harga Jual Promo / Unit
            </span>
            {effectiveDiscountPct > 0 && (
              <span
                className={cn(
                  "rounded-md px-1.5 py-0.5 text-[10.5px] font-bold tabular-nums",
                  isDark ? "bg-amber-500/15 text-amber-300" : "bg-amber-100 text-amber-800",
                )}
              >
                −{effectiveDiscountPct.toFixed(effectiveDiscountPct % 1 === 0 ? 0 : 1)}%
              </span>
            )}
          </div>
          <p className={cn("mt-1.5 text-[20px] font-extrabold tabular-nums", heading)}>
            {rupiah(promoPrice)}
          </p>
          <p className={cn("mt-0.5 text-[11.5px] tabular-nums", muted)}>
            {promoPrice < listPrice ? (
              <>
                Normal <span className="line-through">{rupiah(listPrice)}</span> · Hemat{" "}
                {rupiah(listPrice - promoPrice)}
              </>
            ) : (
              <>Harga normal tanpa potongan</>
            )}
          </p>
        </div>

        {/* KPI 2: Total Potongan Biaya */}
        <div className={cn(card, "p-4")}>
          <div className="flex items-center justify-between gap-2">
            <span className={cn("text-[11.5px] font-medium", muted)}>
              Total HPP &amp; Biaya ({qtyPerOrder} pcs)
            </span>
            <span
              className={cn(
                "rounded-md px-1.5 py-0.5 text-[10.5px] font-semibold tabular-nums",
                isDark ? "bg-slate-800 text-slate-300" : "bg-slate-100 text-slate-700",
              )}
            >
              {promoOrder.netSales > 0
                ? `${((promoOrder.totalDeductions / promoOrder.netSales) * 100).toFixed(1)}% omzet`
                : "—"}
            </span>
          </div>
          <p className={cn("mt-1.5 text-[20px] font-extrabold tabular-nums", heading)}>
            {rupiah(promoOrder.totalDeductions)}
          </p>
          <p className={cn("mt-0.5 text-[11.5px] tabular-nums", muted)}>
            HPP {rupiah(promoOrder.cogs)} + Biaya {rupiah(promoOrder.totalDeductions - promoOrder.cogs)}
          </p>
        </div>

        {/* KPI 3: Laba Bersih Pesanan (Signature PROViO Blue / Rose when loss) */}
        <div
          className={cn(
            "rounded-2xl border p-4",
            profitable
              ? isDark
                ? "border-sky-500/35 bg-gradient-to-br from-sky-950/70 via-slate-900 to-slate-900"
                : "border-sky-200 bg-gradient-to-br from-sky-50 via-blue-50/50 to-white"
              : isDark
                ? "border-rose-500/35 bg-gradient-to-br from-rose-950/60 via-slate-900 to-slate-900"
                : "border-rose-200 bg-gradient-to-br from-rose-50 via-rose-50/40 to-white",
          )}
        >
          <div className="flex items-center justify-between gap-2">
            <span
              className={cn(
                "text-[11.5px] font-semibold",
                profitable
                  ? isDark
                    ? "text-sky-300"
                    : "text-[#0056D6]"
                  : isDark
                    ? "text-rose-300"
                    : "text-rose-700",
              )}
            >
              Laba Bersih / Pesanan
            </span>
            <span
              className={cn(
                "inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[10.5px] font-bold tabular-nums",
                profitable
                  ? isDark
                    ? "bg-emerald-500/20 text-emerald-300"
                    : "bg-emerald-100 text-emerald-800"
                  : isDark
                    ? "bg-rose-500/20 text-rose-300"
                    : "bg-rose-100 text-rose-800",
              )}
            >
              Margin {promoOrder.netMarginPct.toFixed(1)}%
            </span>
          </div>
          <p
            className={cn(
              "mt-1.5 text-[20px] font-extrabold tabular-nums",
              profitable
                ? isDark
                  ? "text-sky-200"
                  : "text-[#0056D6]"
                : isDark
                  ? "text-rose-300"
                  : "text-rose-700",
            )}
          >
            {rupiah(promoOrder.netProfit)}
          </p>
          <p className={cn("mt-0.5 text-[11.5px] tabular-nums", muted)}>
            {rupiah(promoOrder.netProfitPerUnit)}/pcs · Normal {rupiah(normalOrder.netProfit)}
          </p>
        </div>

        {/* KPI 4: Batas Diskon Maksimum Aman */}
        <div className={cn(card, "p-4")}>
          <div className="flex items-center justify-between gap-2">
            <span className={cn("text-[11.5px] font-medium", muted)}>
              Batas Diskon Maks. Aman
            </span>
            {maxSafeDiscount && maxSafeDiscount.pct > 0 && (
              <button
                type="button"
                onClick={() => {
                  setDiscountMode("PCT");
                  setDiscountVal(maxSafeDiscount.pct);
                }}
                className="text-[11px] font-bold text-[#007AFF] hover:underline"
              >
                Pakai ({maxSafeDiscount.pct}%)
              </button>
            )}
          </div>
          <p className={cn("mt-1.5 text-[20px] font-extrabold tabular-nums", heading)}>
            {maxSafeDiscount ? `Maks ${maxSafeDiscount.pct}%` : "Isi HPP"}
          </p>
          <p className={cn("mt-0.5 text-[11.5px] tabular-nums", muted)}>
            {maxSafeDiscount
              ? `Harga impas min. ${rupiah(maxSafeDiscount.minPrice)}/pcs`
              : "Lengkapi HPP agar titik impas dihitung"}
          </p>
        </div>
      </div>

      {/* Main 2-Column Workspace */}
      <div className="grid items-start gap-4 lg:grid-cols-[0.95fr_1.25fr]">
        {/* LEFT COLUMN: Product & Simulation Controls */}
        <section className={cn(card, "overflow-hidden")}>
          {/* Header */}
          <div
            className={cn(
              "flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3.5 sm:px-5",
              isDark ? "border-slate-800" : "border-slate-100",
            )}
          >
            <div className="flex items-center gap-2.5">
              <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-[#007AFF]/12 text-[#007AFF]">
                <Calculator className="h-4 w-4" />
              </span>
              <div>
                <h2 className={cn("text-[14px] font-bold", heading)}>
                  Parameter Produk &amp; Diskon
                </h2>
                <p className={cn("text-[11.5px]", muted)}>
                  Pilih SKU dan uji skenario potongan harga
                </p>
              </div>
            </div>
            <Link
              href="/growth/calculator"
              className="inline-flex items-center gap-1 rounded-lg px-2.5 py-1 text-[11.5px] font-semibold text-[#007AFF] transition hover:bg-[#007AFF]/10"
            >
              <span>Kalkulator Manual</span>
              <ArrowRight className="h-3 w-3" />
            </Link>
          </div>

          <div className="space-y-4 p-4 sm:p-5">
            {/* Selected Product Highlight Card */}
            {activeProduct && (
              <div
                className={cn(
                  "flex items-center gap-3 rounded-xl border p-3",
                  isDark
                    ? "border-sky-500/30 bg-sky-950/20"
                    : "border-sky-200/90 bg-sky-50/60",
                )}
              >
                <ProductThumb src={activeProduct.image_url} alt={activeProduct.name} size={46} />
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span
                      className={cn(
                        "rounded-md px-1.5 py-0.5 text-[10px] font-bold",
                        isDark ? "bg-sky-500/20 text-sky-300" : "bg-[#007AFF]/12 text-[#0056D6]",
                      )}
                    >
                      Produk Aktif
                    </span>
                    {activeProduct.sku && (
                      <span className={cn("truncate text-[11px]", muted)}>
                        SKU {activeProduct.sku}
                      </span>
                    )}
                  </div>
                  <p className={cn("mt-0.5 truncate text-[13px] font-bold", heading)} title={activeProduct.name}>
                    {activeProduct.name}
                  </p>
                  <div className={cn("mt-0.5 flex flex-wrap items-center gap-x-2.5 gap-y-0.5 text-[11.5px] tabular-nums", muted)}>
                    <span>
                      Harga <strong className={heading}>{rupiah(activeProduct.price)}</strong>
                    </span>
                    <span>·</span>
                    <span>
                      HPP{" "}
                      <strong className={activeProduct.cost !== null ? heading : "text-amber-500"}>
                        {activeProduct.cost !== null ? rupiah(activeProduct.cost) : "Belum diisi"}
                      </strong>
                    </span>
                    <span>·</span>
                    <span>Stok {formatNumber(activeProduct.stock)}</span>
                  </div>
                </div>
              </div>
            )}

            {activeProduct && activeProduct.cost === null && (
              <div
                className={cn(
                  "flex items-center justify-between gap-2 rounded-xl border px-3 py-2.5 text-[12px]",
                  isDark
                    ? "border-amber-500/30 bg-amber-950/35 text-amber-200"
                    : "border-amber-200 bg-amber-50 text-amber-900",
                )}
              >
                <span className="inline-flex items-center gap-2">
                  <AlertTriangle className="h-4 w-4 shrink-0 text-amber-500" />
                  HPP produk ini kosong, laba dihitung tanpa modal barang.
                </span>
                <Link href="/purchase/cost" className="shrink-0 font-bold underline">
                  Isi HPP
                </Link>
              </div>
            )}

            {/* Product Search & Compact Picker */}
            <div className="space-y-2">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className={cn("text-[12px] font-semibold", heading)}>
                  Ganti Produk ({formatNumber(overview.products.length)} SKU)
                </span>
                <div
                  className={cn(
                    "inline-flex rounded-lg p-0.5 text-[11px] font-semibold",
                    isDark ? "bg-slate-800" : "bg-slate-100",
                  )}
                >
                  <button
                    type="button"
                    onClick={() => setProductSort("BEST")}
                    className={cn(
                      "rounded-md px-2 py-0.5 transition",
                      productSort === "BEST"
                        ? isDark
                          ? "bg-slate-900 text-[#38BDF8]"
                          : "bg-white text-[#007AFF] shadow-2xs"
                        : muted,
                    )}
                  >
                    Terlaris
                  </button>
                  <button
                    type="button"
                    onClick={() => setProductSort("DEAD")}
                    className={cn(
                      "rounded-md px-2 py-0.5 transition",
                      productSort === "DEAD"
                        ? isDark
                          ? "bg-slate-900 text-amber-300"
                          : "bg-white text-amber-700 shadow-2xs"
                        : muted,
                    )}
                  >
                    Dead Stock
                  </button>
                </div>
              </div>

              <div className="relative">
                <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
                <input
                  type="search"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  placeholder="Cari nama produk atau SKU…"
                  className={cn(inputCls, "h-9 pl-8 text-[12.5px] font-medium")}
                />
              </div>

              <div
                className={cn(
                  "max-h-44 divide-y overflow-y-auto rounded-xl border",
                  isDark ? "divide-slate-800/80 border-slate-800" : "divide-slate-100 border-slate-200",
                )}
              >
                {filteredProducts.map((p) => {
                  const on = p.id === activeProduct?.id;
                  return (
                    <button
                      key={p.id}
                      type="button"
                      onClick={() => setSelectedId(p.id)}
                      className={cn(
                        "flex w-full items-center gap-2.5 px-3 py-2 text-left text-[12px] transition",
                        on
                          ? isDark
                            ? "bg-sky-950/45 text-sky-200"
                            : "bg-sky-50/90 text-[#0056D6]"
                          : isDark
                            ? "hover:bg-slate-800/60"
                            : "hover:bg-slate-50",
                      )}
                    >
                      <ProductThumb src={p.image_url} alt="" size={30} />
                      <div className="min-w-0 flex-1">
                        <p className="truncate font-semibold">{p.name}</p>
                        <p className={cn("truncate text-[11px] tabular-nums", muted)}>
                          {rupiah(p.price)} · HPP {p.cost !== null ? rupiah(p.cost) : "—"} ·{" "}
                          {p.units_30d === 0
                            ? `0 terjual (stok ${formatNumber(p.stock)})`
                            : `${formatNumber(p.units_30d)} terjual/30h`}
                        </p>
                      </div>
                      {on && <Check className="h-3.5 w-3.5 shrink-0 text-[#007AFF]" />}
                    </button>
                  );
                })}
                {filteredProducts.length === 0 && (
                  <p className={cn("py-6 text-center text-[12px]", muted)}>
                    Produk tidak ditemukan.
                  </p>
                )}
              </div>
            </div>

            {/* Discount Control Box */}
            <div className={cn(subCard, "space-y-3 p-3.5")}>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className={cn("inline-flex items-center gap-1.5 text-[12px] font-bold", heading)}>
                  <Percent className="h-3.5 w-3.5 text-[#007AFF]" />
                  Potongan Harga Promo
                </span>
                <div
                  className={cn(
                    "inline-flex rounded-lg p-0.5 text-[11.5px] font-semibold",
                    isDark ? "bg-slate-800" : "bg-slate-200/75",
                  )}
                >
                  <button
                    type="button"
                    onClick={() => {
                      setDiscountMode("PCT");
                      setDiscountVal(10);
                    }}
                    className={cn(
                      "rounded-md px-2.5 py-1 transition",
                      discountMode === "PCT"
                        ? isDark
                          ? "bg-slate-900 text-[#38BDF8] shadow-2xs"
                          : "bg-white text-[#007AFF] shadow-2xs"
                        : muted,
                    )}
                  >
                    Persen (%)
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setDiscountMode("IDR");
                      setDiscountVal(Math.min(5000, Math.round(listPrice * 0.1)));
                    }}
                    className={cn(
                      "rounded-md px-2.5 py-1 transition",
                      discountMode === "IDR"
                        ? isDark
                          ? "bg-slate-900 text-[#38BDF8] shadow-2xs"
                          : "bg-white text-[#007AFF] shadow-2xs"
                        : muted,
                    )}
                  >
                    Nominal (Rp)
                  </button>
                </div>
              </div>

              <div className="relative">
                <input
                  type="number"
                  min={0}
                  max={discountMode === "PCT" ? 90 : listPrice}
                  step={discountMode === "PCT" ? 1 : 500}
                  value={discountVal}
                  onChange={(e) => setDiscountVal(Math.max(0, Number(e.target.value) || 0))}
                  aria-label={discountMode === "PCT" ? "Besar Diskon Persen" : "Potongan Rupiah"}
                  className={cn(inputCls, "pr-16 text-[15px] font-bold")}
                />
                <span
                  className={cn(
                    "pointer-events-none absolute top-1/2 right-3 -translate-y-1/2 text-[12px] font-bold",
                    muted,
                  )}
                >
                  {discountMode === "PCT" ? "%" : "Rp/pcs"}
                </span>
              </div>

              {/* Preset Discount Pills */}
              <div className="flex flex-wrap items-center gap-1.5">
                {[5, 10, 15, 20, 25].map((p) => {
                  const active = discountMode === "PCT" && discountVal === p;
                  return (
                    <button
                      key={p}
                      type="button"
                      onClick={() => {
                        setDiscountMode("PCT");
                        setDiscountVal(p);
                      }}
                      className={cn(
                        "rounded-lg border px-2.5 py-1 text-[11.5px] font-semibold tabular-nums transition",
                        active
                          ? "border-[#007AFF] bg-[#007AFF] text-white"
                          : isDark
                            ? "border-slate-700 bg-slate-900 text-slate-300 hover:bg-slate-800"
                            : "border-slate-200 bg-white text-slate-700 hover:bg-slate-100",
                      )}
                    >
                      {p}%
                    </button>
                  );
                })}
                {maxSafeDiscount && maxSafeDiscount.pct > 0 && (
                  <button
                    type="button"
                    onClick={() => {
                      setDiscountMode("PCT");
                      setDiscountVal(maxSafeDiscount.pct);
                    }}
                    className={cn(
                      "inline-flex items-center gap-1 rounded-lg border px-2.5 py-1 text-[11.5px] font-semibold tabular-nums transition",
                      discountMode === "PCT" && discountVal === maxSafeDiscount.pct
                        ? "border-emerald-600 bg-emerald-600 text-white"
                        : isDark
                          ? "border-emerald-500/35 bg-emerald-950/40 text-emerald-300 hover:bg-emerald-950/70"
                          : "border-emerald-200 bg-emerald-50 text-emerald-800 hover:bg-emerald-100",
                    )}
                  >
                    <ShieldCheck className="h-3 w-3" />
                    Impas {maxSafeDiscount.pct}%
                  </button>
                )}
              </div>
            </div>

            {/* Order Quantity & Monthly Target */}
            <div className="grid grid-cols-2 gap-3">
              <label className="block">
                <span className={cn("block text-[11.5px] font-semibold", heading)}>
                  Qty / Pesanan (Bundle)
                </span>
                <input
                  type="number"
                  min={1}
                  max={50}
                  value={qtyPerOrder}
                  onChange={(e) => setQtyPerOrder(Math.max(1, Math.floor(Number(e.target.value)) || 1))}
                  className={cn(inputCls, "mt-1")}
                />
              </label>

              <label className="block">
                <span className={cn("block text-[11.5px] font-semibold", heading)}>
                  Target Terjual / Bulan
                </span>
                <input
                  type="number"
                  min={1}
                  value={targetMonthlyUnits}
                  onChange={(e) =>
                    setTargetMonthlyUnits(Math.max(1, Math.floor(Number(e.target.value)) || 1))
                  }
                  className={cn(inputCls, "mt-1")}
                />
              </label>
            </div>

            {/* Cost Component Switches */}
            <div className={cn(subCard, "space-y-2 p-3")}>
              <p className={cn("text-[11.5px] font-bold", heading)}>
                Komponen Biaya Operasional Tambahan
              </p>
              <div className="grid gap-2 sm:grid-cols-2">
                <CostToggleCard
                  active={includeAds}
                  onClick={() => setIncludeAds((v) => !v)}
                  title="Iklan + PPN 11%"
                  subtitle={
                    defaults?.store?.roas
                      ? `ROAS toko ${defaults.store.roas.toFixed(1)}×`
                      : "Alokasi biaya iklan"
                  }
                  isDark={isDark}
                />
                <CostToggleCard
                  active={includeFixed}
                  onClick={() => setIncludeFixed((v) => !v)}
                  title="Gaji & Biaya Tetap"
                  subtitle={
                    defaults?.costs?.fixed_per_month
                      ? `${rupiah(defaults.costs.fixed_per_month)}/bln`
                      : "Overhead bulanan"
                  }
                  isDark={isDark}
                />
              </div>
            </div>
          </div>
        </section>

        {/* RIGHT COLUMN: Visual Composition + Waterfall Table + Projections */}
        <section className={cn(card, "flex flex-col overflow-hidden")}>
          {/* Header */}
          <div
            className={cn(
              "flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3.5 sm:px-5",
              isDark ? "border-slate-800" : "border-slate-100",
            )}
          >
            <div>
              <h3 className={cn("text-[14px] font-bold", heading)}>
                Rincian Pemotongan Biaya &amp; Laba Bersih ({qtyPerOrder} pcs/pesanan)
              </h3>
              <p className={cn("text-[11.5px]", muted)}>
                Berdasarkan realisasi tarif 30 hari terakhir toko Anda di PROViO Finance
              </p>
            </div>
            <span
              className={cn(
                "inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-[11.5px] font-bold",
                profitable
                  ? isDark
                    ? "bg-emerald-500/15 text-emerald-300"
                    : "bg-emerald-100 text-emerald-800"
                  : isDark
                    ? "bg-rose-500/15 text-rose-300"
                    : "bg-rose-100 text-rose-800",
              )}
            >
              {profitable ? (
                <>
                  <CheckCircle2 className="h-3.5 w-3.5" /> Promo Menguntungkan
                </>
              ) : (
                <>
                  <AlertTriangle className="h-3.5 w-3.5" /> Promo Merugi
                </>
              )}
            </span>
          </div>

          <div className="space-y-4 p-4 sm:p-5">
            {/* Visual Revenue Allocation Bar */}
            <div className={cn(subCard, "p-3.5")}>
              <div className="flex flex-wrap items-center justify-between gap-2 text-[11.5px]">
                <span className={cn("font-bold", heading)}>
                  Komposisi dari Penjualan Bersih ({rupiah(promoOrder.netSales)})
                </span>
                <span className={cn("tabular-nums", muted)}>
                  {profitable
                    ? `Sisa laba bersih ${promoOrder.netMarginPct.toFixed(1)}%`
                    : `Defisit ${rupiah(Math.abs(promoOrder.netProfit))}`}
                </span>
              </div>
              <div
                className={cn(
                  "mt-2 flex h-2.5 w-full overflow-hidden rounded-full",
                  isDark ? "bg-slate-800" : "bg-slate-200",
                )}
              >
                <div
                  style={{ width: `${composition.cogsPct}%` }}
                  className="bg-indigo-500 transition-all"
                  title={`HPP ${composition.cogsPct.toFixed(1)}%`}
                />
                <div
                  style={{ width: `${composition.mpPct}%` }}
                  className="bg-amber-500 transition-all"
                  title={`Biaya Shopee ${composition.mpPct.toFixed(1)}%`}
                />
                <div
                  style={{ width: `${composition.opsAdsPct}%` }}
                  className="bg-sky-500 transition-all"
                  title={`Iklan & Operasional ${composition.opsAdsPct.toFixed(1)}%`}
                />
                {composition.profitPct > 0 && (
                  <div
                    style={{ width: `${composition.profitPct}%` }}
                    className="bg-emerald-500 transition-all"
                    title={`Profit Bersih ${composition.profitPct.toFixed(1)}%`}
                  />
                )}
              </div>
              <div className="mt-2.5 flex flex-wrap items-center gap-x-4 gap-y-1 text-[11px] tabular-nums">
                <LegendDot color="bg-indigo-500" label="HPP" pct={composition.cogsPct} muted={muted} />
                <LegendDot color="bg-amber-500" label="Shopee" pct={composition.mpPct} muted={muted} />
                <LegendDot color="bg-sky-500" label="Iklan & Ops" pct={composition.opsAdsPct} muted={muted} />
                <LegendDot
                  color={profitable ? "bg-emerald-500" : "bg-rose-500"}
                  label={profitable ? "Laba Bersih" : "Rugi"}
                  pct={profitable ? composition.profitPct : Math.abs(promoOrder.netMarginPct)}
                  muted={muted}
                />
              </div>
            </div>

            {/* Clean Waterfall Comparison Table */}
            <div
              className={cn(
                "overflow-hidden rounded-xl border text-[12.5px]",
                isDark ? "border-slate-800" : "border-slate-200",
              )}
            >
              <div
                className={cn(
                  "grid grid-cols-[1.35fr_0.82fr_0.88fr] items-center gap-2 border-b px-3.5 py-2.5 text-[11px] font-bold tracking-wide uppercase",
                  isDark
                    ? "border-slate-800 bg-slate-800/70 text-slate-300"
                    : "border-slate-200 bg-slate-50 text-slate-600",
                )}
              >
                <span>Komponen</span>
                <span className="text-right">Tanpa Promo</span>
                <span className="text-right">Setelah Promo</span>
              </div>

              <div
                className={cn(
                  "divide-y tabular-nums",
                  isDark ? "divide-slate-800/80" : "divide-slate-100",
                )}
              >
                <CompRow
                  label="Harga Jual Kotor"
                  a={rupiah(normalOrder.grossRevenue)}
                  b={rupiah(promoOrder.grossRevenue)}
                  heading={heading}
                  muted={muted}
                />
                <CompRow
                  label="Diskon / Potongan Promo"
                  sub={
                    effectiveDiscountPct > 0
                      ? `Hemat ${effectiveDiscountPct.toFixed(effectiveDiscountPct % 1 === 0 ? 0 : 1)}% dari harga normal`
                      : undefined
                  }
                  a="Rp0"
                  b={
                    promoOrder.promoDiscountTotal > 0
                      ? `−${rupiah(promoOrder.promoDiscountTotal)}`
                      : "Rp0"
                  }
                  bCls={
                    promoOrder.promoDiscountTotal > 0
                      ? isDark
                        ? "text-amber-300 font-semibold"
                        : "text-amber-600 font-semibold"
                      : muted
                  }
                  heading={heading}
                  muted={muted}
                />
                <CompRow
                  label="Penjualan Bersih (Net Sales)"
                  a={rupiah(normalOrder.netSales)}
                  b={rupiah(promoOrder.netSales)}
                  bold
                  shaded
                  isDark={isDark}
                  heading={heading}
                  muted={muted}
                />

                {/* Cost Deductions */}
                <CompRow
                  label="HPP (Modal Produk)"
                  sub={qtyPerOrder > 1 ? `${qtyPerOrder} pcs × ${rupiah(hpp)}` : undefined}
                  a={`−${rupiah(normalOrder.cogs)}`}
                  b={`−${rupiah(promoOrder.cogs)}`}
                  deduct
                  isDark={isDark}
                  heading={heading}
                  muted={muted}
                />
                <CompRow
                  label="Komisi & Layanan Shopee"
                  sub={
                    defaults?.store
                      ? `Komisi ${defaults.store.commission.toFixed(1)}% + Layanan ${defaults.store.service.toFixed(1)}%`
                      : "Estimasi potongan platform"
                  }
                  a={`−${rupiah(normalOrder.mpCommission + normalOrder.mpService)}`}
                  b={`−${rupiah(promoOrder.mpCommission + promoOrder.mpService)}`}
                  deduct
                  isDark={isDark}
                  heading={heading}
                  muted={muted}
                />
                <CompRow
                  label="Biaya Transaksi & Program"
                  sub={
                    defaults?.store
                      ? `Transaksi ${defaults.store.transaction.toFixed(1)}% · Affiliate & Program ${(defaults.store.affiliate + defaults.store.program).toFixed(1)}%`
                      : undefined
                  }
                  a={`−${rupiah(normalOrder.mpTransaction + normalOrder.mpAffiliateProgram + normalOrder.mpOtherPct)}`}
                  b={`−${rupiah(promoOrder.mpTransaction + promoOrder.mpAffiliateProgram + promoOrder.mpOtherPct)}`}
                  deduct
                  isDark={isDark}
                  heading={heading}
                  muted={muted}
                />
                <CompRow
                  label="Biaya Proses & Ongkir Pesanan"
                  a={`−${rupiah(normalOrder.mpPerOrderFees)}`}
                  b={`−${rupiah(promoOrder.mpPerOrderFees)}`}
                  deduct
                  isDark={isDark}
                  heading={heading}
                  muted={muted}
                />
                {includeAds && (
                  <CompRow
                    label="Alokasi Iklan + PPN 11%"
                    sub={
                      defaults?.store?.roas
                        ? `Rata-rata ROAS toko ${defaults.store.roas.toFixed(1)}×`
                        : undefined
                    }
                    a={`−${rupiah(normalOrder.adsWithPPN)}`}
                    b={`−${rupiah(promoOrder.adsWithPPN)}`}
                    deduct
                    isDark={isDark}
                    heading={heading}
                    muted={muted}
                  />
                )}
                <CompRow
                  label="Biaya Kemasan & Operasional"
                  a={`−${rupiah(normalOrder.opsOrderAndPct)}`}
                  b={`−${rupiah(promoOrder.opsOrderAndPct)}`}
                  deduct
                  isDark={isDark}
                  heading={heading}
                  muted={muted}
                />
                {includeFixed && (
                  <CompRow
                    label="Alokasi Gaji & Biaya Tetap"
                    a={`−${rupiah(normalOrder.fixedCostShare)}`}
                    b={`−${rupiah(promoOrder.fixedCostShare)}`}
                    deduct
                    isDark={isDark}
                    heading={heading}
                    muted={muted}
                  />
                )}
                <CompRow
                  label="Total Seluruh Biaya & HPP"
                  a={`−${rupiah(normalOrder.totalDeductions)}`}
                  b={`−${rupiah(promoOrder.totalDeductions)}`}
                  bold
                  shaded
                  deduct
                  isDark={isDark}
                  heading={heading}
                  muted={muted}
                />

                {/* Bottom Net Profit Summary Row */}
                <div
                  className={cn(
                    "grid grid-cols-[1.35fr_0.82fr_0.88fr] items-center gap-2 px-3.5 py-3.5",
                    profitable
                      ? isDark
                        ? "bg-sky-950/45"
                        : "bg-sky-50/90"
                      : isDark
                        ? "bg-rose-950/45"
                        : "bg-rose-50/90",
                  )}
                >
                  <div>
                    <p className={cn("text-[13px] font-extrabold", heading)}>
                      Laba Bersih Akhir
                    </p>
                    <p className={cn("mt-0.5 text-[11px]", muted)}>
                      {rupiah(promoOrder.netProfitPerUnit)}/pcs · Selisih{" "}
                      {profitDeltaPerOrder >= 0 ? "+" : ""}
                      {rupiah(profitDeltaPerOrder)} vs normal
                    </p>
                  </div>
                  <span className={cn("text-right text-[13px] font-bold", muted)}>
                    {rupiah(normalOrder.netProfit)}
                  </span>
                  <span
                    className={cn(
                      "text-right text-[15px] font-extrabold",
                      profitable
                        ? isDark
                          ? "text-sky-300"
                          : "text-[#0056D6]"
                        : isDark
                          ? "text-rose-300"
                          : "text-rose-600",
                    )}
                  >
                    {rupiah(promoOrder.netProfit)}
                  </span>
                </div>
              </div>
            </div>

            {/* 3 Monthly Projection Cards */}
            <div className="grid gap-3 sm:grid-cols-3">
              <div className={cn(subCard, "p-3")}>
                <p className={cn("text-[11px] font-medium", muted)}>
                  Proyeksi Laba ({formatNumber(targetMonthlyUnits)} pcs/bln)
                </p>
                <p
                  className={cn(
                    "mt-1 text-[16px] font-extrabold tabular-nums",
                    monthlyProjectedProfit >= 0
                      ? isDark
                        ? "text-emerald-300"
                        : "text-emerald-700"
                      : isDark
                        ? "text-rose-300"
                        : "text-rose-600",
                  )}
                >
                  {rupiah(monthlyProjectedProfit)}
                </p>
                <p className={cn("mt-0.5 text-[10.5px] tabular-nums", muted)}>
                  Normal saat ini {rupiah(normalMonthlyProfit)}
                </p>
              </div>

              <div className={cn(subCard, "p-3")}>
                <p className={cn("text-[11px] font-medium", muted)}>
                  Return on HPP (ROI Modal)
                </p>
                <p className={cn("mt-1 text-[16px] font-extrabold tabular-nums", heading)}>
                  {promoOrder.roiHppPct !== null ? `${promoOrder.roiHppPct.toFixed(1)}%` : "—"}
                </p>
                <p className={cn("mt-0.5 text-[10.5px]", muted)}>
                  Laba bersih dibanding modal HPP
                </p>
              </div>

              <div className={cn(subCard, "p-3")}>
                <p className={cn("text-[11px] font-medium", muted)}>
                  Target Volume Setara Normal
                </p>
                <p className={cn("mt-1 text-[16px] font-extrabold tabular-nums", heading)}>
                  {breakEvenUnits !== null ? `${formatNumber(breakEvenUnits)} pcs` : "—"}
                </p>
                <p className={cn("mt-0.5 text-[10.5px]", muted)}>
                  {breakEvenUnits !== null && activeProduct
                    ? `Dari ${formatNumber(activeProduct.units_30d || targetMonthlyUnits)} pcs saat ini`
                    : "Agar total profit tidak turun"}
                </p>
              </div>
            </div>

            {/* Footer Action Bar */}
            {activeProduct && (
              <div
                className={cn(
                  "flex flex-wrap items-center justify-between gap-3 rounded-xl border px-3.5 py-3",
                  isDark ? "border-slate-800 bg-slate-950/60" : "border-slate-200/80 bg-slate-50/80",
                )}
              >
                <div className="flex items-center gap-2 text-[12px]">
                  <Sparkles className="h-4 w-4 shrink-0 text-[#007AFF]" />
                  <span className={muted}>
                    Siap diterapkan sebagai{" "}
                    <strong className={heading}>
                      {qtyPerOrder >= 2 ? `Bundle Beli ${qtyPerOrder}` : "Diskon Produk"}
                    </strong>{" "}
                    di Shopee
                  </span>
                </div>
                <button
                  type="button"
                  onClick={() => {
                    const pctOff =
                      discountMode === "PCT"
                        ? Math.max(1, Math.min(90, Math.round(discountVal)))
                        : listPrice > 0
                          ? Math.max(1, Math.min(90, Math.round((discountVal / listPrice) * 100)))
                          : 10;
                    onCreatePromoFromSim({
                      kind: qtyPerOrder >= 2 ? "BUNDLE" : "DISCOUNT",
                      name: `Promo ${activeProduct.name.slice(0, 18)}`,
                      product_ids: [activeProduct.id],
                      percent: pctOff,
                      min_items: Math.max(2, qtyPerOrder),
                    });
                  }}
                  className="inline-flex h-9.5 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white shadow-xs transition hover:bg-[#0062CC]"
                >
                  <Coins className="h-3.5 w-3.5" />
                  <span>Buat Promo dari Simulasi Ini</span>
                  <ArrowRight className="h-3.5 w-3.5" />
                </button>
              </div>
            )}
          </div>
        </section>
      </div>
    </div>
  );
}

function MiniTogglePill({
  active,
  onClick,
  label,
  isDark,
}: {
  active: boolean;
  onClick: () => void;
  label: string;
  isDark: boolean;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={active}
      className={cn(
        "inline-flex items-center gap-1 rounded-lg border px-2 py-0.5 text-[11px] font-semibold transition",
        active
          ? isDark
            ? "border-sky-500/40 bg-sky-950/60 text-sky-200"
            : "border-sky-200 bg-sky-50 text-[#0056D6]"
          : isDark
            ? "border-slate-800 bg-slate-900 text-slate-500"
            : "border-slate-200 bg-white text-slate-400",
      )}
    >
      <Check className={cn("h-3 w-3", !active && "opacity-35")} />
      <span>{label}</span>
    </button>
  );
}

function CostToggleCard({
  active,
  onClick,
  title,
  subtitle,
  isDark,
}: {
  active: boolean;
  onClick: () => void;
  title: string;
  subtitle: string;
  isDark: boolean;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={active}
      className={cn(
        "flex items-center justify-between gap-2 rounded-xl border px-3 py-2 text-left transition",
        active
          ? isDark
            ? "border-sky-500/40 bg-sky-950/35"
            : "border-sky-200 bg-sky-50/75"
          : isDark
            ? "border-slate-800 bg-slate-900/50 opacity-70 hover:opacity-100"
            : "border-slate-200 bg-white opacity-75 hover:opacity-100",
      )}
    >
      <div className="min-w-0">
        <p className={cn("truncate text-[12px] font-semibold", isDark ? "text-slate-100" : "text-slate-900")}>
          {title}
        </p>
        <p className={cn("truncate text-[10.5px] tabular-nums", isDark ? "text-slate-400" : "text-slate-500")}>
          {subtitle}
        </p>
      </div>
      <span
        className={cn(
          "flex h-5 w-9 shrink-0 items-center rounded-full p-0.5 transition-colors",
          active ? "bg-[#007AFF]" : isDark ? "bg-slate-700" : "bg-slate-300",
        )}
      >
        <span
          className={cn(
            "h-4 w-4 rounded-full bg-white shadow-2xs transition-transform",
            active ? "translate-x-4" : "translate-x-0",
          )}
        />
      </span>
    </button>
  );
}

function LegendDot({
  color,
  label,
  pct,
  muted,
}: {
  color: string;
  label: string;
  pct: number;
  muted: string;
}) {
  return (
    <span className="inline-flex items-center gap-1.5">
      <span className={cn("h-2 w-2 rounded-full", color)} />
      <span className={muted}>
        {label} <strong>{pct.toFixed(1)}%</strong>
      </span>
    </span>
  );
}

function Row({
  label,
  hint,
  val,
  tone,
  bold,
  muted,
  heading,
}: {
  label: string;
  hint?: string;
  val: string;
  tone?: "deduct" | "amber";
  bold?: boolean;
  muted: string;
  heading: string;
}) {
  return (
    <div className="flex items-start justify-between gap-3 py-0.5">
      <span className={cn(bold ? cn("font-bold", heading) : muted)}>
        {label}
        {hint && <span className="block text-[10px] opacity-80">{hint}</span>}
      </span>
      <span
        className={cn(
          "shrink-0",
          bold && cn("font-bold", heading),
          tone === "deduct" && "text-rose-500",
          tone === "amber" && "font-semibold text-amber-500",
        )}
      >
        {val}
      </span>
    </div>
  );
}

function CompRow({
  label,
  sub,
  a,
  b,
  bold,
  shaded,
  deduct,
  bCls,
  isDark = false,
  heading,
  muted,
}: {
  label: string;
  sub?: string;
  a: string;
  b: string;
  bold?: boolean;
  shaded?: boolean;
  deduct?: boolean;
  bCls?: string;
  isDark?: boolean;
  heading: string;
  muted: string;
}) {
  return (
    <div
      className={cn(
        "grid grid-cols-[1.35fr_0.82fr_0.88fr] items-center gap-2 px-3.5 py-2.5 text-[12px]",
        bold && "font-bold",
        shaded && (isDark ? "bg-slate-800/45" : "bg-slate-50/90"),
      )}
    >
      <div className="min-w-0">
        <span className={cn("block leading-snug", bold ? heading : isDark ? "text-slate-200" : "text-slate-700")}>
          {label}
        </span>
        {sub && <span className={cn("mt-0.5 block text-[10.5px] font-normal leading-tight", muted)}>{sub}</span>}
      </div>
      <span className={cn("text-right", deduct ? muted : heading)}>{a}</span>
      <span
        className={cn(
          "text-right",
          bCls ?? (deduct ? (isDark ? "text-rose-400" : "text-rose-600") : heading),
        )}
      >
        {b}
      </span>
    </div>
  );
}
