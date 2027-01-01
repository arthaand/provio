"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, Calculator, CheckSquare, CopyCheck, History, Loader2, RefreshCw, Search, Square, Store, Wand2 } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { ConfirmDialog, DetailDrawer, EnterpriseKpiCard, EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { api, errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";
import { HppHistory } from "./hpp-history";
import { HppImport } from "./hpp-import";
import { HppSettings } from "./hpp-settings";
import { ProductThumb } from "../ui";
import {
  dateTime,
  METHOD_LABEL,
  parseAmount,
  rupiah,
  SOURCE_LABEL,
  type ApplyAllResult,
  type CostPage,
  type CostRow,
  type CostSettings,
  type CostUpdateResult,
} from "./types";
import { StackTableWrap } from "@/components/ui/stack-table-wrap";

type Tab = "LIST" | "IMPORT" | "HISTORY" | "METHOD";
type Status = "ALL" | "MISSING" | "SET" | "DEVIATION" | "NEGATIVE_MARGIN";

// Rows per page the user can choose: 10, 20, … 100.
const PAGE_SIZES = Array.from({ length: 10 }, (_, i) => (i + 1) * 10);
const DEFAULT_PAGE_SIZE = 50;

const STATUSES: { value: Status; label: string }[] = [
  { value: "ALL", label: "Semua" },
  { value: "MISSING", label: "Tanpa HPP" },
  { value: "SET", label: "Sudah ada HPP" },
  { value: "DEVIATION", label: "Beda >10% dari beli terakhir" },
  { value: "NEGATIVE_MARGIN", label: "HPP di atas harga jual" },
];

/** Product names are compared ignoring case and repeated spaces, like the server. */
function sameName(name: string): string {
  return name.trim().replace(/\s+/g, " ").toLowerCase();
}

/** The API prefixes precondition messages; users only need the reason. */
function reason(err: unknown): string {
  return errorMessage(err).replace(/^precondition failed:\s*/i, "");
}

function useDebounced<T>(value: T, ms: number): T {
  const [v, setV] = useState(value);
  useEffect(() => {
    const t = setTimeout(() => setV(value), ms);
    return () => clearTimeout(t);
  }, [value, ms]);
  return v;
}

