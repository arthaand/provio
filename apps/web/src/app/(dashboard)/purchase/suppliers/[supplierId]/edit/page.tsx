import type { Metadata } from "next";
import { SupplierFormView } from "@/features/purchase/supplier-form";

export const metadata: Metadata = { title: "Edit Supplier · PROViO" };

export default async function Page({ params }: { params: Promise<{ supplierId: string }> }) {
  const { supplierId } = await params;
  return <SupplierFormView supplierId={supplierId} />;
}
