"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  CheckCircle2,
  Eye,
  EyeOff,
  ExternalLink,
  KeyRound,
  Lock,
  Pencil,
  Plug,
  RefreshCw,
  Settings2,
  ShieldCheck,
  Store,
  Unlink,
} from "lucide-react";
import { useSearchParams } from "next/navigation";
import { Suspense, useMemo, useState, useSyncExternalStore } from "react";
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
import { useCan, useSession } from "@/lib/auth/session";
import {
  useSellerStores,
  type ApiChannelAccount,
} from "@/lib/enterprise/seller-store-context";
import { nextStoreCode } from "@/lib/enterprise/store-code";
import { ConnectMethodChooser } from "@/features/integrations/connect-method-chooser";
import { ShopeeConnectGuide } from "@/features/integrations/shopee-connect-guide";
import { ShopifyConnectGuide } from "@/features/integrations/shopify-connect-guide";
import { TiktokConnectGuide } from "@/features/integrations/tiktok-connect-guide";
import { ShopeePartnerConfigForm } from "@/features/integrations/shopee-partner-config-form";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

type ShopeeAppConfigStatus = {
  configured: boolean;
  config_source: string;
  partner_id: number;
  partner_key_configured: boolean;
  staging_partner_id: number;
  staging_key_configured: boolean;
  staging_key_version: number;
  production_partner_id: number;
  production_key_configured: boolean;
  production_key_version: number;
  environment: string;
  active_base_url: string;
  production_base_url: string;
  staging_base_url: string;
  oauth_callback_url: string;
  application_status: string;
  granted_permissions: string[];
  updated_at?: string;
};

type EnvironmentCheckResult = {
  environment: string;
  partner_id: number;
  base_url: string;
  configured: boolean;
  reachable: boolean;
  signature_valid: boolean;
  authed_shops_count: number;
  authed_shops: Array<{
    shop_id: number;
    region: string;
    auth_time: number;
    expire_time: number;
  }>;
  sample_auth_url?: string;
  request_id?: string;
  message: string;
};

type LoopaConfigStatus = {
  configured: boolean;
  config_source: string;
  provider_base_url: string;
  partner_id: string;
  partner_key_configured: boolean;
  key_version: number;
  updated_at?: string;
};

type LoopaStoreChoice = {
  id: string;
  name: string;
  domain_slug: string;
  location?: string;
  badge?: string;
  status: string;
  registered_business: boolean;
  product_count: number;
  sku_count: number;
  total_available: number;
  already_connected: boolean;
  connected_store_code?: string;
};

type LoopaVerificationResult = {
  configured: boolean;
  reachable: boolean;
  signature_valid: boolean;
  provider_base_url: string;
  partner_id: string;
  contract_version?: string;
  granted_scopes: string[];
  upstreams: Array<{
    service: string;
    base_url: string;
    healthy: boolean;
    latency_ms: number;
    message?: string;
  }>;
  all_healthy: boolean;
  available_stores: LoopaStoreChoice[];
  message: string;
};

type TikTokConfigStatus = {
  configured: boolean;
  config_source: string;
  app_key: string;
  app_secret_configured: boolean;
  secret_version: number;
  service_id: string;
  api_base_url: string;
  oauth_callback_url: string;
  updated_at?: string;
};

type ShopifyConfigStatus = {
  configured: boolean;
  config_source: string;
  client_id: string;
  client_secret_configured: boolean;
  secret_version: number;
  scopes: string;
  api_version: string;
  oauth_callback_url: string;
  webhook_url: string;
  updated_at?: string;
};

/** Store picker value that creates a new Seller Store before Shopee OAuth. */
const NEW_STORE = "__new__";
const SHOW_LOOPA_INTEGRATION = false;

const OAUTH_ERROR_LABELS: Record<string, string> = {
  access_denied: "Otorisasi dibatalkan pada halaman Shopee Open Platform.",
  missing_shop_id: "Response otorisasi Shopee tidak menyertakan shop_id toko yang valid.",
  invalid_state: "Parameter state OAuth tidak valid atau telah kedaluwarsa. Silakan ulangi Connect Shopee.",
  shop_already_connected:
    "Akun toko Shopee ini sudah terhubung ke Store atau Seller lain (aturan 1 Channel Account = 1 Shopee Shop ID).",
  store_limit_reached: "Kuota koneksi marketplace pada Store ini telah penuh.",
  store_unavailable: "Store tujuan tidak ditemukan atau sedang nonaktif.",
  not_configured: "SHOPEE_PARTNER_ID dan SHOPEE_PARTNER_KEY belum diisi pada environment server.",
  token_exchange_failed: "Gagal menukarkan authorization code ke endpoint /api/v2/auth/token/get Shopee.",
};

function ShopeeCallbackBanner() {
  const searchParams = useSearchParams();
  const [dismissed, setDismissed] = useState(false);

  if (dismissed) return null;

  const connected = searchParams.get("shopee") === "connected";
  const shopId = searchParams.get("shop_id");
  const shopName = searchParams.get("shop_name");
  const errCode = searchParams.get("shopee_error");

  if (!connected && !errCode) return null;

  return (
    <div
      className={cn(
        "flex items-center justify-between rounded-xl border px-4 py-3 text-[13px] font-medium",
        connected
          ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
          : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
      )}
    >
      <div className="flex items-center gap-2">
        <CheckCircle2 className="h-4 w-4 shrink-0" />
        {connected ? (
          <span>
            Akun Shopee <strong>{shopName || `Shop #${shopId}`}</strong> (<code>shop_id:{shopId}</code>) berhasil
            diotorisasi melalui Shopee Open Platform v2 dan token dienkripsi AES-256-GCM!
          </span>
        ) : (
          <span>{OAUTH_ERROR_LABELS[errCode ?? ""] ?? `Otorisasi Shopee gagal (${errCode}).`}</span>
        )}
      </div>
      <button type="button" onClick={() => setDismissed(true)} className="ml-3 text-xs underline">
        Tutup
      </button>
    </div>
  );
}

const TIKTOK_ERROR_LABELS: Record<string, string> = {
  access_denied: "Otorisasi dibatalkan pada halaman TikTok Shop Partner Center.",
  missing_code: "Response otorisasi TikTok Shop tidak menyertakan authorization code.",
  invalid_state: "Parameter state OAuth TikTok Shop tidak valid atau kedaluwarsa. Silakan ulangi.",
  shop_already_connected: "Toko TikTok Shop ini sudah terhubung ke Store atau Seller lain.",
  store_limit_reached: "Kuota koneksi marketplace pada Store ini telah penuh.",
  store_unavailable: "Store tujuan tidak ditemukan atau sedang nonaktif.",
  not_configured: "App Key dan App Secret TikTok Shop belum dikonfigurasi.",
  token_exchange_failed: "Gagal menukarkan authorization code ke TikTok Shop API.",
};

function TikTokCallbackBanner() {
  const searchParams = useSearchParams();
  const [dismissed, setDismissed] = useState(false);

  if (dismissed) return null;

  const connectedShop = searchParams.get("tiktok_connected");
  const errCode = searchParams.get("tiktok_error");
  if (!connectedShop && !errCode) return null;

  return (
    <div
      className={cn(
        "flex items-center justify-between rounded-xl border px-4 py-3 text-[13px] font-medium",
        connectedShop
          ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
          : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
      )}
    >
      <div className="flex items-center gap-2">
        <CheckCircle2 className="h-4 w-4 shrink-0" />
        {connectedShop ? (
          <span>
            Akun TikTok Shop <strong>{connectedShop}</strong> berhasil diotorisasi dan token dienkripsi AES-256-GCM!
          </span>
        ) : (
          <span>{TIKTOK_ERROR_LABELS[errCode ?? ""] ?? `Otorisasi TikTok Shop gagal (${errCode}).`}</span>
        )}
      </div>
      <button type="button" onClick={() => setDismissed(true)} className="ml-3 text-xs underline">
        Tutup
      </button>
    </div>
  );
}

const SHOPIFY_ERROR_LABELS: Record<string, string> = {
  access_denied: "Otorisasi dibatalkan pada halaman admin Shopify.",
  missing_code: "Response otorisasi Shopify tidak menyertakan authorization code.",
  invalid_state: "Parameter state atau HMAC OAuth Shopify tidak valid atau kedaluwarsa. Silakan ulangi.",
  shop_already_connected: "Toko Shopify ini sudah terhubung ke Store atau Seller lain.",
  store_limit_reached: "Kuota koneksi marketplace pada Store ini telah penuh.",
  store_unavailable: "Store tujuan tidak ditemukan atau sedang nonaktif.",
  not_configured: "Client ID dan Client Secret Shopify Partner App belum dikonfigurasi.",
  token_exchange_failed: "Gagal menukarkan authorization code ke Shopify Admin API.",
};

function ShopifyCallbackBanner() {
  const searchParams = useSearchParams();
  const [dismissed, setDismissed] = useState(false);

  if (dismissed) return null;

  const connectedShop = searchParams.get("shopify_connected");
  const errCode = searchParams.get("shopify_error");
  if (!connectedShop && !errCode) return null;

  return (
    <div
      className={cn(
        "flex items-center justify-between rounded-xl border px-4 py-3 text-[13px] font-medium",
        connectedShop
          ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
          : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
      )}
    >
      <div className="flex items-center gap-2">
        <CheckCircle2 className="h-4 w-4 shrink-0" />
        {connectedShop ? (
          <span>
            Toko Shopify <strong>{connectedShop}</strong> berhasil dihubungkan dan Admin API token disimpan terenkripsi AES-256-GCM!
          </span>
        ) : (
          <span>{SHOPIFY_ERROR_LABELS[errCode ?? ""] ?? `Otorisasi Shopify gagal (${errCode}).`}</span>
        )}
      </div>
      <button type="button" onClick={() => setDismissed(true)} className="ml-3 text-xs underline">
        Tutup
      </button>
    </div>
  );
}

/** Temporary public tunnels (Cloudflare quick tunnel, ngrok, localtunnel) are never used as OAuth callbacks. */
const TUNNEL_HOST_RE = /(^|\.)(trycloudflare\.com|ngrok\.io|ngrok\.app|ngrok-free\.app|ngrok-free\.dev|loca\.lt)$/i;

/** The saved callback URL when it points at PROViO itself; otherwise PROViO's own callback on this origin. */
function ownCallbackUrl(
  saved: string | null | undefined,
  channel: "shopee" | "tiktok" | "shopify",
  origin: string = typeof window !== "undefined" ? window.location.origin : "",
): string {
  const own = `${origin}/api/v1/integrations/${channel}/callback`;
  const v = (saved ?? "").trim();
  if (!v) return own;
  try {
    return TUNNEL_HOST_RE.test(new URL(v).hostname) ? own : v;
  } catch {
    return own;
  }
}

const noopSubscribe = () => () => {};

/** Browser origin after hydration; "" during SSR and hydration so server and client HTML match. */
function useBrowserOrigin(): string {
  return useSyncExternalStore(
    noopSubscribe,
    () => window.location.origin,
    () => "",
  );
}

