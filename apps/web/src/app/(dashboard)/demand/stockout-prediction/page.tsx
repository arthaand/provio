import { redirect } from "next/navigation";

export default function StockoutPredictionPage() {
  redirect("/demand/stock-coverage?tab=stockout");
}
