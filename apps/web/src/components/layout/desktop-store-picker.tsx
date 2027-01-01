"use client";

import { Check, ChevronDown, Columns3, Layers, Search, Settings2, Store } from "lucide-react";
import Link from "next/link";
import { useEffect, useId, useMemo, useRef, useState } from "react";
import { useCan } from "@/lib/auth/session";
import { useDashboardDate } from "@/features/dashboard/dashboard-date-context";
import { type SellerStoreEntity, useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

const PALETTES = [
  "from-blue-500 to-indigo-600",
  "from-emerald-500 to-teal-600",
  "from-violet-500 to-purple-600",
  "from-amber-500 to-orange-600",
  "from-rose-500 to-pink-600",
  "from-cyan-500 to-sky-600",
];

/** The same colour for a store every time, whatever its place in the list. */
function paletteFor(id: string): string {
  let h = 0;
  for (let i = 0; i < id.length; i++) h = (h * 31 + id.charCodeAt(i)) >>> 0;
  return PALETTES[h % PALETTES.length];
}

function initialsOf(st: SellerStoreEntity): string {
  return (
    st.storeName
      .split(/\s+/)
      .filter(Boolean)
      .slice(0, 2)
      .map((w) => w[0]?.toUpperCase())
      .join("") || st.storeCode.slice(0, 2).toUpperCase()
  );
}

function StoreAvatar({ store, size = "md" }: { store: SellerStoreEntity; size?: "sm" | "md" }) {
  const box = size === "sm" ? "h-6 w-6 rounded-md text-[9.5px]" : "h-9 w-9 rounded-xl text-[11.5px]";
  if (store.logoUrl) {
    return (
      // eslint-disable-next-line @next/next/no-img-element
      <img src={store.logoUrl} alt="" className={cn(box, "shrink-0 border border-black/[0.06] bg-white object-cover")} />
    );
  }
  return (
    <span
      aria-hidden="true"
      className={cn(box, "flex shrink-0 items-center justify-center bg-gradient-to-br font-extrabold text-white", paletteFor(store.id))}
    >
      {initialsOf(store)}
    </span>
  );
}

function channelPillCls(channel: string): string {
  const c = channel.toUpperCase();
  if (c.includes("SHOPEE")) return "bg-orange-50 text-orange-700 border-orange-200/70";
  if (c.includes("TIKTOK")) return "bg-slate-900 text-white border-slate-800";
  if (c.includes("TOKOPEDIA")) return "bg-emerald-50 text-emerald-700 border-emerald-200/70";
  if (c.includes("SHOPIFY")) return "bg-lime-50 text-lime-800 border-lime-200/70";
  return "bg-sky-50 text-sky-700 border-sky-200/70";
}

type Choice = { key: string; kind: "ALL" | "SPLIT" | "STORE"; store?: SellerStoreEntity };

/**
 * Top bar store picker for desktop: a popover with every store (logo, code,
 * channels), the combined view and the per-store view, searchable and usable
 * from the keyboard. Phones use the bottom sheet (MobileStoreSheetTrigger).
 */
export function DesktopStorePicker() {
  const { t } = useLocale();
  const { visibleStores, selectedStoreScope, setSelectedStoreScope, canViewAllStores } = useSellerStores();
  const { storeViewMode, setStoreViewMode } = useDashboardDate();
  const canManageMerchant = useCan("merchant:manage");
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const box = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const listId = useId();

  const many = visibleStores.length > 1;
  const isSplit = storeViewMode === "SPLIT_BY_STORE" && many;
  const current = visibleStores.find((s) => s.storeCode === selectedStoreScope);
  const locked = !canViewAllStores && visibleStores.length === 1;
  const showAll = canViewAllStores || many;
  const showSearch = visibleStores.length > 5;

  const stores = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return visibleStores;
    return visibleStores.filter(
      (st) =>
        st.storeName.toLowerCase().includes(q) ||
        st.storeCode.toLowerCase().includes(q) ||
        st.marketplaces.some((m) => m.channel.toLowerCase().includes(q) || m.accountName.toLowerCase().includes(q)),
    );
  }, [visibleStores, query]);

  // Keyboard order: combined, per store, then each store.
  const choices = useMemo<Choice[]>(() => {
    const out: Choice[] = [];
    if (!query.trim()) {
      if (showAll) out.push({ key: "ALL", kind: "ALL" });
      if (many) out.push({ key: "SPLIT", kind: "SPLIT" });
    }
    for (const st of stores) out.push({ key: st.id, kind: "STORE", store: st });
    return out;
  }, [stores, showAll, many, query]);

  const selectedKey = isSplit ? "SPLIT" : selectedStoreScope === "ALL" || !current ? "ALL" : current.id;

  useEffect(() => {
    if (!open) {
      setQuery("");
      return;
    }
    const at = choices.findIndex((c) => c.key === selectedKey);
    setActive(at >= 0 ? at : 0);
    const id = window.setTimeout(() => (showSearch ? searchRef.current : listRef.current)?.focus(), 0);
    function onDoc(e: MouseEvent) {
      if (box.current && !box.current.contains(e.target as Node)) setOpen(false);
    }
    document.addEventListener("mousedown", onDoc);
    return () => {
      window.clearTimeout(id);
      document.removeEventListener("mousedown", onDoc);
    };
    // Only when the popover opens: choices change while typing a search.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  useEffect(() => {
    listRef.current?.querySelector(`[data-idx="${active}"]`)?.scrollIntoView({ block: "nearest" });
  }, [active]);

  function choose(c: Choice) {
    if (c.kind === "SPLIT") {
      setSelectedStoreScope("ALL");
      setStoreViewMode("SPLIT_BY_STORE");
    } else {
      setStoreViewMode("SINGLE");
      setSelectedStoreScope(c.kind === "ALL" ? "ALL" : c.store!.storeCode);
    }
    setOpen(false);
  }

  function onKeyDown(e: React.KeyboardEvent) {
    if (e.key === "Escape") {
      e.preventDefault();
      setOpen(false);
    } else if (e.key === "ArrowDown") {
      e.preventDefault();
      setActive((i) => Math.min(i + 1, choices.length - 1));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setActive((i) => Math.max(i - 1, 0));
    } else if (e.key === "Enter" && choices[active]) {
      e.preventDefault();
      choose(choices[active]);
    }
  }

  // No store yet: a hint instead of a picker.
  if (visibleStores.length === 0) {
    if (!canViewAllStores) {
      return (
        <div className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-2.5 text-[12px] font-semibold text-[#B91C1C]">
          <Store className="h-3.5 w-3.5" />
          <span>{t("Belum ada akses Store ditugaskan", "No store access assigned yet")}</span>
        </div>
      );
    }
    return canManageMerchant ? (
      <Link
        href="/stores"
        className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-dashed border-[#CBD5E1] bg-white/80 px-2.5 text-[12px] font-semibold text-[#475569] shadow-xs transition hover:border-[#007AFF] hover:text-[#007AFF]"
      >
        <Store className="h-3.5 w-3.5 text-[#007AFF]" />
        <span>{t("Belum ada Store · + Buat Store", "No store yet · + Create store")}</span>
      </Link>
    ) : (
      <span className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[#E2E8F0] bg-white/80 px-2.5 text-[12px] font-semibold text-[#64748B]">
        <Store className="h-3.5 w-3.5" />
        <span>{t("Belum ada Store aktif", "No active store yet")}</span>
      </span>
    );
  }

  const triggerTitle = isSplit
    ? t("Per store", "Per store")
    : current
      ? current.storeName
      : canViewAllStores
        ? t("Semua store", "All stores")
        : t("Semua store diizinkan", "All allowed stores");
  const triggerSub = isSplit
    ? t("{n} store · 1 halaman", "{n} stores · 1 page", { n: visibleStores.length })
    : current
      ? current.storeCode
      : t("Gabungan {n} store", "{n} stores combined", { n: visibleStores.length });

  let idx = -1;
  const next = () => ++idx;

  return (
    <div ref={box} className="relative min-w-0">
      <button
        type="button"
        disabled={locked}
        onClick={() => setOpen((v) => !v)}
        onKeyDown={(e) => {
          if (!open && (e.key === "ArrowDown" || e.key === "Enter" || e.key === " ")) {
            e.preventDefault();
            setOpen(true);
          }
        }}
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={listId}
        aria-label={t("Pilih store", "Choose a store")}
        className={cn(
          "group inline-flex h-9 max-w-[300px] min-w-0 items-center gap-2 rounded-xl border bg-white/75 py-1 pr-2 pl-1 text-left shadow-xs transition",
          open ? "border-[#007AFF]/50 bg-white ring-3 ring-[#007AFF]/12" : "border-black/[0.08] hover:border-black/[0.14] hover:bg-white",
          locked && "cursor-default hover:border-black/[0.08]",
        )}
      >
        {current && !isSplit ? (
          <StoreAvatar store={current} size="sm" />
        ) : (
          <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md bg-gradient-to-br from-[#1A8CFF] to-[#007AFF] text-white">
            {isSplit ? <Columns3 className="h-3.5 w-3.5" /> : <Layers className="h-3.5 w-3.5" />}
          </span>
        )}
        <span className="min-w-0 leading-tight">
          <span className="block truncate text-[12.5px] font-semibold text-[#1D1D1F]">{triggerTitle}</span>
          <span className="block truncate font-mono text-[10px] text-[#8E8E93]">{triggerSub}</span>
        </span>
        {!locked && (
          <ChevronDown className={cn("h-3.5 w-3.5 shrink-0 text-[#8E8E93] transition-transform", open && "rotate-180 text-[#007AFF]")} />
        )}
      </button>

      {open && (
        <div
          onKeyDown={onKeyDown}
          className="absolute top-[calc(100%+6px)] left-0 z-50 w-[320px] overflow-hidden rounded-2xl border border-black/[0.08] bg-white/95 shadow-[0_18px_50px_-12px_rgba(15,23,42,0.35)] backdrop-blur-xl"
        >
          {showSearch && (
            <div className="border-b border-black/[0.06] p-2">
              <div className="relative">
                <Search className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-[#94A3B8]" />
                <input
                  ref={searchRef}
                  value={query}
                  onChange={(e) => {
                    setQuery(e.target.value);
                    setActive(0);
                  }}
                  placeholder={t("Cari store…", "Search stores…")}
                  aria-controls={listId}
                  className="h-8 w-full rounded-lg bg-[#F2F2F7] pr-2.5 pl-8 text-[12.5px] focus:bg-white focus:ring-2 focus:ring-[#007AFF]/25 focus:outline-none"
                />
              </div>
            </div>
          )}

          <div
            ref={listRef}
            id={listId}
            role="listbox"
            tabIndex={-1}
            aria-activedescendant={choices[active] ? `${listId}-${active}` : undefined}
            className="max-h-[min(440px,60vh)] overflow-y-auto p-1.5 focus:outline-none"
          >
            {!query.trim() && (showAll || many) && (
              <div className="mb-1 border-b border-black/[0.06] pb-1">
                {(
                  [
                    showAll && {
                      key: "ALL" as const,
                      icon: Layers,
                      label: canViewAllStores ? t("Semua store", "All stores") : t("Semua diizinkan", "All allowed"),
                      hint: t("Data semua store digabung", "Data of every store combined"),
                      meta: String(visibleStores.length),
                    },
                    many && {
                      key: "SPLIT" as const,
                      icon: Columns3,
                      label: t("Per store", "Per store"),
                      hint: t("Setiap store dibandingkan di 1 halaman", "Every store compared on 1 page"),
                      meta: "",
                    },
                  ].filter(Boolean) as { key: "ALL" | "SPLIT"; icon: typeof Layers; label: string; hint: string; meta: string }[]
                ).map((opt) => {
                  const i = next();
                  const sel = selectedKey === opt.key;
                  const Icon = opt.icon;
                  return (
                    <button
                      key={opt.key}
                      id={`${listId}-${i}`}
                      data-idx={i}
                      type="button"
                      role="option"
                      aria-selected={sel}
                      title={opt.hint}
                      onMouseEnter={() => setActive(i)}
                      onClick={() => choose({ key: opt.key, kind: opt.key })}
                      className={cn(
                        "flex h-9 w-full items-center gap-2.5 rounded-lg px-2 text-left text-[13px] transition",
                        sel ? "bg-[#F0F7FF] font-semibold text-[#007AFF]" : active === i ? "bg-[#F5F7FA] text-[#1D1D1F]" : "text-[#1D1D1F]",
                      )}
                    >
                      <Icon className={cn("h-4 w-4 shrink-0", sel ? "text-[#007AFF]" : "text-[#8E8E93]")} />
                      <span className="flex-1 truncate">{opt.label}</span>
                      {opt.meta && <span className="text-[11.5px] text-[#AEAEB2] tabular-nums">{opt.meta}</span>}
                      <Check className={cn("h-3.5 w-3.5 shrink-0", sel ? "text-[#007AFF]" : "invisible")} strokeWidth={3} />
                    </button>
                  );
                })}
              </div>
            )}

            {stores.length === 0 ? (
              <p className="px-3 py-6 text-center text-[12.5px] text-[#64748B]">
                {t("Tidak ada store yang cocok dengan “{q}”", "No store matches “{q}”", { q: query })}
              </p>
            ) : (
              stores.map((st) => {
                const i = next();
                const sel = selectedKey === st.id;
                const channels = Array.from(new Set(st.marketplaces.map((m) => m.channel).filter(Boolean))).slice(0, 3);
                return (
                  <button
                    key={st.id}
                    id={`${listId}-${i}`}
                    data-idx={i}
                    type="button"
                    role="option"
                    aria-selected={sel}
                    onMouseEnter={() => setActive(i)}
                    onClick={() => choose({ key: st.id, kind: "STORE", store: st })}
                    className={cn(
                      "flex w-full items-center gap-2.5 rounded-xl px-2 py-2 text-left transition",
                      sel ? "bg-[#F0F7FF]" : active === i ? "bg-[#F5F7FA]" : "",
                    )}
                  >
                    <span className="relative">
                      <StoreAvatar store={st} />
                      <span
                        aria-hidden="true"
                        className={cn(
                          "absolute -right-0.5 -bottom-0.5 h-2.5 w-2.5 rounded-full ring-2 ring-white",
                          st.status === "ACTIVE" ? "bg-emerald-400" : "bg-amber-400",
                        )}
                      />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="flex items-center gap-1.5">
                        <span className={cn("truncate text-[13px] font-semibold", sel ? "text-[#007AFF]" : "text-[#0F172A]")}>
                          {st.storeName}
                        </span>
                        {st.status !== "ACTIVE" && (
                          <span className="shrink-0 rounded bg-amber-50 px-1 text-[9.5px] font-bold text-amber-700 uppercase">
                            {t("Ditangguhkan", "Suspended")}
                          </span>
                        )}
                      </span>
                      <span className="mt-0.5 flex min-w-0 items-center gap-1">
                        <span className="shrink-0 font-mono text-[10.5px] text-[#8E8E93]">{st.storeCode}</span>
                        {channels.map((ch) => (
                          <span key={ch} className={cn("truncate rounded border px-1 text-[9.5px] font-semibold", channelPillCls(ch))}>
                            {ch}
                          </span>
                        ))}
                        {channels.length === 0 && (
                          <span className="text-[10.5px] text-[#AEAEB2]">{t("Belum ada channel", "No channel yet")}</span>
                        )}
                      </span>
                    </span>
                    {sel && <Check className="h-4 w-4 shrink-0 text-[#007AFF]" strokeWidth={3} />}
                  </button>
                );
              })
            )}
          </div>

          <div className="flex items-center justify-between gap-2 border-t border-black/[0.06] bg-[#FAFAFC] px-3.5 py-2 text-[11px] text-[#8E8E93]">
            <span className="hidden lg:inline">{t("↑↓ pilih · Enter buka · Esc tutup", "↑↓ move · Enter open · Esc close")}</span>
            {canManageMerchant && (
              <Link
                href="/stores"
                onClick={() => setOpen(false)}
                className="ml-auto inline-flex items-center gap-1 font-semibold text-[#007AFF] hover:underline"
              >
                <Settings2 className="h-3.5 w-3.5" />
                {t("Kelola store", "Manage stores")}
              </Link>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
