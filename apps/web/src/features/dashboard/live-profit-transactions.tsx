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
  Loader2,
  Search,
  ShoppingCart,
  X,
} from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { createPortal } from "react-dom";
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
  ad_spend: number;
  ads_without_orders: number;
};

function returnOnHPP(profit: number, cogs: number): string {
  if (!(cogs > 0)) return "—";
  const pct = (profit / cogs) * 100;
  return `${pct >= 0 ? "+" : ""}${pct.toFixed(1)}%`;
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
}: {
  from: string;
  to: string;
  refreshTick: number;
  enabled: boolean;
  totalIncome?: number;
  isQueued?: boolean;
  scopeKey?: string;
  onStageLoaded?: (scopeKey: string) => void;
}) {
  const { selectedStoreScope, visibleStores } = useSellerStores();
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const [detailRow, setDetailRow] = useState<ProfitSettlementRow | null>(null);
  const [expandedProducts, setExpandedProducts] = useState<Record<string, boolean>>({});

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
    staleTime: 10_000,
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
                title={`${formatIDR(txQuery.data!.ads_without_orders)} dari ${formatIDR(txQuery.data!.ad_spend)} biaya iklan terpakai untuk produk tanpa pesanan di hari yang sama.`}
                className="mt-0.5 truncate text-[11px] font-medium text-[#B45309]"
              >
                Iklan tanpa pesanan: <span className="font-semibold tabular-nums">{formatIDR(txQuery.data!.ads_without_orders)}</span> / {formatIDR(txQuery.data!.ad_spend)}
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
          <div className="inline-flex h-9 shrink-0 items-center justify-between gap-2 rounded-xl border border-[#EFEDFA] bg-[#FAF9FE] px-3 text-[12px] font-bold text-[#172033]">
            <span className="text-[11px] font-semibold text-[#5F6C84]">Total penghasilan</span>
            {showLoading ? (
              <span className="provio-skeleton inline-block h-4 w-24 rounded-md" />
            ) : (
              <span className="font-mono tabular-nums">{formatIDR(computedTotalIncome)}</span>
            )}
          </div>
        </div>
      </div>

      {/* Body */}
      {showLoading ? (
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
            <div className="min-w-[920px]">
              <div className="sticky top-0 z-10 grid grid-cols-[1.15fr_1.3fr_1fr_0.95fr_0.8fr_1.1fr] gap-3 border-b border-[#ECEAF7] bg-[#FAF9FE] px-5 py-2.5 text-[11px] font-bold tracking-wide text-[#52617A] uppercase">
                <span>No. Pesanan</span>
                <span>Produk</span>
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
                      "grid grid-cols-[1.15fr_1.3fr_1fr_0.95fr_0.8fr_1.1fr] gap-3 border-b border-[#F0EFF7] px-5 py-3 last:border-0 hover:bg-[#FCFBFF]",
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
                    <p className="text-[10.5px] font-bold tracking-wide text-slate-500 uppercase">
                      Produk ({detailRow.product_names.length})
                    </p>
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
