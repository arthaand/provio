import type { Metadata } from "next";
import { Suspense } from "react";
import { AllocationView } from "@/features/allocation/allocation-view";

export const metadata: Metadata = { title: "Alokasi Stok · PROViO" };

export default function Page() {
  return (
    <Suspense>
      <AllocationView />
    </Suspense>
  );
}
