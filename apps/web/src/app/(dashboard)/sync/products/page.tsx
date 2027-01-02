import type { Metadata } from "next";
import { ProductSyncView } from "@/features/synchub/product-sync-view";

export const metadata: Metadata = { title: "Product Synchronization" };

export default function Page() {
  return <ProductSyncView />;
}
