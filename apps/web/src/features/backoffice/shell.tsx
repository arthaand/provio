"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  BarChart3,
  Coins,
  CreditCard,
  Gem,
  Handshake,
  LayoutDashboard,
  LifeBuoy,
  LogOut,
  Menu,
  MessageSquareHeart,
  MessagesSquare,
  Newspaper,
  Receipt,
  Settings,
  ShieldAlert,
  ShieldCheck,
  X,
} from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { createContext, useContext, useEffect, useState } from "react";
import { cn } from "@/lib/utils/format";
import { bo, canAccess, type Admin, type MeResponse } from "./api";
import { ToastProvider } from "./ui";
import { InstallAppItem, MobileInstallBanner } from "@/features/pwa/pwa";
import { useLocale } from "@/lib/i18n";

function InstallBackofficeItem() {
  const { t } = useLocale();
  return (
    <InstallAppItem
      label={t("Pasang aplikasi Backoffice", "Install Backoffice app")}
      buttonClassName="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] font-medium text-white/80 hover:bg-white/[0.08] hover:text-white [&_svg]:text-[#64b5ff]"
      hintClassName="px-2.5 pb-1 text-[11.5px] leading-relaxed text-white/60"
      manualFallback
    />
  );
}

const ICONS: Record<string, React.ComponentType<{ className?: string }>> = {
  insight: LayoutDashboard,
  analytics: BarChart3,
  plans: Gem,
  subscriptions: CreditCard,
  transactions: Receipt,
  tokens: Coins,
  tickets: LifeBuoy,
  feedback: MessageSquareHeart,
  chat: MessagesSquare,
  moderation: ShieldAlert,
  blogs: Newspaper,
  affiliates: Handshake,
  rbac: ShieldCheck,
};

// Bottom bar on phones: the first four of these the admin may open, then "Menu".
const BOTTOM_NAV_ORDER = ["insight", "analytics", "transactions", "chat", "subscriptions", "tickets", "tokens", "plans", "affiliates", "feedback", "moderation", "blogs", "rbac"];

function shortMenuLabel(code: string, name: string, t: (id: string, en: string) => string): string {
  const labels: Record<string, string> = {
    insight: t("Dashboard", "Dashboard"),
    analytics: t("Analytics", "Analytics"),
    transactions: t("Transaksi", "Payments"),
    chat: t("Chat", "Chat"),
    subscriptions: t("User", "Users"),
    tickets: t("Tiket", "Tickets"),
    tokens: t("Kuota", "Quota"),
    plans: t("Paket", "Plans"),
    affiliates: t("Affiliate", "Affiliates"),
    feedback: t("Feedback", "Feedback"),
    moderation: t("Moderasi", "Moderation"),
    blogs: t("Blog", "Blog"),
    rbac: t("Admin", "Admins"),
  };
  return labels[code] ?? name;
}

/** Phones, not installed yet: invite to install the backoffice app. */
function BackofficeInstallBanner() {
  const { t } = useLocale();
  return (
    <MobileInstallBanner
      storageKey="provio-bo-install-dismissed"
      icon={<ShieldCheck className="h-5 w-5" />}
      title={t("Pasang PROViO Backoffice di HP", "Install PROViO Backoffice on your phone")}
      body={t("Buka langsung dari layar utama, layar penuh tanpa bilah browser.", "Open it straight from your home screen, full screen without the browser bar.")}
      installLabel={t("Pasang sekarang", "Install now")}
    />
  );
}

const AdminCtx = createContext<Admin | undefined>(undefined);
export const useBackofficeAdmin = () => useContext(AdminCtx);

