import type { Metadata } from "next";
import { AffiliateShell } from "@/features/affiliate/shell";

export const metadata: Metadata = {
  title: { absolute: "PROViO Affiliate Portal" },
  robots: { index: false, follow: false },
};

export default function AffiliatePanelLayout({ children }: { children: React.ReactNode }) {
  return <AffiliateShell>{children}</AffiliateShell>;
}
