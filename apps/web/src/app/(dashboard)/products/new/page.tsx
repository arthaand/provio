import type { Metadata } from "next";
import { CreateMasterSkuView } from "@/features/stock/create-master-sku-view";

export const metadata: Metadata = {
  title: "Create Master SKU (Format Loopa) · PROViO",
};

export default function NewProductPage() {
  return <CreateMasterSkuView />;
}
