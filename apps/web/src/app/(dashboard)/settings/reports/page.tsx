import type { Metadata } from "next";
import { ReportsSettingsView } from "@/features/settings/reports-view";

export const metadata: Metadata = { title: "Business Performance Summary · PROViO" };

export default function ReportsSettingsPage() {
  return <ReportsSettingsView />;
}
