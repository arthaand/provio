"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";
import { api, errorMessage, setActiveStoreHeader } from "@/lib/api/client";
import { sendEncryptedAuthRequest } from "@/lib/auth/payload-crypto";
import { useCan, useSession } from "@/lib/auth/session";

export type InventoryGovernanceMode = "CENTRALIZED" | "BY_STORE_WAREHOUSE";
export type StoreInventorySetting = "INHERIT_SELLER" | "CENTRALIZED" | "BY_STORE_WAREHOUSE";

export type ApiChannelAccount = {
  id: string;
  seller_id: string;
  seller_store_id: string;
  seller_store_code: string;
  seller_store_name: string;
  integration_store_id?: string;
  channel_code: string;
  channel_name: string;
  external_shop_id: string;
  account_identifier: string;
  shop_name: string;
  custom_name?: boolean;
  connection_status: string;
  authorization_status: string;
  api_status: string;
  has_encrypted_token: boolean;
  access_expires_at?: string;
  refresh_expires_at?: string;
  connected_at?: string;
  last_synced_at?: string;
  disconnected_at?: string;
  granted_permissions: string[];
};

export type ApiSellerStore = {
  id: string;
  seller_id: string;
  store_code: string;
  store_name: string;
  description: string;
  inventory_mode: StoreInventorySetting;
  default_warehouse_id?: string;
  max_marketplace_connections: number;
  connected_channels_count: number;
  status: "ACTIVE" | "SUSPENDED";
  created_at: string;
  logo_url?: string;
  channel_accounts: ApiChannelAccount[];
};

export type StoreMarketplaceAccount = {
  id: string;
  channel: string;
  accountName: string;
  accountIdentifier: string;
  status: "CONNECTED" | "DEGRADED";
  connectedAt: string;
};

export type SharedWarehouseLink = {
  warehouseCode: string;
  priorityRank: number;
  costIndex: number;
  shippingZone: string;
};

export type SellerStoreEntity = {
  id: string;
  storeCode: string;
  storeName: string;
  brandFocus: string;
  primaryWarehouse: string;
  sharedWarehouses: SharedWarehouseLink[];
  inventoryMode: StoreInventorySetting;
  maxMarketplaceConnections: number;
  status: "ACTIVE" | "SUSPENDED";
  marketplaces: StoreMarketplaceAccount[];
  /** ISO timestamp; missing for browser-only draft stores. */
  createdAt?: string;
  /** Store logo as an image data URL (empty when none). */
  logoUrl?: string;
  /** Every marketplace account ever linked to this store, including disconnected ones (newest first). */
  accountHistory?: StoreAccountHistoryEntry[];
};

export type StoreAccountHistoryEntry = {
  id: string;
  channel: string;
  accountName: string;
  accountIdentifier: string;
  connectedAt?: string;
  disconnectedAt?: string;
  disconnected: boolean;
};

export type UserStoreAccessRecord = {
  id: string;
  userName: string;
  email: string;
  role: string;
  rawRoleCode?: string;
  accessScope: "ALL_STORES" | "SELECTED_STORES";
  allowedStoreCodes: string[];
  lastReviewedAt?: string;
};

type CreateStoreInput = {
  id?: string;
  storeCode: string;
  storeName: string;
  brandFocus: string;
  primaryWarehouse: string;
  inventoryMode: StoreInventorySetting;
  maxMarketplaceConnections: number;
  /** Optional logo data URL. */
  logoUrl?: string;
};

export type UpdateStorePatch = {
  storeCode?: string;
  storeName?: string;
  description?: string;
  inventoryMode?: StoreInventorySetting;
  /** Warehouse UUID, or "" to clear. */
  defaultWarehouseId?: string;
  status?: "ACTIVE" | "SUSPENDED";
  /** Logo data URL, or "" to remove it. */
  logoUrl?: string;
};

type ConnectMarketplaceInput = {
  storeCode: string;
  channel: string;
  accountName: string;
  accountIdentifier: string;
};

