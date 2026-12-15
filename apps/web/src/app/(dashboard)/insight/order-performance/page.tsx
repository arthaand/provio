import type { Metadata } from "next";
import { OrderPerformanceView } from "@/features/insight/order-performance-view";

export const metadata: Metadata = {
  title: "Order Health Performance · PROViO Insight",
};

export default function OrderPerformancePage() {
  return <OrderPerformanceView />;
}
