"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Ban,
  CheckCircle2,
  ChevronDown,
  Loader2,
  PackagePlus,
  Receipt,
  Search,
  Wallet,
} from "lucide-react";
import { useState } from "react";
import { dateRangeBounds } from "@/components/enterprise/date-range-filter";
import { useResponsiveDateRange } from "@/features/dashboard/use-responsive-date-range";
import { api, errorMessage } from "@/lib/api/client";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";
import { posChannelOptions, posPaymentLabel } from "./pos-channels";

type SavedItem = {
  id: string;
  sku: string;
  product_name: string;
  variation_name: string;
  quantity: number;
  deal_price: number;
  line_net: number;
};

type SavedOrder = {
  id: string;
  invoice_no: string;
  order_date: string;
  store_name: string;
  warehouse_code: string;
  sub_channel: string;
  customer_name: string;
  customer_phone: string;
  city: string;
  payment_method: string;
  payment_status: string; // PAID | TEMPO | VOID
  due_date: string;
  notes: string;
  cashier_email: string;
  total_units: number;
  buyer_paid_amount: number;
  gross_profit: number;
  items: SavedItem[];
};

type SavedPage = {
  items: SavedOrder[];
  total_orders: number;
  net_sales: number;
  confirmed_cash: number;
  pending_receivable: number;
};

type Period = "TODAY" | "LAST_7_DAYS" | "LAST_30_DAYS";

const jakartaDay = (d: Date) =>
  new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Jakarta" }).format(d); // YYYY-MM-DD

// Presets use Jakarta days; anything else (month, custom range… from the phone dock) uses the shared bounds.
function periodRange(p: string): { from: string; to: string } {
  if (p !== "TODAY" && p !== "LAST_7_DAYS" && p !== "LAST_30_DAYS") return dateRangeBounds(p);
  const now = new Date();
  const back = p === "TODAY" ? 0 : p === "LAST_7_DAYS" ? 6 : 29;
  return {
    from: jakartaDay(new Date(now.getTime() - back * 86_400_000)),
    to: jakartaDay(now),
  };
}

