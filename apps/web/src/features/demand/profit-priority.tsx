import { formatIDR } from "@/lib/enterprise/mock-data";
import { cn } from "@/lib/utils/format";

// Contract: services/api/internal/demand/profit_priority.go.
export type ProfitPriority = "HIGH" | "MEDIUM" | "LOW" | "UNKNOWN" | "";

export const PROFIT_PRIORITIES: { key: Exclude<ProfitPriority, "">; label: string; hint: string; tone: string }[] = [
  { key: "HIGH", label: "Tinggi", hint: "Bersama-sama menyumbang 80% pertama dari potensi profit yang hilang", tone: "bg-rose-100 text-rose-700" },
  { key: "MEDIUM", label: "Sedang", hint: "15% berikutnya dari potensi profit yang hilang", tone: "bg-amber-100 text-amber-800" },
  { key: "LOW", label: "Rendah", hint: "5% sisanya, atau tidak ada profit yang hilang", tone: "bg-slate-200 text-slate-700" },
  { key: "UNKNOWN", label: "Belum ada HPP", hint: "Isi HPP dan harga jual supaya dampak profit bisa dihitung", tone: "bg-violet-100 text-violet-700" },
];

export const PROFIT_IMPACT_HELP =
  "Berdasarkan PROViO Finance: Dampak profit = profit bersih per unit × penjualan yang tidak terlayani selama horizon forecast jika tidak restock. Profit bersih dihitung setelah HPP, potongan marketplace, iklan produk (termasuk PPN 11%), dan Cost Management. Margin = profit bersih ÷ penjualan bersih; Return on HPP = profit bersih ÷ HPP.";

export function formatPctID(v: number | null | undefined): string {
  if (v == null || !Number.isFinite(v)) return "—";
  return `${v.toLocaleString("id-ID", { minimumFractionDigits: 1, maximumFractionDigits: 1 })}%`;
}

/** Priority badge with the profit at risk, net margin, and Return on HPP under it. */
export function ProfitImpact({ priority, impact, unitProfit, marginPct, returnOnHppPct, note, muted }: {
  priority: ProfitPriority;
  impact: number | null;
  unitProfit?: number | null;
  marginPct?: number | null;
  returnOnHppPct?: number | null;
  note?: string;
  muted?: string;
}) {
  const p = PROFIT_PRIORITIES.find((x) => x.key === priority);
  const hasRatios = marginPct != null || returnOnHppPct != null;
  if (!p && !hasRatios && unitProfit == null) return <span className={muted}>—</span>;
  const details = [unitProfit != null && `${formatIDR(unitProfit)}/unit`, note].filter(Boolean).join(" · ");
  return (
    <div className="leading-snug">
      <div className="flex flex-wrap items-center gap-1.5">
        {p && (
          <span title={p.hint} className={cn("inline-block rounded-md px-1.5 py-0.5 text-[10px] font-bold", p.tone)}>
            {p.label}
          </span>
        )}
        {impact !== null && <span className="font-bold tabular-nums">{formatIDR(impact)}</span>}
      </div>
      {details && <p className={cn("mt-0.5 text-[10px] tabular-nums", muted)}>{details}</p>}
      {hasRatios && (
        <p className={cn("mt-0.5 text-[10px] tabular-nums", muted)}>
          {marginPct != null && (
            <span title="Net Margin Finance (profit bersih ÷ penjualan bersih)">
              Margin{" "}
              <strong className={cn("font-semibold", marginPct >= 0 ? "text-emerald-700 dark:text-emerald-400" : "text-rose-600 dark:text-rose-400")}>
                {formatPctID(marginPct)}
              </strong>
            </span>
          )}
          {marginPct != null && returnOnHppPct != null && <span className="mx-1 opacity-60">·</span>}
          {returnOnHppPct != null && (
            <span title="Return on HPP Finance (profit bersih ÷ HPP)">
              Return on HPP{" "}
              <strong className={cn("font-semibold", returnOnHppPct >= 0 ? "text-[#007AFF] dark:text-blue-400" : "text-rose-600 dark:text-rose-400")}>
                {formatPctID(returnOnHppPct)}
              </strong>
            </span>
          )}
        </p>
      )}
    </div>
  );
}
