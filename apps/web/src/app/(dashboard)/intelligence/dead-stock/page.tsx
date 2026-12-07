"use client";

import { ArchiveX } from "lucide-react";
import {
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { formatIDR, formatIDRCompact, type MasterSkuRecord } from "@/lib/enterprise/mock-data";
import {
  ServerPaginationBar,
  ServerSearchBar,
  useServerInventoryPage,
} from "@/lib/enterprise/use-server-inventory";
import { formatNumber } from "@/lib/utils/format";

export default function DeadStockAnalysisPage() {
  const { items, total, summary, page, setPage, pageSize, totalPages, search, setSearch } =
    useServerInventoryPage({ filter: "dead_stock", pageSize: 50 });

  const columns: TableColumn<MasterSkuRecord>[] = [
    {
      key: "sku",
      header: "SKU & Product",
      sortValue: (r) => r.sku,
      csvValue: (r) => r.sku,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.sku}</p>
          <p className="text-[11.5px] text-[#64748B]">
            {r.productName} ({r.variant}) · {r.warehouse}
          </p>
        </div>
      ),
    },
    {
      key: "daysWithoutSale",
      header: "Aging Tanpa Penjualan",
      align: "right",
      sortValue: (r) => r.daysWithoutSale,
      csvValue: (r) => r.daysWithoutSale,
      render: (r) => <span className="font-bold text-[#DC2626]">{r.daysWithoutSale} hari</span>,
    },
    {
      key: "physicalStock",
      header: "Stagnant Qty",
      align: "right",
      sortValue: (r) => r.physicalStock,
      csvValue: (r) => r.physicalStock,
      render: (r) => <span className="font-semibold">{formatNumber(r.physicalStock)} unit</span>,
    },
    {
      key: "tiedValue",
      header: "Tied-Up Capital",
      align: "right",
      sortValue: (r) => r.physicalStock * r.costPrice,
      csvValue: (r) => r.physicalStock * r.costPrice,
      render: (r) => <span className="font-extrabold text-[#0F172A]">{formatIDR(r.physicalStock * r.costPrice)}</span>,
    },
    {
      key: "recommendation",
      header: "Action Recommendation",
      csvValue: (r) => (r.daysWithoutSale > 150 ? "Clearance Markdown 35%" : "Promo Bundle Pair"),
      render: (r) => (
        <EnterpriseStatusBadge
          status={r.daysWithoutSale > 150 ? "DEAD_STOCK" : "SLOW_MOVING"}
          label={r.daysWithoutSale > 150 ? "Clearance Markdown 35%" : "Bundle dengan Fast-Mover"}
        />
      ),
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="DEMAND ENGINE · INVENTORY INTELLIGENCE"
        title="Dead Stock Analysis"
        description="Identifikasi persediaan tidak bergerak (≥60 hari) yang mengikat modal kerja dengan paginasi server."
      />

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label="Dead Stock SKUs"
          value={formatNumber(summary.dead_stock_skus)}
          tone="red"
          icon={<ArchiveX className="h-4 w-4" />}
        />
        <EnterpriseKpiCard label="Tied-Up Capital" value={formatIDRCompact(summary.dead_stock_capital)} tone="amber" />
        <EnterpriseKpiCard
          label="Avg Aging (Page)"
          value={
            items.length > 0
              ? `${Math.round(items.reduce((s, x) => s + x.daysWithoutSale, 0) / items.length)} Hari`
              : "0 Hari"
          }
        />
        <EnterpriseKpiCard
          label="Est. Holding Cost / Bln"
          value={formatIDRCompact(Math.round(summary.dead_stock_capital * 0.025))}
        />
      </div>

      <ServerSearchBar value={search} onChange={setSearch} />

      <EnterpriseDataTable
        data={items}
        columns={columns}
        getRowId={(r) => `${r.id}-${r.warehouse}`}
        exportFilename="sentrix-dead-stock.csv"
      />

      <ServerPaginationBar
        page={page}
        totalPages={totalPages}
        total={total}
        pageSize={pageSize}
        onPageChange={setPage}
      />
    </div>
  );
}
