import { Suspense } from "react";
import { ClientOnly, PageSkeleton } from "@/components/ui/client-only";
import { BillingView } from "@/features/billing/billing-view";

// Billing is driven entirely by browser-side React Query data, and the app
// shell reads some of the same queries (subscription, order quota). Rendering
// the view only after hydration keeps server HTML and the first client render
// identical, whatever is already in the cache.
export default function BillingPage() {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <ClientOnly fallback={<PageSkeleton />}>
        <BillingView />
      </ClientOnly>
    </Suspense>
  );
}
