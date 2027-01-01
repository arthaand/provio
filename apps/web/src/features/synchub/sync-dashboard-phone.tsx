"use client";

import { AlertTriangle, CheckCircle2, ChevronRight, History } from "lucide-react";
import Link from "next/link";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import type { ChannelConnectionSummary, SyncDashboardSummary } from "@/features/synchub/types";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

/**
 * Phone layout of the Sync Dashboard: everything fits one screen (no scrolling) — six small KPI tiles, one compact
 * row per channel and a single health row that links to the history. The desktop layout is unchanged.
 */
export function SyncDashboardPhone({
  data,
  channels,
}: {
  data: SyncDashboardSummary | undefined;
  channels: ChannelConnectionSummary[];
}) {
  const { tr, t, locale } = useLocale();
  const dateLocale = locale === "en" ? "en-GB" : "id-ID";
  const last = data?.last_synchronization ? new Date(data.last_synchronization) : null;
  const failed = data?.sync_failed_count ?? 0;
  const mismatch = data?.inventory_mismatches ?? 0;
  const notSynced = data?.products_not_synced ?? 0;
  const issues = (data?.actionable_errors?.length ?? 0) + (data?.open_conflicts ?? 0);

  const tiles: { label: string; value: string; tone?: "blue" | "green" | "amber" | "red" }[] = [
    { label: tr("sync.dashKpiMaster"), value: formatNumber(data?.total_master_products ?? 0), tone: "blue" },
    { label: tr("sync.dashKpiConnected"), value: formatNumber(data?.total_connected_products ?? 0), tone: "green" },
    { label: tr("sync.dashKpiNotSynced"), value: formatNumber(notSynced), tone: notSynced > 0 ? "amber" : undefined },
    { label: tr("sync.dashKpiFailed"), value: formatNumber(failed), tone: failed > 0 ? "red" : "green" },
    { label: tr("sync.dashKpiMismatch"), value: formatNumber(mismatch), tone: mismatch > 0 ? "amber" : "green" },
    {
      label: tr("sync.dashKpiLastSync"),
      value: last ? last.toLocaleTimeString(dateLocale, { hour: "2-digit", minute: "2-digit" }) : "—",
    },
  ];
  const toneClass = {
    blue: "text-[#007AFF]",
    green: "text-[#059669]",
    amber: "text-[#D97706]",
    red: "text-[#DC2626]",
  } as const;

  return (
    <div className="space-y-2.5 sm:hidden">
      {/* KPI tiles, 3 × 2 */}
      <div className="grid grid-cols-3 gap-2">
        {tiles.map((k) => (
          <div key={k.label} className="min-w-0 rounded-xl border border-[#E6ECF5] bg-white px-2.5 py-2 shadow-xs">
            <p className="truncate text-[10.5px] font-medium text-[#64748B]">{k.label}</p>
            <p className={cn("mt-0.5 truncate text-[16px] leading-tight font-bold tabular-nums", k.tone ? toneClass[k.tone] : "text-[#0F172A]")}>
              {k.value}
            </p>
          </div>
        ))}
      </div>

      {/* Channels: one row each */}
      <div className="divide-y divide-[#EEF2F7] overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white shadow-xs">
        {channels.map((ch) => {
          const warn = ch.connected && !!ch.api_health && ch.api_health.toUpperCase() !== "HEALTHY";
          return (
            <Link key={ch.channel_code} href="/integrations" className="flex items-center gap-2.5 px-3 py-2.5 active:bg-[#F8FAFC]">
              <ChannelBadge channel={ch.channel_name || ch.channel_code} className="h-8 w-8 shrink-0 rounded-lg" />
              <div className="min-w-0 flex-1">
                <p className="truncate text-[13px] font-bold text-[#0F172A]">{ch.channel_name}</p>
                <p className="truncate text-[11px] text-[#64748B]">
                  {ch.connected
                    ? t("{shop} · {n} SKU", "{shop} · {n} SKUs", {
                        shop: ch.store_name || ch.seller_store_code || t("Toko aktif", "Active shop"),
                        n: formatNumber(ch.mapped_skus),
                      })
                    : t("Belum ada akun terhubung", "No account connected yet")}
                </p>
              </div>
              <span
                className={cn(
                  "shrink-0 rounded-full px-2 py-0.5 text-[10.5px] font-semibold",
                  warn
                    ? "bg-[#FEF3C7] text-[#B45309]"
                    : ch.connected
                      ? "bg-[#DCFCE7] text-[#047857]"
                      : "bg-[#F1F5F9] text-[#64748B]",
                )}
              >
                {warn ? t("Perlu dicek", "Check") : ch.connected ? t("Terhubung", "Connected") : t("Hubungkan", "Connect")}
              </span>
              <ChevronRight className="h-4 w-4 shrink-0 text-[#CBD5E1]" />
            </Link>
          );
        })}
      </div>

      {/* Health + history in one row */}
      <Link
        href={issues > 0 ? "/sync/history?tab=conflicts" : "/sync/history"}
        className={cn(
          "flex items-center gap-2.5 rounded-2xl border px-3 py-2.5 shadow-xs",
          issues > 0 ? "border-[#FECACA] bg-[#FEF2F2]" : "border-[#BBF7D0] bg-[#F0FDF4]",
        )}
      >
        {issues > 0 ? (
          <AlertTriangle className="h-5 w-5 shrink-0 text-[#DC2626]" />
        ) : (
          <CheckCircle2 className="h-5 w-5 shrink-0 text-[#059669]" />
        )}
        <div className="min-w-0 flex-1">
          <p className={cn("truncate text-[13px] font-bold", issues > 0 ? "text-[#991B1B]" : "text-[#065F46]")}>
            {issues > 0
              ? t("{n} error/konflik perlu ditangani", "{n} errors/conflicts to handle", { n: formatNumber(issues) })
              : t("Semua sinkron lancar", "All syncs healthy")}
          </p>
          <p className="truncate text-[11px] text-[#64748B]">
            {last
              ? t("Sinkron terakhir {d}", "Last sync {d}", {
                  d: last.toLocaleString(dateLocale, { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" }),
                })
              : t("Belum ada sinkron", "No sync yet")}
          </p>
        </div>
        <span className="inline-flex shrink-0 items-center gap-1 text-[12px] font-semibold text-[#007AFF]">
          <History className="h-3.5 w-3.5" />
          {t("Riwayat", "History")}
        </span>
      </Link>
    </div>
  );
}
