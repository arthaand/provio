"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  CheckCircle2,
  GitMerge,
  Plus,
  Sparkles,
  Trash2,
  Upload,
} from "lucide-react";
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
import {
  ChannelListingAutocomplete,
  type ChannelListingOption,
  listingFromRow,
} from "@/features/synchub/channel-listing-autocomplete";
import { MasterSkuAutocomplete, type MasterSkuOption } from "@/features/synchub/master-sku-autocomplete";
import type {
  DuplicateSKURow,
  SKUMappingRow,
  UnmappedChannelSKURow,
} from "@/features/synchub/types";
import { ApiError, api, errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { useSellerStores, type ApiChannelAccount } from "@/lib/enterprise/seller-store-context";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

// Bulk mapping (CSV of IDs) is hidden for now; manual mapping with the listing picker replaces it.
const SHOW_BULK_MAPPING = false;

export function SkuMappingView() {
  const { tr, t } = useLocale();
  const queryClient = useQueryClient();
  const canRead = useCan("mappings:read");
  const canWrite = useCan("mappings:write");
  // The store chosen in the app scopes every list here (sent as X-Store-ID; lists reload on change).
  const { activeStore } = useSellerStores();

  const [tab, setTab] = useState<"mapped" | "unmapped" | "duplicates">("mapped");
  const [channelFilter, setChannelFilter] = useState("");
  const [manualOpen, setManualOpen] = useState(false);
  const [bulkOpen, setBulkOpen] = useState(false);
  const [autoMatching, setAutoMatching] = useState(false);
  const [saving, setSaving] = useState(false);
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  // Manual form state
  const [masterSku, setMasterSku] = useState<MasterSkuOption | null>(null);
  const [channelAccountId, setChannelAccountId] = useState("");
  // Marketplace listing picked from the account's imported (not yet mapped) listings.
  const [listing, setListing] = useState<ChannelListingOption | null>(null);

  // Bulk form state: CSV / TSV lines: master_variant_id,channel_account_id,external_product_id,external_sku
  const [bulkText, setBulkText] = useState("");

  const mappingsQuery = useQuery({
    queryKey: ["sync-hub", "sku-mappings", channelFilter],
    queryFn: () => {
      const sp = new URLSearchParams();
      if (channelFilter) sp.set("channel", channelFilter);
      sp.set("limit", "500");
      return api<{ items: SKUMappingRow[]; total: number }>(`/sync-hub/sku-mappings?${sp.toString()}`);
    },
    enabled: canRead,
  });

  const unmappedQuery = useQuery({
    queryKey: ["sync-hub", "sku-unmapped", channelFilter],
    queryFn: () => {
      const sp = new URLSearchParams();
      if (channelFilter) sp.set("channel", channelFilter);
      return api<{ items: UnmappedChannelSKURow[] }>(`/sync-hub/sku-mappings/unmapped?${sp.toString()}`);
    },
    enabled: canRead,
  });

  const duplicatesQuery = useQuery({
    queryKey: ["sync-hub", "sku-duplicates"],
    queryFn: () => api<{ items: DuplicateSKURow[] }>("/sync-hub/sku-mappings/duplicates"),
    enabled: canRead,
  });

  const accountsQuery = useQuery({
    queryKey: ["channel-accounts"],
    queryFn: () => api<{ items: ApiChannelAccount[] }>("/integrations/channel-accounts"),
    enabled: canRead,
  });

  const mappedItems = mappingsQuery.data?.items ?? [];
  const unmappedItems = unmappedQuery.data?.items ?? [];
  const duplicateItems = duplicatesQuery.data?.items ?? [];
  const connectedAccounts = useMemo(
    () =>
      (accountsQuery.data?.items ?? []).filter(
        (a) => a.connection_status === "CONNECTED" && (!activeStore || a.seller_store_id === activeStore.id),
      ),
    [accountsQuery.data, activeStore],
  );

  async function refreshAll() {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ["sync-hub", "sku-mappings"] }),
      queryClient.invalidateQueries({ queryKey: ["sync-hub", "sku-unmapped"] }),
      queryClient.invalidateQueries({ queryKey: ["sync-hub", "sku-duplicates"] }),
      queryClient.invalidateQueries({ queryKey: ["sync-hub", "dashboard"] }),
    ]);
  }

  // Bilingual text for the mapping API errors (the API sends a code plus Indonesian detail).
  function mappingError(err: unknown): string {
    if (err instanceof ApiError) {
      switch (err.code) {
        case "listing_not_found":
          return t(
            "Listing tidak ditemukan di akun ini. Tarik ulang katalog marketplace lalu coba lagi.",
            "Listing not found on this account. Pull the marketplace catalogue again, then retry.",
          );
        case "listing_variant_required":
          return t("Produk ini punya varian. Pilih varian listing yang tepat.", "This product has variants. Pick the exact listing variant.");
        case "listing_already_mapped":
          return t(
            "Listing ini sudah dipetakan ke Master SKU lain. Hapus pemetaan itu dulu bila ingin memindahkannya.",
            "This listing is already mapped to another master SKU. Remove that mapping first to move it.",
          );
        case "store_access_denied":
          return t("Anda tidak punya akses ke toko pemilik akun marketplace ini.", "You have no access to the store that owns this marketplace account.");
        case "state_conflict":
          return t("Pemetaan bentrok dengan pemetaan lain. Muat ulang lalu coba lagi.", "The mapping clashes with another one. Reload and retry.");
      }
    }
    return errorMessage(err);
  }

  async function handleAutoMatch() {
    setAutoMatching(true);
    try {
      const res = await api<{ matched_count: number; duplicate_conflict_count: number }>(
        "/sync-hub/sku-mappings/auto-match",
        { method: "POST", body: {} },
      );
      await refreshAll();
      setToast({
        tone: "ok",
        msg: `Automatic SKU Matching selesai (berdasarkan kode SKU tervalidasi, bukan nama produk): ${res.matched_count} SKU berhasil dipetakan, ${res.duplicate_conflict_count} duplikat terdeteksi.`,
      });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setAutoMatching(false);
    }
  }

  async function handleSaveManual(e: React.FormEvent) {
    e.preventDefault();
    if (!masterSku) {
      setToast({ tone: "err", msg: t("Pilih Master SKU PROViO terlebih dahulu.", "Choose a PROViO master SKU first.") });
      return;
    }
    if (!listing) {
      setToast({ tone: "err", msg: t("Pilih listing marketplace terlebih dahulu.", "Choose a marketplace listing first.") });
      return;
    }
    setSaving(true);
    try {
      await api<SKUMappingRow>("/sync-hub/sku-mappings", {
        method: "POST",
        body: {
          master_variant_id: masterSku.variantId,
          channel_account_id: channelAccountId || connectedAccounts[0]?.id || "",
          external_product_id: listing.externalProductId,
          external_variant_id: listing.externalVariantId,
          external_sku: listing.externalSku,
        },
      });
      await refreshAll();
      setManualOpen(false);
      setListing(null);
      setMasterSku(null);
      setToast({ tone: "ok", msg: t("Pemetaan SKU berhasil disimpan. Stok akan dikirim ke listing ini.", "SKU mapping saved. Stock will be sent to this listing.") });
    } catch (err) {
      setToast({ tone: "err", msg: mappingError(err) });
    } finally {
      setSaving(false);
    }
  }

  async function handleSaveBulk(e: React.FormEvent) {
    e.preventDefault();
    const lines = bulkText
      .split("\n")
      .map((l) => l.trim())
      .filter(Boolean);
    const items = lines
      .map((line) => {
        const [mv, ca, ep, esku, ev] = line.split(",").map((s) => s.trim());
        return {
          master_variant_id: mv || "",
          channel_account_id: ca || connectedAccounts[0]?.id || "",
          external_product_id: ep || esku || "",
          external_variant_id: ev || "",
          external_sku: esku || "",
        };
      })
      .filter((x) => x.master_variant_id && x.channel_account_id && x.external_product_id);

    if (items.length === 0) {
      setToast({
        tone: "err",
        msg: "Format baris tidak valid. Gunakan: master_variant_id,channel_account_id,external_product_id,external_sku",
      });
      return;
    }

    setSaving(true);
    try {
      const res = await api<{ applied_count: number }>("/sync-hub/sku-mappings/bulk", {
        method: "POST",
        body: { items },
      });
      await refreshAll();
      setBulkOpen(false);
      setBulkText("");
      setToast({ tone: "ok", msg: t("{n} pemetaan SKU diterapkan.", "{n} SKU mappings applied.", { n: res.applied_count }) });
    } catch (err) {
      setToast({ tone: "err", msg: mappingError(err) });
    } finally {
      setSaving(false);
    }
  }

  async function handleDelete(mappingId: string) {
    try {
      await api(`/sync-hub/sku-mappings/${mappingId}`, { method: "DELETE" });
      await refreshAll();
      setToast({
        tone: "ok",
        msg: t("Pemetaan dihapus. Listing itu tidak lagi menerima stok dari PROViO.", "Mapping removed. That listing no longer receives stock from PROViO."),
      });
    } catch (err) {
      setToast({ tone: "err", msg: mappingError(err) });
    }
  }

  const mappedColumns: TableColumn<SKUMappingRow>[] = [
    {
      key: "master_sku",
      header: "PROViO SKU Variasi & SKU Induk (Loopa Format)",
      sortValue: (r) => r.master_sku,
      csvValue: (r) => `${r.master_sku} (Induk: ${r.parent_sku || r.master_sku}) - ${r.product_name}`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-extrabold text-[#007AFF]">{r.master_sku}</p>
          <p className="font-mono text-[10.5px] text-[#64748B]">
            SKU Induk: <span className="font-semibold">{r.parent_sku || r.master_sku}</span>
          </p>
          <p className="text-[12px] font-medium text-[#0F172A]">
            {r.product_name} {r.variant_name ? `· ${r.variant_name}` : ""}
          </p>
        </div>
      ),
    },
    {
      key: "channel",
      header: "Channel & Toko",
      sortValue: (r) => r.channel_code,
      csvValue: (r) => `${r.channel_code} - ${r.store_name}`,
      render: (r) => (
        <div className="flex items-center gap-2">
          <ChannelBadge channel={r.channel_code} className="h-6 w-6 rounded-md" />
          <div>
            <p className="text-[12.5px] font-bold text-[#0F172A]">{r.channel_code}</p>
            <p className="text-[11px] text-[#64748B]">{r.store_name}</p>
          </div>
        </div>
      ),
    },
    {
      key: "external_sku",
      header: "External SKU & External Product ID",
      sortValue: (r) => r.external_sku,
      csvValue: (r) => `${r.external_sku} (${r.external_product_id})`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.external_sku}</p>
          <p className="font-mono text-[11px] text-[#64748B]">
            ext_prod:{r.external_product_id}
            {r.external_variant_id ? ` · ext_var:${r.external_variant_id}` : ""}
          </p>
        </div>
      ),
    },
    {
      key: "method",
      header: "Metode & Validasi",
      csvValue: (r) => `${r.mapping_method} / ${r.validation_status}`,
      render: (r) => (
        <div className="flex items-center gap-1.5">
          <span className="rounded bg-[#F1F5F9] px-2 py-0.5 font-mono text-[11px] font-semibold text-[#334155]">
            {r.mapping_method}
          </span>
          <EnterpriseStatusBadge status={r.validation_status || "VALIDATED"} />
        </div>
      ),
    },
    {
      key: "actions",
      header: "Aksi",
      align: "right",
      render: (r) =>
        canWrite ? (
          <button
            type="button"
            onClick={() => void handleDelete(r.id)}
            className="inline-flex items-center gap-1 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-2.5 py-1 text-[11.5px] font-semibold text-[#B91C1C] hover:bg-[#FEE2E2]"
          >
            <Trash2 className="h-3.5 w-3.5" />
            <span>Unlink</span>
          </button>
        ) : null,
    },
  ];

  const unmappedColumns: TableColumn<UnmappedChannelSKURow>[] = [
    {
      key: "channel",
      header: "Channel & Toko",
      render: (r) => (
        <div className="flex items-center gap-2">
          <ChannelBadge channel={r.channel_code} className="h-6 w-6 rounded-md" />
          <div>
            <p className="font-bold text-[#0F172A]">{r.channel_code}</p>
            <p className="text-[11px] text-[#64748B]">{r.store_name}</p>
          </div>
        </div>
      ),
    },
    {
      key: "external_sku",
      header: "External SKU & Listing",
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.external_sku || "(Tanpa SKU)"}</p>
          <p className="text-[12px] text-[#475569]">
            {r.listing_name} {r.variant_name ? `· ${r.variant_name}` : ""}
          </p>
        </div>
      ),
    },
    {
      key: "price_qty",
      header: "Harga & Stok Channel",
      align: "right",
      render: (r) => (
        <div className="font-mono text-[12px]">
          <p className="font-semibold text-[#0F172A]">{formatIDR(r.selling_price)}</p>
          <p className="text-[11px] text-[#64748B]">Qty: {formatNumber(r.channel_qty)}</p>
        </div>
      ),
    },
    {
      key: "suggested",
      header: "Rekomendasi SKU Exact Match",
      render: (r) =>
        r.suggested_master_sku ? (
          <span className="rounded-md bg-[#ECFDF5] px-2 py-1 font-mono text-[11.5px] font-bold text-[#059669]">
            Cocok Kode SKU: {r.suggested_master_sku}
          </span>
        ) : (
          <span className="text-[11.5px] text-[#64748B]">Perlu Pemetaan Manual</span>
        ),
    },
    {
      key: "map_btn",
      header: "Aksi",
      align: "right",
      render: (r) =>
        canWrite ? (
          <button
            type="button"
            onClick={() => openMapForRow(r)}
            className="inline-flex items-center gap-1 rounded-lg bg-[#007AFF] px-3 py-1.5 text-[11.5px] font-semibold text-white hover:bg-[#0062CC]"
          >
            <GitMerge className="h-3.5 w-3.5" />
            <span>Map ke Master SKU</span>
          </button>
        ) : null,
    },
  ];

  function openManual() {
    setChannelAccountId(connectedAccounts[0]?.id || "");
    setListing(null);
    setMasterSku(null);
    setManualOpen(true);
  }
  function openMapForRow(r: UnmappedChannelSKURow) {
    // Pre-fill the suggested master SKU (shown without a photo; "Change" opens the search).
    setMasterSku(
      r.suggested_master_variant_id
        ? {
            variantId: r.suggested_master_variant_id,
            sku: r.suggested_master_sku || "",
            productName: r.listing_name,
            variantName: r.variant_name,
            imageUrl: "",
            available: 0,
          }
        : null,
    );
    setChannelAccountId(r.channel_account_id);
    setListing(listingFromRow(r));
    setManualOpen(true);
  }

  return (
    <div className="space-y-5 max-sm:space-y-3">
      <EnterprisePageHeader
        category={tr("sync.mapCategory")}
        title={tr("sync.mapTitle")}
        description={tr("sync.mapDesc")}
        hideActionsOnPhone
        actions={
          canWrite ? (
            <>
              <button
                type="button"
                disabled={autoMatching}
                onClick={() => void handleAutoMatch()}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#007AFF] bg-[#E6F2FF] px-3.5 text-[12.5px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF] disabled:opacity-50"
              >
                <Sparkles className="h-4 w-4" />
                <span>{autoMatching ? t("Mencocokkan SKU...", "Matching SKUs...") : t("Cocokkan otomatis", "Auto match")}</span>
              </button>
              {SHOW_BULK_MAPPING && (
                <button
                  type="button"
                  onClick={() => setBulkOpen(true)}
                  className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
                >
                  <Upload className="h-4 w-4 text-[#007AFF]" />
                  <span>{t("Pemetaan massal", "Bulk mapping")}</span>
                </button>
              )}
              <button
                type="button"
                onClick={openManual}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
              >
                <Plus className="h-4 w-4" />
                <span>{t("Pemetaan manual", "Manual mapping")}</span>
              </button>
            </>
          ) : undefined
        }
      />

      {/* Phone: the three actions as one compact row */}
      {canWrite && (
        <div className={cn("grid gap-2 sm:hidden", SHOW_BULK_MAPPING ? "grid-cols-3" : "grid-cols-2")}>
          <button
            type="button"
            disabled={autoMatching}
            onClick={() => void handleAutoMatch()}
            className="flex h-14 flex-col items-center justify-center gap-0.5 rounded-xl border border-[#B3D7FF] bg-[#E6F2FF] text-[11px] font-semibold text-[#007AFF] disabled:opacity-50"
          >
            <Sparkles className="h-4 w-4" />
            {autoMatching ? t("Mencocokkan...", "Matching...") : t("Otomatis", "Auto")}
          </button>
          {SHOW_BULK_MAPPING && (
            <button
              type="button"
              onClick={() => setBulkOpen(true)}
              className="flex h-14 flex-col items-center justify-center gap-0.5 rounded-xl border border-[#DCE3EE] bg-white text-[11px] font-semibold text-[#0F172A]"
            >
              <Upload className="h-4 w-4 text-[#007AFF]" />
              {t("Massal", "Bulk")}
            </button>
          )}
          <button
            type="button"
            onClick={openManual}
            className="flex h-14 flex-col items-center justify-center gap-0.5 rounded-xl bg-[#007AFF] text-[11px] font-semibold text-white"
          >
            <Plus className="h-4 w-4" />
            {t("Manual", "Manual")}
          </button>
        </div>
      )}

      {toast && (
        <div
          className={cn(
            "flex items-start justify-between rounded-xl border px-4 py-2.5 text-[13px] font-medium max-sm:px-3 max-sm:text-[12.5px]",
            toast.tone === "ok"
              ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
              : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
          )}
        >
          <span>{toast.msg}</span>
          <button type="button" onClick={() => setToast(null)} className="ml-3 shrink-0 text-xs underline">
            {t("Tutup", "Close")}
          </button>
        </div>
      )}

      {/* Phone: three small tiles */}
      <div className="grid grid-cols-3 gap-2 sm:hidden">
        {(
          [
            [tr("sync.mapKpiValidated"), mappedItems.length, "text-[#059669]"],
            [tr("sync.mapKpiUnmapped"), unmappedItems.length, unmappedItems.length > 0 ? "text-[#D97706]" : "text-[#0F172A]"],
            [tr("sync.mapKpiDuplicate"), duplicateItems.length, duplicateItems.length > 0 ? "text-[#DC2626]" : "text-[#059669]"],
          ] as const
        ).map(([label, n, tone]) => (
          <div key={label} className="min-w-0 rounded-xl border border-[#E6ECF5] bg-white px-2.5 py-2 shadow-xs">
            <p className="truncate text-[10.5px] font-medium text-[#64748B]">{label}</p>
            <p className={cn("text-[17px] leading-tight font-bold tabular-nums", tone)}>{formatNumber(n)}</p>
          </div>
        ))}
      </div>
      <div className="grid grid-cols-1 gap-3.5 max-sm:hidden sm:grid-cols-3">
        <EnterpriseKpiCard
          label={tr("sync.mapKpiValidated")}
          value={formatNumber(mappedItems.length)}
          subtext={t("1 Master SKU → banyak SKU marketplace", "1 master SKU → many marketplace SKUs")}
          icon={<CheckCircle2 className="h-4 w-4" />}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label={tr("sync.mapKpiUnmapped")}
          value={formatNumber(unmappedItems.length)}
          subtext={t("Perlu dipetakan ke Master SKU", "Need a master SKU")}
          icon={<GitMerge className="h-4 w-4" />}
          tone={unmappedItems.length > 0 ? "amber" : "default"}
        />
        <EnterpriseKpiCard
          label={tr("sync.mapKpiDuplicate")}
          value={formatNumber(duplicateItems.length)}
          subtext={t("SKU sama di satu akun", "Same SKU within one account")}
          icon={<AlertTriangle className="h-4 w-4" />}
          tone={duplicateItems.length > 0 ? "red" : "emerald"}
        />
      </div>

      {/* Tabs + Channel Filter */}
      <div className="flex flex-wrap items-center justify-between gap-3 max-sm:gap-2">
        <div className="inline-flex rounded-xl border border-[#DCE3EE] bg-white p-1 max-sm:grid max-sm:w-full max-sm:grid-cols-3">
          <button
            type="button"
            onClick={() => setTab("mapped")}
            className={cn(
              "rounded-lg px-3.5 py-1.5 text-[12.5px] font-bold transition max-sm:px-1 max-sm:text-[11.5px]",
              tab === "mapped" ? "bg-[#007AFF] text-white" : "text-[#475569]",
            )}
          >
            {t("Terpetakan", "Mapped")} ({formatNumber(mappedItems.length)})
          </button>
          <button
            type="button"
            onClick={() => setTab("unmapped")}
            className={cn(
              "rounded-lg px-3.5 py-1.5 text-[12.5px] font-bold transition max-sm:px-1 max-sm:text-[11.5px]",
              tab === "unmapped" ? "bg-[#007AFF] text-white" : "text-[#475569]",
            )}
          >
            {t("Belum", "Unmapped")} ({formatNumber(unmappedItems.length)})
          </button>
          <button
            type="button"
            onClick={() => setTab("duplicates")}
            className={cn(
              "rounded-lg px-3.5 py-1.5 text-[12.5px] font-bold transition max-sm:px-1 max-sm:text-[11.5px]",
              tab === "duplicates" ? "bg-[#007AFF] text-white" : "text-[#475569]",
            )}
          >
            {t("Duplikat", "Duplicates")} ({formatNumber(duplicateItems.length)})
          </button>
        </div>

        <select
          aria-label={t("Filter channel", "Channel filter")}
          value={channelFilter}
          onChange={(e) => setChannelFilter(e.target.value)}
          className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px] max-sm:w-full"
        >
          <option value="">{t("Semua Channel", "All Channels")}</option>
          <option value="SHOPEE">Shopee</option>
          <option value="LOOPA">Loopa</option>
        </select>
      </div>

      {tab === "mapped" && (
        <EnterpriseDataTable
          data={mappedItems}
          columns={mappedColumns}
          getRowId={(r) => r.id}
          searchPlaceholder="Cari SKU Variasi, SKU Induk (SKU-...), External SKU, atau nama produk..."
          searchMatcher={(r, q) =>
            r.master_sku.toLowerCase().includes(q) ||
            (r.parent_sku ?? "").toLowerCase().includes(q) ||
            r.external_sku.toLowerCase().includes(q) ||
            r.product_name.toLowerCase().includes(q)
          }
          exportFilename="PROVIO-sku-mappings.csv"
          mobileCard={(r) => (
            <div className="min-w-0">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <p className="truncate text-[13px] font-semibold text-[#0F172A]">
                    {r.product_name}
                    {r.variant_name && r.variant_name !== "Default" && <span className="font-normal text-[#64748B]"> · {r.variant_name}</span>}
                  </p>
                  <p className="truncate font-mono text-[11px] text-[#007AFF]">{r.master_sku}</p>
                </div>
                <EnterpriseStatusBadge status={r.validation_status || "VALIDATED"} />
              </div>
              <div className="mt-1.5 flex items-center gap-2 text-[11.5px] text-[#475569]">
                <ChannelBadge channel={r.channel_code} className="h-4 w-4 shrink-0 rounded" />
                <span className="truncate">{r.store_name}</span>
                <span className="text-[#CBD5E1]">→</span>
                <span className="truncate font-mono font-semibold text-[#0F172A]">{r.external_sku}</span>
              </div>
              {canWrite && (
                <button
                  type="button"
                  onClick={() => void handleDelete(r.id)}
                  className="mt-2 inline-flex h-7 items-center gap-1 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-2.5 text-[11.5px] font-semibold text-[#B91C1C]"
                >
                  <Trash2 className="h-3.5 w-3.5" /> {t("Lepas", "Unlink")}
                </button>
              )}
            </div>
          )}
        />
      )}

      {tab === "unmapped" && (
        <EnterpriseDataTable
          data={unmappedItems}
          columns={unmappedColumns}
          getRowId={(r) => r.channel_variant_id}
          searchPlaceholder="Cari External SKU atau judul listing yang belum dipetakan..."
          searchMatcher={(r, q) =>
            r.external_sku.toLowerCase().includes(q) || r.listing_name.toLowerCase().includes(q)
          }
          emptyTitle="Tidak ada SKU channel yang belum terpetakan"
          emptyDescription="Seluruh varian channel aktif telah memiliki pemetaan ke Master SKU PROViO."
          mobileCard={(r) => (
            <div className="flex min-w-0 gap-2.5">
              <ChannelBadge channel={r.channel_code} className="mt-0.5 h-5 w-5 shrink-0 rounded-md" />
              <div className="min-w-0 flex-1">
                <p className="truncate text-[13px] font-semibold text-[#0F172A]">
                  {r.listing_name}
                  {r.variant_name && r.variant_name !== "Default" && <span className="font-normal text-[#64748B]"> · {r.variant_name}</span>}
                </p>
                <p className="truncate font-mono text-[11px] text-[#64748B]">
                  {r.external_sku || t("(tanpa SKU)", "(no SKU)")} · {r.store_name}
                </p>
                <div className="mt-1 flex items-center justify-between gap-2 text-[11.5px]">
                  <span className="text-[#475569]">
                    {formatIDR(r.selling_price)} · {t("Stok {n}", "Stock {n}", { n: formatNumber(r.channel_qty) })}
                  </span>
                  {canWrite && (
                    <button
                      type="button"
                      onClick={() => openMapForRow(r)}
                      className="inline-flex h-7 shrink-0 items-center gap-1 rounded-lg bg-[#007AFF] px-2.5 text-[11.5px] font-semibold text-white"
                    >
                      <GitMerge className="h-3.5 w-3.5" /> {t("Petakan", "Map")}
                    </button>
                  )}
                </div>
                {r.suggested_master_sku && (
                  <p className="mt-1 truncate text-[11px] font-semibold text-[#059669]">
                    {t("Cocok: {sku}", "Match: {sku}", { sku: r.suggested_master_sku })}
                  </p>
                )}
              </div>
            </div>
          )}
        />
      )}

      {tab === "duplicates" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs max-sm:p-3">
          {duplicateItems.length === 0 ? (
            <div className="py-10 text-center">
              <CheckCircle2 className="mx-auto h-8 w-8 text-[#059669]" />
              <p className="mt-2 text-[14px] font-bold text-[#0F172A]">Zero Duplicate External SKUs</p>
              <p className="mt-1 text-[12.5px] text-[#64748B]">
                Tidak ditemukan duplikasi kode External SKU dalam satu akun toko channel.
              </p>
            </div>
          ) : (
            <div className="space-y-2.5">
              {duplicateItems.map((d) => (
                <div
                  key={`${d.channel_code}-${d.store_name}-${d.external_sku}`}
                  className="flex items-center justify-between gap-2 rounded-xl border border-[#FECACA] bg-[#FEF2F2] p-3.5 text-[12.5px] max-sm:flex-col max-sm:items-start max-sm:p-3"
                >
                  <div className="min-w-0 break-words">
                    <p className="font-mono font-bold break-all text-[#991B1B]">
                      {d.channel_code} ({d.store_name}) · External SKU: {d.external_sku}
                    </p>
                    <p className="text-[11.5px] break-all text-[#7F1D1D]">
                      Muncul {d.occurrences}x pada listing IDs: {(d.listing_ids ?? []).join(", ")}
                    </p>
                  </div>
                  <EnterpriseStatusBadge status="CONFLICT" label={`${d.occurrences} Duplikat`} />
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {/* Manual SKU Mapping Drawer */}
      <DetailDrawer
        open={manualOpen}
        onClose={() => setManualOpen(false)}
        title={t("Pemetaan SKU manual", "Manual SKU mapping")}
        subtitle={t(
          "Hubungkan satu Master SKU PROViO dengan SKU produk di akun marketplace.",
          "Link one PROViO master SKU to a product SKU on a marketplace account.",
        )}
      >
        <form onSubmit={(e) => void handleSaveManual(e)} className="space-y-4">
          <div>
            <label htmlFor="manual-master-sku" className="mb-1 block text-[12px] font-semibold">
              {t("Master SKU PROViO", "PROViO master SKU")} *
            </label>
            <MasterSkuAutocomplete id="manual-master-sku" required value={masterSku} onChange={setMasterSku} />
          </div>
          <div>
            <label htmlFor="manual-account" className="mb-1 block text-[12px] font-semibold">
              {t("Akun marketplace", "Marketplace account")} *
            </label>
            <select
              id="manual-account"
              required
              value={channelAccountId}
              onChange={(e) => {
                setChannelAccountId(e.target.value);
                setListing(null);
              }}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px]"
            >
              <option value="">{t("— Pilih akun —", "— Choose account —")}</option>
              {connectedAccounts.map((acc) => (
                <option key={acc.id} value={acc.id}>
                  {acc.channel_code} · {acc.shop_name} ({acc.account_identifier})
                </option>
              ))}
            </select>
          </div>
          <div>
            <label htmlFor="manual-listing" className="mb-1 block text-[12px] font-semibold">
              {t("Listing marketplace", "Marketplace listing")} *
            </label>
            <ChannelListingAutocomplete id="manual-listing" accountId={channelAccountId} value={listing} onChange={setListing} />
            <p className="mt-1 text-[11px] text-[#64748B]">
              {t(
                "Hanya listing yang belum dipetakan. ID produk, ID varian dan SKU terisi otomatis dari katalog marketplace.",
                "Only listings not mapped yet. Product ID, variant ID and SKU are filled from the marketplace catalogue.",
              )}
            </p>
          </div>
          <button
            type="submit"
            disabled={saving || !masterSku || !listing}
            className="h-10 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
          >
            {saving ? t("Menyimpan...", "Saving...") : t("Simpan pemetaan SKU", "Save SKU mapping")}
          </button>
        </form>
      </DetailDrawer>

      {/* Bulk SKU Mapping Drawer */}
      <DetailDrawer
        open={bulkOpen}
        onClose={() => setBulkOpen(false)}
        title="Bulk SKU Mapping"
        subtitle="Masukkan baris CSV: master_variant_id, channel_account_id, external_product_id, external_sku"
      >
        <form onSubmit={(e) => void handleSaveBulk(e)} className="space-y-4">
          <textarea
            rows={8}
            required
            value={bulkText}
            onChange={(e) => setBulkText(e.target.value)}
            placeholder="uuid-master-variant,uuid-channel-account,1002391,LP-TIE-BLK-001"
            className="w-full rounded-xl border border-[#CBD5E1] p-3 font-mono text-[12px]"
          />
          <button
            type="submit"
            disabled={saving}
            className="h-10 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
          >
            {saving ? "Memproses Bulk Mapping..." : "Validasi & Terapkan Bulk Mapping"}
          </button>
        </form>
      </DetailDrawer>
    </div>
  );
}