type SellerStoreContextValue = {
  stores: SellerStoreEntity[];
  visibleStores: SellerStoreEntity[];
  selectedStoreScope: string;
  setSelectedStoreScope: (scope: string) => void;
  activeStore: SellerStoreEntity | null;
  sellerInventoryMode: InventoryGovernanceMode;
  setSellerInventoryMode: (mode: InventoryGovernanceMode) => void;
  effectiveInventoryMode: InventoryGovernanceMode;
  userStoreAccessList: UserStoreAccessRecord[];
  activeViewerId: string;
  setActiveViewerId: (userId: string) => void;
  canViewAllStores: boolean;
  upsertStore: (input: CreateStoreInput) => { ok: boolean; error?: string };
  createSellerStoreAsync: (input: CreateStoreInput) => Promise<{ ok: boolean; store?: ApiSellerStore; error?: string }>;
  /** Permanently deletes a store with its settings and sales data (orders, payments, customers, finance rows). */
  deleteSellerStoreAsync: (
    storeId: string,
    confirmCode: string,
    password: string,
  ) => Promise<{ ok: boolean; accountsRemoved?: number; ordersDeleted?: number; error?: string }>;
  /** True while the store list is loading for the first time. */
  storesLoading: boolean;
  /** IDs of stores saved in the database (others are browser-only drafts). */
  dbStoreIds: Set<string>;
  /** Saves edits to a database store (PATCH /seller-stores/{id}); omitted fields stay unchanged. */
  updateSellerStoreAsync: (storeId: string, patch: UpdateStorePatch) => Promise<{ ok: boolean; store?: ApiSellerStore; error?: string }>;
  startShopeeOAuth: (
    sellerStoreId: string,
    returnPath?: string,
    redirectUrl?: string,
  ) => Promise<{ ok: boolean; openedInNewTab?: boolean; authorizationUrl?: string; error?: string }>;
  disconnectChannelAccountAsync: (accountId: string) => Promise<{ ok: boolean; error?: string }>;
  refreshStores: () => Promise<void>;
  toggleStoreStatus: (storeId: string) => void;
  connectMarketplaceToStore: (input: ConnectMarketplaceInput) => { ok: boolean; error?: string };
  disconnectMarketplaceFromStore: (storeCode: string, mpId: string) => void;
  updateUserStoreAccess: (userId: string, scope: "ALL_STORES" | "SELECTED_STORES", codes: string[]) => void;
  resolveStoreForAccountName: (accountName: string, skuHint?: string) => SellerStoreEntity;
  matchesActiveStoreScope: (storeCode: string) => boolean;
};

const EMPTY_FALLBACK_STORE: SellerStoreEntity = {
  id: "",
  storeCode: "UNASSIGNED",
  storeName: "Belum Ada Store",
  brandFocus: "General",
  primaryWarehouse: "—",
  sharedWarehouses: [],
  inventoryMode: "INHERIT_SELLER",
  maxMarketplaceConnections: 15,
  status: "ACTIVE",
  marketplaces: [],
};

const SellerStoreContext = createContext<SellerStoreContextValue | null>(null);

const STORE_SCOPE_PREFIX = "PROVIO_store_scope:";

type ApiMerchantMember = {
  user_id: string;
  username?: string;
  email: string;
  role_code: string;
  role_name: string;
  status: string;
  store_access_scope?: "ALL_STORES" | "SELECTED_STORES";
  allowed_store_codes?: string[];
  allowed_modules?: ("PROVIO" | "COMMERCE" | "PROCURE" | "INSIGHT" | "GROWTH" | "FINANCE")[];
  invite_expires_at?: string;
  created_at?: string;
  last_access_reviewed_at?: string;
};

