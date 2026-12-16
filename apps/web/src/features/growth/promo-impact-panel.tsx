"use client";

import { useQuery } from "@tanstack/react-query";
import {
  ArrowDownRight,
  ArrowUpRight,
  BarChart3,
  CheckCircle2,
  ChevronRight,
  Clock,
  Info,
  Loader2,
  Package,
  Receipt,
  Search,
  TrendingDown,
  TrendingUp,
  Upload,
} from "lucide-react";
import { useMemo, useState } from "react";
import { DetailDrawer } from "@/components/enterprise/enterprise-ui";
import { KINDS, rupiah, when, type Overview, type Promotion } from "@/features/growth/promotions-api";
import { ProductThumb } from "@/features/purchase/ui";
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

type PromoImpactProduct = {
  product_id: string;
  name: string;
  sku: string;
  image_url: string;
  has_hpp: boolean;
  units_before: number;
  units_during: number;
  revenue_before: number;
  revenue_during: number;
  profit_before: number;
  profit_during: number;
};

type PromoImpactOrder = {
  order_id: string;
  order_sn: string;
  order_date: string;
  order_status: string;
  units: number;
  revenue: number;
  est_profit: number;
  product_names: string[];
};

type PromoImpactDetail = {
  promotion: Promotion;
  economics: Overview["economics"];
  before_from?: string;
  before_to?: string;
  during_from?: string;
  during_to?: string;
  products: PromoImpactProduct[];
  orders: PromoImpactOrder[];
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

function promoConfigSummary(p: Promotion): string {
  const d = p.plan;
  const parts: string[] = [];
  if (d.percent > 0) parts.push(`Diskon ${d.percent}%`);
  if (d.amount > 0) parts.push(`Potongan ${rupiah(d.amount)}`);
  if (d.max_amount > 0) parts.push(`Maks ${rupiah(d.max_amount)}`);
  if (d.min_spend > 0) parts.push(`Min. belanja ${rupiah(d.min_spend)}`);
  if (d.min_items > 0) parts.push(`Min. ${d.min_items} barang`);
  if (d.code) parts.push(`Kode ${d.code}`);
  if (p.quantity > 0) parts.push(`Terpakai ${formatNumber(p.used)} / ${formatNumber(p.quantity)}`);
  return parts.join(" · ");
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
  const [selectedPromo, setSelectedPromo] = useState<Promotion | null>(null);
  const [selectedPriceUpdate, setSelectedPriceUpdate] = useState<PriceUpdateImpactItem | null>(null);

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
              Membandingkan durasi waktu yang sama tepat sebelum promo dimulai terhadap selama promo berjalan. Klik baris promo untuk melihat detail per produk dan daftar pesanan.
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
                <li key={p.id}>
                  <button
                    type="button"
                    onClick={() => setSelectedPromo(p)}
                    className={cn(
                      "group flex w-full cursor-pointer flex-col justify-between gap-3 px-4 py-3.5 text-left transition sm:px-5 lg:flex-row lg:items-center",
                      isDark ? "hover:bg-slate-800/55" : "hover:bg-slate-50/90",
                    )}
                  >
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-bold group-hover:text-[#007AFF]">{p.name}</span>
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

                    <div className="flex flex-wrap items-center justify-between gap-4 lg:justify-end">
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

                      <span
                        className={cn(
                          "inline-flex shrink-0 items-center gap-1 rounded-lg border px-2.5 py-1 text-[11px] font-semibold transition group-hover:border-[#007AFF] group-hover:text-[#007AFF]",
                          isDark ? "border-slate-700 text-slate-300" : "border-slate-200 text-slate-600",
                        )}
                      >
                        <span>Detail</span>
                        <ChevronRight className="h-3.5 w-3.5 transition-transform group-hover:translate-x-0.5" />
                      </span>
                    </div>
                  </button>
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
            Melacak perbandingan penjualan &amp; profit bersih sebelum vs sesudah Anda menaikkan/mengubah harga produk ke marketplace. Klik baris untuk melihat rincian dampak.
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
                <li key={u.id}>
                  <button
                    type="button"
                    onClick={() => setSelectedPriceUpdate(u)}
                    className={cn(
                      "group flex w-full cursor-pointer flex-col justify-between gap-3 px-4 py-3.5 text-left transition sm:px-5 lg:flex-row lg:items-center",
                      isDark ? "hover:bg-slate-800/55" : "hover:bg-slate-50/90",
                    )}
                  >
                    <div className="min-w-0 flex-1">
                      <p className="truncate font-bold group-hover:text-[#007AFF]">
                        {u.product_name || "Produk"}
                        {u.variant_name && u.variant_name !== "Default" ? ` · ${u.variant_name}` : ""}
                      </p>
                      <p className={cn("mt-0.5 text-[11.5px]", muted)}>
                        Harga: <span className="font-mono">{rupiah(u.old_price)}</span> →{" "}
                        <strong className="font-mono text-[#007AFF]">{rupiah(u.new_price)}</strong> · Diubah{" "}
                        {when(u.updated_at)} (jendela ukur {u.span_hours < 24 ? `${u.span_hours} jam` : `${(u.span_hours / 24).toFixed(1)} hari`})
                      </p>
                    </div>

                    <div className="flex flex-wrap items-center justify-between gap-4 lg:justify-end">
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

                      <span
                        className={cn(
                          "inline-flex shrink-0 items-center gap-1 rounded-lg border px-2.5 py-1 text-[11px] font-semibold transition group-hover:border-[#007AFF] group-hover:text-[#007AFF]",
                          isDark ? "border-slate-700 text-slate-300" : "border-slate-200 text-slate-600",
                        )}
                      >
                        <span>Detail</span>
                        <ChevronRight className="h-3.5 w-3.5 transition-transform group-hover:translate-x-0.5" />
                      </span>
                    </div>
                  </button>
                </li>
              );
            })}
          </ul>
        )}
      </section>

      {/* Slide-Over Drawers */}
      <PromoImpactDetailDrawer
        promo={selectedPromo}
        channelAccountId={channelAccountId}
        isDark={isDark}
        onClose={() => setSelectedPromo(null)}
      />
      <PriceUpdateImpactDetailDrawer
        item={selectedPriceUpdate}
        isDark={isDark}
        onClose={() => setSelectedPriceUpdate(null)}
      />
    </div>
  );
}

