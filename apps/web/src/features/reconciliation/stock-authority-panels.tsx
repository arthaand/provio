"use client";

import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, ArrowRight, CheckCircle2, ChevronDown, ClipboardCheck } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import type { SyncConflictRow } from "@/features/synchub/types";
import { api } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n";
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

function formatDay(iso: string, locale: string): string {
  const d = new Date(`${iso}T00:00:00`);
  return d.toLocaleDateString(locale === "en" ? "en-GB" : "id-ID", { weekday: "short", day: "2-digit", month: "short" });
}

/** Phones: shows or hides a panel's details; hidden from md up, where details always show. */
function PanelToggle({ open, onToggle }: { open: boolean; onToggle: () => void }) {
  const { t } = useLocale();
  return (
    <button
      type="button"
      onClick={onToggle}
      aria-expanded={open}
      aria-label={open ? t("Sembunyikan rincian", "Hide details") : t("Lihat rincian", "Show details")}
      className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border border-[#E2E8F0] text-[#475569] md:hidden"
    >
      <ChevronDown className={cn("h-4 w-4 transition-transform", open && "rotate-180")} />
    </button>
  );
}

function signed(n: number): string {
  return n > 0 ? `+${formatNumber(n)}` : formatNumber(n);
}

/**
 * Channel stock differences found by the Shopee and Loopa catalog syncs.
 * PROVIO stock is never overwritten by a channel; each difference is an
 * INVENTORY_MISMATCH conflict resolved in Sync Hub (audit F-01/F-03).
 */
export function ChannelMismatchPanel() {
  const { t } = useLocale();
  const [open, setOpen] = useState(false);
  const query = useQuery({
    queryKey: ["sync-hub", "conflicts", "INVENTORY_MISMATCH", "OPEN"],
    queryFn: () => api<{ items: SyncConflictRow[] }>("/sync-hub/conflicts?status=OPEN&type=INVENTORY_MISMATCH"),
  });
  const items = query.data?.items ?? [];
  const top = [...items]
    .map((c) => ({ c, PROVIO: num(c.PROVIO_value) ?? 0, channel: num(c.source_value) ?? 0 }))
    .sort((a, b) => Math.abs(b.channel - b.PROVIO) - Math.abs(a.channel - a.PROVIO))
    .slice(0, 8);

  return (
    <section className="rounded-2xl border border-[#E2E8F0] bg-white p-4">
      <div className="flex flex-col gap-3 md:flex-row md:flex-wrap md:items-start md:justify-between">
        <div className="min-w-0">
          <div className="flex items-start justify-between gap-3">
            <div className="min-w-0">
          <p className="text-[11px] font-semibold tracking-wide text-[#64748B] uppercase">
            {t("Selisih stok channel", "Channel stock differences")}
          </p>
          <h2 className="text-[15px] font-bold text-[#0F172A]">
            {query.isLoading
              ? t("Memuat…", "Loading…")
              : items.length === 0
                ? t("Stok channel sama dengan PROViO", "Channel stock matches PROViO")
                : t("{n} SKU berbeda dengan PROViO", "{n} SKUs differ from PROViO", {
                    n: `${formatNumber(items.length)}${items.length >= 200 ? "+" : ""}`,
                  })}
          </h2>
            </div>
            {items.length > 0 && <PanelToggle open={open} onToggle={() => setOpen((v) => !v)} />}
          </div>
          <p className={cn("mt-0.5 max-w-[640px] text-[12px] text-[#64748B]", !open && "hidden md:block")}>
            {t(
              "Sinkronisasi katalog Shopee dan Loopa tidak mengubah stok PROViO. Selisih dicatat di sini; pilih “Pertahankan PROViO” untuk mengirim ulang stok PROViO ke channel, atau koreksi stok fisik lewat Stock Opname.",
              "Shopee and Loopa catalog syncs never change PROViO stock. Differences are listed here; choose “Keep PROViO” to resend PROViO stock to the channel, or correct physical stock with a Stock Opname.",
            )}
          </p>
        </div>
        <Link
          href="/sync/history?tab=conflicts"
          className={cn(
            "inline-flex h-10 shrink-0 items-center justify-center gap-1.5 rounded-lg bg-[#E6F2FF] px-3 text-[12.5px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF] md:h-8 md:text-[12px]",
            !open && items.length > 0 && "hidden md:inline-flex",
          )}
        >
          <span>{t("Tinjau di Sync Hub", "Review in Sync Hub")}</span>
          <ArrowRight className="h-3.5 w-3.5" />
        </Link>
      </div>

      {top.length > 0 && (
        <div className={cn("mt-3", !open && "hidden md:block")}>
          {/* Phones: one compact card per SKU. */}
          <ul className="space-y-2 md:hidden">
            {top.map(({ c, PROVIO, channel }) => {
              const diff = channel - PROVIO;
              return (
                <li key={c.id} className="rounded-xl border border-[#EEF2F7] p-3">
                  <div className="flex items-start gap-2.5">
                    <ChannelBadge channel={c.channel_code} className="h-7 w-7 shrink-0 rounded-lg" />
                    <div className="min-w-0 flex-1">
                      <p className="truncate font-mono text-[12.5px] font-semibold text-[#0F172A]">{c.internal_sku}</p>
                      <p className="truncate text-[11.5px] text-[#64748B]">{c.product_name}</p>
                    </div>
                    <span
                      className={cn(
                        "shrink-0 rounded-full px-2 py-0.5 text-[12px] font-bold tabular-nums",
                        diff > 0 ? "bg-[#FEE2E2] text-[#B91C1C]" : "bg-[#FEF3C7] text-[#92400E]",
                      )}
                    >
                      {signed(diff)}
                    </span>
                  </div>
                  <div className="mt-2 grid grid-cols-2 gap-2 text-center text-[11px]">
                    <div className="rounded-lg bg-[#F8FAFC] py-1.5">
                      <p className="text-[15px] font-bold text-[#0F172A] tabular-nums">{formatNumber(PROVIO)}</p>
                      <p className="text-[#64748B]">{t("PROViO tersedia", "PROViO available")}</p>
                    </div>
                    <div className="rounded-lg bg-[#F0F7FF] py-1.5">
                      <p className="text-[15px] font-bold text-[#007AFF] tabular-nums">{formatNumber(channel)}</p>
                      <p className="text-[#64748B]">{c.channel_code}</p>
                    </div>
                  </div>
                </li>
              );
            })}
          </ul>
          <div className="hidden overflow-x-auto md:block">
            <table className="w-full min-w-[560px] text-[12.5px]">
              <thead>
                <tr className="border-b border-[#E2E8F0] text-left text-[11px] text-[#64748B]">
                  <th className="py-1.5 pr-3 font-semibold">SKU</th>
                  <th className="py-1.5 pr-3 font-semibold">Channel</th>
                  <th className="py-1.5 pr-3 text-right font-semibold">{t("PROViO tersedia", "PROViO available")}</th>
                  <th className="py-1.5 pr-3 text-right font-semibold">Channel</th>
                  <th className="py-1.5 text-right font-semibold">{t("Selisih", "Difference")}</th>
                </tr>
              </thead>
              <tbody>
                {top.map(({ c, PROVIO, channel }) => (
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
                    <td className="py-1.5 pr-3 text-right font-bold text-[#0F172A]">{formatNumber(PROVIO)}</td>
                    <td className="py-1.5 pr-3 text-right font-semibold text-[#007AFF]">{formatNumber(channel)}</td>
                    <td className={cn("py-1.5 text-right font-bold", channel > PROVIO ? "text-[#DC2626]" : "text-[#B45309]")}>
                      {signed(channel - PROVIO)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className="mt-2 text-[11px] text-[#94A3B8]">
            {t(
              "Selisih positif: channel menjual lebih banyak dari stok PROViO (risiko overselling).",
              "Positive difference: the channel sells more than PROViO stock (overselling risk).",
            )}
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
  const { t, locale } = useLocale();
  const [open, setOpen] = useState(false);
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
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 items-start gap-3">
          <span
            className={cn(
              "mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg",
              healthy ? "bg-[#34C759] text-white" : "bg-[#FF9500] text-white",
            )}
          >
            {healthy ? <CheckCircle2 className="h-4 w-4" /> : <AlertTriangle className="h-4 w-4" />}
          </span>
          <div className="min-w-0">
            <p className="text-[11px] font-semibold tracking-wide text-[#64748B] uppercase">
              {t("Siklus stok pesanan · 14 hari", "Order stock cycle · 14 days")}
            </p>
            <h2 className="text-[15px] font-bold text-[#0F172A]">
              {query.isLoading
                ? t("Memuat…", "Loading…")
                : query.isError
                  ? t("Gagal memuat pemeriksaan", "Could not load the check")
                  : healthy
                    ? pending > 0
                      ? t("{n} baris sedang diproses", "{n} lines being processed", { n: formatNumber(pending) })
                      : t("Semua pesanan sudah tercermin di stok", "Every order is reflected in stock")
                    : t("{n} baris pesanan belum tercermin di stok", "{n} order lines not yet reflected in stock", {
                        n: formatNumber(rep?.stale_missing ?? 0),
                      })}
            </h2>
            <p className={cn("mt-0.5 max-w-[640px] text-[12px] text-[#64748B]", !open && "hidden md:block")}>
              {t(
                "Pesanan belum dikirim menahan stok (reservasi), pesanan dikirim mengurangi stok fisik, pesanan batal melepas tahanan.",
                "Unshipped orders hold stock (reservation), shipped orders reduce physical stock, cancelled orders release the hold.",
              )}
              {rep?.enabled_since
                ? " " +
                  t("Aktif sejak {at}.", "Active since {at}.", {
                    at: new Date(rep.enabled_since).toLocaleString(locale === "en" ? "en-GB" : "id-ID", {
                      dateStyle: "medium",
                      timeStyle: "short",
                    }),
                  })
                : ""}
              {attention > 0
                ? " " +
                  t(
                    "{n} baris tidak bisa diproses (tanpa saldo / belum dipetakan).",
                    "{n} lines cannot be processed (no balance / not mapped).",
                    { n: formatNumber(attention) },
                  )
                : ""}
            </p>
            {(rep?.returns_awaiting ?? 0) > 0 && (
              <Link href="/returns" className="mt-1 inline-flex items-center gap-1 text-[12px] font-semibold text-[#007AFF]">
                {t("{n} retur menunggu diterima", "{n} returns awaiting receipt", { n: formatNumber(rep?.returns_awaiting ?? 0) })}{" "}
                <ArrowRight className="h-3.5 w-3.5" />
              </Link>
            )}
          </div>
        </div>
        {days.length > 0 && <PanelToggle open={open} onToggle={() => setOpen((v) => !v)} />}
      </div>

      {days.length > 0 ? (
        <div className={cn("mt-3", !open && "hidden md:block")}>
          {/* Phones: one card per day, problems highlighted. */}
          <ul className="max-h-[420px] space-y-2 overflow-y-auto md:hidden">
            {days.map((d) => {
              const stuck = d.missing_lines + d.cancel_pending;
              const noMap = d.no_balance_lines + d.unmapped_lines;
              return (
                <li key={d.date} className={cn("rounded-xl border p-3", stuck > 0 ? "border-[#FECACA] bg-[#FFFBFB]" : "border-[#EEF2F7]")}>
                  <div className="flex items-center justify-between gap-2">
                    <p className="text-[13px] font-bold text-[#0F172A]">{formatDay(d.date, locale)}</p>
                    <div className="flex flex-wrap justify-end gap-1 text-[10.5px] font-semibold">
                      {stuck > 0 && (
                        <span className="rounded-full bg-[#FEE2E2] px-2 py-0.5 text-[#B91C1C]">
                          {t("{n} tertunda", "{n} pending", { n: formatNumber(stuck) })}
                        </span>
                      )}
                      {noMap > 0 && (
                        <span className="rounded-full bg-[#FEF3C7] px-2 py-0.5 text-[#92400E]">
                          {t("{n} tanpa saldo/map", "{n} no balance/map", { n: formatNumber(noMap) })}
                        </span>
                      )}
                      {d.short_units > 0 && (
                        <span className="rounded-full bg-[#FEF3C7] px-2 py-0.5 text-[#92400E]">
                          {t("{n} unit kurang", "{n} units short", { n: formatNumber(d.short_units) })}
                        </span>
                      )}
                      {stuck === 0 && noMap === 0 && d.short_units === 0 && (
                        <span className="rounded-full bg-[#DCFCE7] px-2 py-0.5 text-[#047857]">OK</span>
                      )}
                    </div>
                  </div>
                  <div className="mt-2 grid grid-cols-3 gap-1.5 text-center text-[10.5px] text-[#64748B]">
                    <div className="rounded-lg bg-[#F0F7FF] px-1 py-1.5">
                      <p className="text-[13px] font-bold text-[#007AFF] tabular-nums">
                        {formatNumber(d.held_lines)}
                        <span className="font-normal text-[#94A3B8]">/{formatNumber(d.open_lines)}</span>
                      </p>
                      <p>{t("Ditahan", "Held")}</p>
                    </div>
                    <div className="rounded-lg bg-[#ECFDF5] px-1 py-1.5">
                      <p className="text-[13px] font-bold text-[#047857] tabular-nums">
                        {formatNumber(d.committed_lines)}
                        <span className="font-normal text-[#94A3B8]">/{formatNumber(d.shipped_lines)}</span>
                      </p>
                      <p>{t("Dipotong", "Deducted")}</p>
                    </div>
                    <div className="rounded-lg bg-[#F8FAFC] px-1 py-1.5">
                      <p className="text-[13px] font-bold text-[#0F172A] tabular-nums">{formatNumber(d.units_committed)}</p>
                      <p>{t("Unit keluar", "Units out")}</p>
                    </div>
                  </div>
                </li>
              );
            })}
          </ul>
          <div className="hidden overflow-x-auto md:block">
            <table className="w-full min-w-[720px] text-[12.5px]">
              <thead>
                <tr className="border-b border-[#E2E8F0] text-right text-[11px] text-[#64748B]">
                  <th className="py-1.5 pr-3 text-left font-semibold">{t("Tanggal", "Date")}</th>
                  <th className="py-1.5 pr-3 font-semibold">{t("Belum dikirim · ditahan", "Unshipped · held")}</th>
                  <th className="py-1.5 pr-3 font-semibold">{t("Dikirim · dipotong", "Shipped · deducted")}</th>
                  <th className="py-1.5 pr-3 font-semibold">{t("Tertunda", "Pending")}</th>
                  <th className="py-1.5 pr-3 font-semibold">{t("Tanpa saldo / map", "No balance / map")}</th>
                  <th className="py-1.5 pr-3 font-semibold">{t("Batal selesai", "Cancelled")}</th>
                  <th className="py-1.5 pr-3 font-semibold">{t("Unit keluar", "Units out")}</th>
                  <th className="py-1.5 font-semibold">{t("Unit kurang", "Units short")}</th>
                </tr>
              </thead>
              <tbody>
                {days.map((d) => (
                  <tr key={d.date} className="border-b border-[#F1F5F9] text-right last:border-0">
                    <td className="py-1.5 pr-3 text-left font-semibold text-[#0F172A]">{formatDay(d.date, locale)}</td>
                    <td className="py-1.5 pr-3">
                      {formatNumber(d.open_lines)} · <span className="font-semibold text-[#007AFF]">{formatNumber(d.held_lines)}</span>
                    </td>
                    <td className="py-1.5 pr-3">
                      {formatNumber(d.shipped_lines)} · <span className="font-semibold text-[#059669]">{formatNumber(d.committed_lines)}</span>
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
          </div>
          <p className="mt-2 flex items-start gap-1.5 text-[11px] text-[#94A3B8]">
            <ClipboardCheck className="mt-px h-3.5 w-3.5 shrink-0" />
            {t(
              "Unit kurang: pesanan dikirim melebihi stok PROViO saat itu. Periksa dengan Stock Opname.",
              "Units short: an order shipped more than PROViO stock at the time. Check with a Stock Opname.",
            )}
          </p>
        </div>
      ) : (
        !query.isLoading && (
          <p className="mt-3 text-[12px] text-[#64748B]">
            {t("Belum ada pesanan sejak siklus stok aktif.", "No orders since the stock cycle became active.")}
          </p>
        )
      )}
    </section>
  );
}
