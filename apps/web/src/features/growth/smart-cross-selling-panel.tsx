"use client";

import { useQuery } from "@tanstack/react-query";
import {
  ArrowRight,
  Flame,
  Layers,
  Loader2,
  Package,
  PackagePlus,
  Sparkles,
  TrendingUp,
} from "lucide-react";
import { useState } from "react";
import type { Kind, PromoDraft, PromoProduct } from "@/features/growth/promotions-api";
import { api } from "@/lib/api/client";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { cn, formatNumber } from "@/lib/utils/format";

type CrossSellProduct = {
  product_id: string;
  parent_sku: string;
  name: string;
  image_url: string;
  avg_price: number;
  avg_hpp: number;
  available_stock: number;
  orders_count: number;
};

type CrossSellPair = {
  anchor: CrossSellProduct;
  companion: CrossSellProduct;
  co_orders: number;
  confidence_pct: number;
  lift: number;
  combined_price: number;
  combined_hpp: number;
  suggested_promo: "BUNDLE" | "ADD_ON";
  suggested_discount_pct: number;
  bundle_price: number;
  est_bundle_profit: number;
  est_bundle_margin_pct: number;
  reason: string;
  strategy_type: "MARKET_BASKET" | "SLOW_MOVING_LIQUIDATION";
};

type CrossSellingReport = {
  period_days: number;
  total_orders: number;
  multi_item_orders: number;
  multi_item_rate_pct: number;
  avg_items_per_order: number;
  avg_order_value: number;
  potential_aov_lift_pct: number;
  market_basket_pairs: CrossSellPair[];
  slow_moving_bundles: CrossSellPair[];
};

