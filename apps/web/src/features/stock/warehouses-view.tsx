"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Building2, MapPin, Pencil, Plus, Users, Warehouse } from "lucide-react";
import Link from "next/link";
import { useMemo, useState } from "react";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { api, errorMessage } from "@/lib/api/client";
import type { Page } from "@/lib/api/types";
import { useCan } from "@/lib/auth/session";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

type ApiWarehouseFull = {
  id: string;
  code: string;
  name: string;
  warehouse_type?: string;
  city?: string;
  address?: string;
  manager_name?: string;
  staff_count?: number;
  capacity_units?: number;
  bin_count?: number;
  bin_capacity?: number;
  occupied_units?: number;
  available_stock?: number;
  reserved_stock?: number;
  status: string;
  created_at: string;
};

type WarehouseRow = {
  id: string;
  code: string;
  name: string;
  warehouseType: string;
  city: string;
  address: string;
  managerName: string;
  staffCount: number;
  capacityUnits: number;
  binCount: number;
  occupiedUnits: number;
  availableStock: number;
  reservedStock: number;
  status: "ACTIVE" | "INACTIVE";
};

const WAREHOUSE_TYPES = [
  { value: "FULFILLMENT", label: "Fulfillment Center" },
  { value: "DISTRIBUTION", label: "Distribution Hub" },
  { value: "TRANSIT", label: "Transit Cross-Dock" },
  { value: "RETAIL_STORE", label: "Retail Storefront" },
  { value: "COLD_STORAGE", label: "Cold Storage" },
] as const;

