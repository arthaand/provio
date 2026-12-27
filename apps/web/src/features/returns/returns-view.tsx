"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Calendar, PackageCheck, PackageX, RefreshCw, Store, Undo2 } from "lucide-react";
import { useCallback, useMemo, useState } from "react";
import {
  ConfirmDialog,
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { api, errorMessage } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

type OrderReturn = {
  id: string;
  order_id: string;
  order_sn: string;
  store_id: string;
  store_code: string;
  store_name: string;
  channel_code: string;
  source: "RETURN" | "FAILED_DELIVERY";
  variant_id: string;
  sku: string;
  product_name: string;
  variant_name: string;
  warehouse_id: string;
  warehouse_code: string;
  qty_expected: number;
  qty_sellable: number;
  qty_damaged: number;
  status: "AWAITING" | "RECEIVED" | "CLOSED";
  /** False when the opening stock has these goods already: only the cost is corrected. */
  adds_stock: boolean;
  note: string;
  handled_at: string | null;
  order_status: string;
  order_date: string;
  created_at: string;
};

type Warehouse = { id: string; code: string; name: string; status: string };

const STATUS_LABEL: Record<OrderReturn["status"], string> = {
  AWAITING: "Menunggu diterima",
  RECEIVED: "Diterima",
  CLOSED: "Ditutup",
};

function StatusPill({ status }: { status: OrderReturn["status"] }) {
  return (
    <span
      className={cn(
        "inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-semibold",
        status === "AWAITING" && "bg-[#FFF7ED] text-[#B45309]",
        status === "RECEIVED" && "bg-[#ECFDF5] text-[#047857]",
        status === "CLOSED" && "bg-[#F1F5F9] text-[#475569]",
      )}
    >
      {STATUS_LABEL[status]}
    </span>
  );
}

function formatDate(iso: string | null): string {
  if (!iso) return "—";
  return new Date(iso).toLocaleString("id-ID", { dateStyle: "medium", timeStyle: "short" });
}

function toWibDateKey(iso: string | null | undefined): string {
  if (!iso) return "";
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: "Asia/Jakarta",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(new Date(iso));
}

function wibDaysAgoKey(days: number): string {
  const d = new Date(Date.now() - days * 86_400_000);
  return toWibDateKey(d.toISOString());
}

export function ReturnsView() {
  const { tr } = useLocale();
  const queryClient = useQueryClient();
  const returnsQuery = useQuery({
    queryKey: ["returns"],
    queryFn: () => api<{ items: OrderReturn[] }>("/returns?limit=1000"),
  });
  const warehousesQuery = useQuery({
    queryKey: ["warehouses"],
    queryFn: () => api<{ items: Warehouse[] }>("/warehouses"),
  });
  const rows = useMemo(() => returnsQuery.data?.items ?? [], [returnsQuery.data]);
  const warehouses = (warehousesQuery.data?.items ?? []).filter((w) => w.status === "ACTIVE");

  const [selectedStore, setSelectedStore] = useState<string>("ALL");
  const [dateField, setDateField] = useState<"created_at" | "order_date">("created_at");
  const [dateFrom, setDateFrom] = useState<string>("");
  const [dateTo, setDateTo] = useState<string>("");
  const [filteredRows, setFilteredRows] = useState<OrderReturn[] | null>(null);
  const [receiving, setReceiving] = useState<OrderReturn | null>(null);
  const [closing, setClosing] = useState<OrderReturn | null>(null);
  const [form, setForm] = useState({ sellable: 0, damaged: 0, warehouseId: "", note: "" });
  const [busy, setBusy] = useState(false);
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  const dateFilteredRows = useMemo(() => {
    if (!dateFrom && !dateTo) return rows;
    return rows.filter((r) => {
      const key = toWibDateKey(dateField === "order_date" ? r.order_date : r.created_at);
      if (!key) return false;
      if (dateFrom && key < dateFrom) return false;
      if (dateTo && key > dateTo) return false;
      return true;
    });
  }, [rows, dateField, dateFrom, dateTo]);

  const storeGroups = useMemo(() => {
    const map = new Map<string, { key: string; label: string; total: number; awaiting: number; awaitingUnits: number }>();
    for (const r of dateFilteredRows) {
      const key = r.store_id || "UNASSIGNED";
      const label = r.store_name || r.store_code || "Tanpa Store";
      const cur = map.get(key) ?? { key, label, total: 0, awaiting: 0, awaitingUnits: 0 };
      cur.total += 1;
      if (r.status === "AWAITING") {
        cur.awaiting += 1;
        cur.awaitingUnits += r.qty_expected;
      }
      map.set(key, cur);
    }
    return Array.from(map.values()).sort((a, b) => b.awaiting - a.awaiting || a.label.localeCompare(b.label));
  }, [dateFilteredRows]);

  const storeRows = useMemo(() => {
    if (selectedStore === "ALL") return dateFilteredRows;
    return dateFilteredRows.filter((r) => (r.store_id || "UNASSIGNED") === selectedStore);
  }, [dateFilteredRows, selectedStore]);

  const activeRows = filteredRows ?? storeRows;
  const awaiting = activeRows.filter((r) => r.status === "AWAITING");
  const received = activeRows.filter((r) => r.status === "RECEIVED");
  const handleFilteredChange = useCallback((next: OrderReturn[]) => {
    setFilteredRows(next);
  }, []);

  function openReceive(r: OrderReturn) {
    setForm({ sellable: r.qty_expected, damaged: 0, warehouseId: r.warehouse_id || warehouses[0]?.id || "", note: "" });
    setReceiving(r);
  }

  async function refresh() {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ["returns"] }),
      queryClient.invalidateQueries({ queryKey: ["inventory"] }),
      queryClient.invalidateQueries({ predicate: (q) => String(q.queryKey[0]).startsWith("provio-finance") }),
    ]);
  }

  async function submitReceive() {
    if (!receiving || busy) return;
    setBusy(true);
    try {
      await api(`/returns/${receiving.id}/receive`, {
        method: "POST",
        body: {
          warehouse_id: form.warehouseId,
          sellable_qty: form.sellable,
          damaged_qty: form.damaged,
          note: form.note,
        },
      });
      setToast({
        tone: "ok",
        msg: receiving.adds_stock
          ? `Retur ${receiving.order_sn} diterima: ${form.sellable} unit kembali ke stok, ${form.damaged} unit dicatat rusak.`
          : `Retur ${receiving.order_sn} diterima: HPP ${form.sellable} unit dikoreksi, stok tidak berubah.`,
      });
      setReceiving(null);
      await refresh();
    } catch (err) {
      setToast({ tone: "err", msg: `Gagal menerima retur: ${errorMessage(err)}` });
    } finally {
      setBusy(false);
    }
  }

  async function submitClose(note: string) {
    if (!closing || busy) return;
    setBusy(true);
    try {
      await api(`/returns/${closing.id}/close`, { method: "POST", body: { note } });
      setToast({ tone: "ok", msg: `Retur ${closing.order_sn} ditutup tanpa perubahan stok.` });
      setClosing(null);
      await refresh();
    } catch (err) {
      setToast({ tone: "err", msg: `Gagal menutup retur: ${errorMessage(err)}` });
    } finally {
      setBusy(false);
    }
  }

  const total = form.sellable + form.damaged;
  const formValid =
    !!receiving && form.sellable >= 0 && form.damaged >= 0 && total >= 1 && total <= receiving.qty_expected && (!!form.warehouseId || !receiving.adds_stock);

  const columns: TableColumn<OrderReturn>[] = [
    {
      key: "order",
      header: tr("commerce.returnsColOrder"),
      sortValue: (r) => r.order_sn,
      csvValue: (r) => `${r.channel_code} ${r.order_sn}`,
      render: (r) => (
        <div className="flex items-start gap-2">
          <ChannelBadge channel={r.channel_code} className="mt-0.5 h-5 w-5 rounded-[5px]" />
          <div>
            <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.order_sn}</p>
            <p className="text-[11px] text-[#64748B]">
              {r.source === "RETURN" ? tr("commerce.returnsSourceBuyer") : tr("commerce.returnsSourceFailed")}
            </p>
            {!r.adds_stock && <p className="text-[11px] font-semibold text-[#B45309]">{tr("commerce.returnsCogsOnly")}</p>}
          </div>
        </div>
      ),
    },
    {
      key: "date",
      header: tr("commerce.returnsColDate"),
      sortValue: (r) => (dateField === "order_date" ? r.order_date : r.created_at),
      csvValue: (r) => `Retur: ${formatDate(r.created_at)} | Pembelian: ${formatDate(r.order_date)}`,
      render: (r) => (
        <div className="whitespace-nowrap">
          <p className="text-[12px] font-semibold text-[#0F172A]">Retur: {formatDate(r.created_at)}</p>
          <p className="text-[11px] text-[#64748B]">Beli: {formatDate(r.order_date)}</p>
        </div>
      ),
    },
    {
      key: "product",
      header: tr("commerce.returnsColProduct"),
      sortValue: (r) => r.sku,
      csvValue: (r) => `${r.sku} ${r.product_name}`,
      render: (r) => (
        <div className="max-w-[300px]">
          <p className="font-mono text-[12px] font-semibold text-[#0F172A]">{r.sku}</p>
          <p className="truncate text-[11.5px] text-[#475569]" title={r.product_name}>
            {r.product_name}
            {r.variant_name ? ` · ${r.variant_name}` : ""}
          </p>
        </div>
      ),
    },
    {
      key: "qty",
      header: tr("commerce.returnsColQty"),
      align: "right",
      sortValue: (r) => r.qty_expected,
      csvValue: (r) => `${r.qty_expected}/${r.qty_sellable}/${r.qty_damaged}`,
      render: (r) =>
        r.status === "RECEIVED" ? (
          <span className="text-[12px]">
            <span className="font-bold text-[#047857]">{r.qty_sellable}</span> layak ·{" "}
            <span className={cn("font-bold", r.qty_damaged > 0 ? "text-[#DC2626]" : "text-[#94A3B8]")}>
              {r.qty_damaged}
            </span>{" "}
            rusak
          </span>
        ) : (
          <span className="font-bold text-[#0F172A]">{formatNumber(r.qty_expected)}</span>
        ),
    },
    {
      key: "store",
      header: tr("commerce.returnsColStore"),
      sortValue: (r) => r.store_name || "Tanpa Store",
      csvValue: (r) => r.store_name || r.store_code || "Tanpa Store",
      render: (r) => (
        <span className="inline-flex items-center gap-1 rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] px-2 py-0.5 text-[11.5px] font-semibold text-[#334155]">
          <Store className="h-3 w-3 text-[#007AFF]" />
          {r.store_name || r.store_code || "Tanpa Store"}
        </span>
      ),
    },
    {
      key: "warehouse",
      header: tr("commerce.returnsColWarehouse"),
      csvValue: (r) => r.warehouse_code,
      render: (r) => <span className="text-[12px] text-[#475569]">{r.warehouse_code || "—"}</span>,
    },
    {
      key: "status",
      header: tr("commerce.returnsColStatus"),
      sortValue: (r) => r.status,
      csvValue: (r) => r.status,
      render: (r) => <StatusPill status={r.status} />,
    },
    {
      key: "action",
      header: tr("commerce.returnsColAction"),
      align: "right",
      render: (r) =>
        r.status === "AWAITING" ? (
          <div className="flex justify-end gap-1.5">
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                openReceive(r);
              }}
              className="inline-flex items-center gap-1 rounded-lg bg-[#E6F2FF] px-2.5 py-1 text-[11.5px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF]"
            >
              <PackageCheck className="h-3.5 w-3.5" />
              {tr("commerce.returnsReceiveBtn")}
            </button>
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                setClosing(r);
              }}
              className="inline-flex items-center gap-1 rounded-lg border border-[#E2E8F0] px-2.5 py-1 text-[11.5px] font-semibold text-[#475569] hover:bg-[#F8FAFC]"
            >
              <PackageX className="h-3.5 w-3.5" />
              {tr("commerce.returnsCloseBtn")}
            </button>
          </div>
        ) : (
          <span className="text-[11.5px] text-[#94A3B8]">{formatDate(r.handled_at)}</span>
        ),
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={tr("commerce.returnsCategory")}
        title={tr("commerce.returnsTitle")}
        description={tr("commerce.returnsDesc")}
        actions={
          <button
            type="button"
            onClick={() => void returnsQuery.refetch()}
            title={tr("commerce.returnsReload")}
            aria-label={tr("commerce.returnsReload")}
            className="inline-flex h-9 w-9 items-center justify-center rounded-xl border border-[#E2E8F0] bg-white text-[#475569] hover:bg-[#F8FAFC]"
          >
            <RefreshCw className={cn("h-4 w-4", returnsQuery.isFetching && "animate-spin")} />
          </button>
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
            {tr("commerce.returnsCloseBtn")}
          </button>
        </div>
      )}

      <div className="flex flex-wrap items-center gap-2.5 rounded-2xl border border-[#E6ECF5] bg-white px-3.5 py-2.5">
        <span className="inline-flex items-center gap-1.5 text-[12px] font-semibold text-[#64748B]">
          <Calendar className="h-3.5 w-3.5 text-[#007AFF]" />
          {tr("commerce.returnsDateLabel")}
        </span>
        <select
          value={dateField}
          onChange={(e) => setDateField(e.target.value as "created_at" | "order_date")}
          className="h-8 rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] px-2 text-[12px] font-medium text-[#334155]"
        >
          <option value="created_at">{tr("commerce.returnsDateCreated")}</option>
          <option value="order_date">{tr("commerce.returnsDateOrder")}</option>
        </select>
        <input
          type="date"
          value={dateFrom}
          max={dateTo || undefined}
          onChange={(e) => setDateFrom(e.target.value)}
          className="h-8 rounded-lg border border-[#E2E8F0] bg-white px-2 text-[12px] text-[#0F172A]"
        />
        <span className="text-[12px] text-[#94A3B8]">—</span>
        <input
          type="date"
          value={dateTo}
          min={dateFrom || undefined}
          onChange={(e) => setDateTo(e.target.value)}
          className="h-8 rounded-lg border border-[#E2E8F0] bg-white px-2 text-[12px] text-[#0F172A]"
        />
        <div className="flex flex-wrap items-center gap-1.5">
          {[
            { label: tr("commerce.returnsPresetAll"), from: "", to: "" },
            { label: tr("commerce.returnsPresetToday"), from: wibDaysAgoKey(0), to: wibDaysAgoKey(0) },
            { label: tr("commerce.returnsPreset7d"), from: wibDaysAgoKey(6), to: wibDaysAgoKey(0) },
            { label: tr("commerce.returnsPreset30d"), from: wibDaysAgoKey(29), to: wibDaysAgoKey(0) },
            {
              label: tr("commerce.returnsPresetMonth"),
              from: `${wibDaysAgoKey(0).slice(0, 7)}-01`,
              to: wibDaysAgoKey(0),
            },
          ].map((preset) => {
            const active = dateFrom === preset.from && dateTo === preset.to;
            return (
              <button
                key={preset.label}
                type="button"
                onClick={() => {
                  setDateFrom(preset.from);
                  setDateTo(preset.to);
                }}
                className={cn(
                  "rounded-lg border px-2.5 py-1 text-[11.5px] font-semibold transition",
                  active
                    ? "border-[#007AFF] bg-[#007AFF] text-white"
                    : "border-[#E2E8F0] bg-[#F8FAFC] text-[#475569] hover:bg-[#EFF6FF]",
                )}
              >
                {preset.label}
              </button>
            );
          })}
        </div>
      </div>

      {storeGroups.length > 0 && (
        <div className="flex flex-wrap items-center gap-2 rounded-2xl border border-[#E6ECF5] bg-white px-3.5 py-2.5">
          <span className="inline-flex items-center gap-1.5 text-[12px] font-semibold text-[#64748B]">
            <Store className="h-3.5 w-3.5 text-[#007AFF]" />
            {tr("commerce.returnsFilterStore")}
          </span>
          <button
            type="button"
            onClick={() => setSelectedStore("ALL")}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-xl border px-3 py-1 text-[12px] font-semibold transition",
              selectedStore === "ALL"
                ? "border-[#007AFF] bg-[#007AFF] text-white"
                : "border-[#E2E8F0] bg-[#F8FAFC] text-[#334155] hover:bg-[#EFF6FF]",
            )}
          >
            <span>{tr("commerce.returnsAllStores")}</span>
            <span className={cn("rounded-full px-1.5 py-0.2 text-[10.5px]", selectedStore === "ALL" ? "bg-white/20 text-white" : "bg-[#FFF7ED] text-[#B45309]")}>
              {tr("commerce.returnsWaitingCount", { count: formatNumber(dateFilteredRows.filter((r) => r.status === "AWAITING").length) })}
            </span>
          </button>
          {storeGroups.map((sg) => {
            const active = selectedStore === sg.key;
            return (
              <button
                key={sg.key}
                type="button"
                onClick={() => setSelectedStore(sg.key)}
                className={cn(
                  "inline-flex items-center gap-1.5 rounded-xl border px-3 py-1 text-[12px] font-semibold transition",
                  active
                    ? "border-[#007AFF] bg-[#007AFF] text-white"
                    : "border-[#E2E8F0] bg-[#F8FAFC] text-[#334155] hover:bg-[#EFF6FF]",
                )}
              >
                <span>{sg.label}</span>
                <span className={cn("rounded-full px-1.5 py-0.2 text-[10.5px]", active ? "bg-white/20 text-white" : "bg-[#FFF7ED] text-[#B45309]")}>
                  {formatNumber(sg.awaiting)} ({formatNumber(sg.awaitingUnits)} unit)
                </span>
              </button>
            );
          })}
        </div>
      )}

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={tr("commerce.returnsKpiAwaiting")}
          value={formatNumber(awaiting.length)}
          subtext={`${formatNumber(awaiting.reduce((s, r) => s + r.qty_expected, 0))} unit`}
          tone="amber"
          icon={<Undo2 className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={tr("commerce.returnsKpiBackToStock")}
          value={formatNumber(received.reduce((s, r) => s + (r.adds_stock ? r.qty_sellable : 0), 0))}
          subtext={tr("commerce.returnsKpiSellableSub")}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label={tr("commerce.returnsKpiDamaged")}
          value={formatNumber(received.reduce((s, r) => s + r.qty_damaged, 0))}
          subtext={tr("commerce.returnsKpiDamagedSub")}
          tone="red"
        />
        <EnterpriseKpiCard
          label={tr("commerce.returnsKpiClosed")}
          value={formatNumber(activeRows.filter((r) => r.status === "CLOSED").length)}
          subtext={tr("commerce.returnsKpiClosedSub")}
        />
      </div>

      {returnsQuery.isError ? (
        <p className="rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[13px] text-[#991B1B]">
          {tr("commerce.returnsLoadErr")} {errorMessage(returnsQuery.error)}
        </p>
      ) : (
        <EnterpriseDataTable
          data={storeRows}
          columns={columns}
          getRowId={(r) => r.id}
          onFilteredChange={handleFilteredChange}
          searchMatcher={(r, q) =>
            r.order_sn.toLowerCase().includes(q) ||
            r.sku.toLowerCase().includes(q) ||
            r.product_name.toLowerCase().includes(q) ||
            (r.store_name ?? "").toLowerCase().includes(q) ||
            (r.store_code ?? "").toLowerCase().includes(q)
          }
          filters={[
            {
              key: "status",
              label: "Status",
              options: [
                { value: "AWAITING", label: tr("commerce.returnsStatusAwaiting") },
                { value: "RECEIVED", label: tr("commerce.returnsStatusReceived") },
                { value: "CLOSED", label: tr("commerce.returnsStatusClosed") },
              ],
            },
          ]}
          filterMatcher={(r, f) => !f.status || f.status === "ALL" || r.status === f.status}
          exportFilename="sentrix-retur-pesanan.csv"
        />
      )}

      <DetailDrawer
        open={!!receiving}
        onClose={() => {
          if (!busy) setReceiving(null);
        }}
        title={receiving ? `Terima retur · ${receiving.order_sn}` : ""}
        subtitle={receiving ? `${receiving.sku} · ${receiving.product_name}` : ""}
        footer={
          <div className="flex justify-end gap-2">
            <button
              type="button"
              onClick={() => setReceiving(null)}
              disabled={busy}
              className="h-9 rounded-xl border border-[#E2E8F0] px-4 text-[12.5px] font-semibold text-[#475569] hover:bg-[#F8FAFC]"
            >
              Batal
            </button>
            <button
              type="button"
              onClick={() => void submitReceive()}
              disabled={!formValid || busy}
              className="h-9 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
            >
              {busy ? "Menyimpan…" : receiving?.adds_stock === false ? "Terima & koreksi HPP" : "Terima & posting stok"}
            </button>
          </div>
        }
      >
        {receiving && (
          <div className="space-y-4 text-[13px]">
            <p className="rounded-xl bg-[#F8FAFC] p-3 text-[#475569]">
              Diharapkan kembali <strong>{receiving.qty_expected}</strong> unit. Periksa kondisi barang, lalu isi jumlah
              yang layak jual dan yang rusak. Unit yang tidak kembali cukup tidak dihitung.
            </p>
            <div className="grid grid-cols-2 gap-3">
              <label className="space-y-1">
                <span className="text-[12px] font-semibold text-[#334155]">Layak jual</span>
                <input
                  type="number"
                  min={0}
                  max={receiving.qty_expected}
                  value={form.sellable}
                  onChange={(e) => setForm({ ...form, sellable: Math.max(0, Number(e.target.value) || 0) })}
                  className="h-9 w-full rounded-lg border border-[#E2E8F0] px-3"
                />
              </label>
              <label className="space-y-1">
                <span className="text-[12px] font-semibold text-[#334155]">Rusak</span>
                <input
                  type="number"
                  min={0}
                  max={receiving.qty_expected}
                  value={form.damaged}
                  onChange={(e) => setForm({ ...form, damaged: Math.max(0, Number(e.target.value) || 0) })}
                  className="h-9 w-full rounded-lg border border-[#E2E8F0] px-3"
                />
              </label>
            </div>
            {total > receiving.qty_expected && (
              <p className="text-[12px] text-[#DC2626]">Jumlah melebihi {receiving.qty_expected} unit yang diretur.</p>
            )}
            {!receiving.adds_stock && (
              <p className="rounded-xl border border-[#FDE68A] bg-[#FFFBEB] p-3 text-[#92400E]">
                Pesanan ini selesai sebelum stok awal dicatat di PROViO, jadi barangnya dianggap sudah ada di stok. Menerimanya hanya mengurangi HPP,
                stok tidak bertambah.
              </p>
            )}
            <label className={cn("block space-y-1", !receiving.adds_stock && "hidden")}>
              <span className="text-[12px] font-semibold text-[#334155]">Gudang penerima</span>
              <select
                value={form.warehouseId}
                onChange={(e) => setForm({ ...form, warehouseId: e.target.value })}
                className="h-9 w-full rounded-lg border border-[#E2E8F0] bg-white px-3"
              >
                <option value="">Pilih gudang</option>
                {warehouses.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.code} · {w.name}
                  </option>
                ))}
              </select>
            </label>
            <label className="block space-y-1">
              <span className="text-[12px] font-semibold text-[#334155]">Catatan inspeksi</span>
              <textarea
                value={form.note}
                onChange={(e) => setForm({ ...form, note: e.target.value })}
                rows={3}
                maxLength={500}
                placeholder="Contoh: kemasan sobek, produk utuh"
                className="w-full rounded-lg border border-[#E2E8F0] px-3 py-2"
              />
            </label>
            <p className={cn("text-[11.5px] text-[#64748B]", !receiving.adds_stock && "hidden")}>
              Ledger mencatat <code>CUSTOMER_RETURN</code> {total} unit
              {form.damaged > 0 ? (
                <>
                  {" "}
                  dan <code>STOCK_DAMAGE</code> {form.damaged} unit
                </>
              ) : null}
              . Stok layak jual langsung di-push ke channel.
            </p>
          </div>
        )}
      </DetailDrawer>

      <ConfirmDialog
        open={!!closing}
        onClose={() => {
          if (!busy) setClosing(null);
        }}
        title={`Tutup retur · ${closing?.order_sn ?? ""}`}
        description="Tutup retur bila barang tidak kembali ke gudang (misalnya refund tanpa pengembalian barang). Stok tidak berubah."
        confirmLabel={busy ? "Menyimpan…" : "Tutup retur"}
        requireNote
        notePlaceholder="Alasan: refund tanpa barang kembali, barang hilang di ekspedisi, ..."
        onConfirm={(note) => void submitClose(note)}
      />
    </div>
  );
}
