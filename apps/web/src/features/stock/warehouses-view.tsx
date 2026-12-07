"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Building2, Plus, Users, Warehouse } from "lucide-react";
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
import type { Balance, Page, Warehouse as ApiWarehouse } from "@/lib/api/types";
import { useCan } from "@/lib/auth/session";
import type { EnterpriseWarehouseRecord } from "@/lib/enterprise/mock-data";
import { cn, formatNumber } from "@/lib/utils/format";

export function WarehousesView() {
  const qc = useQueryClient();
  const canRead = useCan("catalog:read");
  const canWrite = useCan("catalog:write");
  const canInventory = useCan("inventory:read");

  const [localWarehouses, setLocalWarehouses] = useState<EnterpriseWarehouseRecord[]>([]);
  const [selected, setSelected] = useState<EnterpriseWarehouseRecord | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [city, setCity] = useState("");
  const [address, setAddress] = useState("");
  const [type, setType] = useState<EnterpriseWarehouseRecord["type"]>("FULFILLMENT");
  const [capacity, setCapacity] = useState(50000);

  const whQuery = useQuery({
    queryKey: ["warehouses"],
    queryFn: () => api<Page<ApiWarehouse>>("/warehouses", { query: { limit: 100 } }),
    enabled: canRead,
  });

  const balancesQuery = useQuery({
    queryKey: ["inventory-balances", "warehouses"],
    queryFn: () => api<Page<Balance>>("/inventory/balances", { query: { limit: 200 } }),
    enabled: canInventory,
  });

  const createWhMutation = useMutation({
    mutationFn: (body: { code: string; name: string }) =>
      api("/warehouses", { method: "POST", body }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["warehouses"] }),
  });

  const rows = useMemo<EnterpriseWarehouseRecord[]>(() => {
    const stockByWh = new Map<string, { onHand: number; available: number; reserved: number }>();
    for (const b of balancesQuery.data?.items ?? []) {
      const cur = stockByWh.get(b.warehouse_id) ?? { onHand: 0, available: 0, reserved: 0 };
      cur.onHand += b.on_hand;
      cur.available += b.available;
      cur.reserved += b.reserved;
      stockByWh.set(b.warehouse_id, cur);
    }

    const fromDb: EnterpriseWarehouseRecord[] = (whQuery.data?.items ?? []).map((w) => {
      const st = stockByWh.get(w.id) ?? { onHand: 0, available: 0, reserved: 0 };
      return {
        id: w.id,
        code: w.code,
        name: w.name,
        city: "—",
        address: "—",
        type: "FULFILLMENT",
        manager: "—",
        staffCount: 0,
        capacityUnits: 0,
        occupiedUnits: st.onHand,
        availableStock: st.available,
        reservedStock: st.reserved,
        status: w.status === "ACTIVE" ? "ACTIVE" : "INACTIVE",
      };
    });

    const dbCodes = new Set(fromDb.map((w) => w.code));
    return [...fromDb, ...localWarehouses.filter((l) => !dbCodes.has(l.code))];
  }, [whQuery.data, balancesQuery.data, localWarehouses]);

  const columns: TableColumn<EnterpriseWarehouseRecord>[] = [
    {
      key: "code",
      header: "Warehouse Code & Name",
      sortValue: (r) => r.code,
      csvValue: (r) => `${r.code} - ${r.name}`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.code}</p>
          <p className="font-semibold text-[#334155]">{r.name}</p>
        </div>
      ),
    },
    {
      key: "city",
      header: "Address & Location",
      sortValue: (r) => r.city,
      csvValue: (r) => `${r.city} - ${r.address}`,
      render: (r) => (
        <div className="max-w-[230px]">
          <p className="font-medium text-[#0F172A]">{r.city}</p>
          <p className="truncate text-[11.5px] text-[#64748B]">{r.address}</p>
        </div>
      ),
    },
    {
      key: "type",
      header: "Type",
      sortValue: (r) => r.type,
      csvValue: (r) => r.type,
      render: (r) => <EnterpriseStatusBadge status="ACTIVE" label={r.type.replace("_", " ")} />,
    },
    {
      key: "staff",
      header: "Manager & Staff",
      sortValue: (r) => r.staffCount,
      csvValue: (r) => `${r.manager} (${r.staffCount})`,
      render: (r) => (
        <div>
          <p className="font-medium text-[#0F172A]">{r.manager}</p>
          <p className="text-[11px] text-[#64748B]">{r.staffCount} personel operasional</p>
        </div>
      ),
    },
    {
      key: "capacity",
      header: "Storage Capacity",
      sortValue: (r) => (r.capacityUnits > 0 ? r.occupiedUnits / r.capacityUnits : 0),
      csvValue: (r) => `${r.occupiedUnits}/${r.capacityUnits}`,
      render: (r) => {
        const pct =
          r.capacityUnits > 0
            ? Math.min(100, Math.round((r.occupiedUnits / r.capacityUnits) * 100))
            : 0;
        return (
          <div className="w-40">
            <div className="mb-1 flex justify-between text-[11px] font-semibold">
              <span>{formatNumber(r.occupiedUnits)}</span>
              <span>{pct}%</span>
            </div>
            <div className="h-2 w-full overflow-hidden rounded-full bg-[#E2E8F0]">
              <div
                style={{ width: `${pct}%` }}
                className={cn("h-full rounded-full", pct > 85 ? "bg-[#F59E0B]" : "bg-[#007AFF]")}
              />
            </div>
          </div>
        );
      },
    },
    {
      key: "availableStock",
      header: "Available Stock",
      align: "right",
      sortValue: (r) => r.availableStock,
      csvValue: (r) => r.availableStock,
      render: (r) => <span className="font-bold text-[#059669]">{formatNumber(r.availableStock)}</span>,
    },
    {
      key: "status",
      header: "Status",
      sortValue: (r) => r.status,
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} />,
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="WAREHOUSE · MULTI-NODE NETWORK"
        title="Warehouse Management"
        description="Visibilitas penuh kapasitas penyimpanan, tim operasional, dan ketersediaan stok per pusat fulfillment, hub distribusi, maupun toko ritel."
        actions={
          canWrite && (
            <button
              type="button"
              onClick={() => setCreateOpen(true)}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
            >
              <Plus className="h-4 w-4" />
              <span>Add Warehouse Node</span>
            </button>
          )
        }
      />

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard label="Active Warehouses" value={formatNumber(rows.length)} icon={<Warehouse className="h-4 w-4" />} />
        <EnterpriseKpiCard label="Total Capacity" value={formatNumber(rows.reduce((s, x) => s + x.capacityUnits, 0))} subtext="Unit kapasitas rak" icon={<Building2 className="h-4 w-4" />} />
        <EnterpriseKpiCard label="Warehouse Staff" value={formatNumber(rows.reduce((s, x) => s + x.staffCount, 0))} subtext="Operator aktif" icon={<Users className="h-4 w-4" />} />
        <EnterpriseKpiCard label="Network Available Stock" value={formatNumber(rows.reduce((s, x) => s + x.availableStock, 0))} tone="emerald" />
      </div>

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(r) => r.id}
        isLoading={whQuery.isLoading}
        searchMatcher={(r, q) =>
          r.code.toLowerCase().includes(q) || r.name.toLowerCase().includes(q) || r.city.toLowerCase().includes(q)
        }
        exportFilename="sentrix-warehouses.csv"
        onRowClick={(r) => setSelected(r)}
      />

      <DetailDrawer
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected ? `${selected.code} — ${selected.name}` : ""}
        subtitle={selected?.address}
        badge={selected && <EnterpriseStatusBadge status={selected.status} />}
      >
        {selected && (
          <div className="space-y-3 rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-4 text-[13px]">
            <div className="flex justify-between">
              <span className="text-[#64748B]">Warehouse Manager</span>
              <strong>{selected.manager}</strong>
            </div>
            <div className="flex justify-between">
              <span className="text-[#64748B]">Warehouse Type</span>
              <strong>{selected.type}</strong>
            </div>
            <div className="flex justify-between">
              <span className="text-[#64748B]">Available / Reserved</span>
              <strong>
                {formatNumber(selected.availableStock)} / {formatNumber(selected.reservedStock)} unit
              </strong>
            </div>
          </div>
        )}
      </DetailDrawer>

      <DetailDrawer open={createOpen} onClose={() => setCreateOpen(false)} title="Register New Warehouse">
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            const normCode = code.trim().toUpperCase();
            const normName = name.trim();
            if (!normCode || !normName) return;
            try {
              await createWhMutation.mutateAsync({ code: normCode, name: normName });
            } catch {
              setLocalWarehouses((prev) => [
                ...prev,
                {
                  id: `wh-${Date.now()}`,
                  code: normCode,
                  name: normName,
                  city: city.trim() || "—",
                  address: address.trim() || "—",
                  type,
                  manager: "—",
                  staffCount: 0,
                  capacityUnits: capacity,
                  occupiedUnits: 0,
                  availableStock: 0,
                  reservedStock: 0,
                  status: "ACTIVE",
                },
              ]);
            }
            setCreateOpen(false);
            setCode("");
            setName("");
            setCity("");
            setAddress("");
          }}
          className="space-y-4"
        >
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Warehouse Code *</label>
              <input
                required
                value={code}
                onChange={(e) => setCode(e.target.value)}
                placeholder="WH-01"
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[13px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Warehouse Type</label>
              <select
                value={type}
                onChange={(e) => setType(e.target.value as EnterpriseWarehouseRecord["type"])}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                <option value="FULFILLMENT">Fulfillment Center</option>
                <option value="DISTRIBUTION">Distribution Hub</option>
                <option value="TRANSIT">Transit Cross-Dock</option>
                <option value="RETAIL_STORE">Retail Storefront</option>
                <option value="COLD_STORAGE">Cold Storage</option>
              </select>
            </div>
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Warehouse Name *</label>
            <input
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Gudang Utama"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Kota &amp; Provinsi</label>
            <input
              value={city}
              onChange={(e) => setCity(e.target.value)}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Alamat Lengkap</label>
            <input
              value={address}
              onChange={(e) => setAddress(e.target.value)}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Storage Capacity (Units)</label>
            <input
              type="number"
              min={0}
              value={capacity}
              onChange={(e) => setCapacity(Number(e.target.value))}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
            />
          </div>
          <button
            type="submit"
            className="h-10 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC]"
          >
            Simpan Gudang
          </button>
        </form>
      </DetailDrawer>
    </div>
  );
}
