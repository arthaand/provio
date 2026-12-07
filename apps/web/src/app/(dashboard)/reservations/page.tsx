import type { Metadata } from "next";
import { ReservationsView } from "@/features/stock/reservations-view";

export const metadata: Metadata = { title: "Reservasi · PROViO" };

export default function Page() {
  return <ReservationsView />;
}
