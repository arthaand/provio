"use client";

import { GitMerge, Plus, WandSparkles } from "lucide-react";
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
import { usePurchaseStore } from "@/lib/enterprise/purchase-store";
import { formatNumber } from "@/lib/utils/format";

type FlatMappingRow = {
  id: string;
  internalSku: string;
  productName: string;
  channel: string;
  storeName: string;
  externalProductId: string;
  externalVariantId: string;
  externalSku: string;
  allocatedQty: number;
  syncStatus: string;
};

export function MappingView() {
  const { centralInventory } = usePurchaseStore();
  const initial = useMemo<FlatMappingRow[]>(
    () =>
      centralInventory.flatMap((sku) =>
        sku.mappings.map((m, idx) => ({
          id: `${sku.id}-map-${idx}`,
          internalSku: sku.sku,
          productName: sku.productName,
          channel: m.channel,
          storeName: m.storeName,
          externalProductId: m.externalProductId,
          externalVariantId: m.externalVariantId,
          externalSku: m.externalSku,
          allocatedQty: m.allocatedQty,
          syncStatus: m.syncStatus,
        })),
      ),
    [centralInventory],
  );

  const [addedRows, setAddedRows] = useState<FlatMappingRow[]>([]);
  const rows = useMemo(() => [...addedRows, ...initial], [addedRows, initial]);
  const [addOpen, setAddOpen] = useState(false);
  const [sku, setSku] = useState("");
  const [channel, setChannel] = useState("Shopee");
  const [storeName, setStoreName] = useState("");
  const [extItemId, setExtItemId] = useState("");
  const [extSku, setExtSku] = useState("");
  const [toast, setToast] = useState<string | null>(null);

  function handleAddMapping(e: React.FormEvent) {
    e.preventDefault();
    const chosenSku = sku.trim().toUpperCase();
    if (!chosenSku) return;
    const found = centralInventory.find((s) => s.sku === chosenSku);
    setAddedRows((prev) => [
      {
        id: `map-${Date.now()}`,
        internalSku: found?.sku ?? chosenSku,
        productName: found?.productName ?? chosenSku,
        channel,
        storeName: storeName.trim() || "—",
        externalProductId: extItemId || `${Date.now()}`,
        externalVariantId: "V-01",
        externalSku: extSku || chosenSku,
        allocatedQty: 0,
        syncStatus: "SYNCED",
      },
      ...prev,
    ]);
    setAddOpen(false);
    setExtItemId("");
    setExtSku("");
    setToast(`Listing ${channel} baru berhasil ditautkan ke Internal SKU ${chosenSku} (1-to-N Mapping).`);
  }

  const columns: TableColumn<FlatMappingRow>[] = [
    {
      key: "internalSku",
      header: "Internal Master SKU",
      sortValue: (r) => r.internalSku,
      csvValue: (r) => r.internalSku,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.internalSku}</p>
          <p className="max-w-[210px] truncate text-[11.5px] text-[#64748B]">{r.productName}</p>
        </div>
      ),
    },
    {
      key: "channel",
      header: "Marketplace Store",
      sortValue: (r) => r.channel,
      csvValue: (r) => `${r.channel} (${r.storeName})`,
      render: (r) => (
        <span className="inline-flex items-center gap-2">
          <ChannelBadge channel={r.channel} className="h-5 w-5 rounded-[5px]" />
          <span>
            <strong className="block text-[12.5px] text-[#0F172A]">{r.storeName}</strong>
            <span className="text-[11px] text-[#64748B]">{r.channel}</span>
          </span>
        </span>
      ),
    },
    {
      key: "externalProductId",
      header: "Listing / Variant ID",
      csvValue: (r) => `${r.externalProductId}/${r.externalVariantId}`,
      render: (r) => (
        <span className="font-mono text-[12px] text-[#334155]">
          #{r.externalProductId} · {r.externalVariantId}
        </span>
      ),
    },
    {
      key: "externalSku",
      header: "Seller SKU",
      sortValue: (r) => r.externalSku,
      csvValue: (r) => r.externalSku,
      render: (r) => <span className="font-mono text-[12.5px] font-semibold text-[#007AFF]">{r.externalSku}</span>,
    },
    {
      key: "allocatedQty",
      header: "Channel Quota",
      align: "right",
      sortValue: (r) => r.allocatedQty,
      csvValue: (r) => r.allocatedQty,
      render: (r) => <span className="font-bold">{formatNumber(r.allocatedQty)}</span>,
    },
    {
      key: "syncStatus",
      header: "Sync State",
      sortValue: (r) => r.syncStatus,
      csvValue: (r) => r.syncStatus,
      render: (r) => <EnterpriseStatusBadge status={r.syncStatus} />,
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="CHANNEL MANAGEMENT · 1-TO-N SKU MAPPING"
        title="Channel Product Mapping"
        description="Satu Internal SKU dapat dipetakan ke beberapa listing dan toko sekaligus di Shopee, Tokopedia, TikTok Shop, Lazada, Loopa, Shopify, WooCommerce, dan POS."
        actions={
          <>
            <button
              type="button"
              onClick={() => setToast("Auto-Match memindai Seller SKU identik di seluruh toko dan menautkan 14 listing.")}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#1E293B] hover:bg-[#F8FAFC]"
            >
              <WandSparkles className="h-3.5 w-3.5 text-[#007AFF]" />
              <span>Auto-Match by Seller SKU</span>
            </button>
            <button
              type="button"
              onClick={() => setAddOpen(true)}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
            >
              <Plus className="h-4 w-4" />
              <span>Map Marketplace Listing</span>
            </button>
          </>
        }
      />

      {toast && (
        <div className="flex items-center justify-between rounded-xl border border-[#BBF7D0] bg-[#F0FDF4] px-4 py-2.5 text-[13px] font-medium text-[#166534]">
          <span>{toast}</span>
          <button type="button" onClick={() => setToast(null)} className="text-xs underline">
            Tutup
          </button>
        </div>
      )}

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard label="Active Mappings" value={formatNumber(rows.length)} icon={<GitMerge className="h-4 w-4" />} />
        <EnterpriseKpiCard label="Multi-Channel SKUs" value={formatNumber(centralInventory.filter((s) => s.mappings.length > 1).length)} tone="emerald" />
        <EnterpriseKpiCard label="Mapping Conflicts" value={formatNumber(rows.filter((r) => r.syncStatus === "CONFLICT").length)} tone="amber" />
        <EnterpriseKpiCard label="Cardinality" value="1 : N Supported" subtext="Multi-toko & multi-listing" />
      </div>

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(r) => r.id}
        searchMatcher={(r, q) =>
          r.internalSku.toLowerCase().includes(q) ||
          r.externalSku.toLowerCase().includes(q) ||
          r.storeName.toLowerCase().includes(q)
        }
        exportFilename="sentrix-channel-mappings.csv"
      />

      <DetailDrawer
        open={addOpen}
        onClose={() => setAddOpen(false)}
        title="Map Internal SKU to Marketplace Listing"
        subtitle="Menambahkan relasi baru pada tabel channel_product_mappings"
      >
        <form onSubmit={handleAddMapping} className="space-y-4">
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Internal Master SKU *</label>
            <input
              required
              value={sku}
              onChange={(e) => setSku(e.target.value)}
              placeholder="Masukkan kode SKU internal..."
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px]"
            />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Channel</label>
              <select
                value={channel}
                onChange={(e) => setChannel(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                <option value="Shopee">Shopee</option>
                <option value="Tokopedia">Tokopedia</option>
                <option value="TikTok Shop">TikTok Shop</option>
                <option value="Lazada">Lazada</option>
                <option value="Loopa Store">Loopa Store</option>
                <option value="Shopify">Shopify</option>
                <option value="WooCommerce">WooCommerce</option>
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Store Name</label>
              <input
                value={storeName}
                onChange={(e) => setStoreName(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
              />
            </div>
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Marketplace Item ID *</label>
              <input
                required
                value={extItemId}
                onChange={(e) => setExtItemId(e.target.value)}
                placeholder="259918200"
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[13px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold">Seller SKU</label>
              <input
                value={extSku}
                onChange={(e) => setExtSku(e.target.value)}
                placeholder="KV-BLK-L-2"
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[13px]"
              />
            </div>
          </div>
          <button
            type="submit"
            className="h-10 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC]"
          >
            Simpan Mapping
          </button>
        </form>
      </DetailDrawer>
    </div>
  );
}