export function PosSavedTransactions() {
  const { t, locale } = useLocale();
  const qc = useQueryClient();
  const { selectedStoreScope } = useSellerStores();
  // Phones: period from the bottom dock; wider screens: the preset buttons below.
  const [period, setPeriod] = useResponsiveDateRange("TODAY");
  const [channel, setChannel] = useState("ALL");
  const [status, setStatus] = useState("ALL");
  const [search, setSearch] = useState("");
  const [openId, setOpenId] = useState<string | null>(null);
  const [confirmCancel, setConfirmCancel] = useState<string | null>(null);

  const channels = posChannelOptions(t);
  const range = periodRange(period);

  const query = useQuery({
    queryKey: [
      "provio-commerce-offline-orders",
      "pos-saved",
      selectedStoreScope,
      range.from,
      range.to,
      channel,
      status,
      search.trim(),
    ],
    queryFn: () =>
      api<SavedPage>("/commerce/offline-orders", {
        query: {
          from: range.from,
          to: range.to,
          sub_channel: channel,
          payment_status: status,
          q: search.trim() || undefined,
        },
      }),
    enabled: selectedStoreScope !== "NONE",
    placeholderData: (prev) => prev,
  });

  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["provio-commerce-offline-orders"] });
    qc.invalidateQueries({ queryKey: ["provio-commerce-pos-catalog"] });
    qc.invalidateQueries({ queryKey: ["provio-commerce-overview"] });
    qc.invalidateQueries({ queryKey: ["provio-finance-overview"] });
  };

  const markPaid = useMutation({
    mutationFn: (id: string) =>
      api(`/commerce/offline-orders/${encodeURIComponent(id)}/mark-paid`, {
        method: "POST",
        body: { payment_method: "CASH" },
      }),
    onSuccess: refresh,
  });

  const cancel = useMutation({
    mutationFn: (id: string) =>
      api(`/commerce/offline-orders/${encodeURIComponent(id)}/cancel`, {
        method: "POST",
        body: { reason: "Dibatalkan dari Kasir Cepat" },
      }),
    onSuccess: () => {
      setConfirmCancel(null);
      refresh();
    },
  });

  const data = query.data;
  const orders = data?.items ?? [];
  const channelLabel = (code: string) =>
    channels.find((c) => c.value === code)?.label ?? code;

  const formatWhen = (raw: string) => {
    // API sends Jakarta wall time "YYYY-MM-DD HH:MM" without an offset.
    const d = new Date(
      /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$/.test(raw)
        ? `${raw.replace(" ", "T")}:00+07:00`
        : raw,
    );
    if (Number.isNaN(d.getTime())) return raw;
    return d.toLocaleString(locale === "en" ? "en-GB" : "id-ID", {
      timeZone: "Asia/Jakarta",
      day: "2-digit",
      month: "short",
      hour: "2-digit",
      minute: "2-digit",
    });
  };

  const statusBadge = (s: string) => {
    if (s === "PAID")
      return {
        text: t("Lunas", "Paid"),
        cls: "bg-[#ECFDF5] text-[#047857] border-[#A7F3D0]",
      };
    if (s === "TEMPO")
      return {
        text: t("Tempo", "Credit"),
        cls: "bg-[#FFFBEB] text-[#B45309] border-[#FDE68A]",
      };
    if (s === "VOID")
      return {
        text: t("Batal", "Cancelled"),
        cls: "bg-[#F1F5F9] text-[#64748B] border-[#E2E8F0]",
      };
    return { text: s, cls: "bg-[#F1F5F9] text-[#475569] border-[#E2E8F0]" };
  };

  const periods: { value: Period; label: string }[] = [
    { value: "TODAY", label: t("Hari ini", "Today") },
    { value: "LAST_7_DAYS", label: t("7 hari", "7 days") },
    { value: "LAST_30_DAYS", label: t("30 hari", "30 days") },
  ];

  const actionError = markPaid.isError
    ? markPaid.error
    : cancel.isError
      ? cancel.error
      : null;

  return (
    <div className="space-y-3.5">
      {/* Filters */}
      <div className="flex flex-col gap-2.5 rounded-2xl border border-[#E6ECF5] bg-white p-3 shadow-xs lg:flex-row lg:items-center">
        {/* Phones choose the period in the bottom dock. */}
        <div className="inline-flex rounded-xl bg-[#F1F5F9] p-1 max-sm:hidden">
          {periods.map((p) => (
            <button
              key={p.value}
              type="button"
              onClick={() => setPeriod(p.value)}
              className={cn(
                "rounded-lg px-3 py-1.5 text-[12px] font-semibold transition",
                period === p.value
                  ? "bg-white text-[#0F172A] shadow-sm"
                  : "text-[#64748B] hover:text-[#0F172A]",
              )}
            >
              {p.label}
            </button>
          ))}
        </div>
        <div className="relative flex-1">
          <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#94A3B8]" />
          <input
            type="text"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder={t(
              "Cari nota, pelanggan, atau no. telp...",
              "Search invoice, customer, or phone...",
            )}
            className="h-9 w-full rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] pr-3 pl-9 text-[12.5px] focus:border-[#EA580C] focus:bg-white focus:outline-none"
          />
        </div>
        <div className="grid grid-cols-2 gap-2 lg:flex">
          <select
            value={channel}
            onChange={(e) => setChannel(e.target.value)}
            aria-label={t("Kanal", "Channel")}
            className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-2.5 text-[12px] font-semibold text-[#334155]"
          >
            <option value="ALL">{t("Semua kanal", "All channels")}</option>
            {channels.map((c) => (
              <option key={c.value} value={c.value}>
                {c.label}
              </option>
            ))}
          </select>
          <select
            value={status}
            onChange={(e) => setStatus(e.target.value)}
            aria-label={t("Status bayar", "Payment status")}
            className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-2.5 text-[12px] font-semibold text-[#334155]"
          >
            <option value="ALL">{t("Semua status", "All statuses")}</option>
            <option value="PAID">{t("Lunas", "Paid")}</option>
            <option value="TEMPO">{t("Tempo", "Credit")}</option>
            <option value="VOID">{t("Batal", "Cancelled")}</option>
          </select>
        </div>
      </div>

      {/* Summary */}
      <div className="grid grid-cols-2 gap-2.5 lg:grid-cols-4">
        {[
          {
            label: t("Transaksi", "Transactions"),
            value: formatNumber(data?.total_orders ?? 0),
            tone: "text-[#0F172A]",
          },
          {
            label: t("Penjualan bersih", "Net sales"),
            value: formatIDR(data?.net_sales ?? 0),
            tone: "text-[#1D4ED8]",
          },
          {
            label: t("Kas diterima", "Cash received"),
            value: formatIDR(data?.confirmed_cash ?? 0),
            tone: "text-[#047857]",
          },
          {
            label: t("Piutang tempo", "Outstanding credit"),
            value: formatIDR(data?.pending_receivable ?? 0),
            tone: "text-[#B45309]",
          },
        ].map((k) => (
          <div
            key={k.label}
            className="rounded-2xl border border-[#E6ECF5] bg-white px-3.5 py-3 shadow-xs"
          >
            <p className="text-[11px] font-semibold text-[#64748B]">
              {k.label}
            </p>
            <p
              className={cn(
                "mt-0.5 font-mono text-[16px] font-extrabold tabular-nums",
                k.tone,
              )}
            >
              {query.isLoading ? "…" : k.value}
            </p>
          </div>
        ))}
      </div>

      {actionError && (
        <div className="rounded-2xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[12.5px] font-medium text-[#B91C1C]">
          {t("Aksi gagal:", "Action failed:")} {errorMessage(actionError)}
        </div>
      )}

      {/* List */}
      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-3 shadow-xs">
        {query.isLoading ? (
          <div role="status" className="space-y-2">
            {Array.from({ length: 4 }, (_, i) => (
              <div
                key={i}
                className="h-16 animate-pulse rounded-xl bg-[#F1F5F9]"
              />
            ))}
          </div>
        ) : query.isError ? (
          <div className="rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-3 py-4 text-center text-[12.5px] text-[#B91C1C]">
            {t("Transaksi gagal dimuat:", "Could not load transactions:")}{" "}
            {errorMessage(query.error)}
          </div>
        ) : orders.length === 0 ? (
          <div className="flex flex-col items-center gap-2 px-4 py-10 text-center">
            <span className="flex h-12 w-12 items-center justify-center rounded-2xl bg-[#EFF6FF] text-[#2563EB]">
              <Receipt className="h-5 w-5" />
            </span>
            <p className="text-[13px] font-semibold text-[#334155]">
              {t("Belum ada transaksi tersimpan", "No saved transactions yet")}
            </p>
            <p className="text-[11.5px] text-[#94A3B8]">
              {t(
                "Transaksi dari Kasir Cepat akan muncul di sini.",
                "Transactions from Quick Cashier will show up here.",
              )}
            </p>
          </div>
        ) : (
          <ul className="divide-y divide-[#F1F5F9]">
            {orders.map((o) => {
              const badge = statusBadge(o.payment_status);
              const isOpen = openId === o.id;
              const busy =
                (markPaid.isPending && markPaid.variables === o.id) ||
                (cancel.isPending && cancel.variables === o.id);
              return (
                <li key={o.id} className="py-1">
                  <button
                    type="button"
                    onClick={() => setOpenId(isOpen ? null : o.id)}
                    aria-expanded={isOpen}
                    className={cn(
                      "flex w-full items-center gap-3 rounded-xl px-2.5 py-2.5 text-left transition",
                      isOpen ? "bg-[#F8FAFC]" : "hover:bg-[#F8FAFC]",
                    )}
                  >
                    <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-[#FFF7ED] text-[#EA580C]">
                      <Receipt className="h-4 w-4" />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="flex flex-wrap items-center gap-1.5">
                        <span className="font-mono text-[12.5px] font-bold text-[#0F172A]">
                          {o.invoice_no}
                        </span>
                        <span
                          className={cn(
                            "rounded-md border px-1.5 py-0.5 text-[10.5px] font-bold",
                            badge.cls,
                          )}
                        >
                          {badge.text}
                        </span>
                      </span>
                      <span className="mt-0.5 block truncate text-[11.5px] text-[#64748B]">
                        {formatWhen(o.order_date)} ·{" "}
                        {channelLabel(o.sub_channel)}
                        {o.customer_name ? ` · ${o.customer_name}` : ""}
                      </span>
                    </span>
                    <span className="shrink-0 text-right">
                      <span
                        className={cn(
                          "block font-mono text-[13px] font-extrabold tabular-nums",
                          o.payment_status === "VOID"
                            ? "text-[#94A3B8] line-through"
                            : "text-[#0F172A]",
                        )}
                      >
                        {formatIDR(o.buyer_paid_amount)}
                      </span>
                      <span className="block text-[11px] text-[#64748B]">
                        {t("{n} unit", "{n} units", {
                          n: formatNumber(o.total_units),
                        })}
                      </span>
                    </span>
                    <ChevronDown
                      className={cn(
                        "h-4 w-4 shrink-0 text-[#94A3B8] transition-transform",
                        isOpen && "rotate-180",
                      )}
                    />
                  </button>

                  {isOpen && (
                    <div className="mx-2.5 mb-2 space-y-2.5 rounded-xl border border-[#EEF2F6] bg-[#FAFBFD] p-3">
                      <ul className="space-y-1.5">
                        {o.items.map((it) => (
                          <li
                            key={it.id}
                            className="flex items-center gap-2.5 text-[12px]"
                          >
                            <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-white text-[#94A3B8] ring-1 ring-[#E2E8F0]">
                              <PackagePlus className="h-3.5 w-3.5" />
                            </span>
                            <span className="min-w-0 flex-1">
                              <span className="block truncate font-semibold text-[#0F172A]">
                                {it.product_name}
                              </span>
                              <span className="block truncate font-mono text-[10.5px] text-[#64748B]">
                                {it.sku}
                                {it.variation_name
                                  ? ` · ${it.variation_name}`
                                  : ""}
                              </span>
                            </span>
                            <span className="shrink-0 font-mono text-[11.5px] text-[#64748B] tabular-nums">
                              {it.quantity} × {formatIDR(it.deal_price)}
                            </span>
                            <span className="w-24 shrink-0 text-right font-mono font-bold text-[#0F172A] tabular-nums">
                              {formatIDR(it.line_net)}
                            </span>
                          </li>
                        ))}
                      </ul>

                      <div className="grid grid-cols-2 gap-x-4 gap-y-1 border-t border-[#EEF2F6] pt-2.5 text-[11.5px] sm:grid-cols-4">
                        <Info
                          label={t("Pembayaran", "Payment")}
                          value={posPaymentLabel(o.payment_method, t)}
                        />
                        <Info
                          label={t("Toko", "Store")}
                          value={o.store_name || "-"}
                        />
                        <Info
                          label={t("Gudang", "Warehouse")}
                          value={o.warehouse_code || "-"}
                        />
                        <Info
                          label={t("Laba kotor", "Gross profit")}
                          value={formatIDR(o.gross_profit)}
                        />
                        {o.customer_phone && (
                          <Info
                            label={t("Telp", "Phone")}
                            value={o.customer_phone}
                          />
                        )}
                        {o.city && (
                          <Info label={t("Kota", "City")} value={o.city} />
                        )}
                        {o.payment_status === "TEMPO" && o.due_date && (
                          <Info
                            label={t("Jatuh tempo", "Due date")}
                            value={o.due_date}
                          />
                        )}
                        {o.cashier_email && (
                          <Info
                            label={t("Kasir", "Cashier")}
                            value={o.cashier_email}
                          />
                        )}
                      </div>
                      {o.notes && (
                        <p className="text-[11.5px] text-[#64748B] italic">
                          “{o.notes}”
                        </p>
                      )}

                      {o.payment_status !== "VOID" && (
                        <div className="flex flex-wrap items-center justify-end gap-2 border-t border-[#EEF2F6] pt-2.5">
                          {confirmCancel === o.id ? (
                            <>
                              <span className="mr-auto text-[11.5px] font-semibold text-[#B91C1C]">
                                {t(
                                  "Batalkan transaksi ini? Stok akan dikembalikan.",
                                  "Cancel this transaction? Stock will be returned.",
                                )}
                              </span>
                              <button
                                type="button"
                                onClick={() => setConfirmCancel(null)}
                                className="h-8 rounded-lg border border-[#DCE3EE] bg-white px-3 text-[12px] font-semibold text-[#475569]"
                              >
                                {t("Tidak", "No")}
                              </button>
                              <button
                                type="button"
                                disabled={busy}
                                onClick={() => cancel.mutate(o.id)}
                                className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[#DC2626] px-3 text-[12px] font-bold text-white disabled:opacity-60"
                              >
                                {busy && (
                                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                                )}
                                {t("Ya, batalkan", "Yes, cancel")}
                              </button>
                            </>
                          ) : (
                            <>
                              <button
                                type="button"
                                onClick={() => setConfirmCancel(o.id)}
                                className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[#FECACA] bg-white px-3 text-[12px] font-semibold text-[#DC2626] hover:bg-[#FEF2F2]"
                              >
                                <Ban className="h-3.5 w-3.5" />
                                {t("Batalkan", "Cancel")}
                              </button>
                              {o.payment_status === "TEMPO" && (
                                <button
                                  type="button"
                                  disabled={busy}
                                  onClick={() => markPaid.mutate(o.id)}
                                  className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[#059669] px-3 text-[12px] font-bold text-white hover:bg-[#047857] disabled:opacity-60"
                                >
                                  {busy ? (
                                    <Loader2 className="h-3.5 w-3.5 animate-spin" />
                                  ) : (
                                    <Wallet className="h-3.5 w-3.5" />
                                  )}
                                  {t(
                                    "Tandai lunas (tunai)",
                                    "Mark paid (cash)",
                                  )}
                                </button>
                              )}
                            </>
                          )}
                        </div>
                      )}
                      {o.payment_status === "PAID" && (
                        <p className="flex items-center gap-1 text-[11px] text-[#047857]">
                          <CheckCircle2 className="h-3.5 w-3.5" />
                          {t(
                            "Sudah tercatat di PROViO Finance",
                            "Recorded in PROViO Finance",
                          )}
                        </p>
                      )}
                    </div>
                  )}
                </li>
              );
            })}
          </ul>
        )}
        {query.isFetching && !query.isLoading && (
          <p className="mt-2 flex items-center justify-center gap-1.5 text-[11px] text-[#64748B]">
            <Loader2 className="h-3 w-3 animate-spin" />{" "}
            {t("Memperbarui...", "Updating...")}
          </p>
        )}
      </div>
    </div>
  );
}

function Info({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0">
      <p className="text-[10.5px] text-[#94A3B8]">{label}</p>
      <p className="truncate font-semibold text-[#334155]">{value}</p>
    </div>
  );
}
