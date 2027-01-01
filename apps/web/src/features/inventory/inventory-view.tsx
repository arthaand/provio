"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowDownLeft, ArrowLeftRight, ArrowUpRight, Lock, PackageX, ShieldAlert, Unlock } from "lucide-react";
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
import { ProductThumb } from "@/components/ui/product-thumb";
import { useIdempotencyKey, useWarehouses } from "@/features/stock/queries";
import { api, ApiError } from "@/lib/api/client";
import type { LedgerEntry } from "@/lib/api/types";
import { useCan } from "@/lib/auth/session";
import type { MasterSkuRecord } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import {
  type ApiInventoryIntelligenceRow,
  type InventoryStatusFilter,
  ServerSearchBar,
  toMasterSkuRecord,
  useServerInventoryPage,
} from "@/lib/enterprise/use-server-inventory";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

type StockOpType = "STOCK_IN" | "STOCK_OUT" | "LOCK" | "RELEASE";
type T = (id: string, en: string, vars?: Record<string, string | number>) => string;

// Ledger movement types a user may post for Stock In / Stock Out. Adjustments
// carry an explicit direction; the others have a fixed sign in the ledger domain.
const MOVEMENT_OPTIONS: Record<
  "STOCK_IN" | "STOCK_OUT",
  { value: string; label: (t: T) => string; direction: 1 | -1 }[]
> = {
  STOCK_IN: [
    { value: "PURCHASE_RECEIPT", label: (t) => t("Penerimaan Barang (PO / Supplier)", "Goods receipt (PO / supplier)"), direction: 1 },
    { value: "CUSTOMER_RETURN", label: (t) => t("Retur dari Customer", "Customer return"), direction: 1 },
    { value: "STOCK_FOUND", label: (t) => t("Barang Ditemukan", "Stock found"), direction: 1 },
    { value: "STOCK_ADJUSTMENT", label: (t) => t("Penyesuaian (+)", "Adjustment (+)"), direction: 1 },
  ],
  STOCK_OUT: [
    { value: "STOCK_ADJUSTMENT", label: (t) => t("Penyesuaian (−)", "Adjustment (−)"), direction: -1 },
    { value: "SUPPLIER_RETURN", label: (t) => t("Retur ke Supplier", "Return to supplier"), direction: -1 },
    { value: "STOCK_LOSS", label: (t) => t("Barang Hilang", "Stock lost"), direction: -1 },
    { value: "STOCK_DAMAGE", label: (t) => t("Barang Rusak (pindah ke Damaged)", "Damaged (moved to Damaged)"), direction: -1 },
  ],
};

