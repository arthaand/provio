"use client";

import type { LucideIcon } from "lucide-react";
import { createContext, useContext, type ReactNode } from "react";

/** What the app shell knows about the current page, for page-level UI such as the phone title banner. */
export type PageMeta = {
  /** Workspace / module name, e.g. "PROViO Commerce". */
  workspaceName: string;
  /** Localized menu name of the active sidebar item (or a settings/profile label). */
  title: string;
  /** True when the URL is exactly the active menu item (not a child page like /orders/123). */
  exact: boolean;
  /** Icon of the active menu item, falling back to the workspace icon. */
  icon: LucideIcon;
  /** False on pages the seller-store selection does not affect (settings, profile). */
  storeScoped: boolean;
};

const PageMetaContext = createContext<PageMeta | null>(null);

export function PageMetaProvider({ value, children }: { value: PageMeta; children: ReactNode }) {
  return <PageMetaContext.Provider value={value}>{children}</PageMetaContext.Provider>;
}

/** Null outside the app shell (e.g. login, affiliate pages). */
export function usePageMeta(): PageMeta | null {
  return useContext(PageMetaContext);
}
