import type { Metadata } from "next";
import { ProductTrendsView } from "@/features/insight/product-trends/product-trends-view";

export const metadata: Metadata = { title: "Product Trend Intelligence · Insight" };

export default function ProductTrendsPage() {
  return <ProductTrendsView />;
}
