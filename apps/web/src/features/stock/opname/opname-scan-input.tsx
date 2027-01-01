"use client";

import { useQuery } from "@tanstack/react-query";
import { Loader2, ScanLine } from "lucide-react";
import { forwardRef, useEffect, useId, useMemo, useRef, useState } from "react";
import { ProductThumb } from "@/components/ui/product-thumb";
import { api } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

type LookupRow = {
  id: string;
  sku: string;
  product_name: string;
  image_url?: string;
  variant: string;
};

/**
 * The count sheet's scan field with product suggestions (photo, SKU, name).
 * Enter still submits what was typed, so a barcode scanner keeps working; a
 * suggestion is used only when clicked or chosen with the arrow keys. No stock
 * figures are shown, so a blind count stays blind.
 */
export const OpnameScanInput = forwardRef<
  HTMLInputElement,
  {
    value: string;
    onChange: (value: string) => void;
    /** A suggestion was chosen: record this SKU. */
    onPick: (sku: string) => void;
    /** SKUs (upper case) already on the count sheet. */
    onSheet: Set<string>;
  }
>(function OpnameScanInput({ value, onChange, onPick, onSheet }, ref) {
  const { t } = useLocale();
  const [debounced, setDebounced] = useState("");
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(-1); // -1: Enter submits the typed code
  const box = useRef<HTMLDivElement>(null);
  const listId = useId();

  useEffect(() => {
    const id = setTimeout(() => setDebounced(value.trim()), 200);
    return () => clearTimeout(id);
  }, [value]);

  useEffect(() => {
    const close = (e: MouseEvent) => {
      if (box.current && !box.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, []);

  const lookup = useQuery({
    queryKey: ["inventory-intelligence", "opname-lookup", debounced],
    queryFn: () => api<{ items: LookupRow[] }>("/inventory/intelligence", { query: { q: debounced, limit: 25 } }),
    enabled: open && debounced.length >= 2,
    staleTime: 30_000,
  });

  const options = useMemo(() => {
    const bySku = new Map<string, LookupRow>();
    for (const item of lookup.data?.items ?? []) {
      const key = item.sku.toUpperCase();
      if (!bySku.has(key)) bySku.set(key, item);
    }
    return [...bySku.values()].slice(0, 10);
  }, [lookup.data]);

  const showList = open && debounced.length >= 2 && value.trim().length >= 2;

  function pick(item: LookupRow) {
    setOpen(false);
    setActive(-1);
    onPick(item.sku);
  }

  return (
    <div ref={box} className="relative flex-1">
      <ScanLine className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#007AFF]" />
      <input
        ref={ref}
        value={value}
        onChange={(e) => {
          onChange(e.target.value);
          setOpen(true);
          setActive(-1);
        }}
        onFocus={() => setOpen(true)}
        onKeyDown={(e) => {
          if (e.key === "ArrowDown" && options.length) {
            e.preventDefault();
            setOpen(true);
            setActive((i) => Math.min(i + 1, options.length - 1));
          } else if (e.key === "ArrowUp" && options.length) {
            e.preventDefault();
            setActive((i) => Math.max(i - 1, -1));
          } else if (e.key === "Enter") {
            if (showList && active >= 0 && options[active]) {
              e.preventDefault();
              pick(options[active]);
            } else {
              setOpen(false); // the form submits the typed code
            }
          } else if (e.key === "Escape") {
            setOpen(false);
          }
        }}
        role="combobox"
        aria-expanded={showList}
        aria-controls={listId}
        aria-autocomplete="list"
        aria-label={t("Scan barcode atau cari produk", "Scan a barcode or search a product")}
        placeholder={t("Scan barcode, ketik SKU atau nama produk, lalu Enter", "Scan a barcode, type a SKU or product name, then Enter")}
        autoComplete="off"
        className="h-10 w-full rounded-xl border border-[#B3D7FF] bg-white pr-3 pl-9 font-mono text-[13px]"
      />
      {showList && (
        <div
          id={listId}
          role="listbox"
          className="absolute top-[calc(100%+4px)] right-0 left-0 z-30 max-h-80 overflow-y-auto rounded-xl border border-[#E2E8F0] bg-white shadow-lg"
        >
          {lookup.isLoading ? (
            <p className="flex items-center gap-2 px-3 py-3 text-[12px] text-[#64748B]">
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
              {t("Mencari…", "Searching…")}
            </p>
          ) : options.length === 0 ? (
            <p className="px-3 py-3 text-[12px] text-[#64748B]">{t("Produk tidak ditemukan.", "No product found.")}</p>
          ) : (
            options.map((item, i) => (
              <button
                key={item.id}
                type="button"
                role="option"
                aria-selected={i === active}
                onMouseEnter={() => setActive(i)}
                onMouseDown={(e) => e.preventDefault()} // keep focus in the field
                onClick={() => pick(item)}
                className={cn(
                  "flex w-full items-center gap-2.5 border-b border-[#F1F5F9] px-3 py-2 text-left text-[12px] last:border-b-0",
                  i === active ? "bg-[#EFF6FF]" : "hover:bg-[#F8FAFC]",
                )}
              >
                <ProductThumb url={item.image_url} className="h-11 w-11" />
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-mono font-semibold text-[#0F172A]">{item.sku}</span>
                  <span className="block truncate text-[11px] text-[#64748B]">
                    {item.product_name}
                    {item.variant && item.variant !== "Default" ? ` · ${item.variant}` : ""}
                  </span>
                </span>
                {onSheet.has(item.sku.toUpperCase()) ? (
                  <span className="shrink-0 rounded-full bg-[#ECFDF5] px-2 py-0.5 text-[10.5px] font-semibold text-[#047857]">
                    {t("Di lembar hitung", "On the sheet")}
                  </span>
                ) : (
                  <span className="shrink-0 rounded-full bg-[#FFF7ED] px-2 py-0.5 text-[10.5px] font-semibold text-[#C2410C]">
                    {t("Akan ditambahkan", "Will be added")}
                  </span>
                )}
              </button>
            ))
          )}
        </div>
      )}
    </div>
  );
});