export function IntegrationsView() {
  const browserOrigin = useBrowserOrigin();
  const { tr, t } = useLocale();
  const me = useSession();
  const queryClient = useQueryClient();
  const canRead = useCan("integrations:read");
  const canWrite = useCan("integrations:write");
  const {
    stores: allStores,
    visibleStores,
    activeStore,
    createSellerStoreAsync,
    startShopeeOAuth,
    disconnectChannelAccountAsync,
    refreshStores,
  } = useSellerStores();

  const [connectOpen, setConnectOpen] = useState(false);
  const [selectedStoreId, setSelectedStoreId] = useState<string>("");
  const [selectedChannel, setSelectedChannel] = useState("SHOPEE");
  const [inlineStoreCode, setInlineStoreCode] = useState(() =>
    nextStoreCode(me.merchant_id, allStores.map((s) => s.storeCode)),
  );
  // The store list loads after mount: if the suggested code is already taken, move to the next free one.
  if (allStores.some((s) => s.storeCode.toUpperCase() === inlineStoreCode.trim().toUpperCase())) {
    setInlineStoreCode(nextStoreCode(me.merchant_id, allStores.map((s) => s.storeCode)));
  }
  const [inlineStoreName, setInlineStoreName] = useState("");
  const [connectRedirectUrl, setConnectRedirectUrl] = useState("");
  const [pastedCallbackUrl, setPastedCallbackUrl] = useState("");
  const [manualCode, setManualCode] = useState("");
  const [manualShopId, setManualShopId] = useState("");
  const [exchanging, setExchanging] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [busyAccountId, setBusyAccountId] = useState<string | null>(null);
  const [vaultTarget, setVaultTarget] = useState<ApiChannelAccount | null>(null);
  const [disconnectTarget, setDisconnectTarget] = useState<ApiChannelAccount | null>(null);
  const [renameTarget, setRenameTarget] = useState<ApiChannelAccount | null>(null);
  const [renameValue, setRenameValue] = useState("");
  const [moveStoreId, setMoveStoreId] = useState("");
  const [renaming, setRenaming] = useState(false);
  const [configDrawerOpen, setConfigDrawerOpen] = useState(false);
  // Set when the Partner ID & Key form was opened from "Connect Shopee Account": after saving, continue to connect.
  const [connectAfterConfig, setConnectAfterConfig] = useState(false);
  const [shopeeChooserOpen, setShopeeChooserOpen] = useState(false);
  const [tiktokChooserOpen, setTiktokChooserOpen] = useState(false);
  const [shopifyChooserOpen, setShopifyChooserOpen] = useState(false);
  // After saving TikTok / Shopify app keys from the "connect" option, continue to the connect form.
  const [connectAfterTiktokCfg, setConnectAfterTiktokCfg] = useState(false);
  const [connectAfterShopifyCfg, setConnectAfterShopifyCfg] = useState(false);
  const [cfgEnv, setCfgEnv] = useState<"PRODUCTION" | "STAGING">("PRODUCTION");
  const [livePartnerIdInput, setLivePartnerIdInput] = useState("");
  const [livePartnerKeyInput, setLivePartnerKeyInput] = useState("");
  const [testPartnerIdInput, setTestPartnerIdInput] = useState("");
  const [testPartnerKeyInput, setTestPartnerKeyInput] = useState("");
  const [callbackUrlInput, setCallbackUrlInput] = useState("");
  const [savingConfig, setSavingConfig] = useState(false);
  const [verifying, setVerifying] = useState(false);
  const [verifyResults, setVerifyResults] = useState<EnvironmentCheckResult[] | null>(null);
  const [switchingEnv, setSwitchingEnv] = useState(false);

  // Loopa (PROVIO-providers -> catalog-service) states
  const [loopaConfigDrawerOpen, setLoopaConfigDrawerOpen] = useState(false);
  const [loopaConnectOpen, setLoopaConnectOpen] = useState(false);
  const [loopaPartnerIdInput, setLoopaPartnerIdInput] = useState("LP-PROVIO-001");
  const [loopaPartnerKeyInput, setLoopaPartnerKeyInput] = useState("");
  const [savingLoopaCfg, setSavingLoopaCfg] = useState(false);
  const [verifyingLoopa, setVerifyingLoopa] = useState(false);
  const [loopaVerifyResult, setLoopaVerifyResult] = useState<LoopaVerificationResult | null>(null);
  const [selectedLoopaStoreId, setSelectedLoopaStoreId] = useState("");
  const [connectingLoopa, setConnectingLoopa] = useState(false);

  // TikTok Shop Partner Center states
  const [tiktokConfigDrawerOpen, setTiktokConfigDrawerOpen] = useState(false);
  const [tiktokConnectOpen, setTiktokConnectOpen] = useState(false);
  const [tiktokAppKeyInput, setTiktokAppKeyInput] = useState("");
  const [tiktokAppSecretInput, setTiktokAppSecretInput] = useState("");
  const [tiktokServiceIdInput, setTiktokServiceIdInput] = useState("");
  const [tiktokBaseUrlInput, setTiktokBaseUrlInput] = useState("https://open-api.tiktokglobalshop.com");
  const [tiktokCallbackUrlInput, setTiktokCallbackUrlInput] = useState("");
  const [savingTiktokCfg, setSavingTiktokCfg] = useState(false);
  const [tiktokConnectStoreId, setTiktokConnectStoreId] = useState("");
  const [tiktokRedirectUrl, setTiktokRedirectUrl] = useState("");
  const [tiktokManualCode, setTiktokManualCode] = useState("");
  const [startingTiktokOAuth, setStartingTiktokOAuth] = useState(false);
  const [exchangingTiktok, setExchangingTiktok] = useState(false);

  // Shopify Admin API (Custom App Token + Partner App OAuth 2.0) states
  const [shopifyConfigDrawerOpen, setShopifyConfigDrawerOpen] = useState(false);
  const [shopifyConnectOpen, setShopifyConnectOpen] = useState(false);
  const [shopifyConnectMode, setShopifyConnectMode] = useState<"CUSTOM_APP" | "OAUTH">("CUSTOM_APP");
  const [shopifyConnectStoreId, setShopifyConnectStoreId] = useState("");
  const [shopifyShopDomain, setShopifyShopDomain] = useState("");
  const [shopifyAccessToken, setShopifyAccessToken] = useState("");
  const [showShopifyToken, setShowShopifyToken] = useState(false);
  const [shopifyClientIdInput, setShopifyClientIdInput] = useState("");
  const [shopifyClientSecretInput, setShopifyClientSecretInput] = useState("");
  const [shopifyScopesInput, setShopifyScopesInput] = useState(
    "read_products,write_products,read_inventory,write_inventory,read_orders,read_locations",
  );
  const [shopifyApiVersionInput, setShopifyApiVersionInput] = useState("2024-10");
  const [shopifyCallbackUrlInput, setShopifyCallbackUrlInput] = useState("");
  const [shopifyRedirectUrl, setShopifyRedirectUrl] = useState("");
  const [shopifyManualCode, setShopifyManualCode] = useState("");
  const [savingShopifyCfg, setSavingShopifyCfg] = useState(false);
  const [connectingShopify, setConnectingShopify] = useState(false);
  const [startingShopifyOAuth, setStartingShopifyOAuth] = useState(false);
  const [exchangingShopify, setExchangingShopify] = useState(false);

  const [activeIntegrationTab, setActiveIntegrationTab] = useState<"SHOPEE" | "LOOPA" | "TIKTOK" | "SHOPIFY">("SHOPEE");
  const [accountViewMode, setAccountViewMode] = useState<"GROUPED" | "TABLE">("GROUPED");
  const [accountSearch, setAccountSearch] = useState("");

  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  const shopeeConfigQuery = useQuery({
    queryKey: ["shopee-config"],
    queryFn: () => api<ShopeeAppConfigStatus>("/integrations/shopee/config"),
    enabled: canRead,
  });

  const loopaConfigQuery = useQuery({
    queryKey: ["loopa-config"],
    queryFn: () => api<LoopaConfigStatus>("/integrations/loopa/config"),
    enabled: SHOW_LOOPA_INTEGRATION && canRead,
  });

  const tiktokConfigQuery = useQuery({
    queryKey: ["tiktok-config"],
    queryFn: () => api<TikTokConfigStatus>("/integrations/tiktok/config"),
    enabled: canRead,
  });

  const shopifyConfigQuery = useQuery({
    queryKey: ["shopify-config"],
    queryFn: () => api<ShopifyConfigStatus>("/integrations/shopify/config"),
    enabled: canRead,
  });

  const loopaStoresQuery = useQuery({
    queryKey: ["loopa-available-stores", loopaConnectOpen, me.email],
    queryFn: () =>
      api<{ items: LoopaStoreChoice[] }>("/integrations/loopa/stores", {
        query: { owner_email: me.email || "" },
      }),
    enabled:
      SHOW_LOOPA_INTEGRATION &&
      canRead &&
      loopaConnectOpen &&
      Boolean(loopaConfigQuery.data?.configured),
  });

  const accountsQuery = useQuery({
    queryKey: ["channel-accounts", activeStore?.id ?? "ALL"],
    queryFn: () =>
      api<{ items: ApiChannelAccount[] }>("/integrations/channel-accounts", {
        query: { store_id: activeStore?.id ?? "" },
      }),
    enabled: canRead,
  });

  const accounts = useMemo(
    () =>
      (accountsQuery.data?.items ?? []).filter(
        (a) => SHOW_LOOPA_INTEGRATION || a.channel_code !== "LOOPA",
      ),
    [accountsQuery.data],
  );
  const shopeeConfig = shopeeConfigQuery.data;
  const loopaConfig = loopaConfigQuery.data;
  const loopaStores = useMemo(() => loopaStoresQuery.data?.items ?? [], [loopaStoresQuery.data]);

  // "__new__" in the store picker creates a new Seller Store before OAuth.
  const creatingStore = selectedStoreId === NEW_STORE || visibleStores.length === 0;
  const effectiveStoreId = creatingStore ? "" : selectedStoreId || activeStore?.id || visibleStores[0]?.id || "";

  async function handleConnectShopeeSubmit(e: React.FormEvent) {
    e.preventDefault();
    setSubmitting(true);
    try {
      let targetStoreId = effectiveStoreId;

      if (!targetStoreId) {
        if (!inlineStoreCode.trim() || !inlineStoreName.trim()) {
          setToast({
            tone: "err",
            msg: "Buat atau pilih Store terlebih dahulu sebelum menghubungkan akun Shopee.",
          });
          return;
        }
        const created = await createSellerStoreAsync({
          storeCode: inlineStoreCode,
          storeName: inlineStoreName,
          brandFocus: "General",
          primaryWarehouse: "",
          inventoryMode: "CENTRALIZED",
          maxMarketplaceConnections: 15,
        });
        if (!created.ok || !created.store) {
          setToast({ tone: "err", msg: created.error ?? "Gagal membuat Store." });
          return;
        }
        targetStoreId = created.store.id;
      }

      const redirectOverride = ownCallbackUrl(connectRedirectUrl.trim() || shopeeConfig?.oauth_callback_url, "shopee");

      const res = await startShopeeOAuth(targetStoreId, "/integrations", redirectOverride);
      if (!res.ok) {
        setToast({ tone: "err", msg: res.error ?? "Gagal memulai otorisasi Shopee OAuth." });
        return;
      }
      await queryClient.invalidateQueries({ queryKey: ["shopee-config"] });
      if (res.openedInNewTab) {
        setToast({
          tone: "ok",
          msg: "Halaman otorisasi Shopee dibuka di tab baru. Setelah klik Confirm Authorization di Shopee, salin URL hasil redirect (?code=...&shop_id=...) lalu tempelkan pada bagian Langkah 2 di bawah.",
        });
      }
    } finally {
      setSubmitting(false);
    }
  }

  function handlePasteCallbackChange(val: string) {
    setPastedCallbackUrl(val);
    const trimmed = val.trim();
    if (!trimmed) return;
    try {
      const parsed = trimmed.startsWith("http")
        ? new URL(trimmed)
        : new URL(trimmed.startsWith("?") ? `http://localhost/${trimmed}` : `http://localhost/?${trimmed}`);
      const c = parsed.searchParams.get("code");
      const sid = parsed.searchParams.get("shop_id");
      if (c) setManualCode(c);
      if (sid) setManualShopId(sid);
    } catch {
      // Allow user to edit manualCode / manualShopId directly if not a URL
    }
  }

  async function handleManualExchange(e: React.FormEvent) {
    e.preventDefault();
    setExchanging(true);
    try {
      let targetStoreId = effectiveStoreId;
      if (!targetStoreId) {
        if (!inlineStoreCode.trim() || !inlineStoreName.trim()) {
          setToast({ tone: "err", msg: "Buat atau pilih Store terlebih dahulu." });
          return;
        }
        const created = await createSellerStoreAsync({
          storeCode: inlineStoreCode,
          storeName: inlineStoreName,
          brandFocus: "General",
          primaryWarehouse: "",
          inventoryMode: "CENTRALIZED",
          maxMarketplaceConnections: 15,
        });
        if (!created.ok || !created.store) {
          setToast({ tone: "err", msg: created.error ?? "Gagal membuat Store." });
          return;
        }
        targetStoreId = created.store.id;
      }

      const shopNum = Number(manualShopId.trim());
      if (!manualCode.trim() || !Number.isInteger(shopNum) || shopNum <= 0) {
        setToast({ tone: "err", msg: "Authorization code dan shop_id positif wajib diisi." });
        return;
      }

      const acc = await api<ApiChannelAccount>("/integrations/shopee/exchange", {
        method: "POST",
        body: {
          seller_store_id: targetStoreId,
          code: manualCode.trim(),
          shop_id: shopNum,
        },
      });
      await refreshStores();
      await queryClient.invalidateQueries({ queryKey: ["channel-accounts"] });
      setConnectOpen(false);
      setPastedCallbackUrl("");
      setManualCode("");
      setManualShopId("");
      setToast({
        tone: "ok",
        msg: `Toko Shopee "${acc.shop_name}" (shop_id:${acc.external_shop_id}) berhasil dihubungkan & token dienkripsi AES-256-GCM ke PostgreSQL!`,
      });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setExchanging(false);
    }
  }

  async function handleRefreshToken(acc: ApiChannelAccount) {
    setBusyAccountId(acc.id);
    try {
      const isTikTok = acc.channel_code === "TIKTOK_SHOP" || acc.channel_code === "TIKTOK";
      const endpoint = isTikTok
        ? `/integrations/tiktok/accounts/${encodeURIComponent(acc.id)}/refresh`
        : `/integrations/shopee/accounts/${encodeURIComponent(acc.id)}/refresh`;
      await api<ApiChannelAccount>(endpoint, { method: "POST" });
      await refreshStores();
      await queryClient.invalidateQueries({ queryKey: ["channel-accounts"] });
      setToast({
        tone: "ok",
        msg: `Access token & refresh token untuk ${acc.shop_name} berhasil diperbarui via /api/v2/auth/access_token/get dan disimpan terenkripsi.`,
      });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setBusyAccountId(null);
    }
  }

  async function handleSyncAccountData(acc: ApiChannelAccount) {
    setBusyAccountId(acc.id);
    try {
      const isTikTok = acc.channel_code === "TIKTOK_SHOP" || acc.channel_code === "TIKTOK";
      const endpoint =
        acc.channel_code === "LOOPA"
          ? `/integrations/loopa/accounts/${encodeURIComponent(acc.id)}/sync`
          : acc.channel_code === "SHOPIFY"
            ? `/integrations/shopify/accounts/${encodeURIComponent(acc.id)}/sync`
            : isTikTok
              ? `/integrations/tiktok/accounts/${encodeURIComponent(acc.id)}/sync`
              : `/integrations/shopee/accounts/${encodeURIComponent(acc.id)}/sync`;
      const res = await api<{
        shop_name: string;
        products_synced: number;
        variants_synced: number;
        orders_synced: number;
        escrows_confirmed: number;
        warnings: string[];
      }>(endpoint, {
        method: "POST",
        body: { days_back: 90 },
      });
      await Promise.all([
        refreshStores(),
        queryClient.invalidateQueries({ queryKey: ["products"] }),
        queryClient.invalidateQueries({ queryKey: ["inventory-balances"] }),
        queryClient.invalidateQueries({ queryKey: ["channel-mappings"] }),
        queryClient.invalidateQueries({ queryKey: ["unified-orders"] }),
        queryClient.invalidateQueries({ queryKey: ["sales-orders"] }),
        queryClient.invalidateQueries({ queryKey: ["dashboard"] }),
        queryClient.invalidateQueries({ queryKey: ["sync-hub-dashboard"] }),
      ]);
      const warnSuffix = res.warnings?.length ? ` (Catatan: ${res.warnings.join("; ")})` : "";
      setToast({
        tone: "ok",
        msg: `Sinkronisasi ${res.shop_name} (${acc.channel_code}) selesai: ${res.products_synced} produk (${res.variants_synced} SKU), ${res.orders_synced} pesanan.${warnSuffix}`,
      });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setBusyAccountId(null);
    }
  }

  function openLoopaConfigDrawer() {
    setLoopaPartnerIdInput(loopaConfig?.partner_id || "LP-PROVIO-001");
    setLoopaPartnerKeyInput("");
    setLoopaConfigDrawerOpen(true);
  }

  async function handleSaveLoopaConfig(e: React.FormEvent) {
    e.preventDefault();
    setSavingLoopaCfg(true);
    try {
      const saved = await api<LoopaConfigStatus>("/integrations/loopa/config", {
        method: "PUT",
        body: {
          partner_id: loopaPartnerIdInput.trim(),
          partner_key: loopaPartnerKeyInput.trim(),
        },
      });
      await queryClient.invalidateQueries({ queryKey: ["loopa-config"] });
      setLoopaPartnerKeyInput("");
      setLoopaConfigDrawerOpen(false);
      setToast({
        tone: "ok",
        msg: `Konfigurasi Partner Loopa (${saved.partner_id} -> ${saved.provider_base_url}) berhasil dienkripsi AES-256-GCM ke PostgreSQL (v${saved.key_version}).`,
      });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setSavingLoopaCfg(false);
    }
  }

  async function handleVerifyLoopa() {
    setVerifyingLoopa(true);
    try {
      const res = await api<LoopaVerificationResult>("/integrations/loopa/verify", {
        method: "POST",
      });
      setLoopaVerifyResult(res);
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setVerifyingLoopa(false);
    }
  }

  async function handleConnectLoopaSubmit(e: React.FormEvent) {
    e.preventDefault();
    setConnectingLoopa(true);
    try {
      let targetStoreId = effectiveStoreId;
      if (!targetStoreId) {
        if (!inlineStoreCode.trim() || !inlineStoreName.trim()) {
          setToast({ tone: "err", msg: "Buat atau pilih Seller Store terlebih dahulu." });
          return;
        }
        const created = await createSellerStoreAsync({
          storeCode: inlineStoreCode,
          storeName: inlineStoreName,
          brandFocus: "General",
          primaryWarehouse: "",
          inventoryMode: "CENTRALIZED",
          maxMarketplaceConnections: 15,
        });
        if (!created.ok || !created.store) {
          setToast({ tone: "err", msg: created.error ?? "Gagal membuat Store." });
          return;
        }
        targetStoreId = created.store.id;
      }

      const chosenLoopaId =
        selectedLoopaStoreId || loopaStores.find((s) => !s.already_connected)?.id || "";
      if (!chosenLoopaId) {
        setToast({ tone: "err", msg: "Pilih toko Loopa yang akan dihubungkan." });
        return;
      }

      const res = await api<{
        account: ApiChannelAccount;
        sync: { products_synced: number; variants_synced: number; orders_synced: number };
      }>("/integrations/loopa/connect", {
        method: "POST",
        body: {
          seller_store_id: targetStoreId,
          loopa_store_id: chosenLoopaId,
          owner_email: me.email || "",
        },
      });
      await Promise.all([
        refreshStores(),
        queryClient.invalidateQueries({ queryKey: ["channel-accounts"] }),
        queryClient.invalidateQueries({ queryKey: ["loopa-available-stores"] }),
        queryClient.invalidateQueries({ queryKey: ["products"] }),
        queryClient.invalidateQueries({ queryKey: ["inventory-balances"] }),
        queryClient.invalidateQueries({ queryKey: ["channel-mappings"] }),
        queryClient.invalidateQueries({ queryKey: ["sync-hub-dashboard"] }),
      ]);
      setLoopaConnectOpen(false);
      setToast({
        tone: "ok",
        msg: `Toko Loopa "${res.account.shop_name}" (${res.account.account_identifier}) berhasil terhubung! Tersinkron ${res.sync.products_synced} produk (${res.sync.variants_synced} SKU) & ${res.sync.orders_synced} pesanan.`,
      });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setConnectingLoopa(false);
    }
  }

  function openRename(acc: ApiChannelAccount) {
    setRenameTarget(acc);
    setRenameValue(acc.shop_name);
    setMoveStoreId(acc.seller_store_id);
  }

  async function handleRename(e: React.FormEvent) {
    e.preventDefault();
    if (!renameTarget) return;
    const name = renameValue.replace(/\s+/g, " ").trim();
    if (!name) {
      setToast({ tone: "err", msg: "Nama channel account wajib diisi." });
      return;
    }
    const nameChanged = name !== renameTarget.shop_name;
    const storeChanged = !!moveStoreId && moveStoreId !== renameTarget.seller_store_id;
    if (!nameChanged && !storeChanged) {
      setRenameTarget(null);
      return;
    }
    const targetStore = visibleStores.find((st) => st.id === moveStoreId);
    setRenaming(true);
    try {
      const res = await api<{ shop_name?: string; seller_store_id?: string }>(
        `/integrations/channel-accounts/${renameTarget.id}`,
        {
          method: "PUT",
          body: {
            ...(nameChanged ? { shop_name: name } : {}),
            ...(storeChanged ? { seller_store_id: moveStoreId } : {}),
          },
        },
      );
      const updated: ApiChannelAccount = {
        ...renameTarget,
        ...(res.shop_name ? { shop_name: res.shop_name, custom_name: true } : {}),
        ...(storeChanged && targetStore
          ? {
            seller_store_id: targetStore.id,
            seller_store_code: targetStore.storeCode,
            seller_store_name: targetStore.storeName,
          }
          : {}),
      };
      setVaultTarget((v) => (v && v.id === updated.id ? updated : v));
      setRenameTarget(null);
      await refreshStores();
      const parts: string[] = [];
      if (nameChanged) parts.push(`nama diubah menjadi "${updated.shop_name}"`);
      if (storeChanged && targetStore) parts.push(`dipindah ke Store ${targetStore.storeCode} — ${targetStore.storeName}`);
      setToast({ tone: "ok", msg: `Channel account ${parts.join(" dan ")}.` });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setRenaming(false);
    }
  }

  function handleReconnectPrompt(acc: ApiChannelAccount) {
    const ch = acc.channel_code.toUpperCase();
    if (ch === "LOOPA") {
      if (acc.seller_store_id) setSelectedStoreId(acc.seller_store_id);
      setLoopaConnectOpen(true);
      return;
    }
    if (ch === "TIKTOK" || ch === "TIKTOK_SHOP") {
      setTiktokConnectStoreId(acc.seller_store_id || activeStore?.id || visibleStores[0]?.id || "");
      setTiktokRedirectUrl(
        ownCallbackUrl(tiktokConfigQuery.data?.oauth_callback_url, "tiktok"),
      );
      setTiktokManualCode("");
      setTiktokConnectOpen(true);
      return;
    }
    if (ch === "SHOPIFY") {
      setShopifyConnectStoreId(acc.seller_store_id || activeStore?.id || visibleStores[0]?.id || NEW_STORE);
      const dom = acc.account_identifier.replace(/^shopify:/, "") || acc.external_shop_id || "";
      setShopifyShopDomain(dom);
      setShopifyAccessToken("");
      setShopifyRedirectUrl(
        ownCallbackUrl(shopifyConfigQuery.data?.oauth_callback_url, "shopify"),
      );
      setShopifyConnectOpen(true);
      return;
    }
    setSelectedChannel("SHOPEE");
    setSelectedStoreId(acc.seller_store_id || "");
    setConnectRedirectUrl(ownCallbackUrl(shopeeConfig?.oauth_callback_url, "shopee"));
    setConnectOpen(true);
  }

  async function handleDisconnect(acc: ApiChannelAccount) {
    setBusyAccountId(acc.id);
    try {
      const res = await disconnectChannelAccountAsync(acc.id);
      if (!res.ok) {
        setToast({ tone: "err", msg: res.error ?? "Gagal memutus koneksi akun." });
        return;
      }
      setDisconnectTarget(null);
      setVaultTarget(null);
      setToast({
        tone: "ok",
        msg: `Akun ${acc.shop_name} (${acc.account_identifier}) berhasil di-disconnect dari Store ${acc.seller_store_code}.`,
      });
    } finally {
      setBusyAccountId(null);
    }
  }

  async function handleVerifyShopee() {
    setVerifying(true);
    try {
      const res = await api<{ items: EnvironmentCheckResult[] }>("/integrations/shopee/verify", {
        method: "POST",
      });
      setVerifyResults(res.items ?? []);
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setVerifying(false);
    }
  }

  async function handleSwitchEnv(targetEnv: "STAGING" | "PRODUCTION") {
    setSwitchingEnv(true);
    try {
      await api<ShopeeAppConfigStatus>("/integrations/shopee/environment", {
        method: "POST",
        body: { environment: targetEnv },
      });
      await queryClient.invalidateQueries({ queryKey: ["shopee-config"] });
      setToast({
        tone: "ok",
        msg: `Environment aktif Shopee dialihkan ke ${targetEnv}.`,
      });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setSwitchingEnv(false);
    }
  }

  function openPartnerConfigDrawer() {
    setCfgEnv(shopeeConfig?.environment === "STAGING" ? "STAGING" : "PRODUCTION");
    setLivePartnerIdInput(
      shopeeConfig?.production_partner_id ? String(shopeeConfig.production_partner_id) : "",
    );
    setLivePartnerKeyInput("");
    setTestPartnerIdInput(
      shopeeConfig?.staging_partner_id ? String(shopeeConfig.staging_partner_id) : "",
    );
    setTestPartnerKeyInput("");
    setCallbackUrlInput(ownCallbackUrl(shopeeConfig?.oauth_callback_url, "shopee"));
    setConfigDrawerOpen(true);
  }

  function openTiktokConfigDrawer() {
    const tc = tiktokConfigQuery.data;
    setTiktokAppKeyInput(tc?.app_key ?? "");
    setTiktokAppSecretInput("");
    setTiktokServiceIdInput(tc?.service_id ?? "");
    setTiktokBaseUrlInput(tc?.api_base_url || "https://open-api.tiktokglobalshop.com");
    setTiktokCallbackUrlInput(ownCallbackUrl(tc?.oauth_callback_url, "tiktok"));
    setTiktokConfigDrawerOpen(true);
  }

  function openTiktokConnectDrawer() {
    setTiktokConnectStoreId(activeStore?.id ?? visibleStores[0]?.id ?? "");
    setTiktokRedirectUrl(ownCallbackUrl(tiktokConfigQuery.data?.oauth_callback_url, "tiktok"));
    setTiktokManualCode("");
    setTiktokConnectOpen(true);
  }

  function openShopifyConfigDrawer() {
    const sc = shopifyConfigQuery.data;
    setShopifyClientIdInput(sc?.client_id ?? "");
    setShopifyClientSecretInput("");
    setShopifyScopesInput(
      sc?.scopes || "read_products,write_products,read_inventory,write_inventory,read_orders,read_locations",
    );
    setShopifyApiVersionInput(sc?.api_version || "2024-10");
    setShopifyCallbackUrlInput(ownCallbackUrl(sc?.oauth_callback_url, "shopify"));
    setShopifyConfigDrawerOpen(true);
  }

  function openShopifyConnectDrawer() {
    setShopifyConnectStoreId(activeStore?.id || visibleStores[0]?.id || NEW_STORE);
    setShopifyRedirectUrl(ownCallbackUrl(shopifyConfigQuery.data?.oauth_callback_url, "shopify"));
    setShopifyConnectOpen(true);
  }

  function openShopeeConnectDrawer() {
    setSelectedChannel("SHOPEE");
    setSelectedStoreId("");
    setConnectOpen(true);
  }

  /** One button for Shopee: asks for the Partner ID & Key first when they are not saved yet, then connects. */
  function startShopeeConnect() {
    if (shopeeConfig?.partner_key_configured) {
      openShopeeConnectDrawer();
      return;
    }
    setConnectAfterConfig(true);
    openPartnerConfigDrawer();
  }

  function editPartnerKeysThenConnect() {
    setConnectOpen(false);
    setConnectAfterConfig(true);
    openPartnerConfigDrawer();
  }

  async function handleSavePartnerConfig(e: React.FormEvent) {
    e.preventDefault();
    setSavingConfig(true);
    try {
      const liveId = livePartnerIdInput.trim() ? Number(livePartnerIdInput.trim()) : 0;
      const testId = testPartnerIdInput.trim() ? Number(testPartnerIdInput.trim()) : 0;
      if ((livePartnerIdInput.trim() && (!Number.isInteger(liveId) || liveId <= 0)) ||
        (testPartnerIdInput.trim() && (!Number.isInteger(testId) || testId <= 0))) {
        setToast({ tone: "err", msg: t("Partner ID harus berupa angka.", "The Partner ID must be a number.") });
        return;
      }

      await api<ShopeeAppConfigStatus>("/integrations/shopee/config", {
        method: "PUT",
        body: {
          active_environment: cfgEnv,
          production_partner_id: liveId,
          production_partner_key: livePartnerKeyInput.trim(),
          staging_partner_id: testId,
          staging_partner_key: testPartnerKeyInput.trim(),
          oauth_callback_url: callbackUrlInput.trim(),
        },
      });
      await queryClient.invalidateQueries({ queryKey: ["shopee-config"] });
      setLivePartnerKeyInput("");
      setTestPartnerKeyInput("");
      setConfigDrawerOpen(false);
      if (connectAfterConfig) {
        setConnectAfterConfig(false);
        openShopeeConnectDrawer();
      }
      setToast({
        tone: "ok",
        msg: t("Partner ID & Partner Key Shopee tersimpan dengan aman.", "Shopee Partner ID & Partner Key saved securely."),
      });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setSavingConfig(false);
    }
  }

  const columns: TableColumn<ApiChannelAccount>[] = [
    {
      key: "shop_name",
      header: tr("omnichannel.accountsSectionTitle"),
      sortValue: (r) => r.shop_name,
      csvValue: (r) => `${r.channel_name} - ${r.shop_name} (${r.account_identifier})`,
      render: (r) => (
        <div className="flex items-center gap-2.5">
          <ChannelBadge channel={r.channel_name || r.channel_code} className="h-7 w-7 rounded-lg" />
          <div>
            <div className="flex items-center gap-1.5">
              <p className="font-bold text-[#0F172A]">{r.shop_name}</p>
              {canWrite && (
                <button
                  type="button"
                  title="Edit nama channel account"
                  aria-label={`Edit nama ${r.shop_name}`}
                  onClick={(e) => {
                    e.stopPropagation();
                    openRename(r);
                  }}
                  className="inline-flex h-5 w-5 items-center justify-center rounded-md text-[#94A3B8] hover:bg-[#E6F2FF] hover:text-[#007AFF]"
                >
                  <Pencil className="h-3 w-3" />
                </button>
              )}
              {r.seller_store_code && (
                <span className="rounded-sm bg-[#E6F2FF] px-1.5 py-0.5 font-mono text-[10.5px] font-bold text-[#007AFF]">
                  {r.seller_store_code}
                </span>
              )}
            </div>
            <p className="text-[11.5px] text-[#64748B]">
              {r.channel_name} · <span className="font-mono">{r.account_identifier}</span>
              {r.seller_store_name ? ` · Store: ${r.seller_store_name}` : ""}
            </p>
          </div>
        </div>
      ),
    },
    {
      key: "connection_status",
      header: tr("omnichannel.colConnection"),
      sortValue: (r) => r.connection_status,
      csvValue: (r) => r.connection_status,
      render: (r) => <EnterpriseStatusBadge status={r.connection_status} />,
    },
    {
      key: "authorization_status",
      header: tr("omnichannel.colOauthStatus"),
      sortValue: (r) => r.authorization_status,
      csvValue: (r) => r.authorization_status,
      render: (r) => <EnterpriseStatusBadge status={r.authorization_status} />,
    },
    {
      key: "api_status",
      header: tr("omnichannel.colApiHealth"),
      sortValue: (r) => r.api_status,
      csvValue: (r) => r.api_status,
      render: (r) => <EnterpriseStatusBadge status={r.api_status} />,
    },
    {
      key: "token_expiry",
      header: tr("omnichannel.colTokenExpiry"),
      csvValue: (r) => r.access_expires_at ?? "-",
      render: (r) => (
        <div>
          <p className="text-[12px] font-medium text-[#0F172A]">
            {r.has_encrypted_token ? t("Enkripsi aktif", "Encryption active") : t("Belum ada token", "No token yet")}
          </p>
          <p className="text-[11px] text-[#64748B]">
            {r.access_expires_at
              ? `Access exp: ${new Date(r.access_expires_at).toLocaleString("id-ID")}`
              : r.channel_code === "SHOPIFY" && r.has_encrypted_token
                ? "Admin API Token (Non-Expiring)"
                : "Menunggu otorisasi"}
          </p>
        </div>
      ),
    },
    {
      key: "actions",
      header: tr("omnichannel.colActions"),
      align: "right",
      render: (r) => (
        <div className="inline-flex items-center gap-1.5" onClick={(e) => e.stopPropagation()}>
          {(r.channel_code === "SHOPEE" ||
            r.channel_code === "LOOPA" ||
            r.channel_code === "SHOPIFY" ||
            r.channel_code === "TIKTOK_SHOP" ||
            r.channel_code === "TIKTOK") &&
            r.connection_status === "CONNECTED" &&
            canWrite && (
              <>
                <button
                  type="button"
                  disabled={busyAccountId === r.id}
                  onClick={() => void handleSyncAccountData(r)}
                  className="inline-flex items-center gap-1 rounded-lg bg-[#E6F2FF] px-2.5 py-1 text-[11.5px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF] disabled:opacity-50"
                >
                  <RefreshCw className={cn("h-3 w-3", busyAccountId === r.id && "animate-spin")} />
                  <span>{tr("omnichannel.syncDataBtn")}</span>
                </button>
                {(r.channel_code === "SHOPEE" ||
                  r.channel_code === "TIKTOK_SHOP" ||
                  r.channel_code === "TIKTOK") && (
                    <button
                      type="button"
                      disabled={busyAccountId === r.id}
                      onClick={() => void handleRefreshToken(r)}
                      className="inline-flex items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-2.5 py-1 text-[11.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC] disabled:opacity-50"
                    >
                      <span>{tr("omnichannel.refreshTokenBtn")}</span>
                    </button>
                  )}
              </>
            )}
          <button
            type="button"
            onClick={() => setVaultTarget(r)}
            className="inline-flex items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-2.5 py-1 text-[11.5px] font-semibold text-[#1E293B] hover:bg-[#F8FAFC]"
          >
            <KeyRound className="h-3.5 w-3.5 text-[#007AFF]" />
            <span>{tr("omnichannel.detailBtn")}</span>
          </button>
          {canWrite && r.connection_status !== "DISCONNECTED" && (
            <button
              type="button"
              disabled={busyAccountId === r.id}
              onClick={() => setDisconnectTarget(r)}
              className="inline-flex items-center gap-1 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-2.5 py-1 text-[11.5px] font-semibold text-[#B91C1C] hover:bg-[#FEE2E2] disabled:opacity-50"
            >
              <Unlink className="h-3 w-3" />
              <span>{tr("omnichannel.disconnectBtn")}</span>
            </button>
          )}
          {canWrite && r.connection_status === "DISCONNECTED" && (
            <button
              type="button"
              onClick={() => handleReconnectPrompt(r)}
              className="inline-flex items-center gap-1 rounded-lg border border-[#BFDBFE] bg-[#EFF6FF] px-2.5 py-1 text-[11.5px] font-semibold text-[#007AFF] hover:bg-[#DBEAFE]"
            >
              <Plug className="h-3 w-3" />
              <span>{tr("omnichannel.reconnectBtn")}</span>
            </button>
          )}
        </div>
      ),
    },
  ];

  const connectedCount = accounts.filter((a) => a.connection_status === "CONNECTED").length;

  return (
    <div className="space-y-4 sm:space-y-5">
      <EnterprisePageHeader
        category={tr("omnichannel.intCategory")}
        title={tr("omnichannel.intTitle")}
        description={tr("omnichannel.intDesc")}
        actions={
          canWrite && SHOW_LOOPA_INTEGRATION ? (
            <button
              type="button"
              onClick={() => setLoopaConnectOpen(true)}
              className="inline-flex h-10 w-full items-center justify-center gap-1.5 rounded-xl bg-[#7C3AED] px-4 text-[13px] font-semibold text-white hover:bg-[#6D28D9] sm:h-9 sm:w-auto sm:text-[12.5px]"
            >
              <Plug className="h-4 w-4" />
              <span>{tr("omnichannel.connectLoopa")}</span>
            </button>
          ) : undefined
        }
      />

      <Suspense fallback={null}>
        <ShopeeCallbackBanner />
        <TikTokCallbackBanner />
        <ShopifyCallbackBanner />
      </Suspense>

      {toast && (
        <div
          className={cn(
            "flex items-start justify-between gap-3 rounded-xl border px-3.5 py-2.5 text-[13px] font-medium sm:items-center sm:px-4",
            toast.tone === "ok"
              ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
              : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
          )}
        >
          <span className="min-w-0 break-words">{toast.msg}</span>
          <button type="button" onClick={() => setToast(null)} className="shrink-0 text-xs underline">
            {tr("omnichannel.close")}
          </button>
        </div>
      )}

      <div className="grid grid-cols-2 gap-2.5 sm:gap-3.5">
        <EnterpriseKpiCard
          label={tr("omnichannel.kpiSellerStores")}
          value={formatNumber(visibleStores.length)}
          subtext={tr("omnichannel.kpiSellerStoresSub")}
          icon={<Store className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={tr("omnichannel.kpiConnectedAccounts")}
          value={formatNumber(connectedCount)}
          subtext={tr("omnichannel.kpiConnectedAccountsSub")}
          icon={<Plug className="h-4 w-4" />}
          tone="emerald"
        />
      </div>

      {/* Marketplace Integration Tabs */}
      <div
        role="tablist"
        aria-label="Channel Integrations"
        className="-mx-3.5 flex snap-x scroll-px-3.5 items-center gap-2 overflow-x-auto border-y border-[#E6ECF5] bg-white px-3.5 py-2 shadow-xs [scrollbar-width:none] sm:mx-0 sm:flex-wrap sm:overflow-visible sm:rounded-2xl sm:border sm:p-2 [&::-webkit-scrollbar]:hidden"
      >
        {[
          {
            id: "SHOPEE" as const,
            label: "Shopee Open Platform",
            short: "Shopee",
            channel: "Shopee",
            configured: Boolean(shopeeConfig?.configured),
            count: accounts.filter((a) => a.channel_code === "SHOPEE" && a.connection_status === "CONNECTED").length,
          },
          ...(SHOW_LOOPA_INTEGRATION
            ? [
                {
                  id: "LOOPA" as const,
                  label: "Loopa Marketplace",
                  short: "Loopa",
                  channel: "Loopa",
                  configured: Boolean(loopaConfig?.configured),
                  count: accounts.filter(
                    (a) => a.channel_code === "LOOPA" && a.connection_status === "CONNECTED",
                  ).length,
                },
              ]
            : []),
          {
            id: "TIKTOK" as const,
            label: "TikTok Shop & Tokopedia",
            short: "TikTok & Tokopedia",
            channel: "TikTok Shop Tokopedia",
            configured: Boolean(tiktokConfigQuery.data?.configured),
            count: accounts.filter(
              (a) =>
                (a.channel_code === "TIKTOK_SHOP" || a.channel_code === "TIKTOK") &&
                a.connection_status === "CONNECTED",
            ).length,
          },
          {
            id: "SHOPIFY" as const,
            label: "Shopify",
            short: "Shopify",
            channel: "Shopify",
            configured: Boolean(shopifyConfigQuery.data?.configured ?? true),
            count: accounts.filter((a) => a.channel_code === "SHOPIFY" && a.connection_status === "CONNECTED").length,
          },
        ].map((tab) => {
          const active = activeIntegrationTab === tab.id;
          return (
            <button
              key={tab.id}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => setActiveIntegrationTab(tab.id)}
              className={cn(
                "inline-flex shrink-0 snap-start items-center gap-2 rounded-xl px-3 py-2 text-[13px] font-semibold whitespace-nowrap transition cursor-pointer sm:gap-2.5 sm:px-3.5",
                active
                  ? "bg-[#007AFF] text-white shadow-xs"
                  : "text-[#475569] hover:bg-[#F1F5F9] hover:text-[#0F172A]",
              )}
            >
              <ChannelBadge channel={tab.channel} className="h-5 w-5 rounded-md" />
              <span className="sm:hidden">{tab.short}</span>
              <span className="hidden sm:inline">{tab.label}</span>
              <span
                className={cn(
                  "inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-bold",
                  active ? "bg-white/20 text-white" : "bg-[#F1F5F9] text-[#475569]",
                )}
              >
                <span
                  className={cn(
                    "h-1.5 w-1.5 rounded-full",
                    tab.configured ? "bg-[#22C55E]" : "bg-[#F59E0B]",
                  )}
                />
                {tab.count > 0 ? tr("omnichannel.tabStoresCount", { count: tab.count }) : tab.configured ? tr("omnichannel.tabReady") : tr("omnichannel.tabSetup")}
              </span>
            </button>
          );
        })}
      </div>

      {/* Shopee Open Platform v2 Application Configuration Card */}
      {activeIntegrationTab === "SHOPEE" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs sm:p-5">
          <div className="flex flex-col gap-3 border-b border-[#EEF2F7] pb-4 sm:flex-row sm:flex-wrap sm:items-start sm:justify-between sm:gap-4">
            <div className="flex items-center gap-3">
              <ChannelBadge channel="Shopee" className="h-10 w-10 rounded-xl" />
              <div>
                <div className="flex flex-wrap items-center gap-2">
                  <h2 className="text-[15px] font-bold text-[#0F172A]">
                    {t("Pengaturan aplikasi Shopee", "Shopee app settings")}
                  </h2>
                  <EnterpriseStatusBadge
                    status={shopeeConfig?.configured ? "CONNECTED" : "PENDING"}
                    label={
                      shopeeConfig?.configured
                        ? t("Siap digunakan", "Ready")
                        : t("Belum diatur", "Not set up")
                    }
                  />
                </div>
                <p className="mt-0.5 text-[12.5px] text-[#64748B]">
                  {tr("omnichannel.shopeeKeysNote")}
                </p>
              </div>
            </div>
            <div className="grid w-full grid-cols-1 gap-2 sm:flex sm:w-auto sm:flex-wrap sm:items-center">
              {canWrite && (
                <div className="grid grid-cols-2 rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] p-0.5 sm:inline-flex">
                  <button
                    type="button"
                    disabled={switchingEnv}
                    onClick={() => void handleSwitchEnv("STAGING")}
                    className={cn(
                      "truncate rounded-lg px-2.5 py-2 text-[11.5px] font-bold transition sm:py-1",
                      shopeeConfig?.environment !== "PRODUCTION"
                        ? "bg-[#007AFF] text-white"
                        : "text-[#475569] hover:text-[#0F172A]",
                    )}
                  >
                    STAGING ({shopeeConfig?.staging_partner_id || "—"})
                  </button>
                  <button
                    type="button"
                    disabled={switchingEnv}
                    onClick={() => void handleSwitchEnv("PRODUCTION")}
                    className={cn(
                      "truncate rounded-lg px-2.5 py-2 text-[11.5px] font-bold transition sm:py-1",
                      shopeeConfig?.environment === "PRODUCTION"
                        ? "bg-[#059669] text-white"
                        : "text-[#475569] hover:text-[#0F172A]",
                    )}
                  >
                    PRODUCTION ({shopeeConfig?.production_partner_id || "—"})
                  </button>
                </div>
              )}
              <button
                type="button"
                disabled={verifying}
                onClick={() => void handleVerifyShopee()}
                className="inline-flex h-10 items-center justify-center gap-1.5 rounded-xl sm:h-9 border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC] disabled:opacity-60"
              >
                <RefreshCw className={cn("h-3.5 w-3.5 text-[#007AFF]", verifying && "animate-spin")} />
                <span>{verifying ? tr("omnichannel.verifying") : tr("omnichannel.checkShopeeConn")}</span>
              </button>
              {canWrite && (
                <button
                  type="button"
                  onClick={() => setShopeeChooserOpen(true)}
                  className="inline-flex h-10 items-center justify-center gap-1.5 rounded-xl sm:h-9 bg-[#007AFF] px-3.5 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
                >
                  <ExternalLink className="h-3.5 w-3.5" />
                  <span>{t("Hubungkan Akun Shopee", "Connect Shopee Account")}</span>
                </button>
              )}
            </div>
          </div>

          <div className="mt-4">
            <ShopeeConnectGuide origin={browserOrigin} keysSaved={!!shopeeConfig?.partner_key_configured} />
          </div>

          {verifyResults && (
            <div className="mt-4 grid gap-3 sm:grid-cols-2">
              {verifyResults.map((vr) => (
                <div
                  key={vr.environment}
                  className={cn(
                    "rounded-xl border p-3.5 text-[12px]",
                    vr.signature_valid
                      ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#14532D]"
                      : "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]",
                  )}
                >
                  <div className="flex items-center justify-between">
                    <strong className="font-mono text-[12.5px]">
                      {vr.environment} · Partner ID {vr.partner_id}
                    </strong>
                    <EnterpriseStatusBadge
                      status={vr.signature_valid ? "HEALTHY" : "PENDING"}
                      label={vr.signature_valid ? "HMAC-SHA256 Verified" : "Check Needed"}
                    />
                  </div>
                  <p className="mt-1 font-medium">{vr.message}</p>
                  <p className="mt-0.5 truncate font-mono text-[11px] opacity-80">
                    {vr.base_url} {vr.request_id ? `· request_id=${vr.request_id}` : ""}
                  </p>
                  {vr.authed_shops && vr.authed_shops.length > 0 && (
                    <div className="mt-2 flex flex-wrap gap-1.5">
                      {vr.authed_shops.map((sh) => (
                        <span
                          key={sh.shop_id}
                          className="rounded-md border border-[#86EFAC] bg-white px-2 py-0.5 font-mono text-[11px] font-bold text-[#166534]"
                        >
                          shop_id:{sh.shop_id} ({sh.region}) · exp{" "}
                          {new Date(sh.expire_time * 1000).toLocaleDateString("id-ID")}
                        </span>
                      ))}
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}

          <div className="mt-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <div className="rounded-xl border border-[#EEF2F7] bg-[#FAFBFD] p-3">
              <p className="text-[11px] font-semibold text-[#64748B] uppercase">Live Partner ID & Key (Database)</p>
              <p className="mt-1 font-mono text-[13px] font-bold text-[#0F172A]">
                {shopeeConfig?.production_partner_id
                  ? `Live ID: ${shopeeConfig.production_partner_id}`
                  : "Live Partner ID belum diisi"}
              </p>
              <p className="mt-0.5 text-[11px] text-[#059669]">
                {shopeeConfig?.production_key_configured
                  ? `Live Key: Encrypted AES-256-GCM (v${shopeeConfig.production_key_version || 1})`
                  : "Live Key: Belum disimpan"}
              </p>
            </div>
            <div className="rounded-xl border border-[#EEF2F7] bg-[#FAFBFD] p-3">
              <p className="text-[11px] font-semibold text-[#64748B] uppercase">Test Partner ID & Active Env</p>
              <p className="mt-1 font-mono text-[13px] font-bold text-[#0F172A]">
                {shopeeConfig?.staging_partner_id
                  ? `Test ID: ${shopeeConfig.staging_partner_id}`
                  : "Test Partner ID opsional"}
              </p>
              <p className="mt-0.5 text-[11px] text-[#64748B]">
                Aktif: <strong>{shopeeConfig?.environment ?? "PRODUCTION"}</strong> · Source:{" "}
                <code>{shopeeConfig?.config_source ?? "DATABASE"}</code>
              </p>
            </div>
            <div className="rounded-xl border border-[#EEF2F7] bg-[#FAFBFD] p-3">
              <p className="text-[11px] font-semibold text-[#64748B] uppercase">Production / Staging Base URL</p>
              <p className="mt-1 truncate font-mono text-[11.5px] text-[#0F172A]" title={shopeeConfig?.production_base_url}>
                Prod: {shopeeConfig?.production_base_url ?? "https://partner.shopeemobile.com"}
              </p>
              <p className="mt-0.5 truncate font-mono text-[11.5px] text-[#64748B]" title={shopeeConfig?.staging_base_url}>
                Sandbox: {shopeeConfig?.staging_base_url ?? "https://openplatform.sandbox.test-stable.shopee.sg"}
              </p>
            </div>
            <div className="rounded-xl border border-[#EEF2F7] bg-[#FAFBFD] p-3">
              <p className="text-[11px] font-semibold text-[#64748B] uppercase">OAuth Callback URL</p>
              <p className="mt-1 break-all font-mono text-[11.5px] font-semibold text-[#007AFF]">
                {ownCallbackUrl(shopeeConfig?.oauth_callback_url, "shopee", browserOrigin)}
              </p>
            </div>
          </div>

          {shopeeConfig?.granted_permissions && shopeeConfig.granted_permissions.length > 0 && (
            <div className="mt-3 flex flex-wrap items-center gap-1.5">
              <span className="text-[11.5px] font-semibold text-[#64748B]">Granted Permissions:</span>
              {shopeeConfig.granted_permissions.map((perm) => (
                <span
                  key={perm}
                  className="rounded-md border border-[#CCE4FF] bg-[#E6F2FF] px-2 py-0.5 font-mono text-[11px] font-semibold text-[#007AFF]"
                >
                  {perm}
                </span>
              ))}
            </div>
          )}
        </div>
      )}

      {/* Loopa Omnichannel Integration Card (integrations/PROVIO-providers -> catalog-service) */}
      {SHOW_LOOPA_INTEGRATION && activeIntegrationTab === "LOOPA" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs sm:p-5">
          <div className="flex flex-col gap-3 border-b border-[#EEF2F7] pb-4 sm:flex-row sm:flex-wrap sm:items-start sm:justify-between sm:gap-4">
            <div className="flex items-center gap-3">
              <ChannelBadge channel="Loopa" className="h-10 w-10 rounded-xl" />
              <div>
                <div className="flex flex-wrap items-center gap-2">
                  <h2 className="text-[15px] font-bold text-[#0F172A]">
                    Loopa Marketplace — Omnichannel Partner Contract (<code>PROVIO-providers</code> ↔ <code>catalog-service</code>)
                  </h2>
                  <EnterpriseStatusBadge
                    status={loopaConfig?.configured ? "CONNECTED" : "PENDING"}
                    label={
                      loopaConfig?.config_source === "DATABASE"
                        ? "Stored in PostgreSQL (AES-256-GCM)"
                        : loopaConfig?.configured
                          ? "Env Ready"
                          : "Belum Dikonfigurasi"
                    }
                  />
                </div>
                <p className="mt-0.5 text-[12.5px] text-[#64748B]">
                  Terhubung ke gateway resmi Loopa <code>/Users/mac/Antigravity/loopa/integrations/PROVIO-providers</code> (<code>:8078</code>)
                  dengan tanda tangan <strong>HMAC-SHA256</strong> untuk sinkronisasi katalog, varian/SKU, dan buku besar stok <code>catalog-service</code> (<code>:8080</code>).
                </p>
              </div>
            </div>
            <div className="grid w-full grid-cols-1 gap-2 sm:flex sm:w-auto sm:flex-wrap sm:items-center">
              {canWrite && (
                <button
                  type="button"
                  onClick={openLoopaConfigDrawer}
                  className="inline-flex h-10 items-center justify-center gap-1.5 rounded-xl sm:h-9 border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
                >
                  <Settings2 className="h-3.5 w-3.5 text-[#007AFF]" />
                  <span>{tr("omnichannel.configureLoopa")}</span>
                </button>
              )}
              <button
                type="button"
                disabled={verifyingLoopa}
                onClick={() => void handleVerifyLoopa()}
                className="inline-flex h-10 items-center justify-center gap-1.5 rounded-xl sm:h-9 border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC] disabled:opacity-60"
              >
                <RefreshCw className={cn("h-3.5 w-3.5 text-[#007AFF]", verifyingLoopa && "animate-spin")} />
                <span>{verifyingLoopa ? tr("omnichannel.verifying") : tr("omnichannel.checkLoopaConn")}</span>
              </button>
              {canWrite && (
                <button
                  type="button"
                  onClick={() => setLoopaConnectOpen(true)}
                  className="inline-flex h-10 items-center justify-center gap-1.5 rounded-xl sm:h-9 bg-[#7C3AED] px-3.5 text-[12.5px] font-semibold text-white hover:bg-[#6D28D9]"
                >
                  <Plug className="h-3.5 w-3.5" />
                  <span>Connect Loopa Store</span>
                </button>
              )}
            </div>
          </div>

          {loopaVerifyResult && (
            <div
              className={cn(
                "mt-4 rounded-xl border p-3.5 text-[12px]",
                loopaVerifyResult.signature_valid && loopaVerifyResult.all_healthy
                  ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#14532D]"
                  : "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]",
              )}
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <strong className="font-mono text-[12.5px]">
                  LOOPA · Partner {loopaVerifyResult.partner_id} · Contract {loopaVerifyResult.contract_version || "—"}
                </strong>
                <EnterpriseStatusBadge
                  status={loopaVerifyResult.signature_valid ? "HEALTHY" : "PENDING"}
                  label={loopaVerifyResult.signature_valid ? "HMAC-SHA256 Verified" : "Unverified"}
                />
              </div>
              <p className="mt-1 font-medium">{loopaVerifyResult.message}</p>
              {loopaVerifyResult.upstreams.length > 0 && (
                <div className="mt-2.5 flex flex-wrap gap-2">
                  {loopaVerifyResult.upstreams.map((up) => (
                    <span
                      key={up.service}
                      className={cn(
                        "rounded-md border bg-white px-2.5 py-1 font-mono text-[11px] font-semibold",
                        up.healthy
                          ? "border-[#86EFAC] text-[#166534]"
                          : "border-[#FECACA] text-[#B91C1C]",
                      )}
                    >
                      {up.service} ({up.base_url}) · {up.healthy ? `OK ${up.latency_ms}ms` : up.message || "DOWN"}
                    </span>
                  ))}
                </div>
              )}
            </div>
          )}

          <div className="mt-4 grid gap-3 sm:grid-cols-3">
            <div className="rounded-xl border border-[#EEF2F7] bg-[#FAFBFD] p-3">
              <p className="text-[11px] font-semibold text-[#64748B] uppercase">Gateway Base URL</p>
              <p className="mt-1 font-mono text-[12.5px] font-bold text-[#0F172A]">
                {loopaConfig?.provider_base_url ?? "http://localhost:8078"}
              </p>
              <p className="mt-0.5 text-[11px] text-[#64748B]">integrations/PROVIO-providers</p>
            </div>
            <div className="rounded-xl border border-[#EEF2F7] bg-[#FAFBFD] p-3">
              <p className="text-[11px] font-semibold text-[#64748B] uppercase">Partner ID & Encrypted Key</p>
              <p className="mt-1 font-mono text-[12.5px] font-bold text-[#0F172A]">
                {loopaConfig?.partner_id ?? "LP-PROVIO-001"}
              </p>
              <p className="mt-0.5 text-[11px] text-[#059669]">
                {loopaConfig?.partner_key_configured
                  ? `Encrypted AES-256-GCM (v${loopaConfig.key_version || 1})`
                  : "Partner Key belum disimpan"}
              </p>
            </div>
            <div className="rounded-xl border border-[#EEF2F7] bg-[#FAFBFD] p-3">
              <p className="text-[11px] font-semibold text-[#64748B] uppercase">Upstream Domain Contracts</p>
              <p className="mt-1 font-mono text-[11.5px] text-[#0F172A]">
                catalog-service (:8080) · seller-service (:8081)
              </p>
              <p className="mt-0.5 font-mono text-[11px] text-[#64748B]">commerce-service (:8092)</p>
            </div>
          </div>
        </div>
      )}

      {/* TikTok Shop Partner Center (v202309) Card */}
      {activeIntegrationTab === "TIKTOK" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs sm:p-5">
          <div className="flex flex-col gap-3 border-b border-[#EEF2F7] pb-4 sm:flex-row sm:flex-wrap sm:items-start sm:justify-between sm:gap-4">
            <div className="flex items-center gap-3">
              <ChannelBadge channel="TikTok Shop Tokopedia" className="h-10 w-10 rounded-xl" />
              <div>
                <div className="flex flex-wrap items-center gap-2">
                  <h2 className="text-[15px] font-bold text-[#0F172A]">
                    TikTok Shop & Tokopedia Partner Center — Open API v202309
                  </h2>
                  <EnterpriseStatusBadge
                    status={tiktokConfigQuery.data?.configured ? "CONNECTED" : "PENDING"}
                    label={
                      tiktokConfigQuery.data?.config_source === "DATABASE"
                        ? "Stored in PostgreSQL (AES-256-GCM)"
                        : tiktokConfigQuery.data?.configured
                          ? "Env Ready"
                          : "Belum Dikonfigurasi"
                    }
                  />
                </div>
                <p className="mt-0.5 text-[12.5px] text-[#64748B]">
                  Otorisasi toko TikTok Shop resmi via OAuth 2.0 dan tanda tangan <strong>HMAC-SHA256</strong> untuk
                  sinkronisasi produk aktif, SKU, dan update stok real-time.
                </p>
              </div>
            </div>
            <div className="grid w-full grid-cols-1 gap-2 sm:flex sm:w-auto sm:flex-wrap sm:items-center">
              {canWrite && (
                <button
                  type="button"
                  onClick={() => setTiktokChooserOpen(true)}
                  className="inline-flex h-10 items-center justify-center gap-1.5 rounded-xl sm:h-9 bg-[#0F172A] px-3.5 text-[12.5px] font-semibold text-white hover:bg-[#1E293B]"
                >
                  <Plug className="h-3.5 w-3.5" />
                  <span>{t("Hubungkan TikTok Shop & Tokopedia", "Connect TikTok Shop & Tokopedia")}</span>
                </button>
              )}
            </div>
          </div>

          <div className="mt-4 grid gap-3 sm:grid-cols-3">
            <div className="rounded-xl border border-[#EEF2F7] bg-[#FAFBFD] p-3">
              <p className="text-[11px] font-semibold text-[#64748B] uppercase">App Key</p>
              <p className="mt-1 font-mono text-[12.5px] font-bold text-[#0F172A]">
                {tiktokConfigQuery.data?.app_key || "—"}
              </p>
              <p className="mt-0.5 text-[11px] text-[#64748B]">
                Service ID: {tiktokConfigQuery.data?.service_id || "Opsional"}
              </p>
            </div>
            <div className="rounded-xl border border-[#EEF2F7] bg-[#FAFBFD] p-3">
              <p className="text-[11px] font-semibold text-[#64748B] uppercase">App Secret (AES-256-GCM)</p>
              <p className="mt-1 font-mono text-[12.5px] font-bold text-[#059669]">
                {tiktokConfigQuery.data?.app_secret_configured
                  ? `Tersimpan (v${tiktokConfigQuery.data.secret_version || 1})`
                  : "Belum disimpan"}
              </p>
              <p className="mt-0.5 text-[11px] text-[#64748B]">Tidak pernah dikirim ke browser</p>
            </div>
            <div className="rounded-xl border border-[#EEF2F7] bg-[#FAFBFD] p-3">
              <p className="text-[11px] font-semibold text-[#64748B] uppercase">API &amp; Callback Endpoint</p>
              <p className="mt-1 truncate font-mono text-[11.5px] font-semibold text-[#0F172A]">
                {tiktokConfigQuery.data?.api_base_url || "https://open-api.tiktokglobalshop.com"}
              </p>
              <p className="mt-0.5 truncate font-mono text-[11px] text-[#64748B]">
                {tiktokConfigQuery.data?.oauth_callback_url || "/api/v1/integrations/tiktok/callback"}
              </p>
            </div>
          </div>
        </div>
      )}

      {/* Shopify Admin API (Custom App & OAuth 2.0) Card */}
      {activeIntegrationTab === "SHOPIFY" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs sm:p-5">
          <div className="flex flex-col gap-3 border-b border-[#EEF2F7] pb-4 sm:flex-row sm:flex-wrap sm:items-start sm:justify-between sm:gap-4">
            <div className="flex items-center gap-3">
              <ChannelBadge channel="Shopify" className="h-10 w-10 rounded-xl" />
              <div>
                <div className="flex flex-wrap items-center gap-2">
                  <h2 className="text-[15px] font-bold text-[#0F172A]">
                    Shopify Admin API — Custom App &amp; OAuth 2.0 ({shopifyConfigQuery.data?.api_version || "2024-10"})
                  </h2>
                  <EnterpriseStatusBadge
                    status="CONNECTED"
                    label={
                      shopifyConfigQuery.data?.config_source === "DATABASE"
                        ? "Partner OAuth + Custom App Ready (AES-256-GCM)"
                        : shopifyConfigQuery.data?.config_source === "ENVIRONMENT"
                          ? "Env OAuth + Custom App Ready"
                          : "Custom App Ready (shpat_)"
                    }
                  />
                </div>
                <p className="mt-0.5 text-[12.5px] text-[#64748B]">
                  Hubungkan toko <code>*.myshopify.com</code> secara instan menggunakan <strong>Admin API Access Token</strong>{" "}
                  (<code>shpat_...</code>) atau otorisasi <strong>OAuth 2.0</strong> untuk sinkronisasi produk, SKU, stok lokasi gudang, dan pesanan.
                </p>
              </div>
            </div>
            <div className="grid w-full grid-cols-1 gap-2 sm:flex sm:w-auto sm:flex-wrap sm:items-center">
              {canWrite && (
                <button
                  type="button"
                  onClick={() => setShopifyChooserOpen(true)}
                  className="inline-flex h-10 items-center justify-center gap-1.5 rounded-xl sm:h-9 bg-[#5E8E3E] px-3.5 text-[12.5px] font-semibold text-white hover:bg-[#4E7A32]"
                >
                  <Plug className="h-3.5 w-3.5" />
                  <span>{t("Hubungkan Toko Shopify", "Connect Shopify Store")}</span>
                </button>
              )}
            </div>
          </div>

          <div className="mt-4 grid gap-3 sm:grid-cols-3">
            <div className="rounded-xl border border-[#EEF2F7] bg-[#FAFBFD] p-3">
              <p className="text-[11px] font-semibold text-[#64748B] uppercase">Metode Koneksi</p>
              <p className="mt-1 text-[12.5px] font-bold text-[#0F172A]">
                Custom App Token &amp; OAuth 2.0
              </p>
              <p className="mt-0.5 font-mono text-[11px] text-[#64748B]">
                Client ID: {shopifyConfigQuery.data?.client_id || "Opsional (Custom App siap)"}
              </p>
            </div>
            <div className="rounded-xl border border-[#EEF2F7] bg-[#FAFBFD] p-3">
              <p className="text-[11px] font-semibold text-[#64748B] uppercase">Keamanan Token &amp; Secret</p>
              <p className="mt-1 font-mono text-[12.5px] font-bold text-[#059669]">
                {shopifyConfigQuery.data?.client_secret_configured
                  ? t("Enkripsi aktif", "Encryption active")
                  : t("Siap dienkripsi", "Ready to encrypt")}
              </p>
              <p className="mt-0.5 text-[11px] text-[#64748B]">Validasi domain *.myshopify.com &amp; HMAC-SHA256</p>
            </div>
            <div className="rounded-xl border border-[#EEF2F7] bg-[#FAFBFD] p-3">
              <p className="text-[11px] font-semibold text-[#64748B] uppercase">Webhook &amp; OAuth Callback</p>
              <p className="mt-1 truncate font-mono text-[11.5px] font-semibold text-[#0F172A]">
                {shopifyConfigQuery.data?.webhook_url || "/api/v1/webhooks/shopify"}
              </p>
              <p className="mt-0.5 truncate font-mono text-[11px] text-[#64748B]">
                {shopifyConfigQuery.data?.oauth_callback_url || "/api/v1/integrations/shopify/callback"}
              </p>
            </div>
          </div>
        </div>
      )}

      {/* Channel Account & External Shop Identity — Grouped by Store / Table */}
      <div className="space-y-3">
        <div className="flex flex-col gap-3 rounded-2xl border border-[#E6ECF5] bg-white px-4 py-3 shadow-xs sm:flex-row sm:flex-wrap sm:items-center sm:justify-between">
          <div>
            <h2 className="text-[14px] font-bold text-[#0F172A]">{tr("omnichannel.accountsSectionTitle")}</h2>
            <p className="text-[12px] text-[#64748B]">
              {tr("omnichannel.accountsSectionDesc")}
            </p>
          </div>
          <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center">
            {accountViewMode === "GROUPED" && (
              <input
                type="search"
                value={accountSearch}
                onChange={(e) => setAccountSearch(e.target.value)}
                placeholder={tr("omnichannel.accountsSearchPlaceholder")}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] placeholder:text-[#94A3B8] sm:h-9 sm:w-56 sm:text-[12.5px]"
              />
            )}
            <div className="grid grid-cols-2 rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] p-0.5 text-[12px] font-semibold sm:inline-flex">
              <button
                type="button"
                onClick={() => setAccountViewMode("GROUPED")}
                className={cn(
                  "rounded-lg px-3 py-2 transition cursor-pointer sm:py-1.5",
                  accountViewMode === "GROUPED" ? "bg-[#007AFF] text-white shadow-2xs" : "text-[#475569] hover:text-[#0F172A]",
                )}
              >
                {tr("omnichannel.viewGrouped")}
              </button>
              <button
                type="button"
                onClick={() => setAccountViewMode("TABLE")}
                className={cn(
                  "rounded-lg px-3 py-2 transition cursor-pointer sm:py-1.5",
                  accountViewMode === "TABLE" ? "bg-[#007AFF] text-white shadow-2xs" : "text-[#475569] hover:text-[#0F172A]",
                )}
              >
                {tr("omnichannel.viewTable")}
              </button>
            </div>
          </div>
        </div>

        {accountViewMode === "GROUPED" ? (
          (() => {
            const q = accountSearch.trim().toLowerCase();
            const filtered = q
              ? accounts.filter(
                (r) =>
                  r.shop_name.toLowerCase().includes(q) ||
                  r.account_identifier.toLowerCase().includes(q) ||
                  r.seller_store_code.toLowerCase().includes(q) ||
                  (r.seller_store_name || "").toLowerCase().includes(q) ||
                  (r.channel_name || "").toLowerCase().includes(q),
              )
              : accounts;

            const groups = new Map<
              string,
              { key: string; storeCode: string; storeName: string; items: ApiChannelAccount[] }
            >();
            for (const acc of filtered) {
              const key = acc.seller_store_id || acc.seller_store_code || acc.shop_name.toLowerCase();
              const existing = groups.get(key);
              if (existing) {
                existing.items.push(acc);
              } else {
                groups.set(key, {
                  key,
                  storeCode: acc.seller_store_code || "STORE",
                  storeName: acc.seller_store_name || acc.shop_name,
                  items: [acc],
                });
              }
            }
            const groupList = Array.from(groups.values());

            if (groupList.length === 0) {
              return (
                <div className="rounded-2xl border border-[#E6ECF5] bg-white p-8 text-center text-[13px] text-[#64748B]">
                  {tr("omnichannel.noMatchingAccounts")}
                </div>
              );
            }

            return (
              <div className="space-y-3">
                {groupList.map((grp) => (
                  <div key={grp.key} className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white shadow-xs">
                    <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[#EEF2F7] bg-[#F8FAFC] px-4 py-2.5">
                      <div className="flex min-w-0 items-center gap-2">
                        <Store className="h-4 w-4 shrink-0 text-[#007AFF]" />
                        <span className="truncate text-[13.5px] font-bold text-[#0F172A]">{grp.storeName}</span>
                        <span className="rounded-md bg-[#E6F2FF] px-2 py-0.5 font-mono text-[11px] font-bold text-[#007AFF]">
                          {grp.storeCode}
                        </span>
                      </div>
                      <span className="rounded-full bg-white px-2.5 py-0.5 text-[11.5px] font-semibold text-[#475569] ring-1 ring-[#E2E8F0]">
                        {tr("omnichannel.channelsConnectedBadge", { count: grp.items.length })}
                      </span>
                    </div>
                    <div className="divide-y divide-[#EEF2F7]">
                      {grp.items.map((r) => {
                        const isTikTok = r.channel_code === "TIKTOK_SHOP" || r.channel_code === "TIKTOK";
                        const canSync =
                          (r.channel_code === "SHOPEE" ||
                            r.channel_code === "LOOPA" ||
                            r.channel_code === "SHOPIFY" ||
                            isTikTok) &&
                          r.connection_status === "CONNECTED" &&
                          canWrite;
                        return (
                          <div
                            key={r.id}
                            className="flex flex-col gap-3 px-4 py-3.5 transition hover:bg-[#FAFBFD] sm:flex-row sm:flex-wrap sm:items-center sm:justify-between sm:py-3"
                          >
                            <div className="flex min-w-0 items-center gap-2.5 sm:min-w-[240px]">
                              <ChannelBadge channel={r.channel_name || r.channel_code} className="h-9 w-9 shrink-0 rounded-lg sm:h-8 sm:w-8" />
                              <div className="min-w-0">
                                <div className="flex items-center gap-1.5">
                                  <p className="truncate text-[14px] font-bold text-[#0F172A] sm:text-[13.5px]">{r.shop_name}</p>
                                  {canWrite && (
                                    <button
                                      type="button"
                                      title="Edit nama channel account"
                                      onClick={() => openRename(r)}
                                      className="inline-flex h-5 w-5 items-center justify-center rounded-md text-[#94A3B8] hover:bg-[#E6F2FF] hover:text-[#007AFF]"
                                    >
                                      <Pencil className="h-3 w-3" />
                                    </button>
                                  )}
                                </div>
                                <p className="truncate text-[11.5px] text-[#64748B]">
                                  {r.channel_name} · <span className="font-mono">{r.account_identifier}</span>
                                </p>
                              </div>
                            </div>

                            <div className="flex flex-wrap items-center gap-1.5 sm:gap-2">
                              <EnterpriseStatusBadge status={r.connection_status} />
                              <EnterpriseStatusBadge status={r.authorization_status} />
                              <EnterpriseStatusBadge status={r.api_status} />
                            </div>

                            <div className="rounded-lg bg-[#F8FAFC] px-3 py-2 text-[11.5px] sm:bg-transparent sm:p-0">
                              <p className="font-medium text-[#0F172A]">
                                {r.has_encrypted_token ? t("Enkripsi aktif", "Encryption active") : t("Belum ada token", "No token yet")}
                              </p>
                              <p className="text-[#64748B]">
                                {r.access_expires_at
                                  ? `Exp: ${new Date(r.access_expires_at).toLocaleString("id-ID")}`
                                  : r.channel_code === "SHOPIFY" && r.has_encrypted_token
                                    ? "Token Aktif (Non-Expiring)"
                                    : "Menunggu otorisasi"}
                              </p>
                            </div>

                            <div className="grid grid-cols-2 gap-1.5 sm:flex sm:flex-wrap sm:items-center">
                              {canSync && (
                                <button
                                  type="button"
                                  disabled={busyAccountId === r.id}
                                  onClick={() => void handleSyncAccountData(r)}
                                  className="inline-flex items-center justify-center gap-1 rounded-lg py-2 sm:py-1 bg-[#E6F2FF] px-2.5 text-[11.5px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF] disabled:opacity-50"
                                >
                                  <RefreshCw className={cn("h-3 w-3", busyAccountId === r.id && "animate-spin")} />
                                  <span>Sync Data</span>
                                </button>
                              )}
                              {(r.channel_code === "SHOPEE" || isTikTok) && r.connection_status === "CONNECTED" && canWrite && (
                                <button
                                  type="button"
                                  disabled={busyAccountId === r.id}
                                  onClick={() => void handleRefreshToken(r)}
                                  className="inline-flex items-center justify-center gap-1 rounded-lg py-2 sm:py-1 border border-[#DCE3EE] bg-white px-2.5 text-[11.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC] disabled:opacity-50"
                                >
                                  <span>Refresh Token</span>
                                </button>
                              )}
                              <button
                                type="button"
                                onClick={() => setVaultTarget(r)}
                                className="inline-flex items-center justify-center gap-1 rounded-lg py-2 sm:py-1 border border-[#DCE3EE] bg-white px-2.5 text-[11.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
                              >
                                <KeyRound className="h-3 w-3 text-[#64748B]" />
                                <span>{tr("omnichannel.vaultBtn")}</span>
                              </button>
                              {canWrite && r.connection_status !== "DISCONNECTED" && (
                                <button
                                  type="button"
                                  disabled={busyAccountId === r.id}
                                  onClick={() => setDisconnectTarget(r)}
                                  className="inline-flex items-center justify-center gap-1 rounded-lg py-2 sm:py-1 border border-[#FECACA] bg-[#FEF2F2] px-2.5 text-[11.5px] font-semibold text-[#B91C1C] hover:bg-[#FEE2E2] disabled:opacity-50"
                                >
                                  <Unlink className="h-3 w-3" />
                                  <span>{tr("omnichannel.disconnectBtn")}</span>
                                </button>
                              )}
                              {canWrite && r.connection_status === "DISCONNECTED" && (
                                <button
                                  type="button"
                                  onClick={() => handleReconnectPrompt(r)}
                                  className="inline-flex items-center justify-center gap-1 rounded-lg py-2 sm:py-1 border border-[#BFDBFE] bg-[#EFF6FF] px-2.5 text-[11.5px] font-semibold text-[#007AFF] hover:bg-[#DBEAFE]"
                                >
                                  <Plug className="h-3 w-3" />
                                  <span>{tr("omnichannel.reconnectBtn")}</span>
                                </button>
                              )}
                            </div>
                          </div>
                        );
                      })}
                    </div>
                  </div>
                ))}
              </div>
            );
          })()
        ) : (
          <EnterpriseDataTable
            data={accounts}
            columns={columns}
            getRowId={(r) => r.id}
            searchPlaceholder="Cari nama toko Shopee / TikTok Shop / Shopify, shop_id, atau kode Store..."
            searchMatcher={(r, q) =>
              r.shop_name.toLowerCase().includes(q) ||
              r.account_identifier.toLowerCase().includes(q) ||
              r.seller_store_code.toLowerCase().includes(q)
            }
            exportFilename="PROVIO-channel-accounts.csv"
          />
        )}
      </div>

      {/* TikTok Shop & Tokopedia: choose how to connect */}
      <ConnectMethodChooser
        open={tiktokChooserOpen}
        onClose={() => setTiktokChooserOpen(false)}
        title={t("Hubungkan TikTok Shop & Tokopedia", "Connect TikTok Shop & Tokopedia")}
        subtitle={t(
          "Pilih cara koneksi. Toko Tokopedia terhubung lewat akun TikTok Shop.",
          "Choose how to connect. Tokopedia shops connect through the TikTok Shop account.",
        )}
        accent="#0F172A"
        accentSoft="#F1F5F9"
        options={[
          {
            key: "keys",
            icon: <Settings2 className="h-5 w-5" />,
            title: t("Atur App Key & Secret", "Set App Key & Secret"),
            desc: t(
              "Simpan App Key & App Secret dari TikTok Shop Partner Center. Diperlukan sekali sebelum menghubungkan toko.",
              "Save the App Key & App Secret from TikTok Shop Partner Center. Needed once before connecting a shop.",
            ),
            badge: tiktokConfigQuery.data?.configured ? t("Sudah diatur", "Already set") : t("Belum diatur", "Not set yet"),
            ok: !!tiktokConfigQuery.data?.configured,
            onClick: () => {
              setTiktokChooserOpen(false);
              setConnectAfterTiktokCfg(false);
              openTiktokConfigDrawer();
            },
          },
          {
            key: "oauth",
            icon: <ExternalLink className="h-5 w-5" />,
            title: t("Login ke TikTok Shop", "Sign in to TikTok Shop"),
            desc: t(
              "Pilih toko PROViO, lalu login dan beri izin di halaman resmi TikTok Shop. Toko langsung terhubung.",
              "Pick a PROViO store, then sign in and allow access on TikTok Shop's official page. The shop connects right away.",
            ),
            badge: tiktokConfigQuery.data?.configured ? t("Siap", "Ready") : t("Atur App Key dulu", "Set the App Key first"),
            ok: !!tiktokConfigQuery.data?.configured,
            onClick: () => {
              setTiktokChooserOpen(false);
              if (tiktokConfigQuery.data?.configured) {
                openTiktokConnectDrawer();
              } else {
                setConnectAfterTiktokCfg(true);
                openTiktokConfigDrawer();
              }
            },
          },
        ]}
      >
        <TiktokConnectGuide
          origin={browserOrigin}
          keysSaved={!!tiktokConfigQuery.data?.configured}
          defaultOpen={!tiktokConfigQuery.data?.configured}
        />
      </ConnectMethodChooser>

      {/* Shopify: choose how to connect */}
      <ConnectMethodChooser
        open={shopifyChooserOpen}
        onClose={() => setShopifyChooserOpen(false)}
        title={t("Hubungkan Toko Shopify", "Connect Shopify Store")}
        subtitle={t("Pilih cara koneksi", "Choose how to connect")}
        accent="#5E8E3E"
        accentSoft="#EEF5E9"
        options={[
          {
            key: "keys",
            icon: <Settings2 className="h-5 w-5" />,
            title: t("Atur Client ID & Secret", "Set Client ID & Secret"),
            desc: t(
              "Untuk login lewat aplikasi Shopify (OAuth). Tidak perlu jika Anda memakai Admin API Access Token.",
              "For signing in through a Shopify app (OAuth). Not needed if you use an Admin API Access Token.",
            ),
            badge: shopifyConfigQuery.data?.configured ? t("Sudah diatur", "Already set") : t("Opsional", "Optional"),
            ok: !!shopifyConfigQuery.data?.configured,
            onClick: () => {
              setShopifyChooserOpen(false);
              setConnectAfterShopifyCfg(false);
              openShopifyConfigDrawer();
            },
          },
          {
            key: "connect",
            icon: <Plug className="h-5 w-5" />,
            title: t("Hubungkan toko", "Connect a store"),
            desc: t(
              "Masukkan domain *.myshopify.com, lalu tempel Admin API Access Token (shpat_…) atau login lewat Shopify.",
              "Enter the *.myshopify.com domain, then paste an Admin API Access Token (shpat_…) or sign in through Shopify.",
            ),
            badge: t("Siap", "Ready"),
            ok: true,
            onClick: () => {
              setShopifyChooserOpen(false);
              openShopifyConnectDrawer();
            },
          },
        ]}
      >
        <ShopifyConnectGuide origin={browserOrigin} oauthSaved={!!shopifyConfigQuery.data?.configured} defaultOpen />
      </ConnectMethodChooser>

      {/* Shopee: choose how to connect */}
      <ConnectMethodChooser
        open={shopeeChooserOpen}
        onClose={() => setShopeeChooserOpen(false)}
        title={t("Hubungkan Akun Shopee", "Connect Shopee Account")}
        subtitle={t("Pilih cara koneksi", "Choose how to connect")}
        options={[
            {
              key: "keys",
              icon: <Settings2 className="h-5 w-5" />,
              title: t("Atur Partner ID & Key", "Set Partner ID & Key"),
              desc: t(
                "Simpan Partner ID & Key dari Shopee Open Platform. Diperlukan sekali sebelum menghubungkan toko.",
                "Save the Partner ID & Key from Shopee Open Platform. Needed once before connecting a shop.",
              ),
              badge: shopeeConfig?.partner_key_configured
                ? t("Sudah diatur", "Already set")
                : t("Belum diatur", "Not set yet"),
              ok: !!shopeeConfig?.partner_key_configured,
              onClick: () => {
                setShopeeChooserOpen(false);
                setConnectAfterConfig(false);
                openPartnerConfigDrawer();
              },
            },
            {
              key: "oauth",
              icon: <ExternalLink className="h-5 w-5" />,
              title: t("Login ke Shopee", "Sign in to Shopee"),
              desc: t(
                "Pilih toko PROViO, lalu login dan beri izin di halaman resmi Shopee. Toko langsung terhubung.",
                "Pick a PROViO store, then sign in and allow access on Shopee's official page. The shop connects right away.",
              ),
              badge: shopeeConfig?.partner_key_configured
                ? t("Siap", "Ready")
                : t("Atur Partner ID & Key dulu", "Set Partner ID & Key first"),
              ok: !!shopeeConfig?.partner_key_configured,
              onClick: () => {
                setShopeeChooserOpen(false);
                startShopeeConnect();
              },
            },
        ]}
      >
          <ShopeeConnectGuide
            origin={browserOrigin}
            keysSaved={!!shopeeConfig?.partner_key_configured}
            defaultOpen={!shopeeConfig?.partner_key_configured}
          />
      </ConnectMethodChooser>

      {/* Shopee Partner Credentials Database Input Drawer */}
      <DetailDrawer
        centered
        open={configDrawerOpen}
        onClose={() => {
          setConfigDrawerOpen(false);
          setConnectAfterConfig(false);
        }}
        title={t("Partner ID & Partner Key Shopee", "Shopee Partner ID & Partner Key")}
        subtitle={t(
          "Ambil dari App Management di Shopee Open Platform. Cukup diatur sekali.",
          "Find them in App Management on Shopee Open Platform. Set them once.",
        )}
      >
        <ShopeePartnerConfigForm
          env={cfgEnv}
          setEnv={setCfgEnv}
          live={{ id: livePartnerIdInput, setId: setLivePartnerIdInput, key: livePartnerKeyInput, setKey: setLivePartnerKeyInput }}
          test={{ id: testPartnerIdInput, setId: setTestPartnerIdInput, key: testPartnerKeyInput, setKey: setTestPartnerKeyInput }}
          liveSaved={{ configured: !!shopeeConfig?.production_key_configured, version: shopeeConfig?.production_key_version }}
          testSaved={{ configured: !!shopeeConfig?.staging_key_configured, version: shopeeConfig?.staging_key_version }}
          callbackUrl={ownCallbackUrl(callbackUrlInput || shopeeConfig?.oauth_callback_url, "shopee", browserOrigin)}
          saving={savingConfig}
          onSubmit={(e) => void handleSavePartnerConfig(e)}
          onCancel={() => {
            setConfigDrawerOpen(false);
            setConnectAfterConfig(false);
          }}
        />
      </DetailDrawer>

      {/* Connect Shopee OAuth Workflow Drawer */}
      <DetailDrawer
        open={connectOpen}
        onClose={() => setConnectOpen(false)}
        title="Connect Shopee Account (OAuth 2.0)"
        subtitle="Pilih Seller Store tujuan, lalu Anda akan diarahkan ke halaman otorisasi resmi Shopee Open Platform"
      >
        <form onSubmit={(e) => void handleConnectShopeeSubmit(e)} className="space-y-4">
          {canWrite && (
            <div className="flex items-center justify-between gap-3 rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] px-3.5 py-2.5 text-[12px]">
              <span className="text-[#475569]">
                {t("Partner ID Shopee:", "Shopee Partner ID:")}{" "}
                <b className="font-mono text-[#0F172A]">{shopeeConfig?.partner_id || "—"}</b>
              </span>
              <button
                type="button"
                onClick={editPartnerKeysThenConnect}
                className="inline-flex items-center gap-1 font-semibold text-[#007AFF] hover:underline"
              >
                <Settings2 className="h-3.5 w-3.5" />
                {t("Ubah Partner ID & Key", "Change Partner ID & Key")}
              </button>
            </div>
          )}
          <div className="rounded-xl border border-[#FFEDD5] bg-[#FFF7ED] p-3.5 text-[12px] text-[#9A3412]">
            <p className="font-bold">Alur Resmi Shopee OAuth v2:</p>
            <ol className="mt-1 list-inside list-decimal space-y-0.5">
              <li>Pilih Store pemilik akun Shopee.</li>
              <li>Backend membuat signed URL <code>/api/v2/shop/auth_partner</code> + CSRF state.</li>
              <li>Login & berikan izin pada halaman Shopee Open Platform.</li>
              <li>Callback menukar <code>code</code> via <code>/api/v2/auth/token/get</code> & mengenkripsi token AES-256-GCM.</li>
            </ol>
          </div>

          <div>
            <label className="mb-1 block text-[12px] font-semibold">Marketplace Channel</label>
            <select
              value={selectedChannel}
              onChange={(e) => setSelectedChannel(e.target.value)}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
            >
              <option value="SHOPEE">Shopee (Shopee Open Platform v2 OAuth)</option>
            </select>
          </div>

          {visibleStores.length > 0 && (
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Pilih Store Tujuan *</label>
              <select
                value={creatingStore ? NEW_STORE : effectiveStoreId}
                onChange={(e) => {
                  setSelectedStoreId(e.target.value);
                  if (e.target.value === NEW_STORE) {
                    setInlineStoreCode(nextStoreCode(me.merchant_id, allStores.map((s) => s.storeCode)));
                    setInlineStoreName("");
                  }
                }}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                {visibleStores.map((st) => (
                  <option key={st.id} value={st.id}>
                    {st.storeCode} — {st.storeName} ({st.marketplaces.length}/{st.maxMarketplaceConnections} kanal)
                  </option>
                ))}
                <option value={NEW_STORE}>+ Buat Seller Store baru…</option>
              </select>
              <p className="mt-1.5 text-[11.5px] leading-relaxed text-[#64748B]">
                Ini adalah <strong>Seller Store di PROViO</strong> (wadah stok &amp; kanal), bukan daftar toko Shopee. Toko Shopee yang
                dihubungkan dipilih saat Anda login di halaman Shopee. Satu Seller Store bisa menampung beberapa akun Shopee; pilih
                &quot;Buat Seller Store baru&quot; bila toko Shopee ini ingin dikelola terpisah.
              </p>
            </div>
          )}
          {creatingStore && (
            <div className="space-y-3 rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] p-3.5">
              <p className="text-[12px] font-semibold text-[#0F172A]">
                {visibleStores.length === 0
                  ? "Anda belum memiliki Seller Store. Buat Store pertama untuk menampung akun Shopee ini:"
                  : "Seller Store baru untuk akun Shopee ini:"}
              </p>
              <div>
                <label className="mb-1 block text-[11.5px] font-semibold">Kode Unik Store *</label>
                <input
                  required
                  value={inlineStoreCode}
                  onChange={(e) => setInlineStoreCode(e.target.value.toUpperCase())}
                  placeholder={nextStoreCode(me.merchant_id, allStores.map((s) => s.storeCode))}
                  className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-3 font-mono text-[12.5px] uppercase"
                />
              </div>
              <div>
                <label className="mb-1 block text-[11.5px] font-semibold">Nama Store *</label>
                <input
                  required
                  value={inlineStoreName}
                  onChange={(e) => setInlineStoreName(e.target.value)}
                  placeholder="Contoh: Official Flagship Store"
                  className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-3 text-[12.5px]"
                />
              </div>
            </div>
          )}

          {!shopeeConfig?.configured && (
            <div className="rounded-xl border border-[#FDE68A] bg-[#FFFBEB] p-3 text-[12px] text-[#92400E]">
              <strong>Catatan Konfigurasi Server:</strong> Isi <code>SHOPEE_PARTNER_ID</code> dan{" "}
              <code>SHOPEE_PARTNER_KEY</code> di file <code>.env</code> server agar tombol di bawah mengarahkan ke portal
              Shopee Open Platform.
            </div>
          )}

          {/* Hidden: the callback is always PROViO's own API (ownCallbackUrl); kept for the submit value. */}
          <div hidden>
            <label className="mb-1 block text-[12px] font-semibold">
              Redirect URL (Wajib Sesuai &ldquo;Redirect URL Domain&rdquo; di Shopee Console) *
            </label>
            <input
              type="url"
              required
              value={connectRedirectUrl || ownCallbackUrl(shopeeConfig?.oauth_callback_url, "shopee", browserOrigin)}
              onChange={(e) => setConnectRedirectUrl(e.target.value)}
              placeholder="Contoh: https://domain-anda-di-shopee-console.com/api/v1/integrations/shopee/callback"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[12px]"
            />
            <p className="mt-1 text-[11px] text-[#64748B]">
              Shopee memvalidasi domain pada parameter <code>redirect</code> terhadap{" "}
              <strong>Redirect URL Domain</strong> di Shopee Open Platform Console Anda.
            </p>
          </div>

          <button
            type="submit"
            disabled={submitting}
            className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-[#EE4D2D] font-semibold text-white hover:bg-[#D73211] disabled:opacity-60"
          >
            <ExternalLink className="h-4 w-4" />
            <span>{submitting ? t("Menyiapkan login Shopee...", "Preparing Shopee sign-in...") : t("Lanjut ke Login Shopee", "Continue to Shopee sign-in")}</span>
          </button>
        </form>

        {/* Hidden: manual code exchange was only for localhost tunnels; Shopee now returns to PROViO directly. */}
        <form
          hidden
          onSubmit={(e) => void handleManualExchange(e)}
          className="mt-5 space-y-3 border-t border-[#E6ECF5] pt-4"
        >
          <p className="text-[12px] font-bold text-[#0F172A]">
            Langkah 2 (Khusus Localhost bila Redirect Domain Bukan localhost):
          </p>
          <p className="text-[11.5px] text-[#64748B]">
            Jika domain yang terdaftar di Shopee Console belum mengarah ke komputer lokal ini, setelah klik{" "}
            <strong>Confirm Authorization</strong> di Shopee salin URL dari address bar browser (yang memuat{" "}
            <code>?code=...&amp;shop_id=...</code>) lalu tempel di bawah:
          </p>
          <div>
            <label className="mb-1 block text-[11.5px] font-semibold">
              Tempel Full Callback URL dari Browser
            </label>
            <input
              value={pastedCallbackUrl}
              onChange={(e) => handlePasteCallbackChange(e.target.value)}
              placeholder="https://domain-terdaftar.com/...?code=xxxx&shop_id=1181085972&state=..."
              className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-3 font-mono text-[12px]"
            />
          </div>
          <div className="grid grid-cols-2 gap-2.5">
            <div>
              <label className="mb-1 block text-[11.5px] font-semibold">Authorization Code *</label>
              <input
                required
                value={manualCode}
                onChange={(e) => setManualCode(e.target.value)}
                placeholder="code dari Shopee"
                className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-2.5 font-mono text-[12px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11.5px] font-semibold">Shop ID *</label>
              <input
                type="number"
                min={1}
                required
                value={manualShopId}
                onChange={(e) => setManualShopId(e.target.value)}
                placeholder="1181085972"
                className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-2.5 font-mono text-[12px]"
              />
            </div>
          </div>
          <button
            type="submit"
            disabled={exchanging}
            className="inline-flex h-9 w-full items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
          >
            <CheckCircle2 className="h-4 w-4" />
            <span>{exchanging ? "Menukar Token ke Shopee..." : "Langkah 2: Tukar Code & Simpan Token"}</span>
          </button>
        </form>
      </DetailDrawer>

      {/* Loopa Partner Configuration Drawer */}
      <DetailDrawer
        open={SHOW_LOOPA_INTEGRATION && loopaConfigDrawerOpen}
        onClose={() => setLoopaConfigDrawerOpen(false)}
        title="Konfigurasi Partner Loopa (PROVIO-providers)"
        subtitle="Disimpan ke tabel loopa_partner_configs di PostgreSQL dengan enkripsi AEAD AES-256-GCM"
      >
        <form onSubmit={(e) => void handleSaveLoopaConfig(e)} className="space-y-4">
          <div className="rounded-xl border border-[#CCE4FF] bg-[#E6F2FF] p-3.5 text-[12px] text-[#003D80]">
            Hubungkan PROViO ke <code>/Users/mac/Antigravity/loopa/integrations/PROVIO-providers</code>. Partner Key
            dienkripsi <strong>AES-256-GCM</strong> sebelum disimpan dan tidak pernah dikirim ke browser.
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">
              PROVIO-providers Base URL <span className="font-normal text-[#64748B]">(Environment Server)</span>
            </label>
            <input
              type="text"
              readOnly
              disabled
              value={loopaConfig?.provider_base_url || "http://localhost:8078"}
              className="h-10 w-full cursor-not-allowed rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] px-3 font-mono text-[13px] text-[#64748B]"
            />
            <p className="mt-1 text-[11px] text-[#64748B]">
              Dikunci otomatis dari variabel environment server <code>LOOPA_PROVIO_PROVIDER_URL</code> (proteksi anti-SSRF).
            </p>
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Loopa Partner ID *</label>
            <input
              required
              value={loopaPartnerIdInput}
              onChange={(e) => setLoopaPartnerIdInput(e.target.value)}
              placeholder="LP-PROVIO-001"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px]"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">
              Loopa Partner Key {loopaConfig?.partner_key_configured ? "(Tersimpan di DB)" : "*"}
            </label>
            <input
              type="password"
              autoComplete="new-password"
              required={!loopaConfig?.partner_key_configured}
              value={loopaPartnerKeyInput}
              onChange={(e) => setLoopaPartnerKeyInput(e.target.value)}
              placeholder={
                loopaConfig?.partner_key_configured
                  ? `Kosongkan bila tidak ingin mengubah kunci (v${loopaConfig.key_version})`
                  : "Masukkan PROVIO_PARTNER_KEY minimal 16 karakter"
              }
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px]"
            />
          </div>
          <button
            type="submit"
            disabled={savingLoopaCfg}
            className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
          >
            <ShieldCheck className="h-4 w-4" />
            <span>{savingLoopaCfg ? "Menyimpan..." : "Simpan Kredensial Partner Loopa"}</span>
          </button>
        </form>
      </DetailDrawer>

      {/* Connect Loopa Store Drawer */}
      <DetailDrawer
        open={SHOW_LOOPA_INTEGRATION && loopaConnectOpen}
        onClose={() => setLoopaConnectOpen(false)}
        title="Connect Loopa Store (PROVIO-providers)"
        subtitle="Pilih Seller Store PROViO dan pilih toko Loopa aktif yang terdeteksi dari seller-service & catalog-service"
      >
        <form onSubmit={(e) => void handleConnectLoopaSubmit(e)} className="space-y-4">
          <div className="rounded-xl border border-[#CCE4FF] bg-[#E6F2FF] p-3.5 text-[12px] text-[#003D80]">
            <p className="font-bold">Alur Otorisasi & Sinkronisasi Loopa:</p>
            <ol className="mt-1 list-inside list-decimal space-y-0.5">
              <li>Menemukan toko Loopa melalui <code>GET /api/v1/PROVIO/stores</code> (HMAC-SHA256).</li>
              <li>Menerbitkan grant token via <code>POST /api/v1/PROVIO/stores/:id/authorize</code> & enkripsi AES-256-GCM.</li>
              <li>Menyinkronkan katalog, SKU, dan saldo stok otoritatif dari <code>catalog-service</code> ke PROViO Hub.</li>
            </ol>
          </div>

          {!loopaConfig?.configured && (
            <div className="rounded-xl border border-[#FDE68A] bg-[#FFFBEB] p-3 text-[12px] text-[#92400E]">
              Kredensial Partner Loopa belum dikonfigurasi. Klik{" "}
              <button
                type="button"
                onClick={() => {
                  setLoopaConnectOpen(false);
                  openLoopaConfigDrawer();
                }}
                className="font-bold underline"
              >
                Konfigurasi Partner Loopa
              </button>{" "}
              terlebih dahulu.
            </div>
          )}

          {visibleStores.length > 0 && (
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Pilih Seller Store PROViO Tujuan *</label>
              <select
                value={effectiveStoreId}
                onChange={(e) => setSelectedStoreId(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                {visibleStores.map((st) => (
                  <option key={st.id} value={st.id}>
                    {st.storeCode} — {st.storeName} ({st.marketplaces.length}/{st.maxMarketplaceConnections} kanal)
                  </option>
                ))}
              </select>
            </div>
          )}

          <div>
            <label className="mb-1 block text-[12px] font-semibold">Pilih Toko Loopa Aktif *</label>
            {loopaStoresQuery.isLoading ? (
              <div className="rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] p-3 text-[12.5px] text-[#64748B]">
                Memuat daftar toko dari Loopa <code>PROVIO-providers</code>...
              </div>
            ) : loopaStores.length === 0 ? (
              <div className="rounded-xl border border-[#FDE68A] bg-[#FFFBEB] p-3 text-[12px] text-[#92400E]">
                Tidak ada toko Loopa yang terdeteksi atau <code>PROVIO-providers</code> (<code>:8078</code>) /{" "}
                <code>seller-service</code> (<code>:8081</code>) sedang tidak berjalan.
              </div>
            ) : (
              <div className="space-y-2">
                {loopaStores.map((st) => {
                  const chosen =
                    (selectedLoopaStoreId || loopaStores.find((x) => !x.already_connected)?.id) === st.id;
                  return (
                    <label
                      key={st.id}
                      className={cn(
                        "flex cursor-pointer items-start justify-between rounded-xl border p-3 text-[12.5px] transition",
                        st.already_connected
                          ? "cursor-not-allowed border-[#E2E8F0] bg-[#F8FAFC] opacity-70"
                          : chosen
                            ? "border-[#007AFF] bg-[#E6F2FF]/60"
                            : "border-[#E2E8F0] bg-white hover:border-[#94A3B8]",
                      )}
                    >
                      <div className="flex items-start gap-2.5">
                        <input
                          type="radio"
                          name="loopa_store"
                          disabled={st.already_connected}
                          checked={chosen && !st.already_connected}
                          onChange={() => setSelectedLoopaStoreId(st.id)}
                          className="mt-1"
                        />
                        <div>
                          <p className="font-bold text-[#0F172A]">
                            {st.name}{" "}
                            <span className="font-mono text-[11px] font-normal text-[#64748B]">
                              /{st.domain_slug}
                            </span>
                          </p>
                          <p className="mt-0.5 font-mono text-[11px] text-[#64748B]">store_id:{st.id}</p>
                          <p className="mt-1 text-[11.5px] font-medium text-[#007AFF]">
                            {formatNumber(st.product_count)} Produk · {formatNumber(st.sku_count)} SKU ·{" "}
                            {formatNumber(st.total_available)} Unit Available
                          </p>
                        </div>
                      </div>
                      <EnterpriseStatusBadge
                        status={st.already_connected ? "CONNECTED" : st.status}
                        label={
                          st.already_connected
                            ? `Terhubung (${st.connected_store_code || "Aktif"})`
                            : st.status
                        }
                      />
                    </label>
                  );
                })}
              </div>
            )}
          </div>

          <button
            type="submit"
            disabled={connectingLoopa || !loopaConfig?.configured || loopaStores.length === 0}
            className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-[#7C3AED] font-semibold text-white hover:bg-[#6D28D9] disabled:opacity-60"
          >
            <Plug className="h-4 w-4" />
            <span>{connectingLoopa ? "Menghubungkan & Menyinkronkan Loopa..." : "Connect & Sync Loopa Store"}</span>
          </button>
        </form>
      </DetailDrawer>

      {/* Channel Account Detail & Lifecycle Drawer */}
      <DetailDrawer
        open={!!vaultTarget}
        onClose={() => setVaultTarget(null)}
        title={vaultTarget ? `${vaultTarget.shop_name}` : ""}
        subtitle={vaultTarget ? `${vaultTarget.channel_name} · ${vaultTarget.account_identifier}` : ""}
        badge={vaultTarget && <EnterpriseStatusBadge status={vaultTarget.connection_status} />}
      >
        {vaultTarget && (
          <div className="space-y-4">
            <div className="rounded-xl border border-[#CCE4FF] bg-[#E6F2FF] p-3.5 text-[12.5px] text-[#003D80]">
              Access Token dan Refresh Token disimpan terenkripsi dengan <strong>AEAD AES-256-GCM</strong> di{" "}
              <code>integration_credentials</code> dan tidak pernah dikirim ke browser.
            </div>

            {canWrite && (
              <button
                type="button"
                onClick={() => openRename(vaultTarget)}
                className="inline-flex h-9 w-full items-center justify-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white text-[12.5px] font-semibold text-[#1E293B] hover:bg-[#F8FAFC]"
              >
                <Pencil className="h-3.5 w-3.5 text-[#007AFF]" />
                <span>Edit Nama / Pindah Store</span>
              </button>
            )}

            <div className="space-y-2 rounded-xl border border-[#E6ECF5] p-3.5 text-[12.5px]">
              <div className="flex justify-between">
                <span className="text-[#64748B]">Owning Store</span>
                <strong className="font-mono text-[#0F172A]">
                  {vaultTarget.seller_store_code} — {vaultTarget.seller_store_name}
                </strong>
              </div>
              <div className="flex justify-between">
                <span className="text-[#64748B]">External Shop ID</span>
                <strong className="font-mono text-[#0F172A]">{vaultTarget.external_shop_id}</strong>
              </div>
              <div className="flex justify-between">
                <span className="text-[#64748B]">Access Token Expires</span>
                <span className="text-[#0F172A]">
                  {vaultTarget.access_expires_at
                    ? new Date(vaultTarget.access_expires_at).toLocaleString("id-ID")
                    : "—"}
                </span>
              </div>
              <div className="flex justify-between">
                <span className="text-[#64748B]">Refresh Token Expires</span>
                <span className="text-[#0F172A]">
                  {vaultTarget.refresh_expires_at
                    ? new Date(vaultTarget.refresh_expires_at).toLocaleString("id-ID")
                    : "—"}
                </span>
              </div>
            </div>

            {vaultTarget.granted_permissions.length > 0 && (
              <div>
                <p className="mb-1.5 text-[11.5px] font-bold text-[#475569] uppercase">Granted Shopee Scopes</p>
                <div className="flex flex-wrap gap-1.5">
                  {vaultTarget.granted_permissions.map((scope) => (
                    <span
                      key={scope}
                      className="rounded-md border border-[#E2E8F0] bg-[#F8FAFC] px-2 py-0.5 font-mono text-[11px] text-[#334155]"
                    >
                      {scope}
                    </span>
                  ))}
                </div>
              </div>
            )}

            {canWrite && vaultTarget.connection_status !== "DISCONNECTED" && (
              <div className="flex gap-2 pt-2">
                {(vaultTarget.channel_code === "SHOPEE" ||
                  vaultTarget.channel_code === "TIKTOK" ||
                  vaultTarget.channel_code === "TIKTOK_SHOP") && (
                    <button
                      type="button"
                      disabled={busyAccountId === vaultTarget.id}
                      onClick={() => void handleRefreshToken(vaultTarget)}
                      className="inline-flex h-10 flex-1 items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
                    >
                      <RefreshCw className="h-3.5 w-3.5" />
                      <span>Refresh Access Token</span>
                    </button>
                  )}
                <button
                  type="button"
                  disabled={busyAccountId === vaultTarget.id}
                  onClick={() => setDisconnectTarget(vaultTarget)}
                  className="inline-flex h-10 flex-1 items-center justify-center gap-1.5 rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-4 text-[12.5px] font-semibold text-[#B91C1C] hover:bg-[#FEE2E2] disabled:opacity-60"
                >
                  <Unlink className="h-3.5 w-3.5" />
                  <span>{tr("omnichannel.disconnectBtn")}</span>
                </button>
              </div>
            )}
            {canWrite && vaultTarget.connection_status === "DISCONNECTED" && (
              <div className="pt-2">
                <button
                  type="button"
                  onClick={() => {
                    const target = vaultTarget;
                    setVaultTarget(null);
                    handleReconnectPrompt(target);
                  }}
                  className="inline-flex h-10 w-full items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
                >
                  <Plug className="h-4 w-4" />
                  <span>{tr("omnichannel.reconnectBtn")}</span>
                </button>
              </div>
            )}
          </div>
        )}
      </DetailDrawer>

      {/* Disconnect Confirmation Modal */}
      {disconnectTarget && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4 backdrop-blur-[2px]"
          role="dialog"
          aria-modal="true"
          aria-labelledby="disconnect-modal-title"
          onClick={() => {
            if (busyAccountId !== disconnectTarget.id) setDisconnectTarget(null);
          }}
        >
          <div
            className="w-full max-w-md rounded-2xl border border-[#E2E8F0] bg-white p-5 shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-start gap-3">
              <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-[#FEF2F2] text-[#DC2626]">
                <Unlink className="h-5 w-5" />
              </div>
              <div className="min-w-0 flex-1">
                <h3 id="disconnect-modal-title" className="text-[15px] font-bold text-[#0F172A]">
                  {tr("omnichannel.disconnectConfirmTitle")}
                </h3>
                <p className="mt-1 text-[12.5px] text-[#64748B]">
                  {tr("omnichannel.disconnectConfirmDesc")}
                </p>
              </div>
            </div>

            <div className="mt-4 flex items-center gap-3 rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-3">
              <ChannelBadge
                channel={disconnectTarget.channel_name || disconnectTarget.channel_code}
                className="h-9 w-9 shrink-0 rounded-lg"
              />
              <div className="min-w-0 flex-1">
                <p className="truncate text-[13.5px] font-bold text-[#0F172A]">
                  {disconnectTarget.shop_name}
                </p>
                <p className="truncate text-[11.5px] text-[#64748B]">
                  {disconnectTarget.channel_name} ·{" "}
                  <span className="font-mono">{disconnectTarget.account_identifier}</span>
                  {disconnectTarget.seller_store_code ? ` · ${disconnectTarget.seller_store_code}` : ""}
                </p>
              </div>
            </div>

            <ul className="mt-3.5 space-y-1.5 rounded-xl border border-[#FEE2E2] bg-[#FEF2F2]/60 p-3 text-[12px] text-[#7F1D1D]">
              <li className="flex items-start gap-2">
                <span className="mt-1 h-1.5 w-1.5 shrink-0 rounded-full bg-[#DC2626]" />
                <span>{tr("omnichannel.disconnectBullet1")}</span>
              </li>
              <li className="flex items-start gap-2">
                <span className="mt-1 h-1.5 w-1.5 shrink-0 rounded-full bg-[#DC2626]" />
                <span>{tr("omnichannel.disconnectBullet2")}</span>
              </li>
              <li className="flex items-start gap-2 text-[#334155]">
                <span className="mt-1 h-1.5 w-1.5 shrink-0 rounded-full bg-[#059669]" />
                <span>{tr("omnichannel.disconnectBullet3")}</span>
              </li>
            </ul>

            <div className="mt-5 flex items-center justify-end gap-2">
              <button
                type="button"
                disabled={busyAccountId === disconnectTarget.id}
                onClick={() => setDisconnectTarget(null)}
                className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-4 text-[12.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC] disabled:opacity-50"
              >
                {tr("omnichannel.disconnectCancelBtn")}
              </button>
              <button
                type="button"
                disabled={busyAccountId === disconnectTarget.id}
                onClick={() => void handleDisconnect(disconnectTarget)}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#DC2626] px-4 text-[12.5px] font-semibold text-white hover:bg-[#B91C1C] disabled:opacity-60"
              >
                <Unlink className="h-3.5 w-3.5" />
                <span>
                  {busyAccountId === disconnectTarget.id
                    ? tr("omnichannel.disconnectingBtn")
                    : tr("omnichannel.disconnectConfirmBtn")}
                </span>
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Rename Channel Account Drawer */}
      <DetailDrawer
        open={!!renameTarget}
        onClose={() => !renaming && setRenameTarget(null)}
        title="Edit Channel Account"
        subtitle={renameTarget ? `${renameTarget.channel_name} · ${renameTarget.seller_store_code}` : ""}
      >
        {renameTarget && (
          <form onSubmit={handleRename} className="space-y-4">
            <div>
              <label htmlFor="ca-rename" className="mb-1 block text-[12px] font-semibold text-[#0F172A]">
                Nama Channel Account *
              </label>
              <input
                id="ca-rename"
                autoFocus
                maxLength={200}
                value={renameValue}
                onChange={(e) => setRenameValue(e.target.value)}
                placeholder="Contoh: Diamonic Official Shopee"
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] focus:border-[#007AFF] focus:outline-none"
              />
              <p className="mt-1 text-[11.5px] text-[#64748B]">
                Nama ini tampil di PROViO (Orders, Insight, SKU Mapping). Nama toko di marketplace tidak ikut
                berubah, dan nama ini tetap dipakai walaupun akun di-connect ulang.
              </p>
            </div>

            <div>
              <label htmlFor="ca-store" className="mb-1 block text-[12px] font-semibold text-[#0F172A]">
                Owning Store (Seller Store)
              </label>
              <select
                id="ca-store"
                value={moveStoreId}
                onChange={(e) => setMoveStoreId(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] focus:border-[#007AFF] focus:outline-none"
              >
                {!visibleStores.some((st) => st.id === renameTarget.seller_store_id) && renameTarget.seller_store_id && (
                  <option value={renameTarget.seller_store_id}>
                    {renameTarget.seller_store_code} — {renameTarget.seller_store_name}
                  </option>
                )}
                {visibleStores.map((st) => {
                  const others = accounts.filter(
                    (a) => a.seller_store_id === st.id && a.id !== renameTarget.id && a.connection_status !== "DISCONNECTED",
                  );
                  return (
                    <option key={st.id} value={st.id}>
                      {st.storeCode} — {st.storeName}
                      {others.length > 0 ? ` (${others.map((a) => `${a.channel_name}: ${a.shop_name}`).join(", ")})` : ""}
                    </option>
                  );
                })}
              </select>
              {moveStoreId && moveStoreId !== renameTarget.seller_store_id ? (
                <p className="mt-1.5 rounded-lg border border-[#FDE68A] bg-[#FFFBEB] px-2.5 py-2 text-[11.5px] text-[#92400E]">
                  Akun ini beserta order yang sudah tersinkron akan dipindah ke store tujuan. Token & Shop ID tidak
                  berubah, dan stok tetap memakai stok pusat seller (tidak ikut dipindah). Sync berikutnya otomatis
                  masuk ke store baru.
                </p>
              ) : (
                <p className="mt-1 text-[11.5px] text-[#64748B]">
                  Kelompokkan akun Shopee, TikTok Shop &amp; Shopify dari brand yang sama dalam satu Store agar order dan laporannya
                  menyatu.
                </p>
              )}
            </div>

            <div className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-3.5">
              <p className="mb-2 flex items-center gap-1.5 text-[11.5px] font-bold text-[#475569] uppercase">
                <Lock className="h-3 w-3" /> External Shop Identity
              </p>
              <div className="space-y-1.5 text-[12.5px]">
                <div className="flex justify-between gap-3">
                  <span className="text-[#64748B]">Channel</span>
                  <strong className="text-[#0F172A]">{renameTarget.channel_name}</strong>
                </div>
                <div className="flex justify-between gap-3">
                  <span className="text-[#64748B]">External Shop ID</span>
                  <strong className="font-mono text-[#0F172A]">{renameTarget.external_shop_id}</strong>
                </div>
                <div className="flex justify-between gap-3">
                  <span className="text-[#64748B]">Account Identifier</span>
                  <strong className="font-mono text-[#0F172A]">{renameTarget.account_identifier}</strong>
                </div>
              </div>
              <p className="mt-2 text-[11.5px] text-[#64748B]">
                ID ini diberikan {renameTarget.channel_name} saat otorisasi dan dipakai untuk menandatangani setiap
                panggilan API, jadi tidak bisa diubah manual. Untuk memakai toko lain, hubungkan akun baru lewat Connect.
              </p>
            </div>

            <div className="flex w-full gap-2">
              <button
                type="button"
                disabled={renaming}
                onClick={() => setRenameTarget(null)}
                className="h-10 min-w-0 flex-1 rounded-xl border border-[#DCE3EE] bg-white px-4 text-[12.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC] disabled:opacity-60"
              >
                Batal
              </button>
              <button
                type="submit"
                disabled={renaming || !renameValue.trim()}
                className="h-10 min-w-0 flex-1 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
              >
                {renaming ? "Menyimpan..." : "Simpan Perubahan"}
              </button>
            </div>
          </form>
        )}
      </DetailDrawer>

      {/* TikTok Shop Partner Center Config Drawer */}
      <DetailDrawer
        open={tiktokConfigDrawerOpen}
        onClose={() => {
          setTiktokConfigDrawerOpen(false);
          setConnectAfterTiktokCfg(false);
        }}
        title="Konfigurasi TikTok Shop Partner Center"
        subtitle="Simpan App Key dan App Secret terenkripsi AES-256-GCM di PostgreSQL"
      >
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            setSavingTiktokCfg(true);
            try {
              await api<TikTokConfigStatus>("/integrations/tiktok/config", {
                method: "PUT",
                body: {
                  app_key: tiktokAppKeyInput.trim(),
                  app_secret: tiktokAppSecretInput.trim(),
                  service_id: tiktokServiceIdInput.trim(),
                  api_base_url: tiktokBaseUrlInput.trim(),
                  oauth_callback_url: tiktokCallbackUrlInput.trim(),
                },
              });
              await queryClient.invalidateQueries({ queryKey: ["tiktok-config"] });
              setTiktokConfigDrawerOpen(false);
              if (connectAfterTiktokCfg) {
                setConnectAfterTiktokCfg(false);
                openTiktokConnectDrawer();
              }
              setToast({ tone: "ok", msg: t("App Key & App Secret TikTok Shop tersimpan.", "TikTok Shop App Key & App Secret saved.") });
            } catch (err) {
              setToast({ tone: "err", msg: errorMessage(err) });
            } finally {
              setSavingTiktokCfg(false);
            }
          }}
          className="space-y-4"
        >
          <div>
            <label className="mb-1 block text-[12px] font-semibold">App Key *</label>
            <input
              required
              value={tiktokAppKeyInput}
              onChange={(e) => setTiktokAppKeyInput(e.target.value)}
              placeholder="Contoh: 6a1b2c3d4e5f"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px]"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">
              App Secret {tiktokConfigQuery.data?.app_secret_configured ? "(kosongkan untuk pertahankan yang ada)" : "*"}
            </label>
            <input
              type="password"
              required={!tiktokConfigQuery.data?.app_secret_configured}
              value={tiktokAppSecretInput}
              onChange={(e) => setTiktokAppSecretInput(e.target.value)}
              placeholder="Masukkan App Secret dari TikTok Shop Partner Center"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px]"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Service ID (Opsional, untuk Public App)</label>
            <input
              value={tiktokServiceIdInput}
              onChange={(e) => setTiktokServiceIdInput(e.target.value)}
              placeholder="Kosongkan jika memakai App Key langsung"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px]"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">OAuth Callback URL</label>
            <input
              type="url"
              value={tiktokCallbackUrlInput}
              onChange={(e) => setTiktokCallbackUrlInput(e.target.value)}
              placeholder="https://api.provio.co.id/api/v1/integrations/tiktok/callback"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[12px]"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">API Base URL</label>
            <input
              type="url"
              value={tiktokBaseUrlInput}
              onChange={(e) => setTiktokBaseUrlInput(e.target.value)}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[12px]"
            />
          </div>
          <div className="flex gap-2 pt-2">
            <button
              type="button"
              onClick={() => setTiktokConfigDrawerOpen(false)}
              className="h-10 flex-1 rounded-xl border border-[#DCE3EE] bg-white text-[12.5px] font-semibold text-[#334155]"
            >
              Batal
            </button>
            <button
              type="submit"
              disabled={savingTiktokCfg}
              className="h-10 flex-1 rounded-xl bg-[#007AFF] text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
            >
              {savingTiktokCfg ? "Menyimpan..." : "Simpan Konfigurasi"}
            </button>
          </div>
        </form>
      </DetailDrawer>

      {/* Connect TikTok Shop OAuth Drawer */}
      <DetailDrawer
        open={tiktokConnectOpen}
        onClose={() => setTiktokConnectOpen(false)}
        title="Connect TikTok Shop (OAuth 2.0)"
        subtitle="Pilih Seller Store tujuan lalu otorisasi toko melalui TikTok Shop Partner Center"
      >
        <div className="space-y-4">
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Seller Store Tujuan *</label>
            <select
              value={tiktokConnectStoreId}
              onChange={(e) => setTiktokConnectStoreId(e.target.value)}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
            >
              {visibleStores.map((st) => (
                <option key={st.id} value={st.id}>
                  {st.storeCode} — {st.storeName} ({st.marketplaces.length}/{st.maxMarketplaceConnections} kanal)
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Redirect URL</label>
            <input
              type="url"
              value={tiktokRedirectUrl}
              onChange={(e) => setTiktokRedirectUrl(e.target.value)}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[12px]"
            />
          </div>
          <button
            type="button"
            disabled={startingTiktokOAuth || !tiktokConnectStoreId}
            onClick={async () => {
              setStartingTiktokOAuth(true);
              try {
                const res = await api<{ authorization_url: string }>("/integrations/tiktok/authorize", {
                  method: "POST",
                  body: {
                    seller_store_id: tiktokConnectStoreId,
                    return_path: "/integrations",
                    redirect_url: ownCallbackUrl(tiktokRedirectUrl, "tiktok"),
                  },
                });
                window.location.assign(res.authorization_url);
              } catch (err) {
                setToast({ tone: "err", msg: errorMessage(err) });
                setStartingTiktokOAuth(false);
              }
            }}
            className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-[#0F172A] px-4 text-[13px] font-semibold text-white hover:bg-[#1E293B] disabled:opacity-60"
          >
            <ExternalLink className="h-4 w-4" />
            <span>{startingTiktokOAuth ? "Mengarahkan..." : "Lanjutkan ke Otorisasi TikTok Shop"}</span>
          </button>

          <div className="border-t border-[#E2E8F0] pt-4">
            <p className="text-[12px] font-semibold text-[#334155]">Atau tukar Authorization Code secara manual:</p>
            <div className="mt-2 flex gap-2">
              <input
                value={tiktokManualCode}
                onChange={(e) => setTiktokManualCode(e.target.value)}
                placeholder="Tempel code dari callback URL"
                className="h-9 flex-1 rounded-lg border border-[#CBD5E1] bg-white px-3 font-mono text-[12px]"
              />
              <button
                type="button"
                disabled={exchangingTiktok || !tiktokManualCode.trim() || !tiktokConnectStoreId}
                onClick={async () => {
                  setExchangingTiktok(true);
                  try {
                    await api("/integrations/tiktok/exchange", {
                      method: "POST",
                      body: {
                        seller_store_id: tiktokConnectStoreId,
                        code: tiktokManualCode.trim(),
                      },
                    });
                    await refreshStores();
                    await queryClient.invalidateQueries({ queryKey: ["channel-accounts"] });
                    setTiktokConnectOpen(false);
                    setToast({ tone: "ok", msg: "Toko TikTok Shop berhasil dihubungkan!" });
                  } catch (err) {
                    setToast({ tone: "err", msg: errorMessage(err) });
                  } finally {
                    setExchangingTiktok(false);
                  }
                }}
                className="h-9 rounded-lg bg-[#007AFF] px-3 text-[12px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
              >
                {exchangingTiktok ? "Memproses..." : "Tukar Code"}
              </button>
            </div>
          </div>
        </div>
      </DetailDrawer>

      {/* Shopify Partner App (OAuth 2.0 & Webhook) Config Drawer */}
      <DetailDrawer
        open={shopifyConfigDrawerOpen}
        onClose={() => setShopifyConfigDrawerOpen(false)}
        title="Konfigurasi Shopify Partner App (OAuth 2.0 & Webhook)"
        subtitle="Opsional jika menggunakan Custom App Token (shpat_...). Client Secret disimpan terenkripsi AES-256-GCM."
      >
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            setSavingShopifyCfg(true);
            try {
              await api<ShopifyConfigStatus>("/integrations/shopify/config", {
                method: "PUT",
                body: {
                  client_id: shopifyClientIdInput.trim(),
                  client_secret: shopifyClientSecretInput.trim(),
                  scopes: shopifyScopesInput.trim(),
                  api_version: shopifyApiVersionInput.trim() || "2024-10",
                  oauth_callback_url: shopifyCallbackUrlInput.trim(),
                },
              });
              await queryClient.invalidateQueries({ queryKey: ["shopify-config"] });
              setShopifyClientSecretInput("");
              setShopifyConfigDrawerOpen(false);
              if (connectAfterShopifyCfg) {
                setConnectAfterShopifyCfg(false);
                openShopifyConnectDrawer();
              }
              setToast({ tone: "ok", msg: t("Pengaturan aplikasi Shopify tersimpan.", "Shopify app settings saved.") });
            } catch (err) {
              setToast({ tone: "err", msg: errorMessage(err) });
            } finally {
              setSavingShopifyCfg(false);
            }
          }}
          className="space-y-4"
        >
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Client ID (API Key) *</label>
            <input
              required
              value={shopifyClientIdInput}
              onChange={(e) => setShopifyClientIdInput(e.target.value)}
              placeholder="Contoh: a1b2c3d4e5f67890abcdef1234567890"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px]"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">
              Client Secret {shopifyConfigQuery.data?.client_secret_configured ? "(kosongkan untuk pertahankan yang ada)" : "*"}
            </label>
            <input
              type="password"
              required={!shopifyConfigQuery.data?.client_secret_configured}
              value={shopifyClientSecretInput}
              onChange={(e) => setShopifyClientSecretInput(e.target.value)}
              placeholder="shpss_..."
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px]"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Admin API Scopes</label>
            <input
              value={shopifyScopesInput}
              onChange={(e) => setShopifyScopesInput(e.target.value)}
              placeholder="read_products,write_products,read_inventory,write_inventory,read_orders,read_locations"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[12px]"
            />
          </div>
          <div className="grid grid-cols-2 gap-2.5">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">API Version</label>
              <input
                value={shopifyApiVersionInput}
                onChange={(e) => setShopifyApiVersionInput(e.target.value)}
                placeholder="2024-10"
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[12.5px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Webhook Path</label>
              <input
                readOnly
                value="/api/v1/webhooks/shopify"
                className="h-10 w-full rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] px-3 font-mono text-[12px] text-[#64748B]"
              />
            </div>
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">OAuth Callback URL</label>
            <input
              type="url"
              value={shopifyCallbackUrlInput}
              onChange={(e) => setShopifyCallbackUrlInput(e.target.value)}
              placeholder="https://provio.co.id/api/v1/integrations/shopify/callback"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[12px]"
            />
          </div>
          <div className="flex gap-2 pt-2">
            <button
              type="button"
              onClick={() => setShopifyConfigDrawerOpen(false)}
              className="h-10 flex-1 rounded-xl border border-[#DCE3EE] bg-white text-[12.5px] font-semibold text-[#334155]"
            >
              Batal
            </button>
            <button
              type="submit"
              disabled={savingShopifyCfg}
              className="h-10 flex-1 rounded-xl bg-[#5E8E3E] text-[12.5px] font-semibold text-white hover:bg-[#4E7A32] disabled:opacity-60"
            >
              {savingShopifyCfg ? "Menyimpan..." : "Simpan Konfigurasi"}
            </button>
          </div>
        </form>
      </DetailDrawer>

      {/* Connect Shopify Store Drawer */}
      <DetailDrawer
        open={shopifyConnectOpen}
        onClose={() => setShopifyConnectOpen(false)}
        title="Connect Shopify Store"
        subtitle="Hubungkan toko *.myshopify.com melalui Custom App Token (shpat_) atau OAuth 2.0"
      >
        <div className="space-y-4">
          {/* Mode toggle */}
          <div className="grid grid-cols-2 gap-1.5 rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] p-1 text-[12px] font-semibold">
            <button
              type="button"
              onClick={() => setShopifyConnectMode("CUSTOM_APP")}
              className={cn(
                "rounded-lg py-2 transition cursor-pointer",
                shopifyConnectMode === "CUSTOM_APP"
                  ? "bg-[#5E8E3E] text-white shadow-2xs"
                  : "text-[#475569] hover:text-[#0F172A]",
              )}
            >
              Custom App Token (Instan)
            </button>
            <button
              type="button"
              onClick={() => setShopifyConnectMode("OAUTH")}
              className={cn(
                "rounded-lg py-2 transition cursor-pointer",
                shopifyConnectMode === "OAUTH"
                  ? "bg-[#5E8E3E] text-white shadow-2xs"
                  : "text-[#475569] hover:text-[#0F172A]",
              )}
            >
              OAuth 2.0 (Partner App)
            </button>
          </div>

          <div>
            <label className="mb-1 block text-[12px] font-semibold">Seller Store Tujuan *</label>
            <select
              value={shopifyConnectStoreId}
              onChange={(e) => setShopifyConnectStoreId(e.target.value)}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
            >
              {visibleStores.map((st) => (
                <option key={st.id} value={st.id}>
                  {st.storeCode} — {st.storeName} ({st.marketplaces.length}/{st.maxMarketplaceConnections} kanal)
                </option>
              ))}
              <option value={NEW_STORE}>+ Buat Seller Store Baru...</option>
            </select>
          </div>

          {(shopifyConnectStoreId === NEW_STORE || visibleStores.length === 0) && (
            <div className="grid grid-cols-2 gap-2.5 rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] p-3">
              <div>
                <label className="mb-1 block text-[11.5px] font-semibold">Kode Store *</label>
                <input
                  value={inlineStoreCode}
                  onChange={(e) => setInlineStoreCode(e.target.value.toUpperCase())}
                  placeholder={nextStoreCode(me.merchant_id, allStores.map((s) => s.storeCode))}
                  className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-2.5 font-mono text-[12.5px]"
                />
              </div>
              <div>
                <label className="mb-1 block text-[11.5px] font-semibold">Nama Store *</label>
                <input
                  value={inlineStoreName}
                  onChange={(e) => setInlineStoreName(e.target.value)}
                  placeholder="Nama Brand / Toko"
                  className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-[12.5px]"
                />
              </div>
            </div>
          )}

          <div>
            <label className="mb-1 block text-[12px] font-semibold">Domain Toko Shopify *</label>
            <input
              value={shopifyShopDomain}
              onChange={(e) => setShopifyShopDomain(e.target.value)}
              placeholder="namatoko.myshopify.com"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px]"
            />
            <p className="mt-1 text-[11px] text-[#64748B]">
              Masukkan subdomain Shopify resmi (contoh: <code>brand-anda.myshopify.com</code>).
            </p>
          </div>

          {shopifyConnectMode === "CUSTOM_APP" ? (
            <form
              onSubmit={async (e) => {
                e.preventDefault();
                setConnectingShopify(true);
                try {
                  let targetStoreId =
                    shopifyConnectStoreId === NEW_STORE || visibleStores.length === 0
                      ? ""
                      : shopifyConnectStoreId;
                  if (!targetStoreId) {
                    if (!inlineStoreCode.trim() || !inlineStoreName.trim()) {
                      setToast({ tone: "err", msg: "Isi Kode Store dan Nama Store baru terlebih dahulu." });
                      return;
                    }
                    const created = await createSellerStoreAsync({
                      storeCode: inlineStoreCode,
                      storeName: inlineStoreName,
                      brandFocus: "General",
                      primaryWarehouse: "",
                      inventoryMode: "CENTRALIZED",
                      maxMarketplaceConnections: 15,
                    });
                    if (!created.ok || !created.store) {
                      setToast({ tone: "err", msg: created.error ?? "Gagal membuat Seller Store." });
                      return;
                    }
                    targetStoreId = created.store.id;
                  }

                  const acc = await api<ApiChannelAccount>("/integrations/shopify/connect", {
                    method: "POST",
                    body: {
                      seller_store_id: targetStoreId,
                      shop_domain: shopifyShopDomain.trim(),
                      access_token: shopifyAccessToken.trim(),
                    },
                  });
                  await refreshStores();
                  await queryClient.invalidateQueries({ queryKey: ["channel-accounts"] });
                  await queryClient.invalidateQueries({ queryKey: ["sync-hub-dashboard"] });
                  setShopifyAccessToken("");
                  setShopifyConnectOpen(false);
                  setActiveIntegrationTab("SHOPIFY");
                  setToast({
                    tone: "ok",
                    msg: `Toko Shopify "${acc.shop_name}" (${acc.account_identifier}) berhasil diverifikasi & dihubungkan!`,
                  });
                } catch (err) {
                  setToast({ tone: "err", msg: errorMessage(err) });
                } finally {
                  setConnectingShopify(false);
                }
              }}
              className="space-y-4"
            >
              <div>
                <label className="mb-1 block text-[12px] font-semibold">
                  Admin API Access Token (<code>shpat_...</code>) *
                </label>
                <div className="relative">
                  <input
                    type={showShopifyToken ? "text" : "password"}
                    required
                    value={shopifyAccessToken}
                    onChange={(e) => setShopifyAccessToken(e.target.value)}
                    placeholder="shpat_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"
                    className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white pr-10 pl-3 font-mono text-[12.5px]"
                  />
                  <button
                    type="button"
                    onClick={() => setShowShopifyToken((v) => !v)}
                    aria-label={showShopifyToken ? "Sembunyikan token" : "Tampilkan token"}
                    className="absolute top-1/2 right-2.5 -translate-y-1/2 rounded p-1 text-[#64748B] hover:text-[#0F172A]"
                  >
                    {showShopifyToken ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                  </button>
                </div>
              </div>

              <div className="rounded-xl border border-[#DCFCE7] bg-[#F0FDF4]/80 p-3 text-[11.5px] leading-relaxed text-[#14532D]">
                <p className="font-bold">Cara mendapatkan Admin API Access Token di Shopify:</p>
                <ol className="mt-1 list-decimal space-y-0.5 pl-4">
                  <li>Buka <strong>Shopify Admin → Settings → Apps and sales channels → Develop apps</strong>.</li>
                  <li>Klik <strong>Create an app</strong>, lalu aktifkan Admin API scopes: <code>read_products</code>, <code>write_products</code>, <code>read_inventory</code>, <code>write_inventory</code>, <code>read_orders</code>, <code>read_locations</code>.</li>
                  <li>Klik <strong>Install app</strong> dan salin <strong>Admin API access token</strong> (<code>shpat_...</code>).</li>
                </ol>
              </div>

              <button
                type="submit"
                disabled={connectingShopify || !shopifyShopDomain.trim() || !shopifyAccessToken.trim()}
                className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-[#5E8E3E] px-4 text-[13px] font-semibold text-white hover:bg-[#4E7A32] disabled:opacity-60"
              >
                <Plug className="h-4 w-4" />
                <span>{connectingShopify ? "Memverifikasi ke Shopify..." : "Verifikasi & Hubungkan Toko Shopify"}</span>
              </button>
            </form>
          ) : (
            <div className="space-y-4">
              <div>
                <label className="mb-1 block text-[12px] font-semibold">Redirect URL</label>
                <input
                  type="url"
                  value={shopifyRedirectUrl}
                  onChange={(e) => setShopifyRedirectUrl(e.target.value)}
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[12px]"
                />
              </div>
              <button
                type="button"
                disabled={startingShopifyOAuth || !shopifyShopDomain.trim()}
                onClick={async () => {
                  setStartingShopifyOAuth(true);
                  try {
                    let targetStoreId =
                      shopifyConnectStoreId === NEW_STORE || visibleStores.length === 0
                        ? ""
                        : shopifyConnectStoreId;
                    if (!targetStoreId) {
                      if (!inlineStoreCode.trim() || !inlineStoreName.trim()) {
                        setToast({ tone: "err", msg: "Isi Kode Store dan Nama Store baru terlebih dahulu." });
                        setStartingShopifyOAuth(false);
                        return;
                      }
                      const created = await createSellerStoreAsync({
                        storeCode: inlineStoreCode,
                        storeName: inlineStoreName,
                        brandFocus: "General",
                        primaryWarehouse: "",
                        inventoryMode: "CENTRALIZED",
                        maxMarketplaceConnections: 15,
                      });
                      if (!created.ok || !created.store) {
                        setToast({ tone: "err", msg: created.error ?? "Gagal membuat Seller Store." });
                        setStartingShopifyOAuth(false);
                        return;
                      }
                      targetStoreId = created.store.id;
                    }
                    const res = await api<{ authorization_url: string }>("/integrations/shopify/authorize", {
                      method: "POST",
                      body: {
                        seller_store_id: targetStoreId,
                        shop_domain: shopifyShopDomain.trim(),
                        return_path: "/integrations",
                        redirect_url: ownCallbackUrl(shopifyRedirectUrl, "shopify"),
                      },
                    });
                    window.location.assign(res.authorization_url);
                  } catch (err) {
                    setToast({ tone: "err", msg: errorMessage(err) });
                    setStartingShopifyOAuth(false);
                  }
                }}
                className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-[#5E8E3E] px-4 text-[13px] font-semibold text-white hover:bg-[#4E7A32] disabled:opacity-60"
              >
                <ExternalLink className="h-4 w-4" />
                <span>{startingShopifyOAuth ? "Mengarahkan ke Shopify..." : "Lanjutkan Otorisasi OAuth Shopify"}</span>
              </button>

              <div className="border-t border-[#E2E8F0] pt-4">
                <p className="text-[12px] font-semibold text-[#334155]">Atau tukar Authorization Code secara manual:</p>
                <div className="mt-2 flex gap-2">
                  <input
                    value={shopifyManualCode}
                    onChange={(e) => setShopifyManualCode(e.target.value)}
                    placeholder="Tempel code dari callback URL Shopify"
                    className="h-9 flex-1 rounded-lg border border-[#CBD5E1] bg-white px-3 font-mono text-[12px]"
                  />
                  <button
                    type="button"
                    disabled={
                      exchangingShopify ||
                      !shopifyManualCode.trim() ||
                      !shopifyShopDomain.trim() ||
                      !shopifyConnectStoreId ||
                      shopifyConnectStoreId === NEW_STORE
                    }
                    onClick={async () => {
                      setExchangingShopify(true);
                      try {
                        const acc = await api<ApiChannelAccount>("/integrations/shopify/exchange", {
                          method: "POST",
                          body: {
                            seller_store_id: shopifyConnectStoreId,
                            shop_domain: shopifyShopDomain.trim(),
                            code: shopifyManualCode.trim(),
                          },
                        });
                        await refreshStores();
                        await queryClient.invalidateQueries({ queryKey: ["channel-accounts"] });
                        setShopifyConnectOpen(false);
                        setActiveIntegrationTab("SHOPIFY");
                        setToast({ tone: "ok", msg: `Toko Shopify "${acc.shop_name}" berhasil dihubungkan!` });
                      } catch (err) {
                        setToast({ tone: "err", msg: errorMessage(err) });
                      } finally {
                        setExchangingShopify(false);
                      }
                    }}
                    className="h-9 rounded-lg bg-[#007AFF] px-3 text-[12px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
                  >
                    {exchangingShopify ? "Memproses..." : "Tukar Code"}
                  </button>
                </div>
              </div>
            </div>
          )}
        </div>
      </DetailDrawer>
    </div>
  );
}
