import type { Metadata } from "next";
import { ReconciliationView } from "@/features/reconciliation/reconciliation-view";

export const metadata: Metadata = { title: "Rekonsiliasi" };

export default function Page() {
  return <ReconciliationView />;
}
