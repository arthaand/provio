"use client";

import { useQuery } from "@tanstack/react-query";
import {
  ArrowDownRight,
  ArrowUpRight,
  Loader2,
  TrendingDown,
  Trophy,
} from "lucide-react";
import Link from "next/link";
import { useEffect, useMemo } from "react";
import { api } from "@/lib/api/client";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn, formatNumber } from "@/lib/utils/format";

type ProductCostItem = {
  key: string;
  product_name: string;
  sku: string;
  orders: number;
  units: number;
  net_sales: number;
  ads: number;
  ads_tax: number;
  profit: number;
  margin_pct: number;
};

export function ProductProfitRanking({
  from,
  to,
  refreshTick,
  enabled,
  isQueued = false,
  scopeKey,
  onStageLoaded,
}: {
  from: string;
  to: string;
  refreshTick: number;
  enabled: boolean;
  isQueued?: boolean;
  scopeKey?: string;
  onStageLoaded?: (scopeKey: string) => void;
}) {
  const { selectedStoreScope, visibleStores } = useSellerStores();

  const activeStore = useMemo(
    () => visibleStores.find((s) => s.storeCode === selectedStoreScope),
    [visibleStores, selectedStoreScope],
  );
  const storeParam =
    selectedStoreScope === "ALL"
      ? "ALL"
      : selectedStoreScope !== "NONE"
        ? activeStore?.id || selectedStoreScope
        : undefined;

  const query = useQuery({
    queryKey: [
      "exec-dash-product-ranking",
      selectedStoreScope,
      from,
      to,
      refreshTick,
    ],
    queryFn: () =>
      api<{ items: ProductCostItem[] }>("/finance/product-costs", {
        query: {
          from,
          to,
          ...(storeParam ? { store_id: storeParam } : {}),
        },
      }),
    enabled: enabled && selectedStoreScope !== "NONE",
    staleTime: 15_000,
    refetchInterval: 15_000,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
    placeholderData: (prev, prevQuery) =>
      prevQuery?.queryKey?.[1] === selectedStoreScope &&
      prevQuery?.queryKey?.[2] === from &&
      prevQuery?.queryKey?.[3] === to &&
      prevQuery?.queryKey?.[4] === refreshTick
        ? prev
        : undefined,
  });

  useEffect(() => {
    if (!isQueued && enabled && !query.isPending && scopeKey) {
      onStageLoaded?.(scopeKey);
    }
  }, [isQueued, enabled, query.isPending, scopeKey, onStageLoaded]);

  const showLoading = isQueued || query.isPending;

  const { topProfit, topLoss } = useMemo(() => {
    const items = query.data?.items ?? [];
    const profitable = items
      .filter((p) => (p.profit ?? 0) > 0)
      .sort((a, b) => b.profit - a.profit)
      .slice(0, 5);
    const losing = items
      .filter((p) => (p.profit ?? 0) < 0)
      .sort((a, b) => a.profit - b.profit)
      .slice(0, 5);
    return { topProfit: profitable, topLoss: losing };
  }, [query.data]);

  return (
    <section className="grid grid-cols-1 gap-3 lg:grid-cols-2">
      {/* 1. Top Produk Berdasarkan Profit */}
      <div className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white shadow-2xs">
        <div className="flex items-center justify-between gap-2.5 border-b border-[#EEF2F7] px-3.5 py-3 sm:px-4">
          <div className="flex min-w-0 items-center gap-2.5">
            <span className="flex h-8.5 w-8.5 shrink-0 items-center justify-center rounded-xl bg-emerald-50 text-emerald-600">
              <Trophy className="h-4 w-4" />
            </span>
            <div className="min-w-0">
              <h2 className="truncate text-[13.5px] font-bold text-[#0F172A] sm:text-[14.5px]">
                Top Produk Berdasarkan Profit
              </h2>
              <p className="truncate text-[11px] text-[#64748B]">
                Kontributor laba bersih terbesar periode ini
              </p>
            </div>
          </div>
          <Link
            href="/insight/profitos/performance"
            className="shrink-0 rounded-lg bg-emerald-50 px-2.5 py-1 text-[11px] font-semibold text-emerald-700 hover:bg-emerald-100"
          >
            Semua
          </Link>
        </div>

        <div className="p-3 sm:p-3.5">
          {showLoading ? (
            <div className="space-y-2">
              <div className="flex items-center gap-1.5 px-1 pb-1 text-[11.5px] font-medium text-[#64748B]">
                <Loader2 className={cn("h-3.5 w-3.5 text-emerald-600", !isQueued && "animate-spin")} />
                <span>{isQueued ? "Menunggu transaksi berkontribusi…" : "Memuat top produk profit…"}</span>
              </div>
              {Array.from({ length: 4 }).map((_, idx) => (
                <div
                  key={idx}
                  className="flex items-center justify-between gap-2.5 rounded-xl border border-[#EEF2F7] bg-[#FAFCFF] px-3 py-2.5"
                >
                  <div className="flex min-w-0 flex-1 items-center gap-2.5">
                    <div className="provio-skeleton h-6 w-6 shrink-0 rounded-lg" />
                    <div className="min-w-0 flex-1 space-y-1.5">
                      <div className="provio-skeleton h-3.5 w-3/4 rounded" />
                      <div className="provio-skeleton h-2.5 w-1/2 rounded" />
                    </div>
                  </div>
                  <div className="shrink-0 space-y-1 text-right">
                    <div className="provio-skeleton ml-auto h-3.5 w-20 rounded" />
                    <div className="provio-skeleton ml-auto h-2.5 w-14 rounded" />
                  </div>
                </div>
              ))}
            </div>
          ) : topProfit.length === 0 ? (
            <p className="py-10 text-center text-[12.5px] text-[#64748B]">
              Belum ada produk dengan profit positif pada periode ini.
            </p>
          ) : (
            <div className="space-y-2">
              {topProfit.map((item, idx) => (
                <div
                  key={item.key || `${item.sku}-${idx}`}
                  className="flex items-center justify-between gap-2.5 rounded-xl border border-[#EEF2F7] bg-[#FAFCFF] px-3 py-2.5 transition hover:border-emerald-200"
                >
                  <div className="flex min-w-0 items-center gap-2.5">
                    <span
                      className={cn(
                        "flex h-6 w-6 shrink-0 items-center justify-center rounded-lg text-[11px] font-extrabold tabular-nums",
                        idx === 0
                          ? "bg-amber-400 text-slate-950"
                          : idx === 1
                            ? "bg-slate-300 text-slate-900"
                            : idx === 2
                              ? "bg-amber-700/80 text-white"
                              : "bg-slate-100 text-[#64748B]",
                      )}
                    >
                      {idx + 1}
                    </span>
                    <div className="min-w-0">
                      <p className="truncate text-[12.5px] font-bold text-[#0F172A]">
                        {item.product_name || item.sku || "Produk"}
                      </p>
                      <p className="mt-0.5 truncate text-[10.5px] text-[#64748B]">
                        {formatNumber(item.orders)} pesanan · {formatNumber(item.units)} unit · Omzet{" "}
                        {formatIDRCompact(item.net_sales)}
                      </p>
                    </div>
                  </div>

                  <div className="shrink-0 text-right">
                    <p className="inline-flex items-center justify-end gap-0.5 font-mono text-[12.5px] font-extrabold text-emerald-700 tabular-nums">
                      <ArrowUpRight className="h-3.5 w-3.5" />
                      {formatIDR(item.profit)}
                    </p>
                    <p className="mt-0.5 text-[10px] font-semibold text-emerald-700 tabular-nums">
                      Margin {(item.margin_pct ?? 0).toFixed(1)}%
                    </p>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>

      {/* 2. Top Produk yang Merugi */}
      <div className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white shadow-2xs">
        <div className="flex items-center justify-between gap-2.5 border-b border-[#EEF2F7] px-3.5 py-3 sm:px-4">
          <div className="flex min-w-0 items-center gap-2.5">
            <span className="flex h-8.5 w-8.5 shrink-0 items-center justify-center rounded-xl bg-rose-50 text-rose-600">
              <TrendingDown className="h-4 w-4" />
            </span>
            <div className="min-w-0">
              <h2 className="truncate text-[13.5px] font-bold text-[#0F172A] sm:text-[14.5px]">
                Top Produk yang Merugi
              </h2>
              <p className="truncate text-[11px] text-[#64748B]">
                Produk dengan laba bersih negatif yang perlu dievaluasi
              </p>
            </div>
          </div>
          <Link
            href="/insight/profitos/performance"
            className="shrink-0 rounded-lg bg-rose-50 px-2.5 py-1 text-[11px] font-semibold text-rose-700 hover:bg-rose-100"
          >
            Audit
          </Link>
        </div>

        <div className="p-3 sm:p-3.5">
          {showLoading ? (
            <div className="space-y-2">
              <div className="flex items-center gap-1.5 px-1 pb-1 text-[11.5px] font-medium text-[#64748B]">
                <Loader2 className={cn("h-3.5 w-3.5 text-rose-600", !isQueued && "animate-spin")} />
                <span>{isQueued ? "Menunggu transaksi berkontribusi…" : "Memuat top produk merugi…"}</span>
              </div>
              {Array.from({ length: 4 }).map((_, idx) => (
                <div
                  key={idx}
                  className="flex items-center justify-between gap-2.5 rounded-xl border border-[#EEF2F7] bg-[#FAFCFF] px-3 py-2.5"
                >
                  <div className="flex min-w-0 flex-1 items-center gap-2.5">
                    <div className="provio-skeleton h-6 w-6 shrink-0 rounded-lg" />
                    <div className="min-w-0 flex-1 space-y-1.5">
                      <div className="provio-skeleton h-3.5 w-3/4 rounded" />
                      <div className="provio-skeleton h-2.5 w-1/2 rounded" />
                    </div>
                  </div>
                  <div className="shrink-0 space-y-1 text-right">
                    <div className="provio-skeleton ml-auto h-3.5 w-20 rounded" />
                    <div className="provio-skeleton ml-auto h-2.5 w-14 rounded" />
                  </div>
                </div>
              ))}
            </div>
          ) : topLoss.length === 0 ? (
            <div className="flex h-36 flex-col items-center justify-center rounded-xl border border-emerald-200/80 bg-emerald-50/70 px-4 text-center">
              <p className="text-[13px] font-bold text-emerald-700">
                Tidak ada produk merugi pada periode ini
              </p>
              <p className="mt-0.5 text-[11px] text-[#64748B]">
                Seluruh produk menghasilkan margin positif.
              </p>
            </div>
          ) : (
            <div className="space-y-2">
              {topLoss.map((item, idx) => {
                const totalAds = (item.ads ?? 0) + (item.ads_tax ?? 0);
                return (
                  <div
                    key={item.key || `${item.sku}-${idx}`}
                    className="flex items-center justify-between gap-2.5 rounded-xl border border-[#EEF2F7] bg-[#FAFCFF] px-3 py-2.5 transition hover:border-rose-200"
                  >
                    <div className="flex min-w-0 items-center gap-2.5">
                      <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-lg bg-rose-50 text-[11px] font-extrabold text-rose-700 tabular-nums">
                        {idx + 1}
                      </span>
                      <div className="min-w-0">
                        <p className="truncate text-[12.5px] font-bold text-[#0F172A]">
                          {item.product_name || item.sku || "Produk"}
                        </p>
                        <p className="mt-0.5 truncate text-[10.5px] text-[#64748B]">
                          {formatNumber(item.orders)} pesanan · {formatNumber(item.units)} unit
                          {totalAds > 0 ? ` · Iklan ${formatIDRCompact(totalAds)}` : ""}
                        </p>
                      </div>
                    </div>

                    <div className="shrink-0 text-right">
                      <p className="inline-flex items-center justify-end gap-0.5 font-mono text-[12.5px] font-extrabold text-rose-700 tabular-nums">
                        <ArrowDownRight className="h-3.5 w-3.5" />
                        {formatIDR(item.profit)}
                      </p>
                      <p className="mt-0.5 text-[10px] font-semibold text-rose-700 tabular-nums">
                        Margin {(item.margin_pct ?? 0).toFixed(1)}%
                      </p>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>
    </section>
  );
}
