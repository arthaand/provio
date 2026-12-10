"use client";

import { Loader2, Search, X } from "lucide-react";
import { useMemo, useState } from "react";
import { ProductThumb } from "@/features/purchase/ui";
import { reportError, useReportProducts } from "@/features/settings/reports-api";
import { cn, formatNumber } from "@/lib/utils/format";

const SHOWN = 60;
/** Same limit as maxProducts in services/api/internal/reports. */
export const MAX_REPORT_PRODUCTS = 200;

/** Picks the products a report is limited to, from the stores it covers. */
export function ReportProducts({ storeIds, savedNames, value, onChange }: {
  /** Empty = every store. */
  storeIds: string[];
  savedNames: Record<string, string>;
  value: string[];
  onChange: (ids: string[]) => void;
}) {
  const [query, setQuery] = useState("");
  const inStores = useReportProducts(storeIds);
  // Names of chosen products that the chosen stores do not sell.
  const everywhere = useReportProducts([]);
  const products = useMemo(() => inStores.data?.items ?? [], [inStores.data]);
  const sold = useMemo(() => new Set(products.map((p) => p.id)), [products]);
  const names = useMemo(() => new Map([...Object.entries(savedNames), ...(everywhere.data?.items ?? []).map((p) => [p.id, p.name] as const)]), [everywhere.data, savedNames]);
  const chosen = new Set(value);

  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  const matches = products.filter((p) => words.every((w) => `${p.name} ${p.sku}`.toLowerCase().includes(w)));
  const full = value.length >= MAX_REPORT_PRODUCTS;
  const outside = inStores.data ? value.filter((id) => !sold.has(id)) : [];

  return (
    <div className="mt-3 space-y-3">
      {value.length > 0 && (
        <div>
          <div className="mb-2 flex items-center gap-3 text-[12.5px]">
            <span className="font-semibold text-[#0F172A]">{formatNumber(value.length)} produk dipilih</span>
            <button type="button" onClick={() => onChange([])} className="font-semibold text-[#007AFF] hover:underline">
              Kosongkan
            </button>
          </div>
          <ul className="flex max-h-36 flex-wrap gap-2 overflow-y-auto">
            {value.map((id) => {
              const name = names.get(id) ?? (everywhere.isPending ? "Memuat…" : "Produk sudah dihapus");
              const missing = outside.includes(id);
              return (
                <li
                  key={id}
                  className={cn("inline-flex min-h-8 max-w-full items-center gap-1.5 rounded-lg border py-1 pr-1 pl-2.5 text-[12.5px]", missing ? "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]" : "border-[#DCE3EE] bg-[#F8FAFC] text-[#0F172A]")}
                >
                  <span className="max-w-[260px] truncate" title={name}>
                    {name}
                  </span>
                  <button type="button" aria-label={`Keluarkan ${name}`} onClick={() => onChange(value.filter((x) => x !== id))} className="rounded p-1 text-[#64748B] hover:bg-[#E2E8F0]">
                    <X className="h-3.5 w-3.5" />
                  </button>
                </li>
              );
            })}
          </ul>
          {outside.length > 0 && (
            <p className="mt-2 text-[12px] text-[#92400E]">
              {formatNumber(outside.length)} produk berwarna kuning tidak dijual di toko yang dipilih atau sudah dihapus, jadi tidak menambah angka laporan.
            </p>
          )}
        </div>
      )}

      <div className="relative max-w-lg">
        <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#64748B]" />
        <input
          type="search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          aria-label="Cari produk"
          placeholder="Cari nama produk atau SKU induk"
          className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white pr-3 pl-9 text-[13px] text-[#0F172A] focus:border-[#007AFF] focus:outline-none"
        />
      </div>

      {inStores.isError ? (
        <p className="text-[12.5px] text-[#B91C1C]">
          {reportError(inStores.error)}{" "}
          <button type="button" className="font-semibold underline" onClick={() => void inStores.refetch()}>
            Coba lagi
          </button>
        </p>
      ) : inStores.isPending ? (
        <p className="flex items-center gap-2 text-[12.5px] text-[#64748B]">
          <Loader2 className="h-4 w-4 animate-spin" /> Memuat produk…
        </p>
      ) : matches.length === 0 ? (
        <p className="text-[12.5px] text-[#64748B]">{products.length === 0 ? "Toko yang dipilih belum punya produk." : "Tidak ada produk yang cocok."}</p>
      ) : (
        <>
          <ul className="max-h-80 divide-y divide-[#EEF2F7] overflow-y-auto rounded-xl border border-[#E2E8F0]">
            {matches.slice(0, SHOWN).map((p) => {
              const on = chosen.has(p.id);
              const disabled = !on && full;
              return (
                <li key={p.id}>
                  <label className={cn("flex items-center gap-3 px-3 py-2", disabled ? "opacity-50" : "cursor-pointer hover:bg-[#F8FAFC]", on && "bg-[#EFF6FF]")}>
                    <input
                      type="checkbox"
                      checked={on}
                      disabled={disabled}
                      onChange={(e) => onChange(e.target.checked ? [...value, p.id] : value.filter((x) => x !== p.id))}
                      className="h-4 w-4 shrink-0 accent-[#007AFF]"
                    />
                    <ProductThumb src={p.image_url} alt="" size={36} />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-[12.5px] font-semibold text-[#0F172A]" title={p.name}>
                        {p.name}
                      </span>
                      <span className="block truncate font-mono text-[11px] text-[#64748B]">{p.sku}</span>
                    </span>
                    <span className="shrink-0 text-right text-[11.5px] text-[#64748B]">{p.sold_30d > 0 ? `${formatNumber(p.sold_30d)} terjual` : "Belum terjual"}</span>
                  </label>
                </li>
              );
            })}
          </ul>
          <p className="text-[12px] text-[#64748B]">
            {full
              ? `Batas ${MAX_REPORT_PRODUCTS} produk per laporan tercapai.`
              : matches.length > SHOWN
                ? `Menampilkan ${SHOWN} dari ${formatNumber(matches.length)} produk, terlaris dulu (30 hari terakhir). Cari untuk menemukan yang lain.`
                : "Diurutkan dari yang terlaris 30 hari terakhir."}
          </p>
        </>
      )}
    </div>
  );
}
