"use client";

import { useQuery } from "@tanstack/react-query";
import {
  ExternalLink,
  Loader2,
  Megaphone,
  Search,
  ShoppingCart,
  Wallet,
  X,
} from "lucide-react";
import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { createPortal } from "react-dom";
import { dateRangeMatcher } from "@/components/enterprise/date-range-filter";
import { api } from "@/lib/api/client";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn, formatNumber } from "@/lib/utils/format";

export type DashboardKpiModalKind = "omzet" | "orders" | "ads" | null;

type SettlementRow = {
  order_id: string;
  external_order_sn: string;
  order_date: string;
  channel: string;
  store_name: string;
  product_names?: string[];
  net_sales: number;
  marketplace_fees: number;
  expected_net_payout: number;
  verification_status: string;
};

type OrderRow = {
  id: string;
  externalOrderSn: string;
  sellerStoreCode: string;
  sellerStoreName: string;
  channel: string;
  canonicalStatus: string;
  sku: string;
  externalSku: string;
  productName: string;
  quantity: number;
  buyerPaidAmount: number;
  orderDate: string;
  rawPayload?: Record<string, unknown>;
};

type ProductCostRow = {
  key: string;
  product_name: string;
  sku: string;
  variation?: string;
  orders: number;
  units: number;
  net_sales: number;
  ads: number;
  ads_tax: number;
  profit: number;
};

type ProductImageRow = {
  sku?: string;
  name?: string;
  image_url?: string;
  variants?: Array<{ sku?: string; image_url?: string }>;
};

function extractOrderImage(
  order: OrderRow,
  skuImages: Map<string, string>,
): string | undefined {
  const payload = order.rawPayload;
  if (payload && typeof payload === "object") {
    const itemList = (payload as { item_list?: unknown }).item_list;
    if (Array.isArray(itemList) && itemList.length > 0) {
      const first = itemList[0] as {
        image_info?: { image_url?: string };
        image_url?: string;
      };
      if (first?.image_info?.image_url) return first.image_info.image_url;
      if (first?.image_url) return first.image_url;
    }
    const directImg = (payload as { image_url?: string }).image_url;
    if (directImg) return directImg;
  }
  const skuKey = (order.sku || order.externalSku || "").trim().toUpperCase();
  if (skuKey && skuImages.has(skuKey)) return skuImages.get(skuKey);
  return undefined;
}

