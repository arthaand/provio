"use client";

import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from "react";
import type { DateRangeValue } from "@/components/enterprise/date-range-filter";
import { useDashboardDate } from "@/features/dashboard/dashboard-date-context";

const PHONE_QUERY = "(max-width: 639px)"; // Tailwind `max-sm`

function subscribe(cb: () => void) {
  const mq = window.matchMedia(PHONE_QUERY);
  mq.addEventListener("change", cb);
  return () => mq.removeEventListener("change", cb);
}
const getSnapshot = () => window.matchMedia(PHONE_QUERY).matches;
const getServerSnapshot = () => false;

/** True below the `sm` breakpoint (phones). */
export function useIsPhone(): boolean {
  return useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot);
}

/**
 * Drop-in replacement for `useState<DateRangeValue>(initial)` on pages with a `DateRangeSelect`.
 * Phones: the period is the shared one set from the bottom dock (Hari Ini / 7H / 30H / Bulan / Tanggal).
 * Wider screens: the page keeps its own period, exactly as before (same default, same restore logic).
 */
export function useResponsiveDateRange(
  initial: DateRangeValue | (() => DateRangeValue),
): [DateRangeValue, (value: DateRangeValue) => void] {
  const [local, setLocal] = useState<DateRangeValue>(initial);
  const { dateRange: shared, setDateRange: setShared } = useDashboardDate();
  const isPhone = useIsPhone();
  const phoneRef = useRef(isPhone);
  useEffect(() => {
    phoneRef.current = isPhone;
  }, [isPhone]);

  // Stable setter (pages list it in effect deps): always keeps the page's own value, and on phones
  // also moves the shared dock period so both stay in step.
  const set = useCallback(
    (value: DateRangeValue) => {
      setLocal(value);
      if (phoneRef.current) setShared(value);
    },
    [setShared],
  );

  return [isPhone ? shared : local, set];
}