const OP_TITLE: Record<StockOpType, (t: T) => string> = {
  STOCK_IN: () => "Stock In",
  STOCK_OUT: () => "Stock Out",
  LOCK: (t) => t("Stock Lock (simulasi)", "Stock Lock (simulation)"),
  RELEASE: (t) => t("Release (simulasi)", "Release (simulation)"),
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
  const { t, tr } = useLocale();
  const canRead = useCan("inventory:read");
  const canWrite = useCan("inventory:write");
  const [warehouseFilter, setWarehouseFilter] = useState("");
  const [statusFilter, setStatusFilter] = useState<InventoryStatusFilter>("all");
  const {
    items: serverItems,
    total,
    summary,
    isLoading,
    page,
    setPage,
    pageSize,
    setPageSize,
    totalPages,
    search,
    setSearch,
  } = useServerInventoryPage({ filter: statusFilter, warehouseId: warehouseFilter, pageSize: 50 });
  const { activeStore, effectiveInventoryMode, sellerInventoryMode, setSellerInventoryMode } = useSellerStores();
  const [localPatches, setLocalPatches] = useState<Record<string, MasterSkuRecord>>({});
  const [selected, setSelected] = useState<MasterSkuRecord | null>(null);
  const [opModal, setOpModal] = useState<{ type: StockOpType } | null>(null);
  const [opSkuId, setOpSkuId] = useState("");
  const [opSkuRecord, setOpSkuRecord] = useState<MasterSkuRecord | null>(null);
  const [opQty, setOpQty] = useState(1);
  const [opRef, setOpRef] = useState("");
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
    rows.find((r) => r.id === opSkuId) ?? filteredOpSkus.find((r) => r.id === opSkuId) ?? opSkuRecord ?? null;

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
    // Every operation starts clean: the SKU must be picked on purpose.
    setOpModal({ type });
    setOpSkuId("");
    setOpSkuRecord(null);
    setSkuSearch("");
    setSkuDropdownOpen(false);
    setOpQty(1);
    setOpRef("");
    setOpReason("");
    setOpMovementType("");
    setOpWarehouseId("");
    setOpError(null);
  }

  async function handleApplyOperation(e: React.FormEvent) {
    e.preventDefault();
    const base = selectedOpSku;
    if (!opModal) return;
    if (!base) {
      setOpError(t("Pilih SKU terlebih dahulu.", "Pick a SKU first."));
      return;
    }
    if (!Number.isInteger(opQty) || opQty <= 0) {
      setOpError(t("Quantity harus bilangan bulat lebih dari 0.", "Quantity must be a whole number above 0."));
      return;
    }
    const targetId = base.id;

    if (opModal.type === "STOCK_IN" || opModal.type === "STOCK_OUT") {
      if (!activeMovement || !effectiveWarehouseId) {
        setOpError(t("Pilih jenis mutasi dan gudang terlebih dahulu.", "Pick a movement type and warehouse first."));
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
        const vars = {
          op: opModal.type === "STOCK_IN" ? "Stock In" : "Stock Out",
          qty: formatNumber(opQty),
          sku: base.sku,
          entry: `LED-${entry.id.slice(0, 8).toUpperCase()}`,
          onHand: formatNumber(entry.on_hand_after),
        };
        setNotice(
          t(
            "{op} {qty} unit {sku} tercatat di ledger ({entry}, saldo on-hand {onHand}).",
            "{op} of {qty} units of {sku} recorded in the ledger ({entry}, on-hand balance {onHand}).",
            vars,
          ) +
            " " +
            (res.replayed
              ? t(
                  "Permintaan yang sama sudah pernah diproses; tidak ada mutasi baru.",
                  "The same request was already processed; no new movement.",
                )
              : t(
                  "Sinkronisasi stok ke marketplace dijadwalkan otomatis — pantau di Sync History.",
                  "Stock sync to marketplaces is scheduled automatically — follow it in Sync History.",
                )),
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
        setOpError(
          err instanceof ApiError ? err.message : t("Gagal mencatat mutasi stok. Coba lagi.", "Could not record the stock movement. Try again."),
        );
      }
      return;
    }

    // Stock Lock / Release have no server endpoint yet: they only adjust this screen.
    const copy = { ...base };
    if (opModal.type === "LOCK") copy.quarantinedStock += opQty;
    if (opModal.type === "RELEASE") copy.quarantinedStock = Math.max(0, copy.quarantinedStock - opQty);
    setLocalPatches((prev) => ({ ...prev, [targetId]: recompute(copy) }));
    setNotice(
      t(
        "Simulasi {op} {qty} unit hanya di tampilan ini — belum tersimpan ke server dan hilang saat halaman dimuat ulang.",
        "Simulated {op} of {qty} units on this screen only — not saved to the server and gone after a reload.",
        { op: opModal.type === "LOCK" ? "Lock" : "Release", qty: formatNumber(opQty) },
      ),
    );
    setOpModal(null);
    setOpReason("");
  }

  // The API already limits rows to the active Seller Store (X-Store-ID). Rows carry no
  // channel mappings here, so a second filter in the browser would guess the owner store wrongly.
  const storeCodeLabel = effectiveInventoryMode === "CENTRALIZED" ? "" : activeStore?.storeCode ?? "";

  const columns: TableColumn<MasterSkuRecord>[] = [
    {
      key: "sku",
      header: t("SKU & Gudang", "SKU & Warehouse"),
      sortValue: (r) => r.sku,
      csvValue: (r) => `${r.sku} (${r.warehouse})`,
      render: (r) => (
        <div className="flex items-center gap-2.5">
          <ProductThumb url={r.imageUrl || r.parentImageUrl} className="h-9 w-9" />
          <div className="min-w-0">
            <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.sku}</p>
            <p className="text-[11.5px] text-[#64748B]">
              {effectiveInventoryMode === "CENTRALIZED" ? (
                <span className="font-semibold text-[#007AFF]">{t("Terpusat", "Centralized")}</span>
              ) : storeCodeLabel ? (
                <span className="font-semibold text-[#7C3AED]">{storeCodeLabel}</span>
              ) : null}{" "}
              · {r.warehouse}
            </p>
          </div>
        </div>
      ),
    },
    {
      key: "productName",
      header: t("Produk", "Product"),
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
      header: t("Fisik", "Physical"),
      align: "right",
      sortValue: (r) => r.physicalStock,
      csvValue: (r) => r.physicalStock,
      render: (r) => <span className="font-bold text-[#0F172A]">{formatNumber(r.physicalStock)}</span>,
    },
    {
      key: "damagedQuarantined",
      header: t("Rusak / Karantina", "Damaged / Quar."),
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
      header: t("Dipesan", "Reserved"),
      align: "right",
      sortValue: (r) => r.reservedStock,
      csvValue: (r) => r.reservedStock,
      render: (r) => <span className="font-medium text-[#007AFF]">{formatNumber(r.reservedStock)}</span>,
    },
    {
      key: "safety",
      header: t("Stok Aman", "Safety"),
      align: "right",
      sortValue: (r) => r.safetyStock,
      csvValue: (r) => r.safetyStock,
      render: (r) => <span className="text-[#64748B]">{formatNumber(r.safetyStock)}</span>,
    },
    {
      key: "available",
      header: t("Tersedia", "Available"),
      align: "right",
      sortValue: (r) => r.availableStock,
      csvValue: (r) => r.availableStock,
      render: (r) => <span className="font-extrabold text-[#059669]">{formatNumber(r.availableStock)}</span>,
    },
    {
      key: "incoming",
      header: t("Masuk", "Incoming"),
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

  // Phone layout of one SKU: photo, names, the stock that matters, then the breakdown.
  function mobileCard(r: MasterSkuRecord) {
    const nonSellable = r.damagedStock + r.quarantinedStock;
    return (
      <div className="flex gap-3">
        <ProductThumb url={r.imageUrl || r.parentImageUrl} className="h-14 w-14 rounded-xl" />
        <div className="min-w-0 flex-1">
          <div className="flex items-start justify-between gap-2">
            <div className="min-w-0">
              <p className="line-clamp-2 text-[13.5px] leading-snug font-semibold text-[#0F172A]">{r.productName}</p>
              {r.variant && r.variant !== "Default" && (
                <p className="truncate text-[11.5px] text-[#64748B]">{r.variant}</p>
              )}
            </div>
            <EnterpriseStatusBadge status={r.status} />
          </div>
          <div className="mt-1.5 flex flex-wrap items-center gap-1.5 text-[11px]">
            <span className="rounded-md bg-[#F1F5F9] px-1.5 py-0.5 font-mono font-semibold text-[#334155]">{r.sku}</span>
            <span className="rounded-md bg-[#EFF6FF] px-1.5 py-0.5 font-semibold text-[#1D4ED8]">{r.warehouse}</span>
            {storeCodeLabel && (
              <span className="rounded-md bg-[#F5F3FF] px-1.5 py-0.5 font-semibold text-[#7C3AED]">{storeCodeLabel}</span>
            )}
          </div>
          <div className="mt-2.5 grid grid-cols-3 overflow-hidden rounded-xl border border-[#EEF2F7] text-center">
            <div className="bg-[#ECFDF5] px-1 py-1.5">
              <p className="text-[16px] leading-tight font-extrabold text-[#047857] tabular-nums">{formatNumber(r.availableStock)}</p>
              <p className="text-[10px] font-semibold text-[#047857]/80">{t("Tersedia", "Available")}</p>
            </div>
            <div className="border-x border-[#EEF2F7] px-1 py-1.5">
              <p className="text-[15px] leading-tight font-bold text-[#0F172A] tabular-nums">{formatNumber(r.physicalStock)}</p>
              <p className="text-[10px] font-semibold text-[#64748B]">{t("Fisik", "Physical")}</p>
            </div>
            <div className="px-1 py-1.5">
              <p className="text-[15px] leading-tight font-bold text-[#007AFF] tabular-nums">{formatNumber(r.reservedStock)}</p>
              <p className="text-[10px] font-semibold text-[#64748B]">{t("Dipesan", "Reserved")}</p>
            </div>
          </div>
          <p className="mt-1.5 flex flex-wrap gap-x-3 gap-y-0.5 text-[11px] text-[#64748B]">
            <span>
              {t("Aman", "Safety")} <strong className="text-[#334155]">{formatNumber(r.safetyStock)}</strong>
            </span>
            <span>
              {t("Masuk", "Incoming")} <strong className="text-[#334155]">{formatNumber(r.incomingStock)}</strong>
            </span>
            {nonSellable > 0 && (
              <span className="text-[#B45309]">
                {t("Rusak/karantina", "Damaged/quar.")} <strong>{formatNumber(nonSellable)}</strong>
              </span>
            )}
          </p>
        </div>
      </div>
    );
  }

  const actionBtn =
    "inline-flex h-10 items-center justify-center gap-1.5 rounded-xl px-3.5 text-[12.5px] font-semibold sm:h-9";
  const simBadge = (
    <span className="rounded-full bg-[#FEF3C7] px-1.5 py-px text-[9.5px] font-bold tracking-wide text-[#92400E] uppercase">
      {t("Simulasi", "Sim")}
    </span>
  );
  const simTitle = t(
    "Simulasi: hanya mengubah tampilan ini, belum tersimpan ke server",
    "Simulation: only changes this screen, not saved to the server",
  );
  const kpiScope = search.trim() || warehouseFilter || statusFilter !== "all"
    ? t("Sesuai filter", "Matching the filters")
    : t("Semua SKU", "All SKUs");

  return (
    <div className="space-y-4 sm:space-y-5">
      <EnterprisePageHeader
        category={
          effectiveInventoryMode === "CENTRALIZED"
            ? t("INVENTORI · MODE TERPUSAT", "INVENTORY · CENTRALIZED MODE")
            : t("INVENTORI · MODE PER TOKO & GUDANG", "INVENTORY · PER STORE & WAREHOUSE MODE") +
              (activeStore ? ` (${activeStore.storeCode})` : "")
        }
        title={
          effectiveInventoryMode === "CENTRALIZED"
            ? t("Stok Terpusat", "Centralized Stock")
            : t("Stok per Toko & Gudang", "Store & Warehouse Stock")
        }
        description={t(
          "Stok tersedia = (Fisik − Rusak − Karantina) − Dipesan − Stok Aman. Setiap perubahan tercatat di ledger.",
          "Available = (Physical − Damaged − Quarantined) − Reserved − Safety stock. Every change is recorded in the ledger.",
        )}
        actions={
          <div className="grid w-full grid-cols-6 gap-2 sm:flex sm:w-auto sm:flex-wrap sm:items-center">
            <div
              className="col-span-6 grid grid-cols-2 rounded-xl border border-[#DCE3EE] bg-white p-1 text-[12px] sm:inline-flex"
              title={t("Cara tampilan stok dikelompokkan di browser ini", "How stock is grouped on this browser")}
            >
              {(["CENTRALIZED", "BY_STORE_WAREHOUSE"] as const).map((mode) => (
                <button
                  key={mode}
                  type="button"
                  onClick={() => setSellerInventoryMode(mode)}
                  className={
                    sellerInventoryMode === mode
                      ? "rounded-lg bg-[#007AFF] px-2.5 py-2 font-bold text-white sm:py-1"
                      : "px-2.5 py-2 font-semibold text-[#475569] sm:py-1"
                  }
                >
                  {mode === "CENTRALIZED" ? t("Terpusat", "Centralized") : t("Toko & Gudang", "Store & WH")}
                </button>
              ))}
            </div>
            {canWrite && (
              <>
                <button
                  type="button"
                  onClick={() => openOperation("STOCK_IN")}
                  className={cn(actionBtn, "col-span-3 bg-[#007AFF] text-white hover:bg-[#0062CC]")}
                >
                  <ArrowDownLeft className="h-4 w-4" />
                  <span>Stock In</span>
                </button>
                <button
                  type="button"
                  onClick={() => openOperation("STOCK_OUT")}
                  className={cn(actionBtn, "col-span-3 border border-[#DCE3EE] bg-white text-[#1E293B] hover:bg-[#F8FAFC]")}
                >
                  <ArrowUpRight className="h-4 w-4" />
                  <span>Stock Out</span>
                </button>
                <button
                  type="button"
                  title={simTitle}
                  onClick={() => openOperation("LOCK")}
                  className={cn(actionBtn, "col-span-2 border border-dashed border-[#CBD5E1] bg-white px-2 text-[#475569] hover:bg-[#F8FAFC] sm:px-3")}
                >
                  <Lock className="h-3.5 w-3.5" />
                  <span>Lock</span>
                  {simBadge}
                </button>
                <button
                  type="button"
                  title={simTitle}
                  onClick={() => openOperation("RELEASE")}
                  className={cn(actionBtn, "col-span-2 border border-dashed border-[#CBD5E1] bg-white px-2 text-[#475569] hover:bg-[#F8FAFC] sm:px-3")}
                >
                  <Unlock className="h-3.5 w-3.5" />
                  <span>Release</span>
                  {simBadge}
                </button>
              </>
            )}
            <Link
              href="/stock-transfer"
              className={cn(
                actionBtn,
                canWrite ? "col-span-2" : "col-span-6",
                "border border-[#DCE3EE] bg-white px-2 text-[#007AFF] hover:bg-[#E6F2FF] sm:px-3.5",
              )}
            >
              <ArrowLeftRight className="h-3.5 w-3.5" />
              <span>Transfer</span>
            </Link>
          </div>
        }
      />

      {notice && (
        <div className="flex items-start justify-between gap-3 rounded-xl border border-[#BBF7D0] bg-[#F0FDF4] px-3.5 py-2.5 text-[13px] font-medium text-[#166534] sm:items-center sm:px-4">
          <span className="min-w-0 break-words">{notice}</span>
          <button type="button" onClick={() => setNotice(null)} className="shrink-0 text-xs underline">
            {t("Tutup", "Close")}
          </button>
        </div>
      )}

      {/* Totals over every matching SKU (server summary), not only the page shown. */}
      <div className="grid grid-cols-2 gap-2.5 sm:gap-3.5 lg:grid-cols-5 [&>*:last-child]:col-span-2 lg:[&>*:last-child]:col-span-1">
        <EnterpriseKpiCard
          label={tr("inventory.invKpiPhysical")}
          value={isLoading ? "…" : formatNumber(summary.total_physical)}
          subtext={`${kpiScope} · ${t("{n} SKU", "{n} SKUs", { n: formatNumber(summary.total_skus) })}`}
        />
        <EnterpriseKpiCard
          label={tr("inventory.invKpiAvailable")}
          value={isLoading ? "…" : formatNumber(summary.total_available)}
          subtext={t("Siap dijual", "Ready to sell")}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label={tr("inventory.invKpiReserved")}
          value={isLoading ? "…" : formatNumber(summary.total_reserved)}
          subtext={t("Pesanan belum dikirim", "Orders not shipped yet")}
        />
        <EnterpriseKpiCard
          label={t("SKU Habis", "Out-of-stock SKUs")}
          value={isLoading ? "…" : formatNumber(summary.out_of_stock_skus)}
          subtext={t("Stok tersedia 0", "Available stock is 0")}
          icon={<PackageX className="h-4 w-4" />}
          tone="red"
        />
        <EnterpriseKpiCard
          label={tr("inventory.invKpiDamaged")}
          value={isLoading ? "…" : formatNumber(summary.total_non_sellable)}
          subtext={t("Dikecualikan dari stok jual", "Excluded from sellable stock")}
          icon={<ShieldAlert className="h-4 w-4" />}
          tone="amber"
        />
      </div>

      <ServerSearchBar
        value={search}
        onChange={setSearch}
        placeholder={t("Cari SKU, nama produk, variasi, kategori…", "Search SKU, product name, variation, category…")}
        rightSlot={
          <div className="grid w-full grid-cols-2 gap-2 sm:flex sm:w-auto">
            <select
              value={statusFilter}
              onChange={(e) => setStatusFilter(e.target.value as InventoryStatusFilter)}
              aria-label={t("Filter status", "Status filter")}
              className="h-10 w-full rounded-lg border border-[#CBD5E1] bg-white px-3 text-[13px] font-medium sm:h-9 sm:w-auto sm:text-[12.5px]"
            >
              <option value="all">{t("Semua status", "All statuses")}</option>
              <option value="status_active">{t("Stok aman", "In stock")}</option>
              <option value="status_low">{t("Stok menipis", "Low stock")}</option>
              <option value="status_out">{t("Habis", "Out of stock")}</option>
              <option value="status_inactive">{t("Nonaktif", "Inactive")}</option>
            </select>
            <select
              value={warehouseFilter}
              onChange={(e) => setWarehouseFilter(e.target.value)}
              aria-label={t("Filter gudang", "Warehouse filter")}
              className="h-10 w-full rounded-lg border border-[#CBD5E1] bg-white px-3 text-[13px] font-medium sm:h-9 sm:w-auto sm:text-[12.5px]"
            >
              <option value="">{t("Semua gudang", "All warehouses")}</option>
              {warehouses.map((w) => (
                <option key={w.id} value={w.code}>
                  {w.code}
                </option>
              ))}
            </select>
          </div>
        }
      />

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(r) => `${r.id}-${r.warehouse}`}
        isLoading={isLoading}
        exportFilename="PROVIO-central-stock.csv"
        onRowClick={(r) => setSelected(r)}
        mobileCard={mobileCard}
        serverPagination={{
          page,
          pages: totalPages,
          total,
          pageSize,
          onPage: (p) => {
            setPage(p);
            window.scrollTo({ top: 0, behavior: "smooth" });
          },
          onPageSize: setPageSize,
          pageSizes: [25, 50, 100],
        }}
      />

      {/* Stock Formula & History Drawer */}
      <DetailDrawer
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected ? t("Rincian Stok · {sku}", "Stock Breakdown · {sku}", { sku: selected.sku }) : ""}
        subtitle={selected ? `${selected.productName} (${selected.warehouse})` : ""}
        badge={selected && <EnterpriseStatusBadge status={selected.status} />}
      >
        {selected && (
          <div className="space-y-4">
            <div className="rounded-xl border border-[#CCE4FF] bg-[#F8FAFF] p-4">
              <p className="text-[12px] font-bold text-[#004A99] uppercase">{t("Perhitungan stok tersedia", "Available stock calculation")}</p>
              <div className="mt-2.5 space-y-1.5 text-[13px]">
                <div className="flex justify-between">
                  <span>{t("Stok fisik", "Physical on-hand")}</span>
                  <strong>{formatNumber(selected.physicalStock)}</strong>
                </div>
                <div className="flex justify-between gap-3 text-[#B45309]">
                  <span>
                    {t("− Rusak ({d}) − Karantina ({q})", "− Damaged ({d}) − Quarantined ({q})", {
                      d: formatNumber(selected.damagedStock),
                      q: formatNumber(selected.quarantinedStock),
                    })}
                  </span>
                  <strong className="shrink-0">− {formatNumber(selected.damagedStock + selected.quarantinedStock)}</strong>
                </div>
                <div className="flex justify-between border-t border-[#E2E8F0] pt-1 font-semibold">
                  <span>{t("= Stok fisik layak jual", "= Sellable physical stock")}</span>
                  <span>
                    {formatNumber(Math.max(0, selected.physicalStock - selected.damagedStock - selected.quarantinedStock))}
                  </span>
                </div>
                <div className="flex justify-between text-[#007AFF]">
                  <span>{t("− Dipesan (pesanan aktif)", "− Reserved (active orders)")}</span>
                  <strong>− {formatNumber(selected.reservedStock)}</strong>
                </div>
                <div className="flex justify-between text-[#64748B]">
                  <span>{t("− Stok aman", "− Safety stock")}</span>
                  <strong>− {formatNumber(selected.safetyStock)}</strong>
                </div>
                <div className="flex justify-between border-t border-[#CBD5E1] pt-1.5 text-[14px] font-extrabold text-[#059669]">
                  <span>{t("= Stok tersedia", "= Available stock")}</span>
                  <span>{t("{n} unit", "{n} units", { n: formatNumber(selected.availableStock) })}</span>
                </div>
              </div>
            </div>

            <div className="flex flex-col gap-3 rounded-xl border border-[#E6ECF5] p-3.5 sm:flex-row sm:items-center sm:justify-between">
              <div>
                <p className="text-[12.5px] font-bold text-[#0F172A]">{t("Riwayat ledger SKU ini", "Ledger history of this SKU")}</p>
                <p className="text-[11.5px] text-[#64748B]">
                  {t("Setiap pergerakan stok tercatat permanen dan teraudit", "Every stock movement is recorded permanently and audited")}
                </p>
              </div>
              <Link
                href={`/ledger?sku=${encodeURIComponent(selected.sku)}`}
                className="shrink-0 rounded-lg bg-[#E6F2FF] px-3 py-2 text-center text-[12px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF] sm:py-1.5"
              >
                {t("Lihat riwayat stok →", "View stock history →")}
              </Link>
            </div>
          </div>
        )}
      </DetailDrawer>

      {/* Stock Operation Drawer */}
      <DetailDrawer
        open={!!opModal}
        onClose={() => setOpModal(null)}
        title={opModal ? OP_TITLE[opModal.type](t) : ""}
        subtitle={
          isLedgerOp
            ? t(
                "Dicatat ke ledger stok (aman dari klik ganda), lalu stok baru otomatis dikirim ke marketplace",
                "Recorded in the stock ledger (safe from double clicks), then the new stock is sent to marketplaces automatically",
              )
            : t("Simulasi tampilan — operasi ini belum tersimpan ke server", "Screen simulation — this operation is not saved to the server")
        }
      >
        <form onSubmit={handleApplyOperation} className="space-y-4">
          {isLedgerOp && (
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">{t("Jenis mutasi *", "Movement type *")}</label>
                <select
                  value={activeMovement?.value ?? ""}
                  onChange={(e) => setOpMovementType(e.target.value)}
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
                >
                  {movementOptions.map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label(t)}
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">{t("Gudang *", "Warehouse *")}</label>
                <select
                  value={effectiveWarehouseId}
                  onChange={(e) => setOpWarehouseId(e.target.value)}
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
                >
                  {warehouses.length === 0 && <option value="">{t("Memuat gudang…", "Loading warehouses…")}</option>}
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
              {t("Pilih SKU (ketik SKU, nama produk, atau varian) *", "Pick a SKU (type a SKU, product name, or variant) *")}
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
              placeholder={t("Ketik SKU, nama produk, atau varian…", "Type a SKU, product name, or variant…")}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] focus:border-[#007AFF] focus:outline-none"
            />
            {selectedOpSku && !skuDropdownOpen && (
              <p className="mt-1 text-[11px] text-[#64748B]">
                {t("Varian", "Variant")}: <strong className="text-[#0F172A]">{selectedOpSku.variant}</strong> · {t("Gudang", "Warehouse")}:{" "}
                <strong className="font-mono text-[#0F172A]">{selectedOpSku.warehouse}</strong> · {t("Tersedia", "Available")}:{" "}
                <strong className="text-[#059669]">{formatNumber(selectedOpSku.availableStock)}</strong>
              </p>
            )}
            {skuDropdownOpen && (
              <div className="absolute z-50 mt-1 max-h-64 w-full overflow-y-auto rounded-xl border border-[#CBD5E1] bg-white p-1 shadow-xl">
                {skuLookupQuery.isLoading ? (
                  <p className="px-3 py-4 text-center text-[12px] text-[#64748B]">{t("Mencari…", "Searching…")}</p>
                ) : filteredOpSkus.length === 0 ? (
                  <p className="px-3 py-4 text-center text-[12px] text-[#64748B]">
                    {t("Tidak ada SKU yang cocok dengan “{q}”", "No SKU matches “{q}”", { q: skuSearch })}
                  </p>
                ) : (
                  filteredOpSkus.map((r) => (
                    <button
                      key={`${r.id}-${r.warehouse}`}
                      type="button"
                      onClick={() => {
                        setOpSkuId(r.id);
                        setOpSkuRecord(r);
                        setSkuSearch(`${r.sku} — ${r.productName}`);
                        setSkuDropdownOpen(false);
                        setOpError(null);
                      }}
                      className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left hover:bg-[#E6F2FF]"
                    >
                      <ProductThumb url={r.imageUrl || r.parentImageUrl} className="h-10 w-10" />
                      <div className="min-w-0 flex-1">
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
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">{t("Jumlah *", "Quantity *")}</label>
              <input
                type="number"
                min={1}
                step={1}
                required
                value={opQty}
                onChange={(e) => setOpQty(Number(e.target.value))}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">{t("Dokumen referensi *", "Reference document *")}</label>
              <input
                required
                value={opRef}
                onChange={(e) => setOpRef(e.target.value)}
                placeholder={t("No. PO / surat jalan", "PO / delivery note no.")}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[13px]"
              />
            </div>
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">{t("Catatan audit *", "Audit note *")}</label>
            <textarea
              required
              rows={3}
              value={opReason}
              onChange={(e) => setOpReason(e.target.value)}
              placeholder={t(
                "Contoh: penerimaan PO supplier batch Desember / karantina QC…",
                "E.g. supplier PO receipt, December batch / QC quarantine…",
              )}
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
            className="h-11 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60 sm:h-10"
          >
            {isLedgerOp
              ? movementMutation.isPending
                ? t("Mencatat…", "Recording…")
                : t("Konfirmasi & catat ke ledger", "Confirm & record in the ledger")
              : t("Terapkan simulasi", "Apply simulation")}
          </button>
        </form>
      </DetailDrawer>
    </div>
  );
}
