"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, Clock, Lock, Plus, ShieldCheck, XCircle, Zap } from "lucide-react";
import { useMemo, useState } from "react";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { SkuAutocomplete } from "@/components/enterprise/sku-autocomplete";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { api, errorMessage } from "@/lib/api/client";
import type { Warehouse } from "@/lib/api/types";
import { useCan } from "@/lib/auth/session";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

// Reservations come from the reservation engine (stock_reservations):
//  - MARKETPLACE_ORDER: holds of marketplace orders not shipped yet. They are
//    committed when the order ships and released when it is cancelled, all
//    automatically from the order status; they cannot be changed by hand.
//  - MANUAL: holds created here (e.g. a B2B or offline order); committed or
//    released by hand, or released automatically when they expire.

type Reservation = {
  id: string;
  warehouse_id: string;
  warehouse: string;
  variant_id: string;
  sku: string;
  product_name: string;
  variant_name: string;
  order_ref: string;
  order_sn: string;
  order_status: string;
  channel: string;
  quantity: number;
  status: "PENDING" | "COMMITTED" | "RELEASED" | "EXPIRED";
  source: "MARKETPLACE_ORDER" | "MANUAL";
  expires_at: string;
  created_at: string;
  finished_at: string | null;
};

type T = (id: string, en: string, vars?: Record<string, string | number>) => string;

const TTL_OPTIONS: { value: number; label: (t: T) => string }[] = [
  { value: 30 * 60, label: (t) => t("30 menit", "30 minutes") },
  { value: 2 * 60 * 60, label: (t) => t("2 jam", "2 hours") },
  { value: 24 * 60 * 60, label: (t) => t("1 hari", "1 day") },
  { value: 3 * 24 * 60 * 60, label: (t) => t("3 hari", "3 days") },
  { value: 7 * 24 * 60 * 60, label: (t) => t("7 hari", "7 days") },
];

function relative(iso: string, t: T): string {
  const ms = new Date(iso).getTime() - Date.now();
  const abs = Math.abs(ms);
  const n =
    abs >= 86_400_000 ? Math.round(abs / 86_400_000) : abs >= 3_600_000 ? Math.round(abs / 3_600_000) : Math.max(1, Math.round(abs / 60_000));
  const unit =
    abs >= 86_400_000
      ? t("{n} hari", "{n} d", { n })
      : abs >= 3_600_000
        ? t("{n} jam", "{n} h", { n })
        : t("{n} menit", "{n} min", { n });
  return ms >= 0 ? t("{u} lagi", "in {u}", { u: unit }) : t("{u} lalu", "{u} ago", { u: unit });
}

