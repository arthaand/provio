"use client";

import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from "react";
import { monthsOf } from "@/components/enterprise/date-range-filter";

export type DashboardStoreViewMode = "SINGLE" | "SPLIT_BY_STORE";

type DashboardDateContextValue = {
  dateRange: string;
  setDateRange: (value: string) => void;
  refreshTick: number;
  triggerRefresh: () => void;
  months: string[];
  currentMonthValue: string;
  storeViewMode: DashboardStoreViewMode;
  setStoreViewMode: (mode: DashboardStoreViewMode) => void;
};

const DashboardDateContext = createContext<DashboardDateContextValue | null>(null);

export function DashboardDateProvider({ children }: { children: ReactNode }) {
  const [dateRange, setDateRange] = useState<string>("TODAY");
  const [refreshTick, setRefreshTick] = useState<number>(0);
  const [storeViewMode, setStoreViewMode] = useState<DashboardStoreViewMode>("SINGLE");

  const months = useMemo(() => monthsOf([]), []);
  const currentMonthValue = `MONTH:${months[0] ?? ""}`;

  const triggerRefresh = useCallback(() => {
    setRefreshTick((t) => t + 1);
  }, []);

  const value = useMemo(
    () => ({
      dateRange,
      setDateRange,
      refreshTick,
      triggerRefresh,
      months,
      currentMonthValue,
      storeViewMode,
      setStoreViewMode,
    }),
    [dateRange, refreshTick, triggerRefresh, months, currentMonthValue, storeViewMode],
  );

  return <DashboardDateContext.Provider value={value}>{children}</DashboardDateContext.Provider>;
}

export function useDashboardDate(): DashboardDateContextValue {
  const ctx = useContext(DashboardDateContext);
  if (!ctx) {
    const fallbackMonths = monthsOf([]);
    return {
      dateRange: "TODAY",
      setDateRange: () => {},
      refreshTick: 0,
      triggerRefresh: () => {},
      months: fallbackMonths,
      currentMonthValue: `MONTH:${fallbackMonths[0] ?? ""}`,
      storeViewMode: "SINGLE",
      setStoreViewMode: () => {},
    };
  }
  return ctx;
}
