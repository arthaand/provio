"use client";

import { createContext, useContext, useState } from "react";

export type DashboardPeriod = "7d" | "14d" | "30d";

export const PERIOD_LABELS: Record<DashboardPeriod, string> = {
  "7d": "7 Hari Terakhir",
  "14d": "14 Hari Terakhir",
  "30d": "30 Hari Terakhir",
};

const PeriodContext = createContext<{
  period: DashboardPeriod;
  setPeriod: (p: DashboardPeriod) => void;
}>({
  period: "7d",
  setPeriod: () => {},
});

export function DashboardPeriodProvider({ children }: { children: React.ReactNode }) {
  const [period, setPeriod] = useState<DashboardPeriod>("7d");
  return <PeriodContext.Provider value={{ period, setPeriod }}>{children}</PeriodContext.Provider>;
}

export function useDashboardPeriod() {
  return useContext(PeriodContext);
}
