"use client";

import { useQuery } from "@tanstack/react-query";
import { ArrowRight } from "lucide-react";
import { api, errorMessage } from "@/lib/api/client";
import { cn, formatNumber } from "@/lib/utils/format";
import { dateTime, rupiah, SOURCE_LABEL, type CostHistoryRow } from "./types";
import { StackTableWrap } from "@/components/ui/stack-table-wrap";

/** HPP changes, newest first; one SKU when variantId is given. */
export function HppHistory({
  variantId,
  storeId,
  compact = false,
}: {
  variantId?: string;
  storeId?: string;
  compact?: boolean;
}) {
  const query = useQuery({
    queryKey: ["hpp", "history", storeId ?? "", variantId ?? ""],
    queryFn: () => {
      const sp = new URLSearchParams({ limit: "300" });
      if (variantId) sp.set("variant_id", variantId);
      if (storeId) sp.set("store_id", storeId);
      return api<{ items: CostHistoryRow[] }>(`/purchase/costs/history?${sp.toString()}`, {
        headers: storeId ? { "X-Store-ID": storeId } : undefined,
      });
    },
  });
  const items = query.data?.items ?? [];

  if (query.isLoading) return <p className="py-6 text-center text-[12.5px] text-[#94A3B8]">Memuat riwayat…</p>;
  if (query.isError)
    return <p className="rounded-lg bg-[#FEF2F2] px-3 py-2 text-[12.5px] text-[#991B1B]">{errorMessage(query.error)}</p>;
  if (items.length === 0)
    return <p className="py-6 text-center text-[12.5px] text-[#94A3B8]">Belum ada perubahan HPP.</p>;

  return (
    <div className={cn(!compact && "rounded-2xl border border-[#E6ECF5] bg-white p-4")}>
      <StackTableWrap className="overflow-x-auto">
        <table className={cn("w-full text-[12.5px]", !compact && "min-w-[880px]")}>
          <thead>
            <tr className="border-b border-[#E2E8F0] text-left text-[11px] text-[#64748B]">
              <th className="py-2 pr-3 font-semibold">Waktu</th>
              {!compact && <th className="py-2 pr-3 font-semibold">SKU</th>}
              <th className="py-2 pr-3 font-semibold">HPP</th>
              <th className="py-2 pr-3 font-semibold">Sumber</th>
              {!compact && <th className="py-2 pr-3 font-semibold">Dasar perhitungan</th>}
              <th className="py-2 font-semibold">Oleh</th>
            </tr>
          </thead>
          <tbody>
            {items.map((h) => {
              const delta = h.old_cost > 0 ? ((h.new_cost - h.old_cost) / h.old_cost) * 100 : null;
              return (
                <tr key={h.id} className="border-b border-[#F1F5F9] align-top last:border-0">
                  <td className="py-2 pr-3 text-[11.5px] whitespace-nowrap text-[#475569]">{dateTime(h.created_at)}</td>
                  {!compact && (
                    <td className="py-2 pr-3">
                      <p className="font-mono font-semibold text-[#0F172A]">{h.sku}</p>
                      <p className="max-w-[240px] truncate text-[11px] text-[#64748B]">{h.product_name}</p>
                    </td>
                  )}
                  <td className="py-2 pr-3 whitespace-nowrap">
                    <span className="text-[#94A3B8]">{h.old_cost > 0 ? rupiah(h.old_cost) : "—"}</span>
                    <ArrowRight className="mx-1 inline h-3 w-3 text-[#94A3B8]" />
                    <span className="font-bold text-[#0F172A]">{rupiah(h.new_cost)}</span>
                    {delta !== null && (
                      <span className={cn("ml-1 text-[11px] font-semibold", delta >= 0 ? "text-[#B45309]" : "text-[#059669]")}>
                        {delta >= 0 ? "+" : ""}
                        {delta.toFixed(1)}%
                      </span>
                    )}
                  </td>
                  <td className="py-2 pr-3">
                    <span className="rounded-md bg-[#F1F5F9] px-1.5 py-0.5 text-[11px] font-semibold text-[#334155]">
                      {SOURCE_LABEL[h.source] ?? h.source}
                    </span>
                    {h.reference_id && <span className="ml-1 font-mono text-[11px] text-[#64748B]">{h.reference_id}</span>}
                  </td>
                  {!compact && (
                    <td className="py-2 pr-3 text-[11.5px] text-[#475569]">
                      {h.qty !== null && h.unit_purchase_cost !== null
                        ? `${formatNumber(h.qty)} unit @ ${rupiah(h.unit_purchase_cost)}${
                            h.stock_before !== null ? ` · stok sebelum ${formatNumber(h.stock_before)}` : ""
                          }`
                        : h.note || "—"}
                    </td>
                  )}
                  <td className="py-2 text-[11.5px] text-[#64748B]">{h.actor || "Sistem"}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </StackTableWrap>
    </div>
  );
}
