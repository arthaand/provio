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
import { Fragment, useEffect, useMemo, useState } from "react";
import { ProvioAppIcon } from "@/components/brand/provio";
import {
  DetailDrawer,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { ProductThumb } from "@/features/purchase/ui";
import { ProductVariantsPanel, VariantBadge } from "@/features/synchub/product-variants-panel";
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
import { useCan } from "@/lib/auth/session";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { type ApiChannelAccount, useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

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
  const { tr, t } = useLocale();
  // Bilingual labels for the product fields (PRODUCT_SYNC_FIELDS keeps the keys the API expects).
  const fieldTexts: Record<string, { label: string; description: string }> = {
    name: { label: t("Nama produk", "Product name"), description: t("Judul & info utama produk", "Title & main product info") },
    description: { label: t("Deskripsi", "Description"), description: t("Deskripsi lengkap listing", "Full listing description") },
    images: { label: t("Foto produk", "Product images"), description: t("Foto utama & foto varian", "Main & variant photos") },
    category: { label: t("Kategori", "Category"), description: t("Kategori produk", "Product category") },
    attributes: { label: t("Atribut", "Attributes"), description: t("Merek, spesifikasi, dimensi & berat", "Brand, specs, dimensions & weight") },
    variants: { label: t("Varian", "Variants"), description: t("Struktur varian warna/ukuran", "Colour/size variant structure") },
    sku: {
      label: "SKU",
      description: t(
        "SKU induk & varian. Di Shopee disamakan dengan SKU PROViO lalu dicek ulang.",
        "Parent & variant SKUs. On Shopee they are set to the PROViO SKU, then re-checked.",
      ),
    },
    status: { label: t("Status produk", "Product status"), description: t("Aktif / nonaktif / draf", "Active / inactive / draft") },
    selling_price: {
      label: t("Harga jual (opsional)", "Selling price (optional)"),
      description: t("Harga jual per SKU, mengikuti aturan konflik", "Price per SKU, following the conflict rules"),
    },
  };
  const fieldText = (key: string, label: string, description: string) => fieldTexts[key] ?? { label, description };
  const endpointName = (code: string) =>
    code === "PROVIO" ? "PROViO Master" : (SYNC_ENDPOINTS.find((e) => e.code === code)?.label ?? code);
  // Plain-language explanation of the chosen direction (replaces the technical route summary).
  const routeSentence = (src: string, dst: string) => {
    const a = endpointName(src);
    const b = endpointName(dst);
    if (dst === "PROVIO") return t("Produk dari {a} disimpan ke PROViO Master.", "Products from {a} are saved to PROViO Master.", { a });
    if (src === "PROVIO") return t("Data produk di PROViO Master dikirim ke {b}.", "Product data in PROViO Master is sent to {b}.", { b });
    if (src === dst) return t("Produk disalin antar toko {a}, dicek dulu di PROViO.", "Products are copied between {a} shops, checked in PROViO first.", { a });
    return t("Produk diambil dari {a}, dicek di PROViO, lalu dikirim ke {b}.", "Products are taken from {a}, checked in PROViO, then sent to {b}.", { a, b });
  };
  const queryClient = useQueryClient();
  const canRead = useCan("catalog:read");
  const canRun = useCan("sync:run");

  // A. Source & Destination Selection
  const [routePattern, setRoutePattern] = useState<ProductSyncRoutePattern>("SHOPEE_TO_PROVIO");

  // 0. Store scope & cross-store Transfer/Copy mode:
  // - SINGLE: source & destination belong to the same Seller Store.
  // - TRANSFER: pick any Source Store/Account (e.g. Minio Shopee) -> Destination Store/Account (e.g. Diamonic Mall Shopee/Loopa).
  // In "1 store" mode the store IS the app-wide store (top-bar picker): the API scopes lists by the
  // X-Store-ID header, so a separate page-level choice would disagree with it. Copy mode keeps its own
  // source store because it reads from an explicit source account instead.
  const { visibleStores, activeStore, setSelectedStoreScope } = useSellerStores();
  const [syncMode, setSyncMode] = useState<"SINGLE" | "TRANSFER">("SINGLE");
  const [transferSourceStoreId, setTransferSourceStoreId] = useState<string>("");
  const storeId = syncMode === "TRANSFER" ? transferSourceStoreId : (activeStore?.id ?? "");
  const [destStoreId, setDestStoreId] = useState<string>("");
  const [sourceAccountId, setSourceAccountId] = useState("");
  const [destAccountId, setDestAccountId] = useState("");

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
  // Master product whose variants are shown (one at a time).
  const [expandedProductId, setExpandedProductId] = useState<string | null>(null);
  const toggleVariants = (id: string) => setExpandedProductId((cur) => (cur === id ? null : id));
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
      const src = activeStore?.id || dbStores[0]?.id || "";
      setTransferSourceStoreId(src);
      const other = dbStores.find((st) => st.id !== src)?.id || src;
      setDestStoreId((prev) => prev || other);
      if (!routePattern.includes("_TO_PROVIO_TO_")) {
        setRoutePattern("SHOPEE_TO_PROVIO_TO_SHOPEE");
      }
    }
  }

  function setStoreId(id: string) {
    if (syncMode === "TRANSFER") {
      setTransferSourceStoreId(id);
    } else {
      // Same choice as the store picker in the top bar.
      setSelectedStoreScope(dbStores.find((st) => st.id === id)?.storeCode ?? "ALL");
    }
    setSourceAccountId("");
    if (syncMode === "SINGLE") setDestAccountId("");
    setSelectedProductIds(new Set());
    setPage(1);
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
      : syncMode === "TRANSFER" || (sourceChannel && sourceChannel === destChannel)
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
              : sourceChannel && sourceChannel === destChannel && (!effectiveDest || effectiveSource === effectiveDest)
                ? destOptions.length < 2
                  ? t(
                      "Toko ini hanya punya 1 akun {ch}, jadi akun sumber dan tujuan sama. Untuk menyalin produk ke toko lain, pilih Salin antar toko.",
                      "This store has only 1 {ch} account, so source and destination are the same. To copy products to another store, choose Copy between stores.",
                      { ch: endpointName(sourceChannel) },
                    )
                  : t("Akun sumber dan tujuan sama. Pilih akun tujuan yang lain.", "Source and destination are the same account. Choose another destination account.")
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
    <div className="space-y-5 max-sm:space-y-3 max-sm:pb-20">
      <EnterprisePageHeader
        category={tr("sync.prodCategory")}
        title={tr("sync.prodTitle")}
        description={tr("sync.prodDesc")}
        hideActionsOnPhone
        actions={
          <>
            <button
              type="button"
              disabled={previewLoading || syncCandidateCount === 0 || !!storeIssue}
              onClick={() => void handlePreviewSync()}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#007AFF] bg-white px-3.5 text-[12.5px] font-semibold text-[#007AFF] hover:bg-[#E6F2FF] disabled:opacity-50"
            >
              <Eye className="h-4 w-4" />
              <span>
                {previewLoading
                  ? t("Menyiapkan pratinjau...", "Preparing preview...")
                  : t("Pratinjau ({n})", "Preview ({n})", { n: formatNumber(syncCandidateCount) })}
              </span>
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
                    ? t("Menjadwalkan...", "Scheduling...")
                    : syncMode === "TRANSFER"
                      ? t("Salin & sinkron ({n} produk)", "Copy & sync ({n} products)", { n: formatNumber(syncCandidateCount) })
                      : t("Mulai sinkron ({n} produk)", "Start sync ({n} products)", { n: formatNumber(syncCandidateCount) })}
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
            {t("Tutup", "Close")}
          </button>
        </div>
      )}

      {/* Live Job Progress & Controls (Pause / Resume / Cancel) */}
      {liveJob && (
        <div className="rounded-2xl border border-[#B3D7FF] bg-[#E6F2FF]/60 p-5 shadow-xs max-sm:p-3.5">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-mono text-[12px] font-bold text-[#007AFF]">JOB #{liveJob.id.slice(0, 8)}</span>
                <EnterpriseStatusBadge status={liveJob.status} />
                <span className="text-[12.5px] font-bold text-[#0F172A]">
                  {formatRouteLabel(liveJob.route_pattern)}
                </span>
              </div>
              <p className="mt-0.5 text-[12px] text-[#475569] max-sm:hidden">
                {t("Berjalan di latar belakang, dengan batas kecepatan dan coba ulang otomatis.", "Runs in the background, rate-limited with automatic retries.")}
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
                    <span>{t("Jeda", "Pause")}</span>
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
                    <span>{t("Lanjutkan", "Resume")}</span>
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
                      <span>{t("Batalkan", "Cancel")}</span>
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

          <div className="mt-3 grid grid-cols-5 gap-2.5 max-sm:gap-1.5">
            <div className="min-w-0 rounded-xl bg-white p-2.5 text-center max-sm:px-1 max-sm:py-2">
              <p className="truncate text-[11px] text-[#64748B] max-sm:text-[10px]">{t("Total", "Total")}</p>
              <p className="font-mono text-[15px] font-extrabold max-sm:text-[13px] text-[#0F172A]">
                {formatNumber(liveJob.total_items)}
              </p>
            </div>
            <div className="min-w-0 rounded-xl bg-white p-2.5 text-center max-sm:px-1 max-sm:py-2">
              <p className="truncate text-[11px] text-[#64748B] max-sm:text-[10px]">{t("Diproses", "Processed")}</p>
              <p className="font-mono text-[15px] font-extrabold max-sm:text-[13px] text-[#007AFF]">
                {formatNumber(liveJob.processed_items)}
              </p>
            </div>
            <div className="min-w-0 rounded-xl bg-white p-2.5 text-center max-sm:px-1 max-sm:py-2">
              <p className="truncate text-[11px] text-[#64748B] max-sm:text-[10px]">{t("Berhasil", "Succeeded")}</p>
              <p className="font-mono text-[15px] font-extrabold max-sm:text-[13px] text-[#059669]">
                {formatNumber(liveJob.success_items)}
              </p>
            </div>
            <div className="min-w-0 rounded-xl bg-white p-2.5 text-center max-sm:px-1 max-sm:py-2">
              <p className="truncate text-[11px] text-[#64748B] max-sm:text-[10px]">{t("Gagal", "Failed")}</p>
              <p className="font-mono text-[15px] font-extrabold max-sm:text-[13px] text-[#DC2626]">
                {formatNumber(liveJob.failed_items)}
              </p>
            </div>
            <div className="min-w-0 rounded-xl bg-white p-2.5 text-center max-sm:px-1 max-sm:py-2">
              <p className="truncate text-[11px] text-[#64748B] max-sm:text-[10px]">{t("Menunggu", "Pending")}</p>
              <p className="font-mono text-[15px] font-extrabold max-sm:text-[13px] text-[#D97706]">
                {formatNumber(liveJob.pending_items)}
              </p>
            </div>
          </div>
        </div>
      )}

      {/* 0. Store scope / Cross-Store Transfer & Copy */}
      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs max-sm:p-4">
        <div className="flex flex-wrap items-start justify-between gap-3 max-sm:flex-col max-sm:items-stretch">
          <div className="min-w-0">
            <h2 className="flex items-center gap-1.5 text-[14.5px] font-bold text-[#0F172A]">
              {syncMode === "TRANSFER" ? (
                <Copy className="h-4 w-4 text-[#007AFF]" />
              ) : (
                <Store className="h-4 w-4 text-[#007AFF]" />
              )}{" "}
              {syncMode === "TRANSFER"
                ? t("Salin produk ke toko lain", "Copy products to another store")
                : t("Toko yang disinkronkan", "Store to sync")}
            </h2>
            <p className={cn("text-[12px] text-[#64748B]", syncMode !== "TRANSFER" && "max-sm:hidden")}>
              {syncMode === "TRANSFER"
                ? t(
                    "Pilih toko asal produk, lalu toko tujuan. Produk yang dipilih akan dibuat juga di toko tujuan.",
                    "Pick the store the products come from, then the store to copy them to. The chosen products are created in the destination store too.",
                  )
                : t(
                    "Pilih toko untuk sinkron rutin, atau pakai mode antar toko untuk menyalin katalog ke toko lain.",
                    "Pick a store for routine sync, or use the between-stores mode to copy the catalogue to another store.",
                  )}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2 max-sm:flex-col max-sm:items-stretch">
            <div className="inline-flex rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] p-1 max-sm:grid max-sm:grid-cols-2">
              <button
                type="button"
                onClick={() => switchSyncMode("SINGLE")}
                className={cn(
                  "rounded-lg px-3 py-1.5 text-[12px] font-bold transition",
                  syncMode === "SINGLE" ? "bg-[#007AFF] text-white" : "text-[#475569] hover:text-[#0F172A]",
                )}
              >
                {t("1 toko", "1 store")}
              </button>
              <button
                type="button"
                onClick={() => switchSyncMode("TRANSFER")}
                className={cn(
                  "inline-flex items-center justify-center gap-1.5 rounded-lg px-3 py-1.5 text-[12px] font-bold transition",
                  syncMode === "TRANSFER" ? "bg-[#007AFF] text-white" : "text-[#475569] hover:text-[#0F172A]",
                )}
              >
                <ArrowLeftRight className="h-3.5 w-3.5" />
                <span>{t("Salin antar toko", "Copy between stores")}</span>
              </button>
            </div>
            {syncMode === "SINGLE" && (
              <select
                aria-label={t("Pilih toko", "Choose store")}
                value={storeId}
                onChange={(e) => setStoreId(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] font-semibold text-[#0F172A] sm:w-[280px]"
              >
                <option value="">{t("Semua toko (gabungan)", "All stores (combined)")}</option>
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
              <p className="flex items-center gap-1.5 text-[12px] font-bold text-[#007AFF]">
                <span className="flex h-4.5 w-4.5 items-center justify-center rounded-full bg-[#007AFF] text-[10px] text-white">A</span>
                {t("Toko asal (sumber produk)", "From store (where products come from)")}
              </p>
              <p className="mt-0.5 text-[11px] text-[#64748B]">{t("Pilih toko, lalu akun marketplace-nya.", "Pick the store, then its marketplace account.")}</p>
              <div className="mt-2 grid gap-2 sm:grid-cols-2">
                <select
                  aria-label={t("Pilih toko sumber", "Choose source store")}
                  value={storeId}
                  onChange={(e) => setStoreId(e.target.value)}
                  className="h-9 rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-[12.5px] font-semibold text-[#0F172A]"
                >
                  <option value="">{t("Semua toko sumber", "All source stores")}</option>
                  {dbStores.map((st) => (
                    <option key={st.id} value={st.id}>
                      {st.storeCode} — {st.storeName}
                    </option>
                  ))}
                </select>
                <select
                  aria-label={t("Pilih akun sumber", "Choose source account")}
                  value={effectiveSource}
                  onChange={(e) => {
                    setSourceAccountId(e.target.value);
                    setSelectedProductIds(new Set());
                    setPage(1);
                  }}
                  className="h-9 rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-[12.5px] font-semibold text-[#0F172A]"
                >
                  <option value="">{t("Pilih akun sumber…", "Choose source account…")}</option>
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

            <div className="flex items-center justify-center max-sm:-my-1.5 lg:flex">
              <div className="flex h-9 w-9 items-center justify-center rounded-full border border-[#B3D7FF] bg-[#E6F2FF] text-[#007AFF] max-sm:h-7 max-sm:w-7">
                <ArrowRight className="h-4 w-4 max-lg:rotate-90" />
              </div>
            </div>

            {/* Destination Store + Account */}
            <div className="rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] p-3.5">
              <p className="flex items-center gap-1.5 text-[12px] font-bold text-[#059669]">
                <span className="flex h-4.5 w-4.5 items-center justify-center rounded-full bg-[#059669] text-[10px] text-white">B</span>
                {t("Toko tujuan (tempat produk disalin)", "To store (where products are copied)")}
              </p>
              <p className="mt-0.5 text-[11px] text-[#64748B]">{t("Pilih toko, lalu akun marketplace-nya.", "Pick the store, then its marketplace account.")}</p>
              <div className="mt-2 grid gap-2 sm:grid-cols-2">
                <select
                  aria-label={t("Pilih toko tujuan", "Choose destination store")}
                  value={destStoreId}
                  onChange={(e) => handleDestStoreChange(e.target.value)}
                  className="h-9 rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-[12.5px] font-semibold text-[#0F172A]"
                >
                  <option value="">{t("Semua toko tujuan", "All destination stores")}</option>
                  {dbStores.map((st) => (
                    <option key={st.id} value={st.id}>
                      {st.storeCode} — {st.storeName}
                    </option>
                  ))}
                </select>
                <select
                  aria-label={t("Pilih akun tujuan", "Choose destination account")}
                  value={effectiveDest}
                  onChange={(e) => setDestAccountId(e.target.value)}
                  className="h-9 rounded-lg border border-[#CBD5E1] bg-white px-2.5 text-[12.5px] font-semibold text-[#0F172A]"
                >
                  <option value="">{t("Pilih akun tujuan…", "Choose destination account…")}</option>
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
            <div
              className={cn(
                "flex items-start gap-2 rounded-xl border px-3 py-2 text-[12px] lg:col-span-3",
                effectiveSourceAcc && effectiveDestAcc
                  ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
                  : "border-[#E2E8F0] bg-[#F8FAFC] text-[#64748B]",
              )}
            >
              <ArrowRight className="mt-0.5 h-3.5 w-3.5 shrink-0" />
              <span>
                {effectiveSourceAcc && effectiveDestAcc
                  ? t("Produk dari {a} akan disalin ke {b}.", "Products from {a} will be copied to {b}.", {
                      a: `${effectiveSourceAcc.shop_name} (${endpointName(effectiveSourceAcc.channel_code)})`,
                      b: `${effectiveDestAcc.shop_name} (${endpointName(effectiveDestAcc.channel_code)})`,
                    })
                  : t("Pilih akun di toko asal (A) dan toko tujuan (B) untuk melanjutkan.", "Choose an account in the from store (A) and the to store (B) to continue.")}
              </span>
            </div>
          </div>
        ) : storeId ? (
          <div className="mt-3.5 grid gap-2.5 sm:grid-cols-2">
            {(
              [
                [t("Akun sumber", "Source account"), sourceChannel, sourceOptions, effectiveSource, setSourceAccountId],
                [t("Akun tujuan", "Destination account"), destChannel, destOptions, effectiveDest, setDestAccountId],
              ] as const
            ).map(([label, channel, options, value, setter]) => (
              <div key={label} className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-3">
                <p className="text-[11px] font-bold tracking-wide text-[#64748B] uppercase">{label}</p>
                {!channel ? (
                  <p className="mt-1 text-[13px] font-semibold text-[#0F172A]">PROViO Master</p>
                ) : options.length === 0 ? (
                  <p className="mt-1 flex items-center gap-1.5 text-[12.5px] font-semibold text-[#B45309]">
                    <AlertTriangle className="h-3.5 w-3.5" /> {t("Belum ada akun {ch} di toko ini", "No {ch} account in this store yet", { ch: channel })}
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
                    <option value="">{t("Pilih akun {ch}…", "Choose {ch} account…", { ch: channel })}</option>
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
          <p className="mt-3 rounded-lg border border-[#FDE68A] bg-[#FFFBEB] px-3 py-2 text-[12px] text-[#92400E] max-sm:text-[11.5px]">
            {t(
              "Mode gabungan: katalog diambil dari semua akun {src}, dan produk yang belum ada di tujuan diterbitkan ke akun {dst} tertua. Untuk menyalin ke toko lain, pilih Salin antar toko.",
              "Combined mode: the catalogue comes from every {src} account, and products missing at the destination are published to the oldest {dst} account. To copy to another store, choose Copy between stores.",
              { src: sourceChannel || "channel", dst: destChannel || "channel" },
            )}
          </p>
        )}
        {storeIssue && (syncMode === "TRANSFER" || storeId) && (
          <p className="mt-2.5 text-[12px] font-semibold text-[#B91C1C]">
            {storeIssue}{" "}
            {syncMode === "SINGLE" && ((sourceChannel && sourceOptions.length === 0) || (destChannel && destOptions.length === 0)) ? (
              <a href="/integrations" className="underline">
                {t("Buka Integrasi", "Open Integrations")}
              </a>
            ) : null}
          </p>
        )}
      </div>

      {/* A. Simplified Source & Destination Selection */}
      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs max-sm:p-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-[14.5px] font-bold text-[#0F172A]">
              {t("1. Arah sinkron", "1. Sync direction")}
            </h2>
            <p className="mt-0.5 text-[12px] text-[#64748B]">
              {t(
                "Pilih dari mana data produk diambil, dan ke mana dikirim.",
                "Choose where product data is taken from, and where it is sent.",
              )}
            </p>
          </div>
          <span className="inline-flex items-center gap-1.5 rounded-full border border-[#BFDBFE] bg-[#EFF6FF] px-3 py-1 text-[11.5px] font-bold text-[#007AFF] max-sm:hidden">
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
            <div className="mt-4 space-y-3 max-sm:mt-3 max-sm:space-y-2">
              <div className="grid gap-3 max-sm:gap-1.5 lg:grid-cols-[1fr_auto_1fr] lg:items-stretch">
                {/* Step 1A: Source Picker */}
                <div className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-3.5 max-sm:p-3">
                  <p className="text-[11px] font-bold tracking-wider text-[#64748B] uppercase">
                    {t("Ambil data dari", "Take data from")}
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
                            "inline-flex h-9 cursor-pointer items-center gap-2 rounded-xl border px-3 text-[12.5px] font-semibold transition max-sm:h-8 max-sm:px-2.5 max-sm:text-[12px]",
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
                          <span>{endpointName(ep.code)}</span>
                        </button>
                      );
                    })}
                  </div>
                </div>

                {/* Center Hub Indicator */}
                <div className="flex items-center justify-center">
                  <div className="inline-flex items-center gap-1.5 rounded-full border border-[#DCE3EE] bg-[#F8FAFC] px-3 py-1.5 text-[11px] font-bold text-[#334155] max-sm:py-1">
                    <ArrowRight className="h-3.5 w-3.5 text-[#007AFF] max-lg:rotate-90" />
                    <ProvioAppIcon className="h-4 w-4 drop-shadow-none" />
                    <span>PROViO Hub</span>
                    <ArrowRight className="h-3.5 w-3.5 text-[#007AFF] max-lg:rotate-90" />
                  </div>
                </div>

                {/* Step 1B: Destination Picker */}
                <div className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-3.5 max-sm:p-3">
                  <p className="text-[11px] font-bold tracking-wider text-[#64748B] uppercase">
                    {t("Kirim ke", "Send to")}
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
                            "inline-flex h-9 cursor-pointer items-center gap-2 rounded-xl border px-3 text-[12.5px] font-semibold transition max-sm:h-8 max-sm:px-2.5 max-sm:text-[12px]",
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
                          <span>{endpointName(ep.code)}</span>
                        </button>
                      );
                    })}
                  </div>
                </div>
              </div>

              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[#EEF2F7] bg-[#FAFBFD] px-3.5 py-2 text-[12px] text-[#475569] max-sm:px-3 max-sm:text-[11.5px]">
                <span>{routeSentence(selectedRouteMeta.source, selectedRouteMeta.destination)}</span>
                <span className="font-mono text-[11px] font-semibold text-[#007AFF] max-sm:hidden">
                  {selectedRouteMeta.source} → PROViO → {selectedRouteMeta.destination}
                </span>
              </div>
            </div>
          );
        })()}
      </div>

      {/* B. Synchronization Scope & Field Checkboxes */}
      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs max-sm:p-4">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[#EEF2F7] pb-4 max-sm:flex-col max-sm:items-stretch max-sm:pb-3">
          <div>
            <h2 className="text-[14.5px] font-bold text-[#0F172A]">{t("2. Produk & data yang disinkron", "2. Products & data to sync")}</h2>
            <p className="text-[12px] text-[#64748B] max-sm:hidden">
              {t(
                "Sinkron seluruh katalog, atau pilih produk tertentu satu per satu maupun sekaligus.",
                "Sync the whole catalogue, or pick specific products one by one or in bulk.",
              )}
            </p>
          </div>
          <div className="inline-flex rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] p-1 max-sm:grid max-sm:grid-cols-2">
            <button
              type="button"
              onClick={() => setScope("FULL")}
              className={cn(
                "rounded-lg px-3.5 py-1.5 text-[12px] font-bold transition",
                scope === "FULL" ? "bg-[#007AFF] text-white" : "text-[#475569] hover:text-[#0F172A]",
              )}
            >
              {t("Semua produk ({n})", "All products ({n})", { n: formatNumber(totalFiltered) })}
            </button>
            <button
              type="button"
              onClick={() => setScope("SELECTIVE")}
              className={cn(
                "rounded-lg px-3.5 py-1.5 text-[12px] font-bold transition",
                scope === "SELECTIVE" ? "bg-[#007AFF] text-white" : "text-[#475569] hover:text-[#0F172A]",
              )}
            >
              {t("Pilih produk ({n})", "Pick products ({n})", { n: formatNumber(selectedProductIds.size) })}
            </button>
          </div>
        </div>

        <div className="mt-4 max-sm:mt-3">
          <p className="mb-2 text-[12px] font-bold text-[#334155] uppercase max-sm:text-[11px]">
            {t("Data yang diperbarui ({n} dari {total})", "Data to update ({n} of {total})", {
              n: selectedFields.length,
              total: PRODUCT_SYNC_FIELDS.length,
            })}
          </p>
          <div className="grid gap-2 max-sm:grid-cols-2 max-sm:gap-1.5 sm:grid-cols-2 lg:grid-cols-3">
            {PRODUCT_SYNC_FIELDS.map((f) => {
              const checked = selectedFields.includes(f.key);
              return (
                <label
                  key={f.key}
                  className={cn(
                    "flex cursor-pointer items-start gap-2.5 rounded-xl border p-2.5 text-[12px] transition max-sm:items-center max-sm:gap-2 max-sm:px-2.5 max-sm:py-2",
                    checked ? "border-[#B3D7FF] bg-[#E6F2FF]/40" : "border-[#E2E8F0] bg-white",
                  )}
                >
                  <input
                    type="checkbox"
                    checked={checked}
                    onChange={() => toggleField(f.key)}
                    className="mt-0.5 shrink-0 rounded border-[#94A3B8] text-[#007AFF] max-sm:mt-0"
                  />
                  <div className="min-w-0">
                    <p className="font-bold text-[#0F172A] max-sm:truncate">{fieldText(f.key, f.label, f.description).label}</p>
                    <p className="text-[11px] text-[#64748B] max-sm:hidden">{fieldText(f.key, f.label, f.description).description}</p>
                  </div>
                </label>
              );
            })}
          </div>
        </div>
      </div>

      {/* Product Table + Search / Filter Category / Filter SKU / Filter Channel / Select All */}
      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs max-sm:p-3">
        <div className="flex flex-wrap items-center justify-between gap-3 pb-4 max-sm:gap-2 max-sm:pb-3">
          <div className="flex flex-wrap items-center gap-2.5 max-sm:grid max-sm:w-full max-sm:grid-cols-2 max-sm:gap-2">
            <div className="relative max-sm:col-span-2">
              <Search className="pointer-events-none absolute top-2.5 left-3 h-4 w-4 text-[#94A3B8]" />
              <input
                value={searchQuery}
                onChange={(e) => {
                  setSearchQuery(e.target.value);
                  setPage(1);
                }}
                placeholder={t("Cari nama produk...", "Search product name...")}
                className="h-9 w-56 rounded-xl border border-[#CBD5E1] bg-white pr-3 pl-9 text-[12.5px] max-sm:h-10 max-sm:w-full"
              />
            </div>
            <input
              value={skuFilter}
              onChange={(e) => {
                setSkuFilter(e.target.value);
                setPage(1);
              }}
              placeholder={t("Filter SKU...", "Filter SKU...")}
              className="h-9 w-40 rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[12px] max-sm:w-full"
            />
            <select
              value={categoryFilter}
              onChange={(e) => {
                setCategoryFilter(e.target.value);
                setPage(1);
              }}
              aria-label={t("Kategori", "Category")}
              className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px] max-sm:w-full"
            >
              <option value="">{t("Semua kategori", "All categories")}</option>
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
              aria-label={t("Kanal", "Channel")}
              className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px] max-sm:col-span-2 max-sm:w-full"
            >
              <option value="">{t("Semua kanal", "All channels")}</option>
              <option value="SHOPEE">Shopee</option>
              <option value="TIKTOK_SHOP">TikTok Shop</option>
              <option value="SHOPIFY">Shopify</option>
              <option value="TOKOPEDIA">Tokopedia</option>
              {SHOW_LOOPA_SYNC && <option value="LOOPA">Loopa</option>}
              <option value="UNSYNCED">{t("Belum tersinkron", "Not synced yet")}</option>
            </select>
          </div>

          <div className="flex items-center gap-2.5 max-sm:w-full max-sm:justify-between max-sm:gap-2">
            {scope === "SELECTIVE" && (
              <button
                type="button"
                onClick={selectAllFiltered}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] px-3 text-[12px] font-semibold text-[#0F172A] hover:bg-[#E6F2FF]"
              >
                <CheckSquare className="h-3.5 w-3.5 text-[#007AFF]" />
                <span>
                  {products.length > 0 && products.every((p) => selectedProductIds.has(p.product_id))
                    ? t("Batalkan pilihan", "Clear selection")
                    : t("Pilih semua ({n})", "Select all ({n})", { n: formatNumber(totalFiltered) })}
                </span>
              </button>
            )}
            <span className="rounded-xl bg-[#E6F2FF] px-3 py-1.5 text-[12px] font-bold text-[#007AFF] max-sm:ml-auto max-sm:text-[11.5px]">
              {t("Akan disinkron: {n} produk", "To sync: {n} products", { n: formatNumber(syncCandidateCount) })}
            </span>
          </div>
        </div>

        {/* Phone: one card per product instead of the wide table */}
        <ul className="divide-y divide-[#EEF2F7] overflow-hidden rounded-xl border border-[#E6ECF5] sm:hidden">
          {productsQuery.isLoading ? (
            <li className="px-4 py-8 text-center text-[12.5px] text-[#64748B]">{t("Memuat katalog produk...", "Loading product catalogue...")}</li>
          ) : pagedProducts.length === 0 ? (
            <li className="px-4 py-8 text-center text-[12.5px] text-[#64748B]">
              {t("Tidak ada produk yang cocok dengan filter.", "No products match the filters.")}
            </li>
          ) : (
            pagedProducts.map((p) => {
              const isChecked = selectedProductIds.has(p.product_id);
              const selective = scope === "SELECTIVE";
              return (
                <li
                  key={p.product_id}
                  onClick={() => toggleVariants(p.product_id)}
                  className={cn("flex cursor-pointer gap-2.5 px-3 py-2.5 active:bg-[#F8FAFC]", isChecked && selective && "bg-[#E6F2FF]/50")}
                >
                  {selective && (
                    <button
                      type="button"
                      aria-label={isChecked ? t("Batalkan pilihan produk", "Unselect product") : t("Pilih produk", "Select product")}
                      onClick={(e) => {
                        e.stopPropagation();
                        toggleProduct(p.product_id);
                      }}
                      className="self-start pt-0.5 text-[#007AFF]"
                    >
                      {isChecked ? <CheckSquare className="h-4.5 w-4.5" /> : <Square className="h-4.5 w-4.5 text-[#94A3B8]" />}
                    </button>
                  )}
                  <ProductThumb src={p.image_url} alt={p.name} size={48} />
                  <div className="min-w-0 flex-1">
                    <div className="flex items-start justify-between gap-2">
                      <p className="line-clamp-2 text-[13px] leading-snug font-bold text-[#0F172A]">{p.name}</p>
                      <span className="shrink-0">
                        <EnterpriseStatusBadge status={p.status || "ACTIVE"} />
                      </span>
                    </div>
                    <p className="mt-0.5 truncate font-mono text-[11px] text-[#007AFF]">{p.master_sku}</p>
                    <div className="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11.5px] text-[#64748B]">
                      <span className="inline-flex items-center gap-1 font-semibold text-[#0F172A]">
                        {formatIDR(p.selling_price)}
                        {p.has_price_conflict && <AlertTriangle className="h-3.5 w-3.5 text-[#D97706]" />}
                      </span>
                      <span>
                        {t("Stok", "Stock")} <b className="text-[#059669]">{formatNumber(p.available_stock)}</b>
                      </span>
                      <VariantBadge count={p.variants_count} open={expandedProductId === p.product_id} />
                    </div>
                    <div className="mt-1.5 flex flex-wrap items-center gap-1">
                      {p.mapped_channels?.length ? (
                        p.mapped_channels.map((ch) => (
                          <span key={ch} className="inline-flex items-center gap-1 rounded-md border border-[#E2E8F0] bg-[#F8FAFC] px-1.5 py-0.5 text-[10.5px] font-semibold text-[#334155]">
                            <ChannelBadge channel={ch} className="h-3.5 w-3.5 rounded-xs" />
                            {ch === "TIKTOK_SHOP" ? "TikTok" : ch.charAt(0) + ch.slice(1).toLowerCase()}
                          </span>
                        ))
                      ) : (
                        <span className="rounded-md bg-[#FEF3C7] px-1.5 py-0.5 text-[10.5px] font-semibold text-[#B45309]">
                          {t("Belum tersinkron", "Not synced yet")}
                        </span>
                      )}
                    </div>
                    {expandedProductId === p.product_id && (
                      <div className="mt-2 rounded-lg bg-[#F8FAFC] p-2" onClick={(e) => e.stopPropagation()}>
                        <ProductVariantsPanel product={p} />
                      </div>
                    )}
                  </div>
                </li>
              );
            })
          )}
        </ul>

        <div className="overflow-x-auto rounded-xl border border-[#E6ECF5] max-sm:hidden">
          <table className="w-full border-collapse text-left text-[12.5px]">
            <thead>
              <tr className="border-b border-[#E6ECF5] bg-[#F8FAFC] text-[11px] font-bold tracking-wider text-[#64748B] uppercase">
                {scope === "SELECTIVE" && <th className="w-10 px-3 py-2.5 text-center">Pilih</th>}
                <th className="px-3.5 py-2.5">{t("Produk master & SKU induk", "Master product & parent SKU")}</th>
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
                  const open = expandedProductId === p.product_id;
                  return (
                    <Fragment key={p.product_id}>
                    <tr
                      onClick={() => toggleVariants(p.product_id)}
                      aria-expanded={open}
                      title={open ? t("Klik untuk menutup varian", "Click to hide variants") : t("Klik untuk melihat varian", "Click to show variants")}
                      className={cn(
                        "cursor-pointer transition hover:bg-[#F8FAFC]",
                        open && "bg-[#F8FAFC]",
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
                        <div className="flex items-center gap-2.5">
                          <ProductThumb src={p.image_url} alt={p.name} size={44} />
                          <div className="min-w-0">
                            <p className="line-clamp-2 font-bold text-[#0F172A]">{p.name}</p>
                            <div className="mt-0.5 flex flex-wrap items-center gap-1.5">
                              <span className="font-mono text-[11px] text-[#007AFF]">{p.master_sku}</span>
                              <VariantBadge count={p.variants_count} open={open} />
                            </div>
                          </div>
                        </div>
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
                    {open && (
                      <tr className="bg-[#F4F8FF]">
                        <td colSpan={scope === "SELECTIVE" ? 8 : 7} className="border-l-2 border-[#007AFF] px-3.5 py-3">
                          <ProductVariantsPanel product={p} />
                        </td>
                      </tr>
                    )}
                    </Fragment>
                  );
                })
              )}
            </tbody>
          </table>
        </div>

        {/* Pagination */}
        <div className="mt-3 flex items-center justify-between gap-2 text-[12px] text-[#64748B] max-sm:text-[11.5px]">
          <span className="min-w-0 truncate">
            {t("{shown} dari {total} produk", "{shown} of {total} products", {
              shown: pagedProducts.length,
              total: formatNumber(totalFiltered),
            })}
          </span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={page <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
              className="rounded-lg border border-[#DCE3EE] px-2.5 py-1 font-semibold text-[#334155] disabled:opacity-40"
            >
              {t("Sebelumnya", "Prev")}
            </button>
            <span className="font-mono whitespace-nowrap">
              {page} / {totalPages}
            </span>
            <button
              type="button"
              disabled={page >= totalPages}
              onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
              className="rounded-lg border border-[#DCE3EE] px-2.5 py-1 font-semibold text-[#334155] disabled:opacity-40"
            >
              {t("Berikutnya", "Next")}
            </button>
          </div>
        </div>
      </div>

      {/* Phone: preview & start stay in reach above the bottom dock (the header actions are hidden on phones). */}
      <div className="fixed inset-x-3 bottom-[calc(84px+env(safe-area-inset-bottom))] z-30 flex gap-2 rounded-2xl border border-[#CCE4FF] bg-white/95 p-2 shadow-[0_14px_40px_-12px_rgba(15,23,42,0.45)] backdrop-blur sm:hidden">
        <button
          type="button"
          disabled={previewLoading || syncCandidateCount === 0 || !!storeIssue}
          onClick={() => void handlePreviewSync()}
          className="inline-flex h-10 flex-1 items-center justify-center gap-1.5 rounded-xl border border-[#007AFF] bg-white px-3 text-[12.5px] font-semibold text-[#007AFF] disabled:opacity-50"
        >
          <Eye className="h-4 w-4" />
          {previewLoading ? t("Menyiapkan...", "Preparing...") : t("Pratinjau", "Preview")}
        </button>
        {canRun && (
          <button
            type="button"
            disabled={startingSync || syncCandidateCount === 0 || !!storeIssue}
            onClick={() => void handleStartSync()}
            className="inline-flex h-10 flex-[1.6] items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-3 text-[12.5px] font-semibold whitespace-nowrap text-white disabled:opacity-50"
          >
            <Play className="h-4 w-4" />
            {startingSync
              ? t("Menjadwalkan...", "Scheduling...")
              : syncMode === "TRANSFER"
                ? t("Salin & sinkron ({n})", "Copy & sync ({n})", { n: formatNumber(syncCandidateCount) })
                : t("Mulai sinkron ({n})", "Start sync ({n})", { n: formatNumber(syncCandidateCount) })}
          </button>
        )}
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
