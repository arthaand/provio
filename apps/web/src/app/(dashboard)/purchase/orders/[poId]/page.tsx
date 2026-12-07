import type { Metadata } from "next";
import { Suspense } from "react";
import { PurchaseOrderDetailView } from "@/features/purchase/po-detail";

export const metadata: Metadata = { title: "Detail Purchase Order · PROViO" };

export default async function Page({ params }: { params: Promise<{ poId: string }> }) {
  const { poId } = await params;
  return (
    <Suspense>
      <PurchaseOrderDetailView poId={poId} />
    </Suspense>
  );
}
