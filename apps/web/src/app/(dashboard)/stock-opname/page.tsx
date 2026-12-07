import type { Metadata } from "next";
import { StockOpnameView } from "@/features/stock/opname-view";

export const metadata: Metadata = { title: "Stock Opname · PROViO" };

export default function Page() {
  return <StockOpnameView />;
}
