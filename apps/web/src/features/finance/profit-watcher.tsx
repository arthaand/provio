"use client";

// App-wide profit watcher: wherever the user is in PROViO (any page, also a tab in the
// background), today's operating profit is checked every 30 seconds and a rise or a drop
// is announced with the profit sounds and a small notice that opens /finance.

import { useQueryClient } from "@tanstack/react-query";
import { TrendingDown, TrendingUp, X } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import {
  buildProductAdSpendMap,
  claimProfitAnnouncement,
  playProfitSound,
  profitDropBreakdown,
  profitDropReason,
  profitMessage,
  profitPopupActive,
  profitSoundEnabled,
  recordProfitDropEvent,
  resolveAdIncreaseLabel,
  type ProductAdItem,
  type ProfitSnapshot,
  unlockProfitSound,
} from "@/features/finance/profit-sound";
import { api } from "@/lib/api/client";
import { useCan, useCanModule, useSession } from "@/lib/auth/session";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn } from "@/lib/utils/format";

const EVERY_MS = 30_000;

const idr = (v: number) => `Rp${Math.round(Math.abs(v)).toLocaleString("id-ID")}`;

/** Today's date in WIB, YYYY-MM-DD. */
function todayWIB() {
  return new Date(Date.now() + 7 * 3600_000).toISOString().slice(0, 10);
}

type Notice = { id: number; delta: number; profit: number; title: string; message: string };

