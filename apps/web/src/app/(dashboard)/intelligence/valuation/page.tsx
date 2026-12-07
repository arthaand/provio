"use client";

import { Calculator } from "lucide-react";
import { useState } from "react";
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

export default function InventoryValuationPage() {
  const { items, total, summary, page, setPage, pageSize, totalPages, search, setSearch } =
    useServerInventoryPage({ filter: "all", pageSize: 50 });
  const [method, setMethod] = useState<"WAC" | "FIFO">("WAC");
  const factor = method === "FIFO" ? 1 : 1;

  const columns: TableColumn<MasterSkuRecord>[] = [
    {
      key: "sku",
      header: "SKU & Category",
      sortValue: (r) => r.sku,
      csvValue: (r) => r.sku,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.sku}</p>
          <p className="text-[11.5px] text-[#64748B]">
            {r.productName} ({r.variant}) · {r.category} · {r.warehouse}
          </p>
        </div>
      ),
    },
    {
      key: "physicalStock",
      header: "On-Hand Units",
      align: "right",
      sortValue: (r) => r.physicalStock,
      csvValue: (r) => r.physicalStock,
      render: (r) => <span className="font-semibold">{formatNumber(r.physicalStock)}</span>,
    },
    {
      key: "unitCost",
      header: `Unit Cost (${method})`,
      align: "right",
      sortValue: (r) => Math.round(r.costPrice * factor),
      csvValue: (r) => Math.round(r.costPrice * factor),
      render: (r) => <span>{formatIDR(Math.round(r.costPrice * factor))}</span>,
    },
    {
      key: "assetValue",
      header: "Total Asset Value",
      align: "right",
      sortValue: (r) => Math.round(r.physicalStock * r.costPrice * factor),
      csvValue: (r) => Math.round(r.physicalStock * r.costPrice * factor),
      render: (r) => (
        <span className="font-extrabold text-[#0F172A]">
          {formatIDR(Math.round(r.physicalStock * r.costPrice * factor))}
        </span>
      ),
    },
    {
      key: "turnover",
      header: "Turnover Ratio",
      align: "right",
      sortValue: (r) => r.turnoverRatio,
      csvValue: (r) => r.turnoverRatio,
      render: (r) => <span className="font-semibold text-[#007AFF]">{r.turnoverRatio}x / thn</span>,
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="DEMAND ENGINE · INVENTORY INTELLIGENCE"
        title="Inventory Valuation"
        description="Perhitungan nilai buku persediaan akurat berdasarkan metode Weighted Average Cost (WAC) maupun First-In First-Out (FIFO) dengan paginasi server."
        actions={
          <div className="inline-flex rounded-xl border border-[#DCE3EE] bg-white p-1">
            {(["WAC", "FIFO"] as const).map((m) => (
              <button
                key={m}
                type="button"
                onClick={() => setMethod(m)}
                className={
                  method === m
                    ? "rounded-lg bg-[#007AFF] px-3.5 py-1 text-[12px] font-bold text-white"
                    : "px-3.5 py-1 text-[12px] font-semibold text-[#475569]"
                }
              >
                Metode {m}
              </button>
            ))}
          </div>
        }
      />

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={`Inventory Asset (${method})`}
          value={formatIDRCompact(summary.total_book_value * factor)}
          icon={<Calculator className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Retail Potential Value"
          value={formatIDRCompact(summary.total_retail_value)}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label="Damaged / Write-Off Reserve"
          value={formatIDRCompact(summary.total_damaged_value)}
          tone="amber"
        />
        <EnterpriseKpiCard label="Valued SKUs" value={formatNumber(summary.total_skus)} />
      </div>

      <ServerSearchBar value={search} onChange={setSearch} />

      <EnterpriseDataTable
        data={items}
        columns={columns}
        getRowId={(r) => `${r.id}-${r.warehouse}`}
        exportFilename={`sentrix-valuation-${method.toLowerCase()}.csv`}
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
