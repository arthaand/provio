"use client";

import type { Me } from "@/lib/api/types";
import { useSession } from "@/lib/auth/session";

/** Feature switches a member can have turned off (identity.merchant_users.denied_features). */
export const FEATURE_DASHBOARD = "dashboard";
export const FEATURE_ORDER_PROFIT = "orders.profit";
export const menuFeature = (href: string) => `menu:${href}`;

/** Whether a feature is on for this member. Owners keep every feature; the API returns none denied for them. */
export function canUseFeature(me: Pick<Me, "denied_features">, feature: string): boolean {
  return !(me.denied_features ?? []).includes(feature);
}

export function useFeature(feature: string): boolean {
  return canUseFeature(useSession(), feature);
}