export function ReservationsView() {
  const { t, tr, locale } = useLocale();
  const queryClient = useQueryClient();
  const canWrite = useCan("inventory:write");
  const query = useQuery({
    queryKey: ["reservations"],
    queryFn: () => api<{ items: Reservation[] }>("/reservations?limit=1000"),
  });
  const warehousesQuery = useQuery({
    queryKey: ["warehouses"],
    queryFn: () => api<{ items: Warehouse[] }>("/warehouses"),
  });
  const rows = useMemo(() => query.data?.items ?? [], [query.data]);
  const warehouses = (warehousesQuery.data?.items ?? []).filter((w) => w.status === "ACTIVE");

  const [createOpen, setCreateOpen] = useState(false);
  const [form, setForm] = useState({ orderRef: "", channel: "MANUAL", sku: "", warehouseId: "", qty: 1, ttl: 24 * 60 * 60 });
  const [busy, setBusy] = useState<string | null>(null);
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  const pending = rows.filter((r) => r.status === "PENDING");

  function formatDate(iso: string | null): string {
    if (!iso) return "—";
    return new Date(iso).toLocaleString(locale === "en" ? "en-GB" : "id-ID", { dateStyle: "medium", timeStyle: "short" });
  }

  async function refresh() {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ["reservations"] }),
      queryClient.invalidateQueries({ queryKey: ["inventory"] }),
    ]);
  }

  async function transition(r: Reservation, action: "commit" | "release") {
    setBusy(r.id);
    try {
      await api(`/reservations/${r.id}/${action}`, { method: "POST", body: {} });
      const vars = { ref: r.order_ref, qty: formatNumber(r.quantity), sku: r.sku };
      setToast({
        tone: "ok",
        msg:
          action === "commit"
            ? t(
                "Reservasi {ref} di-commit: {qty} unit {sku} keluar dari stok fisik.",
                "Reservation {ref} committed: {qty} units of {sku} left physical stock.",
                vars,
              )
            : t(
                "Reservasi {ref} dilepas: {qty} unit {sku} kembali tersedia.",
                "Reservation {ref} released: {qty} units of {sku} are available again.",
                vars,
              ),
      });
      await refresh();
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setBusy(null);
    }
  }

  async function create(e: React.FormEvent) {
    e.preventDefault();
    const orderRef = form.orderRef.trim();
    if (!orderRef || !form.sku.trim() || !form.warehouseId || form.qty < 1) return;
    setBusy("create");
    try {
      await api("/reservations", {
        method: "POST",
        body: {
          order_ref: orderRef,
          channel: form.channel,
          warehouse_id: form.warehouseId,
          sku: form.sku.trim(),
          quantity: form.qty,
          ttl_seconds: form.ttl,
          // One reservation per order and SKU, even when the form is sent twice.
          idempotency_key: `manual|${orderRef}|${form.sku.trim()}`.slice(0, 150),
        },
      });
      setToast({
        tone: "ok",
        msg: t("Stok {qty} unit {sku} ditahan untuk {ref}.", "{qty} units of {sku} held for {ref}.", {
          qty: formatNumber(form.qty),
          sku: form.sku,
          ref: orderRef,
        }),
      });
      setCreateOpen(false);
      setForm((f) => ({ ...f, orderRef: "", sku: "", qty: 1 }));
      await refresh();
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setBusy(null);
    }
  }

  const sourceLine = (r: Reservation) =>
    r.source === "MARKETPLACE_ORDER"
      ? t("Pesanan {ch} · {st}", "{ch} order · {st}", { ch: r.channel, st: r.order_status })
      : t("Manual · {ch}", "Manual · {ch}", { ch: r.channel });

  // Commit / Release of a manual hold; `block` makes the buttons fill a phone card.
  function actions(r: Reservation, block = false) {
    if (r.status !== "PENDING") return null;
    if (r.source === "MARKETPLACE_ORDER") {
      return (
        <span className={cn("inline-flex items-center gap-1 text-[11.5px] text-[#64748B]", block && "rounded-lg bg-[#F8FAFC] px-2.5 py-1.5")}>
          <Zap className="h-3.5 w-3.5 text-[#F59E0B]" />
          {t("Otomatis mengikuti status pesanan", "Follows the order status automatically")}
        </span>
      );
    }
    if (!canWrite) return null;
    const btn = cn(
      "inline-flex items-center justify-center gap-1 rounded-lg font-semibold disabled:opacity-50",
      block ? "h-10 flex-1 text-[13px]" : "px-2.5 py-1 text-[11.5px]",
    );
    return (
      <div className={cn("items-center gap-1.5", block ? "flex w-full gap-2" : "inline-flex")} onClick={(e) => e.stopPropagation()}>
        <button
          type="button"
          disabled={busy === r.id}
          onClick={() => void transition(r, "commit")}
          className={cn(btn, "bg-[#DCFCE7] text-[#15803D] hover:bg-[#BBF7D0]")}
        >
          <CheckCircle2 className={block ? "h-4 w-4" : "h-3.5 w-3.5"} />
          <span>Commit</span>
        </button>
        <button
          type="button"
          disabled={busy === r.id}
          onClick={() => void transition(r, "release")}
          className={cn(btn, "bg-[#FEE2E2] text-[#B91C1C] hover:bg-[#FECACA]")}
        >
          <XCircle className={block ? "h-4 w-4" : "h-3.5 w-3.5"} />
          <span>Release</span>
        </button>
      </div>
    );
  }

  const columns: TableColumn<Reservation>[] = [
    {
      key: "order",
      header: t("Pesanan", "Order"),
      sortValue: (r) => r.order_sn || r.order_ref,
      csvValue: (r) => r.order_sn || r.order_ref,
      render: (r) => (
        <div className="flex items-start gap-2">
          <ChannelBadge channel={r.channel} className="mt-0.5 h-5 w-5 rounded-[5px]" />
          <div>
            <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.order_sn || r.order_ref}</p>
            <p className="text-[11px] text-[#64748B]">{sourceLine(r)}</p>
          </div>
        </div>
      ),
    },
    {
      key: "sku",
      header: t("SKU & Gudang", "SKU & Warehouse"),
      sortValue: (r) => r.sku,
      csvValue: (r) => `${r.sku} (${r.warehouse})`,
      render: (r) => (
        <div className="max-w-[300px]">
          <p className="font-mono text-[12.5px] font-semibold text-[#0F172A]">{r.sku}</p>
          <p className="truncate text-[11.5px] text-[#64748B]" title={r.product_name}>
            {r.product_name}
            {r.variant_name ? ` · ${r.variant_name}` : ""} · {r.warehouse}
          </p>
        </div>
      ),
    },
    {
      key: "qty",
      header: t("Qty ditahan", "Qty held"),
      align: "right",
      sortValue: (r) => r.quantity,
      csvValue: (r) => r.quantity,
      render: (r) => (
        <span className="font-bold text-[#007AFF]">{t("{n} unit", "{n} units", { n: formatNumber(r.quantity) })}</span>
      ),
    },
    {
      key: "expires",
      header: t("Kedaluwarsa", "Expires"),
      sortValue: (r) => r.expires_at,
      csvValue: (r) => r.expires_at,
      render: (r) =>
        r.status === "PENDING" ? (
          <span className="inline-flex items-center gap-1 text-[12px] text-[#475569]" title={formatDate(r.expires_at)}>
            <Clock className="h-3.5 w-3.5 text-[#94A3B8]" />
            {relative(r.expires_at, t)}
          </span>
        ) : (
          <span className="text-[12px] text-[#94A3B8]">{t("Selesai {at}", "Done {at}", { at: formatDate(r.finished_at) })}</span>
        ),
    },
    {
      key: "status",
      header: "Status",
      sortValue: (r) => r.status,
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} />,
    },
    {
      key: "actions",
      header: t("Aksi", "Actions"),
      align: "right",
      render: (r) =>
        r.status !== "PENDING" ? <span className="text-[11.5px] text-[#94A3B8]">{formatDate(r.created_at)}</span> : actions(r),
    },
  ];

  // Phone layout of one hold: order, product, the held quantity and its clock, then the actions.
  function mobileCard(r: Reservation) {
    const live = r.status === "PENDING";
    const soon = live && new Date(r.expires_at).getTime() - Date.now() < 2 * 3_600_000;
    return (
      <div className="space-y-2.5">
        <div className="flex items-start gap-2.5">
          <ChannelBadge channel={r.channel} className="h-8 w-8 shrink-0 rounded-lg" />
          <div className="min-w-0 flex-1">
            <p className="truncate font-mono text-[13px] font-bold text-[#0F172A]">{r.order_sn || r.order_ref}</p>
            <p className="truncate text-[11.5px] text-[#64748B]">{sourceLine(r)}</p>
          </div>
          <EnterpriseStatusBadge status={r.status} />
        </div>

        <div className="flex items-center gap-3 rounded-xl bg-[#F8FAFC] px-3 py-2.5">
          <div className="min-w-0 flex-1">
            <p className="line-clamp-2 text-[12.5px] leading-snug font-semibold text-[#0F172A]">
              {r.product_name || r.sku}
              {r.variant_name ? <span className="font-normal text-[#64748B]"> · {r.variant_name}</span> : null}
            </p>
            <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px]">
              <span className="rounded-md bg-white px-1.5 py-0.5 font-mono font-semibold text-[#334155] ring-1 ring-[#E2E8F0]">{r.sku}</span>
              <span className="rounded-md bg-[#EFF6FF] px-1.5 py-0.5 font-semibold text-[#1D4ED8]">{r.warehouse}</span>
            </div>
          </div>
          <div className="shrink-0 text-right">
            <p className={cn("text-[20px] leading-none font-extrabold tabular-nums", live ? "text-[#007AFF]" : "text-[#94A3B8]")}>
              {formatNumber(r.quantity)}
            </p>
            <p className="mt-0.5 text-[10px] font-semibold text-[#64748B]">{t("unit ditahan", "units held")}</p>
          </div>
        </div>

        <p className={cn("flex items-center gap-1.5 text-[11.5px]", soon ? "font-semibold text-[#B45309]" : "text-[#64748B]")}>
          <Clock className="h-3.5 w-3.5 shrink-0" />
          {live
            ? t("Kedaluwarsa {when}", "Expires {when}", { when: relative(r.expires_at, t) })
            : t("Selesai {at}", "Done {at}", { at: formatDate(r.finished_at) })}
        </p>

        {live && actions(r, true)}
      </div>
    );
  }

  return (
    <div className="space-y-4 sm:space-y-5">
      <EnterprisePageHeader
        category={tr("inventory.resCategory")}
        title={tr("inventory.resTitle")}
        description={tr("inventory.resDesc")}
        actions={
          canWrite ? (
            <button
              type="button"
              onClick={() => {
                setForm((f) => ({ ...f, warehouseId: f.warehouseId || warehouses[0]?.id || "" }));
                setCreateOpen(true);
              }}
              className="inline-flex h-10 w-full items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[13px] font-semibold text-white hover:bg-[#0062CC] sm:h-9 sm:w-auto sm:text-[12.5px]"
            >
              <Plus className="h-4 w-4" />
              <span>{t("Reservasi Manual", "Manual Reservation")}</span>
            </button>
          ) : undefined
        }
      />

      {toast && (
        <div
          className={cn(
            "flex items-start justify-between gap-3 rounded-xl border px-3.5 py-2.5 text-[13px] font-medium sm:items-center sm:px-4",
            toast.tone === "ok" ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]" : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
          )}
        >
          <span className="min-w-0 break-words">{toast.msg}</span>
          <button type="button" onClick={() => setToast(null)} className="shrink-0 text-xs underline">
            {t("Tutup", "Close")}
          </button>
        </div>
      )}

      <div className="grid grid-cols-2 gap-2.5 sm:gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={tr("inventory.resKpiActive")}
          value={formatNumber(pending.length)}
          subtext={t("{n} dari pesanan marketplace", "{n} from marketplace orders", {
            n: formatNumber(pending.filter((r) => r.source === "MARKETPLACE_ORDER").length),
          })}
          icon={<Lock className="h-4 w-4" />}
        />
        <EnterpriseKpiCard label={tr("inventory.resKpiHeld")} value={formatNumber(pending.reduce((s, r) => s + r.quantity, 0))} />
        <EnterpriseKpiCard
          label={tr("inventory.resKpiCommitted")}
          value={formatNumber(rows.filter((r) => r.status === "COMMITTED").length)}
          tone="emerald"
          icon={<ShieldCheck className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={tr("inventory.resKpiReleased")}
          value={formatNumber(rows.filter((r) => r.status === "RELEASED" || r.status === "EXPIRED").length)}
        />
      </div>

      {query.isError ? (
        <p className="rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[13px] text-[#991B1B]">
          {t("Gagal memuat reservasi:", "Could not load reservations:")} {errorMessage(query.error)}
        </p>
      ) : (
        <EnterpriseDataTable
          data={rows}
          columns={columns}
          getRowId={(r) => r.id}
          isLoading={query.isLoading}
          searchPlaceholder={t("Cari pesanan, SKU, atau produk…", "Search order, SKU, or product…")}
          searchMatcher={(r, q) =>
            r.order_ref.toLowerCase().includes(q) ||
            r.order_sn.toLowerCase().includes(q) ||
            r.sku.toLowerCase().includes(q) ||
            r.product_name.toLowerCase().includes(q)
          }
          filters={[
            {
              key: "status",
              label: "Status",
              options: [
                { value: "PENDING", label: t("Aktif (ditahan)", "Active (held)") },
                { value: "COMMITTED", label: "Committed" },
                { value: "RELEASED", label: t("Dilepas", "Released") },
                { value: "EXPIRED", label: t("Kedaluwarsa", "Expired") },
              ],
            },
            {
              key: "source",
              label: t("Sumber", "Source"),
              options: [
                { value: "MARKETPLACE_ORDER", label: t("Pesanan marketplace", "Marketplace order") },
                { value: "MANUAL", label: "Manual" },
              ],
            },
          ]}
          filterMatcher={(r, f) =>
            (!f.status || f.status === "ALL" || r.status === f.status) &&
            (!f.source || f.source === "ALL" || r.source === f.source)
          }
          exportFilename="PROVIO-reservations.csv"
          mobileCard={mobileCard}
        />
      )}

      <DetailDrawer
        open={createOpen}
        onClose={() => {
          if (busy !== "create") setCreateOpen(false);
        }}
        title={t("Reservasi Manual", "Manual Reservation")}
        subtitle={t(
          "Tahan stok untuk pesanan di luar marketplace. Stok tersedia langsung berkurang dan dikirim ke channel.",
          "Hold stock for an order outside the marketplaces. Available stock drops right away and is sent to the channels.",
        )}
      >
        <form onSubmit={(e) => void create(e)} className="space-y-4">
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">
              {t("Nomor pesanan / referensi *", "Order number / reference *")}
            </label>
            <input
              required
              maxLength={100}
              value={form.orderRef}
              onChange={(e) => setForm({ ...form, orderRef: e.target.value })}
              placeholder="PO-B2B-0012"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[13px]"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">SKU *</label>
            <SkuAutocomplete
              value={form.sku}
              onChange={(text) => setForm({ ...form, sku: text })}
              onSelect={(row) => setForm({ ...form, sku: row.master_sku, warehouseId: row.warehouse_id })}
            />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">{t("Gudang *", "Warehouse *")}</label>
              <select
                required
                value={form.warehouseId}
                onChange={(e) => setForm({ ...form, warehouseId: e.target.value })}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                <option value="">{t("Pilih gudang", "Pick a warehouse")}</option>
                {warehouses.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.code} · {w.name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">{t("Kuantitas *", "Quantity *")}</label>
              <input
                type="number"
                min={1}
                value={form.qty}
                onChange={(e) => setForm({ ...form, qty: Math.max(1, Number(e.target.value) || 1) })}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
              />
            </div>
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">{t("Kanal", "Channel")}</label>
              <select
                value={form.channel}
                onChange={(e) => setForm({ ...form, channel: e.target.value })}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                <option value="MANUAL">Manual / B2B</option>
                <option value="OFFLINE">{t("Toko offline", "Offline store")}</option>
                <option value="WEBSITE">Website</option>
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">{t("Ditahan selama", "Hold for")}</label>
              <select
                value={form.ttl}
                onChange={(e) => setForm({ ...form, ttl: Number(e.target.value) })}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                {TTL_OPTIONS.map((o) => (
                  <option key={o.value} value={o.value}>
                    {o.label(t)}
                  </option>
                ))}
              </select>
            </div>
          </div>
          <p className="text-[11.5px] text-[#64748B]">
            {t(
              "Reservasi ditolak bila stok tersedia kurang. Setelah kedaluwarsa, stok dilepas otomatis.",
              "The reservation is refused when available stock is short. Once it expires, the stock is released automatically.",
            )}
          </p>
          <button
            type="submit"
            disabled={busy === "create" || !form.orderRef.trim() || !form.sku.trim() || !form.warehouseId}
            className="h-11 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50 sm:h-10"
          >
            {busy === "create" ? t("Menahan stok…", "Holding stock…") : t("Tahan stok", "Hold stock")}
          </button>
        </form>
      </DetailDrawer>
    </div>
  );
}
