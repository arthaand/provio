"use client";

import { Coins } from "lucide-react";
import {
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { formatIDR, formatIDRCompact, type MasterSkuRecord } from "@/lib/enterprise/mock-data";
import {
  ServerPaginationBar,
  ServerSearchBar,
  useServerInventoryPage,
} from "@/lib/enterprise/use-server-inventory";
import { formatNumber } from "@/lib/utils/format";

export default function InventoryProfitabilityPage() {
  const { items, total, summary, page, setPage, pageSize, totalPages, search, setSearch } =
    useServerInventoryPage({ filter: "all", pageSize: 50 });

  const columns: TableColumn<MasterSkuRecord>[] = [
    {
      key: "sku",
      header: "SKU & Brand",
      sortValue: (r) => r.sku,
      csvValue: (r) => r.sku,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.sku}</p>
          <p className="text-[11.5px] text-[#64748B]">
            {r.productName} ({r.variant})
          </p>
        </div>
      ),
    },
    {
      key: "costPrice",
      header: "COGS / HPP",
      align: "right",
      sortValue: (r) => r.costPrice,
      csvValue: (r) => r.costPrice,
      render: (r) => <span>{formatIDR(r.costPrice)}</span>,
    },
    {
      key: "sellingPrice",
      header: "Selling Price",
      align: "right",
      sortValue: (r) => r.sellingPrice,
      csvValue: (r) => r.sellingPrice,
      render: (r) => <span className="font-semibold">{formatIDR(r.sellingPrice)}</span>,
    },
    {
      key: "channelFee",
      header: "Avg Channel Fee (8%)",
      align: "right",
      csvValue: (r) => Math.round(r.sellingPrice * 0.08),
      render: (r) => <span className="text-[#64748B]">{formatIDR(Math.round(r.sellingPrice * 0.08))}</span>,
    },
    {
      key: "netProfit",
      header: "Net Unit Profit",
      align: "right",
      sortValue: (r) => Math.round(r.sellingPrice * 0.92 - r.costPrice),
      csvValue: (r) => Math.round(r.sellingPrice * 0.92 - r.costPrice),
      render: (r) => (
        <span className="font-extrabold text-[#059669]">
          {formatIDR(Math.round(r.sellingPrice * 0.92 - r.costPrice))}
        </span>
      ),
    },
    {
      key: "marginPct",
      header: "Net Margin %",
      align: "right",
      sortValue: (r) => (r.sellingPrice > 0 ? ((r.sellingPrice * 0.92 - r.costPrice) / r.sellingPrice) * 100 : 0),
      csvValue: (r) =>
        r.sellingPrice > 0 ? (((r.sellingPrice * 0.92 - r.costPrice) / r.sellingPrice) * 100).toFixed(1) : "0.0",
      render: (r) => {
        const pct = r.sellingPrice > 0 ? ((r.sellingPrice * 0.92 - r.costPrice) / r.sellingPrice) * 100 : 0;
        return (
          <span className="rounded-md bg-[#ECFDF5] px-2 py-0.5 font-bold text-[#059669]">
            {pct.toFixed(1)}%
          </span>
        );
      },
    },
  ];

  const estGrossMarginPct =
    summary.total_retail_value > 0
      ? (((summary.total_retail_value - summary.total_book_value) / summary.total_retail_value) * 100).toFixed(1)
      : "0.0";

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="DEMAND ENGINE · INVENTORY INTELLIGENCE"
        title="Inventory Profitability"
        description="Analisis profit bersih per SKU setelah memperhitungkan HPP (COGS), komisi marketplace, dan kecepatan perputaran modal (GMROI) dengan paginasi server."
      />

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard label="Catalog SKUs" value={formatNumber(summary.total_skus)} icon={<Coins className="h-4 w-4" />} />
        <EnterpriseKpiCard label="Inventory Book Value" value={formatIDRCompact(summary.total_book_value)} />
        <EnterpriseKpiCard label="Retail Potential" value={formatIDRCompact(summary.total_retail_value)} tone="emerald" />
        <EnterpriseKpiCard label="Est. Portfolio Margin" value={`${estGrossMarginPct}%`} tone="emerald" />
      </div>

      <ServerSearchBar value={search} onChange={setSearch} />

      <EnterpriseDataTable
        data={items}
        columns={columns}
        getRowId={(r) => `${r.id}-${r.warehouse}`}
        exportFilename="sentrix-inventory-profitability.csv"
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
