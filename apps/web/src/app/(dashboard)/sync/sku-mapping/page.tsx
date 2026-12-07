import type { Metadata } from "next";
import { SkuMappingView } from "@/features/synchub/sku-mapping-view";

export const metadata: Metadata = { title: "SKU Mapping · PROViO" };

export default function Page() {
  return <SkuMappingView />;
}
