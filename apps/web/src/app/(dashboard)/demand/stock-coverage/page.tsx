import { Suspense } from "react";
import { CoverageStockoutTabs } from "@/features/demand/coverage-stockout-tabs";

export default function StockCoveragePage() {
  return (
    <Suspense>
      <CoverageStockoutTabs />
    </Suspense>
  );
}
