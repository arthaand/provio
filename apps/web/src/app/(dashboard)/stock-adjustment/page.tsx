import type { Metadata } from "next";
import { StockAdjustmentView } from "@/features/stock/adjustment-view";

export const metadata: Metadata = { title: "Stock Adjustment" };

export default function Page() {
  return <StockAdjustmentView />;
}
