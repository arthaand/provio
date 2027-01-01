import type { Metadata } from "next";
import { HeatmapView } from "@/features/insight/heatmap/heatmap-view";

export const metadata: Metadata = { title: "Sales Map · PROViO Insight" };

export default async function HeatmapPage({ searchParams }: { searchParams: Promise<{ tab?: string | string[] }> }) {
  return <HeatmapView initialConversion={(await searchParams).tab === "conversion"} />;
}
