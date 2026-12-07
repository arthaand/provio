"use client";

import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, ArrowRight, CheckCircle2, ClipboardCheck, RefreshCw } from "lucide-react";
import Link from "next/link";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import type { SyncConflictRow } from "@/features/synchub/types";
import { api } from "@/lib/api/client";
import { cn, formatNumber } from "@/lib/utils/format";

type OrderStockDay = {
  date: string;
  open_lines: number;
  held_lines: number;
  shipped_lines: number;
  committed_lines: number;
  missing_lines: number;
  no_balance_lines: number;
  unmapped_lines: number;
  cancelled_done: number;
  cancel_pending: number;
  units_committed: number;
  short_units: number;
};

type OrderStockReport = {
  enabled_since: string | null;
  stale_missing: number;
  returns_awaiting: number;
  days: OrderStockDay[];
};

function num(v: unknown): number | null {
  if (typeof v === "number") return v;
  if (typeof v === "string" && v.trim() !== "" && !Number.isNaN(Number(v))) return Number(v);
  return null;
}

function formatDay(iso: string): string {
  const d = new Date(`${iso}T00:00:00`);
  return d.toLocaleDateString("id-ID", { weekday: "short", day: "2-digit", month: "short" });
}

/**
 * Channel stock differences found by the Shopee and Loopa catalog syncs.
 * SENTRIX stock is never overwritten by a channel; each difference is an
 * INVENTORY_MISMATCH conflict resolved in Sync Hub (audit F-01/F-03).
 */
