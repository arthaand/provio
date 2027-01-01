"use client";

import { useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import {
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import type { SyncDashboardSummary } from "@/features/synchub/types";
import { api } from "@/lib/api/client";
import { useCan, useSession } from "@/lib/auth/session";
import { formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSalesOrders } from "@/lib/enterprise/sales-orders";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { formatNumber } from "@/lib/utils/format";

type ChannelPerfRow = {
  id: string;
  channel: string;
  connectedStores: number;
  mappedSkus: number;
  orders30d: number;
  unitsSold: number;
  gmv: number;
  apiHealth: string;
};

export default function ChannelPerformancePage() {
  const { tr } = useLocale();
  const me = useSession();
  const canSyncRead = useCan("sync:read");
  const { selectedStoreScope, activeStore, matchesActiveStoreScope } = useSellerStores();
  const { allOrders } = useSalesOrders();

  const storeParam =
    selectedStoreScope !== "ALL" && selectedStoreScope !== "NONE"
      ? activeStore?.id || selectedStoreScope
      : undefined;

  const syncDashQuery = useQuery({
    queryKey: ["sync-hub", "dashboard", "channel-report", me.merchant_id, me.user_id, selectedStoreScope],
    queryFn: () =>
      api<SyncDashboardSummary>("/sync-hub/dashboard", {
        query: { store_id: storeParam },
      }),
    enabled: canSyncRead && selectedStoreScope !== "NONE",
  });

  const rows = useMemo<ChannelPerfRow[]>(() => {
    const cutoff = Date.now() - 30 * 24 * 3600 * 1000;
    const byChannel = new Map<string, ChannelPerfRow>();

    for (const ch of syncDashQuery.data?.channel_statuses ?? []) {
      if (!ch.connected && ch.mapped_skus === 0) continue;
      const label = ch.channel_name || ch.channel_code;
      byChannel.set(ch.channel_code.toUpperCase(), {
        id: ch.channel_code,
        channel: label,
        connectedStores: ch.connected_count || (ch.connected ? 1 : 0),
        mappedSkus: ch.mapped_skus || 0,
        orders30d: 0,
        unitsSold: 0,
        gmv: 0,
        apiHealth: ch.api_health || (ch.connected ? "HEALTHY" : "DISCONNECTED"),
      });
    }

    const seenOrders = new Set<string>();
    for (const ord of allOrders) {
      if (!matchesActiveStoreScope(ord.sellerStoreCode)) continue;
      const ts = Date.parse(ord.orderDate);
      if (!Number.isNaN(ts) && ts < cutoff) continue;

      const norm = ord.marketplace.toUpperCase().includes("SHOPEE")
        ? "SHOPEE"
        : ord.marketplace.toUpperCase().includes("LOOPA")
          ? "LOOPA"
          : ord.marketplace.toUpperCase().includes("TIKTOK")
            ? "TIKTOK"
            : ord.marketplace.toUpperCase().includes("TOKOPEDIA")
              ? "TOKOPEDIA"
              : ord.marketplace.toUpperCase();

      const cur = byChannel.get(norm) ?? {
        id: norm,
        channel: ord.marketplace,
        connectedStores: 1,
        mappedSkus: 0,
        orders30d: 0,
        unitsSold: 0,
        gmv: 0,
        apiHealth: "HEALTHY",
      };
      const orderKey = `${norm}|${ord.orderSn || ord.id}`;
      if (!seenOrders.has(orderKey)) {
        seenOrders.add(orderKey);
        cur.orders30d += 1;
      }
      cur.unitsSold += ord.quantity || 0;
      cur.gmv += ord.netSales || 0;
      byChannel.set(norm, cur);
    }

    return Array.from(byChannel.values()).sort((a, b) => b.gmv - a.gmv);
  }, [syncDashQuery.data, allOrders, matchesActiveStoreScope]);

  const columns: TableColumn<ChannelPerfRow>[] = [
    {
      key: "channel",
      header: "Sales Channel",
      sortValue: (r) => r.channel,
      csvValue: (r) => r.channel,
      render: (r) => (
        <span className="inline-flex items-center gap-2.5 font-bold text-[#0F172A]">
          <ChannelBadge channel={r.channel} className="h-6 w-6 rounded-md" />
          <span>{r.channel}</span>
        </span>
      ),
    },
    {
      key: "stores",
      header: "Connected Accounts",
      align: "right",
      sortValue: (r) => r.connectedStores,
      csvValue: (r) => r.connectedStores,
      render: (r) => formatNumber(r.connectedStores),
    },
    {
      key: "mappedSkus",
      header: "Mapped SKUs",
      align: "right",
      sortValue: (r) => r.mappedSkus,
      csvValue: (r) => r.mappedSkus,
      render: (r) => formatNumber(r.mappedSkus),
    },
    {
      key: "orders30d",
      header: "Orders (30d)",
      align: "right",
      sortValue: (r) => r.orders30d,
      csvValue: (r) => r.orders30d,
      render: (r) => formatNumber(r.orders30d),
    },
    {
      key: "unitsSold",
      header: "Units Fulfilled",
      align: "right",
      sortValue: (r) => r.unitsSold,
      csvValue: (r) => r.unitsSold,
      render: (r) => <strong>{formatNumber(r.unitsSold)}</strong>,
    },
    {
      key: "gmv",
      header: "Net Sales (30d)",
      align: "right",
      sortValue: (r) => r.gmv,
      csvValue: (r) => r.gmv,
      render: (r) => <strong className="text-[#007AFF]">{formatIDRCompact(r.gmv)}</strong>,
    },
    {
      key: "health",
      header: "API Health",
      align: "center",
      csvValue: (r) => r.apiHealth,
      render: (r) => <EnterpriseStatusBadge status={r.apiHealth} />,
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={tr("insight.channelsCategory")}
        title={tr("insight.channelsTitle")}
        description={tr("insight.channelsDesc")}
      />

      <div className="grid grid-cols-2 gap-2.5 sm:gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label="Total 30d Net Sales"
          value={formatIDRCompact(rows.reduce((s, r) => s + r.gmv, 0))}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label="Total Units Sold (30d)"
          value={formatNumber(rows.reduce((s, r) => s + r.unitsSold, 0))}
        />
        <EnterpriseKpiCard
          label="Total Orders (30d)"
          value={formatNumber(rows.reduce((s, r) => s + r.orders30d, 0))}
        />
        <EnterpriseKpiCard label="Channels Active" value={formatNumber(rows.length)} />
      </div>

      <EnterpriseDataTable
        autoMobileCard
        data={rows}
        columns={columns}
        getRowId={(r) => r.id}
        searchMatcher={(r, q) => r.channel.toLowerCase().includes(q)}
        exportFilename="PROVIO-report-channel-performance.csv"
      />
    </div>
  );
}
