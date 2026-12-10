import { redirect } from "next/navigation";

/** Former address of the Conversion Rate tab. */
export default function ConversionHeatmapPage() {
  redirect("/insight/heatmap?tab=conversion");
}