export function SmartCrossSellingPanel({
  isDark,
  storeId,
  canWrite,
  products,
  onCreatePromo,
}: {
  isDark: boolean;
  storeId?: string;
  canWrite: boolean;
  products: PromoProduct[];
  onCreatePromo: (draft: Partial<PromoDraft> & { kind: Kind }) => void;
}) {
  const [days, setDays] = useState<30 | 60 | 90>(60);
  const [view, setView] = useState<"basket" | "slow">("basket");

  const matchPromoProductID = (p: CrossSellProduct): string | null => {
    const byId = products.find((x) => x.id === p.product_id);
    if (byId) return byId.id;
    const skuKey = p.parent_sku?.trim().toLowerCase();
    if (skuKey) {
      const bySku = products.find((x) => x.sku?.trim().toLowerCase() === skuKey);
      if (bySku) return bySku.id;
    }
    const nameKey = p.name?.trim().toLowerCase();
    if (nameKey) {
      const byName = products.find((x) => x.name?.trim().toLowerCase() === nameKey);
      if (byName) return byName.id;
    }
    return null;
  };

  const query = useQuery({
    queryKey: ["growth-smart-cross-sell", storeId ?? "ALL", days],
    queryFn: () =>
      api<CrossSellingReport>("/growth/promotions/cross-sell", {
        query: {
          days,
          ...(storeId ? { store_id: storeId } : {}),
        },
      }),
    staleTime: 60_000,
  });

  const data = query.data;
  const card = cn("rounded-2xl border p-4 sm:p-5", isDark ? "border-slate-800 bg-slate-900/75" : "border-slate-200 bg-white");
  const heading = isDark ? "text-slate-100" : "text-slate-900";
  const muted = isDark ? "text-slate-400" : "text-slate-500";
  const pairs = view === "basket" ? (data?.market_basket_pairs ?? []) : (data?.slow_moving_bundles ?? []);

  const estMonthlyOrdersOf = (pair: CrossSellPair) => {
    if (pair.co_orders > 0) {
      return Math.max(1, Math.round((pair.co_orders / days) * 30));
    }
    return Math.max(1, Math.round(((pair.anchor.orders_count / days) * 30) * 0.1));
  };
  const totalEstMonthlyProfit = pairs.reduce(
    (sum, pair) => sum + Math.max(0, pair.est_bundle_profit) * estMonthlyOrdersOf(pair),
    0,
  );

  return (
    <div className="space-y-4">
      {/* Header & Period Selector */}
      <div className={cn(card, "flex flex-wrap items-center justify-between gap-3")}>
        <div>
          <div className={cn("inline-flex items-center gap-1.5 text-[14px] font-bold", heading)}>
            <Sparkles className="h-4 w-4 text-[#007AFF]" />
            <span>Smart Cross-Selling (Market Basket &amp; Bundle Engine)</span>
          </div>
          <p className={cn("mt-0.5 text-[12px]", muted)}>
            Menemukan pasangan produk yang paling sering dibeli bersamaan serta ide paket Best Seller × Slow Moving berbasis profit bersih.
          </p>
        </div>
        <div className={cn("inline-flex rounded-xl p-1 text-[12px] font-semibold", isDark ? "bg-slate-800" : "bg-slate-100")}>
          {([30, 60, 90] as const).map((d) => (
            <button
              key={d}
              type="button"
              onClick={() => setDays(d)}
              className={cn(
                "rounded-lg px-2.5 py-1 transition",
                days === d
                  ? isDark ? "bg-slate-900 text-[#38BDF8] shadow-xs" : "bg-white text-[#007AFF] shadow-xs"
                  : muted,
              )}
            >
              {d} Hari
            </button>
          ))}
        </div>
      </div>

      {query.isLoading ? (
        <p className={cn("flex items-center gap-2 py-8 text-[13px]", muted)}>
          <Loader2 className="h-4 w-4 animate-spin" /> Menganalisis keranjang pesanan…
        </p>
      ) : !data ? (
        <p className={cn(card, "text-center text-[13px] text-rose-500")}>
          Gagal memuat analisis Smart Cross-Selling.
        </p>
      ) : (
        <>
          {/* KPI Strip */}
          <div className="grid grid-cols-2 gap-3 lg:grid-cols-6">
            <MiniStat label="Pesanan Multi-Produk" value={`${formatNumber(data.multi_item_orders)}`} sub={`${data.multi_item_rate_pct.toFixed(1)}% dari ${formatNumber(data.total_orders)}`} isDark={isDark} />
            <MiniStat label="Rata-rata Item / Order" value={`${data.avg_items_per_order.toFixed(2)} pcs`} isDark={isDark} />
            <MiniStat label="Avg Order Value (AOV)" value={formatIDR(data.avg_order_value)} isDark={isDark} />
            <MiniStat label="Pasangan Ditemukan" value={`${formatNumber(data.market_basket_pairs.length)} pasang`} tone="blue" isDark={isDark} />
            <MiniStat
              label="Potensi Kenaikan AOV"
              value={data.potential_aov_lift_pct > 0 ? `+${data.potential_aov_lift_pct.toFixed(1)}%` : "—"}
              tone="emerald"
              isDark={isDark}
            />
            <MiniStat
              label="Est. Profit / Bulan"
              value={formatIDRCompact(totalEstMonthlyProfit)}
              sub="Simulasi dari pasangan aktif"
              tone="emerald"
              isDark={isDark}
            />
          </div>

          {/* Sub-mode Toggle */}
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => setView("basket")}
              className={cn(
                "inline-flex items-center gap-1.5 rounded-xl border px-3.5 py-2 text-[12.5px] font-semibold transition",
                view === "basket"
                  ? "border-[#007AFF] bg-[#007AFF] text-white"
                  : isDark ? "border-slate-800 bg-slate-900 text-slate-300" : "border-slate-200 bg-white text-slate-700 hover:bg-slate-50",
              )}
            >
              <TrendingUp className="h-3.5 w-3.5" />
              <span>Sering Dibeli Bersama ({data.market_basket_pairs.length})</span>
            </button>
            <button
              type="button"
              onClick={() => setView("slow")}
              className={cn(
                "inline-flex items-center gap-1.5 rounded-xl border px-3.5 py-2 text-[12.5px] font-semibold transition",
                view === "slow"
                  ? "border-[#007AFF] bg-[#007AFF] text-white"
                  : isDark ? "border-slate-800 bg-slate-900 text-slate-300" : "border-slate-200 bg-white text-slate-700 hover:bg-slate-50",
              )}
            >
              <Flame className="h-3.5 w-3.5" />
              <span>Bundle Best Seller × Slow Moving ({data.slow_moving_bundles.length})</span>
            </button>
          </div>

          {/* Pairs Grid */}
          {pairs.length === 0 ? (
            <div className={cn(card, "py-10 text-center text-[13px]", muted)}>
              {view === "basket"
                ? `Belum ada pasangan produk yang dibeli bersamaan ≥2 kali dalam ${days} hari terakhir.`
                : "Belum ada kandidat bundle Best Seller × Slow Moving yang memenuhi kriteria stok."}
            </div>
          ) : (
            <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
              {pairs.map((pair, idx) => (
                <div
                  key={`${pair.anchor.product_id}-${pair.companion.product_id}-${idx}`}
                  className={cn(card, "flex flex-col justify-between gap-3")}
                >
                  <div className="space-y-3">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <span
                        className={cn(
                          "inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[10.5px] font-bold",
                          pair.suggested_promo === "ADD_ON"
                            ? "bg-violet-500/15 text-violet-500"
                            : "bg-sky-500/15 text-sky-500",
                        )}
                      >
                        {pair.suggested_promo === "ADD_ON" ? (
                          <PackagePlus className="h-3 w-3" />
                        ) : (
                          <Layers className="h-3 w-3" />
                        )}
                        Saran: {pair.suggested_promo === "ADD_ON" ? "Add-on Deal" : "Bundle Deal"} · Diskon {pair.suggested_discount_pct}%
                      </span>
                      {pair.co_orders > 0 && (
                        <span className={cn("font-mono text-[11px] font-semibold", muted)}>
                          {pair.co_orders}× beli bareng · Conf {pair.confidence_pct.toFixed(1)}% · Lift {pair.lift.toFixed(2)}x
                        </span>
                      )}
                    </div>

                    {/* Product A -> Product B */}
                    <div className="grid grid-cols-[1fr_auto_1fr] items-center gap-2.5">
                      <ProductChip p={pair.anchor} badge="Produk Utama" isDark={isDark} />
                      <ArrowRight className={cn("h-4 w-4 shrink-0", muted)} />
                      <ProductChip
                        p={pair.companion}
                        badge={view === "slow" ? "Slow Moving" : "Pendamping"}
                        isDark={isDark}
                      />
                    </div>

                    <p className={cn("text-[11.5px] leading-relaxed", muted)}>{pair.reason}</p>
                  </div>

                  <div className={cn("flex flex-wrap items-center justify-between gap-3 border-t pt-3", isDark ? "border-slate-800" : "border-slate-100")}>
                    <div className="flex flex-wrap gap-x-4 gap-y-1 text-[11.5px]">
                      <span>
                        <span className={muted}>Harga Paket:</span>{" "}
                        <strong className={cn("font-mono", heading)}>{formatIDR(pair.bundle_price)}</strong>
                        <span className={cn("ml-1 font-mono text-[10.5px] line-through", muted)}>
                          {formatIDRCompact(pair.combined_price)}
                        </span>
                      </span>
                      <span>
                        <span className={muted}>Est. Profit / Paket:</span>{" "}
                        <strong className={cn("font-mono", pair.est_bundle_profit >= 0 ? "text-emerald-500" : "text-rose-500")}>
                          {formatIDR(pair.est_bundle_profit)} ({pair.est_bundle_margin_pct.toFixed(1)}%)
                        </strong>
                      </span>
                      <span>
                        <span className={muted}>Est. Profit / Bulan:</span>{" "}
                        <strong className={cn("font-mono", pair.est_bundle_profit >= 0 ? "text-emerald-500" : "text-rose-500")}>
                          {formatIDRCompact(pair.est_bundle_profit * estMonthlyOrdersOf(pair))}
                        </strong>{" "}
                        <span className={cn("text-[10.5px]", muted)}>({estMonthlyOrdersOf(pair)} paket)</span>
                      </span>
                    </div>
                    {canWrite && (
                      <button
                        type="button"
                        onClick={() => {
                          const anchorId = matchPromoProductID(pair.anchor);
                          const compId = matchPromoProductID(pair.companion);
                          if (pair.suggested_promo === "ADD_ON") {
                            onCreatePromo({
                              kind: "ADD_ON",
                              name: `Add-on ${pair.anchor.parent_sku || pair.anchor.name.slice(0, 18)}`,
                              product_ids: anchorId ? [anchorId] : [],
                              add_on_ids: compId ? [compId] : [],
                              percent: pair.suggested_discount_pct,
                            });
                          } else {
                            const ids = [anchorId, compId].filter((x): x is string => Boolean(x));
                            onCreatePromo({
                              kind: "BUNDLE",
                              name: `Bundle ${pair.anchor.parent_sku || pair.anchor.name.slice(0, 18)}`,
                              product_ids: ids,
                              min_items: 2,
                              percent: pair.suggested_discount_pct,
                            });
                          }
                        }}
                        className="inline-flex h-8 items-center gap-1 rounded-lg bg-[#007AFF] px-3 text-[11.5px] font-semibold text-white hover:bg-[#0062CC]"
                      >
                        Buat {pair.suggested_promo === "ADD_ON" ? "Add-on" : "Bundle"}
                      </button>
                    )}
                  </div>
                </div>
              ))}
            </div>
          )}
        </>
      )}
    </div>
  );
}