export function ProfitWatcher() {
  const queryClient = useQueryClient();
  const pathname = usePathname();
  const me = useSession();
  const hasFinance = useCanModule("FINANCE");
  const canRead = useCan("integrations:read");
  const canFinance = hasFinance && canRead;
  const { selectedStoreScope, activeStore, canViewAllStores, visibleStores } = useSellerStores();
  // The stores the figure covers: the store chosen in the top bar, else all the user may see.
  const storeLabel = activeStore
    ? activeStore.storeName || activeStore.storeCode
    : canViewAllStores
      ? "Semua store"
      : `${visibleStores.length} store yang diizinkan`;
  const storeQueryParam =
    selectedStoreScope === "ALL"
      ? "ALL"
      : selectedStoreScope !== "NONE"
        ? activeStore?.id || selectedStoreScope
        : undefined;
  const [notice, setNotice] = useState<Notice | null>(null);
  const last = useRef<{ key: string; profit: number; snapshot: ProfitSnapshot } | null>(null);
  const lastAdMapRef = useRef<{ key: string; map: Map<string, { name: string; ads: number }> } | null>(null);
  const isFirstMountRef = useRef(true);

  // Browsers allow sound only after an interaction: unlock it on the first click or key.
  useEffect(() => {
    const unlock = () => unlockProfitSound();
    window.addEventListener("pointerdown", unlock, { once: true });
    window.addEventListener("keydown", unlock, { once: true });
    return () => {
      window.removeEventListener("pointerdown", unlock);
      window.removeEventListener("keydown", unlock);
    };
  }, []);

  useEffect(() => {
    // /dashboard already monitors live profit changes and triggers sound + toast directly.
    if (!canFinance || selectedStoreScope === "NONE" || pathname === "/dashboard") return;
    let stopped = false;
    let timer = 0;
    const check = async () => {
      const day = todayWIB();
      const key = `${me.user_id}:${selectedStoreScope}:${day}`;
      try {
        const ov = await api<ProfitSnapshot & { net_operating_profit: number }>("/finance/overview", {
          query: {
            from: day,
            to: day,
            slim: "1",
            ...(storeQueryParam ? { store_id: storeQueryParam } : {}),
          },
        });
        if (stopped) return;
        const profit = Math.round(ov.net_operating_profit ?? 0);
        const snapshot: ProfitSnapshot = {
          net_sales: ov.net_sales,
          refund_total: ov.refund_total,
          returning_total: ov.returning_total,
          cogs: ov.cogs,
          total_marketplace_fees: ov.total_marketplace_fees,
          ad_spend: ov.ad_spend,
          configured_cost_rules_amt: ov.configured_cost_rules_amt,
          posted_expenses_amt: ov.posted_expenses_amt,
        };
        const prev = last.current;
        last.current = { key, profit, snapshot };
        // The first look of a day or store only sets the baseline.
        if (prev && prev.key === key && prev.profit !== profit) {
          // Immediately refresh Executive Dashboard KPIs & live transactions when profit changes
          void queryClient.invalidateQueries({ queryKey: ["exec-dash-finance"] });
          void queryClient.invalidateQueries({ queryKey: ["exec-dash-profit-transactions"] });
          void queryClient.invalidateQueries({ queryKey: ["exec-dash-split-store"] });
          const claimed = claimProfitAnnouncement(key, profit);
          if (!claimed) {
            if (!stopped) timer = window.setTimeout(check, EVERY_MS);
            return;
          }
          const delta = profit - prev.profit;
          let reason: string | undefined;
          let orderProfit: number | undefined;
          if (delta < 0) {
            let adDriverLabel = "";
            const adDiff = (snapshot.ad_spend ?? 0) - (prev.snapshot.ad_spend ?? 0);
            if (adDiff > 0) {
              try {
                const pc = await api<{ items?: ProductAdItem[] }>("/finance/product-costs", {
                  query: {
                    from: day,
                    to: day,
                    ...(storeQueryParam ? { store_id: storeQueryParam } : {}),
                  },
                });
                const currAdMap = buildProductAdSpendMap(pc?.items);
                const prevAdMap = lastAdMapRef.current?.key === key ? lastAdMapRef.current.map : null;
                adDriverLabel = resolveAdIncreaseLabel(prevAdMap, currAdMap, adDiff);
                lastAdMapRef.current = { key, map: currAdMap };
              } catch {
                /* optional enrichment */
              }
            }
            reason = profitDropReason(prev.snapshot, snapshot, adDriverLabel);
            const drivers = profitDropBreakdown(prev.snapshot, snapshot, adDriverLabel);
            recordProfitDropEvent({
              date: day,
              storeScope: selectedStoreScope,
              storeLabel,
              delta,
              profitBefore: prev.profit,
              profitAfter: profit,
              reason,
              drivers,
            });
          } else {
            try {
              const st = await api<{
                items?: { order_id?: string; product_names?: string[]; profit_contribution?: number }[];
              }>("/finance/settlements", {
                query: {
                  from: day,
                  to: day,
                  status: "ALL",
                  include_profit: true,
                  limit: 3,
                  ...(storeQueryParam ? { store_id: storeQueryParam } : {}),
                },
              });
              const latest = (st?.items ?? []).find((x) => (x.product_names?.length ?? 0) > 0);
              if (latest?.product_names?.[0]) {
                reason = latest.product_names[0];
                if (typeof latest.profit_contribution === "number") {
                  orderProfit = Math.round(latest.profit_contribution);
                }
              }
            } catch {
              /* optional enrichment */
            }
          }
          if (!profitPopupActive()) {
            const msg = profitSoundEnabled()
              ? playProfitSound(delta > 0, delta, { reason, orderProfit })
              : profitMessage(delta, undefined, reason, orderProfit);
            setNotice({ id: Date.now(), delta, profit, ...msg });
          }
        } else if (!prev || prev.key !== key) {
          claimProfitAnnouncement(key, profit);
        }
      } catch {
        /* offline or no access: try again next round */
      }
      if (!stopped) timer = window.setTimeout(check, EVERY_MS);
    };
    const initialDelay = isFirstMountRef.current ? 1200 : 1500;
    isFirstMountRef.current = false;
    timer = window.setTimeout(() => {
      if (!stopped) void check();
    }, initialDelay);
    return () => {
      stopped = true;
      window.clearTimeout(timer);
    };
  }, [canFinance, selectedStoreScope, storeQueryParam, storeLabel, me.user_id]);

  useEffect(() => {
    if (!notice) return;
    const t = window.setTimeout(() => setNotice(null), 8_000);
    return () => window.clearTimeout(t);
  }, [notice]);

  if (!notice || typeof document === "undefined") return null;
  const up = notice.delta > 0;
  // On the body: the top bar it is mounted in would otherwise contain the fixed position.
  return createPortal(
    <div role="status" aria-live="polite" className="fixed right-4 bottom-[calc(5.25rem+env(safe-area-inset-bottom))] z-[140] w-[320px] max-w-[calc(100vw-2rem)] md:bottom-4">
      <div
        className={cn(
          "flex items-start gap-3 rounded-2xl border px-4 py-3 shadow-2xl",
          up
            ? "provio-profit-toast-up border-emerald-200 bg-gradient-to-r from-emerald-50 to-teal-50"
            : "provio-profit-toast-down border-rose-200 bg-gradient-to-r from-rose-50 to-orange-50",
        )}
      >
        <span className={cn("flex h-9 w-9 shrink-0 items-center justify-center rounded-xl text-white", up ? "bg-emerald-500" : "bg-rose-500")}>
          {up ? <TrendingUp className="h-5 w-5" /> : <TrendingDown className="h-5 w-5" />}
        </span>
        <Link href="/finance/profit-loss" onClick={() => setNotice(null)} className="min-w-0 flex-1">
          <p className={cn("text-[13.5px] font-extrabold", up ? "text-emerald-800" : "text-rose-700")}>{notice.title}</p>
          <p className="mt-0.5 text-[12px] text-slate-700">{notice.message}</p>
          <p className="mt-1 text-[11px] font-semibold text-slate-600">🏪 {storeLabel}</p>
          <p className="mt-0.5 text-[11px] text-slate-500">
            {up ? "+" : "−"}
            {idr(notice.delta)} · laba bersih hari ini {notice.profit < 0 ? "−" : ""}
            {idr(notice.profit)} · lihat di Finance
          </p>
        </Link>
        <button type="button" onClick={() => setNotice(null)} aria-label="Tutup" className="rounded-lg p-0.5 text-slate-400 hover:bg-white/70 hover:text-slate-600">
          <X className="h-4 w-4" />
        </button>
      </div>
    </div>,
    document.body,
  );
}
