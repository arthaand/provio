"use client";

import { useQuery } from "@tanstack/react-query";
import { ChevronDown, X } from "lucide-react";
import { useEffect, useId, useMemo, useRef, useState } from "react";
import { api } from "@/lib/api/client";
import type { ProductCategoryNode } from "@/lib/api/types";
import { cn } from "@/lib/utils/format";
import { inputCls } from "./ui";

type Option = { name: string; hint: string };

/**
 * Product category with suggestions from the PROViO category master
 * (categories and subcategories) and the categories other suppliers already
 * use. A name that is not in the list can still be typed.
 */
export function CategoryAutocomplete({
  value,
  onChange,
  extra = [],
  placeholder = "Ketik atau pilih kategori…",
}: {
  value: string;
  onChange: (v: string) => void;
  extra?: string[];
  placeholder?: string;
}) {
  const listId = useId();
  const boxRef = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const categoriesQuery = useQuery({
    queryKey: ["categories"],
    queryFn: () => api<{ items: ProductCategoryNode[] }>("/categories"),
    staleTime: 5 * 60_000,
  });

  const options = useMemo(() => {
    const seen = new Set<string>();
    const out: Option[] = [];
    const add = (name: string, hint: string) => {
      const key = name.trim().toLowerCase();
      if (!key || seen.has(key)) return;
      seen.add(key);
      out.push({ name: name.trim(), hint });
    };
    for (const c of categoriesQuery.data?.items ?? []) {
      if (c.is_active === false) continue;
      add(c.name, "Kategori");
      for (const sub of c.subcategories ?? []) if (sub.is_active !== false) add(sub.name, c.name);
    }
    for (const e of extra) add(e, "Dipakai supplier lain");
    return out;
  }, [categoriesQuery.data, extra]);

  const q = value.trim().toLowerCase();
  const matches = useMemo(
    () => (q ? options.filter((o) => o.name.toLowerCase().includes(q)) : options).slice(0, 12),
    [options, q],
  );

  useEffect(() => setActive(0), [q]);
  useEffect(() => {
    function onDown(e: MouseEvent) {
      if (boxRef.current && !boxRef.current.contains(e.target as Node)) setOpen(false);
    }
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, []);

  function pick(o: Option) {
    onChange(o.name);
    setOpen(false);
  }

  return (
    <div ref={boxRef} className="relative">
      <input
        role="combobox"
        aria-expanded={open && matches.length > 0}
        aria-controls={listId}
        aria-autocomplete="list"
        autoComplete="off"
        value={value}
        placeholder={placeholder}
        onChange={(e) => {
          onChange(e.target.value);
          setOpen(true);
        }}
        onFocus={() => setOpen(true)}
        onKeyDown={(e) => {
          if (e.key === "ArrowDown") {
            e.preventDefault();
            setOpen(true);
            setActive((i) => Math.min(i + 1, Math.max(0, matches.length - 1)));
          } else if (e.key === "ArrowUp") {
            e.preventDefault();
            setActive((i) => Math.max(0, i - 1));
          } else if (e.key === "Enter" && open && matches[active]) {
            e.preventDefault();
            pick(matches[active]);
          } else if (e.key === "Escape") {
            setOpen(false);
          }
        }}
        className={cn(inputCls, "pr-14")}
      />
      <div className="absolute top-1/2 right-2 flex -translate-y-1/2 items-center gap-0.5 text-[#94A3B8]">
        {value && (
          <button type="button" aria-label="Hapus kategori" onClick={() => onChange("")} className="rounded p-0.5 hover:text-[#475569]">
            <X className="h-3.5 w-3.5" />
          </button>
        )}
        <button type="button" aria-label="Tampilkan kategori" onClick={() => setOpen((o) => !o)} className="rounded p-0.5 hover:text-[#475569]">
          <ChevronDown className="h-4 w-4" />
        </button>
      </div>
      {open && matches.length > 0 && (
        <div
          id={listId}
          role="listbox"
          className="absolute top-full right-0 left-0 z-30 mt-1 max-h-72 overflow-auto rounded-xl border border-[#E2E8F0] bg-white py-1 shadow-lg"
        >
          {matches.map((o, i) => (
            <button
              key={o.name}
              type="button"
              role="option"
              aria-selected={i === active}
              onMouseEnter={() => setActive(i)}
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => pick(o)}
              className={cn(
                "flex w-full items-center justify-between gap-3 px-3 py-2 text-left text-[13px]",
                i === active ? "bg-[#F0F7FF]" : "hover:bg-[#F8FAFC]",
              )}
            >
              <span className="font-medium text-[#0F172A]">{o.name}</span>
              <span className="shrink-0 text-[11px] text-[#94A3B8]">{o.hint}</span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
