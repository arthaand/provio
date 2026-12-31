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
} from "lucide-react";
import Link from "next/link";
import { useMemo } from "react";
import {
  dateRangeBounds,
  DateRangeSelect,
} from "@/components/enterprise/date-range-filter";
import {
  EnterprisePageHeader,
  EnterpriseStatusBadge,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { SalesChannelTrendChart } from "@/features/commerce/sales-channel-trend-chart";
import { api, errorMessage } from "@/lib/api/client";
import { useSession } from "@/lib/auth/session";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";
import { useResponsiveDateRange } from "@/features/dashboard/use-responsive-date-range";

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
  const { tr, t } = useLocale();
  const me = useSession();
  const { activeStore, selectedStoreScope, visibleStores, canViewAllStores } = useSellerStores();
  // Phones: period from the bottom dock (Hari Ini / 7H / 30H / Bulan / Tanggal); wider screens keep their own.
  const [dateRange, setDateRange] = useResponsiveDateRange("LAST_30_DAYS");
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
    <div className="space-y-4 md:space-y-5">
      <EnterprisePageHeader
        category={tr("commerce.overviewCategory")}
        title={tr("commerce.overviewTitle")}
        description={tr("commerce.overviewDesc")}
        phonePeriod
        hideActionsOnPhone
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <span className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#FED7AA] bg-[#FFF7ED] px-3 text-[12px] font-semibold text-[#C2410C]">
              <Store className="h-3.5 w-3.5" />
              <span>{storeScopeLabel}</span>
            </span>
            <DateRangeSelect value={dateRange} onChange={setDateRange} months={ov?.available_months ?? []} />
          </div>
        }
      />

      {query.isError && (
        <div className="rounded-2xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[13px] font-medium text-[#B91C1C]">
          {tr("commerce.loadError")} {errorMessage(query.error)}
        </div>
      )}

      {/* 6 Executive KPIs (3x2 Grid) */}
      <section className="grid grid-cols-2 gap-2.5 sm:gap-3.5 lg:grid-cols-3">
        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs col-span-2 max-sm:p-3.5">
          <div>
            <div className="flex items-center justify-between gap-3">
              <p className="text-[12.5px] font-semibold text-[#475569] max-sm:text-[11.5px] max-sm:leading-tight">{tr("commerce.totalNetSales")}</p>
              <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border max-sm:h-7 max-sm:w-7 max-sm:rounded-lg border-[#FED7AA] bg-[#FFF7ED] text-[#EA580C]">
                <TrendingUp className="h-4 w-4" />
              </span>
            </div>
            <div className="mt-2 flex flex-wrap items-baseline gap-2">
              <p className="font-mono text-[24px] font-extrabold tracking-[-0.02em] max-sm:text-[22px] text-[#0F172A] tabular-nums">
                {formatIDRCompact(ov?.net_sales ?? 0)}
              </p>
              <span className="font-mono text-[11.5px] text-[#94A3B8] tabular-nums max-sm:text-[10.5px]">{formatIDR(ov?.net_sales ?? 0)}</span>
            </div>
          </div>
          <div className="mt-3 flex flex-wrap items-center gap-x-2 gap-y-0.5 border-t border-[#F1F5F9] pt-2.5 text-[12px] max-sm:mt-2 max-sm:pt-2 max-sm:text-[10.5px] text-[#64748B]">
            <strong className="font-semibold text-[#334155] tabular-nums">{tr("commerce.ordersCountLabel", { count: formatNumber(ov?.total_orders ?? 0) })}</strong>
            <span className="text-[#CBD5E1]">•</span>
            <span className="tabular-nums">{tr("commerce.unitsSoldLabel", { count: formatNumber(ov?.total_units ?? 0) })}</span>
          </div>
        </div>

        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs max-sm:p-3">
          <div>
            <div className="flex items-center justify-between gap-3">
              <p className="text-[12.5px] font-semibold text-[#475569] max-sm:text-[11.5px] max-sm:leading-tight">{tr("commerce.mpOnlineSales")}</p>
              <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border max-sm:h-7 max-sm:w-7 max-sm:rounded-lg border-[#BAE6FD] bg-[#F0F9FF] text-[#0284C7]">
                <ShoppingBag className="h-4 w-4" />
              </span>
            </div>
            <div className="mt-2 flex flex-wrap items-center gap-2">
              <p className="font-mono text-[24px] font-extrabold tracking-[-0.02em] max-sm:text-[17px] text-[#0F172A] tabular-nums">
                {formatIDRCompact(ov?.marketplace_net_sales ?? 0)}
              </p>
              <span className="rounded-md border border-[#BAE6FD] bg-[#F0F9FF] px-2 py-0.5 font-mono text-[11px] font-bold max-sm:px-1.5 max-sm:text-[10px] text-[#0369A1]">
                {tr("commerce.sharePctLabel", { pct: mpSharePct })}
              </span>
            </div>
          </div>
          <div className="mt-3 flex flex-wrap items-center justify-between gap-x-2 gap-y-0.5 border-t border-[#F1F5F9] pt-2.5 text-[12px] max-sm:mt-2 max-sm:pt-2 max-sm:text-[10.5px] text-[#64748B]">
            <span>{tr("commerce.mpOrdersCount", { count: formatNumber(ov?.marketplace_orders ?? 0) })}</span>
            <span className="font-mono text-[11px] text-[#94A3B8]">{formatNumber(ov?.marketplace_units ?? 0)} unit</span>
          </div>
        </div>

        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs max-sm:p-3">
          <div>
            <div className="flex items-center justify-between gap-3">
              <p className="text-[12.5px] font-semibold text-[#475569] max-sm:text-[11.5px] max-sm:leading-tight">{tr("commerce.offlinePosSales")}</p>
              <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border max-sm:h-7 max-sm:w-7 max-sm:rounded-lg border-[#A7F3D0] bg-[#ECFDF5] text-[#059669]">
                <Calculator className="h-4 w-4" />
              </span>
            </div>
            <div className="mt-2 flex flex-wrap items-center gap-2">
              <p className="font-mono text-[24px] font-extrabold tracking-[-0.02em] max-sm:text-[17px] text-[#0F172A] tabular-nums">
                {formatIDRCompact(ov?.offline_net_sales ?? 0)}
              </p>
              <span className="rounded-md border border-[#A7F3D0] bg-[#ECFDF5] px-2 py-0.5 font-mono text-[11px] font-bold max-sm:px-1.5 max-sm:text-[10px] text-[#065F46]">
                {tr("commerce.sharePctLabel", { pct: offSharePct })}
              </span>
            </div>
          </div>
          <div className="mt-3 flex flex-wrap items-center justify-between gap-x-2 gap-y-0.5 border-t border-[#F1F5F9] pt-2.5 text-[12px] max-sm:mt-2 max-sm:pt-2 max-sm:text-[10.5px] text-[#64748B]">
            <span>{tr("commerce.offlineNotesCount", { count: formatNumber(ov?.offline_orders ?? 0) })}</span>
            <span className="font-mono text-[11px] text-[#94A3B8]">{formatNumber(ov?.offline_units ?? 0)} unit</span>
          </div>
        </div>

        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs max-sm:p-3">
          <div>
            <div className="flex items-center justify-between gap-3">
              <p className="text-[12.5px] font-semibold text-[#475569] max-sm:text-[11.5px] max-sm:leading-tight">{tr("commerce.aovTitle")}</p>
              <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border max-sm:h-7 max-sm:w-7 max-sm:rounded-lg border-[#DDD6FE] bg-[#F5F3FF] text-[#6D28D9]">
                <ClipboardList className="h-4 w-4" />
              </span>
            </div>
            <p className="mt-2 font-mono text-[24px] font-extrabold tracking-[-0.02em] max-sm:text-[17px] text-[#0F172A] tabular-nums">
              {formatIDR(ov?.avg_order_value ?? 0)}
            </p>
          </div>
          <div className="mt-3 flex flex-wrap items-center justify-between gap-x-2 gap-y-0.5 border-t border-[#F1F5F9] pt-2.5 text-[12px] max-sm:mt-2 max-sm:pt-2 max-sm:text-[10.5px] text-[#64748B]">
            <span>{tr("commerce.grossSalesPeriod")}</span>
            <span className="font-mono text-[11px] font-semibold text-[#334155]">{formatIDRCompact(ov?.gross_sales ?? 0)}</span>
          </div>
        </div>

        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs max-sm:p-3">
          <div>
            <div className="flex items-center justify-between gap-3">
              <p className="text-[12.5px] font-semibold text-[#475569] max-sm:text-[11.5px] max-sm:leading-tight">{tr("commerce.tempoReceivables")}</p>
              <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border max-sm:h-7 max-sm:w-7 max-sm:rounded-lg border-[#FDE68A] bg-[#FFFBEB] text-[#D97706]">
                <Clock className="h-4 w-4" />
              </span>
            </div>
            <p className="mt-2 font-mono text-[24px] font-extrabold tracking-[-0.02em] max-sm:text-[17px] text-[#0F172A] tabular-nums">
              {formatIDRCompact(ov?.pending_tempo_amount ?? 0)}
            </p>
          </div>
          <div className="mt-3 flex flex-wrap items-center justify-between gap-x-2 gap-y-0.5 border-t border-[#F1F5F9] pt-2.5 text-[12px] max-sm:mt-2 max-sm:pt-2 max-sm:text-[10.5px] text-[#64748B]">
            <span>{tr("commerce.invoicesPending", { count: formatNumber(ov?.pending_tempo_orders ?? 0) })}</span>
          </div>
        </div>

      </section>

      {/* Quick Navigation Strip Across PROViO Commerce */}
      <section className="grid grid-cols-3 gap-2.5 sm:gap-3">
        {[
          {
            href: "/commerce/pos",
            title: tr("commerce.quickPosTitle"),
            desc: tr("commerce.quickPosDesc"),
            icon: Calculator,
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
              className="group flex items-start justify-between gap-3 rounded-2xl border border-[#E6ECF5] bg-white p-4 transition hover:border-[#EA580C]/40 hover:shadow-sm max-sm:flex-col max-sm:items-center max-sm:justify-center max-sm:gap-1.5 max-sm:px-2 max-sm:py-3 max-sm:text-center"
            >
              <div className="space-y-1 max-sm:flex max-sm:flex-col max-sm:items-center">
                <span className="hidden h-10 w-10 items-center justify-center rounded-xl bg-gradient-to-br from-[#FFF7ED] to-[#FFEDD5] text-[#EA580C] max-sm:flex">
                  <Icon className="h-5 w-5" />
                </span>
                <div className="inline-flex items-center gap-2 text-[13.5px] font-bold text-[#0F172A] group-hover:text-[#EA580C] max-sm:text-[11.5px] max-sm:leading-tight">
                  <Icon className="h-4 w-4 text-[#EA580C] max-sm:hidden" />
                  <span>{card.title}</span>
                </div>
                <p className="text-[12px] leading-relaxed text-[#64748B] max-sm:hidden">{card.desc}</p>
              </div>
              <ArrowRight className="mt-0.5 h-4 w-4 shrink-0 text-[#94A3B8] transition group-hover:translate-x-0.5 group-hover:text-[#EA580C] max-sm:hidden" />
            </Link>
          );
        })}
      </section>

      {/* Daily Trend + Channel Breakdown */}
      <section className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 max-sm:p-4 xl:col-span-7">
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
          <SalesChannelTrendChart data={ov?.daily_trend ?? []} isLoading={query.isLoading} />
        </div>

        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 max-sm:p-4 xl:col-span-5">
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
                          {t("{orders} pesanan · {units} unit", "{orders} orders · {units} units", {
                            orders: formatNumber(ch.orders),
                            units: formatNumber(ch.units),
                          })}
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
      <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5 max-sm:p-4">
        <div className="mb-3 flex items-center justify-between">
          <div>
            <h2 className="text-[15px] font-bold text-[#0F172A]">{tr("commerce.recentTxTitle")}</h2>
            <p className="text-[12px] text-[#64748B]">{tr("commerce.recentTxDesc")}</p>
          </div>
          <Link href="/orders" className="text-[12.5px] font-semibold text-[#EA580C] hover:underline">
            {tr("commerce.viewAllOrders")}
          </Link>
        </div>
        {/* Mobile: card list */}
        <ul className="divide-y divide-[#F1F5F9] sm:hidden">
          {(ov?.recent_orders ?? []).length === 0 ? (
            <li className="py-8 text-center text-[12.5px] text-[#64748B]">{tr("commerce.noTransactionsYet")}</li>
          ) : (
            ov!.recent_orders.map((r) => (
              <li key={r.order_id} className="flex items-center gap-3 py-2.5">
                <ChannelBadge
                  channel={r.channel_category === "POS" ? "OFFLINE_POS" : r.channel_code}
                  className="h-8 w-8 shrink-0"
                />
                <div className="min-w-0 flex-1">
                  <p className="truncate font-mono text-[12px] font-bold text-[#0F172A]">{r.external_order_sn}</p>
                  <p className="truncate text-[11px] text-[#64748B]">
                    {r.channel_label} · {r.order_date}
                    {r.customer_name ? ` · ${r.customer_name}` : ""}
                  </p>
                </div>
                <div className="shrink-0 text-right">
                  <p className="font-mono text-[12.5px] font-extrabold text-[#0F172A] tabular-nums">
                    {formatIDRCompact(r.buyer_paid_amount)}
                  </p>
                  <div className="mt-0.5 flex justify-end">
                    <EnterpriseStatusBadge status={r.order_status} />
                  </div>
                </div>
              </li>
            ))
          )}
        </ul>

        <div className="overflow-x-auto max-sm:hidden">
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
