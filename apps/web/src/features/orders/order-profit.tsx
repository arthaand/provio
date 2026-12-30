"use client";

import { useQuery } from "@tanstack/react-query";
import { Calculator } from "lucide-react";
import { createContext, useContext, useState } from "react";
import { ProfitBreakdownModal, type ProfitBreakdownRow } from "@/features/finance/profit-breakdown-modal";
import { api } from "@/lib/api/client";
import { FEATURE_ORDER_PROFIT, useFeature } from "@/lib/auth/features";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";
import { type OrderItem, ProfitBlock } from "./order-details";

/**
 * The period and store the profit is computed for. The dashboard computes an
 * order's net profit for its period (that day's ads, fixed costs shared over the
 * period); the orders page uses its date range the same way.
 */
export type ProfitPeriod = { from: string; to: string; store?: string };
const PeriodContext = createContext<ProfitPeriod | null>(null);
export const OrderProfitPeriod = PeriodContext.Provider;

type Batch = {
  ids: Set<string>;
  waiters: Map<string, ((r: ProfitBreakdownRow | null) => void)[]>;
};
const batches = new Map<string, Batch>();
const MAX_IDS = 200; // the API's cap per request
// The last profit loaded per order, for sorting the profit column.
const loaded = new Map<string, number>();

function periodKey(p: ProfitPeriod) {
  return `${p.from}|${p.to}|${p.store ?? ""}`;
}

async function flush(key: string, p: ProfitPeriod) {
  const batch = batches.get(key);
  batches.delete(key);
  if (!batch) return;
  const ids = [...batch.ids];
  const settle = (id: string, row: ProfitBreakdownRow | null) => batch.waiters.get(id)?.forEach((w) => w(row));
  for (let i = 0; i < ids.length; i += MAX_IDS) {
    const chunk = ids.slice(i, i + MAX_IDS);
    try {
      const res = await api<{ items: ProfitBreakdownRow[] }>("/finance/settlements", {
        query: {
          from: p.from,
          to: p.to,
          order_ids: chunk.join(","),
          ...(p.store ? { store_id: p.store } : {}),
        },
      });
      const byId = new Map(res.items.map((r) => [r.order_id, r]));
      for (const id of chunk) {
        const row = byId.get(id) ?? null;
        if (row) loaded.set(id, row.profit_contribution);
        settle(id, row);
      }
    } catch {
      // No finance access or a failed request: the orders of the chunk fall back.
      for (const id of chunk) settle(id, null);
    }
  }
}

// Collects the orders rendered in the same tick into one request.
function loadProfit(id: string, p: ProfitPeriod): Promise<ProfitBreakdownRow | null> {
  const key = periodKey(p);
  let batch = batches.get(key);
  if (!batch) {
    batch = { ids: new Set(), waiters: new Map() };
    batches.set(key, batch);
    setTimeout(() => void flush(key, p), 15);
  }
  batch.ids.add(id);
  return new Promise((resolve) => {
    const list = batch.waiters.get(id) ?? [];
    list.push(resolve);
    batch.waiters.set(id, list);
  });
}

/** The loaded net profit of an order, for sorting; undefined until loaded. */
export function loadedProfit(id: string): number | undefined {
  return loaded.get(id);
}

function useOrderProfit(id: string, enabled: boolean) {
  const period = useContext(PeriodContext);
  return useQuery({
    queryKey: ["order-net-profit", period?.from, period?.to, period?.store, id],
    queryFn: () => loadProfit(id, period!),
    enabled: enabled && !!period,
    staleTime: 60_000,
    retry: false,
  });
}

type ProfitOrder = {
  id: string;
  canonicalStatus: string;
  estimatedIncome: number | null;
  incomeStatus?: string;
  items?: OrderItem[];
};

/**
 * The order's net profit as the dashboard computes it. Click it for the line by
 * line breakdown. Unpaid and cancelled orders have none; without finance access
 * it falls back to income less HPP.
 */
export function OrderNetProfit({ order, compact = false }: { order: ProfitOrder; compact?: boolean }) {
  const { tr, locale } = useLocale();
  const [open, setOpen] = useState(false);
  const allowed = useFeature(FEATURE_ORDER_PROFIT);
  const counts = allowed && order.canonicalStatus !== "CANCELLED" && order.canonicalStatus !== "UNPAID";
  const q = useOrderProfit(order.id, counts);

  if (!allowed) return null; // profit turned off for this member

  if (!counts) return compact ? null : <p className="text-[13px] font-bold text-[#94A3B8]">—</p>;
  if (q.isLoading) return <span className="block h-4 w-20 animate-pulse rounded bg-[#E2E8F0]" aria-label={tr("shipping.profitLoading")} />;
  const row = q.data;
  if (!row) return <ProfitBlock order={order} compact={compact} />;

  const profit = row.profit_contribution;
  const margin = row.net_sales > 0 ? profit / row.net_sales : null;
  const pct = margin != null ? `${(margin * 100).toLocaleString(locale === "en" ? "en-GB" : "id-ID", { maximumFractionDigits: 1 })}%` : "";
  const income = row.net_sales - row.marketplace_fees;

  return (
    <>
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          setOpen(true);
        }}
        title={tr("shipping.profitOpen")}
        className="group -m-1 flex min-w-0 flex-col items-start gap-0.5 rounded-lg p-1 text-left transition hover:bg-[#F5F3FF] focus:outline-none focus-visible:ring-2 focus-visible:ring-[#7C3AED]"
      >
        <span
          className={cn("inline-flex items-center gap-1 text-[13.5px] font-extrabold", profit >= 0 ? "text-[#059669]" : "text-[#DC2626]")}
        >
          {profit < 0 ? "−" : ""}
          {formatIDR(Math.abs(profit))}
          <Calculator className="h-3.5 w-3.5 text-[#7C3AED] opacity-70 group-hover:opacity-100" />
        </span>
        {pct && (
          <span
            className={cn(
              "rounded px-1.5 py-px text-[10.5px] font-bold",
              (margin ?? 0) >= 0 ? "bg-[#DCFCE7] text-[#166534]" : "bg-[#FEE2E2] text-[#991B1B]",
            )}
          >
            {tr("shipping.profitMargin", { pct })}
          </span>
        )}
        {row.missing_hpp && <span className="text-[10.5px] font-semibold text-[#B45309]">{tr("shipping.profitNoCost")}</span>}
        {!compact && (
          <span className="text-[10.5px] leading-tight text-[#64748B]">
            {tr("shipping.profitIncome")} {formatIDR(income)}
            <br />
            {tr("shipping.profitHpp")} {formatIDR(row.cogs)}
          </span>
        )}
        <span className="text-[10.5px] font-semibold text-[#7C3AED] underline decoration-dotted underline-offset-2">
          {tr("shipping.profitDetail")}
        </span>
      </button>
      {open && <ProfitBreakdownModal row={row} onClose={() => setOpen(false)} />}
    </>
  );
}
