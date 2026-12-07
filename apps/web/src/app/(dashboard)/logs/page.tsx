import type { Metadata } from "next";
import { LogsView } from "@/features/synchronization/logs-view";

export const metadata: Metadata = { title: "Log Sinkronisasi · PROViO" };

export default function Page() {
  return <LogsView />;
}
