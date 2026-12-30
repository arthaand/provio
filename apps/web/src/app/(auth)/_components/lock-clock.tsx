"use client";

import { useEffect, useState } from "react";

/** Date and time for the menu bar ("Jum 4 Des 19.53"). Rendered after mount to avoid hydration drift. */
export function MenuBarClock({ compact = false }: { compact?: boolean }) {
  const [now, setNow] = useState<Date | null>(null);

  useEffect(() => {
    setNow(new Date());
    const id = window.setInterval(() => setNow(new Date()), 15_000);
    return () => window.clearInterval(id);
  }, []);

  if (!now) {
    return <span className={compact ? "inline-block w-19" : "inline-block w-24 sm:w-28"} aria-hidden="true" />;
  }

  const date = new Intl.DateTimeFormat("id-ID", { weekday: "short", day: "numeric", month: "short" }).format(now);
  const time = new Intl.DateTimeFormat("id-ID", { hour: "2-digit", minute: "2-digit", hour12: false })
    .format(now)
    .replace(".", ":");

  return (
    <span className="whitespace-nowrap tabular-nums" aria-hidden="true">
      {date.replace(/,/g, "")}
      {compact ? " " : "\u00A0\u00A0"}
      {time}
    </span>
  );
}
