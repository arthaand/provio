"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowRight,
  Boxes,
  CheckSquare,
  Pause,
  Play,
  RefreshCw,
  Search,
  ShieldCheck,
  Square,
  Store,
  XCircle,
} from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import {
  DetailDrawer,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import {
  formatRouteLabel,
  type InventorySyncRoutePattern,
  type InventorySyncRow,
  type SyncJobSummary,
} from "@/features/synchub/types";
import { api, errorMessage } from "@/lib/api/client";
import type { Page, Warehouse } from "@/lib/api/types";
import { useCan, useSession } from "@/lib/auth/session";
import { type ApiChannelAccount, useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

type SyncMode = "FULL" | "SELECTIVE" | "SINGLE" | "BULK";

const SYNC_MODES: { value: SyncMode; label: string; hint: string }[] = [
  { value: "FULL", label: "Full Sync", hint: "Semua SKU terpetakan" },
  { value: "SELECTIVE", label: "Selective SKU", hint: "Centang SKU di tabel" },
  { value: "SINGLE", label: "Single SKU", hint: "Tombol Sync per baris" },
  { value: "BULK", label: "Bulk SKU", hint: "Tempel daftar SKU" },
];

// Shared with Product Synchronization so both pages keep the same store.
const STORE_KEY = "provio_sync_store";

const ROUTE_CHANNELS: Record<InventorySyncRoutePattern, { source: string; dest: string[] }> = {
  SHOPEE_TO_PROVIO_TO_LOOPA: { source: "SHOPEE", dest: ["LOOPA"] },
  PROVIO_TO_SHOPEE: { source: "", dest: ["SHOPEE"] },
  PROVIO_TO_LOOPA: { source: "", dest: ["LOOPA"] },
  PROVIO_TO_TIKTOK: { source: "", dest: ["TIKTOK_SHOP"] },
  PROVIO_TO_TOKOPEDIA: { source: "", dest: ["TOKOPEDIA"] },
  PROVIO_TO_SHOPIFY: { source: "", dest: ["SHOPIFY"] },
  PROVIO_TO_ALL_CHANNELS: { source: "", dest: ["SHOPEE", "LOOPA", "TIKTOK_SHOP", "TOKOPEDIA", "SHOPIFY"] },
};

export function InventorySyncView() {
  const { tr } = useLocale();
  const me = useSession();
  const queryClient = useQueryClient();
  const canRead = useCan("inventory:read");
  const canRun = useCan("sync:run");
  const storeKey = `${STORE_KEY}:${me.merchant_id}`;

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
  const { visibleStores, activeStore } = useSellerStores();
  const [storeId, setStoreIdState] = useState("");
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
    setStoreIdState(id);
    setSelectedVariantIds(new Set());
    setPage(1);
    try {
      window.sessionStorage.setItem(storeKey, id);
    } catch {
      /* storage unavailable */
    }
  }
  const routeChannels = routePattern ? ROUTE_CHANNELS[routePattern] : null;
  const missingChannels = routeChannels
    ? [routeChannels.source, ...routeChannels.dest].filter(
      (ch) => ch && !storeAccounts.some((a) => a.channel_code === ch),
    )
    : [];
  const storeIssue =
    !storeId || !routeChannels
      ? ""
      : routeChannels.dest.length > 1 && !routeChannels.source
        ? missingChannels.length === routeChannels.dest.length
          ? `Store ${selectedStore?.storeCode ?? ""} belum punya akun Shopee maupun Loopa yang terhubung.`
          : ""
        : missingChannels.length > 0
          ? `Store ${selectedStore?.storeCode ?? ""} belum punya akun ${missingChannels.join(" / ")} yang terhubung.`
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
      setToast({ tone: "err", msg: "Pilih Arah Sinkronisasi Inventory terlebih dahulu sebelum menjalankan sync." });
      return;
    }
    if (!effectiveMode) {
      setToast({ tone: "err", msg: "Pilih Mode Sinkronisasi SKU terlebih dahulu." });
      return;
    }
    if (storeIssue) {
      setToast({ tone: "err", msg: storeIssue });
      return;
    }
    if (effectiveMode === "SELECTIVE" && variantIds.length === 0) {
      setToast({ tone: "err", msg: "Pilih minimal satu Master SKU pada tabel untuk Selective SKU Sync." });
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
        msg: `Inventory Sync (${formatRouteLabel(job.route_pattern)}) dijadwalkan untuk ${job.total_items} item SKU${selectedStore ? ` di Store ${selectedStore.storeCode} — ${selectedStore.storeName}` : " (semua store)"} (Job #${job.id.slice(0, 8)}).`,
      });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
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

  const liveJob = activeJobQuery.data?.job;

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={tr("sync.invCategory")}
        title={tr("sync.invTitle")}
        description={tr("sync.invDesc")}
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

      {/* Canonical Formula & Governance Banner */}
      <div className="grid gap-3.5 lg:grid-cols-2">
        <div className="rounded-2xl border border-[#CCE4FF] bg-[#E6F2FF]/70 p-4">
          <div className="flex items-center gap-2 text-[12px] font-extrabold text-[#007AFF] uppercase">
            <ShieldCheck className="h-4 w-4" />
            <span>Alur & Rumus Otoritatif Stok Terpusat</span>
          </div>
          <div className="mt-2 flex flex-wrap items-center gap-2 text-[12.5px] font-bold text-[#0F172A]">
            <span className="rounded-lg bg-white px-2.5 py-1">Warehouse Inventory</span>
            <ArrowRight className="h-3.5 w-3.5 text-[#007AFF]" />
            <span className="rounded-lg bg-[#007AFF] px-2.5 py-1 text-white">PROVIO Inventory</span>
            <ArrowRight className="h-3.5 w-3.5 text-[#007AFF]" />
            <span className="rounded-lg bg-white px-2.5 py-1">Channel Inventory</span>
          </div>
          <p className="mt-2 font-mono text-[12px] font-bold text-[#003D80]">
            Available Stock = Physical Stock − Reserved Stock − Safety Stock
          </p>
        </div>

        <div className="rounded-2xl border border-[#FDE68A] bg-[#FFFBEB]/70 p-4 text-[12.5px] text-[#92400E]">
          <div className="flex items-center gap-2 font-extrabold uppercase">
            <AlertTriangle className="h-4 w-4 text-[#D97706]" />
            <span>Perlindungan Integritas Stok Master</span>
          </div>
          <p className="mt-1.5 leading-relaxed">
            PROVIO <strong>tidak pernah menggunakan stok channel sebagai sumber utama secara otomatis</strong> tanpa
            proses validasi dan rekonsiliasi. Kegagalan API pada salah satu channel tidak mengubah saldo buku besar
            gudang PROVIO.
          </p>
        </div>
      </div>

      {/* Live Inventory Sync Progress */}
      {liveJob && (
        <div className="rounded-2xl border border-[#B3D7FF] bg-white p-4 shadow-xs">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <span className="font-mono text-[12px] font-bold text-[#007AFF]">JOB #{liveJob.id.slice(0, 8)}</span>
              <EnterpriseStatusBadge status={liveJob.status} />
              <span className="text-[12.5px] font-bold text-[#0F172A]">
                {formatRouteLabel(liveJob.route_pattern)} · {liveJob.processed_items}/{liveJob.total_items} diproses (
                {liveJob.success_items} sukses, {liveJob.failed_items} gagal)
              </span>
            </div>
            {canRun && (
              <div className="flex items-center gap-1.5">
                {liveJob.status === "PROCESSING" && (
                  <button
                    type="button"
                    onClick={() => void handleControl("PAUSE")}
                    className="inline-flex h-8 items-center gap-1 rounded-lg border border-[#CBD5E1] px-2.5 text-[11.5px] font-semibold"
                  >
                    <Pause className="h-3.5 w-3.5" /> Pause
                  </button>
                )}
                {liveJob.status === "PAUSED" && (
                  <button
                    type="button"
                    onClick={() => void handleControl("RESUME")}
                    className="inline-flex h-8 items-center gap-1 rounded-lg bg-[#007AFF] px-2.5 text-[11.5px] font-semibold text-white"
                  >
                    <Play className="h-3.5 w-3.5" /> Resume
                  </button>
                )}
                {(liveJob.status === "PROCESSING" || liveJob.status === "PENDING" || liveJob.status === "PAUSED") && (
                  <button
                    type="button"
                    onClick={() => void handleControl("CANCEL")}
                    className="inline-flex h-8 items-center gap-1 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-2.5 text-[11.5px] font-semibold text-[#B91C1C]"
                  >
                    <XCircle className="h-3.5 w-3.5" /> Cancel
                  </button>
                )}
              </div>
            )}
          </div>
        </div>
      )}

      {/* Store scope */}
      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            <h2 className="flex items-center gap-1.5 text-[14.5px] font-bold text-[#0F172A]">
              <Store className="h-4 w-4 text-[#007AFF]" /> Toko yang Disinkronkan
            </h2>
            <p className="text-[12px] text-[#64748B]">
              Stok tetap satu pusat (PROVIO). Memilih store membatasi tabel ke SKU yang terpetakan di akun store itu, dan
              stok hanya dikirim ke akun Shopee/Loopa milik store tersebut.
            </p>
          </div>
          <select
            aria-label="Pilih store"
            value={storeId}
            onChange={(e) => setStoreId(e.target.value)}
            className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] font-semibold text-[#0F172A] sm:w-[320px]"
          >
            <option value="">Semua Store (gabungan)</option>
            {dbStores.map((st) => (
              <option key={st.id} value={st.id}>
                {st.storeCode} — {st.storeName}
              </option>
            ))}
          </select>
        </div>
        {storeId ? (
          <div className="mt-3 flex flex-wrap items-center gap-2">
            {storeAccounts.length === 0 ? (
              <span className="text-[12.5px] font-semibold text-[#B45309]">
                Store ini belum punya akun marketplace yang terhubung.
              </span>
            ) : (
              storeAccounts.map((a) => (
                <span
                  key={a.id}
                  className="inline-flex max-w-full items-center gap-1.5 rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] px-2.5 py-1 text-[12px] font-semibold text-[#0F172A]"
                >
                  <ChannelBadge channel={a.channel_name || a.channel_code} className="h-4 w-4 rounded" />
                  <span className="truncate">{a.shop_name}</span>
                  <span className="font-mono text-[10.5px] text-[#94A3B8]">{a.external_shop_id}</span>
                </span>
              ))
            )}
          </div>
        ) : (
          <p className="mt-3 rounded-lg border border-[#FDE68A] bg-[#FFFBEB] px-3 py-2 text-[12px] text-[#92400E]">
            Mode gabungan: stok setiap SKU dikirim ke semua akun channel tujuan yang memetakannya, di semua store.
          </p>
        )}
        {storeIssue && (
          <p className="mt-2.5 text-[12px] font-semibold text-[#B91C1C]">
            {storeIssue}{" "}
            <a href="/integrations" className="underline">
              Buka Integrations
            </a>
          </p>
        )}
      </div>

      {/* Direction & Sync Mode Controls */}
      <div className="grid gap-4 rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs lg:grid-cols-2">
        <div>
          <p className="mb-2 text-[12px] font-bold text-[#334155] uppercase">Arah Sinkronisasi Inventory</p>
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
            {(
              [
                { value: "SHOPEE_TO_PROVIO_TO_LOOPA", label: "Shopee → PROVIO → Loopa" },
                { value: "PROVIO_TO_SHOPEE", label: "PROVIO → Shopee" },
                { value: "PROVIO_TO_LOOPA", label: "PROVIO → Loopa" },
                { value: "PROVIO_TO_TIKTOK", label: "PROVIO → TikTok Shop" },
                { value: "PROVIO_TO_TOKOPEDIA", label: "PROVIO → Tokopedia" },
                { value: "PROVIO_TO_SHOPIFY", label: "PROVIO → Shopify" },
                { value: "PROVIO_TO_ALL_CHANNELS", label: "PROVIO → All Channels" },
              ] as const
            ).map((opt) => (
              <button
                key={opt.value}
                type="button"
                onClick={() => setRoutePattern(opt.value)}
                className={cn(
                  "rounded-xl border px-3 py-2.5 text-[12px] font-bold transition",
                  routePattern === opt.value
                    ? "border-[#007AFF] bg-[#007AFF] text-white"
                    : "border-[#DCE3EE] bg-white text-[#334155] hover:bg-[#F8FAFC]",
                )}
              >
                {opt.label}
              </button>
            ))}
          </div>
        </div>

        <div>
          <p className="mb-2 text-[12px] font-bold text-[#334155] uppercase">Mode Sinkronisasi SKU</p>
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
            {SYNC_MODES.map((m) => (
              <button
                key={m.value}
                type="button"
                aria-pressed={mode === m.value}
                onClick={() => setMode(m.value)}
                className={cn(
                  "rounded-xl border px-2.5 py-2 text-left transition",
                  mode === m.value
                    ? "border-[#007AFF] bg-[#E6F2FF] text-[#007AFF]"
                    : "border-[#DCE3EE] bg-white text-[#334155] hover:bg-[#F8FAFC]",
                )}
              >
                <span className="block text-[12px] font-bold">{m.label}</span>
                <span className={cn("block text-[11px]", mode === m.value ? "text-[#3D8BFF]" : "text-[#94A3B8]")}>
                  {m.hint}
                </span>
              </button>
            ))}
          </div>
        </div>

        {canRun && (
          <div className="flex flex-col gap-3 border-t border-[#F1F5F9] pt-4 sm:flex-row sm:items-center sm:justify-between lg:col-span-2">
            <p className="text-[12.5px] text-[#475569]">
              {!routePattern
                ? "Pilih arah sinkronisasi terlebih dahulu."
                : !mode
                  ? "Pilih mode sinkronisasi SKU."
                  : mode === "FULL"
                    ? `Kirim stok semua SKU terpetakan · ${formatRouteLabel(routePattern)}.`
                    : mode === "SELECTIVE"
                      ? selectedVariantIds.size > 0
                        ? `${formatNumber(selectedVariantIds.size)} SKU dipilih · ${formatRouteLabel(routePattern)}.`
                        : "Centang SKU di tabel di bawah."
                      : mode === "SINGLE"
                        ? "Klik Sync pada baris SKU di tabel di bawah."
                        : `Tempel daftar SKU · ${formatRouteLabel(routePattern)}.`}
            </p>
            <div className="flex shrink-0 items-center gap-2">
              {mode === "SELECTIVE" && selectedVariantIds.size > 0 && (
                <button
                  type="button"
                  onClick={() => setSelectedVariantIds(new Set())}
                  className="inline-flex h-9 items-center rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#475569] hover:bg-[#F8FAFC]"
                >
                  Kosongkan pilihan
                </button>
              )}
              {mode === "BULK" ? (
                <button
                  type="button"
                  disabled={!routePattern || !!storeIssue}
                  onClick={() => setBulkModalOpen(true)}
                  className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
                >
                  <Boxes className="h-4 w-4" />
                  <span>Isi daftar SKU</span>
                </button>
              ) : mode !== "SINGLE" ? (
                <button
                  type="button"
                  disabled={
                    submitting ||
                    !routePattern ||
                    !mode ||
                    !!storeIssue ||
                    (mode === "SELECTIVE" && selectedVariantIds.size === 0)
                  }
                  onClick={() => void runInventorySync()}
                  className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
                >
                  <Play className="h-4 w-4" />
                  <span>
                    {submitting
                      ? "Menjadwalkan..."
                      : mode === "SELECTIVE"
                        ? `Sync ${formatNumber(selectedVariantIds.size)} SKU`
                        : mode === "FULL"
                          ? "Jalankan Full Sync"
                          : "Jalankan Sync"}
                  </span>
                </button>
              ) : null}
            </div>
          </div>
        )}
      </div>

      {/* Inventory Balances & Channel Stock Table */}
      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3 border-b border-[#F1F5F9] pb-3">
          <div className="inline-flex rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] p-1">
            <button
              type="button"
              onClick={() => setViewTab("parent")}
              className={cn(
                "inline-flex items-center gap-2 rounded-lg px-3.5 py-1.5 text-[12px] font-semibold transition",
                viewTab === "parent"
                  ? "bg-[#007AFF] text-white shadow-xs"
                  : "text-[#475569] hover:text-[#0F172A]",
              )}
            >
              <span>SKU Induk</span>
              <span
                className={cn(
                  "rounded px-1.5 py-0.5 font-mono text-[10.5px]",
                  viewTab === "parent" ? "bg-white/20 text-white" : "bg-white text-[#475569]",
                )}
              >
                {formatNumber(parentRows.length)}
              </span>
            </button>
            <button
              type="button"
              onClick={() => setViewTab("variant")}
              className={cn(
                "inline-flex items-center gap-2 rounded-lg px-3.5 py-1.5 text-[12px] font-semibold transition",
                viewTab === "variant"
                  ? "bg-[#007AFF] text-white shadow-xs"
                  : "text-[#475569] hover:text-[#0F172A]",
              )}
            >
              <span>SKU Variasi</span>
              <span
                className={cn(
                  "rounded px-1.5 py-0.5 font-mono text-[10.5px]",
                  viewTab === "variant" ? "bg-white/20 text-white" : "bg-white text-[#475569]",
                )}
              >
                {formatNumber(totalRows)}
              </span>
            </button>
          </div>
        </div>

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
                placeholder="Cari Master SKU atau nama produk..."
                className="h-9 w-64 rounded-xl border border-[#CBD5E1] pr-3 pl-9 text-[12.5px]"
              />
            </div>
            <select
              value={warehouseFilter}
              onChange={(e) => {
                setWarehouseFilter(e.target.value);
                setPage(1);
              }}
              className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px]"
            >
              <option value="">Semua Warehouse</option>
              {(warehousesQuery.data?.items ?? []).map((w) => (
                <option key={w.id} value={w.id}>
                  {w.code} — {w.name}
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
              <option value="LOOPA">Loopa</option>
            </select>
            <label className="inline-flex cursor-pointer items-center gap-2 rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] px-3 py-1.5 text-[12px] font-semibold text-[#334155]">
              <input
                type="checkbox"
                checked={mismatchesOnly}
                onChange={(e) => {
                  setMismatchesOnly(e.target.checked);
                  setPage(1);
                }}
              />
              <span>Hanya Mismatch Stok</span>
            </label>
          </div>

          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={selectAllFiltered}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] px-3 text-[12px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
            >
              <CheckSquare className="h-3.5 w-3.5 text-[#007AFF]" />
              <span>Select All ({formatNumber(rows.length)})</span>
            </button>
          </div>
        </div>

        {viewTab === "parent" ? (
          <div className="overflow-x-auto rounded-xl border border-[#E6ECF5]">
            <table className="w-full border-collapse text-left text-[12.5px]">
              <thead>
                <tr className="border-b border-[#E6ECF5] bg-[#F8FAFC] text-[11px] font-bold tracking-wider text-[#64748B] uppercase">
                  <th className="w-10 px-3 py-2.5 text-center">Pilih</th>
                  <th className="px-3 py-2.5">SKU Induk, Produk & Variasi</th>
                  <th className="px-3 py-2.5">Warehouse</th>
                  <th className="px-3 py-2.5 text-right">Varian</th>
                  <th className="px-3 py-2.5 text-right">Total Physical</th>
                  <th className="px-3 py-2.5 text-right">Total Reserved</th>
                  <th className="px-3 py-2.5 text-right">Total Safety</th>
                  <th className="px-3 py-2.5 text-right">Total Available</th>
                  <th className="px-3 py-2.5 text-right">Sync SKU Induk</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#EEF2F7]">
                {inventoryQuery.isLoading ? (
                  <tr>
                    <td colSpan={9} className="px-4 py-10 text-center text-[#64748B]">
                      Memuat data stok gudang...
                    </td>
                  </tr>
                ) : parentRows.length === 0 ? (
                  <tr>
                    <td colSpan={9} className="px-4 py-10 text-center text-[#64748B]">
                      Belum ada SKU gudang yang sesuai filter.
                    </td>
                  </tr>
                ) : (
                  parentRows.map((p) => {
                    const allSelected =
                      p.variantIds.length > 0 && p.variantIds.every((vid) => selectedVariantIds.has(vid));
                    const previewVariants =
                      p.variantNames.length <= 4
                        ? p.variantNames.join(", ")
                        : `${p.variantNames.slice(0, 4).join(", ")} (+${p.variantNames.length - 4} lainnya)`;
                    return (
                      <tr key={p.key} className={cn("hover:bg-[#FAFBFD]", allSelected && "bg-[#F0F7FF]")}>
                        <td className="px-3 py-2.5 text-center">
                          <button
                            type="button"
                            onClick={() => {
                              setSelectedVariantIds((prev) => {
                                const next = new Set(prev);
                                if (allSelected) {
                                  for (const vid of p.variantIds) next.delete(vid);
                                } else {
                                  for (const vid of p.variantIds) next.add(vid);
                                }
                                return next;
                              });
                              if (!allSelected) setMode("SELECTIVE");
                            }}
                            className="inline-flex items-center justify-center text-[#007AFF]"
                          >
                            {allSelected ? <CheckSquare className="h-4 w-4" /> : <Square className="h-4 w-4 text-[#94A3B8]" />}
                          </button>
                        </td>
                        <td className="px-3 py-2.5">
                          <p className="font-mono text-[12.5px] font-bold text-[#007AFF]">{p.parentSku}</p>
                          <p className="max-w-[300px] truncate text-[12px] font-semibold text-[#0F172A]">
                            {p.productName}
                          </p>
                          {previewVariants ? (
                            <p className="max-w-[300px] truncate text-[11px] text-[#64748B]">
                              Variasi: {previewVariants}
                            </p>
                          ) : null}
                        </td>
                        <td className="px-3 py-2.5 font-mono text-[12px] font-semibold text-[#334155]">
                          {p.warehouseCode}
                        </td>
                        <td className="px-3 py-2.5 text-right font-semibold text-[#0F172A]">
                          {p.variantIds.length}
                        </td>
                        <td className="px-3 py-2.5 text-right font-semibold text-[#0F172A]">
                          {formatNumber(p.physicalStock)}
                        </td>
                        <td className="px-3 py-2.5 text-right text-[#475569]">{formatNumber(p.reservedStock)}</td>
                        <td className="px-3 py-2.5 text-right text-[#475569]">{formatNumber(p.safetyStock)}</td>
                        <td className="px-3 py-2.5 text-right font-bold text-[#059669]">
                          {formatNumber(p.availableStock)}
                        </td>
                        <td className="px-3 py-2.5 text-right">
                          <button
                            type="button"
                            disabled={!canRun || submitting}
                            onClick={() => {
                              setSelectedVariantIds(new Set(p.variantIds));
                              setMode("SELECTIVE");
                              void runInventorySync({ overrideMode: "SELECTIVE", overrideVariantIds: p.variantIds });
                            }}
                            className="inline-flex h-8 items-center gap-1 rounded-lg border border-[#B3D7FF] bg-[#E6F2FF] px-2.5 text-[11.5px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF] disabled:opacity-50"
                          >
                            <RefreshCw className="h-3 w-3" />
                            <span>Sync</span>
                          </button>
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>
        ) : (
          <div className="overflow-x-auto rounded-xl border border-[#E6ECF5]">
            <table className="w-full border-collapse text-left text-[12.5px]">
              <thead>
                <tr className="border-b border-[#E6ECF5] bg-[#F8FAFC] text-[11px] font-bold tracking-wider text-[#64748B] uppercase">
                  <th className="w-10 px-3 py-2.5 text-center">Pilih</th>
                  <th className="px-3 py-2.5">SKU Variasi & SKU Induk</th>
                  <th className="px-3 py-2.5">Warehouse</th>
                  <th className="px-3 py-2.5 text-right">Physical</th>
                  <th className="px-3 py-2.5 text-right">Reserved</th>
                  <th className="px-3 py-2.5 text-right">Safety</th>
                  <th className="px-3 py-2.5 text-right">Available</th>
                  <th className="px-3 py-2.5">Channel Allocation & Last Synced</th>
                  <th className="px-3 py-2.5 text-right">Single Sync</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#EEF2F7]">
                {inventoryQuery.isLoading ? (
                  <tr>
                    <td colSpan={9} className="px-4 py-10 text-center text-[#64748B]">
                      Memuat buku besar stok PROVIO...
                    </td>
                  </tr>
                ) : pagedRows.length === 0 ? (
                  <tr>
                    <td colSpan={9} className="px-4 py-10 text-center text-[#64748B]">
                      Tidak ada baris inventory yang sesuai dengan filter.
                    </td>
                  </tr>
                ) : (
                  pagedRows.map((r) => {
                    const chosen = selectedVariantIds.has(r.variant_id);
                    return (
                      <tr key={`${r.variant_id}-${r.warehouse_id}`} className="hover:bg-[#F8FAFC]">
                        <td className="px-3 py-2.5 text-center">
                          <button type="button" onClick={() => toggleVariant(r.variant_id)} className="text-[#007AFF]">
                            {chosen ? (
                              <CheckSquare className="h-4 w-4" />
                            ) : (
                              <Square className="h-4 w-4 text-[#94A3B8]" />
                            )}
                          </button>
                        </td>
                        <td className="px-3 py-2.5">
                          <p className="font-mono text-[12px] font-bold text-[#007AFF]">{r.master_sku}</p>
                          {r.parent_sku && r.parent_sku !== r.master_sku && (
                            <p className="font-mono text-[10.5px] text-[#64748B]">Induk: {r.parent_sku}</p>
                          )}
                          <p className="truncate font-medium text-[#0F172A]">
                            {r.product_name} {r.variant_name ? `· ${r.variant_name}` : ""}
                          </p>
                        </td>
                        <td className="px-3 py-2.5 font-mono text-[11.5px] text-[#334155]">
                          {r.warehouse_code || "WH-MAIN"}
                        </td>
                        <td className="px-3 py-2.5 text-right font-mono font-semibold text-[#0F172A]">
                          {formatNumber(r.physical_stock)}
                        </td>
                        <td className="px-3 py-2.5 text-right font-mono text-[#D97706]">
                          {formatNumber(r.reserved_stock)}
                        </td>
                        <td className="px-3 py-2.5 text-right font-mono text-[#64748B]">
                          {formatNumber(r.safety_stock)}
                        </td>
                        <td className="px-3 py-2.5 text-right font-mono text-[13px] font-extrabold text-[#059669]">
                          {formatNumber(r.available_stock)}
                        </td>
                        <td className="px-3 py-2.5">
                          <div className="flex flex-wrap items-center gap-1.5">
                            {(r.mapped_channels ?? []).map((ch) => (
                              <span
                                key={ch}
                                className={cn(
                                  "inline-flex items-center gap-1 rounded-md border px-2 py-0.5 font-mono text-[11px]",
                                  r.has_mismatch
                                    ? "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]"
                                    : "border-[#E2E8F0] bg-[#F8FAFC] text-[#334155]",
                                )}
                              >
                                <ChannelBadge channel={ch} className="h-3.5 w-3.5 rounded-xs" />
                                <span>
                                  Alloc:{r.channel_allocation?.[ch] ?? r.available_stock} · Synced:
                                  {r.last_synced_stock?.[ch] ?? r.channel_reported?.[ch] ?? 0}
                                  {(r.shopee_warehouse_stock?.[ch] ?? 0) > 0 && (
                                    <span className="ml-1 font-semibold text-[#0369A1]">
                                      · Kilat:{r.shopee_warehouse_stock?.[ch]}
                                    </span>
                                  )}
                                </span>
                              </span>
                            ))}
                            {r.has_mismatch && <EnterpriseStatusBadge status="MISMATCHED" label="Mismatch" />}
                          </div>
                        </td>
                        <td className="px-3 py-2.5 text-right">
                          {canRun && (
                            <button
                              type="button"
                              disabled={submitting}
                              onClick={() =>
                                void runInventorySync({ overrideMode: "SINGLE", singleVariantId: r.variant_id })
                              }
                              className="inline-flex items-center gap-1 rounded-lg bg-[#E6F2FF] px-2.5 py-1 text-[11.5px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF]"
                            >
                              <RefreshCw className="h-3 w-3" />
                              <span>Sync SKU</span>
                            </button>
                          )}
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>
        )}

        <div className="mt-3 flex items-center justify-between text-[12px] text-[#64748B]">
          <span>
            Menampilkan {pagedRows.length} dari {formatNumber(totalRows)} SKU gudang
          </span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={page <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
              className="rounded-lg border border-[#DCE3EE] px-2.5 py-1 font-semibold disabled:opacity-40"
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
              className="rounded-lg border border-[#DCE3EE] px-2.5 py-1 font-semibold disabled:opacity-40"
            >
              Next
            </button>
          </div>
        </div>
      </div>

      {/* Bulk SKU Sync Drawer */}
      <DetailDrawer
        open={bulkModalOpen}
        onClose={() => setBulkModalOpen(false)}
        title="Bulk SKU Inventory Synchronization"
        subtitle="Tempel daftar Master SKU (dipisahkan baris baru atau koma) untuk disinkronkan dari PROVIO ke channel tujuan"
      >
        <div className="space-y-4">
          <div>
            <label className="mb-1.5 block text-[12px] font-semibold">Daftar Master SKU *</label>
            <textarea
              rows={8}
              value={bulkSkuText}
              onChange={(e) => setBulkSkuText(e.target.value)}
              placeholder={"TIE-BLACK-001\nTIE-NAVY-002\nSHIRT-WHT-L"}
              className="w-full rounded-xl border border-[#CBD5E1] p-3 font-mono text-[12.5px]"
            />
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
            className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC]"
          >
            <Play className="h-4 w-4" />
            <span>Mulai Bulk SKU Sync ({formatRouteLabel(routePattern)})</span>
          </button>
        </div>
      </DetailDrawer>
    </div>
  );
}
