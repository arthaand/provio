import { Suspense } from "react";
import { GrowthRecommendationsApprovalsView } from "@/features/growth/recommendations-approvals-view";

export default function GrowthApprovalsPage() {
  return (
    <Suspense fallback={null}>
      <GrowthRecommendationsApprovalsView initialTab="approvals" />
    </Suspense>
  );
}
