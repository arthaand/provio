"use client";

// PROViO Insight auth bridge. The PROViO pages call useAuth() for a user and an
// authFetch(); here both come from the SENTRIX session (HttpOnly cookie) instead
// of the PROViO JWT, so the pages run unchanged inside SENTRIX.

import { createContext, useCallback, useContext, useMemo, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import { useSession } from "@/lib/auth/session";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";

export type InsightAuthValue = {
  user: {
    name?: string;
    email?: string;
    shop_name?: string;
    role_name?: string;
  };
  menus: Array<{ path: string }>;
  loading: boolean;
  storeId: string;
  storeName: string;
  authFetch: (url: string, options?: RequestInit) => Promise<Response>;
  logout: () => Promise<void>;
  fetchQuota: () => Promise<void>;
  refreshSession: (...args: unknown[]) => void;
};

const InsightAuthContext = createContext<InsightAuthValue | null>(null);

const UNSAFE = new Set(["POST", "PUT", "PATCH", "DELETE"]);
const CACHE_OWNER_KEY = "provio_cache_merchant";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

// The PROViO pages cache API responses in sessionStorage under "provio_*" keys
// that name neither the merchant nor the store. A SENTRIX user can switch
// merchant or store in the same tab, so drop those caches whenever the scope
// changes. This runs during render because the pages read their cache in
// effects, and child effects run before the provider's own effects.
function scopeCacheToMerchant(scope: string) {
  if (typeof window === "undefined") return;
  try {
    const store = window.sessionStorage;
    if (store.getItem(CACHE_OWNER_KEY) === scope) return;
    for (let i = store.length - 1; i >= 0; i--) {
      const key = store.key(i);
      if (key && key.startsWith("provio_")) store.removeItem(key);
    }
    store.setItem(CACHE_OWNER_KEY, scope);
  } catch {
    // Storage unavailable (private mode): the pages then simply load without cache.
  }
}

export function InsightAuthProvider({ children, remountOnStoreChange = true }: { children: ReactNode; remountOnStoreChange?: boolean }) {
  const me = useSession();
  const router = useRouter();
  // The SENTRIX store switcher scopes Insight too: every /api/v1/insight call
  // carries ?store_id= (checked server-side against the user's store access).
  const { activeStore, selectedStoreScope, visibleStores, canViewAllStores } = useSellerStores();
  const storeId =
    activeStore && UUID.test(activeStore.id)
      ? activeStore.id
      : selectedStoreScope !== "ALL" && selectedStoreScope !== "NONE"
        ? selectedStoreScope
        : "";
  const allowedCacheKey = canViewAllStores
    ? "ALL"
    : (me.allowed_store_codes ?? []).slice().sort().join(",");
  scopeCacheToMerchant(`${me.merchant_id}|${me.user_id}|${storeId || selectedStoreScope}|${allowedCacheKey}`);

  const logout = useCallback(async () => {
    try {
      await fetch("/api/v1/auth/logout", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: "{}",
      });
    } finally {
      router.replace("/login");
      router.refresh();
    }
  }, [router]);

  const authFetch = useCallback(
    async (url: string, options: RequestInit = {}) => {
      const method = (options.method || "GET").toUpperCase();
      const headers: Record<string, string> = {
        ...((options.headers as Record<string, string>) || {}),
      };
      const isForm = typeof FormData !== "undefined" && options.body instanceof FormData;
      if (isForm) {
        // The API accepts multipart only on upload routes and only with this header.
        headers["X-Requested-With"] = "XMLHttpRequest";
      } else if (UNSAFE.has(method) && !headers["Content-Type"]) {
        // The API requires JSON on every mutating request, even an empty DELETE.
        headers["Content-Type"] = "application/json";
      }
      let target = url;
      if (
        storeId &&
        typeof url === "string" &&
        (url.startsWith("/api/v1/insight") || url.startsWith("/api/v1/finance"))
      ) {
        headers["X-Store-ID"] = storeId;
        if (!/[?&]store_id=/.test(url)) {
          target = `${url}${url.includes("?") ? "&" : "?"}store_id=${encodeURIComponent(storeId)}`;
        }
      }
      const res = await fetch(target, { ...options, method, headers, credentials: "same-origin" });
      if (res.status === 401) {
        router.replace(`/login?next=${encodeURIComponent(window.location.pathname)}`);
        throw new Error("Session expired");
      }
      if (res.status === 403) {
        throw new Error("Anda tidak memiliki akses ke data ini");
      }
      return res;
    },
    [router, storeId],
  );

  const value = useMemo<InsightAuthValue>(
    () => ({
      user: {
        name: me.email || me.merchant_name,
        email: me.email,
        shop_name: activeStore
          ? activeStore.storeName
          : !canViewAllStores && visibleStores.length > 0
            ? `Semua Store Diizinkan (${visibleStores.length} Store)`
            : me.seller_name || me.merchant_name,
        role_name: "PROViO Insight",
      },
      menus: [],
      loading: false,
      storeId,
      storeName: activeStore ? `${activeStore.storeCode} · ${activeStore.storeName}` : "",
      authFetch,
      logout,
      // PROViO subscription helpers have no SENTRIX equivalent.
      fetchQuota: async () => {},
      refreshSession: () => {},
    }),
    [me, activeStore, storeId, authFetch, logout],
  );

  // Remount the page when the store changes so it reloads its data in scope; pages whose
  // queries already follow the store opt out, to keep what is open on them (a popup).
  return (
    <InsightAuthContext.Provider value={value}>
      <div key={remountOnStoreChange ? storeId || "ALL" : "kept"} style={{ display: "contents" }}>
        {children}
      </div>
    </InsightAuthContext.Provider>
  );
}

/**
 * @returns {{
 *   user: { name?: string, email?: string, shop_name?: string, role_name?: string },
 *   menus: Array<{ path: string }>,
 *   loading: boolean,
 *   storeId: string,
 *   storeName: string,
 *   authFetch: (url: string, options?: RequestInit) => Promise<Response>,
 *   logout: () => Promise<void>,
 *   fetchQuota: () => Promise<void>,
 *   refreshSession: (...args: unknown[]) => void,
 * }}
 */
export function useAuth() {
  const ctx = useContext(InsightAuthContext);
  if (!ctx) throw new Error("useAuth must be used inside the PROViO Insight layout");
  return ctx;
}
