import type { Metadata } from "next";
import { Suspense } from "react";
import { PurchaseOrderFormView } from "@/features/purchase/po-form";

export const metadata: Metadata = { title: "Buat Purchase Order · PROViO" };

export default function Page() {
  return (
    <Suspense>
      <PurchaseOrderFormView />
    </Suspense>
  );
}
