import { ClientOnly, PageSkeleton } from "@/components/ui/client-only";
import { SupportView } from "@/features/support/support-view";

// The subscription card reads the same ["subscription"] query as the app shell;
// render after hydration so a filled cache cannot cause a hydration mismatch.
export default function SupportPage() {
  return (
    <ClientOnly fallback={<PageSkeleton />}>
      <SupportView />
    </ClientOnly>
  );
}
