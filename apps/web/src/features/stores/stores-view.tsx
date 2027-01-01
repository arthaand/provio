"use client";

import { useQuery } from "@tanstack/react-query";
import { Edit3, Hash, Layers, Link2, Loader2, Plus, Power, PowerOff, ShieldCheck, Store, Trash2, Unlink, Warehouse as WarehouseIcon } from "lucide-react";
import Link from "next/link";
import { useMemo, useState } from "react";
import {
  ConfirmDialog,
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
import { PosCatalogPager, usePaged } from "@/features/commerce/pos-mobile";
import { StoreDeleteDialog } from "@/features/stores/store-delete-dialog";
import { StoreLogo, StoreLogoPicker } from "@/features/stores/store-logo";
import { useIsPhone } from "@/features/dashboard/use-responsive-date-range";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSalesOrders } from "@/lib/enterprise/sales-orders";
import {
  useSellerStores,
  type SellerStoreEntity,
  type StoreInventorySetting,
} from "@/lib/enterprise/seller-store-context";
import { merchantCodeTag, nextStoreCode } from "@/lib/enterprise/store-code";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

type EnrichedStoreRow = SellerStoreEntity & {
  ordersCount: number;
  netSales: number;
};

export function StoresView() {
  const { tr, t, locale } = useLocale();
  const isPhone = useIsPhone();
  const {
    stores: allStores,
    visibleStores,
    sellerInventoryMode,
    upsertStore,
    createSellerStoreAsync,
    updateSellerStoreAsync,
    deleteSellerStoreAsync,
    dbStoreIds,
    storesLoading,
    toggleStoreStatus,
    disconnectMarketplaceFromStore,
  } = useSellerStores();
  const { allOrders } = useSalesOrders();
  const canReadCatalog = useCan("catalog:read");
  const warehousesQuery = useQuery({
    queryKey: ["warehouses", "stores-form"],
    queryFn: () => api<Page<Warehouse>>("/warehouses"),
    enabled: canReadCatalog,
  });
  const liveWarehouses = warehousesQuery.data?.items ?? [];

  const [detailStore, setDetailStore] = useState<EnrichedStoreRow | null>(null);
  const [storeFormOpen, setStoreFormOpen] = useState(false);
  const [savingStore, setSavingStore] = useState(false);
  const [storeLogo, setStoreLogo] = useState("");
  const [editingStoreId, setEditingStoreId] = useState<string | undefined>(undefined);
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);
  const [confirmDeactivate, setConfirmDeactivate] = useState<EnrichedStoreRow | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<EnrichedStoreRow | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState("");

  async function handleDeleteStore(code: string, password: string) {
    if (!deleteTarget || deleting) return;
    setDeleting(true);
    setDeleteError("");
    const target = deleteTarget;
    const res = await deleteSellerStoreAsync(target.id, code, password);
    setDeleting(false);
    if (!res.ok) {
      setDeleteError(res.error ?? t("Gagal menghapus toko.", "Could not delete the store."));
      return;
    }
    setDeleteTarget(null);
    if (detailStore?.id === target.id) setDetailStore(null);
    setToast({
      tone: "ok",
      msg: t(
        "Toko {code} dihapus permanen beserta {n} pesanan dan data penjualannya.",
        "Store {code} was deleted permanently with {n} orders and its sales data.",
        { code: target.storeCode, n: formatNumber(res.ordersDeleted ?? 0) },
      ),
    });
  }

  // Store Form State
  const [storeCode, setStoreCode] = useState("");
  const [storeName, setStoreName] = useState("");
  const [brandFocus, setBrandFocus] = useState("General");
  const [primaryWarehouse, setPrimaryWarehouse] = useState("");
  const [inventoryMode, setInventoryMode] = useState<StoreInventorySetting>("INHERIT_SELLER");
  const [maxConn, setMaxConn] = useState(6);

  // Connect Marketplace Form State

  const me = useSession();
  const isOwner = Boolean(me.is_owner) || ["OWNER", "BUSINESS_OWNER"].includes((me.role_code ?? "").toUpperCase());
  // Store deletion is owner-only (the API also checks the role and the password).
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
    setStoreCode(nextStoreCode(me.merchant_id, allStores.map((s) => s.storeCode)));
    setStoreName("");
    setBrandFocus("General Merchandise");
    setPrimaryWarehouse("WH-JKT-01");
    setInventoryMode("INHERIT_SELLER");
    setMaxConn(6);
    setStoreLogo("");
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
    setStoreLogo(st.logoUrl ?? "");
    setStoreFormOpen(true);
  }

  async function handleSaveStore(e: React.FormEvent) {
    e.preventDefault();
    if (savingStore) return;
    setSavingStore(true);
    try {
      await saveStore();
    } finally {
      setSavingStore(false);
    }
  }

  async function saveStore() {
    if (!editingStoreId) {
      const created = await createSellerStoreAsync({
        storeCode,
        storeName,
        brandFocus,
        primaryWarehouse,
        inventoryMode,
        maxMarketplaceConnections: maxConn,
        logoUrl: storeLogo,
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
    // Stores from the database are saved through the API; only browser-only drafts use the local list.
    const isDbStore = dbStoreIds.has(editingStoreId);
    const wh = primaryWarehouse.trim();
    const res = isDbStore
      ? await updateSellerStoreAsync(editingStoreId, {
          storeCode,
          storeName,
          description: brandFocus,
          inventoryMode,
          logoUrl: storeLogo,
          ...(wh === "" || /^[0-9a-f-]{36}$/i.test(wh) ? { defaultWarehouseId: wh } : {}),
        })
      : upsertStore({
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

  // Deactivating stops stock & order sync, so it asks first; activating runs straight away.
  function requestToggleStatus(r: EnrichedStoreRow) {
    if (r.status === "ACTIVE") setConfirmDeactivate(r);
    else void handleToggleStatus(r);
  }

  async function handleToggleStatus(r: EnrichedStoreRow) {
    if (dbStoreIds.has(r.id)) {
      const res = await updateSellerStoreAsync(r.id, { status: r.status === "ACTIVE" ? "SUSPENDED" : "ACTIVE" });
      if (!res.ok) {
        setToast({ tone: "err", msg: res.error ?? t("Gagal mengubah status toko.", "Could not change the store status.") });
        return;
      }
    } else {
      toggleStoreStatus(r.id);
    }
    setToast({
      tone: "ok",
      msg:
        r.status === "ACTIVE"
          ? t("Toko {code} dinonaktifkan sementara (sinkronisasi stok & pesanan baru dihentikan).", "Store {code} paused (stock and new-order sync stopped).", { code: r.storeCode })
          : t("Toko {code} diaktifkan kembali.", "Store {code} reactivated.", { code: r.storeCode }),
    });
  }

  // Connection history of the store shown in the detail popup (newest first), 10 per page.
  const historyEvents = useMemo(
    () =>
      (detailStore?.accountHistory ?? [])
        .flatMap((h) => [
          { key: `${h.id}-c`, kind: "connected" as const, at: h.connectedAt, h },
          ...(h.disconnected ? [{ key: `${h.id}-d`, kind: "disconnected" as const, at: h.disconnectedAt, h }] : []),
        ])
        .sort((x, y) => (y.at ?? "").localeCompare(x.at ?? "")),
    [detailStore],
  );
  const historyPage = usePaged(historyEvents, 10, detailStore?.id ?? "");
  const [copiedId, setCopiedId] = useState(false);

  const columns: TableColumn<EnrichedStoreRow>[] = [
    {
      key: "storeCode",
      header: tr("omnichannel.colStoreIdentity"),
      sortValue: (r) => r.storeCode,
      csvValue: (r) => `${r.storeCode} | ${r.storeName} | ${r.id}`,
      render: (r) => (
        <div className="flex items-center gap-2.5">
          <StoreLogo
            src={r.logoUrl}
            alt={r.storeName}
            className="h-9 w-9 rounded-lg border border-[#E2E8F0] bg-[#EFF6FF] text-[#2563EB]"
          />
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <span className="rounded-md bg-[#E6F2FF] px-2 py-0.5 font-mono text-[11.5px] font-extrabold text-[#007AFF]">
                {r.storeCode}
              </span>
              <strong className="text-[#0F172A]">{r.storeName}</strong>
            </div>
            <p className="mt-0.5 font-mono text-[10.5px] text-[#64748B]">ID: {r.id}</p>
          </div>
        </div>
      ),
    },
    {
      key: "createdAt",
      header: t("Tanggal dibuat", "Created"),
      sortValue: (r) => r.createdAt ?? "",
      csvValue: (r) => r.createdAt ?? "",
      render: (r) => {
        if (!r.createdAt) return <span className="text-[#94A3B8]">—</span>;
        const d = new Date(r.createdAt);
        const loc = locale === "en" ? "en-GB" : "id-ID";
        return (
          <div className="whitespace-nowrap">
            <p className="font-semibold text-[#0F172A]">
              {d.toLocaleDateString(loc, { day: "numeric", month: "short", year: "numeric", timeZone: "Asia/Jakarta" })}
            </p>
            <p className="text-[11px] text-[#64748B]">
              {d.toLocaleTimeString(loc, { hour: "2-digit", minute: "2-digit", timeZone: "Asia/Jakarta" })}
            </p>
          </div>
        );
      },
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
      sortValue: (r) => r.status,
      csvValue: (r) => r.status,
      render: (r) => (
        <EnterpriseStatusBadge
          status={r.status === "SUSPENDED" ? "SUSPENDED" : "ACTIVE"}
          label={r.status === "SUSPENDED" ? t("Nonaktif", "Inactive") : t("Aktif", "Active")}
        />
      ),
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
            onClick={() => requestToggleStatus(r)}
            className={cn(
              "rounded-lg border p-1 transition",
              r.status === "ACTIVE"
                ? "border-[#FECACA] bg-[#FEF2F2] text-[#DC2626] hover:bg-[#FEE2E2]"
                : "border-[#A7F3D0] bg-[#ECFDF5] text-[#059669] hover:bg-[#D1FAE5]",
            )}
            title={r.status === "ACTIVE" ? t("Nonaktifkan toko", "Deactivate store") : t("Aktifkan toko", "Activate store")}
          >
            {r.status === "ACTIVE" ? <PowerOff className="h-3.5 w-3.5" /> : <Power className="h-3.5 w-3.5" />}
          </button>
          {dbStoreIds.has(r.id) && isOwner && (
            <button
              type="button"
              onClick={() => {
                setDeleteError("");
                setDeleteTarget(r);
              }}
              title={t("Hapus toko", "Delete store")}
              aria-label={t("Hapus toko {name}", "Delete store {name}", { name: r.storeName })}
              className="rounded-lg border border-[#E2E8F0] bg-white p-1 text-[#94A3B8] transition hover:border-[#FECACA] hover:bg-[#FEF2F2] hover:text-[#DC2626]"
            >
              <Trash2 className="h-3.5 w-3.5" />
            </button>
          )}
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
        isLoading={storesLoading}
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
          const active = r.status !== "SUSPENDED";
          return (
            <div className="space-y-2.5">
              <div className="flex items-start justify-between gap-2">
                <div className="flex min-w-0 items-center gap-2.5">
                  <StoreLogo
                    src={r.logoUrl}
                    alt={r.storeName}
                    className={cn(
                      "h-10 w-10 rounded-xl",
                      active ? "bg-gradient-to-br from-[#DBEAFE] to-[#EFF6FF] text-[#2563EB]" : "bg-[#F1F5F9] text-[#94A3B8] grayscale",
                    )}
                  />
                  <div className="min-w-0">
                    <p className="truncate text-[13.5px] font-bold text-[#0F172A]">{r.storeName}</p>
                    <div className="mt-0.5 flex flex-wrap items-center gap-1.5">
                      <span className="inline-block rounded-md bg-[#E6F2FF] px-1.5 py-0.5 font-mono text-[10.5px] font-extrabold text-[#007AFF]">
                        {r.storeCode}
                      </span>
                      {r.createdAt && (
                        <span className="text-[10.5px] text-[#94A3B8]">
                          {t("Dibuat {date}", "Created {date}", {
                            date: new Date(r.createdAt).toLocaleDateString(locale === "en" ? "en-GB" : "id-ID", {
                              day: "numeric",
                              month: "short",
                              year: "numeric",
                              timeZone: "Asia/Jakarta",
                            }),
                          })}
                        </span>
                      )}
                    </div>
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

              <div className={cn("grid gap-2", isOwner ? "grid-cols-[1fr_1fr_auto]" : "grid-cols-2")} onClick={(e) => e.stopPropagation()}>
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
                  onClick={() => requestToggleStatus(r)}
                  className={cn(
                    "inline-flex h-9 items-center justify-center gap-1.5 rounded-xl border text-[12px] font-semibold active:scale-[0.98]",
                    active ? "border-[#FECACA] bg-[#FEF2F2] text-[#B91C1C]" : "border-[#A7F3D0] bg-[#ECFDF5] text-[#047857]",
                  )}
                >
                  {active ? <PowerOff className="h-3.5 w-3.5" /> : <Power className="h-3.5 w-3.5" />}
                  {active ? t("Nonaktifkan", "Deactivate") : t("Aktifkan", "Activate")}
                </button>
                {isOwner && (
                <button
                  type="button"
                  disabled={!dbStoreIds.has(r.id)}
                  onClick={() => {
                    setDeleteError("");
                    setDeleteTarget(r);
                  }}
                  aria-label={t("Hapus toko {name}", "Delete store {name}", { name: r.storeName })}
                  className="flex h-9 w-9 items-center justify-center rounded-xl border border-[#E2E8F0] bg-white text-[#94A3B8] active:scale-[0.98] disabled:opacity-40"
                >
                  <Trash2 className="h-4 w-4" />
                </button>
                )}
              </div>
            </div>
          );
        }}
      />

      {/* Store Detail Drawer */}
      <DetailDrawer
        centered
        open={!!detailStore}
        onClose={() => setDetailStore(null)}
        title={t("Detail toko", "Store detail")}
      >
        {detailStore && (
          <div className="space-y-4">
            {/* Store header card */}
            <div className="relative overflow-hidden rounded-2xl bg-gradient-to-br from-[#1D4ED8] via-[#2563EB] to-[#3B82F6] p-4 text-white shadow-md shadow-blue-600/20">
              <span aria-hidden className="absolute -top-10 -right-8 h-32 w-32 rounded-full bg-white/10" />
              <span aria-hidden className="absolute -right-4 -bottom-12 h-28 w-28 rounded-full bg-white/10" />
              <div className="relative flex items-start gap-3">
                <StoreLogo
                  src={detailStore.logoUrl}
                  alt={detailStore.storeName}
                  className="h-12 w-12 rounded-2xl bg-white/20 ring-1 ring-white/30"
                />
                <div className="min-w-0 flex-1">
                  <p className="truncate text-[18px] leading-tight font-extrabold tracking-[-0.01em]">{detailStore.storeName}</p>
                  <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
                    <span className="rounded-md bg-white/20 px-2 py-0.5 font-mono text-[11px] font-bold ring-1 ring-white/25">
                      {detailStore.storeCode}
                    </span>
                    <span
                      className={cn(
                        "inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10.5px] font-bold",
                        detailStore.status === "ACTIVE" ? "bg-[#10B981] text-white" : "bg-[#FEE2E2] text-[#B91C1C]",
                      )}
                    >
                      <span className={cn("h-1.5 w-1.5 rounded-full", detailStore.status === "ACTIVE" ? "bg-white" : "bg-[#DC2626]")} />
                      {detailStore.status === "ACTIVE" ? t("Aktif", "Active") : t("Nonaktif", "Inactive")}
                    </span>
                    {detailStore.createdAt && (
                      <span className="text-[11px] text-white/80">
                        {t("Dibuat {date}", "Created {date}", {
                          date: new Date(detailStore.createdAt).toLocaleDateString(locale === "en" ? "en-GB" : "id-ID", {
                            day: "numeric",
                            month: "short",
                            year: "numeric",
                            timeZone: "Asia/Jakarta",
                          }),
                        })}
                      </span>
                    )}
                  </div>
                </div>
              </div>
              <div className="relative mt-3 flex items-center justify-between gap-2 rounded-xl bg-black/15 px-3 py-1.5">
                <span className="min-w-0 truncate font-mono text-[10.5px] text-white/85">
                  {t("ID toko", "Store ID")}: {detailStore.id}
                </span>
                <button
                  type="button"
                  onClick={() => {
                    void navigator.clipboard?.writeText(detailStore.id).then(() => {
                      setCopiedId(true);
                      window.setTimeout(() => setCopiedId(false), 1500);
                    });
                  }}
                  className="shrink-0 rounded-md bg-white/20 px-2 py-0.5 text-[10.5px] font-semibold ring-1 ring-white/25 hover:bg-white/30"
                >
                  {copiedId ? t("Tersalin", "Copied") : t("Salin", "Copy")}
                </button>
              </div>
            </div>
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
              <p className="mb-2 text-[13px] font-semibold text-[#334155]">
                {t("Akun marketplace yang terhubung ({n})", "Connected marketplace accounts ({n})", {
                  n: detailStore.marketplaces.length,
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

            {/* Connection history: every account linked to this store, connected and disconnected */}
            <div>
              <p className="mb-2 text-[13px] font-semibold text-[#334155]">
                {t("Riwayat koneksi marketplace", "Marketplace connection history")}
              </p>
              {(() => {
                const loc = locale === "en" ? "en-GB" : "id-ID";
                const fmt = (iso?: string) =>
                  iso
                    ? new Date(iso).toLocaleString(loc, {
                        day: "numeric",
                        month: "short",
                        year: "numeric",
                        hour: "2-digit",
                        minute: "2-digit",
                        timeZone: "Asia/Jakarta",
                      })
                    : t("Waktu tidak tercatat", "Time not recorded");
                const events = historyEvents;
                if (events.length === 0) {
                  return (
                    <p className="rounded-xl border border-dashed border-[#DCE3EE] px-3.5 py-4 text-center text-[12px] text-[#94A3B8]">
                      {t("Belum ada akun marketplace yang pernah terhubung ke toko ini.", "No marketplace account has been connected to this store yet.")}
                    </p>
                  );
                }
                return (
                  <>
                  <ol className="relative space-y-2.5 border-l-2 border-[#E6ECF5] pl-4">
                    {historyPage.slice.map((ev) => {
                      const on = ev.kind === "connected";
                      return (
                        <li key={ev.key} className="relative">
                          <span
                            aria-hidden
                            className={cn(
                              "absolute top-1.5 -left-[23px] h-3 w-3 rounded-full ring-4 ring-white",
                              on ? "bg-[#10B981]" : "bg-[#EF4444]",
                            )}
                          />
                          <div className="flex items-start justify-between gap-2 rounded-xl border border-[#EEF2F6] bg-[#FAFBFD] px-3 py-2">
                            <div className="flex min-w-0 items-center gap-2">
                              <ChannelBadge channel={ev.h.channel} className="h-5 w-5 shrink-0 rounded-[5px]" />
                              <div className="min-w-0">
                                <p className="truncate text-[12.5px] font-semibold text-[#0F172A]">{ev.h.accountName}</p>
                                <p className="text-[11px] text-[#64748B]">{fmt(ev.at)}</p>
                              </div>
                            </div>
                            <span
                              className={cn(
                                "shrink-0 rounded-full px-2 py-0.5 text-[10.5px] font-bold",
                                on ? "bg-[#ECFDF5] text-[#047857]" : "bg-[#FEF2F2] text-[#DC2626]",
                              )}
                            >
                              {on ? t("Terhubung", "Connected") : t("Diputus", "Disconnected")}
                            </span>
                          </div>
                        </li>
                      );
                    })}
                  </ol>
                  <PosCatalogPager
                    page={historyPage.page}
                    pages={historyPage.pages}
                    from={historyPage.from}
                    to={historyPage.to}
                    total={historyPage.total}
                    onPage={historyPage.setPage}
                  />
                  </>
                );
              })()}
            </div>
          </div>
        )}
      </DetailDrawer>

      {/* Create / Edit Store Drawer */}
      <DetailDrawer
        centered
        open={storeFormOpen}
        onClose={() => setStoreFormOpen(false)}
        title={editingStoreId ? t("Ubah toko", "Edit store") : t("Buat toko baru", "Create new store")}
        subtitle={t("Atur identitas toko dan cara stoknya dikelola.", "Set the store's identity and how its stock is managed.")}
      >
        <form onSubmit={(e) => void handleSaveStore(e)} className="space-y-3.5">
          {/* Quota (read-only): new store = stores left in the plan; editing = marketplace slots left */}
          {(() => {
            const isCreate = !editingStoreId;
            const used = isCreate ? usedStores : (visibleStores.find((st) => st.id === editingStoreId)?.marketplaces.length ?? 0);
            const max = isCreate ? maxStores : maxConn;
            const unlimited = isCreate && max <= 0;
            const remaining = unlimited ? 0 : Math.max(0, max - used);
            const pct = unlimited || max <= 0 ? 0 : Math.min(100, Math.round((used / max) * 100));
            const planName = sub?.plan_name ?? "";
            const full = !unlimited && remaining === 0;
            return (
              <div
                className={cn(
                  "rounded-xl border px-3 py-2.5",
                  full ? "border-[#FECACA] bg-[#FEF2F2]" : "border-[#BFDBFE] bg-gradient-to-br from-[#EFF6FF] to-white",
                )}
              >
                <div className="flex items-center justify-between gap-3">
                  <div className="flex min-w-0 items-center gap-2.5">
                    <span
                      className={cn(
                        "flex h-8 w-8 shrink-0 items-center justify-center rounded-lg",
                        full ? "bg-[#FEE2E2] text-[#DC2626]" : "bg-[#DBEAFE] text-[#2563EB]",
                      )}
                    >
                      {isCreate ? <Store className="h-4 w-4" /> : <Link2 className="h-4 w-4" />}
                    </span>
                    <div className="min-w-0">
                      <p className="truncate text-[11.5px] font-semibold text-[#475569]">
                        {isCreate
                          ? planName
                            ? t("Sisa kuota toko · paket {plan}", "Store quota left · {plan} plan", { plan: planName })
                            : t("Sisa kuota toko", "Store quota left")
                          : t("Sisa kuota marketplace toko ini", "Marketplace slots left for this store")}
                      </p>
                      <p className={cn("text-[15px] leading-tight font-extrabold tabular-nums", full ? "text-[#B91C1C]" : "text-[#0F172A]")}>
                        {unlimited
                          ? t("Tanpa batas", "Unlimited")
                          : isCreate
                            ? t("{n} toko", "{n} stores", { n: formatNumber(remaining) })
                            : t("{n} akun", "{n} accounts", { n: formatNumber(remaining) })}
                      </p>
                    </div>
                  </div>
                  {!unlimited && (
                    <span className="shrink-0 text-[11.5px] font-semibold text-[#64748B] tabular-nums">
                      {t("{used} dari {max} terpakai", "{used} of {max} used", { used: formatNumber(used), max: formatNumber(max) })}
                    </span>
                  )}
                </div>
                {!unlimited && (
                  <div className="mt-2 h-1 overflow-hidden rounded-full bg-white ring-1 ring-black/5">
                    <div
                      className={cn("h-full rounded-full transition-all", full ? "bg-[#EF4444]" : pct >= 80 ? "bg-[#F59E0B]" : "bg-[#2563EB]")}
                      style={{ width: `${Math.max(pct, 3)}%` }}
                    />
                  </div>
                )}
              </div>
            );
          })()}

          {/* Identity */}
          <fieldset className="space-y-2.5">
            <legend className="mb-1.5 text-[12px] font-semibold text-[#64748B]">
              {t("Identitas toko", "Store identity")}
            </legend>
            <StoreLogoPicker value={storeLogo} onChange={setStoreLogo} />
            <div className="grid gap-2.5 sm:grid-cols-[1.4fr_1fr]">
            <div>
              <label htmlFor="store-name" className="mb-1 block text-[12px] font-semibold text-[#334155]">
                {t("Nama toko", "Store name")} <span className="text-[#DC2626]">*</span>
              </label>
              <div className="relative">
                <Store className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#94A3B8]" />
                <input
                  id="store-name"
                  required
                  value={storeName}
                  onChange={(e) => setStoreName(e.target.value)}
                  placeholder={t("Contoh: Toko Utama Jakarta", "e.g. Main Store Jakarta")}
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white pr-3 pl-9 text-[13px] transition focus:border-[#2563EB] focus:ring-4 focus:ring-[#2563EB]/15 focus:outline-none"
                />
              </div>
            </div>
            <div>
              <label htmlFor="store-code" className="mb-1 block text-[12px] font-semibold text-[#334155]">
                {t("Kode toko", "Store code")} <span className="text-[#DC2626]">*</span>
              </label>
              {(() => {
                // The merchant tag prefix (e.g. "3HIP6-") is fixed; only the part after it is editable.
                // Legacy codes that do not use the tag (edit only) stay fully editable.
                const prefix = `${merchantCodeTag(me.merchant_id)}-`;
                const locked = !editingStoreId || storeCode.toUpperCase().startsWith(prefix);
                const suffix = locked ? storeCode.slice(prefix.length) : storeCode;
                return (
                  <div className="flex h-10 w-full overflow-hidden rounded-xl border border-[#CBD5E1] bg-white transition focus-within:border-[#2563EB] focus-within:ring-4 focus-within:ring-[#2563EB]/15">
                    {locked ? (
                      <span
                        className="flex shrink-0 items-center gap-1.5 border-r border-[#E2E8F0] bg-[#F1F5F9] pr-2.5 pl-3 font-mono text-[13px] font-bold text-[#64748B] select-none"
                        title={t("Awalan kode toko akun Anda, tidak bisa diubah", "Your account's store code prefix, cannot be changed")}
                      >
                        <Hash className="h-3.5 w-3.5 text-[#94A3B8]" />
                        {prefix}
                      </span>
                    ) : (
                      <Hash className="ml-3 h-4 w-4 shrink-0 self-center text-[#94A3B8]" />
                    )}
                    <input
                      id="store-code"
                      required
                      title={t("Unik per akun. Huruf besar, angka, - atau _ (2–50 karakter).", "Unique per account. Capitals, digits, - or _ (2–50 characters).")}
                      value={suffix}
                      onChange={(e) => {
                        const v = e.target.value.toUpperCase();
                        setStoreCode(locked ? prefix + v.replace(/[^A-Z0-9_-]/g, "") : v);
                      }}
                      placeholder={
                        locked
                          ? nextStoreCode(me.merchant_id, allStores.map((s) => s.storeCode)).slice(prefix.length)
                          : nextStoreCode(me.merchant_id, allStores.map((s) => s.storeCode))
                      }
                      className="h-full min-w-0 flex-1 bg-transparent px-2.5 font-mono text-[13px] uppercase focus:outline-none"
                    />
                  </div>
                );
              })()}
            </div>
            </div>
          </fieldset>

          {/* Stock settings */}
          <fieldset className="space-y-2.5">
            <legend className="mb-1.5 text-[12px] font-semibold text-[#64748B]">
              {t("Pengaturan stok", "Stock settings")}
            </legend>
            <div>
              <label htmlFor="store-wh" className="mb-1 block text-[12px] font-semibold text-[#334155]">
                {t("Gudang utama", "Primary warehouse")}
              </label>
              <div className="relative">
                <WarehouseIcon className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#94A3B8]" />
                <select
                  id="store-wh"
                  value={primaryWarehouse}
                  onChange={(e) => setPrimaryWarehouse(e.target.value)}
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white pr-3 pl-9 text-[13px] transition focus:border-[#2563EB] focus:ring-4 focus:ring-[#2563EB]/15 focus:outline-none"
                >
                  <option value="">{t("— Belum dipilih —", "— Not selected —")}</option>
                  {liveWarehouses.map((w) => (
                    <option key={w.id} value={w.id}>
                      {w.code} — {w.name}
                    </option>
                  ))}
                </select>
              </div>
            </div>
          </fieldset>

          <div className="grid grid-cols-2 gap-2 border-t border-[#F1F5F9] pt-3">
            <button
              type="button"
              onClick={() => setStoreFormOpen(false)}
              disabled={savingStore}
              className="h-10 rounded-xl border border-[#DCE3EE] bg-white text-[13px] font-semibold text-[#475569] transition hover:bg-[#F8FAFC] disabled:opacity-60"
            >
              {t("Batal", "Cancel")}
            </button>
            <button
              type="submit"
              disabled={savingStore}
              className="inline-flex h-10 items-center justify-center gap-1.5 rounded-xl bg-gradient-to-r from-[#2563EB] to-[#1D4ED8] text-[13px] font-semibold text-white shadow-md shadow-blue-600/20 transition hover:from-[#1D4ED8] hover:to-[#1E40AF] disabled:opacity-60"
            >
              {savingStore && <Loader2 className="h-4 w-4 animate-spin" />}
              {editingStoreId ? tr("omnichannel.saveStoreChanges") : tr("omnichannel.createNewStoreBtn")}
            </button>
          </div>
        </form>
      </DetailDrawer>

      <ConfirmDialog
        open={!!confirmDeactivate}
        onClose={() => setConfirmDeactivate(null)}
        onConfirm={() => {
          const r = confirmDeactivate;
          setConfirmDeactivate(null);
          if (r) void handleToggleStatus(r);
        }}
        tone="danger"
        title={t("Nonaktifkan toko {code}?", "Deactivate store {code}?", { code: confirmDeactivate?.storeCode ?? "" })}
        description={t(
          "Sinkronisasi stok dan pesanan baru untuk {name} akan dihentikan sampai toko diaktifkan kembali.",
          "Stock and new-order sync for {name} will stop until the store is activated again.",
          { name: confirmDeactivate?.storeName ?? "" },
        )}
        confirmLabel={t("Ya, nonaktifkan", "Yes, deactivate")}
        cancelLabel={t("Batal", "Cancel")}
      />

      <StoreDeleteDialog
        store={
          deleteTarget
            ? { storeCode: deleteTarget.storeCode, storeName: deleteTarget.storeName, marketplaces: deleteTarget.marketplaces.length }
            : null
        }
        busy={deleting}
        error={deleteError}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={(code, password) => void handleDeleteStore(code, password)}
      />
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
