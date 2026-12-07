"use client";

import { ArrowLeft, ImageOff, Search } from "lucide-react";
import Link from "next/link";
import { useMemo, useState } from "react";
import type { MasterSkuRecord } from "@/lib/enterprise/mock-data";
import { cn, formatNumber } from "@/lib/utils/format";

export const inputCls =
  "h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] focus:border-[#007AFF] focus:outline-none disabled:bg-[#F8FAFC] disabled:text-[#94A3B8]";
export const textareaCls =
  "w-full rounded-xl border border-[#CBD5E1] bg-white p-3 text-[13px] focus:border-[#007AFF] focus:outline-none";
export const primaryBtn =
  "inline-flex h-10 items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[13px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60";
export const secondaryBtn =
  "inline-flex h-10 items-center justify-center gap-1.5 rounded-xl border border-[#CBD5E1] bg-white px-4 text-[13px] font-semibold text-[#334155] hover:bg-[#F8FAFC] disabled:opacity-60";

export function todayISO(): string {
  const d = new Date();
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

export function BackLink({ href, label }: { href: string; label: string }) {
  return (
    <Link
      href={href}
      className="inline-flex items-center gap-1.5 text-[12.5px] font-semibold text-[#007AFF] hover:underline"
    >
      <ArrowLeft className="h-3.5 w-3.5" />
      <span>{label}</span>
    </Link>
  );
}

export function FormSection({
  title,
  description,
  children,
  actions,
  className,
}: {
  title: string;
  description?: string;
  children: React.ReactNode;
  actions?: React.ReactNode;
  className?: string;
}) {
  return (
    <section className={cn("rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs", className)}>
      <div className="mb-4 flex flex-wrap items-start justify-between gap-2">
        <div>
          <h2 className="text-[14px] font-bold text-[#0F172A]">{title}</h2>
          {description && <p className="mt-0.5 text-[12px] text-[#64748B]">{description}</p>}
        </div>
        {actions}
      </div>
      {children}
    </section>
  );
}

export function Field({
  label,
  required,
  hint,
  className,
  children,
}: {
  label: string;
  required?: boolean;
  hint?: string;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <div className={className}>
      <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">
        {label}
        {required && <span className="text-[#DC2626]"> *</span>}
      </label>
      {children}
      {hint && <p className="mt-1 text-[11px] text-[#64748B]">{hint}</p>}
    </div>
  );
}

export function ErrorBanner({ message }: { message: string | null }) {
  if (!message) return null;
  return (
    <div className="rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-2.5 text-[13px] font-medium text-[#991B1B]">
      {message}
    </div>
  );
}

export function LoadingCard({ text = "Memuat data..." }: { text?: string }) {
  return (
    <div className="rounded-2xl border border-[#E6ECF5] bg-white p-8 text-center text-[13px] text-[#64748B]">
      {text}
    </div>
  );
}

/**
 * Searchable SKU picker over the central product master. Shows at most 25 matches,
 * so it stays fast with thousands of SKUs.
 */
/** Product photo thumbnail; a neutral icon when there is no image or it fails to load. */
export function ProductThumb({ src, alt, size = 40, className }: { src?: string; alt: string; size?: number; className?: string }) {
  const [failed, setFailed] = useState(false);
  const style = { width: size, height: size };
  if (!src || failed) {
    return (
      <span
        style={style}
        aria-hidden="true"
        className={cn("flex shrink-0 items-center justify-center rounded-lg border border-[#E2E8F0] bg-[#F1F5F9] text-[#94A3B8]", className)}
      >
        <ImageOff className="h-1/2 w-1/2" />
      </span>
    );
  }
  return (
    // eslint-disable-next-line @next/next/no-img-element
    <img
      src={src}
      alt={alt}
      loading="lazy"
      style={style}
      onError={() => setFailed(true)}
      className={cn("shrink-0 rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] object-cover", className)}
    />
  );
}

export function SkuPicker({
  products,
  value,
  onSelect,
  excludeIds,
  placeholder = "Cari SKU, nama produk, atau variasi...",
}: {
  products: MasterSkuRecord[];
  value: MasterSkuRecord | null;
  onSelect: (p: MasterSkuRecord) => void;
  excludeIds?: Set<string>;
  placeholder?: string;
}) {
  const [query, setQuery] = useState("");
  const [open, setOpen] = useState(false);

  const matches = useMemo(() => {
    const q = query.trim().toLowerCase();
    const pool = products.filter((p) => !excludeIds?.has(p.id) || p.id === value?.id);
    if (!q) return pool.slice(0, 25);
    return pool
      .filter(
        (p) =>
          p.sku.toLowerCase().includes(q) ||
          p.productName.toLowerCase().includes(q) ||
          p.variant.toLowerCase().includes(q) ||
          (p.barcode ?? "").toLowerCase().includes(q),
      )
      .slice(0, 25);
  }, [products, query, excludeIds, value]);

  return (
    <div className="relative">
      <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#94A3B8]" />
      <input
        value={open ? query : value ? `${value.sku} — ${value.productName}` : ""}
        onFocus={() => {
          setOpen(true);
          setQuery("");
        }}
        onBlur={() => window.setTimeout(() => setOpen(false), 150)}
        onChange={(e) => {
          setQuery(e.target.value);
          setOpen(true);
        }}
        placeholder={placeholder}
        className={cn(inputCls, "pl-9")}
      />
      {value && !open && value.variant && value.variant !== "Default" && (
        <p className="mt-0.5 truncate text-[11px] text-[#64748B]">Variasi: {value.variant}</p>
      )}
      {open && (
        <div className="absolute z-50 mt-1 max-h-72 w-full overflow-y-auto rounded-xl border border-[#CBD5E1] bg-white p-1 shadow-xl">
          {matches.length === 0 ? (
            <p className="px-3 py-4 text-center text-[12px] text-[#64748B]">
              Tidak ada SKU yang cocok dengan &ldquo;{query}&rdquo;
            </p>
          ) : (
            matches.map((p) => (
              <button
                key={p.id}
                type="button"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => {
                  onSelect(p);
                  setOpen(false);
                }}
                className="flex w-full items-center justify-between gap-2 rounded-lg px-3 py-2 text-left hover:bg-[#E6F2FF]"
              >
                <div className="flex min-w-0 items-center gap-2.5">
                  <ProductThumb src={p.imageUrl} alt={p.productName} size={36} />
                  <div className="min-w-0">
                    <p className="truncate font-mono text-[12px] font-bold text-[#007AFF]">{p.sku}</p>
                    <p className="truncate text-[12px] text-[#0F172A]">{p.productName}</p>
                    {p.variant && p.variant !== "Default" && (
                      <p className="truncate text-[11px] text-[#64748B]">{p.variant}</p>
                    )}
                  </div>
                </div>
                <span className="shrink-0 rounded-md bg-[#F0FDF4] px-2 py-0.5 font-mono text-[11px] font-bold text-[#059669]">
                  {formatNumber(p.physicalStock)}
                </span>
              </button>
            ))
          )}
        </div>
      )}
    </div>
  );
}
