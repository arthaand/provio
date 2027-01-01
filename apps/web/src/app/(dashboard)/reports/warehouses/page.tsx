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
import { api } from "@/lib/api/client";
import type { Balance, Page, Warehouse as ApiWarehouse } from "@/lib/api/types";
import { useCan, useSession } from "@/lib/auth/session";
import { useLocale } from "@/lib/i18n";
import { formatNumber } from "@/lib/utils/format";

type WarehousePerfRow = {
  id: string;
  code: string;
  name: string;
  status: string;
  skuCount: number;
  occupiedUnits: number;
  availableUnits: number;
  reservedUnits: number;
  damagedUnits: number;
};

export default function WarehousePerformancePage() {
  const { t, tr } = useLocale();
  const me = useSession();
  const canCatalog = useCan("catalog:read");
  const canInventory = useCan("inventory:read");

  const whQuery = useQuery({
    queryKey: ["warehouses", "report", me.merchant_id],
    queryFn: () => api<Page<ApiWarehouse>>("/warehouses", { query: { limit: 100 } }),
    enabled: canCatalog,
  });

  const balancesQuery = useQuery({
    queryKey: ["inventory-balances", "warehouse-report", me.merchant_id],
    queryFn: () => api<Page<Balance>>("/inventory/balances", { query: { limit: 20000 } }),
    enabled: canInventory,
  });

  const rows = useMemo<WarehousePerfRow[]>(() => {
    const agg = new Map<
      string,
      { skus: number; occupied: number; available: number; reserved: number; damaged: number }
    >();
    for (const b of balancesQuery.data?.items ?? []) {
      const cur = agg.get(b.warehouse_id) ?? { skus: 0, occupied: 0, available: 0, reserved: 0, damaged: 0 };
      cur.skus += 1;
      cur.occupied += b.on_hand;
      cur.available += b.available;
      cur.reserved += b.reserved;
      cur.damaged += b.damaged;
      agg.set(b.warehouse_id, cur);
    }
    return (whQuery.data?.items ?? []).map((w) => {
      const s = agg.get(w.id) ?? { skus: 0, occupied: 0, available: 0, reserved: 0, damaged: 0 };
      return {
        id: w.id,
        code: w.code,
        name: w.name,
        status: w.status,
        skuCount: s.skus,
        occupiedUnits: s.occupied,
        availableUnits: s.available,
        reservedUnits: s.reserved,
        damagedUnits: s.damaged,
      };
    });
  }, [whQuery.data, balancesQuery.data]);

  const totalOccupied = rows.reduce((s, w) => s + w.occupiedUnits, 0);
  const totalAvailable = rows.reduce((s, w) => s + w.availableUnits, 0);
  const totalReserved = rows.reduce((s, w) => s + w.reservedUnits, 0);

  const columns: TableColumn<WarehousePerfRow>[] = [
    {
      key: "code",
      header: t("Gudang", "Warehouse"),
      sortValue: (r) => r.code,
      csvValue: (r) => r.code,
      render: (r) => <span className="font-mono font-bold">{r.code}</span>,
    },
    {
      key: "name",
      header: t("Nama Fasilitas", "Facility Name"),
      csvValue: (r) => r.name,
      render: (r) => <span className="font-semibold">{r.name}</span>,
    },
    {
      key: "skus",
      header: t("SKU Aktif", "Active SKUs"),
      align: "right",
      sortValue: (r) => r.skuCount,
      csvValue: (r) => r.skuCount,
      render: (r) => formatNumber(r.skuCount),
    },
    {
      key: "occupied",
      header: t("Stok Fisik", "Physical On-Hand"),
      align: "right",
      sortValue: (r) => r.occupiedUnits,
      csvValue: (r) => r.occupiedUnits,
      render: (r) => <strong>{formatNumber(r.occupiedUnits)}</strong>,
    },
    {
      key: "available",
      header: t("Siap Jual", "Available to Sell"),
      align: "right",
      sortValue: (r) => r.availableUnits,
      csvValue: (r) => r.availableUnits,
      render: (r) => <span className="font-bold text-[#059669]">{formatNumber(r.availableUnits)}</span>,
    },
    {
      key: "reserved",
      header: t("Dipesan", "Reserved"),
      align: "right",
      sortValue: (r) => r.reservedUnits,
      csvValue: (r) => r.reservedUnits,
      render: (r) => formatNumber(r.reservedUnits),
    },
    {
      key: "status",
      header: "Status",
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} />,
    },
  ];

  // Phone layout of one warehouse: name and code, SKUs, and the stock split into sellable and reserved.
  function mobileCard(r: WarehousePerfRow) {
    const sellPct = r.occupiedUnits > 0 ? Math.min(100, Math.round((r.availableUnits / r.occupiedUnits) * 100)) : 0;
    return (
      <div className="space-y-2.5">
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            <p className="truncate text-[14px] font-semibold text-[#0F172A]">{r.name}</p>
            <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px]">
              <span className="rounded-md bg-[#F1F5F9] px-1.5 py-0.5 font-mono font-semibold text-[#334155]">{r.code}</span>
              <span className="text-[#64748B]">{t("{n} SKU aktif", "{n} active SKUs", { n: formatNumber(r.skuCount) })}</span>
            </div>
          </div>
          <EnterpriseStatusBadge status={r.status} />
        </div>
        <div className="grid grid-cols-3 overflow-hidden rounded-xl border border-[#EEF2F7] text-center">
          <div className="px-1 py-1.5">
            <p className="text-[15px] leading-tight font-bold text-[#0F172A] tabular-nums">{formatNumber(r.occupiedUnits)}</p>
            <p className="text-[10px] font-semibold text-[#64748B]">{t("fisik", "on-hand")}</p>
          </div>
          <div className="border-x border-[#EEF2F7] bg-[#ECFDF5] px-1 py-1.5">
            <p className="text-[15px] leading-tight font-bold text-[#047857] tabular-nums">{formatNumber(r.availableUnits)}</p>
            <p className="text-[10px] font-semibold text-[#047857]/80">{t("siap jual", "sellable")}</p>
          </div>
          <div className="px-1 py-1.5">
            <p className="text-[15px] leading-tight font-bold text-[#007AFF] tabular-nums">{formatNumber(r.reservedUnits)}</p>
            <p className="text-[10px] font-semibold text-[#64748B]">{t("dipesan", "reserved")}</p>
          </div>
        </div>
        <div>
          <div className="mb-1 flex justify-between text-[11px] text-[#64748B]">
            <span>{t("Porsi siap jual", "Sellable share")}</span>
            <span className="font-semibold text-[#0F172A] tabular-nums">{sellPct}%</span>
          </div>
          <div className="h-1.5 overflow-hidden rounded-full bg-[#E2E8F0]">
            <div className="h-full rounded-full bg-[#34C759]" style={{ width: `${sellPct}%` }} />
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-4 sm:space-y-5">
      <EnterprisePageHeader
        category={tr("sync.repWhCategory")}
        title={tr("sync.repWhTitle")}
        description={tr("sync.repWhDesc")}
      />

      <div className="grid grid-cols-2 gap-2.5 sm:gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard label={tr("sync.repWhKpiActive")} value={formatNumber(rows.length)} />
        <EnterpriseKpiCard label={tr("sync.repWhKpiPhysical")} value={formatNumber(totalOccupied)} />
        <EnterpriseKpiCard label={tr("sync.repWhKpiAvailable")} value={formatNumber(totalAvailable)} tone="emerald" />
        <EnterpriseKpiCard label={tr("sync.repWhKpiReserved")} value={formatNumber(totalReserved)} />
      </div>

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(r) => r.id}
        searchMatcher={(r, q) => r.code.toLowerCase().includes(q) || r.name.toLowerCase().includes(q)}
        exportFilename="PROVIO-report-warehouse-performance.csv"
        mobileCard={mobileCard}
      />
    </div>
  );
}
