"use client";

import { useQuery } from "@tanstack/react-query";
import {
  ArrowRight,
  Calculator,
  ClipboardList,
  Clock,
  FileSpreadsheet,
  Plug,
  ShoppingBag,
  Store,
  TrendingUp,
  Users,
} from "lucide-react";
import Link from "next/link";
import { useMemo, useState } from "react";
import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import {
  dateRangeBounds,
  DateRangeSelect,
  type DateRangeValue,
} from "@/components/enterprise/date-range-filter";
import {
  EnterprisePageHeader,
  EnterpriseStatusBadge,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { api, errorMessage } from "@/lib/api/client";
import { useSession } from "@/lib/auth/session";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

type ChannelPerformanceRow = {
  channel_code: string;
  channel_label: string;
  category: "MARKETPLACE" | "POS" | string;
  orders: number;
  units: number;
  net_sales: number;
  channel_fees: number;
  share_pct: number;
};

type DailyCommercePoint = {
  date: string;
  marketplace_sales: number;
  offline_sales: number;
  total_orders: number;
};

type RecentSalesLedgerRow = {
  order_id: string;
  external_order_sn: string;
  order_date: string;
  store_code: string;
  store_name: string;
  channel_code: string;
  channel_label: string;
  channel_category: string;
  customer_name: string;
  payment_method: string;
  order_status: string;
  settlement_status: string;
  buyer_paid_amount: number;
};

type CommerceOverview = {
  from: string;
  to: string;
  days: number;
  available_months: string[];
  total_orders: number;
  total_units: number;
  gross_sales: number;
  net_sales: number;
  avg_order_value: number;
  marketplace_orders: number;
  marketplace_units: number;
  marketplace_net_sales: number;
  offline_orders: number;
  offline_units: number;
  offline_net_sales: number;
  pending_tempo_orders: number;
  pending_tempo_amount: number;
  active_stores_count: number;
  connected_channels_count: number;
  customers_count: number;
  channel_breakdown: ChannelPerformanceRow[];
  daily_trend: DailyCommercePoint[];
  recent_orders: RecentSalesLedgerRow[];
};

export default function CommerceOverviewPage() {
  const { tr } = useLocale();
  const me = useSession();
  const { activeStore, selectedStoreScope, visibleStores, canViewAllStores } = useSellerStores();
  const [dateRange, setDateRange] = useState<DateRangeValue>("LAST_30_DAYS");
  const bounds = useMemo(() => dateRangeBounds(dateRange), [dateRange]);

  const storeParam =
    selectedStoreScope === "NONE"
      ? "00000000-0000-0000-0000-000000000000"
      : selectedStoreScope !== "ALL"
        ? activeStore?.id || selectedStoreScope
        : undefined;

  const query = useQuery({
    queryKey: ["provio-commerce-overview", me.user_id, selectedStoreScope, bounds.from, bounds.to],
    queryFn: () =>
      api<CommerceOverview>("/commerce/overview", {
        query: {
          from: bounds.from,
          to: bounds.to,
          store_id: storeParam,
        },
      }),
    enabled: selectedStoreScope !== "NONE",
  });

  const ov = query.data;
  const storeScopeLabel =
    selectedStoreScope === "NONE"
      ? tr("commerce.noStoreAccess")
      : activeStore
        ? `${activeStore.storeCode} · ${activeStore.storeName}`
        : !canViewAllStores
          ? tr("commerce.allAllowedStores", { count: visibleStores.length })
          : tr("commerce.allSellerStores", { count: visibleStores.length });

  const mpSharePct =
    (ov?.net_sales ?? 0) > 0 ? (((ov?.marketplace_net_sales ?? 0) / (ov?.net_sales ?? 1)) * 100).toFixed(1) : "0.0";
  const offSharePct =
    (ov?.net_sales ?? 0) > 0 ? (((ov?.offline_net_sales ?? 0) / (ov?.net_sales ?? 1)) * 100).toFixed(1) : "0.0";

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={tr("commerce.overviewCategory")}
        title={tr("commerce.overviewTitle")}
        description={tr("commerce.overviewDesc")}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <span className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#FED7AA] bg-[#FFF7ED] px-3 text-[12px] font-semibold text-[#C2410C]">
              <Store className="h-3.5 w-3.5" />
              <span>{storeScopeLabel}</span>
            </span>
            <DateRangeSelect value={dateRange} onChange={setDateRange} months={ov?.available_months ?? []} />
            <Link
              href="/commerce/pos"
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#EA580C] px-3.5 text-[12.5px] font-semibold text-white hover:bg-[#C2410C]"
            >
              <Calculator className="h-4 w-4" />
              <span>{tr("commerce.openPosBtn")}</span>
            </Link>
          </div>
        }
      />

      {query.isError && (
        <div className="rounded-2xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[13px] font-medium text-[#B91C1C]">
          {tr("commerce.loadError")} {errorMessage(query.error)}
        </div>
      )}

      {/* 6 Executive KPIs (3x2 Grid) */}
      <section className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-3">
        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs">
          <div>
            <div className="flex items-center justify-between gap-3">
              <p className="text-[12.5px] font-semibold text-[#475569]">{tr("commerce.totalNetSales")}</p>
              <span className="flex h-9 w-9 items-center justify-center rounded-xl border border-[#FED7AA] bg-[#FFF7ED] text-[#EA580C]">
                <TrendingUp className="h-4 w-4" />
              </span>
            </div>
            <div className="mt-2 flex flex-wrap items-baseline gap-2">
              <p className="font-mono text-[24px] font-extrabold tracking-[-0.02em] text-[#0F172A] tabular-nums">
                {formatIDRCompact(ov?.net_sales ?? 0)}
              </p>
              <span className="font-mono text-[11.5px] text-[#94A3B8] tabular-nums">{formatIDR(ov?.net_sales ?? 0)}</span>
            </div>
          </div>
          <div className="mt-3 flex items-center gap-2 border-t border-[#F1F5F9] pt-2.5 text-[12px] text-[#64748B]">
            <strong className="font-semibold text-[#334155] tabular-nums">{tr("commerce.ordersCountLabel", { count: formatNumber(ov?.total_orders ?? 0) })}</strong>
            <span className="text-[#CBD5E1]">•</span>
            <span className="tabular-nums">{tr("commerce.unitsSoldLabel", { count: formatNumber(ov?.total_units ?? 0) })}</span>
          </div>
        </div>

        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs">
          <div>
            <div className="flex items-center justify-between gap-3">
              <p className="text-[12.5px] font-semibold text-[#475569]">{tr("commerce.mpOnlineSales")}</p>
              <span className="flex h-9 w-9 items-center justify-center rounded-xl border border-[#BAE6FD] bg-[#F0F9FF] text-[#0284C7]">
                <ShoppingBag className="h-4 w-4" />
              </span>
            </div>
            <div className="mt-2 flex flex-wrap items-center gap-2">
              <p className="font-mono text-[24px] font-extrabold tracking-[-0.02em] text-[#0F172A] tabular-nums">
                {formatIDRCompact(ov?.marketplace_net_sales ?? 0)}
              </p>
              <span className="rounded-md border border-[#BAE6FD] bg-[#F0F9FF] px-2 py-0.5 font-mono text-[11px] font-bold text-[#0369A1]">
                {tr("commerce.sharePctLabel", { pct: mpSharePct })}
              </span>
            </div>
          </div>
          <div className="mt-3 flex items-center justify-between border-t border-[#F1F5F9] pt-2.5 text-[12px] text-[#64748B]">
            <span>{tr("commerce.mpOrdersCount", { count: formatNumber(ov?.marketplace_orders ?? 0) })}</span>
            <span className="font-mono text-[11px] text-[#94A3B8]">{formatNumber(ov?.marketplace_units ?? 0)} unit</span>
          </div>
        </div>

        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs">
          <div>
            <div className="flex items-center justify-between gap-3">
              <p className="text-[12.5px] font-semibold text-[#475569]">{tr("commerce.offlinePosSales")}</p>
              <span className="flex h-9 w-9 items-center justify-center rounded-xl border border-[#A7F3D0] bg-[#ECFDF5] text-[#059669]">
                <Calculator className="h-4 w-4" />
              </span>
            </div>
            <div className="mt-2 flex flex-wrap items-center gap-2">
              <p className="font-mono text-[24px] font-extrabold tracking-[-0.02em] text-[#0F172A] tabular-nums">
                {formatIDRCompact(ov?.offline_net_sales ?? 0)}
              </p>
              <span className="rounded-md border border-[#A7F3D0] bg-[#ECFDF5] px-2 py-0.5 font-mono text-[11px] font-bold text-[#065F46]">
                {tr("commerce.sharePctLabel", { pct: offSharePct })}
              </span>
            </div>
          </div>
          <div className="mt-3 flex items-center justify-between border-t border-[#F1F5F9] pt-2.5 text-[12px] text-[#64748B]">
            <span>{tr("commerce.offlineNotesCount", { count: formatNumber(ov?.offline_orders ?? 0) })}</span>
            <span className="font-mono text-[11px] text-[#94A3B8]">{formatNumber(ov?.offline_units ?? 0)} unit</span>
          </div>
        </div>

        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs">
          <div>
            <div className="flex items-center justify-between gap-3">
              <p className="text-[12.5px] font-semibold text-[#475569]">{tr("commerce.aovTitle")}</p>
              <span className="flex h-9 w-9 items-center justify-center rounded-xl border border-[#DDD6FE] bg-[#F5F3FF] text-[#6D28D9]">
                <ClipboardList className="h-4 w-4" />
              </span>
            </div>
            <p className="mt-2 font-mono text-[24px] font-extrabold tracking-[-0.02em] text-[#0F172A] tabular-nums">
              {formatIDR(ov?.avg_order_value ?? 0)}
            </p>
          </div>
          <div className="mt-3 flex items-center justify-between border-t border-[#F1F5F9] pt-2.5 text-[12px] text-[#64748B]">
            <span>{tr("commerce.grossSalesPeriod")}</span>
            <span className="font-mono text-[11px] font-semibold text-[#334155]">{formatIDRCompact(ov?.gross_sales ?? 0)}</span>
          </div>
        </div>

        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs">
          <div>
            <div className="flex items-center justify-between gap-3">
              <p className="text-[12.5px] font-semibold text-[#475569]">{tr("commerce.tempoReceivables")}</p>
              <span className="flex h-9 w-9 items-center justify-center rounded-xl border border-[#FDE68A] bg-[#FFFBEB] text-[#D97706]">
                <Clock className="h-4 w-4" />
              </span>
            </div>
            <p className="mt-2 font-mono text-[24px] font-extrabold tracking-[-0.02em] text-[#0F172A] tabular-nums">
              {formatIDRCompact(ov?.pending_tempo_amount ?? 0)}
            </p>
          </div>
          <div className="mt-3 flex items-center justify-between border-t border-[#F1F5F9] pt-2.5 text-[12px] text-[#64748B]">
            <span>{tr("commerce.invoicesPending", { count: formatNumber(ov?.pending_tempo_orders ?? 0) })}</span>
            <Link href="/commerce/offline-orders?status=TEMPO" className="font-semibold text-[#EA580C] hover:underline">
              {tr("commerce.manageLink")}
            </Link>
          </div>
        </div>

        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs">
          <div>
            <div className="flex items-center justify-between gap-3">
              <p className="text-[12.5px] font-semibold text-[#475569]">{tr("commerce.channelsCustomersTitle")}</p>
              <span className="flex h-9 w-9 items-center justify-center rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] text-[#334155]">
                <Users className="h-4 w-4" />
              </span>
            </div>
            <p className="mt-2 font-mono text-[24px] font-extrabold tracking-[-0.02em] text-[#0F172A] tabular-nums">
              {tr("commerce.channelAccountsCount", { count: formatNumber(ov?.connected_channels_count ?? 0) })}
            </p>
          </div>
          <div className="mt-3 flex items-center gap-2 border-t border-[#F1F5F9] pt-2.5 text-[12px] text-[#64748B]">
            <span>{tr("commerce.activeStoresCount", { count: formatNumber(ov?.active_stores_count ?? 0) })}</span>
            <span className="text-[#CBD5E1]">•</span>
            <span>{tr("commerce.offlineCustomersCount", { count: formatNumber(ov?.customers_count ?? 0) })}</span>
          </div>
        </div>
      </section>

      {/* Quick Navigation Strip Across PROViO Commerce */}
      <section className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
        {[
          {
            href: "/commerce/pos",
            title: tr("commerce.quickPosTitle"),
            desc: tr("commerce.quickPosDesc"),
            icon: Calculator,
          },
          {
            href: "/commerce/offline-orders",
            title: tr("commerce.quickOfflineTitle"),
            desc: tr("commerce.quickOfflineDesc"),
            icon: FileSpreadsheet,
          },
          {
            href: "/orders",
            title: tr("commerce.quickOrdersTitle"),
            desc: tr("commerce.quickOrdersDesc"),
            icon: ClipboardList,
          },
          {
            href: "/integrations",
            title: tr("commerce.quickIntegrationsTitle"),
            desc: tr("commerce.quickIntegrationsDesc"),
            icon: Plug,
          },
        ].map((card) => {
          const Icon = card.icon;
          return (
            <Link
              key={card.href}
              href={card.href}
              className="group flex items-start justify-between gap-3 rounded-2xl border border-[#E6ECF5] bg-white p-4 transition hover:border-[#EA580C]/40 hover:shadow-sm"
            >
              <div className="space-y-1">
                <div className="inline-flex items-center gap-2 text-[13.5px] font-bold text-[#0F172A] group-hover:text-[#EA580C]">
                  <Icon className="h-4 w-4 text-[#EA580C]" />
                  <span>{card.title}</span>
                </div>
                <p className="text-[12px] leading-relaxed text-[#64748B]">{card.desc}</p>
              </div>
              <ArrowRight className="mt-0.5 h-4 w-4 shrink-0 text-[#94A3B8] transition group-hover:translate-x-0.5 group-hover:text-[#EA580C]" />
            </Link>
          );
        })}
      </section>

      {/* Daily Trend + Channel Breakdown */}
      <section className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 xl:col-span-7">
          <div className="mb-4 flex items-center justify-between">
            <div>
              <h2 className="text-[15px] font-bold text-[#0F172A]">{tr("commerce.dailyTrendTitle")}</h2>
              <p className="text-[12px] text-[#64748B]">
                {tr("commerce.periodRange", {
                  from: ov?.from ?? bounds.from,
                  to: ov?.to ?? bounds.to,
                  days: ov?.days ?? 30,
                })}
              </p>
            </div>
          </div>
          <div className="h-[290px] w-full">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={ov?.daily_trend ?? []}>
                <defs>
                  <linearGradient id="comMp" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="5%" stopColor="#0284C7" stopOpacity={0.24} />
                    <stop offset="95%" stopColor="#0284C7" stopOpacity={0} />
                  </linearGradient>
                  <linearGradient id="comOff" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="5%" stopColor="#EA580C" stopOpacity={0.28} />
                    <stop offset="95%" stopColor="#EA580C" stopOpacity={0} />
                  </linearGradient>
                </defs>
                <CartesianGrid strokeDasharray="3 3" stroke="#EEF2F6" />
                <XAxis dataKey="date" tick={{ fontSize: 11, fill: "#64748B" }} tickFormatter={(v: string) => v.slice(5)} />
                <YAxis tick={{ fontSize: 11, fill: "#64748B" }} tickFormatter={(v: number) => formatIDRCompact(v)} width={76} />
                <Tooltip
                  formatter={(val: unknown, name: unknown) => [
                    formatIDR(Number(val) || 0),
                    name === "marketplace_sales" ? "Marketplace Online" : "Offline & Mini POS",
                  ]}
                />
                <Area type="monotone" dataKey="marketplace_sales" stroke="#0284C7" strokeWidth={2} fill="url(#comMp)" />
                <Area type="monotone" dataKey="offline_sales" stroke="#EA580C" strokeWidth={2.2} fill="url(#comOff)" />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        </div>

        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 xl:col-span-5">
          <div className="mb-3">
            <h2 className="text-[15px] font-bold text-[#0F172A]">{tr("commerce.channelContribTitle")}</h2>
            <p className="text-[12px] text-[#64748B]">{tr("commerce.channelContribDesc")}</p>
          </div>

          {(ov?.channel_breakdown?.length ?? 0) === 0 ? (
            <div className="py-12 text-center text-[13px] text-[#64748B]">
              {tr("commerce.noTransactionsPeriod")}
            </div>
          ) : (
            <div className="space-y-3">
              {ov!.channel_breakdown.map((ch) => (
                <div key={ch.channel_code} className="rounded-xl border border-[#EEF2F6] bg-[#FAFBFD] p-3">
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2.5">
                      <ChannelBadge
                        channel={ch.category === "POS" ? "OFFLINE_POS" : ch.channel_code}
                        className="h-6 w-6"
                      />
                      <div>
                        <p className="text-[13px] font-bold text-[#0F172A]">{ch.channel_label}</p>
                        <p className="text-[11px] text-[#64748B]">
                          {formatNumber(ch.orders)} pesanan · {formatNumber(ch.units)} unit
                        </p>
                      </div>
                    </div>
                    <div className="text-right">
                      <p className="font-mono text-[13.5px] font-extrabold text-[#0F172A] tabular-nums">
                        {formatIDR(ch.net_sales)}
                      </p>
                      <p className="font-mono text-[11px] font-semibold text-[#EA580C] tabular-nums">
                        {ch.share_pct.toFixed(1)}%
                      </p>
                    </div>
                  </div>
                  <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-[#E2E8F0]">
                    <div
                      className={cn(
                        "h-full rounded-full",
                        ch.category === "POS" ? "bg-[#EA580C]" : "bg-[#0284C7]",
                      )}
                      style={{ width: `${Math.min(100, Math.max(2, ch.share_pct))}%` }}
                    />
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      </section>

      {/* Recent Sales Across All Channels */}
      <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
        <div className="mb-3 flex items-center justify-between">
          <div>
            <h2 className="text-[15px] font-bold text-[#0F172A]">{tr("commerce.recentTxTitle")}</h2>
            <p className="text-[12px] text-[#64748B]">{tr("commerce.recentTxDesc")}</p>
          </div>
          <Link href="/orders" className="text-[12.5px] font-semibold text-[#EA580C] hover:underline">
            {tr("commerce.viewAllOrders")}
          </Link>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-left text-[12.5px]">
            <thead>
              <tr className="border-b border-[#EEF2F6] text-[11px] font-bold tracking-wider text-[#64748B] uppercase">
                <th className="py-2.5 pr-3">{tr("commerce.colOrderNo")}</th>
                <th className="px-3 py-2.5">{tr("commerce.colTime")}</th>
                <th className="px-3 py-2.5">{tr("commerce.colChannel")}</th>
                <th className="px-3 py-2.5">{tr("commerce.colStore")}</th>
                <th className="px-3 py-2.5">{tr("commerce.colCustomerPayment")}</th>
                <th className="px-3 py-2.5 text-right">{tr("commerce.colPaidAmount")}</th>
                <th className="py-2.5 pl-3 text-center">{tr("commerce.colStatus")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#F1F5F9]">
              {(ov?.recent_orders ?? []).length === 0 ? (
                <tr>
                  <td colSpan={7} className="py-8 text-center text-[#64748B]">
                    {tr("commerce.noTransactionsYet")}
                  </td>
                </tr>
              ) : (
                ov!.recent_orders.map((r) => (
                  <tr key={r.order_id} className="hover:bg-[#FAFBFD]">
                    <td className="py-2.5 pr-3 font-mono font-bold text-[#0F172A]">{r.external_order_sn}</td>
                    <td className="px-3 py-2.5 font-mono text-[12px] text-[#475569]">{r.order_date}</td>
                    <td className="px-3 py-2.5">
                      <span className="inline-flex items-center gap-2 font-semibold text-[#0F172A]">
                        <ChannelBadge
                          channel={r.channel_category === "POS" ? "OFFLINE_POS" : r.channel_code}
                          className="h-5 w-5"
                        />
                        <span>{r.channel_label}</span>
                      </span>
                    </td>
                    <td className="px-3 py-2.5 text-[#334155]">{r.store_code}</td>
                    <td className="px-3 py-2.5 text-[#475569]">
                      {r.customer_name ? `${r.customer_name} · ` : ""}
                      <span className="font-medium text-[#0F172A]">{r.payment_method}</span>
                    </td>
                    <td className="px-3 py-2.5 text-right font-mono font-bold text-[#0F172A] tabular-nums">
                      {formatIDR(r.buyer_paid_amount)}
                    </td>
                    <td className="py-2.5 pl-3 text-center">
                      <EnterpriseStatusBadge status={r.order_status} />
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  );
}
