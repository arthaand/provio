"use client";

import { useQuery } from "@tanstack/react-query";
import {
  ArrowDownRight,
  ArrowUpRight,
  Calculator,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ChevronUp,
  History,
  Loader2,
  Search,
  ShoppingCart,
  Trash2,
  TrendingDown,
  X,
} from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { createPortal } from "react-dom";
import {
  clearProfitDropLog,
  PROFIT_DROP_LOG_EVENT,
  type ProfitDropLogEntry,
  readProfitDropLog,
} from "@/features/finance/profit-sound";
import { api } from "@/lib/api/client";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn, formatNumber } from "@/lib/utils/format";

type ProfitSettlementRow = {
  order_id: string;
  external_order_sn: string;
  order_date: string;
  channel: string;
  store_name: string;
  shop_name?: string;
  product_names?: string[];
  total_qty?: number;
  verification_status: string;
  net_sales: number;
  expected_net_payout: number;
  cogs: number;
  missing_hpp?: boolean;
  marketplace_fees: number;
  allocated_ad_spend: number;
  ad_product_spend: number;
  ad_product_orders: number;
  per_order_costs: number;
  allocated_operating_costs: number;
  profit_contribution: number;
};

type ProfitSettlementPage = {
  items: ProfitSettlementRow[];
  total: number;
  total_qty?: number;
  ad_spend: number;
  ads_without_orders: number;
};

type UnallocatedAdItem = {
  nama_iklan: string;
  sisa_biaya: number;
  category?: "AUTO_OR_SHOP" | "NO_ORDERS" | string;
  ad_type?: string;
  broad_gmv?: number;
  broad_orders?: number;
};

type CancelledOrderItem = {
  id: string;
  externalOrderSn: string;
  sellerStoreName: string;
  channel: string;
  canonicalStatus: string;
  sku: string;
  productName: string;
  quantity: number;
  buyerPaidAmount: number;
  orderDate: string;
  rawPayload?: Record<string, unknown>;
};

function orderDateKeyWIB(raw: string): string {
  if (!raw) return "";
  if (/^\d{4}-\d{2}-\d{2}$/.test(raw)) return raw;
  const parsed = new Date(raw);
  if (!Number.isNaN(parsed.getTime())) {
    return new Intl.DateTimeFormat("en-CA", {
      timeZone: "Asia/Jakarta",
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
    }).format(parsed);
  }
  const prefix = raw.slice(0, 10);
  return /^\d{4}-\d{2}-\d{2}$/.test(prefix) ? prefix : "";
}

function isPaidOrCod(rawPayload?: Record<string, unknown>): boolean {
  if (!rawPayload || typeof rawPayload !== "object") return false;
  const cod = (rawPayload as { cod?: unknown }).cod;
  if (cod === true || cod === "true") return true;
  const payTime = Number((rawPayload as { pay_time?: unknown }).pay_time || 0);
  return Number.isFinite(payTime) && payTime > 0;
}

function cancelReasonText(rawPayload?: Record<string, unknown>): string {
  if (!rawPayload || typeof rawPayload !== "object") return "";
  const reason = String((rawPayload as { cancel_reason?: unknown }).cancel_reason ?? "").trim();
  const by = String((rawPayload as { cancel_by?: unknown }).cancel_by ?? "").trim();
  if (by && reason) return `${by}: ${reason}`;
  return reason || by;
}

function returnOnHPP(profit: number, cogs: number): string {
  if (!(cogs > 0)) return "—";
  const pct = (profit / cogs) * 100;
  return `${pct >= 0 ? "+" : ""}${pct.toFixed(1)}%`;
}

function formatTimeWIB(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return new Intl.DateTimeFormat("id-ID", {
    timeZone: "Asia/Jakarta",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  }).format(d);
}

