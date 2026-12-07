import type { Metadata } from "next";
import { Suspense } from "react";
import { GoodsReceivingDetailView } from "@/features/purchase/grn-detail";

export const metadata: Metadata = { title: "Detail Goods Receiving · PROViO" };

export default async function Page({ params }: { params: Promise<{ grnId: string }> }) {
  const { grnId } = await params;
  return (
    <Suspense>
      <GoodsReceivingDetailView grnId={grnId} />
    </Suspense>
  );
}
