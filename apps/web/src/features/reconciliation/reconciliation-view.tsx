"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, Play, Scale, SearchCheck } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import {
  ConfirmDialog,
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { ChannelMismatchPanel, OrderDeductionPanel } from "@/features/reconciliation/stock-authority-panels";
import type { InventorySyncRow, SyncJobSummary } from "@/features/synchub/types";
import { api, errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import type { ThreeWayReconRecord } from "@/lib/enterprise/mock-data";
import { ServerPaginationBar, ServerSearchBar } from "@/lib/enterprise/use-server-inventory";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

function routeForChannel(channel: string): string {
  const upper = channel.toUpperCase();
  if (upper.includes("LOOPA")) return "SENTRIX_TO_LOOPA";
  if (upper.includes("SHOPEE")) return "SENTRIX_TO_SHOPEE";
  return "SENTRIX_TO_ALL_CHANNELS";
}

const PAGE_SIZE = 50;

export function ReconciliationView() {
  const { tr } = useLocale();
  const queryClient = useQueryClient();
  const canRead = useCan("inventory:read");
  const [resolvedIds, setResolvedIds] = useState<Set<string>>(new Set());
  const [selected, setSelected] = useState<ThreeWayReconRecord | null>(null);
  const [approveRow, setApproveRow] = useState<ThreeWayReconRecord | null>(null);
  const [pushing, setPushing] = useState(false);
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  const [search, setSearch] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [channelFilter, setChannelFilter] = useState("");
  const [mismatchesOnly, setMismatchesOnly] = useState(false);
  const [page, setPage] = useState(1);

  useEffect(() => {
    const t = setTimeout(() => {
      setDebouncedSearch(search.trim());
      setPage(1);
    }, 250);
    return () => clearTimeout(t);
  }, [search]);

  useEffect(() => {
    setPage(1);
  }, [channelFilter, mismatchesOnly]);

  const offset = (page - 1) * PAGE_SIZE;

  const invQuery = useQuery({
    queryKey: ["sync-hub", "inventory", "recon-page", debouncedSearch, channelFilter, mismatchesOnly, PAGE_SIZE, offset],
    queryFn: () => {
      const sp = new URLSearchParams();
      sp.set("limit", String(PAGE_SIZE));
      sp.set("offset", String(offset));
      if (debouncedSearch) sp.set("q", debouncedSearch);
      if (channelFilter) sp.set("channel", channelFilter);
      if (mismatchesOnly) sp.set("mismatches_only", "true");
      return api<{ items: InventorySyncRow[]; total: number }>(`/sync-hub/inventory?${sp.toString()}`);
    },
    enabled: canRead,
  });

  const totalVariants = invQuery.data?.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(totalVariants / PAGE_SIZE));

  const rows = useMemo<ThreeWayReconRecord[]>(() => {
    return (invQuery.data?.items ?? []).flatMap((skuItem, idx) => {
      const channels =
        skuItem.mapped_channels?.length > 0
          ? skuItem.mapped_channels
          : Object.keys(skuItem.channel_reported ?? {});
      return channels.map((ch, mIdx) => {
        const id = `${skuItem.variant_id}-recon-${ch}-${mIdx}`;
        const resolved = resolvedIds.has(id);
        const sellable = skuItem.available_stock;
        const reported = skuItem.channel_reported?.[ch] ?? sellable;
        const diffMkt = resolved ? 0 : reported - sellable;
        const diffPhys = resolved
          ? 0
          : Math.min(0, skuItem.physical_stock - skuItem.reserved_stock - skuItem.safety_stock);
        const hasDiff = diffMkt !== 0 || diffPhys !== 0;
        const chLabel = ch === "SHOPEE" ? "Shopee" : ch === "LOOPA" ? "Loopa Store" : ch;
        return {
          id,
          reconNo: `RCN-${String(offset + idx + 1).padStart(5, "0")}`,
          sku: skuItem.master_sku,
          productName: skuItem.product_name,
          variant: skuItem.variant_name,
          channel: chLabel,
          warehouse: skuItem.warehouse_code || "WH-UTAMA",
          internalStock: sellable,
          reservedStock: skuItem.reserved_stock,
          marketplaceStock: resolved ? sellable : reported,
          physicalStock: skuItem.physical_stock,
          diffMarketplace: diffMkt,
          diffPhysical: diffPhys,
          status: resolved ? "RESOLVED" : hasDiff ? "DISCREPANCY" : "MATCHED",
          rootCause: hasDiff
            ? "Selisih antara stok tersedia SENTRIX (fisik - ditahan order - safety) dan stok tersedia yang dilaporkan marketplace"
            : "Stok fisik gudang, kuota internal SENTRIX, dan stok marketplace 100% sinkron",
          recommendedAction: hasDiff ? "Push stok SENTRIX ke marketplace" : "Tidak ada tindakan diperlukan",
          lastReconciliation: skuItem.last_synced_at
            ? new Date(skuItem.last_synced_at).toLocaleString("id-ID")
            : "Live Sync",
        };
      });
    });
  }, [invQuery.data, offset, resolvedIds]);

  function runAutoRecon() {
    void invQuery.refetch();
    setToast({
      tone: "ok",
      msg: `Auto-Reconciliation 3-arah selesai menyegarkan halaman aktif (${formatNumber(rows.length)} mapping dari ${formatNumber(totalVariants)} varian).`,
    });
  }

  async function handleApproveAndPush(row: ThreeWayReconRecord) {
    setPushing(true);
    const routePattern = routeForChannel(row.channel);
    try {
      const job = await api<SyncJobSummary>("/sync-hub/inventory/sync", {
        method: "POST",
        body: {
          route_pattern: routePattern,
          mode: "SELECTIVE",
          skus: [row.sku],
        },
      });
      setResolvedIds((prev) => new Set(prev).add(row.id));
      setApproveRow(null);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["sync-hub", "jobs"] }),
        queryClient.invalidateQueries({ queryKey: ["sync-hub", "inventory"] }),
        queryClient.invalidateQueries({ queryKey: ["inventory"] }),
      ]);
      setToast({
        tone: "ok",
        msg: `Stok ${row.sku} (${formatNumber(row.internalStock)} unit) berhasil dijadwalkan push ke ${row.channel} via Job #${job.id.slice(0, 8)}.`,
      });
    } catch (err) {
      setToast({
        tone: "err",
        msg: `Gagal push stok ${row.sku} ke ${row.channel}: ${errorMessage(err)}`,
      });
    } finally {
      setPushing(false);
    }
  }

  const columns: TableColumn<ThreeWayReconRecord>[] = [
    {
      key: "reconNo",
      header: "Recon ID & SKU",
      sortValue: (r) => r.sku,
      csvValue: (r) => `${r.reconNo} / ${r.sku}`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.sku}</p>
          <p className="text-[11px] text-[#64748B]">
            {r.reconNo} · {r.warehouse}
          </p>
        </div>
      ),
    },
    {
      key: "productName",
      header: "Nama Produk & Variasi",
      sortValue: (r) => `${r.productName} ${r.variant ?? ""}`,
      csvValue: (r) => (r.variant ? `${r.productName} (${r.variant})` : r.productName),
      render: (r) => (
        <div className="max-w-[260px]">
          <p className="truncate font-semibold text-[#0F172A]" title={r.productName}>
            {r.productName}
          </p>
          {r.variant ? (
            <p className="truncate text-[11px] font-medium text-[#64748B]">Variasi: {r.variant}</p>
          ) : null}
        </div>
      ),
    },
    {
      key: "channel",
      header: "Channel",
      sortValue: (r) => r.channel,
      csvValue: (r) => r.channel,
      render: (r) => (
        <span className="inline-flex items-center gap-2 font-semibold">
          <ChannelBadge channel={r.channel} className="h-5 w-5 rounded-[5px]" />
          <span>{r.channel}</span>
        </span>
      ),
    },
    {
      key: "internalStock",
      header: "Internal Quota (Tersedia)",
      align: "right",
      sortValue: (r) => r.internalStock,
      csvValue: (r) => r.internalStock,
      render: (r) => (
        <div className="text-right" title="Stok tersedia = Fisik - Ditahan order - Rusak - Safety stock">
          <p className="font-bold text-[#0F172A]">{formatNumber(r.internalStock)}</p>
          {r.reservedStock ? (
            <p className="text-[10.5px] text-[#94A3B8]">ditahan {formatNumber(r.reservedStock)}</p>
          ) : null}
        </div>
      ),
    },
    {
      key: "marketplaceStock",
      header: "Marketplace Stock",
      align: "right",
      sortValue: (r) => r.marketplaceStock,
      csvValue: (r) => r.marketplaceStock,
      render: (r) => <span className="font-semibold text-[#007AFF]">{formatNumber(r.marketplaceStock)}</span>,
    },
    {
      key: "physicalStock",
      header: "Physical WH Stock",
      align: "right",
      sortValue: (r) => r.physicalStock,
      csvValue: (r) => r.physicalStock,
      render: (r) => <span className="font-semibold text-[#334155]">{formatNumber(r.physicalStock)}</span>,
    },
    {
      key: "diff",
      header: "Difference (Mkt / Phys)",
      align: "right",
      sortValue: (r) => Math.abs(r.diffMarketplace) + Math.abs(r.diffPhysical),
      csvValue: (r) => `${r.diffMarketplace} / ${r.diffPhysical}`,
      render: (r) => (
        <span
          className={cn(
            "font-bold",
            r.diffMarketplace === 0 && r.diffPhysical === 0 ? "text-[#059669]" : "text-[#DC2626]",
          )}
        >
          {r.diffMarketplace > 0 ? `+${r.diffMarketplace}` : r.diffMarketplace} /{" "}
          {r.diffPhysical > 0 ? `+${r.diffPhysical}` : r.diffPhysical}
        </span>
      ),
    },
    {
      key: "lastReconciliation",
      header: "Last Recon",
      csvValue: (r) => r.lastReconciliation,
      render: (r) => <span className="text-[12px] text-[#64748B]">{r.lastReconciliation}</span>,
    },
    {
      key: "status",
      header: "Status",
      sortValue: (r) => r.status,
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} />,
    },
    {
      key: "action",
      header: "Resolution",
      align: "right",
      render: (r) =>
        r.status === "DISCREPANCY" || r.status === "INVESTIGATING" ? (
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              setApproveRow(r);
            }}
            className="inline-flex items-center gap-1 rounded-lg bg-[#E6F2FF] px-2.5 py-1 text-[11.5px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF]"
          >
            <CheckCircle2 className="h-3.5 w-3.5" />
            <span>Approve Fix</span>
          </button>
        ) : (
          <span className="text-[11.5px] text-[#059669]">In Sync</span>
        ),
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={tr("inventory.reconCategory")}
        title={tr("inventory.reconTitle")}
        description={tr("inventory.reconDesc")}
        actions={
          <button
            type="button"
            onClick={runAutoRecon}
            className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
          >
            <Play className="h-3.5 w-3.5" />
            <span>Run 3-Way Auto Reconciliation</span>
          </button>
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
          <button type="button" onClick={() => setToast(null)} className="text-xs underline">
            Tutup
          </button>
        </div>
      )}

      <div className="grid gap-3.5 xl:grid-cols-2">
        <OrderDeductionPanel />
        <ChannelMismatchPanel />
      </div>

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard label={tr("inventory.reconKpiTotal")} value={formatNumber(totalVariants)} tone="emerald" icon={<Scale className="h-4 w-4" />} />
        <EnterpriseKpiCard label={tr("inventory.reconKpiDiscrepancies")} value={formatNumber(rows.filter((r) => r.status === "DISCREPANCY").length)} tone="red" />
        <EnterpriseKpiCard label={tr("inventory.reconKpiMatched")} value={formatNumber(rows.filter((r) => r.status === "MATCHED" || r.status === "RESOLVED").length)} icon={<SearchCheck className="h-4 w-4" />} />
        <EnterpriseKpiCard label={tr("inventory.reconKpiAutoOverwrite")} value="Disabled" subtext="Wajib approval manual" />
      </div>

      <ServerSearchBar
        value={search}
        onChange={setSearch}
        placeholder="Cari SKU, SKU Induk, atau nama produk di server..."
        rightSlot={
          <div className="flex flex-wrap items-center gap-2">
            <select
              value={channelFilter}
              onChange={(e) => setChannelFilter(e.target.value)}
              className="h-9 rounded-lg border border-[#CBD5E1] bg-white px-3 text-[12.5px] font-medium"
            >
              <option value="">Semua Channel</option>
              <option value="SHOPEE">Shopee</option>
              <option value="LOOPA">Loopa</option>
            </select>
            <label className="inline-flex h-9 cursor-pointer items-center gap-2 rounded-lg border border-[#CBD5E1] bg-[#F8FAFC] px-3 text-[12.5px] font-semibold text-[#334155]">
              <input
                type="checkbox"
                checked={mismatchesOnly}
                onChange={(e) => setMismatchesOnly(e.target.checked)}
                className="h-4 w-4 rounded border-[#CBD5E1]"
              />
              <span>Hanya yang Selisih</span>
            </label>
          </div>
        }
      />

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(r) => r.id}
        filters={[
          {
            key: "status",
            label: "Status",
            options: [
              { value: "MATCHED", label: "Matched" },
              { value: "DISCREPANCY", label: "Discrepancy" },
              { value: "RESOLVED", label: "Resolved" },
            ],
          },
        ]}
        filterMatcher={(r, f) => !f.status || f.status === "ALL" || r.status === f.status}
        exportFilename="sentrix-3way-reconciliation.csv"
        onRowClick={(r) => setSelected(r)}
      />

      <ServerPaginationBar
        page={page}
        totalPages={totalPages}
        total={totalVariants}
        pageSize={PAGE_SIZE}
        onPageChange={setPage}
      />

      <DetailDrawer
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected ? `Discrepancy Investigation · ${selected.sku}` : ""}
        subtitle={selected ? `${selected.productName} (${selected.channel})` : ""}
        badge={selected && <EnterpriseStatusBadge status={selected.status} />}
      >
        {selected && (
          <div className="space-y-4">
            <div className="grid grid-cols-3 gap-3 rounded-xl bg-[#F8FAFC] p-4 text-center">
              <div>
                <p className="text-[11px] text-[#64748B]">Internal Quota</p>
                <p className="text-[18px] font-extrabold">{selected.internalStock}</p>
              </div>
              <div>
                <p className="text-[11px] text-[#64748B]">Marketplace Live</p>
                <p className="text-[18px] font-extrabold text-[#007AFF]">{selected.marketplaceStock}</p>
              </div>
              <div>
                <p className="text-[11px] text-[#64748B]">Physical WH</p>
                <p className="text-[18px] font-extrabold">{selected.physicalStock}</p>
              </div>
            </div>
            <p className="text-[13px] text-[#475569]">
              Selisih marketplace sebesar <strong>{selected.diffMarketplace}</strong> unit dan fisik sebesar{" "}
              <strong>{selected.diffPhysical}</strong> unit dicatat untuk investigasi tim operasional sebelum push ulang dilakukan.
            </p>
          </div>
        )}
      </DetailDrawer>

      <ConfirmDialog
        open={!!approveRow}
        onClose={() => {
          if (!pushing) setApproveRow(null);
        }}
        title={`Approve Reconciliation Adjustment · ${approveRow?.sku ?? ""}`}
        description={
          approveRow
            ? `Push stok SENTRIX (${formatNumber(approveRow.internalStock)} unit) ke ${approveRow.channel} dan tandai rekonsiliasi sebagai RESOLVED?`
            : "Setujui sinkronisasi ulang kuota internal ke marketplace dan tandai rekonsiliasi sebagai RESOLVED?"
        }
        confirmLabel={pushing ? "Mengirim ke Channel..." : "Approve & Push Stock"}
        requireNote
        onConfirm={() => {
          if (!approveRow || pushing) return;
          void handleApproveAndPush(approveRow);
        }}
      />
    </div>
  );
}
