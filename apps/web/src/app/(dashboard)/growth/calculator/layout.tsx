"use client";

import type { ReactNode } from "react";
import { InsightAuthProvider } from "@/features/insight/auth-context";

export default function GrowthCalculatorLayout({ children }: { children: ReactNode }) {
  return <InsightAuthProvider>{children}</InsightAuthProvider>;
}
