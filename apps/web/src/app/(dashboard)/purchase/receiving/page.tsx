import type { Metadata } from "next";
import { GoodsReceivingListView } from "@/features/purchase/grn-list";

export const metadata: Metadata = { title: "Goods Receiving · PROViO" };

export default function Page() {
  return <GoodsReceivingListView />;
}
