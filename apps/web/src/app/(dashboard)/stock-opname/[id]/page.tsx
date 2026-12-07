import type { Metadata } from "next";
import { OpnameSessionView } from "@/features/stock/opname/opname-session-view";

export const metadata: Metadata = { title: "Lembar Hitung · Stock Opname · PROViO" };

export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <OpnameSessionView id={id} />;
}
