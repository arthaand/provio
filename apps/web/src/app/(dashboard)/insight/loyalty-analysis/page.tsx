import type { Metadata } from "next";
import { RFMView } from "@/features/insight/rfm/rfm-view";

export const metadata: Metadata = { title: "Loyalty Analysis · Insight" };

export default function LoyaltyAnalysisPage() {
  return <RFMView />;
}
