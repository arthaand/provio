import type { Metadata } from "next";
import { ProfitManagementView } from "@/features/finance/profit-management-view";

export const metadata: Metadata = {
  title: "Profit Management · PROViO Finance",
};

export default function ProfitManagementPage() {
  return <ProfitManagementView />;
}
