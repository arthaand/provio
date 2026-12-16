"use client";

import { useQuery } from "@tanstack/react-query";
import {
  ArrowDownRight,
  ArrowUpRight,
  BarChart3,
  CheckCircle2,
  Clock,
  Loader2,
  TrendingDown,
  TrendingUp,
  Upload,
} from "lucide-react";
import { useMemo } from "react";
import { KINDS, rupiah, when, type Overview, type Promotion } from "@/features/growth/promotions-api";
import { api } from "@/lib/api/client";
import { cn, formatNumber } from "@/lib/utils/format";

type PriceUpdateImpactItem = {
  id: string;
  product_name: string;
  variant_name: string;
  external_sku: string;
  old_price: number;
  new_price: number;
  updated_at: string;
  span_hours: number;
  units_before: number;
  units_after: number;
  revenue_before: number;
  revenue_after: number;
  profit_before: number;
  profit_after: number;
};

function deltaPct(before: number, after: number): string {
  if (before === 0) return after > 0 ? "+100%" : "0%";
  const pct = ((after - before) / Math.abs(before)) * 100;
  return `${pct >= 0 ? "+" : ""}${pct.toFixed(1)}%`;
}

function durationLabel(r: NonNullable<Promotion["result"]>): string {
  const h = r.hours ?? r.days * 24;
  if (h < 24) return `${h.toFixed(1)} jam`;
  return `${r.days.toLocaleString("id-ID", { maximumFractionDigits: 1 })} hari`;
}

