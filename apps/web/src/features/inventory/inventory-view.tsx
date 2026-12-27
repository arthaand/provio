"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowDownLeft, ArrowLeftRight, ArrowUpRight, Lock, ShieldAlert, Unlock } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { useIdempotencyKey, useWarehouses } from "@/features/stock/queries";
import { api, ApiError } from "@/lib/api/client";
import type { LedgerEntry } from "@/lib/api/types";
import { useCan } from "@/lib/auth/session";
import { ENTERPRISE_WAREHOUSES, type MasterSkuRecord } from "@/lib/enterprise/mock-data";
import {
  type ApiInventoryIntelligenceRow,
  ServerPaginationBar,
  ServerSearchBar,
  toMasterSkuRecord,
  useServerInventoryPage,
} from "@/lib/enterprise/use-server-inventory";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { formatNumber } from "@/lib/utils/format";

type StockOpType = "STOCK_IN" | "STOCK_OUT" | "LOCK" | "RELEASE";

// Ledger movement types a user may post for Stock In / Stock Out. Adjustments
// carry an explicit direction; the others have a fixed sign in the ledger domain.
const MOVEMENT_OPTIONS: Record<"STOCK_IN" | "STOCK_OUT", { value: string; label: string; direction: 1 | -1 }[]> = {
  STOCK_IN: [
    { value: "PURCHASE_RECEIPT", label: "Penerimaan Barang (PO / Supplier)", direction: 1 },
    { value: "CUSTOMER_RETURN", label: "Retur dari Customer", direction: 1 },
    { value: "STOCK_FOUND", label: "Barang Ditemukan", direction: 1 },
    { value: "STOCK_ADJUSTMENT", label: "Penyesuaian (+)", direction: 1 },
  ],
  STOCK_OUT: [
    { value: "STOCK_ADJUSTMENT", label: "Penyesuaian (−)", direction: -1 },
    { value: "SUPPLIER_RETURN", label: "Retur ke Supplier", direction: -1 },
    { value: "STOCK_LOSS", label: "Barang Hilang", direction: -1 },
    { value: "STOCK_DAMAGE", label: "Barang Rusak (pindah ke Damaged)", direction: -1 },
  ],
};

type MovementRequest = {
  warehouse_id: string;
  sku: string;
  movement_type: string;
  quantity: number;
  direction: number;
  reference_type: string;
  reference_id: string;
  reason: string;
  idempotency_key: string;
};

