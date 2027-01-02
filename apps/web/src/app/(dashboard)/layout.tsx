import type { Metadata } from "next";
import { headers } from "next/headers";
import { redirect } from "next/navigation";
import { TenantScopedQueryBoundary } from "@/app/providers";
import { AppShell } from "@/components/layout/app-shell";
import { getMe } from "@/lib/api/server";
import { SessionProvider } from "@/lib/auth/session";

// Signed-in pages: never in search results.
export const metadata: Metadata = { robots: { index: false, follow: false } };

// Every dashboard page is rendered only for a session the API accepts,
// inside a strictly isolated per-(user, merchant) QueryClient & state boundary.
export default async function DashboardLayout({ children }: { children: React.ReactNode }) {
  const me = await getMe();
  if (!me) {
    const path = (await headers()).get("x-PROVIO-pathname");
    const safe = path && path.startsWith("/") && !path.startsWith("//") ? path : null;
    redirect(safe && safe !== "/" ? `/login?next=${encodeURIComponent(safe)}` : "/login");
  }
  const tenantKey = `${me.user_id}:${me.seller_id ?? me.merchant_id}`;
  return (
    <SessionProvider me={me}>
      <TenantScopedQueryBoundary tenantKey={tenantKey}>
        <AppShell>{children}</AppShell>
      </TenantScopedQueryBoundary>
    </SessionProvider>
  );
}