export function SellerStoreProvider({ children }: { children: React.ReactNode }) {
  const me = useSession();
  const queryClient = useQueryClient();
  const canManageMerchant = useCan("merchant:manage");
  const scopeStorageKey = `${STORE_SCOPE_PREFIX}${me.merchant_id}`;

  const [localStores, setLocalStores] = useState<SellerStoreEntity[]>([]);
  const [sellerInventoryMode, setSellerInventoryModeState] = useState<InventoryGovernanceMode>("CENTRALIZED");
  // The stock grouping chosen on the inventory page is remembered per merchant on this browser.
  const inventoryModeKey = `provio:inventory-mode:${me.merchant_id}`;
  useEffect(() => {
    try {
      const saved = window.localStorage.getItem(inventoryModeKey);
      if (saved === "CENTRALIZED" || saved === "BY_STORE_WAREHOUSE") setSellerInventoryModeState(saved);
    } catch {
      /* storage unavailable: keep the default */
    }
  }, [inventoryModeKey]);
  const setSellerInventoryMode = useCallback(
    (mode: InventoryGovernanceMode) => {
      setSellerInventoryModeState(mode);
      try {
        window.localStorage.setItem(inventoryModeKey, mode);
      } catch {
        /* storage unavailable */
      }
    },
    [inventoryModeKey],
  );
  const [customUserAccess, setCustomUserAccess] = useState<UserStoreAccessRecord[]>([]);
  const [activeViewerId, setActiveViewerIdState] = useState<string>(me.user_id);
  const [selectedStoreScope, setSelectedStoreScopeState] = useState<string>("ALL");
  // The chosen store survives a reload of the tab (sessionStorage), scoped strictly per merchant_id.
  useEffect(() => {
    try {
      const saved = window.sessionStorage.getItem(scopeStorageKey);
      setSelectedStoreScopeState(saved || "ALL");
    } catch {
      setSelectedStoreScopeState("ALL");
    }
  }, [scopeStorageKey]);
  const setSelectedStoreScope = useCallback(
    (scope: string) => {
      setSelectedStoreScopeState(scope);
      try {
        window.sessionStorage.setItem(scopeStorageKey, scope);
      } catch {
        /* storage unavailable */
      }
    },
    [scopeStorageKey],
  );

  const sellerStoresQuery = useQuery({
    queryKey: ["seller-stores", me.merchant_id, me.user_id],
    queryFn: () => api<{ items: ApiSellerStore[] }>("/seller-stores"),
  });

  const membersQuery = useQuery({
    queryKey: ["seller-members", me.merchant_id],
    queryFn: () => api<{ items: ApiMerchantMember[] }>("/seller/members"),
    enabled: canManageMerchant,
  });

  const refreshStores = useCallback(async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ["seller-stores"] }),
      queryClient.invalidateQueries({ queryKey: ["channel-accounts"] }),
      queryClient.invalidateQueries({ queryKey: ["stores"] }),
    ]);
  }, [queryClient]);

  const stores = useMemo<SellerStoreEntity[]>(() => {
    const dbStores: SellerStoreEntity[] = (sellerStoresQuery.data?.items ?? []).map((st) => ({
      id: st.id,
      storeCode: st.store_code,
      storeName: st.store_name,
      brandFocus: st.description || "General",
      primaryWarehouse: st.default_warehouse_id || "—",
      sharedWarehouses: [],
      inventoryMode: st.inventory_mode,
      maxMarketplaceConnections: st.max_marketplace_connections,
      createdAt: st.created_at,
      logoUrl: st.logo_url || "",
      accountHistory: (st.channel_accounts ?? []).map((ca) => ({
        id: ca.id,
        channel: ca.channel_name || ca.channel_code,
        accountName: ca.shop_name,
        accountIdentifier: ca.account_identifier,
        connectedAt: ca.connected_at,
        disconnectedAt: ca.disconnected_at,
        disconnected: ca.connection_status === "DISCONNECTED",
      })),
      status: st.status === "SUSPENDED" ? "SUSPENDED" : "ACTIVE",
      marketplaces: (st.channel_accounts ?? [])
        .filter((ca) => ca.connection_status !== "DISCONNECTED")
        .map((ca) => ({
          id: ca.id,
          channel: ca.channel_name || ca.channel_code,
          accountName: ca.shop_name,
          accountIdentifier: ca.account_identifier,
          status: ca.api_status === "DEGRADED" || ca.api_status === "ERROR" ? "DEGRADED" : "CONNECTED",
          connectedAt: ca.connected_at ? new Date(ca.connected_at).toLocaleDateString("id-ID") : "Aktif",
        })),
    }));

    const dbCodes = new Set(dbStores.map((s) => s.storeCode.toUpperCase()));
    return [...dbStores, ...localStores.filter((l) => !dbCodes.has(l.storeCode.toUpperCase()))];
  }, [sellerStoresQuery.data, localStores]);
  const dbStoreIds = useMemo(
    () => new Set((sellerStoresQuery.data?.items ?? []).map((st) => st.id)),
    [sellerStoresQuery.data],
  );

  const userStoreAccessList = useMemo<UserStoreAccessRecord[]>(() => {
    const overridesById = new Map(customUserAccess.map((u) => [u.id, u]));
    const dbMembers = membersQuery.data?.items ?? [];
    if (dbMembers.length > 0) {
      return dbMembers.map((m) => {
        const ov = overridesById.get(m.user_id);
        const rawRole = m.role_code === "OWNER" ? "BUSINESS_OWNER" : m.role_code || "STAFF";
        return {
          id: m.user_id,
          userName: m.email ? m.email.split("@")[0] : me.seller_name || me.merchant_name || "User",
          email: m.email || me.email || `user:${m.user_id.slice(0, 8)}`,
          role: ov?.role ?? rawRole,
          rawRoleCode: m.role_code || "OWNER",
          accessScope: ov?.accessScope ?? m.store_access_scope ?? "ALL_STORES",
          allowedStoreCodes: ov?.allowedStoreCodes ?? m.allowed_store_codes ?? [],
          lastReviewedAt: m.last_access_reviewed_at,
        };
      });
    }
    const ov = overridesById.get(me.user_id);
    const selfScope = me.store_access_scope ?? "ALL_STORES";
    const selfCodes = me.allowed_store_codes ?? [];
    return [
      {
        id: me.user_id,
        userName: me.username || (me.email ? me.email.split("@")[0] : me.seller_name || me.merchant_name || "Signed-in User"),
        email: me.email || `user:${me.user_id.slice(0, 8)}`,
        role: me.permissions.includes("merchant:manage") ? "BUSINESS_OWNER" : ((me.role_code as UserStoreAccessRecord["role"]) || "STAFF"),
        rawRoleCode: me.role_code,
        accessScope: ov?.accessScope ?? selfScope,
        allowedStoreCodes: ov?.allowedStoreCodes ?? selfCodes,
      },
    ];
  }, [customUserAccess, membersQuery.data, me]);

  const activeViewer = userStoreAccessList.find((u) => u.id === activeViewerId) ?? userStoreAccessList[0];
  const canViewAllStores = !activeViewer || activeViewer.accessScope === "ALL_STORES";
  const allowedCodesForViewer = useMemo(
    () => (canViewAllStores ? [] : (activeViewer?.allowedStoreCodes ?? me.allowed_store_codes ?? [])),
    [canViewAllStores, activeViewer, me.allowed_store_codes],
  );

  const visibleStores = useMemo(() => {
    if (canViewAllStores) return stores;
    const allowedUpper = new Set(allowedCodesForViewer.map((c) => c.toUpperCase()));
    return stores.filter((s) => allowedUpper.has(s.storeCode.toUpperCase()));
  }, [stores, canViewAllStores, allowedCodesForViewer]);

  const safeScope = useMemo(() => {
    if (canViewAllStores) {
      if (selectedStoreScope === "ALL") return "ALL";
      if (stores.length === 0) return selectedStoreScope || "ALL";
      return visibleStores.some((s) => s.storeCode === selectedStoreScope) ? selectedStoreScope : "ALL";
    }
    // SELECTED_STORES member:
    if (allowedCodesForViewer.length === 0) {
      return "NONE";
    }
    if (allowedCodesForViewer.length === 1) {
      return visibleStores[0]?.storeCode ?? allowedCodesForViewer[0];
    }
    // 2+ allowed stores: allow "ALL" (meaning all permitted stores of this member) or any allowed storeCode
    if (selectedStoreScope === "ALL") {
      return "ALL";
    }
    const allowedUpper = new Set(allowedCodesForViewer.map((c) => c.toUpperCase()));
    if (allowedUpper.has(selectedStoreScope.toUpperCase())) {
      return visibleStores.find((s) => s.storeCode.toUpperCase() === selectedStoreScope.toUpperCase())?.storeCode ?? selectedStoreScope;
    }
    return "ALL";
  }, [selectedStoreScope, canViewAllStores, stores.length, visibleStores, allowedCodesForViewer]);

  function setActiveViewerId(userId: string) {
    setActiveViewerIdState(userId);
    const target = userStoreAccessList.find((u) => u.id === userId);
    if (target && target.accessScope === "SELECTED_STORES" && target.allowedStoreCodes.length > 0) {
      setSelectedStoreScope(target.allowedStoreCodes[0]);
    } else {
      setSelectedStoreScope("ALL");
    }
  }

  const activeStore = useMemo(
    () => (safeScope === "ALL" || safeScope === "NONE" ? null : stores.find((s) => s.storeCode === safeScope) ?? null),
    [safeScope, stores],
  );

  // Keep central API client X-Store-ID header synchronized during render AND invalidate non-store-keyed queries only on actual changes after mount.
  const effectiveHeaderValue =
    safeScope === "ALL" || safeScope === "NONE" ? "" : (activeStore?.id || safeScope);
  setActiveStoreHeader(effectiveHeaderValue);

  const prevScopeSigRef = useRef<string | null>(null);
  useEffect(() => {
    setActiveStoreHeader(effectiveHeaderValue);
    const sig = `${safeScope}:${effectiveHeaderValue}`;
    if (prevScopeSigRef.current === null) {
      prevScopeSigRef.current = sig;
      return;
    }
    if (prevScopeSigRef.current === sig) return;
    prevScopeSigRef.current = sig;

    void queryClient.invalidateQueries({
      predicate: (q) => {
        const root = String(q.queryKey[0] ?? "");
        return (
          root !== "seller-stores" &&
          root !== "seller-members" &&
          root !== "me" &&
          !root.startsWith("exec-dash-") &&
          !root.startsWith("dash-modal-")
        );
      },
    });
  }, [effectiveHeaderValue, safeScope, queryClient]);

  const effectiveInventoryMode: InventoryGovernanceMode = useMemo(() => {
    if (!activeStore || activeStore.inventoryMode === "INHERIT_SELLER") {
      return sellerInventoryMode;
    }
    return activeStore.inventoryMode;
  }, [activeStore, sellerInventoryMode]);

  async function createSellerStoreAsync(
    input: CreateStoreInput,
  ): Promise<{ ok: boolean; store?: ApiSellerStore; error?: string }> {
    const normCode = input.storeCode.trim().toUpperCase();
    if (!normCode || !input.storeName.trim()) {
      return { ok: false, error: "Nama Store dan Kode Store wajib diisi." };
    }
    try {
      const created = await api<ApiSellerStore>("/seller-stores", {
        method: "POST",
        body: {
          store_code: normCode,
          store_name: input.storeName.trim(),
          description: input.brandFocus || "",
          inventory_mode: input.inventoryMode || "CENTRALIZED",
          default_warehouse_id:
            input.primaryWarehouse && input.primaryWarehouse !== "—" && input.primaryWarehouse.includes("-") && input.primaryWarehouse.length === 36
              ? input.primaryWarehouse
              : "",
          max_marketplace_connections: input.maxMarketplaceConnections || 15,
          ...(input.logoUrl ? { logo_url: input.logoUrl } : {}),
        },
      });
      await refreshStores();
      return { ok: true, store: created };
    } catch (err) {
      return { ok: false, error: errorMessage(err) };
    }
  }

  async function updateSellerStoreAsync(
    storeId: string,
    patch: UpdateStorePatch,
  ): Promise<{ ok: boolean; store?: ApiSellerStore; error?: string }> {
    const body: Record<string, string> = {};
    if (patch.storeCode !== undefined) body.store_code = patch.storeCode.trim().toUpperCase();
    if (patch.storeName !== undefined) body.store_name = patch.storeName.trim();
    if (patch.description !== undefined) body.description = patch.description;
    if (patch.inventoryMode !== undefined) body.inventory_mode = patch.inventoryMode;
    if (patch.defaultWarehouseId !== undefined) body.default_warehouse_id = patch.defaultWarehouseId;
    if (patch.status !== undefined) body.status = patch.status;
    if (patch.logoUrl !== undefined) body.logo_url = patch.logoUrl;
    try {
      const updated = await api<ApiSellerStore>(`/seller-stores/${encodeURIComponent(storeId)}`, {
        method: "PATCH",
        body,
      });
      await refreshStores();
      return { ok: true, store: updated };
    } catch (err) {
      return { ok: false, error: errorMessage(err) };
    }
  }

  async function deleteSellerStoreAsync(
    storeId: string,
    confirmCode: string,
    password: string,
  ): Promise<{ ok: boolean; accountsRemoved?: number; ordersDeleted?: number; error?: string }> {
    try {
      // The owner's password travels in the same encrypted envelope as the login form.
      const res = await sendEncryptedAuthRequest<{ store_code: string; accounts_removed: number; orders_deleted: number }>(
        `/seller-stores/${encodeURIComponent(storeId)}/delete`,
        { confirm_code: confirmCode, password },
      );
      await Promise.all([
        refreshStores(),
        queryClient.invalidateQueries({ queryKey: ["subscription"] }),
        queryClient.invalidateQueries({ queryKey: ["unified-orders"] }),
      ]);
      return { ok: true, accountsRemoved: res.accounts_removed, ordersDeleted: res.orders_deleted };
    } catch (err) {
      return { ok: false, error: errorMessage(err) };
    }
  }

  async function startShopeeOAuth(
    sellerStoreId: string,
    returnPath = "/integrations",
    redirectUrl = "",
  ): Promise<{ ok: boolean; openedInNewTab?: boolean; authorizationUrl?: string; error?: string }> {
    if (!sellerStoreId) {
      return { ok: false, error: "Pilih Store terlebih dahulu sebelum menghubungkan Shopee." };
    }
    try {
      const res = await api<{ authorization_url: string }>("/integrations/shopee/authorize", {
        method: "POST",
        body: {
          seller_store_id: sellerStoreId,
          return_path: returnPath,
          redirect_url: redirectUrl.trim(),
        },
      });
      if (!res.authorization_url) {
        return { ok: false, error: "Server tidak mengembalikan URL otorisasi Shopee." };
      }
      // Only open a separate tab when the Redirect URL does NOT point to PROViO's
      // /api/v1/integrations/shopee/callback endpoint (e.g. placeholder domain).
      // The callback is always PROViO's own API (temporary tunnels are rejected by the API).
      const isNonPROVIOCallback =
        redirectUrl.trim() !== "" &&
        !redirectUrl.includes("/api/v1/integrations/shopee/callback");
      if (isNonPROVIOCallback) {
        window.open(res.authorization_url, "_blank", "noopener,noreferrer");
        return { ok: true, openedInNewTab: true, authorizationUrl: res.authorization_url };
      }
      window.location.assign(res.authorization_url);
      return { ok: true, openedInNewTab: false, authorizationUrl: res.authorization_url };
    } catch (err) {
      return { ok: false, error: errorMessage(err) };
    }
  }

  async function disconnectChannelAccountAsync(accountId: string): Promise<{ ok: boolean; error?: string }> {
    try {
      await api<{ status: string }>(`/integrations/channel-accounts/${encodeURIComponent(accountId)}/disconnect`, {
        method: "POST",
      });
      await Promise.all([
        refreshStores(),
        queryClient.invalidateQueries({ queryKey: ["channel-accounts"] }),
        queryClient.invalidateQueries({ queryKey: ["loopa-available-stores"] }),
        queryClient.invalidateQueries({ queryKey: ["sync-hub-dashboard"] }),
      ]);
      return { ok: true };
    } catch (err) {
      return { ok: false, error: errorMessage(err) };
    }
  }

  function upsertStore(input: CreateStoreInput): { ok: boolean; error?: string } {
    const normCode = input.storeCode.trim().toUpperCase();
    if (!normCode || !input.storeName.trim()) {
      return { ok: false, error: "Nama Store dan Kode Store wajib diisi." };
    }
    const conflict = stores.find(
      (s) => s.storeCode.toUpperCase() === normCode && s.id !== input.id,
    );
    if (conflict) {
      return {
        ok: false,
        error: `Kode Store "${normCode}" sudah digunakan oleh ${conflict.storeName}. Setiap Store wajib memiliki kode unik.`,
      };
    }

    if (input.id) {
      setLocalStores((prev) =>
        prev.map((s) =>
          s.id === input.id
            ? {
              ...s,
              storeCode: normCode,
              storeName: input.storeName.trim(),
              brandFocus: input.brandFocus,
              primaryWarehouse: input.primaryWarehouse,
              inventoryMode: input.inventoryMode,
              maxMarketplaceConnections: input.maxMarketplaceConnections,
            }
            : s,
        ),
      );
      return { ok: true };
    }

    void createSellerStoreAsync(input);
    return { ok: true };
  }

  function toggleStoreStatus(storeId: string) {
    setLocalStores((prev) =>
      prev.map((s) =>
        s.id === storeId ? { ...s, status: s.status === "ACTIVE" ? "SUSPENDED" : "ACTIVE" } : s,
      ),
    );
  }

  function connectMarketplaceToStore(input: ConnectMarketplaceInput): { ok: boolean; error?: string } {
    const normId = input.accountIdentifier.trim().toLowerCase();
    if (!normId || !input.accountName.trim()) {
      return { ok: false, error: "Nama akun toko dan Account Identifier wajib diisi." };
    }

    for (const st of stores) {
      const duplicate = st.marketplaces.find(
        (m) =>
          m.channel.toLowerCase() === input.channel.toLowerCase() &&
          m.accountIdentifier.toLowerCase() === normId,
      );
      if (duplicate) {
        return {
          ok: false,
          error: `Akun ${input.channel} (${input.accountIdentifier}) sudah terhubung ke Store "${st.storeName}" (${st.storeCode}). Satu akun marketplace hanya boleh dimiliki oleh satu Store.`,
        };
      }
    }

    const targetStore = stores.find((s) => s.storeCode === input.storeCode);
    if (!targetStore) return { ok: false, error: "Buat Seller Store terlebih dahulu sebelum menautkan marketplace." };
    if (targetStore.marketplaces.length >= targetStore.maxMarketplaceConnections) {
      return {
        ok: false,
        error: `Batas integrasi Store ${targetStore.storeCode} (${targetStore.maxMarketplaceConnections} akun marketplace) telah tercapai.`,
      };
    }

    setLocalStores((prev) =>
      prev.map((s) =>
        s.storeCode === input.storeCode
          ? {
            ...s,
            marketplaces: [
              ...s.marketplaces,
              {
                id: `mp-${Date.now()}`,
                channel: input.channel,
                accountName: input.accountName.trim(),
                accountIdentifier: input.accountIdentifier.trim(),
                status: "CONNECTED",
                connectedAt: new Date().toLocaleDateString("id-ID"),
              },
            ],
          }
          : s,
      ),
    );
    return { ok: true };
  }

  function disconnectMarketplaceFromStore(storeCode: string, mpId: string) {
    void disconnectChannelAccountAsync(mpId);
    setLocalStores((prev) =>
      prev.map((s) =>
        s.storeCode === storeCode
          ? { ...s, marketplaces: s.marketplaces.filter((m) => m.id !== mpId) }
          : s,
      ),
    );
  }

  function updateUserStoreAccess(
    userId: string,
    scope: "ALL_STORES" | "SELECTED_STORES",
    codes: string[],
  ) {
    const existing = userStoreAccessList.find((u) => u.id === userId);
    setCustomUserAccess((prev) => {
      const base = prev.some((u) => u.id === userId) ? prev : userStoreAccessList;
      return base.map((u) => (u.id === userId ? { ...u, accessScope: scope, allowedStoreCodes: codes } : u));
    });
    if (canManageMerchant && existing) {
      const roleCode = existing.rawRoleCode || (existing.role === "BUSINESS_OWNER" ? "OWNER" : existing.role);
      void api(`/seller/members/${encodeURIComponent(userId)}`, {
        method: "PUT",
        body: {
          role_code: roleCode,
          store_access_scope: scope,
          allowed_store_codes: codes,
        },
      }).then(() => {
        setCustomUserAccess([]);
        void queryClient.invalidateQueries({ queryKey: ["seller-members"] });
      }).catch(() => {
        /* keep local simulation state if store list is empty */
      });
    }
  }

  function resolveStoreForAccountName(accountName: string): SellerStoreEntity {
    const byAcc = stores.find((st) =>
      st.marketplaces.some((m) => m.accountName.toLowerCase() === accountName.toLowerCase()),
    );
    return byAcc ?? stores[0] ?? EMPTY_FALLBACK_STORE;
  }

  function matchesActiveStoreScope(storeCode: string): boolean {
    if (safeScope === "NONE") return false;
    if (!canViewAllStores) {
      const allowedUpper = new Set(allowedCodesForViewer.map((c) => c.toUpperCase()));
      if (!storeCode || !allowedUpper.has(storeCode.toUpperCase())) {
        return false;
      }
    }
    if (safeScope === "ALL") return true;
    return storeCode.toUpperCase() === safeScope.toUpperCase();
  }

  return (
    <SellerStoreContext.Provider
      value={{
        stores,
        visibleStores,
        selectedStoreScope: safeScope,
        setSelectedStoreScope,
        activeStore,
        sellerInventoryMode,
        setSellerInventoryMode,
        effectiveInventoryMode,
        userStoreAccessList,
        activeViewerId,
        setActiveViewerId,
        canViewAllStores,
        upsertStore,
        createSellerStoreAsync,
        updateSellerStoreAsync,
        deleteSellerStoreAsync,
        dbStoreIds,
        storesLoading: sellerStoresQuery.isLoading,
        startShopeeOAuth,
        disconnectChannelAccountAsync,
        refreshStores,
        toggleStoreStatus,
        connectMarketplaceToStore,
        disconnectMarketplaceFromStore,
        updateUserStoreAccess,
        resolveStoreForAccountName,
        matchesActiveStoreScope,
      }}
    >
      {children}
    </SellerStoreContext.Provider>
  );
}

export function useSellerStores() {
  const ctx = useContext(SellerStoreContext);
  if (!ctx) throw new Error("useSellerStores must be used inside SellerStoreProvider");
  return ctx;
}

/** Like useSellerStores, but returns null outside SellerStoreProvider (e.g. the PROViO Backoffice). */
export function useOptionalSellerStores() {
  return useContext(SellerStoreContext);
}
