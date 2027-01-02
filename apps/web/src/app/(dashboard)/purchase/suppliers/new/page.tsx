import type { Metadata } from "next";
import { SupplierFormView } from "@/features/purchase/supplier-form";

export const metadata: Metadata = { title: "Tambah Supplier" };

export default function Page() {
  return <SupplierFormView />;
}