export function LiveProfitTransactions({
  from,
  to,
  refreshTick,
  enabled,
  totalIncome,
  isQueued = false,
  scopeKey,
  onStageLoaded,
  summaryBreakdown,
  netProfit,
  tabRequest,
}: {
  from: string;
  to: string;
  refreshTick: number;
  enabled: boolean;
  totalIncome?: number;
  isQueued?: boolean;
  scopeKey?: string;
  onStageLoaded?: (scopeKey: string) => void;
  summaryBreakdown?: {
    total_units?: number;
    cancelled_orders?: number;
    cancelled_paid_orders?: number;
    refund_and_return_total?: number;
    ad_spend?: number;
    asset_depreciation_amt?: number;
    asset_maintenance_amt?: number;
    loan_interest_penalty_amt?: number;
  };
  netProfit?: number;
  tabRequest?: { tab: "transactions" | "drops"; seq: number } | null;
}) {
  const { selectedStoreScope, visibleStores } = useSellerStores();
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const [detailRow, setDetailRow] = useState<ProfitSettlementRow | null>(null);
  const [expandedProducts, setExpandedProducts] = useState<Record<string, boolean>>({});
  const [activeTab, setActiveTab] = useState<"transactions" | "drops">("transactions");
  const [dropSection, setDropSection] = useState<"loss" | "unallocated_ads" | "cancelled">("loss");
  const [dropLogs, setDropLogs] = useState<ProfitDropLogEntry[]>([]);

  useEffect(() => {
    if (tabRequest) {
      setActiveTab(tabRequest.tab);
    }
  }, [tabRequest]);

  useEffect(() => {
    const refreshLogs = () => setDropLogs(readProfitDropLog());
    refreshLogs();
    window.addEventListener(PROFIT_DROP_LOG_EVENT, refreshLogs);
    window.addEventListener("storage", refreshLogs);
    return () => {
      window.removeEventListener(PROFIT_DROP_LOG_EVENT, refreshLogs);
      window.removeEventListener("storage", refreshLogs);
    };
  }, []);

  const toggleProducts = (orderId: string) => {
    setExpandedProducts((prev) => ({
      ...prev,
      [orderId]: !prev[orderId],
    }));
  };

  useEffect(() => {
    setPage(1);
    setExpandedProducts({});
  }, [search, from, to, selectedStoreScope, pageSize]);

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

  const txQuery = useQuery({
    queryKey: [
      "exec-dash-profit-transactions",
      selectedStoreScope,
      from,
      to,
      refreshTick,
    ],
    queryFn: () =>
      api<ProfitSettlementPage>("/finance/settlements", {
        query: {
          from,
          to,
          status: "ALL",
          include_profit: true,
          limit: 100,
          ...(storeParam ? { store_id: storeParam } : {}),
        },
      }),
    enabled: enabled && selectedStoreScope !== "NONE",
    staleTime: 20_000,
    refetchInterval: 45_000,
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
    if (!isQueued && enabled && !txQuery.isPending && scopeKey) {
      onStageLoaded?.(scopeKey);
    }
  }, [isQueued, enabled, txQuery.isPending, scopeKey, onStageLoaded]);

  const showLoading = isQueued || txQuery.isPending;

  const rows = txQuery.data?.items ?? [];
  const filteredRows = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return rows;
    return rows.filter((row) => {
      return (
        (row.external_order_sn || "").toLowerCase().includes(q) ||
        (row.store_name || "").toLowerCase().includes(q) ||
        (row.channel || "").toLowerCase().includes(q) ||
        (row.product_names ?? []).some((p) => p.toLowerCase().includes(q))
      );
    });
  }, [rows, search]);

  const totalFiltered = filteredRows.length;
  const totalPages = Math.max(1, Math.ceil(totalFiltered / pageSize));
  const safePage = Math.min(page, totalPages);
  const startIdx = (safePage - 1) * pageSize;
  const paginatedRows = useMemo(
    () => filteredRows.slice(startIdx, startIdx + pageSize),
    [filteredRows, startIdx, pageSize],
  );
  const rangeStart = totalFiltered === 0 ? 0 : startIdx + 1;
  const rangeEnd = Math.min(startIdx + pageSize, totalFiltered);

  const computedTotalIncome = useMemo(() => {
    if (typeof totalIncome === "number") return totalIncome;
    return rows.reduce(
      (sum, r) => sum + ((r.net_sales ?? 0) - (r.marketplace_fees ?? 0)),
      0,
    );
  }, [totalIncome, rows]);

  const computedTotalQty = useMemo(() => {
    if (search.trim()) {
      return filteredRows.reduce((sum, r) => sum + (r.total_qty ?? 0), 0);
    }
    if (typeof txQuery.data?.total_qty === "number" && txQuery.data.total_qty > 0) {
      return txQuery.data.total_qty;
    }
    const rowSum = rows.reduce((sum, r) => sum + (r.total_qty ?? 0), 0);
    if (rowSum > 0) return rowSum;
    return summaryBreakdown?.total_units ?? 0;
  }, [search, filteredRows, txQuery.data?.total_qty, rows, summaryBreakdown?.total_units]);

  const scopedDropLogs = useMemo(
    () =>
      dropLogs.filter(
        (entry) =>
          entry.date >= from &&
          entry.date <= to &&
          (selectedStoreScope === "ALL" || entry.storeScope === selectedStoreScope),
      ),
    [dropLogs, from, to, selectedStoreScope],
  );

  const lossRows = useMemo(
    () =>
      rows
        .filter((r) => r.profit_contribution < 0)
        .sort((a, b) => a.profit_contribution - b.profit_contribution),
    [rows],
  );

  const filteredLossRows = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return lossRows;
    return lossRows.filter(
      (row) =>
        (row.external_order_sn || "").toLowerCase().includes(q) ||
        (row.store_name || "").toLowerCase().includes(q) ||
        (row.channel || "").toLowerCase().includes(q) ||
        (row.product_names ?? []).some((p) => p.toLowerCase().includes(q)),
    );
  }, [lossRows, search]);

  const totalLoss = useMemo(
    () => lossRows.reduce((sum, r) => sum + r.profit_contribution, 0),
    [lossRows],
  );

  const reconciliation = useMemo(() => {
    const loadedTxProfit = Math.round(
      rows.reduce((sum, r) => sum + (r.profit_contribution ?? 0), 0),
    );
    const totalTxCount = txQuery.data?.total ?? rows.length;
    const isPartialLoaded = totalTxCount > rows.length;
    const adsWithoutOrders = Math.round(txQuery.data?.ads_without_orders ?? 0);
    const explicitNonTx = Math.round(
      (summaryBreakdown?.asset_depreciation_amt ?? 0) +
        (summaryBreakdown?.asset_maintenance_amt ?? 0) +
        (summaryBreakdown?.loan_interest_penalty_amt ?? 0),
    );

    if (typeof netProfit !== "number") {
      return {
        ready: false as const,
        loadedTxProfit,
        txProfitDisplay: loadedTxProfit,
        totalTxCount,
        isPartialLoaded,
        adsWithoutOrders,
        nonTxAdjustment: explicitNonTx,
        netProfit: Math.round(loadedTxProfit - adsWithoutOrders - explicitNonTx),
      };
    }

    if (!isPartialLoaded) {
      const nonTxAdjustment = Math.round(loadedTxProfit - adsWithoutOrders - netProfit);
      return {
        ready: true as const,
        loadedTxProfit,
        txProfitDisplay: loadedTxProfit,
        totalTxCount,
        isPartialLoaded: false,
        adsWithoutOrders,
        nonTxAdjustment,
        netProfit,
      };
    }

    const nonTxAdjustment = explicitNonTx;
    return {
      ready: true as const,
      loadedTxProfit,
      txProfitDisplay: Math.round(netProfit + adsWithoutOrders + nonTxAdjustment),
      totalTxCount,
      isPartialLoaded: true,
      adsWithoutOrders,
      nonTxAdjustment,
      netProfit,
    };
  }, [rows, txQuery.data?.total, txQuery.data?.ads_without_orders, summaryBreakdown, netProfit]);

  const unallocatedAdsQuery = useQuery({
    queryKey: ["exec-dash-unallocated-ads", selectedStoreScope, storeParam, from, to],
    queryFn: () =>
      api<{ unallocated_ads?: UnallocatedAdItem[] }>("/finance/profit-overview", {
        query: {
          from,
          to,
          ...(storeParam ? { store_id: storeParam } : {}),
        },
      }),
    enabled:
      enabled &&
      selectedStoreScope !== "NONE" &&
      activeTab === "drops" &&
      dropSection === "unallocated_ads",
    staleTime: 15_000,
  });

  const cancelledOrdersQuery = useQuery({
    queryKey: ["exec-dash-cancelled-orders", selectedStoreScope, storeParam],
    queryFn: () =>
      api<{ items?: CancelledOrderItem[] }>("/orders", {
        query: storeParam && storeParam !== "ALL" ? { store_id: storeParam } : undefined,
      }),
    enabled:
      enabled &&
      selectedStoreScope !== "NONE" &&
      activeTab === "drops" &&
      dropSection === "cancelled",
    staleTime: 15_000,
  });

  const filteredUnallocatedAds = useMemo(() => {
    const list = unallocatedAdsQuery.data?.unallocated_ads ?? [];
    const q = search.trim().toLowerCase();
    if (!q) return list;
    return list.filter((ad) => (ad.nama_iklan || "").toLowerCase().includes(q));
  }, [unallocatedAdsQuery.data, search]);

  const autoOrShopAds = useMemo(
    () => filteredUnallocatedAds.filter((ad) => ad.category === "AUTO_OR_SHOP"),
    [filteredUnallocatedAds],
  );
  const noOrderProductAds = useMemo(
    () => filteredUnallocatedAds.filter((ad) => ad.category !== "AUTO_OR_SHOP"),
    [filteredUnallocatedAds],
  );

  const filteredCancelledOrders = useMemo(() => {
    const q = search.trim().toLowerCase();
    return (cancelledOrdersQuery.data?.items ?? [])
      .filter((o) => {
        if (o.canonicalStatus !== "CANCELLED" && o.canonicalStatus !== "TO_RETURN") return false;
        const d = orderDateKeyWIB(o.orderDate);
        return (!from || d >= from) && (!to || d <= to);
      })
      .filter((o) => {
        if (!q) return true;
        return (
          (o.externalOrderSn || "").toLowerCase().includes(q) ||
          (o.productName || "").toLowerCase().includes(q) ||
          (o.sku || "").toLowerCase().includes(q) ||
          (o.sellerStoreName || "").toLowerCase().includes(q)
        );
      });
  }, [cancelledOrdersQuery.data, from, to, search]);

  const dropBadgeCount = scopedDropLogs.length + lossRows.length;

  return (
    <section className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white shadow-2xs">
      {/* Header */}
      <div className="flex flex-col gap-3 border-b border-[#EEF2F7] px-3.5 py-3.5 sm:px-5 lg:flex-row lg:items-center lg:justify-between">
        <div className="flex min-w-0 items-start gap-2.5 sm:items-center sm:gap-3">
          <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[#F1EAFE] text-[#6D28D9] sm:h-10 sm:w-10">
            <ShoppingCart className="h-4.5 w-4.5 sm:h-5 sm:w-5" />
          </span>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-1.5">
              <h2 className="truncate text-[13.5px] font-bold text-[#0F172A] sm:text-[15px]">
                Transaksi penjualan yang berkontribusi
              </h2>
              <span className="inline-flex items-center gap-1 rounded-full border border-emerald-200/80 bg-emerald-50 px-2 py-0.5 text-[10px] font-bold text-emerald-700">
                <span className="relative flex h-1.5 w-1.5">
                  <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75" />
                  <span className="relative inline-flex h-1.5 w-1.5 rounded-full bg-emerald-500" />
                </span>
                LIVE
              </span>
            </div>
            {(txQuery.data?.ads_without_orders ?? 0) > 0 && (
              <p
                title={`${formatIDR(txQuery.data!.ads_without_orders)} dari ${formatIDR(txQuery.data!.ad_spend)} biaya iklan berasal dari Iklan Produk Otomatis/Toko atau produk tanpa pesanan terbayar di hari yang sama.`}
                className="mt-0.5 truncate text-[11px] font-medium text-[#B45309]"
              >
                Iklan otomatis / tanpa pesanan: <span className="font-semibold tabular-nums">{formatIDR(txQuery.data!.ads_without_orders)}</span> / {formatIDR(txQuery.data!.ad_spend)}
              </p>
            )}
          </div>
        </div>

        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <label className="flex h-9 w-full items-center gap-2 rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] px-3 sm:w-64">
            <Search className="h-3.5 w-3.5 shrink-0 text-[#8893A9]" />
            <input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Cari no. pesanan atau produk…"
              className="min-w-0 flex-1 bg-transparent text-[12.5px] text-[#0F172A] outline-none placeholder:text-[#94A3B8]"
            />
          </label>
          <div className="flex flex-wrap items-center gap-2">
            <div className="inline-flex h-9 flex-1 items-center justify-between gap-2 rounded-xl border border-[#DCE7F7] bg-[#F4F8FF] px-3 text-[12px] font-bold text-[#172033] sm:flex-initial">
              <span className="text-[11px] font-semibold text-[#5F6C84]">Total qty</span>
              {showLoading ? (
                <span className="provio-skeleton inline-block h-4 w-14 rounded-md" />
              ) : (
                <span className="font-mono text-[#1D4ED8] tabular-nums">
                  {formatNumber(computedTotalQty)} unit
                </span>
              )}
            </div>
            <div className="inline-flex h-9 flex-1 items-center justify-between gap-2 rounded-xl border border-[#EFEDFA] bg-[#FAF9FE] px-3 text-[12px] font-bold text-[#172033] sm:flex-initial">
              <span className="text-[11px] font-semibold text-[#5F6C84]">Total penghasilan</span>
              {showLoading ? (
                <span className="provio-skeleton inline-block h-4 w-24 rounded-md" />
              ) : (
                <span className="font-mono tabular-nums">{formatIDR(computedTotalIncome)}</span>
              )}
            </div>
          </div>
        </div>
      </div>

      {/* Tab Switcher */}
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[#EEF2F7] bg-[#FAF9FE]/70 px-3.5 py-2 sm:px-5">
        <div className="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            onClick={() => setActiveTab("transactions")}
            className={cn(
              "inline-flex cursor-pointer items-center gap-1.5 rounded-xl border px-3 py-1.5 text-[12px] font-semibold transition",
              activeTab === "transactions"
                ? "border-[#007AFF] bg-[#007AFF] text-white shadow-2xs"
                : "border-[#E2E8F0] bg-white text-[#475569] hover:bg-slate-50",
            )}
          >
            <ShoppingCart className="h-3.5 w-3.5" />
            <span>Transaksi Berkontribusi</span>
            <span
              className={cn(
                "rounded-full px-1.5 py-0.2 text-[10.5px] font-bold tabular-nums",
                activeTab === "transactions"
                  ? "bg-white/20 text-white"
                  : "bg-slate-100 text-[#475569]",
              )}
            >
              {formatNumber(rows.length)}
            </span>
          </button>

          <button
            type="button"
            onClick={() => setActiveTab("drops")}
            className={cn(
              "inline-flex cursor-pointer items-center gap-1.5 rounded-xl border px-3 py-1.5 text-[12px] font-semibold transition",
              activeTab === "drops"
                ? "border-rose-600 bg-rose-600 text-white shadow-2xs"
                : "border-[#E2E8F0] bg-white text-[#475569] hover:bg-rose-50 hover:text-rose-700",
            )}
          >
            <TrendingDown className="h-3.5 w-3.5" />
            <span>Penyebab Profit Turun</span>
            {dropBadgeCount > 0 && (
              <span
                className={cn(
                  "rounded-full px-1.5 py-0.2 text-[10.5px] font-bold tabular-nums",
                  activeTab === "drops"
                    ? "bg-white/20 text-white"
                    : "bg-rose-100 text-rose-700",
                )}
              >
                {formatNumber(dropBadgeCount)}
              </span>
            )}
          </button>
        </div>

        {activeTab === "drops" && scopedDropLogs.length > 0 && (
          <button
            type="button"
            onClick={() =>
              clearProfitDropLog(
                from,
                to,
                selectedStoreScope === "ALL" ? undefined : selectedStoreScope,
              )
            }
            className="inline-flex cursor-pointer items-center gap-1 rounded-lg border border-[#E2E8F0] bg-white px-2.5 py-1 text-[11px] font-semibold text-[#64748B] transition hover:border-rose-200 hover:bg-rose-50 hover:text-rose-700"
          >
            <Trash2 className="h-3 w-3" />
            <span>Bersihkan riwayat</span>
          </button>
        )}
      </div>

      {/* Body */}
      {activeTab === "drops" ? (
        <div className="space-y-4 p-3.5 sm:p-5">
          {/* 1. Ringkasan Penekan Profit Periode Ini (Klik untuk lihat rincian) */}
          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-3">
            <button
              type="button"
              onClick={() => setDropSection("loss")}
              aria-pressed={dropSection === "loss"}
              className={cn(
                "group cursor-pointer rounded-xl border border-rose-200 bg-rose-50 p-3 text-left transition hover:shadow-xs active:scale-[0.99]",
                dropSection === "loss" && "ring-2 ring-rose-500/45 shadow-xs",
              )}
            >
              <div className="flex items-center justify-between gap-2">
                <p className="text-[11px] font-semibold text-rose-800">Transaksi Merugi</p>
                <span className="inline-flex items-center gap-0.5 text-[10px] font-bold text-rose-700">
                  {dropSection === "loss" ? "Aktif" : "Lihat"}
                  <ChevronRight className="h-3 w-3 transition group-hover:translate-x-0.5" />
                </span>
              </div>
              <p className="mt-1 font-mono text-[16px] font-extrabold text-rose-700 tabular-nums">
                {lossRows.length > 0 ? `−${formatIDR(Math.abs(totalLoss))}` : "Rp 0"}
              </p>
              <p className="mt-0.5 text-[11px] text-rose-700">
                {formatNumber(lossRows.length)} pesanan berkontribusi negatif
              </p>
            </button>

            <button
              type="button"
              onClick={() => setDropSection("unallocated_ads")}
              aria-pressed={dropSection === "unallocated_ads"}
              className={cn(
                "group cursor-pointer rounded-xl border border-amber-200 bg-amber-50 p-3 text-left transition hover:shadow-xs active:scale-[0.99]",
                dropSection === "unallocated_ads" && "ring-2 ring-amber-500/45 shadow-xs",
              )}
            >
              <div className="flex items-center justify-between gap-2">
                <p className="text-[11px] font-semibold text-amber-800">Iklan Otomatis &amp; Tanpa Pesanan</p>
                <span className="inline-flex items-center gap-0.5 text-[10px] font-bold text-amber-700">
                  {dropSection === "unallocated_ads" ? "Aktif" : "Lihat"}
                  <ChevronRight className="h-3 w-3 transition group-hover:translate-x-0.5" />
                </span>
              </div>
              <p className="mt-1 font-mono text-[16px] font-extrabold text-amber-700 tabular-nums">
                {formatIDR(txQuery.data?.ads_without_orders ?? 0)}
              </p>
              <p className="mt-0.5 text-[11px] text-amber-700">
                Dari total biaya iklan {formatIDR(txQuery.data?.ad_spend ?? summaryBreakdown?.ad_spend ?? 0)}
              </p>
            </button>

            <button
              type="button"
              onClick={() => setDropSection("cancelled")}
              aria-pressed={dropSection === "cancelled"}
              className={cn(
                "group cursor-pointer rounded-xl border border-slate-200 bg-slate-50 p-3 text-left transition hover:border-blue-300 hover:shadow-xs active:scale-[0.99]",
                dropSection === "cancelled" && "border-blue-300 ring-2 ring-blue-500/35 shadow-xs",
              )}
            >
              <div className="flex items-center justify-between gap-2">
                <p className="text-[11px] font-semibold text-[#334155]">Pesanan Batal &amp; Refund/Retur</p>
                <span className="inline-flex items-center gap-0.5 text-[10px] font-bold text-[#007AFF]">
                  {dropSection === "cancelled" ? "Aktif" : "Lihat"}
                  <ChevronRight className="h-3 w-3 transition group-hover:translate-x-0.5" />
                </span>
              </div>
              <p className="mt-1 font-mono text-[16px] font-extrabold text-[#0F172A] tabular-nums">
                {formatNumber(summaryBreakdown?.cancelled_orders ?? 0)} batal
              </p>
              <p className="mt-0.5 text-[11px] text-[#64748B]">
                {(summaryBreakdown?.cancelled_paid_orders ?? 0) > 0
                  ? `${formatNumber(summaryBreakdown?.cancelled_paid_orders ?? 0)} COD/bayar · `
                  : ""}
                Refund/retur {formatIDR(summaryBreakdown?.refund_and_return_total ?? 0)}
              </p>
            </button>
          </div>

          {/* 2. Rincian Panel Sesuai Kartu yang Diklik */}
          {dropSection === "loss" && (
            <div className="overflow-hidden rounded-xl border border-[#EEF2F7] bg-white">
              <div className="flex items-center justify-between gap-2 border-b border-[#EEF2F7] bg-[#FAF9FE] px-3.5 py-2.5">
                <h3 className="text-[12.5px] font-bold text-[#0F172A]">
                  Transaksi Berkontribusi Negatif (Merugi)
                </h3>
                <span className="text-[11px] font-semibold text-[#64748B] tabular-nums">
                  {formatNumber(filteredLossRows.length)} pesanan
                </span>
              </div>

              {showLoading ? (
                <div className="flex items-center justify-center gap-2 py-8 text-[12px] text-[#64748B]">
                  <Loader2 className="h-4 w-4 animate-spin text-rose-600" />
                  <span>Memuat transaksi merugi…</span>
                </div>
              ) : filteredLossRows.length === 0 ? (
                <div className="bg-emerald-50 px-4 py-6 text-center text-[12px] font-semibold text-emerald-700">
                  {search
                    ? "Tidak ada transaksi merugi yang cocok dengan pencarian."
                    : "Tidak ada transaksi merugi pada periode ini."}
                </div>
              ) : (
                <div className="divide-y divide-[#F0EFF7]">
                  {filteredLossRows.map((row) => {
                    const costs = [
                      { label: "Iklan", val: row.allocated_ad_spend },
                      { label: "Fee Marketplace", val: row.marketplace_fees },
                      { label: "HPP", val: row.cogs },
                      { label: "Biaya Ops", val: row.allocated_operating_costs },
                    ]
                      .filter((c) => c.val > 0)
                      .sort((a, b) => b.val - a.val)
                      .slice(0, 3);
                    return (
                      <button
                        key={row.order_id}
                        type="button"
                        onClick={() => setDetailRow(row)}
                        className="flex w-full cursor-pointer items-start justify-between gap-3 px-3.5 py-3 text-left transition hover:bg-[#FCFBFF]"
                      >
                        <div className="min-w-0 flex-1">
                          <div className="flex flex-wrap items-center gap-1.5">
                            <span className="text-[12.5px] font-bold text-[#0F172A]">
                              {row.external_order_sn || `Pesanan ${row.order_id.slice(0, 8)}`}
                            </span>
                            <span className="rounded-md bg-slate-100 px-1.5 py-0.2 text-[10px] font-semibold text-[#475569]">
                              {row.store_name} · {row.channel}
                            </span>
                            <span className="text-[10.5px] text-[#64748B]">{row.order_date}</span>
                          </div>
                          <p className="mt-0.5 truncate text-[12px] font-medium text-[#334155]">
                            {row.product_names?.[0] ?? "Nama produk belum tersedia"}
                            {(row.product_names?.length ?? 0) > 1 && (
                              <span className="ml-1.5 rounded bg-violet-50 px-1.5 py-0.2 text-[10px] font-semibold text-violet-700">
                                +{(row.product_names?.length ?? 1) - 1} produk lainnya
                              </span>
                            )}
                          </p>
                          {costs.length > 0 && (
                            <div className="mt-1 flex flex-wrap gap-1.5">
                              {costs.map((c) => (
                                <span
                                  key={`${row.order_id}-${c.label}`}
                                  className="rounded-md border border-rose-200 bg-rose-50 px-1.5 py-0.5 text-[10px] font-semibold text-rose-700 tabular-nums"
                                >
                                  {c.label} {formatIDR(c.val)}
                                </span>
                              ))}
                            </div>
                          )}
                        </div>

                        <div className="shrink-0 text-right">
                          <p className="font-mono text-[13px] font-extrabold text-rose-700 tabular-nums">
                            {formatIDR(row.profit_contribution)}
                          </p>
                          <p className="text-[10px] text-[#64748B]">Ketuk rincian</p>
                        </div>
                      </button>
                    );
                  })}
                </div>
              )}
            </div>
          )}

          {dropSection === "unallocated_ads" && (
            <div className="overflow-hidden rounded-xl border border-amber-200 bg-white">
              <div className="flex items-center justify-between gap-2 border-b border-amber-200 bg-amber-50 px-3.5 py-2.5">
                <div>
                  <h3 className="text-[12.5px] font-bold text-amber-800">
                    Rincian Iklan Otomatis &amp; Iklan Tanpa Pesanan
                  </h3>
                  <p className="text-[11px] text-amber-700">
                    Mencakup Iklan Produk Otomatis / Iklan Toko (multi-produk) dan iklan produk tunggal tanpa pesanan terbayar.
                  </p>
                </div>
                <span className="shrink-0 text-[11px] font-semibold text-amber-800 tabular-nums">
                  {formatNumber(filteredUnallocatedAds.length)} kampanye
                </span>
              </div>

              {unallocatedAdsQuery.isLoading ? (
                <div className="flex items-center justify-center gap-2 py-8 text-[12px] text-[#64748B]">
                  <Loader2 className="h-4 w-4 animate-spin text-amber-600" />
                  <span>Memuat rincian iklan…</span>
                </div>
              ) : filteredUnallocatedAds.length === 0 ? (
                <div className="bg-emerald-50 px-4 py-6 text-center text-[12px] font-semibold text-emerald-700">
                  {search
                    ? "Tidak ada kampanye iklan yang cocok dengan pencarian."
                    : "Semua biaya iklan pada periode ini terhubung dengan produk yang memiliki pesanan terbayar."}
                </div>
              ) : (
                <div className="divide-y divide-[#EEF2F7]">
                  {(
                    [
                      {
                        title: "Iklan Produk Otomatis & Iklan Toko (Multi-Produk)",
                        note: "Biaya iklan level toko / otomatis tidak dipecah per SKU satuan, namun penjualan dan biayanya sudah masuk ke perhitungan Laba Bersih.",
                        items: autoOrShopAds,
                        isAuto: true,
                      },
                      {
                        title: "Iklan Produk Tanpa Pesanan Terbayar",
                        note: "Iklan produk tunggal tanpa pesanan terbayar pada hari yang sama (pesanan UNPAID/batal tidak dihitung).",
                        items: noOrderProductAds,
                        isAuto: false,
                      },
                    ] as const
                  )
                    .filter((g) => g.items.length > 0)
                    .map((group) => (
                      <div key={group.title}>
                        <div className="border-b border-[#EEF2F7] bg-[#FAF9FE] px-3.5 py-2">
                          <div className="flex items-center justify-between gap-2">
                            <p className="text-[11.5px] font-bold text-[#0F172A]">{group.title}</p>
                            <span className="text-[10.5px] font-semibold text-[#64748B] tabular-nums">
                              {formatNumber(group.items.length)} item
                            </span>
                          </div>
                          <p className="mt-0.5 text-[10.5px] text-[#64748B]">{group.note}</p>
                        </div>
                        <div className="divide-y divide-[#F0EFF7]">
                          {group.items.map((ad, idx) => {
                            const spend = Math.round(ad.sisa_biaya ?? 0);
                            const beforeTax = Math.round(spend / 1.11);
                            const tax = Math.max(0, spend - beforeTax);
                            const gmv = Math.round(ad.broad_gmv ?? 0);
                            const orders = ad.broad_orders ?? 0;
                            const roas = beforeTax > 0 && gmv > 0 ? (gmv / beforeTax).toFixed(2) : "0.00";
                            return (
                              <div
                                key={`${ad.nama_iklan}-${idx}`}
                                className="flex items-start justify-between gap-3 px-3.5 py-3"
                              >
                                <div className="min-w-0 flex-1">
                                  <p className="truncate text-[12.5px] font-bold text-[#0F172A]">
                                    {ad.nama_iklan || "Kampanye Iklan"}
                                  </p>
                                  <p className="mt-0.5 text-[11px] text-[#64748B] tabular-nums">
                                    Iklan {formatIDR(beforeTax)} + PPN 11% {formatIDR(tax)}
                                  </p>
                                  {group.isAuto && (gmv > 0 || orders > 0) && (
                                    <span className="mt-1 inline-flex items-center rounded-md border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[10.5px] font-semibold text-emerald-700 tabular-nums">
                                      Penjualan Shopee Ads: {formatIDR(gmv)} · {formatNumber(orders)} pesanan · ROAS {roas}x
                                    </span>
                                  )}
                                  {!group.isAuto && (gmv > 0 || orders > 0) && (
                                    <span className="mt-1 inline-flex items-center rounded-md border border-amber-200 bg-amber-50 px-2 py-0.5 text-[10.5px] font-semibold text-amber-800 tabular-nums">
                                      Shopee Ads: {formatNumber(orders)} checkout ({formatIDR(gmv)}) belum bayar / batal
                                    </span>
                                  )}
                                </div>
                                <p className="shrink-0 font-mono text-[13px] font-extrabold text-amber-700 tabular-nums">
                                  −{formatIDR(spend)}
                                </p>
                              </div>
                            );
                          })}
                        </div>
                      </div>
                    ))}
                </div>
              )}
            </div>
          )}

          {dropSection === "cancelled" && (
            <div className="overflow-hidden rounded-xl border border-[#EEF2F7] bg-white">
              <div className="flex items-center justify-between gap-2 border-b border-[#EEF2F7] bg-[#FAF9FE] px-3.5 py-2.5">
                <div>
                  <h3 className="text-[12.5px] font-bold text-[#0F172A]">
                    Rincian Pesanan Batal &amp; Retur
                  </h3>
                  <p className="text-[11px] text-[#64748B]">
                    Daftar pesanan berstatus batal (CANCELLED) atau pengembalian (TO_RETURN) pada periode ini.
                  </p>
                </div>
                <span className="shrink-0 text-[11px] font-semibold text-[#64748B] tabular-nums">
                  {formatNumber(filteredCancelledOrders.length)} pesanan
                </span>
              </div>

              {cancelledOrdersQuery.isLoading ? (
                <div className="flex items-center justify-center gap-2 py-8 text-[12px] text-[#64748B]">
                  <Loader2 className="h-4 w-4 animate-spin text-[#007AFF]" />
                  <span>Memuat daftar pesanan batal &amp; retur…</span>
                </div>
              ) : filteredCancelledOrders.length === 0 ? (
                <div className="bg-emerald-50 px-4 py-6 text-center text-[12px] font-semibold text-emerald-700">
                  {search
                    ? "Tidak ada pesanan batal/retur yang cocok dengan pencarian."
                    : "Tidak ada pesanan batal atau pengembalian pada periode ini."}
                </div>
              ) : (
                <div className="divide-y divide-[#F0EFF7]">
                  {filteredCancelledOrders.map((o) => {
                    const reason = cancelReasonText(o.rawPayload);
                    const paidOrCod = isPaidOrCod(o.rawPayload);
                    return (
                      <div
                        key={o.id}
                        className="flex items-start justify-between gap-3 px-3.5 py-3"
                      >
                        <div className="min-w-0 flex-1">
                          <div className="flex flex-wrap items-center gap-1.5">
                            <span className="font-mono text-[12.5px] font-bold text-[#0F172A]">
                              {o.externalOrderSn}
                            </span>
                            <span
                              className={cn(
                                "rounded-md px-1.5 py-0.2 text-[10px] font-bold",
                                o.canonicalStatus === "CANCELLED"
                                  ? "bg-rose-50 text-rose-700"
                                  : "bg-amber-50 text-amber-700",
                              )}
                            >
                              {o.canonicalStatus}
                            </span>
                            {paidOrCod && (
                              <span className="rounded-md bg-amber-50 px-1.5 py-0.2 text-[10px] font-semibold text-amber-700">
                                COD/sempat bayar
                              </span>
                            )}
                            {o.sku && (
                              <span className="rounded bg-slate-100 px-1.5 py-0.2 font-mono text-[10px] text-[#475569]">
                                {o.sku}
                              </span>
                            )}
                          </div>
                          <p className="mt-0.5 truncate text-[12px] font-medium text-[#334155]">
                            {o.productName || "Produk tanpa nama"}
                          </p>
                          <p className="mt-0.5 truncate text-[10.5px] text-[#64748B]">
                            {o.sellerStoreName} · {o.channel} · {orderDateKeyWIB(o.orderDate) || o.orderDate}
                          </p>
                          {reason && (
                            <p className="mt-0.5 truncate text-[10.5px] text-rose-700">
                              Alasan: {reason}
                            </p>
                          )}
                        </div>
                        <div className="shrink-0 text-right">
                          <p className="font-mono text-[13px] font-extrabold text-[#0F172A] tabular-nums">
                            {formatIDR(o.buyerPaidAmount ?? 0)}
                          </p>
                          <span className="mt-1 inline-flex rounded-full bg-[#EBF4FF] px-2 py-0.5 text-[10px] font-bold text-[#007AFF] tabular-nums">
                            Qty: {formatNumber(o.quantity ?? 0)} unit
                          </span>
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>
          )}

          {/* 3. Pencatatan Penurunan Profit Realtime */}
          <div className="overflow-hidden rounded-xl border border-[#EEF2F7] bg-[#FAFCFF]">
            <div className="flex items-center justify-between gap-2 border-b border-[#EEF2F7] px-3.5 py-2.5">
              <div className="flex items-center gap-2">
                <History className="h-4 w-4 text-rose-700" />
                <h3 className="text-[12.5px] font-bold text-[#0F172A]">
                  Pencatatan Penyebab Profit Turun Realtime
                </h3>
              </div>
              <span className="text-[11px] font-semibold text-[#64748B] tabular-nums">
                {formatNumber(scopedDropLogs.length)} kejadian
              </span>
            </div>

            {scopedDropLogs.length === 0 ? (
              <div className="px-4 py-6 text-center text-[12px] text-[#64748B]">
                Belum ada kejadian penurunan profit realtime yang tercatat pada periode &amp; store ini. Saat profit turun secara live (mis. biaya iklan bertambah, pesanan dibatalkan, atau refund masuk), rincian penyebab dan jam kejadian otomatis dicatat di sini.
              </div>
            ) : (
              <div className="divide-y divide-[#EEF2F7]">
                {scopedDropLogs.map((entry) => (
                  <div
                    key={entry.id}
                    className="flex flex-col justify-between gap-2 px-3.5 py-3 sm:flex-row sm:items-center"
                  >
                    <div className="min-w-0 flex-1 space-y-1">
                      <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
                        <span className="rounded-md bg-slate-100 px-1.5 py-0.5 font-mono font-bold text-[#334155] tabular-nums">
                          {formatTimeWIB(entry.recordedAt)} WIB
                        </span>
                        <span className="rounded-md bg-blue-50 px-1.5 py-0.5 font-semibold text-[#1D4ED8]">
                          {entry.storeLabel}
                        </span>
                        <span className="text-[#64748B]">{entry.date}</span>
                      </div>
                      <p className="text-[12.5px] font-semibold text-[#0F172A]">
                        {entry.reason
                          ? `Profit turun ${formatIDR(Math.abs(entry.delta))} karena ${entry.reason}.`
                          : `Profit turun ${formatIDR(Math.abs(entry.delta))}.`}
                      </p>
                      {entry.drivers.length > 0 && (
                        <div className="flex flex-wrap gap-1.5 pt-0.5">
                          {entry.drivers.map((d, idx) => (
                            <span
                              key={`${entry.id}-drv-${idx}`}
                              className="inline-flex items-center rounded-md border border-rose-200 bg-rose-50 px-2 py-0.5 text-[10.5px] font-semibold text-rose-700"
                            >
                              {d.label}
                              {d.amount > 0 ? `: ${formatIDR(d.amount)}` : ""}
                            </span>
                          ))}
                        </div>
                      )}
                    </div>

                    <div className="shrink-0 text-left sm:text-right">
                      <p className="font-mono text-[13.5px] font-extrabold text-rose-700 tabular-nums">
                        −{formatIDR(Math.abs(entry.delta))}
                      </p>
                      <p className="text-[10.5px] text-[#64748B] tabular-nums">
                        {formatIDR(entry.profitBefore)} → {formatIDR(entry.profitAfter)}
                      </p>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      ) : showLoading ? (
        <div className="p-3.5 sm:p-5">
          <div className="mb-3 flex items-center gap-2 text-[12px] font-medium text-[#64748B]">
            <Loader2 className={cn("h-3.5 w-3.5 text-[#6D28D9]", !isQueued && "animate-spin")} />
            <span>
              {isQueued
                ? "Menunggu grafik tren selesai dimuat…"
                : "Memuat transaksi penjualan berkontribusi…"}
            </span>
          </div>
          <div className="divide-y divide-[#F0EFF7]">
            {Array.from({ length: 5 }).map((_, idx) => (
              <div key={idx} className="flex items-center justify-between gap-3 py-3 first:pt-1 last:pb-1">
                <div className="min-w-0 flex-1 space-y-2">
                  <div className="flex items-center gap-2">
                    <div className="provio-skeleton h-3.5 w-32 rounded-md" />
                    <div className="provio-skeleton h-3.5 w-16 rounded-full" />
                  </div>
                  <div className="provio-skeleton h-3 w-3/4 max-w-xs rounded" />
                  <div className="provio-skeleton h-2.5 w-40 rounded" />
                </div>
                <div className="shrink-0 space-y-1.5 text-right">
                  <div className="provio-skeleton ml-auto h-4 w-24 rounded-md" />
                  <div className="provio-skeleton ml-auto h-3 w-14 rounded" />
                </div>
              </div>
            ))}
          </div>
        </div>
      ) : filteredRows.length === 0 ? (
        <div className="px-4 py-10 text-center text-[13px] text-[#64748B]">
          {search
            ? "Tidak ada transaksi atau produk yang cocok dengan pencarian."
            : "Belum ada transaksi penjualan pada periode ini."}
        </div>
      ) : (
        <>
          {/* Mobile Compact List (< md) */}
          <div className="divide-y divide-[#F0EFF7] md:hidden">
            {paginatedRows.map((row) => {
              const positive = row.profit_contribution >= 0;
              const productNames = row.product_names ?? [];
              const extraCount = productNames.length - 1;
              const isExpanded = Boolean(expandedProducts[row.order_id]);
              return (
                <div
                  key={row.order_id}
                  role="button"
                  tabIndex={0}
                  onClick={() => setDetailRow(row)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === " ") {
                      e.preventDefault();
                      setDetailRow(row);
                    }
                  }}
                  className="flex w-full cursor-pointer items-start justify-between gap-2.5 px-3.5 py-3 text-left transition active:bg-[#FAF9FE]"
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5">
                      <span className="truncate text-[12.5px] font-bold text-[#0F172A]">
                        {row.external_order_sn || `Pesanan ${row.order_id.slice(0, 8)}`}
                      </span>
                      {(row.total_qty ?? 0) > 0 && (
                        <span className="shrink-0 rounded-full bg-[#EBF4FF] px-1.5 py-0.5 font-mono text-[9.5px] font-bold text-[#1D4ED8] tabular-nums">
                          {formatNumber(row.total_qty ?? 0)} qty
                        </span>
                      )}
                      <span className="shrink-0 rounded-full bg-[#E8F8EF] px-1.5 py-0.5 text-[9.5px] font-bold text-[#16803C]">
                        {row.verification_status === "CONFIRMED" ? "Terverifikasi" : "Estimasi"}
                      </span>
                    </div>
                    <div className="mt-0.5">
                      <p
                        className={cn(
                          "text-[12px] font-medium text-[#334155]",
                          !isExpanded && "truncate",
                        )}
                      >
                        {productNames[0] ?? "Nama produk belum tersedia"}
                      </p>
                      {isExpanded && extraCount > 0 && (
                        <ul className="mt-1 space-y-0.5 border-l-2 border-violet-200 pl-2">
                          {productNames.slice(1).map((name, idx) => (
                            <li
                              key={`${row.order_id}-m-prod-${idx}`}
                              className="text-[11.5px] leading-snug text-[#334155]"
                            >
                              {name}
                            </li>
                          ))}
                        </ul>
                      )}
                      {extraCount > 0 && (
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation();
                            toggleProducts(row.order_id);
                          }}
                          className="mt-1 inline-flex cursor-pointer items-center gap-0.5 rounded-md border border-violet-200 bg-violet-50 px-1.5 py-0.5 text-[10.5px] font-semibold text-violet-700 transition hover:bg-violet-100"
                        >
                          {isExpanded ? (
                            <>
                              Sembunyikan
                              <ChevronUp className="h-3 w-3" />
                            </>
                          ) : (
                            <>
                              +{extraCount} produk lainnya
                              <ChevronDown className="h-3 w-3" />
                            </>
                          )}
                        </button>
                      )}
                    </div>
                    <p className="mt-0.5 truncate text-[10.5px] text-[#64748B]">
                      {row.store_name} · {row.channel} · {row.order_date}
                    </p>
                  </div>

                  <div className="shrink-0 text-right">
                    <p
                      className={cn(
                        "inline-flex items-center justify-end gap-0.5 font-mono text-[12.5px] font-extrabold tabular-nums",
                        positive ? "text-[#16803C]" : "text-[#DC2626]",
                      )}
                    >
                      {positive ? (
                        <ArrowUpRight className="h-3.5 w-3.5" />
                      ) : (
                        <ArrowDownRight className="h-3.5 w-3.5" />
                      )}
                      {formatIDR(row.profit_contribution)}
                    </p>
                    <p className="mt-0.5 font-mono text-[10px] font-semibold text-[#3730A3] tabular-nums">
                      ROI {returnOnHPP(row.profit_contribution, row.cogs)}
                    </p>
                    <p className="text-[10px] text-[#94A3B8]">
                      Ketuk rincian
                    </p>
                  </div>
                </div>
              );
            })}
          </div>

          {/* Desktop Table (>= md) */}
          <div className="hidden max-h-[360px] overflow-auto md:block">
            <div className="min-w-[960px]">
              <div className="sticky top-0 z-10 grid grid-cols-[1.1fr_1.3fr_0.45fr_0.95fr_0.9fr_0.8fr_1.1fr] gap-3 border-b border-[#ECEAF7] bg-[#FAF9FE] px-5 py-2.5 text-[11px] font-bold tracking-wide text-[#52617A] uppercase">
                <span>No. Pesanan</span>
                <span>Produk</span>
                <span className="text-right">Qty</span>
                <span>Store · Marketplace</span>
                <span>Waktu · Status</span>
                <span className="text-right">Return on HPP</span>
                <span className="text-right">Profit Bersih</span>
              </div>
              {paginatedRows.map((row) => {
                const positive = row.profit_contribution >= 0;
                const productNames = row.product_names ?? [];
                const extraCount = productNames.length - 1;
                const isExpanded = Boolean(expandedProducts[row.order_id]);
                return (
                  <div
                    key={row.order_id}
                    className={cn(
                      "grid grid-cols-[1.1fr_1.3fr_0.45fr_0.95fr_0.9fr_0.8fr_1.1fr] gap-3 border-b border-[#F0EFF7] px-5 py-3 last:border-0 hover:bg-[#FCFBFF]",
                      isExpanded ? "items-start" : "items-center",
                    )}
                  >
                    <div className="flex min-w-0 items-center gap-2.5">
                      <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-[#F1EAFE] text-[#6D28D9]">
                        <ShoppingCart className="h-4 w-4" />
                      </span>
                      <p className="truncate text-[13px] font-bold text-[#18233B]">
                        {row.external_order_sn || `Pesanan ${row.order_id.slice(0, 8)}`}
                      </p>
                    </div>
                    <div className="min-w-0">
                      {productNames.length ? (
                        <>
                          <p
                            title={productNames[0]}
                            className={cn(
                              "text-[13px] font-semibold text-[#28354D]",
                              !isExpanded && "truncate",
                            )}
                          >
                            {productNames[0]}
                          </p>
                          {isExpanded && extraCount > 0 && (
                            <ul className="mt-1.5 space-y-1 border-l-2 border-violet-200 pl-2.5">
                              {productNames.slice(1).map((name, idx) => (
                                <li
                                  key={`${row.order_id}-d-prod-${idx}`}
                                  className="text-[12px] leading-snug text-[#334155]"
                                >
                                  {name}
                                </li>
                              ))}
                            </ul>
                          )}
                          {extraCount > 0 && (
                            <button
                              type="button"
                              onClick={() => toggleProducts(row.order_id)}
                              className="mt-1 inline-flex cursor-pointer items-center gap-0.5 rounded-md border border-violet-200 bg-violet-50 px-1.5 py-0.5 text-[10.5px] font-semibold text-violet-700 transition hover:bg-violet-100 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-violet-500"
                            >
                              {isExpanded ? (
                                <>
                                  Sembunyikan
                                  <ChevronUp className="h-3 w-3" />
                                </>
                              ) : (
                                <>
                                  +{extraCount} produk lainnya
                                  <ChevronDown className="h-3 w-3" />
                                </>
                              )}
                            </button>
                          )}
                        </>
                      ) : (
                        <p className="text-xs italic text-[#929CAF]">Nama produk belum tersedia</p>
                      )}
                    </div>
                    <div className="text-right">
                      <span className="inline-flex items-center justify-center rounded-lg border border-[#DCE7F7] bg-[#F4F8FF] px-2 py-0.5 font-mono text-[12px] font-bold text-[#1D4ED8] tabular-nums">
                        {formatNumber(row.total_qty ?? 0)}
                      </span>
                    </div>
                    <div className="min-w-0">
                      <p className="truncate text-[13px] font-semibold text-[#26344D]">
                        {row.store_name}
                      </p>
                      <p className="truncate text-[11px] text-[#78849A]">
                        {row.channel}
                        {row.shop_name && row.shop_name !== row.store_name ? ` · ${row.shop_name}` : ""}
                      </p>
                    </div>
                    <div>
                      <p className="text-[12px] text-[#53617A]">{row.order_date}</p>
                      <span className="mt-1 inline-flex items-center gap-1 rounded-full bg-[#E8F8EF] px-2 py-0.5 text-[10px] font-bold text-[#16803C]">
                        ● {row.verification_status === "CONFIRMED" ? "Terverifikasi" : "Estimasi"}
                      </span>
                    </div>
                    <div className="text-right">
                      <p
                        className={cn(
                          "font-mono text-[13px] font-extrabold tabular-nums",
                          !(row.cogs > 0)
                            ? "text-[#8994A8]"
                            : positive
                              ? "text-[#3730A3]"
                              : "text-[#DC2626]",
                        )}
                      >
                        {returnOnHPP(row.profit_contribution, row.cogs)}
                      </p>
                      <p
                        className={cn(
                          "text-[10px]",
                          row.missing_hpp ? "font-semibold text-[#B45309]" : "text-[#8994A8]",
                        )}
                      >
                        {!(row.cogs > 0)
                          ? "HPP belum diisi"
                          : row.missing_hpp
                            ? "HPP belum lengkap"
                            : `HPP ${formatIDR(row.cogs)}`}
                      </p>
                    </div>
                    <div className="text-right">
                      <button
                        type="button"
                        onClick={() => setDetailRow(row)}
                        className={cn(
                          "inline-flex items-center justify-end gap-1 rounded-md font-mono text-[13px] font-extrabold tabular-nums underline decoration-dotted underline-offset-4 transition hover:scale-[1.03]",
                          positive
                            ? "text-[#16803C] decoration-[#86CDA8]"
                            : "text-[#DC2626] decoration-[#FCA5A5]",
                        )}
                      >
                        {positive ? (
                          <ArrowUpRight className="h-3.5 w-3.5" />
                        ) : (
                          <ArrowDownRight className="h-3.5 w-3.5" />
                        )}
                        {formatIDR(row.profit_contribution)}
                      </button>
                      <p className="text-[10px] text-[#8994A8]">
                        Klik rincian · Penerimaan {formatIDRCompact(row.expected_net_payout)}
                      </p>
                    </div>
                  </div>
                );
              })}
            </div>
          </div>

          {/* Reconciliation Footer */}
          {reconciliation.ready && (
            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[#EEF2F7] bg-[#F8FAFC] px-3.5 py-2.5 text-[11.5px] sm:px-5">
              <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-[#475569]">
                <span className="font-semibold text-[#334155]">
                  Profit Transaksi:{" "}
                  <strong className="font-mono text-[#0F172A] tabular-nums">
                    {formatIDR(reconciliation.txProfitDisplay)}
                  </strong>
                  {reconciliation.isPartialLoaded && (
                    <span className="ml-1 text-[10px] font-normal text-[#64748B]">
                      ({formatNumber(rows.length)}/{formatNumber(reconciliation.totalTxCount)} tampil:{" "}
                      {formatIDR(reconciliation.loadedTxProfit)})
                    </span>
                  )}
                </span>
                <span aria-hidden="true" className="text-[#94A3B8]">−</span>
                <button
                  type="button"
                  onClick={() => {
                    setActiveTab("drops");
                    setDropSection("unallocated_ads");
                  }}
                  title="Lihat rincian iklan otomatis & iklan tanpa pesanan"
                  className="cursor-pointer font-semibold text-amber-700 underline decoration-dotted underline-offset-2 transition hover:text-amber-800"
                >
                  Iklan Otomatis / Tanpa Pesanan:{" "}
                  <span className="font-mono font-bold tabular-nums">
                    {formatIDR(reconciliation.adsWithoutOrders)}
                  </span>
                </button>
                {reconciliation.nonTxAdjustment !== 0 && (
                  <>
                    <span aria-hidden="true" className="text-[#94A3B8]">
                      {reconciliation.nonTxAdjustment > 0 ? "−" : "+"}
                    </span>
                    <span
                      title="Penyusutan/maintenance aset, bunga & denda pinjaman, biaya tetap store tanpa pesanan, retur TO_RETURN, dan pembulatan."
                      className="font-medium text-[#64748B]"
                    >
                      {reconciliation.nonTxAdjustment > 0 ? "Biaya Non-Transaksi" : "Penyesuaian"}:{" "}
                      <strong className="font-mono text-[#334155] tabular-nums">
                        {formatIDR(Math.abs(reconciliation.nonTxAdjustment))}
                      </strong>
                    </span>
                  </>
                )}
              </div>

              <div className="flex items-center gap-1.5">
                <span className="text-[11px] font-semibold text-[#64748B]">= Laba Bersih:</span>
                <span
                  className={cn(
                    "inline-flex items-center rounded-lg border px-2 py-0.5 font-mono text-[12px] font-extrabold tabular-nums",
                    reconciliation.netProfit >= 0
                      ? "border-emerald-200 bg-emerald-50 text-emerald-700"
                      : "border-rose-200 bg-rose-50 text-rose-700",
                  )}
                >
                  {formatIDR(reconciliation.netProfit)}
                </span>
              </div>
            </div>
          )}

          {/* Pagination Footer */}
          <div className="flex flex-wrap items-center justify-between gap-2.5 border-t border-[#EEF2F7] bg-[#FAF9FE]/70 px-3.5 py-2.5 sm:px-5">
            <div className="flex items-center gap-2 text-[11.5px] text-[#64748B]">
              <span>
                Menampilkan <strong className="text-[#0F172A] tabular-nums">{rangeStart}–{rangeEnd}</strong> dari{" "}
                <strong className="text-[#0F172A] tabular-nums">{formatNumber(totalFiltered)}</strong>
              </span>
              <select
                aria-label="Jumlah baris per halaman"
                value={pageSize}
                onChange={(e) => setPageSize(Number(e.target.value))}
                className="hidden h-7 rounded-lg border border-[#E2E8F0] bg-white px-2 text-[11px] font-semibold text-[#334155] outline-none focus:border-[#007AFF] sm:inline-block"
              >
                <option value={10}>10 / hal</option>
                <option value={25}>25 / hal</option>
                <option value={50}>50 / hal</option>
              </select>
            </div>

            <div className="flex items-center gap-1.5">
              <button
                type="button"
                disabled={safePage <= 1}
                onClick={() => setPage((p) => Math.max(1, p - 1))}
                aria-label="Halaman sebelumnya"
                className="inline-flex h-8 items-center gap-1 rounded-xl border border-[#E2E8F0] bg-white px-2.5 text-[11.5px] font-semibold text-[#334155] shadow-2xs transition hover:bg-slate-50 active:scale-95 disabled:cursor-not-allowed disabled:opacity-40"
              >
                <ChevronLeft className="h-3.5 w-3.5" />
                <span className="hidden sm:inline">Prev</span>
              </button>

              <span className="inline-flex h-8 items-center rounded-xl border border-[#E6ECF5] bg-white px-2.5 text-[11.5px] font-bold text-[#0F172A] tabular-nums">
                {safePage} / {totalPages}
              </span>

              <button
                type="button"
                disabled={safePage >= totalPages}
                onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                aria-label="Halaman berikutnya"
                className="inline-flex h-8 items-center gap-1 rounded-xl border border-[#E2E8F0] bg-white px-2.5 text-[11.5px] font-semibold text-[#334155] shadow-2xs transition hover:bg-slate-50 active:scale-95 disabled:cursor-not-allowed disabled:opacity-40"
              >
                <span className="hidden sm:inline">Next</span>
                <ChevronRight className="h-3.5 w-3.5" />
              </button>
            </div>
          </div>
        </>
      )}

      {/* Detail Rincian Profit Bersih Modal */}
      {detailRow &&
        typeof document !== "undefined" &&
        createPortal(
          <div
            className="fixed inset-0 z-[135] flex items-end justify-center bg-slate-950/45 p-0 backdrop-blur-[2px] sm:items-center sm:p-4"
            onClick={() => setDetailRow(null)}
          >
            <div
              role="dialog"
              aria-modal="true"
              aria-label="Rincian Profit Bersih"
              onClick={(e) => e.stopPropagation()}
              className="w-full max-w-md overflow-hidden rounded-t-3xl border border-violet-100 bg-white shadow-[0_18px_55px_rgba(49,30,100,0.28)] sm:rounded-2xl"
            >
              <div className="flex items-center justify-between gap-2 bg-gradient-to-r from-violet-700 via-violet-600 to-indigo-600 px-4 py-3.5 text-white">
                <div className="flex min-w-0 items-center gap-2.5">
                  <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-white/20 bg-white/15">
                    <Calculator className="h-4.5 w-4.5" />
                  </span>
                  <div className="min-w-0">
                    <p className="text-[14px] font-bold">Rincian Profit Bersih</p>
                    <p className="truncate text-[11px] text-violet-100">
                      Pesanan {detailRow.external_order_sn || detailRow.order_id.slice(0, 8)}
                    </p>
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => setDetailRow(null)}
                  aria-label="Tutup rincian"
                  className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-white/15 text-white hover:bg-white/25"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>

              <div className="space-y-2.5 px-4 py-3.5 text-[12.5px]">
                {detailRow.product_names && detailRow.product_names.length > 0 && (
                  <div className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2">
                    <div className="flex items-center justify-between gap-2">
                      <p className="text-[10.5px] font-bold tracking-wide text-slate-500 uppercase">
                        Produk ({detailRow.product_names.length})
                      </p>
                      {(detailRow.total_qty ?? 0) > 0 && (
                        <span className="rounded-full bg-[#EBF4FF] px-2 py-0.5 font-mono text-[10.5px] font-bold text-[#1D4ED8] tabular-nums">
                          Total qty: {formatNumber(detailRow.total_qty ?? 0)} unit
                        </span>
                      )}
                    </div>
                    <ul className="mt-1 max-h-28 space-y-1 overflow-y-auto pr-1">
                      {detailRow.product_names.map((name, idx) => (
                        <li
                          key={`${detailRow.order_id}-modal-prod-${idx}`}
                          className="text-[12px] leading-snug font-medium text-slate-700"
                        >
                          {detailRow.product_names!.length > 1 ? `${idx + 1}. ` : ""}
                          {name}
                        </li>
                      ))}
                    </ul>
                  </div>
                )}
                <div className="flex items-center justify-between gap-3">
                  <span className="font-semibold text-slate-600">Penjualan bersih</span>
                  <span className="font-mono font-bold text-emerald-700 tabular-nums">
                    {formatIDR(detailRow.net_sales ?? 0)}
                  </span>
                </div>
                <div className="border-t border-dashed border-slate-200" />
                {[
                  ["HPP", detailRow.cogs],
                  ["Biaya marketplace", detailRow.marketplace_fees],
                  ["Iklan produk ini", detailRow.allocated_ad_spend],
                  ...(detailRow.per_order_costs > 0
                    ? [["Biaya per pesanan", detailRow.per_order_costs]]
                    : []),
                  [
                    "Bagian gaji & biaya tetap",
                    (detailRow.allocated_operating_costs ?? 0) - (detailRow.per_order_costs ?? 0),
                  ],
                ].map(([label, amount]) => (
                  <div key={String(label)} className="flex items-center justify-between gap-3">
                    <span className="flex items-center gap-1.5 text-slate-500">
                      <span className="flex h-4 w-4 items-center justify-center rounded-full bg-rose-50 text-[11px] font-bold text-rose-500">
                        −
                      </span>
                      {label}
                    </span>
                    <span className="font-mono font-semibold text-slate-700 tabular-nums">
                      {formatIDR(Number(amount ?? 0))}
                    </span>
                  </div>
                ))}
              </div>

              <div className="mx-4 mb-2 flex items-center justify-between gap-2 rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5 text-[12px]">
                <p className="font-bold text-slate-700">Total penghasilan</p>
                <p className="font-mono font-bold text-slate-800 tabular-nums">
                  {formatIDR((detailRow.net_sales ?? 0) - (detailRow.marketplace_fees ?? 0))}
                </p>
              </div>

              <div className="mx-4 mb-4 flex items-center justify-between gap-2 rounded-xl border border-emerald-100 bg-gradient-to-r from-emerald-50 to-teal-50 px-3.5 py-3">
                <div>
                  <p className="text-[10px] font-extrabold tracking-[0.12em] text-emerald-800 uppercase">
                    Profit bersih
                  </p>
                  <p className="mt-0.5 text-[10px] text-emerald-700">
                    Return on HPP {returnOnHPP(detailRow.profit_contribution, detailRow.cogs)}
                  </p>
                </div>
                <p
                  className={cn(
                    "font-mono text-[15px] font-extrabold tabular-nums",
                    detailRow.profit_contribution >= 0 ? "text-emerald-700" : "text-rose-600",
                  )}
                >
                  {formatIDR(detailRow.profit_contribution)}
                </p>
              </div>
            </div>
          </div>,
          document.body,
        )}
    </section>
  );
}
