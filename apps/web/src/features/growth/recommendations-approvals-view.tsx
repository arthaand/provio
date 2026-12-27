"use client";

import { ClipboardCheck, Sparkles } from "lucide-react";
import { useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { GrowthApprovalsView } from "@/features/growth/approvals-view";
import { GrowthRecommendationsView } from "@/features/growth/recommendations-view";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

type TabKey = "recommendations" | "approvals";

export function GrowthRecommendationsApprovalsView({
  initialTab = "recommendations",
}: {
  initialTab?: TabKey;
}) {
  const { tr } = useLocale();
  const searchParams = useSearchParams();
  const paramTab = searchParams.get("tab");
  const hasHighlight = Boolean(searchParams.get("highlight"));
  const resolvedInitial: TabKey =
    paramTab === "approvals" || hasHighlight
      ? "approvals"
      : paramTab === "recommendations"
        ? "recommendations"
        : initialTab;

  const [tab, setTab] = useState<TabKey>(resolvedInitial);

  useEffect(() => {
    if (paramTab === "approvals" || hasHighlight) {
      setTab("approvals");
    } else if (paramTab === "recommendations") {
      setTab("recommendations");
    }
  }, [paramTab, hasHighlight]);

  return (
    <div className="space-y-4">
      <div className="inline-flex rounded-xl border border-[#E6ECF5] bg-white p-1 shadow-2xs">
        <button
          type="button"
          onClick={() => setTab("recommendations")}
          className={cn(
            "inline-flex items-center gap-1.5 rounded-lg px-3.5 py-2 text-[12.5px] font-semibold transition",
            tab === "recommendations"
              ? "bg-[#0F172A] text-white shadow-xs"
              : "text-[#475569] hover:bg-[#F8FAFC] hover:text-[#0F172A]",
          )}
        >
          <Sparkles className="h-3.5 w-3.5" />
          <span>{tr("growth.tabAiRecs")}</span>
        </button>
        <button
          type="button"
          onClick={() => setTab("approvals")}
          className={cn(
            "inline-flex items-center gap-1.5 rounded-lg px-3.5 py-2 text-[12.5px] font-semibold transition",
            tab === "approvals"
              ? "bg-[#0F172A] text-white shadow-xs"
              : "text-[#475569] hover:bg-[#F8FAFC] hover:text-[#0F172A]",
          )}
        >
          <ClipboardCheck className="h-3.5 w-3.5" />
          <span>{tr("growth.tabApprovals")}</span>
        </button>
      </div>

      {tab === "recommendations" ? (
        <GrowthRecommendationsView />
      ) : (
        <GrowthApprovalsView />
      )}
    </div>
  );
}
