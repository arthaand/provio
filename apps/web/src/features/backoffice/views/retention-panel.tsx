"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Calculator } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { EnterpriseDataTable, type TableColumn } from "@/components/enterprise/enterprise-ui";
import { formatDateTime, formatNumber } from "@/lib/utils/format";
import { bo } from "../api";
import { SectionCard, useToast } from "../ui";

type Run = {
  id: number;
  merchant_name: string;
  plan_code: string;
  cutoff: string;
  dry_run: boolean;
  counts: Record<string, number>;
  error: string;
  ran_at: string;
};

const LABELS: Record<string, string> = {
  orders: "Pesanan",
  insight_order_lines: "Baris Insight",
  stock_movements: "Mutasi stok",
  opening_balances: "Saldo awal dibuat",
  sync_jobs: "Job sinkron",
  sync_dead_letters: "Dead letter",
  outbox_events: "Event outbox",
  stock_reservations: "Reservasi stok",
  insight_batch_runs: "Batch Insight",
};

function CountList({ counts }: { counts: Record<string, number> }) {
  const items = Object.entries(counts).filter(([, n]) => n > 0);
  if (items.length === 0) return <span className="text-navy-300">Tidak ada</span>;
  return (
    <div className="flex max-w-[460px] flex-wrap gap-1 whitespace-normal">
      {items.map(([k, n]) => (
        <span key={k} className="rounded-md bg-surface px-1.5 py-0.5 text-[11px] text-navy-700 tabular-nums">
          {LABELS[k] ?? k}: {formatNumber(n)}
        </span>
      ))}
    </div>
  );
}

/** Backoffice view of the plan-based data retention job. */
export function RetentionPanel() {
  const qc = useQueryClient();
  const toast = useToast();
  const [running, setRunning] = useState(false);
  const q = useQuery({
    queryKey: ["backoffice", "retention-runs"],
    queryFn: () => bo<{ data: Run[]; delete_enabled: boolean }>("/retention-runs"),
  });

  async function preview() {
    setRunning(true);
    try {
      const r = await bo<{ data: Run[] }>("/retention/preview", { method: "POST" });
      const total = r.data.reduce((a, x) => a + Object.values(x.counts).reduce((s, n) => s + n, 0), 0);
      toast.success(`Hitung selesai: ${formatNumber(total)} baris akan dihapus dari ${r.data.length} merchant. Tidak ada yang dihapus.`);
      qc.invalidateQueries({ queryKey: ["backoffice", "retention-runs"] });
    } catch (err) {
      toast.error(err);
    } finally {
      setRunning(false);
    }
  }

  const columns: TableColumn<Run>[] = [
    { key: "ran", header: "Waktu", sortValue: (r) => r.ran_at, csvValue: (r) => r.ran_at, render: (r) => <span className="text-[12px]">{formatDateTime(r.ran_at)}</span> },
    {
      key: "merchant",
      header: "Merchant",
      sortValue: (r) => r.merchant_name,
      render: (r) => (
        <div>
          <p className="font-medium text-navy-900">{r.merchant_name}</p>
          <p className="text-[11px] text-navy-500">Paket {r.plan_code}</p>
        </div>
      ),
    },
    { key: "cutoff", header: "Data sebelum", sortValue: (r) => r.cutoff, csvValue: (r) => r.cutoff, render: (r) => <span className="text-[12px]">{formatDateTime(r.cutoff)}</span> },
    {
      key: "mode",
      header: "Mode",
      sortValue: (r) => (r.dry_run ? 0 : 1),
      csvValue: (r) => (r.dry_run ? "DRY_RUN" : "DELETED"),
      render: (r) =>
        r.dry_run ? (
          <span className="rounded-full bg-sky-50 px-2 py-0.5 text-[11px] font-medium text-sky-700 ring-1 ring-sky-200 ring-inset">Hitung saja</span>
        ) : (
          <span className="rounded-full bg-red-50 px-2 py-0.5 text-[11px] font-medium text-red-700 ring-1 ring-red-200 ring-inset">Dihapus</span>
        ),
    },
    {
      key: "counts",
      header: "Baris",
      csvValue: (r) => JSON.stringify(r.counts),
      render: (r) => (r.error ? <span className="text-[12px] text-red-600">Gagal: {r.error}</span> : <CountList counts={r.counts} />),
    },
  ];

  return (
    <SectionCard
      className="mt-6"
      title="Retensi data"
      description={
        q.data?.delete_enabled
          ? "Job harian MENGHAPUS riwayat yang melewati masa simpan paket. Merchant tanpa paket tidak disentuh."
          : "Job harian hanya MENGHITUNG (dry-run). Penghapusan aktif setelah env SENTRIX_RETENTION_DELETE=true. Merchant tanpa paket tidak disentuh."
      }
      actions={
        <Button size="sm" variant="outline" onClick={preview} loading={running}>
          <Calculator className="h-4 w-4" /> Hitung sekarang
        </Button>
      }
    >
      <EnterpriseDataTable
        data={q.data?.data ?? []}
        columns={columns}
        getRowId={(r) => String(r.id)}
        isLoading={q.isLoading}
        error={q.error}
        onRetry={() => q.refetch()}
        searchPlaceholder="Cari merchant…"
        searchMatcher={(r, s) => r.merchant_name.toLowerCase().includes(s.toLowerCase())}
        exportFilename="provio-retensi-data.csv"
        emptyTitle="Belum ada eksekusi"
        emptyDescription="Job berjalan otomatis setiap hari. Klik Hitung sekarang untuk melihat perkiraan."
      />
    </SectionCard>
  );
}