function ProductChip({ p, badge, isDark }: { p: CrossSellProduct; badge: string; isDark: boolean }) {
  return (
    <div
      className={cn(
        "flex min-w-0 items-center gap-2 rounded-xl border p-2",
        isDark ? "border-slate-800 bg-slate-950/70" : "border-slate-200 bg-slate-50/70",
      )}
    >
      {p.image_url ? (
        <img src={p.image_url} alt={p.name} className="h-10 w-10 shrink-0 rounded-lg object-cover" />
      ) : (
        <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-slate-200/60 text-slate-400">
          <Package className="h-4 w-4" />
        </div>
      )}
      <div className="min-w-0">
        <span className="block text-[9.5px] font-bold uppercase tracking-wide text-[#007AFF]">{badge}</span>
        <p className={cn("truncate text-[11.5px] font-bold", isDark ? "text-slate-100" : "text-slate-900")} title={p.name}>
          {p.name}
        </p>
        <p className={cn("truncate font-mono text-[10.5px]", isDark ? "text-slate-400" : "text-slate-500")}>
          {formatIDR(p.avg_price)} · Stok {formatNumber(p.available_stock)}
        </p>
      </div>
    </div>
  );
}

function MiniStat({
  label,
  value,
  sub,
  tone,
  isDark,
}: {
  label: string;
  value: string;
  sub?: string;
  tone?: "blue" | "emerald";
  isDark: boolean;
}) {
  return (
    <div className={cn("rounded-xl border px-3.5 py-3", isDark ? "border-slate-800 bg-slate-900/75" : "border-slate-200 bg-white")}>
      <p className={cn("text-[11px] font-semibold", isDark ? "text-slate-400" : "text-slate-500")}>{label}</p>
      <p
        className={cn(
          "mt-1 font-mono text-[15px] font-extrabold tabular-nums",
          tone === "emerald"
            ? "text-emerald-500"
            : tone === "blue"
              ? "text-[#007AFF]"
              : isDark ? "text-slate-100" : "text-slate-900",
        )}
      >
        {value}
      </p>
      {sub && <p className={cn("mt-0.5 text-[10.5px]", isDark ? "text-slate-400" : "text-slate-500")}>{sub}</p>}
    </div>
  );
}
