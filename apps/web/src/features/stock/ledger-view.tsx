"use client";

import { useQuery } from "@tanstack/react-query";
import { History, Lock } from "lucide-react";
import { useMemo, useState } from "react";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { api } from "@/lib/api/client";
import type { LedgerEntry, Page } from "@/lib/api/types";
import { useCan } from "@/lib/auth/session";
import { cn, formatNumber } from "@/lib/utils/format";

type LedgerMovementRow = {
  id: string;
  entryNo: string;
  sku: string;
  productName: string;
  variantName: string;
  warehouse: string;
  movementType: string;
  onHandDelta: number;
  reservedDelta: number;
  onHandAfter: number;
  reference: string;
  actor: string;
  reason: string;
  createdAt: string;
};

export function LedgerView() {
  const canRead = useCan("inventory:read");
  const [selected, setSelected] = useState<LedgerMovementRow | null>(null);

  const ledgerQuery = useQuery({
    queryKey: ["inventory-ledger"],
    queryFn: () => api<Page<LedgerEntry>>("/inventory/ledger", { query: { limit: 100 } }),
    enabled: canRead,
  });

  const rows = useMemo<LedgerMovementRow[]>(() => {
    return (ledgerQuery.data?.items ?? []).map((e) => ({
      id: e.id,
      entryNo: `LED-${e.id.slice(0, 8).toUpperCase()}`,
      sku: e.sku,
      productName: e.product_name || "",
      variantName: e.variant_name || "",
      warehouse: e.warehouse,
      movementType: e.movement_type,
      onHandDelta: e.on_hand_delta,
      reservedDelta: e.reserved_delta,
      onHandAfter: e.on_hand_after,
      reference: `${e.reference_type}:${e.reference_id}`,
      actor: e.actor_id ? `${e.actor_type}:${e.actor_id}` : e.actor_type,
      reason: e.reason || "—",
      createdAt: new Date(e.created_at).toLocaleString("id-ID"),
    }));
  }, [ledgerQuery.data]);

  const inboundTotal = rows.filter((r) => r.onHandDelta > 0).reduce((s, r) => s + r.onHandDelta, 0);
  const outboundTotal = rows.filter((r) => r.onHandDelta < 0).reduce((s, r) => s + r.onHandDelta, 0);

  const columns: TableColumn<LedgerMovementRow>[] = [
    {
      key: "entryNo",
      header: "Entry ID & Time",
      sortValue: (r) => r.entryNo,
      csvValue: (r) => `${r.entryNo} (${r.createdAt})`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.entryNo}</p>
          <p className="text-[11px] text-[#64748B]">{r.createdAt}</p>
        </div>
      ),
    },
    {
      key: "product",
      header: "Produk & Variasi",
      sortValue: (r) => r.productName,
      csvValue: (r) => (r.variantName ? `${r.productName} (${r.variantName})` : r.productName),
      render: (r) => (
        <div className="max-w-[320px]">
          <p className="line-clamp-2 text-[12.5px] font-semibold text-[#0F172A]" title={r.productName}>
            {r.productName || "—"}
          </p>
          {r.variantName && <p className="text-[11px] text-[#64748B]">Variasi: {r.variantName}</p>}
        </div>
      ),
    },
    {
      key: "sku",
      header: "SKU & Warehouse",
      sortValue: (r) => r.sku,
      csvValue: (r) => `${r.sku} (${r.warehouse})`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-semibold text-[#0F172A]">{r.sku}</p>
          <p className="text-[11px] text-[#64748B]">{r.warehouse}</p>
        </div>
      ),
    },
    {
      key: "movementType",
      header: "Movement Type",
      sortValue: (r) => r.movementType,
      csvValue: (r) => r.movementType,
      render: (r) => <EnterpriseStatusBadge status="ACTIVE" label={r.movementType} />,
    },
    {
      key: "onHandDelta",
      header: "On-Hand Δ",
      align: "right",
      sortValue: (r) => r.onHandDelta,
      csvValue: (r) => r.onHandDelta,
      render: (r) => (
        <span
          className={cn(
            "font-bold",
            r.onHandDelta > 0 ? "text-[#059669]" : r.onHandDelta < 0 ? "text-[#DC2626]" : "text-[#64748B]",
          )}
        >
          {r.onHandDelta > 0 ? `+${formatNumber(r.onHandDelta)}` : formatNumber(r.onHandDelta)}
        </span>
      ),
    },
    {
      key: "reservedDelta",
      header: "Reserved Δ",
      align: "right",
      sortValue: (r) => r.reservedDelta,
      csvValue: (r) => r.reservedDelta,
      render: (r) => (
        <span className="font-semibold text-[#007AFF]">
          {r.reservedDelta > 0 ? `+${r.reservedDelta}` : r.reservedDelta}
        </span>
      ),
    },
    {
      key: "onHandAfter",
      header: "Balance After",
      align: "right",
      sortValue: (r) => r.onHandAfter,
      csvValue: (r) => r.onHandAfter,
      render: (r) => <span className="font-extrabold text-[#0F172A]">{formatNumber(r.onHandAfter)}</span>,
    },
    {
      key: "reference",
      header: "Reference & Actor",
      csvValue: (r) => `${r.reference} (${r.actor})`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12px] font-semibold text-[#0F172A]">{r.reference}</p>
          <p className="text-[11px] text-[#64748B]">{r.actor}</p>
        </div>
      ),
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="INVENTORY · IMMUTABLE STOCK LEDGER"
        title="Stock Movement (Append-Only Ledger)"
        description="Jurnal mutasi inventori abadi yang dilindungi trigger database anti-edit/hapus. Setiap perubahan saldo wajib memiliki referensi dokumen dan aktor yang teraudit."
      />

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard label="Ledger Integrity" value="Append-Only" subtext="Database trigger aktif" icon={<Lock className="h-4 w-4" />} tone="emerald" />
        <EnterpriseKpiCard label="Total Entries" value={formatNumber(rows.length)} subtext="Data aktual PostgreSQL" icon={<History className="h-4 w-4" />} />
        <EnterpriseKpiCard label="Inbound Units" value={`+${formatNumber(inboundTotal)}`} tone="emerald" />
        <EnterpriseKpiCard label="Outbound Units" value={formatNumber(outboundTotal)} />
      </div>

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(r) => r.id}
        isLoading={ledgerQuery.isLoading}
        searchMatcher={(r, q) =>
          r.sku.toLowerCase().includes(q) ||
          r.productName.toLowerCase().includes(q) ||
          r.variantName.toLowerCase().includes(q) ||
          r.reference.toLowerCase().includes(q) ||
          r.entryNo.toLowerCase().includes(q)
        }
        exportFilename="sentrix-immutable-ledger.csv"
        onRowClick={(r) => setSelected(r)}
      />

      <DetailDrawer
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected?.entryNo ?? ""}
        subtitle={
          selected
            ? [selected.productName, selected.variantName, selected.sku, selected.warehouse].filter(Boolean).join(" · ")
            : ""
        }
        badge={<EnterpriseStatusBadge status="APPROVED" label="Immutable Record" />}
      >
        {selected && (
          <div className="space-y-3 rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-4 text-[13px]">
            <div className="flex justify-between">
              <span className="text-[#64748B]">Movement Type</span>
              <span className="font-bold">{selected.movementType}</span>
            </div>
            <div className="flex justify-between">
              <span className="text-[#64748B]">Reference Document</span>
              <span className="font-mono font-semibold">{selected.reference}</span>
            </div>
            <div className="flex justify-between">
              <span className="text-[#64748B]">Actor</span>
              <span className="font-semibold">{selected.actor}</span>
            </div>
            <div className="border-t border-[#E2E8F0] pt-2">
              <p className="text-[#64748B]">Audit Reason:</p>
              <p className="mt-1 font-medium text-[#0F172A]">{selected.reason}</p>
            </div>
          </div>
        )}
      </DetailDrawer>
    </div>
  );
}
