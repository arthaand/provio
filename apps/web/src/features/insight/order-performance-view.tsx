"use client";

import { useQuery } from "@tanstack/react-query";
import {
  Activity,
  AlertTriangle,
  BarChart3,
  CheckCircle2,
  Clock,
  DollarSign,
  PackageX,
  RefreshCw,
  RotateCcw,
  Search,
  ShieldAlert,
  ShieldCheck,
  Sparkles,
  Truck,
  Wrench,
  XCircle,
} from "lucide-react";
import { useMemo, useState } from "react";
import {
  Bar,
  BarChart,
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import {
  DateRangeSelect,
  dateRangeBounds,
  monthsOf,
} from "@/components/enterprise/date-range-filter";
import { EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { api } from "@/lib/api/client";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";
import { useResponsiveDateRange } from "@/features/dashboard/use-responsive-date-range";

type OrderPerfReport = {
  from: string;
  to: string;
  last_updated_at: string;
  total_orders: number;
  completed_orders: number;
  cancellation_count: number;
  cancellation_rate_pct: number;
  seller_fault_cancels: number;
  oos_cancellations: number;
  late_cancellations: number;
  late_shipment_count: number;
  late_shipment_rate_pct: number;
  on_time_shipment_rate_pct: number;
  return_count: number;
  return_rate_pct: number;
  refund_count: number;
  refund_rate_pct: number;
  sla_breach_count: number;
  failed_fulfillment_rate_pct: number;
  avg_processing_hours: number | null;
  low_stock_sku_count: number;
  zero_stock_sku_count: number;
  negative_stock_sku_count: number;
  lost_sales_cancellation: number;
  estimated_lost_profit: number;
  refund_amount: number;
  return_shipping_cost: number;
  total_operational_loss: number;
  assumed_net_margin_pct: number;
  daily_trend: {
    date: string;
    total_orders: number;
    completed: number;
    cancelled: number;
    oos_cancelled: number;
    late_shipments: number;
    returns: number;
  }[];
  cancel_by_category: { category: string; count: number; share_pct: number; lost_sales: number }[];
  cancel_by_reason: { category: string; reason: string; count: number; rate_pct: number; lost_sales: number }[];
  recent_cancellations: {
    order_id: string;
    external_order_sn: string;
    order_date: string;
    channel: string;
    store_name: string;
    warehouse_name: string;
    product_name: string;
    sku: string;
    category: string;
    cancel_reason: string;
    cancelled_by: string;
    amount: number;
  }[];
  top_problem_skus: {
    sku: string;
    product_name: string;
    image_url: string;
    count: number;
    oos_count: number;
    return_count: number;
    available_stock: number;
    lost_sales: number;
  }[];
  top_return_skus: {
    sku: string;
    product_name: string;
    image_url: string;
    count: number;
    oos_count: number;
    return_count: number;
    available_stock: number;
    lost_sales: number;
  }[];
  urgent_orders: {
    order_id: string;
    external_order_sn: string;
    order_date: string;
    ship_by_at: string;
    order_status: string;
    channel: string;
    store_name: string;
    carrier: string;
    urgency: "CRITICAL" | "HIGH" | "MEDIUM";
    issue_label: string;
  }[];
  courier_performance: {
    carrier: string;
    total_orders: number;
    on_time_count: number;
    late_count: number;
    return_count: number;
    on_time_rate_pct: number;
  }[];
  channel_performance: {
    channel: string;
    total_orders: number;
    completed: number;
    cancelled: number;
    late_shipments: number;
    returns: number;
    cancel_rate_pct: number;
    late_rate_pct: number;
    return_rate_pct: number;
    sla_target_hours: number;
    sla_compliance_pct: number;
  }[];
  recommendations: {
    category: string;
    priority: "CRITICAL" | "HIGH" | "MEDIUM" | "LOW";
    title: string;
    problem: string;
    data: string;
    impact: string;
    action: string;
  }[];
  alerts: { priority: "CRITICAL" | "HIGH" | "MEDIUM" | "LOW"; title: string; message: string }[];
};

type SectionKey =
  | "overview"
  | "cancellations"
  | "cancel_analytics"
  | "stock"
  | "late_shipment"
  | "delivery"
  | "fulfillment"
  | "returns"
  | "sla"
  | "root_cause"
  | "financial"
  | "ai";

const SECTIONS: { key: SectionKey; label: string; icon: typeof Activity }[] = [
  { key: "overview", label: "Performance Overview", icon: Activity },
  { key: "cancellations", label: "Order Cancellation", icon: XCircle },
  { key: "cancel_analytics", label: "Cancellation Analytics", icon: BarChart3 },
  { key: "stock", label: "Stock Availability", icon: PackageX },
  { key: "late_shipment", label: "Late Shipment", icon: Clock },
  { key: "delivery", label: "Delivery Performance", icon: Truck },
  { key: "fulfillment", label: "Fulfillment Issues", icon: Wrench },
  { key: "returns", label: "Returns & Refunds", icon: RotateCcw },
  { key: "sla", label: "SLA & Compliance", icon: ShieldCheck },
  { key: "root_cause", label: "Root Cause Analysis", icon: ShieldAlert },
  { key: "financial", label: "Financial Impact", icon: DollarSign },
  { key: "ai", label: "AI Recommendations", icon: Sparkles },
];

export function OrderPerformanceView() {
  const { tr } = useLocale();
  const { activeStore, selectedStoreScope } = useSellerStores();
  const [section, setSection] = useState<SectionKey>("overview");
  const [dateRange, setDateRange] = useResponsiveDateRange("LAST_30_DAYS");
  const [channel, setChannel] = useState("ALL");
  const [status, setStatus] = useState("ALL");
  const [skuSearch, setSkuSearch] = useState("");
  const [cancelReasonFilter, setCancelReasonFilter] = useState("");
  const [cancelPage, setCancelPage] = useState(1);
  const pageSize = 15;

  const bounds = useMemo(() => dateRangeBounds(dateRange), [dateRange]);
  const storeParam =
    selectedStoreScope !== "ALL" && selectedStoreScope !== "NONE"
      ? activeStore?.id || selectedStoreScope
      : "";

  const query = useQuery({
    queryKey: [
      "insight-order-performance",
      bounds.from,
      bounds.to,
      channel,
      storeParam,
      status,
      skuSearch.trim(),
      cancelReasonFilter.trim(),
    ],
    queryFn: () =>
      api<OrderPerfReport>("/insight/order-performance", {
        query: {
          from: bounds.from,
          to: bounds.to,
          channel,
          ...(storeParam ? { store_id: storeParam } : {}),
          status,
          ...(skuSearch.trim() ? { sku: skuSearch.trim() } : {}),
          ...(cancelReasonFilter.trim() ? { cancel_reason: cancelReasonFilter.trim() } : {}),
        },
      }),
    staleTime: 30_000,
  });

  const data = query.data;
  const recentCancels = data?.recent_cancellations ?? [];
  const cancelTotalPages = Math.max(1, Math.ceil(recentCancels.length / pageSize));
  const safeCancelPage = Math.min(cancelPage, cancelTotalPages);
  const pagedCancels = recentCancels.slice((safeCancelPage - 1) * pageSize, safeCancelPage * pageSize);

  const months = useMemo(() => monthsOf([]), []);

  return (
    <div className="space-y-5 pb-10">
      <EnterprisePageHeader
        category={tr("insight.orderPerfCategory")}
        title={tr("insight.orderPerfTitle")}
        description={tr("insight.orderPerfDesc")}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <DateRangeSelect value={dateRange} onChange={setDateRange} months={months} />
            <button
              type="button"
              onClick={() => void query.refetch()}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
            >
              <RefreshCw className={cn("h-3.5 w-3.5", query.isFetching && "animate-spin")} />
              <span>Segarkan</span>
            </button>
          </div>
        }
      />

      {/* Filter Bar */}
      <section className="rounded-2xl border border-[#E6ECF5] bg-white p-3.5 shadow-2xs">
        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-5">
          <select
            value={channel}
            onChange={(e) => setChannel(e.target.value)}
            aria-label="Filter channel"
            className="h-9 rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] px-3 text-[12px] font-semibold text-[#0F172A] focus:border-[#007AFF] focus:bg-white focus:outline-none"
          >
            <option value="ALL">Semua Channel</option>
            <option value="SHOPEE">Shopee</option>
            <option value="TIKTOK_SHOP">TikTok Shop</option>
            <option value="TOKOPEDIA">Tokopedia</option>
            <option value="LAZADA">Lazada</option>
          </select>

          <select
            value={status}
            onChange={(e) => setStatus(e.target.value)}
            aria-label="Filter status pesanan"
            className="h-9 rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] px-3 text-[12px] font-semibold text-[#0F172A] focus:border-[#007AFF] focus:bg-white focus:outline-none"
          >
            <option value="ALL">Semua Status Pesanan</option>
            <option value="COMPLETED">Completed</option>
            <option value="CANCELLED">Cancelled</option>
            <option value="TO_RETURN">To Return</option>
            <option value="SHIPPED">Shipped</option>
            <option value="READY_TO_SHIP">Ready to Ship</option>
            <option value="PROCESSED">Processed</option>
          </select>

          <div className="relative">
            <Search className="pointer-events-none absolute top-2.5 left-3 h-3.5 w-3.5 text-[#94A3B8]" />
            <input
              type="search"
              value={skuSearch}
              onChange={(e) => setSkuSearch(e.target.value)}
              placeholder="Filter SKU / Nama Produk…"
              className="h-9 w-full rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] pr-3 pl-8 text-[12px] text-[#0F172A] focus:border-[#007AFF] focus:bg-white focus:outline-none"
            />
          </div>

          <input
            type="search"
            value={cancelReasonFilter}
            onChange={(e) => setCancelReasonFilter(e.target.value)}
            placeholder="Filter alasan pembatalan…"
            className="h-9 rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] px-3 text-[12px] text-[#0F172A] focus:border-[#007AFF] focus:bg-white focus:outline-none"
          />

          <div className="flex items-center justify-end text-[11px] text-[#64748B]">
            {data?.last_updated_at
              ? `Diperbarui: ${new Date(data.last_updated_at).toLocaleTimeString("id-ID")}`
              : "Memuat data…"}
          </div>
        </div>
      </section>

      {/* Active Alerts Strip */}
      {data && data.alerts.length > 0 && (
        <div className="grid grid-cols-1 gap-2.5 md:grid-cols-2">
          {data.alerts.map((al, i) => (
            <div
              key={i}
              className={cn(
                "flex items-start gap-2.5 rounded-xl border px-3.5 py-2.5 text-[12px]",
                al.priority === "CRITICAL"
                  ? "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]"
                  : "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]",
              )}
            >
              <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
              <div>
                <span className="font-bold">{al.title}:</span> {al.message}
              </div>
            </div>
          ))}
        </div>
      )}

      {/* 12-Section Navigation Tabs */}
      <div className="flex flex-wrap gap-1.5 rounded-2xl border border-[#E6ECF5] bg-white p-1.5 shadow-2xs">
        {SECTIONS.map(({ key, label, icon: Icon }) => (
          <button
            key={key}
            type="button"
            onClick={() => setSection(key)}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-xl px-3 py-1.5 text-[12px] font-semibold transition",
              section === key
                ? "bg-[#0F172A] text-white shadow-2xs"
                : "text-[#475569] hover:bg-[#F1F5F9] hover:text-[#0F172A]",
            )}
          >
            <Icon className="h-3.5 w-3.5" />
            <span>{label}</span>
          </button>
        ))}
      </div>

      {query.isLoading ? (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-12 text-center text-[13px] text-[#64748B]">
          Memuat data Order Health Performance…
        </div>
      ) : !data ? (
        <div className="rounded-2xl border border-[#FECACA] bg-[#FEF2F2] p-6 text-center text-[13px] font-semibold text-[#B91C1C]">
          Gagal memuat data Order Health Performance.
        </div>
      ) : (
        <>
          {/* 1. PERFORMANCE OVERVIEW */}
          {section === "overview" && (
            <div className="space-y-5">
              <div className="grid grid-cols-2 gap-3 md:grid-cols-4 xl:grid-cols-6">
                <StatCard label="Total Orders" value={formatNumber(data.total_orders)} />
                <StatCard label="Completed Orders" value={formatNumber(data.completed_orders)} tone="healthy" />
                <StatCard
                  label="Cancellation Rate"
                  value={`${data.cancellation_rate_pct.toFixed(1)}%`}
                  sub={`${formatNumber(data.cancellation_count)} batal`}
                  tone={data.cancellation_rate_pct >= 5 ? "critical" : data.cancellation_rate_pct >= 2 ? "warning" : "healthy"}
                />
                <StatCard
                  label="Batal Stok Habis (OOS)"
                  value={formatNumber(data.oos_cancellations)}
                  sub={`Terlambat: ${formatNumber(data.late_cancellations)}`}
                  tone={data.oos_cancellations > 0 ? "critical" : "healthy"}
                />
                <StatCard
                  label="On-Time Shipment"
                  value={`${data.on_time_shipment_rate_pct.toFixed(1)}%`}
                  sub={`Late: ${data.late_shipment_rate_pct.toFixed(1)}%`}
                  tone={data.on_time_shipment_rate_pct >= 95 ? "healthy" : data.on_time_shipment_rate_pct >= 88 ? "warning" : "critical"}
                />
                <StatCard
                  label="Return & Refund"
                  value={`${data.return_rate_pct.toFixed(1)}%`}
                  sub={`${formatNumber(data.return_count)} retur · ${data.sla_breach_count} SLA breach`}
                  tone={data.return_rate_pct >= 3 ? "critical" : data.return_rate_pct >= 1.5 ? "warning" : "healthy"}
                />
              </div>

              <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
                <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 lg:col-span-8">
                  <h3 className="mb-3 text-[14px] font-bold text-[#0F172A]">
                    Tren Harian: Total Pesanan, Pembatalan, Keterlambatan &amp; Retur
                  </h3>
                  <div className="h-64 w-full">
                    <ResponsiveContainer width="100%" height="100%">
                      <LineChart data={data.daily_trend}>
                        <CartesianGrid strokeDasharray="3 3" stroke="#E2E8F0" />
                        <XAxis dataKey="date" tick={{ fontSize: 10.5, fill: "#64748B" }} />
                        <YAxis tick={{ fontSize: 10.5, fill: "#64748B" }} />
                        <Tooltip />
                        <Line type="monotone" dataKey="total_orders" name="Total Orders" stroke="#007AFF" strokeWidth={2} dot={false} />
                        <Line type="monotone" dataKey="cancelled" name="Cancelled" stroke="#DC2626" strokeWidth={2} dot={false} />
                        <Line type="monotone" dataKey="late_shipments" name="Late Shipment" stroke="#F59E0B" strokeWidth={2} dot={false} />
                        <Line type="monotone" dataKey="returns" name="Returns" stroke="#8B5CF6" strokeWidth={2} dot={false} />
                      </LineChart>
                    </ResponsiveContainer>
                  </div>
                </section>

                <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 lg:col-span-4">
                  <h3 className="mb-3 text-[14px] font-bold text-[#0F172A]">Ringkasan Kategori Pembatalan</h3>
                  <div className="space-y-2.5">
                    {data.cancel_by_category.length === 0 ? (
                      <p className="text-[12px] text-[#64748B]">Tidak ada pembatalan pada periode ini.</p>
                    ) : (
                      data.cancel_by_category.map((c) => (
                        <div key={c.category} className="rounded-xl border border-[#EEF2F6] bg-[#FAFBFD] px-3 py-2.5">
                          <div className="flex items-center justify-between text-[12px] font-bold text-[#0F172A]">
                            <span>{c.category}</span>
                            <span className="font-mono text-[#DC2626]">
                              {formatNumber(c.count)} ({c.share_pct.toFixed(1)}%)
                            </span>
                          </div>
                          <p className="mt-0.5 font-mono text-[11px] text-[#64748B]">
                            Lost Sales: {formatIDR(c.lost_sales)}
                          </p>
                        </div>
                      ))
                    )}
                  </div>
                </section>
              </div>
            </div>
          )}

          {/* 2. ORDER CANCELLATION */}
          {section === "cancellations" && (
            <div className="space-y-5">
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                <StatCard label="Total Pembatalan" value={formatNumber(data.cancellation_count)} sub={`${data.cancellation_rate_pct.toFixed(1)}% dari total`} tone="critical" />
                <StatCard label="Seller Fault" value={formatNumber(data.seller_fault_cancels)} sub="Stok habis / terlambat / ditolak" tone="critical" />
                <StatCard label="Batal Stok Habis (OOS)" value={formatNumber(data.oos_cancellations)} tone="warning" />
                <StatCard label="Batal Terlambat Kirim" value={formatNumber(data.late_cancellations)} tone="warning" />
              </div>

              <section className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white">
                <div className="border-b border-[#EEF2F6] px-5 py-3.5">
                  <h3 className="text-[14px] font-bold text-[#0F172A]">
                    Daftar Pesanan Dibatalkan ({formatNumber(recentCancels.length)})
                  </h3>
                  <p className="text-[11.5px] text-[#64748B]">
                    Menggunakan alasan pembatalan resmi dari marketplace (`cancel_reason` &amp; `cancelled_by`).
                  </p>
                </div>
                <table className="stack-table w-full table-fixed border-collapse text-left text-[12px]">
                  <thead className="border-b border-[#EEF2F6] bg-[#F8FAFC] text-[10.5px] font-bold uppercase text-[#64748B]">
                    <tr>
                      <th className="w-[22%] px-4 py-2.5">Pesanan / Store</th>
                      <th className="w-[26%] px-3 py-2.5">Produk / SKU</th>
                      <th className="w-[16%] px-3 py-2.5">Kategori</th>
                      <th className="w-[24%] px-3 py-2.5">Alasan Resmi</th>
                      <th className="w-[12%] px-4 py-2.5 text-right">Nilai</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#F1F5F9]">
                    {pagedCancels.length === 0 ? (
                      <tr>
                        <td colSpan={5} className="px-4 py-8 text-center text-[#64748B]">
                          Tidak ada pesanan dibatalkan pada filter ini.
                        </td>
                      </tr>
                    ) : (
                      pagedCancels.map((r) => (
                        <tr key={r.order_id} className="hover:bg-[#F8FAFC]">
                          <td className="px-4 py-2.5">
                            <p className="truncate font-mono font-bold text-[#0F172A]">{r.external_order_sn}</p>
                            <p className="truncate text-[11px] text-[#64748B]">
                              {r.order_date} · {r.channel} · {r.store_name || "—"}
                            </p>
                          </td>
                          <td className="px-3 py-2.5">
                            <p className="truncate font-semibold text-[#0F172A]">{r.product_name || "—"}</p>
                            <p className="truncate font-mono text-[10.5px] text-[#64748B]">{r.sku || "—"}</p>
                          </td>
                          <td className="px-3 py-2.5">
                            <span
                              className={cn(
                                "inline-flex rounded-md px-2 py-0.5 text-[10.5px] font-bold",
                                r.category === "Seller Fault"
                                  ? "bg-[#FEF2F2] text-[#DC2626]"
                                  : r.category === "Buyer Request"
                                    ? "bg-[#EFF6FF] text-[#007AFF]"
                                    : "bg-[#FFFBEB] text-[#B45309]",
                              )}
                            >
                              {r.category}
                            </span>
                          </td>
                          <td className="px-3 py-2.5 text-[11.5px] text-[#334155]">
                            <p className="line-clamp-2">{r.cancel_reason}</p>
                          </td>
                          <td className="px-4 py-2.5 text-right font-mono font-semibold text-[#0F172A]">
                            {formatIDR(r.amount)}
                          </td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
                {cancelTotalPages > 1 && (
                  <div className="flex items-center justify-between border-t border-[#EEF2F6] bg-[#FAFBFD] px-5 py-2.5 text-[12px] text-[#64748B]">
                    <span>
                      Hal. {safeCancelPage} / {cancelTotalPages}
                    </span>
                    <div className="flex gap-1.5">
                      <button
                        type="button"
                        disabled={safeCancelPage <= 1}
                        onClick={() => setCancelPage((p) => Math.max(1, p - 1))}
                        className="h-7 rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-[11.5px] font-semibold disabled:opacity-40"
                      >
                        Sebelumnya
                      </button>
                      <button
                        type="button"
                        disabled={safeCancelPage >= cancelTotalPages}
                        onClick={() => setCancelPage((p) => Math.min(cancelTotalPages, p + 1))}
                        className="h-7 rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-[11.5px] font-semibold disabled:opacity-40"
                      >
                        Berikutnya
                      </button>
                    </div>
                  </div>
                )}
              </section>
            </div>
          )}

          {/* 3. CANCELLATION ANALYTICS */}
          {section === "cancel_analytics" && (
            <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
              <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 lg:col-span-5">
                <h3 className="mb-3 text-[14px] font-bold text-[#0F172A]">Pembatalan per Kategori</h3>
                <div className="h-64 w-full">
                  <ResponsiveContainer width="100%" height="100%">
                    <BarChart data={data.cancel_by_category} layout="vertical">
                      <CartesianGrid strokeDasharray="3 3" stroke="#E2E8F0" />
                      <XAxis type="number" tick={{ fontSize: 11 }} />
                      <YAxis dataKey="category" type="category" width={120} tick={{ fontSize: 11 }} />
                      <Tooltip />
                      <Bar dataKey="count" name="Jumlah Batal" fill="#DC2626" radius={[0, 6, 6, 0]} />
                    </BarChart>
                  </ResponsiveContainer>
                </div>
              </section>
              <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 lg:col-span-7">
                <h3 className="mb-3 text-[14px] font-bold text-[#0F172A]">Rincian Alasan Pembatalan Terbanyak</h3>
                <table className="stack-table w-full border-collapse text-left text-[12px]">
                  <thead className="border-b border-[#EEF2F6] text-[10.5px] font-bold uppercase text-[#64748B]">
                    <tr>
                      <th className="py-2">Alasan</th>
                      <th className="py-2">Kategori</th>
                      <th className="py-2 text-right">Jumlah</th>
                      <th className="py-2 text-right">Rate</th>
                      <th className="py-2 text-right">Lost Sales</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#F1F5F9]">
                    {data.cancel_by_reason.map((r, i) => (
                      <tr key={i}>
                        <td className="py-2 pr-2 font-semibold text-[#0F172A]">{r.reason}</td>
                        <td className="py-2 pr-2 text-[#64748B]">{r.category}</td>
                        <td className="py-2 text-right font-mono font-bold text-[#DC2626]">{formatNumber(r.count)}</td>
                        <td className="py-2 text-right font-mono text-[#64748B]">{r.rate_pct.toFixed(2)}%</td>
                        <td className="py-2 text-right font-mono font-semibold text-[#0F172A]">{formatIDRCompact(r.lost_sales)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </section>
            </div>
          )}

          {/* 4. STOCK AVAILABILITY */}
          {section === "stock" && (
            <div className="space-y-5">
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                <StatCard label="Out of Stock Orders" value={formatNumber(data.oos_cancellations)} tone={data.oos_cancellations > 0 ? "critical" : "healthy"} />
                <StatCard label="SKU Stok 0 (Habis)" value={formatNumber(data.zero_stock_sku_count)} tone={data.zero_stock_sku_count > 0 ? "warning" : "healthy"} />
                <StatCard label="Low Stock SKU" value={formatNumber(data.low_stock_sku_count)} tone="warning" />
                <StatCard label="Negative Stock SKU" value={formatNumber(data.negative_stock_sku_count)} tone={data.negative_stock_sku_count > 0 ? "critical" : "healthy"} />
              </div>

              <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
                <h3 className="mb-3 text-[14px] font-bold text-[#0F172A]">SKU Paling Sering Menyebabkan Pembatalan</h3>
                <table className="stack-table w-full border-collapse text-left text-[12px]">
                  <thead className="border-b border-[#EEF2F6] text-[10.5px] font-bold uppercase text-[#64748B]">
                    <tr>
                      <th className="py-2">Produk / SKU</th>
                      <th className="py-2 text-right">Total Batal</th>
                      <th className="py-2 text-right">Batal OOS</th>
                      <th className="py-2 text-right">Stok Tersedia</th>
                      <th className="py-2 text-right">Lost Sales</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#F1F5F9]">
                    {data.top_problem_skus.map((s) => (
                      <tr key={s.sku}>
                        <td className="py-2.5 pr-3">
                          <p className="font-bold text-[#0F172A]">{s.product_name || s.sku}</p>
                          <p className="font-mono text-[11px] text-[#64748B]">{s.sku}</p>
                        </td>
                        <td className="py-2.5 text-right font-mono font-bold text-[#DC2626]">{formatNumber(s.count)}</td>
                        <td className="py-2.5 text-right font-mono text-[#B45309]">{formatNumber(s.oos_count)}</td>
                        <td className="py-2.5 text-right font-mono font-semibold text-[#0F172A]">{formatNumber(s.available_stock)}</td>
                        <td className="py-2.5 text-right font-mono font-semibold text-[#0F172A]">{formatIDR(s.lost_sales)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </section>
            </div>
          )}

          {/* 5. LATE SHIPMENT */}
          {section === "late_shipment" && (
            <div className="space-y-5">
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                <StatCard label="Total Late Shipment" value={formatNumber(data.late_shipment_count)} tone={data.late_shipment_count > 0 ? "critical" : "healthy"} />
                <StatCard label="Late Shipment Rate" value={`${data.late_shipment_rate_pct.toFixed(1)}%`} tone={data.late_shipment_rate_pct >= 5 ? "critical" : "healthy"} />
                <StatCard
                  label="Avg Processing Time"
                  value={data.avg_processing_hours != null ? `${data.avg_processing_hours.toFixed(1)} jam` : "Not Available"}
                />
                <StatCard label="SLA Breach Count" value={formatNumber(data.sla_breach_count)} tone={data.sla_breach_count > 0 ? "critical" : "healthy"} />
              </div>

              <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
                <h3 className="mb-3 text-[14px] font-bold text-[#0F172A]">
                  Pesanan Mendesak (Mendekati / Melewati Batas Pengiriman)
                </h3>
                {data.urgent_orders.length === 0 ? (
                  <p className="text-[12.5px] text-[#059669]">
                    Tidak ada pesanan aktif yang mendekati atau melewati batas kirim saat ini.
                  </p>
                ) : (
                  <table className="stack-table w-full border-collapse text-left text-[12px]">
                    <thead className="border-b border-[#EEF2F6] text-[10.5px] font-bold uppercase text-[#64748B]">
                      <tr>
                        <th className="py-2">Pesanan</th>
                        <th className="py-2">Channel / Store</th>
                        <th className="py-2">Batas Kirim</th>
                        <th className="py-2">Status</th>
                        <th className="py-2 text-right">Urgensi</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-[#F1F5F9]">
                      {data.urgent_orders.map((u) => (
                        <tr key={u.order_id}>
                          <td className="py-2 font-mono font-bold text-[#0F172A]">{u.external_order_sn}</td>
                          <td className="py-2 text-[#475569]">{u.channel} · {u.store_name || "—"}</td>
                          <td className="py-2 font-mono text-[#DC2626]">{u.ship_by_at}</td>
                          <td className="py-2 text-[#334155]">{u.issue_label}</td>
                          <td className="py-2 text-right">
                            <span className={cn("rounded-md px-2 py-0.5 text-[10.5px] font-bold", u.urgency === "CRITICAL" ? "bg-[#FEF2F2] text-[#DC2626]" : "bg-[#FFFBEB] text-[#B45309]")}>
                              {u.urgency}
                            </span>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </section>
            </div>
          )}

          {/* 6. DELIVERY PERFORMANCE */}
          {section === "delivery" && (
            <div className="space-y-5">
              <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
                <h3 className="mb-3 text-[14px] font-bold text-[#0F172A]">Performa Ekspedisi (Courier Performance)</h3>
                {data.courier_performance.length === 0 ? (
                  <p className="text-[12.5px] text-[#64748B]">Data ekspedisi belum tersedia pada periode ini (Not Available).</p>
                ) : (
                  <table className="stack-table w-full border-collapse text-left text-[12px]">
                    <thead className="border-b border-[#EEF2F6] text-[10.5px] font-bold uppercase text-[#64748B]">
                      <tr>
                        <th className="py-2">Ekspedisi</th>
                        <th className="py-2 text-right">Total Pesanan</th>
                        <th className="py-2 text-right">On-Time</th>
                        <th className="py-2 text-right">Terlambat</th>
                        <th className="py-2 text-right">Retur</th>
                        <th className="py-2 text-right">On-Time Rate</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-[#F1F5F9]">
                      {data.courier_performance.map((c) => (
                        <tr key={c.carrier}>
                          <td className="py-2.5 font-bold text-[#0F172A]">{c.carrier}</td>
                          <td className="py-2.5 text-right font-mono">{formatNumber(c.total_orders)}</td>
                          <td className="py-2.5 text-right font-mono text-[#059669]">{formatNumber(c.on_time_count)}</td>
                          <td className="py-2.5 text-right font-mono text-[#DC2626]">{formatNumber(c.late_count)}</td>
                          <td className="py-2.5 text-right font-mono text-[#B45309]">{formatNumber(c.return_count)}</td>
                          <td className="py-2.5 text-right font-mono font-bold text-[#0F172A]">{c.on_time_rate_pct.toFixed(1)}%</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </section>
            </div>
          )}

          {/* 7. FULFILLMENT ISSUES */}
          {section === "fulfillment" && (
            <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
              <h3 className="text-[14px] font-bold text-[#0F172A]">Fulfillment Issues &amp; Kesalahan Operasional</h3>
              <p className="mt-1 text-[12px] text-[#64748B]">
                Indikator tingkat gagal pemenuhan pesanan (Failed Fulfillment Rate: <strong>{data.failed_fulfillment_rate_pct.toFixed(1)}%</strong>).
              </p>
              <div className="mt-4 grid grid-cols-2 gap-3 sm:grid-cols-4">
                <StatCard label="Failed Fulfillment Rate" value={`${data.failed_fulfillment_rate_pct.toFixed(1)}%`} tone={data.failed_fulfillment_rate_pct >= 5 ? "critical" : "healthy"} />
                <StatCard label="Picking Error Log" value="Not Available" sub="Butuh scan WMS" />
                <StatCard label="Packing Error Log" value="Not Available" sub="Butuh scan WMS" />
                <StatCard label="Operator Error Log" value="Not Available" sub="Butuh log operator" />
              </div>
            </section>
          )}

          {/* 8. RETURNS & REFUNDS */}
          {section === "returns" && (
            <div className="space-y-5">
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                <StatCard label="Return Count" value={formatNumber(data.return_count)} sub={`${data.return_rate_pct.toFixed(1)}%`} tone={data.return_rate_pct >= 3 ? "critical" : "healthy"} />
                <StatCard label="Refund Count" value={formatNumber(data.refund_count)} sub={`${data.refund_rate_pct.toFixed(1)}%`} />
                <StatCard label="Refund Amount" value={formatIDR(data.refund_amount)} tone="critical" />
                <StatCard label="Ongkir Retur" value={formatIDR(data.return_shipping_cost)} tone="warning" />
              </div>

              <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
                <h3 className="mb-3 text-[14px] font-bold text-[#0F172A]">Produk / SKU dengan Retur Tertinggi</h3>
                {data.top_return_skus.length === 0 ? (
                  <p className="text-[12.5px] text-[#64748B]">Tidak ada retur tercatat pada periode ini.</p>
                ) : (
                  <table className="stack-table w-full border-collapse text-left text-[12px]">
                    <thead className="border-b border-[#EEF2F6] text-[10.5px] font-bold uppercase text-[#64748B]">
                      <tr>
                        <th className="py-2">Produk / SKU</th>
                        <th className="py-2 text-right">Jumlah Retur</th>
                        <th className="py-2 text-right">Stok Tersedia</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-[#F1F5F9]">
                      {data.top_return_skus.map((s) => (
                        <tr key={s.sku}>
                          <td className="py-2.5">
                            <p className="font-bold text-[#0F172A]">{s.product_name || s.sku}</p>
                            <p className="font-mono text-[11px] text-[#64748B]">{s.sku}</p>
                          </td>
                          <td className="py-2.5 text-right font-mono font-bold text-[#DC2626]">{formatNumber(s.return_count)}</td>
                          <td className="py-2.5 text-right font-mono">{formatNumber(s.available_stock)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </section>
            </div>
          )}

          {/* 9. SLA & COMPLIANCE */}
          {section === "sla" && (
            <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
              <h3 className="mb-1 text-[14px] font-bold text-[#0F172A]">Kepatuhan SLA per Marketplace</h3>
              <p className="mb-4 text-[12px] text-[#64748B]">
                Setiap marketplace memiliki target SLA pengiriman masing-masing (tidak disamaratakan).
              </p>
              <table className="stack-table w-full border-collapse text-left text-[12px]">
                <thead className="border-b border-[#EEF2F6] text-[10.5px] font-bold uppercase text-[#64748B]">
                  <tr>
                    <th className="py-2">Channel</th>
                    <th className="py-2 text-right">Target SLA</th>
                    <th className="py-2 text-right">Total Orders</th>
                    <th className="py-2 text-right">Cancel Rate</th>
                    <th className="py-2 text-right">Late Rate</th>
                    <th className="py-2 text-right">SLA Compliance</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#F1F5F9]">
                  {data.channel_performance.map((ch) => (
                    <tr key={ch.channel}>
                      <td className="py-2.5 font-bold text-[#0F172A]">{ch.channel}</td>
                      <td className="py-2.5 text-right font-mono text-[#64748B]">{ch.sla_target_hours} jam</td>
                      <td className="py-2.5 text-right font-mono">{formatNumber(ch.total_orders)}</td>
                      <td className="py-2.5 text-right font-mono text-[#DC2626]">{ch.cancel_rate_pct.toFixed(1)}%</td>
                      <td className="py-2.5 text-right font-mono text-[#B45309]">{ch.late_rate_pct.toFixed(1)}%</td>
                      <td className="py-2.5 text-right font-mono font-bold text-[#059669]">{ch.sla_compliance_pct.toFixed(1)}%</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </section>
          )}

          {/* 10. ROOT CAUSE ANALYSIS */}
          {section === "root_cause" && (
            <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
              <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
                <h3 className="mb-3 text-[14px] font-bold text-[#0F172A]">Top Penyebab Pembatalan</h3>
                <div className="space-y-2">
                  {data.cancel_by_reason.slice(0, 6).map((r, i) => (
                    <div key={i} className="flex items-center justify-between rounded-xl border border-[#EEF2F6] px-3 py-2 text-[12px]">
                      <span className="font-semibold text-[#0F172A]">{r.reason}</span>
                      <span className="font-mono font-bold text-[#DC2626]">{formatNumber(r.count)} pesanan</span>
                    </div>
                  ))}
                </div>
              </section>
              <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
                <h3 className="mb-3 text-[14px] font-bold text-[#0F172A]">Top SKU Bermasalah (Batal &amp; Retur)</h3>
                <div className="space-y-2">
                  {data.top_problem_skus.slice(0, 6).map((s) => (
                    <div key={s.sku} className="flex items-center justify-between rounded-xl border border-[#EEF2F6] px-3 py-2 text-[12px]">
                      <div className="min-w-0 pr-2">
                        <p className="truncate font-semibold text-[#0F172A]">{s.product_name || s.sku}</p>
                        <p className="font-mono text-[10.5px] text-[#64748B]">{s.sku}</p>
                      </div>
                      <span className="shrink-0 font-mono font-bold text-[#DC2626]">{formatNumber(s.count)} batal</span>
                    </div>
                  ))}
                </div>
              </section>
            </div>
          )}

          {/* 11. FINANCIAL IMPACT */}
          {section === "financial" && (
            <div className="space-y-4">
              <div className="grid grid-cols-2 gap-3 lg:grid-cols-5">
                <StatCard label="Lost Sales (Aktual)" value={formatIDR(data.lost_sales_cancellation)} sub="Omzet batal (bukan laba)" tone="warning" />
                <StatCard
                  label="Est. Lost Profit"
                  value={formatIDR(data.estimated_lost_profit)}
                  sub={`Estimasi margin ${data.assumed_net_margin_pct}%`}
                  tone="critical"
                />
                <StatCard label="Refund Amount (Aktual)" value={formatIDR(data.refund_amount)} tone="critical" />
                <StatCard label="Ongkir Retur (Aktual)" value={formatIDR(data.return_shipping_cost)} tone="warning" />
                <StatCard label="Est. Operational Loss" value={formatIDR(data.total_operational_loss)} sub="Est. Lost Profit + Ongkir Retur" tone="critical" />
              </div>
              <p className="rounded-xl border border-[#BAE6FD] bg-[#F0F9FF] px-4 py-3 text-[12px] text-[#0C4A6E]">
                <strong>Prinsip Akuntansi:</strong> Nilai <em>Lost Sales</em> dipisahkan dari <em>Estimated Lost Profit</em> agar omzet yang hilang tidak dianggap sebagai kerugian laba penuh.
              </p>
            </div>
          )}

          {/* 12. AI RECOMMENDATIONS */}
          {section === "ai" && (
            <div className="space-y-3">
              {data.recommendations.length === 0 ? (
                <div className="flex items-center gap-2 rounded-2xl border border-[#A7F3D0] bg-[#ECFDF5] p-5 text-[13px] font-semibold text-[#065F46]">
                  <CheckCircle2 className="h-5 w-5" />
                  <span>Performa operasional pesanan sehat pada periode ini — belum ada isu kritikal yang memerlukan intervensi mendesak.</span>
                </div>
              ) : (
                data.recommendations.map((rec, i) => (
                  <div key={i} className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-2xs">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <h3 className="text-[14px] font-bold text-[#0F172A]">{rec.title}</h3>
                      <span
                        className={cn(
                          "rounded-md px-2 py-0.5 text-[10.5px] font-bold",
                          rec.priority === "CRITICAL"
                            ? "bg-[#FEF2F2] text-[#DC2626]"
                            : rec.priority === "HIGH"
                              ? "bg-[#FFFBEB] text-[#B45309]"
                              : "bg-[#EFF6FF] text-[#007AFF]",
                        )}
                      >
                        {rec.priority}
                      </span>
                    </div>
                    <dl className="mt-3 grid grid-cols-1 gap-2 text-[12px] sm:grid-cols-2">
                      <div>
                        <dt className="font-semibold text-[#64748B]">Masalah</dt>
                        <dd className="text-[#0F172A]">{rec.problem}</dd>
                      </div>
                      <div>
                        <dt className="font-semibold text-[#64748B]">Data Pendukung</dt>
                        <dd className="text-[#0F172A]">{rec.data}</dd>
                      </div>
                      <div>
                        <dt className="font-semibold text-[#64748B]">Dampak Bisnis</dt>
                        <dd className="text-[#0F172A]">{rec.impact}</dd>
                      </div>
                      <div>
                        <dt className="font-semibold text-[#059669]">Tindakan Disarankan</dt>
                        <dd className="font-semibold text-[#065F46]">{rec.action}</dd>
                      </div>
                    </dl>
                  </div>
                ))
              )}
            </div>
          )}
        </>
      )}
    </div>
  );
}

function StatCard({
  label,
  value,
  sub,
  tone,
}: {
  label: string;
  value: string;
  sub?: string;
  tone?: "healthy" | "warning" | "critical";
}) {
  return (
    <div className="rounded-2xl border border-[#E6ECF5] bg-white px-4 py-3.5 shadow-2xs">
      <p className="text-[11px] font-semibold text-[#64748B]">{label}</p>
      <p
        className={cn(
          "mt-1 font-mono text-[17px] font-extrabold tabular-nums",
          tone === "healthy"
            ? "text-[#059669]"
            : tone === "warning"
              ? "text-[#D97706]"
              : tone === "critical"
                ? "text-[#DC2626]"
                : "text-[#0F172A]",
        )}
      >
        {value}
      </p>
      {sub && <p className="mt-0.5 text-[11px] text-[#64748B]">{sub}</p>}
    </div>
  );
}
