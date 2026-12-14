"use client";

// Parent SKU of a supplier's product link: type a SKU or a product name, pick the master
// product. Searches GET /api/v1/purchase/parent-skus.

import { ImageOff, Package, Search, X } from "lucide-react";
import { useEffect, useId, useRef, useState } from "react";
import type { ParentSKU } from "@/features/purchase/api";
import { api } from "@/lib/api/client";
import { cn } from "@/lib/utils/format";

export function ParentSkuPicker({
  value,
  productName,
  productImageUrl,
  onChange,
  ariaLabel,
}: {
  value: string;
  productName?: string;
  productImageUrl?: string;
  onChange: (sku: string, name?: string, imageUrl?: string) => void;
  ariaLabel: string;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [items, setItems] = useState<ParentSKU[]>([]);
  const [loading, setLoading] = useState(false);
  const [active, setActive] = useState(0);
  const box = useRef<HTMLDivElement>(null);
  const listId = useId();

  useEffect(() => {
    if (!open) return;
    let alive = true;
    setLoading(true);
    const t = window.setTimeout(() => {
      api<{ items: ParentSKU[] }>("/purchase/parent-skus", { query: { q: query.trim(), limit: "20" } })
        .then((res) => alive && setItems(res.items ?? []))
        .catch(() => alive && setItems([]))
        .finally(() => alive && setLoading(false));
    }, 250);
    return () => {
      alive = false;
      window.clearTimeout(t);
    };
  }, [query, open]);

  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => {
      if (box.current && !box.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);

  const pick = (p: ParentSKU) => {
    onChange(p.sku, p.name, p.imageUrl);
    setOpen(false);
    setQuery("");
  };

  return (
    <div ref={box} className="relative min-w-0">
      {value && !open ? (
        <div className="flex h-9 items-center gap-2 rounded-lg border border-[#BFDBFE] bg-[#F5FAFF] px-2.5">
          {productImageUrl ? (
            // eslint-disable-next-line @next/next/no-img-element -- master product images can use external hosts
            <img src={productImageUrl} alt="" width={28} height={28} className="h-7 w-7 shrink-0 rounded-md object-cover" />
          ) : (
            <Package className="h-4 w-4 shrink-0 text-[#007AFF]" />
          )}
          <button
            type="button"
            onClick={() => setOpen(true)}
            className="min-w-0 flex-1 truncate text-left text-[12.5px]"
            title={productName ? `${value} · ${productName}` : value}
          >
            <span className="font-mono font-semibold text-[#0F172A]">{value}</span>
            {productName && <span className="text-[#64748B]"> · {productName}</span>}
          </button>
          <button type="button" onClick={() => onChange("", "", "")} aria-label="Hapus SKU induk" className="rounded p-0.5 text-[#94A3B8] hover:text-[#DC2626]">
            <X className="h-3.5 w-3.5" />
          </button>
        </div>
      ) : (
        <div className="relative">
          <Search className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-[#94A3B8]" />
          <input
            role="combobox"
            aria-expanded={open}
            aria-controls={listId}
            aria-label={ariaLabel}
            value={query}
            autoFocus={open && !!value}
            onFocus={() => setOpen(true)}
            onChange={(e) => {
              setQuery(e.target.value);
              setActive(0);
              setOpen(true);
            }}
            onKeyDown={(e) => {
              if (e.key === "ArrowDown") {
                e.preventDefault();
                setActive((i) => Math.min(i + 1, items.length - 1));
              } else if (e.key === "ArrowUp") {
                e.preventDefault();
                setActive((i) => Math.max(i - 1, 0));
              } else if (e.key === "Enter") {
                e.preventDefault(); // never submits the supplier form
                if (items[active]) pick(items[active]);
              } else if (e.key === "Escape") {
                setOpen(false);
              }
            }}
            placeholder="Cari SKU atau nama produk"
            className="h-9 w-full rounded-lg border border-[#DCE3EE] bg-white pr-2.5 pl-8 text-[12.5px] text-[#0F172A] outline-none focus:border-[#007AFF] focus:ring-2 focus:ring-[#007AFF]/15"
          />
        </div>
      )}
      {open && (
        <ul id={listId} role="listbox" className="absolute right-0 left-0 z-30 mt-1 max-h-72 min-w-[280px] overflow-y-auto rounded-xl border border-[#DCE3EE] bg-white p-1 shadow-lg">
          {loading && items.length === 0 && <li className="px-3 py-2.5 text-[12px] text-[#64748B]">Mencari…</li>}
          {!loading && items.length === 0 && <li className="px-3 py-2.5 text-[12px] text-[#64748B]">SKU induk tidak ditemukan di Master SKU.</li>}
          {items.map((p, i) => (
            <li
              key={p.sku}
              role="option"
              aria-selected={p.sku === value}
              onMouseDown={(e) => {
                e.preventDefault();
                pick(p);
              }}
              onMouseEnter={() => setActive(i)}
              className={cn("flex cursor-pointer items-center gap-2.5 rounded-lg px-2 py-1.5", i === active && "bg-[#F1F5F9]")}
            >
              {p.imageUrl ? (
                // eslint-disable-next-line @next/next/no-img-element -- marketplace images from many hosts
                <img src={p.imageUrl} alt="" width={32} height={32} loading="lazy" className="h-8 w-8 shrink-0 rounded-md object-cover" />
              ) : (
                <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md bg-[#F1F5F9] text-[#94A3B8]">
                  <ImageOff className="h-3.5 w-3.5" />
                </span>
              )}
              <span className="min-w-0 flex-1">
                <span className="block truncate font-mono text-[12px] font-semibold text-[#0F172A]">{p.sku}</span>
                <span className="block truncate text-[11.5px] text-[#64748B]">{p.name}</span>
              </span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
