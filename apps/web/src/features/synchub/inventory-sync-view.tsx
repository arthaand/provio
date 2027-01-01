"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowRight,
  Boxes,
  CheckSquare,
  ClipboardList,
  Globe,
  ListChecks,
  MousePointerClick,
  Pause,
  Play,
  RefreshCw,
  Search,
  ShieldCheck,
  Square,
  Store,
  Warehouse as WarehouseIcon,
  XCircle,
} from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import {
  DetailDrawer,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { ProductThumb } from "@/features/purchase/ui";
import {
  formatRouteLabel,
  type InventorySyncRoutePattern,
  type InventorySyncRow,
  type SyncJobSummary,
} from "@/features/synchub/types";
import { ApiError, api, errorMessage } from "@/lib/api/client";
import type { Page, Warehouse } from "@/lib/api/types";
import { useCan, useSession } from "@/lib/auth/session";
import { type ApiChannelAccount, useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

type SyncMode = "FULL" | "SELECTIVE" | "SINGLE" | "BULK";

// Loopa is hidden on the sync pages (same switch as Product Synchronization).
const SHOW_LOOPA_SYNC = false;

// Shared with Product Synchronization so both pages keep the same store.

const ROUTE_CHANNELS: Record<InventorySyncRoutePattern, { source: string; dest: string[] }> = {
  SHOPEE_TO_PROVIO_TO_LOOPA: { source: "SHOPEE", dest: ["LOOPA"] },
  PROVIO_TO_SHOPEE: { source: "", dest: ["SHOPEE"] },
  PROVIO_TO_LOOPA: { source: "", dest: ["LOOPA"] },
  PROVIO_TO_TIKTOK: { source: "", dest: ["TIKTOK_SHOP"] },
  PROVIO_TO_TOKOPEDIA: { source: "", dest: ["TOKOPEDIA"] },
  PROVIO_TO_SHOPIFY: { source: "", dest: ["SHOPIFY"] },
  PROVIO_TO_ALL_CHANNELS: { source: "", dest: ["SHOPEE", "LOOPA", "TIKTOK_SHOP", "TOKOPEDIA", "SHOPIFY"] },
};

// Destination choices shown as channel tiles ("" badge = all channels).
const ROUTE_OPTIONS: { value: InventorySyncRoutePattern; badge: string; label: string }[] = [
  { value: "PROVIO_TO_SHOPEE", badge: "Shopee", label: "Shopee" },
  { value: "PROVIO_TO_TIKTOK", badge: "TikTok Shop", label: "TikTok Shop" },
  { value: "PROVIO_TO_TOKOPEDIA", badge: "Tokopedia", label: "Tokopedia" },
  { value: "PROVIO_TO_SHOPIFY", badge: "Shopify", label: "Shopify" },
  { value: "PROVIO_TO_ALL_CHANNELS", badge: "", label: "" },
  ...(SHOW_LOOPA_SYNC
    ? [
        { value: "PROVIO_TO_LOOPA" as const, badge: "Loopa", label: "Loopa" },
        { value: "SHOPEE_TO_PROVIO_TO_LOOPA" as const, badge: "Loopa", label: "Shopee → Loopa" },
      ]
    : []),
];

const channelLabel = (ch: string) =>
  ch === "TIKTOK_SHOP" ? "TikTok" : ch === "SHOPEE" ? "Shopee" : ch === "SHOPIFY" ? "Shopify" : ch === "TOKOPEDIA" ? "Tokopedia" : ch;

export function InventorySyncView() {
  const { tr, t } = useLocale();
  const me = useSession();
  const queryClient = useQueryClient();
  const canRead = useCan("inventory:read");
  const canRun = useCan("sync:run");

  const SYNC_MODES: { value: SyncMode; label: string; hint: string; icon: typeof Boxes }[] = [
    { value: "FULL", label: t("Semua SKU", "All SKUs"), hint: t("Semua SKU yang terpetakan", "Every mapped SKU"), icon: Globe },
    { value: "SELECTIVE", label: t("Pilih SKU", "Pick SKUs"), hint: t("Centang SKU di tabel", "Tick SKUs in the table"), icon: ListChecks },
    { value: "SINGLE", label: t("Per SKU", "One SKU"), hint: t("Tombol Sync di tiap baris", "Sync button on each row"), icon: MousePointerClick },
    { value: "BULK", label: t("Tempel daftar", "Paste a list"), hint: t("Tempel daftar SKU", "Paste a list of SKUs"), icon: ClipboardList },
  ];

  const [routePattern, setRoutePattern] = useState<InventorySyncRoutePattern | "">("");
  // No default: the user chooses how many SKUs a manual sync touches.
  const [mode, setMode] = useState<SyncMode | "">("");
  const [viewTab, setViewTab] = useState<"parent" | "variant">("parent");
  const [searchQuery, setSearchQuery] = useState("");
  const [warehouseFilter, setWarehouseFilter] = useState("");
  const [channelFilter, setChannelFilter] = useState("");
  const [mismatchesOnly, setMismatchesOnly] = useState(false);
  const [selectedVariantIds, setSelectedVariantIds] = useState<Set<string>>(new Set());
  const [bulkModalOpen, setBulkModalOpen] = useState(false);
  const [bulkSkuText, setBulkSkuText] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [activeJobId, setActiveJobId] = useState<string | null>(null);
  const [page, setPage] = useState(1);
  const pageSize = 25;
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  // Store scope: limit the table and the push to one Seller Store's accounts.
  // The store is the app-wide store (top-bar picker). The API scopes the table by the X-Store-ID header,
  // so a separate page-level choice would disagree with it.
  const { visibleStores, activeStore, setSelectedStoreScope } = useSellerStores();
  const storeId = activeStore?.id ?? "";
  const accountsQuery = useQuery({
    queryKey: ["channel-accounts", "ALL"],
    queryFn: () => api<{ items: ApiChannelAccount[] }>("/integrations/channel-accounts", { query: { store_id: "" } }),
    enabled: canRead,
  });
  const dbStores = useMemo(() => visibleStores.filter((st) => /^[0-9a-f-]{36}$/i.test(st.id)), [visibleStores]);
  const selectedStore = dbStores.find((st) => st.id === storeId) ?? null;
  const storeAccounts = useMemo(
    () =>
      (accountsQuery.data?.items ?? []).filter(
        (a) => a.connection_status === "CONNECTED" && (!storeId || a.seller_store_id === storeId),
      ),
    [accountsQuery.data, storeId],
  );
  function setStoreId(id: string) {
    setSelectedStoreScope(dbStores.find((st) => st.id === id)?.storeCode ?? "ALL");
    setSelectedVariantIds(new Set());
    setPage(1);
  }
  const routeChannels = routePattern ? ROUTE_CHANNELS[routePattern] : null;
  const missingChannels = routeChannels
    ? [routeChannels.source, ...routeChannels.dest].filter(
      (ch) => ch && !storeAccounts.some((a) => a.channel_code === ch),
    )
    : [];
  const storeCode = selectedStore?.storeCode ?? "";
  const storeIssue =
    !storeId || !routeChannels
      ? ""
      : routeChannels.dest.length > 1 && !routeChannels.source
        ? missingChannels.length === routeChannels.dest.length
          ? t("Toko {code} belum punya akun marketplace yang terhubung.", "Store {code} has no connected marketplace account yet.", { code: storeCode })
          : ""
        : missingChannels.length > 0
          ? t("Toko {code} belum punya akun {ch} yang terhubung.", "Store {code} has no connected {ch} account yet.", {
              code: storeCode,
              ch: missingChannels.map(channelLabel).join(" / "),
            })
          : "";

  const warehousesQuery = useQuery({
    queryKey: ["warehouses", "inv-sync"],
    queryFn: () => api<Page<Warehouse>>("/warehouses"),
    enabled: canRead,
  });

  const inventoryQuery = useQuery({
    queryKey: ["sync-hub", "inventory", storeId, searchQuery, warehouseFilter, channelFilter, mismatchesOnly, page, pageSize],
    queryFn: () => {
      const sp = new URLSearchParams();
      if (storeId) sp.set("store_id", storeId);
      if (searchQuery.trim()) sp.set("q", searchQuery.trim());
      if (warehouseFilter) sp.set("warehouse_id", warehouseFilter);
      if (channelFilter) sp.set("channel", channelFilter);
      if (mismatchesOnly) sp.set("mismatches_only", "true");
      sp.set("limit", String(pageSize));
      sp.set("offset", String((page - 1) * pageSize));
      return api<{ items: InventorySyncRow[]; total: number }>(`/sync-hub/inventory?${sp.toString()}`);
    },
    placeholderData: (prev) => prev,
    enabled: canRead,
  });

  const activeJobQuery = useQuery({
    queryKey: ["sync-hub", "inv-job", activeJobId],
    queryFn: () => api<{ job: SyncJobSummary }>(`/sync-hub/jobs/${activeJobId}`),
    enabled: !!activeJobId,
    refetchInterval: (q) => {
      const st = q.state.data?.job?.status;
      return st === "PENDING" || st === "PROCESSING" || st === "PAUSED" ? 1500 : false;
    },
  });

  const rows = useMemo(() => inventoryQuery.data?.items ?? [], [inventoryQuery.data?.items]);
  const totalRows = inventoryQuery.data?.total ?? rows.length;
  const pagedRows = rows;
  const totalPages = Math.max(1, Math.ceil(totalRows / pageSize));

  const parentRows = useMemo(() => {
    const map = new Map<
      string,
      {
        key: string;
        parentSku: string;
        productName: string;
        imageUrl: string;
        warehouseCode: string;
        variantIds: string[];
        variantNames: string[];
        physicalStock: number;
        reservedStock: number;
        safetyStock: number;
        availableStock: number;
        hasMismatch: boolean;
      }
    >();
    for (const r of rows) {
      const m = /^(SKU-[A-Z]{5}[A-Z0-9]{5,16})/.exec(r.master_sku);
      const parentSku = m ? m[1] : r.master_sku;
      const key = `${r.product_id || parentSku}|${r.warehouse_id}`;
      const cur = map.get(key);
      if (!cur) {
        map.set(key, {
          key,
          parentSku,
          productName: r.product_name,
          imageUrl: r.image_url ?? "",
          warehouseCode: r.warehouse_code,
          variantIds: [r.variant_id],
          variantNames: r.variant_name ? [r.variant_name] : [],
          physicalStock: r.physical_stock,
          reservedStock: r.reserved_stock,
          safetyStock: r.safety_stock,
          availableStock: r.available_stock,
          hasMismatch: r.has_mismatch,
        });
      } else {
        cur.variantIds.push(r.variant_id);
        if (!cur.imageUrl && r.image_url) cur.imageUrl = r.image_url;
        if (r.variant_name && !cur.variantNames.includes(r.variant_name)) {
          cur.variantNames.push(r.variant_name);
        }
        cur.physicalStock += r.physical_stock;
        cur.reservedStock += r.reserved_stock;
        cur.safetyStock += r.safety_stock;
        cur.availableStock += r.available_stock;
        if (r.has_mismatch) cur.hasMismatch = true;
      }
    }
    return Array.from(map.values());
  }, [rows]);

  function toggleVariant(variantId: string) {
    setSelectedVariantIds((prev) => {
      const next = new Set(prev);
      if (next.has(variantId)) next.delete(variantId);
      else next.add(variantId);
      return next;
    });
  }

  function toggleParent(variantIds: string[], allSelected: boolean) {
    setSelectedVariantIds((prev) => {
      const next = new Set(prev);
      for (const vid of variantIds) {
        if (allSelected) next.delete(vid);
        else next.add(vid);
      }
      return next;
    });
    if (!allSelected) setMode("SELECTIVE");
  }

  function selectAllFiltered() {
    const allChosen = rows.length > 0 && rows.every((r) => selectedVariantIds.has(r.variant_id));
    if (allChosen) setSelectedVariantIds(new Set());
    else setSelectedVariantIds(new Set(rows.map((r) => r.variant_id)));
  }

  async function runInventorySync(opts?: {
    overrideMode?: SyncMode;
    singleVariantId?: string;
    overrideVariantIds?: string[];
    bulkSkus?: string[];
  }) {
    const effectiveMode = opts?.overrideMode ?? mode;
    const variantIds = opts?.singleVariantId
      ? [opts.singleVariantId]
      : opts?.overrideVariantIds
        ? opts.overrideVariantIds
        : effectiveMode === "SELECTIVE"
          ? Array.from(selectedVariantIds)
          : [];
    const skus = opts?.bulkSkus ?? [];

    if (!routePattern) {
      setToast({ tone: "err", msg: t("Pilih tujuan kirim stok terlebih dahulu.", "Choose where to send the stock first.") });
      return;
    }
    if (!effectiveMode) {
      setToast({ tone: "err", msg: t("Pilih cara memilih SKU terlebih dahulu.", "Choose how to pick SKUs first.") });
      return;
    }
    if (storeIssue) {
      setToast({ tone: "err", msg: storeIssue });
      return;
    }
    if (effectiveMode === "SELECTIVE" && variantIds.length === 0) {
      setToast({ tone: "err", msg: t("Centang minimal satu SKU di tabel.", "Tick at least one SKU in the table.") });
      return;
    }
    if (effectiveMode === "BULK" && skus.length === 0) {
      setBulkModalOpen(true);
      return;
    }

    setSubmitting(true);
    try {
      const job = await api<SyncJobSummary>("/sync-hub/inventory/sync", {
        method: "POST",
        body: {
          route_pattern: routePattern,
          mode: effectiveMode,
          variant_ids: variantIds,
          skus,
          warehouse_id: warehouseFilter,
          seller_store_id: storeId,
          idempotency_key: `inv-sync-${routePattern}-${effectiveMode}-${storeId || "ALL"}-${Date.now()}`,
        },
      });
      setActiveJobId(job.id);
      setBulkModalOpen(false);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["sync-hub", "dashboard"] }),
        queryClient.invalidateQueries({ queryKey: ["sync-hub", "inventory"] }),
      ]);
      setToast({
        tone: "ok",
        msg: selectedStore
          ? t("Sinkron stok {n} SKU ({route}) dijadwalkan untuk toko {code}. Job #{job}.", "Stock sync of {n} SKUs ({route}) scheduled for store {code}. Job #{job}.", {
              n: job.total_items,
              route: formatRouteLabel(job.route_pattern),
              code: selectedStore.storeCode,
              job: job.id.slice(0, 8),
            })
          : t("Sinkron stok {n} SKU ({route}) dijadwalkan untuk semua toko. Job #{job}.", "Stock sync of {n} SKUs ({route}) scheduled for all stores. Job #{job}.", {
              n: job.total_items,
              route: formatRouteLabel(job.route_pattern),
              job: job.id.slice(0, 8),
            }),
      });
    } catch (err) {
      setToast({
        tone: "err",
        msg:
          err instanceof ApiError && err.code === "marketplace_integration_disabled"
            ? t(
                "Sinkron tidak dijalankan: koneksi ke marketplace sedang dimatikan di server ini (mode development). Stok tidak dikirim.",
                "Sync not run: the marketplace connection is switched off on this server (development mode). No stock was sent.",
              )
            : errorMessage(err),
      });
    } finally {
      setSubmitting(false);
    }
  }

  async function handleControl(action: "PAUSE" | "RESUME" | "CANCEL") {
    if (!activeJobId) return;
    try {
      await api(`/sync-hub/jobs/${activeJobId}/control`, { method: "POST", body: { action } });
      await activeJobQuery.refetch();
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    }
  }

  // Success messages close by themselves; errors stay until closed.
  useEffect(() => {
    if (toast?.tone !== "ok") return;
    const id = window.setTimeout(() => setToast(null), 6000);
    return () => window.clearTimeout(id);
  }, [toast]);

  const liveJob = activeJobQuery.data?.job;
  const jobPct = liveJob && liveJob.total_items > 0 ? Math.round((liveJob.processed_items / liveJob.total_items) * 100) : 0;
  const routeName = routePattern
    ? routePattern === "PROVIO_TO_ALL_CHANNELS"
      ? t("semua kanal", "all channels")
      : (ROUTE_OPTIONS.find((o) => o.value === routePattern)?.label ?? formatRouteLabel(routePattern))
    : "";

  // Main action (desktop footer of the settings card and phone bottom bar).
  const runDisabled =
    submitting || !routePattern || !mode || !!storeIssue || (mode === "SELECTIVE" && selectedVariantIds.size === 0);
  const runLabel = submitting
    ? t("Menjadwalkan...", "Scheduling...")
    : mode === "SELECTIVE"
      ? t("Sinkron {n} SKU", "Sync {n} SKUs", { n: formatNumber(selectedVariantIds.size) })
      : mode === "FULL"
        ? t("Sinkron semua SKU", "Sync all SKUs")
        : t("Jalankan sinkron", "Run sync");
  const summary = !routePattern
    ? t("Pilih tujuan kirim stok.", "Choose where to send the stock.")
    : !mode
      ? t("Pilih cara memilih SKU.", "Choose how to pick SKUs.")
      : mode === "FULL"
        ? t("Stok semua SKU terpetakan dikirim ke {ch}.", "Stock of every mapped SKU is sent to {ch}.", { ch: routeName })
        : mode === "SELECTIVE"
          ? selectedVariantIds.size > 0
            ? t("{n} SKU dipilih, dikirim ke {ch}.", "{n} SKUs picked, sent to {ch}.", { n: formatNumber(selectedVariantIds.size), ch: routeName })
            : t("Centang SKU di tabel di bawah.", "Tick SKUs in the table below.")
          : mode === "SINGLE"
            ? t("Klik Sync pada baris SKU di tabel.", "Click Sync on a SKU row in the table.")
            : t("Tempel daftar SKU untuk dikirim ke {ch}.", "Paste a list of SKUs to send to {ch}.", { ch: routeName });

  // Row "Sync" buttons need a destination (step 2) and a store whose accounts match it.
  const rowSyncBlocked = !canRun || submitting || !routePattern || !!storeIssue;
  const rowSyncHint = !routePattern
    ? t("Pilih tujuan kirim stok dulu (langkah 2)", "Choose where to send the stock first (step 2)")
    : storeIssue || t("Kirim stok SKU ini sekarang", "Send this SKU's stock now");

  const runButton = (cls: string) =>
    mode === "BULK" ? (
      <button
        type="button"
        disabled={!routePattern || !!storeIssue}
        onClick={() => setBulkModalOpen(true)}
        className={cn("inline-flex items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-4 font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50", cls)}
      >
        <ClipboardList className="h-4 w-4" />
        {t("Isi daftar SKU", "Enter SKU list")}
      </button>
    ) : mode !== "SINGLE" ? (
      <button
        type="button"
        disabled={runDisabled}
        onClick={() => void runInventorySync()}
        className={cn("inline-flex items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-4 font-semibold whitespace-nowrap text-white hover:bg-[#0062CC] disabled:opacity-50", cls)}
      >
        <Play className="h-4 w-4" />
        {runLabel}
      </button>
    ) : null;

  const stepTitle = (n: number, title: string, done: boolean) => (
    <p className="mb-2.5 flex items-center gap-2 text-[12.5px] font-bold text-[#0F172A]">
      <span
        className={cn(
          "flex h-5 w-5 items-center justify-center rounded-full text-[11px] font-bold",
          done ? "bg-[#007AFF] text-white" : "bg-[#E2E8F0] text-[#475569]",
        )}
      >
        {n}
      </span>
      {title}
    </p>
  );

  const selectBox = (checked: boolean, onClick: () => void, label: string) => (
    <button
      type="button"
      aria-label={label}
      onClick={(e) => {
        e.stopPropagation();
        onClick();
      }}
      className="inline-flex items-center justify-center text-[#007AFF]"
    >
      {checked ? <CheckSquare className="h-4.5 w-4.5" /> : <Square className="h-4.5 w-4.5 text-[#94A3B8]" />}
    </button>
  );

  const stockTrio = (physical: number, reserved: number, safety: number) => (
    <span className="text-[11px] text-[#64748B]">
      {t("Fisik", "Physical")} {formatNumber(physical)} · {t("Dipesan", "Reserved")}{" "}
      <span className="text-[#D97706]">{formatNumber(reserved)}</span> · {t("Pengaman", "Safety")} {formatNumber(safety)}
    </span>
  );

  return (
    <div className="space-y-5 max-sm:space-y-3 max-sm:pb-20">
      <EnterprisePageHeader
        category={tr("sync.invCategory")}
        title={tr("sync.invTitle")}
        description={tr("sync.invDesc")}
      />

      {toast && (
        <div
          role={toast.tone === "err" ? "alert" : "status"}
          className={cn(
            "fixed top-4 left-1/2 z-50 flex w-[min(560px,calc(100vw-24px))] -translate-x-1/2 items-start justify-between gap-3 rounded-xl border px-4 py-2.5 text-[13px] font-medium shadow-[0_14px_40px_-12px_rgba(15,23,42,0.35)] max-sm:text-[12.5px]",
            toast.tone === "ok"
              ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
              : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
          )}
        >
          <span>{toast.msg}</span>
          <button type="button" onClick={() => setToast(null)} className="shrink-0 text-xs underline">
            {t("Tutup", "Close")}
          </button>
        </div>
      )}

      {/* How stock flows: one compact strip */}
      <div className="flex flex-col gap-3 rounded-2xl border border-[#CCE4FF] bg-gradient-to-r from-[#EEF6FF] via-white to-[#EEF6FF] p-4 shadow-xs max-sm:p-3 lg:flex-row lg:items-center lg:justify-between">
        <div className="min-w-0">
          <p className="flex items-center gap-1.5 text-[11px] font-extrabold tracking-wider text-[#007AFF] uppercase">
            <ShieldCheck className="h-3.5 w-3.5" />
            {t("Cara kerja stok", "How stock works")}
          </p>
          <div className="mt-2 flex flex-wrap items-center gap-1.5 text-[12px] font-bold text-[#0F172A] max-sm:text-[11.5px]">
            <span className="inline-flex items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-2 py-1">
              <WarehouseIcon className="h-3.5 w-3.5 text-[#64748B]" />
              {t("Gudang", "Warehouse")}
            </span>
            <ArrowRight className="h-3.5 w-3.5 text-[#007AFF]" />
            <span className="rounded-lg bg-[#007AFF] px-2 py-1 text-white">PROViO</span>
            <ArrowRight className="h-3.5 w-3.5 text-[#007AFF]" />
            <span className="inline-flex items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-2 py-1">
              <Store className="h-3.5 w-3.5 text-[#64748B]" />
              {t("Marketplace", "Marketplace")}
            </span>
          </div>
        </div>
        <div className="flex flex-col gap-1.5 lg:items-end">
          <p className="rounded-lg bg-white/80 px-2.5 py-1 font-mono text-[11.5px] font-bold text-[#003D80] ring-1 ring-[#CCE4FF] max-sm:text-[11px]">
            {t("Tersedia = Fisik − Dipesan − Stok pengaman", "Available = Physical − Reserved − Safety stock")}
          </p>
          <p className="text-[11.5px] text-[#64748B] max-sm:hidden">
            {t(
              "Stok marketplace tidak pernah menimpa stok PROViO secara otomatis.",
              "Marketplace stock never overwrites PROViO stock automatically.",
            )}
          </p>
        </div>
      </div>

      {/* Live job */}
      {liveJob && (
        <div className="rounded-2xl border border-[#B3D7FF] bg-white p-4 shadow-xs max-sm:p-3.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex min-w-0 flex-wrap items-center gap-2">
              <span className="font-mono text-[12px] font-bold text-[#007AFF]">JOB #{liveJob.id.slice(0, 8)}</span>
              <EnterpriseStatusBadge status={liveJob.status} />
              <span className="text-[12.5px] font-semibold text-[#0F172A]">{formatRouteLabel(liveJob.route_pattern)}</span>
            </div>
            {canRun && (
              <div className="flex items-center gap-1.5">
                {liveJob.status === "PROCESSING" && (
                  <button
                    type="button"
                    onClick={() => void handleControl("PAUSE")}
                    className="inline-flex h-8 items-center gap-1 rounded-lg border border-[#CBD5E1] px-2.5 text-[11.5px] font-semibold"
                  >
                    <Pause className="h-3.5 w-3.5" /> {t("Jeda", "Pause")}
                  </button>
                )}
                {liveJob.status === "PAUSED" && (
                  <button
                    type="button"
                    onClick={() => void handleControl("RESUME")}
                    className="inline-flex h-8 items-center gap-1 rounded-lg bg-[#007AFF] px-2.5 text-[11.5px] font-semibold text-white"
                  >
                    <Play className="h-3.5 w-3.5" /> {t("Lanjutkan", "Resume")}
                  </button>
                )}
                {(liveJob.status === "PROCESSING" || liveJob.status === "PENDING" || liveJob.status === "PAUSED") && (
                  <button
                    type="button"
                    onClick={() => void handleControl("CANCEL")}
                    className="inline-flex h-8 items-center gap-1 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-2.5 text-[11.5px] font-semibold text-[#B91C1C]"
                  >
                    <XCircle className="h-3.5 w-3.5" /> {t("Batalkan", "Cancel")}
                  </button>
                )}
              </div>
            )}
          </div>
          <div className="mt-3 h-2 w-full overflow-hidden rounded-full bg-[#E6F2FF]">
            <div className="h-full rounded-full bg-[#007AFF] transition-all duration-300" style={{ width: `${jobPct}%` }} />
          </div>
          <div className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-[12px] text-[#64748B]">
            <span>
              {t("Diproses", "Processed")} <b className="text-[#0F172A]">{formatNumber(liveJob.processed_items)}</b>/
              {formatNumber(liveJob.total_items)} ({jobPct}%)
            </span>
            <span>
              {t("Berhasil", "Succeeded")} <b className="text-[#059669]">{formatNumber(liveJob.success_items)}</b>
            </span>
            <span>
              {t("Gagal", "Failed")} <b className="text-[#DC2626]">{formatNumber(liveJob.failed_items)}</b>
            </span>
          </div>
        </div>
      )}

      {/* Sync settings: 1 store, 2 destination, 3 how to pick SKUs */}
      <div className="rounded-2xl border border-[#E6ECF5] bg-white shadow-xs">
        <div className="grid gap-5 p-5 max-sm:gap-4 max-sm:p-4 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.25fr)_minmax(0,1.25fr)] lg:divide-x lg:divide-[#EEF2F7]">
          {/* 1. Store */}
          <div className="min-w-0">
            {stepTitle(1, t("Toko", "Store"), true)}
            <select
              aria-label={t("Pilih toko", "Choose store")}
              value={storeId}
              onChange={(e) => setStoreId(e.target.value)}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] font-semibold text-[#0F172A]"
            >
              <option value="">{t("Semua toko (gabungan)", "All stores (combined)")}</option>
              {dbStores.map((st) => (
                <option key={st.id} value={st.id}>
                  {st.storeCode} — {st.storeName}
                </option>
              ))}
            </select>
            {storeId ? (
              <div className="mt-2 flex flex-wrap gap-1.5">
                {storeAccounts.length === 0 ? (
                  <span className="text-[12px] font-semibold text-[#B45309]">
                    {t("Toko ini belum punya akun marketplace yang terhubung.", "This store has no connected marketplace account yet.")}
                  </span>
                ) : (
                  storeAccounts.map((a) => (
                    <span
                      key={a.id}
                      className="inline-flex max-w-full items-center gap-1.5 rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] px-2 py-0.5 text-[11.5px] font-semibold text-[#0F172A]"
                    >
                      <ChannelBadge channel={a.channel_name || a.channel_code} className="h-3.5 w-3.5 rounded" />
                      <span className="truncate">{a.shop_name}</span>
                    </span>
                  ))
                )}
              </div>
            ) : (
              <p className="mt-2 text-[11.5px] text-[#92400E]">
                {t(
                  "Stok dikirim ke semua akun yang memetakan SKU tersebut, di semua toko.",
                  "Stock is sent to every account that maps the SKU, in every store.",
                )}
              </p>
            )}
            {storeIssue && (
              <p className="mt-2 text-[12px] font-semibold text-[#B91C1C]">
                {storeIssue}{" "}
                <a href="/integrations" className="underline">
                  {t("Buka Integrasi", "Open Integrations")}
                </a>
              </p>
            )}
          </div>

          {/* 2. Destination */}
          <div className="min-w-0 lg:pl-5">
            {stepTitle(2, t("Kirim stok ke", "Send stock to"), !!routePattern)}
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-2 xl:grid-cols-3">
              {ROUTE_OPTIONS.map((opt) => {
                const active = routePattern === opt.value;
                return (
                  <button
                    key={opt.value}
                    type="button"
                    aria-pressed={active}
                    onClick={() => setRoutePattern(opt.value)}
                    className={cn(
                      "flex h-11 items-center gap-2 rounded-xl border px-2.5 text-left text-[12.5px] font-semibold transition",
                      active
                        ? "border-[#007AFF] bg-[#E6F2FF] text-[#0055D4] ring-2 ring-[#007AFF]/15"
                        : "border-[#DCE3EE] bg-white text-[#334155] hover:border-[#94A3B8]",
                    )}
                  >
                    {opt.badge ? (
                      <ChannelBadge channel={opt.badge} className="h-5 w-5 shrink-0 rounded-md" />
                    ) : (
                      <Globe className={cn("h-5 w-5 shrink-0", active ? "text-[#007AFF]" : "text-[#64748B]")} />
                    )}
                    <span className="truncate">{opt.badge ? opt.label : t("Semua kanal", "All channels")}</span>
                  </button>
                );
              })}
            </div>
          </div>

          {/* 3. How to pick SKUs */}
          <div className="min-w-0 lg:pl-5">
            {stepTitle(3, t("Pilih SKU", "Pick SKUs"), !!mode)}
            <div className="grid grid-cols-2 gap-2">
              {SYNC_MODES.map((m) => {
                const active = mode === m.value;
                const Icon = m.icon;
                return (
                  <button
                    key={m.value}
                    type="button"
                    aria-pressed={active}
                    onClick={() => setMode(m.value)}
                    className={cn(
                      "flex items-start gap-2 rounded-xl border px-2.5 py-2 text-left transition",
                      active
                        ? "border-[#007AFF] bg-[#E6F2FF] ring-2 ring-[#007AFF]/15"
                        : "border-[#DCE3EE] bg-white hover:border-[#94A3B8]",
                    )}
                  >
                    <Icon className={cn("mt-0.5 h-4 w-4 shrink-0", active ? "text-[#007AFF]" : "text-[#94A3B8]")} />
                    <span className="min-w-0">
                      <span className={cn("block text-[12.5px] font-bold", active ? "text-[#0055D4]" : "text-[#0F172A]")}>{m.label}</span>
                      <span className="block truncate text-[10.5px] text-[#64748B]">{m.hint}</span>
                    </span>
                  </button>
                );
              })}
            </div>
          </div>
        </div>

        {canRun && (
          <div className="flex flex-col gap-3 border-t border-[#EEF2F7] bg-[#FAFBFD] px-5 py-3 max-sm:px-4 sm:flex-row sm:items-center sm:justify-between">
            <p className="flex items-center gap-2 text-[12.5px] text-[#475569]">
              <ArrowRight className="h-3.5 w-3.5 shrink-0 text-[#007AFF]" />
              {summary}
            </p>
            <div className="flex shrink-0 items-center gap-2 max-sm:hidden">
              {mode === "SELECTIVE" && selectedVariantIds.size > 0 && (
                <button
                  type="button"
                  onClick={() => setSelectedVariantIds(new Set())}
                  className="inline-flex h-9 items-center rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#475569] hover:bg-[#F8FAFC]"
                >
                  {t("Kosongkan pilihan", "Clear selection")}
                </button>
              )}
              {runButton("h-9 text-[12.5px]")}
            </div>
          </div>
        )}
      </div>

      {/* Stock table */}
      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs max-sm:p-3">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
          <div className="inline-flex rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] p-1 max-sm:grid max-sm:w-full max-sm:grid-cols-2">
            {(
              [
                ["parent", t("SKU induk", "Parent SKUs"), parentRows.length],
                ["variant", t("SKU variasi", "Variant SKUs"), totalRows],
              ] as const
            ).map(([key, label, count]) => (
              <button
                key={key}
                type="button"
                onClick={() => setViewTab(key)}
                className={cn(
                  "inline-flex items-center justify-center gap-2 rounded-lg px-3.5 py-1.5 text-[12px] font-semibold transition",
                  viewTab === key ? "bg-[#007AFF] text-white shadow-xs" : "text-[#475569] hover:text-[#0F172A]",
                )}
              >
                {label}
                <span
                  className={cn(
                    "rounded px-1.5 py-0.5 font-mono text-[10.5px]",
                    viewTab === key ? "bg-white/20 text-white" : "bg-white text-[#475569]",
                  )}
                >
                  {formatNumber(count)}
                </span>
              </button>
            ))}
          </div>
          <button
            type="button"
            onClick={selectAllFiltered}
            className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] px-3 text-[12px] font-semibold text-[#334155] hover:bg-[#F8FAFC] max-sm:hidden"
          >
            <CheckSquare className="h-3.5 w-3.5 text-[#007AFF]" />
            {rows.length > 0 && rows.every((r) => selectedVariantIds.has(r.variant_id))
              ? t("Batalkan pilihan", "Clear selection")
              : t("Pilih semua ({n})", "Select all ({n})", { n: formatNumber(rows.length) })}
          </button>
        </div>

        {/* Filters */}
        <div className="mb-4 flex flex-wrap items-center gap-2.5 max-sm:mb-3 max-sm:grid max-sm:grid-cols-2 max-sm:gap-2">
          <div className="relative max-sm:col-span-2">
            <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#94A3B8]" />
            <input
              value={searchQuery}
              onChange={(e) => {
                setSearchQuery(e.target.value);
                setPage(1);
              }}
              placeholder={t("Cari SKU atau nama produk...", "Search SKU or product name...")}
              className="h-9 w-64 rounded-xl border border-[#CBD5E1] pr-3 pl-9 text-[12.5px] max-sm:h-10 max-sm:w-full"
            />
          </div>
          <select
            aria-label={t("Gudang", "Warehouse")}
            value={warehouseFilter}
            onChange={(e) => {
              setWarehouseFilter(e.target.value);
              setPage(1);
            }}
            className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px] max-sm:w-full"
          >
            <option value="">{t("Semua gudang", "All warehouses")}</option>
            {(warehousesQuery.data?.items ?? []).map((w) => (
              <option key={w.id} value={w.id}>
                {w.code} — {w.name}
              </option>
            ))}
          </select>
          <select
            aria-label={t("Kanal", "Channel")}
            value={channelFilter}
            onChange={(e) => {
              setChannelFilter(e.target.value);
              setPage(1);
            }}
            className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px] max-sm:w-full"
          >
            <option value="">{t("Semua kanal", "All channels")}</option>
            <option value="SHOPEE">Shopee</option>
            {SHOW_LOOPA_SYNC && <option value="LOOPA">Loopa</option>}
          </select>
          <button
            type="button"
            aria-pressed={mismatchesOnly}
            onClick={() => {
              setMismatchesOnly((v) => !v);
              setPage(1);
            }}
            className={cn(
              "inline-flex h-9 items-center justify-center gap-1.5 rounded-xl border px-3 text-[12px] font-semibold transition max-sm:col-span-2",
              mismatchesOnly
                ? "border-[#F59E0B] bg-[#FFFBEB] text-[#B45309]"
                : "border-[#DCE3EE] bg-white text-[#334155] hover:border-[#94A3B8]",
            )}
          >
            <AlertTriangle className="h-3.5 w-3.5" />
            {t("Hanya stok selisih", "Only mismatched stock")}
          </button>
        </div>

        {inventoryQuery.isLoading ? (
          <p className="flex items-center justify-center gap-2 py-12 text-[12.5px] text-[#64748B]">
            <RefreshCw className="h-4 w-4 animate-spin text-[#007AFF]" />
            {t("Memuat data stok...", "Loading stock data...")}
          </p>
        ) : (viewTab === "parent" ? parentRows.length : pagedRows.length) === 0 ? (
          <div className="flex flex-col items-center gap-2 py-12 text-center">
            <span className="flex h-11 w-11 items-center justify-center rounded-2xl bg-[#F1F5F9] text-[#64748B]">
              <Boxes className="h-5 w-5" />
            </span>
            <p className="text-[13.5px] font-bold text-[#0F172A]">{t("Tidak ada SKU yang cocok", "No matching SKUs")}</p>
            <p className="text-[12px] text-[#64748B]">{t("Ubah pencarian atau filter.", "Change the search or filters.")}</p>
          </div>
        ) : viewTab === "parent" ? (
          <>
            {/* Phone: parent cards */}
            <ul className="divide-y divide-[#EEF2F7] overflow-hidden rounded-xl border border-[#E6ECF5] sm:hidden">
              {parentRows.map((p) => {
                const allSelected = p.variantIds.length > 0 && p.variantIds.every((vid) => selectedVariantIds.has(vid));
                return (
                  <li key={p.key} className={cn("flex gap-2.5 px-3 py-2.5", allSelected && "bg-[#F0F7FF]")}>
                    <span className="pt-0.5">
                      {selectBox(allSelected, () => toggleParent(p.variantIds, allSelected), t("Pilih SKU induk", "Select parent SKU"))}
                    </span>
                    <ProductThumb src={p.imageUrl} alt={p.productName} size={48} />
                    <div className="min-w-0 flex-1">
                      <div className="flex items-start justify-between gap-2">
                        <p className="line-clamp-2 text-[13px] leading-snug font-bold text-[#0F172A]">{p.productName}</p>
                        <span className="shrink-0 text-right">
                          <span className="block text-[15px] leading-none font-extrabold text-[#059669]">{formatNumber(p.availableStock)}</span>
                          <span className="text-[10px] text-[#64748B]">{t("tersedia", "available")}</span>
                        </span>
                      </div>
                      <p className="mt-0.5 truncate font-mono text-[11px] text-[#007AFF]">
                        {p.parentSku} · {p.warehouseCode}
                      </p>
                      <div className="mt-1">{stockTrio(p.physicalStock, p.reservedStock, p.safetyStock)}</div>
                      <div className="mt-1.5 flex items-center justify-between gap-2">
                        <span className="truncate text-[11px] text-[#64748B]">
                          {t("{n} varian", "{n} variants", { n: p.variantIds.length })}
                          {p.hasMismatch && <span className="ml-1.5 font-semibold text-[#B45309]">· {t("selisih", "mismatch")}</span>}
                        </span>
                        {canRun && (
                          <button
                            type="button"
                            disabled={rowSyncBlocked}
                            title={rowSyncHint}
                            onClick={() => {
                              setSelectedVariantIds(new Set(p.variantIds));
                              setMode("SELECTIVE");
                              void runInventorySync({ overrideMode: "SELECTIVE", overrideVariantIds: p.variantIds });
                            }}
                            className="inline-flex h-7 shrink-0 items-center gap-1 rounded-lg bg-[#E6F2FF] px-2.5 text-[11.5px] font-semibold text-[#007AFF] disabled:opacity-50"
                          >
                            <RefreshCw className="h-3 w-3" /> Sync
                          </button>
                        )}
                      </div>
                    </div>
                  </li>
                );
              })}
            </ul>

            {/* Desktop: parent table */}
            <div className="overflow-x-auto rounded-xl border border-[#E6ECF5] max-sm:hidden">
              <table className="w-full border-collapse text-left text-[12.5px]">
                <thead>
                  <tr className="border-b border-[#E6ECF5] bg-[#F8FAFC] text-[11px] font-bold tracking-wide text-[#64748B] uppercase">
                    <th className="w-10 px-3 py-2.5" />
                    <th className="px-3 py-2.5">{t("Produk & SKU induk", "Product & parent SKU")}</th>
                    <th className="px-3 py-2.5">{t("Gudang", "Warehouse")}</th>
                    <th className="px-3 py-2.5 text-right">{t("Fisik", "Physical")}</th>
                    <th className="px-3 py-2.5 text-right">{t("Dipesan", "Reserved")}</th>
                    <th className="px-3 py-2.5 text-right">{t("Pengaman", "Safety")}</th>
                    <th className="px-3 py-2.5 text-right">{t("Tersedia", "Available")}</th>
                    <th className="px-3 py-2.5 text-right" />
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#EEF2F7]">
                  {parentRows.map((p) => {
                    const allSelected = p.variantIds.length > 0 && p.variantIds.every((vid) => selectedVariantIds.has(vid));
                    const previewVariants =
                      p.variantNames.length <= 4
                        ? p.variantNames.join(", ")
                        : `${p.variantNames.slice(0, 4).join(", ")} +${p.variantNames.length - 4}`;
                    return (
                      <tr key={p.key} className={cn("hover:bg-[#FAFBFD]", allSelected && "bg-[#F0F7FF]")}>
                        <td className="px-3 py-2.5 text-center">
                          {selectBox(allSelected, () => toggleParent(p.variantIds, allSelected), t("Pilih SKU induk", "Select parent SKU"))}
                        </td>
                        <td className="max-w-[380px] px-3 py-2.5">
                          <div className="flex items-center gap-2.5">
                            <ProductThumb src={p.imageUrl} alt={p.productName} size={44} />
                            <div className="min-w-0">
                              <p className="truncate font-semibold text-[#0F172A]" title={p.productName}>
                                {p.productName}
                              </p>
                              <p className="truncate font-mono text-[11px] text-[#007AFF]">{p.parentSku}</p>
                              <p className="truncate text-[11px] text-[#64748B]">
                                {t("{n} varian", "{n} variants", { n: p.variantIds.length })}
                                {previewVariants ? ` · ${previewVariants}` : ""}
                                {p.hasMismatch && <span className="ml-1.5 font-semibold text-[#B45309]">· {t("selisih", "mismatch")}</span>}
                              </p>
                            </div>
                          </div>
                        </td>
                        <td className="px-3 py-2.5">
                          <span className="rounded-md bg-[#F1F5F9] px-2 py-0.5 font-mono text-[11px] font-semibold text-[#334155]">
                            {p.warehouseCode}
                          </span>
                        </td>
                        <td className="px-3 py-2.5 text-right font-mono font-semibold text-[#0F172A]">{formatNumber(p.physicalStock)}</td>
                        <td className="px-3 py-2.5 text-right font-mono text-[#D97706]">{formatNumber(p.reservedStock)}</td>
                        <td className="px-3 py-2.5 text-right font-mono text-[#64748B]">{formatNumber(p.safetyStock)}</td>
                        <td className="px-3 py-2.5 text-right">
                          <span className="rounded-lg bg-[#ECFDF5] px-2 py-0.5 font-mono text-[13px] font-extrabold text-[#059669]">
                            {formatNumber(p.availableStock)}
                          </span>
                        </td>
                        <td className="px-3 py-2.5 text-right">
                          <button
                            type="button"
                            disabled={rowSyncBlocked}
                            title={rowSyncHint}
                            onClick={() => {
                              setSelectedVariantIds(new Set(p.variantIds));
                              setMode("SELECTIVE");
                              void runInventorySync({ overrideMode: "SELECTIVE", overrideVariantIds: p.variantIds });
                            }}
                            className="inline-flex h-8 items-center gap-1 rounded-lg border border-[#B3D7FF] bg-[#E6F2FF] px-2.5 text-[11.5px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF] disabled:opacity-50"
                          >
                            <RefreshCw className="h-3 w-3" /> Sync
                          </button>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </>
        ) : (
          <>
            {/* Phone: variant cards */}
            <ul className="divide-y divide-[#EEF2F7] overflow-hidden rounded-xl border border-[#E6ECF5] sm:hidden">
              {pagedRows.map((r) => {
                const chosen = selectedVariantIds.has(r.variant_id);
                return (
                  <li key={`${r.variant_id}-${r.warehouse_id}`} className={cn("flex gap-2.5 px-3 py-2.5", chosen && "bg-[#F0F7FF]")}>
                    <span className="pt-0.5">{selectBox(chosen, () => toggleVariant(r.variant_id), t("Pilih SKU", "Select SKU"))}</span>
                    <ProductThumb src={r.image_url} alt={r.product_name} size={48} />
                    <div className="min-w-0 flex-1">
                      <div className="flex items-start justify-between gap-2">
                        <p className="line-clamp-2 text-[13px] leading-snug font-bold text-[#0F172A]">
                          {r.product_name}
                          {r.variant_name && <span className="font-medium text-[#64748B]"> · {r.variant_name}</span>}
                        </p>
                        <span className="shrink-0 text-right">
                          <span className="block text-[15px] leading-none font-extrabold text-[#059669]">{formatNumber(r.available_stock)}</span>
                          <span className="text-[10px] text-[#64748B]">{t("tersedia", "available")}</span>
                        </span>
                      </div>
                      <p className="mt-0.5 truncate font-mono text-[11px] text-[#007AFF]">
                        {r.master_sku} · {r.warehouse_code || "WH-MAIN"}
                      </p>
                      <div className="mt-1">{stockTrio(r.physical_stock, r.reserved_stock, r.safety_stock)}</div>
                      <div className="mt-1.5 flex items-center justify-between gap-2">
                        <div className="flex min-w-0 flex-wrap gap-1">
                          {(r.mapped_channels ?? []).map((ch) => (
                            <span
                              key={ch}
                              className={cn(
                                "inline-flex items-center gap-1 rounded-md border px-1.5 py-0.5 text-[10.5px] font-semibold",
                                r.has_mismatch ? "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]" : "border-[#E2E8F0] bg-[#F8FAFC] text-[#334155]",
                              )}
                            >
                              <ChannelBadge channel={ch} className="h-3 w-3 rounded-xs" />
                              {r.last_synced_stock?.[ch] ?? r.channel_reported?.[ch] ?? 0}
                            </span>
                          ))}
                        </div>
                        {canRun && (
                          <button
                            type="button"
                            disabled={rowSyncBlocked}
                            title={rowSyncHint}
                            onClick={() => void runInventorySync({ overrideMode: "SINGLE", singleVariantId: r.variant_id })}
                            className="inline-flex h-7 shrink-0 items-center gap-1 rounded-lg bg-[#E6F2FF] px-2.5 text-[11.5px] font-semibold text-[#007AFF] disabled:opacity-50"
                          >
                            <RefreshCw className="h-3 w-3" /> Sync
                          </button>
                        )}
                      </div>
                    </div>
                  </li>
                );
              })}
            </ul>

            {/* Desktop: variant table */}
            <div className="overflow-x-auto rounded-xl border border-[#E6ECF5] max-sm:hidden">
              <table className="w-full border-collapse text-left text-[12.5px]">
                <thead>
                  <tr className="border-b border-[#E6ECF5] bg-[#F8FAFC] text-[11px] font-bold tracking-wide text-[#64748B] uppercase">
                    <th className="w-10 px-3 py-2.5" />
                    <th className="px-3 py-2.5">{t("Produk & SKU variasi", "Product & variant SKU")}</th>
                    <th className="px-3 py-2.5">{t("Gudang", "Warehouse")}</th>
                    <th className="px-3 py-2.5 text-right">{t("Fisik", "Physical")}</th>
                    <th className="px-3 py-2.5 text-right">{t("Dipesan", "Reserved")}</th>
                    <th className="px-3 py-2.5 text-right">{t("Pengaman", "Safety")}</th>
                    <th className="px-3 py-2.5 text-right">{t("Tersedia", "Available")}</th>
                    <th className="px-3 py-2.5">{t("Stok di kanal", "Stock on channels")}</th>
                    <th className="px-3 py-2.5 text-right" />
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#EEF2F7]">
                  {pagedRows.map((r) => {
                    const chosen = selectedVariantIds.has(r.variant_id);
                    return (
                      <tr key={`${r.variant_id}-${r.warehouse_id}`} className={cn("hover:bg-[#F8FAFC]", chosen && "bg-[#F0F7FF]")}>
                        <td className="px-3 py-2.5 text-center">
                          {selectBox(chosen, () => toggleVariant(r.variant_id), t("Pilih SKU", "Select SKU"))}
                        </td>
                        <td className="max-w-[340px] px-3 py-2.5">
                          <div className="flex items-center gap-2.5">
                            <ProductThumb src={r.image_url} alt={r.product_name} size={40} />
                            <div className="min-w-0">
                              <p className="truncate font-semibold text-[#0F172A]" title={r.product_name}>
                                {r.product_name}
                              </p>
                              <p className="truncate text-[11px] text-[#64748B]">
                                <span className="font-mono text-[#007AFF]">{r.master_sku}</span>
                                {r.variant_name ? ` · ${r.variant_name}` : ""}
                              </p>
                            </div>
                          </div>
                        </td>
                        <td className="px-3 py-2.5">
                          <span className="rounded-md bg-[#F1F5F9] px-2 py-0.5 font-mono text-[11px] font-semibold text-[#334155]">
                            {r.warehouse_code || "WH-MAIN"}
                          </span>
                        </td>
                        <td className="px-3 py-2.5 text-right font-mono font-semibold text-[#0F172A]">{formatNumber(r.physical_stock)}</td>
                        <td className="px-3 py-2.5 text-right font-mono text-[#D97706]">{formatNumber(r.reserved_stock)}</td>
                        <td className="px-3 py-2.5 text-right font-mono text-[#64748B]">{formatNumber(r.safety_stock)}</td>
                        <td className="px-3 py-2.5 text-right">
                          <span className="rounded-lg bg-[#ECFDF5] px-2 py-0.5 font-mono text-[13px] font-extrabold text-[#059669]">
                            {formatNumber(r.available_stock)}
                          </span>
                        </td>
                        <td className="px-3 py-2.5">
                          <div className="flex flex-wrap items-center gap-1.5">
                            {(r.mapped_channels ?? []).map((ch) => {
                              const kilat = r.shopee_warehouse_stock?.[ch] ?? 0;
                              return (
                                <span
                                  key={ch}
                                  title={t("Jatah {a} · terakhir terkirim {s}", "Allocated {a} · last sent {s}", {
                                    a: r.channel_allocation?.[ch] ?? r.available_stock,
                                    s: r.last_synced_stock?.[ch] ?? r.channel_reported?.[ch] ?? 0,
                                  })}
                                  className={cn(
                                    "inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-[11px]",
                                    r.has_mismatch ? "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]" : "border-[#E2E8F0] bg-[#F8FAFC] text-[#334155]",
                                  )}
                                >
                                  <ChannelBadge channel={ch} className="h-3.5 w-3.5 rounded-xs" />
                                  <b>{r.last_synced_stock?.[ch] ?? r.channel_reported?.[ch] ?? 0}</b>
                                  <span className="text-[#94A3B8]">/ {r.channel_allocation?.[ch] ?? r.available_stock}</span>
                                  {kilat > 0 && <span className="font-semibold text-[#0369A1]">· Kilat {kilat}</span>}
                                </span>
                              );
                            })}
                            {r.has_mismatch && <EnterpriseStatusBadge status="MISMATCHED" label={t("Selisih", "Mismatch")} />}
                          </div>
                        </td>
                        <td className="px-3 py-2.5 text-right">
                          {canRun && (
                            <button
                              type="button"
                              disabled={rowSyncBlocked}
                              title={rowSyncHint}
                              onClick={() => void runInventorySync({ overrideMode: "SINGLE", singleVariantId: r.variant_id })}
                              className="inline-flex h-8 items-center gap-1 rounded-lg border border-[#B3D7FF] bg-[#E6F2FF] px-2.5 text-[11.5px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF] disabled:opacity-50"
                            >
                              <RefreshCw className="h-3 w-3" /> Sync
                            </button>
                          )}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </>
        )}

        <div className="mt-3 flex items-center justify-between gap-2 text-[12px] text-[#64748B] max-sm:text-[11.5px]">
          <span className="min-w-0 truncate">
            {t("{shown} dari {total} SKU", "{shown} of {total} SKUs", {
              shown: formatNumber(pagedRows.length),
              total: formatNumber(totalRows),
            })}
          </span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={page <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
              className="rounded-lg border border-[#DCE3EE] px-2.5 py-1 font-semibold disabled:opacity-40"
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
              className="rounded-lg border border-[#DCE3EE] px-2.5 py-1 font-semibold disabled:opacity-40"
            >
              {t("Berikutnya", "Next")}
            </button>
          </div>
        </div>
      </div>

      {/* Phone: main action above the bottom dock */}
      {canRun && mode && mode !== "SINGLE" && (
        <div className="fixed inset-x-3 bottom-[calc(84px+env(safe-area-inset-bottom))] z-30 flex gap-2 rounded-2xl border border-[#CCE4FF] bg-white/95 p-2 shadow-[0_14px_40px_-12px_rgba(15,23,42,0.45)] backdrop-blur sm:hidden">
          {mode === "SELECTIVE" && selectedVariantIds.size > 0 && (
            <button
              type="button"
              onClick={() => setSelectedVariantIds(new Set())}
              className="inline-flex h-10 items-center justify-center rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] font-semibold text-[#475569]"
            >
              {t("Kosongkan", "Clear")}
            </button>
          )}
          {runButton("h-10 flex-1 text-[12.5px]")}
        </div>
      )}

      {/* Bulk SKU drawer */}
      <DetailDrawer
        open={bulkModalOpen}
        onClose={() => setBulkModalOpen(false)}
        title={t("Sinkron stok dari daftar SKU", "Sync stock from a SKU list")}
        subtitle={t(
          "Tempel daftar SKU (pisahkan dengan baris baru atau koma). Stoknya dikirim dari PROViO ke {ch}.",
          "Paste a list of SKUs (one per line or comma-separated). Their stock is sent from PROViO to {ch}.",
          { ch: routeName || t("kanal tujuan", "the destination channel") },
        )}
      >
        <div className="space-y-4">
          <div>
            <label htmlFor="bulk-skus" className="mb-1.5 block text-[12px] font-semibold">
              {t("Daftar SKU", "SKU list")} *
            </label>
            <textarea
              id="bulk-skus"
              rows={8}
              value={bulkSkuText}
              onChange={(e) => setBulkSkuText(e.target.value)}
              placeholder={"TIE-BLACK-001\nTIE-NAVY-002\nSHIRT-WHT-L"}
              className="w-full rounded-xl border border-[#CBD5E1] p-3 font-mono text-[12.5px]"
            />
            <p className="mt-1 text-[11.5px] text-[#64748B]">
              {t("{n} SKU terdeteksi", "{n} SKUs detected", {
                n: bulkSkuText.split(/[\n,;]+/).map((s) => s.trim()).filter(Boolean).length,
              })}
            </p>
          </div>
          <button
            type="button"
            disabled={submitting}
            onClick={() => {
              const skus = bulkSkuText
                .split(/[\n,;]+/)
                .map((s) => s.trim())
                .filter(Boolean);
              void runInventorySync({ overrideMode: "BULK", bulkSkus: skus });
            }}
            className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
          >
            <Play className="h-4 w-4" />
            {submitting ? t("Menjadwalkan...", "Scheduling...") : t("Mulai sinkron stok", "Start stock sync")}
          </button>
        </div>
      </DetailDrawer>
    </div>
  );
}
