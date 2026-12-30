"use client";

import { Calculator, X } from "lucide-react";
import { useEffect } from "react";
import { createPortal } from "react-dom";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

/** One order's net profit as /finance/settlements?include_profit=true returns it. */
export type ProfitBreakdownRow = {
  order_id: string;
  external_order_sn: string;
  product_names?: string[];
  total_qty?: number;
  net_sales: number;
  cogs: number;
  missing_hpp?: boolean;
  marketplace_fees: number;
  allocated_ad_spend: number;
  per_order_costs: number;
  allocated_operating_costs: number;
  profit_contribution: number;
};

export function returnOnHPP(profit: number, cogs: number): string {
  if (!(cogs > 0)) return "—";
  const pct = (profit / cogs) * 100;
  return `${pct >= 0 ? "+" : ""}${pct.toFixed(1)}%`;
}

const TXT = {
  title: ["Rincian Profit Bersih", "Net Profit Breakdown"],
  order: ["Pesanan", "Order"],
  close: ["Tutup rincian", "Close breakdown"],
  products: ["Produk", "Products"],
  qty: ["Total qty: {n} unit", "Total qty: {n} units"],
  netSales: ["Penjualan bersih", "Net sales"],
  hpp: ["HPP", "COGS"],
  fees: ["Biaya marketplace", "Marketplace fees"],
  ads: ["Iklan produk ini", "Ads for these products"],
  perOrder: ["Biaya per pesanan", "Per-order costs"],
  fixed: ["Bagian gaji & biaya tetap", "Share of salaries & fixed costs"],
  income: ["Total penghasilan", "Total income"],
  profit: ["Profit bersih", "Net profit"],
  roi: ["Return on HPP", "Return on COGS"],
  missingHpp: ["Sebagian produk belum punya HPP, profit bisa lebih kecil.", "Some products have no COGS yet; profit may be lower."],
} as const;

/**
 * The net profit of one order, line by line: net sales less HPP, marketplace fees,
 * the ads of its products that day, per-order costs and its share of the fixed costs.
 * Shared by the dashboard and the orders page so both show the same numbers.
 */
export function ProfitBreakdownModal({ row, onClose }: { row: ProfitBreakdownRow; onClose: () => void }) {
  const { locale } = useLocale();
  const t = (k: keyof typeof TXT, n?: string) => TXT[k][locale === "en" ? 1 : 0].replace("{n}", n ?? "");

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  if (typeof document === "undefined") return null;
  const lines: [string, number][] = [
    [t("hpp"), row.cogs],
    [t("fees"), row.marketplace_fees],
    [t("ads"), row.allocated_ad_spend],
    ...(row.per_order_costs > 0 ? ([[t("perOrder"), row.per_order_costs]] as [string, number][]) : []),
    [t("fixed"), (row.allocated_operating_costs ?? 0) - (row.per_order_costs ?? 0)],
  ];

  return createPortal(
    <div
      className="fixed inset-0 z-[135] flex items-end justify-center bg-slate-950/45 p-0 backdrop-blur-[2px] sm:items-center sm:p-4"
      onClick={(e) => {
        e.stopPropagation();
        onClose();
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={t("title")}
        onClick={(e) => e.stopPropagation()}
        className="w-full max-w-md overflow-hidden rounded-t-3xl border border-violet-100 bg-white shadow-[0_18px_55px_rgba(49,30,100,0.28)] sm:rounded-2xl"
      >
        <div className="flex items-center justify-between gap-2 bg-gradient-to-r from-violet-700 via-violet-600 to-indigo-600 px-4 py-3.5 text-white">
          <div className="flex min-w-0 items-center gap-2.5">
            <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-white/20 bg-white/15">
              <Calculator className="h-4.5 w-4.5" />
            </span>
            <div className="min-w-0">
              <p className="text-[14px] font-bold">{t("title")}</p>
              <p className="truncate text-[11px] text-violet-100">
                {t("order")} {row.external_order_sn || row.order_id.slice(0, 8)}
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label={t("close")}
            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-white/15 text-white hover:bg-white/25"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="space-y-2.5 px-4 py-3.5 text-[12.5px]">
          {row.product_names && row.product_names.length > 0 && (
            <div className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2">
              <div className="flex items-center justify-between gap-2">
                <p className="text-[10.5px] font-bold tracking-wide text-slate-500 uppercase">
                  {t("products")} ({row.product_names.length})
                </p>
                {(row.total_qty ?? 0) > 0 && (
                  <span className="rounded-full bg-[#EBF4FF] px-2 py-0.5 font-mono text-[10.5px] font-bold text-[#1D4ED8] tabular-nums">
                    {t("qty", formatNumber(row.total_qty ?? 0))}
                  </span>
                )}
              </div>
              <ul className="mt-1 max-h-28 space-y-1 overflow-y-auto pr-1">
                {row.product_names.map((name, idx) => (
                  <li key={`${row.order_id}-modal-prod-${idx}`} className="text-[12px] leading-snug font-medium text-slate-700">
                    {row.product_names!.length > 1 ? `${idx + 1}. ` : ""}
                    {name}
                  </li>
                ))}
              </ul>
            </div>
          )}
          <div className="flex items-center justify-between gap-3">
            <span className="font-semibold text-slate-600">{t("netSales")}</span>
            <span className="font-mono font-bold text-emerald-700 tabular-nums">{formatIDR(row.net_sales ?? 0)}</span>
          </div>
          <div className="border-t border-dashed border-slate-200" />
          {lines.map(([label, amount]) => (
            <div key={label} className="flex items-center justify-between gap-3">
              <span className="flex items-center gap-1.5 text-slate-500">
                <span className="flex h-4 w-4 items-center justify-center rounded-full bg-rose-50 text-[11px] font-bold text-rose-500">
                  −
                </span>
                {label}
              </span>
              <span className="font-mono font-semibold text-slate-700 tabular-nums">{formatIDR(Number(amount ?? 0))}</span>
            </div>
          ))}
          {row.missing_hpp && <p className="rounded-lg bg-amber-50 px-2.5 py-1.5 text-[11.5px] text-amber-800">{t("missingHpp")}</p>}
        </div>

        <div className="mx-4 mb-2 flex items-center justify-between gap-2 rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5 text-[12px]">
          <p className="font-bold text-slate-700">{t("income")}</p>
          <p className="font-mono font-bold text-slate-800 tabular-nums">{formatIDR((row.net_sales ?? 0) - (row.marketplace_fees ?? 0))}</p>
        </div>

        <div className="mx-4 mb-4 flex items-center justify-between gap-2 rounded-xl border border-emerald-100 bg-gradient-to-r from-emerald-50 to-teal-50 px-3.5 py-3">
          <div>
            <p className="text-[10px] font-extrabold tracking-[0.12em] text-emerald-800 uppercase">{t("profit")}</p>
            <p className="mt-0.5 text-[10px] text-emerald-700">
              {t("roi")} {returnOnHPP(row.profit_contribution, row.cogs)}
            </p>
          </div>
          <p
            className={cn(
              "font-mono text-[15px] font-extrabold tabular-nums",
              row.profit_contribution >= 0 ? "text-emerald-700" : "text-rose-600",
            )}
          >
            {formatIDR(row.profit_contribution)}
          </p>
        </div>
      </div>
    </div>,
    document.body,
  );
}
