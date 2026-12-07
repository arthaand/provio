"use client";

import { useQuery } from "@tanstack/react-query";
import { RefreshCw, ShieldCheck } from "lucide-react";
import { useMemo, useState } from "react";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { api } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { formatNumber } from "@/lib/utils/format";

type ApiAuditLogRow = {
  id: string;
  created_at: string;
  actor_user_id?: string;
  actor_email?: string;
  actor_role?: string;
  actor_type: string;
  action: string;
  entity_type: string;
  entity_id?: string;
  correlation_id?: string;
  before_state: Record<string, unknown>;
  after_state: Record<string, unknown>;
};

type AuditLogRecord = {
  id: string;
  createdAtIso: string;
  timestamp: string;
  actor: string;
  actorType: string;
  role: string;
  module: string;
  action: string;
  entityRef: string;
  approvalRef: string;
  httpStatus?: number;
  beforeJson: Record<string, unknown>;
  afterJson: Record<string, unknown>;
};

function formatWib(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return `${d.toLocaleDateString("id-ID", {
    day: "2-digit",
    month: "short",
    year: "numeric",
    timeZone: "Asia/Jakarta",
  })} · ${d.toLocaleTimeString("id-ID", {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
    timeZone: "Asia/Jakarta",
  })} WIB`;
}

