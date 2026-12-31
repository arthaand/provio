"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronDown, Plus, Store } from "lucide-react";
import { useEffect, useId, useMemo, useRef, useState } from "react";
import { api, errorMessage } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";
import type { MarketplaceCategory } from "./marketplace-category-picker";

export type CategoryOption = { id: string; name: string; code: string };
type CreatedCategory = { id: string; name: string; code: string };

/**
 * Picks a PROViO master category (level "root") or subcategory ("leaf") with
 * autocomplete. When the typed name is not in the master, it offers Shopee
 * categories as a reference: picking one adds it to the master (and, for a
 * subcategory, saves the Shopee category as its mapping); the typed name can
 * also be added as is.
 */
export function CategoryCombobox({
  level,
  options,
  value,
  onChange,
  parentId,
  disabled = false,
  placeholder,
  ariaLabel,
}: {
  level: "root" | "leaf";
  options: CategoryOption[];
  value: string;
  onChange: (id: string) => void;
  parentId?: string;
  disabled?: boolean;
  placeholder: string;
  ariaLabel: string;
}) {
  const { t } = useLocale();
  const qc = useQueryClient();
  const listId = useId();
  const boxRef = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState("");
  const [debounced, setDebounced] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const id = setTimeout(() => setDebounced(q.trim()), 250);
    return () => clearTimeout(id);
  }, [q]);
  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => {
      if (boxRef.current && !boxRef.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);

  const selected = options.find((o) => o.id === value) ?? null;
  const needle = q.trim().toLowerCase();
  const matches = useMemo(
    () => (needle ? options.filter((o) => o.name.toLowerCase().includes(needle) || o.code.toLowerCase().includes(needle)) : options),
    [options, needle],
  );
  const exact = options.some((o) => o.name.toLowerCase() === needle);

  // Shopee categories as a reference for a name the master does not have yet.
  const refQuery = useQuery({
    queryKey: ["marketplace-categories", "SHOPEE", level, debounced],
    queryFn: () =>
      api<{ items: MarketplaceCategory[] }>("/marketplace-categories", {
        query: { channel: "SHOPEE", q: debounced, limit: 6, ...(level === "root" ? { scope: "root" } : {}) },
      }),
    enabled: open && debounced.length >= 2 && !exact,
    staleTime: 60_000,
  });
  const refs = (refQuery.data?.items ?? []).filter((c) => !options.some((o) => o.name.toLowerCase() === c.name.toLowerCase()));

  async function create(name: string, ref?: MarketplaceCategory) {
    setBusy(true);
    setError(null);
    try {
      const cat = await api<CreatedCategory>("/categories", {
        method: "POST",
        body: {
          name,
          parent_id: level === "leaf" ? parentId : "",
          ...(ref ? { channel_code: "SHOPEE", external_category_id: ref.external_id } : {}),
        },
      });
      await qc.refetchQueries({ queryKey: ["product-categories"] });
      void qc.invalidateQueries({ queryKey: ["category-mappings"] });
      onChange(cat.id);
      setOpen(false);
      setQ("");
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  const display = selected ? `${selected.name} [${selected.code}]` : "";

  return (
    <div ref={boxRef} className="relative">
      <div className="relative">
        <input
          role="combobox"
          aria-expanded={open}
          aria-controls={listId}
          aria-label={ariaLabel}
          disabled={disabled || busy}
          value={open ? q : display}
          placeholder={selected ? display : placeholder}
          onFocus={() => {
            setOpen(true);
            setQ("");
          }}
          onChange={(e) => {
            setQ(e.target.value);
            setOpen(true);
          }}
          onKeyDown={(e) => {
            if (e.key === "Escape") setOpen(false);
            if (e.key === "Enter") {
              e.preventDefault();
              if (matches[0]) {
                onChange(matches[0].id);
                setOpen(false);
              }
            }
          }}
          className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white pr-8 pl-3 text-[13px] focus:border-[#007AFF] focus:outline-none disabled:bg-[#F8FAFC]"
        />
        <ChevronDown className="pointer-events-none absolute top-1/2 right-2.5 h-4 w-4 -translate-y-1/2 text-[#94A3B8]" />
      </div>
      {open && (
        <div id={listId} role="listbox" className="absolute z-30 mt-1 max-h-80 w-full overflow-y-auto rounded-xl border border-[#E2E8F0] bg-white p-1.5 shadow-lg">
          {matches.map((o) => (
            <button
              key={o.id}
              type="button"
              role="option"
              aria-selected={o.id === value}
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => {
                onChange(o.id);
                setOpen(false);
              }}
              className={cn(
                "flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-[12.5px] hover:bg-[#F0F7FF]",
                o.id === value ? "font-semibold text-[#007AFF]" : "text-[#1E293B]",
              )}
            >
              <span className="truncate">{o.name}</span>
              <span className="shrink-0 font-mono text-[10.5px] text-[#94A3B8]">{o.code}</span>
            </button>
          ))}
          {matches.length === 0 && !needle && (
            <p className="px-2.5 py-1.5 text-[12px] text-[#64748B]">{t("Belum ada kategori.", "No categories yet.")}</p>
          )}

          {needle.length >= 2 && !exact && (
            <div className="mt-1 border-t border-[#F1F5F9] pt-1.5">
              <p className="px-2.5 pb-1 text-[10.5px] font-bold tracking-wide text-[#64748B] uppercase">
                {t("Belum ada di master PROViO", "Not in the PROViO master yet")}
              </p>
              {refQuery.isLoading && <p className="px-2.5 py-1 text-[12px] text-[#64748B]">{t("Mencari referensi Shopee…", "Searching Shopee references…")}</p>}
              {refs.map((c) => (
                <button
                  key={c.external_id}
                  type="button"
                  disabled={busy}
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => void create(c.name, c)}
                  className="flex w-full items-start gap-2 rounded-lg px-2.5 py-1.5 text-left text-[12.5px] text-[#1E293B] hover:bg-[#FFF7ED] disabled:opacity-50"
                >
                  <Store className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#EE4D2D]" />
                  <span>
                    {t("Tambah \"{name}\" dari Shopee", "Add \"{name}\" from Shopee", { name: c.name })}
                    <span className="block text-[11px] text-[#64748B]">{c.path}</span>
                  </span>
                </button>
              ))}
              <button
                type="button"
                disabled={busy || (level === "leaf" && !parentId)}
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => void create(q.trim())}
                className="flex w-full items-center gap-2 rounded-lg px-2.5 py-1.5 text-left text-[12.5px] font-semibold text-[#0369A1] hover:bg-[#F0F9FF] disabled:opacity-50"
              >
                <Plus className="h-3.5 w-3.5" />
                {level === "root"
                  ? t("Tambah \"{name}\" sebagai kategori baru", "Add \"{name}\" as a new category", { name: q.trim() })
                  : t("Tambah \"{name}\" sebagai sub-kategori baru", "Add \"{name}\" as a new sub-category", { name: q.trim() })}
              </button>
            </div>
          )}
          {error && <p className="px-2.5 py-1 text-[11.5px] font-semibold text-[#B91C1C]">{error}</p>}
        </div>
      )}
    </div>
  );
}
