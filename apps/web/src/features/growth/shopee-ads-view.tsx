"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Loader2, RefreshCw, Search } from "lucide-react";
import Link from "next/link";
import { useMemo, useState } from "react";
import { GrowthShell, useGrowthUI } from "@/features/growth/growth-shell";
import { type CampaignRow, formatRupiah, REC_TYPE_META } from "@/features/growth/types";
import { api, errorMessage } from "@/lib/api/client";
import { cn, formatNumber } from "@/lib/utils/format";

function ShopeeAdsBody() {
  const { isDark, periodDays, storeQueryParam } = useGrowthUI();
  const queryClient = useQueryClient();
  const [search, setSearch] = useState("");
  const [status, setStatus] = useState("ALL");

  const { data, isLoading, error } = useQuery({
    queryKey: ["growth-campaigns-v3", storeQueryParam, periodDays, status],
    queryFn: () => {
      const qs = new URLSearchParams({ days: String(periodDays) });
      if (storeQueryParam) qs.set("store_id", storeQueryParam);
      if (status !== "ALL") qs.set("status", status);
      return api<{ campaigns: CampaignRow[] }>(`/growth/campaigns?${qs.toString()}`);
    },
  });

  const syncMut = useMutation({
    mutationFn: () => {
      const qs = storeQueryParam ? `?store_id=${encodeURIComponent(storeQueryParam)}` : "";
      return api(`/growth/campaigns/sync${qs}`, {
        method: "POST",
        body: { days: periodDays },
      });
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["growth-campaigns-v3"] });
      queryClient.invalidateQueries({ queryKey: ["growth-overview"] });
    },
  });

  const filtered = useMemo(() => {
    const list = data?.campaigns ?? [];
    const q = search.trim().toLowerCase();
    if (!q) return list;
    return list.filter(
      (c) =>
        c.campaign_name.toLowerCase().includes(q) ||
        (c.sku || "").toLowerCase().includes(q) ||
        String(c.external_campaign_id).includes(q) ||
        (c.store_name || "").toLowerCase().includes(q),
    );
  }, [data?.campaigns, search]);

  return (
    <div className="space-y-4">
      {/* Toolbar */}
      <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
        <div className="flex flex-1 flex-wrap items-center gap-2">
          <div className="relative min-w-[240px] flex-1 sm:max-w-md">
            <Search className="pointer-events-none absolute top-2.5 left-3 h-4 w-4 text-slate-400" />
            <input
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Cari nama kampanye, Campaign ID, atau SKU..."
              className={cn(
                "w-full rounded-xl border py-2 pr-3 pl-9 text-[13px] outline-none focus:border-[#007AFF]",
                isDark ? "border-slate-700 bg-slate-900 text-white" : "border-slate-200 bg-slate-50 text-slate-900",
              )}
            />
          </div>

          <div
            className={cn(
              "inline-flex rounded-xl border p-0.5 text-[12px]",
              isDark ? "border-slate-800 bg-slate-900" : "border-slate-200 bg-slate-50",
            )}
          >
            {["ALL", "ongoing", "paused", "ended"].map((st) => (
              <button
                key={st}
                type="button"
                onClick={() => setStatus(st)}
                className={cn(
                  "rounded-lg px-2.5 py-1 font-medium uppercase transition",
                  status === st
                    ? "bg-[#007AFF] text-white"
                    : isDark
                      ? "text-slate-400 hover:text-white"
                      : "text-slate-600 hover:text-slate-900",
                )}
              >
                {st === "ALL" ? "Semua" : st}
              </button>
            ))}
          </div>
        </div>

        <button
          type="button"
          disabled={syncMut.isPending}
          onClick={() => syncMut.mutate()}
          className="inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-3.5 py-2 text-[12.5px] font-semibold text-white shadow-xs hover:bg-[#0066D6] disabled:opacity-60"
        >
          {syncMut.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <RefreshCw className="h-3.5 w-3.5" />}
          Sync Shopee Ads & Mapping
        </button>
      </div>

      {error && (
        <div className="rounded-xl border border-rose-200 bg-rose-50 p-3 text-xs text-rose-700">
          {errorMessage(error)}
        </div>
      )}

      {isLoading ? (
        <div className="flex h-52 items-center justify-center gap-2 text-sm text-slate-400">
          <Loader2 className="h-4 w-4 animate-spin text-[#007AFF]" /> Memuat matriks kampanye Shopee Ads...
        </div>
      ) : (
        <div
          className={cn(
            "overflow-x-auto rounded-2xl border",
            isDark ? "border-slate-800 bg-slate-900/70" : "border-slate-200 bg-white",
          )}
        >
          <table className="w-full min-w-[1180px] text-left text-[12.5px]">
            <thead
              className={cn(
                "border-b text-[11px] font-semibold uppercase tracking-wider",
                isDark ? "border-slate-800 bg-slate-950/80 text-slate-400" : "border-slate-200 bg-slate-50 text-slate-500",
              )}
            >
              <tr>
                <th className="px-3.5 py-3">Kampanye & Store</th>
                <th className="px-3 py-3">Status & Modal/H</th>
                <th className="px-3 py-3 text-right">Ad Spend (Insight)</th>
                <th className="px-3 py-3 text-right">Ad Revenue & ROAS</th>
                <th className="px-3 py-3 text-right">HPP & Margin (Procure)</th>
                <th className="px-3 py-3 text-right">Actual Ad Profit</th>
                <th className="px-3 py-3 text-right">Stok Gudang (Sentrix)</th>
                <th className="px-3.5 py-3">AI Signal</th>
              </tr>
            </thead>
            <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
              {filtered.slice(0, 120).map((c) => {
                const recMeta = c.active_recommendation ? REC_TYPE_META[c.active_recommendation] : undefined;
                return (
                  <tr
                    key={c.id}
                    className={cn(
                      "transition",
                      isDark ? "hover:bg-slate-800/40" : "hover:bg-blue-50/30",
                    )}
                  >
                    <td className="max-w-[300px] px-3.5 py-3">
                      <p className={cn("truncate font-semibold", isDark ? "text-white" : "text-slate-900")} title={c.campaign_name}>
                        {c.campaign_name}
                      </p>
                      <p className="mt-0.5 text-[11px] text-slate-500">
                        #{c.external_campaign_id} · {c.store_name} ·{" "}
                        {c.sku ? (
                          <span className="font-mono text-[#007AFF]">{c.sku}</span>
                        ) : (
                          <span className="text-amber-500">UNMAPPED</span>
                        )}
                      </p>
                    </td>

                    <td className="px-3 py-3">
                      <span
                        className={cn(
                          "inline-block rounded-full px-2 py-0.5 text-[10.5px] font-semibold uppercase",
                          c.status === "ongoing"
                            ? "bg-emerald-500/15 text-emerald-600"
                            : c.status === "paused"
                              ? "bg-amber-500/15 text-amber-600"
                              : "bg-slate-500/15 text-slate-500",
                        )}
                      >
                        {c.status}
                      </span>
                      <p className="mt-1 font-mono text-[11.5px] text-slate-500">
                        {c.daily_budget > 0 ? `${formatRupiah(c.daily_budget)}/hr` : "Tanpa Batas"}
                      </p>
                      {(c.target_roas ?? 0) > 0 && (
                        <p className="text-[10.5px] font-medium text-[#007AFF]">
                          Target ROAS {c.target_roas?.toFixed(1)}x
                        </p>
                      )}
                    </td>

                    <td className="px-3 py-3 text-right tabular-nums">
                      <p className="font-semibold">{formatRupiah(c.ad_spend)}</p>
                      <p className="text-[11px] text-slate-400">
                        {formatNumber(c.clicks)} klik · CPC {formatRupiah(c.cpc)}
                      </p>
                    </td>

                    <td className="px-3 py-3 text-right tabular-nums">
                      <p className="font-semibold">{formatRupiah(c.ad_revenue)}</p>
                      <p className="text-[11px] text-slate-500">
                        ROAS <strong>{c.roas.toFixed(2)}x</strong> · {c.orders} ord ({c.conversion_rate.toFixed(1)}%)
                      </p>
                    </td>

                    <td className="px-3 py-3 text-right tabular-nums">
                      {c.procure_available ? (
                        <>
                          <p className="font-semibold">{formatRupiah(c.final_hpp)}</p>
                          <p className="text-[11px] text-slate-500" title="BE: ROAS minimal agar margin menutup iklan dan PPN 11%">
                            Margin {c.contribution_margin_pct.toFixed(1)}% · BE {c.breakeven_roas.toFixed(2)}x
                          </p>
                        </>
                      ) : (
                        <span className="rounded bg-slate-500/10 px-1.5 py-0.5 text-[10.5px] text-slate-400">
                          UNAVAILABLE
                        </span>
                      )}
                    </td>

                    <td className="px-3 py-3 text-right tabular-nums">
                      {c.procure_available ? (
                        <span
                          className={cn(
                            "font-bold",
                            c.actual_ad_profit > 0
                              ? "text-emerald-600"
                              : c.actual_ad_profit < 0
                                ? "text-rose-600"
                                : "text-slate-400",
                          )}
                        >
                          {formatRupiah(c.actual_ad_profit)}
                        </span>
                      ) : (
                        <span className="text-[11px] text-slate-400">—</span>
                      )}
                    </td>

                    <td className="px-3 py-3 text-right tabular-nums">
                      {c.sentrix_available ? (
                        <>
                          <p
                            className={cn(
                              "font-semibold",
                              c.available_stock <= 0
                                ? "text-rose-600"
                                : c.reorder_status === "LOW_STOCK"
                                  ? "text-amber-500"
                                  : isDark
                                    ? "text-slate-100"
                                    : "text-slate-900",
                            )}
                          >
                            {formatNumber(c.available_stock)} pcs siap
                          </p>
                          <p className="text-[11px] text-slate-400">
                            Rsv {c.reserved_stock} · Inc {c.incoming_stock} · {c.days_of_inventory.toFixed(0)}h
                          </p>
                        </>
                      ) : (
                        <span className="rounded bg-slate-500/10 px-1.5 py-0.5 text-[10.5px] text-slate-400">
                          UNAVAILABLE
                        </span>
                      )}
                    </td>

                    <td className="px-3.5 py-3">
                      {recMeta ? (
                        <Link
                          href="/growth/recommendations"
                          className={cn(
                            "inline-block rounded-md border px-2 py-0.5 text-[11px] font-semibold",
                            isDark ? recMeta.badgeDark : recMeta.badgeLight,
                          )}
                        >
                          {recMeta.shortLabel}
                        </Link>
                      ) : (
                        <span className="text-[11px] text-slate-400">Optimal</span>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
          <div className="border-t px-4 py-2.5 text-[11.5px] text-slate-400" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
            Menampilkan {Math.min(120, filtered.length)} dari {formatNumber(filtered.length)} kampanye Shopee Ads (Incoming Stock dikecualikan secara ketat dari Available Stock).
          </div>
        </div>
      )}
    </div>
  );
}

export function GrowthShopeeAdsView() {
  return (
    <GrowthShell
      title="Shopee Ads Multi-Source Matrix"
      subtitle="Performa kampanye iklan Shopee yang digabungkan secara exact-ID dengan HPP Final PROViO Procure dan Ketersediaan Stok PROViO Inventory."
    >
      <ShopeeAdsBody />
    </GrowthShell>
  );
}
