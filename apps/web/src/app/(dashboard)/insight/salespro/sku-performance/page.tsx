"use client";

import { useSearchParams } from "next/navigation";
import { Suspense } from "react";
import SkuPerformanceView, {
  type PerformanceTab,
} from "@/features/insight/components/SkuPerformanceView";

function SkuPerformancePageInner() {
  const searchParams = useSearchParams();
  const tabParam = searchParams.get("tab");
  const initialTab: PerformanceTab = tabParam === "variasi" ? "variasi" : "induk";
  return <SkuPerformanceView initialTab={initialTab} />;
}

export default function SkuPerformancePage() {
  return (
    <Suspense fallback={<SkuPerformanceView initialTab="induk" />}>
      <SkuPerformancePageInner />
    </Suspense>
  );
}