export function DashboardKpiModal({
  kind,
  onClose,
  dateRange,
  from,
  to,
}: {
  kind: DashboardKpiModalKind;
  onClose: () => void;
  dateRange: string;
  from: string;
  to: string;
}) {
  const { selectedStoreScope, visibleStores } = useSellerStores();
  const [search, setSearch] = useState("");

  useEffect(() => {
    if (!kind) {
      setSearch("");
      return;
    }
    const before = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    document.addEventListener("keydown", onKey);
    return () => {
      document.body.style.overflow = before;
      document.removeEventListener("keydown", onKey);
    };
  }, [kind, onClose]);

  const activeStore = useMemo(
    () => visibleStores.find((s) => s.storeCode === selectedStoreScope),
    [visibleStores, selectedStoreScope],
  );
  const storeParam =
    selectedStoreScope !== "ALL" && selectedStoreScope !== "NONE"
      ? activeStore?.id
      : undefined;

  // 1. Omzet Bersih Transactions
  const omzetQuery = useQuery({
    queryKey: ["dash-modal-omzet", selectedStoreScope, storeParam, from, to],
    queryFn: () =>
      api<{ items: SettlementRow[]; total: number }>("/finance/settlements", {
        query: {
          from,
          to,
          status: "ALL",
          include_profit: true,
          limit: 100,
          ...(storeParam ? { store_id: storeParam } : {}),
        },
      }),
    enabled: kind === "omzet" && selectedStoreScope !== "NONE",
    staleTime: 15_000,
  });

  // 2. Pesanan
  const ordersQuery = useQuery({
    queryKey: ["dash-modal-orders", selectedStoreScope, storeParam],
    queryFn: () =>
      api<{ items: OrderRow[] }>("/orders", {
        query: storeParam ? { store_id: storeParam } : undefined,
      }),
    enabled: kind === "orders" && selectedStoreScope !== "NONE",
    staleTime: 15_000,
  });

  // 3. Biaya Iklan per Produk
  const adsQuery = useQuery({
    queryKey: ["dash-modal-ads", selectedStoreScope, storeParam, from, to],
    queryFn: () =>
      api<{ items: ProductCostRow[] }>("/finance/product-costs", {
        query: {
          from,
          to,
          ...(storeParam ? { store_id: storeParam } : {}),
        },
      }),
    enabled: kind === "ads" && selectedStoreScope !== "NONE",
    staleTime: 15_000,
  });

  const omzetRows = useMemo(() => {
    const q = search.trim().toLowerCase();
    const list = omzetQuery.data?.items ?? [];
    if (!q) return list;
    return list.filter(
      (r) =>
        (r.external_order_sn || "").toLowerCase().includes(q) ||
        (r.store_name || "").toLowerCase().includes(q) ||
        (r.product_names ?? []).some((p) => p.toLowerCase().includes(q)),
    );
  }, [omzetQuery.data, search]);

  const orderRows = useMemo(() => {
    const matcher = dateRangeMatcher(dateRange);
    const q = search.trim().toLowerCase();
    return (ordersQuery.data?.items ?? []).filter((o) => {
      if (!matcher(o.orderDate)) return false;
      if (!q) return true;
      return (
        (o.externalOrderSn || "").toLowerCase().includes(q) ||
        (o.productName || "").toLowerCase().includes(q) ||
        (o.sku || "").toLowerCase().includes(q) ||
        (o.sellerStoreName || "").toLowerCase().includes(q)
      );
    });
  }, [ordersQuery.data, dateRange, search]);

  const adsRows = useMemo(() => {
    const q = search.trim().toLowerCase();
    return [...(adsQuery.data?.items ?? [])]
      .filter((p) => (p.ads ?? 0) + (p.ads_tax ?? 0) > 0)
      .sort((a, b) => b.ads + b.ads_tax - (a.ads + a.ads_tax))
      .filter((p) => {
        if (!q) return true;
        return (
          (p.product_name || "").toLowerCase().includes(q) ||
          (p.sku || "").toLowerCase().includes(q)
        );
      });
  }, [adsQuery.data, search]);

  if (!kind || typeof document === "undefined") return null;

  const meta =
    kind === "omzet"
      ? {
          title: "Transaksi Omzet Bersih",
          subtitle: `${from} s/d ${to} · ${formatNumber(omzetRows.length)} transaksi`,
          icon: Wallet,
          iconCls: "from-[#007AFF] to-[#2563EB]",
          href: "/finance/profit-loss",
          hrefLabel: "Buka Profit & Loss",
        }
      : kind === "orders"
        ? {
            title: "Daftar Pesanan & Detail Qty",
            subtitle: `${formatNumber(orderRows.length)} pesanan · ${formatNumber(orderRows.reduce((s, o) => s + (o.quantity || 0), 0))} unit`,
            icon: ShoppingCart,
            iconCls: "from-[#007AFF] to-[#0284C7]",
            href: "/orders",
            hrefLabel: "Buka Semua Pesanan",
          }
        : {
            title: "Produk yang Memakai Iklan",
            subtitle: `${formatNumber(adsRows.length)} produk aktif beriklan · ${from} s/d ${to}`,
            icon: Megaphone,
            iconCls: "from-fuchsia-600 to-purple-600",
            href: "/growth/shopee-ads",
            hrefLabel: "Buka Shopee Ads",
          };

  const HeaderIcon = meta.icon;

  return createPortal(
    <div
      className="fixed inset-0 z-[140] flex items-end justify-center bg-slate-950/45 p-0 backdrop-blur-[3px] sm:items-center sm:p-4"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={meta.title}
        onClick={(e) => e.stopPropagation()}
        className="flex max-h-[86dvh] w-full max-w-2xl flex-col overflow-hidden rounded-t-[28px] border border-white/70 bg-white shadow-2xl sm:rounded-3xl"
      >
        {/* Drag handle on mobile */}
        <div className="pt-2.5 pb-1 sm:hidden">
          <div className="mx-auto h-1.5 w-11 rounded-full bg-slate-200" aria-hidden="true" />
        </div>

        {/* Header */}
        <div className="flex items-center justify-between gap-3 border-b border-[#EEF2F7] px-4 py-3 sm:px-5 sm:py-4">
          <div className="flex min-w-0 items-center gap-3">
            <span
              className={cn(
                "flex h-10 w-10 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-br text-white shadow-sm",
                meta.iconCls,
              )}
            >
              <HeaderIcon className="h-5 w-5" />
            </span>
            <div className="min-w-0">
              <h3 className="truncate text-[15px] font-bold text-[#0F172A] sm:text-[16px]">
                {meta.title}
              </h3>
              <p className="truncate text-[11.5px] text-[#64748B]">{meta.subtitle}</p>
            </div>
          </div>
          <div className="flex shrink-0 items-center gap-1.5">
            <Link
              href={meta.href}
              onClick={onClose}
              className="hidden items-center gap-1 rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] px-2.5 py-1.5 text-[11.5px] font-semibold text-[#007AFF] hover:bg-[#EBF4FF] sm:inline-flex"
            >
              <span>{meta.hrefLabel}</span>
              <ExternalLink className="h-3 w-3" />
            </Link>
            <button
              type="button"
              onClick={onClose}
              aria-label="Tutup popup"
              className="flex h-8.5 w-8.5 items-center justify-center rounded-full border border-[#E6ECF5] bg-white text-[#64748B] hover:text-[#0F172A]"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
        </div>

        {/* Search */}
        <div className="border-b border-[#F1F5F9] px-4 py-2.5 sm:px-5">
          <label className="flex h-9.5 items-center gap-2 rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] px-3">
            <Search className="h-4 w-4 shrink-0 text-[#94A3B8]" />
            <input
              type="search"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder={
                kind === "ads"
                  ? "Cari nama produk atau SKU…"
                  : "Cari no. pesanan, produk, atau toko…"
              }
              className="min-w-0 flex-1 bg-transparent text-[13px] text-[#0F172A] outline-none placeholder:text-[#94A3B8]"
            />
          </label>
        </div>

        {/* Content */}
        <div className="flex-1 overflow-y-auto overscroll-contain px-4 py-3 pb-[max(1.25rem,env(safe-area-inset-bottom))] sm:px-5">
          {kind === "omzet" && (
            omzetQuery.isLoading ? (
              <div className="flex h-36 items-center justify-center gap-2 text-[13px] text-[#64748B]">
                <Loader2 className="h-4 w-4 animate-spin text-[#007AFF]" />
                <span>Memuat transaksi omzet…</span>
              </div>
            ) : omzetRows.length === 0 ? (
              <p className="py-12 text-center text-[13px] text-[#64748B]">
                Belum ada transaksi omzet pada periode ini.
              </p>
            ) : (
              <div className="space-y-2">
                {omzetRows.map((r) => (
                  <div
                    key={r.order_id}
                    className="flex items-center justify-between gap-3 rounded-2xl border border-[#EEF2F7] bg-[#FAFCFF] p-3"
                  >
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-[13px] font-bold text-[#0F172A]">
                        {r.external_order_sn || `Pesanan ${r.order_id.slice(0, 8)}`}
                      </p>
                      <p className="mt-0.5 truncate text-[12px] text-[#334155]">
                        {r.product_names?.[0] ?? "Produk"}
                        {(r.product_names?.length ?? 0) > 1 && (
                          <span className="ml-1 text-[10.5px] text-[#64748B]">
                            +{(r.product_names?.length ?? 1) - 1} lainnya
                          </span>
                        )}
                      </p>
                      <p className="mt-0.5 truncate text-[10.5px] text-[#64748B]">
                        {r.store_name} · {r.channel} · {r.order_date}
                      </p>
                    </div>
                    <div className="shrink-0 text-right">
                      <p className="font-mono text-[13.5px] font-extrabold text-[#0F172A] tabular-nums">
                        {formatIDR(r.net_sales)}
                      </p>
                      <p className="mt-0.5 text-[10.5px] text-[#64748B] tabular-nums">
                        Fee {formatIDR(r.marketplace_fees)}
                      </p>
                    </div>
                  </div>
                ))}
              </div>
            )
          )}

          {kind === "orders" && (
            ordersQuery.isLoading ? (
              <div className="flex h-36 items-center justify-center gap-2 text-[13px] text-[#64748B]">
                <Loader2 className="h-4 w-4 animate-spin text-[#007AFF]" />
                <span>Memuat daftar pesanan…</span>
              </div>
            ) : orderRows.length === 0 ? (
              <p className="py-12 text-center text-[13px] text-[#64748B]">
                Belum ada pesanan pada periode ini.
              </p>
            ) : (
              <div className="space-y-2.5">
                {orderRows.map((o) => (
                  <div
                    key={o.id}
                    className="flex items-center justify-between gap-3 rounded-2xl border border-[#EEF2F7] bg-[#FAFCFF] p-3"
                  >
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-[13px] font-bold text-[#0F172A]">
                        {o.productName || "Produk tanpa nama"}
                      </p>
                      <div className="mt-0.5 flex flex-wrap items-center gap-1.5 text-[10.5px] text-[#64748B]">
                        <span className="font-mono font-semibold text-[#334155]">
                          {o.externalOrderSn}
                        </span>
                        {o.sku && (
                          <span className="rounded bg-slate-100 px-1.5 py-0.2 font-mono text-[10px]">
                            {o.sku}
                          </span>
                        )}
                      </div>
                      <p className="mt-0.5 truncate text-[10.5px] text-[#64748B]">
                        {o.sellerStoreName} · {o.channel} ·{" "}
                        <span className="font-semibold text-[#007AFF]">{o.canonicalStatus}</span>
                      </p>
                    </div>

                    <div className="shrink-0 text-right">
                      <p className="font-mono text-[13px] font-extrabold text-[#0F172A] tabular-nums">
                        {formatIDR(o.buyerPaidAmount)}
                      </p>
                      <span className="mt-1 inline-flex rounded-full bg-[#EBF4FF] px-2 py-0.5 text-[10px] font-bold text-[#007AFF] tabular-nums">
                        Qty: {formatNumber(o.quantity)} unit
                      </span>
                    </div>
                  </div>
                ))}
              </div>
            )
          )}

          {kind === "ads" && (
            adsQuery.isLoading ? (
              <div className="flex h-36 items-center justify-center gap-2 text-[13px] text-[#64748B]">
                <Loader2 className="h-4 w-4 animate-spin text-fuchsia-600" />
                <span>Memuat produk yang memakai iklan…</span>
              </div>
            ) : adsRows.length === 0 ? (
              <p className="py-12 text-center text-[13px] text-[#64748B]">
                Tidak ada produk dengan biaya iklan pada periode ini.
              </p>
            ) : (
              <div className="space-y-2">
                {adsRows.map((p) => {
                  const totalAds = (p.ads ?? 0) + (p.ads_tax ?? 0);
                  const roas = p.ads > 0 ? (p.net_sales / p.ads).toFixed(2) : "0.00";
                  return (
                    <div
                      key={p.key}
                      className="flex items-center justify-between gap-3 rounded-2xl border border-[#EEF2F7] bg-[#FAFCFF] p-3"
                    >
                      <div className="min-w-0 flex-1">
                        <p className="truncate text-[13px] font-bold text-[#0F172A]">
                          {p.product_name || p.sku || "Produk"}
                        </p>
                        <div className="mt-0.5 flex flex-wrap items-center gap-1.5 text-[10.5px] text-[#64748B]">
                          {p.sku && (
                            <span className="rounded bg-slate-100 px-1.5 py-0.2 font-mono text-[10px] font-semibold text-[#475569]">
                              {p.sku}
                            </span>
                          )}
                          <span>
                            {formatNumber(p.orders)} pesanan · {formatNumber(p.units)} unit
                          </span>
                        </div>
                        <p className="mt-0.5 text-[10.5px] text-[#64748B] tabular-nums">
                          Omzet: <strong className="text-[#0F172A]">{formatIDR(p.net_sales)}</strong>
                        </p>
                      </div>
                      <div className="shrink-0 text-right">
                        <p className="font-mono text-[13.5px] font-extrabold text-fuchsia-700 tabular-nums">
                          {formatIDR(totalAds)}
                        </p>
                        <span className="mt-1 inline-flex rounded-full bg-fuchsia-50 px-2 py-0.5 text-[10px] font-bold text-fuchsia-700 tabular-nums">
                          ROAS {roas}x
                        </span>
                      </div>
                    </div>
                  );
                })}
              </div>
            )
          )}
        </div>
      </div>
    </div>,
    document.body,
  );
}
