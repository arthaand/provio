import { Suspense } from "react";
import { BillingView } from "@/features/billing/billing-view";

export default function BillingPage() {
  return (
    <Suspense>
      <BillingView />
    </Suspense>
  );
}
