import type { Metadata } from "next";
import { SyncSettingsView } from "@/features/synchub/sync-settings-view";

export const metadata: Metadata = { title: "Sync Settings" };

export default function Page() {
  return <SyncSettingsView />;
}
