"use client";

import { useQuery } from "@tanstack/react-query";
import { RefreshCw, ShieldCheck } from "lucide-react";
import { useMemo, useState } from "react";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import {
  AUDIT_ACTION_TYPES,
  auditActionTypeOf,
  auditResultOf,
  describeAuditAction,
  describeAuditActionType,
  describeAuditModule,
  describeAuditRole,
  type AuditActionType,
  type AuditResult,
} from "@/features/synchronization/audit-humanize";
import { api } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { useLocale } from "@/lib/i18n";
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
  when: string;
  actor: string;
  actorType: string;
  role: string;
  moduleKey: string;
  module: string;
  rawAction: string;
  activity: string;
  actionType: AuditActionType;
  entityRef: string;
  traceId: string;
  httpStatus?: number;
  result: AuditResult;
  beforeJson: Record<string, unknown>;
  afterJson: Record<string, unknown>;
};

function formatWhen(iso: string, locale: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const loc = locale === "en" ? "en-GB" : "id-ID";
  return `${d.toLocaleDateString(loc, { day: "numeric", month: "short", year: "numeric", timeZone: "Asia/Jakarta" })}, ${d.toLocaleTimeString(loc, {
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
    timeZone: "Asia/Jakarta",
  })}`;
}

const RESULT_STYLE: Record<AuditResult, string> = {
  ok: "bg-[#ECFDF5] text-[#047857]",
  denied: "bg-[#FFFBEB] text-[#B45309]",
  failed: "bg-[#FEF2F2] text-[#DC2626]",
};

const ACTION_TYPE_STYLE: Record<AuditActionType, string> = {
  create: "bg-[#ECFDF5] text-[#047857] ring-[#A7F3D0]",
  update: "bg-[#EFF6FF] text-[#1D4ED8] ring-[#BFDBFE]",
  delete: "bg-[#FEF2F2] text-[#B91C1C] ring-[#FECACA]",
  process: "bg-[#F5F3FF] text-[#6D28D9] ring-[#DDD6FE]",
  view: "bg-[#F8FAFC] text-[#475569] ring-[#E2E8F0]",
  access: "bg-[#FFFBEB] text-[#B45309] ring-[#FDE68A]",
  other: "bg-[#F1F5F9] text-[#64748B] ring-[#E2E8F0]",
};

function ActionTypeBadge({ type, label, small }: { type: AuditActionType; label: string; small?: boolean }) {
  return (
    <span
      className={`inline-flex shrink-0 items-center rounded-md px-1.5 py-0.5 font-bold tracking-wide uppercase ring-1 ring-inset ${small ? "text-[9.5px]" : "text-[10.5px]"} ${ACTION_TYPE_STYLE[type]}`}
    >
      {label}
    </span>
  );
}

