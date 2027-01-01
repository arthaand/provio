"use client";

import { FileSpreadsheet, RotateCcw } from "lucide-react";
import { useMemo, useState } from "react";
import {
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";
import { exportToExcelXML, usePurchaseStore } from "@/lib/enterprise/purchase-store";
import { cn, formatNumber } from "@/lib/utils/format";

type ReportTab =
  | "SUMMARY"
  | "BY_SUPPLIER"
  | "BY_PRODUCT"
  | "BY_WAREHOUSE"
  | "COST_HISTORY"
  | "OUTSTANDING";

type GenericReportRow = {
  id: string;
  col1: string;
  col2: string;
  col3: number;
  col4: number;
  col5: number;
  status?: string;
};

export default function PurchaseReportsPage() {
  const { tr, t } = useLocale();
  const { suppliers, purchaseOrders } = usePurchaseStore();

  const REPORT_TABS: { id: ReportTab; label: string }[] = [
    { id: "SUMMARY", label: tr("purchase.tabSummary") },
    { id: "BY_SUPPLIER", label: tr("purchase.tabBySupplier") },
    { id: "BY_PRODUCT", label: tr("purchase.tabByProduct") },
    { id: "BY_WAREHOUSE", label: tr("purchase.tabByWarehouse") },
    { id: "COST_HISTORY", label: tr("purchase.tabCostHistory") },
    { id: "OUTSTANDING", label: tr("purchase.tabOutstanding") },
  ];

  const [tab, setTab] = useState<ReportTab>("SUMMARY");
  const [dateFrom, setDateFrom] = useState("2026-11-01");
  const [dateTo, setDateTo] = useState("2026-12-31");
  const [supplierFilter, setSupplierFilter] = useState("ALL");
  const [warehouseFilter, setWarehouseFilter] = useState("ALL");
  const [statusFilter, setStatusFilter] = useState("ALL");

  const filteredPos = useMemo(() => {
    return purchaseOrders.filter((po) => {
      if (dateFrom && po.orderDate < dateFrom) return false;
      if (dateTo && po.orderDate > dateTo) return false;
      if (supplierFilter !== "ALL" && po.supplierId !== supplierFilter) return false;
      if (warehouseFilter !== "ALL" && po.warehouseCode !== warehouseFilter) return false;
      if (statusFilter !== "ALL" && po.status !== statusFilter) return false;
      return true;
    });
  }, [purchaseOrders, dateFrom, dateTo, supplierFilter, warehouseFilter, statusFilter]);

  const { headers, rows, columns } = useMemo(() => {
    if (tab === "BY_SUPPLIER") {
      const map = new Map<string, { name: string; count: number; units: number; spend: number }>();
      filteredPos.forEach((po) => {
        const cur = map.get(po.supplierId) ?? { name: po.supplierName, count: 0, units: 0, spend: 0 };
        cur.count += 1;
        cur.units += po.items.reduce((s, i) => s + i.orderedQty, 0);
        cur.spend += po.totalAmount;
        map.set(po.supplierId, cur);
      });
      const built: GenericReportRow[] = Array.from(map.entries()).map(([id, v]) => ({
        id,
        col1: v.name,
        col2: `${v.count} Purchase Order`,
        col3: v.units,
        col4: Math.round(v.spend / Math.max(1, v.count)),
        col5: v.spend,
      }));
      const cols: TableColumn<GenericReportRow>[] = [
        { key: "c1", header: "Supplier Name", sortValue: (r) => r.col1, csvValue: (r) => r.col1, render: (r) => <strong>{r.col1}</strong> },
        { key: "c2", header: "PO Count", csvValue: (r) => r.col2, render: (r) => r.col2 },
        { key: "c3", header: "Ordered Units", align: "right", sortValue: (r) => r.col3, csvValue: (r) => r.col3, render: (r) => formatNumber(r.col3) },
        { key: "c4", header: "Avg PO Value", align: "right", sortValue: (r) => r.col4, csvValue: (r) => r.col4, render: (r) => formatIDR(r.col4) },
        { key: "c5", header: "Total Spend", align: "right", sortValue: (r) => r.col5, csvValue: (r) => r.col5, render: (r) => <strong className="text-[#007AFF]">{formatIDR(r.col5)}</strong> },
      ];
      return {
        headers: ["Supplier Name", "PO Count", "Ordered Units", "Avg PO Value", "Total Spend"],
        rows: built,
        columns: cols,
      };
    }

    if (tab === "BY_PRODUCT" || tab === "COST_HISTORY") {
      const built: GenericReportRow[] = filteredPos.flatMap((po) =>
        po.items.map((it, idx) => ({
          id: `${po.id}-${it.sku}-${idx}`,
          col1: `${it.sku} — ${it.productName}`,
          col2: `${po.poNumber} (${po.orderDate} · ${po.supplierName})`,
          col3: it.orderedQty,
          col4: it.unitCost,
          col5: it.orderedQty * it.unitCost,
          status: po.status,
        })),
      );
      const cols: TableColumn<GenericReportRow>[] = [
        { key: "c1", header: "SKU & Product", sortValue: (r) => r.col1, csvValue: (r) => r.col1, render: (r) => <span className="font-semibold">{r.col1}</span> },
        { key: "c2", header: "PO & Date", csvValue: (r) => r.col2, render: (r) => <span className="text-[12px] text-[#64748B]">{r.col2}</span> },
        { key: "c3", header: "Qty", align: "right", sortValue: (r) => r.col3, csvValue: (r) => r.col3, render: (r) => formatNumber(r.col3) },
        { key: "c4", header: "Unit Cost", align: "right", sortValue: (r) => r.col4, csvValue: (r) => r.col4, render: (r) => <strong>{formatIDR(r.col4)}</strong> },
        { key: "c5", header: "Line Amount", align: "right", sortValue: (r) => r.col5, csvValue: (r) => r.col5, render: (r) => <strong className="text-[#007AFF]">{formatIDR(r.col5)}</strong> },
      ];
      return {
        headers: ["SKU & Product", "PO & Date", "Qty", "Unit Cost", "Line Amount"],
        rows: built,
        columns: cols,
      };
    }

    if (tab === "BY_WAREHOUSE") {
      const map = new Map<string, { pos: number; ordered: number; accepted: number; total: number }>();
      filteredPos.forEach((po) => {
        const cur = map.get(po.warehouseCode) ?? { pos: 0, ordered: 0, accepted: 0, total: 0 };
        cur.pos += 1;
        cur.ordered += po.items.reduce((s, i) => s + i.orderedQty, 0);
        cur.accepted += po.items.reduce((s, i) => s + i.acceptedQty, 0);
        cur.total += po.totalAmount;
        map.set(po.warehouseCode, cur);
      });
      const built: GenericReportRow[] = Array.from(map.entries()).map(([wh, v]) => ({
        id: wh,
        col1: wh,
        col2: `${v.pos} PO`,
        col3: v.ordered,
        col4: v.accepted,
        col5: v.total,
      }));
      const cols: TableColumn<GenericReportRow>[] = [
        { key: "c1", header: "Warehouse", sortValue: (r) => r.col1, csvValue: (r) => r.col1, render: (r) => <strong className="font-mono">{r.col1}</strong> },
        { key: "c2", header: "Total POs", csvValue: (r) => r.col2, render: (r) => r.col2 },
        { key: "c3", header: "Ordered Units", align: "right", sortValue: (r) => r.col3, csvValue: (r) => r.col3, render: (r) => formatNumber(r.col3) },
        { key: "c4", header: "Received Good Units", align: "right", sortValue: (r) => r.col4, csvValue: (r) => r.col4, render: (r) => <strong className="text-[#059669]">{formatNumber(r.col4)}</strong> },
        { key: "c5", header: "Purchase Value", align: "right", sortValue: (r) => r.col5, csvValue: (r) => r.col5, render: (r) => <strong>{formatIDR(r.col5)}</strong> },
      ];
      return {
        headers: ["Warehouse", "Total POs", "Ordered Units", "Received Good Units", "Purchase Value"],
        rows: built,
        columns: cols,
      };
    }

    // SUMMARY or OUTSTANDING
    const source =
      tab === "OUTSTANDING"
        ? filteredPos.filter((p) => p.status === "ORDERED" || p.status === "PARTIALLY_RECEIVED")
        : filteredPos;

    const built: GenericReportRow[] = source.map((po) => {
      const ordered = po.items.reduce((s, i) => s + i.orderedQty, 0);
      const accepted = po.items.reduce((s, i) => s + i.acceptedQty, 0);
      return {
        id: po.id,
        col1: `${po.poNumber} · ${po.supplierName}`,
        col2: `${po.warehouseCode} · ETA ${po.expectedDeliveryDate}`,
        col3: ordered,
        col4: Math.max(0, ordered - accepted),
        col5: po.totalAmount,
        status: po.status,
      };
    });

    const cols: TableColumn<GenericReportRow>[] = [
      { key: "c1", header: "PO & Supplier", sortValue: (r) => r.col1, csvValue: (r) => r.col1, render: (r) => <strong>{r.col1}</strong> },
      { key: "c2", header: "Warehouse & ETA", csvValue: (r) => r.col2, render: (r) => <span className="text-[12px] text-[#64748B]">{r.col2}</span> },
      { key: "c3", header: "Ordered Qty", align: "right", sortValue: (r) => r.col3, csvValue: (r) => r.col3, render: (r) => formatNumber(r.col3) },
      { key: "c4", header: "Outstanding Qty", align: "right", sortValue: (r) => r.col4, csvValue: (r) => r.col4, render: (r) => <strong className="text-[#B45309]">{formatNumber(r.col4)}</strong> },
      { key: "c5", header: "Total Amount", align: "right", sortValue: (r) => r.col5, csvValue: (r) => r.col5, render: (r) => <strong>{formatIDR(r.col5)}</strong> },
      { key: "st", header: "Status", csvValue: (r) => r.status ?? "", render: (r) => <EnterpriseStatusBadge status={r.status ?? "ACTIVE"} /> },
    ];

    return {
      headers: ["PO & Supplier", "Warehouse & ETA", "Ordered Qty", "Outstanding Qty", "Total Amount", "Status"],
      rows: built,
      columns: cols,
    };
  }, [tab, filteredPos]);

  function handleExportExcel() {
    const matrix = rows.map((r) =>
      r.status ? [r.col1, r.col2, r.col3, r.col4, r.col5, r.status] : [r.col1, r.col2, r.col3, r.col4, r.col5],
    );
    exportToExcelXML(`PROVIO-purchase-${tab.toLowerCase()}.xls`, tab, headers, matrix);
  }

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={tr("purchase.reportsCategory")}
        title={tr("purchase.reportsTitle")}
        description={tr("purchase.reportsDesc")}
        actions={
          <button
            type="button"
            onClick={handleExportExcel}
            className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#059669] px-4 text-[12.5px] font-semibold text-white hover:bg-[#047857]"
          >
            <FileSpreadsheet className="h-4 w-4" />
            <span>{tr("purchase.exportExcel")}</span>
          </button>
        }
      />

      {/* 6 Report Tabs */}
      <div className="flex flex-wrap gap-1.5 rounded-2xl border border-[#E6ECF5] bg-white p-2">
        {REPORT_TABS.map((rt) => (
          <button
            key={rt.id}
            type="button"
            onClick={() => setTab(rt.id)}
            className={cn(
              "rounded-xl px-3.5 py-2 text-[12.5px] font-semibold transition",
              tab === rt.id ? "bg-[#007AFF] text-white shadow-xs" : "text-[#475569] hover:bg-[#F1F5F9]",
            )}
          >
            {rt.label}
          </button>
        ))}
      </div>

      {/* Filters: Date, Supplier, Warehouse, Status */}
      <div className="flex flex-wrap items-center gap-2.5 rounded-2xl border border-[#E6ECF5] bg-white p-3.5">
        <div className="flex items-center gap-1.5 text-[12px]">
          <span className="font-semibold text-[#64748B]">{t("Dari:", "From:")}</span>
          <input
            type="date"
            value={dateFrom}
            onChange={(e) => setDateFrom(e.target.value)}
            className="h-9 rounded-xl border border-[#DCE3EE] px-2.5 text-[12.5px]"
          />
          <span className="font-semibold text-[#64748B]">{t("s/d", "to")}</span>
          <input
            type="date"
            value={dateTo}
            onChange={(e) => setDateTo(e.target.value)}
            className="h-9 rounded-xl border border-[#DCE3EE] px-2.5 text-[12.5px]"
          />
        </div>

        <select
          value={supplierFilter}
          onChange={(e) => setSupplierFilter(e.target.value)}
          className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] font-medium"
        >
          <option value="ALL">{tr("purchase.allSuppliersOpt")}</option>
          {suppliers.map((s) => (
            <option key={s.id} value={s.id}>
              {s.name}
            </option>
          ))}
        </select>

        <select
          value={warehouseFilter}
          onChange={(e) => setWarehouseFilter(e.target.value)}
          className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] font-medium"
        >
          <option value="ALL">{tr("purchase.allWarehousesOpt")}</option>
          {[...new Set(purchaseOrders.map((p) => p.warehouseCode))].sort().map((code) => (
            <option key={code} value={code}>
              {code}
            </option>
          ))}
        </select>

        <select
          value={statusFilter}
          onChange={(e) => setStatusFilter(e.target.value)}
          className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] font-medium"
        >
          <option value="ALL">{tr("purchase.allStatusesOpt")}</option>
          <option value="DRAFT">Draft</option>
          <option value="PENDING_APPROVAL">Pending Approval</option>
          <option value="APPROVED">Approved</option>
          <option value="ORDERED">Ordered</option>
          <option value="PARTIALLY_RECEIVED">Partially Received</option>
          <option value="COMPLETED">Completed</option>
        </select>

        <button
          type="button"
          onClick={() => {
            setDateFrom("2026-11-01");
            setDateTo("2026-12-31");
            setSupplierFilter("ALL");
            setWarehouseFilter("ALL");
            setStatusFilter("ALL");
          }}
          className="inline-flex h-9 items-center gap-1 rounded-xl px-2.5 text-[12px] font-semibold text-[#007AFF] hover:bg-[#E6F2FF]"
        >
          <RotateCcw className="h-3.5 w-3.5" />
          <span>Reset</span>
        </button>
      </div>

      {/* Filtered Summary KPIs */}
      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard label={tr("purchase.totalFilteredPo")} value={formatNumber(filteredPos.length)} />
        <EnterpriseKpiCard
          label={tr("purchase.totalFilteredSpend")}
          value={formatIDRCompact(filteredPos.reduce((s, p) => s + p.totalAmount, 0))}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label={tr("purchase.totalOrderedUnits")}
          value={formatNumber(filteredPos.reduce((s, p) => s + p.items.reduce((x, i) => x + i.orderedQty, 0), 0))}
        />
        <EnterpriseKpiCard
          label={t("Unit Belum Diterima", "Outstanding Units")}
          value={formatNumber(
            filteredPos.reduce(
              (s, p) => s + p.items.reduce((x, i) => x + Math.max(0, i.orderedQty - i.acceptedQty), 0),
              0,
            ),
          )}
          tone="amber"
        />
      </div>

      <EnterpriseDataTable
        autoMobileCard
        data={rows}
        columns={columns}
        getRowId={(r) => r.id}
        searchMatcher={(r, q) => r.col1.toLowerCase().includes(q) || r.col2.toLowerCase().includes(q)}
        exportFilename={`PROVIO-purchase-${tab.toLowerCase()}.csv`}
      />
    </div>
  );
}
