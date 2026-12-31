"use client";

import { Clock, Store, type LucideIcon } from "lucide-react";
import { dateRangeLabel } from "@/components/enterprise/date-range-filter";
import { usePageMeta } from "@/components/layout/page-meta-context";
import { useDashboardDate } from "@/features/dashboard/dashboard-date-context";
import { useOptionalSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

export type MobilePageHeroChip = { icon: LucideIcon; label: string };

/**
 * Phone-only title banner (hidden from `sm` up): workspace eyebrow, menu name and context chips.
 * Shown automatically by `EnterprisePageHeader`; use it directly on pages that build their own header.
 */
export function MobilePageHero({
  eyebrow,
  title,
  icon: Icon,
  chips = [],
  className,
}: {
  eyebrow?: string;
  title: string;
  icon?: LucideIcon;
  chips?: MobilePageHeroChip[];
  className?: string;
}) {
  return (
    <div
      className={cn(
        "relative overflow-hidden rounded-2xl bg-gradient-to-br from-[#1D4ED8] via-[#2563EB] to-[#3B82F6] p-4 text-white shadow-md shadow-blue-600/20 sm:hidden",
        className,
      )}
    >
      <span aria-hidden className="absolute -top-8 -right-6 h-28 w-28 rounded-full bg-white/10" />
      <span aria-hidden className="absolute -right-2 -bottom-10 h-24 w-24 rounded-full bg-white/10" />
      <div className="relative flex items-center gap-3">
        {Icon && (
          <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl bg-white/20 ring-1 ring-white/30 backdrop-blur-sm">
            <Icon className="h-5 w-5" />
          </span>
        )}
        <div className="min-w-0">
          {eyebrow && (
            <p className="text-[10.5px] font-semibold tracking-[0.08em] text-white/80 uppercase">{eyebrow}</p>
          )}
          <p className="truncate text-[19px] leading-tight font-extrabold tracking-[-0.01em]">{title}</p>
        </div>
      </div>
      {chips.length > 0 && (
        <div className="relative mt-3 flex flex-wrap items-center gap-1.5 text-[11px] font-semibold">
          {chips.map((c, i) => (
            <span
              key={i}
              className="inline-flex max-w-full items-center gap-1 truncate rounded-full bg-white/20 px-2.5 py-1 ring-1 ring-white/25"
            >
              <c.icon className="h-3 w-3 shrink-0" />
              <span className="truncate">{c.label}</span>
            </span>
          ))}
        </div>
      )}
    </div>
  );
}

/**
 * Standard chips for the banner: the shared period (bottom dock: Hari Ini / 7H / 30H / Bulan / Tanggal)
 * and the selected seller store. Pass `period: true` only on pages that read `useDashboardDate()`.
 */
export function useMobileHeroChips({ period = false, store = true }: { period?: boolean; store?: boolean } = {}) {
  const { t, locale } = useLocale();
  const { dateRange } = useDashboardDate();
  // Optional: shared components such as EnterprisePageHeader also render in the Backoffice, which has no stores.
  const stores = useOptionalSellerStores();
  const meta = usePageMeta();
  const chips: MobilePageHeroChip[] = [];
  if (period) {
    chips.push({ icon: Clock, label: dateRangeLabel(dateRange, new Date(), locale === "en" ? "en" : "id") });
  }
  if (store && stores && (meta?.storeScoped ?? true)) {
    const { activeStore, selectedStoreScope, visibleStores, canViewAllStores } = stores;
    const label =
      selectedStoreScope === "NONE"
        ? t("Tanpa akses toko", "No store access")
        : activeStore
          ? `${activeStore.storeCode} · ${activeStore.storeName}`
          : canViewAllStores
            ? t("Semua toko ({n})", "All stores ({n})", { n: visibleStores.length })
            : t("Toko diizinkan ({n})", "Allowed stores ({n})", { n: visibleStores.length });
    chips.push({ icon: Store, label });
  }
  return chips;
}

/** Banner for the current page using the app shell's menu name and icon; falls back to `title`. */
export function AutoMobilePageHero({
  title,
  period = false,
  store = true,
  className,
}: {
  title: string;
  period?: boolean;
  store?: boolean;
  className?: string;
}) {
  const meta = usePageMeta();
  const chips = useMobileHeroChips({ period, store });
  return (
    <MobilePageHero
      eyebrow={meta?.workspaceName}
      title={meta?.exact ? meta.title : title}
      icon={meta?.icon}
      chips={chips}
      className={className}
    />
  );
}