export function InventoryView() {
  const { tr } = useLocale();
  const canRead = useCan("inventory:read");
  const [warehouseFilter, setWarehouseFilter] = useState("");
  const {
    items: serverItems,
    total,
    summary,
    page,
    setPage,
    pageSize,
    totalPages,
    search,
    setSearch,
  } = useServerInventoryPage({ filter: "all", warehouseId: warehouseFilter, pageSize: 50 });
  const {
    activeStore,
    visibleStores,
    canViewAllStores,
    effectiveInventoryMode,
    sellerInventoryMode,
    setSellerInventoryMode,
    resolveStoreForAccountName,
  } = useSellerStores();
  const [localPatches, setLocalPatches] = useState<Record<string, MasterSkuRecord>>({});
  const [selected, setSelected] = useState<MasterSkuRecord | null>(null);
  const [opModal, setOpModal] = useState<{ type: StockOpType; sku?: MasterSkuRecord } | null>(null);
  const [opSkuId, setOpSkuId] = useState("");
  const [opSkuRecord, setOpSkuRecord] = useState<MasterSkuRecord | null>(null);
  const [opQty, setOpQty] = useState(50);
  const [opRef, setOpRef] = useState("REF-001");
  const [opReason, setOpReason] = useState("");
  const [notice, setNotice] = useState<string | null>(null);
  const [opMovementType, setOpMovementType] = useState("");
  const [opWarehouseId, setOpWarehouseId] = useState("");
  const [opError, setOpError] = useState<string | null>(null);

  const queryClient = useQueryClient();
  const warehousesQuery = useWarehouses();
  const idem = useIdempotencyKey();
  const movementMutation = useMutation({
    mutationFn: (body: MovementRequest) =>
      api<{ entry: LedgerEntry; replayed: boolean }>("/inventory/movements", { method: "POST", body }),
  });

  const [skuSearch, setSkuSearch] = useState("");
  const [skuDropdownOpen, setSkuDropdownOpen] = useState(false);

  const skuLookupQuery = useQuery({
    queryKey: ["inventory-intelligence", "op-autocomplete", skuSearch.trim()],
    queryFn: () => {
      const sp = new URLSearchParams({ limit: "25", offset: "0" });
      if (skuSearch.trim()) sp.set("q", skuSearch.trim());
      return api<{ items: ApiInventoryIntelligenceRow[] }>(`/inventory/intelligence?${sp.toString()}`);
    },
    enabled: canRead && !!opModal,
  });

  const rows = serverItems.map((item) => localPatches[item.id] ?? item);
  const filteredOpSkus = (skuLookupQuery.data?.items ?? []).map(toMasterSkuRecord);
  const selectedOpSku =
    rows.find((r) => r.id === opSkuId) ??
    filteredOpSkus.find((r) => r.id === opSkuId) ??
    opSkuRecord ??
    rows[0] ??
    null;

  function recompute(item: MasterSkuRecord): MasterSkuRecord {
    const sellable = Math.max(0, item.physicalStock - item.damagedStock - item.quarantinedStock);
    const availableStock = Math.max(0, sellable - item.reservedStock - item.safetyStock);
    return {
      ...item,
      availableStock,
      status: availableStock <= 0 ? "OUT_OF_STOCK" : availableStock <= item.safetyStock ? "LOW_STOCK" : "ACTIVE",
    };
  }

  const isLedgerOp = opModal?.type === "STOCK_IN" || opModal?.type === "STOCK_OUT";
  const movementOptions = isLedgerOp ? MOVEMENT_OPTIONS[opModal.type as "STOCK_IN" | "STOCK_OUT"] : [];
  const activeMovement = movementOptions.find((o) => o.value === opMovementType) ?? movementOptions[0];
  const warehouses = warehousesQuery.data ?? [];
  const effectiveWarehouseId = opWarehouseId || selectedOpSku?.warehouseId || warehouses[0]?.id || "";

  function openOperation(type: StockOpType) {
    setOpModal({ type });
    setOpMovementType("");
    setOpWarehouseId("");
    setOpError(null);
  }

  async function handleApplyOperation(e: React.FormEvent) {
    e.preventDefault();
    const base = selectedOpSku;
    if (!opModal || opQty <= 0 || !base) return;
    const targetId = base.id;

    if (opModal.type === "STOCK_IN" || opModal.type === "STOCK_OUT") {
      if (!activeMovement || !effectiveWarehouseId) {
        setOpError("Pilih jenis mutasi dan gudang terlebih dahulu.");
        return;
      }
      setOpError(null);
      try {
        const res = await movementMutation.mutateAsync({
          warehouse_id: effectiveWarehouseId,
          sku: base.sku,
          movement_type: activeMovement.value,
          quantity: opQty,
          direction: activeMovement.direction,
          reference_type: "MANUAL",
          reference_id: opRef.trim(),
          reason: opReason.trim(),
          idempotency_key: idem.key,
        });
        idem.renew();
        const entry = res.entry;
        setNotice(
          `${opModal.type === "STOCK_IN" ? "Stock In" : "Stock Out"} ${formatNumber(opQty)} unit ${base.sku} tercatat di ledger ` +
            `(LED-${entry.id.slice(0, 8).toUpperCase()}, saldo on-hand ${formatNumber(entry.on_hand_after)}). ` +
            (res.replayed
              ? "Permintaan yang sama sudah pernah diproses; tidak ada mutasi baru."
              : "Sinkronisasi stok ke marketplace dijadwalkan otomatis — pantau di Sync History."),
        );
        await Promise.all([
          queryClient.invalidateQueries({ queryKey: ["inventory-balances"] }),
          queryClient.invalidateQueries({ queryKey: ["inventory-intelligence"] }),
          queryClient.invalidateQueries({ queryKey: ["inventory-ledger"] }),
        ]);
        setLocalPatches((prev) => {
          const next = { ...prev };
          delete next[targetId];
          return next;
        });
        setOpModal(null);
        setOpReason("");
      } catch (err) {
        setOpError(err instanceof ApiError ? err.message : "Gagal mencatat mutasi stok. Coba lagi.");
      }
      return;
    }

    // Stock Lock / Release have no server endpoint yet: they only adjust this screen.
    const copy = { ...base };
    if (opModal.type === "LOCK") copy.quarantinedStock += opQty;
    if (opModal.type === "RELEASE") copy.quarantinedStock = Math.max(0, copy.quarantinedStock - opQty);
    setLocalPatches((prev) => ({ ...prev, [targetId]: recompute(copy) }));
    setNotice(`Simulasi ${opModal.type} ${opQty} unit hanya di tampilan ini — belum tersimpan ke server.`);
    setOpModal(null);
    setOpReason("");
  }

  const visibleCodes = new Set(visibleStores.map((vs) => vs.storeCode));
  const scopedRows = rows.filter((r) => {
    const ownerCode = resolveStoreForAccountName(r.mappings[0]?.storeName ?? "", r.sku).storeCode;
    if (!canViewAllStores && !visibleCodes.has(ownerCode)) return false;
    if (effectiveInventoryMode === "BY_STORE_WAREHOUSE" && activeStore && ownerCode !== activeStore.storeCode) {
      return false;
    }
    return true;
  });

  const totalPhysical = scopedRows.reduce((s, x) => s + x.physicalStock, 0);
  const totalAvailable = scopedRows.reduce((s, x) => s + x.availableStock, 0);
  const totalReserved = scopedRows.reduce((s, x) => s + x.reservedStock, 0);
  const totalAllocated = scopedRows.reduce((s, x) => s + x.allocatedStock, 0);
  const totalNonSellable = scopedRows.reduce((s, x) => s + x.damagedStock + x.quarantinedStock, 0);

  const columns: TableColumn<MasterSkuRecord>[] = [
    {
      key: "sku",
      header: "SKU, Store & Warehouse",
      sortValue: (r) => r.sku,
      csvValue: (r) => `${r.sku} (${r.warehouse})`,
      render: (r) => {
        const ownerStore = resolveStoreForAccountName(r.mappings[0]?.storeName ?? "", r.sku);
        return (
          <div>
            <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.sku}</p>
            <p className="text-[11.5px] text-[#64748B]">
              {effectiveInventoryMode === "CENTRALIZED" ? (
                <span className="font-semibold text-[#007AFF]">Terpusat (Seller)</span>
              ) : (
                <span className="font-semibold text-[#7C3AED]">{ownerStore.storeCode}</span>
              )}{" "}
              · {r.warehouse} · {r.binLocation}
            </p>
          </div>
        );
      },
    },
    {
      key: "productName",
      header: "Product",
      sortValue: (r) => r.productName,
      csvValue: (r) => r.productName,
      render: (r) => (
        <div className="max-w-[210px]">
          <p className="truncate font-semibold text-[#0F172A]">{r.productName}</p>
          <p className="truncate text-[11.5px] text-[#64748B]">{r.variant}</p>
        </div>
      ),
    },
    {
      key: "physical",
      header: "Physical",
      align: "right",
      sortValue: (r) => r.physicalStock,
      csvValue: (r) => r.physicalStock,
      render: (r) => <span className="font-bold text-[#0F172A]">{formatNumber(r.physicalStock)}</span>,
    },
    {
      key: "damagedQuarantined",
      header: "Damaged / Quar.",
      align: "right",
      sortValue: (r) => r.damagedStock + r.quarantinedStock,
      csvValue: (r) => r.damagedStock + r.quarantinedStock,
      render: (r) => (
        <span className="text-[#B45309]">
          {formatNumber(r.damagedStock)} / {formatNumber(r.quarantinedStock)}
        </span>
      ),
    },
    {
      key: "reserved",
      header: "Reserved",
      align: "right",
      sortValue: (r) => r.reservedStock,
      csvValue: (r) => r.reservedStock,
      render: (r) => <span className="font-medium text-[#007AFF]">{formatNumber(r.reservedStock)}</span>,
    },
    {
      key: "safety",
      header: "Safety",
      align: "right",
      sortValue: (r) => r.safetyStock,
      csvValue: (r) => r.safetyStock,
      render: (r) => <span className="text-[#64748B]">{formatNumber(r.safetyStock)}</span>,
    },
    {
      key: "available",
      header: "Available Stock",
      align: "right",
      sortValue: (r) => r.availableStock,
      csvValue: (r) => r.availableStock,
      render: (r) => <span className="font-extrabold text-[#059669]">{formatNumber(r.availableStock)}</span>,
    },
    {
      key: "allocated",
      header: "Allocated Quota",
      align: "right",
      sortValue: (r) => r.allocatedStock,
      csvValue: (r) => r.allocatedStock,
      render: (r) => (
        <span title="Kuota distribusi channel dari Available Stock (tidak mengurangi stok dua kali)" className="font-medium text-[#334155]">
          {formatNumber(r.allocatedStock)}
        </span>
      ),
    },
    {
      key: "incoming",
      header: "Incoming",
      align: "right",
      sortValue: (r) => r.incomingStock,
      csvValue: (r) => r.incomingStock,
      render: (r) => <span className="text-[#475569]">{formatNumber(r.incomingStock)}</span>,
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
        category={
          effectiveInventoryMode === "CENTRALIZED"
            ? "INVENTORY · MODE TERPUSAT (SHARED SELLER POOL)"
            : `INVENTORY · MODE PER STORE & WAREHOUSE${activeStore ? ` (${activeStore.storeCode})` : ""}`
        }
        title={
          effectiveInventoryMode === "CENTRALIZED"
            ? "Centralized Stock Management"
            : "Store & Warehouse Stock Management"
        }
        description="Inventory dapat dikelola terpusat oleh Seller atau dipisahkan per Store & Warehouse sesuai konfigurasi. Available Stock = (Physical − Damaged − Quarantined) − Reserved − Safety Stock."
        actions={
          <>
            <div className="inline-flex rounded-xl border border-[#DCE3EE] bg-white p-1 text-[12px]">
              <button
                type="button"
                onClick={() => setSellerInventoryMode("CENTRALIZED")}
                className={
                  sellerInventoryMode === "CENTRALIZED"
                    ? "rounded-lg bg-[#007AFF] px-2.5 py-1 font-bold text-white"
                    : "px-2.5 py-1 font-semibold text-[#475569]"
                }
              >
                Terpusat
              </button>
              <button
                type="button"
                onClick={() => setSellerInventoryMode("BY_STORE_WAREHOUSE")}
                className={
                  sellerInventoryMode === "BY_STORE_WAREHOUSE"
                    ? "rounded-lg bg-[#007AFF] px-2.5 py-1 font-bold text-white"
                    : "px-2.5 py-1 font-semibold text-[#475569]"
                }
              >
                Store & WH
              </button>
            </div>
            <button
              type="button"
              onClick={() => openOperation("STOCK_IN")}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-3.5 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
            >
              <ArrowDownLeft className="h-4 w-4" />
              <span>Stock In</span>
            </button>
            <button
              type="button"
              onClick={() => openOperation("STOCK_OUT")}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#1E293B] hover:bg-[#F8FAFC]"
            >
              <ArrowUpRight className="h-4 w-4" />
              <span>Stock Out</span>
            </button>
            <button
              type="button"
              onClick={() => openOperation("LOCK")}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#1E293B] hover:bg-[#F8FAFC]"
            >
              <Lock className="h-3.5 w-3.5" />
              <span>Stock Lock</span>
            </button>
            <button
              type="button"
              onClick={() => openOperation("RELEASE")}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#1E293B] hover:bg-[#F8FAFC]"
            >
              <Unlock className="h-3.5 w-3.5" />
              <span>Release</span>
            </button>
            <Link
              href="/stock-transfer"
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#007AFF] hover:bg-[#E6F2FF]"
            >
              <ArrowLeftRight className="h-3.5 w-3.5" />
              <span>Transfer</span>
            </Link>
          </>
        }
      />

      {notice && (
        <div className="flex items-center justify-between rounded-xl border border-[#BBF7D0] bg-[#F0FDF4] px-4 py-2.5 text-[13px] font-medium text-[#166534]">
          <span>{notice}</span>
          <button type="button" onClick={() => setNotice(null)} className="text-xs underline">
            Tutup
          </button>
        </div>
      )}

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-5">
        <EnterpriseKpiCard label={tr("inventory.invKpiPhysical")} value={formatNumber(totalPhysical)} subtext="Total on-hand gudang" />
        <EnterpriseKpiCard label={tr("inventory.invKpiAvailable")} value={formatNumber(totalAvailable)} subtext="Siap dialokasikan" tone="emerald" />
        <EnterpriseKpiCard label={tr("inventory.invKpiReserved")} value={formatNumber(totalReserved)} subtext="Order belum dikirim" />
        <EnterpriseKpiCard label={tr("inventory.invKpiAllocated")} value={formatNumber(totalAllocated)} subtext="Terdistribusi ke channel" />
        <EnterpriseKpiCard
          label={tr("inventory.invKpiDamaged")}
          value={formatNumber(totalNonSellable)}
          subtext="Dikecualikan dari stok jual"
          icon={<ShieldAlert className="h-4 w-4" />}
          tone="amber"
        />
      </div>

      <ServerSearchBar
        value={search}
        onChange={setSearch}
        placeholder="Cari SKU, SKU Induk, nama produk, variasi, atau kategori di server..."
        rightSlot={
          <select
            value={warehouseFilter}
            onChange={(e) => setWarehouseFilter(e.target.value)}
            className="h-9 rounded-lg border border-[#CBD5E1] bg-white px-3 text-[12.5px] font-medium"
          >
            <option value="">Semua Gudang ({formatNumber(summary.total_skus)} SKU)</option>
            {(warehouses.length > 0 ? warehouses : ENTERPRISE_WAREHOUSES).map((w) => (
              <option key={w.code} value={w.code}>
                {w.code}
              </option>
            ))}
          </select>
        }
      />

      <EnterpriseDataTable
        data={scopedRows}
        columns={columns}
        getRowId={(r) => `${r.id}-${r.warehouse}`}
        filters={[
          {
            key: "status",
            label: "Status",
            options: [
              { value: "ACTIVE", label: "Active" },
              { value: "LOW_STOCK", label: "Low Stock" },
              { value: "OUT_OF_STOCK", label: "Out of Stock" },
            ],
          },
        ]}
        filterMatcher={(r, f) => {
          if (f.status && f.status !== "ALL" && r.status !== f.status) return false;
          return true;
        }}
        exportFilename="sentrix-central-stock.csv"
        onRowClick={(r) => setSelected(r)}
      />

      <ServerPaginationBar
        page={page}
        totalPages={totalPages}
        total={total}
        pageSize={pageSize}
        onPageChange={setPage}
      />

      {/* Stock Formula & History Drawer */}
      <DetailDrawer
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected ? `Stock Breakdown · ${selected.sku}` : ""}
        subtitle={selected ? `${selected.productName} (${selected.warehouse})` : ""}
        badge={selected && <EnterpriseStatusBadge status={selected.status} />}
      >
        {selected && (
          <div className="space-y-4">
            <div className="rounded-xl border border-[#CCE4FF] bg-[#F8FAFF] p-4">
              <p className="text-[12px] font-bold text-[#004A99] uppercase">Perhitungan Invarian SENTRIX</p>
              <div className="mt-2.5 space-y-1.5 text-[13px]">
                <div className="flex justify-between">
                  <span>Physical On-Hand</span>
                  <strong>{formatNumber(selected.physicalStock)}</strong>
                </div>
                <div className="flex justify-between text-[#B45309]">
                  <span>− Damaged ({selected.damagedStock}) − Quarantined ({selected.quarantinedStock})</span>
                  <strong>− {formatNumber(selected.damagedStock + selected.quarantinedStock)}</strong>
                </div>
                <div className="flex justify-between border-t border-[#E2E8F0] pt-1 font-semibold">
                  <span>= Sellable Physical Stock</span>
                  <span>
                    {formatNumber(
                      Math.max(0, selected.physicalStock - selected.damagedStock - selected.quarantinedStock),
                    )}
                  </span>
                </div>
                <div className="flex justify-between text-[#007AFF]">
                  <span>− Reserved Stock (Pesanan Aktif)</span>
                  <strong>− {formatNumber(selected.reservedStock)}</strong>
                </div>
                <div className="flex justify-between text-[#64748B]">
                  <span>− Safety Stock</span>
                  <strong>− {formatNumber(selected.safetyStock)}</strong>
                </div>
                <div className="flex justify-between border-t border-[#CBD5E1] pt-1.5 text-[14px] font-extrabold text-[#059669]">
                  <span>= Available Stock</span>
                  <span>{formatNumber(selected.availableStock)} unit</span>
                </div>
              </div>
            </div>

            <div className="flex items-center justify-between rounded-xl border border-[#E6ECF5] p-3.5">
              <div>
                <p className="text-[12.5px] font-bold text-[#0F172A]">Riwayat Ledger SKU Ini</p>
                <p className="text-[11.5px] text-[#64748B]">Setiap pergerakan stok bersifat immutable & teraudit</p>
              </div>
              <Link
                href="/ledger"
                className="rounded-lg bg-[#E6F2FF] px-3 py-1.5 text-[12px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF]"
              >
                Lihat Stock History →
              </Link>
            </div>
          </div>
        )}
      </DetailDrawer>

      {/* Stock Operation Drawer */}
      <DetailDrawer
        open={!!opModal}
        onClose={() => setOpModal(null)}
        title={opModal ? `Post Operation · ${opModal.type.replace("_", " ")}` : ""}
        subtitle={
          isLedgerOp
            ? "Mencatat entri baru ke inventory_ledger secara idempotent, lalu stok otomatis dikirim ke marketplace"
            : "Simulasi tampilan — operasi ini belum tersimpan ke server"
        }
      >
        <form onSubmit={handleApplyOperation} className="space-y-4">
          {isLedgerOp && (
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Jenis Mutasi *</label>
                <select
                  value={activeMovement?.value ?? ""}
                  onChange={(e) => setOpMovementType(e.target.value)}
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
                >
                  {movementOptions.map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label}
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Gudang *</label>
                <select
                  value={effectiveWarehouseId}
                  onChange={(e) => setOpWarehouseId(e.target.value)}
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
                >
                  {warehouses.length === 0 && <option value="">Memuat gudang…</option>}
                  {warehouses.map((w) => (
                    <option key={w.id} value={w.id}>
                      {w.code} — {w.name}
                    </option>
                  ))}
                </select>
              </div>
            </div>
          )}
          <div className="relative">
            <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">
              Pilih SKU (Ketik SKU, Nama Produk, atau Varian) *
            </label>
            <input
              type="text"
              value={skuDropdownOpen ? skuSearch : selectedOpSku ? `${selectedOpSku.sku} — ${selectedOpSku.productName}` : skuSearch}
              onFocus={() => {
                setSkuDropdownOpen(true);
                setSkuSearch("");
              }}
              onChange={(e) => {
                setSkuSearch(e.target.value);
                setSkuDropdownOpen(true);
              }}
              placeholder="Ketik SKU-..., nama produk, atau varian..."
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] focus:border-[#007AFF] focus:outline-none"
            />
            {selectedOpSku && !skuDropdownOpen && (
              <p className="mt-1 text-[11px] text-[#64748B]">
                Varian: <strong className="text-[#0F172A]">{selectedOpSku.variant}</strong> · Gudang:{" "}
                <strong className="font-mono text-[#0F172A]">{selectedOpSku.warehouse}</strong> · Available:{" "}
                <strong className="text-[#059669]">{formatNumber(selectedOpSku.availableStock)}</strong>
              </p>
            )}
            {skuDropdownOpen && (
              <div className="absolute z-50 mt-1 max-h-64 w-full overflow-y-auto rounded-xl border border-[#CBD5E1] bg-white p-1 shadow-xl">
                {filteredOpSkus.length === 0 ? (
                  <p className="px-3 py-4 text-center text-[12px] text-[#64748B]">
                    Tidak ada SKU yang cocok dengan &ldquo;{skuSearch}&rdquo;
                  </p>
                ) : (
                  filteredOpSkus.map((r) => (
                    <button
                      key={r.id}
                      type="button"
                      onClick={() => {
                        setOpSkuId(r.id);
                        setOpSkuRecord(r);
                        setSkuSearch(`${r.sku} — ${r.productName}`);
                        setSkuDropdownOpen(false);
                      }}
                      className="flex w-full items-center justify-between gap-2 rounded-lg px-3 py-2 text-left hover:bg-[#E6F2FF]"
                    >
                      <div className="min-w-0">
                        <p className="truncate font-mono text-[12px] font-bold text-[#007AFF]">{r.sku}</p>
                        <p className="truncate text-[12px] text-[#0F172A]">{r.productName}</p>
                        <p className="truncate text-[11px] text-[#64748B]">
                          {r.variant} · {r.warehouse}
                        </p>
                      </div>
                      <span className="shrink-0 rounded-md bg-[#F0FDF4] px-2 py-0.5 font-mono text-[11px] font-bold text-[#059669]">
                        {formatNumber(r.availableStock)}
                      </span>
                    </button>
                  ))
                )}
              </div>
            )}
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Quantity *</label>
              <input
                type="number"
                min={1}
                required
                value={opQty}
                onChange={(e) => setOpQty(Number(e.target.value))}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Reference Document *</label>
              <input
                required
                value={opRef}
                onChange={(e) => setOpRef(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[13px]"
              />
            </div>
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Catatan Audit *</label>
            <textarea
              required
              rows={3}
              value={opReason}
              onChange={(e) => setOpReason(e.target.value)}
              placeholder="Contoh: Penerimaan PO supplier batch Desember / karantina QC..."
              className="w-full rounded-xl border border-[#CBD5E1] p-3 text-[13px]"
            />
          </div>
          {opError && (
            <p className="rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-3 py-2 text-[12.5px] font-medium text-[#B91C1C]">
              {opError}
            </p>
          )}
          <button
            type="submit"
            disabled={movementMutation.isPending}
            className="h-10 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
          >
            {isLedgerOp
              ? movementMutation.isPending
                ? "Mencatat…"
                : "Konfirmasi & Catat ke Ledger"
              : "Terapkan Simulasi"}
          </button>
        </form>
      </DetailDrawer>
    </div>
  );
}
