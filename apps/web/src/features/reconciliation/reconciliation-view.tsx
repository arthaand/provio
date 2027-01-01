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
import { ServerSearchBar } from "@/lib/enterprise/use-server-inventory";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

function routeForChannel(channel: string): string {
  const upper = channel.toUpperCase();
  if (upper.includes("LOOPA")) return "PROVIO_TO_LOOPA";
  if (upper.includes("SHOPEE")) return "PROVIO_TO_SHOPEE";
  return "PROVIO_TO_ALL_CHANNELS";
}

const PAGE_SIZE = 50;

export function ReconciliationView() {
  const { t, tr, locale } = useLocale();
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
            ? "Selisih antara stok tersedia PROViO (fisik - ditahan order - safety) dan stok tersedia yang dilaporkan marketplace"
            : "Stok fisik gudang, kuota internal PROViO, dan stok marketplace 100% sinkron",
          recommendedAction: hasDiff ? "Push stok PROViO ke marketplace" : "Tidak ada tindakan diperlukan",
          lastReconciliation: skuItem.last_synced_at
            ? new Date(skuItem.last_synced_at).toLocaleString(locale === "en" ? "en-GB" : "id-ID")
            : "Live Sync",
        };
      });
    });
  }, [invQuery.data, offset, resolvedIds, locale]);

  function runAutoRecon() {
    void invQuery.refetch();
    setToast({
      tone: "ok",
      msg: t(
        "Rekonsiliasi 3 arah menyegarkan halaman ini ({rows} mapping dari {total} varian).",
        "3-way reconciliation refreshed this page ({rows} mappings of {total} variants).",
        { rows: formatNumber(rows.length), total: formatNumber(totalVariants) },
      ),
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
        msg: t(
          "Stok {sku} ({qty} unit) dijadwalkan dikirim ke {channel} lewat Job #{job}.",
          "Stock of {sku} ({qty} units) scheduled to be pushed to {channel} via Job #{job}.",
          { sku: row.sku, qty: formatNumber(row.internalStock), channel: row.channel, job: job.id.slice(0, 8) },
        ),
      });
    } catch (err) {
      setToast({
        tone: "err",
        msg: t("Gagal mengirim stok {sku} ke {channel}: {e}", "Could not push stock of {sku} to {channel}: {e}", {
          sku: row.sku,
          channel: row.channel,
          e: errorMessage(err),
        }),
      });
    } finally {
      setPushing(false);
    }
  }

  const columns: TableColumn<ThreeWayReconRecord>[] = [
    {
      key: "reconNo",
      header: t("ID Rekon & SKU", "Recon ID & SKU"),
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
      header: t("Produk & Variasi", "Product & Variation"),
      sortValue: (r) => `${r.productName} ${r.variant ?? ""}`,
      csvValue: (r) => (r.variant ? `${r.productName} (${r.variant})` : r.productName),
      render: (r) => (
        <div className="max-w-[260px]">
          <p className="truncate font-semibold text-[#0F172A]" title={r.productName}>
            {r.productName}
          </p>
          {r.variant ? (
            <p className="truncate text-[11px] font-medium text-[#64748B]">{r.variant}</p>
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
      header: t("PROViO Tersedia", "PROViO Available"),
      align: "right",
      sortValue: (r) => r.internalStock,
      csvValue: (r) => r.internalStock,
      render: (r) => (
        <div className="text-right" title={t("Stok tersedia = Fisik − Ditahan pesanan − Rusak − Stok aman", "Available = Physical − Held by orders − Damaged − Safety stock")}>
          <p className="font-bold text-[#0F172A]">{formatNumber(r.internalStock)}</p>
          {r.reservedStock ? (
            <p className="text-[10.5px] text-[#94A3B8]">{t("ditahan {n}", "held {n}", { n: formatNumber(r.reservedStock) })}</p>
          ) : null}
        </div>
      ),
    },
    {
      key: "marketplaceStock",
      header: t("Stok Marketplace", "Marketplace Stock"),
      align: "right",
      sortValue: (r) => r.marketplaceStock,
      csvValue: (r) => r.marketplaceStock,
      render: (r) => <span className="font-semibold text-[#007AFF]">{formatNumber(r.marketplaceStock)}</span>,
    },
    {
      key: "physicalStock",
      header: t("Stok Fisik Gudang", "Physical WH Stock"),
      align: "right",
      sortValue: (r) => r.physicalStock,
      csvValue: (r) => r.physicalStock,
      render: (r) => <span className="font-semibold text-[#334155]">{formatNumber(r.physicalStock)}</span>,
    },
    {
      key: "diff",
      header: t("Selisih (Mkt / Fisik)", "Difference (Mkt / Phys)"),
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
      header: t("Rekon Terakhir", "Last Recon"),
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
      header: t("Tindakan", "Resolution"),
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
            <span>{t("Setujui perbaikan", "Approve fix")}</span>
          </button>
        ) : (
          <span className="text-[11.5px] text-[#059669]">{t("Sinkron", "In sync")}</span>
        ),
    },
  ];

  // Phone layout of one SKU × channel: names, the three stocks side by side, then the fix.
  function mobileCard(r: ThreeWayReconRecord) {
    const inSync = r.diffMarketplace === 0 && r.diffPhysical === 0;
    const canFix = r.status === "DISCREPANCY" || r.status === "INVESTIGATING";
    return (
      <div className="space-y-2.5">
        <div className="flex items-start gap-2.5">
          <ChannelBadge channel={r.channel} className="h-8 w-8 shrink-0 rounded-lg" />
          <div className="min-w-0 flex-1">
            <p className="line-clamp-2 text-[13.5px] leading-snug font-semibold text-[#0F172A]">{r.productName}</p>
            <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px]">
              <span className="rounded-md bg-[#F1F5F9] px-1.5 py-0.5 font-mono font-semibold text-[#334155]">{r.sku}</span>
              {r.variant && <span className="truncate text-[#64748B]">{r.variant}</span>}
            </div>
          </div>
          <EnterpriseStatusBadge status={r.status} />
        </div>
        <div className="grid grid-cols-3 overflow-hidden rounded-xl border border-[#EEF2F7] text-center">
          <div className="px-1 py-1.5">
            <p className="text-[15px] leading-tight font-bold text-[#0F172A] tabular-nums">{formatNumber(r.internalStock)}</p>
            <p className="text-[10px] font-semibold text-[#64748B]">{t("PROViO", "PROViO")}</p>
          </div>
          <div className="border-x border-[#EEF2F7] bg-[#F0F7FF] px-1 py-1.5">
            <p className="text-[15px] leading-tight font-bold text-[#007AFF] tabular-nums">{formatNumber(r.marketplaceStock)}</p>
            <p className="truncate text-[10px] font-semibold text-[#64748B]">{r.channel}</p>
          </div>
          <div className="px-1 py-1.5">
            <p className="text-[15px] leading-tight font-bold text-[#334155] tabular-nums">{formatNumber(r.physicalStock)}</p>
            <p className="text-[10px] font-semibold text-[#64748B]">{t("Fisik", "Physical")}</p>
          </div>
        </div>
        <div className="flex items-center justify-between gap-2 text-[11.5px]">
          <span
            className={cn(
              "rounded-full px-2 py-0.5 font-bold tabular-nums",
              inSync ? "bg-[#DCFCE7] text-[#047857]" : "bg-[#FEE2E2] text-[#B91C1C]",
            )}
          >
            {inSync
              ? t("Tidak ada selisih", "No difference")
              : t("Selisih {m} / {p}", "Diff {m} / {p}", {
                  m: r.diffMarketplace > 0 ? `+${r.diffMarketplace}` : r.diffMarketplace,
                  p: r.diffPhysical > 0 ? `+${r.diffPhysical}` : r.diffPhysical,
                })}
          </span>
          <span className="truncate text-[#94A3B8]">{r.warehouse} · {r.lastReconciliation}</span>
        </div>
        {canFix && (
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              setApproveRow(r);
            }}
            className="inline-flex h-10 w-full items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] text-[13px] font-semibold text-white hover:bg-[#0062CC]"
          >
            <CheckCircle2 className="h-4 w-4" />
            {t("Setujui & kirim stok PROViO", "Approve & push PROViO stock")}
          </button>
        )}
      </div>
    );
  }

  const pageDiscrepancies = rows.filter((r) => r.status === "DISCREPANCY").length;
  const pageMatched = rows.filter((r) => r.status === "MATCHED" || r.status === "RESOLVED").length;

  return (
    <div className="space-y-4 sm:space-y-5">
      <EnterprisePageHeader
        category={tr("inventory.reconCategory")}
        title={tr("inventory.reconTitle")}
        description={tr("inventory.reconDesc")}
        actions={
          <button
            type="button"
            onClick={runAutoRecon}
            className="inline-flex h-10 w-full items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[13px] font-semibold text-white hover:bg-[#0062CC] sm:h-9 sm:w-auto sm:text-[12.5px]"
          >
            <Play className="h-3.5 w-3.5" />
            <span>{t("Jalankan rekonsiliasi 3 arah", "Run 3-way reconciliation")}</span>
          </button>
        }
      />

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
            {t("Tutup", "Close")}
          </button>
        </div>
      )}


      <div className="grid grid-cols-2 gap-2.5 sm:gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard label={tr("inventory.reconKpiTotal")} value={formatNumber(totalVariants)} tone="emerald" icon={<Scale className="h-4 w-4" />} />
        {/* The two counts below cover the rows on this page only. */}
        <EnterpriseKpiCard
          label={tr("inventory.reconKpiDiscrepancies")}
          value={formatNumber(pageDiscrepancies)}
          subtext={t("Di halaman ini", "On this page")}
          tone="red"
        />
        <EnterpriseKpiCard
          label={tr("inventory.reconKpiMatched")}
          value={formatNumber(pageMatched)}
          subtext={t("Di halaman ini", "On this page")}
          icon={<SearchCheck className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={tr("inventory.reconKpiAutoOverwrite")}
          value={t("Nonaktif", "Disabled")}
          subtext={t("Wajib persetujuan manual", "Manual approval required")}
        />
      </div>

      <div className="grid gap-3 sm:gap-3.5 xl:grid-cols-2">
        <OrderDeductionPanel />
        <ChannelMismatchPanel />
      </div>

      <ServerSearchBar
        value={search}
        onChange={setSearch}
        placeholder={t("Cari SKU atau nama produk…", "Search SKU or product name…")}
        rightSlot={
          <div className="grid w-full grid-cols-2 gap-2 sm:flex sm:w-auto sm:items-center">
            <select
              value={channelFilter}
              onChange={(e) => setChannelFilter(e.target.value)}
              aria-label={t("Filter channel", "Channel filter")}
              className="h-10 w-full rounded-lg border border-[#CBD5E1] bg-white px-3 text-[13px] font-medium sm:h-9 sm:w-auto sm:text-[12.5px]"
            >
              <option value="">{t("Semua channel", "All channels")}</option>
              <option value="SHOPEE">Shopee</option>
              <option value="LOOPA">Loopa</option>
            </select>
            <label className="inline-flex h-10 cursor-pointer items-center justify-center gap-2 rounded-lg border border-[#CBD5E1] bg-[#F8FAFC] px-3 text-[12.5px] font-semibold text-[#334155] sm:h-9">
              <input
                type="checkbox"
                checked={mismatchesOnly}
                onChange={(e) => setMismatchesOnly(e.target.checked)}
                className="h-4 w-4 rounded border-[#CBD5E1]"
              />
              <span>{t("Hanya selisih", "Differences only")}</span>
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
              { value: "MATCHED", label: t("Sesuai", "Matched") },
              { value: "DISCREPANCY", label: t("Selisih", "Discrepancy") },
              { value: "RESOLVED", label: t("Diselesaikan", "Resolved") },
            ],
          },
        ]}
        filterMatcher={(r, f) => !f.status || f.status === "ALL" || r.status === f.status}
        exportFilename="PROVIO-3way-reconciliation.csv"
        onRowClick={(r) => setSelected(r)}
        isLoading={invQuery.isLoading}
        mobileCard={mobileCard}
        serverPagination={{
          page,
          pages: totalPages,
          total: totalVariants,
          pageSize: PAGE_SIZE,
          onPage: (p) => {
            setPage(p);
            window.scrollTo({ top: 0, behavior: "smooth" });
          },
        }}
      />

      <DetailDrawer
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected ? t("Investigasi Selisih · {sku}", "Discrepancy Investigation · {sku}", { sku: selected.sku }) : ""}
        subtitle={selected ? `${selected.productName} (${selected.channel})` : ""}
        badge={selected && <EnterpriseStatusBadge status={selected.status} />}
      >
        {selected && (
          <div className="space-y-4">
            <div className="grid grid-cols-3 gap-3 rounded-xl bg-[#F8FAFC] p-4 text-center">
              <div>
                <p className="text-[11px] text-[#64748B]">{t("PROViO tersedia", "PROViO available")}</p>
                <p className="text-[18px] font-extrabold">{selected.internalStock}</p>
              </div>
              <div>
                <p className="text-[11px] text-[#64748B]">{t("Marketplace", "Marketplace")}</p>
                <p className="text-[18px] font-extrabold text-[#007AFF]">{selected.marketplaceStock}</p>
              </div>
              <div>
                <p className="text-[11px] text-[#64748B]">{t("Fisik gudang", "Physical WH")}</p>
                <p className="text-[18px] font-extrabold">{selected.physicalStock}</p>
              </div>
            </div>
            <p className="text-[13px] text-[#475569]">
              {t(
                "Selisih marketplace {m} unit dan fisik {p} unit dicatat untuk diperiksa tim operasional sebelum stok dikirim ulang.",
                "A marketplace difference of {m} units and a physical difference of {p} units are logged for the operations team before stock is pushed again.",
                { m: selected.diffMarketplace, p: selected.diffPhysical },
              )}
            </p>
          </div>
        )}
      </DetailDrawer>

      <ConfirmDialog
        open={!!approveRow}
        onClose={() => {
          if (!pushing) setApproveRow(null);
        }}
        title={t("Setujui penyesuaian · {sku}", "Approve adjustment · {sku}", { sku: approveRow?.sku ?? "" })}
        description={
          approveRow
            ? t(
                "Kirim stok PROViO ({qty} unit) ke {channel} dan tandai rekonsiliasi sebagai selesai?",
                "Push PROViO stock ({qty} units) to {channel} and mark the reconciliation as resolved?",
                { qty: formatNumber(approveRow.internalStock), channel: approveRow.channel },
              )
            : ""
        }
        confirmLabel={pushing ? t("Mengirim ke channel…", "Pushing to the channel…") : t("Setujui & kirim stok", "Approve & push stock")}
        requireNote
        onConfirm={() => {
          if (!approveRow || pushing) return;
          void handleApproveAndPush(approveRow);
        }}
      />
    </div>
  );
}
