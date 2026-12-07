import type { Metadata } from "next";
import { ReturnsView } from "@/features/returns/returns-view";

export const metadata: Metadata = { title: "Order Returns · PROViO" };

export default function Page() {
  return <ReturnsView />;
}
