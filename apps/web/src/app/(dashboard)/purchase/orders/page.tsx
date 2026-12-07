import type { Metadata } from "next";
import { Suspense } from "react";
import { PurchaseOrderListView } from "@/features/purchase/po-list";

export const metadata: Metadata = { title: "Purchase Orders · PROViO" };

export default function Page() {
  return (
    <Suspense>
      <PurchaseOrderListView />
    </Suspense>
  );
}
