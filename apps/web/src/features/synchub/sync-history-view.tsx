"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  CheckCircle2,
  Eye,
  History,
  RefreshCw,
  RotateCcw,
  Scale,
  Store,
  XCircle,
} from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { fieldLabel, ProductUpdatePlan, SelectedFieldChips } from "@/features/synchub/product-update-plan";
import {
  formatDurationMs,
  formatRouteLabel,
  type SyncConflictRow,
  type SyncJobDetail,
  type SyncJobSummary,
} from "@/features/synchub/types";
import { api, errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

function SyncHistoryContent() {
  const { tr, t, locale } = useLocale();
  const dateLocale = locale === "en" ? "en-GB" : "id-ID";
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();
  const canRead = useCan("sync:read");
  const canRun = useCan("sync:run");
  const { visibleStores, selectedStoreScope } = useSellerStores();
  const hasAnyStore = visibleStores.length > 0;

  const initialTab = searchParams.get("tab") === "conflicts" ? "conflicts" : "history";
  const initialJobId = searchParams.get("job");

  const [tab, setTab] = useState<"history" | "conflicts">(initialTab);
  const [statusFilter, setStatusFilter] = useState("");
  const [typeFilter, setTypeFilter] = useState("");
  const [selectedJobId, setSelectedJobId] = useState<string | null>(initialJobId);
  const [retrying, setRetrying] = useState(false);
  const [cancellingId, setCancellingId] = useState<string | null>(null);
  const [resolvingId, setResolvingId] = useState<string | null>(null);
  const [resolutionNotes, setResolutionNotes] = useState<Record<string, string>>({});
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  useEffect(() => {
    if (initialJobId) setSelectedJobId(initialJobId);
  }, [initialJobId]);

  const jobsQuery = useQuery({
    queryKey: ["sync-hub", "jobs", selectedStoreScope, statusFilter, typeFilter],
    queryFn: () => {
      const sp = new URLSearchParams();
      if (statusFilter) sp.set("status", statusFilter);
      if (typeFilter) sp.set("type", typeFilter);
      sp.set("limit", "100");
      return api<{ items: SyncJobSummary[] }>(`/sync-hub/jobs?${sp.toString()}`);
    },
    enabled: canRead && hasAnyStore,
    refetchInterval: hasAnyStore ? 5000 : false,
  });

  const jobDetailQuery = useQuery({
    queryKey: ["sync-hub", "job-detail", selectedJobId],
    queryFn: () => api<SyncJobDetail>(`/sync-hub/jobs/${selectedJobId}`),
    enabled: canRead && hasAnyStore && !!selectedJobId,
  });

  const conflictsQuery = useQuery({
    queryKey: ["sync-hub", "conflicts", selectedStoreScope],
    queryFn: () => api<{ items: SyncConflictRow[] }>("/sync-hub/conflicts"),
    enabled: canRead && hasAnyStore,
  });

  const jobs = hasAnyStore ? (jobsQuery.data?.items ?? []) : [];
  const conflicts = hasAnyStore ? (conflictsQuery.data?.items ?? []) : [];
  const detail = jobDetailQuery.data;

  const isCancellableStatus = (status: string) =>
    status === "PENDING" || status === "PROCESSING" || status === "PAUSED";

  async function handleCancelJob(jobId: string) {
    setCancellingId(jobId);
    try {
      await api(`/sync-hub/jobs/${jobId}/control`, {
        method: "POST",
        body: { action: "CANCEL" },
      });
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["sync-hub", "jobs"] }),
        queryClient.invalidateQueries({ queryKey: ["sync-hub", "job-detail", jobId] }),
      ]);
      setToast({
        tone: "ok",
        msg: `Job #${jobId.slice(0, 8)} berhasil dibatalkan.`,
      });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setCancellingId(null);
    }
  }

  async function handleRetryFailed(jobId: string) {
    setRetrying(true);
    try {
      const retried = await api<SyncJobSummary>(`/sync-hub/jobs/${jobId}/retry`, {
        method: "POST",
        body: {},
      });
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["sync-hub", "jobs"] }),
        queryClient.invalidateQueries({ queryKey: ["sync-hub", "job-detail", jobId] }),
      ]);
      setSelectedJobId(retried.id);
      setToast({
        tone: "ok",
        msg: `Item yang gagal dijadwalkan ulang secara idempoten pada Job #${retried.id.slice(0, 8)}.`,
      });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setRetrying(false);
    }
  }

  async function handleResolveConflict(
    conflict: SyncConflictRow,
    strategy: "KEEP_PROVIO" | "USE_SOURCE" | "MANUAL_REVIEW",
  ) {
    setResolvingId(conflict.id);
    try {
      await api(`/sync-hub/conflicts/${conflict.id}/resolve`, {
        method: "POST",
        body: {
          strategy,
          note: resolutionNotes[conflict.id] || `Diselesaikan dengan strategi ${strategy}`,
        },
      });
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["sync-hub", "conflicts"] }),
        queryClient.invalidateQueries({ queryKey: ["sync-hub", "dashboard"] }),
      ]);
      setToast({
        tone: "ok",
        msg: `Konflik SKU ${conflict.internal_sku} dicatat ke audit log dengan keputusan ${strategy}.`,
      });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setResolvingId(null);
    }
  }

  const columns: TableColumn<SyncJobSummary>[] = [
    {
      key: "id",
      header: "Sync ID",
      csvValue: (r) => r.id,
      render: (r) => (
        <span className="font-mono text-[12px] font-bold text-[#007AFF]">
          {r.id.slice(0, 8)}...{r.id.slice(-4)}
        </span>
      ),
    },
    {
      key: "created_at",
      header: "Date & Time",
      sortValue: (r) => r.created_at,
      csvValue: (r) => r.created_at,
      render: (r) => (
        <span className="text-[12px] text-[#334155]">{new Date(r.created_at).toLocaleString("id-ID")}</span>
      ),
    },
    {
      key: "source",
      header: "Source → Destination",
      csvValue: (r) => `${r.source_channel} -> ${r.destination_channel}`,
      render: (r) => (
        <div>
          <p className="text-[12.5px] font-bold text-[#0F172A]">{formatRouteLabel(r.route_pattern)}</p>
          <p className="font-mono text-[11px] text-[#64748B]">
            Source: {r.source_channel} · Dest: {r.destination_channel}
          </p>
        </div>
      ),
    },
    {
      key: "type",
      header: "Sync Type",
      csvValue: (r) =>
        r.job_type === "PRODUCT_SYNC" && r.selected_fields?.length
          ? `${r.job_type} [${r.selected_fields.map(fieldLabel).join(", ")}]`
          : r.job_type,
      render: (r) => (
        <div>
          <span className="rounded-md bg-[#F1F5F9] px-2 py-0.5 font-mono text-[11px] font-semibold text-[#334155]">
            {r.job_type} ({r.sync_scope})
          </span>
          {r.job_type === "PRODUCT_SYNC" && (
            <SelectedFieldChips fields={r.selected_fields ?? []} className="mt-1 max-w-64" />
          )}
        </div>
      ),
    },
    {
      key: "counts",
      header: "Processed / Success / Failed",
      align: "right",
      sortValue: (r) => r.processed_items,
      csvValue: (r) => `${r.processed_items}/${r.success_items}/${r.failed_items}`,
      render: (r) => (
        <div className="font-mono text-[12px]">
          <span className="font-bold text-[#0F172A]">{formatNumber(r.processed_items)}</span>
          <span className="text-[#64748B]">/{formatNumber(r.total_items)}</span>
          <span className="ml-2 text-[#059669]">✓{formatNumber(r.success_items)}</span>
          <span className={cn("ml-1.5", r.failed_items > 0 ? "font-bold text-[#DC2626]" : "text-[#94A3B8]")}>
            ✕{formatNumber(r.failed_items)}
          </span>
        </div>
      ),
    },
    {
      key: "status",
      header: "Status",
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} />,
    },
    {
      key: "actor",
      header: "Initiated By & Duration",
      csvValue: (r) => `${r.initiated_by_name} (${formatDurationMs(r.duration_ms)})`,
      render: (r) => (
        <div>
          <p className="text-[12px] font-semibold text-[#0F172A]">{r.initiated_by_name || "System"}</p>
          <p className="font-mono text-[11px] text-[#64748B]">{formatDurationMs(r.duration_ms)}</p>
        </div>
      ),
    },
    {
      key: "detail",
      header: "Aksi",
      align: "right",
      render: (r) => (
        <div className="inline-flex items-center justify-end gap-1.5">
          {canRun && isCancellableStatus(r.status) && (
            <button
              type="button"
              disabled={cancellingId === r.id}
              onClick={(e) => {
                e.stopPropagation();
                void handleCancelJob(r.id);
              }}
              className="inline-flex items-center gap-1 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-2.5 py-1 text-[11.5px] font-semibold text-[#DC2626] hover:bg-[#FEE2E2] disabled:opacity-60"
            >
              <XCircle className="h-3.5 w-3.5" />
              <span>{cancellingId === r.id ? "Membatalkan..." : "Cancel"}</span>
            </button>
          )}
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              setSelectedJobId(r.id);
            }}
            className="inline-flex items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-2.5 py-1 text-[11.5px] font-semibold text-[#007AFF] hover:bg-[#E6F2FF]"
          >
            <Eye className="h-3.5 w-3.5" />
            <span>Detail</span>
          </button>
        </div>
      ),
    },
  ];

  const running = jobs.filter((j) => isCancellableStatus(j.status)).length;
  const succeeded = jobs.filter((j) => j.status === "COMPLETED").length;
  const withErrors = jobs.filter((j) => j.status === "FAILED" || j.status === "COMPLETED_WITH_ERRORS").length;
  const openConflicts = conflicts.filter((c) => c.status === "OPEN").length;

  // Phone card for one sync job (tapping the card opens the detail drawer).
  const jobCard = (r: SyncJobSummary) => {
    const pct = r.total_items > 0 ? Math.min(100, Math.round((r.processed_items / r.total_items) * 100)) : 0;
    return (
      <div className="min-w-0">
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            <p className="truncate text-[13px] font-bold text-[#0F172A]">{formatRouteLabel(r.route_pattern)}</p>
            <p className="truncate text-[11px] text-[#64748B]">
              {r.job_type === "INVENTORY_SYNC" ? t("Sinkron stok", "Stock sync") : t("Sinkron produk", "Product sync")}
              {" · "}
              {new Date(r.created_at).toLocaleString(dateLocale, { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" })}
            </p>
          </div>
          <EnterpriseStatusBadge status={r.status} />
        </div>
        <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-[#EEF2F7]">
          <div
            className={cn("h-full rounded-full", r.failed_items > 0 ? "bg-[#F59E0B]" : "bg-[#10B981]")}
            style={{ width: `${pct}%` }}
          />
        </div>
        <div className="mt-1.5 flex items-center justify-between gap-2 text-[11.5px]">
          <span className="text-[#64748B]">
            {formatNumber(r.processed_items)}/{formatNumber(r.total_items)} ·{" "}
            <span className="font-semibold text-[#059669]">✓{formatNumber(r.success_items)}</span>{" "}
            <span className={cn("font-semibold", r.failed_items > 0 ? "text-[#DC2626]" : "text-[#94A3B8]")}>✕{formatNumber(r.failed_items)}</span>
          </span>
          <span className="truncate text-[#94A3B8]">
            {r.initiated_by_name || t("Sistem", "System")} · {formatDurationMs(r.duration_ms)}
          </span>
        </div>
        {canRun && isCancellableStatus(r.status) && (
          <button
            type="button"
            disabled={cancellingId === r.id}
            onClick={(e) => {
              e.stopPropagation();
              void handleCancelJob(r.id);
            }}
            className="mt-2 inline-flex h-7 items-center gap-1 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-2.5 text-[11.5px] font-semibold text-[#DC2626] disabled:opacity-60"
          >
            <XCircle className="h-3.5 w-3.5" />
            {cancellingId === r.id ? t("Membatalkan...", "Cancelling...") : t("Batalkan", "Cancel")}
          </button>
        )}
      </div>
    );
  };

  return (
    <div className="space-y-5 max-sm:space-y-3">
      <EnterprisePageHeader
        category={tr("sync.histCategory")}
        title={tr("sync.histTitle")}
        description={tr("sync.histDesc")}
        hideActionsOnPhone
        actions={
          <button
            type="button"
            onClick={() => {
              void jobsQuery.refetch();
              void conflictsQuery.refetch();
            }}
            className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
          >
            <RefreshCw className="h-3.5 w-3.5 text-[#007AFF]" />
            <span>{t("Muat ulang", "Refresh")}</span>
          </button>
        }
      />

      {toast && (
        <div
          className={cn(
            "flex items-start justify-between gap-3 rounded-xl border px-4 py-2.5 text-[13px] font-medium max-sm:px-3 max-sm:text-[12.5px]",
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

      {/* Phone: four small summary tiles */}
      {hasAnyStore && (
        <div className="grid grid-cols-4 gap-1.5 sm:hidden">
          {(
            [
              [t("Total", "Total"), jobs.length, "text-[#0F172A]"],
              [t("Berjalan", "Running"), running, running > 0 ? "text-[#007AFF]" : "text-[#0F172A]"],
              [t("Berhasil", "Done"), succeeded, "text-[#059669]"],
              [t("Error", "Errors"), withErrors, withErrors > 0 ? "text-[#DC2626]" : "text-[#0F172A]"],
            ] as const
          ).map(([label, n, tone]) => (
            <div key={label} className="min-w-0 rounded-xl border border-[#E6ECF5] bg-white px-2 py-2 text-center shadow-xs">
              <p className={cn("text-[16px] leading-tight font-bold tabular-nums", tone)}>{formatNumber(n)}</p>
              <p className="truncate text-[10px] font-medium text-[#64748B]">{label}</p>
            </div>
          ))}
        </div>
      )}

      {/* Mode Switcher: Sync History vs Conflict Resolution */}
      <div className="flex flex-wrap items-center justify-between gap-3 max-sm:gap-2">
        <div className="inline-flex rounded-xl border border-[#DCE3EE] bg-white p-1 max-sm:grid max-sm:w-full max-sm:grid-cols-2">
          <button
            type="button"
            onClick={() => setTab("history")}
            className={cn(
              "inline-flex items-center justify-center gap-1.5 rounded-lg px-3.5 py-1.5 text-[12.5px] font-bold transition max-sm:px-2",
              tab === "history" ? "bg-[#007AFF] text-white" : "text-[#475569]",
            )}
          >
            <History className="h-3.5 w-3.5" />
            <span>
              {t("Riwayat", "History")} ({formatNumber(jobs.length)})
            </span>
          </button>
          <button
            type="button"
            onClick={() => setTab("conflicts")}
            className={cn(
              "inline-flex items-center justify-center gap-1.5 rounded-lg px-3.5 py-1.5 text-[12.5px] font-bold transition max-sm:px-2",
              tab === "conflicts" ? "bg-[#007AFF] text-white" : "text-[#475569]",
            )}
          >
            <AlertTriangle className="h-3.5 w-3.5" />
            <span>
              {t("Konflik", "Conflicts")} ({formatNumber(openConflicts)})
            </span>
          </button>
        </div>

        {tab === "history" && (
          <div className="flex items-center gap-2 max-sm:grid max-sm:w-full max-sm:grid-cols-2">
            <select
              aria-label={t("Jenis sinkron", "Sync type")}
              value={typeFilter}
              onChange={(e) => setTypeFilter(e.target.value)}
              className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px] max-sm:w-full"
            >
              <option value="">{t("Semua jenis", "All types")}</option>
              <option value="PRODUCT_SYNC">{t("Sinkron produk", "Product sync")}</option>
              <option value="INVENTORY_SYNC">{t("Sinkron stok", "Stock sync")}</option>
            </select>
            <select
              aria-label="Status"
              value={statusFilter}
              onChange={(e) => setStatusFilter(e.target.value)}
              className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px] max-sm:w-full"
            >
              <option value="">{t("Semua status", "All statuses")}</option>
              <option value="PENDING">{t("Menunggu", "Pending")}</option>
              <option value="PROCESSING">{t("Diproses", "Processing")}</option>
              <option value="COMPLETED">{t("Selesai", "Completed")}</option>
              <option value="COMPLETED_WITH_ERRORS">{t("Selesai dengan error", "Completed with errors")}</option>
              <option value="FAILED">{t("Gagal", "Failed")}</option>
              <option value="CANCELLED">{t("Dibatalkan", "Cancelled")}</option>
            </select>
          </div>
        )}
      </div>

      {!hasAnyStore ? (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white px-6 py-12 text-center shadow-xs">
          <Store className="mx-auto h-10 w-10 text-[#94A3B8]" />
          <p className="mt-3 text-[15px] font-bold text-[#0F172A]">Belum Ada Store Terdaftar</p>
          <p className="mx-auto mt-1 max-w-md text-[13px] text-[#64748B]">
            Akun ini belum memiliki Store dan koneksi marketplace, sehingga belum ada riwayat sinkronisasi produk maupun stok.
          </p>
          <div className="mt-4 flex flex-wrap items-center justify-center gap-2.5">
            <Link
              href="/stores"
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
            >
              <span>+ Buat Store Pertama</span>
            </Link>
            <Link
              href="/integrations"
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-4 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
            >
              <span>Buka Integrations</span>
            </Link>
          </div>
        </div>
      ) : tab === "history" ? (
        <EnterpriseDataTable
          data={jobs}
          columns={columns}
          getRowId={(r) => r.id}
          onRowClick={(r) => setSelectedJobId(r.id)}
          searchPlaceholder={t("Cari ID, sumber, tujuan, atau pengguna...", "Search ID, source, destination or user...")}
          searchMatcher={(r, q) =>
            r.id.toLowerCase().includes(q) ||
            r.source_channel.toLowerCase().includes(q) ||
            r.destination_channel.toLowerCase().includes(q) ||
            r.initiated_by_name.toLowerCase().includes(q)
          }
          exportFilename="PROVIO-sync-history.csv"
          mobileCard={jobCard}
        />
      ) : (
        <div className="space-y-3">
          <div className="rounded-xl border border-[#CCE4FF] bg-[#E6F2FF] p-3.5 text-[12.5px] text-[#003D80] max-sm:p-3 max-sm:text-[11.5px]">
            <strong>Aturan Otoritas Data & Conflict Resolution:</strong> Pilih <code>Keep PROViO Data</code>,{" "}
            <code>Use Source Data</code>, atau <code>Manual Review</code>. Khusus perbedaan <strong>Inventory</strong>,
            PROViO melarang penimpaan stok master secara langsung dari stok channel dan mewajibkan modul{" "}
            <Link href="/reconciliation" className="font-bold underline">
              Stock Reconciliation
            </Link>
            .
          </div>

          {conflicts.length === 0 ? (
            <div className="rounded-2xl border border-[#E6ECF5] bg-white py-12 text-center">
              <CheckCircle2 className="mx-auto h-9 w-9 text-[#059669]" />
              <p className="mt-2 text-[14px] font-bold text-[#0F172A]">Tidak Ada Konflik Data</p>
              <p className="mt-1 text-[12.5px] text-[#64748B]">
                Seluruh perbedaan harga, nama, deskripsi, SKU, maupun varian telah terselesaikan.
              </p>
            </div>
          ) : (
            conflicts.map((c) => {
              const isInventory = c.conflict_type.toUpperCase().includes("INVENTORY");
              return (
                <div
                  key={c.id}
                  className="rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs max-sm:p-3"
                >
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="flex min-w-0 items-center gap-2.5">
                      <ChannelBadge channel={c.channel_code} className="h-8 w-8 shrink-0 rounded-lg" />
                      <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                          <span className="font-bold text-[#0F172A]">{c.product_name || c.internal_sku}</span>
                          <EnterpriseStatusBadge status={c.status} />
                          <span className="rounded bg-[#FEF3C7] px-2 py-0.5 font-mono text-[11px] font-bold text-[#92400E]">
                            {c.conflict_type} · {c.field_name}
                          </span>
                        </div>
                        <p className="mt-0.5 font-mono text-[11.5px] break-all text-[#64748B] max-sm:text-[10.5px]">
                          Master SKU: {c.internal_sku} · External SKU: {c.external_sku || "—"} ·{" "}
                          {new Date(c.created_at).toLocaleString("id-ID")}
                        </p>
                      </div>
                    </div>

                    {c.resolution_strategy && (
                      <span className="rounded-lg bg-[#ECFDF5] px-2.5 py-1 font-mono text-[11px] font-bold text-[#059669]">
                        Decision: {c.resolution_strategy}
                      </span>
                    )}
                  </div>

                  <div className="mt-3 grid gap-3 max-sm:gap-2 sm:grid-cols-2">
                    <div className="rounded-xl border border-[#CCE4FF] bg-[#E6F2FF]/50 p-3 text-[12px]">
                      <p className="font-bold text-[#007AFF]">Data Master PROViO</p>
                      <pre className="mt-1 overflow-x-auto font-mono text-[11.5px] text-[#0F172A]">
                        {JSON.stringify(c.PROVIO_value, null, 2)}
                      </pre>
                    </div>
                    <div className="rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] p-3 text-[12px]">
                      <p className="font-bold text-[#475569]">Data Channel ({c.channel_code})</p>
                      <pre className="mt-1 overflow-x-auto font-mono text-[11.5px] text-[#0F172A]">
                        {JSON.stringify(c.source_value, null, 2)}
                      </pre>
                    </div>
                  </div>

                  {c.status === "OPEN" && canRun && (
                    <div className="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-[#EEF2F7] pt-3 max-sm:flex-col max-sm:items-stretch">
                      <input
                        value={resolutionNotes[c.id] ?? ""}
                        onChange={(e) =>
                          setResolutionNotes((prev) => ({ ...prev, [c.id]: e.target.value }))
                        }
                        placeholder={t("Catatan keputusan (opsional)...", "Decision note (optional)...")}
                        className="h-9 min-w-64 flex-1 rounded-xl border border-[#CBD5E1] px-3 text-[12px] max-sm:min-w-0 max-sm:w-full"
                      />
                      <div className="flex flex-wrap items-center gap-2 max-sm:grid max-sm:grid-cols-1">
                        <button
                          type="button"
                          disabled={resolvingId === c.id}
                          onClick={() => void handleResolveConflict(c, "KEEP_PROVIO")}
                          className="rounded-xl bg-[#007AFF] px-3 py-1.5 text-[12px] font-semibold text-white hover:bg-[#0062CC]"
                        >
                          {t("Pakai data PROViO", "Keep PROViO data")}
                        </button>
                        {!isInventory ? (
                          <button
                            type="button"
                            disabled={resolvingId === c.id}
                            onClick={() => void handleResolveConflict(c, "USE_SOURCE")}
                            className="rounded-xl border border-[#DCE3EE] bg-white px-3 py-1.5 text-[12px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
                          >
                            {t("Pakai data marketplace", "Use marketplace data")}
                          </button>
                        ) : (
                          <Link
                            href="/reconciliation"
                            className="inline-flex items-center justify-center gap-1 rounded-xl border border-[#FDE68A] bg-[#FFFBEB] px-3 py-1.5 text-[12px] font-semibold text-[#92400E]"
                          >
                            <Scale className="h-3.5 w-3.5" />
                            <span>{t("Buka rekonsiliasi stok", "Open stock reconciliation")}</span>
                          </Link>
                        )}
                        <button
                          type="button"
                          disabled={resolvingId === c.id}
                          onClick={() => void handleResolveConflict(c, "MANUAL_REVIEW")}
                          className="rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] px-3 py-1.5 text-[12px] font-semibold text-[#475569]"
                        >
                          {t("Tinjau manual", "Manual review")}
                        </button>
                      </div>
                    </div>
                  )}
                </div>
              );
            })
          )}
        </div>
      )}

      {/* Sync Job Detail Drawer: Before / After Data, Succeeded / Failed Items, Error Message, Retry Failed */}
      <DetailDrawer
        open={!!selectedJobId}
        onClose={() => setSelectedJobId(null)}
        title={detail ? `Sync Job Detail · ${detail.job.id.slice(0, 12)}...` : "Memuat Detail Job..."}
        subtitle={
          detail
            ? `${formatRouteLabel(detail.job.route_pattern)} · ${detail.job.job_type} · Durasi ${formatDurationMs(detail.job.duration_ms)}`
            : ""
        }
        badge={detail && <EnterpriseStatusBadge status={detail.job.status} />}
        footer={
          detail &&
          canRun && (
            <div className="flex flex-col gap-2">
              {isCancellableStatus(detail.job.status) && (
                <button
                  type="button"
                  disabled={cancellingId === detail.job.id}
                  onClick={() => void handleCancelJob(detail.job.id)}
                  className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl border border-[#FECACA] bg-[#FEF2F2] font-semibold text-[#DC2626] hover:bg-[#FEE2E2] disabled:opacity-60"
                >
                  <XCircle className="h-4 w-4" />
                  <span>{cancellingId === detail.job.id ? "Membatalkan Job..." : "Cancel Job"}</span>
                </button>
              )}
              {detail.job.failed_items > 0 && (
                <button
                  type="button"
                  disabled={retrying}
                  onClick={() => void handleRetryFailed(detail.job.id)}
                  className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
                >
                  <RotateCcw className="h-4 w-4" />
                  <span>
                    {retrying
                      ? "Menjadwalkan Ulang..."
                      : `Retry Failed Items (${formatNumber(detail.job.failed_items)} Item)`}
                  </span>
                </button>
              )}
            </div>
          )
        }
      >
        {detail && (
          <div className="space-y-4">
            <div className="grid grid-cols-4 gap-2 rounded-xl bg-[#F8FAFC] p-3 text-center text-[12px]">
              <div>
                <span className="text-[#64748B]">Total</span>
                <p className="font-mono text-[15px] font-extrabold text-[#0F172A]">
                  {formatNumber(detail.job.total_items)}
                </p>
              </div>
              <div>
                <span className="text-[#64748B]">Processed</span>
                <p className="font-mono text-[15px] font-extrabold text-[#007AFF]">
                  {formatNumber(detail.job.processed_items)}
                </p>
              </div>
              <div>
                <span className="text-[#64748B]">Success</span>
                <p className="font-mono text-[15px] font-extrabold text-[#059669]">
                  {formatNumber(detail.job.success_items)}
                </p>
              </div>
              <div>
                <span className="text-[#64748B]">Failed</span>
                <p className="font-mono text-[15px] font-extrabold text-[#DC2626]">
                  {formatNumber(detail.job.failed_items)}
                </p>
              </div>
            </div>

            {detail.job.error_summary && (
              <div className="rounded-xl border border-[#FECACA] bg-[#FEF2F2] p-3 text-[12px] text-[#991B1B]">
                <strong>Error Summary:</strong> {detail.job.error_summary}
              </div>
            )}

            {detail.job.job_type === "PRODUCT_SYNC" ? (
              <ProductUpdatePlan detail={detail} />
            ) : (
              <div className="space-y-2.5">
                <p className="text-[12px] font-bold text-[#334155] uppercase">
                  Rincian Item Sinkronisasi ({detail.items.length} baris)
                </p>
                {detail.items.map((it) => (
                  <div key={it.id} className="rounded-xl border border-[#E6ECF5] p-3 text-[12px]">
                    <div className="flex items-center justify-between gap-2">
                      <div>
                        <span className="font-mono font-bold text-[#007AFF]">{it.internal_sku}</span>
                        {it.external_sku && (
                          <span className="ml-1.5 font-mono text-[11px] text-[#64748B]">
                            → {it.external_sku}
                          </span>
                        )}
                        {it.product_name && <p className="font-medium text-[#0F172A]">{it.product_name}</p>}
                      </div>
                      <EnterpriseStatusBadge status={it.status} />
                    </div>

                    {it.error_message && (
                      <p className="mt-1.5 rounded-lg bg-[#FEF2F2] px-2.5 py-1.5 text-[11.5px] text-[#B91C1C]">
                        [{it.error_code || "SYNC_ERR"}] {it.error_message} (Attempt #{it.attempt_count})
                      </p>
                    )}

                    <div className="mt-2 grid gap-2 sm:grid-cols-2">
                      <div className="rounded-lg bg-[#F8FAFC] p-2">
                        <p className="text-[10.5px] font-bold text-[#64748B] uppercase">Sebelum Sinkronisasi</p>
                        <pre className="mt-1 overflow-x-auto font-mono text-[10.5px] text-[#334155]">
                          {JSON.stringify(
                            Object.keys(it.before_data ?? {}).length
                              ? it.before_data
                              : { previous_qty: it.previous_qty ?? "—" },
                            null,
                            2,
                          )}
                        </pre>
                      </div>
                      <div className="rounded-lg bg-[#E6F2FF]/50 p-2">
                        <p className="text-[10.5px] font-bold text-[#007AFF] uppercase">Sesudah Sinkronisasi</p>
                        <pre className="mt-1 overflow-x-auto font-mono text-[10.5px] text-[#0F172A]">
                          {JSON.stringify(
                            Object.keys(it.after_data ?? {}).length
                              ? it.after_data
                              : { requested_qty: it.requested_qty, applied_qty: it.applied_qty ?? "—" },
                            null,
                            2,
                          )}
                        </pre>
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        )}
      </DetailDrawer>
    </div>
  );
}

export function SyncHistoryView() {
  return (
    <Suspense fallback={<div className="p-6 text-sm text-[#64748B]">Memuat Sync History...</div>}>
      <SyncHistoryContent />
    </Suspense>
  );
}
