import type { Metadata } from "next";
import { headers } from "next/headers";
import { redirect } from "next/navigation";
import { TenantScopedQueryBoundary } from "@/app/providers";
import { getMe } from "@/lib/api/server";
import { SessionProvider } from "@/lib/auth/session";

// Signed-in pages: never in search results.
export const metadata: Metadata = { robots: { index: false, follow: false } };

// Print pages: the same session check and tenant boundary as the dashboard,
// without the app shell (sidebar, header) that must not reach the paper.
export default async function PrintLayout({ children }: { children: React.ReactNode }) {
  const me = await getMe();
  if (!me) {
    const path = (await headers()).get("x-PROVIO-pathname");
    const safe = path && path.startsWith("/") && !path.startsWith("//") ? path : null;
    redirect(safe && safe !== "/" ? `/login?next=${encodeURIComponent(safe)}` : "/login");
  }
  const tenantKey = `${me.user_id}:${me.seller_id ?? me.merchant_id}`;
  return (
    <SessionProvider me={me}>
      <TenantScopedQueryBoundary tenantKey={tenantKey}>{children}</TenantScopedQueryBoundary>
    </SessionProvider>
  );
}
