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

const NAV_ITEMS = [
  { href: "/affiliate/dashboard", label: "Dashboard", shortLabel: "Home", icon: LayoutDashboard },
  { href: "/affiliate/referrals", label: "Referral", shortLabel: "Referral", icon: Users },
  { href: "/affiliate/commissions", label: "Komisi", shortLabel: "Komisi", icon: BadgePercent },
  { href: "/affiliate/payouts", label: "Pencairan", shortLabel: "Tarik", icon: Wallet },
  { href: "/affiliate/profile", label: "Profil & Bank", shortLabel: "Profil", icon: User },
  { href: "/affiliate/help", label: "Bantuan", shortLabel: "Bantuan", icon: HelpCircle },
];

const MOBILE_BOTTOM_ITEMS = [
  NAV_ITEMS[1], // Referral
  NAV_ITEMS[2], // Komisi
  NAV_ITEMS[0], // Home (center)
  NAV_ITEMS[3], // Tarik
  NAV_ITEMS[4], // Profil
];

export function AffiliateShell({ children }: { children: React.ReactNode }) {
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
      if (e.pointerType === "touch" || (e.pointerType === "mouse" && e.button === 0 && window.innerWidth < 1024)) {
        startPull(e.clientY, e.target);
      }
    };
    const onPointerMove = (e: PointerEvent) => {
      if (e.pointerType === "touch" || (e.pointerType === "mouse" && e.buttons === 1 && window.innerWidth < 1024)) {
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

  if (loading) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-slate-50 text-sm text-slate-500">
        Memuat portal affiliate...
      </div>
    );
  }

  return (
    <div
      data-affiliate-theme={dark ? "dark" : "light"}
      className="flex min-h-screen overscroll-y-contain bg-slate-50 text-slate-900 transition-colors duration-200"
    >
      {/* Mobile overlay */}
      {open && (
        <div
          className="fixed inset-0 z-30 bg-slate-900/40 lg:hidden"
          onClick={() => setOpen(false)}
        />
      )}

      {/* Sidebar */}
      <aside
        className={`fixed inset-y-0 left-0 z-40 flex w-64 flex-col border-r border-slate-200 bg-white transition-transform lg:static lg:translate-x-0 ${
          open ? "translate-x-0" : "-translate-x-full"
        }`}
      >
        <div className="flex h-16 items-center justify-between gap-2 border-b border-slate-100 px-4">
          <Link href="/affiliate/dashboard" className="group flex min-w-0 items-center gap-2.5">
            <ProvioAppIcon className="h-8 w-8 shrink-0 transition-transform group-hover:scale-105 sm:h-9 sm:w-9" priority />
            <div className="flex min-w-0 flex-col">
              <div className="text-[15px] font-extrabold leading-none tracking-tight text-slate-900">
                PROViO
              </div>
              <span className="mt-1 inline-flex w-fit items-center gap-1 whitespace-nowrap rounded-full border border-indigo-200/80 bg-gradient-to-r from-indigo-50 via-violet-50 to-indigo-50 px-2 py-0.5 text-[9.5px] font-bold uppercase tracking-[0.11em] text-indigo-700 shadow-sm shadow-indigo-100">
                <span className="h-1.5 w-1.5 shrink-0 rounded-full bg-gradient-to-r from-indigo-500 to-violet-500" />
                Affiliate Portal
              </span>
            </div>
          </Link>
          <button
            type="button"
            onClick={() => setOpen(false)}
            aria-label="Tutup menu"
            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-slate-400 hover:bg-slate-100 lg:hidden"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        {partner && (
          <div className="mx-3 mt-4 rounded-xl border border-indigo-100 bg-indigo-50/70 p-3">
            <div className="text-[11px] font-medium text-indigo-700">Kode Referral Anda</div>
            <div className="mt-1 flex items-center justify-between gap-2">
              <span className="font-mono text-sm font-bold text-indigo-950">
                {partner.referral_code}
              </span>
              <button
                onClick={copyCode}
                title="Salin kode"
                className="inline-flex items-center gap-1 rounded-md bg-white px-2 py-1 text-[11px] font-medium text-indigo-700 shadow-sm hover:bg-indigo-100"
              >
                {copied ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
                {copied ? "Disalin" : "Salin"}
              </button>
            </div>
            <div className="mt-1.5 text-[11px] text-indigo-700/80">
              Komisi: <span className="font-semibold">{partner.commission_pct}%</span>
            </div>
          </div>
        )}

        <nav className="mt-4 flex-1 space-y-1 px-3">
          {NAV_ITEMS.map(({ href, label, icon: Icon }) => {
            const active = pathname === href || pathname.startsWith(`${href}/`);
            return (
              <Link
                key={href}
                href={href}
                onClick={() => setOpen(false)}
                className={`flex items-center gap-3 rounded-lg px-3 py-2.5 text-sm font-medium transition ${
                  active
                    ? "bg-indigo-600 text-white shadow-sm"
                    : "text-slate-600 hover:bg-slate-100 hover:text-slate-900"
                }`}
              >
                <Icon className="h-4 w-4 shrink-0" />
                {label}
              </Link>
            );
          })}
        </nav>

        <div className="border-t border-slate-100 p-3">
          <button
            type="button"
            onClick={toggleTheme}
            className="mb-2 flex w-full items-center justify-between rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-xs font-medium text-slate-700 transition hover:bg-slate-100"
          >
            <span className="flex items-center gap-2">
              {dark ? <Sun className="h-4 w-4 text-amber-400" /> : <Moon className="h-4 w-4 text-indigo-500" />}
              {dark ? "Mode Terang" : "Mode Gelap"}
            </span>
            <span
              className={`relative inline-flex h-4 w-7 items-center rounded-full transition-colors ${
                dark ? "bg-indigo-500" : "bg-slate-300"
              }`}
            >
              <span
                className={`inline-block h-3 w-3 transform rounded-full bg-white transition-transform ${
                  dark ? "translate-x-3.5" : "translate-x-0.5"
                }`}
              />
            </span>
          </button>
          {partner && (
            <div className="mb-2 px-2">
              <div className="truncate text-xs font-semibold text-slate-900">
                {partner.full_name}
              </div>
              <div className="truncate text-[11px] text-slate-500">{partner.email}</div>
            </div>
          )}
          <button
            onClick={handleLogout}
            className="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium text-rose-600 transition hover:bg-rose-50"
          >
            <LogOut className="h-4 w-4" />
            Keluar
          </button>
        </div>
      </aside>

      {/* Main */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex h-14 items-center justify-between border-b border-slate-200 bg-white/95 px-3 backdrop-blur lg:hidden">
          <button
            type="button"
            onClick={() => setOpen(true)}
            aria-label="Buka menu"
            className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-slate-200/80 bg-slate-50 text-slate-700 shadow-xs transition hover:border-indigo-200 hover:bg-indigo-50 hover:text-indigo-700 active:scale-95"
          >
            <Menu className="h-[18px] w-[18px]" strokeWidth={2.2} />
          </button>
          <Link href="/affiliate/dashboard" className="flex min-w-0 items-center gap-2">
            <ProvioAppIcon className="h-7 w-7 shrink-0" priority />
            <div className="flex min-w-0 items-center gap-1.5">
              <span className="text-[15px] font-extrabold leading-none tracking-tight text-slate-900">
                PROViO
              </span>
              <span className="inline-flex items-center gap-1 whitespace-nowrap rounded-full border border-indigo-200/80 bg-gradient-to-r from-indigo-50 via-violet-50 to-indigo-50 px-2 py-0.5 text-[9.5px] font-bold uppercase tracking-[0.09em] text-indigo-700">
                <span className="h-1.5 w-1.5 shrink-0 rounded-full bg-gradient-to-r from-indigo-500 to-violet-500" />
                Affiliate Portal
              </span>
            </div>
          </Link>
          <button
            type="button"
            onClick={toggleTheme}
            aria-label={dark ? "Aktifkan mode terang" : "Aktifkan mode gelap"}
            className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-slate-200/80 bg-slate-50 text-slate-700 shadow-xs transition hover:border-indigo-200 hover:bg-indigo-50 active:scale-95"
          >
            {dark ? <Sun className="h-[17px] w-[17px] text-amber-400" strokeWidth={2.2} /> : <Moon className="h-[17px] w-[17px] text-indigo-600" strokeWidth={2.1} />}
          </button>
        </header>

        <main className="mx-auto w-full max-w-6xl flex-1 p-3.5 pb-24 sm:p-6 lg:p-8 lg:pb-8">
          {(pullDist > 0 || refreshing) && (
            <>
              {refreshing && (
                <div className="fixed inset-x-0 top-14 z-50 h-0.5 overflow-hidden bg-blue-100 lg:top-0">
                  <div className="provio-skeleton-hero h-full w-full bg-gradient-to-r from-[#0B2A6B] via-[#1D63DC] to-sky-400" />
                </div>
              )}
              <div className="pointer-events-none fixed inset-x-0 top-16 z-50 flex justify-center lg:top-3">
                <span className="inline-flex items-center gap-2 rounded-full border border-blue-400/40 bg-gradient-to-r from-[#0B2A6B] via-[#1342A3] to-[#1D63DC] px-4 py-2 text-xs font-semibold text-white shadow-xl shadow-blue-950/30">
                  {refreshing ? (
                    <Loader2 className="h-4 w-4 animate-spin text-sky-200" />
                  ) : (
                    <RefreshCw
                      className="h-4 w-4 text-sky-200"
                      style={{ transform: `rotate(${Math.min(pullDist * 4.5, 280)}deg)` }}
                    />
                  )}
                  {refreshing
                    ? "Memperbarui data..."
                    : pullDist >= PULL_THRESHOLD
                      ? "Lepaskan untuk refresh"
                      : "Tarik ke bawah untuk refresh"}
                </span>
              </div>
            </>
          )}
          <div
            key={refreshKey}
            className="transition-transform duration-150"
            style={
              pullDist > 0 ? { transform: `translateY(${pullDist * 0.45}px)` } : undefined
            }
          >
            {children}
          </div>
        </main>

        {/* Mobile bottom navigation — docked flush to bottom */}
        <nav className="fixed inset-x-0 bottom-0 z-20 grid grid-cols-5 items-end border-t border-slate-200/90 bg-white/95 px-1 pt-1.5 pb-[max(0.5rem,env(safe-area-inset-bottom))] shadow-[0_-6px_24px_-8px_rgba(15,23,42,0.12)] backdrop-blur-md lg:hidden">
          {MOBILE_BOTTOM_ITEMS.map(({ href, shortLabel, icon: Icon }) => {
            const active = pathname === href || pathname.startsWith(`${href}/`);
            const isCenter = href === "/affiliate/dashboard";
            return (
              <Link
                key={href}
                href={href}
                className={`group flex flex-col items-center justify-center gap-0.5 py-0.5 text-[10px] font-semibold transition active:scale-95 ${
                  active ? "text-[#1342A3]" : "text-slate-500"
                }`}
              >
                {isCenter ? (
                  <span
                    className={`-mt-6 flex h-12 w-12 items-center justify-center rounded-full border-[3px] border-white shadow-lg transition-transform group-hover:scale-105 ${
                      active
                        ? "bg-gradient-to-br from-[#0B2A6B] via-[#1342A3] to-[#1D63DC] text-white shadow-blue-900/35 ring-2 ring-blue-200/80"
                        : "bg-gradient-to-br from-slate-700 to-slate-900 text-white shadow-slate-900/25"
                    }`}
                  >
                    <Icon className="h-5 w-5" strokeWidth={active ? 2.4 : 2} />
                  </span>
                ) : (
                  <span
                    className={`relative flex h-8 w-11 items-center justify-center rounded-xl transition ${
                      active
                        ? "bg-gradient-to-br from-blue-50 to-indigo-100/80 text-[#1342A3] shadow-xs ring-1 ring-blue-200/70"
                        : "text-slate-500 group-hover:bg-slate-100"
                    }`}
                  >
                    <Icon className="h-[18px] w-[18px]" strokeWidth={active ? 2.35 : 1.85} />
                    {active && (
                      <span className="absolute -bottom-0.5 h-1 w-4 rounded-full bg-[#1342A3]" />
                    )}
                  </span>
                )}
                <span className={`truncate ${active ? "font-bold" : "font-medium"}`}>
                  {shortLabel}
                </span>
              </Link>
            );
          })}
        </nav>
      </div>
    </div>
  );
}
