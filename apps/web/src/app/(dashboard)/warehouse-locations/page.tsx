"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { MapPin, Pencil, Plus, Trash2 } from "lucide-react";
import { useState } from "react";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { api, errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { useLocale } from "@/lib/i18n";
import { formatNumber } from "@/lib/utils/format";

type ApiWarehouse = {
  id: string;
  code: string;
  name: string;
  status: string;
};

type ApiWarehouseLocation = {
  id: string;
  warehouse_id: string;
  warehouse_code: string;
  warehouse_name: string;
  location_code: string;
  zone_code: string;
  aisle_code: string;
  rack_code: string;
  bin_code: string;
  location_type: "RECEIVING" | "PICKING" | "BULK_STORAGE" | "PACKING" | "QUARANTINE" | "RETURNS";
  max_capacity: number;
  occupied_qty: number;
  status: "ACTIVE" | "FULL" | "MAINTENANCE" | "INACTIVE";
};

const LOCATION_TYPES = ["PICKING", "BULK_STORAGE", "RECEIVING", "PACKING", "QUARANTINE", "RETURNS"] as const;
const LOCATION_STATUSES = ["ACTIVE", "FULL", "MAINTENANCE", "INACTIVE"] as const;

export default function WarehouseLocationsPage() {
  const { t, tr } = useLocale();
  const queryClient = useQueryClient();
  const canWrite = useCan("catalog:write");

  const [warehouseFilter, setWarehouseFilter] = useState("");
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editing, setEditing] = useState<ApiWarehouseLocation | null>(null);
  const [saving, setSaving] = useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  const [warehouseId, setWarehouseId] = useState("");
  const [locationCode, setLocationCode] = useState("");
  const [zoneCode, setZoneCode] = useState("ZONE-A");
  const [aisleCode, setAisleCode] = useState("A01");
  const [rackCode, setRackCode] = useState("R01");
  const [binCode, setBinCode] = useState("B01");
  const [locationType, setLocationType] = useState<(typeof LOCATION_TYPES)[number]>("PICKING");
  const [maxCapacity, setMaxCapacity] = useState(1000);
  const [occupiedQty, setOccupiedQty] = useState(0);
  const [status, setStatus] = useState<(typeof LOCATION_STATUSES)[number]>("ACTIVE");

  const warehousesQuery = useQuery({
    queryKey: ["warehouses"],
    queryFn: () => api<{ items: ApiWarehouse[] }>("/warehouses"),
  });

  const locationsQuery = useQuery({
    queryKey: ["warehouse-locations", warehouseFilter],
    queryFn: () =>
      api<{ items: ApiWarehouseLocation[] }>("/warehouse-locations", {
        query: warehouseFilter ? { warehouse_id: warehouseFilter } : undefined,
      }),
  });

  const warehouses = warehousesQuery.data?.items ?? [];
  const locations = locationsQuery.data?.items ?? [];

  function openCreateDrawer() {
    setEditing(null);
    setWarehouseId(warehouseFilter || warehouses[0]?.id || "");
    setLocationCode("");
    setZoneCode("ZONE-A");
    setAisleCode("A01");
    setRackCode("R01");
    setBinCode("B01");
    setLocationType("PICKING");
    setMaxCapacity(1000);
    setOccupiedQty(0);
    setStatus("ACTIVE");
    setDrawerOpen(true);
  }

  function openEditDrawer(loc: ApiWarehouseLocation) {
    setEditing(loc);
    setWarehouseId(loc.warehouse_id);
    setLocationCode(loc.location_code);
    setZoneCode(loc.zone_code);
    setAisleCode(loc.aisle_code || "");
    setRackCode(loc.rack_code || "");
    setBinCode(loc.bin_code || "");
    setLocationType(loc.location_type);
    setMaxCapacity(loc.max_capacity);
    setOccupiedQty(loc.occupied_qty);
    setStatus(loc.status);
    setDrawerOpen(true);
  }

  async function handleSave(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setToast(null);
    try {
      const code =
        locationCode.trim().toUpperCase() ||
        [zoneCode, aisleCode, rackCode, binCode].filter(Boolean).join("-").toUpperCase();
      if (editing) {
        await api<ApiWarehouseLocation>(`/warehouse-locations/${encodeURIComponent(editing.id)}`, {
          method: "PUT",
          body: {
            zone_code: zoneCode.trim(),
            aisle_code: aisleCode.trim(),
            rack_code: rackCode.trim(),
            bin_code: binCode.trim(),
            location_type: locationType,
            max_capacity: maxCapacity,
            occupied_qty: occupiedQty,
            status,
          },
        });
        setToast({ tone: "ok", msg: `Lokasi ${editing.location_code} berhasil diperbarui.` });
      } else {
        await api<ApiWarehouseLocation>("/warehouse-locations", {
          method: "POST",
          body: {
            warehouse_id: warehouseId,
            location_code: code,
            zone_code: zoneCode.trim(),
            aisle_code: aisleCode.trim(),
            rack_code: rackCode.trim(),
            bin_code: binCode.trim(),
            location_type: locationType,
            max_capacity: maxCapacity,
            occupied_qty: occupiedQty,
            status,
          },
        });
        setToast({ tone: "ok", msg: `Lokasi ${code} berhasil dibuat.` });
      }
      await queryClient.invalidateQueries({ queryKey: ["warehouse-locations"] });
      setDrawerOpen(false);
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setSaving(false);
    }
  }

  async function handleDelete(loc: ApiWarehouseLocation) {
    setBusyId(loc.id);
    setToast(null);
    try {
      await api(`/warehouse-locations/${encodeURIComponent(loc.id)}`, { method: "DELETE" });
      await queryClient.invalidateQueries({ queryKey: ["warehouse-locations"] });
      setToast({ tone: "ok", msg: `Lokasi ${loc.location_code} dihapus.` });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setBusyId(null);
    }
  }

  const columns: TableColumn<ApiWarehouseLocation>[] = [
    {
      key: "location_code",
      header: "Bin Barcode / Code",
      sortValue: (r) => r.location_code,
      csvValue: (r) => r.location_code,
      render: (r) => <span className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.location_code}</span>,
    },
    {
      key: "warehouse_code",
      header: "Warehouse & Zone",
      sortValue: (r) => r.warehouse_code,
      csvValue: (r) => `${r.warehouse_code} - ${r.zone_code}`,
      render: (r) => (
        <div>
          <p className="font-semibold text-[#0F172A]">
            {r.warehouse_code} {r.warehouse_name ? `— ${r.warehouse_name}` : ""}
          </p>
          <p className="text-[11.5px] text-[#64748B]">{r.zone_code}</p>
        </div>
      ),
    },
    {
      key: "rack_code",
      header: "Aisle / Rack / Bin",
      csvValue: (r) => `${r.aisle_code || "-"} / ${r.rack_code || "-"} / ${r.bin_code || "-"}`,
      render: (r) => (
        <span className="font-mono text-[12px] text-[#334155]">
          {[r.aisle_code, r.rack_code, r.bin_code].filter(Boolean).join(" · ") || "—"}
        </span>
      ),
    },
    {
      key: "location_type",
      header: "Function",
      sortValue: (r) => r.location_type,
      csvValue: (r) => r.location_type,
      render: (r) => <EnterpriseStatusBadge status="ACTIVE" label={r.location_type} />,
    },
    {
      key: "occupied_qty",
      header: "Occupancy",
      align: "right",
      sortValue: (r) => r.occupied_qty,
      csvValue: (r) => `${r.occupied_qty}/${r.max_capacity}`,
      render: (r) => (
        <span className="font-semibold">
          {formatNumber(r.occupied_qty)} / {formatNumber(r.max_capacity)}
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
    {
      key: "actions",
      header: "Aksi",
      align: "right",
      render: (r) =>
        canWrite ? (
          <div className="inline-flex items-center gap-1.5" onClick={(e) => e.stopPropagation()}>
            <button
              type="button"
              onClick={() => openEditDrawer(r)}
              className="inline-flex h-7 items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-2 text-[11.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
            >
              <Pencil className="h-3 w-3" />
              <span>Edit</span>
            </button>
            <button
              type="button"
              disabled={busyId === r.id}
              onClick={() => void handleDelete(r)}
              className="inline-flex h-7 items-center gap-1 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-2 text-[11.5px] font-semibold text-[#B91C1C] hover:bg-[#FEE2E2] disabled:opacity-50"
            >
              <Trash2 className="h-3 w-3" />
            </button>
          </div>
        ) : null,
    },
  ];

  // Phone layout of one bin: code and function, where it is, how full it is, and the actions.
  function mobileCard(r: ApiWarehouseLocation) {
    const pct = r.max_capacity > 0 ? Math.min(100, Math.round((r.occupied_qty / r.max_capacity) * 100)) : 0;
    return (
      <div className="space-y-2.5">
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            <p className="font-mono text-[14px] font-bold text-[#0F172A]">{r.location_code}</p>
            <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px]">
              <span className="rounded-md bg-[#EFF6FF] px-1.5 py-0.5 font-semibold text-[#1D4ED8]">{r.warehouse_code}</span>
              {r.zone_code && <span className="rounded-md bg-[#F1F5F9] px-1.5 py-0.5 font-semibold text-[#334155]">{r.zone_code}</span>}
              <span className="rounded-md bg-[#F5F3FF] px-1.5 py-0.5 font-semibold text-[#6D28D9]">{r.location_type}</span>
            </div>
          </div>
          <EnterpriseStatusBadge status={r.status === "FULL" ? "LOW_STOCK" : r.status} label={r.status} />
        </div>
        <p className="text-[11.5px] text-[#64748B]">
          {t("Lorong / Rak / Bin", "Aisle / Rack / Bin")}:{" "}
          <span className="font-mono font-medium text-[#334155]">
            {[r.aisle_code, r.rack_code, r.bin_code].filter(Boolean).join(" · ") || "—"}
          </span>
        </p>
        <div>
          <div className="mb-1 flex justify-between text-[11.5px]">
            <span className="text-[#64748B]">{t("Terisi", "Occupied")}</span>
            <span className="font-semibold text-[#0F172A] tabular-nums">
              {formatNumber(r.occupied_qty)} / {formatNumber(r.max_capacity)}
            </span>
          </div>
          <div className="h-2 w-full overflow-hidden rounded-full bg-[#E2E8F0]">
            <div style={{ width: `${pct}%` }} className={pct > 85 ? "h-full rounded-full bg-[#F59E0B]" : "h-full rounded-full bg-[#007AFF]"} />
          </div>
        </div>
        {canWrite && (
          <div className="flex gap-2" onClick={(e) => e.stopPropagation()}>
            <button
              type="button"
              onClick={() => openEditDrawer(r)}
              className="inline-flex h-9 flex-1 items-center justify-center gap-1 rounded-lg border border-[#DCE3EE] bg-white text-[12px] font-semibold text-[#334155]"
            >
              <Pencil className="h-3.5 w-3.5" />
              {t("Edit", "Edit")}
            </button>
            <button
              type="button"
              disabled={busyId === r.id}
              onClick={() => void handleDelete(r)}
              aria-label={t("Hapus lokasi {code}", "Delete location {code}", { code: r.location_code })}
              className="inline-flex h-9 w-11 items-center justify-center rounded-lg border border-[#FECACA] bg-[#FEF2F2] text-[#B91C1C] disabled:opacity-50"
            >
              <Trash2 className="h-4 w-4" />
            </button>
          </div>
        )}
      </div>
    );
  }

  return (
    <div className="space-y-4 sm:space-y-5">
      <EnterprisePageHeader
        category={tr("inventory.locCategory")}
        title={tr("inventory.locTitle")}
        description={tr("inventory.locDesc")}
        actions={
          <div className="grid w-full grid-cols-1 gap-2 sm:flex sm:w-auto sm:flex-wrap sm:items-center">
            <select
              value={warehouseFilter}
              onChange={(e) => setWarehouseFilter(e.target.value)}
              aria-label={t("Filter gudang", "Warehouse filter")}
              className="h-10 w-full rounded-xl border border-[#DCE3EE] bg-white px-3 text-[13px] font-semibold text-[#0F172A] sm:h-9 sm:w-auto sm:text-[12.5px]"
            >
              <option value="">{t("Semua gudang ({n})", "All warehouses ({n})", { n: warehouses.length })}</option>
              {warehouses.map((w) => (
                <option key={w.id} value={w.id}>
                  {w.code} — {w.name}
                </option>
              ))}
            </select>
            {canWrite && (
              <button
                type="button"
                disabled={warehouses.length === 0}
                onClick={openCreateDrawer}
                className="inline-flex h-10 items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[13px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50 sm:h-9 sm:text-[12.5px]"
              >
                <Plus className="h-4 w-4" />
                <span>{t("Tambah Lokasi Bin", "Add Bin Location")}</span>
              </button>
            )}
          </div>
        }
      />

      {toast && (
        <div
          className={`flex items-start justify-between gap-3 rounded-xl border px-3.5 py-2.5 text-[13px] font-medium sm:items-center sm:px-4 ${toast.tone === "ok"
              ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
              : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]"
            }`}
        >
          <span className="min-w-0 break-words">{toast.msg}</span>
          <button type="button" onClick={() => setToast(null)} className="shrink-0 text-xs underline">
            {t("Tutup", "Close")}
          </button>
        </div>
      )}

      <div className="grid grid-cols-2 gap-2.5 sm:gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard label={tr("inventory.locKpiRegistered")} value={formatNumber(locations.length)} icon={<MapPin className="h-4 w-4" />} />
        <EnterpriseKpiCard
          label={tr("inventory.locKpiPicking")}
          value={formatNumber(locations.filter((b) => b.location_type === "PICKING").length)}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label={tr("inventory.locKpiQuarantine")}
          value={formatNumber(locations.filter((b) => b.location_type === "QUARANTINE").length)}
          tone="amber"
        />
        <EnterpriseKpiCard
          label={tr("inventory.locKpiFull")}
          value={formatNumber(locations.filter((b) => b.status === "FULL").length)}
        />
      </div>

      <EnterpriseDataTable
        data={locations}
        columns={columns}
        getRowId={(r) => r.id}
        isLoading={locationsQuery.isLoading}
        searchMatcher={(r, q) =>
          r.location_code.toLowerCase().includes(q) ||
          r.warehouse_code.toLowerCase().includes(q) ||
          r.warehouse_name.toLowerCase().includes(q) ||
          r.zone_code.toLowerCase().includes(q)
        }
        exportFilename="PROVIO-warehouse-locations.csv"
        mobileCard={mobileCard}
      />

      <DetailDrawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        title={editing ? `Edit Lokasi ${editing.location_code}` : "Add Rack / Bin Location"}
      >
        <form onSubmit={(e) => void handleSave(e)} className="space-y-4">
          {!editing && (
            <>
              <div>
                <label className="mb-1 block text-[12px] font-semibold">Warehouse *</label>
                <select
                  required
                  value={warehouseId}
                  onChange={(e) => setWarehouseId(e.target.value)}
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
                >
                  {warehouses.map((w) => (
                    <option key={w.id} value={w.id}>
                      {w.code} — {w.name}
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label className="mb-1 block text-[12px] font-semibold">Bin Barcode / Location Code</label>
                <input
                  value={locationCode}
                  onChange={(e) => setLocationCode(e.target.value.toUpperCase())}
                  placeholder="Otomatis dari Zone-Aisle-Rack-Bin jika kosong"
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px] uppercase"
                />
              </div>
            </>
          )}

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Zone *</label>
              <input
                required
                value={zoneCode}
                onChange={(e) => setZoneCode(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Aisle</label>
              <input
                value={aisleCode}
                onChange={(e) => setAisleCode(e.target.value.toUpperCase())}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px] uppercase"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Rack</label>
              <input
                value={rackCode}
                onChange={(e) => setRackCode(e.target.value.toUpperCase())}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px] uppercase"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Bin</label>
              <input
                value={binCode}
                onChange={(e) => setBinCode(e.target.value.toUpperCase())}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px] uppercase"
              />
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Function / Type</label>
              <select
                value={locationType}
                onChange={(e) => setLocationType(e.target.value as (typeof LOCATION_TYPES)[number])}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                {LOCATION_TYPES.map((t) => (
                  <option key={t} value={t}>
                    {t}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Status</label>
              <select
                value={status}
                onChange={(e) => setStatus(e.target.value as (typeof LOCATION_STATUSES)[number])}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                {LOCATION_STATUSES.map((s) => (
                  <option key={s} value={s}>
                    {s}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Max Capacity (pcs)</label>
              <input
                type="number"
                min={0}
                value={maxCapacity}
                onChange={(e) => setMaxCapacity(Number(e.target.value))}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Occupied Qty (pcs)</label>
              <input
                type="number"
                min={0}
                value={occupiedQty}
                onChange={(e) => setOccupiedQty(Number(e.target.value))}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              />
            </div>
          </div>

          <button
            type="submit"
            disabled={saving}
            className="h-10 w-full rounded-xl bg-[#007AFF] text-[13px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
          >
            {saving ? "Menyimpan..." : editing ? "Simpan Perubahan" : "Simpan Lokasi Bin"}
          </button>
        </form>
      </DetailDrawer>
    </div>
  );
}
