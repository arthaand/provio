"use client";

import { MapPin, Plus } from "lucide-react";
import { useState } from "react";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterprisePreviewBanner,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { ENTERPRISE_BINS, ENTERPRISE_WAREHOUSES, type BinLocationRecord } from "@/lib/enterprise/mock-data";
import { formatNumber } from "@/lib/utils/format";

export default function WarehouseLocationsPage() {
  const [bins, setBins] = useState<BinLocationRecord[]>(ENTERPRISE_BINS);
  const [open, setOpen] = useState(false);
  const [wh, setWh] = useState("WH-JKT-01");
  const [locCode, setLocCode] = useState("");
  const [zone, setZone] = useState("Zone A (Fast Moving)");
  const [rack, setRack] = useState("R-05");
  const bin = "B-01";
  const [maxCap, setMaxCap] = useState(1200);

  const columns: TableColumn<BinLocationRecord>[] = [
    {
      key: "locationCode",
      header: "Bin Barcode / Code",
      sortValue: (r) => r.locationCode,
      csvValue: (r) => r.locationCode,
      render: (r) => <span className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.locationCode}</span>,
    },
    {
      key: "warehouseCode",
      header: "Warehouse & Zone",
      sortValue: (r) => r.warehouseCode,
      csvValue: (r) => `${r.warehouseCode} - ${r.zone}`,
      render: (r) => (
        <div>
          <p className="font-semibold text-[#0F172A]">{r.warehouseCode}</p>
          <p className="text-[11.5px] text-[#64748B]">{r.zone}</p>
        </div>
      ),
    },
    {
      key: "rack",
      header: "Rack / Bin",
      csvValue: (r) => `${r.rack} / ${r.bin}`,
      render: (r) => (
        <span className="font-mono text-[12px] text-[#334155]">
          {r.rack} · {r.bin}
        </span>
      ),
    },
    {
      key: "type",
      header: "Function",
      sortValue: (r) => r.type,
      csvValue: (r) => r.type,
      render: (r) => <EnterpriseStatusBadge status="ACTIVE" label={r.type} />,
    },
    {
      key: "occupiedQty",
      header: "Occupancy",
      align: "right",
      sortValue: (r) => r.occupiedQty,
      csvValue: (r) => `${r.occupiedQty}/${r.maxCapacity}`,
      render: (r) => (
        <span className="font-semibold">
          {formatNumber(r.occupiedQty)} / {formatNumber(r.maxCapacity)}
        </span>
      ),
    },
    {
      key: "status",
      header: "Status",
      sortValue: (r) => r.status,
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status === "FULL" ? "LOW_STOCK" : r.status} label={r.status} />,
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="WAREHOUSE · RACK & BIN TOPOLOGY"
        title="Warehouse Locations (Zone / Rack / Bin)"
        description="Pemetaan lokasi penyimpanan presisi untuk mempercepat alur Putaway dan meminimalkan jarak jalan staf saat Wave Picking."
        actions={
          <button
            type="button"
            onClick={() => setOpen(true)}
            className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
          >
            <Plus className="h-4 w-4" />
            <span>Create Bin Location</span>
          </button>
        }
      />

      <EnterprisePreviewBanner
        moduleName="Warehouse Locations (Zone / Rack / Bin)"
        productionAlternative={{ label: "Buka Warehouse Management", href: "/warehouses" }}
      />

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard label="Registered Bins" value={formatNumber(bins.length)} icon={<MapPin className="h-4 w-4" />} />
        <EnterpriseKpiCard label="Picking Face Bins" value={formatNumber(bins.filter((b) => b.type === "PICKING").length)} tone="emerald" />
        <EnterpriseKpiCard label="Quarantine Bins" value={formatNumber(bins.filter((b) => b.type === "QUARANTINE").length)} tone="amber" />
        <EnterpriseKpiCard label="Full Capacity Bins" value={formatNumber(bins.filter((b) => b.status === "FULL").length)} />
      </div>

      <EnterpriseDataTable
        data={bins}
        columns={columns}
        getRowId={(r) => r.id}
        searchMatcher={(r, q) =>
          r.locationCode.toLowerCase().includes(q) ||
          r.warehouseCode.toLowerCase().includes(q) ||
          r.zone.toLowerCase().includes(q)
        }
        exportFilename="sentrix-warehouse-locations.csv"
      />

      <DetailDrawer open={open} onClose={() => setOpen(false)} title="Add Rack / Bin Location">
        <form
          onSubmit={(e) => {
            e.preventDefault();
            setBins((prev) => [
              {
                id: `bin-${Date.now()}`,
                warehouseCode: wh,
                locationCode: locCode.trim().toUpperCase() || `Z-A-${rack}-${bin}`,
                zone,
                rack,
                bin,
                type: "PICKING",
                skuCount: 0,
                occupiedQty: 0,
                maxCapacity: maxCap,
                status: "ACTIVE",
              },
              ...prev,
            ]);
            setOpen(false);
            setLocCode("");
          }}
          className="space-y-4"
        >
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Warehouse</label>
            <select
              value={wh}
              onChange={(e) => setWh(e.target.value)}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
            >
              {ENTERPRISE_WAREHOUSES.map((w) => (
                <option key={w.code} value={w.code}>
                  {w.code} — {w.name}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Location Code</label>
            <input
              value={locCode}
              onChange={(e) => setLocCode(e.target.value)}
              placeholder="Z-A-R05-B01"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[13px]"
            />
          </div>
          <div className="grid grid-cols-3 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Zone</label>
              <input value={zone} onChange={(e) => setZone(e.target.value)} className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]" />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Rack</label>
              <input value={rack} onChange={(e) => setRack(e.target.value)} className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]" />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Max Units</label>
              <input type="number" value={maxCap} onChange={(e) => setMaxCap(Number(e.target.value))} className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]" />
            </div>
          </div>
          <button type="submit" className="h-10 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC]">
            Simpan Lokasi Bin
          </button>
        </form>
      </DetailDrawer>
    </div>
  );
}
