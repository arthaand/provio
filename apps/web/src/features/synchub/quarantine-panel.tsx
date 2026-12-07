"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { RefreshCw, ShieldAlert, Unlock } from "lucide-react";
import { useState } from "react";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { api, errorMessage } from "@/lib/api/client";
import { cn, formatNumber } from "@/lib/utils/format";

type QuarantineRow = {
  id: string;
  variant_id: string;
  channel_code: string;
  internal_sku: string;
  product_name: string;
  error_code: string;
  error_message: string;
  failure_count: number;
  first_failed_at: string;
  last_failed_at: string;
  retry_after: string;
  status: "ACTIVE" | "RELEASED";
};

function reasonOf(r: QuarantineRow): string {
  const m = r.error_message.toLowerCase();
  if (m.includes("abnormal")) return "Produk berstatus abnormal di channel";
  if (m.includes("belum terpetakan") || r.error_code === "UNMAPPED_CHANNEL_SKU") return "SKU belum dipetakan ke channel";
  if (m.includes("not found") || m.includes("deleted") || m.includes("not exist")) return "Produk tidak ditemukan / terhapus";
  return "Ditolak channel";
}

function fmt(iso: string): string {
  return new Date(iso).toLocaleString("id-ID", { dateStyle: "short", timeStyle: "short" });
}

/**
 * SKUs whose stock push a channel rejects for good (audit F-10). Automatic
 * jobs skip them until the retry time; releasing one queues a push at once.
 */
export function QuarantinePanel() {
  const queryClient = useQueryClient();
  const query = useQuery({
    queryKey: ["sync-hub", "quarantine"],
    queryFn: () => api<{ items: QuarantineRow[] }>("/sync-hub/quarantine?status=ACTIVE"),
  });
  const [busyId, setBusyId] = useState<string | null>(null);
  const [message, setMessage] = useState<{ tone: "ok" | "err"; text: string } | null>(null);
  const items = query.data?.items ?? [];
  const byChannel = items.reduce<Record<string, number>>((acc, r) => {
    acc[r.channel_code] = (acc[r.channel_code] ?? 0) + 1;
    return acc;
  }, {});

  async function release(r: QuarantineRow) {
    setBusyId(r.id);
    try {
      await api(`/sync-hub/quarantine/${r.id}/release`, { method: "POST", body: {} });
      setMessage({ tone: "ok", text: `${r.internal_sku} dilepas dari karantina ${r.channel_code}; stok dikirim ulang.` });
      await queryClient.invalidateQueries({ queryKey: ["sync-hub", "quarantine"] });
    } catch (err) {
      setMessage({ tone: "err", text: `Gagal melepas ${r.internal_sku}: ${errorMessage(err)}` });
    } finally {
      setBusyId(null);
    }
  }

  return (
    <section className="rounded-2xl border border-[#E2E8F0] bg-white p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex items-start gap-3">
          <span
            className={cn(
              "mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-white",
              items.length > 0 ? "bg-[#FF9500]" : "bg-[#34C759]",
            )}
          >
            <ShieldAlert className="h-4 w-4" />
          </span>
          <div>
            <p className="text-[11px] font-semibold tracking-wide text-[#64748B] uppercase">Karantina SKU</p>
            <h2 className="text-[15px] font-bold text-[#0F172A]">
              {query.isLoading
                ? "Memuat…"
                : items.length === 0
                  ? "Tidak ada SKU yang dikarantina"
                  : `${formatNumber(items.length)} SKU dilewati oleh sinkronisasi otomatis`}
            </h2>
            <p className="mt-0.5 max-w-[680px] text-[12px] text-[#64748B]">
              SKU yang ditolak permanen oleh channel (produk abnormal, terhapus, atau belum dipetakan) tidak lagi diulang di
              setiap job. Perbaiki produknya di channel, lalu lepas karantina, atau tunggu percobaan ulang otomatis setelah
              24 jam. Push manual tetap mencoba SKU ini.
              {Object.keys(byChannel).length > 0 &&
                ` (${Object.entries(byChannel)
                  .map(([ch, n]) => `${ch} ${formatNumber(n)}`)
                  .join(", ")})`}
            </p>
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

      {message && (
        <p
          className={cn(
            "mt-3 rounded-lg px-3 py-2 text-[12.5px]",
            message.tone === "ok" ? "bg-[#F0FDF4] text-[#166534]" : "bg-[#FEF2F2] text-[#991B1B]",
          )}
        >
          {message.text}
        </p>
      )}

      {items.length > 0 && (
        <div className="mt-3 max-h-[420px] overflow-auto">
          <table className="w-full min-w-[760px] text-[12.5px]">
            <thead className="sticky top-0 bg-white">
              <tr className="border-b border-[#E2E8F0] text-left text-[11px] text-[#64748B]">
                <th className="py-1.5 pr-3 font-semibold">SKU</th>
                <th className="py-1.5 pr-3 font-semibold">Channel</th>
                <th className="py-1.5 pr-3 font-semibold">Alasan</th>
                <th className="py-1.5 pr-3 text-right font-semibold">Gagal</th>
                <th className="py-1.5 pr-3 font-semibold">Coba lagi</th>
                <th className="py-1.5 text-right font-semibold">Aksi</th>
              </tr>
            </thead>
            <tbody>
              {items.map((r) => (
                <tr key={r.id} className="border-b border-[#F1F5F9] align-top last:border-0">
                  <td className="py-1.5 pr-3">
                    <p className="font-mono font-semibold text-[#0F172A]">{r.internal_sku}</p>
                    <p className="max-w-[260px] truncate text-[11px] text-[#64748B]" title={r.product_name}>
                      {r.product_name}
                    </p>
                  </td>
                  <td className="py-1.5 pr-3">
                    <span className="inline-flex items-center gap-1.5 font-medium">
                      <ChannelBadge channel={r.channel_code} className="h-4 w-4 rounded-[4px]" />
                      {r.channel_code}
                    </span>
                  </td>
                  <td className="py-1.5 pr-3">
                    <p className="font-semibold text-[#B45309]">{reasonOf(r)}</p>
                    <p className="max-w-[320px] truncate text-[11px] text-[#94A3B8]" title={r.error_message}>
                      {r.error_message}
                    </p>
                  </td>
                  <td className="py-1.5 pr-3 text-right font-semibold">{formatNumber(r.failure_count)}×</td>
                  <td className="py-1.5 pr-3 text-[11.5px] text-[#475569]">{fmt(r.retry_after)}</td>
                  <td className="py-1.5 text-right">
                    <button
                      type="button"
                      disabled={busyId === r.id}
                      onClick={() => void release(r)}
                      className="inline-flex items-center gap-1 rounded-lg bg-[#E6F2FF] px-2.5 py-1 text-[11.5px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF] disabled:opacity-50"
                    >
                      <Unlock className="h-3.5 w-3.5" />
                      {busyId === r.id ? "Melepas…" : "Lepas"}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}
