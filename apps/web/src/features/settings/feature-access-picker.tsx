"use client";

import { Check, ChevronDown, LayoutGrid, Minus, TrendingUp } from "lucide-react";
import { useMemo, useState } from "react";
import { SECTIONS, WORKSPACES, type NavItem } from "@/components/layout/app-shell";
import type { ProvioModuleCode } from "@/lib/api/types";
import { FEATURE_DASHBOARD, FEATURE_ORDER_PROFIT, menuFeature } from "@/lib/auth/features";
import { NAV_LABELS, SECTION_LABELS, useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

export type PickerModule = {
  code: ProvioModuleCode;
  name: string;
  subtitle: string;
  icon: React.ComponentType<{ className?: string }>;
};

type MenuGroup = { id: string; title: string; items: NavItem[] };

/** The sidebar menus of a module, grouped by sidebar section. */
function menusOf(code: ProvioModuleCode): MenuGroup[] {
  const ws = WORKSPACES.find((w) => w.moduleCode === code);
  if (!ws) return [];
  return ws.sections
    .map((id) => SECTIONS.find((s) => s.id === id))
    .filter((s): s is (typeof SECTIONS)[number] => Boolean(s))
    .map((s) => ({ id: s.id, title: s.title, items: s.items }));
}

function Box({ state, className }: { state: "on" | "off" | "some"; className?: string }) {
  return (
    <span
      className={cn(
        "flex h-5 w-5 shrink-0 items-center justify-center rounded border",
        state === "off" ? "border-[#CBD5E1] bg-white" : "border-[#007AFF] bg-[#007AFF] text-white",
        className,
      )}
    >
      {state === "on" && <Check className="h-3.5 w-3.5" />}
      {state === "some" && <Minus className="h-3.5 w-3.5" />}
    </span>
  );
}

/**
 * Which modules, menus and features a member may use. Modules are switched on
 * as a whole; inside a module each menu can be ticked, all at once or one by
 * one. "Dashboard" (the executive dashboard) sits on top, and the orders menu
 * has its own switch for the profit figures.
 *
 * The result is the allowed modules plus a list of features turned off
 * ("dashboard", "menu:/orders", "orders.profit"), so menus added later show up.
 */
export function FeatureAccessPicker({
  modules,
  available,
  selected,
  onSelectedChange,
  denied,
  onDeniedChange,
  onError,
}: {
  modules: PickerModule[];
  available: PickerModule[];
  selected: ProvioModuleCode[];
  onSelectedChange: (next: ProvioModuleCode[]) => void;
  denied: string[];
  onDeniedChange: (next: string[]) => void;
  onError: (msg: string) => void;
}) {
  const { locale } = useLocale();
  const [open, setOpen] = useState<ProvioModuleCode | null>(null);
  const deniedSet = useMemo(() => new Set(denied), [denied]);
  const shown = modules.filter((m) => available.some((a) => a.code === m.code));
  const label = (item: NavItem) => NAV_LABELS[item.href]?.[locale] ?? item.label;

  const setDenied = (add: string[], remove: string[]) => {
    const next = new Set(deniedSet);
    add.forEach((f) => next.add(f));
    remove.forEach((f) => next.delete(f));
    onDeniedChange([...next].sort());
  };

  const toggleModule = (code: ProvioModuleCode) => {
    const on = selected.includes(code);
    if (on && selected.length === 1) {
      onError("Pilih minimal 1 fitur produk PROViO untuk member.");
      return;
    }
    if (on) {
      onSelectedChange(selected.filter((m) => m !== code));
      if (open === code) setOpen(null);
    } else {
      onSelectedChange([...selected, code]);
      // Switching a module on opens it with every menu ticked.
      setDenied([], menusOf(code).flatMap((g) => g.items.map((i) => menuFeature(i.href))));
      setOpen(code);
    }
  };

  // Ticking menus inside a module: none left switches the module off, a tick on
  // a module that is off switches it on.
  const setMenus = (code: ProvioModuleCode, hrefs: string[], on: boolean) => {
    const keys = hrefs.map(menuFeature);
    const all = menusOf(code).flatMap((g) => g.items.map((i) => menuFeature(i.href)));
    const after = new Set(deniedSet);
    keys.forEach((k) => (on ? after.delete(k) : after.add(k)));
    // "Centang semua" turns the orders profit on too; one menu tick leaves it as it is.
    if (on && hrefs.length > 1 && hrefs.includes("/orders")) after.delete(FEATURE_ORDER_PROFIT);
    if (!on && all.every((k) => after.has(k))) {
      if (selected.length === 1 && selected.includes(code)) {
        onError("Minimal 1 menu harus aktif. Pilih modul lain terlebih dahulu.");
        return;
      }
      onSelectedChange(selected.filter((m) => m !== code));
    } else if (on && !selected.includes(code)) {
      onSelectedChange([...selected, code]);
    }
    onDeniedChange([...after].sort());
  };

  const dashboardOn = !deniedSet.has(FEATURE_DASHBOARD);

  return (
    <div className="space-y-2">
      {/* Dashboard: the executive dashboard across modules */}
      <button
        type="button"
        onClick={() => setDenied(dashboardOn ? [FEATURE_DASHBOARD] : [], dashboardOn ? [] : [FEATURE_DASHBOARD])}
        aria-pressed={dashboardOn}
        className={cn(
          "flex w-full items-start gap-3 rounded-xl border p-3 text-left transition",
          dashboardOn ? "border-[#007AFF] bg-[#F0F7FF] shadow-2xs" : "border-[#E2E8F0] bg-white hover:border-[#CBD5E1]",
        )}
      >
        <Box state={dashboardOn ? "on" : "off"} className="mt-0.5" />
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-1.5">
            <LayoutGrid className="h-3.5 w-3.5 text-[#007AFF]" />
            <span className="text-[13px] font-bold text-[#0F172A]">Dashboard</span>
          </div>
          <p className="mt-0.5 text-[11.5px] text-[#64748B]">Executive Dashboard: ringkasan omzet, laba, pesanan, dan biaya iklan semua modul</p>
        </div>
      </button>

      {shown.map((pm) => {
        const on = selected.includes(pm.code);
        const groups = menusOf(pm.code);
        const keys = groups.flatMap((g) => g.items.map((i) => menuFeature(i.href)));
        const onCount = on ? keys.filter((k) => !deniedSet.has(k)).length : 0;
        const state = !on ? "off" : onCount === keys.length ? "on" : "some";
        const expanded = open === pm.code;
        const Icon = pm.icon;
        return (
          <div
            key={pm.code}
            className={cn(
              "overflow-hidden rounded-xl border transition",
              on ? "border-[#007AFF] bg-[#F0F7FF] shadow-2xs" : "border-[#E2E8F0] bg-white hover:border-[#CBD5E1]",
            )}
          >
            <div className="flex items-start gap-3 p-3">
              <button
                type="button"
                onClick={() => toggleModule(pm.code)}
                aria-label={`${on ? "Nonaktifkan" : "Aktifkan"} ${pm.name}`}
                aria-pressed={on}
                className="mt-0.5 rounded focus:outline-none focus-visible:ring-2 focus-visible:ring-[#007AFF]"
              >
                <Box state={state} />
              </button>
              <button
                type="button"
                onClick={() => setOpen(expanded ? null : pm.code)}
                aria-expanded={expanded}
                className="flex min-w-0 flex-1 items-start gap-2 text-left"
              >
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <Icon className="h-3.5 w-3.5 text-[#007AFF]" />
                    <span className="text-[13px] font-bold text-[#0F172A]">{pm.name}</span>
                    {keys.length > 0 && (
                      <span
                        className={cn(
                          "rounded-full px-1.5 py-px text-[10.5px] font-bold tabular-nums",
                          on ? "bg-[#007AFF] text-white" : "bg-[#F1F5F9] text-[#64748B]",
                        )}
                      >
                        {onCount}/{keys.length} menu
                      </span>
                    )}
                  </div>
                  <p className="mt-0.5 text-[11.5px] text-[#64748B]">{pm.subtitle}</p>
                </div>
                <ChevronDown className={cn("mt-0.5 h-4 w-4 shrink-0 text-[#64748B] transition", expanded && "rotate-180")} />
              </button>
            </div>

            {expanded && groups.length > 0 && (
              <div className="border-t border-[#DCE3EE] bg-white px-3 pt-2 pb-3">
                <div className="mb-2 flex flex-wrap items-center gap-2">
                  <span className="text-[11.5px] font-semibold text-[#64748B]">Pilih menu:</span>
                  <button
                    type="button"
                    onClick={() => setMenus(pm.code, groups.flatMap((g) => g.items.map((i) => i.href)), true)}
                    className="rounded-md border border-[#CCE4FF] bg-[#E6F2FF] px-2 py-0.5 text-[11.5px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF]"
                  >
                    Centang semua
                  </button>
                  <button
                    type="button"
                    onClick={() => setMenus(pm.code, groups.flatMap((g) => g.items.map((i) => i.href)), false)}
                    className="rounded-md border border-[#E2E8F0] px-2 py-0.5 text-[11.5px] font-semibold text-[#475569] hover:bg-[#F1F5F9]"
                  >
                    Kosongkan
                  </button>
                </div>
                <div className="space-y-2.5">
                  {groups.map((g) => (
                    <div key={g.id}>
                      <p className="mb-1 text-[10.5px] font-bold tracking-wide text-[#94A3B8] uppercase">
                        {SECTION_LABELS[g.id]?.[locale] ?? g.title}
                      </p>
                      <div className="grid gap-1 sm:grid-cols-2">
                        {g.items.map((item) => {
                          const itemOn = on && !deniedSet.has(menuFeature(item.href));
                          const isOrders = item.href === "/orders";
                          const profitOn = itemOn && !deniedSet.has(FEATURE_ORDER_PROFIT);
                          return (
                            <div key={item.href} className={cn(isOrders && "sm:col-span-2")}>
                              <button
                                type="button"
                                onClick={() => setMenus(pm.code, [item.href], !itemOn)}
                                aria-pressed={itemOn}
                                className={cn(
                                  "flex w-full items-center gap-2 rounded-lg border px-2 py-1.5 text-left text-[12px] transition",
                                  itemOn
                                    ? "border-[#CCE4FF] bg-[#F0F7FF] font-semibold text-[#0F172A]"
                                    : "border-transparent text-[#64748B] hover:bg-[#F8FAFC]",
                                )}
                              >
                                <Box state={itemOn ? "on" : "off"} className="h-4 w-4" />
                                <item.icon className="h-3.5 w-3.5 shrink-0 text-[#64748B]" />
                                <span className="truncate">{label(item)}</span>
                              </button>
                              {isOrders && (
                                <button
                                  type="button"
                                  disabled={!itemOn}
                                  onClick={() =>
                                    setDenied(profitOn ? [FEATURE_ORDER_PROFIT] : [], profitOn ? [] : [FEATURE_ORDER_PROFIT])
                                  }
                                  aria-pressed={profitOn}
                                  className={cn(
                                    "mt-1 ml-6 flex items-center gap-2 rounded-lg border px-2 py-1 text-left text-[11.5px] transition disabled:cursor-not-allowed disabled:opacity-50",
                                    profitOn
                                      ? "border-[#A7F3D0] bg-[#ECFDF5] font-semibold text-[#047857]"
                                      : "border-[#E2E8F0] text-[#64748B] hover:bg-[#F8FAFC]",
                                  )}
                                >
                                  <Box state={profitOn ? "on" : "off"} className="h-4 w-4" />
                                  <TrendingUp className="h-3.5 w-3.5" />
                                  Tampilkan Profit (kolom profit, margin, HPP & rincian profit bersih)
                                </button>
                              )}
                            </div>
                          );
                        })}
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
}

/** A short summary of the switches turned off, for the members table. */
export function deniedSummary(denied: string[] | undefined): string {
  const list = denied ?? [];
  const menus = list.filter((f) => f.startsWith("menu:")).length;
  const parts: string[] = [];
  if (list.includes(FEATURE_DASHBOARD)) parts.push("tanpa Dashboard");
  if (menus > 0) parts.push(`${menus} menu dimatikan`);
  if (list.includes(FEATURE_ORDER_PROFIT)) parts.push("profit disembunyikan");
  return parts.join(" · ");
}
