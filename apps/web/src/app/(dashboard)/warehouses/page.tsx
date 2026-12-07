import type { Metadata } from "next";
import { WarehousesView } from "@/features/stock/warehouses-view";

export const metadata: Metadata = { title: "Gudang · PROViO" };

export default function Page() {
  return <WarehousesView />;
}
