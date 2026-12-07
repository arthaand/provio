import type { Metadata } from "next";
import { LedgerView } from "@/features/stock/ledger-view";

export const metadata: Metadata = { title: "Ledger Inventori · PROViO" };

export default function Page() {
  return <LedgerView />;
}
