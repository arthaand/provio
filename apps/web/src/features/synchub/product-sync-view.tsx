"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowLeftRight,
  ArrowRight,
  Store,
  CheckSquare,
  Copy,
  Eye,
  Pause,
  Play,
  RefreshCw,
  Search,
  Square,
  XCircle,
} from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { ProvioAppIcon } from "@/components/brand/provio";
import {
  DetailDrawer,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import {
  formatRouteLabel,
  PRODUCT_SYNC_FIELDS,
  PRODUCT_SYNC_ROUTES,
  type ProductSyncPreviewResponse,
  type ProductSyncRoutePattern,
  type SyncableProductRow,
  type SyncJobSummary,
} from "@/features/synchub/types";
import { api, errorMessage } from "@/lib/api/client";
import { useCan, useSession } from "@/lib/auth/session";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { type ApiChannelAccount, useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

const STORE_KEY = "provio_sync_store";
const SHOW_LOOPA_SYNC = false;

const SYNC_ENDPOINTS: Array<{ code: string; label: string; channelBadge?: string }> = [
  { code: "SHOPEE", label: "Shopee", channelBadge: "Shopee" },
  { code: "PROVIO", label: "PROViO Master" },
  { code: "TIKTOK_SHOP", label: "TikTok Shop", channelBadge: "TikTok Shop" },
  { code: "SHOPIFY", label: "Shopify", channelBadge: "Shopify" },
  { code: "TOKOPEDIA", label: "Tokopedia", channelBadge: "Tokopedia" },
  ...(SHOW_LOOPA_SYNC ? [{ code: "LOOPA", label: "Loopa", channelBadge: "Loopa" }] : []),
];

const VISIBLE_SYNC_ROUTES = PRODUCT_SYNC_ROUTES.filter(
  (r) => SHOW_LOOPA_SYNC || (r.source !== "LOOPA" && r.destination !== "LOOPA"),
);

export function ProductSyncView() {
  const { tr } = useLocale();
  const me = useSession();
  const queryClient = useQueryClient();
  const canRead = useCan("catalog:read");
  const canRun = useCan("sync:run");
  const storeKey = `${STORE_KEY}:${me.merchant_id}`;

  // A. Source & Destination Selection
  const [routePattern, setRoutePattern] = useState<ProductSyncRoutePattern>("SHOPEE_TO_PROVIO");

  // 0. Store scope & cross-store Transfer/Copy mode:
  // - SINGLE: source & destination belong to the same Seller Store.
  // - TRANSFER: pick any Source Store/Account (e.g. Minio Shopee) -> Destination Store/Account (e.g. Diamonic Mall Shopee/Loopa).
  const { visibleStores, activeStore } = useSellerStores();
  const [syncMode, setSyncMode] = useState<"SINGLE" | "TRANSFER">("SINGLE");
  const [storeId, setStoreIdState] = useState<string>("");
  const [destStoreId, setDestStoreId] = useState<string>("");
  const [sourceAccountId, setSourceAccountId] = useState("");
  const [destAccountId, setDestAccountId] = useState("");
  useEffect(() => {
    let saved = "";
    try {
      saved = window.sessionStorage.getItem(storeKey) ?? "";
    } catch {
      /* storage unavailable */
    }
    const initial = saved || activeStore?.id || "";
    setStoreIdState(initial);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [storeKey]);

  // B. Synchronization Scope & Field Selection
  const [scope, setScope] = useState<"FULL" | "SELECTIVE">("SELECTIVE");
  const [selectedFields, setSelectedFields] = useState<string[]>([
    "name",
    "description",
    "images",
    "category",
    "attributes",
    "variants",
    "sku",
    "status",
  ]);

  // Selective Filters & Checkbox Selection
  const [searchQuery, setSearchQuery] = useState("");
  const [categoryFilter, setCategoryFilter] = useState("");
  const [skuFilter, setSkuFilter] = useState("");
  const [channelFilter, setChannelFilter] = useState("");
  const [selectedProductIds, setSelectedProductIds] = useState<Set<string>>(new Set());
  const [page, setPage] = useState(1);
  const pageSize = 20;

  // C & D. Preview & Active Async Job State
  const [previewOpen, setPreviewOpen] = useState(false);
  const [previewLoading, setPreviewLoading] = useState(false);
  const [previewData, setPreviewData] = useState<ProductSyncPreviewResponse | null>(null);
  const [startingSync, setStartingSync] = useState(false);
  const [activeJobId, setActiveJobId] = useState<string | null>(null);
  const [controllingJob, setControllingJob] = useState(false);
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  const accountsQuery = useQuery({
    queryKey: ["channel-accounts", "ALL"],
    queryFn: () => api<{ items: ApiChannelAccount[] }>("/integrations/channel-accounts", { query: { store_id: "" } }),
  });
  const connectedAccounts = useMemo(
    () =>
      (accountsQuery.data?.items ?? []).filter(
        (a) => a.connection_status === "CONNECTED" && (SHOW_LOOPA_SYNC || a.channel_code !== "LOOPA"),
      ),
    [accountsQuery.data],
  );
  const dbStores = useMemo(
    () => visibleStores.filter((st) => /^[0-9a-f-]{36}$/i.test(st.id)),
    [visibleStores],
  );
  const selectedStore = dbStores.find((st) => st.id === storeId) ?? null;
  const selectedDestStore = dbStores.find((st) => st.id === destStoreId) ?? null;
  const storeLabelById = useMemo(() => {
    const m = new Map<string, string>();
    for (const st of dbStores) m.set(st.id, `${st.storeCode} — ${st.storeName}`);
    return m;
  }, [dbStores]);

  function bridgeRouteFor(srcChannel?: string, dstChannel?: string): ProductSyncRoutePattern | null {
    const s = (srcChannel || "").toUpperCase();
    const d = (dstChannel || "").toUpperCase();
    if (s === "SHOPEE" && d === "SHOPEE") return "SHOPEE_TO_PROVIO_TO_SHOPEE";
    if (s === "SHOPEE" && (d === "TIKTOK" || d === "TIKTOK_SHOP")) return "SHOPEE_TO_PROVIO_TO_TIKTOK";
    if (s === "SHOPEE" && d === "SHOPIFY") return "SHOPEE_TO_PROVIO_TO_SHOPIFY";
    if (s === "SHOPEE" && d === "TOKOPEDIA") return "SHOPEE_TO_PROVIO_TO_TOKOPEDIA";
    if (SHOW_LOOPA_SYNC && s === "SHOPEE" && d === "LOOPA") return "SHOPEE_TO_PROVIO_TO_LOOPA";
    if (SHOW_LOOPA_SYNC && s === "LOOPA" && d === "SHOPEE") return "LOOPA_TO_PROVIO_TO_SHOPEE";
    if (SHOW_LOOPA_SYNC && s === "LOOPA" && d === "LOOPA") return "LOOPA_TO_PROVIO_TO_LOOPA";
    return null;
  }

  function switchSyncMode(mode: "SINGLE" | "TRANSFER") {
    setSyncMode(mode);
    setSourceAccountId("");
    setDestAccountId("");
    setSelectedProductIds(new Set());
    setPage(1);
    if (mode === "TRANSFER") {
      const src = storeId || activeStore?.id || dbStores[0]?.id || "";
      if (src !== storeId) setStoreIdState(src);
      const other = dbStores.find((st) => st.id !== src)?.id || src;
      setDestStoreId((prev) => prev || other);
      if (!routePattern.includes("_TO_PROVIO_TO_")) {
        setRoutePattern("SHOPEE_TO_PROVIO_TO_SHOPEE");
      }
    }
  }

  function setStoreId(id: string) {
    setStoreIdState(id);
    setSourceAccountId("");
    if (syncMode === "SINGLE") setDestAccountId("");
    setSelectedProductIds(new Set());
    setPage(1);
    try {
      window.sessionStorage.setItem(storeKey, id);
    } catch {
      /* storage unavailable */
    }
  }

  function handleDestStoreChange(id: string) {
    setDestStoreId(id);
    setDestAccountId("");
  }

  const selectedRouteMeta =
    VISIBLE_SYNC_ROUTES.find((r) => r.value === routePattern) ?? VISIBLE_SYNC_ROUTES[0];

  const matchesChannel = (accChannel: string, targetChannel: string) => {
    const a = accChannel.toUpperCase();
    const t = targetChannel.toUpperCase();
    if (t === "TIKTOK" || t === "TIKTOK_SHOP") return a === "TIKTOK" || a === "TIKTOK_SHOP";
    return a === t;
  };

  // Accounts per channel (SINGLE mode scopes both sides to storeId; TRANSFER mode allows any store -> any destination store).
  const transferableChannel = (ch: string) =>
    ch === "SHOPEE" ||
    ch === "TIKTOK" ||
    ch === "TIKTOK_SHOP" ||
    ch === "SHOPIFY" ||
    ch === "TOKOPEDIA" ||
    (SHOW_LOOPA_SYNC && ch === "LOOPA");
  const accountsFor = (channel: string, targetStoreId: string) =>
    connectedAccounts.filter(
      (a) => matchesChannel(a.channel_code, channel) && (!targetStoreId || a.seller_store_id === targetStoreId),
    );
  const sourceChannel = selectedRouteMeta.source !== "PROVIO" ? selectedRouteMeta.source : "";
  const destChannel = selectedRouteMeta.destination !== "PROVIO" ? selectedRouteMeta.destination : "";

  const transferSourceOptions = useMemo(
    () => connectedAccounts.filter((a) => transferableChannel(a.channel_code) && (!storeId || a.seller_store_id === storeId)),
    [connectedAccounts, storeId],
  );
  const transferDestOptions = useMemo(
    () => connectedAccounts.filter((a) => transferableChannel(a.channel_code) && (!destStoreId || a.seller_store_id === destStoreId)),
    [connectedAccounts, destStoreId],
  );

  const sourceOptions = syncMode === "TRANSFER" ? transferSourceOptions : sourceChannel ? accountsFor(sourceChannel, storeId) : [];
  const destOptions = syncMode === "TRANSFER" ? transferDestOptions : destChannel ? accountsFor(destChannel, storeId) : [];

  const effectiveSource =
    sourceAccountId && sourceOptions.some((a) => a.id === sourceAccountId)
      ? sourceAccountId
      : sourceOptions.length === 1
        ? sourceOptions[0].id
        : "";
  const effectiveDest =
    destAccountId && destOptions.some((a) => a.id === destAccountId)
      ? destAccountId
      : syncMode === "TRANSFER"
        ? (destOptions.find((a) => a.id !== effectiveSource)?.id ?? "")
        : destOptions.length === 1
          ? destOptions[0].id
          : "";

  const effectiveSourceAcc = sourceOptions.find((a) => a.id === effectiveSource) ?? null;
  const effectiveDestAcc = destOptions.find((a) => a.id === effectiveDest) ?? null;

  // Keep bridge route aligned automatically in TRANSFER mode when source/destination accounts are selected.
  useEffect(() => {
    if (syncMode !== "TRANSFER" || !effectiveSourceAcc || !effectiveDestAcc) return;
    const target = bridgeRouteFor(effectiveSourceAcc.channel_code, effectiveDestAcc.channel_code);
    if (target && target !== routePattern) {
      setRoutePattern(target);
    }
  }, [syncMode, effectiveSourceAcc, effectiveDestAcc, routePattern]);

  const productsQuery = useQuery({
    queryKey: [
      "sync-hub",
      "products",
      storeId,
      syncMode === "TRANSFER" ? effectiveSource : "",
      searchQuery,
      categoryFilter,
      skuFilter,
      channelFilter,
      page,
      pageSize,
    ],
    queryFn: () =>
      api<{ items: SyncableProductRow[]; total: number }>("/sync-hub/products", {
        query: {
          store_id: storeId,
          source_account_id: syncMode === "TRANSFER" && effectiveSource ? effectiveSource : undefined,
          q: searchQuery.trim() || undefined,
          category: categoryFilter.trim() || undefined,
          sku: skuFilter.trim() || undefined,
          channel: channelFilter.trim() || undefined,
          limit: pageSize,
          offset: (page - 1) * pageSize,
        },
      }),
    placeholderData: (prev) => prev,
    enabled: canRead,
  });

  const activeJobQuery = useQuery({
    queryKey: ["sync-hub", "job", activeJobId],
    queryFn: () => api<{ job: SyncJobSummary }>(`/sync-hub/jobs/${activeJobId}`),
    enabled: !!activeJobId,
    refetchInterval: (q) => {
      const st = q.state.data?.job?.status;
      return st === "PENDING" || st === "PROCESSING" || st === "PAUSED" ? 1500 : false;
    },
  });

  const products = useMemo(() => productsQuery.data?.items ?? [], [productsQuery.data?.items]);
  const totalFiltered = productsQuery.data?.total ?? products.length;
  const categories = useMemo(() => {
    const set = new Set<string>();
    for (const p of products) {
      if (p.category) set.add(p.category);
    }
    return Array.from(set).sort();
  }, [products]);
  const pagedProducts = products;
  const totalPages = Math.max(1, Math.ceil(totalFiltered / pageSize));
  const syncCandidateCount = scope === "FULL" ? totalFiltered : selectedProductIds.size;

  const storeIssue =
    syncMode === "TRANSFER"
      ? !effectiveSource
        ? "Pilih akun toko sumber (mis. Shopee Minio) untuk disalin produknya."
        : !effectiveDest
          ? "Pilih akun toko tujuan (mis. Shopee atau Loopa Diamonic Mall)."
          : effectiveSource === effectiveDest
            ? "Akun sumber dan akun tujuan tidak boleh sama pada mode Transfer / Copy Antar Toko."
            : ""
      : !storeId
        ? ""
        : sourceChannel && sourceOptions.length === 0
          ? `Store ${selectedStore?.storeCode ?? ""} belum punya akun ${sourceChannel} yang terhubung.`
          : destChannel && destOptions.length === 0
            ? `Store ${selectedStore?.storeCode ?? ""} belum punya akun ${destChannel} yang terhubung.`
            : sourceChannel && !effectiveSource
              ? `Pilih akun ${sourceChannel} sumber.`
              : destChannel && !effectiveDest
                ? `Pilih akun ${destChannel} tujuan.`
                : "";
  const scopeBody = {
    seller_store_id: storeId,
    source_account_id: syncMode === "TRANSFER" ? effectiveSource : storeId ? effectiveSource : "",
    dest_account_id: syncMode === "TRANSFER" ? effectiveDest : storeId ? effectiveDest : "",
  };

  function toggleField(fieldKey: string) {
    setSelectedFields((prev) =>
      prev.includes(fieldKey) ? prev.filter((k) => k !== fieldKey) : [...prev, fieldKey],
    );
  }

  function toggleProduct(id: string) {
    setSelectedProductIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  function selectAllFiltered() {
    const allSelected = products.length > 0 && products.every((p) => selectedProductIds.has(p.product_id));
    if (allSelected) {
      setSelectedProductIds(new Set());
    } else {
      setSelectedProductIds(new Set(products.map((p) => p.product_id)));
    }
  }

  async function handlePreviewSync() {
    if (storeIssue) {
      setToast({ tone: "err", msg: storeIssue });
      return;
    }
    if (selectedFields.length === 0) {
      setToast({ tone: "err", msg: "Pilih minimal satu field data produk yang ingin disinkronkan." });
      return;
    }
    if (scope === "SELECTIVE" && selectedProductIds.size === 0) {
      setToast({ tone: "err", msg: "Pilih minimal satu produk pada mode Selective Product Synchronization." });
      return;
    }
    setPreviewLoading(true);
    try {
      const res = await api<ProductSyncPreviewResponse>("/sync-hub/products/preview", {
        method: "POST",
        body: {
          route_pattern: routePattern,
          scope,
          selected_fields: selectedFields,
          product_ids: scope === "SELECTIVE" ? Array.from(selectedProductIds) : [],
          category_filter: categoryFilter,
          search_query: searchQuery,
          ...scopeBody,
        },
      });
      setPreviewData(res);
      setPreviewOpen(true);
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setPreviewLoading(false);
    }
  }

  async function handleStartSync() {
    if (storeIssue) {
      setToast({ tone: "err", msg: storeIssue });
      return;
    }
    if (selectedFields.length === 0) {
      setToast({ tone: "err", msg: "Pilih minimal satu field data produk yang ingin disinkronkan." });
      return;
    }
    if (scope === "SELECTIVE" && selectedProductIds.size === 0) {
      setToast({ tone: "err", msg: "Pilih minimal satu produk terlebih dahulu." });
      return;
    }
    setStartingSync(true);
    try {
      const idemKey = `prod-sync-${routePattern}-${scope}-${storeId || "ALL"}-${effectiveDest || "D"}-${Date.now()}`;
      const job = await api<SyncJobSummary>("/sync-hub/products/sync", {
        method: "POST",
        body: {
          route_pattern: routePattern,
          scope,
          selected_fields: selectedFields,
          product_ids: scope === "SELECTIVE" ? Array.from(selectedProductIds) : [],
          category_filter: categoryFilter,
          search_query: searchQuery,
          idempotency_key: idemKey,
          ...scopeBody,
        },
      });
      setActiveJobId(job.id);
      setPreviewOpen(false);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["sync-hub", "dashboard"] }),
        queryClient.invalidateQueries({ queryKey: ["sync-hub", "jobs"] }),
      ]);
      const targetScopeLabel =
        syncMode === "TRANSFER" && effectiveSourceAcc && effectiveDestAcc
          ? ` dari ${effectiveSourceAcc.shop_name} (${effectiveSourceAcc.channel_code}) ke ${effectiveDestAcc.shop_name} (${effectiveDestAcc.channel_code})`
          : selectedStore
            ? ` di Store ${selectedStore.storeCode} — ${selectedStore.storeName}`
            : " (semua store)";
      setToast({
        tone: "ok",
        msg: `Job ${syncMode === "TRANSFER" ? "transfer/copy produk" : "sinkronisasi produk"} (${job.id.slice(0, 8)}) berhasil masuk antrian untuk ${job.total_items} produk${targetScopeLabel}.`,
      });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setStartingSync(false);
    }
  }

  async function handleJobControl(action: "PAUSE" | "RESUME" | "CANCEL") {
    if (!activeJobId) return;
    setControllingJob(true);
    try {
      await api<SyncJobSummary>(`/sync-hub/jobs/${activeJobId}/control`, {
        method: "POST",
        body: { action },
      });
      await activeJobQuery.refetch();
      setToast({ tone: "ok", msg: `Aksi ${action} diterapkan pada job ${activeJobId.slice(0, 8)}.` });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setControllingJob(false);
    }
  }

  const liveJob = activeJobQuery.data?.job;
  const pct =
    liveJob && liveJob.total_items > 0
      ? Math.min(100, Math.round((liveJob.processed_items / liveJob.total_items) * 100))
      : 0;

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={tr("sync.prodCategory")}
        title={tr("sync.prodTitle")}
        description={tr("sync.prodDesc")}
        actions={
          <>
            <button
              type="button"
              disabled={previewLoading || syncCandidateCount === 0 || !!storeIssue}
              onClick={() => void handlePreviewSync()}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#007AFF] bg-white px-3.5 text-[12.5px] font-semibold text-[#007AFF] hover:bg-[#E6F2FF] disabled:opacity-50"
            >
              <Eye className="h-4 w-4" />
              <span>{previewLoading ? "Menyiapkan Preview..." : `Preview Sync (${formatNumber(syncCandidateCount)})`}</span>
            </button>
            {canRun && (
              <button
                type="button"
                disabled={startingSync || syncCandidateCount === 0 || !!storeIssue}
                onClick={() => void handleStartSync()}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
              >
                <Play className="h-4 w-4" />
                <span>
                  {startingSync
                    ? "Menjadwalkan Job..."
                    : syncMode === "TRANSFER"
                      ? `Copy & Sync (${formatNumber(syncCandidateCount)} Produk)`
                      : `Start Synchronization (${formatNumber(syncCandidateCount)} Produk)`}
                </span>
              </button>
            )}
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
            Tutup
          </button>
        </div>
      )}

      {/* Live Job Progress & Controls (Pause / Resume / Cancel) */}
      {liveJob && (
        <div className="rounded-2xl border border-[#B3D7FF] bg-[#E6F2FF]/60 p-5 shadow-xs">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <div className="flex items-center gap-2">
                <span className="font-mono text-[12px] font-bold text-[#007AFF]">JOB #{liveJob.id.slice(0, 8)}</span>
                <EnterpriseStatusBadge status={liveJob.status} />
                <span className="text-[12.5px] font-bold text-[#0F172A]">
                  {formatRouteLabel(liveJob.route_pattern)}
                </span>
              </div>
              <p className="mt-0.5 text-[12px] text-[#475569]">
                Eksekusi asinkron di background worker (rate-limited + retry exponential backoff).
              </p>
            </div>
            {canRun && (
              <div className="flex items-center gap-2">
                {(liveJob.status === "PROCESSING" || liveJob.status === "PENDING") && (
                  <button
                    type="button"
                    disabled={controllingJob}
                    onClick={() => void handleJobControl("PAUSE")}
                    className="inline-flex h-8 items-center gap-1 rounded-lg border border-[#CBD5E1] bg-white px-3 text-[12px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
                  >
                    <Pause className="h-3.5 w-3.5" />
                    <span>Pause</span>
                  </button>
                )}
                {liveJob.status === "PAUSED" && (
                  <button
                    type="button"
                    disabled={controllingJob}
                    onClick={() => void handleJobControl("RESUME")}
                    className="inline-flex h-8 items-center gap-1 rounded-lg bg-[#007AFF] px-3 text-[12px] font-semibold text-white hover:bg-[#0062CC]"
                  >
                    <Play className="h-3.5 w-3.5" />
                    <span>Resume</span>
                  </button>
                )}
                {(liveJob.status === "PROCESSING" ||
                  liveJob.status === "PENDING" ||
                  liveJob.status === "PAUSED") && (
                    <button
                      type="button"
                      disabled={controllingJob}
                      onClick={() => void handleJobControl("CANCEL")}
                      className="inline-flex h-8 items-center gap-1 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-3 text-[12px] font-semibold text-[#B91C1C] hover:bg-[#FEE2E2]"
                    >
                      <XCircle className="h-3.5 w-3.5" />
                      <span>Cancel</span>
                    </button>
                  )}
              </div>
            )}
          </div>

          <div className="mt-3 h-2.5 w-full overflow-hidden rounded-full bg-[#CCE4FF]">
            <div
              className="h-full rounded-full bg-[#007AFF] transition-all duration-300"
              style={{ width: `${pct}%` }}
            />
          </div>

          <div className="mt-3 grid grid-cols-2 gap-2.5 sm:grid-cols-5">
            <div className="rounded-xl bg-white p-2.5 text-center">
              <p className="text-[11px] text-[#64748B]">Total Products</p>
              <p className="font-mono text-[15px] font-extrabold text-[#0F172A]">
                {formatNumber(liveJob.total_items)}
              </p>
            </div>
            <div className="rounded-xl bg-white p-2.5 text-center">
              <p className="text-[11px] text-[#64748B]">Processed</p>
              <p className="font-mono text-[15px] font-extrabold text-[#007AFF]">
                {formatNumber(liveJob.processed_items)}
              </p>
            </div>
            <div className="rounded-xl bg-white p-2.5 text-center">
              <p className="text-[11px] text-[#64748B]">Successful</p>
              <p className="font-mono text-[15px] font-extrabold text-[#059669]">
                {formatNumber(liveJob.success_items)}
              </p>
            </div>
            <div className="rounded-xl bg-white p-2.5 text-center">
              <p className="text-[11px] text-[#64748B]">Failed</p>
              <p className="font-mono text-[15px] font-extrabold text-[#DC2626]">
                {formatNumber(liveJob.failed_items)}
              </p>
            </div>
            <div className="rounded-xl bg-white p-2.5 text-center">
              <p className="text-[11px] text-[#64748B]">Pending</p>
              <p className="font-mono text-[15px] font-extrabold text-[#D97706]">
                {formatNumber(liveJob.pending_items)}
              </p>
            </div>
          </div>
        </div>
      )}

      {/* 0. Store scope / Cross-Store Transfer & Copy */}
      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            <h2 className="flex items-center gap-1.5 text-[14.5px] font-bold text-[#0F172A]">
              {syncMode === "TRANSFER" ? (
                <Copy className="h-4 w-4 text-[#007AFF]" />
              ) : (
                <Store className="h-4 w-4 text-[#007AFF]" />
              )}{" "}
              {syncMode === "TRANSFER"
                ? "Transfer / Copy Produk Antar Toko (Cross-Store)"
                : "Toko yang Disinkronkan"}
            </h2>
            <p className="text-[12px] text-[#64748B]">
              {syncMode === "TRANSFER"
                ? "Salin produk dari satu toko ke toko berbeda (mis. Minio Shopee → Diamonic Mall Shopee atau ke Shopify / TikTok Shop)."
                : "Pilih Seller Store untuk sinkronisasi rutin di dalam satu toko, atau gunakan mode Transfer / Copy Antar Toko untuk menyalin katalog ke toko berbeda."}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <div className="inline-flex rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] p-1">
              <button
                type="button"
                onClick={() => switchSyncMode("SINGLE")}
                className={cn(
                  "rounded-lg px-3 py-1.5 text-[12px] font-bold transition",
                  syncMode === "SINGLE" ? "bg-[#007AFF] text-white" : "text-[#475569] hover:text-[#0F172A]",
                )}
              >
                1 Store
              </button>
              <button
                type="button"
                onClick={() => switchSyncMode("TRANSFER")}
                className={cn(
                  "inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-[12px] font-bold transition",
                  syncMode === "TRANSFER" ? "bg-[#007AFF] text-white" : "text-[#475569] hover:text-[#0F172A]",
                )}
              >
                <ArrowLeftRight className="h-3.5 w-3.5" />
                <span>Transfer / Copy Antar Toko</span>
              </button>
            </div>
            {syncMode === "SINGLE" && (
              <select
                aria-label="Pilih store"
                value={storeId}
                onChange={(e) => setStoreId(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] font-semibold text-[#0F172A] sm:w-[280px]"
              >
                <option value="">Semua Store (gabungan)</option>
                {dbStores.map((st) => (
                  <option key={st.id} value={st.id}>
                    {st.storeCode} — {st.storeName}
                  </option>
                ))}
              </select>
            )}
          </div>
        </div>

        {syncMode === "TRANSFER" ? (
          <div className="mt-4 grid gap-3 lg:grid-cols-[1fr_auto_1fr] lg:items-center">
            {/* Source Store + Account */}
            <div className="rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] p-3.5">
              <p className="text-[11px] font-bold tracking-wide text-[#007AFF] uppercase">
                Toko & Akun Sumber (Copy Dari)
              </p>
              <div className="mt-2 grid gap-2 sm:grid-cols-2">
                <select
                  aria-label="Pilih store sumber"
                  value={storeId}
                  onChange={(e) => setStoreId(e.target.value)}
                  className="h-9 rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-[12.5px] font-semibold text-[#0F172A]"
                >
                  <option value="">Semua Store Sumber</option>
                  {dbStores.map((st) => (
                    <option key={st.id} value={st.id}>
                      {st.storeCode} — {st.storeName}
                    </option>
                  ))}
                </select>
                <select
                  aria-label="Pilih akun sumber"
                  value={effectiveSource}
                  onChange={(e) => {
                    setSourceAccountId(e.target.value);
                    setSelectedProductIds(new Set());
                    setPage(1);
                  }}
                  className="h-9 rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-[12.5px] font-semibold text-[#0F172A]"
                >
                  <option value="">Pilih akun sumber…</option>
                  {sourceOptions.map((a) => (
                    <option key={a.id} value={a.id}>
                      [{a.channel_code}] {a.shop_name}
                      {!storeId && a.seller_store_id && storeLabelById.get(a.seller_store_id)
                        ? ` (${storeLabelById.get(a.seller_store_id)})`
                        : ""}
                    </option>
                  ))}
                </select>
              </div>
              {effectiveSourceAcc && (
                <div className="mt-2 flex items-center gap-2 text-[12px] text-[#334155]">
                  <ChannelBadge channel={effectiveSourceAcc.channel_code} className="h-4 w-4 rounded-xs" />
                  <span className="font-semibold">{effectiveSourceAcc.shop_name}</span>
                  <span className="font-mono text-[11px] text-[#64748B]">
                    {effectiveSourceAcc.external_shop_id}
                  </span>
                </div>
              )}
            </div>

            <div className="hidden items-center justify-center lg:flex">
              <div className="flex h-9 w-9 items-center justify-center rounded-full border border-[#B3D7FF] bg-[#E6F2FF] text-[#007AFF]">
                <ArrowRight className="h-4 w-4" />
              </div>
            </div>

            {/* Destination Store + Account */}
            <div className="rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] p-3.5">
              <p className="text-[11px] font-bold tracking-wide text-[#059669] uppercase">
                Toko & Akun Tujuan (Salin Ke)
              </p>
              <div className="mt-2 grid gap-2 sm:grid-cols-2">
                <select
                  aria-label="Pilih store tujuan"
                  value={destStoreId}
                  onChange={(e) => handleDestStoreChange(e.target.value)}
                  className="h-9 rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-[12.5px] font-semibold text-[#0F172A]"
                >
                  <option value="">Semua Store Tujuan</option>
                  {dbStores.map((st) => (
                    <option key={st.id} value={st.id}>
                      {st.storeCode} — {st.storeName}
                    </option>
                  ))}
                </select>
                <select
                  aria-label="Pilih akun tujuan"
                  value={effectiveDest}
                  onChange={(e) => setDestAccountId(e.target.value)}
                  className="h-9 rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-[12.5px] font-semibold text-[#0F172A]"
                >
                  <option value="">Pilih akun tujuan…</option>
                  {destOptions.map((a) => (
                    <option key={a.id} value={a.id}>
                      [{a.channel_code}] {a.shop_name}
                      {!destStoreId && a.seller_store_id && storeLabelById.get(a.seller_store_id)
                        ? ` (${storeLabelById.get(a.seller_store_id)})`
                        : ""}
                    </option>
                  ))}
                </select>
              </div>
              {effectiveDestAcc && (
                <div className="mt-2 flex items-center gap-2 text-[12px] text-[#334155]">
                  <ChannelBadge channel={effectiveDestAcc.channel_code} className="h-4 w-4 rounded-xs" />
                  <span className="font-semibold">{effectiveDestAcc.shop_name}</span>
                  <span className="font-mono text-[11px] text-[#64748B]">
                    {effectiveDestAcc.external_shop_id}
                  </span>
                  {selectedDestStore && (
                    <span className="rounded bg-[#ECFDF5] px-1.5 py-0.5 text-[10.5px] font-bold text-[#059669]">
                      {selectedDestStore.storeCode}
                    </span>
                  )}
                </div>
              )}
            </div>
          </div>
        ) : storeId ? (
          <div className="mt-3.5 grid gap-2.5 sm:grid-cols-2">
            {(
              [
                ["Akun sumber", sourceChannel, sourceOptions, effectiveSource, setSourceAccountId],
                ["Akun tujuan", destChannel, destOptions, effectiveDest, setDestAccountId],
              ] as const
            ).map(([label, channel, options, value, setter]) => (
              <div key={label} className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-3">
                <p className="text-[11px] font-bold tracking-wide text-[#64748B] uppercase">{label}</p>
                {!channel ? (
                  <p className="mt-1 text-[13px] font-semibold text-[#0F172A]">PROVIO Master</p>
                ) : options.length === 0 ? (
                  <p className="mt-1 flex items-center gap-1.5 text-[12.5px] font-semibold text-[#B45309]">
                    <AlertTriangle className="h-3.5 w-3.5" /> Belum ada akun {channel} di store ini
                  </p>
                ) : options.length === 1 ? (
                  <div className="mt-1 flex items-center gap-2">
                    <ChannelBadge channel={channel} className="h-5 w-5 rounded-md" />
                    <span className="truncate text-[13px] font-semibold text-[#0F172A]">{options[0].shop_name}</span>
                    <span className="truncate font-mono text-[11px] text-[#94A3B8]">{options[0].external_shop_id}</span>
                  </div>
                ) : (
                  <select
                    aria-label={`${label} ${channel}`}
                    value={value}
                    onChange={(e) => setter(e.target.value)}
                    className="mt-1 h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-[12.5px]"
                  >
                    <option value="">Pilih akun {channel}…</option>
                    {options.map((a) => (
                      <option key={a.id} value={a.id}>
                        {a.shop_name} · {a.external_shop_id}
                      </option>
                    ))}
                  </select>
                )}
              </div>
            ))}
          </div>
        ) : (
          <p className="mt-3 rounded-lg border border-[#FDE68A] bg-[#FFFBEB] px-3 py-2 text-[12px] text-[#92400E]">
            Mode gabungan: katalog ditarik dari semua akun {sourceChannel || "channel"}, dan produk yang belum
            terdaftar di tujuan dipublikasikan ke akun {destChannel || "channel"} tertua. Untuk transfer antar toko
            yang berbeda brand (mis. Minio → Diamonic Mall), klik <strong>Transfer / Copy Antar Toko</strong> di atas.
          </p>
        )}
        {storeIssue && (syncMode === "TRANSFER" || storeId) && (
          <p className="mt-2.5 text-[12px] font-semibold text-[#B91C1C]">
            {storeIssue}{" "}
            {syncMode === "SINGLE" && ((sourceChannel && sourceOptions.length === 0) || (destChannel && destOptions.length === 0)) ? (
              <a href="/integrations" className="underline">
                Buka Integrations
              </a>
            ) : null}
          </p>
        )}
      </div>

      {/* A. Simplified Source & Destination Selection */}
      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-[14.5px] font-bold text-[#0F172A]">
              1. Source &amp; Destination Selection (Wajib via PROVIO Central Hub)
            </h2>
            <p className="mt-0.5 text-[12px] text-[#64748B]">
              Pilih sumber dan tujuan sinkronisasi — seluruh data produk otomatis divalidasi melalui Master PROViO.
            </p>
          </div>
          <span className="inline-flex items-center gap-1.5 rounded-full border border-[#BFDBFE] bg-[#EFF6FF] px-3 py-1 text-[11.5px] font-bold text-[#007AFF]">
            {selectedRouteMeta.label}
          </span>
        </div>

        {(() => {
          const validSources = SYNC_ENDPOINTS.filter((ep) =>
            VISIBLE_SYNC_ROUTES.some((r) => r.source === ep.code),
          );
          const routesFromSource = VISIBLE_SYNC_ROUTES.filter(
            (r) => r.source === selectedRouteMeta.source,
          );
          const validDestinations = SYNC_ENDPOINTS.filter((ep) =>
            routesFromSource.some((r) => r.destination === ep.code),
          );

          function handleSelectSource(srcCode: string) {
            const keepDest = VISIBLE_SYNC_ROUTES.find(
              (r) => r.source === srcCode && r.destination === selectedRouteMeta.destination,
            );
            if (keepDest) {
              setRoutePattern(keepDest.value);
              return;
            }
            const firstForSource = VISIBLE_SYNC_ROUTES.find((r) => r.source === srcCode);
            if (firstForSource) {
              setRoutePattern(firstForSource.value);
            }
          }

          function handleSelectDestination(dstCode: string) {
            const matched = VISIBLE_SYNC_ROUTES.find(
              (r) => r.source === selectedRouteMeta.source && r.destination === dstCode,
            );
            if (matched) {
              setRoutePattern(matched.value);
            }
          }

          return (
            <div className="mt-4 space-y-3">
              <div className="grid gap-3 lg:grid-cols-[1fr_auto_1fr] lg:items-stretch">
                {/* Step 1A: Source Picker */}
                <div className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-3.5">
                  <p className="text-[11px] font-bold tracking-wider text-[#64748B] uppercase">
                    Dari (Sumber Data)
                  </p>
                  <div className="mt-2 flex flex-wrap gap-2">
                    {validSources.map((ep) => {
                      const active = selectedRouteMeta.source === ep.code;
                      return (
                        <button
                          key={ep.code}
                          type="button"
                          onClick={() => handleSelectSource(ep.code)}
                          className={cn(
                            "inline-flex h-9 cursor-pointer items-center gap-2 rounded-xl border px-3 text-[12.5px] font-semibold transition",
                            active
                              ? "border-[#007AFF] bg-[#007AFF] text-white shadow-xs"
                              : "border-[#DCE3EE] bg-white text-[#1E293B] hover:border-[#94A3B8] hover:bg-white",
                          )}
                        >
                          {ep.channelBadge ? (
                            <ChannelBadge channel={ep.channelBadge} className="h-4.5 w-4.5 rounded-md" />
                          ) : (
                            <ProvioAppIcon className="h-4.5 w-4.5 drop-shadow-none" />
                          )}
                          <span>{ep.label}</span>
                        </button>
                      );
                    })}
                  </div>
                </div>

                {/* Center Hub Indicator */}
                <div className="flex items-center justify-center">
                  <div className="inline-flex items-center gap-1.5 rounded-full border border-[#DCE3EE] bg-[#F8FAFC] px-3 py-1.5 text-[11px] font-bold text-[#334155]">
                    <ArrowRight className="h-3.5 w-3.5 text-[#007AFF]" />
                    <ProvioAppIcon className="h-4 w-4 drop-shadow-none" />
                    <span>PROViO Hub</span>
                    <ArrowRight className="h-3.5 w-3.5 text-[#007AFF]" />
                  </div>
                </div>

                {/* Step 1B: Destination Picker */}
                <div className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-3.5">
                  <p className="text-[11px] font-bold tracking-wider text-[#64748B] uppercase">
                    Ke (Tujuan Sinkronisasi)
                  </p>
                  <div className="mt-2 flex flex-wrap gap-2">
                    {validDestinations.map((ep) => {
                      const active = selectedRouteMeta.destination === ep.code;
                      return (
                        <button
                          key={ep.code}
                          type="button"
                          onClick={() => handleSelectDestination(ep.code)}
                          className={cn(
                            "inline-flex h-9 cursor-pointer items-center gap-2 rounded-xl border px-3 text-[12.5px] font-semibold transition",
                            active
                              ? "border-[#007AFF] bg-[#007AFF] text-white shadow-xs"
                              : "border-[#DCE3EE] bg-white text-[#1E293B] hover:border-[#94A3B8] hover:bg-white",
                          )}
                        >
                          {ep.channelBadge ? (
                            <ChannelBadge channel={ep.channelBadge} className="h-4.5 w-4.5 rounded-md" />
                          ) : (
                            <ProvioAppIcon className="h-4.5 w-4.5 drop-shadow-none" />
                          )}
                          <span>{ep.label}</span>
                        </button>
                      );
                    })}
                  </div>
                </div>
              </div>

              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[#EEF2F7] bg-[#FAFBFD] px-3.5 py-2 text-[12px] text-[#475569]">
                <span>{selectedRouteMeta.summary}</span>
                <span className="font-mono text-[11px] font-semibold text-[#007AFF]">
                  {selectedRouteMeta.source} → PROVIO → {selectedRouteMeta.destination}
                </span>
              </div>
            </div>
          );
        })()}
      </div>

      {/* B. Synchronization Scope & Field Checkboxes */}
      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[#EEF2F7] pb-4">
          <div>
            <h2 className="text-[14.5px] font-bold text-[#0F172A]">2. Synchronization Scope & Pilihan Data</h2>
            <p className="text-[12px] text-[#64748B]">
              Pilih sinkronisasi penuh seluruh katalog atau pilih produk tertentu satu per satu / massal.
            </p>
          </div>
          <div className="inline-flex rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] p-1">
            <button
              type="button"
              onClick={() => setScope("FULL")}
              className={cn(
                "rounded-lg px-3.5 py-1.5 text-[12px] font-bold transition",
                scope === "FULL" ? "bg-[#007AFF] text-white" : "text-[#475569] hover:text-[#0F172A]",
              )}
            >
              Full Product Synchronization ({formatNumber(totalFiltered)})
            </button>
            <button
              type="button"
              onClick={() => setScope("SELECTIVE")}
              className={cn(
                "rounded-lg px-3.5 py-1.5 text-[12px] font-bold transition",
                scope === "SELECTIVE" ? "bg-[#007AFF] text-white" : "text-[#475569] hover:text-[#0F172A]",
              )}
            >
              Selective Product Synchronization ({formatNumber(selectedProductIds.size)} dipilih)
            </button>
          </div>
        </div>

        <div className="mt-4">
          <p className="mb-2 text-[12px] font-bold text-[#334155] uppercase">
            Field Produk yang Akan Diperbarui ({selectedFields.length} dari {PRODUCT_SYNC_FIELDS.length} dipilih)
          </p>
          <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
            {PRODUCT_SYNC_FIELDS.map((f) => {
              const checked = selectedFields.includes(f.key);
              return (
                <label
                  key={f.key}
                  className={cn(
                    "flex cursor-pointer items-start gap-2.5 rounded-xl border p-2.5 text-[12px] transition",
                    checked ? "border-[#B3D7FF] bg-[#E6F2FF]/40" : "border-[#E2E8F0] bg-white",
                  )}
                >
                  <input
                    type="checkbox"
                    checked={checked}
                    onChange={() => toggleField(f.key)}
                    className="mt-0.5 rounded border-[#94A3B8] text-[#007AFF]"
                  />
                  <div>
                    <p className="font-bold text-[#0F172A]">{f.label}</p>
                    <p className="text-[11px] text-[#64748B]">{f.description}</p>
                  </div>
                </label>
              );
            })}
          </div>
        </div>
      </div>

      {/* Product Table + Search / Filter Category / Filter SKU / Filter Channel / Select All */}
      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs">
        <div className="flex flex-wrap items-center justify-between gap-3 pb-4">
          <div className="flex flex-wrap items-center gap-2.5">
            <div className="relative">
              <Search className="pointer-events-none absolute top-2.5 left-3 h-4 w-4 text-[#94A3B8]" />
              <input
                value={searchQuery}
                onChange={(e) => {
                  setSearchQuery(e.target.value);
                  setPage(1);
                }}
                placeholder="Cari nama produk..."
                className="h-9 w-56 rounded-xl border border-[#CBD5E1] bg-white pr-3 pl-9 text-[12.5px]"
              />
            </div>
            <input
              value={skuFilter}
              onChange={(e) => {
                setSkuFilter(e.target.value);
                setPage(1);
              }}
              placeholder="Filter SKU..."
              className="h-9 w-40 rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[12px]"
            />
            <select
              value={categoryFilter}
              onChange={(e) => {
                setCategoryFilter(e.target.value);
                setPage(1);
              }}
              className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px]"
            >
              <option value="">Semua Kategori</option>
              {categories.map((cat) => (
                <option key={cat} value={cat}>
                  {cat}
                </option>
              ))}
            </select>
            <select
              value={channelFilter}
              onChange={(e) => {
                setChannelFilter(e.target.value);
                setPage(1);
              }}
              className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px]"
            >
              <option value="">Semua Channel</option>
              <option value="SHOPEE">Shopee</option>
              <option value="TIKTOK_SHOP">TikTok Shop</option>
              <option value="SHOPIFY">Shopify</option>
              <option value="TOKOPEDIA">Tokopedia</option>
              {SHOW_LOOPA_SYNC && <option value="LOOPA">Loopa</option>}
              <option value="UNSYNCED">Belum Tersinkronisasi</option>
            </select>
          </div>

          <div className="flex items-center gap-2.5">
            {scope === "SELECTIVE" && (
              <button
                type="button"
                onClick={selectAllFiltered}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] px-3 text-[12px] font-semibold text-[#0F172A] hover:bg-[#E6F2FF]"
              >
                <CheckSquare className="h-3.5 w-3.5 text-[#007AFF]" />
                <span>
                  {products.length > 0 && products.every((p) => selectedProductIds.has(p.product_id))
                    ? "Batalkan Pilihan"
                    : `Select All Filtered (${formatNumber(totalFiltered)})`}
                </span>
              </button>
            )}
            <span className="rounded-xl bg-[#E6F2FF] px-3 py-1.5 text-[12px] font-bold text-[#007AFF]">
              Akan disinkronkan: {formatNumber(syncCandidateCount)} produk
            </span>
          </div>
        </div>

        <div className="overflow-x-auto rounded-xl border border-[#E6ECF5]">
          <table className="w-full border-collapse text-left text-[12.5px]">
            <thead>
              <tr className="border-b border-[#E6ECF5] bg-[#F8FAFC] text-[11px] font-bold tracking-wider text-[#64748B] uppercase">
                {scope === "SELECTIVE" && <th className="w-10 px-3 py-2.5 text-center">Pilih</th>}
                <th className="px-3.5 py-2.5">Master Product &amp; SKU Induk</th>
                <th className="px-3.5 py-2.5">Kategori</th>
                <th className="px-3.5 py-2.5 text-right">Varian</th>
                <th className="px-3.5 py-2.5 text-right">Selling Price</th>
                <th className="px-3.5 py-2.5 text-right">Available Stock</th>
                <th className="px-3.5 py-2.5">Channel SKU Mapping</th>
                <th className="px-3.5 py-2.5">Status</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#EEF2F7]">
              {productsQuery.isLoading ? (
                <tr>
                  <td colSpan={8} className="px-4 py-10 text-center text-[#64748B]">
                    Memuat katalog Master Product PROVIO...
                  </td>
                </tr>
              ) : pagedProducts.length === 0 ? (
                <tr>
                  <td colSpan={8} className="px-4 py-10 text-center text-[#64748B]">
                    Tidak ada produk yang cocok dengan filter pencarian.
                  </td>
                </tr>
              ) : (
                pagedProducts.map((p) => {
                  const isChecked = selectedProductIds.has(p.product_id);
                  return (
                    <tr
                      key={p.product_id}
                      onClick={() => scope === "SELECTIVE" && toggleProduct(p.product_id)}
                      className={cn(
                        "transition hover:bg-[#F8FAFC]",
                        scope === "SELECTIVE" && "cursor-pointer",
                        isChecked && scope === "SELECTIVE" && "bg-[#E6F2FF]/50",
                      )}
                    >
                      {scope === "SELECTIVE" && (
                        <td className="px-3 py-2.5 text-center" onClick={(e) => e.stopPropagation()}>
                          <button
                            type="button"
                            onClick={() => toggleProduct(p.product_id)}
                            className="text-[#007AFF]"
                          >
                            {isChecked ? <CheckSquare className="h-4 w-4" /> : <Square className="h-4 w-4 text-[#94A3B8]" />}
                          </button>
                        </td>
                      )}
                      <td className="px-3.5 py-2.5">
                        <p className="font-bold text-[#0F172A]">{p.name}</p>
                        <p className="font-mono text-[11px] text-[#007AFF]">SKU Induk: {p.master_sku}</p>
                      </td>
                      <td className="px-3.5 py-2.5 text-[#475569]">{p.category || "Uncategorized"}</td>
                      <td className="px-3.5 py-2.5 text-right font-mono">{formatNumber(p.variants_count)}</td>
                      <td className="px-3.5 py-2.5 text-right font-mono font-semibold text-[#0F172A]">
                        {formatIDR(p.selling_price)}
                        {p.has_price_conflict && (
                          <span className="ml-1 inline-flex items-center text-[#D97706]" title="Perbedaan harga antar channel">
                            <AlertTriangle className="h-3.5 w-3.5" />
                          </span>
                        )}
                      </td>
                      <td className="px-3.5 py-2.5 text-right font-mono font-bold text-[#059669]">
                        {formatNumber(p.available_stock)}
                      </td>
                      <td className="px-3.5 py-2.5">
                        {p.mapped_channels?.length ? (
                          <div className="flex flex-wrap items-center gap-1.5">
                            {p.mapped_channels.map((ch) => (
                              <span
                                key={ch}
                                className="inline-flex items-center gap-1 rounded-md border border-[#E2E8F0] bg-[#F8FAFC] px-2 py-0.5 font-mono text-[11px]"
                              >
                                <ChannelBadge channel={ch} className="h-3.5 w-3.5 rounded-xs" />
                                <span>{p.channel_skus?.[ch] || ch}</span>
                              </span>
                            ))}
                          </div>
                        ) : (
                          <EnterpriseStatusBadge status="UNMAPPED" label="Not Synced" />
                        )}
                      </td>
                      <td className="px-3.5 py-2.5">
                        <EnterpriseStatusBadge status={p.status || "ACTIVE"} />
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>

        {/* Pagination */}
        <div className="mt-3 flex items-center justify-between text-[12px] text-[#64748B]">
          <span>
            Menampilkan {pagedProducts.length} dari {formatNumber(totalFiltered)} Master Products
          </span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={page <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
              className="rounded-lg border border-[#DCE3EE] px-2.5 py-1 font-semibold text-[#334155] disabled:opacity-40"
            >
              Prev
            </button>
            <span className="font-mono">
              Hal {page} / {totalPages}
            </span>
            <button
              type="button"
              disabled={page >= totalPages}
              onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
              className="rounded-lg border border-[#DCE3EE] px-2.5 py-1 font-semibold text-[#334155] disabled:opacity-40"
            >
              Next
            </button>
          </div>
        </div>
      </div>

      {/* C. Product Sync Preview Drawer (Before vs After Diff + Field Selector) */}
      <DetailDrawer
        open={previewOpen}
        onClose={() => setPreviewOpen(false)}
        title="Product Sync Preview — Perbandingan Data Sebelum & Sesudah"
        subtitle={
          previewData
            ? `${formatRouteLabel(previewData.route_pattern)} · ${previewData.total_candidates} produk dianalisis · ${previewData.will_modify_count} perubahan · ${previewData.conflicts_detected} konflik`
            : ""
        }
        footer={
          canRun && (
            <div className="flex items-center justify-between gap-3">
              <button
                type="button"
                onClick={() => void handlePreviewSync()}
                className="inline-flex h-10 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-4 text-[12.5px] font-semibold text-[#334155]"
              >
                <RefreshCw className="h-3.5 w-3.5" />
                <span>Hitung Ulang Preview</span>
              </button>
              <button
                type="button"
                disabled={startingSync}
                onClick={() => void handleStartSync()}
                className="inline-flex h-10 flex-1 items-center justify-center gap-2 rounded-xl bg-[#007AFF] text-[13px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
              >
                <Play className="h-4 w-4" />
                <span>
                  {startingSync
                    ? "Mengirim ke Antrian Worker..."
                    : `Konfirmasi & Start Synchronization (${formatNumber(previewData?.total_candidates ?? 0)} Produk)`}
                </span>
              </button>
            </div>
          )
        }
      >
        {previewData && (
          <div className="space-y-4">
            <div className="rounded-xl border border-[#CCE4FF] bg-[#E6F2FF] p-3.5 text-[12px] text-[#003D80]">
              <p className="font-bold">Pilih Field yang Ingin Diperbarui:</p>
              <div className="mt-2 flex flex-wrap gap-1.5">
                {PRODUCT_SYNC_FIELDS.map((f) => {
                  const on = selectedFields.includes(f.key);
                  return (
                    <button
                      key={f.key}
                      type="button"
                      onClick={() => toggleField(f.key)}
                      className={cn(
                        "rounded-lg border px-2.5 py-1 text-[11px] font-semibold transition",
                        on
                          ? "border-[#007AFF] bg-[#007AFF] text-white"
                          : "border-[#CBD5E1] bg-white text-[#475569]",
                      )}
                    >
                      {f.label}
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="space-y-3">
              {previewData.items.map((item) => (
                <div
                  key={item.product_id}
                  className="rounded-xl border border-[#E6ECF5] bg-white p-3.5 shadow-2xs"
                >
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div>
                      <p className="text-[13px] font-bold text-[#0F172A]">{item.product_name}</p>
                      <p className="mt-0.5 font-mono text-[11px] text-[#64748B]">
                        Master SKU: <strong className="text-[#007AFF]">{item.master_sku}</strong> · Source SKU:{" "}
                        <strong>{item.source_sku || "—"}</strong>{" "}
                        <ArrowRight className="inline h-3 w-3" /> Dest SKU:{" "}
                        <strong>{item.destination_sku || item.master_sku}</strong>
                      </p>
                      <p className="mt-0.5 text-[11px] text-[#64748B]">
                        Kategori: {item.category || "—"} · Varian: {item.variants_count} · Channel Tujuan:{" "}
                        <strong>{item.destination_channel}</strong>
                      </p>
                    </div>
                    <div className="flex items-center gap-1.5">
                      {item.has_conflict && <EnterpriseStatusBadge status="CONFLICT" label="Conflict Detected" />}
                      <EnterpriseStatusBadge status={item.action} label={item.action} />
                    </div>
                  </div>

                  {item.field_changes?.length > 0 && (
                    <div className="mt-3 overflow-x-auto rounded-lg border border-[#EEF2F7]">
                      <table className="w-full text-left text-[11.5px]">
                        <thead className="bg-[#F8FAFC] text-[10.5px] font-bold text-[#64748B] uppercase">
                          <tr>
                            <th className="px-2.5 py-1.5">Field</th>
                            <th className="px-2.5 py-1.5">Sebelum Sinkronisasi</th>
                            <th className="px-2.5 py-1.5">Sesudah Sinkronisasi</th>
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-[#F1F5F9]">
                          {item.field_changes.map((fc) => (
                            <tr key={fc.field} className={cn(fc.changed && "bg-[#F0FDF4]/50")}>
                              <td className="px-2.5 py-1.5 font-mono font-semibold text-[#0F172A]">{fc.field}</td>
                              <td className="px-2.5 py-1.5 font-mono text-[#64748B]">
                                {String(fc.before_value ?? "—")}
                              </td>
                              <td className="px-2.5 py-1.5 font-mono font-semibold text-[#007AFF]">
                                {String(fc.after_value ?? "—")}
                              </td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  )}
                </div>
              ))}
            </div>
          </div>
        )}
      </DetailDrawer>
    </div>
  );
}
