import type { Metadata } from "next";
import { SupplierFormView } from "@/features/purchase/supplier-form";

export const metadata: Metadata = { title: "Edit Supplier" };

export default async function Page({ params }: { params: Promise<{ supplierId: string }> }) {
  const { supplierId } = await params;
  return <SupplierFormView supplierId={supplierId} />;
}