export function LogsView() {
  const canRead = useCan("logs:read");
  const [selected, setSelected] = useState<AuditLogRecord | null>(null);

  const logsQuery = useQuery({
    queryKey: ["audit-logs"],
    queryFn: () => api<{ items: ApiAuditLogRow[]; total: number }>("/audit-logs?limit=500"),
    enabled: canRead,
    refetchInterval: 30000,
  });

  const rows = useMemo<AuditLogRecord[]>(() => {
    return (logsQuery.data?.items ?? []).map((r) => {
      const actor =
        r.actor_email ||
        (r.actor_type === "SYSTEM"
          ? "Sentrix System"
          : r.actor_type === "PROVIDER"
            ? "Marketplace Provider"
            : "Authenticated User");
      const statusVal =
        typeof r.after_state?.status === "number" ? (r.after_state.status as number) : undefined;
      const pathVal =
        typeof r.after_state?.path === "string" ? (r.after_state.path as string) : undefined;
      return {
        id: r.id,
        createdAtIso: r.created_at,
        timestamp: formatWib(r.created_at),
        actor,
        actorType: r.actor_type,
        role: r.actor_role || r.actor_type,
        module: (r.entity_type || "general").toUpperCase(),
        action: r.action,
        entityRef: r.entity_id || pathVal || r.entity_type,
        approvalRef: r.correlation_id ? r.correlation_id.slice(0, 13) : "—",
        httpStatus: statusVal,
        beforeJson: r.before_state ?? {},
        afterJson: r.after_state ?? {},
      };
    });
  }, [logsQuery.data]);

  const totalCount = logsQuery.data?.total ?? rows.length;
  const userEvents = rows.filter((r) => r.actorType === "USER").length;
  const systemEvents = rows.filter((r) => r.actorType !== "USER").length;
  const deniedOrFailed = rows.filter((r) => (r.httpStatus ?? 200) >= 400).length;

  const moduleOptions = useMemo(() => {
    const uniq = Array.from(new Set(rows.map((r) => r.module))).sort();
    return uniq.map((m) => ({ value: m, label: m }));
  }, [rows]);

  const columns: TableColumn<AuditLogRecord>[] = [
    {
      key: "timestamp",
      header: "Timestamp (WIB)",
      sortValue: (r) => r.createdAtIso,
      csvValue: (r) => r.timestamp,
      render: (r) => <span className="font-mono text-[12px] text-[#475569]">{r.timestamp}</span>,
    },
    {
      key: "actor",
      header: "Actor & Role",
      sortValue: (r) => r.actor,
      csvValue: (r) => `${r.actor} (${r.role})`,
      render: (r) => (
        <div>
          <p className="font-bold text-[#0F172A]">{r.actor}</p>
          <p className="font-mono text-[11px] text-[#007AFF]">{r.role}</p>
        </div>
      ),
    },
    {
      key: "module",
      header: "Module",
      sortValue: (r) => r.module,
      csvValue: (r) => r.module,
      render: (r) => <EnterpriseStatusBadge status="ACTIVE" label={r.module} />,
    },
    {
      key: "action",
      header: "Action",
      sortValue: (r) => r.action,
      csvValue: (r) => r.action,
      render: (r) => (
        <div className="flex items-center gap-2">
          <span className="font-mono text-[12px] font-semibold text-[#0F172A]">{r.action}</span>
          {r.httpStatus !== undefined && r.httpStatus >= 400 && (
            <span className="rounded bg-[#FEF2F2] px-1.5 py-0.5 font-mono text-[10.5px] font-bold text-[#DC2626]">
              HTTP {r.httpStatus}
            </span>
          )}
        </div>
      ),
    },
    {
      key: "entityRef",
      header: "Target Entity / Path",
      csvValue: (r) => r.entityRef,
      render: (r) => <span className="font-mono text-[12px] text-[#334155]">{r.entityRef}</span>,
    },
    {
      key: "approvalRef",
      header: "Trace ID",
      csvValue: (r) => r.approvalRef,
      render: (r) => <span className="font-mono text-[11.5px] text-[#64748B]">{r.approvalRef}</span>,
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="REPORTS · COMPLIANCE & SECURITY TRAIL"
        title="Complete Inventory Audit Logs"
        description="Jejak audit real-time dari database untuk setiap perubahan stok, harga/HPP, persetujuan rekonsiliasi, pengaturan sinkronisasi, dan koneksi marketplace (tanpa menyimpan token/secret)."
        actions={
          <button
            type="button"
            onClick={() => void logsQuery.refetch()}
            className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
          >
            <RefreshCw className="h-3.5 w-3.5 text-[#007AFF]" />
            <span>Refresh</span>
          </button>
        }
      />

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label="Total Recorded Events"
          value={formatNumber(totalCount)}
          subtext={`Menampilkan ${formatNumber(rows.length)} terbaru`}
          tone="emerald"
          icon={<ShieldCheck className="h-4 w-4" />}
        />
        <EnterpriseKpiCard label="User Actions" value={formatNumber(userEvents)} subtext="Mutasi pengguna terautentikasi" />
        <EnterpriseKpiCard label="System & Provider" value={formatNumber(systemEvents)} subtext="Otomasi & sinkronisasi kanal" />
        <EnterpriseKpiCard
          label="Denied / Error Events"
          value={formatNumber(deniedOrFailed)}
          tone={deniedOrFailed > 0 ? "amber" : "emerald"}
          subtext="Percobaan ditolak / HTTP ≥ 400"
        />
      </div>

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(r) => r.id}
        searchPlaceholder="Cari email pengguna, action, modul, entity ID, atau trace ID..."
        searchMatcher={(r, q) =>
          r.actor.toLowerCase().includes(q) ||
          r.action.toLowerCase().includes(q) ||
          r.module.toLowerCase().includes(q) ||
          r.entityRef.toLowerCase().includes(q) ||
          r.approvalRef.toLowerCase().includes(q)
        }
        filters={[
          {
            key: "actorType",
            label: "Tipe Aktor",
            options: [
              { value: "USER", label: "User" },
              { value: "SYSTEM", label: "System" },
              { value: "PROVIDER", label: "Provider" },
            ],
          },
          ...(moduleOptions.length > 0
            ? [
                {
                  key: "module",
                  label: "Modul",
                  options: moduleOptions,
                },
              ]
            : []),
        ]}
        filterMatcher={(r, f) => {
          if (f.actorType && f.actorType !== "ALL" && r.actorType !== f.actorType) return false;
          if (f.module && f.module !== "ALL" && r.module !== f.module) return false;
          return true;
        }}
        exportFilename="sentrix-compliance-audit-logs.csv"
        onRowClick={(r) => setSelected(r)}
      />

      <DetailDrawer
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected?.action ?? ""}
        subtitle={selected ? `${selected.actor} (${selected.role}) · ${selected.timestamp}` : ""}
      >
        {selected && (
          <div className="space-y-4">
            <div className="rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] p-3 text-[12px] text-[#334155]">
              <p>
                <b>Audit ID:</b> <span className="font-mono">{selected.id}</span>
              </p>
              <p className="mt-1">
                <b>Modul:</b> {selected.module} · <b>Target:</b>{" "}
                <span className="font-mono">{selected.entityRef}</span>
              </p>
            </div>
            <div>
              <p className="mb-1.5 text-[12px] font-bold text-[#64748B] uppercase">Before Snapshot</p>
              <pre className="overflow-x-auto rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] p-3.5 font-mono text-[12px] text-[#334155]">
                {JSON.stringify(selected.beforeJson, null, 2)}
              </pre>
            </div>
            <div>
              <p className="mb-1.5 text-[12px] font-bold text-[#059669] uppercase">After / Payload Snapshot</p>
              <pre className="overflow-x-auto rounded-xl border border-[#BBF7D0] bg-[#F0FDF4] p-3.5 font-mono text-[12px] text-[#14532D]">
                {JSON.stringify(selected.afterJson, null, 2)}
              </pre>
            </div>
          </div>
        )}
      </DetailDrawer>
    </div>
  );
}
