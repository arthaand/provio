import type { Metadata } from "next";
import { InventorySyncView } from "@/features/synchub/inventory-sync-view";

export const metadata: Metadata = { title: "Inventory Synchronization · PROViO" };

export default function Page() {
  return <InventorySyncView />;
}
