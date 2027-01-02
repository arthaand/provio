"use client";

import { createContext, useContext } from "react";
import type { Me, Permission, ProvioModuleCode } from "@/lib/api/types";

const SessionContext = createContext<Me | null>(null);

export function SessionProvider({ me, children }: { me: Me; children: React.ReactNode }) {
  return <SessionContext.Provider value={me}>{children}</SessionContext.Provider>;
}

export function useSession(): Me {
  const me = useContext(SessionContext);
  if (!me) throw new Error("useSession must be used inside the dashboard layout");
  return me;
}

// useCan hides UI the user cannot use. The API still enforces every permission.
export function useCan(permission: Permission): boolean {
  return useSession().permissions.includes(permission);
}

// useCanModule checks whether the signed-in member has access to a PROViO product suite.
// allowed_modules comes from the API already narrowed to the Seller's plan, for
// owners too (an owner on Free has no Procure, Insight or Growth).
export function useCanModule(moduleCode: ProvioModuleCode): boolean {
  const me = useSession();
  if (!me.allowed_modules || me.allowed_modules.length === 0) {
    return true;
  }
  return me.allowed_modules.includes(moduleCode);
}
