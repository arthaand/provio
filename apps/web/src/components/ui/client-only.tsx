"use client";

import { useSyncExternalStore } from "react";

const subscribe = () => () => {};

/**
 * false on the server and during hydration, true afterwards.
 *
 * Use it for UI that only exists in the browser (React Query data, storage).
 * React renders the server snapshot while hydrating, so the first client
 * render matches the HTML even when the query cache was already filled, e.g.
 * by the app shell fetching the same query key before a Suspense boundary
 * finished hydrating.
 */
export function useHydrated(): boolean {
  return useSyncExternalStore(
    subscribe,
    () => true,
    () => false,
  );
}

/** Renders `fallback` on the server and during hydration, `children` after. */
export function ClientOnly({
  children,
  fallback = null,
}: {
  children: React.ReactNode;
  fallback?: React.ReactNode;
}) {
  return useHydrated() ? <>{children}</> : <>{fallback}</>;
}

/** Neutral page placeholder shown until a client-only page is hydrated. */
export function PageSkeleton() {
  return (
    <div className="space-y-4" aria-busy="true" aria-label="Memuat halaman">
      <div className="provio-skeleton h-7 w-56 rounded-lg" />
      <div className="provio-skeleton h-4 w-80 max-w-full rounded-md" />
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <div className="provio-skeleton h-40 rounded-2xl" />
        <div className="provio-skeleton h-40 rounded-2xl" />
        <div className="provio-skeleton h-40 rounded-2xl" />
      </div>
    </div>
  );
}
