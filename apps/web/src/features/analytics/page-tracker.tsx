"use client";

import { usePathname } from "next/navigation";
import { useEffect } from "react";

// Sends one page view per public page to the API (backoffice "Analytics
// Pengunjung"). No cookie and no identifier is stored in the browser; the
// server counts a visitor with a daily hash. Signed-in app pages are not
// tracked, and a browser asking not to be tracked (Do Not Track / Global
// Privacy Control) sends nothing.
const PUBLIC_PATHS = new Set(["/", "/pricing", "/register", "/login", "/privacy", "/terms", "/affiliate/login"]);

function optedOut(): boolean {
  const nav = navigator as Navigator & { globalPrivacyControl?: boolean; msDoNotTrack?: string };
  return nav.doNotTrack === "1" || nav.msDoNotTrack === "1" || nav.globalPrivacyControl === true;
}

export function PageTracker() {
  const pathname = usePathname();
  useEffect(() => {
    if (!pathname || !PUBLIC_PATHS.has(pathname) || optedOut()) return;
    const q = new URLSearchParams(window.location.search);
    const body = JSON.stringify({
      path: pathname,
      referrer: document.referrer,
      utm_source: q.get("utm_source") ?? "",
      utm_medium: q.get("utm_medium") ?? "",
      utm_campaign: q.get("utm_campaign") ?? "",
      lang: document.documentElement.lang || "",
    });
    const url = "/api/v1/analytics/pageview";
    try {
      if (!navigator.sendBeacon?.(url, new Blob([body], { type: "application/json" }))) {
        void fetch(url, { method: "POST", body, keepalive: true, headers: { "content-type": "application/json" } });
      }
    } catch {
      /* analytics must never break the page */
    }
  }, [pathname]);
  return null;
}
