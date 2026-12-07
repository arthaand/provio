import type { Metadata } from "next";
import { ReconciliationView } from "@/features/reconciliation/reconciliation-view";

export const metadata: Metadata = { title: "Rekonsiliasi · PROViO" };

export default function Page() {
  return <ReconciliationView />;
}
