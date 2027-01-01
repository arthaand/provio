"use client";

import { useQuery } from "@tanstack/react-query";
import { LoaderCircle, Search, X } from "lucide-react";
import { useEffect, useId, useMemo, useRef, useState } from "react";
import { ProductThumb } from "@/features/purchase/ui";
import type { InventorySyncRow } from "@/features/synchub/types";
import { api } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

export type MasterSkuOption = {
  variantId: string;
  sku: string;
  productName: string;
  variantName: string;
  imageUrl: string;
  available: number;
};

/**
 * Searchable picker for a PROViO master SKU (variant): type a SKU or product name, see matches with their
 * photo, variation and available stock, pick one with the mouse or the keyboard. Searches the server, so
 * it works with any catalogue size; stock rows from several warehouses are merged per variant.
 */
export function MasterSkuAutocomplete({
  value,
  onChange,
  required,
  id,
}: {
  value: MasterSkuOption | null;
  onChange: (opt: MasterSkuOption | null) => void;
  required?: boolean;
  id?: string;
}) {
  const { t } = useLocale();
  const listId = useId();
  const [text, setText] = useState("");
  const [debounced, setDebounced] = useState("");
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const boxRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const h = window.setTimeout(() => setDebounced(text.trim()), 250);
    return () => window.clearTimeout(h);
  }, [text]);

  // Close when clicking outside.
  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (boxRef.current && !boxRef.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [open]);

  const q = useQuery({
    queryKey: ["sync-hub", "master-sku-search", debounced],
    queryFn: () => {
      const sp = new URLSearchParams({ limit: "60" });
      if (debounced) sp.set("q", debounced);
      return api<{ items: InventorySyncRow[] }>(`/sync-hub/inventory?${sp.toString()}`);
    },
    enabled: open,
    staleTime: 30_000,
    placeholderData: (prev) => prev,
  });

  const options = useMemo(() => {
    const byVariant = new Map<string, MasterSkuOption>();
    for (const r of q.data?.items ?? []) {
      const cur = byVariant.get(r.variant_id);
      if (cur) {
        cur.available += r.available_stock;
        if (!cur.imageUrl && r.image_url) cur.imageUrl = r.image_url;
      } else {
        byVariant.set(r.variant_id, {
          variantId: r.variant_id,
          sku: r.master_sku,
          productName: r.product_name,
          variantName: r.variant_name && r.variant_name !== "Default" ? r.variant_name : "",
          imageUrl: r.image_url ?? "",
          available: r.available_stock,
        });
      }
    }
    return [...byVariant.values()].slice(0, 20);
  }, [q.data]);

  function pick(opt: MasterSkuOption) {
    onChange(opt);
    setOpen(false);
    setText("");
  }

  if (value) {
    return (
      <div className="flex items-center gap-3 rounded-xl border border-[#B3D7FF] bg-[#F0F7FF] p-2.5">
        <ProductThumb src={value.imageUrl} alt={value.productName} size={44} />
        <div className="min-w-0 flex-1">
          <p className="truncate text-[13px] font-semibold text-[#0F172A]" title={value.productName}>
            {value.productName}
          </p>
          <p className="truncate text-[11.5px] text-[#64748B]">
            <span className="font-mono text-[#007AFF]">{value.sku}</span>
            {value.variantName ? ` · ${value.variantName}` : ""}
          </p>
        </div>
        <button
          type="button"
          onClick={() => onChange(null)}
          className="inline-flex h-8 shrink-0 items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-2.5 text-[12px] font-semibold text-[#475569] hover:bg-[#F8FAFC]"
        >
          <X className="h-3.5 w-3.5" />
          {t("Ganti", "Change")}
        </button>
      </div>
    );
  }

  return (
    <div ref={boxRef} className="relative">
      <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#94A3B8]" />
      <input
        id={id}
        required={required}
        role="combobox"
        aria-expanded={open}
        aria-controls={listId}
        aria-autocomplete="list"
        autoComplete="off"
        value={text}
        onFocus={() => setOpen(true)}
        onChange={(e) => {
          setText(e.target.value);
          setOpen(true);
          setActive(0);
        }}
        onKeyDown={(e) => {
          if (e.key === "ArrowDown") {
            e.preventDefault();
            setOpen(true);
            setActive((i) => Math.min(i + 1, Math.max(0, options.length - 1)));
          } else if (e.key === "ArrowUp") {
            e.preventDefault();
            setActive((i) => Math.max(0, i - 1));
          } else if (e.key === "Enter" && open && options[active]) {
            e.preventDefault();
            pick(options[active]);
          } else if (e.key === "Escape") {
            setOpen(false);
          }
        }}
        placeholder={t("Ketik SKU atau nama produk...", "Type a SKU or product name...")}
        className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white pr-9 pl-9 text-[13px] focus:border-[#007AFF] focus:ring-4 focus:ring-[#007AFF]/15 focus:outline-none"
      />
      {q.isFetching && (
        <LoaderCircle className="absolute top-1/2 right-3 h-4 w-4 -translate-y-1/2 animate-spin text-[#007AFF]" />
      )}
      {open && (
        <ul
          id={listId}
          role="listbox"
          className="absolute z-50 mt-1.5 max-h-80 w-full overflow-y-auto rounded-xl border border-[#DCE3EE] bg-white p-1 shadow-[0_18px_40px_-14px_rgba(15,23,42,0.35)]"
        >
          {q.isLoading ? (
            <li className="flex items-center gap-2 px-3 py-3 text-[12.5px] text-[#64748B]">
              <LoaderCircle className="h-4 w-4 animate-spin text-[#007AFF]" />
              {t("Mencari...", "Searching...")}
            </li>
          ) : options.length === 0 ? (
            <li className="px-3 py-3 text-[12.5px] text-[#64748B]">
              {debounced
                ? t("Tidak ada SKU yang cocok dengan \"{q}\".", "No SKU matches \"{q}\".", { q: debounced })
                : t("Belum ada SKU.", "No SKUs yet.")}
            </li>
          ) : (
            options.map((o, i) => (
              <li
                key={o.variantId}
                role="option"
                aria-selected={i === active}
                onMouseEnter={() => setActive(i)}
                onMouseDown={(e) => {
                  // Keep focus on the input so the outside-click handler does not fire first.
                  e.preventDefault();
                  pick(o);
                }}
                className={cn(
                  "flex cursor-pointer items-center gap-2.5 rounded-lg px-2 py-1.5",
                  i === active ? "bg-[#E6F2FF]" : "hover:bg-[#F8FAFC]",
                )}
              >
                <ProductThumb src={o.imageUrl} alt={o.productName} size={38} />
                <div className="min-w-0 flex-1">
                  <p className="truncate text-[12.5px] font-semibold text-[#0F172A]">{o.productName}</p>
                  <p className="truncate text-[11px] text-[#64748B]">
                    <span className="font-mono text-[#007AFF]">{o.sku}</span>
                    {o.variantName ? ` · ${o.variantName}` : ""}
                  </p>
                </div>
                <span className="shrink-0 text-right text-[10.5px] text-[#64748B]">
                  {t("Stok", "Stock")}
                  <b className={cn("block text-[12px]", o.available > 0 ? "text-[#059669]" : "text-[#DC2626]")}>
                    {formatNumber(o.available)}
                  </b>
                </span>
              </li>
            ))
          )}
        </ul>
      )}
    </div>
  );
}
