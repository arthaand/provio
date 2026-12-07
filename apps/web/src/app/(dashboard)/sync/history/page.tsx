import type { Metadata } from "next";
import { SyncHistoryView } from "@/features/synchub/sync-history-view";

export const metadata: Metadata = { title: "Sync History & Conflict Resolution · PROViO" };

export default function Page() {
  return <SyncHistoryView />;
}
