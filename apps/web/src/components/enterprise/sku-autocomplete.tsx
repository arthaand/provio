"use client";

import { useQuery } from "@tanstack/react-query";
import { Loader2, Search, X } from "lucide-react";
import { useEffect, useId, useRef, useState } from "react";
import type { InventorySyncRow } from "@/features/synchub/types";
import { api } from "@/lib/api/client";
import { cn, formatNumber } from "@/lib/utils/format";

export type SkuOption = InventorySyncRow;

function useDebounced<T>(value: T, ms: number): T {
  const [v, setV] = useState(value);
  useEffect(() => {
    const t = setTimeout(() => setV(value), ms);
    return () => clearTimeout(t);
  }, [value, ms]);
  return v;
}

/**
 * Searches SENTRIX SKUs (variant SKU, parent SKU or product name) as the user
 * types and shows each match with its warehouse and stock. Picking one calls
 * onSelect with the full stock row.
 */
export function SkuAutocomplete({
  value,
  onChange,
  onSelect,
  placeholder = "Cari SKU atau nama produk…",
  className,
  inputClassName,
}: {
  value: string;
  onChange: (text: string) => void;
  onSelect: (row: SkuOption) => void;
  placeholder?: string;
  className?: string;
  inputClassName?: string;
}) {
  const listId = useId();
  const boxRef = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const term = useDebounced(value.trim(), 250);

  const query = useQuery({
    queryKey: ["sku-autocomplete", term],
    queryFn: () =>
      api<{ items: SkuOption[]; total: number }>(`/sync-hub/inventory?q=${encodeURIComponent(term)}&limit=12&offset=0`),
    enabled: open && term.length >= 2,
    staleTime: 30_000,
  });
  const options = query.data?.items ?? [];

  useEffect(() => setActive(0), [term]);

  useEffect(() => {
    function onDown(e: MouseEvent) {
      if (boxRef.current && !boxRef.current.contains(e.target as Node)) setOpen(false);
    }
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, []);

  function pick(row: SkuOption) {
    onSelect(row);
    setOpen(false);
  }

  function onKeyDown(e: React.KeyboardEvent<HTMLInputElement>) {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setOpen(true);
      setActive((i) => Math.min(i + 1, Math.max(0, options.length - 1)));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setActive((i) => Math.max(i - 1, 0));
    } else if (e.key === "Enter" && open && options[active]) {
      e.preventDefault();
      pick(options[active]);
    } else if (e.key === "Escape") {
      setOpen(false);
    }
  }

  const showList = open && term.length >= 2;

  return (
    <div ref={boxRef} className={cn("relative", className)}>
      <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#94A3B8]" />
      <input
        role="combobox"
        aria-expanded={showList}
        aria-controls={listId}
        aria-autocomplete="list"
        value={value}
        onChange={(e) => {
          onChange(e.target.value);
          setOpen(true);
        }}
        onFocus={() => setOpen(true)}
        onKeyDown={onKeyDown}
        placeholder={placeholder}
        autoComplete="off"
        className={cn(
          "h-10 w-full rounded-xl border border-[#CBD5E1] bg-white pr-8 pl-9 font-mono text-[13px] font-semibold",
          inputClassName,
        )}
      />
      {value && (
        <button
          type="button"
          aria-label="Hapus"
          onClick={() => {
            onChange("");
            setOpen(false);
          }}
          className="absolute top-1/2 right-2.5 -translate-y-1/2 rounded p-0.5 text-[#94A3B8] hover:text-[#475569]"
        >
          <X className="h-3.5 w-3.5" />
        </button>
      )}
      {showList && (
        <div
          id={listId}
          role="listbox"
          className="absolute top-full right-0 left-0 z-30 mt-1 max-h-80 min-w-[320px] overflow-auto rounded-xl border border-[#E2E8F0] bg-white py-1 shadow-lg"
        >
          {query.isFetching && options.length === 0 ? (
            <p className="flex items-center gap-2 px-3 py-2.5 text-[12px] text-[#64748B]">
              <Loader2 className="h-3.5 w-3.5 animate-spin" /> Mencari…
            </p>
          ) : options.length === 0 ? (
            <p className="px-3 py-2.5 text-[12px] text-[#64748B]">Tidak ada SKU yang cocok dengan “{term}”.</p>
          ) : (
            options.map((o, i) => (
              <button
                key={`${o.variant_id}-${o.warehouse_id}`}
                type="button"
                role="option"
                aria-selected={i === active}
                onMouseEnter={() => setActive(i)}
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => pick(o)}
                className={cn(
                  "flex w-full items-start justify-between gap-3 px-3 py-2 text-left",
                  i === active ? "bg-[#F0F7FF]" : "hover:bg-[#F8FAFC]",
                )}
              >
                <span className="min-w-0">
                  <span className="block font-mono text-[12.5px] font-bold text-[#0F172A]">{o.master_sku}</span>
                  <span className="block truncate text-[11.5px] text-[#64748B]">
                    {o.product_name}
                    {o.variant_name ? ` · ${o.variant_name}` : ""}
                  </span>
                </span>
                <span className="shrink-0 text-right">
                  <span className="block text-[12px] font-bold text-[#059669]">{formatNumber(o.available_stock)}</span>
                  <span className="block text-[10.5px] text-[#94A3B8]">tersedia · {o.warehouse_code}</span>
                </span>
              </button>
            ))
          )}
        </div>
      )}
    </div>
  );
}
