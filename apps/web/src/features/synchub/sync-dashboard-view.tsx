"use client";

import { useQuery } from "@tanstack/react-query";
import {
  Activity,
  AlertTriangle,
  CheckCircle2,
  Clock,
  GitMerge,
  Layers,
  Link2,
  Package,
  RefreshCw,
  Settings2,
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
import { dashboardChannels, HubDiagram } from "@/features/synchub/hub-diagram";
import { SyncDashboardPhone } from "@/features/synchub/sync-dashboard-phone";
import {
  formatDurationMs,
  formatRouteLabel,
  type ChannelConnectionSummary,
  type SyncDashboardSummary,
  type SyncJobSummary,
} from "@/features/synchub/types";
import { api } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

export function SyncDashboardView() {
  const { tr, t, locale } = useLocale();
  const dateLocale = locale === "en" ? "en-GB" : "id-ID";
  const canRead = useCan("sync:read");

  const dashboardQuery = useQuery({
    queryKey: ["sync-hub", "dashboard"],
    queryFn: () => api<SyncDashboardSummary>("/sync-hub/dashboard"),
    enabled: canRead,
    refetchInterval: 8000,
  });

  const data = dashboardQuery.data;
  // Shopee, TikTok Shop & Tokopedia (merged) and Shopify; Loopa is hidden.
  const channelStatuses: ChannelConnectionSummary[] = dashboardChannels(data?.channel_statuses);

  const recentColumns: TableColumn<SyncJobSummary>[] = [
    {
      key: "id",
      header: t("ID & waktu", "ID & time"),
      width: "24%",
      sortValue: (r) => r.created_at,
      csvValue: (r) => r.id,
      render: (r) => (
        <div>
          <Link
            href={`/sync/history?job=${r.id}`}
            className="font-mono text-[12px] font-bold text-[#007AFF] hover:underline"
          >
            {r.id.slice(0, 8)}
          </Link>
          <p className="truncate text-[11px] text-[#64748B]">
            {new Date(r.created_at).toLocaleString(dateLocale, { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" })}
          </p>
        </div>
      ),
    },
    {
      key: "route",
      header: t("Alur sinkron", "Sync route"),
      width: "34%",
      csvValue: (r) => formatRouteLabel(r.route_pattern),
      render: (r) => (
        <div>
          <p className="truncate text-[12.5px] font-bold text-[#0F172A]" title={formatRouteLabel(r.route_pattern)}>
            {formatRouteLabel(r.route_pattern)}
          </p>
          <p className="truncate text-[11px] text-[#64748B]">
            {r.job_type === "INVENTORY_SYNC" ? t("Sinkron stok", "Stock sync") : t("Sinkron produk", "Product sync")} · {r.sync_scope}
          </p>
        </div>
      ),
    },
    {
      key: "progress",
      header: t("Hasil", "Result"),
      width: "17%",
      align: "right",
      sortValue: (r) => r.processed_items,
      csvValue: (r) => `${r.processed_items}/${r.total_items}`,
      render: (r) => (
        <div className="font-mono text-[12px]">
          <span className="font-bold text-[#0F172A]">{formatNumber(r.processed_items)}</span>
          <span className="text-[#64748B]">/{formatNumber(r.total_items)}</span>
          <div className="mt-0.5 text-[11px]">
            <span className="font-semibold text-[#059669]">{t("{n} berhasil", "{n} ok", { n: formatNumber(r.success_items) })}</span>
            {" · "}
            <span className={cn("font-semibold", r.failed_items > 0 ? "text-[#DC2626]" : "text-[#64748B]")}>
              {t("{n} gagal", "{n} failed", { n: formatNumber(r.failed_items) })}
            </span>
          </div>
        </div>
      ),
    },
    {
      key: "duration",
      header: t("Durasi", "Duration"),
      width: "11%",
      align: "right",
      csvValue: (r) => formatDurationMs(r.duration_ms),
      render: (r) => <span className="font-mono text-[12px] text-[#475569]">{formatDurationMs(r.duration_ms)}</span>,
    },
    {
      key: "status",
      header: "Status",
      width: "14%",
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} />,
    },
  ];

  return (
    <div className="space-y-5 max-sm:space-y-4">
      <EnterprisePageHeader
        category={tr("sync.dashCategory")}
        title={tr("sync.dashTitle")}
        description={tr("sync.dashDesc")}
        hideActionsOnPhone
        actions={
          <button
            type="button"
            onClick={() => void dashboardQuery.refetch()}
            className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
          >
            <RefreshCw className={cn("h-3.5 w-3.5 text-[#007AFF]", dashboardQuery.isFetching && "animate-spin")} />
            <span>{t("Muat ulang", "Refresh")}</span>
          </button>
        }
      />

      {/* Phone: a compact one-screen summary replaces the sections below (they are hidden on phones). */}
      <SyncDashboardPhone data={data} channels={channelStatuses} />

      {/* Architecture Principle Banner */}
      <div className="rounded-2xl border border-[#CCE4FF] bg-gradient-to-r from-[#E6F2FF] via-white to-[#E6F2FF] p-4 shadow-xs max-sm:hidden">
        <div className="flex flex-col items-center justify-between gap-4 max-sm:gap-2.5 lg:flex-row">
          <div className="flex min-w-0 flex-1 items-center gap-3">
            <ProductTile product={PRODUCTS[0]} className="h-10 w-10 max-sm:hidden" />
            <div>
              <p className="text-[11px] font-extrabold tracking-wider text-[#007AFF] uppercase">
                {t("Semua kanal tersinkron lewat PROViO Hub", "Every channel syncs through the PROViO Hub")}
              </p>
              <p className="mt-0.5 text-[12.5px] text-[#334155] max-sm:hidden">
                {t(
                  "Marketplace tidak saling terhubung langsung. PROViO Hub menjadi pusat: mencocokkan SKU, menghitung stok tersedia (fisik − dipesan − stok pengaman), lalu mengirim pembaruan ke setiap kanal dan menarik pesanan baru dari sana.",
                  "Marketplaces never talk to each other directly. The PROViO Hub sits in the middle: it matches SKUs, works out available stock (physical − reserved − safety stock), then pushes updates to every channel and pulls new orders back.",
                )}
              </p>
            </div>
          </div>
          {/* Hub-and-spoke: PROViO Hub in the middle, linked two ways to every marketplace channel. */}
          <div className="w-full max-w-[460px] shrink-0 lg:w-[420px] xl:w-[460px]">
            <HubDiagram channels={channelStatuses} />
          </div>
        </div>
      </div>

      {/* 6 Mandatory Summary KPI Cards */}
      <div className="grid grid-cols-2 gap-3.5 max-sm:hidden lg:grid-cols-6">
        <EnterpriseKpiCard
          label={tr("sync.dashKpiMaster")}
          value={formatNumber(data?.total_master_products ?? 0)}
          subtext={`${formatNumber(data?.total_master_skus ?? 0)} Master SKU`}
          icon={<Package className="h-4 w-4" />}
          tone="blue"
        />
        <EnterpriseKpiCard
          label={tr("sync.dashKpiConnected")}
          value={formatNumber(data?.total_connected_products ?? 0)}
          subtext={t("Terpetakan ke kanal", "Mapped to channels")}
          icon={<GitMerge className="h-4 w-4" />}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label={tr("sync.dashKpiNotSynced")}
          value={formatNumber(data?.products_not_synced ?? 0)}
          subtext={t("Belum tayang di kanal", "Not live on channels yet")}
          icon={<Layers className="h-4 w-4" />}
          tone={(data?.products_not_synced ?? 0) > 0 ? "amber" : "default"}
        />
        <EnterpriseKpiCard
          label={tr("sync.dashKpiFailed")}
          value={formatNumber(data?.sync_failed_count ?? 0)}
          subtext={`DLQ: ${formatNumber(data?.open_dlq_count ?? 0)} item`}
          icon={<XCircle className="h-4 w-4" />}
          tone={(data?.sync_failed_count ?? 0) > 0 ? "red" : "emerald"}
        />
        <EnterpriseKpiCard
          label={tr("sync.dashKpiMismatch")}
          value={formatNumber(data?.inventory_mismatches ?? 0)}
          subtext={t("Konflik: {n}", "Conflicts: {n}", { n: formatNumber(data?.open_conflicts ?? 0) })}
          icon={<AlertTriangle className="h-4 w-4" />}
          tone={(data?.inventory_mismatches ?? 0) > 0 ? "amber" : "emerald"}
        />
        <EnterpriseKpiCard
          label={tr("sync.dashKpiLastSync")}
          value={
            data?.last_synchronization
              ? new Date(data.last_synchronization).toLocaleTimeString(dateLocale, {
                hour: "2-digit",
                minute: "2-digit",
              })
              : "—"
          }
          subtext={
            data?.last_synchronization
              ? new Date(data.last_synchronization).toLocaleDateString(dateLocale)
              : t("Belum ada sinkron", "No sync yet")
          }
          icon={<Clock className="h-4 w-4" />}
        />
      </div>

      {/* Channel status cards: Shopee, TikTok Shop & Tokopedia, Shopify */}
      <div className="grid gap-4 max-sm:hidden lg:grid-cols-3">
        {channelStatuses.map((ch) => (
          <div
            key={ch.channel_code}
            className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs max-sm:p-4"
          >
            {/* One status per card: connected / not connected, plus a warning only when a connection needs attention. */}
            <div className="flex items-start gap-3">
              <ChannelBadge channel={ch.channel_name || ch.channel_code} className="h-10 w-10 shrink-0 rounded-xl" />
              <div className="min-w-0 flex-1">
                <div className="flex items-start justify-between gap-2">
                  <h2 className="truncate text-[15px] font-extrabold text-[#0F172A]">{ch.channel_name}</h2>
                  {ch.connected && ch.api_health && ch.api_health.toUpperCase() !== "HEALTHY" ? (
                    <EnterpriseStatusBadge status="DEGRADED" label={t("Perlu dicek", "Needs attention")} />
                  ) : (
                    <EnterpriseStatusBadge
                      status={ch.connected ? "CONNECTED" : "DISCONNECTED"}
                      label={ch.connected ? t("Terhubung", "Connected") : t("Belum terhubung", "Not connected")}
                    />
                  )}
                </div>
                {ch.connected ? (
                  <>
                    <p className="mt-0.5 truncate text-[12.5px] font-semibold text-[#334155]">
                      {ch.store_name || t("Toko aktif", "Active shop")}
                    </p>
                    <p className="truncate text-[11.5px] text-[#94A3B8]">
                      {[ch.seller_store_code, ch.external_store_id && `ID ${ch.external_store_id}`].filter(Boolean).join(" · ")}
                    </p>
                  </>
                ) : (
                  <p className="mt-0.5 text-[12px] text-[#64748B]">
                    {t("Belum ada akun toko yang terhubung", "No shop account connected yet")}
                  </p>
                )}
              </div>
            </div>

            <div className="mt-4 grid grid-cols-3 gap-2.5 rounded-xl bg-[#F8FAFC] p-3 text-[12px] max-sm:mt-3 max-sm:gap-2 max-sm:p-2.5 max-sm:text-[11px]">
              <div>
                <span className="text-[#64748B]">{t("Toko terhubung", "Connected shops")}</span>
                <p className="mt-0.5 font-mono text-[14px] font-extrabold text-[#0F172A]">
                  {formatNumber(ch.connected_count)}
                </p>
              </div>
              <div>
                <span className="text-[#64748B]">{t("SKU terpetakan", "Mapped SKUs")}</span>
                <p className="mt-0.5 font-mono text-[14px] font-extrabold text-[#007AFF]">
                  {formatNumber(ch.mapped_skus)}
                </p>
              </div>
              <div>
                <span className="text-[#64748B]">{t("Sinkron terakhir", "Last synced")}</span>
                <p className="mt-0.5 text-[12px] font-semibold text-[#0F172A]">
                  {ch.last_synchronized
                    ? new Date(ch.last_synchronized).toLocaleString(dateLocale, {
                      day: "numeric",
                      month: "short",
                      hour: "2-digit",
                      minute: "2-digit",
                    })
                    : "—"}
                </p>
              </div>
            </div>

            <div className="mt-4 border-t border-[#EEF2F7] pt-3 max-sm:mt-3">
              <div className="grid grid-cols-2 gap-2">
                <Link
                  href="/integrations"
                  className="inline-flex h-9 items-center justify-center gap-1.5 rounded-lg border border-[#DCE3EE] bg-white px-3 text-[12px] font-semibold whitespace-nowrap text-[#334155] hover:bg-[#F8FAFC]"
                >
                  {ch.connected ? <Settings2 className="h-3.5 w-3.5" /> : <Link2 className="h-3.5 w-3.5" />}
                  {ch.connected ? t("Kelola koneksi", "Manage connection") : t("Hubungkan", "Connect")}
                </Link>
                <Link
                  href="/sync/sku-mapping"
                  className="inline-flex h-9 items-center justify-center gap-1.5 rounded-lg bg-[#E6F2FF] px-3 text-[12px] font-semibold whitespace-nowrap text-[#007AFF] hover:bg-[#CCE4FF]"
                >
                  <GitMerge className="h-3.5 w-3.5" />
                  {t("Pemetaan SKU", "SKU mapping")}
                </Link>
              </div>
            </div>
          </div>
        ))}
      </div>

      {/* Main Split: Recent Sync Activity + Actionable Errors */}
      <div className="grid gap-4 max-sm:hidden xl:grid-cols-3">
        <div className="min-w-0 space-y-3 xl:col-span-2">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Activity className="h-4 w-4 text-[#007AFF]" />
              <h2 className="text-[15px] font-bold text-[#0F172A] max-sm:text-[14px]">{t("Aktivitas sinkron terbaru", "Recent sync activity")}</h2>
            </div>
            <Link href="/sync/history" className="shrink-0 text-[12.5px] font-semibold whitespace-nowrap text-[#007AFF] hover:underline">
              {t("Lihat semua →", "View all →")}
            </Link>
          </div>
          <EnterpriseDataTable
            data={data?.recent_jobs ?? []}
            columns={recentColumns}
            fitWidth
            getRowId={(r) => r.id}
            searchPlaceholder={t("Cari ID sinkron, kanal, atau status...", "Search sync ID, channel or status...")}
            searchMatcher={(r, q) =>
              r.id.toLowerCase().includes(q) ||
              r.route_pattern.toLowerCase().includes(q) ||
              r.status.toLowerCase().includes(q)
            }
            emptyTitle={t("Belum ada aktivitas sinkron", "No sync activity yet")}
            emptyDescription={t(
              "Jalankan sinkron produk atau stok untuk mulai mencatat riwayat.",
              "Run a product or stock sync to start recording history.",
            )}
            mobileCard={(r) => (
              <Link href={`/sync/history?job=${r.id}`} className="block">
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <p className="truncate text-[13px] font-bold text-[#0F172A]">{formatRouteLabel(r.route_pattern)}</p>
                    <p className="text-[11px] text-[#64748B]">
                      {r.job_type === "INVENTORY_SYNC" ? t("Sinkron stok", "Stock sync") : t("Sinkron produk", "Product sync")}
                      {" · "}
                      {new Date(r.created_at).toLocaleString(dateLocale, { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" })}
                    </p>
                  </div>
                  <EnterpriseStatusBadge status={r.status} />
                </div>
                <div className="mt-2 flex items-center justify-between text-[11.5px]">
                  <span>
                    <span className="font-semibold text-[#059669]">{t("{n} berhasil", "{n} ok", { n: formatNumber(r.success_items) })}</span>
                    {" · "}
                    <span className={cn("font-semibold", r.failed_items > 0 ? "text-[#DC2626]" : "text-[#64748B]")}>
                      {t("{n} gagal", "{n} failed", { n: formatNumber(r.failed_items) })}
                    </span>
                  </span>
                  <span className="font-mono text-[#64748B]">{formatDurationMs(r.duration_ms)}</span>
                </div>
              </Link>
            )}
          />
        </div>

        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs max-sm:p-4">
          <div className="flex items-center justify-between gap-2 border-b border-[#EEF2F7] pb-3">
            <div className="flex items-center gap-2">
              <ShieldAlert className="h-4 w-4 text-[#DC2626]" />
              <h2 className="text-[15px] font-bold text-[#0F172A] max-sm:text-[14px]">{t("Error & konflik", "Errors & conflicts")}</h2>
            </div>
            <Link href="/sync/history?tab=conflicts" className="shrink-0 text-[12px] font-semibold whitespace-nowrap text-[#007AFF] hover:underline">
              {t("Selesaikan konflik", "Resolve conflicts")}
            </Link>
          </div>

          {(data?.actionable_errors?.length ?? 0) === 0 && (data?.open_conflicts ?? 0) === 0 ? (
            <div className="flex flex-col items-center justify-center py-12 text-center max-sm:py-7">
              <CheckCircle2 className="h-9 w-9 text-[#059669]" />
              <p className="mt-2.5 text-[13.5px] font-bold text-[#0F172A]">{t("Semua sinkron lancar", "All syncs healthy")}</p>
              <p className="mt-1 max-w-xs text-[12px] text-[#64748B]">
                {t("Tidak ada error atau antrean gagal yang perlu ditangani.", "No errors or failed queue items to handle.")}
              </p>
            </div>
          ) : (
            <div className="mt-3 space-y-2.5">
              {(data?.open_conflicts ?? 0) > 0 && (
                <div className="rounded-xl border border-[#FDE68A] bg-[#FFFBEB] p-3 text-[12px] text-[#92400E]">
                  <div className="flex items-center justify-between gap-2 font-bold">
                    <span>{t("{n} konflik data menunggu keputusan", "{n} data conflicts awaiting a decision", { n: formatNumber(data?.open_conflicts ?? 0) })}</span>
                    <Link href="/sync/history?tab=conflicts" className="shrink-0 whitespace-nowrap underline">
                      {t("Tinjau →", "Review →")}
                    </Link>
                  </div>
                  <p className="mt-1 text-[11.5px]">
                    {t("Pilih data yang dipakai: data PROViO, data marketplace, atau tinjau manual.", "Choose which data wins: PROViO data, marketplace data, or manual review.")}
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
                      {new Date(err.occurred_at).toLocaleTimeString(dateLocale, {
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
                      {t("Lihat detail & coba lagi →", "View details & retry →")}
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
