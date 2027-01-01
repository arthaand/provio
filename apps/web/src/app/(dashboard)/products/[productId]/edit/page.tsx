import type { Metadata } from "next";
import { EditMasterSkuView } from "@/features/stock/edit-master-sku-view";

export const metadata: Metadata = {
  title: "Edit Master SKU · PROViO",
};

export default async function EditProductPage({ params }: { params: Promise<{ productId: string }> }) {
  const { productId } = await params;
  return <EditMasterSkuView productId={productId} />;
}
