"use client";

import { useQuery } from "@tanstack/react-query";
import { LoaderCircle, Search, X } from "lucide-react";
import { useEffect, useId, useRef, useState } from "react";
import { ProductThumb } from "@/features/purchase/ui";
import type { UnmappedChannelSKURow } from "@/features/synchub/types";
import { api } from "@/lib/api/client";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

export type ChannelListingOption = {
  externalProductId: string;
  externalVariantId: string;
  externalSku: string;
  listingName: string;
  variantName: string;
  imageUrl: string;
};

export const listingFromRow = (r: UnmappedChannelSKURow): ChannelListingOption => ({
  externalProductId: r.external_product_id,
  externalVariantId: r.external_variant_id,
  externalSku: r.external_sku,
  listingName: r.listing_name,
  variantName: r.variant_name && r.variant_name !== "Default" ? r.variant_name : "",
  imageUrl: r.image_url ?? "",
});

/**
 * Searchable picker over the listings of one marketplace account that are not mapped yet (imported by
 * the catalogue pull). Picking one fills the marketplace product ID, variant ID and SKU, so they are never
 * typed by hand.
 */
export function ChannelListingAutocomplete({
  accountId,
  value,
  onChange,
  id,
}: {
  accountId: string;
  value: ChannelListingOption | null;
  onChange: (opt: ChannelListingOption | null) => void;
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

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (boxRef.current && !boxRef.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [open]);

  const q = useQuery({
    queryKey: ["sync-hub", "sku-unmapped", "picker", accountId, debounced],
    queryFn: () => {
      const sp = new URLSearchParams({ account_id: accountId });
      if (debounced) sp.set("q", debounced);
      return api<{ items: UnmappedChannelSKURow[] }>(`/sync-hub/sku-mappings/unmapped?${sp.toString()}`);
    },
    enabled: open && !!accountId,
    staleTime: 30_000,
    placeholderData: (prev) => prev,
  });
  const options = (q.data?.items ?? []).slice(0, 30);

  function pick(r: UnmappedChannelSKURow) {
    onChange(listingFromRow(r));
    setOpen(false);
    setText("");
  }

  if (value) {
    return (
      <div className="flex items-center gap-3 rounded-xl border border-[#BBF7D0] bg-[#F0FDF4] p-2.5">
        <ProductThumb src={value.imageUrl} alt={value.listingName} size={44} />
        <div className="min-w-0 flex-1">
          <p className="truncate text-[13px] font-semibold text-[#0F172A]" title={value.listingName}>
            {value.listingName}
            {value.variantName && <span className="font-normal text-[#64748B]"> · {value.variantName}</span>}
          </p>
          <p className="truncate font-mono text-[11px] text-[#64748B]">
            {value.externalSku || "—"} · ID {value.externalProductId}
            {value.externalVariantId ? ` / ${value.externalVariantId}` : ""}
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
        role="combobox"
        aria-expanded={open}
        aria-controls={listId}
        aria-autocomplete="list"
        autoComplete="off"
        disabled={!accountId}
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
        placeholder={
          accountId
            ? t("Cari nama listing, SKU, atau ID produk...", "Search listing name, SKU or product ID...")
            : t("Pilih akun marketplace dulu", "Choose a marketplace account first")
        }
        className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white pr-9 pl-9 text-[13px] focus:border-[#007AFF] focus:ring-4 focus:ring-[#007AFF]/15 focus:outline-none disabled:bg-[#F8FAFC]"
      />
      {q.isFetching && (
        <LoaderCircle className="absolute top-1/2 right-3 h-4 w-4 -translate-y-1/2 animate-spin text-[#007AFF]" />
      )}
      {open && accountId && (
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
                ? t("Tidak ada listing yang cocok dengan \"{q}\".", "No listing matches \"{q}\".", { q: debounced })
                : t(
                    "Semua listing akun ini sudah dipetakan, atau katalog belum ditarik.",
                    "Every listing of this account is mapped, or the catalogue has not been pulled yet.",
                  )}
            </li>
          ) : (
            options.map((r, i) => (
              <li
                key={r.channel_variant_id}
                role="option"
                aria-selected={i === active}
                onMouseEnter={() => setActive(i)}
                onMouseDown={(e) => {
                  e.preventDefault();
                  pick(r);
                }}
                className={cn(
                  "flex cursor-pointer items-center gap-2.5 rounded-lg px-2 py-1.5",
                  i === active ? "bg-[#E6F2FF]" : "hover:bg-[#F8FAFC]",
                )}
              >
                <ProductThumb src={r.image_url} alt={r.listing_name} size={38} />
                <div className="min-w-0 flex-1">
                  <p className="truncate text-[12.5px] font-semibold text-[#0F172A]">
                    {r.listing_name}
                    {r.variant_name && r.variant_name !== "Default" && (
                      <span className="font-normal text-[#64748B]"> · {r.variant_name}</span>
                    )}
                  </p>
                  <p className="truncate font-mono text-[11px] text-[#64748B]">
                    {r.external_sku || "—"} · ID {r.external_product_id}
                  </p>
                </div>
                <span className="shrink-0 text-right text-[10.5px] text-[#64748B]">
                  {formatIDR(r.selling_price)}
                  <b className="block text-[11.5px] text-[#0F172A]">
                    {t("Stok {n}", "Stock {n}", { n: formatNumber(r.channel_qty) })}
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
