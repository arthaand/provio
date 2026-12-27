"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  ArrowDownRight,
  ArrowUpRight,
  ChevronRight,
  Layers,
  LayoutGrid,
  Loader2,
  Megaphone,
  ShoppingCart,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import type { SellerStoreEntity } from "@/lib/enterprise/seller-store-context";
import { cn, formatNumber } from "@/lib/utils/format";

type MetricWithTrend = {
  current: number;
  previous: number;
  growth_pct: number;
  trend: "UP" | "DOWN" | "FLAT";
  positive: boolean;
};

type StoreFinanceOverview = {
  revenue: MetricWithTrend;
  net_profit: MetricWithTrend;
  net_margin_pct: MetricWithTrend;
  health_score: number;
  summary_breakdown?: {
    total_orders: number;
    total_units: number;
    ad_spend: number;
    ad_tax?: number;
    cancelled_orders?: number;
  };
};

const AVATAR_PALETTES = [
  "from-blue-500 to-indigo-600",
  "from-emerald-500 to-teal-600",
  "from-violet-500 to-purple-600",
  "from-amber-500 to-orange-600",
  "from-rose-500 to-pink-600",
  "from-cyan-500 to-sky-600",
];

function StoreMetricCard({
  store,
  index,
  from,
  to,
  refreshTick,
  enabled,
  isQueued,
  onSettled,
  onFocusStore,
}: {
  store: SellerStoreEntity;
  index: number;
  from: string;
  to: string;
  refreshTick: number;
  enabled: boolean;
  isQueued: boolean;
  onSettled: (idx: number) => void;
  onFocusStore: (storeCode: string) => void;
}) {
  const consumedRefreshRef = useRef(refreshTick);
  const q = useQuery({
    queryKey: ["exec-dash-split-store", store.id, from, to, refreshTick],
    queryFn: () => {
      const manualRefresh = refreshTick > consumedRefreshRef.current;
      consumedRefreshRef.current = refreshTick;
      return api<StoreFinanceOverview>("/finance/financial-overview", {
        query: {
          from,
          to,
          store_id: store.id,
          lite: "1",
          ...(manualRefresh ? { refresh: "1" } : {}),
        },
      });
    },
    enabled,
    staleTime: 15_000,
    refetchInterval: 30_000,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
    placeholderData: (prev, prevQuery) =>
      prevQuery?.queryKey?.[1] === store.id &&
      prevQuery?.queryKey?.[2] === from &&
      prevQuery?.queryKey?.[3] === to &&
      prevQuery?.queryKey?.[4] === refreshTick
        ? prev
        : undefined,
  });

  useEffect(() => {
    if (enabled && !isQueued && !q.isPending) {
      onSettled(index);
    }
  }, [enabled, isQueued, q.isPending, index, onSettled]);

  const d = q.data;
  const showSkeleton = isQueued || q.isPending || !d;
  const sb = d?.summary_breakdown;
  const adSpend = sb?.ad_spend ?? 0;
  const adTax = sb?.ad_tax ?? (adSpend > 0 ? Math.round(adSpend - adSpend / 1.11) : 0);
  const score = Math.max(0, Math.min(100, Math.round(d?.health_score ?? 0)));
  const scoreCls =
    score >= 75
      ? "bg-emerald-50 text-emerald-700 border-emerald-200/80"
      : score >= 50
        ? "bg-amber-50 text-amber-700 border-amber-200/80"
        : "bg-rose-50 text-rose-700 border-rose-200/80";

  const initials =
    store.storeName
      .split(/\s+/)
      .filter(Boolean)
      .slice(0, 2)
      .map((w) => w[0]?.toUpperCase())
      .join("") || store.storeCode.slice(0, 2).toUpperCase();
  const palette = AVATAR_PALETTES[index % AVATAR_PALETTES.length];
  const channels = Array.from(
    new Set(store.marketplaces.map((m) => m.channel).filter(Boolean)),
  ).slice(0, 3);

  return (
    <article className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white shadow-2xs transition hover:border-blue-300/80 hover:shadow-sm">
      {/* Store Card Header */}
      <div className="flex items-center justify-between gap-2.5 border-b border-[#EEF2F7] bg-gradient-to-r from-[#FAFCFF] to-white px-3.5 py-3 sm:px-4">
        <div className="flex min-w-0 items-center gap-2.5">
          <div
            className={cn(
              "flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-gradient-to-br text-[12px] font-extrabold text-white shadow-xs",
              palette,
            )}
          >
            {initials}
          </div>
          <div className="min-w-0">
            <div className="flex items-center gap-1.5">
              <h3 className="truncate text-[13.5px] font-bold text-[#0F172A] sm:text-[14.5px]">
                {store.storeName}
              </h3>
              {d && (
                <span
                  className={cn(
                    "shrink-0 rounded-full border px-1.5 py-0.5 text-[10px] font-extrabold tabular-nums",
                    scoreCls,
                  )}
                >
                  {score}/100
                </span>
              )}
            </div>
            <div className="mt-0.5 flex flex-wrap items-center gap-1">
              <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[#475569]">
                {store.storeCode}
              </span>
              {channels.map((ch) => (
                <span
                  key={ch}
                  className="rounded bg-blue-50 px-1.5 py-0.5 text-[9.5px] font-bold text-[#1D4ED8]"
                >
                  {ch}
                </span>
              ))}
            </div>
          </div>
        </div>

        <button
          type="button"
          onClick={() => onFocusStore(store.storeCode)}
          className="inline-flex shrink-0 items-center gap-0.5 rounded-xl border border-[#E6ECF5] bg-white px-2.5 py-1.5 text-[11px] font-semibold text-[#007AFF] shadow-2xs transition hover:border-blue-300 hover:bg-[#EBF4FF]"
        >
          <span>Detail</span>
          <ChevronRight className="h-3.5 w-3.5" />
        </button>
      </div>

      {/* Store 2x2 KPI Grid */}
      <div className="grid grid-cols-2 gap-2 p-3 sm:gap-2.5 sm:p-3.5">
        <div className="rounded-xl border border-[#EEF2F7] bg-[#F8FAFC]/80 p-2.5">
          <div className="flex items-center justify-between gap-1">
            <span className="truncate text-[10.5px] font-medium text-[#64748B]">Omzet Bersih</span>
            {d?.revenue && (
              <span
                className={cn(
                  "inline-flex items-center rounded-full px-1.5 py-0.5 text-[9.5px] font-bold tabular-nums",
                  d.revenue.trend === "FLAT"
                    ? "bg-slate-100 text-slate-600"
                    : d.revenue.positive
                      ? "bg-emerald-50 text-emerald-700"
                      : "bg-rose-50 text-rose-700",
                )}
              >
                {d.revenue.trend === "UP" && <ArrowUpRight className="h-2.5 w-2.5" />}
                {d.revenue.trend === "DOWN" && <ArrowDownRight className="h-2.5 w-2.5" />}
                {d.revenue.growth_pct > 0 ? "+" : ""}
                {d.revenue.growth_pct}%
              </span>
            )}
          </div>
          <p className="mt-1 truncate text-[14px] font-bold text-[#0F172A] tabular-nums sm:text-[16px]">
            {showSkeleton ? (
              <span className="provio-skeleton inline-block h-4.5 w-24 rounded-md align-middle" />
            ) : (
              formatIDR(d.revenue.current)
            )}
          </p>
          <p className="mt-0.5 truncate text-[10px] text-[#64748B]">
            {showSkeleton ? (
              <span className="provio-skeleton inline-block h-2.5 w-16 rounded" />
            ) : (
              `Prev: ${formatIDRCompact(d?.revenue.previous ?? 0)}`
            )}
          </p>
        </div>

        <div className="provio-profit-hero rounded-xl border border-indigo-400/30 bg-gradient-to-br from-[#0751C9] via-[#1743D0] to-[#8B35EC] p-2.5 text-white shadow-xs">
          <div className="flex items-center justify-between gap-1">
            <span className="truncate text-[10.5px] font-semibold text-white/90">Laba Bersih</span>
            {d?.net_profit && !showSkeleton && (
              <span
                className={cn(
                  "inline-flex items-center rounded-full border px-1.5 py-0.5 text-[9.5px] font-bold tabular-nums",
                  d.net_profit.trend === "FLAT"
                    ? "border-white/25 bg-white/15 text-white"
                    : d.net_profit.positive
                      ? "border-emerald-300/40 bg-emerald-400/20 text-emerald-100"
                      : "border-rose-300/40 bg-rose-400/25 text-rose-100",
                )}
              >
                {d.net_profit.growth_pct > 0 ? "+" : ""}
                {d.net_profit.growth_pct}%
              </span>
            )}
          </div>
          <p className="mt-1 truncate text-[14px] font-extrabold text-white tabular-nums sm:text-[16px]">
            {showSkeleton ? (
              <span className="provio-skeleton-hero inline-block h-4.5 w-24 rounded-md align-middle" />
            ) : (
              formatIDR(d.net_profit.current)
            )}
          </p>
          <p className="mt-0.5 truncate text-[10px] text-white/80">
            {showSkeleton ? (
              <span className="provio-skeleton-hero inline-block h-2.5 w-20 rounded" />
            ) : (
              <>
                Margin <strong className="text-white">{d?.net_margin_pct.current ?? 0}%</strong>
              </>
            )}
          </p>
        </div>

        <div className="rounded-xl border border-[#EEF2F7] bg-[#F8FAFC]/80 p-2.5">
          <div className="flex items-center justify-between gap-1">
            <span className="truncate text-[10.5px] font-medium text-[#64748B]">Pesanan</span>
            <ShoppingCart className="h-3.5 w-3.5 shrink-0 text-[#007AFF]" />
          </div>
          <p className="mt-1 truncate text-[14px] font-bold text-[#0F172A] tabular-nums sm:text-[16px]">
            {showSkeleton ? (
              <span className="provio-skeleton inline-block h-4.5 w-20 rounded-md align-middle" />
            ) : (
              `${formatNumber(sb?.total_orders ?? 0)} pesanan`
            )}
          </p>
          <p className="mt-0.5 truncate text-[10px] text-[#64748B]">
            {showSkeleton ? (
              <span className="provio-skeleton inline-block h-2.5 w-16 rounded" />
            ) : (
              <>
                {formatNumber(sb?.total_units ?? 0)} unit terjual
                {(sb?.cancelled_orders ?? 0) > 0 && (
                  <>
                    {" · "}
                    <span className="font-semibold text-rose-700">
                      {formatNumber(sb?.cancelled_orders ?? 0)} batal
                    </span>
                  </>
                )}
              </>
            )}
          </p>
        </div>

        <div className="rounded-xl border border-[#EEF2F7] bg-[#F8FAFC]/80 p-2.5">
          <div className="flex items-center justify-between gap-1">
            <span className="truncate text-[10.5px] font-medium text-[#64748B]">Biaya Iklan</span>
            <Megaphone className="h-3.5 w-3.5 shrink-0 text-fuchsia-600" />
          </div>
          <p className="mt-1 truncate text-[14px] font-bold text-[#0F172A] tabular-nums sm:text-[16px]">
            {showSkeleton ? (
              <span className="provio-skeleton inline-block h-4.5 w-20 rounded-md align-middle" />
            ) : (
              formatIDR(adSpend)
            )}
          </p>
          <p className="mt-0.5 truncate text-[10px] text-[#64748B]">
            {showSkeleton ? (
              <span className="provio-skeleton inline-block h-2.5 w-16 rounded" />
            ) : d && d.revenue.current > 0 ? (
              `${((adSpend / d.revenue.current) * 100).toFixed(1)}% dari omzet`
            ) : (
              "Shopee Ads"
            )}
          </p>
          {!showSkeleton && adSpend > 0 && (
            <p className="mt-0.5 truncate text-[9.5px] font-medium text-fuchsia-700">
              Termasuk PPN 11% ({formatIDRCompact(adTax)})
            </p>
          )}
        </div>
      </div>
    </article>
  );
}

export function MultiStoreDashboardGrid({
  stores,
  from,
  to,
  refreshTick,
  scopeKey,
  onAllLoaded,
  onFocusStore,
  onSwitchCombined,
}: {
  stores: SellerStoreEntity[];
  from: string;
  to: string;
  refreshTick: number;
  scopeKey?: string;
  onAllLoaded?: (scopeKey: string) => void;
  onFocusStore: (storeCode: string) => void;
  onSwitchCombined: () => void;
}) {
  const effectiveKey = scopeKey || `${from}:${to}:${refreshTick}:${stores.map((s) => s.id).join(",")}`;
  const [settledState, setSettledState] = useState<{ key: string; ids: Record<number, true> }>({
    key: effectiveKey,
    ids: {},
  });
  const settledMap = settledState.key === effectiveKey ? settledState.ids : {};
  const settledCount = Object.keys(settledMap).length;

  useEffect(() => {
    if ((stores.length === 0 || settledCount >= stores.length) && scopeKey) {
      onAllLoaded?.(scopeKey);
    }
  }, [stores.length, settledCount, scopeKey, onAllLoaded]);

  const handleSettled = useCallback(
    (idx: number) => {
      setSettledState((prev) => {
        const base = prev.key === effectiveKey ? prev.ids : {};
        if (base[idx]) return prev.key === effectiveKey ? prev : { key: effectiveKey, ids: base };
        return { key: effectiveKey, ids: { ...base, [idx]: true } };
      });
    },
    [effectiveKey],
  );

  return (
    <section className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-violet-200/80 bg-gradient-to-r from-violet-50/90 via-indigo-50/60 to-white px-3.5 py-2.5 sm:px-4">
        <div className="flex min-w-0 items-center gap-2">
          <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-violet-600 text-white shadow-xs">
            <LayoutGrid className="h-4 w-4" />
          </span>
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <p className="truncate text-[13px] font-bold text-[#0F172A]">
                Perbandingan Per Store ({stores.length} Toko)
              </p>
              {settledCount < stores.length && (
                <span className="inline-flex items-center gap-1 rounded-full bg-violet-100 px-2 py-0.5 text-[10px] font-semibold text-violet-700">
                  <Loader2 className="h-2.5 w-2.5 animate-spin" />
                  <span>Memuat {Math.min(settledCount + 1, stores.length)}/{stores.length}</span>
                </span>
              )}
            </div>
            <p className="truncate text-[11px] text-[#64748B]">
              Performa real-time masing-masing toko dalam satu halaman
            </p>
          </div>
        </div>
        <button
          type="button"
          onClick={onSwitchCombined}
          className="inline-flex shrink-0 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3 py-1.5 text-[11.5px] font-semibold text-[#334155] shadow-2xs transition hover:border-blue-300 hover:text-[#007AFF]"
        >
          <Layers className="h-3.5 w-3.5 text-[#007AFF]" />
          <span>Mode Gabungan</span>
        </button>
      </div>

      <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
        {stores.map((st, idx) => (
          <StoreMetricCard
            key={st.id}
            store={st}
            index={idx}
            from={from}
            to={to}
            refreshTick={refreshTick}
            enabled={true}
            isQueued={false}
            onSettled={handleSettled}
            onFocusStore={onFocusStore}
          />
        ))}
      </div>
    </section>
  );
}
