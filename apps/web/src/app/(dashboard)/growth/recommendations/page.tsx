import { Suspense } from "react";
import { GrowthRecommendationsApprovalsView } from "@/features/growth/recommendations-approvals-view";

export default function GrowthRecommendationsPage() {
  return (
    <Suspense fallback={null}>
      <GrowthRecommendationsApprovalsView initialTab="recommendations" />
    </Suspense>
  );
}
