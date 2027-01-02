import type { Metadata } from "next";
import { IntegrationsView } from "@/features/integrations/integrations-view";

export const metadata: Metadata = { title: "Integration Center" };

export default function Page() {
  return <IntegrationsView />;
}
