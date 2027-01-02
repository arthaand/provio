import type { Metadata } from "next";
import { ProductsView } from "@/features/stock/products-view";

export const metadata: Metadata = { title: "Produk" };

export default function Page() {
  return <ProductsView />;
}
