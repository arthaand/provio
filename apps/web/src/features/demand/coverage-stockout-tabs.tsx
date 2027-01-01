"use client";

import { AlertTriangle, Hourglass } from "lucide-react";
import { useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { StockCoverageView, StockoutPredictionView } from "@/features/demand/inventory-planning-views";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

export function CoverageStockoutTabs() {
  const { t, tr } = useLocale();
  const searchParams = useSearchParams();
  const [tab, setTab] = useState<"coverage" | "stockout">(
    searchParams.get("tab") === "stockout" ? "stockout" : "coverage",
  );

  useEffect(() => {
    if (searchParams.get("tab") === "stockout") {
      setTab("stockout");
    }
  }, [searchParams]);

  return (
    <div className="space-y-4">
      <div
        role="tablist"
        aria-label={t("Tab cakupan & habis stok", "Coverage & stockout tabs")}
        className="grid grid-cols-2 rounded-xl border border-[#DCE3EE] bg-white p-1 shadow-xs sm:inline-flex"
      >
        <button
          type="button"
          role="tab"
          aria-selected={tab === "coverage"}
          onClick={() => setTab("coverage")}
          className={cn(
            "inline-flex cursor-pointer items-center justify-center gap-2 rounded-lg px-4 py-2 text-[13px] font-semibold transition",
            tab === "coverage" ? "bg-[#007AFF] text-white shadow-2xs" : "text-[#475569] hover:text-[#0F172A]",
          )}
        >
          <Hourglass className="h-4 w-4" />
          <span>{tr("demand.tabCoverage")}</span>
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={tab === "stockout"}
          onClick={() => setTab("stockout")}
          className={cn(
            "inline-flex cursor-pointer items-center justify-center gap-2 rounded-lg px-4 py-2 text-[13px] font-semibold transition",
            tab === "stockout" ? "bg-[#007AFF] text-white shadow-2xs" : "text-[#475569] hover:text-[#0F172A]",
          )}
        >
          <AlertTriangle className="h-4 w-4" />
          <span>{tr("demand.tabStockout")}</span>
        </button>
      </div>

      {tab === "coverage" ? <StockCoverageView /> : <StockoutPredictionView />}
    </div>
  );
}
