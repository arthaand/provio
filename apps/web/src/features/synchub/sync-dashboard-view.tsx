"use client";

import { useQuery } from "@tanstack/react-query";
import {
  Activity,
  AlertTriangle,
  ArrowRight,
  CheckCircle2,
  Clock,
  GitMerge,
  Layers,
  Package,
  Plug,
  RefreshCw,
  ShieldAlert,
  XCircle,
} from "lucide-react";
import Link from "next/link";
import {
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { PRODUCTS, ProductTile } from "@/components/brand/provio";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import {
  formatDurationMs,
  formatRouteLabel,
  type ChannelConnectionSummary,
  type SyncDashboardSummary,
  type SyncJobSummary,
} from "@/features/synchub/types";
import { api } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { cn, formatNumber } from "@/lib/utils/format";

export function SyncDashboardView() {
  const canRead = useCan("sync:read");

  const dashboardQuery = useQuery({
    queryKey: ["sync-hub", "dashboard"],
    queryFn: () => api<SyncDashboardSummary>("/sync-hub/dashboard"),
    enabled: canRead,
    refetchInterval: 8000,
  });

  const data = dashboardQuery.data;
  const channelStatuses: ChannelConnectionSummary[] = data?.channel_statuses?.length
    ? data.channel_statuses
    : [
        {
          channel_code: "SHOPEE",
          channel_name: "Shopee",
          connected: false,
          connected_count: 0,
          api_health: "DISCONNECTED",
          mapped_skus: 0,
        },
        {
          channel_code: "LOOPA",
          channel_name: "Loopa",
          connected: false,
          connected_count: 0,
          api_health: "DISCONNECTED",
          mapped_skus: 0,
        },
      ];

  const recentColumns: TableColumn<SyncJobSummary>[] = [
    {
      key: "id",
      header: "Sync ID & Waktu",
      sortValue: (r) => r.created_at,
      csvValue: (r) => r.id,
      render: (r) => (
        <div>
          <Link
            href={`/sync/history?job=${r.id}`}
            className="font-mono text-[12px] font-bold text-[#007AFF] hover:underline"
          >
            {r.id.slice(0, 8)}...{r.id.slice(-4)}
          </Link>
          <p className="text-[11px] text-[#64748B]">
            {new Date(r.created_at).toLocaleString("id-ID")}
          </p>
        </div>
      ),
    },
    {
      key: "route",
      header: "Alur Sinkronisasi (Via Sentrix Hub)",
      csvValue: (r) => formatRouteLabel(r.route_pattern),
      render: (r) => (
        <div>
          <p className="text-[12.5px] font-bold text-[#0F172A]">{formatRouteLabel(r.route_pattern)}</p>
          <p className="text-[11px] text-[#64748B]">
            {r.job_type === "INVENTORY_SYNC" ? "Inventory Sync" : "Product Sync"} · Scope: {r.sync_scope}
          </p>
        </div>
      ),
    },
    {
      key: "progress",
      header: "Processed / Success / Failed",
      align: "right",
      sortValue: (r) => r.processed_items,
      csvValue: (r) => `${r.processed_items}/${r.total_items}`,
      render: (r) => (
        <div className="font-mono text-[12px]">
          <span className="font-bold text-[#0F172A]">{formatNumber(r.processed_items)}</span>
          <span className="text-[#64748B]">/{formatNumber(r.total_items)}</span>
          <div className="mt-0.5 text-[11px]">
            <span className="font-semibold text-[#059669]">{formatNumber(r.success_items)} OK</span>
            {" · "}
            <span className={cn("font-semibold", r.failed_items > 0 ? "text-[#DC2626]" : "text-[#64748B]")}>
              {formatNumber(r.failed_items)} Fail
            </span>
          </div>
        </div>
      ),
    },
    {
      key: "duration",
      header: "Durasi",
      align: "right",
      csvValue: (r) => formatDurationMs(r.duration_ms),
      render: (r) => <span className="font-mono text-[12px] text-[#475569]">{formatDurationMs(r.duration_ms)}</span>,
    },
    {
      key: "status",
      header: "Status",
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} />,
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="CENTRAL PRODUCT & INVENTORY MANAGEMENT HUB"
        title="Product & Inventory Sync Dashboard"
        description="Sentrix menjadi pusat otoritas tunggal untuk seluruh alur sinkronisasi katalog, pemetaan SKU, rekonsiliasi stok, dan resolusi konflik lintas channel (Shopee ↔ Sentrix ↔ Loopa)."
        actions={
          <button
            type="button"
            onClick={() => void dashboardQuery.refetch()}
            className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
          >
            <RefreshCw className={cn("h-3.5 w-3.5 text-[#007AFF]", dashboardQuery.isFetching && "animate-spin")} />
            <span>Refresh</span>
          </button>
        }
      />

      {/* Architecture Principle Banner */}
      <div className="rounded-2xl border border-[#CCE4FF] bg-gradient-to-r from-[#E6F2FF] via-white to-[#E6F2FF] p-4 shadow-xs">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <ProductTile product={PRODUCTS[0]} className="h-10 w-10" />
            <div>
              <p className="text-[11px] font-extrabold tracking-wider text-[#007AFF] uppercase">
                Hub-and-Spoke Omnichannel Architecture (Zero Direct Channel-to-Channel Coupling)
              </p>
              <p className="mt-0.5 text-[12.5px] text-[#334155]">
                Seluruh sinkronisasi wajib melewati <strong>Sentrix Central Hub</strong> untuk validasi SKU, otoritas stok{" "}
                <code className="rounded bg-white px-1.5 py-0.5 text-[11.5px] text-[#0F172A]">
                  Available = Physical − Reserved − Safety
                </code>
                , antrian asinkron dengan exponential backoff, dan audit trail.
              </p>
            </div>
          </div>
          <div className="flex items-center gap-2 rounded-xl border border-[#DCE3EE] bg-white px-3.5 py-2 text-[12px] font-bold text-[#0F172A]">
            <ChannelBadge channel="Shopee" className="h-5 w-5 rounded" />
            <span>Shopee</span>
            <ArrowRight className="h-3.5 w-3.5 text-[#007AFF]" />
            <span className="rounded-md bg-[#007AFF] px-2 py-0.5 text-white">SENTRIX HUB</span>
            <ArrowRight className="h-3.5 w-3.5 text-[#007AFF]" />
            <ChannelBadge channel="Loopa" className="h-5 w-5 rounded" />
            <span>Loopa</span>
          </div>
        </div>
      </div>

      {/* 6 Mandatory Summary KPI Cards */}
      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-6">
        <EnterpriseKpiCard
          label="Total Master Products"
          value={formatNumber(data?.total_master_products ?? 0)}
          subtext={`${formatNumber(data?.total_master_skus ?? 0)} Master SKU`}
          icon={<Package className="h-4 w-4" />}
          tone="blue"
        />
        <EnterpriseKpiCard
          label="Total Connected Products"
          value={formatNumber(data?.total_connected_products ?? 0)}
          subtext="Terpetakan ke Channel"
          icon={<GitMerge className="h-4 w-4" />}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label="Products Not Synced"
          value={formatNumber(data?.products_not_synced ?? 0)}
          subtext="Belum terbit di channel"
          icon={<Layers className="h-4 w-4" />}
          tone={(data?.products_not_synced ?? 0) > 0 ? "amber" : "default"}
        />
        <EnterpriseKpiCard
          label="Sync Failed"
          value={formatNumber(data?.sync_failed_count ?? 0)}
          subtext={`DLQ: ${formatNumber(data?.open_dlq_count ?? 0)} item`}
          icon={<XCircle className="h-4 w-4" />}
          tone={(data?.sync_failed_count ?? 0) > 0 ? "red" : "emerald"}
        />
        <EnterpriseKpiCard
          label="Inventory Mismatches"
          value={formatNumber(data?.inventory_mismatches ?? 0)}
          subtext={`Konflik: ${formatNumber(data?.open_conflicts ?? 0)}`}
          icon={<AlertTriangle className="h-4 w-4" />}
          tone={(data?.inventory_mismatches ?? 0) > 0 ? "amber" : "emerald"}
        />
        <EnterpriseKpiCard
          label="Last Synchronization"
          value={
            data?.last_synchronization
              ? new Date(data.last_synchronization).toLocaleTimeString("id-ID", {
                  hour: "2-digit",
                  minute: "2-digit",
                })
              : "—"
          }
          subtext={
            data?.last_synchronization
              ? new Date(data.last_synchronization).toLocaleDateString("id-ID")
              : "Belum ada job"
          }
          icon={<Clock className="h-4 w-4" />}
        />
      </div>

      {/* Channel Status Cards: Shopee & Loopa */}
      <div className="grid gap-4 lg:grid-cols-2">
        {channelStatuses.map((ch) => (
          <div
            key={ch.channel_code}
            className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs"
          >
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-center gap-3">
                <ChannelBadge channel={ch.channel_name || ch.channel_code} className="h-10 w-10 rounded-xl" />
                <div>
                  <div className="flex items-center gap-2">
                    <h2 className="text-[15.5px] font-extrabold text-[#0F172A]">{ch.channel_name}</h2>
                    <EnterpriseStatusBadge
                      status={ch.connected ? "CONNECTED" : "DISCONNECTED"}
                      label={ch.connected ? "Connected" : "Disconnected"}
                    />
                  </div>
                  <p className="mt-0.5 text-[12px] text-[#64748B]">
                    {ch.connected
                      ? `${ch.store_name || "Toko Aktif"} (${ch.external_store_id || "—"}) · Store ${ch.seller_store_code || "MAIN"}`
                      : `Belum ada toko ${ch.channel_name} yang dihubungkan ke Seller Store`}
                  </p>
                </div>
              </div>
              <EnterpriseStatusBadge status={ch.api_health || (ch.connected ? "HEALTHY" : "DISCONNECTED")} />
            </div>

            <div className="mt-4 grid grid-cols-3 gap-2.5 rounded-xl bg-[#F8FAFC] p-3 text-[12px]">
              <div>
                <span className="text-[#64748B]">Connected Stores</span>
                <p className="mt-0.5 font-mono text-[14px] font-extrabold text-[#0F172A]">
                  {formatNumber(ch.connected_count)}
                </p>
              </div>
              <div>
                <span className="text-[#64748B]">Validated SKU Map</span>
                <p className="mt-0.5 font-mono text-[14px] font-extrabold text-[#007AFF]">
                  {formatNumber(ch.mapped_skus)}
                </p>
              </div>
              <div>
                <span className="text-[#64748B]">Last Synced</span>
                <p className="mt-0.5 text-[12px] font-semibold text-[#0F172A]">
                  {ch.last_synchronized
                    ? new Date(ch.last_synchronized).toLocaleString("id-ID", {
                        dateStyle: "short",
                        timeStyle: "short",
                      })
                    : "—"}
                </p>
              </div>
            </div>

            <div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-[#EEF2F7] pt-3">
              <div className="flex items-center gap-2 text-[12px] text-[#64748B]">
                {ch.connected ? (
                  <>
                    <CheckCircle2 className="h-4 w-4 text-[#059669]" />
                    <span>Siap menerima Product & Inventory Sync via Sentrix Hub</span>
                  </>
                ) : (
                  <>
                    <Plug className="h-4 w-4 text-[#D97706]" />
                    <span>Hubungkan akun {ch.channel_name} untuk mengaktifkan sinkronisasi</span>
                  </>
                )}
              </div>
              <div className="flex items-center gap-2">
                <Link
                  href="/integrations"
                  className="rounded-lg border border-[#DCE3EE] bg-white px-3 py-1.5 text-[12px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
                >
                  {ch.connected ? "Kelola Koneksi" : `Connect ${ch.channel_name}`}
                </Link>
                <Link
                  href="/sync/sku-mapping"
                  className="rounded-lg bg-[#E6F2FF] px-3 py-1.5 text-[12px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF]"
                >
                  SKU Mapping
                </Link>
              </div>
            </div>
          </div>
        ))}
      </div>

      {/* Main Split: Recent Sync Activity + Actionable Errors */}
      <div className="grid gap-4 xl:grid-cols-3">
        <div className="space-y-3 xl:col-span-2">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <Activity className="h-4 w-4 text-[#007AFF]" />
              <h2 className="text-[15px] font-bold text-[#0F172A]">Aktivitas Sinkronisasi Terbaru</h2>
            </div>
            <Link href="/sync/history" className="text-[12.5px] font-semibold text-[#007AFF] hover:underline">
              Lihat Semua Histori →
            </Link>
          </div>
          <EnterpriseDataTable
            data={data?.recent_jobs ?? []}
            columns={recentColumns}
            getRowId={(r) => r.id}
            searchPlaceholder="Cari Sync ID, channel, atau status..."
            searchMatcher={(r, q) =>
              r.id.toLowerCase().includes(q) ||
              r.route_pattern.toLowerCase().includes(q) ||
              r.status.toLowerCase().includes(q)
            }
            emptyTitle="Belum ada job sinkronisasi"
            emptyDescription="Jalankan Product Synchronization atau Inventory Synchronization untuk mencatat histori sinkronisasi."
          />
        </div>

        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs">
          <div className="flex items-center justify-between border-b border-[#EEF2F7] pb-3">
            <div className="flex items-center gap-2">
              <ShieldAlert className="h-4 w-4 text-[#DC2626]" />
              <h2 className="text-[15px] font-bold text-[#0F172A]">Error & Konflik Perlu Tindak Lanjut</h2>
            </div>
            <Link href="/sync/history?tab=conflicts" className="text-[12px] font-semibold text-[#007AFF] hover:underline">
              Resolusi Konflik
            </Link>
          </div>

          {(data?.actionable_errors?.length ?? 0) === 0 && (data?.open_conflicts ?? 0) === 0 ? (
            <div className="flex flex-col items-center justify-center py-12 text-center">
              <CheckCircle2 className="h-9 w-9 text-[#059669]" />
              <p className="mt-2.5 text-[13.5px] font-bold text-[#0F172A]">Semua Sinkronisasi Sehat</p>
              <p className="mt-1 max-w-xs text-[12px] text-[#64748B]">
                Tidak ada error sinkronisasi aktif maupun antrian Dead Letter Queue yang tertunda.
              </p>
            </div>
          ) : (
            <div className="mt-3 space-y-2.5">
              {(data?.open_conflicts ?? 0) > 0 && (
                <div className="rounded-xl border border-[#FDE68A] bg-[#FFFBEB] p-3 text-[12px] text-[#92400E]">
                  <div className="flex items-center justify-between font-bold">
                    <span>{formatNumber(data?.open_conflicts ?? 0)} Konflik Data Menunggu Keputusan</span>
                    <Link href="/sync/history?tab=conflicts" className="underline">
                      Tinjau Sekarang →
                    </Link>
                  </div>
                  <p className="mt-1 text-[11.5px]">
                    Pilih otoritas data (Keep Sentrix Data / Use Source Data / Manual Review).
                  </p>
                </div>
              )}

              {(data?.actionable_errors ?? []).map((err) => (
                <div
                  key={err.id}
                  className="rounded-xl border border-[#FECACA] bg-[#FEF2F2]/70 p-3 text-[12px] text-[#7F1D1D]"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-mono font-bold">
                      {err.channel_code} · {err.internal_sku || "SKU"}
                    </span>
                    <span className="text-[11px] text-[#991B1B]">
                      {new Date(err.occurred_at).toLocaleTimeString("id-ID", {
                        hour: "2-digit",
                        minute: "2-digit",
                      })}
                    </span>
                  </div>
                  {err.product_name && (
                    <p className="mt-0.5 truncate font-semibold text-[#0F172A]">{err.product_name}</p>
                  )}
                  <p className="mt-1 text-[11.5px] text-[#991B1B]">{err.message}</p>
                  {err.job_id && (
                    <Link
                      href={`/sync/history?job=${err.job_id}`}
                      className="mt-1.5 inline-block text-[11.5px] font-bold text-[#007AFF] hover:underline"
                    >
                      Buka Detail Job & Retry →
                    </Link>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
