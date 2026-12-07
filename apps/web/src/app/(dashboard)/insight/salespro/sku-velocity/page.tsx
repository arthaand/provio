"use client";

import { useSearchParams } from "next/navigation";
import { Suspense } from "react";
import SkuVelocityView, { type VelocityTab } from "@/features/insight/components/SkuVelocityView";

function SkuVelocityPageInner() {
  const searchParams = useSearchParams();
  const tabParam = searchParams.get("tab");
  const initialTab: VelocityTab = tabParam === "variasi" ? "variasi" : "induk";
  return <SkuVelocityView initialTab={initialTab} />;
}

export default function SkuVelocityPage() {
  return (
    <Suspense fallback={<SkuVelocityView initialTab="induk" />}>
      <SkuVelocityPageInner />
    </Suspense>
  );
}
