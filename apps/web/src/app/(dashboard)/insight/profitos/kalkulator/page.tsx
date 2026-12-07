import { redirect } from "next/navigation";

export default function LegacyProfitCalculatorRedirect() {
  redirect("/finance/calculator");
}
