import type { Metadata } from "next";
import { Suspense } from "react";
import { SupplierListView } from "@/features/purchase/supplier-list";

export const metadata: Metadata = { title: "Supplier · PROViO" };

export default function Page() {
  return (
    <Suspense>
      <SupplierListView />
    </Suspense>
  );
}
