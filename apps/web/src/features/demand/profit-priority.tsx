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
  "Dampak profit = profit per unit × penjualan yang tidak terlayani selama horizon forecast jika tidak restock. Profit per unit = harga jual rata-rata 90 hari − HPP − biaya marketplace, sebelum iklan dan operasional.";

/** Priority badge with the profit at risk under it. */
export function ProfitImpact({ priority, impact, unitProfit, note, muted }: {
  priority: ProfitPriority;
  impact: number | null;
  unitProfit?: number | null;
  note?: string;
  muted?: string;
}) {
  const p = PROFIT_PRIORITIES.find((x) => x.key === priority);
  if (!p) return <span className={muted}>—</span>;
  const details = [unitProfit != null && `${formatIDR(unitProfit)}/unit`, note].filter(Boolean).join(" · ");
  return (
    <div className="whitespace-nowrap">
      <span title={p.hint} className={cn("inline-block rounded-md px-2 py-0.5 text-[10.5px] font-bold", p.tone)}>
        {p.label}
      </span>
      {impact !== null && <p className="mt-0.5 font-bold tabular-nums">{formatIDR(impact)}</p>}
      {details && <p className={cn("text-[10.5px] tabular-nums", muted)}>{details}</p>}
    </div>
  );
}
