"use client";

import { useQuery } from "@tanstack/react-query";
import { Edit3, ExternalLink, Layers, Link2, Plus, Power, ShieldCheck, Store, Unlink } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMemo, useState } from "react";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { api } from "@/lib/api/client";
import type { Page, Warehouse } from "@/lib/api/types";
import { useCan, useSession } from "@/lib/auth/session";
import { useIsPhone } from "@/features/dashboard/use-responsive-date-range";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSalesOrders } from "@/lib/enterprise/sales-orders";
import {
  useSellerStores,
  type SellerStoreEntity,
  type StoreInventorySetting,
} from "@/lib/enterprise/seller-store-context";
import { formatStoreCode } from "@/lib/enterprise/store-code";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

type EnrichedStoreRow = SellerStoreEntity & {
  ordersCount: number;
  netSales: number;
};

export function StoresView() {
  const { tr, t } = useLocale();
  const isPhone = useIsPhone();
  const {
    visibleStores,
    sellerInventoryMode,
    setSellerInventoryMode,
    upsertStore,
    createSellerStoreAsync,
    toggleStoreStatus,
    disconnectMarketplaceFromStore,
  } = useSellerStores();
  const { allOrders } = useSalesOrders();
  const router = useRouter();
  const canReadCatalog = useCan("catalog:read");
  const warehousesQuery = useQuery({
    queryKey: ["warehouses", "stores-form"],
    queryFn: () => api<Page<Warehouse>>("/warehouses"),
    enabled: canReadCatalog,
  });
  const liveWarehouses = warehousesQuery.data?.items ?? [];

  const [detailStore, setDetailStore] = useState<EnrichedStoreRow | null>(null);
  const [storeFormOpen, setStoreFormOpen] = useState(false);
  const [editingStoreId, setEditingStoreId] = useState<string | undefined>(undefined);
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  // Store Form State
  const [storeCode, setStoreCode] = useState("");
  const [storeName, setStoreName] = useState("");
  const [brandFocus, setBrandFocus] = useState("General");
  const [primaryWarehouse, setPrimaryWarehouse] = useState("");
  const [inventoryMode, setInventoryMode] = useState<StoreInventorySetting>("INHERIT_SELLER");
  const [maxConn, setMaxConn] = useState(6);

  // Connect Marketplace Form State

  const me = useSession();
  const subQuery = useQuery({
    queryKey: ["subscription"],
    queryFn: () =>
      api<{
        has_plan: boolean;
        plan_name: string;
        max_stores: number;
        used_stores: number;
      }>("/subscription"),
    staleTime: 60_000,
  });
  const sub = subQuery.data;
  const maxStores = sub?.has_plan ? sub.max_stores || 0 : 0;
  const usedStores = sub?.used_stores ?? visibleStores.length;
  const storeLimitReached = maxStores > 0 && usedStores >= maxStores;

  const enriched = useMemo<EnrichedStoreRow[]>(() => {
    return visibleStores.map((st) => {
      const storeOrders = allOrders.filter((o) => o.sellerStoreCode === st.storeCode);
      const netSales = storeOrders.reduce((s, o) => s + o.netSales, 0);
      return { ...st, ordersCount: storeOrders.length, netSales };
    });
  }, [visibleStores, allOrders]);

  function openCreateStore() {
    setEditingStoreId(undefined);
    setStoreCode(formatStoreCode(me.merchant_id, visibleStores.length + 1));
    setStoreName("");
    setBrandFocus("General Merchandise");
    setPrimaryWarehouse("WH-JKT-01");
    setInventoryMode("INHERIT_SELLER");
    setMaxConn(6);
    setStoreFormOpen(true);
  }

  function openEditStore(st: SellerStoreEntity) {
    setEditingStoreId(st.id);
    setStoreCode(st.storeCode);
    setStoreName(st.storeName);
    setBrandFocus(st.brandFocus);
    setPrimaryWarehouse(st.primaryWarehouse);
    setInventoryMode(st.inventoryMode);
    setMaxConn(st.maxMarketplaceConnections);
    setStoreFormOpen(true);
  }

  async function handleSaveStore(e: React.FormEvent) {
    e.preventDefault();
    if (!editingStoreId) {
      const created = await createSellerStoreAsync({
        storeCode,
        storeName,
        brandFocus,
        primaryWarehouse,
        inventoryMode,
        maxMarketplaceConnections: maxConn,
      });
      if (!created.ok) {
        setToast({ tone: "err", msg: created.error ?? t("Gagal menyimpan toko ke database.", "Could not save the store to the database.") });
        return;
      }
      setStoreFormOpen(false);
      setToast({
        tone: "ok",
        msg: t("Toko baru {code} ({name}) berhasil disimpan.", "New store {code} ({name}) saved.", { code: storeCode.toUpperCase(), name: storeName }),
      });
      return;
    }
    const res = upsertStore({
      id: editingStoreId,
      storeCode,
      storeName,
      brandFocus,
      primaryWarehouse,
      inventoryMode,
      maxMarketplaceConnections: maxConn,
    });
    if (!res.ok) {
      setToast({ tone: "err", msg: res.error ?? t("Gagal menyimpan toko.", "Could not save the store.") });
      return;
    }
    setStoreFormOpen(false);
    setToast({
      tone: "ok",
      msg: t("Toko {code} berhasil diperbarui.", "Store {code} updated.", { code: storeCode.toUpperCase() }),
    });
  }

  function handleToggleStatus(r: EnrichedStoreRow) {
    toggleStoreStatus(r.id);
    setToast({
      tone: "ok",
      msg:
        r.status === "ACTIVE"
          ? t("Toko {code} dinonaktifkan sementara (sinkronisasi stok & pesanan baru dihentikan).", "Store {code} paused (stock and new-order sync stopped).", { code: r.storeCode })
          : t("Toko {code} diaktifkan kembali.", "Store {code} reactivated.", { code: r.storeCode }),
    });
  }

  const columns: TableColumn<EnrichedStoreRow>[] = [
    {
      key: "storeCode",
      header: tr("omnichannel.colStoreIdentity"),
      sortValue: (r) => r.storeCode,
      csvValue: (r) => `${r.storeCode} | ${r.storeName} | ${r.id}`,
      render: (r) => (
        <div>
          <div className="flex items-center gap-2">
            <span className="rounded-md bg-[#E6F2FF] px-2 py-0.5 font-mono text-[11.5px] font-extrabold text-[#007AFF]">
              {r.storeCode}
            </span>
            <strong className="text-[#0F172A]">{r.storeName}</strong>
          </div>
          <p className="mt-0.5 font-mono text-[10.5px] text-[#64748B]">ID: {r.id}</p>
        </div>
      ),
    },
    {
      key: "marketplaces",
      header: tr("omnichannel.colConnectedMp"),
      sortValue: (r) => r.marketplaces.length,
      csvValue: (r) => `${r.marketplaces.length}/${r.maxMarketplaceConnections}`,
      render: (r) => (
        <div>
          <div className="flex flex-wrap items-center gap-1">
            {r.marketplaces.map((m) => (
              <span key={m.id} title={`${m.channel}: ${m.accountName} (${m.accountIdentifier})`}>
                <ChannelBadge channel={m.channel} className="h-5 w-5 rounded-[5px]" />
              </span>
            ))}
          </div>
          <p className="mt-1 text-[11px] font-medium text-[#64748B]">
            {tr("omnichannel.accountsConnected", { count: r.marketplaces.length, max: r.maxMarketplaceConnections })}
          </p>
        </div>
      ),
    },
    {
      key: "inventoryMode",
      header: tr("omnichannel.colInvConfig"),
      csvValue: (r) => r.inventoryMode,
      render: (r) => {
        const effective =
          r.inventoryMode === "INHERIT_SELLER" ? sellerInventoryMode : r.inventoryMode;
        return (
          <div>
            <EnterpriseStatusBadge
              status={r.status === "SUSPENDED" ? "SUSPENDED" : "ACTIVE"}
              label={
                r.status === "SUSPENDED"
                  ? t("Nonaktif", "Deactivated")
                  : effective === "CENTRALIZED"
                    ? t("Terpusat (Seller)", "Centralized (seller)")
                    : t("Per toko & gudang", "Per store & warehouse")
              }
            />
            <p className="mt-0.5 text-[11px] text-[#64748B]">
              Shared WH: {r.sharedWarehouses.map((w) => w.warehouseCode).join(", ")}
            </p>
          </div>
        );
      },
    },
    {
      key: "netSales",
      header: tr("omnichannel.colStoreNetSales"),
      align: "right",
      sortValue: (r) => r.netSales,
      csvValue: (r) => r.netSales,
      render: (r) => <span className="font-bold text-[#0F172A]">{formatIDR(r.netSales)}</span>,
    },
    {
      key: "actions",
      header: tr("omnichannel.colStoreActions"),
      align: "right",
      render: (r) => (
        <div className="inline-flex items-center gap-1.5" onClick={(e) => e.stopPropagation()}>
          <button
            type="button"
            onClick={() => openEditStore(r)}
            className="rounded-lg border border-[#DCE3EE] p-1 text-[#475569] hover:bg-[#F8FAFC]"
            title={t("Ubah toko", "Edit store")}
          >
            <Edit3 className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={() => handleToggleStatus(r)}
            className="rounded-lg border border-[#DCE3EE] p-1 text-[#475569] hover:bg-[#F8FAFC]"
            title={r.status === "ACTIVE" ? t("Nonaktifkan toko", "Deactivate store") : t("Aktifkan toko", "Activate store")}
          >
            <Power className={cn("h-3.5 w-3.5", r.status === "ACTIVE" ? "text-[#059669]" : "text-[#DC2626]")} />
          </button>
        </div>
      ),
    },
  ];

  return (
    <div className="space-y-5 max-sm:space-y-3.5">
      <EnterprisePageHeader
        category={tr("omnichannel.storesCategory")}
        title={tr("omnichannel.storesTitle")}
        description={tr("omnichannel.storesDesc")}
        actions={
          <>
            <div className="inline-flex rounded-xl border border-[#DCE3EE] bg-white p-1 max-sm:grid max-sm:w-full max-sm:grid-cols-2">
              <button
                type="button"
                onClick={() => setSellerInventoryMode("CENTRALIZED")}
                className={
                  sellerInventoryMode === "CENTRALIZED"
                    ? "rounded-lg bg-[#007AFF] px-3 py-1 text-[12px] font-bold text-white"
                    : "px-3 py-1 text-[12px] font-semibold text-[#475569]"
                }
              >
                {tr("omnichannel.defaultCentralized")}
              </button>
              <button
                type="button"
                onClick={() => setSellerInventoryMode("BY_STORE_WAREHOUSE")}
                className={
                  sellerInventoryMode === "BY_STORE_WAREHOUSE"
                    ? "rounded-lg bg-[#007AFF] px-3 py-1 text-[12px] font-bold text-white"
                    : "px-3 py-1 text-[12px] font-semibold text-[#475569]"
                }
              >
                {tr("omnichannel.perStoreWh")}
              </button>
            </div>
            <button
              type="button"
              disabled={storeLimitReached}
              title={
                storeLimitReached
                  ? t("Batas {n} toko paket {plan} sudah tercapai.", "The {plan} plan limit of {n} stores is reached.", { n: maxStores, plan: sub?.plan_name ?? "" })
                  : undefined
              }
              onClick={openCreateStore}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:cursor-not-allowed disabled:opacity-50 max-sm:h-10 max-sm:flex-1 max-sm:justify-center"
            >
              <Plus className="h-4 w-4" />
              <span>{tr("omnichannel.createStore")}</span>
            </button>
          </>
        }
      />

      {sub?.has_plan && (
        <div
          className={cn(
            "flex flex-wrap items-center justify-between gap-2 rounded-xl border px-4 py-2 text-[12px] font-medium",
            storeLimitReached
              ? "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]"
              : "border-[#E2E8F0] bg-[#F8FAFC] text-[#475569]",
          )}
        >
          <span>
            {t("Kuota toko paket", "Store quota for plan")} <strong>{sub.plan_name}</strong>:{" "}
            <strong className="tabular-nums">
              {formatNumber(usedStores)} / {maxStores > 0 ? formatNumber(maxStores) : t("Tanpa batas", "Unlimited")}
            </strong>
            {storeLimitReached ? t(" — batas tercapai, upgrade paket untuk menambah toko.", " — limit reached, upgrade your plan to add stores.") : ""}
          </span>
        </div>
      )}

      {toast && (
        <div
          className={cn(
            "flex items-center justify-between rounded-xl border px-4 py-2.5 text-[13px] font-medium",
            toast.tone === "ok"
              ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
              : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
          )}
        >
          <span>{toast.msg}</span>
          <button type="button" onClick={() => setToast(null)} className="ml-3 text-xs underline">
            {tr("omnichannel.close")}
          </button>
        </div>
      )}

      <div className="grid grid-cols-2 gap-3.5 max-sm:gap-2.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={tr("omnichannel.kpiTotalStores")}
          value={formatNumber(enriched.length)}
          subtext={tr("omnichannel.kpiTotalStoresSub")}
          icon={<Store className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={tr("omnichannel.kpiConnectedMp")}
          value={formatNumber(enriched.reduce((s, r) => s + r.marketplaces.length, 0))}
          subtext={tr("omnichannel.kpiConnectedMpSub")}
          icon={<ShieldCheck className="h-4 w-4" />}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label={tr("omnichannel.kpiConsolidatedSales")}
          value={(isPhone ? formatIDRCompact : formatIDR)(enriched.reduce((s, r) => s + r.netSales, 0))}
          subtext={tr("omnichannel.kpiConsolidatedSalesSub")}
        />
        <EnterpriseKpiCard
          label={tr("omnichannel.kpiConsolidatedOrders")}
          value={formatNumber(enriched.reduce((s, r) => s + r.ordersCount, 0))}
          subtext={t("Mode: {mode}", "Mode: {mode}", { mode: sellerInventoryMode === "CENTRALIZED" ? t("Terpusat", "Centralized") : t("Toko + gudang", "Store + warehouse") })}
          icon={<Layers className="h-4 w-4" />}
          tone="emerald"
        />
      </div>

      <EnterpriseDataTable
        data={enriched}
        columns={columns}
        getRowId={(r) => r.id}
        searchPlaceholder={tr("omnichannel.storesSearchPlaceholder")}
        searchMatcher={(r, q) =>
          r.storeCode.toLowerCase().includes(q) ||
          r.storeName.toLowerCase().includes(q) ||
          r.id.toLowerCase().includes(q)
        }
        exportFilename="PROVIO-seller-stores.csv"
        onRowClick={(r) => setDetailStore(r)}
        mobileCard={(r) => {
          const effective = r.inventoryMode === "INHERIT_SELLER" ? sellerInventoryMode : r.inventoryMode;
          const active = r.status !== "SUSPENDED";
          return (
            <div className="space-y-2.5">
              <div className="flex items-start justify-between gap-2">
                <div className="flex min-w-0 items-center gap-2.5">
                  <span
                    className={cn(
                      "flex h-10 w-10 shrink-0 items-center justify-center rounded-xl",
                      active ? "bg-gradient-to-br from-[#DBEAFE] to-[#EFF6FF] text-[#2563EB]" : "bg-[#F1F5F9] text-[#94A3B8]",
                    )}
                  >
                    <Store className="h-5 w-5" />
                  </span>
                  <div className="min-w-0">
                    <p className="truncate text-[13.5px] font-bold text-[#0F172A]">{r.storeName}</p>
                    <span className="mt-0.5 inline-block rounded-md bg-[#E6F2FF] px-1.5 py-0.5 font-mono text-[10.5px] font-extrabold text-[#007AFF]">
                      {r.storeCode}
                    </span>
                  </div>
                </div>
                <span
                  className={cn(
                    "shrink-0 rounded-full px-2 py-0.5 text-[10.5px] font-bold",
                    active ? "bg-[#ECFDF5] text-[#047857]" : "bg-[#FEF2F2] text-[#DC2626]",
                  )}
                >
                  {active ? t("Aktif", "Active") : t("Nonaktif", "Inactive")}
                </span>
              </div>

              <div className="grid grid-cols-2 gap-2 rounded-xl bg-[#F8FAFC] p-2.5">
                <div className="min-w-0">
                  <p className="text-[10px] font-semibold tracking-wide text-[#94A3B8] uppercase">{t("Penjualan bersih", "Net sales")}</p>
                  <p className="truncate font-mono text-[15px] font-extrabold text-[#0F172A] tabular-nums">{formatIDRCompact(r.netSales)}</p>
                  <p className="text-[10.5px] text-[#64748B]">{t("{n} pesanan", "{n} orders", { n: formatNumber(r.ordersCount) })}</p>
                </div>
                <div className="min-w-0">
                  <p className="text-[10px] font-semibold tracking-wide text-[#94A3B8] uppercase">{t("Marketplace", "Marketplaces")}</p>
                  <div className="mt-0.5 flex flex-wrap items-center gap-1">
                    {r.marketplaces.length === 0 ? (
                      <span className="text-[11px] text-[#94A3B8]">{t("Belum ada", "None yet")}</span>
                    ) : (
                      r.marketplaces.map((m) => (
                        <ChannelBadge key={m.id} channel={m.channel} className="h-5 w-5 rounded-[5px]" />
                      ))
                    )}
                  </div>
                  <p className="mt-0.5 text-[10.5px] text-[#64748B]">
                    {t("{n}/{max} akun", "{n}/{max} accounts", { n: r.marketplaces.length, max: r.maxMarketplaceConnections })}
                  </p>
                </div>
              </div>

              <div className="flex flex-wrap items-center gap-1.5 text-[10.5px]">
                <span className="inline-flex items-center gap-1 rounded-full bg-[#EFF6FF] px-2 py-0.5 font-semibold text-[#1D4ED8]">
                  <Layers className="h-3 w-3" />
                  {effective === "CENTRALIZED" ? t("Stok terpusat", "Centralized stock") : t("Per toko & gudang", "Per store & warehouse")}
                </span>
                {r.sharedWarehouses.length > 0 && (
                  <span className="truncate rounded-full bg-[#F1F5F9] px-2 py-0.5 font-semibold text-[#475569]">
                    WH: {r.sharedWarehouses.map((w) => w.warehouseCode).join(", ")}
                  </span>
                )}
              </div>

              <div className="grid grid-cols-2 gap-2" onClick={(e) => e.stopPropagation()}>
                <button
                  type="button"
                  onClick={() => openEditStore(r)}
                  className="inline-flex h-9 items-center justify-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white text-[12px] font-semibold text-[#334155] active:scale-[0.98]"
                >
                  <Edit3 className="h-3.5 w-3.5" />
                  {t("Ubah toko", "Edit store")}
                </button>
                <button
                  type="button"
                  onClick={() => handleToggleStatus(r)}
                  className={cn(
                    "inline-flex h-9 items-center justify-center gap-1.5 rounded-xl border text-[12px] font-semibold active:scale-[0.98]",
                    active ? "border-[#FECACA] bg-[#FEF2F2] text-[#B91C1C]" : "border-[#A7F3D0] bg-[#ECFDF5] text-[#047857]",
                  )}
                >
                  <Power className="h-3.5 w-3.5" />
                  {active ? t("Nonaktifkan", "Deactivate") : t("Aktifkan", "Activate")}
                </button>
              </div>
            </div>
          );
        }}
      />

      {/* Store Detail Drawer */}
      <DetailDrawer
        open={!!detailStore}
        onClose={() => setDetailStore(null)}
        title={detailStore ? `${detailStore.storeCode} — ${detailStore.storeName}` : ""}
        subtitle={detailStore ? t("ID toko: {id}", "Store ID: {id}", { id: detailStore.id }) : ""}
        badge={detailStore && <EnterpriseStatusBadge status={detailStore.status} />}
      >
        {detailStore && (
          <div className="space-y-4">
            <div className="grid grid-cols-3 gap-3 rounded-xl bg-[#F8FAFC] p-4 text-center">
              <div>
                <p className="text-[11px] text-[#64748B]">{t("Pesanan toko", "Store orders")}</p>
                <p className="text-[16px] font-extrabold text-[#0F172A]">{detailStore.ordersCount}</p>
              </div>
              <div>
                <p className="text-[11px] text-[#64748B]">{t("Penjualan bersih", "Net sales")}</p>
                <p className="text-[16px] font-extrabold text-[#007AFF]">{formatIDR(detailStore.netSales)}</p>
              </div>
              <div>
                <p className="text-[11px] text-[#64748B]">{t("Rata-rata per pesanan", "Average per order")}</p>
                <p className="text-[16px] font-extrabold text-[#0F172A]">
                  {formatIDR(detailStore.ordersCount > 0 ? detailStore.netSales / detailStore.ordersCount : 0)}
                </p>
              </div>
            </div>

            <div>
              <p className="mb-2 text-[12px] font-bold tracking-wide text-[#475569] uppercase">
                {t("Akun marketplace toko ini ({n} / {max})", "This store's marketplace accounts ({n} / {max})", {
                  n: detailStore.marketplaces.length,
                  max: detailStore.maxMarketplaceConnections,
                })}
              </p>
              <div className="space-y-2">
                {detailStore.marketplaces.map((m) => (
                  <div
                    key={m.id}
                    className="flex items-center justify-between rounded-xl border border-[#E6ECF5] px-3.5 py-2.5"
                  >
                    <div className="flex items-center gap-2.5">
                      <ChannelBadge channel={m.channel} className="h-6 w-6 rounded-md" />
                      <div>
                        <p className="text-[13px] font-semibold text-[#0F172A]">{m.accountName}</p>
                        <p className="font-mono text-[11px] text-[#64748B]">{m.accountIdentifier}</p>
                      </div>
                    </div>
                    <div className="flex items-center gap-2">
                      <EnterpriseStatusBadge status={m.status} />
                      <button
                        type="button"
                        onClick={() => {
                          disconnectMarketplaceFromStore(detailStore.storeCode, m.id);
                          setDetailStore(null);
                          setToast({
                            tone: "ok",
                            msg: t("Koneksi {name} ({channel}) dilepas dari {code}.", "{name} ({channel}) disconnected from {code}.", { name: m.accountName, channel: m.channel, code: detailStore.storeCode }),
                          });
                        }}
                        className="inline-flex items-center gap-1 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-2 py-1 text-[11px] font-semibold text-[#B91C1C] hover:bg-[#FEE2E2]"
                      >
                        <Unlink className="h-3 w-3" />
                        <span>{t("Putuskan", "Disconnect")}</span>
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </div>

            <div>
              <p className="mb-2 text-[12px] font-bold tracking-wide text-[#475569] uppercase">
                {t("Gudang bersama untuk toko ini (stok fisik tidak digandakan)", "Shared warehouses serving this store (no duplicated physical stock)")}
              </p>
              <div className="space-y-1.5">
                {detailStore.sharedWarehouses.map((sw) => (
                  <div
                    key={sw.warehouseCode}
                    className="flex items-center justify-between rounded-xl border border-[#E6ECF5] bg-[#FAFBFD] px-3.5 py-2 text-[12.5px]"
                  >
                    <div>
                      <strong className="font-mono text-[#0F172A]">{sw.warehouseCode}</strong>
                      <span className="ml-2 text-[#64748B]">Zona: {sw.shippingZone}</span>
                    </div>
                    <span className="text-[11.5px] font-semibold text-[#007AFF]">
                      Prioritas #{sw.priorityRank} · Cost Index {sw.costIndex}x
                    </span>
                  </div>
                ))}
              </div>
            </div>
          </div>
        )}
      </DetailDrawer>

      {/* Create / Edit Store Drawer */}
      <DetailDrawer
        open={storeFormOpen}
        onClose={() => setStoreFormOpen(false)}
        title={editingStoreId ? t("Ubah toko", "Edit store") : t("Buat toko baru", "Create new store")}
        subtitle={t("Setiap toko wajib memiliki kode unik dan dapat mengatur mode pengelolaan stok sendiri", "Each store needs a unique code and can set its own stock management mode")}
      >
        <form onSubmit={(e) => void handleSaveStore(e)} className="space-y-4">
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">{t("Kode toko unik *", "Unique store code *")}</label>
              <input
                required
                value={storeCode}
                onChange={(e) => setStoreCode(e.target.value)}
                placeholder={formatStoreCode(me.merchant_id, visibleStores.length + 1)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[13px] uppercase"
              />
            </div>
            {(() => {
              // Read-only: remaining marketplace slots for this store (quota is not editable here).
              const used = editingStoreId
                ? (visibleStores.find((st) => st.id === editingStoreId)?.marketplaces.length ?? 0)
                : 0;
              const remaining = Math.max(0, maxConn - used);
              return (
                <div>
                  <label htmlFor="store-mp-quota-left" className="mb-1 block text-[12px] font-semibold">
                    {t("Sisa Kuota Marketplace", "Marketplace Quota Left")}
                  </label>
                  <div
                    id="store-mp-quota-left"
                    aria-readonly="true"
                    className={cn(
                      "flex h-10 w-full items-center justify-between rounded-xl border px-3 text-[13px]",
                      remaining === 0 ? "border-[#FECACA] bg-[#FEF2F2] text-[#B91C1C]" : "border-[#E2E8F0] bg-[#F8FAFC] text-[#0F172A]",
                    )}
                  >
                    <span className="font-bold tabular-nums">
                      {t("{n} akun", "{n} accounts", { n: formatNumber(remaining) })}
                    </span>
                    <span className="text-[11px] text-[#64748B] tabular-nums">
                      {t("dari {max}", "of {max}", { max: formatNumber(maxConn) })}
                    </span>
                  </div>
                </div>
              );
            })()}
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">{t("Nama toko *", "Store name *")}</label>
            <input
              required
              value={storeName}
              onChange={(e) => setStoreName(e.target.value)}
              placeholder={t("Masukkan nama toko...", "Enter store name...")}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
            />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">{t("Gudang utama", "Primary warehouse")}</label>
              <select
                value={primaryWarehouse}
                onChange={(e) => setPrimaryWarehouse(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                <option value="">{t("— Belum dipilih —", "— Not selected —")}</option>
                {liveWarehouses.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.code} — {w.name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">{t("Mode pengelolaan stok", "Stock management mode")}</label>
              <select
                value={inventoryMode}
                onChange={(e) => setInventoryMode(e.target.value as StoreInventorySetting)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-2.5 text-[12.5px]"
              >
                <option value="INHERIT_SELLER">{t("Ikuti default seller", "Follow seller default")}</option>
                <option value="CENTRALIZED">{t("Terpusat (stok bersama)", "Centralized (shared pool)")}</option>
                <option value="BY_STORE_WAREHOUSE">{t("Terpisah per toko & gudang", "Separate per store & warehouse")}</option>
              </select>
            </div>
          </div>
          <button
            type="submit"
            className="h-10 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC]"
          >
            {editingStoreId ? tr("omnichannel.saveStoreChanges") : tr("omnichannel.createNewStoreBtn")}
          </button>
        </form>
      </DetailDrawer>
    </div>
  );
}

export function StoreDetailView({ storeId }: { storeId: string }) {
  const { tr, t } = useLocale();
  return (
    <div className="space-y-4">
      <EnterprisePageHeader
        category={t("SELLER · DETAIL TOKO", "SELLER · STORE DETAIL")}
        title={t("Detail toko · {id}", "Store detail · {id}", { id: storeId })}
        description={t("Kelola daftar lengkap toko dan integrasi marketplace Anda di halaman Manajemen Toko.", "Manage your full list of stores and marketplace integrations on the Store Management page.")}
        actions={
          <Link
            href="/stores"
            className="inline-flex h-9 items-center rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white"
          >
            {tr("omnichannel.backToStores")}
          </Link>
        }
      />
      <StoresView />
    </div>
  );
}
