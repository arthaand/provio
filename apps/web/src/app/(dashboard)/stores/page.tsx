import type { Metadata } from "next";
import { StoresView } from "@/features/stores/stores-view";

export const metadata: Metadata = { title: "Toko Terhubung · PROViO" };

export default function Page() {
  return <StoresView />;
}
