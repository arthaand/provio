import { formatIDR } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

// Contract: services/api/internal/demand/profit_priority.go.
export type ProfitPriority = "HIGH" | "MEDIUM" | "LOW" | "UNKNOWN" | "";

export const PROFIT_PRIORITIES: {
  key: Exclude<ProfitPriority, "">;
  label: string;
  labelEn: string;
  hint: string;
  hintEn: string;
  tone: string;
}[] = [
  { key: "HIGH", label: "Tinggi", labelEn: "High", hint: "Bersama-sama menyumbang 80% pertama dari potensi profit yang hilang", hintEn: "Together make up the first 80% of the profit at risk", tone: "bg-rose-100 text-rose-700" },
  { key: "MEDIUM", label: "Sedang", labelEn: "Medium", hint: "15% berikutnya dari potensi profit yang hilang", hintEn: "The next 15% of the profit at risk", tone: "bg-amber-100 text-amber-800" },
  { key: "LOW", label: "Rendah", labelEn: "Low", hint: "5% sisanya, atau tidak ada profit yang hilang", hintEn: "The remaining 5%, or no profit at risk", tone: "bg-slate-200 text-slate-700" },
  { key: "UNKNOWN", label: "Belum ada HPP", labelEn: "No COGS yet", hint: "Isi HPP dan harga jual supaya dampak profit bisa dihitung", hintEn: "Fill in COGS and the selling price so the profit impact can be calculated", tone: "bg-violet-100 text-violet-700" },
];

/** The label and hint of a priority in the current language. */
export function priorityText(p: (typeof PROFIT_PRIORITIES)[number], locale: string) {
  return locale === "en" ? { label: p.labelEn, hint: p.hintEn } : { label: p.label, hint: p.hint };
}

export const PROFIT_IMPACT_HELP =
  "Berdasarkan PROViO Finance: Dampak profit = profit bersih per unit × penjualan yang tidak terlayani selama horizon forecast jika tidak restock. Profit bersih dihitung setelah HPP, potongan marketplace, iklan produk (termasuk PPN 11%), dan Cost Management. Margin = profit bersih ÷ penjualan bersih; Return on HPP = profit bersih ÷ HPP.";

export const PROFIT_IMPACT_HELP_EN =
  "Based on PROViO Finance: profit impact = net profit per unit × sales left unserved over the forecast horizon if you do not restock. Net profit is after COGS, marketplace fees, product ads (including 11% VAT) and Cost Management. Margin = net profit ÷ net sales; Return on COGS = net profit ÷ COGS.";

export const profitImpactHelp = (locale: string) => (locale === "en" ? PROFIT_IMPACT_HELP_EN : PROFIT_IMPACT_HELP);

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
  const { locale, t } = useLocale();
  const p = PROFIT_PRIORITIES.find((x) => x.key === priority);
  const pt = p ? priorityText(p, locale) : null;
  const hasRatios = marginPct != null || returnOnHppPct != null;
  if (!p && !hasRatios && unitProfit == null) return <span className={muted}>—</span>;
  const details = [unitProfit != null && `${formatIDR(unitProfit)}/unit`, note].filter(Boolean).join(" · ");
  return (
    <div className="leading-snug">
      <div className="flex flex-wrap items-center gap-1.5">
        {p && (
          <span title={pt?.hint} className={cn("inline-block rounded-md px-1.5 py-0.5 text-[10px] font-bold", p.tone)}>
            {pt?.label}
          </span>
        )}
        {impact !== null && <span className="font-bold tabular-nums">{formatIDR(impact)}</span>}
      </div>
      {details && <p className={cn("mt-0.5 text-[10px] tabular-nums", muted)}>{details}</p>}
      {hasRatios && (
        <p className={cn("mt-0.5 text-[10px] tabular-nums", muted)}>
          {marginPct != null && (
            <span title={t("Net Margin Finance (profit bersih ÷ penjualan bersih)", "Finance net margin (net profit ÷ net sales)")}>
              Margin{" "}
              <strong className={cn("font-semibold", marginPct >= 0 ? "text-emerald-700 dark:text-emerald-400" : "text-rose-600 dark:text-rose-400")}>
                {formatPctID(marginPct)}
              </strong>
            </span>
          )}
          {marginPct != null && returnOnHppPct != null && <span className="mx-1 opacity-60">·</span>}
          {returnOnHppPct != null && (
            <span title={t("Return on HPP Finance (profit bersih ÷ HPP)", "Finance return on COGS (net profit ÷ COGS)")}>
              {t("Return on HPP", "Return on COGS")}{" "}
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
