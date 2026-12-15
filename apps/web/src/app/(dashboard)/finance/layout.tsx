"use client";

import { usePathname } from "next/navigation";
import type { ReactNode } from "react";
import { InsightAuthProvider } from "@/features/insight/auth-context";

export default function FinanceLayout({ children }: { children: ReactNode }) {
  // The overview refetches by store itself; remounting it would close its profit popup.
  const pathname = usePathname();
  const overview = pathname === "/finance/profit-loss" || pathname === "/finance";
  return <InsightAuthProvider remountOnStoreChange={!overview}>{children}</InsightAuthProvider>;
}
