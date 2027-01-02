import { cn } from "@/lib/utils/format";

// Phone building blocks shared by the backoffice dashboards.

/** A compact metric tile for a 2×2 grid on phones. */
export function MiniStat({ icon, label, value, note, tint }: { icon: React.ReactNode; label: string; value: string; note?: string; tint: string }) {
  return (
    <div className="rounded-2xl border border-black/[0.06] bg-white p-3.5 shadow-xs">
      <span className={cn("flex h-8 w-8 items-center justify-center rounded-xl", tint)}>{icon}</span>
      <p className="mt-2.5 text-[11.5px] font-medium text-navy-500">{label}</p>
      <p className="mt-0.5 truncate text-[22px] leading-tight font-bold tracking-[-0.02em] text-navy-900 tabular-nums">{value}</p>
      {note && <p className="mt-0.5 truncate text-[11px] text-navy-400">{note}</p>}
    </div>
  );
}
