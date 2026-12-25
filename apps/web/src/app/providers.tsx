"use client";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError } from "@/lib/api/client";
import { LocaleProvider } from "@/lib/i18n/locale-context";

function createQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 15_000,
        refetchOnWindowFocus: false,
        // Do not retry client errors (validation, permission, not found).
        retry: (count, err) => !(err instanceof ApiError && err.status < 500) && count < 2,
      },
    },
  });
}

const TENANT_STORAGE_OWNER_KEY = "sentrix_active_tenant_owner";

function enforceTenantSessionStorageIsolation(tenantKey: string) {
  if (typeof window === "undefined" || !tenantKey) return;
  try {
    const store = window.sessionStorage;
    const prev = store.getItem(TENANT_STORAGE_OWNER_KEY);
    if (prev === tenantKey) return;
    for (let i = store.length - 1; i >= 0; i--) {
      const k = store.key(i);
      if (k && (k.startsWith("sentrix_store_scope") || k.startsWith("provio_"))) {
        store.removeItem(k);
      }
    }
    store.setItem(TENANT_STORAGE_OWNER_KEY, tenantKey);
  } catch {
    // Ignore storage access errors in restricted privacy modes
  }
}

export function clearTenantBrowserCache() {
  if (typeof window === "undefined") return;
  try {
    const store = window.sessionStorage;
    for (let i = store.length - 1; i >= 0; i--) {
      const k = store.key(i);
      if (k && (k.startsWith("sentrix_store_scope") || k.startsWith("provio_") || k === TENANT_STORAGE_OWNER_KEY)) {
        store.removeItem(k);
      }
    }
  } catch {
    // Ignore storage access errors
  }
}

export function Providers({ children }: { children: React.ReactNode }) {
  const [client] = useState(createQueryClient);
  return (
    <LocaleProvider>
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    </LocaleProvider>
  );
}

/**
 * Mounts a dedicated, strictly isolated QueryClient and provider tree per `(user_id, merchant_id)`
 * so cached stores, products, orders, inventory, and settings NEVER leak across tenants or logins.
 */
export function TenantScopedQueryBoundary({
  tenantKey,
  children,
}: {
  tenantKey: string;
  children: React.ReactNode;
}) {
  enforceTenantSessionStorageIsolation(tenantKey);
  return <TenantClientInstance key={tenantKey}>{children}</TenantClientInstance>;
}

function TenantClientInstance({ children }: { children: React.ReactNode }) {
  const [client] = useState(createQueryClient);
  return (
    <LocaleProvider>
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    </LocaleProvider>
  );
}