export function ChannelMismatchPanel() {
  const query = useQuery({
    queryKey: ["sync-hub", "conflicts", "INVENTORY_MISMATCH", "OPEN"],
    queryFn: () => api<{ items: SyncConflictRow[] }>("/sync-hub/conflicts?status=OPEN&type=INVENTORY_MISMATCH"),
  });
  const items = query.data?.items ?? [];
  const top = [...items]
    .map((c) => ({ c, sentrix: num(c.sentrix_value) ?? 0, channel: num(c.source_value) ?? 0 }))
    .sort((a, b) => Math.abs(b.channel - b.sentrix) - Math.abs(a.channel - a.sentrix))
    .slice(0, 8);

  return (
    <section className="rounded-2xl border border-[#E2E8F0] bg-white p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p className="text-[11px] font-semibold tracking-wide text-[#64748B] uppercase">Selisih stok channel</p>
          <h2 className="text-[15px] font-bold text-[#0F172A]">
            {query.isLoading
              ? "Memuat…"
              : items.length === 0
                ? "Stok channel sama dengan SENTRIX"
                : `${formatNumber(items.length)}${items.length >= 200 ? "+" : ""} SKU berbeda dengan SENTRIX`}
          </h2>
          <p className="mt-0.5 max-w-[640px] text-[12px] text-[#64748B]">
            Sinkronisasi katalog Shopee dan Loopa tidak lagi mengubah stok SENTRIX. Selisih dicatat di sini; pilih
            &ldquo;Pertahankan SENTRIX&rdquo; untuk mengirim ulang stok SENTRIX ke channel, atau koreksi stok fisik
            lewat Stock Opname.
          </p>
        </div>
        <Link
          href="/sync/history?tab=conflicts"
          className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[#E6F2FF] px-3 text-[12px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF]"
        >
          <span>Tinjau di Sync Hub</span>
          <ArrowRight className="h-3.5 w-3.5" />
        </Link>
      </div>

      {top.length > 0 && (
        <div className="mt-3 overflow-x-auto">
          <table className="w-full min-w-[560px] text-[12.5px]">
            <thead>
              <tr className="border-b border-[#E2E8F0] text-left text-[11px] text-[#64748B]">
                <th className="py-1.5 pr-3 font-semibold">SKU</th>
                <th className="py-1.5 pr-3 font-semibold">Channel</th>
                <th className="py-1.5 pr-3 text-right font-semibold">SENTRIX tersedia</th>
                <th className="py-1.5 pr-3 text-right font-semibold">Channel</th>
                <th className="py-1.5 text-right font-semibold">Selisih</th>
              </tr>
            </thead>
            <tbody>
              {top.map(({ c, sentrix, channel }) => (
                <tr key={c.id} className="border-b border-[#F1F5F9] last:border-0">
                  <td className="py-1.5 pr-3">
                    <p className="font-mono font-semibold text-[#0F172A]">{c.internal_sku}</p>
                    <p className="max-w-[280px] truncate text-[11px] text-[#64748B]" title={c.product_name}>
                      {c.product_name}
                    </p>
                  </td>
                  <td className="py-1.5 pr-3">
                    <span className="inline-flex items-center gap-1.5 font-medium">
                      <ChannelBadge channel={c.channel_code} className="h-4 w-4 rounded-[4px]" />
                      {c.channel_code}
                    </span>
                  </td>
                  <td className="py-1.5 pr-3 text-right font-bold text-[#0F172A]">{formatNumber(sentrix)}</td>
                  <td className="py-1.5 pr-3 text-right font-semibold text-[#007AFF]">{formatNumber(channel)}</td>
                  <td
                    className={cn(
                      "py-1.5 text-right font-bold",
                      channel > sentrix ? "text-[#DC2626]" : "text-[#B45309]",
                    )}
                  >
                    {channel - sentrix > 0 ? `+${formatNumber(channel - sentrix)}` : formatNumber(channel - sentrix)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          <p className="mt-1.5 text-[11px] text-[#94A3B8]">
            Selisih positif: channel menjual lebih banyak dari stok SENTRIX (risiko overselling).
          </p>
        </div>
      )}
    </section>
  );
}

/**
 * Daily check of the marketplace order stock lifecycle (audit F-04/F-12):
 * open orders hold stock, shipped orders committed it, cancellations undid it.
 */
export function OrderDeductionPanel() {
  const query = useQuery({
    queryKey: ["inventory", "order-deductions"],
    queryFn: () => api<OrderStockReport>("/inventory/order-deductions?days=14"),
  });
  const rep = query.data;
  const days = rep?.days ?? [];
  const pending = days.reduce((s, d) => s + d.missing_lines + d.cancel_pending, 0);
  const attention = days.reduce((s, d) => s + d.no_balance_lines + d.unmapped_lines, 0);
  const healthy = !query.isLoading && !query.isError && (rep?.stale_missing ?? 0) === 0;

  return (
    <section className="rounded-2xl border border-[#E2E8F0] bg-white p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex items-start gap-3">
          <span
            className={cn(
              "mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg",
              healthy ? "bg-[#34C759] text-white" : "bg-[#FF9500] text-white",
            )}
          >
            {healthy ? <CheckCircle2 className="h-4 w-4" /> : <AlertTriangle className="h-4 w-4" />}
          </span>
          <div>
            <p className="text-[11px] font-semibold tracking-wide text-[#64748B] uppercase">
              Siklus stok pesanan · 14 hari
            </p>
            <h2 className="text-[15px] font-bold text-[#0F172A]">
              {query.isLoading
                ? "Memuat…"
                : query.isError
                  ? "Gagal memuat pemeriksaan"
                  : healthy
                    ? pending > 0
                      ? `${formatNumber(pending)} baris sedang diproses`
                      : "Semua pesanan sudah tercermin di stok"
                    : `${formatNumber(rep?.stale_missing ?? 0)} baris pesanan belum tercermin di stok`}
            </h2>
            <p className="mt-0.5 max-w-[640px] text-[12px] text-[#64748B]">
              Pesanan belum dikirim menahan stok (reservasi), pesanan dikirim mengurangi stok fisik, pesanan batal
              melepas tahanan.
              {rep?.enabled_since
                ? ` Aktif sejak ${new Date(rep.enabled_since).toLocaleString("id-ID", { dateStyle: "medium", timeStyle: "short" })}.`
                : ""}
              {attention > 0 ? ` ${formatNumber(attention)} baris tidak bisa diproses (tanpa saldo / belum dipetakan).` : ""}
            </p>
            {(rep?.returns_awaiting ?? 0) > 0 && (
              <Link href="/returns" className="mt-1 inline-flex items-center gap-1 text-[12px] font-semibold text-[#007AFF]">
                {formatNumber(rep?.returns_awaiting ?? 0)} retur menunggu diterima <ArrowRight className="h-3.5 w-3.5" />
              </Link>
            )}
          </div>
        </div>
        <button
          type="button"
          onClick={() => void query.refetch()}
          title="Muat ulang"
          aria-label="Muat ulang"
          className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-[#E2E8F0] text-[#475569] hover:bg-[#F8FAFC]"
        >
          <RefreshCw className={cn("h-3.5 w-3.5", query.isFetching && "animate-spin")} />
        </button>
      </div>

      {days.length > 0 ? (
        <div className="mt-3 overflow-x-auto">
          <table className="w-full min-w-[720px] text-[12.5px]">
            <thead>
              <tr className="border-b border-[#E2E8F0] text-right text-[11px] text-[#64748B]">
                <th className="py-1.5 pr-3 text-left font-semibold">Tanggal</th>
                <th className="py-1.5 pr-3 font-semibold">Belum dikirim · ditahan</th>
                <th className="py-1.5 pr-3 font-semibold">Dikirim · dipotong</th>
                <th className="py-1.5 pr-3 font-semibold">Tertunda</th>
                <th className="py-1.5 pr-3 font-semibold">Tanpa saldo / map</th>
                <th className="py-1.5 pr-3 font-semibold">Batal selesai</th>
                <th className="py-1.5 pr-3 font-semibold">Unit keluar</th>
                <th className="py-1.5 font-semibold">Unit kurang</th>
              </tr>
            </thead>
            <tbody>
              {days.map((d) => (
                <tr key={d.date} className="border-b border-[#F1F5F9] text-right last:border-0">
                  <td className="py-1.5 pr-3 text-left font-semibold text-[#0F172A]">{formatDay(d.date)}</td>
                  <td className="py-1.5 pr-3">
                    {formatNumber(d.open_lines)} · <span className="font-semibold text-[#007AFF]">{formatNumber(d.held_lines)}</span>
                  </td>
                  <td className="py-1.5 pr-3">
                    {formatNumber(d.shipped_lines)} ·{" "}
                    <span className="font-semibold text-[#059669]">{formatNumber(d.committed_lines)}</span>
                  </td>
                  <td
                    className={cn(
                      "py-1.5 pr-3",
                      d.missing_lines + d.cancel_pending > 0 ? "font-bold text-[#DC2626]" : "text-[#94A3B8]",
                    )}
                  >
                    {formatNumber(d.missing_lines + d.cancel_pending)}
                  </td>
                  <td
                    className={cn(
                      "py-1.5 pr-3",
                      d.no_balance_lines + d.unmapped_lines > 0 ? "font-semibold text-[#B45309]" : "text-[#94A3B8]",
                    )}
                  >
                    {formatNumber(d.no_balance_lines)} / {formatNumber(d.unmapped_lines)}
                  </td>
                  <td className="py-1.5 pr-3">{formatNumber(d.cancelled_done)}</td>
                  <td className="py-1.5 pr-3">{formatNumber(d.units_committed)}</td>
                  <td className={cn("py-1.5", d.short_units > 0 ? "font-semibold text-[#B45309]" : "text-[#94A3B8]")}>
                    {formatNumber(d.short_units)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          <p className="mt-1.5 flex items-center gap-1.5 text-[11px] text-[#94A3B8]">
            <ClipboardCheck className="h-3.5 w-3.5" />
            Unit kurang: pesanan dikirim melebihi stok SENTRIX saat itu. Periksa dengan Stock Opname.
          </p>
        </div>
      ) : (
        !query.isLoading && (
          <p className="mt-3 text-[12px] text-[#64748B]">Belum ada pesanan sejak siklus stok aktif.</p>
        )
      )}
    </section>
  );
}