export function WarehousesView() {
  const { t, tr } = useLocale();
  const qc = useQueryClient();
  const canRead = useCan("catalog:read");
  const canWrite = useCan("catalog:write");

  const [selected, setSelected] = useState<WarehouseRow | null>(null);
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<WarehouseRow | null>(null);
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [city, setCity] = useState("");
  const [address, setAddress] = useState("");
  const [managerName, setManagerName] = useState("");
  const [staffCount, setStaffCount] = useState(0);
  const [warehouseType, setWarehouseType] = useState("FULFILLMENT");
  const [capacity, setCapacity] = useState(50000);
  const [status, setStatus] = useState<"ACTIVE" | "INACTIVE">("ACTIVE");

  const whQuery = useQuery({
    queryKey: ["warehouses"],
    queryFn: () => api<Page<ApiWarehouseFull>>("/warehouses", { query: { limit: 100 } }),
    enabled: canRead,
  });

  const saveWhMutation = useMutation({
    mutationFn: async (payload: {
      id?: string;
      code: string;
      name: string;
      warehouse_type: string;
      city: string;
      address: string;
      manager_name: string;
      staff_count: number;
      capacity_units: number;
      status: string;
    }) => {
      const { id, ...body } = payload;
      if (id) {
        return api(`/warehouses/${encodeURIComponent(id)}`, {
          method: "PUT",
          body,
        });
      }
      return api("/warehouses", { method: "POST", body });
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["warehouses"] }),
  });

  const rows = useMemo<WarehouseRow[]>(() => {
    return (whQuery.data?.items ?? []).map((w) => {
      const effectiveCap = (w.capacity_units ?? 0) > 0 ? (w.capacity_units ?? 0) : (w.bin_capacity ?? 0);
      return {
        id: w.id,
        code: w.code,
        name: w.name,
        warehouseType: w.warehouse_type || "FULFILLMENT",
        city: w.city || "",
        address: w.address || "",
        managerName: w.manager_name || "",
        staffCount: w.staff_count ?? 0,
        capacityUnits: effectiveCap,
        binCount: w.bin_count ?? 0,
        occupiedUnits: w.occupied_units ?? 0,
        availableStock: w.available_stock ?? 0,
        reservedStock: w.reserved_stock ?? 0,
        status: w.status === "ACTIVE" ? "ACTIVE" : "INACTIVE",
      };
    });
  }, [whQuery.data]);

  function openCreate() {
    setEditing(null);
    setCode("");
    setName("");
    setCity("");
    setAddress("");
    setManagerName("");
    setStaffCount(0);
    setWarehouseType("FULFILLMENT");
    setCapacity(50000);
    setStatus("ACTIVE");
    setFormOpen(true);
  }

  function openEdit(r: WarehouseRow) {
    setEditing(r);
    setCode(r.code);
    setName(r.name);
    setCity(r.city);
    setAddress(r.address);
    setManagerName(r.managerName);
    setStaffCount(r.staffCount);
    setWarehouseType(r.warehouseType || "FULFILLMENT");
    setCapacity(r.capacityUnits);
    setStatus(r.status);
    setFormOpen(true);
  }

  const columns: TableColumn<WarehouseRow>[] = [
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
      csvValue: (r) => `${r.city || "-"} - ${r.address || "-"}`,
      render: (r) => (
        <div className="max-w-[230px]">
          <p className="font-medium text-[#0F172A]">{r.city || "—"}</p>
          <p className="truncate text-[11.5px] text-[#64748B]">{r.address || "Belum diisi"}</p>
        </div>
      ),
    },
    {
      key: "type",
      header: "Type & Bins",
      sortValue: (r) => r.warehouseType,
      csvValue: (r) => `${r.warehouseType} (${r.binCount} bin)`,
      render: (r) => (
        <div className="space-y-1">
          <EnterpriseStatusBadge status="ACTIVE" label={r.warehouseType.replace("_", " ")} />
          <p className="text-[11px] text-[#64748B]">{formatNumber(r.binCount)} lokasi bin</p>
        </div>
      ),
    },
    {
      key: "staff",
      header: "Manager & Staff",
      sortValue: (r) => r.staffCount,
      csvValue: (r) => `${r.managerName || "-"} (${r.staffCount})`,
      render: (r) => (
        <div>
          <p className="font-medium text-[#0F172A]">{r.managerName || "—"}</p>
          <p className="text-[11px] text-[#64748B]">{formatNumber(r.staffCount)} personel operasional</p>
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
              <span>
                {formatNumber(r.occupiedUnits)}
                {r.capacityUnits > 0 ? ` / ${formatNumber(r.capacityUnits)}` : ""}
              </span>
              <span>{r.capacityUnits > 0 ? `${pct}%` : "—"}</span>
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
    {
      key: "actions",
      header: "Aksi",
      align: "right",
      render: (r) =>
        canWrite ? (
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              openEdit(r);
            }}
            className="inline-flex h-7 items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-2.5 text-[11.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
          >
            <Pencil className="h-3 w-3" />
            <span>Edit</span>
          </button>
        ) : null,
    },
  ];

  // Phone layout of one warehouse: code and name, where it is, how full it is, stock and the edit button.
  function mobileCard(r: WarehouseRow) {
    const pct = r.capacityUnits > 0 ? Math.min(100, Math.round((r.occupiedUnits / r.capacityUnits) * 100)) : 0;
    return (
      <div className="space-y-2.5">
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            <p className="truncate text-[14px] font-semibold text-[#0F172A]">{r.name}</p>
            <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px]">
              <span className="rounded-md bg-[#F1F5F9] px-1.5 py-0.5 font-mono font-semibold text-[#334155]">{r.code}</span>
              <span className="rounded-md bg-[#EFF6FF] px-1.5 py-0.5 font-semibold text-[#1D4ED8]">{r.warehouseType.replace("_", " ")}</span>
              {r.city && <span className="truncate text-[#64748B]">{r.city}</span>}
            </div>
          </div>
          <EnterpriseStatusBadge status={r.status} />
        </div>
        <div>
          <div className="mb-1 flex justify-between text-[11.5px]">
            <span className="text-[#64748B]">{t("Kapasitas terpakai", "Capacity used")}</span>
            <span className="font-semibold text-[#0F172A] tabular-nums">
              {formatNumber(r.occupiedUnits)}
              {r.capacityUnits > 0 ? ` / ${formatNumber(r.capacityUnits)} (${pct}%)` : ""}
            </span>
          </div>
          <div className="h-2 w-full overflow-hidden rounded-full bg-[#E2E8F0]">
            <div style={{ width: `${pct}%` }} className={cn("h-full rounded-full", pct > 85 ? "bg-[#F59E0B]" : "bg-[#007AFF]")} />
          </div>
        </div>
        <div className="grid grid-cols-3 overflow-hidden rounded-xl border border-[#EEF2F7] text-center">
          <div className="bg-[#ECFDF5] px-1 py-1.5">
            <p className="text-[15px] leading-tight font-bold text-[#047857] tabular-nums">{formatNumber(r.availableStock)}</p>
            <p className="text-[10px] font-semibold text-[#047857]/80">{t("stok tersedia", "available")}</p>
          </div>
          <div className="border-x border-[#EEF2F7] px-1 py-1.5">
            <p className="text-[15px] leading-tight font-bold text-[#0F172A] tabular-nums">{formatNumber(r.binCount)}</p>
            <p className="text-[10px] font-semibold text-[#64748B]">{t("lokasi bin", "bins")}</p>
          </div>
          <div className="px-1 py-1.5">
            <p className="text-[15px] leading-tight font-bold text-[#0F172A] tabular-nums">{formatNumber(r.staffCount)}</p>
            <p className="text-[10px] font-semibold text-[#64748B]">{t("personel", "staff")}</p>
          </div>
        </div>
        <div className="flex items-center justify-between gap-2 text-[11.5px]">
          <span className="min-w-0 truncate text-[#64748B]">
            {t("Manajer", "Manager")}: <span className="font-medium text-[#0F172A]">{r.managerName || "—"}</span>
          </span>
          {canWrite && (
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                openEdit(r);
              }}
              className="inline-flex h-9 shrink-0 items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-3 text-[12px] font-semibold text-[#334155]"
            >
              <Pencil className="h-3.5 w-3.5" />
              {t("Edit", "Edit")}
            </button>
          )}
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-4 sm:space-y-5">
      <EnterprisePageHeader
        category={tr("inventory.whCategory")}
        title={tr("inventory.whTitle")}
        description={tr("inventory.whDesc")}
        actions={
          <div className="grid w-full grid-cols-2 gap-2 sm:flex sm:w-auto sm:flex-wrap sm:items-center">
            <Link
              href="/warehouse-locations"
              className="inline-flex h-10 items-center justify-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC] sm:h-9"
            >
              <MapPin className="h-4 w-4 text-[#007AFF]" />
              <span>{t("Kelola Lokasi Bin", "Manage Bins")}</span>
            </Link>
            {canWrite && (
              <button
                type="button"
                onClick={openCreate}
                className="inline-flex h-10 items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] sm:h-9"
              >
                <Plus className="h-4 w-4" />
                <span>{t("Tambah Gudang", "Add Warehouse")}</span>
              </button>
            )}
          </div>
        }
      />

      {toast && (
        <div
          className={`flex items-center justify-between rounded-xl border px-4 py-2.5 text-[13px] font-medium ${toast.tone === "ok"
              ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
              : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]"
            }`}
        >
          <span>{toast.msg}</span>
          <button type="button" onClick={() => setToast(null)} className="ml-3 text-xs underline">
            Tutup
          </button>
        </div>
      )}

      <div className="grid grid-cols-2 gap-2.5 sm:gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={tr("inventory.whKpiActive")}
          value={formatNumber(rows.filter((x) => x.status === "ACTIVE").length)}
          subtext={`Total ${formatNumber(rows.length)} gudang`}
          icon={<Warehouse className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={tr("inventory.whKpiCapacity")}
          value={formatNumber(rows.reduce((s, x) => s + x.capacityUnits, 0))}
          subtext={`${formatNumber(rows.reduce((s, x) => s + x.binCount, 0))} lokasi bin terdaftar`}
          icon={<Building2 className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={tr("inventory.whKpiStaff")}
          value={formatNumber(rows.reduce((s, x) => s + x.staffCount, 0))}
          subtext="Operator aktif"
          icon={<Users className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={tr("inventory.whKpiStock")}
          value={formatNumber(rows.reduce((s, x) => s + x.availableStock, 0))}
          tone="emerald"
        />
      </div>

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(r) => r.id}
        isLoading={whQuery.isLoading}
        searchMatcher={(r, q) =>
          r.code.toLowerCase().includes(q) ||
          r.name.toLowerCase().includes(q) ||
          r.city.toLowerCase().includes(q) ||
          r.managerName.toLowerCase().includes(q)
        }
        exportFilename="PROVIO-warehouses.csv"
        onRowClick={(r) => setSelected(r)}
        mobileCard={mobileCard}
      />

      <DetailDrawer
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected ? `${selected.code} — ${selected.name}` : ""}
        subtitle={selected?.address || selected?.city || "Detail gudang"}
        badge={selected && <EnterpriseStatusBadge status={selected.status} />}
      >
        {selected && (
          <div className="space-y-4">
            <div className="space-y-3 rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-4 text-[13px]">
              <div className="flex justify-between gap-2">
                <span className="text-[#64748B]">Warehouse Manager</span>
                <strong>{selected.managerName || "—"}</strong>
              </div>
              <div className="flex justify-between gap-2">
                <span className="text-[#64748B]">Staff Operasional</span>
                <strong>{formatNumber(selected.staffCount)} personel</strong>
              </div>
              <div className="flex justify-between gap-2">
                <span className="text-[#64748B]">Warehouse Type</span>
                <strong>{selected.warehouseType}</strong>
              </div>
              <div className="flex justify-between gap-2">
                <span className="text-[#64748B]">Kota / Alamat</span>
                <strong className="text-right">{[selected.city, selected.address].filter(Boolean).join(" · ") || "—"}</strong>
              </div>
              <div className="flex justify-between gap-2">
                <span className="text-[#64748B]">Lokasi Bin Terdaftar</span>
                <strong>{formatNumber(selected.binCount)} bin</strong>
              </div>
              <div className="flex justify-between gap-2">
                <span className="text-[#64748B]">Available / Reserved</span>
                <strong>
                  {formatNumber(selected.availableStock)} / {formatNumber(selected.reservedStock)} unit
                </strong>
              </div>
            </div>
            <div className="flex gap-2">
              {canWrite && (
                <button
                  type="button"
                  onClick={() => {
                    const target = selected;
                    setSelected(null);
                    openEdit(target);
                  }}
                  className="inline-flex h-9 flex-1 items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-3 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
                >
                  <Pencil className="h-3.5 w-3.5" />
                  <span>Edit Gudang</span>
                </button>
              )}
              <Link
                href="/warehouse-locations"
                className="inline-flex h-9 flex-1 items-center justify-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
              >
                <MapPin className="h-3.5 w-3.5 text-[#007AFF]" />
                <span>Lokasi Bin</span>
              </Link>
            </div>
          </div>
        )}
      </DetailDrawer>

      <DetailDrawer
        open={formOpen}
        onClose={() => setFormOpen(false)}
        title={editing ? `Edit Gudang ${editing.code}` : "Register New Warehouse"}
      >
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            setToast(null);
            const normCode = code.trim().toUpperCase();
            const normName = name.trim();
            if (!normCode || !normName) return;
            try {
              await saveWhMutation.mutateAsync({
                id: editing?.id,
                code: normCode,
                name: normName,
                warehouse_type: warehouseType,
                city: city.trim(),
                address: address.trim(),
                manager_name: managerName.trim(),
                staff_count: staffCount,
                capacity_units: capacity,
                status,
              });
              setFormOpen(false);
              setToast({
                tone: "ok",
                msg: editing ? `Gudang ${normCode} berhasil diperbarui.` : `Gudang ${normCode} berhasil dibuat.`,
              });
            } catch (err) {
              setToast({ tone: "err", msg: errorMessage(err) });
            }
          }}
          className="space-y-4"
        >
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Warehouse Code *</label>
              <input
                required
                disabled={Boolean(editing)}
                value={code}
                onChange={(e) => setCode(e.target.value.toUpperCase())}
                placeholder="WH-01"
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[13px] uppercase disabled:bg-[#F1F5F9]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Warehouse Type</label>
              <select
                value={warehouseType}
                onChange={(e) => setWarehouseType(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                {WAREHOUSE_TYPES.map((t) => (
                  <option key={t.value} value={t.value}>
                    {t.label}
                  </option>
                ))}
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
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Kota &amp; Provinsi</label>
              <input
                value={city}
                onChange={(e) => setCity(e.target.value)}
                placeholder="Jakarta Barat, DKI Jakarta"
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Status</label>
              <select
                value={status}
                onChange={(e) => setStatus(e.target.value as "ACTIVE" | "INACTIVE")}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                <option value="ACTIVE">ACTIVE</option>
                <option value="INACTIVE">INACTIVE</option>
              </select>
            </div>
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Alamat Lengkap</label>
            <input
              value={address}
              onChange={(e) => setAddress(e.target.value)}
              placeholder="Jl. Raya Gudang No. 12"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
            />
          </div>
          <div className="grid grid-cols-3 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Warehouse Manager</label>
              <input
                value={managerName}
                onChange={(e) => setManagerName(e.target.value)}
                placeholder="Nama PIC"
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Jumlah Staff</label>
              <input
                type="number"
                min={0}
                value={staffCount}
                onChange={(e) => setStaffCount(Math.max(0, Number(e.target.value)))}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Capacity (Units)</label>
              <input
                type="number"
                min={0}
                value={capacity}
                onChange={(e) => setCapacity(Math.max(0, Number(e.target.value)))}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
              />
            </div>
          </div>
          <button
            type="submit"
            disabled={saveWhMutation.isPending}
            className="h-10 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
          >
            {saveWhMutation.isPending ? "Menyimpan..." : editing ? "Simpan Perubahan" : "Simpan Gudang"}
          </button>
        </form>
      </DetailDrawer>
    </div>
  );
}
