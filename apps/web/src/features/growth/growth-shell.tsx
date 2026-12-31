"use client";

import {
  Boxes,
  CalendarDays,
  Calculator,
  CheckCircle2,
  ClipboardCheck,
  Coins,
  History,
  LayoutDashboard,
  LineChart,
  ListTodo,
  Megaphone,
  Moon,
  Percent,
  Rocket,
  Settings,
  ShoppingBag,
  SlidersHorizontal,
  Sparkles,
  Store,
  Sun,
  Target,
  TicketPercent,
  TrendingUp,
} from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { createContext, useContext, useEffect, useState } from "react";
import { MobilePageHero, useMobileHeroChips } from "@/components/enterprise/mobile-page-hero";
import { usePageMeta } from "@/components/layout/page-meta-context";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { translateUI, useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

type GrowthTheme = "light" | "dark";

type GrowthUIContextValue = {
  theme: GrowthTheme;
  isDark: boolean;
  toggleTheme: () => void;
  periodDays: number;
  setPeriodDays: (d: number) => void;
  storeQueryParam: string;
  activeStoreLabel: string;
};

const GrowthUIContext = createContext<GrowthUIContextValue>({
  theme: "light",
  isDark: false,
  toggleTheme: () => {},
  periodDays: 30,
  setPeriodDays: () => {},
  storeQueryParam: "",
  activeStoreLabel: "Semua Store",
});

export function useGrowthUI() {
  return useContext(GrowthUIContext);
}

const GROWTH_TABS = [
  { href: "/growth", label: "Overview", icon: LayoutDashboard, exact: true },
  { href: "/growth/sales-analysis", label: "Sales Analysis", icon: LineChart },
  { href: "/growth/adengine", label: "AdEngine Overview", icon: Megaphone, exact: true },
  { href: "/growth/adengine/funnel", label: "Marketing Funnel", icon: Target },
  { href: "/growth/adengine/cost-per-sale", label: "Cost per Sale", icon: Percent },
  { href: "/growth/ad-cost", label: "Ad Cost", icon: Coins },
  { href: "/growth/shopee-ads", label: "Shopee Ads", icon: Megaphone },
  { href: "/growth/boost", label: "Product Boost", icon: Rocket },
  { href: "/growth/promotions", label: "Promotion Engine", icon: TicketPercent },
  { href: "/growth/recommendations", label: "Recommendations & Approvals", icon: Sparkles },
  { href: "/growth/profit-optimization", label: "Profit Optimization", icon: TrendingUp },
  { href: "/growth/calculator", label: "Profit Calculator", icon: Calculator },
  { href: "/growth/review-tasks", label: "Campaign Recovery", icon: ListTodo },
  { href: "/growth/rules", label: "Automation Rules", icon: SlidersHorizontal },
  { href: "/growth/executions", label: "Execution History", icon: History },
  { href: "/growth/settings", label: "Settings", icon: Settings },
];

function GrowthMobileHero({ title, periodDays }: { title: string; periodDays: number | null }) {
  const { t } = useLocale();
  const meta = usePageMeta();
  const chips = useMobileHeroChips({ store: true });
  if (periodDays !== null) {
    chips.unshift({ icon: CalendarDays, label: t("{n} hari terakhir", "Last {n} days", { n: periodDays }) });
  }
  return (
    <MobilePageHero
      eyebrow={meta?.workspaceName}
      title={meta?.exact ? meta.title : title}
      icon={meta?.icon}
      chips={chips}
    />
  );
}

export function GrowthShell({
  title,
  subtitle,
  actions,
  hidePeriod = false,
  children,
}: {
  title: string;
  subtitle: string;
  actions?: React.ReactNode;
  /** For pages whose figures do not follow the analysis period. */
  hidePeriod?: boolean;
  children: React.ReactNode;
}) {
  const { locale, tr } = useLocale();
  const pathname = usePathname();
  const { selectedStoreScope, activeStore, visibleStores, canViewAllStores } = useSellerStores();
  const [theme, setTheme] = useState<GrowthTheme>("light");
  const [periodDays, setPeriodDays] = useState<number>(30);

  useEffect(() => {
    const saved = window.localStorage.getItem("provio.growth.theme");
    if (saved === "dark" || saved === "light") {
      setTheme(saved);
    }
    const savedDays = Number(window.localStorage.getItem("provio.growth.days"));
    if ([7, 14, 30, 60, 90].includes(savedDays)) {
      setPeriodDays(savedDays);
    }
  }, []);

  function toggleTheme() {
    const next: GrowthTheme = theme === "light" ? "dark" : "light";
    setTheme(next);
    window.localStorage.setItem("provio.growth.theme", next);
  }

  function updateDays(d: number) {
    setPeriodDays(d);
    window.localStorage.setItem("provio.growth.days", String(d));
  }

  const isDark = theme === "dark";
  const storeQueryParam =
    selectedStoreScope === "NONE"
      ? "00000000-0000-0000-0000-000000000000"
      : selectedStoreScope && selectedStoreScope !== "ALL" && selectedStoreScope !== "ALL_STORES"
        ? activeStore?.id || selectedStoreScope
        : "";
  const activeStoreLabel =
    selectedStoreScope === "NONE"
      ? tr("growth.noStoreAccess")
      : storeQueryParam && activeStore
        ? `${activeStore.storeName} (${activeStore.storeCode})`
        : !canViewAllStores
          ? tr("growth.allAllowedStores", { count: visibleStores.length })
          : tr("growth.allStores");

  return (
    <GrowthUIContext.Provider
      value={{
        theme,
        isDark,
        toggleTheme,
        periodDays,
        setPeriodDays: updateDays,
        storeQueryParam,
        activeStoreLabel,
      }}
    >
      {/* Phones: standard blue title banner (same as every menu) */}
      <GrowthMobileHero title={translateUI(title, locale)} periodDays={hidePeriod ? null : periodDays} />
      <div
        className={cn(
          "rounded-3xl border p-4 transition-colors max-sm:mt-3 sm:p-6",
          isDark
            ? "border-slate-800 bg-[#0B1120] text-slate-100 shadow-2xl"
            : "border-blue-100/80 bg-white text-[#1D1D1F] shadow-sm",
        )}
      >
        {/* Top Enterprise Header */}
        <div className="flex flex-col justify-between gap-4 border-b pb-4 lg:flex-row lg:items-center"
             style={{ borderColor: isDark ? "rgba(148,163,184,0.14)" : "rgba(15,23,42,0.07)" }}>
          <div className="max-sm:sr-only">
            <div className="mb-1.5 flex flex-wrap items-center gap-2">
              <span
                className={cn(
                  "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-[11px] font-semibold tracking-wide",
                  isDark
                    ? "border-blue-500/30 bg-blue-500/15 text-blue-300"
                    : "border-blue-200 bg-blue-50 text-[#0066CC]",
                )}
              >
                <Megaphone className="h-3 w-3" />
                {tr("growth.badgeGrowth")}
              </span>
              <span
                className={cn(
                  "inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11px] font-medium",
                  isDark
                    ? "border-slate-700 bg-slate-800/80 text-slate-300"
                    : "border-slate-200 bg-slate-50 text-slate-600",
                )}
              >
                <Store className="h-3 w-3 text-[#007AFF]" />
                {activeStoreLabel}
              </span>
              <span
                className={cn(
                  "hidden items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11px] font-medium sm:inline-flex",
                  isDark
                    ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-300"
                    : "border-emerald-200 bg-emerald-50 text-emerald-700",
                )}
              >
                <CheckCircle2 className="h-3 w-3" />
                {tr("growth.badgeWorkflow")}
              </span>
            </div>
            <h1 className={cn("text-[22px] font-bold tracking-[-0.02em] sm:text-[25px]", isDark ? "text-white" : "text-[#0F172A]")}>
              {translateUI(title, locale)}
            </h1>
            <p className={cn("mt-0.5 max-w-3xl text-[13px]", isDark ? "text-slate-400" : "text-slate-500")}>
              {translateUI(subtitle, locale)}
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {/* Analysis Period Switcher */}
            {!hidePeriod && (
              <div
                className={cn(
                  "inline-flex items-center rounded-xl border p-0.5 text-[12px] font-medium",
                  isDark ? "border-slate-800 bg-slate-900" : "border-slate-200 bg-slate-50",
                )}
              >
                {[7, 14, 30, 60, 90].map((d) => (
                  <button
                    key={d}
                    type="button"
                    onClick={() => updateDays(d)}
                    className={cn(
                      "rounded-lg px-2.5 py-1 transition",
                      periodDays === d
                        ? "bg-[#007AFF] font-semibold text-white shadow-xs"
                        : isDark
                          ? "text-slate-400 hover:text-white"
                          : "text-slate-600 hover:text-slate-900",
                    )}
                  >
                    {tr("growth.daySuffix", { days: d })}
                  </button>
                ))}
              </div>
            )}

            {/* Light / Dark Mode Switcher */}
            <button
              type="button"
              onClick={toggleTheme}
              title={isDark ? "Beralih ke Light Mode" : "Beralih ke Dark Mode"}
              className={cn(
                "inline-flex h-8.5 items-center gap-1.5 rounded-xl border px-3 text-[12px] font-medium transition",
                isDark
                  ? "border-slate-700 bg-slate-800/90 text-slate-200 hover:bg-slate-800"
                  : "border-slate-200 bg-white text-slate-700 hover:bg-slate-50",
              )}
            >
              {isDark ? <Sun className="h-3.5 w-3.5 text-amber-400" /> : <Moon className="h-3.5 w-3.5 text-[#007AFF]" />}
              <span>{isDark ? "Light" : "Dark"}</span>
            </button>

            {actions}
          </div>
        </div>

        {/* Horizontal Module Sub-Navigation */}
        <nav
          aria-label={tr("growth.menuAriaLabel")}
          className="mt-3 flex items-center gap-1 overflow-x-auto pb-2"
        >
          {GROWTH_TABS.map((tab) => {
            const Icon = tab.icon;
            const active = tab.exact ? pathname === tab.href : pathname === tab.href || pathname.startsWith(tab.href + "/");
            const navKey = `nav.${tab.href}`;
            const navLabel = tr(navKey);
            return (
              <Link
                key={tab.href}
                href={tab.href}
                className={cn(
                  "inline-flex shrink-0 items-center gap-1.5 rounded-xl px-3 py-1.5 text-[12.5px] font-medium transition",
                  active
                    ? "bg-[#007AFF] text-white shadow-xs"
                    : isDark
                      ? "text-slate-300 hover:bg-slate-800/80 hover:text-white"
                      : "text-slate-600 hover:bg-blue-50/70 hover:text-[#0066CC]",
                )}
              >
                <Icon className="h-3.5 w-3.5" />
                <span>{navLabel !== navKey ? navLabel : tab.label}</span>
              </Link>
            );
          })}
        </nav>

        <div className="mt-5 space-y-5">{children}</div>
      </div>
    </GrowthUIContext.Provider>
  );
}

/**
 * ConnectedSourceBadges renders ONLY the data sources actually used in the
 * recommendation (Section 15 requirement: "Tampilkan hanya sumber yang benar-benar
 * digunakan dalam rekomendasi tersebut").
 */
export function ConnectedSourceBadges({
  insightUsed,
  procureUsed,
  sentricUsed,
  isDark = false,
}: {
  insightUsed: boolean;
  procureUsed: boolean;
  sentricUsed: boolean;
  isDark?: boolean;
}) {
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {insightUsed && (
        <span
          className={cn(
            "inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11px] font-semibold",
            isDark
              ? "border-violet-500/35 bg-violet-500/15 text-violet-300"
              : "border-violet-200 bg-violet-50 text-violet-700",
          )}
        >
          <Sparkles className="h-3 w-3" />
          Insight Connected
        </span>
      )}
      {procureUsed && (
        <span
          className={cn(
            "inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11px] font-semibold",
            isDark
              ? "border-emerald-500/35 bg-emerald-500/15 text-emerald-300"
              : "border-emerald-200 bg-emerald-50 text-emerald-700",
          )}
        >
          <ShoppingBag className="h-3 w-3" />
          Procure Connected
        </span>
      )}
      {sentricUsed && (
        <span
          className={cn(
            "inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11px] font-semibold",
            isDark
              ? "border-sky-500/35 bg-sky-500/15 text-sky-300"
              : "border-sky-200 bg-sky-50 text-sky-700",
          )}
        >
          <Boxes className="h-3 w-3" />
          Sentric Connected
        </span>
      )}
    </div>
  );
}
