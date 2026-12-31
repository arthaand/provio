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
import { dateRangeBounds } from "@/components/enterprise/date-range-filter";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { useDashboardDate } from "@/features/dashboard/dashboard-date-context";
import { useIsPhone } from "@/features/dashboard/use-responsive-date-range";
import { api, errorMessage } from "@/lib/api/client";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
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

const STATUS_LABEL_KEY: Record<OrderReturn["status"], string> = {
  AWAITING: "commerce.returnsStatusAwaiting",
  RECEIVED: "commerce.returnsStatusReceived",
  CLOSED: "commerce.returnsStatusClosed",
};

function StatusPill({ status }: { status: OrderReturn["status"] }) {
  const { tr } = useLocale();
  return (
    <span
      className={cn(
        "inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-semibold",
        status === "AWAITING" && "bg-[#FFF7ED] text-[#B45309]",
        status === "RECEIVED" && "bg-[#ECFDF5] text-[#047857]",
        status === "CLOSED" && "bg-[#F1F5F9] text-[#475569]",
      )}
    >
      {tr(STATUS_LABEL_KEY[status])}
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
  const { tr, t } = useLocale();
  const queryClient = useQueryClient();
  const returnsQuery = useQuery({
    queryKey: ["returns"],
    queryFn: () => api<{ items: OrderReturn[] }>("/returns?limit=1000"),
  });
  const warehousesQuery = useQuery({
    queryKey: ["warehouses"],
    queryFn: () => api<{ items: Warehouse[] }>("/warehouses"),
  });
  // Global store (header switcher / bottom dock "Store"): the API returns every store, so scope here.
  const { selectedStoreScope, activeStore, visibleStores, canViewAllStores } = useSellerStores();
  const rows = useMemo(() => {
    const all = returnsQuery.data?.items ?? [];
    if (selectedStoreScope === "NONE") return [];
    const matches = (r: OrderReturn, st: { id: string; storeCode: string }) =>
      r.store_id === st.id || (!!r.store_code && r.store_code.toUpperCase() === st.storeCode.toUpperCase());
    if (activeStore) return all.filter((r) => matches(r, activeStore));
    if (!canViewAllStores) return all.filter((r) => visibleStores.some((st) => matches(r, st)));
    return all;
  }, [returnsQuery.data, selectedStoreScope, activeStore, visibleStores, canViewAllStores]);
  const globalStorePicked = !!activeStore;
  const warehouses = (warehousesQuery.data?.items ?? []).filter((w) => w.status === "ACTIVE");

  const [selectedStore, setSelectedStore] = useState<string>("ALL");
  // A new global store selection starts from "all" in the page's own store chips.
  const [storeScopeSeen, setStoreScopeSeen] = useState(selectedStoreScope);
  if (storeScopeSeen !== selectedStoreScope) {
    setStoreScopeSeen(selectedStoreScope);
    setSelectedStore("ALL");
  }
  const [dateField, setDateField] = useState<"created_at" | "order_date">("created_at");
  const [dateFrom, setDateFrom] = useState<string>("");
  const [dateTo, setDateTo] = useState<string>("");
  const [filteredRows, setFilteredRows] = useState<OrderReturn[] | null>(null);
  const [receiving, setReceiving] = useState<OrderReturn | null>(null);
  const [closing, setClosing] = useState<OrderReturn | null>(null);
  const [form, setForm] = useState({ sellable: 0, damaged: 0, warehouseId: "", note: "" });
  const [busy, setBusy] = useState(false);
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  // Phones: the period comes from the bottom dock (Hari Ini / 7H / 30H / Bulan / Tanggal), by return date.
  const isPhone = useIsPhone();
  const { dateRange: dockRange } = useDashboardDate();
  const dockBounds = useMemo(() => dateRangeBounds(dockRange), [dockRange]);
  const effFrom = isPhone ? dockBounds.from : dateFrom;
  const effTo = isPhone ? dockBounds.to : dateTo;
  const effField = isPhone ? "created_at" : dateField;

  const dateFilteredRows = useMemo(() => {
    if (!effFrom && !effTo) return rows;
    return rows.filter((r) => {
      const key = toWibDateKey(effField === "order_date" ? r.order_date : r.created_at);
      if (!key) return false;
      if (effFrom && key < effFrom) return false;
      if (effTo && key > effTo) return false;
      return true;
    });
  }, [rows, effField, effFrom, effTo]);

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
    <div className="space-y-5 max-sm:space-y-3">
      <EnterprisePageHeader
        category={tr("commerce.returnsCategory")}
        title={tr("commerce.returnsTitle")}
        description={tr("commerce.returnsDesc")}
        phonePeriod
        hideActionsOnPhone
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

      {/* Date filter: wider screens only; phones use the bottom dock period. */}
      <div className="flex flex-wrap items-center gap-2.5 rounded-2xl border border-[#E6ECF5] bg-white px-3.5 py-2.5 max-sm:hidden">
        <span className="inline-flex items-center gap-1.5 text-[12px] font-semibold text-[#64748B] max-sm:col-span-1">
          <Calendar className="h-3.5 w-3.5 text-[#007AFF]" />
          {tr("commerce.returnsDateLabel")}
        </span>
        <select
          value={dateField}
          onChange={(e) => setDateField(e.target.value as "created_at" | "order_date")}
          className="h-8 rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] px-2 text-[12px] font-medium text-[#334155] max-sm:h-9 max-sm:w-full"
        >
          <option value="created_at">{tr("commerce.returnsDateCreated")}</option>
          <option value="order_date">{tr("commerce.returnsDateOrder")}</option>
        </select>
        <input
          type="date"
          value={dateFrom}
          max={dateTo || undefined}
          onChange={(e) => setDateFrom(e.target.value)}
          className="h-8 rounded-lg border border-[#E2E8F0] bg-white px-2 text-[12px] text-[#0F172A] max-sm:h-9 max-sm:w-full max-sm:min-w-0"
        />
        <span className="text-[12px] text-[#94A3B8] max-sm:hidden">—</span>
        <input
          type="date"
          value={dateTo}
          min={dateFrom || undefined}
          onChange={(e) => setDateTo(e.target.value)}
          className="h-8 rounded-lg border border-[#E2E8F0] bg-white px-2 text-[12px] text-[#0F172A] max-sm:h-9 max-sm:w-full max-sm:min-w-0"
        />
        <div className="flex flex-wrap items-center gap-1.5 max-sm:col-span-2 max-sm:-mx-3 max-sm:flex-nowrap max-sm:overflow-x-auto max-sm:px-3 max-sm:pb-0.5 max-sm:[scrollbar-width:none] max-sm:[&::-webkit-scrollbar]:hidden">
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
                  "rounded-lg border px-2.5 py-1 text-[11.5px] font-semibold transition max-sm:shrink-0 max-sm:rounded-full max-sm:px-3 max-sm:py-1.5 max-sm:whitespace-nowrap",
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

      {/* Per-store chips: only when the global selection covers several stores (phones use the dock Store picker). */}
      {storeGroups.length > 1 && !globalStorePicked && (
        <div className="flex flex-wrap items-center gap-2 rounded-2xl border border-[#E6ECF5] bg-white px-3.5 py-2.5 max-sm:hidden">
          <span className="inline-flex shrink-0 items-center gap-1.5 text-[12px] font-semibold text-[#64748B]">
            <Store className="h-3.5 w-3.5 text-[#007AFF]" />
            {tr("commerce.returnsFilterStore")}
          </span>
          <button
            type="button"
            onClick={() => setSelectedStore("ALL")}
            className={cn(
              "inline-flex shrink-0 items-center gap-1.5 rounded-xl border px-3 py-1 text-[12px] font-semibold whitespace-nowrap transition max-sm:rounded-full max-sm:py-1.5",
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
                  "inline-flex shrink-0 items-center gap-1.5 rounded-xl border px-3 py-1 text-[12px] font-semibold whitespace-nowrap transition max-sm:rounded-full max-sm:py-1.5",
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

      {/* Phones: featured "awaiting" card + mini stats + quick status chips */}
      {(() => {
        const aw = storeRows.filter((r) => r.status === "AWAITING");
        const rc = storeRows.filter((r) => r.status === "RECEIVED");
        const cl = storeRows.filter((r) => r.status === "CLOSED");
        const backToStock = rc.reduce((s, r) => s + (r.adds_stock ? r.qty_sellable : 0), 0);
        const damaged = rc.reduce((s, r) => s + r.qty_damaged, 0);
        return (
          <div className="space-y-2.5 sm:hidden">
            {/* One row: awaiting (highlighted) + back to stock + damaged + closed */}
            <div className="grid grid-cols-4 gap-1.5">
              <div className="relative overflow-hidden rounded-2xl bg-gradient-to-br from-[#F59E0B] to-[#EA580C] p-2.5 text-white shadow-md shadow-orange-500/20">
                <span aria-hidden className="absolute -top-5 -right-5 h-14 w-14 rounded-full bg-white/15" />
                <div className="relative flex items-start justify-between">
                  <span className="flex h-7 w-7 items-center justify-center rounded-lg bg-white/20 ring-1 ring-white/30">
                    <Undo2 className="h-3.5 w-3.5" />
                  </span>
                  <button
                    type="button"
                    onClick={() => void returnsQuery.refetch()}
                    aria-label={tr("commerce.returnsReload")}
                    title={tr("commerce.returnsReload")}
                    className="-mt-0.5 -mr-0.5 flex h-6 w-6 items-center justify-center rounded-md text-white/90 active:scale-95"
                  >
                    <RefreshCw className={cn("h-3.5 w-3.5", returnsQuery.isFetching && "animate-spin")} />
                  </button>
                </div>
                <p className="relative mt-1.5 text-[17px] leading-none font-extrabold tabular-nums">{formatNumber(aw.length)}</p>
                <p className="relative mt-1 truncate text-[10.5px] font-semibold text-white/90">{t("Menunggu", "Awaiting")}</p>
                <p className="relative truncate text-[9.5px] font-medium text-white/80 tabular-nums">
                  {t("{n} unit", "{n} units", { n: formatNumber(aw.reduce((s, r) => s + r.qty_expected, 0)) })}
                </p>
              </div>
              {[
                { label: tr("commerce.returnsKpiBackToStock"), value: backToStock, cls: "text-[#047857]", icon: PackageCheck, bg: "bg-[#ECFDF5]" },
                { label: tr("commerce.returnsKpiDamaged"), value: damaged, cls: "text-[#DC2626]", icon: PackageX, bg: "bg-[#FEF2F2]" },
                { label: tr("commerce.returnsKpiClosed"), value: cl.length, cls: "text-[#475569]", icon: Undo2, bg: "bg-[#F1F5F9]" },
              ].map((k) => (
                <div key={k.label} className="rounded-2xl border border-[#E6ECF5] bg-white p-2.5">
                  <span className={cn("flex h-7 w-7 items-center justify-center rounded-lg", k.bg, k.cls)}>
                    <k.icon className="h-3.5 w-3.5" />
                  </span>
                  <p className={cn("mt-1.5 text-[17px] leading-none font-extrabold tabular-nums", k.cls)}>{formatNumber(k.value)}</p>
                  <p className="mt-1 line-clamp-2 text-[10.5px] leading-tight font-medium text-[#64748B]">{k.label}</p>
                </div>
              ))}
            </div>

          </div>
        );
      })()}

      <div className="grid grid-cols-2 gap-3.5 max-sm:hidden lg:grid-cols-4">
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
          exportFilename="PROVIO-retur-pesanan.csv"
          mobileCard={(r) => (
            <ReturnMobileCard
              r={r}
              t={t}
              tr={tr}
              onReceive={() => openReceive(r)}
              onClose={() => setClosing(r)}
            />
          )}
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

function ReturnMobileCard({
  r,
  t,
  tr,
  onReceive,
  onClose,
}: {
  r: OrderReturn;
  t: (id: string, en: string, params?: Record<string, string | number>) => string;
  tr: (key: string, params?: Record<string, string | number>) => string;
  onReceive: () => void;
  onClose: () => void;
}) {
  const shortDate = (iso: string | null) =>
    iso ? new Date(iso).toLocaleDateString("id-ID", { day: "numeric", month: "short", timeZone: "Asia/Jakarta" }) : "—";
  return (
    <div className="relative space-y-2 pl-2.5">
      <span
        aria-hidden
        className={cn(
          "absolute inset-y-0.5 left-0 w-1 rounded-full",
          r.status === "AWAITING" ? "bg-[#F59E0B]" : r.status === "RECEIVED" ? "bg-[#10B981]" : "bg-[#CBD5E1]",
        )}
      />
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 items-start gap-2">
          <ChannelBadge channel={r.channel_code} className="mt-0.5 h-6 w-6 shrink-0 rounded-[6px]" />
          <div className="min-w-0">
            <p className="truncate font-mono text-[12.5px] font-bold text-[#0F172A]">{r.order_sn}</p>
            <p className="text-[11px] text-[#64748B]">
              {r.source === "RETURN" ? tr("commerce.returnsSourceBuyer") : tr("commerce.returnsSourceFailed")} ·{" "}
              {shortDate(r.created_at)}
            </p>
          </div>
        </div>
        <StatusPill status={r.status} />
      </div>

      <div className="rounded-xl bg-[#F8FAFC] px-2.5 py-2">
        <p className="line-clamp-2 text-[12px] leading-snug font-semibold text-[#0F172A]">{r.product_name}</p>
        <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[10.5px]">
          <span className="rounded bg-white px-1.5 py-0.5 font-mono font-semibold text-[#475569] ring-1 ring-[#E2E8F0]">{r.sku}</span>
          {r.variant_name && <span className="truncate text-[#64748B]">{r.variant_name}</span>}
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
        {r.status === "RECEIVED" ? (
          <>
            <span className="rounded-full bg-[#ECFDF5] px-2 py-0.5 font-semibold text-[#047857]">
              {t("{n} layak", "{n} sellable", { n: r.qty_sellable })}
            </span>
            <span
              className={cn(
                "rounded-full px-2 py-0.5 font-semibold",
                r.qty_damaged > 0 ? "bg-[#FEF2F2] text-[#DC2626]" : "bg-[#F1F5F9] text-[#94A3B8]",
              )}
            >
              {t("{n} rusak", "{n} damaged", { n: r.qty_damaged })}
            </span>
          </>
        ) : (
          <span className="rounded-full bg-[#FFF7ED] px-2 py-0.5 font-semibold text-[#B45309]">
            {t("{n} unit diretur", "{n} units returned", { n: formatNumber(r.qty_expected) })}
          </span>
        )}
        <span className="inline-flex items-center gap-1 rounded-full bg-[#F1F5F9] px-2 py-0.5 font-semibold text-[#334155]">
          <Store className="h-3 w-3 text-[#007AFF]" />
          {r.store_name || r.store_code || t("Tanpa toko", "No store")}
        </span>
        {r.warehouse_code && (
          <span className="rounded-full bg-[#F1F5F9] px-2 py-0.5 font-semibold text-[#475569]">{r.warehouse_code}</span>
        )}
        {!r.adds_stock && (
          <span className="rounded-full bg-[#FFFBEB] px-2 py-0.5 font-semibold text-[#B45309]">{tr("commerce.returnsCogsOnly")}</span>
        )}
      </div>

      {r.status === "AWAITING" ? (
        <div className="grid grid-cols-2 gap-2 pt-0.5">
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              onReceive();
            }}
            className="inline-flex h-9 items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] text-[12px] font-semibold text-white hover:bg-[#0062CC]"
          >
            <PackageCheck className="h-4 w-4" />
            {tr("commerce.returnsReceiveBtn")}
          </button>
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              onClose();
            }}
            className="inline-flex h-9 items-center justify-center gap-1.5 rounded-xl border border-[#E2E8F0] bg-white text-[12px] font-semibold text-[#475569] hover:bg-[#F8FAFC]"
          >
            <PackageX className="h-4 w-4" />
            {tr("commerce.returnsCloseBtn")}
          </button>
        </div>
      ) : (
        <p className="text-[10.5px] text-[#94A3B8]">
          {t("Diproses {date}", "Handled {date}", { date: formatDate(r.handled_at) })}
        </p>
      )}
    </div>
  );
}
