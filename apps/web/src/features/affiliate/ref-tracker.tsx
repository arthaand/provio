"use client";

import { useEffect } from "react";

const REF_CODE_RE = /^[A-Za-z0-9_-]{4,32}$/;

/**
 * Automatically records a referral click when a visitor lands on any page
 * with `?ref=<CODE>` and saves the code for future signup attribution.
 */
export function AffiliateRefTracker() {
  useEffect(() => {
    if (typeof window === "undefined") return;
    const params = new URLSearchParams(window.location.search);
    const raw = (params.get("invite") || params.get("ref") || "").trim().toUpperCase();
    if (!raw || !REF_CODE_RE.test(raw)) return;

    try {
      localStorage.setItem("provio_ref_code", raw);
      const maxAge = 30 * 24 * 60 * 60; // 30 days
      document.cookie = `provio_ref=${encodeURIComponent(raw)}; path=/; max-age=${maxAge}; SameSite=Lax`;
    } catch {
      // ignore storage errors in restricted browsing modes
    }

    const dedupeKey = `provio_aff_click:${raw}`;
    try {
      if (sessionStorage.getItem(dedupeKey)) return;
      sessionStorage.setItem(dedupeKey, "1");
    } catch {
      // still proceed to record click
    }

    fetch("/api/v1/affiliate/click", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        referral_code: raw,
        landing_path: window.location.pathname || "/",
      }),
      keepalive: true,
    }).catch(() => {
      try {
        sessionStorage.removeItem(dedupeKey);
      } catch {
        // ignore
      }
    });
  }, []);

  return null;
}
