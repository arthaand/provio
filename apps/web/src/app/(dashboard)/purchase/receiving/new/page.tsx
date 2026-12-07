import type { Metadata } from "next";
import { Suspense } from "react";
import { GoodsReceivingFormView } from "@/features/purchase/grn-form";

export const metadata: Metadata = { title: "Terima Barang · PROViO" };

export default function Page() {
  return (
    <Suspense>
      <GoodsReceivingFormView />
    </Suspense>
  );
}
