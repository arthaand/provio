"use client";

import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "@/lib/api/client";
import type { Page, Warehouse } from "@/lib/api/types";

export function useWarehouses() {
  return useQuery({
    queryKey: ["warehouses"],
    queryFn: () => api<Page<Warehouse>>("/warehouses"),
    select: (d) => d.items,
  });
}

// useIdempotencyKey returns a key that stays the same for retries of one
// submission and is renewed after a successful one, so a double click or a
// network retry never posts the same movement twice.
export function useIdempotencyKey() {
  const [key, setKey] = useState(() => crypto.randomUUID());
  return { key, renew: () => setKey(crypto.randomUUID()) };
}
