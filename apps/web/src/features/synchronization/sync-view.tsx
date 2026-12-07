"use client";

import { Play, RefreshCw, RotateCcw, ShieldCheck } from "lucide-react";
import { useState } from "react";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { formatNumber } from "@/lib/utils/format";

type SyncJobRecord = {
  id: string;
  jobNo: string;
  sku: string;
  channel: string;
  storeName: string;
  trigger: "EVENT" | "MANUAL" | "BULK" | "RETRY";
  requestedQty: number;
  confirmedQty: number | null;
  status: "SYNCED" | "PENDING" | "PROCESSING" | "FAILED" | "CONFLICT";
  attempt: string;
  backoffNext: string;
  idempotencyKey: string;
  version: number;
  updatedAt: string;
  errorSummary?: string;
};

const INITIAL_SYNC_JOBS: SyncJobRecord[] = [];

export function SyncView() {
  const [jobs, setJobs] = useState<SyncJobRecord[]>(INITIAL_SYNC_JOBS);
  const [selected, setSelected] = useState<SyncJobRecord | null>(null);
  const [toast, setToast] = useState<string | null>(null);

  function retryJob(id: string) {
    setJobs((prev) =>
      prev.map((j) =>
        j.id === id
          ? {
              ...j,
              status: "PROCESSING",
              trigger: "RETRY",
              attempt: "1 / 5",
              backoffNext: "Menunggu konfirmasi marketplace...",
              updatedAt: "Baru saja",
            }
          : j,
      ),
    );
    setToast("Job sinkronisasi dikirim ulang dengan kunci idempotensi baru (menunggu konfirmasi marketplace).");
  }

  function triggerBulkSync() {
    const newJob: SyncJobRecord = {
      id: `sj-${Date.now()}`,
      jobNo: `SYNC-${Math.floor(994030 + Math.random() * 900)}`,
      sku: "ALL-ACTIVE-SKUS (Batch)",
      channel: "Shopee",
      storeName: "All Connected Stores",
      trigger: "BULK",
      requestedQty: 132540,
      confirmedQty: null,
      status: "PENDING",
      attempt: "0 / 5",
      backoffNext: "Dijadwalkan (Rate-Limiter)",
      idempotencyKey: `idem-bulk-${Date.now()}`,
      version: 1,
      updatedAt: "Baru saja",
    };
    setJobs((prev) => [newJob, ...prev]);
    setToast("Bulk Sync masuk ke antrean worker; status hanya berubah menjadi Synced setelah marketplace memberi konfirmasi.");
  }

  const columns: TableColumn<SyncJobRecord>[] = [
    {
      key: "jobNo",
      header: "Job & Idempotency",
      sortValue: (r) => r.jobNo,
      csvValue: (r) => r.jobNo,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.jobNo}</p>
          <p className="font-mono text-[11px] text-[#64748B]">v{r.version} · {r.idempotencyKey}</p>
        </div>
      ),
    },
    {
      key: "sku",
      header: "Internal SKU",
      sortValue: (r) => r.sku,
      csvValue: (r) => r.sku,
      render: (r) => <span className="font-mono text-[12.5px] font-semibold text-[#0F172A]">{r.sku}</span>,
    },
    {
      key: "channel",
      header: "Channel",
      sortValue: (r) => r.channel,
      csvValue: (r) => `${r.channel} (${r.storeName})`,
      render: (r) => (
        <span className="inline-flex items-center gap-2">
          <ChannelBadge channel={r.channel} className="h-5 w-5 rounded-[5px]" />
          <span>
            <strong className="block text-[12.5px] text-[#0F172A]">{r.channel}</strong>
            <span className="text-[11px] text-[#64748B]">{r.storeName}</span>
          </span>
        </span>
      ),
    },
    {
      key: "requestedQty",
      header: "Requested",
      align: "right",
      sortValue: (r) => r.requestedQty,
      csvValue: (r) => r.requestedQty,
      render: (r) => <span className="font-semibold">{formatNumber(r.requestedQty)}</span>,
    },
    {
      key: "confirmedQty",
      header: "Confirmed by Channel",
      align: "right",
      sortValue: (r) => r.confirmedQty ?? -1,
      csvValue: (r) => r.confirmedQty ?? "UNCONFIRMED",
      render: (r) =>
        r.confirmedQty !== null ? (
          <span className="font-bold text-[#059669]">{formatNumber(r.confirmedQty)}</span>
        ) : (
          <span className="text-[11.5px] italic text-[#94A3B8]">Belum dikonfirmasi</span>
        ),
    },
    {
      key: "attempt",
      header: "Retry / Backoff",
      csvValue: (r) => `${r.attempt} (${r.backoffNext})`,
      render: (r) => (
        <div>
          <p className="text-[12px] font-semibold text-[#334155]">{r.attempt}</p>
          <p className="text-[11px] text-[#64748B]">{r.backoffNext}</p>
        </div>
      ),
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
      header: "Action",
      align: "right",
      render: (r) =>
        r.status === "FAILED" || r.status === "CONFLICT" ? (
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              retryJob(r.id);
            }}
            className="inline-flex items-center gap-1 rounded-lg bg-[#E6F2FF] px-2.5 py-1 text-[11.5px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF]"
          >
            <RotateCcw className="h-3 w-3" />
            <span>Retry</span>
          </button>
        ) : (
          <span className="text-[11.5px] text-[#64748B]">{r.updatedAt}</span>
        ),
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="INVENTORY · RELIABLE SYNC ENGINE"
        title="Stock Synchronization Engine"
        description="Sinkronisasi berbasis Transactional Outbox, Idempotency Key, Exponential Backoff, dan Dead Letter Queue. Status Synced hanya diberikan setelah marketplace mengonfirmasi stok."
        actions={
          <button
            type="button"
            onClick={triggerBulkSync}
            className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
          >
            <Play className="h-3.5 w-3.5" />
            <span>Run Bulk Sync</span>
          </button>
        }
      />

      {toast && (
        <div className="flex items-center justify-between rounded-xl border border-[#CCE4FF] bg-[#E6F2FF] px-4 py-2.5 text-[13px] font-medium text-[#004A99]">
          <span>{toast}</span>
          <button type="button" onClick={() => setToast(null)} className="text-xs underline">
            Tutup
          </button>
        </div>
      )}

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-5">
        <EnterpriseKpiCard label="Synced (Confirmed)" value={formatNumber(jobs.filter((x) => x.status === "SYNCED").length)} tone="emerald" icon={<ShieldCheck className="h-4 w-4" />} />
        <EnterpriseKpiCard label="Processing" value={formatNumber(jobs.filter((x) => x.status === "PROCESSING").length)} icon={<RefreshCw className="h-4 w-4" />} />
        <EnterpriseKpiCard label="Pending Queue" value={formatNumber(jobs.filter((x) => x.status === "PENDING").length)} tone="amber" />
        <EnterpriseKpiCard label="Failed / DLQ" value={formatNumber(jobs.filter((x) => x.status === "FAILED").length)} tone="red" />
        <EnterpriseKpiCard label="Conflict Detected" value={formatNumber(jobs.filter((x) => x.status === "CONFLICT").length)} tone="amber" />
      </div>

      <EnterpriseDataTable
        data={jobs}
        columns={columns}
        getRowId={(r) => r.id}
        searchMatcher={(r, q) =>
          r.sku.toLowerCase().includes(q) ||
          r.jobNo.toLowerCase().includes(q) ||
          r.channel.toLowerCase().includes(q)
        }
        filters={[
          {
            key: "status",
            label: "Status",
            options: [
              { value: "SYNCED", label: "Synced" },
              { value: "PENDING", label: "Pending" },
              { value: "PROCESSING", label: "Processing" },
              { value: "FAILED", label: "Failed (DLQ)" },
              { value: "CONFLICT", label: "Conflict" },
            ],
          },
        ]}
        filterMatcher={(r, f) => !f.status || f.status === "ALL" || r.status === f.status}
        bulkActions={[
          {
            label: "Replay Selected Jobs",
            onExecute: (rows, clear) => {
              rows.forEach((r) => retryJob(r.id));
              clear();
            },
          },
        ]}
        exportFilename="sentrix-sync-jobs.csv"
        onRowClick={(r) => setSelected(r)}
      />

      <DetailDrawer
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected ? `${selected.jobNo} · ${selected.sku}` : ""}
        subtitle={selected ? `${selected.channel} (${selected.storeName})` : ""}
        badge={selected && <EnterpriseStatusBadge status={selected.status} />}
      >
        {selected && (
          <div className="space-y-4">
            <div className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-4 space-y-2 text-[13px]">
              <div className="flex justify-between">
                <span className="text-[#64748B]">Idempotency Key</span>
                <span className="font-mono font-semibold">{selected.idempotencyKey}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-[#64748B]">Payload Version</span>
                <span className="font-semibold">v{selected.version}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-[#64748B]">Requested vs Confirmed</span>
                <span className="font-bold">
                  {selected.requestedQty} → {selected.confirmedQty ?? "Waiting ACK"}
                </span>
              </div>
            </div>
            {selected.errorSummary && (
              <div className="rounded-xl border border-[#FECACA] bg-[#FEF2F2] p-3.5 text-[12.5px] text-[#991B1B]">
                <p className="font-bold">Detail Diagnostik Provider:</p>
                <p className="mt-1">{selected.errorSummary}</p>
              </div>
            )}
          </div>
        )}
      </DetailDrawer>
    </div>
  );
}