export function PromoImpactPanel({
  overview,
  channelAccountId,
  isDark,
}: {
  overview: Overview;
  channelAccountId: string;
  isDark: boolean;
}) {
  const priceUpdatesQuery = useQuery({
    queryKey: ["growth-price-update-impacts", channelAccountId],
    queryFn: () =>
      api<{ items: PriceUpdateImpactItem[] }>("/finance/price-updates", {
        query: { channel_account_id: channelAccountId },
      }),
    staleTime: 30_000,
  });

  const measuredPromos = useMemo(
    () =>
      overview.promotions.filter(
        (p) => (p.status === "RUNNING" || p.status === "ENDED") && p.kind !== "TOP_PICKS",
      ),
    [overview.promotions],
  );

  const agg = useMemo(() => {
    let measuredCount = 0;
    let positiveProfitCount = 0;
    let revBefore = 0;
    let revAfter = 0;
    let ordersBefore = 0;
    let ordersAfter = 0;
    let unitsBefore = 0;
    let unitsAfter = 0;
    let profitBefore = 0;
    let profitAfter = 0;

    for (const p of measuredPromos) {
      const r = p.result;
      if (!r) continue;
      measuredCount++;
      const pBefore = r.total_profit_before ?? Math.round(r.profit_per_day_before * Math.max(1, r.days));
      const pAfter = r.total_profit ?? Math.round(r.profit_per_day * Math.max(1, r.days));
      if (pAfter > pBefore) positiveProfitCount++;

      revBefore += r.revenue_before ?? 0;
      revAfter += r.revenue ?? 0;
      ordersBefore += r.orders_before;
      ordersAfter += r.orders;
      unitsBefore += r.units_before ?? r.orders_before;
      unitsAfter += r.units ?? r.orders;
      profitBefore += pBefore;
      profitAfter += pAfter;
    }

    return {
      measuredCount,
      positiveProfitCount,
      revBefore,
      revAfter,
      revDelta: revAfter - revBefore,
      ordersBefore,
      ordersAfter,
      ordersDelta: ordersAfter - ordersBefore,
      unitsBefore,
      unitsAfter,
      profitBefore,
      profitAfter,
      profitDelta: profitAfter - profitBefore,
    };
  }, [measuredPromos]);

  const card = cn(
    "rounded-2xl border",
    isDark ? "border-slate-800 bg-slate-900/75" : "border-slate-200 bg-white",
  );
  const muted = isDark ? "text-slate-400" : "text-slate-500";
  const priceUpdates = priceUpdatesQuery.data?.items ?? [];

  return (
    <div className="space-y-4">
      {/* 1. Aggregate Impact KPI Cards */}
      <section className="grid grid-cols-2 gap-3 xl:grid-cols-4">
        <div className={cn(card, "p-4")}>
          <p className={cn("text-[11.5px] font-medium", muted)}>Promo Terukur</p>
          <p className="mt-1 text-[20px] font-extrabold tabular-nums">
            {formatNumber(agg.measuredCount)}{" "}
            <span className={cn("text-[12px] font-semibold", muted)}>
              / {formatNumber(measuredPromos.length)} promo
            </span>
          </p>
          <p className="mt-1 text-[11px] font-semibold text-emerald-600">
            {formatNumber(agg.positiveProfitCount)} promo menaikkan profit bersih
          </p>
        </div>

        <div className={cn(card, "p-4")}>
          <div className="flex items-center justify-between gap-1">
            <p className={cn("text-[11.5px] font-medium", muted)}>Dampak Omzet Promo</p>
            <span
              className={cn(
                "inline-flex items-center rounded-full px-1.5 py-0.5 text-[10px] font-bold tabular-nums",
                agg.revDelta >= 0 ? "bg-emerald-500/15 text-emerald-600" : "bg-rose-500/15 text-rose-600",
              )}
            >
              {deltaPct(agg.revBefore, agg.revAfter)}
            </span>
          </div>
          <p
            className={cn(
              "mt-1 font-mono text-[18px] font-extrabold tabular-nums",
              agg.revDelta >= 0 ? "text-emerald-600" : "text-rose-600",
            )}
          >
            {agg.revDelta >= 0 ? "+" : ""}
            {rupiah(agg.revDelta)}
          </p>
          <p className={cn("mt-1 truncate text-[11px]", muted)}>
            {rupiah(agg.revBefore)} → {rupiah(agg.revAfter)}
          </p>
        </div>

        <div className={cn(card, "p-4")}>
          <div className="flex items-center justify-between gap-1">
            <p className={cn("text-[11.5px] font-medium", muted)}>Dampak Pesanan &amp; Qty</p>
            <span
              className={cn(
                "inline-flex items-center rounded-full px-1.5 py-0.5 text-[10px] font-bold tabular-nums",
                agg.ordersDelta >= 0 ? "bg-emerald-500/15 text-emerald-600" : "bg-rose-500/15 text-rose-600",
              )}
            >
              {deltaPct(agg.ordersBefore, agg.ordersAfter)}
            </span>
          </div>
          <p className="mt-1 font-mono text-[18px] font-extrabold tabular-nums">
            {agg.ordersDelta >= 0 ? "+" : ""}
            {formatNumber(agg.ordersDelta)} pesanan
          </p>
          <p className={cn("mt-1 truncate text-[11px]", muted)}>
            Unit: {formatNumber(agg.unitsBefore)} → {formatNumber(agg.unitsAfter)} unit
          </p>
        </div>

        <div
          className={cn(
            "rounded-2xl border p-4",
            agg.profitDelta >= 0
              ? isDark
                ? "border-emerald-500/35 bg-emerald-950/35"
                : "border-emerald-200 bg-emerald-50/70"
              : isDark
                ? "border-rose-500/35 bg-rose-950/35"
                : "border-rose-200 bg-rose-50/70",
          )}
        >
          <div className="flex items-center justify-between gap-1">
            <p className="text-[11.5px] font-bold">Dampak Profit Bersih</p>
            <span
              className={cn(
                "inline-flex items-center rounded-full px-1.5 py-0.5 text-[10px] font-bold tabular-nums",
                agg.profitDelta >= 0 ? "bg-emerald-500/20 text-emerald-600" : "bg-rose-500/20 text-rose-600",
              )}
            >
              {deltaPct(agg.profitBefore, agg.profitAfter)}
            </span>
          </div>
          <p
            className={cn(
              "mt-1 font-mono text-[18px] font-extrabold tabular-nums",
              agg.profitDelta >= 0 ? "text-emerald-600" : "text-rose-600",
            )}
          >
            {agg.profitDelta >= 0 ? "+" : ""}
            {rupiah(agg.profitDelta)}
          </p>
          <p className={cn("mt-1 truncate text-[11px]", muted)}>
            {rupiah(agg.profitBefore)} → {rupiah(agg.profitAfter)}
          </p>
        </div>
      </section>

      {/* 2. Per-Promotion Before vs During Evaluation */}
      <section className={cn(card, "overflow-hidden")}>
        <div className="flex flex-wrap items-center justify-between gap-2 p-4 sm:px-5">
          <div>
            <h2 className="flex items-center gap-2 text-[14.5px] font-bold">
              <BarChart3 className="h-4 w-4 text-[#007AFF]" />
              Evaluasi Dampak Tiap Promo (Sebelum vs Selama Promo)
            </h2>
            <p className={cn("mt-0.5 text-[12px]", muted)}>
              Membandingkan durasi waktu yang sama tepat sebelum promo dimulai terhadap selama promo berjalan (termasuk Flash Sale ≥ 1 jam).
            </p>
          </div>
        </div>

        {measuredPromos.length === 0 ? (
          <p
            className={cn(
              "border-t px-5 py-10 text-center text-[12.5px]",
              isDark ? "border-slate-800" : "border-slate-100",
              muted,
            )}
          >
            Belum ada promo berjalan atau selesai untuk dievaluasi. Klik &quot;Ambil promo dari Shopee&quot; atau buat promo baru terlebih dahulu.
          </p>
        ) : (
          <ul
            className={cn(
              "divide-y border-t text-[12.5px]",
              isDark ? "divide-slate-800 border-slate-800" : "divide-slate-100 border-slate-100",
            )}
          >
            {measuredPromos.map((p) => {
              const r = p.result;
              const totBefore = r
                ? (r.total_profit_before ?? Math.round(r.profit_per_day_before * Math.max(1, r.days)))
                : 0;
              const totAfter = r
                ? (r.total_profit ?? Math.round(r.profit_per_day * Math.max(1, r.days)))
                : 0;
              const profitGain = totAfter - totBefore;
              const orderGain = r ? r.orders - r.orders_before : 0;

              const verdict = !r
                ? {
                    label: "Menunggu data (baru dimulai / produk belum dipetakan)",
                    cls: isDark ? "bg-slate-800 text-slate-300" : "bg-slate-100 text-slate-600",
                    Icon: Clock,
                  }
                : profitGain > 0
                  ? {
                      label: "Efektif · Profit Naik",
                      cls: "bg-emerald-500/15 text-emerald-600",
                      Icon: CheckCircle2,
                    }
                  : orderGain > 0 && profitGain < 0
                    ? {
                        label: "Pesanan Naik, Profit Terkikis Diskon",
                        cls: "bg-amber-500/15 text-amber-600",
                        Icon: TrendingDown,
                      }
                    : {
                        label: "Belum Efektif",
                        cls: "bg-rose-500/15 text-rose-600",
                        Icon: TrendingDown,
                      };
              const VIcon = verdict.Icon;

              return (
                <li
                  key={p.id}
                  className="flex flex-col justify-between gap-3 px-4 py-3.5 sm:px-5 lg:flex-row lg:items-center"
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-bold">{p.name}</span>
                      <span className="rounded-md bg-[#007AFF]/12 px-2 py-0.5 text-[10.5px] font-bold text-[#007AFF]">
                        {KINDS[p.kind].label}
                      </span>
                      <span
                        className={cn(
                          "inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-bold",
                          verdict.cls,
                        )}
                      >
                        <VIcon className="h-3 w-3" />
                        {verdict.label}
                      </span>
                    </div>
                    <p className={cn("mt-0.5 text-[11.5px]", muted)}>
                      {p.starts_at && p.ends_at
                        ? `${when(p.starts_at)} – ${when(p.ends_at)}`
                        : "Tanpa batas waktu"}
                      {r ? ` · Durasi diukur: ${durationLabel(r)}` : ""}
                    </p>
                  </div>

                  {r && (
                    <div className="grid grid-cols-3 gap-4 font-mono text-[12px] tabular-nums sm:gap-6">
                      <div>
                        <p className={cn("font-sans text-[11px]", muted)}>Omzet</p>
                        <p className="font-bold">
                          {rupiah(r.revenue_before ?? 0)} → {rupiah(r.revenue ?? 0)}
                        </p>
                        <p
                          className={cn(
                            "text-[10.5px] font-semibold",
                            (r.revenue ?? 0) >= (r.revenue_before ?? 0)
                              ? "text-emerald-600"
                              : "text-rose-600",
                          )}
                        >
                          {deltaPct(r.revenue_before ?? 0, r.revenue ?? 0)}
                        </p>
                      </div>

                      <div>
                        <p className={cn("font-sans text-[11px]", muted)}>Pesanan &amp; Qty</p>
                        <p className="font-bold">
                          {formatNumber(r.orders_before)} → {formatNumber(r.orders)}
                        </p>
                        <p className={cn("font-sans text-[10.5px]", muted)}>
                          {formatNumber(r.units_before ?? r.orders_before)} →{" "}
                          {formatNumber(r.units ?? r.orders)} unit
                        </p>
                      </div>

                      <div className="text-right">
                        <p className={cn("font-sans text-[11px]", muted)}>Total Profit Bersih</p>
                        <p
                          className={cn(
                            "inline-flex items-center justify-end gap-0.5 font-extrabold",
                            profitGain >= 0 ? "text-emerald-600" : "text-rose-600",
                          )}
                        >
                          {profitGain >= 0 ? (
                            <ArrowUpRight className="h-3.5 w-3.5" />
                          ) : (
                            <ArrowDownRight className="h-3.5 w-3.5" />
                          )}
                          {profitGain >= 0 ? "+" : ""}
                          {rupiah(profitGain)}
                        </p>
                        <p className={cn("font-sans text-[10.5px]", muted)}>
                          {rupiah(r.profit_per_day_before)} → {rupiah(r.profit_per_day)}/hari
                        </p>
                      </div>
                    </div>
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </section>

      {/* 3. Dampak Update Harga Produk Rugi ke Marketplace */}
      <section className={cn(card, "overflow-hidden")}>
        <div className="p-4 sm:px-5">
          <h2 className="flex items-center gap-2 text-[14.5px] font-bold">
            <Upload className="h-4 w-4 text-[#007AFF]" />
            Dampak Update Harga Produk ke Marketplace
          </h2>
          <p className={cn("mt-0.5 text-[12px]", muted)}>
            Melacak perbandingan penjualan &amp; profit bersih sebelum vs sesudah Anda menaikkan/mengubah harga produk ke marketplace.
          </p>
        </div>

        {priceUpdatesQuery.isLoading ? (
          <p className={cn("flex items-center gap-2 border-t px-5 py-6 text-[12.5px]", isDark ? "border-slate-800" : "border-slate-100", muted)}>
            <Loader2 className="h-4 w-4 animate-spin" /> Memuat riwayat dampak perubahan harga…
          </p>
        ) : priceUpdates.length === 0 ? (
          <p
            className={cn(
              "border-t px-5 py-8 text-center text-[12.5px]",
              isDark ? "border-slate-800" : "border-slate-100",
              muted,
            )}
          >
            Belum ada riwayat update harga ke marketplace pada toko ini. Gunakan tombol &quot;Update ke Marketplace&quot; pada produk dijual rugi untuk mulai melacak dampaknya.
          </p>
        ) : (
          <ul
            className={cn(
              "divide-y border-t text-[12.5px]",
              isDark ? "divide-slate-800 border-slate-800" : "divide-slate-100 border-slate-100",
            )}
          >
            {priceUpdates.map((u) => {
              const pGain = u.profit_after - u.profit_before;
              return (
                <li
                  key={u.id}
                  className="flex flex-col justify-between gap-3 px-4 py-3.5 sm:px-5 lg:flex-row lg:items-center"
                >
                  <div className="min-w-0 flex-1">
                    <p className="truncate font-bold">
                      {u.product_name || "Produk"}
                      {u.variant_name && u.variant_name !== "Default" ? ` · ${u.variant_name}` : ""}
                    </p>
                    <p className={cn("mt-0.5 text-[11.5px]", muted)}>
                      Harga: <span className="font-mono">{rupiah(u.old_price)}</span> →{" "}
                      <strong className="font-mono text-[#007AFF]">{rupiah(u.new_price)}</strong> · Diubah{" "}
                      {when(u.updated_at)} (jendela ukur {u.span_hours < 24 ? `${u.span_hours} jam` : `${(u.span_hours / 24).toFixed(1)} hari`})
                    </p>
                  </div>

                  <div className="grid grid-cols-3 gap-4 font-mono text-[12px] tabular-nums sm:gap-6">
                    <div>
                      <p className={cn("font-sans text-[11px]", muted)}>Unit Terjual</p>
                      <p className="font-bold">
                        {formatNumber(u.units_before)} → {formatNumber(u.units_after)}
                      </p>
                    </div>
                    <div>
                      <p className={cn("font-sans text-[11px]", muted)}>Omzet</p>
                      <p className="font-bold">
                        {rupiah(u.revenue_before)} → {rupiah(u.revenue_after)}
                      </p>
                    </div>
                    <div className="text-right">
                      <p className={cn("font-sans text-[11px]", muted)}>Selisih Profit</p>
                      <p
                        className={cn(
                          "inline-flex items-center justify-end gap-0.5 font-extrabold",
                          pGain >= 0 ? "text-emerald-600" : "text-rose-600",
                        )}
                      >
                        {pGain >= 0 ? <TrendingUp className="h-3.5 w-3.5" /> : <TrendingDown className="h-3.5 w-3.5" />}
                        {pGain >= 0 ? "+" : ""}
                        {rupiah(pGain)}
                      </p>
                    </div>
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </section>
    </div>
  );
}
