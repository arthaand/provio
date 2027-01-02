"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import {
  BadgePercent,
  Check,
  Copy,
  HelpCircle,
  LayoutDashboard,
  Loader2,
  LogOut,
  Menu,
  Moon,
  RefreshCw,
  Sun,
  User,
  Users,
  Wallet,
  X,
} from "lucide-react";
import { aff, type AffiliatePartner } from "./api";
import { ProvioAppIcon } from "@/components/brand/provio";
import { InstallAppItem, MobileInstallBanner } from "@/features/pwa/pwa";
import { useLocale } from "@/lib/i18n";

const NAV_ITEMS = [
  {
    href: "/affiliate/dashboard",
    label: "Dashboard",
    shortLabel: "Home",
    icon: LayoutDashboard,
  },
  {
    href: "/affiliate/referrals",
    label: "Referral",
    shortLabel: "Referral",
    icon: Users,
  },
  {
    href: "/affiliate/commissions",
    label: "Komisi",
    shortLabel: "Komisi",
    icon: BadgePercent,
  },
  {
    href: "/affiliate/payouts",
    label: "Pencairan",
    shortLabel: "Tarik",
    icon: Wallet,
  },
  {
    href: "/affiliate/profile",
    label: "Profil & Bank",
    shortLabel: "Profil",
    icon: User,
  },
  {
    href: "/affiliate/help",
    label: "Bantuan",
    shortLabel: "Bantuan",
    icon: HelpCircle,
  },
];

const MOBILE_BOTTOM_ITEMS = [
  NAV_ITEMS[1], // Referral
  NAV_ITEMS[2], // Komisi
  NAV_ITEMS[0], // Home (center)
  NAV_ITEMS[3], // Tarik
  NAV_ITEMS[4], // Profil
];

