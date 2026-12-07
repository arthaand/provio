"use client";

import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api/client";
import type { Page, Provider, Store } from "@/lib/api/types";

export function useStores() {
  return useQuery({
    queryKey: ["stores"],
    queryFn: () => api<Page<Store>>("/stores"),
    select: (d) => d.items,
  });
}

export function useProviders() {
  return useQuery({
    queryKey: ["providers"],
    queryFn: () => api<Page<Provider>>("/integrations/providers"),
    select: (d) => d.items,
  });
}

// storeLabel shows a readable name for an integration store ID.
export function storeLabel(stores: Store[] | undefined, id: string): string {
  const s = stores?.find((x) => x.id === id);
  if (!s) return id ? id.slice(0, 8) : "—";
  return `${s.provider_name} · ${s.store_name || s.external_store_id}`;
}
