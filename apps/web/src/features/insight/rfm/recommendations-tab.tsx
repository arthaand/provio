"use client";

import { Megaphone, Users } from "lucide-react";
import { segmentAdvice, segmentDescription, segmentRule, type Translate } from "@/features/insight/rfm/segments";
import type { RFMDashboard, RFMSegment } from "@/features/insight/rfm/types";
import { CARD, moneyShort, num, SegmentBadge } from "@/features/insight/rfm/ui";
import { cn } from "@/lib/utils/format";

type Props = {
  data: RFMDashboard;
  canCampaign: boolean;
  onCustomers: (s: RFMSegment) => void;
  onCampaign: (s: RFMSegment) => void;
  t: Translate;
  locale: string;
};

export function RecommendationsTab({ data, canCampaign, onCustomers, onCampaign, t, locale }: Props) {
  const rank = { HIGH: 0, MEDIUM: 1, LOW: 2 } as const;
  const list = [...data.segments].sort(
    (a, b) => rank[segmentAdvice(a.segment, t).priority] - rank[segmentAdvice(b.segment, t).priority] || b.revenue - a.revenue,
  );
  return (
    <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
      {list.map((s) => {
        const a = segmentAdvice(s.segment, t);
        return (
          <article key={s.segment} className={cn(CARD, "flex flex-col p-4")}>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <SegmentBadge segment={s.segment} t={t} className="text-[12px]" />
              <span
                className={cn(
                  "rounded-full px-2 py-0.5 text-[11px] font-semibold",
                  a.priority === "HIGH"
                    ? "bg-[#007AFF]/10 text-[#0062CC]"
                    : a.priority === "MEDIUM"
                      ? "bg-slate-100 text-slate-600"
                      : "bg-slate-50 text-slate-500",
                )}
              >
                {a.priority === "HIGH"
                  ? t("Prioritas tinggi", "High priority")
                  : a.priority === "MEDIUM"
                    ? t("Prioritas sedang", "Medium priority")
                    : t("Prioritas rendah", "Low priority")}
              </span>
            </div>
            <p className="mt-2 text-[12.5px] text-[#6E6E73]">{segmentDescription(s.segment, t)}</p>
            <p className="mt-1 font-mono text-[11px] text-[#8E8E93]">{segmentRule(s.segment, t)}</p>
            <p className="mt-2 text-[12px] text-[#3A3A3C]">
              {t("{n} pelanggan · {v} omset ({p}%)", "{n} customers · {v} revenue ({p}%)", {
                n: num(s.customers, locale),
                v: moneyShort(s.revenue, locale),
                p: num(s.share_revenue, locale, 1),
              })}
            </p>
            <h4 className="mt-3 text-[13px] font-semibold text-[#1D1D1F]">{a.goal}</h4>
            <ul className="mt-1 list-disc space-y-0.5 pl-5 text-[12.5px] text-[#3A3A3C]">
              {a.actions.map((x) => (
                <li key={x}>{x}</li>
              ))}
            </ul>
            <p className="mt-2 text-[12px] text-[#6E6E73]">
              <span className="font-semibold text-[#1D1D1F]">{t("Penawaran:", "Offer:")}</span> {a.offer}
            </p>
            <div className="mt-auto flex flex-wrap gap-2 pt-3">
              <button
                type="button"
                disabled={s.customers === 0}
                onClick={() => onCustomers(s.segment)}
                className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-black/[0.1] bg-white px-3 text-[12.5px] font-medium text-[#1D1D1F] hover:bg-slate-50 disabled:opacity-50 dark:border-white/15"
              >
                <Users className="h-3.5 w-3.5" />
                {t("Lihat pelanggan", "View customers")}
              </button>
              {canCampaign && (
                <button
                  type="button"
                  disabled={s.customers === 0}
                  onClick={() => onCampaign(s.segment)}
                  className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[#007AFF] px-3 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
                >
                  <Megaphone className="h-3.5 w-3.5" />
                  {t("Buat campaign", "Create campaign")}
                </button>
              )}
            </div>
          </article>
        );
      })}
    </div>
  );
}
