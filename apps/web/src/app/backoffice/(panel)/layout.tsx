import type { Metadata } from "next";
import { BackofficeShell } from "@/features/backoffice/shell";

export const metadata: Metadata = { title: { absolute: "PROViO Backoffice" }, robots: { index: false, follow: false } };

export default function BackofficePanelLayout({ children }: { children: React.ReactNode }) {
  return <BackofficeShell>{children}</BackofficeShell>;
}
