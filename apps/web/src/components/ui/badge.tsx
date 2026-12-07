import { cn, statusLabel } from "@/lib/utils/format";

type Tone = "green" | "red" | "amber" | "orange" | "blue" | "gray";

const tones: Record<Tone, string> = {
  green: "bg-emerald-50 text-emerald-700 ring-emerald-200",
  red: "bg-red-50 text-red-700 ring-red-200",
  amber: "bg-amber-50 text-amber-800 ring-amber-200",
  orange: "bg-orange-50 text-orange-700 ring-orange-200",
  blue: "bg-brand-50 text-brand-700 ring-brand-200",
  gray: "bg-slate-50 text-navy-500 ring-slate-200",
};

const statusTone: Record<string, Tone> = {
  SUCCEEDED: "green", MATCHED: "green", SYNCED: "green", CONNECTED: "green", AUTHORIZED: "green",
  HEALTHY: "green", SUPPORTED: "green", EXECUTED: "green", ACTIVE: "green",
  FAILED: "red", MISMATCHED: "red", CONFLICT: "red", DISCONNECTED: "red", REVOKED: "red", UNHEALTHY: "red",
  PENDING: "amber", RUNNING: "amber", WAITING: "amber", REQUESTED: "amber", SCHEDULED: "amber",
  NEEDS_REVIEW: "orange", EXPIRED: "orange", DEGRADED: "orange", VERIFICATION_REQUIRED: "orange",
  COMPLIANCE_APPROVAL_REQUIRED: "orange", EXHAUSTED: "orange",
  COMPLETED: "blue", COMMITTED: "blue",
  RELEASED: "gray", INACTIVE: "gray", ARCHIVED: "gray",
};

export function Badge({ tone = "gray", className, children }: { tone?: Tone; className?: string; children: React.ReactNode }) {
  return (
    <span className={cn("inline-flex items-center rounded-full px-2 py-0.5 text-xs font-medium ring-1 ring-inset", tones[tone], className)}>
      {children}
    </span>
  );
}

export function StatusBadge({ status }: { status: string | null | undefined }) {
  if (!status) return <span className="text-navy-300">—</span>;
  return <Badge tone={statusTone[status] ?? "gray"}>{statusLabel(status)}</Badge>;
}
