import type { Metadata } from "next";
import { SyncHistoryView } from "@/features/synchub/sync-history-view";

export const metadata: Metadata = { title: "Sync History & Conflict Resolution" };

export default function Page() {
  return <SyncHistoryView />;
}
