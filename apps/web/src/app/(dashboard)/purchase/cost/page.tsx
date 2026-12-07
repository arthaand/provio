import type { Metadata } from "next";
import { HppView } from "@/features/purchase/hpp/hpp-view";

export const metadata: Metadata = { title: "Cost of Goods (HPP) · PROViO" };

export default function Page() {
  return <HppView />;
}
