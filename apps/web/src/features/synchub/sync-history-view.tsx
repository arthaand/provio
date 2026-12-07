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
import { cn, formatNumber } from "@/lib/utils/format";

function SyncHistoryContent() {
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
    strategy: "KEEP_SENTRIX" | "USE_SOURCE" | "MANUAL_REVIEW",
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

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="PRODUCT & INVENTORY SYNC · AUDIT TRAIL & CONFLICT GOVERNANCE"
        title="Sync History & Conflict Resolution"
        description="Pantau seluruh eksekusi sinkronisasi asinkron, inspeksi data sebelum & sesudah sinkronisasi, ulangi item yang gagal secara idempoten, dan putuskan resolusi konflik otoritas data."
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
            <span>Refresh</span>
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
          <button type="button" onClick={() => setToast(null)} className="ml-3 text-xs underline">
            Tutup
          </button>
        </div>
      )}

      {/* Mode Switcher: Sync History vs Conflict Resolution */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex rounded-xl border border-[#DCE3EE] bg-white p-1">
          <button
            type="button"
            onClick={() => setTab("history")}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-[12.5px] font-bold transition",
              tab === "history" ? "bg-[#007AFF] text-white" : "text-[#475569]",
            )}
          >
            <History className="h-3.5 w-3.5" />
            <span>Sync History ({formatNumber(jobs.length)})</span>
          </button>
          <button
            type="button"
            onClick={() => setTab("conflicts")}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-[12.5px] font-bold transition",
              tab === "conflicts" ? "bg-[#007AFF] text-white" : "text-[#475569]",
            )}
          >
            <AlertTriangle className="h-3.5 w-3.5" />
            <span>
              Conflict Resolution ({formatNumber(conflicts.filter((c) => c.status === "OPEN").length)} Open)
            </span>
          </button>
        </div>

        {tab === "history" && (
          <div className="flex items-center gap-2">
            <select
              value={typeFilter}
              onChange={(e) => setTypeFilter(e.target.value)}
              className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px]"
            >
              <option value="">Semua Sync Type</option>
              <option value="PRODUCT_SYNC">PRODUCT_SYNC</option>
              <option value="INVENTORY_SYNC">INVENTORY_SYNC</option>
            </select>
            <select
              value={statusFilter}
              onChange={(e) => setStatusFilter(e.target.value)}
              className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px]"
            >
              <option value="">Semua Status</option>
              <option value="PENDING">Pending</option>
              <option value="PROCESSING">Processing</option>
              <option value="COMPLETED">Completed</option>
              <option value="COMPLETED_WITH_ERRORS">Completed with Errors</option>
              <option value="FAILED">Failed</option>
              <option value="CANCELLED">Cancelled</option>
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
          searchPlaceholder="Cari Sync ID, Source, Destination, atau inisiator..."
          searchMatcher={(r, q) =>
            r.id.toLowerCase().includes(q) ||
            r.source_channel.toLowerCase().includes(q) ||
            r.destination_channel.toLowerCase().includes(q) ||
            r.initiated_by_name.toLowerCase().includes(q)
          }
          exportFilename="sentrix-sync-history.csv"
        />
      ) : (
        <div className="space-y-3">
          <div className="rounded-xl border border-[#CCE4FF] bg-[#E6F2FF] p-3.5 text-[12.5px] text-[#003D80]">
            <strong>Aturan Otoritas Data & Conflict Resolution:</strong> Pilih <code>Keep Sentrix Data</code>,{" "}
            <code>Use Source Data</code>, atau <code>Manual Review</code>. Khusus perbedaan <strong>Inventory</strong>,
            Sentrix melarang penimpaan stok master secara langsung dari stok channel dan mewajibkan modul{" "}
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
                  className="rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs"
                >
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="flex items-center gap-2.5">
                      <ChannelBadge channel={c.channel_code} className="h-8 w-8 rounded-lg" />
                      <div>
                        <div className="flex items-center gap-2">
                          <span className="font-bold text-[#0F172A]">{c.product_name || c.internal_sku}</span>
                          <EnterpriseStatusBadge status={c.status} />
                          <span className="rounded bg-[#FEF3C7] px-2 py-0.5 font-mono text-[11px] font-bold text-[#92400E]">
                            {c.conflict_type} · {c.field_name}
                          </span>
                        </div>
                        <p className="mt-0.5 font-mono text-[11.5px] text-[#64748B]">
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

                  <div className="mt-3 grid gap-3 sm:grid-cols-2">
                    <div className="rounded-xl border border-[#CCE4FF] bg-[#E6F2FF]/50 p-3 text-[12px]">
                      <p className="font-bold text-[#007AFF]">Data Master Sentrix</p>
                      <pre className="mt-1 overflow-x-auto font-mono text-[11.5px] text-[#0F172A]">
                        {JSON.stringify(c.sentrix_value, null, 2)}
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
                    <div className="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-[#EEF2F7] pt-3">
                      <input
                        value={resolutionNotes[c.id] ?? ""}
                        onChange={(e) =>
                          setResolutionNotes((prev) => ({ ...prev, [c.id]: e.target.value }))
                        }
                        placeholder="Catatan audit keputusan conflict resolution..."
                        className="h-9 min-w-64 flex-1 rounded-xl border border-[#CBD5E1] px-3 text-[12px]"
                      />
                      <div className="flex flex-wrap items-center gap-2">
                        <button
                          type="button"
                          disabled={resolvingId === c.id}
                          onClick={() => void handleResolveConflict(c, "KEEP_SENTRIX")}
                          className="rounded-xl bg-[#007AFF] px-3 py-1.5 text-[12px] font-semibold text-white hover:bg-[#0062CC]"
                        >
                          Keep Sentrix Data
                        </button>
                        {!isInventory ? (
                          <button
                            type="button"
                            disabled={resolvingId === c.id}
                            onClick={() => void handleResolveConflict(c, "USE_SOURCE")}
                            className="rounded-xl border border-[#DCE3EE] bg-white px-3 py-1.5 text-[12px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
                          >
                            Use Source Data
                          </button>
                        ) : (
                          <Link
                            href="/reconciliation"
                            className="inline-flex items-center gap-1 rounded-xl border border-[#FDE68A] bg-[#FFFBEB] px-3 py-1.5 text-[12px] font-semibold text-[#92400E]"
                          >
                            <Scale className="h-3.5 w-3.5" />
                            <span>Buka Rekonsiliasi Stok</span>
                          </Link>
                        )}
                        <button
                          type="button"
                          disabled={resolvingId === c.id}
                          onClick={() => void handleResolveConflict(c, "MANUAL_REVIEW")}
                          className="rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] px-3 py-1.5 text-[12px] font-semibold text-[#475569]"
                        >
                          Manual Review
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