function PromoImpactDetailDrawer({
  promo,
  channelAccountId,
  isDark,
  onClose,
}: {
  promo: Promotion | null;
  channelAccountId: string;
  isDark: boolean;
  onClose: () => void;
}) {
  const [orderSearch, setOrderSearch] = useState("");
  const detailQuery = useQuery({
    queryKey: ["growth-promo-impact-detail", channelAccountId, promo?.id],
    queryFn: () =>
      api<PromoImpactDetail>(`/growth/promotions/${channelAccountId}/${promo!.id}/impact-detail`),
    enabled: Boolean(promo),
    staleTime: 30_000,
  });

  const activePromo = detailQuery.data?.promotion ?? promo;
  const r = activePromo?.result ?? null;
  const detail = detailQuery.data;
  const muted = isDark ? "text-slate-400" : "text-slate-500";
  const subCard = cn(
    "rounded-xl border p-3",
    isDark ? "border-slate-800 bg-slate-900/70" : "border-slate-200/80 bg-slate-50/75",
  );

  const filteredOrders = useMemo(() => {
    const raw = detail?.orders ?? [];
    const q = orderSearch.trim().toLowerCase();
    if (!q) return raw;
    return raw.filter(
      (o) =>
        o.order_sn.toLowerCase().includes(q) ||
        o.product_names.some((name) => name.toLowerCase().includes(q)),
    );
  }, [detail?.orders, orderSearch]);

  if (!promo || !activePromo) return null;

  const totBefore = r
    ? (r.total_profit_before ?? Math.round(r.profit_per_day_before * Math.max(1, r.days)))
    : 0;
  const totAfter = r
    ? (r.total_profit ?? Math.round(r.profit_per_day * Math.max(1, r.days)))
    : 0;
  const profitGain = totAfter - totBefore;
  const revDelta = r ? (r.revenue ?? 0) - (r.revenue_before ?? 0) : 0;
  const ordersDelta = r ? r.orders - r.orders_before : 0;
  const dailyDelta = r ? r.profit_per_day - r.profit_per_day_before : 0;
  const cfg = promoConfigSummary(activePromo);

  return (
    <DetailDrawer
      open
      onClose={onClose}
      title={activePromo.name}
      subtitle={[
        KINDS[activePromo.kind].label,
        activePromo.starts_at && activePromo.ends_at
          ? `${when(activePromo.starts_at)} – ${when(activePromo.ends_at)}`
          : "Tanpa batas waktu",
        r ? `Diukur ${durationLabel(r)}` : null,
      ]
        .filter(Boolean)
        .join(" · ")}
      badge={
        <span className="rounded-md bg-[#007AFF]/12 px-2 py-0.5 text-[10.5px] font-bold text-[#007AFF]">
          {activePromo.status === "RUNNING" ? "Berjalan" : "Selesai"}
        </span>
      }
    >
      {/* Promo Config & Comparison Window */}
      <div className={subCard}>
        <div className="flex flex-wrap items-center justify-between gap-2 text-[12px]">
          <span className="font-semibold">Konfigurasi &amp; Jendela Evaluasi</span>
          {activePromo.source === "SHOPEE" && (
            <span className={cn("text-[11px]", muted)}>Disinkronkan dari Seller Centre</span>
          )}
        </div>
        {cfg && <p className="mt-1 text-[12px] font-medium text-[#007AFF]">{cfg}</p>}
        {detail?.before_from && detail.before_to && detail.during_from && detail.during_to ? (
          <div className={cn("mt-2 grid gap-2 border-t pt-2 text-[11.5px] sm:grid-cols-2", isDark ? "border-slate-800" : "border-slate-200/80")}>
            <div>
              <span className={cn("block text-[10.5px] uppercase", muted)}>Periode Sebelum</span>
              <span className="font-semibold">{when(detail.before_from)} – {when(detail.before_to)}</span>
            </div>
            <div>
              <span className={cn("block text-[10.5px] uppercase", muted)}>Periode Selama Promo</span>
              <span className="font-semibold">{when(detail.during_from)} – {when(detail.during_to)}</span>
            </div>
          </div>
        ) : null}
      </div>

      {/* KPI Before vs During Cards */}
      {r ? (
        <div className="grid grid-cols-2 gap-2.5">
          <div className={subCard}>
            <p className={cn("text-[11px]", muted)}>Omzet Penjualan</p>
            <p className={cn("mt-0.5 font-mono text-[14.5px] font-extrabold", revDelta >= 0 ? "text-emerald-600" : "text-rose-600")}>
              {revDelta >= 0 ? "+" : ""}{rupiah(revDelta)}
            </p>
            <p className={cn("mt-0.5 font-mono text-[11px]", muted)}>
              {rupiah(r.revenue_before ?? 0)} → {rupiah(r.revenue ?? 0)} ({deltaPct(r.revenue_before ?? 0, r.revenue ?? 0)})
            </p>
          </div>

          <div className={subCard}>
            <p className={cn("text-[11px]", muted)}>Pesanan &amp; Qty Unit</p>
            <p className="mt-0.5 font-mono text-[14.5px] font-extrabold">
              {ordersDelta >= 0 ? "+" : ""}{formatNumber(ordersDelta)} pesanan
            </p>
            <p className={cn("mt-0.5 text-[11px]", muted)}>
              {formatNumber(r.orders_before)} → {formatNumber(r.orders)} ord · {formatNumber(r.units_before ?? r.orders_before)} → {formatNumber(r.units ?? r.orders)} unit
            </p>
          </div>

          <div className={subCard}>
            <p className={cn("text-[11px]", muted)}>Total Profit Bersih</p>
            <p className={cn("mt-0.5 font-mono text-[14.5px] font-extrabold", profitGain >= 0 ? "text-emerald-600" : "text-rose-600")}>
              {profitGain >= 0 ? "+" : ""}{rupiah(profitGain)}
            </p>
            <p className={cn("mt-0.5 font-mono text-[11px]", muted)}>
              {rupiah(totBefore)} → {rupiah(totAfter)}
            </p>
          </div>

          <div className={subCard}>
            <p className={cn("text-[11px]", muted)}>Rata-rata Profit / Hari</p>
            <p className={cn("mt-0.5 font-mono text-[14.5px] font-extrabold", dailyDelta >= 0 ? "text-emerald-600" : "text-rose-600")}>
              {dailyDelta >= 0 ? "+" : ""}{rupiah(dailyDelta)}/hari
            </p>
            <p className={cn("mt-0.5 font-mono text-[11px]", muted)}>
              {rupiah(r.profit_per_day_before)} → {rupiah(r.profit_per_day)}
            </p>
          </div>
        </div>
      ) : (
        <div className={cn("flex items-start gap-2.5 rounded-xl border p-3.5 text-[12px]", isDark ? "border-amber-500/30 bg-amber-950/30 text-amber-200" : "border-amber-200 bg-amber-50 text-amber-900")}>
          <Info className="mt-0.5 h-4 w-4 shrink-0" />
          <div>
            <p className="font-bold">Belum Ada Data Perbandingan Penuh</p>
            <p className="mt-0.5 leading-relaxed opacity-90">
              Promo baru berjalan kurang dari 1 jam atau daftar produknya belum tercatat dari Seller Centre (gunakan &quot;Ambil promo dari Shopee&quot; atau cek produk di bawah).
            </p>
          </div>
        </div>
      )}

      {/* Breakdown Loading / Sections */}
      {detailQuery.isLoading ? (
        <p className={cn("flex items-center gap-2 py-6 text-[12.5px]", muted)}>
          <Loader2 className="h-4 w-4 animate-spin text-[#007AFF]" /> Memuat rincian produk &amp; pesanan promo…
        </p>
      ) : (
        <>
          {/* Per-Product Impact */}
          <section className="space-y-2">
            <div className="flex items-center justify-between">
              <h3 className="flex items-center gap-1.5 text-[13px] font-bold">
                <Package className="h-4 w-4 text-[#007AFF]" />
                Rincian Dampak Per Produk ({detail?.products.length ?? 0})
              </h3>
            </div>
            {(detail?.products.length ?? 0) === 0 ? (
              <p className={cn(subCard, "text-center text-[12px]", muted)}>
                Tidak ada transaksi produk yang tercatat dalam jendela evaluasi ini.
              </p>
            ) : (
              <ul className={cn("divide-y rounded-xl border", isDark ? "divide-slate-800 border-slate-800" : "divide-slate-100 border-slate-200")}>
                {detail!.products.map((pr, idx) => {
                  const pDiff = pr.profit_during - pr.profit_before;
                  return (
                    <li key={`${pr.product_id || pr.sku}-${idx}`} className="flex items-center gap-3 px-3 py-2.5 text-[12px]">
                      <ProductThumb src={pr.image_url} alt={pr.name} size={36} />
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <p className="line-clamp-1 font-semibold" title={pr.name}>{pr.name}</p>
                          {!pr.has_hpp && (
                            <span className="rounded bg-amber-500/15 px-1.5 py-0.5 text-[10px] font-semibold text-amber-600">
                              Tanpa HPP
                            </span>
                          )}
                        </div>
                        <p className={cn("text-[11px] tabular-nums", muted)}>
                          {pr.sku ? `${pr.sku} · ` : ""}
                          Qty {formatNumber(pr.units_before)} → {formatNumber(pr.units_during)} · Omzet{" "}
                          {rupiah(pr.revenue_before)} → {rupiah(pr.revenue_during)}
                        </p>
                      </div>
                      <div className="shrink-0 text-right font-mono tabular-nums">
                        <p className={cn("text-[12px] font-extrabold", pDiff >= 0 ? "text-emerald-600" : "text-rose-600")}>
                          {pDiff >= 0 ? "+" : ""}{rupiah(pDiff)}
                        </p>
                        <p className={cn("text-[10.5px]", muted)}>
                          {rupiah(pr.profit_before)} → {rupiah(pr.profit_during)}
                        </p>
                      </div>
                    </li>
                  );
                })}
              </ul>
            )}
          </section>

          {/* Contributing Orders During Promo */}
          <section className="space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h3 className="flex items-center gap-1.5 text-[13px] font-bold">
                <Receipt className="h-4 w-4 text-[#007AFF]" />
                Pesanan Selama Promo ({detail?.orders.length ?? 0})
              </h3>
              {(detail?.orders.length ?? 0) > 3 && (
                <div className="relative">
                  <Search className={cn("pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2", muted)} />
                  <input
                    type="search"
                    value={orderSearch}
                    onChange={(e) => setOrderSearch(e.target.value)}
                    placeholder="Cari no. pesanan / produk…"
                    className={cn(
                      "h-8 w-52 rounded-lg border pr-2.5 pl-8 text-[11.5px] focus:border-[#007AFF] focus:outline-none",
                      isDark ? "border-slate-700 bg-slate-900 text-slate-100" : "border-slate-200 bg-white text-slate-900",
                    )}
                  />
                </div>
              )}
            </div>

            {filteredOrders.length === 0 ? (
              <p className={cn(subCard, "text-center text-[12px]", muted)}>
                {orderSearch ? "Tidak ada pesanan yang cocok dengan pencarian." : "Belum ada pesanan masuk selama jendela promo ini."}
              </p>
            ) : (
              <ul className={cn("divide-y rounded-xl border", isDark ? "divide-slate-800 border-slate-800" : "divide-slate-100 border-slate-200")}>
                {filteredOrders.map((ord) => (
                  <li key={ord.order_id} className="flex items-center justify-between gap-3 px-3 py-2.5 text-[12px]">
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="font-mono font-bold">{ord.order_sn}</span>
                        <span className={cn("rounded px-1.5 py-0.5 text-[10px] font-semibold", isDark ? "bg-slate-800 text-slate-300" : "bg-slate-100 text-slate-700")}>
                          {ord.order_status}
                        </span>
                      </div>
                      <p className={cn("mt-0.5 truncate text-[11px]", muted)}>
                        {ord.order_date} · {formatNumber(ord.units)} pcs · {ord.product_names.join(", ")}
                      </p>
                    </div>
                    <div className="shrink-0 text-right font-mono tabular-nums">
                      <p className="font-bold">{rupiah(ord.revenue)}</p>
                      <p className={cn("text-[10.5px] font-semibold", ord.est_profit >= 0 ? "text-emerald-600" : "text-rose-600")}>
                        Est. profit {ord.est_profit >= 0 ? "+" : ""}{rupiah(ord.est_profit)}
                      </p>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </section>
        </>
      )}
    </DetailDrawer>
  );
}

function PriceUpdateImpactDetailDrawer({
  item,
  isDark,
  onClose,
}: {
  item: PriceUpdateImpactItem | null;
  isDark: boolean;
  onClose: () => void;
}) {
  if (!item) return null;

  const muted = isDark ? "text-slate-400" : "text-slate-500";
  const subCard = cn(
    "rounded-xl border p-3",
    isDark ? "border-slate-800 bg-slate-900/70" : "border-slate-200/80 bg-slate-50/75",
  );
  const priceDiff = item.new_price - item.old_price;
  const pGain = item.profit_after - item.profit_before;
  const revDiff = item.revenue_after - item.revenue_before;
  const unitDiff = item.units_after - item.units_before;
  const unitProfitBefore = item.units_before > 0 ? item.profit_before / item.units_before : 0;
  const unitProfitAfter = item.units_after > 0 ? item.profit_after / item.units_after : 0;
  const spanLabel = item.span_hours < 24 ? `${item.span_hours} jam` : `${(item.span_hours / 24).toFixed(1)} hari`;

  return (
    <DetailDrawer
      open
      onClose={onClose}
      title={item.product_name || "Detail Perubahan Harga"}
      subtitle={[
        item.variant_name && item.variant_name !== "Default" ? `Varian ${item.variant_name}` : null,
        item.external_sku ? `SKU ${item.external_sku}` : null,
        `Diubah ${when(item.updated_at)}`,
      ]
        .filter(Boolean)
        .join(" · ")}
      badge={
        <span className={cn("rounded-md px-2 py-0.5 text-[10.5px] font-bold", pGain >= 0 ? "bg-emerald-500/15 text-emerald-600" : "bg-rose-500/15 text-rose-600")}>
          {pGain >= 0 ? "Profit Membaik" : "Profit Turun"}
        </span>
      }
    >
      {/* Price Change Hero */}
      <div className={cn("rounded-xl border p-4", isDark ? "border-sky-500/30 bg-sky-950/25" : "border-sky-200 bg-sky-50/75")}>
        <p className={cn("text-[11px] font-semibold uppercase", muted)}>Perubahan Harga Marketplace</p>
        <div className="mt-1.5 flex flex-wrap items-baseline gap-2 font-mono">
          <span className={cn("text-[15px] line-through", muted)}>{rupiah(item.old_price)}</span>
          <span className="text-[14px]">→</span>
          <span className="text-[20px] font-extrabold text-[#007AFF]">{rupiah(item.new_price)}</span>
          <span
            className={cn(
              "rounded-full px-2 py-0.5 text-[11px] font-bold",
              priceDiff >= 0 ? "bg-emerald-500/15 text-emerald-600" : "bg-amber-500/15 text-amber-600",
            )}
          >
            {priceDiff >= 0 ? "+" : ""}{rupiah(priceDiff)} ({deltaPct(item.old_price, item.new_price)})
          </span>
        </div>
        <p className={cn("mt-1.5 text-[11.5px]", muted)}>
          Jendela evaluasi sama panjang: <strong>{spanLabel}</strong> sebelum perubahan harga vs <strong>{spanLabel}</strong> sesudah perubahan harga.
        </p>
      </div>

      {/* 4 Comparison Cards */}
      <div className="grid grid-cols-2 gap-2.5">
        <div className={subCard}>
          <p className={cn("text-[11px]", muted)}>Unit Terjual</p>
          <p className="mt-0.5 font-mono text-[15px] font-extrabold">
            {unitDiff >= 0 ? "+" : ""}{formatNumber(unitDiff)} pcs
          </p>
          <p className={cn("mt-0.5 font-mono text-[11px]", muted)}>
            {formatNumber(item.units_before)} → {formatNumber(item.units_after)} ({deltaPct(item.units_before, item.units_after)})
          </p>
        </div>

        <div className={subCard}>
          <p className={cn("text-[11px]", muted)}>Omzet Penjualan</p>
          <p className={cn("mt-0.5 font-mono text-[15px] font-extrabold", revDiff >= 0 ? "text-emerald-600" : "text-rose-600")}>
            {revDiff >= 0 ? "+" : ""}{rupiah(revDiff)}
          </p>
          <p className={cn("mt-0.5 font-mono text-[11px]", muted)}>
            {rupiah(item.revenue_before)} → {rupiah(item.revenue_after)} ({deltaPct(item.revenue_before, item.revenue_after)})
          </p>
        </div>

        <div className={subCard}>
          <p className={cn("text-[11px]", muted)}>Estimasi Profit Bersih</p>
          <p className={cn("mt-0.5 font-mono text-[15px] font-extrabold", pGain >= 0 ? "text-emerald-600" : "text-rose-600")}>
            {pGain >= 0 ? "+" : ""}{rupiah(pGain)}
          </p>
          <p className={cn("mt-0.5 font-mono text-[11px]", muted)}>
            {rupiah(item.profit_before)} → {rupiah(item.profit_after)}
          </p>
        </div>

        <div className={subCard}>
          <p className={cn("text-[11px]", muted)}>Rata-rata Profit / Unit</p>
          <p className="mt-0.5 font-mono text-[15px] font-extrabold">
            {item.units_after > 0 ? rupiah(unitProfitAfter) : "—"}
          </p>
          <p className={cn("mt-0.5 font-mono text-[11px]", muted)}>
            Sebelum: {item.units_before > 0 ? rupiah(unitProfitBefore) : "—"}
          </p>
        </div>
      </div>

      {/* Summary Verdict */}
      <div className={cn("rounded-xl border p-3.5 text-[12px] leading-relaxed", isDark ? "border-slate-800 bg-slate-900/50" : "border-slate-200 bg-slate-50")}>
        <p className="font-bold">Kesimpulan Dampak</p>
        <p className={cn("mt-1", muted)}>
          {item.units_after === 0 && item.units_before === 0
            ? "Belum ada transaksi yang tercatat sebelum maupun sesudah perubahan harga dalam jendela waktu ini."
            : pGain > 0
              ? `Pembaruan harga berhasil meningkatkan estimasi profit bersih sebesar ${rupiah(pGain)} dibandingkan periode sebelumnya.`
              : unitDiff < 0
                ? "Volume penjualan menurun setelah perubahan harga. Pertimbangkan mengevaluasi titik harga atau memasang promo pendukung seperti Voucher/Bundle."
                : "Total profit belum meningkat pada jendela waktu saat ini; pantau kembali setelah lebih banyak pesanan masuk."}
        </p>
      </div>
    </DetailDrawer>
  );
}
