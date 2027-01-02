import type { Metadata } from "next";
import { HppView } from "@/features/purchase/hpp/hpp-view";

export const metadata: Metadata = { title: "Cost of Goods (HPP)" };

export default function Page() {
  return <HppView />;
}
