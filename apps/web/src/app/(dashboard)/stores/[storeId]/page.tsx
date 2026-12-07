import type { Metadata } from "next";
import { StoreDetailView } from "@/features/stores/stores-view";

export const metadata: Metadata = { title: "Detail Toko · PROViO" };

export default async function Page({ params }: { params: Promise<{ storeId: string }> }) {
  const { storeId } = await params;
  return <StoreDetailView storeId={storeId} />;
}
