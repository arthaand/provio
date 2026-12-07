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
import type {
  DuplicateSKURow,
  InventorySyncRow,
  SKUMappingRow,
  UnmappedChannelSKURow,
} from "@/features/synchub/types";
import { api, errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { useSellerStores, type ApiChannelAccount } from "@/lib/enterprise/seller-store-context";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { cn, formatNumber } from "@/lib/utils/format";

export function SkuMappingView() {
  const queryClient = useQueryClient();
  const canRead = useCan("mappings:read");
  const canWrite = useCan("mappings:write");
  useSellerStores();

  const [tab, setTab] = useState<"mapped" | "unmapped" | "duplicates">("mapped");
  const [channelFilter, setChannelFilter] = useState("");
  const [manualOpen, setManualOpen] = useState(false);
  const [bulkOpen, setBulkOpen] = useState(false);
  const [autoMatching, setAutoMatching] = useState(false);
  const [saving, setSaving] = useState(false);
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  // Manual form state
  const [masterVariantId, setMasterVariantId] = useState("");
  const [channelAccountId, setChannelAccountId] = useState("");
  const [externalProductId, setExternalProductId] = useState("");
  const [externalVariantId, setExternalVariantId] = useState("");
  const [externalSku, setExternalSku] = useState("");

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

  const masterVariantsQuery = useQuery({
    queryKey: ["sync-hub", "inventory", "for-sku-picker"],
    queryFn: () => api<{ items: InventorySyncRow[] }>("/sync-hub/inventory?limit=300"),
    enabled: canRead && manualOpen,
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
    () => (accountsQuery.data?.items ?? []).filter((a) => a.connection_status === "CONNECTED"),
    [accountsQuery.data],
  );

  async function refreshAll() {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ["sync-hub", "sku-mappings"] }),
      queryClient.invalidateQueries({ queryKey: ["sync-hub", "sku-unmapped"] }),
      queryClient.invalidateQueries({ queryKey: ["sync-hub", "sku-duplicates"] }),
      queryClient.invalidateQueries({ queryKey: ["sync-hub", "dashboard"] }),
    ]);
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
    setSaving(true);
    try {
      await api<SKUMappingRow>("/sync-hub/sku-mappings", {
        method: "POST",
        body: {
          master_variant_id: masterVariantId,
          channel_account_id: channelAccountId || connectedAccounts[0]?.id || "",
          external_product_id: externalProductId.trim(),
          external_variant_id: externalVariantId.trim(),
          external_sku: externalSku.trim(),
        },
      });
      await refreshAll();
      setManualOpen(false);
      setExternalProductId("");
      setExternalVariantId("");
      setExternalSku("");
      setToast({ tone: "ok", msg: "Pemetaan SKU manual berhasil divalidasi dan disimpan." });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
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
      .filter((x) => x.master_variant_id && x.channel_account_id && x.external_sku);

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
      setToast({ tone: "ok", msg: `Bulk SKU Mapping berhasil menerapkan ${res.applied_count} pemetaan.` });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setSaving(false);
    }
  }

  async function handleDelete(mappingId: string) {
    try {
      await api(`/sync-hub/sku-mappings/${mappingId}`, { method: "DELETE" });
      await refreshAll();
      setToast({ tone: "ok", msg: "Pemetaan External SKU berhasil dihapus." });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    }
  }

  const mappedColumns: TableColumn<SKUMappingRow>[] = [
    {
      key: "master_sku",
      header: "Sentrix SKU Variasi & SKU Induk (Loopa Format)",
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
            onClick={() => {
              setMasterVariantId(r.suggested_master_variant_id || "");
              setChannelAccountId(r.channel_account_id);
              setExternalProductId(r.external_product_id);
              setExternalVariantId(r.external_variant_id);
              setExternalSku(r.external_sku);
              setManualOpen(true);
            }}
            className="inline-flex items-center gap-1 rounded-lg bg-[#007AFF] px-3 py-1.5 text-[11.5px] font-semibold text-white hover:bg-[#0062CC]"
          >
            <GitMerge className="h-3.5 w-3.5" />
            <span>Map ke Master SKU</span>
          </button>
        ) : null,
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="PRODUCT & INVENTORY SYNC · CROSS-CHANNEL SKU REGISTRY"
        title="Cross-Channel SKU Mapping"
        description="Satu Master SKU Sentrix dapat memetakan banyak External SKU (mis. Shopee SP-TIE-BLK-001 & Loopa LP-TIE-BLK-001). Pencocokan otomatis hanya menggunakan kode SKU tervalidasi, tidak pernah menggabungkan berdasarkan nama produk."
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
                <span>{autoMatching ? "Mencocokkan SKU..." : "Automatic SKU Matching"}</span>
              </button>
              <button
                type="button"
                onClick={() => setBulkOpen(true)}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
              >
                <Upload className="h-4 w-4 text-[#007AFF]" />
                <span>Bulk SKU Mapping</span>
              </button>
              <button
                type="button"
                onClick={() => {
                  setChannelAccountId(connectedAccounts[0]?.id || "");
                  setManualOpen(true);
                }}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
              >
                <Plus className="h-4 w-4" />
                <span>Manual SKU Mapping</span>
              </button>
            </>
          ) : undefined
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

      <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
        <EnterpriseKpiCard
          label="Validated SKU Mappings"
          value={formatNumber(mappedItems.length)}
          subtext="1 Master SKU → Multi External SKU"
          icon={<CheckCircle2 className="h-4 w-4" />}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label="Unmapped Channel SKUs"
          value={formatNumber(unmappedItems.length)}
          subtext="Perlu dipetakan ke Master SKU"
          icon={<GitMerge className="h-4 w-4" />}
          tone={unmappedItems.length > 0 ? "amber" : "default"}
        />
        <EnterpriseKpiCard
          label="Duplicate External SKUs"
          value={formatNumber(duplicateItems.length)}
          subtext="Dicegah oleh Unique Constraint"
          icon={<AlertTriangle className="h-4 w-4" />}
          tone={duplicateItems.length > 0 ? "red" : "emerald"}
        />
      </div>

      {/* Tabs + Channel Filter */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex rounded-xl border border-[#DCE3EE] bg-white p-1">
          <button
            type="button"
            onClick={() => setTab("mapped")}
            className={cn(
              "rounded-lg px-3.5 py-1.5 text-[12.5px] font-bold transition",
              tab === "mapped" ? "bg-[#007AFF] text-white" : "text-[#475569]",
            )}
          >
            Validated Mappings ({formatNumber(mappedItems.length)})
          </button>
          <button
            type="button"
            onClick={() => setTab("unmapped")}
            className={cn(
              "rounded-lg px-3.5 py-1.5 text-[12.5px] font-bold transition",
              tab === "unmapped" ? "bg-[#007AFF] text-white" : "text-[#475569]",
            )}
          >
            Unmapped SKU Detection ({formatNumber(unmappedItems.length)})
          </button>
          <button
            type="button"
            onClick={() => setTab("duplicates")}
            className={cn(
              "rounded-lg px-3.5 py-1.5 text-[12.5px] font-bold transition",
              tab === "duplicates" ? "bg-[#007AFF] text-white" : "text-[#475569]",
            )}
          >
            Duplicate SKU Detection ({formatNumber(duplicateItems.length)})
          </button>
        </div>

        <select
          value={channelFilter}
          onChange={(e) => setChannelFilter(e.target.value)}
          className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px]"
        >
          <option value="">Semua Channel (Shopee & Loopa)</option>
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
          exportFilename="sentrix-sku-mappings.csv"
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
          emptyDescription="Seluruh varian channel aktif telah memiliki pemetaan ke Master SKU Sentrix."
        />
      )}

      {tab === "duplicates" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs">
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
                  className="flex items-center justify-between rounded-xl border border-[#FECACA] bg-[#FEF2F2] p-3.5 text-[12.5px]"
                >
                  <div>
                    <p className="font-mono font-bold text-[#991B1B]">
                      {d.channel_code} ({d.store_name}) · External SKU: {d.external_sku}
                    </p>
                    <p className="text-[11.5px] text-[#7F1D1D]">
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
        title="Manual SKU Mapping"
        subtitle="Petakan satu Master SKU Sentrix ke External SKU pada akun toko Shopee atau Loopa"
      >
        <form onSubmit={(e) => void handleSaveManual(e)} className="space-y-4">
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Pilih Master SKU Sentrix *</label>
            <select
              required
              value={masterVariantId}
              onChange={(e) => setMasterVariantId(e.target.value)}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[12.5px]"
            >
              <option value="">— Pilih Master SKU —</option>
              {(masterVariantsQuery.data?.items ?? []).map((v) => (
                <option key={v.variant_id} value={v.variant_id}>
                  {v.master_sku} — {v.product_name}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Akun Toko Channel *</label>
            <select
              required
              value={channelAccountId}
              onChange={(e) => setChannelAccountId(e.target.value)}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px]"
            >
              <option value="">— Pilih Akun Channel —</option>
              {connectedAccounts.map((acc) => (
                <option key={acc.id} value={acc.id}>
                  {acc.channel_code} · {acc.shop_name} ({acc.account_identifier})
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">External SKU *</label>
            <input
              required
              value={externalSku}
              onChange={(e) => setExternalSku(e.target.value)}
              placeholder="Contoh: SP-TIE-BLK-001 atau LP-TIE-BLK-001"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[12.5px]"
            />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">External Product ID *</label>
              <input
                required
                value={externalProductId}
                onChange={(e) => setExternalProductId(e.target.value)}
                placeholder="Item / Product ID"
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[12px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">External Variant ID</label>
              <input
                value={externalVariantId}
                onChange={(e) => setExternalVariantId(e.target.value)}
                placeholder="Model / SKU ID (opsional)"
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[12px]"
              />
            </div>
          </div>
          <button
            type="submit"
            disabled={saving}
            className="h-10 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
          >
            {saving ? "Memvalidasi & Menyimpan..." : "Validasi & Simpan Pemetaan SKU"}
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
