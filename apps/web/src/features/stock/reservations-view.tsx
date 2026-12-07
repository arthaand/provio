"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, Clock, Lock, Plus, RefreshCw, ShieldCheck, XCircle } from "lucide-react";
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

const TTL_OPTIONS = [
  { value: 30 * 60, label: "30 menit" },
  { value: 2 * 60 * 60, label: "2 jam" },
  { value: 24 * 60 * 60, label: "1 hari" },
  { value: 3 * 24 * 60 * 60, label: "3 hari" },
  { value: 7 * 24 * 60 * 60, label: "7 hari" },
];

function relative(iso: string): string {
  const ms = new Date(iso).getTime() - Date.now();
  const abs = Math.abs(ms);
  const unit =
    abs >= 86_400_000
      ? `${Math.round(abs / 86_400_000)} hari`
      : abs >= 3_600_000
        ? `${Math.round(abs / 3_600_000)} jam`
        : `${Math.max(1, Math.round(abs / 60_000))} menit`;
  return ms >= 0 ? `${unit} lagi` : `${unit} lalu`;
}

function formatDate(iso: string | null): string {
  if (!iso) return "—";
  return new Date(iso).toLocaleString("id-ID", { dateStyle: "medium", timeStyle: "short" });
}

export function ReservationsView() {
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
      setToast({
        tone: "ok",
        msg:
          action === "commit"
            ? `Reservasi ${r.order_ref} di-commit: ${r.quantity} unit ${r.sku} keluar dari stok fisik.`
            : `Reservasi ${r.order_ref} dilepas: ${r.quantity} unit ${r.sku} kembali tersedia.`,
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
      setToast({ tone: "ok", msg: `Stok ${form.qty} unit ${form.sku} ditahan untuk ${orderRef}.` });
      setCreateOpen(false);
      setForm((f) => ({ ...f, orderRef: "", sku: "", qty: 1 }));
      await refresh();
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setBusy(null);
    }
  }

  const columns: TableColumn<Reservation>[] = [
    {
      key: "order",
      header: "Pesanan",
      sortValue: (r) => r.order_sn || r.order_ref,
      csvValue: (r) => r.order_sn || r.order_ref,
      render: (r) => (
        <div className="flex items-start gap-2">
          <ChannelBadge channel={r.channel} className="mt-0.5 h-5 w-5 rounded-[5px]" />
          <div>
            <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.order_sn || r.order_ref}</p>
            <p className="text-[11px] text-[#64748B]">
              {r.source === "MARKETPLACE_ORDER" ? `Pesanan ${r.channel} · ${r.order_status}` : `Manual · ${r.channel}`}
            </p>
          </div>
        </div>
      ),
    },
    {
      key: "sku",
      header: "SKU & Gudang",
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
      header: "Qty ditahan",
      align: "right",
      sortValue: (r) => r.quantity,
      csvValue: (r) => r.quantity,
      render: (r) => <span className="font-bold text-[#007AFF]">{formatNumber(r.quantity)} unit</span>,
    },
    {
      key: "expires",
      header: "Kedaluwarsa",
      sortValue: (r) => r.expires_at,
      csvValue: (r) => r.expires_at,
      render: (r) =>
        r.status === "PENDING" ? (
          <span className="inline-flex items-center gap-1 text-[12px] text-[#475569]" title={formatDate(r.expires_at)}>
            <Clock className="h-3.5 w-3.5 text-[#94A3B8]" />
            {relative(r.expires_at)}
          </span>
        ) : (
          <span className="text-[12px] text-[#94A3B8]">Selesai {formatDate(r.finished_at)}</span>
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
      header: "Aksi",
      align: "right",
      render: (r) =>
        r.status !== "PENDING" ? (
          <span className="text-[11.5px] text-[#94A3B8]">{formatDate(r.created_at)}</span>
        ) : r.source === "MARKETPLACE_ORDER" ? (
          <span className="text-[11.5px] text-[#64748B]">Otomatis mengikuti status pesanan</span>
        ) : canWrite ? (
          <div className="inline-flex items-center gap-1.5" onClick={(e) => e.stopPropagation()}>
            <button
              type="button"
              disabled={busy === r.id}
              onClick={() => void transition(r, "commit")}
              className="inline-flex items-center gap-1 rounded-lg bg-[#DCFCE7] px-2.5 py-1 text-[11.5px] font-semibold text-[#15803D] hover:bg-[#BBF7D0] disabled:opacity-50"
            >
              <CheckCircle2 className="h-3.5 w-3.5" />
              <span>Commit</span>
            </button>
            <button
              type="button"
              disabled={busy === r.id}
              onClick={() => void transition(r, "release")}
              className="inline-flex items-center gap-1 rounded-lg bg-[#FEE2E2] px-2.5 py-1 text-[11.5px] font-semibold text-[#B91C1C] hover:bg-[#FECACA] disabled:opacity-50"
            >
              <XCircle className="h-3.5 w-3.5" />
              <span>Release</span>
            </button>
          </div>
        ) : null,
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="INVENTORY · RESERVATION ENGINE"
        title="Stock Reservation"
        description="Stok yang ditahan untuk pesanan yang belum dikirim. Pesanan marketplace ditahan dan dilepas otomatis mengikuti status pesanan; reservasi manual bisa dibuat untuk pesanan di luar marketplace."
        actions={
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => void query.refetch()}
              title="Muat ulang"
              aria-label="Muat ulang"
              className="inline-flex h-9 w-9 items-center justify-center rounded-xl border border-[#E2E8F0] bg-white text-[#475569] hover:bg-[#F8FAFC]"
            >
              <RefreshCw className={cn("h-4 w-4", query.isFetching && "animate-spin")} />
            </button>
            {canWrite && (
              <button
                type="button"
                onClick={() => {
                  setForm((f) => ({ ...f, warehouseId: f.warehouseId || warehouses[0]?.id || "" }));
                  setCreateOpen(true);
                }}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
              >
                <Plus className="h-4 w-4" />
                <span>Reservasi Manual</span>
              </button>
            )}
          </div>
        }
      />

      {toast && (
        <div
          className={cn(
            "flex items-center justify-between rounded-xl border px-4 py-2.5 text-[13px] font-medium",
            toast.tone === "ok"
              ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
              : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
          )}
        >
          <span>{toast.msg}</span>
          <button type="button" onClick={() => setToast(null)} className="text-xs underline">
            Tutup
          </button>
        </div>
      )}

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label="Reservasi aktif"
          value={formatNumber(pending.length)}
          subtext={`${formatNumber(pending.filter((r) => r.source === "MARKETPLACE_ORDER").length)} dari pesanan marketplace`}
          icon={<Lock className="h-4 w-4" />}
        />
        <EnterpriseKpiCard label="Unit ditahan" value={formatNumber(pending.reduce((s, r) => s + r.quantity, 0))} />
        <EnterpriseKpiCard
          label="Committed (dikirim)"
          value={formatNumber(rows.filter((r) => r.status === "COMMITTED").length)}
          tone="emerald"
          icon={<ShieldCheck className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Dilepas / kedaluwarsa"
          value={formatNumber(rows.filter((r) => r.status === "RELEASED" || r.status === "EXPIRED").length)}
        />
      </div>

      {query.isError ? (
        <p className="rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[13px] text-[#991B1B]">
          Gagal memuat reservasi: {errorMessage(query.error)}
        </p>
      ) : (
        <EnterpriseDataTable
          data={rows}
          columns={columns}
          getRowId={(r) => r.id}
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
                { value: "PENDING", label: "Aktif (ditahan)" },
                { value: "COMMITTED", label: "Committed" },
                { value: "RELEASED", label: "Dilepas" },
                { value: "EXPIRED", label: "Kedaluwarsa" },
              ],
            },
            {
              key: "source",
              label: "Sumber",
              options: [
                { value: "MARKETPLACE_ORDER", label: "Pesanan marketplace" },
                { value: "MANUAL", label: "Manual" },
              ],
            },
          ]}
          filterMatcher={(r, f) =>
            (!f.status || f.status === "ALL" || r.status === f.status) &&
            (!f.source || f.source === "ALL" || r.source === f.source)
          }
          exportFilename="sentrix-reservations.csv"
        />
      )}

      <DetailDrawer
        open={createOpen}
        onClose={() => {
          if (busy !== "create") setCreateOpen(false);
        }}
        title="Reservasi Manual"
        subtitle="Tahan stok untuk pesanan di luar marketplace. Stok tersedia langsung berkurang dan di-push ke channel."
      >
        <form onSubmit={(e) => void create(e)} className="space-y-4">
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Nomor pesanan / referensi *</label>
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
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Gudang *</label>
              <select
                required
                value={form.warehouseId}
                onChange={(e) => setForm({ ...form, warehouseId: e.target.value })}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                <option value="">Pilih gudang</option>
                {warehouses.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.code} · {w.name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Kuantitas *</label>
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
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Kanal</label>
              <select
                value={form.channel}
                onChange={(e) => setForm({ ...form, channel: e.target.value })}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                <option value="MANUAL">Manual / B2B</option>
                <option value="OFFLINE">Toko offline</option>
                <option value="WEBSITE">Website</option>
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Ditahan selama</label>
              <select
                value={form.ttl}
                onChange={(e) => setForm({ ...form, ttl: Number(e.target.value) })}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                {TTL_OPTIONS.map((t) => (
                  <option key={t.value} value={t.value}>
                    {t.label}
                  </option>
                ))}
              </select>
            </div>
          </div>
          <p className="text-[11.5px] text-[#64748B]">
            Reservasi ditolak bila stok tersedia kurang. Setelah kedaluwarsa, stok dilepas otomatis.
          </p>
          <button
            type="submit"
            disabled={busy === "create" || !form.orderRef.trim() || !form.sku.trim() || !form.warehouseId}
            className="h-10 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
          >
            {busy === "create" ? "Menahan stok…" : "Tahan stok"}
          </button>
        </form>
      </DetailDrawer>
    </div>
  );
}