export function BackofficeShell({ children }: { children: React.ReactNode }) {
  const { t } = useLocale();
  const router = useRouter();
  const pathname = usePathname();
  const qc = useQueryClient();
  const [mobileOpen, setMobileOpen] = useState(false);
  const me = useQuery({ queryKey: ["backoffice", "me"], queryFn: () => bo<MeResponse>("/auth/me"), retry: false, staleTime: 60_000 });

  useEffect(() => setMobileOpen(false), [pathname]);

  const admin = me.data?.admin;
  const menus = (me.data?.menus ?? []).filter((m) => canAccess(admin, m.code));

  // Send an admin who opened a menu their role does not grant to the first allowed one.
  useEffect(() => {
    if (!admin || !me.data) return;
    const current = me.data.menus.find((m) => pathname.startsWith(m.path));
    if (current && !canAccess(admin, current.code)) {
      router.replace(menus[0]?.path ?? "/backoffice/settings");
    }
  }, [admin, me.data, menus, pathname, router]);

  async function logout() {
    try {
      await bo("/auth/logout", { method: "POST" });
    } catch {
      // the session is gone either way
    }
    qc.removeQueries({ queryKey: ["backoffice"] });
    router.replace("/backoffice/login");
  }

  if (me.isLoading || !admin) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-surface text-[13px] text-navy-500">
        {me.isError ? "Mengalihkan ke halaman login…" : "Memuat backoffice…"}
      </div>
    );
  }

  const bottomMenus = BOTTOM_NAV_ORDER.map((code) => menus.find((m) => m.code === code))
    .filter((m): m is (typeof menus)[number] => Boolean(m))
    .slice(0, 4);
  const onOtherMenu = !bottomMenus.some((m) => pathname.startsWith(m.path));

  const groups = menus.reduce<Record<string, typeof menus>>((acc, m) => {
    (acc[m.group] ??= []).push(m);
    return acc;
  }, {});

  const sidebar = (
    <div className="flex h-full flex-col">
      <div className="flex items-center gap-2.5 px-5 py-5">
        <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-[#5856d6] to-[#007aff] text-white shadow-sm">
          <ShieldCheck className="h-5 w-5" />
        </span>
        <div>
          <p className="text-[15px] leading-tight font-bold tracking-[-0.01em] text-white">PROViO Admin</p>
          <p className="text-[11px] text-white/50">Backoffice Platform</p>
        </div>
      </div>

      <div className="mx-4 mb-3 rounded-xl bg-white/[0.06] px-3 py-2.5">
        <p className="truncate text-[13px] font-semibold text-white">{admin.full_name}</p>
        <p className="truncate text-[11.5px] text-white/50">{admin.email}</p>
        <span className="mt-1.5 inline-flex rounded-full bg-[#5856d6]/30 px-2 py-0.5 text-[10.5px] font-semibold tracking-wide text-[#c7c6ff] uppercase">
          {admin.role_name}
        </span>
      </div>

      <nav className="flex-1 space-y-4 overflow-y-auto px-3 pb-4" aria-label="Menu backoffice">
        {Object.entries(groups).map(([group, items]) => (
          <div key={group}>
            <p className="px-2 pb-1 text-[10.5px] font-semibold tracking-[0.06em] text-white/35 uppercase">{group}</p>
            <ul className="space-y-0.5">
              {items.map((m) => {
                const Icon = ICONS[m.code] ?? LayoutDashboard;
                const active = pathname.startsWith(m.path);
                return (
                  <li key={m.code}>
                    <Link
                      href={m.path}
                      className={cn(
                        "flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-[13px] font-medium transition-colors",
                        active ? "bg-white text-navy-900 shadow-sm" : "text-white/70 hover:bg-white/[0.08] hover:text-white",
                      )}
                      aria-current={active ? "page" : undefined}
                    >
                      <Icon className={cn("h-4 w-4", active ? "text-[#5856d6]" : "")} />
                      {m.name}
                    </Link>
                  </li>
                );
              })}
            </ul>
          </div>
        ))}
      </nav>

      <div className="space-y-1 border-t border-white/[0.08] p-3">
        {/* Install the backoffice as its own app (PWA); hidden once installed. */}
        <InstallBackofficeItem />
        <Link
          href="/backoffice/settings"
          className={cn(
            "flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-[13px] font-medium",
            pathname.startsWith("/backoffice/settings") ? "bg-white text-navy-900" : "text-white/70 hover:bg-white/[0.08] hover:text-white",
          )}
        >
          <Settings className="h-4 w-4" /> Pengaturan Akun
        </Link>
        <button
          type="button"
          onClick={logout}
          className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-[13px] font-medium text-[#ff8a80] hover:bg-white/[0.08]"
        >
          <LogOut className="h-4 w-4" /> Keluar
        </button>
      </div>
    </div>
  );

  return (
    <AdminCtx.Provider value={admin}>
      <ToastProvider>
        <div className="min-h-screen bg-surface">
          <aside className="fixed inset-y-0 left-0 z-30 hidden w-64 bg-[#15161c] lg:block">{sidebar}</aside>

          {mobileOpen && (
            <div className="fixed inset-0 z-40 lg:hidden">
              <div className="absolute inset-0 bg-black/40" onClick={() => setMobileOpen(false)} />
              <aside className="relative h-full w-72 max-w-[85vw] bg-[#15161c]">
                <button
                  type="button"
                  aria-label="Tutup menu"
                  onClick={() => setMobileOpen(false)}
                  className="absolute top-5 right-3 rounded-full p-1.5 text-white/60 hover:bg-white/10"
                >
                  <X className="h-4 w-4" />
                </button>
                {sidebar}
              </aside>
            </div>
          )}

          <div className="lg:pl-64">
            <header className="sticky top-0 z-20 flex h-14 items-center gap-3 border-b border-line bg-white/80 px-4 backdrop-blur-xl lg:hidden">
              <button type="button" aria-label="Buka menu" onClick={() => setMobileOpen(true)} className="rounded-lg p-1.5 hover:bg-surface">
                <Menu className="h-5 w-5 text-navy-700" />
              </button>
              <span className="text-[14px] font-semibold text-navy-900">PROViO Admin</span>
            </header>
            <main className="mx-auto w-full max-w-[1400px] px-4 py-5 pb-[calc(6rem+env(safe-area-inset-bottom))] sm:px-6 lg:px-8 lg:py-7">
              <BackofficeInstallBanner />
              {children}
            </main>
          </div>

          {/* Phones: bottom navigation with the main menus and the full menu. */}
          <nav
            aria-label={t("Menu bawah", "Bottom menu")}
            className="fixed inset-x-0 bottom-0 z-30 border-t border-black/[0.06] bg-white/90 pb-[env(safe-area-inset-bottom)] backdrop-blur-xl lg:hidden"
          >
            <ul className="mx-auto grid max-w-lg grid-cols-5">
              {bottomMenus.map((m) => {
                const Icon = ICONS[m.code] ?? LayoutDashboard;
                const active = pathname.startsWith(m.path);
                return (
                  <li key={m.code}>
                    <Link
                      href={m.path}
                      aria-current={active ? "page" : undefined}
                      className={cn(
                        "flex h-16 flex-col items-center justify-center gap-1 text-[10.5px] font-semibold transition",
                        active ? "text-[#007aff]" : "text-navy-400 active:text-navy-700",
                      )}
                    >
                      <span className={cn("flex h-7 w-12 items-center justify-center rounded-full transition", active && "bg-[#007aff]/10")}>
                        <Icon className="h-[19px] w-[19px]" />
                      </span>
                      <span className="max-w-full truncate px-1">{shortMenuLabel(m.code, m.name, t)}</span>
                    </Link>
                  </li>
                );
              })}
              <li>
                <button
                  type="button"
                  onClick={() => setMobileOpen(true)}
                  aria-expanded={mobileOpen}
                  className={cn(
                    "flex h-16 w-full flex-col items-center justify-center gap-1 text-[10.5px] font-semibold transition",
                    mobileOpen || onOtherMenu ? "text-[#007aff]" : "text-navy-400 active:text-navy-700",
                  )}
                >
                  <span className={cn("flex h-7 w-12 items-center justify-center rounded-full", (mobileOpen || onOtherMenu) && "bg-[#007aff]/10")}>
                    <Menu className="h-[19px] w-[19px]" />
                  </span>
                  <span>{t("Menu", "Menu")}</span>
                </button>
              </li>
            </ul>
          </nav>
        </div>
      </ToastProvider>
    </AdminCtx.Provider>
  );
}
