"use client";

import { useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import {
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { api } from "@/lib/api/client";
import type { LedgerEntry, Page } from "@/lib/api/types";
import { useCan, useSession } from "@/lib/auth/session";
import { useLocale } from "@/lib/i18n";
import { formatNumber } from "@/lib/utils/format";

type FlowSummary = {
  id: string;
  date: string;
  warehouse: string;
  inboundQty: number;
  outboundQty: number;
  adjustmentQty: number;
  closingQty: number;
  entriesCount: number;
};

export default function StockMovementReportsPage() {
  const { tr } = useLocale();
  const me = useSession();
  const canInventory = useCan("inventory:read");

  const ledgerQuery = useQuery({
    queryKey: ["inventory-ledger", "movement-report", me.merchant_id],
    queryFn: () => api<Page<LedgerEntry>>("/inventory/ledger", { query: { limit: 500 } }),
    enabled: canInventory,
  });

  const flowData = useMemo<FlowSummary[]>(() => {
    const groups = new Map<string, FlowSummary>();
    const items = [...(ledgerQuery.data?.items ?? [])].sort(
      (a, b) => Date.parse(a.created_at) - Date.parse(b.created_at),
    );
    for (const e of items) {
      const dateStr = e.created_at ? e.created_at.slice(0, 10) : "—";
      const key = `${dateStr}|${e.warehouse}`;
      const cur = groups.get(key) ?? {
        id: key,
        date: dateStr,
        warehouse: e.warehouse,
        inboundQty: 0,
        outboundQty: 0,
        adjustmentQty: 0,
        closingQty: 0,
        entriesCount: 0,
      };
      cur.entriesCount += 1;
      if (
        e.movement_type === "STOCK_ADJUSTMENT" ||
        e.movement_type === "STOCK_COUNT_ADJUSTMENT" ||
        e.movement_type === "STOCK_FOUND" ||
        e.movement_type === "STOCK_LOSS"
      ) {
        cur.adjustmentQty += e.on_hand_delta;
      } else if (e.on_hand_delta > 0) {
        cur.inboundQty += e.on_hand_delta;
      } else if (e.on_hand_delta < 0) {
        cur.outboundQty += Math.abs(e.on_hand_delta);
      }
      cur.closingQty = e.on_hand_after;
      groups.set(key, cur);
    }
    return Array.from(groups.values()).sort((a, b) => b.date.localeCompare(a.date));
  }, [ledgerQuery.data]);

  const chartByWarehouse = useMemo(() => {
    const map = new Map<string, { warehouse: string; inboundQty: number; outboundQty: number }>();
    for (const r of flowData) {
      const cur = map.get(r.warehouse) ?? { warehouse: r.warehouse, inboundQty: 0, outboundQty: 0 };
      cur.inboundQty += r.inboundQty;
      cur.outboundQty += r.outboundQty;
      map.set(r.warehouse, cur);
    }
    return Array.from(map.values());
  }, [flowData]);

  const columns: TableColumn<FlowSummary>[] = [
    { key: "date", header: "Date", sortValue: (r) => r.date, csvValue: (r) => r.date, render: (r) => <span className="font-medium">{r.date}</span> },
    { key: "warehouse", header: "Warehouse", sortValue: (r) => r.warehouse, csvValue: (r) => r.warehouse, render: (r) => <span className="font-mono font-bold">{r.warehouse}</span> },
    { key: "entries", header: "Ledger Entries", align: "right", sortValue: (r) => r.entriesCount, csvValue: (r) => r.entriesCount, render: (r) => formatNumber(r.entriesCount) },
    { key: "inboundQty", header: "Inbound (+)", align: "right", sortValue: (r) => r.inboundQty, csvValue: (r) => r.inboundQty, render: (r) => <span className="font-bold text-[#059669]">+{formatNumber(r.inboundQty)}</span> },
    { key: "outboundQty", header: "Outbound (−)", align: "right", sortValue: (r) => r.outboundQty, csvValue: (r) => r.outboundQty, render: (r) => <span className="font-bold text-[#007AFF]">−{formatNumber(r.outboundQty)}</span> },
    { key: "adjustmentQty", header: "Net Adj.", align: "right", sortValue: (r) => r.adjustmentQty, csvValue: (r) => r.adjustmentQty, render: (r) => <span>{r.adjustmentQty >= 0 ? `+${r.adjustmentQty}` : r.adjustmentQty}</span> },
    { key: "closingQty", header: "Last SKU Balance", align: "right", sortValue: (r) => r.closingQty, csvValue: (r) => r.closingQty, render: (r) => <strong className="text-[#0F172A]">{formatNumber(r.closingQty)}</strong> },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={tr("sync.repMovCategory")}
        title={tr("sync.repMovTitle")}
        description={tr("sync.repMovDesc")}
      />

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={tr("sync.repMovKpiInbound")}
          value={`+${formatNumber(flowData.reduce((s, x) => s + x.inboundQty, 0))} unit`}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label={tr("sync.repMovKpiOutbound")}
          value={`${formatNumber(flowData.reduce((s, x) => s + x.outboundQty, 0))} unit`}
        />
        <EnterpriseKpiCard
          label={tr("sync.repMovKpiEntries")}
          value={formatNumber(flowData.reduce((s, x) => s + x.entriesCount, 0))}
          tone="emerald"
        />
        <EnterpriseKpiCard label={tr("sync.repMovKpiWarehouses")} value={formatNumber(chartByWarehouse.length)} />
      </div>

      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
        <h2 className="mb-3 text-[15px] font-bold text-[#0B132B]">Inbound vs Outbound Volume per Gudang</h2>
        <div className="h-[200px] w-full">
          <ResponsiveContainer width="100%" height="100%">
            <BarChart data={chartByWarehouse}>
              <CartesianGrid stroke="#EEF2F8" vertical={false} />
              <XAxis dataKey="warehouse" axisLine={false} tickLine={false} />
              <YAxis axisLine={false} tickLine={false} />
              <Tooltip />
              <Bar dataKey="inboundQty" name="Inbound" fill="#10B981" radius={[6, 6, 0, 0]} />
              <Bar dataKey="outboundQty" name="Outbound" fill="#007AFF" radius={[6, 6, 0, 0]} />
            </BarChart>
          </ResponsiveContainer>
        </div>
      </div>

      <EnterpriseDataTable
        data={flowData}
        columns={columns}
        getRowId={(r) => r.id}
        searchMatcher={(r, q) => r.warehouse.toLowerCase().includes(q) || r.date.includes(q)}
        exportFilename="sentrix-report-stock-movements.csv"
      />
    </div>
  );
}
