"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Edit3, ExternalLink, Layers, Link2, Plus, Power, RefreshCw, ShieldCheck, Store, Unlink } from "lucide-react";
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
import { api, errorMessage } from "@/lib/api/client";
import type { Page, Warehouse } from "@/lib/api/types";
import { useCan, useSession } from "@/lib/auth/session";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { SALES_ORDERS_QUERY_KEY, useSalesOrders } from "@/lib/enterprise/sales-orders";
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
  const { tr } = useLocale();
  const {
    visibleStores,
    sellerInventoryMode,
    setSellerInventoryMode,
    upsertStore,
    createSellerStoreAsync,
    startShopeeOAuth,
    toggleStoreStatus,
    connectMarketplaceToStore,
    disconnectMarketplaceFromStore,
  } = useSellerStores();
  const { allOrders } = useSalesOrders();
  const router = useRouter();
  const queryClient = useQueryClient();
  const canReadCatalog = useCan("catalog:read");
  const canWriteIntegrations = useCan("integrations:write");
  const [syncingAll, setSyncingAll] = useState(false);
  const warehousesQuery = useQuery({
    queryKey: ["warehouses", "stores-form"],
    queryFn: () => api<Page<Warehouse>>("/warehouses"),
    enabled: canReadCatalog,
  });
  const liveWarehouses = warehousesQuery.data?.items ?? [];

  const [detailStore, setDetailStore] = useState<EnrichedStoreRow | null>(null);
  const [storeFormOpen, setStoreFormOpen] = useState(false);
  const [editingStoreId, setEditingStoreId] = useState<string | undefined>(undefined);
  const [connectMpStore, setConnectMpStore] = useState<SellerStoreEntity | null>(null);
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  // Store Form State
  const [storeCode, setStoreCode] = useState("");
  const [storeName, setStoreName] = useState("");
  const [brandFocus, setBrandFocus] = useState("General");
  const [primaryWarehouse, setPrimaryWarehouse] = useState("");
  const [inventoryMode, setInventoryMode] = useState<StoreInventorySetting>("INHERIT_SELLER");
  const [maxConn, setMaxConn] = useState(6);

  // Connect Marketplace Form State
  const [mpChannel, setMpChannel] = useState("Shopee");
  const [mpAccName, setMpAccName] = useState("");
  const [mpAccId, setMpAccId] = useState("");

  async function handleSyncShopeeAll() {
    setSyncingAll(true);
    try {
      const res = await api<{
        items: Array<{
          shop_name: string;
          products_synced: number;
          variants_synced: number;
          orders_synced: number;
          escrows_confirmed: number;
          warnings: string[];
        }>;
      }>("/integrations/shopee/sync-all", { method: "POST", body: { days_back: 90 } });
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["seller-stores"] }),
        queryClient.invalidateQueries({ queryKey: ["channel-accounts"] }),
        queryClient.invalidateQueries({ queryKey: ["products"] }),
        queryClient.invalidateQueries({ queryKey: ["inventory-balances"] }),
        queryClient.invalidateQueries({ queryKey: ["channel-mappings"] }),
        queryClient.invalidateQueries({ queryKey: ["unified-orders"] }),
        queryClient.invalidateQueries({ queryKey: SALES_ORDERS_QUERY_KEY }),
        queryClient.invalidateQueries({ queryKey: ["dashboard"] }),
      ]);
      const msg = (res.items ?? [])
        .map(
          (x) =>
            `${x.shop_name}: ${x.products_synced} produk (${x.variants_synced} SKU), ${x.orders_synced} pesanan (${x.escrows_confirmed} escrow)`,
        )
        .join("; ");
      setToast({
        tone: "ok",
        msg: msg ? `Sinkronisasi Shopee selesai — ${msg}.` : "Tidak ada akun Shopee aktif untuk disinkronkan.",
      });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setSyncingAll(false);
    }
  }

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
        setToast({ tone: "err", msg: created.error ?? "Gagal menyimpan Store ke database." });
        return;
      }
      setStoreFormOpen(false);
      setToast({
        tone: "ok",
        msg: `Store baru ${storeCode.toUpperCase()} (${storeName}) berhasil disimpan ke PostgreSQL.`,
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
      setToast({ tone: "err", msg: res.error ?? "Gagal menyimpan Store." });
      return;
    }
    setStoreFormOpen(false);
    setToast({
      tone: "ok",
      msg: `Store ${storeCode.toUpperCase()} berhasil diperbarui.`,
    });
  }

  async function handleConnectMp(e: React.FormEvent) {
    e.preventDefault();
    if (!connectMpStore) return;
    if (mpChannel === "Shopee") {
      const oauthRes = await startShopeeOAuth(connectMpStore.id, "/stores");
      if (!oauthRes.ok) {
        setToast({ tone: "err", msg: oauthRes.error ?? "Gagal memulai otorisasi Shopee OAuth." });
      }
      return;
    }
    if (mpChannel === "Loopa Store") {
      setConnectMpStore(null);
      router.push("/integrations");
      return;
    }
    const res = connectMarketplaceToStore({
      storeCode: connectMpStore.storeCode,
      channel: mpChannel,
      accountName: mpAccName,
      accountIdentifier: mpAccId,
    });
    if (!res.ok) {
      setToast({ tone: "err", msg: res.error ?? "Gagal menghubungkan marketplace." });
      return;
    }
    setConnectMpStore(null);
    setMpAccName("");
    setMpAccId("");
    setToast({
      tone: "ok",
      msg: `Akun ${mpChannel} berhasil ditautkan ke ${connectMpStore.storeName} sesuai aturan kepemilikan tunggal.`,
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
                  ? "Deactivated"
                  : effective === "CENTRALIZED"
                    ? "Terpusat (Seller)"
                    : "Per Store & WH"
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
            onClick={() => setConnectMpStore(r)}
            className="inline-flex items-center gap-1 rounded-lg bg-[#E6F2FF] px-2.5 py-1 text-[11.5px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF]"
          >
            <Link2 className="h-3 w-3" />
            <span>+ Marketplace</span>
          </button>
          <button
            type="button"
            onClick={() => openEditStore(r)}
            className="rounded-lg border border-[#DCE3EE] p-1 text-[#475569] hover:bg-[#F8FAFC]"
            title="Edit Store"
          >
            <Edit3 className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={() => {
              toggleStoreStatus(r.id);
              setToast({
                tone: "ok",
                msg:
                  r.status === "ACTIVE"
                    ? `Store ${r.storeCode} dinonaktifkan sementara (sinkronisasi stok & order baru dihentikan).`
                    : `Store ${r.storeCode} diaktifkan kembali.`,
              });
            }}
            className="rounded-lg border border-[#DCE3EE] p-1 text-[#475569] hover:bg-[#F8FAFC]"
            title={r.status === "ACTIVE" ? "Deactivate Store" : "Activate Store"}
          >
            <Power className={cn("h-3.5 w-3.5", r.status === "ACTIVE" ? "text-[#059669]" : "text-[#DC2626]")} />
          </button>
        </div>
      ),
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={tr("omnichannel.storesCategory")}
        title={tr("omnichannel.storesTitle")}
        description={tr("omnichannel.storesDesc")}
        actions={
          <>
            <div className="inline-flex rounded-xl border border-[#DCE3EE] bg-white p-1">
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
            {canWriteIntegrations && (
              <button
                type="button"
                disabled={syncingAll}
                onClick={() => void handleSyncShopeeAll()}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#EE4D2D] px-3.5 text-[12.5px] font-semibold text-white hover:bg-[#D73211] disabled:opacity-60"
              >
                <RefreshCw className={cn("h-3.5 w-3.5", syncingAll && "animate-spin")} />
                <span>{syncingAll ? tr("omnichannel.syncing") : tr("omnichannel.syncShopeeData")}</span>
              </button>
            )}
            <button
              type="button"
              disabled={storeLimitReached}
              title={
                storeLimitReached
                  ? `Batas ${maxStores} toko paket ${sub?.plan_name ?? ""} sudah tercapai.`
                  : undefined
              }
              onClick={openCreateStore}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:cursor-not-allowed disabled:opacity-50"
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
            Kuota toko paket <strong>{sub.plan_name}</strong>:{" "}
            <strong className="tabular-nums">
              {formatNumber(usedStores)} / {maxStores > 0 ? formatNumber(maxStores) : "Unlimited"}
            </strong>
            {storeLimitReached ? " — batas tercapai, upgrade paket untuk menambah toko." : ""}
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

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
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
          value={formatIDR(enriched.reduce((s, r) => s + r.netSales, 0))}
          subtext={tr("omnichannel.kpiConsolidatedSalesSub")}
        />
        <EnterpriseKpiCard
          label={tr("omnichannel.kpiConsolidatedOrders")}
          value={formatNumber(enriched.reduce((s, r) => s + r.ordersCount, 0))}
          subtext={`Mode: ${sellerInventoryMode === "CENTRALIZED" ? "Terpusat" : "Store + WH"}`}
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
      />

      {/* Store Detail Drawer */}
      <DetailDrawer
        open={!!detailStore}
        onClose={() => setDetailStore(null)}
        title={detailStore ? `${detailStore.storeCode} — ${detailStore.storeName}` : ""}
        subtitle={detailStore ? `Store ID: ${detailStore.id}` : ""}
        badge={detailStore && <EnterpriseStatusBadge status={detailStore.status} />}
      >
        {detailStore && (
          <div className="space-y-4">
            <div className="grid grid-cols-3 gap-3 rounded-xl bg-[#F8FAFC] p-4 text-center">
              <div>
                <p className="text-[11px] text-[#64748B]">Store Orders</p>
                <p className="text-[16px] font-extrabold text-[#0F172A]">{detailStore.ordersCount}</p>
              </div>
              <div>
                <p className="text-[11px] text-[#64748B]">Store Net Sales</p>
                <p className="text-[16px] font-extrabold text-[#007AFF]">{formatIDR(detailStore.netSales)}</p>
              </div>
              <div>
                <p className="text-[11px] text-[#64748B]">Rata-rata per Pesanan</p>
                <p className="text-[16px] font-extrabold text-[#0F172A]">
                  {formatIDR(detailStore.ordersCount > 0 ? detailStore.netSales / detailStore.ordersCount : 0)}
                </p>
              </div>
            </div>

            <div>
              <p className="mb-2 text-[12px] font-bold tracking-wide text-[#475569] uppercase">
                Akun Marketplace Milik Store Ini ({detailStore.marketplaces.length} / {detailStore.maxMarketplaceConnections})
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
                            msg: `Koneksi ${m.accountName} (${m.channel}) dilepas dari ${detailStore.storeCode}.`,
                          });
                        }}
                        className="inline-flex items-center gap-1 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-2 py-1 text-[11px] font-semibold text-[#B91C1C] hover:bg-[#FEE2E2]"
                      >
                        <Unlink className="h-3 w-3" />
                        <span>Disconnect</span>
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </div>

            <div>
              <p className="mb-2 text-[12px] font-bold tracking-wide text-[#475569] uppercase">
                Shared Warehouses Melayani Store Ini (Tanpa Duplikasi Physical Stock)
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
        title={editingStoreId ? "Edit Seller Store" : "Create New Store"}
        subtitle="Setiap Store wajib memiliki kode unik dan dapat mengatur mode pengelolaan inventori sendiri"
      >
        <form onSubmit={(e) => void handleSaveStore(e)} className="space-y-4">
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Unique Store Code *</label>
              <input
                required
                value={storeCode}
                onChange={(e) => setStoreCode(e.target.value)}
                placeholder={formatStoreCode(me.merchant_id, visibleStores.length + 1)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[13px] uppercase"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Batas Kuota Marketplace</label>
              <input
                type="number"
                min={1}
                max={30}
                value={maxConn}
                onChange={(e) => setMaxConn(Math.max(1, Number(e.target.value)))}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
              />
            </div>
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Store Name *</label>
            <input
              required
              value={storeName}
              onChange={(e) => setStoreName(e.target.value)}
              placeholder="Masukkan nama Store..."
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
            />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Primary Warehouse</label>
              <select
                value={primaryWarehouse}
                onChange={(e) => setPrimaryWarehouse(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                <option value="">— Belum dipilih —</option>
                {liveWarehouses.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.code} — {w.name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Mode Pengelolaan Inventory</label>
              <select
                value={inventoryMode}
                onChange={(e) => setInventoryMode(e.target.value as StoreInventorySetting)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-2.5 text-[12.5px]"
              >
                <option value="INHERIT_SELLER">Ikuti Default Seller</option>
                <option value="CENTRALIZED">Terpusat (Shared Pool)</option>
                <option value="BY_STORE_WAREHOUSE">Terpisah per Store & WH</option>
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

      {/* Connect Marketplace Account to Store Drawer */}
      <DetailDrawer
        open={!!connectMpStore}
        onClose={() => setConnectMpStore(null)}
        title={connectMpStore ? `Hubungkan Marketplace → ${connectMpStore.storeName}` : ""}
        subtitle="Satu akun marketplace hanya boleh terhubung ke satu Store dan tunduk pada kuota integrasi Store"
      >
        <form onSubmit={(e) => void handleConnectMp(e)} className="space-y-4">
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Marketplace *</label>
            <select
              value={mpChannel}
              onChange={(e) => setMpChannel(e.target.value)}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
            >
              <option value="Shopee">Shopee (OAuth 2.0 Open Platform)</option>
              <option value="Tokopedia">Tokopedia</option>
              <option value="TikTok Shop">TikTok Shop</option>
              <option value="Lazada">Lazada</option>
              <option value="Loopa Store">Loopa Store</option>
              <option value="Shopify">Shopify</option>
              <option value="WooCommerce">WooCommerce</option>
              <option value="Offline POS">Offline POS</option>
            </select>
          </div>
          {mpChannel === "Shopee" ? (
            <div className="rounded-xl border border-[#FFEDD5] bg-[#FFF7ED] p-3.5 text-[12.5px] text-[#9A3412]">
              Akun Shopee dihubungkan melalui halaman otorisasi resmi <strong>Shopee Open Platform v2</strong>. Klik
              tombol di bawah untuk mengarahkan ke <code>/api/v2/shop/auth_partner</code>.
            </div>
          ) : mpChannel === "Loopa Store" ? (
            <div className="rounded-xl border border-[#CCE4FF] bg-[#E6F2FF] p-3.5 text-[12.5px] text-[#003D80]">
              Toko Loopa dihubungkan melalui kontrak omnichannel <code>PROVIO-providers</code> ↔{" "}
              <code>catalog-service</code> dengan tanda tangan HMAC-SHA256 &amp; enkripsi AES-256-GCM. Klik tombol di
              bawah untuk memilih toko Loopa aktif di halaman Channel Integration.
            </div>
          ) : (
            <>
              <div>
                <label className="mb-1 block text-[12px] font-semibold">Nama Akun Toko di Marketplace *</label>
                <input
                  required
                  value={mpAccName}
                  onChange={(e) => setMpAccName(e.target.value)}
                  placeholder="Masukkan nama akun toko marketplace..."
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
                />
              </div>
              <div>
                <label className="mb-1 block text-[12px] font-semibold">Unique Account / Shop ID *</label>
                <input
                  required
                  value={mpAccId}
                  onChange={(e) => setMpAccId(e.target.value)}
                  placeholder="Masukkan ID unik toko marketplace..."
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[13px]"
                />
              </div>
            </>
          )}
          <button
            type="submit"
            className="inline-flex h-10 w-full items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC]"
          >
            {(mpChannel === "Shopee" || mpChannel === "Loopa Store") && <ExternalLink className="h-4 w-4" />}
            <span>
              {mpChannel === "Shopee"
                ? "Connect Shopee via OAuth 2.0"
                : mpChannel === "Loopa Store"
                  ? "Buka Integrasi Loopa (PROVIO-providers)"
                  : "Validasi Kepemilikan & Hubungkan"}
            </span>
          </button>
        </form>
      </DetailDrawer>
    </div>
  );
}

export function StoreDetailView({ storeId }: { storeId: string }) {
  const { tr } = useLocale();
  return (
    <div className="space-y-4">
      <EnterprisePageHeader
        category="SELLER · STORE DETAIL"
        title={`Store Detail · ${storeId}`}
        description="Kelola daftar lengkap Store dan integrasi marketplace Anda melalui halaman Seller Stores Management."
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
