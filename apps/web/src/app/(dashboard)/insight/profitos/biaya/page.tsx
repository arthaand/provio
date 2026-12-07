import { redirect } from "next/navigation";

export default function LegacyCostManagementRedirect() {
  redirect("/finance/costs");
}
