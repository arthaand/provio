import type { Metadata } from "next";
import { PurchaseOrderFormView } from "@/features/purchase/po-form";

export const metadata: Metadata = { title: "Edit Purchase Order · PROViO" };

export default async function Page({ params }: { params: Promise<{ poId: string }> }) {
  const { poId } = await params;
  return <PurchaseOrderFormView poId={poId} />;
}
