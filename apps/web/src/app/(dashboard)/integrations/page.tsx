import type { Metadata } from "next";
import { IntegrationsView } from "@/features/integrations/integrations-view";

export const metadata: Metadata = { title: "Integration Center · PROViO" };

export default function Page() {
  return <IntegrationsView />;
}