export function LogsView() {
  const { tr, t, locale } = useLocale();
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
          ? t("Sistem PROViO", "PROViO system")
          : r.actor_type === "PROVIDER"
            ? t("Marketplace", "Marketplace")
            : t("Pengguna", "User"));
      const statusVal = typeof r.after_state?.status === "number" ? (r.after_state.status as number) : undefined;
      const pathVal = typeof r.after_state?.path === "string" ? (r.after_state.path as string) : undefined;
      return {
        id: r.id,
        createdAtIso: r.created_at,
        when: formatWhen(r.created_at, locale),
        actor,
        actorType: r.actor_type,
        role: describeAuditRole(r.actor_role || "", r.actor_type, t),
        moduleKey: (r.entity_type || "general").toLowerCase(),
        module: describeAuditModule(r.entity_type, t),
        rawAction: r.action,
        activity: describeAuditAction(r.action, t),
        actionType: auditActionTypeOf(r.action),
        entityRef: r.entity_id || pathVal || r.entity_type,
        traceId: r.correlation_id || "",
        httpStatus: statusVal,
        result: auditResultOf(statusVal),
        beforeJson: r.before_state ?? {},
        afterJson: r.after_state ?? {},
      };
    });
  }, [logsQuery.data, t, locale]);

  const resultLabel = (res: AuditResult) =>
    res === "ok" ? t("Berhasil", "Succeeded") : res === "denied" ? t("Ditolak", "Denied") : t("Gagal", "Failed");

  const totalCount = logsQuery.data?.total ?? rows.length;
  const userEvents = rows.filter((r) => r.actorType === "USER").length;
  const systemEvents = rows.filter((r) => r.actorType !== "USER").length;
  const deniedOrFailed = rows.filter((r) => r.result !== "ok").length;

  const moduleOptions = useMemo(() => {
    const seen = new Map<string, string>();
    for (const r of rows) if (!seen.has(r.moduleKey)) seen.set(r.moduleKey, r.module);
    return Array.from(seen.entries())
      .sort((a, b) => a[1].localeCompare(b[1]))
      .map(([value, label]) => ({ value, label }));
  }, [rows]);

  const actionTypeOptions = AUDIT_ACTION_TYPES.filter((ty) => rows.some((r) => r.actionType === ty)).map((ty) => ({
    value: ty,
    label: describeAuditActionType(ty, t),
  }));

  const columns: TableColumn<AuditLogRecord>[] = [
    {
      key: "when",
      header: t("Waktu", "When"),
      sortValue: (r) => r.createdAtIso,
      csvValue: (r) => r.when,
      render: (r) => <span className="text-[12.5px] whitespace-nowrap text-[#475569]">{r.when}</span>,
    },
    {
      key: "actor",
      header: t("Siapa", "Who"),
      sortValue: (r) => r.actor,
      csvValue: (r) => `${r.actor} (${r.role})`,
      render: (r) => (
        <div>
          <p className="font-semibold text-[#0F172A]">{r.actor}</p>
          <p className="text-[11px] text-[#64748B]">{r.role}</p>
        </div>
      ),
    },
    {
      key: "actionType",
      header: t("Tipe", "Type"),
      sortValue: (r) => AUDIT_ACTION_TYPES.indexOf(r.actionType),
      csvValue: (r) => describeAuditActionType(r.actionType, t),
      render: (r) => <ActionTypeBadge type={r.actionType} label={describeAuditActionType(r.actionType, t)} />,
    },
    {
      key: "activity",
      header: t("Aktivitas", "Activity"),
      sortValue: (r) => r.activity,
      csvValue: (r) => r.activity,
      render: (r) => <span className="text-[13px] font-medium text-[#0F172A]">{r.activity}</span>,
    },
    {
      key: "module",
      header: t("Bagian", "Area"),
      sortValue: (r) => r.module,
      csvValue: (r) => r.module,
      render: (r) => (
        <span className="rounded-full bg-[#EFF6FF] px-2 py-0.5 text-[11.5px] font-semibold text-[#1D4ED8]">{r.module}</span>
      ),
    },
    {
      key: "result",
      header: t("Hasil", "Result"),
      sortValue: (r) => r.result,
      csvValue: (r) => resultLabel(r.result),
      render: (r) => (
        <span className={`rounded-full px-2 py-0.5 text-[11.5px] font-semibold ${RESULT_STYLE[r.result]}`}>{resultLabel(r.result)}</span>
      ),
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={tr("sync.logsCategory")}
        title={tr("sync.logsTitle")}
        description={tr("sync.logsDesc")}
        actions={
          <button
            type="button"
            onClick={() => void logsQuery.refetch()}
            className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
          >
            <RefreshCw className={`h-3.5 w-3.5 text-[#007AFF] ${logsQuery.isFetching ? "animate-spin" : ""}`} />
            <span>{t("Muat ulang", "Refresh")}</span>
          </button>
        }
      />

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={tr("sync.logsKpiTotal")}
          value={formatNumber(totalCount)}
          subtext={t("{n} terbaru ditampilkan", "Showing the latest {n}", { n: formatNumber(rows.length) })}
          tone="emerald"
          icon={<ShieldCheck className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={tr("sync.logsKpiUser")}
          value={formatNumber(userEvents)}
          subtext={t("Dilakukan oleh anggota tim", "Done by your team")}
        />
        <EnterpriseKpiCard
          label={tr("sync.logsKpiSystem")}
          value={formatNumber(systemEvents)}
          subtext={t("Sinkronisasi & proses otomatis", "Syncs & automatic tasks")}
        />
        <EnterpriseKpiCard
          label={tr("sync.logsKpiErrors")}
          value={formatNumber(deniedOrFailed)}
          tone={deniedOrFailed > 0 ? "amber" : "emerald"}
          subtext={t("Tidak diizinkan atau gagal diproses", "Not allowed or could not be processed")}
        />
      </div>

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(r) => r.id}
        searchPlaceholder={t("Cari pengguna, aktivitas, atau bagian...", "Search by person, activity or area...")}
        searchMatcher={(r, q) =>
          r.actor.toLowerCase().includes(q) ||
          r.activity.toLowerCase().includes(q) ||
          r.module.toLowerCase().includes(q) ||
          r.rawAction.toLowerCase().includes(q) ||
          r.entityRef.toLowerCase().includes(q)
        }
        filters={[
          {
            key: "actionType",
            label: t("Tipe", "Type"),
            options: actionTypeOptions,
          },
          {
            key: "actorType",
            label: t("Dilakukan oleh", "Done by"),
            options: [
              { value: "USER", label: t("Pengguna", "People") },
              { value: "SYSTEM", label: t("Sistem", "System") },
              { value: "PROVIDER", label: t("Marketplace", "Marketplace") },
            ],
          },
          ...(moduleOptions.length > 0 ? [{ key: "module", label: t("Bagian", "Area"), options: moduleOptions }] : []),
          {
            key: "result",
            label: t("Hasil", "Result"),
            options: [
              { value: "ok", label: t("Berhasil", "Succeeded") },
              { value: "denied", label: t("Ditolak", "Denied") },
              { value: "failed", label: t("Gagal", "Failed") },
            ],
          },
        ]}
        filterMatcher={(r, f) => {
          if (f.actionType && f.actionType !== "ALL" && r.actionType !== f.actionType) return false;
          if (f.actorType && f.actorType !== "ALL" && r.actorType !== f.actorType) return false;
          if (f.module && f.module !== "ALL" && r.moduleKey !== f.module) return false;
          if (f.result && f.result !== "ALL" && r.result !== f.result) return false;
          return true;
        }}
        exportFilename="PROVIO-riwayat-aktivitas.csv"
        onRowClick={(r) => setSelected(r)}
        mobileCard={(r) => (
          <div className="space-y-1">
            <div className="flex items-start justify-between gap-2">
              <div className="flex min-w-0 items-start gap-1.5">
                <ActionTypeBadge small type={r.actionType} label={describeAuditActionType(r.actionType, t)} />
                <p className="text-[13px] font-semibold text-[#0F172A]">{r.activity}</p>
              </div>
              <span className={`shrink-0 rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${RESULT_STYLE[r.result]}`}>
                {resultLabel(r.result)}
              </span>
            </div>
            <p className="text-[11.5px] text-[#64748B]">
              {r.actor} · {r.module}
            </p>
            <p className="text-[11px] text-[#94A3B8]">{r.when}</p>
          </div>
        )}
      />

      <DetailDrawer
        centered
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected?.activity ?? ""}
        subtitle={selected ? selected.when : ""}
      >
        {selected && (
          <div className="space-y-4">
            <dl className="grid grid-cols-2 gap-3 rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] p-3.5 text-[12.5px]">
              <div>
                <dt className="text-[11px] text-[#64748B]">{t("Dilakukan oleh", "Done by")}</dt>
                <dd className="font-semibold text-[#0F172A]">{selected.actor}</dd>
                <dd className="text-[11px] text-[#64748B]">{selected.role}</dd>
              </div>
              <div>
                <dt className="text-[11px] text-[#64748B]">{t("Tipe aksi", "Action type")}</dt>
                <dd>
                  <ActionTypeBadge type={selected.actionType} label={describeAuditActionType(selected.actionType, t)} />
                </dd>
              </div>
              <div>
                <dt className="text-[11px] text-[#64748B]">{t("Bagian", "Area")}</dt>
                <dd className="font-semibold text-[#0F172A]">{selected.module}</dd>
              </div>
              <div>
                <dt className="text-[11px] text-[#64748B]">{t("Hasil", "Result")}</dt>
                <dd>
                  <span className={`rounded-full px-2 py-0.5 text-[11.5px] font-semibold ${RESULT_STYLE[selected.result]}`}>
                    {resultLabel(selected.result)}
                  </span>
                </dd>
              </div>
              <div>
                <dt className="text-[11px] text-[#64748B]">{t("Waktu", "When")}</dt>
                <dd className="font-semibold text-[#0F172A]">{selected.when}</dd>
              </div>
            </dl>

            <details className="group rounded-xl border border-[#E2E8F0] bg-white">
              <summary className="cursor-pointer list-none px-3.5 py-2.5 text-[12px] font-semibold text-[#475569] select-none">
                {t("Detail teknis (untuk tim dukungan)", "Technical details (for support)")}
              </summary>
              <div className="space-y-3 border-t border-[#F1F5F9] px-3.5 py-3 text-[11.5px] text-[#334155]">
                <p>
                  <b>{t("Kode aksi", "Action code")}:</b> <span className="font-mono">{selected.rawAction}</span>
                </p>
                <p>
                  <b>{t("Target", "Target")}:</b> <span className="font-mono break-all">{selected.entityRef}</span>
                </p>
                <p>
                  <b>Audit ID:</b> <span className="font-mono">{selected.id}</span>
                  {selected.traceId && (
                    <>
                      {" "}
                      · <b>Trace ID:</b> <span className="font-mono">{selected.traceId}</span>
                    </>
                  )}
                  {selected.httpStatus !== undefined && <> · <b>HTTP:</b> {selected.httpStatus}</>}
                </p>
                <div>
                  <p className="mb-1 font-semibold text-[#64748B]">{t("Sebelum", "Before")}</p>
                  <pre className="max-h-48 overflow-auto rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] p-2.5 font-mono text-[11px]">
                    {JSON.stringify(selected.beforeJson, null, 2)}
                  </pre>
                </div>
                <div>
                  <p className="mb-1 font-semibold text-[#64748B]">{t("Sesudah", "After")}</p>
                  <pre className="max-h-48 overflow-auto rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] p-2.5 font-mono text-[11px]">
                    {JSON.stringify(selected.afterJson, null, 2)}
                  </pre>
                </div>
              </div>
            </details>
          </div>
        )}
      </DetailDrawer>
    </div>
  );
}