export function HppView() {
  const { tr, t } = useLocale();
  const queryClient = useQueryClient();
  const canWrite = useCan("catalog:write");
  const { activeStore, selectedStoreScope, visibleStores, canViewAllStores } = useSellerStores();
  const storeParam =
    selectedStoreScope === "NONE"
      ? "00000000-0000-0000-0000-000000000000"
      : activeStore
        ? activeStore.id || activeStore.storeCode
        : selectedStoreScope && selectedStoreScope !== "ALL"
          ? selectedStoreScope
          : "";
  const storeLabel =
    selectedStoreScope === "NONE"
      ? "Belum Ada Akses Store"
      : activeStore
        ? `${activeStore.storeCode} · ${activeStore.storeName}`
        : !canViewAllStores
          ? `Semua Store Diizinkan (${visibleStores.length} Store)`
          : "Semua Store Seller";
  const storeHeaders = useMemo(
    () => (storeParam ? { "X-Store-ID": storeParam } : undefined),
    [storeParam],
  );

  const [tab, setTab] = useState<Tab>("LIST");
  const [search, setSearch] = useState("");
  const [category, setCategory] = useState("");
  const [status, setStatus] = useState<Status>("ALL");
  const [sort, setSort] = useState("STOCK_VALUE");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE);
  const q = useDebounced(search.trim(), 300);

  const listKey = ["hpp", "list", storeParam, q, category, status, sort, page, pageSize];
  const query = useQuery({
    queryKey: listKey,
    queryFn: () => {
      const sp = new URLSearchParams({
        q,
        category,
        status,
        sort,
        limit: String(pageSize),
        offset: String((page - 1) * pageSize),
      });
      if (storeParam) sp.set("store_id", storeParam);
      return api<CostPage>(`/purchase/costs?${sp.toString()}`, { headers: storeHeaders });
    },
    placeholderData: (prev) => prev,
  });
  const settingsQuery = useQuery({ queryKey: ["hpp", "settings"], queryFn: () => api<CostSettings>("/purchase/costs/settings") });
  const data = query.data;
  const rows = useMemo(() => data?.items ?? [], [data]);
  const summary = data?.summary;
  const pages = Math.max(1, Math.ceil((data?.total ?? 0) / pageSize));

  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const [rowError, setRowError] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState<Record<string, boolean>>({});
  const inflight = useRef(new Set<string>());
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [bulkCost, setBulkCost] = useState("");
  const [busy, setBusy] = useState(false);
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);
  const [historyOf, setHistoryOf] = useState<CostRow | null>(null);
  const [applyRow, setApplyRow] = useState<{ row: CostRow; cost: number } | null>(null);

  useEffect(() => {
    setPage(1);
    setSelected(new Set());
    setDrafts({});
    setRowError({});
  }, [storeParam]);

  useEffect(() => {
    if (category && data?.categories && !data.categories.includes(category)) {
      setCategory("");
      setPage(1);
    }
  }, [category, data?.categories]);

  useEffect(() => setSelected(new Set()), [q, category, status, sort, page, pageSize]);

  const allOnPage = rows.length > 0 && rows.every((r) => selected.has(r.variant_id));
  // "Apply to all" needs every selected SKU to carry the same product name.
  const selectedProducts = useMemo(() => {
    const names = new Map<string, string>();
    for (const r of rows) if (selected.has(r.variant_id)) names.set(sameName(r.product_name), r.product_name);
    return Array.from(names.values());
  }, [rows, selected]);
  const mixedProducts = selectedProducts.length > 1;

  async function refresh() {
    await queryClient.invalidateQueries({ queryKey: ["hpp"] });
  }

  async function saveRow(r: CostRow) {
    const raw = drafts[r.variant_id];
    if (raw === undefined) return;
    const cost = parseAmount(raw);
    if (cost === null) {
      setRowError((e) => ({ ...e, [r.variant_id]: "Bukan angka" }));
      return;
    }
    const clear = () =>
      setDrafts((d) => {
        const n = { ...d };
        delete n[r.variant_id];
        return n;
      });
    if (cost === r.cost) {
      clear();
      return;
    }
    if (inflight.current.has(r.variant_id)) return;
    inflight.current.add(r.variant_id);
    setSaving((s) => ({ ...s, [r.variant_id]: true }));
    try {
      await api<CostUpdateResult>("/purchase/costs", {
        method: "PUT",
        headers: storeHeaders,
        body: { items: [{ variant_id: r.variant_id, cost }] },
      });
      queryClient.setQueryData<CostPage>(listKey, (prev) =>
        prev
          ? {
              ...prev,
              items: prev.items.map((x) =>
                x.variant_id === r.variant_id
                  ? {
                      ...x,
                      cost,
                      cost_source: "MANUAL",
                      cost_updated_at: new Date().toISOString(),
                      stock_value: Math.max(0, x.on_hand) * cost,
                      margin_pct: x.selling_price > 0 && cost > 0 ? ((x.selling_price - cost) / x.selling_price) * 100 : null,
                    }
                  : x,
              ),
            }
          : prev,
      );
      clear();
      setRowError((e) => {
        const n = { ...e };
        delete n[r.variant_id];
        return n;
      });
      void queryClient.invalidateQueries({ queryKey: ["hpp", "history"] });
    } catch (err) {
      setRowError((e) => ({ ...e, [r.variant_id]: errorMessage(err) }));
    } finally {
      inflight.current.delete(r.variant_id);
      setSaving((s) => {
        const n = { ...s };
        delete n[r.variant_id];
        return n;
      });
    }
  }

  async function applyAll() {
    const cost = parseAmount(bulkCost);
    if (cost === null || selected.size === 0 || mixedProducts) return;
    setBusy(true);
    try {
      const res = await api<ApplyAllResult>("/purchase/costs/apply-all", {
        method: "POST",
        headers: storeHeaders,
        body: { variant_ids: Array.from(selected), cost, scope: "SELECTED" },
      });
      setToast({
        tone: "ok",
        msg: `HPP ${rupiah(cost)} diterapkan ke ${formatNumber(res.variants)} SKU ${res.product_name} (${formatNumber(res.updated)} berubah).`,
      });
      setSelected(new Set());
      setBulkCost("");
      await refresh();
    } catch (err) {
      setToast({ tone: "err", msg: reason(err) });
    } finally {
      setBusy(false);
    }
  }

  async function applyToProduct() {
    if (!applyRow) return;
    setBusy(true);
    try {
      const res = await api<ApplyAllResult>("/purchase/costs/apply-all", {
        method: "POST",
        headers: storeHeaders,
        body: { variant_ids: [applyRow.row.variant_id], cost: applyRow.cost, scope: "PRODUCT" },
      });
      setToast({
        tone: "ok",
        msg: `HPP ${rupiah(applyRow.cost)} diterapkan ke semua ${formatNumber(res.variants)} variasi ${res.product_name} (${formatNumber(res.updated)} berubah).`,
      });
      setApplyRow(null);
      await refresh();
    } catch (err) {
      setToast({ tone: "err", msg: reason(err) });
      setApplyRow(null);
    } finally {
      setBusy(false);
    }
  }

  async function applyLastPurchase(ids: string[]) {
    setBusy(true);
    try {
      const res = await api<CostUpdateResult>("/purchase/costs/apply-last-purchase", {
        method: "POST",
        headers: storeHeaders,
        body: { variant_ids: ids },
      });
      const none = res.not_found.length;
      setToast({
        tone: res.updated > 0 || none === 0 ? "ok" : "err",
        msg:
          `${formatNumber(res.updated)} SKU memakai harga beli terakhir` +
          (res.unchanged ? ` · ${formatNumber(res.unchanged)} sudah sama` : "") +
          (none ? ` · ${formatNumber(none)} SKU belum pernah dibeli lewat PO` : ""),
      });
      setSelected(new Set());
      await refresh();
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setBusy(false);
    }
  }

  const coverage = summary && summary.total_skus > 0 ? Math.round((summary.with_cost / summary.total_skus) * 100) : 0;
  const method = settingsQuery.data?.method;

  const tabs = useMemo(
    () =>
      [
        { v: "LIST", label: t("Daftar HPP", "Cost List") },
        { v: "IMPORT", label: t("Impor", "Import") },
        { v: "HISTORY", label: t("Riwayat", "History") },
        { v: "METHOD", label: t("Metode HPP", "Costing Method") },
      ] as { v: Tab; label: string }[],
    [t],
  );

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={tr("purchase.hppCategory")}
        title={tr("purchase.hppTitle")}
        description={tr("purchase.hppDesc")}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <span className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#BFDBFE] bg-[#EFF6FF] px-3 text-[12px] font-semibold text-[#1D4ED8]">
              <Store className="h-3.5 w-3.5" />
              <span>{storeLabel}</span>
            </span>
            <button
              type="button"
              onClick={() => void refresh()}
              title={t("Muat ulang", "Refresh")}
              aria-label={t("Muat ulang", "Refresh")}
              className="inline-flex h-9 w-9 items-center justify-center rounded-xl border border-[#E2E8F0] bg-white text-[#475569] hover:bg-[#F8FAFC]"
            >
              <RefreshCw className={cn("h-4 w-4", query.isFetching && "animate-spin")} />
            </button>
          </div>
        }
      />

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={t("SKU tanpa HPP", "SKUs missing COGS")}
          value={summary ? formatNumber(summary.missing_cost) : "—"}
          subtext={
            summary
              ? t(
                  `${formatNumber(summary.missing_with_stock)} di antaranya masih ada stok`,
                  `${formatNumber(summary.missing_with_stock)} still have stock`,
                )
              : ""
          }
          tone={summary && summary.missing_with_stock > 0 ? "red" : "emerald"}
          icon={<AlertTriangle className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={t("Cakupan HPP", "COGS Coverage")}
          value={`${coverage}%`}
          subtext={
            summary
              ? `${formatNumber(summary.with_cost)} ${tr("common.of")} ${formatNumber(summary.total_skus)} SKU`
              : ""
          }
          tone="blue"
        />
        <EnterpriseKpiCard
          label={t("Nilai persediaan", "Inventory Value")}
          value={summary ? rupiah(summary.inventory_value) : "—"}
          subtext={t("Stok × HPP (SKU tanpa HPP bernilai 0)", "Stock × COGS (missing COGS = 0)")}
          icon={<Calculator className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={t("Metode aktif", "Active Method")}
          value={
            method === "AVERAGE"
              ? t("Rata-rata", "Average")
              : method === "LAST_PURCHASE"
                ? t("Beli terakhir", "Last Purchase")
                : method === "MANUAL"
                  ? "Manual"
                  : "—"
          }
          subtext={
            summary
              ? t(
                  `${formatNumber(summary.changed_last_30d)} SKU berubah 30 hari terakhir`,
                  `${formatNumber(summary.changed_last_30d)} SKUs changed in last 30 days`,
                )
              : ""
          }
        />
      </div>

      <div className="inline-flex rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] p-1">
        {tabs.map((t) => (
          <button
            key={t.v}
            type="button"
            onClick={() => setTab(t.v)}
            className={cn(
              "rounded-lg px-3.5 py-1.5 text-[12.5px] font-semibold",
              tab === t.v ? "bg-[#007AFF] text-white" : "text-[#475569] hover:text-[#0F172A]",
            )}
          >
            {t.label}
          </button>
        ))}
      </div>

      {toast && (
        <div
          className={cn(
            "flex items-center justify-between rounded-xl border px-4 py-2.5 text-[13px] font-medium",
            toast.tone === "ok" ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]" : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
          )}
        >
          <span>{toast.msg}</span>
          <button type="button" onClick={() => setToast(null)} className="text-xs underline">
            Tutup
          </button>
        </div>
      )}

      {tab === "IMPORT" && <HppImport canWrite={canWrite} storeId={storeParam} storeLabel={activeStore ? storeLabel : undefined} />}
      {tab === "HISTORY" && <HppHistory storeId={storeParam} />}
      {tab === "METHOD" && <HppSettings canWrite={canWrite} />}

      {tab === "LIST" && (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4">
          {method && (
            <p className="mb-3 text-[12px] text-[#64748B]">
              Penerimaan barang memakai metode <strong>{METHOD_LABEL[method]}</strong>
              {settingsQuery.data && method !== "MANUAL"
                ? ` (PPN ${settingsQuery.data.include_tax ? "masuk" : "tidak masuk"}, ongkir ${settingsQuery.data.include_shipping ? "masuk" : "tidak masuk"} HPP)`
                : ""}
              . Ubah di tab Costing Method.
            </p>
          )}

          <div className="mb-3 flex flex-col gap-2 lg:flex-row lg:items-center">
            <div className="relative flex-1">
              <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#94A3B8]" />
              <input
                value={search}
                onChange={(e) => {
                  setSearch(e.target.value);
                  setPage(1);
                }}
                placeholder={t("Cari SKU, SKU induk, atau nama produk…", "Search SKU, parent SKU, or product name…")}
                className="h-9 w-full rounded-xl border border-[#DCE3EE] pr-3 pl-9 text-[12.5px]"
              />
            </div>
            <select
              value={category}
              onChange={(e) => {
                setCategory(e.target.value);
                setPage(1);
              }}
              className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px]"
            >
              <option value="">Semua kategori</option>
              {(data?.categories ?? []).map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </select>
            <select
              value={sort}
              onChange={(e) => {
                setSort(e.target.value);
                setPage(1);
              }}
              className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px]"
            >
              <option value="STOCK_VALUE">Urut: nilai persediaan</option>
              <option value="ON_HAND">Urut: stok terbanyak</option>
              <option value="COST">Urut: HPP tertinggi</option>
              <option value="UPDATED">Urut: terakhir diubah</option>
              <option value="SKU">Urut: SKU</option>
            </select>
          </div>
          <div className="mb-3 flex flex-wrap gap-1.5">
            {STATUSES.map((s) => (
              <button
                key={s.value}
                type="button"
                onClick={() => {
                  setStatus(s.value);
                  setPage(1);
                }}
                className={cn(
                  "rounded-full border px-3 py-1 text-[12px] font-semibold",
                  status === s.value ? "border-[#007AFF] bg-[#007AFF] text-white" : "border-[#E2E8F0] text-[#475569] hover:bg-[#F8FAFC]",
                )}
              >
                {s.label}
              </button>
            ))}
          </div>

          {canWrite && selected.size > 0 && (
            <div
              className={cn(
                "mb-3 rounded-xl border p-2.5",
                mixedProducts ? "border-[#FECACA] bg-[#FEF2F2]" : "border-[#CCE4FF] bg-[#F5FAFF]",
              )}
            >
              <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
                <span className="text-[12.5px] font-semibold text-[#0F172A]">
                  {formatNumber(selected.size)} SKU dipilih
                  {!mixedProducts && selectedProducts[0] && (
                    <span className="font-normal text-[#475569]"> · {selectedProducts[0]}</span>
                  )}
                </span>
                <div className="flex flex-1 flex-wrap items-center gap-2 sm:justify-end">
                  <input
                    value={bulkCost}
                    onChange={(e) => setBulkCost(e.target.value)}
                    inputMode="decimal"
                    placeholder="HPP, mis. 12.500"
                    disabled={mixedProducts}
                    className="h-8 w-40 rounded-lg border border-[#B3D7FF] bg-white px-2 text-right text-[12.5px] disabled:opacity-50"
                  />
                  <button
                    type="button"
                    disabled={busy || mixedProducts || parseAmount(bulkCost) === null}
                    onClick={() => void applyAll()}
                    className="inline-flex h-8 items-center gap-1 rounded-lg bg-[#007AFF] px-3 text-[12px] font-semibold text-white disabled:opacity-50"
                  >
                    <CopyCheck className="h-3.5 w-3.5" /> Terapkan semua
                  </button>
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => void applyLastPurchase(Array.from(selected))}
                    className="inline-flex h-8 items-center gap-1 rounded-lg border border-[#B3D7FF] bg-white px-3 text-[12px] font-semibold text-[#007AFF] disabled:opacity-50"
                  >
                    <Wand2 className="h-3.5 w-3.5" /> Pakai harga beli terakhir
                  </button>
                  <button type="button" onClick={() => setSelected(new Set())} className="text-[12px] text-[#64748B] underline">
                    Batal
                  </button>
                </div>
              </div>
              {mixedProducts && (
                <p className="mt-1.5 text-[12px] font-medium text-[#B91C1C]">
                  Tidak bisa “Terapkan semua”: SKU terpilih berasal dari {formatNumber(selectedProducts.length)} produk berbeda (
                  {selectedProducts.slice(0, 3).join(", ")}
                  {selectedProducts.length > 3 ? ", …" : ""}). Pilih SKU dengan nama produk yang sama.
                </p>
              )}
            </div>
          )}

          <StackTableWrap className="overflow-x-auto">
            <table className="w-full min-w-[980px] text-[12.5px]">
              <thead>
                <tr className="border-b border-[#E2E8F0] text-left text-[11px] text-[#64748B]">
                  {canWrite && (
                    <th className="w-8 py-2">
                      <button
                        type="button"
                        aria-label="Pilih semua di halaman ini"
                        onClick={() =>
                          setSelected((prev) => {
                            const next = new Set(prev);
                            for (const r of rows) {
                              if (allOnPage) next.delete(r.variant_id);
                              else next.add(r.variant_id);
                            }
                            return next;
                          })
                        }
                      >
                        {allOnPage ? <CheckSquare className="h-4 w-4 text-[#007AFF]" /> : <Square className="h-4 w-4 text-[#94A3B8]" />}
                      </button>
                    </th>
                  )}
                  <th className="py-2 pr-3 font-semibold">SKU & produk</th>
                  <th className="py-2 pr-3 text-right font-semibold">Stok</th>
                  <th className="py-2 pr-3 text-right font-semibold">HPP</th>
                  <th className="py-2 pr-3 font-semibold">Sumber</th>
                  <th className="py-2 pr-3 text-right font-semibold">Beli terakhir</th>
                  <th className="py-2 pr-3 text-right font-semibold">Harga jual · margin</th>
                  <th className="py-2 pr-3 text-right font-semibold">Nilai persediaan</th>
                  <th className="py-2" />
                </tr>
              </thead>
              <tbody>
                {query.isLoading ? (
                  <tr>
                    <td colSpan={9} className="py-10 text-center text-[#94A3B8]">
                      <Loader2 className="mx-auto h-5 w-5 animate-spin" />
                    </td>
                  </tr>
                ) : query.isError ? (
                  <tr>
                    <td colSpan={9} className="py-6 text-center text-[#B91C1C]">
                      {errorMessage(query.error)}
                    </td>
                  </tr>
                ) : rows.length === 0 ? (
                  <tr>
                    <td colSpan={9} className="py-10 text-center text-[#94A3B8]">
                      Tidak ada SKU untuk filter ini.
                    </td>
                  </tr>
                ) : (
                  rows.map((r) => {
                    const deviation =
                      r.last_purchase_cost && r.cost > 0 ? ((r.cost - r.last_purchase_cost) / r.last_purchase_cost) * 100 : null;
                    const draft = drafts[r.variant_id];
                    return (
                      <tr key={r.variant_id} className={cn("border-b border-[#F1F5F9] align-top last:border-0", selected.has(r.variant_id) && "bg-[#F0F7FF]")}>
                        {canWrite && (
                          <td className="py-2">
                            <button
                              type="button"
                              aria-label={`Pilih ${r.sku}`}
                              onClick={() =>
                                setSelected((prev) => {
                                  const next = new Set(prev);
                                  if (next.has(r.variant_id)) next.delete(r.variant_id);
                                  else next.add(r.variant_id);
                                  return next;
                                })
                              }
                            >
                              {selected.has(r.variant_id) ? (
                                <CheckSquare className="h-4 w-4 text-[#007AFF]" />
                              ) : (
                                <Square className="h-4 w-4 text-[#94A3B8]" />
                              )}
                            </button>
                          </td>
                        )}
                        <td className="py-2 pr-3">
                          <div className="flex items-center gap-2.5">
                            <ProductThumb src={r.image_url} alt={r.product_name} size={40} />
                            <div className="min-w-0">
                              <p className="font-mono font-bold text-[#0F172A]">{r.sku}</p>
                              {r.variant_name && r.variant_name !== "Default" && (
                                <p className="mt-0.5">
                                  <span
                                    className="inline-block max-w-[300px] truncate rounded-md bg-[#F1F5F9] px-1.5 py-px align-middle text-[11.5px] font-semibold text-[#475569]"
                                    title={`Variasi: ${r.variant_name}`}
                                  >
                                    {r.variant_name}
                                  </span>
                                </p>
                              )}
                              <p className="max-w-[300px] truncate text-[11.5px] text-[#64748B]" title={r.product_name}>
                                {r.product_name}
                              </p>
                            </div>
                          </div>
                        </td>
                        <td className="py-2 pr-3 text-right font-semibold">{formatNumber(r.on_hand)}</td>
                        <td className="py-2 pr-3 text-right">
                          {canWrite ? (
                            <div className="inline-flex flex-col items-end">
                              <div className="inline-flex items-center gap-1">
                                {saving[r.variant_id] && <Loader2 className="h-3.5 w-3.5 animate-spin text-[#94A3B8]" />}
                                <input
                                  inputMode="decimal"
                                  aria-label={`HPP ${r.sku}`}
                                  value={draft ?? (r.cost > 0 ? formatNumber(r.cost) : "")}
                                  placeholder="Isi HPP"
                                  onChange={(e) => setDrafts((d) => ({ ...d, [r.variant_id]: e.target.value }))}
                                  onBlur={() => void saveRow(r)}
                                  onKeyDown={(e) => {
                                    if (e.key === "Enter") {
                                      e.preventDefault();
                                      (e.target as HTMLInputElement).blur();
                                    }
                                    if (e.key === "Escape") {
                                      setDrafts((d) => {
                                        const n = { ...d };
                                        delete n[r.variant_id];
                                        return n;
                                      });
                                    }
                                  }}
                                  className={cn(
                                    "h-8 w-28 rounded-lg border px-2 text-right font-semibold",
                                    rowError[r.variant_id]
                                      ? "border-[#FCA5A5] bg-[#FEF2F2]"
                                      : r.cost === 0
                                        ? "border-[#FDE68A] bg-[#FFFBEB]"
                                        : "border-[#CBD5E1]",
                                  )}
                                />
                              </div>
                              {rowError[r.variant_id] && <span className="text-[10.5px] text-[#B91C1C]">{rowError[r.variant_id]}</span>}
                            </div>
                          ) : (
                            <span className="font-semibold">{r.cost > 0 ? rupiah(r.cost) : "—"}</span>
                          )}
                        </td>
                        <td className="py-2 pr-3 text-[11.5px] text-[#475569]">
                          {r.cost_source ? SOURCE_LABEL[r.cost_source] ?? r.cost_source : r.cost > 0 ? "Data awal" : "—"}
                          {r.cost_updated_at && <span className="block text-[10.5px] text-[#94A3B8]">{dateTime(r.cost_updated_at)}</span>}
                        </td>
                        <td className="py-2 pr-3 text-right">
                          {r.last_purchase_cost ? (
                            <>
                              <span className="font-semibold">{rupiah(r.last_purchase_cost)}</span>
                              {deviation !== null && Math.abs(deviation) > 10 && (
                                <span className="ml-1 rounded bg-[#FEF3C7] px-1 text-[10.5px] font-bold text-[#B45309]">
                                  {deviation > 0 ? "+" : ""}
                                  {deviation.toFixed(0)}%
                                </span>
                              )}
                              <span className="block text-[10.5px] text-[#94A3B8]">
                                {r.last_grn} · {r.last_supplier}
                              </span>
                            </>
                          ) : (
                            <span className="text-[#94A3B8]">Belum ada PO</span>
                          )}
                        </td>
                        <td className="py-2 pr-3 text-right">
                          {r.selling_price > 0 ? (
                            <>
                              <span>{rupiah(r.selling_price)}</span>
                              {r.margin_pct !== null && (
                                <span
                                  className={cn(
                                    "block text-[11px] font-semibold",
                                    r.margin_pct < 0 ? "text-[#DC2626]" : r.margin_pct < 15 ? "text-[#B45309]" : "text-[#059669]",
                                  )}
                                >
                                  margin {r.margin_pct.toFixed(1)}%
                                </span>
                              )}
                            </>
                          ) : (
                            <span className="text-[#94A3B8]">—</span>
                          )}
                        </td>
                        <td className="py-2 pr-3 text-right font-semibold text-[#0F172A]">
                          {r.cost > 0 ? rupiah(r.stock_value) : <span className="text-[#94A3B8]">—</span>}
                        </td>
                        <td className="py-2 text-right whitespace-nowrap">
                          {canWrite && (
                            <button
                              type="button"
                              onClick={() => {
                                const typed = draft !== undefined ? parseAmount(draft) : null;
                                const cost = typed ?? r.cost;
                                if (cost > 0) setApplyRow({ row: r, cost });
                                else setRowError((e) => ({ ...e, [r.variant_id]: "Isi HPP dulu" }));
                              }}
                              title="Terapkan HPP ini ke semua variasi produk ini"
                              aria-label={`Terapkan HPP ${r.sku} ke semua variasi`}
                              className="inline-flex h-7 w-7 items-center justify-center rounded-lg text-[#64748B] hover:bg-[#F1F5F9] hover:text-[#007AFF]"
                            >
                              <CopyCheck className="h-4 w-4" />
                            </button>
                          )}
                          <button
                            type="button"
                            onClick={() => setHistoryOf(r)}
                            title="Riwayat HPP"
                            aria-label={`Riwayat HPP ${r.sku}`}
                            className="inline-flex h-7 w-7 items-center justify-center rounded-lg text-[#64748B] hover:bg-[#F1F5F9]"
                          >
                            <History className="h-4 w-4" />
                          </button>
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </StackTableWrap>

          <div className="mt-3 flex flex-col gap-2 text-[12px] text-[#64748B] sm:flex-row sm:items-center sm:justify-between">
            <span>
              {data && data.total > 0
                ? `${formatNumber((page - 1) * pageSize + 1)}–${formatNumber(Math.min(page * pageSize, data.total))} dari ${formatNumber(data.total)} SKU`
                : "0 SKU"}
              {canWrite && status === "MISSING" && (data?.total ?? 0) > 0 && (
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => void applyLastPurchase([])}
                  className="ml-3 inline-flex items-center gap-1 font-semibold text-[#007AFF] disabled:opacity-50"
                >
                  <Wand2 className="h-3.5 w-3.5" /> Isi semua dari harga beli terakhir
                </button>
              )}
            </span>
            <div className="flex flex-wrap items-center gap-2">
              <label className="flex items-center gap-1.5">
                Per page
                <select
                  value={pageSize}
                  onChange={(e) => {
                    setPageSize(Number(e.target.value));
                    setPage(1);
                  }}
                  aria-label="Jumlah baris per halaman"
                  className="h-7 rounded-lg border border-[#DCE3EE] bg-white px-1.5 text-[12px] font-semibold text-[#0F172A]"
                >
                  {PAGE_SIZES.map((n) => (
                    <option key={n} value={n}>
                      {n}
                    </option>
                  ))}
                </select>
              </label>
              <button
                type="button"
                disabled={page <= 1}
                onClick={() => setPage((p) => Math.max(1, p - 1))}
                className="rounded-lg border border-[#DCE3EE] px-2.5 py-1 font-semibold disabled:opacity-40"
              >
                Sebelumnya
              </button>
              <span className="font-mono">
                {page} / {pages}
              </span>
              <button
                type="button"
                disabled={page >= pages}
                onClick={() => setPage((p) => Math.min(pages, p + 1))}
                className="rounded-lg border border-[#DCE3EE] px-2.5 py-1 font-semibold disabled:opacity-40"
              >
                Berikutnya
              </button>
            </div>
          </div>
        </div>
      )}

      <ConfirmDialog
        open={!!applyRow}
        onClose={() => !busy && setApplyRow(null)}
        onConfirm={() => void applyToProduct()}
        title="Terapkan ke semua variasi?"
        description={
          applyRow
            ? `HPP ${rupiah(applyRow.cost)} akan diterapkan ke semua variasi produk “${applyRow.row.product_name}”. Variasi dari produk lain tidak ikut berubah.`
            : ""
        }
        confirmLabel={busy ? "Menerapkan…" : "Terapkan semua"}
      />

      <DetailDrawer
        open={!!historyOf}
        onClose={() => setHistoryOf(null)}
        title={historyOf ? `Riwayat HPP · ${historyOf.sku}` : ""}
        subtitle={historyOf ? historyOf.product_name : ""}
      >
        {historyOf && <HppHistory variantId={historyOf.variant_id} storeId={storeParam} compact />}
      </DetailDrawer>
    </div>
  );
}
