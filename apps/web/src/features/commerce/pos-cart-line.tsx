"use client";

import { Minus, PackagePlus, Plus, Trash2 } from "lucide-react";
import { useState } from "react";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

/** Product image with a neutral placeholder when there is no URL or the image fails to load (never shows alt text). */
export function PosThumb({
  src,
  alt,
  className,
}: {
  src?: string;
  alt: string;
  className?: string;
}) {
  const [broken, setBroken] = useState(false);
  if (!src || broken) {
    return (
      <span
        aria-hidden
        className={cn(
          "flex shrink-0 items-center justify-center rounded-xl border border-[#E2E8F0] bg-gradient-to-br from-[#F8FAFC] to-[#E2E8F0] text-[#94A3B8]",
          className,
        )}
      >
        <PackagePlus className="h-1/4 w-1/4 min-h-3.5 min-w-3.5" />
      </span>
    );
  }
  return (
    // eslint-disable-next-line @next/next/no-img-element
    <img
      src={src}
      alt={alt}
      loading="lazy"
      onError={() => setBroken(true)}
      className={cn(
        "shrink-0 rounded-xl border border-[#E2E8F0] bg-white object-cover",
        className,
      )}
    />
  );
}

export type PosCartLineData = {
  key: string;
  sku: string;
  product_name: string;
  variation_name: string;
  quantity: number;
  unit_price: number;
  line_discount: number;
  available_qty: number | null;
  image_url: string;
};

export function PosCartLine({
  line,
  highlighted,
  onQuantity,
  onPrice,
  onRemove,
}: {
  line: PosCartLineData;
  highlighted: boolean;
  onQuantity: (qty: number) => void;
  onPrice: (price: number) => void;
  onRemove: () => void;
}) {
  const { t } = useLocale();
  const overStock =
    line.available_qty !== null && line.quantity > line.available_qty;
  const lineTotal = Math.max(
    0,
    line.quantity * line.unit_price - line.line_discount,
  );

  return (
    <div
      id={`pos-cart-${line.key}`}
      className={cn(
        "group relative overflow-hidden rounded-2xl border bg-white transition-all duration-300",
        highlighted
          ? "border-[#7DD3FC] shadow-[0_0_0_3px_rgba(2,132,199,0.15)]"
          : overStock
            ? "border-[#FECACA]"
            : "border-[#E6ECF5] hover:border-[#CBD5E1] hover:shadow-md",
      )}
    >
      {/* accent bar */}
      <span
        aria-hidden
        className={cn(
          "absolute inset-y-0 left-0 w-1",
          overStock
            ? "bg-[#EF4444]"
            : highlighted
              ? "bg-[#0284C7]"
              : "bg-transparent group-hover:bg-[#BAE6FD]",
        )}
      />

      <div className="flex gap-3 p-3 pl-3.5">
        <div className="relative">
          <PosThumb
            src={line.image_url}
            alt={line.product_name}
            className="h-[72px] w-[72px]"
          />
        </div>

        <div className="min-w-0 flex-1">
          <div className="flex items-start gap-2">
            <p
              className="line-clamp-2 flex-1 text-[12.5px] leading-snug font-bold text-[#0F172A]"
              title={line.product_name}
            >
              {line.product_name}
            </p>
            <button
              type="button"
              onClick={onRemove}
              aria-label={t("Hapus {name}", "Remove {name}", {
                name: line.product_name,
              })}
              title={t("Hapus", "Remove")}
              className="-mt-0.5 -mr-1 rounded-lg p-1.5 text-[#CBD5E1] transition hover:bg-[#FEF2F2] hover:text-[#DC2626]"
            >
              <Trash2 className="h-4 w-4" />
            </button>
          </div>

          <div className="mt-1.5 flex flex-wrap items-center gap-1">
            <span className="rounded-md bg-[#F1F5F9] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[#475569]">
              {line.sku}
            </span>
            {line.variation_name && (
              <span className="max-w-[140px] truncate rounded-md bg-[#EFF6FF] px-1.5 py-0.5 text-[10.5px] font-semibold text-[#1D4ED8]">
                {line.variation_name}
              </span>
            )}
            {line.available_qty !== null && (
              <span
                className={cn(
                  "rounded-md px-1.5 py-0.5 text-[10.5px] font-semibold tabular-nums",
                  overStock
                    ? "bg-[#FEF2F2] text-[#DC2626]"
                    : "bg-[#ECFDF5] text-[#047857]",
                )}
              >
                {overStock
                  ? t("Stok {n}, kurang!", "Only {n} in stock", {
                      n: formatNumber(line.available_qty),
                    })
                  : t("Stok {n}", "Stock {n}", {
                      n: formatNumber(line.available_qty),
                    })}
              </span>
            )}
          </div>
        </div>
      </div>

      {/* controls */}
      <div className="flex flex-wrap items-center gap-2 border-t border-[#F1F5F9] bg-[#FAFBFD] px-3 py-2">
        <div className="inline-flex items-center rounded-full border border-[#DCE3EE] bg-white p-0.5 shadow-xs">
          <button
            type="button"
            aria-label={t("Kurangi jumlah", "Decrease quantity")}
            disabled={line.quantity <= 1}
            onClick={() => onQuantity(Math.max(1, line.quantity - 1))}
            className="flex h-6 w-6 items-center justify-center rounded-full text-[#475569] transition hover:bg-[#F1F5F9] disabled:opacity-30"
          >
            <Minus className="h-3 w-3" />
          </button>
          <span className="w-8 text-center font-mono text-[13px] font-bold text-[#0F172A] tabular-nums">
            {line.quantity}
          </span>
          <button
            type="button"
            aria-label={t("Tambah jumlah", "Increase quantity")}
            onClick={() => onQuantity(line.quantity + 1)}
            className="flex h-6 w-6 items-center justify-center rounded-full bg-[#0284C7] text-white transition hover:bg-[#0369A1]"
          >
            <Plus className="h-3 w-3" />
          </button>
        </div>

        <label className="flex h-8 items-center rounded-lg border border-[#DCE3EE] bg-white pl-2 focus-within:border-[#0284C7] focus-within:ring-2 focus-within:ring-[#0284C7]/15">
          <span className="text-[11px] font-semibold text-[#94A3B8]">Rp</span>
          <input
            type="text"
            inputMode="numeric"
            value={formatNumber(line.unit_price)}
            aria-label={t("Harga satuan", "Unit price")}
            onChange={(e) =>
              onPrice(Number(e.target.value.replace(/\D/g, "")) || 0)
            }
            className="h-full w-[88px] bg-transparent px-1.5 text-right font-mono text-[12.5px] font-bold text-[#0F172A] focus:outline-none"
          />
          <span className="pr-2 text-[10.5px] text-[#94A3B8]">
            /{t("pcs", "pc")}
          </span>
        </label>

        <div className="ml-auto text-right">
          <p className="text-[10px] font-semibold tracking-wide text-[#94A3B8] uppercase">
            {t("Subtotal", "Subtotal")}
          </p>
          <p className="font-mono text-[14px] leading-tight font-extrabold text-[#0F172A] tabular-nums">
            {formatIDR(lineTotal)}
          </p>
        </div>
      </div>
    </div>
  );
}