export function AffiliateShell({ children }: { children: React.ReactNode }) {
  const { t } = useLocale();
  const pathname = usePathname();
  const router = useRouter();
  const [partner, setPartner] = useState<AffiliatePartner | null>(null);
  const [loading, setLoading] = useState(true);
  const [open, setOpen] = useState(false);
  const [copied, setCopied] = useState(false);
  const [dark, setDark] = useState(false);
  const [refreshKey, setRefreshKey] = useState(0);
  const [refreshing, setRefreshing] = useState(false);
  const [pullDist, setPullDist] = useState(0);
  const [dockHidden, setDockHidden] = useState(false);
  const pullStartY = useRef<number | null>(null);
  const pullDistRef = useRef(0);
  const refreshingRef = useRef(false);
  const PULL_THRESHOLD = 42;

  useEffect(() => {
    try {
      setDark(localStorage.getItem("provio_affiliate_theme") === "dark");
    } catch {
      // ignore storage errors
    }
  }, []);

  function toggleTheme() {
    setDark((prev) => {
      const next = !prev;
      try {
        localStorage.setItem("provio_affiliate_theme", next ? "dark" : "light");
      } catch {
        // ignore storage errors
      }
      return next;
    });
  }

  // Phone chrome follows the theme: status bar colour (theme-color), native
  // form controls/scrollbars (color-scheme) and the overscroll background.
  useEffect(() => {
    const meta = document.querySelector<HTMLMetaElement>(
      'meta[name="theme-color"]',
    );
    const prevMeta = meta?.getAttribute("content") ?? null;
    meta?.setAttribute("content", dark ? "#0a0b10" : "#f5f5f7");
    document.documentElement.style.colorScheme = dark ? "dark" : "light";
    document.body.style.backgroundColor = dark ? "#0a0b10" : "#f5f5f7";
    return () => {
      if (meta && prevMeta) meta.setAttribute("content", prevMeta);
      document.documentElement.style.colorScheme = "";
      document.body.style.backgroundColor = "";
    };
  }, [dark]);

  // Bottom dock: slides away while scrolling down, comes back on scroll up,
  // near the top or bottom of the page, and on every navigation.
  useEffect(() => {
    setDockHidden(false);
  }, [pathname]);
  useEffect(() => {
    let last = window.scrollY;
    let ticking = false;
    const onScroll = () => {
      if (ticking) return;
      ticking = true;
      window.requestAnimationFrame(() => {
        const y = window.scrollY;
        const max = document.documentElement.scrollHeight - window.innerHeight;
        const dy = y - last;
        if (y < 80 || y > max - 24) setDockHidden(false);
        else if (dy > 10) setDockHidden(true);
        else if (dy < -10) setDockHidden(false);
        if (Math.abs(dy) > 10 || y < 80) last = y;
        ticking = false;
      });
    };
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);

  useEffect(() => {
    let active = true;
    aff<{ partner: AffiliatePartner }>("/me")
      .then((res) => {
        if (active) {
          setPartner(res.partner);
          setLoading(false);
        }
      })
      .catch(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [pathname, refreshKey]);

  useEffect(() => {
    refreshingRef.current = refreshing;
  }, [refreshing]);

  useEffect(() => {
    const getScrollTop = () =>
      window.scrollY ||
      document.documentElement.scrollTop ||
      document.body.scrollTop ||
      0;

    const triggerRefresh = () => {
      if (refreshingRef.current) return;
      refreshingRef.current = true;
      setRefreshing(true);
      setRefreshKey((k) => k + 1);
      router.refresh();
      window.setTimeout(() => {
        refreshingRef.current = false;
        setRefreshing(false);
      }, 950);
    };

    const startPull = (clientY: number, target: EventTarget | null) => {
      if (getScrollTop() > 2 || refreshingRef.current) {
        pullStartY.current = null;
        return;
      }
      if (
        target instanceof HTMLElement &&
        target.closest("input, textarea, select, [data-no-ptr]")
      ) {
        pullStartY.current = null;
        return;
      }
      pullStartY.current = clientY;
      pullDistRef.current = 0;
    };

    const movePull = (clientY: number, e: Event) => {
      if (pullStartY.current === null || refreshingRef.current) return;
      if (getScrollTop() > 2) {
        pullStartY.current = null;
        pullDistRef.current = 0;
        setPullDist(0);
        return;
      }
      const delta = clientY - pullStartY.current;
      if (delta > 6) {
        const dist = Math.min((delta - 6) * 0.65, 84);
        pullDistRef.current = dist;
        setPullDist(dist);
        if (e.cancelable) e.preventDefault();
      } else {
        pullDistRef.current = 0;
        setPullDist(0);
      }
    };

    const endPull = () => {
      if (pullDistRef.current >= PULL_THRESHOLD && !refreshingRef.current) {
        triggerRefresh();
      }
      pullStartY.current = null;
      pullDistRef.current = 0;
      setPullDist(0);
    };

    const onTouchStart = (e: TouchEvent) => {
      if (e.touches.length === 1) startPull(e.touches[0].clientY, e.target);
    };
    const onTouchMove = (e: TouchEvent) => {
      if (e.touches.length === 1) movePull(e.touches[0].clientY, e);
    };
    const onPointerDown = (e: PointerEvent) => {
      if (
        e.pointerType === "touch" ||
        (e.pointerType === "mouse" &&
          e.button === 0 &&
          window.innerWidth < 1024)
      ) {
        startPull(e.clientY, e.target);
      }
    };
    const onPointerMove = (e: PointerEvent) => {
      if (
        e.pointerType === "touch" ||
        (e.pointerType === "mouse" &&
          e.buttons === 1 &&
          window.innerWidth < 1024)
      ) {
        movePull(e.clientY, e);
      }
    };

    window.addEventListener("touchstart", onTouchStart, { passive: true });
    window.addEventListener("touchmove", onTouchMove, { passive: false });
    window.addEventListener("touchend", endPull, { passive: true });
    window.addEventListener("touchcancel", endPull, { passive: true });
    window.addEventListener("pointerdown", onPointerDown, { passive: true });
    window.addEventListener("pointermove", onPointerMove, { passive: false });
    window.addEventListener("pointerup", endPull, { passive: true });
    window.addEventListener("pointercancel", endPull, { passive: true });
    return () => {
      window.removeEventListener("touchstart", onTouchStart);
      window.removeEventListener("touchmove", onTouchMove);
      window.removeEventListener("touchend", endPull);
      window.removeEventListener("touchcancel", endPull);
      window.removeEventListener("pointerdown", onPointerDown);
      window.removeEventListener("pointermove", onPointerMove);
      window.removeEventListener("pointerup", endPull);
      window.removeEventListener("pointercancel", endPull);
    };
  }, [router]);

  async function handleLogout() {
    try {
      await aff("/auth/logout", { method: "POST" });
    } finally {
      router.replace("/affiliate/login");
    }
  }

  function copyCode() {
    if (!partner) return;
    navigator.clipboard?.writeText(partner.referral_code);
    setCopied(true);
    setTimeout(() => setCopied(false), 1800);
  }

  const activeItem = NAV_ITEMS.find(
    (n) => pathname === n.href || pathname.startsWith(`${n.href}/`),
  );
  const initials = (partner?.full_name || partner?.email || "?")
    .split(/\s+/)
    .map((w) => w[0])
    .join("")
    .slice(0, 2)
    .toUpperCase();

  if (loading) {
    return (
      <div
        data-affiliate-theme={dark ? "dark" : "light"}
        className="flex min-h-screen items-center justify-center text-[13px] text-slate-500"
      >
        <Loader2 className="mr-2 h-4 w-4 animate-spin text-brand-500" />
        Memuat portal affiliate…
      </div>
    );
  }

  const sidebar = (
    <>
      {/* Window chrome: traffic lights + app identity */}
      <div className="px-4 pt-4 pb-3">
        <div className="mb-4 hidden items-center gap-2 lg:flex" aria-hidden>
          <span className="h-3 w-3 rounded-full bg-[#ff5f57] shadow-[inset_0_0_0_0.5px_rgba(0,0,0,0.12)]" />
          <span className="h-3 w-3 rounded-full bg-[#febc2e] shadow-[inset_0_0_0_0.5px_rgba(0,0,0,0.12)]" />
          <span className="h-3 w-3 rounded-full bg-[#28c840] shadow-[inset_0_0_0_0.5px_rgba(0,0,0,0.12)]" />
        </div>
        <div className="flex items-center justify-between gap-2">
          <Link
            href="/affiliate/dashboard"
            className="flex min-w-0 items-center gap-2.5"
            onClick={() => setOpen(false)}
          >
            <ProvioAppIcon
              className="h-8 w-8 shrink-0 rounded-[9px] shadow-sm"
              priority
            />
            <div className="min-w-0 leading-tight">
              <p className="text-[14px] font-semibold tracking-[-0.01em] text-slate-900">
                PROViO
              </p>
              <p className="text-[11.5px] text-slate-500">Affiliate Portal</p>
            </div>
          </Link>
          <button
            type="button"
            onClick={() => setOpen(false)}
            aria-label="Tutup menu"
            className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-slate-100 text-slate-500 lg:hidden"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      </div>

      {partner && (
        <div className="mx-3 mb-3 rounded-xl border border-slate-200 bg-white p-3 shadow-sm">
          <p className="text-[11px] font-medium text-slate-500">
            Kode referral
          </p>
          <div className="mt-0.5 flex items-center justify-between gap-2">
            <span className="truncate font-mono text-[14px] font-semibold tracking-wide text-slate-900">
              {partner.referral_code}
            </span>
            <button
              type="button"
              onClick={copyCode}
              title="Salin kode"
              className="inline-flex shrink-0 items-center gap-1 rounded-md px-1.5 py-0.5 text-[11.5px] font-medium text-brand-500 transition hover:bg-brand-50"
            >
              {copied ? (
                <Check className="h-3.5 w-3.5" />
              ) : (
                <Copy className="h-3.5 w-3.5" />
              )}
              {copied ? "Disalin" : "Salin"}
            </button>
          </div>
          <p className="mt-1 text-[11.5px] text-slate-500">
            Komisi{" "}
            <span className="font-semibold text-slate-700">
              {partner.commission_pct}%
            </span>{" "}
            per transaksi
          </p>
        </div>
      )}

      <nav
        className="flex-1 overflow-y-auto px-2.5"
        aria-label="Navigasi affiliate"
      >
        <p className="px-2.5 pt-1 pb-1.5 text-[11px] font-semibold text-slate-400">
          Portal
        </p>
        <ul className="space-y-0.5">
          {NAV_ITEMS.map(({ href, label, icon: Icon }) => {
            const active = pathname === href || pathname.startsWith(`${href}/`);
            return (
              <li key={href}>
                <Link
                  href={href}
                  onClick={() => setOpen(false)}
                  aria-current={active ? "page" : undefined}
                  className={`flex h-8 items-center gap-2.5 rounded-md px-2.5 text-[13px] transition-colors ${
                    active
                      ? "bg-brand-500 font-medium text-white"
                      : "text-slate-700 hover:bg-slate-100"
                  }`}
                >
                  <Icon
                    className={`h-[15px] w-[15px] shrink-0 ${active ? "text-white" : "text-brand-500"}`}
                    strokeWidth={2}
                  />
                  {label}
                </Link>
              </li>
            );
          })}
        </ul>
      </nav>

      <div className="space-y-2 border-t border-slate-200 p-3">
        {/* Install the portal as its own app (PWA); hidden once installed. */}
        <InstallAppItem
          label={t("Pasang aplikasi Affiliate", "Install Affiliate app")}
          buttonClassName="flex h-8 w-full items-center gap-2.5 rounded-md px-2.5 text-left text-[13px] text-slate-700 transition hover:bg-slate-100"
          hintClassName="px-2.5 pb-1 text-[11.5px] leading-relaxed text-slate-500"
          manualFallback
        />
        {/* Appearance: macOS-style segmented control */}
        <div
          className="grid grid-cols-2 rounded-lg bg-slate-100 p-0.5 text-[12px] font-medium"
          role="radiogroup"
          aria-label="Tampilan"
        >
          {[
            { v: false, label: "Terang", Icon: Sun },
            { v: true, label: "Gelap", Icon: Moon },
          ].map(({ v, label, Icon }) => (
            <button
              key={label}
              type="button"
              role="radio"
              aria-checked={dark === v}
              onClick={() => dark !== v && toggleTheme()}
              className={`flex h-7 items-center justify-center gap-1.5 rounded-md transition ${
                dark === v
                  ? "bg-white text-slate-900 shadow-sm"
                  : "text-slate-500 hover:text-slate-700"
              }`}
            >
              <Icon className="h-3.5 w-3.5" />
              {label}
            </button>
          ))}
        </div>
        {partner && (
          <div className="flex items-center gap-2.5 rounded-lg px-1.5 py-1">
            <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-gradient-to-br from-[#5ac8fa] to-[#007aff] text-[12px] font-semibold text-white">
              {initials}
            </span>
            <div className="min-w-0 flex-1">
              <p className="truncate text-[12.5px] font-medium text-slate-900">
                {partner.full_name}
              </p>
              <p className="truncate text-[11px] text-slate-500">
                {partner.email}
              </p>
            </div>
            <button
              type="button"
              onClick={handleLogout}
              title="Keluar"
              aria-label="Keluar"
              className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md text-[#ff3b30] transition hover:bg-rose-50"
            >
              <LogOut className="h-4 w-4" />
            </button>
          </div>
        )}
      </div>
    </>
  );

  return (
    <div
      data-affiliate-theme={dark ? "dark" : "light"}
      className="flex min-h-screen overscroll-y-contain bg-slate-50 text-slate-900 transition-colors duration-200"
    >
      {/* Desktop sidebar (translucent, like a macOS source list) */}
      <aside className="aff-vibrancy sticky top-0 hidden h-screen w-[248px] shrink-0 flex-col border-r border-slate-200 lg:flex">
        {sidebar}
      </aside>

      {/* Mobile sheet */}
      {open && (
        <div className="fixed inset-0 z-40 lg:hidden">
          <div
            className="absolute inset-0 bg-black/30"
            onClick={() => setOpen(false)}
          />
          <aside className="aff-vibrancy relative flex h-full w-[82vw] max-w-[300px] flex-col border-r border-slate-200 shadow-2xl">
            {sidebar}
          </aside>
        </div>
      )}

      <div className="flex min-w-0 flex-1 flex-col">
        {/* Toolbar */}
        <header className="aff-toolbar sticky top-0 z-20 flex h-12 items-center gap-2 border-b border-slate-200 px-3 sm:px-5">
          <button
            type="button"
            onClick={() => setOpen(true)}
            aria-label="Buka menu"
            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md text-slate-600 transition hover:bg-slate-100 lg:hidden"
          >
            <Menu className="h-[18px] w-[18px]" />
          </button>
          <p className="min-w-0 flex-1 truncate text-center text-[14px] font-semibold tracking-[-0.01em] text-slate-900 lg:text-left">
            {activeItem?.label ?? "Affiliate"}
          </p>
          <button
            type="button"
            onClick={toggleTheme}
            aria-label={dark ? "Mode terang" : "Mode gelap"}
            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md text-slate-600 transition hover:bg-slate-100 lg:hidden"
          >
            {dark ? (
              <Sun className="h-[17px] w-[17px]" />
            ) : (
              <Moon className="h-[17px] w-[17px]" />
            )}
          </button>
        </header>

        <main className="mx-auto w-full max-w-6xl min-w-0 flex-1 px-4 pt-5 pb-[calc(7.5rem+env(safe-area-inset-bottom))] sm:px-6 lg:px-8 lg:pt-7 lg:pb-10">
          {(pullDist > 0 || refreshing) && (
            <div className="pointer-events-none fixed inset-x-0 top-14 z-50 flex justify-center lg:top-3">
              <span className="aff-toolbar inline-flex items-center gap-2 rounded-full border border-slate-200 px-3.5 py-1.5 text-[12px] font-medium text-slate-700 shadow-lg">
                {refreshing ? (
                  <Loader2 className="h-3.5 w-3.5 animate-spin text-brand-500" />
                ) : (
                  <RefreshCw
                    className="h-3.5 w-3.5 text-brand-500"
                    style={{
                      transform: `rotate(${Math.min(pullDist * 4.5, 280)}deg)`,
                    }}
                  />
                )}
                {refreshing
                  ? "Memperbarui…"
                  : pullDist >= PULL_THRESHOLD
                    ? "Lepaskan untuk refresh"
                    : "Tarik untuk refresh"}
              </span>
            </div>
          )}
          <div
            key={refreshKey}
            className="transition-transform duration-150"
            style={
              pullDist > 0
                ? { transform: `translateY(${pullDist * 0.45}px)` }
                : undefined
            }
          >
            {/* Phones, not installed yet: invite to install the portal. */}
            <MobileInstallBanner
              storageKey="provio-aff-install-dismissed"
              tone="light"
              icon={<BadgePercent className="h-5 w-5" />}
              title={t("Pasang PROViO Affiliate di HP", "Install PROViO Affiliate on your phone")}
              body={t(
                "Cek referral, komisi, dan pencairan langsung dari layar utama.",
                "Check referrals, commissions, and payouts straight from your home screen.",
              )}
              installLabel={t("Pasang sekarang", "Install now")}
            />
            {children}
          </div>
        </main>

        {/* Mobile floating dock: glass pill, raised Home button in the centre */}
        <div
          className="aff-dock-wrap pointer-events-none fixed inset-x-0 bottom-0 z-30 px-3 pb-[calc(env(safe-area-inset-bottom)+10px)] lg:hidden"
          data-hidden={dockHidden && !open ? "true" : "false"}
        >
          <nav
            aria-label="Navigasi bawah"
            className="aff-dock pointer-events-auto relative mx-auto grid h-[66px] max-w-[440px] grid-cols-5 items-stretch rounded-[26px] px-1.5"
          >
            {MOBILE_BOTTOM_ITEMS.map(
              ({ href, shortLabel, icon: Icon }, idx) => {
                const active =
                  pathname === href || pathname.startsWith(`${href}/`);
                const center = idx === 2;
                return (
                  <Link
                    key={href}
                    href={href}
                    aria-current={active ? "page" : undefined}
                    className={`aff-dock-item relative flex flex-col items-center gap-1 ${center ? "justify-end pb-2" : "justify-center"}`}
                  >
                    {center ? (
                      <span
                        className="aff-dock-fab flex h-14 w-14 items-center justify-center rounded-full text-white"
                        data-active={active ? "true" : "false"}
                      >
                        <Icon className="h-6 w-6" strokeWidth={2.2} />
                      </span>
                    ) : (
                      <span className="aff-dock-pill flex h-8 w-12 items-center justify-center rounded-full">
                        <Icon
                          className="h-[21px] w-[21px]"
                          strokeWidth={active ? 2.3 : 1.9}
                        />
                      </span>
                    )}
                    <span className="text-[10.5px] leading-none font-semibold tracking-[-0.01em]">
                      {shortLabel}
                    </span>
                  </Link>
                );
              },
            )}
          </nav>
        </div>
      </div>
    </div>
  );
}
