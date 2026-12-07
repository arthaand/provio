import type { Metadata } from "next";
import { SyncDashboardView } from "@/features/synchub/sync-dashboard-view";

export const metadata: Metadata = { title: "Sync Dashboard · PROViO" };

export default function Page() {
  return <SyncDashboardView />;
}
