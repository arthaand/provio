"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Activity,
  AlertTriangle,
  Boxes,
  Calendar,
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  Layers,
  LayoutDashboard,
  Loader2,
  Megaphone,
  RefreshCw,
  Search,
  Send,
  Settings,
  ShieldCheck,
  Sparkles,
  Target,
  TrendingUp,
  X,
  SlidersHorizontal,
  Info,
} from "lucide-react";
import { usePathname } from "next/navigation";
import { createContext, useContext, useEffect, useRef, useState } from "react";
import { EnterpriseKpiCard, EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { useStackTableLabels } from "@/components/ui/stack-table";
import {
  type DemandEngineReport,
  type DemandFilterState,
  fmtIDR,
  type KPIMetric,
  type SKUDemandProfile,
} from "@/features/demand/types";
import { api, errorMessage } from "@/lib/api/client";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { translateUI, useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

type DemandUIContextValue = {
  isDark: boolean;
  filter: DemandFilterState;
  setFilter: React.Dispatch<React.SetStateAction<DemandFilterState>>;
  report: DemandEngineReport | undefined;
  isLoading: boolean;
  error: unknown;
  refetch: () => void;
  openSKUDrawer: (sku: SKUDemandProfile) => void;
};

const defaultFilter: DemandFilterState = {
  dateFrom: "",
  dateTo: "",
  days: 30,
  horizonDays: 30,
  marketplace: "ALL",
  warehouseId: "ALL",
  category: "",
  search: "",
};

const DemandUIContext = createContext<DemandUIContextValue>({
  isDark: false,
  filter: defaultFilter,
  setFilter: () => { },
  report: undefined,
  isLoading: false,
  error: null,
  refetch: () => { },
  openSKUDrawer: () => { },
});

export function useDemandEngine() {
  return useContext(DemandUIContext);
}

export const DEMAND_NAV = [
  { href: "/demand", label: "Demand Overview", icon: LayoutDashboard, exact: true },
  { href: "/demand/intelligence", label: "Demand Intelligence", icon: Layers },
  { href: "/demand/organic-velocity", label: "Organic Velocity", icon: TrendingUp },
  { href: "/demand/paid-velocity", label: "Paid Ads Velocity", icon: Megaphone },
  { href: "/demand/forecast", label: "Total Forecast", icon: Sparkles },
  { href: "/demand/stock-coverage", label: "Stock Availability Projection", icon: Boxes },
  { href: "/demand/stockout-prediction", label: "Stockout Prediction", icon: AlertTriangle },
  { href: "/demand/reorder-point", label: "Reorder Planning", icon: Activity },
  { href: "/demand/safety-stock", label: "Safety Stock Calculation", icon: ShieldCheck },
  { href: "/demand/accuracy", label: "Forecast Accuracy", icon: Target },
  { href: "/demand/settings", label: "Demand Settings", icon: Settings },
];

export function DemandShell({
  title,
  breadcrumb,
  description,
  actions,
  children,
}: {
  title: string;
  breadcrumb: string;
  description: string;
  actions?: React.ReactNode;
  children: React.ReactNode;
}) {
  const { locale, t, tr } = useLocale();
  const pathname = usePathname();
  const queryClient = useQueryClient();
  const { selectedStoreScope, activeStore } = useSellerStores();
  const [isDark, setIsDark] = useState(false);
  const [filter, setFilter] = useState<DemandFilterState>(defaultFilter);
  const [drawerSKU, setDrawerSKU] = useState<SKUDemandProfile | null>(null);
  const [procureMsg, setProcureMsg] = useState<string | null>(null);
  const [filtersOpen, setFiltersOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  useStackTableLabels(rootRef);
  const activeFilterCount =
    (filter.dateFrom || filter.days !== defaultFilter.days ? 1 : 0) +
    (filter.horizonDays !== defaultFilter.horizonDays ? 1 : 0) +
    (filter.marketplace !== "ALL" ? 1 : 0) +
    (filter.warehouseId !== "ALL" ? 1 : 0) +
    (filter.category ? 1 : 0);

  // Follows the app theme (top bar); this page no longer has its own theme switch.
  useEffect(() => {
    const sync = () => setIsDark(document.documentElement.classList.contains("dark"));
    sync();
    const observer = new MutationObserver(sync);
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ["class"] });
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    if (pathname === "/demand/reorder-point" && filter.search) {
      setFilter((current) => ({ ...current, search: "" }));
    }
  }, [pathname, filter.search]);

  const storeParam =
    selectedStoreScope === "NONE"
      ? "00000000-0000-0000-0000-000000000000"
      : selectedStoreScope && selectedStoreScope !== "ALL" && selectedStoreScope !== "ALL_STORES"
        ? activeStore?.id || selectedStoreScope
        : "";

  const reportQuery = useQuery({
    queryKey: [
      "PROVIO-demand-report",
      storeParam,
      filter.dateFrom,
      filter.dateTo,
      filter.days,
      filter.horizonDays,
      filter.marketplace,
      filter.warehouseId,
      filter.category,
      filter.search,
    ],
    queryFn: () => {
      const qs = new URLSearchParams();
      if (filter.dateFrom && filter.dateTo) {
        qs.set("date_from", filter.dateFrom);
        qs.set("date_to", filter.dateTo);
      } else {
        qs.set("days", String(filter.days));
      }
      qs.set("horizon_days", String(filter.horizonDays));
      if (filter.marketplace && filter.marketplace !== "ALL") qs.set("marketplace", filter.marketplace);
      if (storeParam) qs.set("store_id", storeParam);
      if (filter.warehouseId && filter.warehouseId !== "ALL") qs.set("warehouse_id", filter.warehouseId);
      if (filter.category) qs.set("category", filter.category);
      if (filter.search.trim()) qs.set("q", filter.search.trim());
      return api<DemandEngineReport>(`/demand/report?${qs.toString()}`);
    },
  });

  const snapshotMut = useMutation({
    mutationFn: () =>
      api<{ snapshots_saved: number }>("/demand/forecast/run", {
        method: "POST",
        body: { period_days: filter.days },
      }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["PROVIO-demand-report"] });
    },
  });

  const sendProcureMut = useMutation({
    mutationFn: (sku: SKUDemandProfile) =>
      api("/demand/replenishments/send", {
        method: "POST",
        body: {
          variant_ids: [sku.variant_id],
          horizon_days: filter.horizonDays,
          notes: `Dikirim dari Demand Engine (${breadcrumb}) — ROP ${sku.calculated_reorder_point} unit, Safety Stock ${sku.recommended_safety_stock} unit.`,
        },
      }),
    onSuccess: () => {
      setProcureMsg(
        t(
          "Rekomendasi Replenishment berhasil dikirim ke antrean PROViO Procure (1 request baru dibuat).",
          "Replenishment recommendation sent to the PROViO Procure queue (1 new request created).",
        ),
      );
      queryClient.invalidateQueries({ queryKey: ["PROVIO-demand-report"] });
      queryClient.invalidateQueries({ queryKey: ["procure-demand-replenishments"] });
    },
  });

  const report = reportQuery.data;

  return (
    <DemandUIContext.Provider
      value={{
        isDark,
        filter,
        setFilter,
        report,
        isLoading: reportQuery.isLoading,
        error: reportQuery.error,
        refetch: () => reportQuery.refetch(),
        openSKUDrawer: (sku) => {
          setProcureMsg(null);
          setDrawerSKU(sku);
        },
      }}
    >
      <div ref={rootRef} className={isDark ? "text-slate-100" : "text-[#1D1D1F]"}>
        {/* Same page header as the rest of the app (blue banner with the menu name on phones). */}
        <EnterprisePageHeader
          category={t("DEMAND ENGINE · PERENCANAAN STOK", "DEMAND ENGINE · STOCK PLANNING")}
          title={tr(`nav.${pathname}`) !== `nav.${pathname}` ? tr(`nav.${pathname}`) : translateUI(title, locale)}
          description={translateUI(description, locale)}
          actions={
            <>
              {actions}
              <button
                type="button"
                disabled={snapshotMut.isPending}
                onClick={() => snapshotMut.mutate()}
                className="inline-flex h-10 w-full items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[13px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60 sm:h-9 sm:w-auto sm:text-[12.5px]"
              >
                {snapshotMut.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : <RefreshCw className="h-4 w-4" />}
                {t("Hitung Ulang Forecast", "Recalculate Forecast")}
              </button>
            </>
          }
        />

        {/* Phones: search plus a button that opens the other filters. */}
        <div className="flex items-center gap-2 sm:hidden">
          {pathname !== "/demand/reorder-point" && (
            <div className="relative min-w-0 flex-1">
              <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-slate-400" />
              <input
                type="text"
                value={filter.search}
                onChange={(e) => setFilter((f) => ({ ...f, search: e.target.value }))}
                placeholder={t("Cari SKU atau produk…", "Search SKU or product…")}
                className={cn(
                  "h-10 w-full rounded-xl border pr-3 pl-9 text-[13px] outline-none focus:border-[#007AFF]",
                  isDark ? "border-slate-700 bg-slate-900 text-white" : "border-slate-200 bg-white text-slate-900",
                )}
              />
            </div>
          )}
          <button
            type="button"
            onClick={() => setFiltersOpen((v) => !v)}
            aria-expanded={filtersOpen}
            className={cn(
              "inline-flex h-10 shrink-0 items-center gap-1.5 rounded-xl border px-3 text-[13px] font-semibold",
              pathname === "/demand/reorder-point" && "flex-1 justify-center",
              filtersOpen || activeFilterCount > 0
                ? "border-[#007AFF] bg-[#007AFF]/10 text-[#007AFF]"
                : isDark
                  ? "border-slate-700 bg-slate-900 text-slate-200"
                  : "border-slate-200 bg-white text-slate-700",
            )}
          >
            <SlidersHorizontal className="h-4 w-4" />
            {t("Filter", "Filters")}
            {activeFilterCount > 0 && (
              <span className="rounded-full bg-[#007AFF] px-1.5 text-[11px] leading-[18px] text-white">{activeFilterCount}</span>
            )}
          </button>
        </div>

        {/* Global Filters Bar (Date Range, Horizon, Marketplace, Warehouse, Category, Search) */}
        <div
          className={cn(
            "mt-2 grid-cols-1 gap-2.5 rounded-2xl border p-3 sm:mt-0 sm:grid sm:grid-cols-2",
            filtersOpen ? "grid" : "hidden",
            pathname === "/demand/reorder-point" ? "lg:grid-cols-5" : "lg:grid-cols-6",
            isDark ? "border-slate-800 bg-slate-900/75" : "border-slate-200 bg-white shadow-2xs",
          )}
        >
          {/* Period Preset / Custom Date */}
          <div className="flex items-center gap-1.5">
            <Calendar className="h-4 w-4 shrink-0 text-[#007AFF]" />
            <select
              value={filter.dateFrom ? "CUSTOM" : String(filter.days)}
              onChange={(e) => {
                const v = e.target.value;
                if (v === "CUSTOM") {
                  const today = new Date().toISOString().slice(0, 10);
                  const prev = new Date(Date.now() - 29 * 86400000).toISOString().slice(0, 10);
                  setFilter((f) => ({ ...f, dateFrom: prev, dateTo: today }));
                } else {
                  setFilter((f) => ({ ...f, dateFrom: "", dateTo: "", days: Number(v) }));
                }
              }}
              className={cn(
                "w-full rounded-lg border px-2.5 py-2 text-[13px] font-medium outline-none sm:py-1.5 sm:text-[12px]",
                isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50 text-slate-800",
              )}
            >
              <option value="7">{t("Histori 7 Hari", "7-Day History")}</option>
              <option value="14">{t("Histori 14 Hari", "14-Day History")}</option>
              <option value="30">{t("Histori 30 Hari", "30-Day History")}</option>
              <option value="60">{t("Histori 60 Hari", "60-Day History")}</option>
              <option value="90">{t("Histori 90 Hari", "90-Day History")}</option>
              <option value="CUSTOM">{t("Rentang Tanggal Kustom", "Custom Date Range")}</option>
            </select>
          </div>

          {filter.dateFrom ? (
            <div className="flex flex-wrap items-center gap-1">
              <input
                type="month"
                aria-label={t("Pilih bulan", "Choose month")}
                title={t("Pilih bulan penuh", "Choose a full month")}
                value={(() => {
                  const ym = filter.dateFrom.slice(0, 7);
                  if (!/^\d{4}-\d{2}$/.test(ym)) return "";
                  const [y, m] = ym.split("-").map(Number);
                  const lastDay = String(new Date(y, m, 0).getDate()).padStart(2, "0");
                  return filter.dateFrom === `${ym}-01` && filter.dateTo === `${ym}-${lastDay}` ? ym : "";
                })()}
                onChange={(e) => {
                  const ym = e.target.value;
                  if (!ym) return;
                  const [y, m] = ym.split("-").map(Number);
                  const lastDay = String(new Date(y, m, 0).getDate()).padStart(2, "0");
                  setFilter((f) => ({ ...f, dateFrom: `${ym}-01`, dateTo: `${ym}-${lastDay}` }));
                }}
                className={cn(
                  "rounded-lg border px-2 py-1 text-[11.5px]",
                  isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50",
                )}
              />
              <input
                type="date"
                value={filter.dateFrom}
                onChange={(e) => setFilter((f) => ({ ...f, dateFrom: e.target.value }))}
                className={cn(
                  "w-full rounded-lg border px-2 py-1 text-[11.5px]",
                  isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50",
                )}
              />
              <input
                type="date"
                value={filter.dateTo}
                onChange={(e) => setFilter((f) => ({ ...f, dateTo: e.target.value }))}
                className={cn(
                  "w-full rounded-lg border px-2 py-1 text-[11.5px]",
                  isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50",
                )}
              />
            </div>
          ) : (
            <select
              value={filter.horizonDays}
              onChange={(e) => setFilter((f) => ({ ...f, horizonDays: Number(e.target.value) }))}
              className={cn(
                "rounded-lg border px-2.5 py-2 text-[13px] font-semibold text-[#007AFF] outline-none sm:py-1.5 sm:text-[12px]",
                isDark ? "border-slate-700 bg-slate-950" : "border-blue-200 bg-blue-50/50",
              )}
            >
              <option value={7}>{t("Forecast Horizon: 7 Hari", "Forecast Horizon: 7 Days")}</option>
              <option value={14}>{t("Forecast Horizon: 14 Hari", "Forecast Horizon: 14 Days")}</option>
              <option value={30}>{t("Forecast Horizon: 30 Hari", "Forecast Horizon: 30 Days")}</option>
              <option value={60}>{t("Forecast Horizon: 60 Hari", "Forecast Horizon: 60 Days")}</option>
              <option value={90}>{t("Forecast Horizon: 90 Hari", "Forecast Horizon: 90 Days")}</option>
            </select>
          )}

          <select
            value={filter.marketplace}
            onChange={(e) => setFilter((f) => ({ ...f, marketplace: e.target.value }))}
            className={cn(
              "rounded-lg border px-2.5 py-2 text-[13px] font-medium outline-none sm:py-1.5 sm:text-[12px]",
              isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50 text-slate-800",
            )}
          >
            <option value="ALL">{t("Semua Marketplace", "All Marketplaces")}</option>
            {(report?.filter_options.marketplaces ?? ["SHOPEE", "LOOPA", "TIKTOK_SHOP", "TOKOPEDIA"]).map((mp) => (
              <option key={mp} value={mp}>
                {mp}
              </option>
            ))}
          </select>

          <select
            value={filter.warehouseId}
            onChange={(e) => setFilter((f) => ({ ...f, warehouseId: e.target.value }))}
            className={cn(
              "rounded-lg border px-2.5 py-2 text-[13px] font-medium outline-none sm:py-1.5 sm:text-[12px]",
              isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50 text-slate-800",
            )}
          >
            <option value="ALL">{t("Semua Warehouse", "All Warehouses")}</option>
            {(report?.filter_options.warehouses ?? []).map((w) => (
              <option key={w.id} value={w.id}>
                {w.label}
              </option>
            ))}
          </select>

          <select
            value={filter.category}
            onChange={(e) => setFilter((f) => ({ ...f, category: e.target.value }))}
            className={cn(
              "rounded-lg border px-2.5 py-2 text-[13px] font-medium outline-none sm:py-1.5 sm:text-[12px]",
              isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50 text-slate-800",
            )}
          >
            <option value="">{t("Semua Kategori Produk", "All Product Categories")}</option>
            {(report?.filter_options.categories ?? []).map((cat) => (
              <option key={cat} value={cat}>
                {cat}
              </option>
            ))}
          </select>

          {pathname !== "/demand/reorder-point" && (
            <div className="relative hidden sm:block">
              <Search className="pointer-events-none absolute top-2 left-2.5 h-3.5 w-3.5 text-slate-400" />
              <input
                type="text"
                value={filter.search}
                onChange={(e) => setFilter((f) => ({ ...f, search: e.target.value }))}
                placeholder={t("Cari SKU atau nama produk...", "Search SKU or product name...")}
                className={cn(
                  "w-full rounded-lg border py-1.5 pr-2.5 pl-8 text-[12px] outline-none focus:border-[#007AFF]",
                  isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50 text-slate-900",
                )}
              />
            </div>
          )}
        </div>

        {/* Data Source & Freshness Strip (Section 15) */}
        {/* How recent the data behind this page is: orders, ad attribution, stock balances. */}
        {report?.sources && (
          <div className="-mx-3.5 mt-2.5 flex items-center gap-2 overflow-x-auto px-3.5 text-[11px] whitespace-nowrap [scrollbar-width:none] sm:mx-0 sm:flex-wrap sm:px-0 sm:whitespace-normal [&::-webkit-scrollbar]:hidden">
            <span
              className="inline-flex shrink-0 items-center gap-1 font-semibold text-slate-500"
              title={t(
                "Seberapa baru data yang dipakai halaman ini. Kalau ada yang usang, angka prediksi bisa meleset.",
                "How recent the data behind this page is. If a source is stale, the forecast may be off.",
              )}
            >
              <Info className="h-3.5 w-3.5" />
              {t("Status data", "Data status")}
            </span>
            {report.sources.map((s) => {
              const name = /ads|iklan/i.test(s.source_name)
                ? t("Iklan", "Ads")
                : /ledger|balance/i.test(s.source_name)
                  ? t("Stok", "Stock")
                  : /order/i.test(s.source_name)
                    ? t("Pesanan", "Orders")
                    : s.source_name;
              const status =
                s.freshness === "FRESH"
                  ? t("Terkini", "Current")
                  : s.freshness === "AGING"
                    ? t("Perlu diperbarui", "Update due")
                    : s.freshness === "STALE"
                      ? t("Kedaluwarsa", "Outdated")
                      : t("Tidak tersedia", "Unavailable");
              const ago = (() => {
                if (!s.last_synced_at) return "";
                const h = (Date.now() - new Date(s.last_synced_at).getTime()) / 3_600_000;
                if (!Number.isFinite(h) || h < 0) return "";
                if (h < 1) return t("sinkron < 1 jam lalu", "synced < 1 hour ago");
                if (h < 48) return t("sinkron {n} jam lalu", "synced {n} hours ago", { n: Math.round(h) });
                return t("sinkron {n} hari lalu", "synced {n} days ago", { n: Math.round(h / 24) });
              })();
              const tip = [
                s.source_name,
                s.last_synced_at
                  ? t("Terakhir diperbarui: {at}", "Last updated: {at}", {
                      at: new Date(s.last_synced_at).toLocaleString(locale === "en" ? "en-GB" : "id-ID"),
                    })
                  : "",
                s.attribution_window ? t("Atribusi: {w}", "Attribution: {w}", { w: s.attribution_window }) : "",
                s.freshness === "LIMITED"
                  ? t(
                      "Belum ada data dari sumber ini; penjualan dihitung tanpa sumber (unattributed).",
                      "No data from this source yet; sales are counted as unattributed.",
                    )
                  : "",
              ]
                .filter(Boolean)
                .join("\n");
              return (
                <span
                  key={s.source_name}
                  title={tip}
                  className={cn(
                    "inline-flex shrink-0 items-center gap-1.5 rounded-full border px-2.5 py-0.5 font-medium",
                    s.freshness === "FRESH"
                      ? cn("border-emerald-500/30 bg-emerald-500/10", isDark ? "text-emerald-400" : "text-emerald-700")
                      : s.freshness === "AGING"
                        ? cn("border-amber-500/30 bg-amber-500/10", isDark ? "text-amber-400" : "text-amber-700")
                        : s.freshness === "STALE"
                          ? cn("border-rose-500/30 bg-rose-500/10", isDark ? "text-rose-400" : "text-rose-700")
                          : cn("border-slate-300 bg-slate-100", isDark ? "text-slate-300" : "text-slate-600"),
                  )}
                >
                  <span className="h-1.5 w-1.5 rounded-full bg-current" />
                  <span className="font-semibold">{name}:</span> {status}
                  {ago && <span className="opacity-70">({ago})</span>}
                </span>
              );
            })}
            <span className="shrink-0 text-slate-400">
              {t("Periode analisis", "Analysis period")}:{" "}
              {(() => {
                const m = report.analysis_period.match(/(\d{4}-\d{2}-\d{2}).*?(\d{4}-\d{2}-\d{2})/);
                if (!m) return report.analysis_period;
                const fmt = (iso: string) =>
                  new Date(`${iso}T00:00:00`).toLocaleDateString(locale === "en" ? "en-GB" : "id-ID", {
                    day: "numeric",
                    month: "short",
                    year: "numeric",
                  });
                return `${fmt(m[1])} – ${fmt(m[2])} (${t("{n} hari", "{n} days", { n: report.period_days })})`;
              })()}
            </span>
          </div>
        )}

        {/* Main Content */}
        <div className="mt-3 sm:mt-4">
          {reportQuery.error ? (
            <div className="rounded-2xl border border-rose-300 bg-rose-50 p-4 text-xs text-rose-700">
              {t("Gagal memuat Demand Engine", "Could not load the Demand Engine")}: {errorMessage(reportQuery.error)}
            </div>
          ) : reportQuery.isLoading ? (
            <div className="flex h-60 items-center justify-center gap-2 text-sm text-slate-400">
              <Loader2 className="h-5 w-5 animate-spin text-[#007AFF]" /> {t("Menghitung Demand Intelligence & Forecasting SKU...", "Calculating SKU demand intelligence & forecasts...")}
            </div>
          ) : (
            children
          )}
        </div>

        {/* Slide-Over SKU Demand & Inventory Planning Detail Drawer */}
        {drawerSKU && (
          <div className="fixed inset-0 z-50 flex justify-end bg-black/50 backdrop-blur-xs" onClick={() => setDrawerSKU(null)}>
            <div
              onClick={(e) => e.stopPropagation()}
              className={cn(
                "h-full w-full max-w-2xl overflow-y-auto border-l p-4 shadow-2xl sm:p-6",
                isDark ? "border-slate-800 bg-[#0F172A] text-slate-100" : "border-slate-200 bg-white text-slate-900",
              )}
            >
              <div className="flex items-start justify-between gap-3 border-b pb-4" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
                <div>
                  <span className="font-mono text-xs font-bold text-[#007AFF]">{drawerSKU.sku}</span>
                  <h2 className="mt-1 text-lg font-bold">
                    {drawerSKU.product_name} ({drawerSKU.variant_name})
                  </h2>
                  <p className="mt-0.5 text-xs text-slate-500">
                    {drawerSKU.store_name} · {drawerSKU.marketplace} · {drawerSKU.warehouse_name} · {t("Kategori", "Category")}:{" "}
                    {drawerSKU.category}
                  </p>
                </div>
                <button type="button" onClick={() => setDrawerSKU(null)} className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-500/10">
                  <X className="h-5 w-5" />
                </button>
              </div>

              {procureMsg && (
                <div className="mt-4 flex items-center gap-2 rounded-xl border border-emerald-300 bg-emerald-50 p-3 text-xs font-medium text-emerald-900">
                  <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" />
                  <span>{procureMsg}</span>
                </div>
              )}

              {/* Deduplicated Demand Split */}
              <div className="mt-4 grid grid-cols-2 gap-2.5 sm:grid-cols-4">
                {[
                  {
                    label: t("Total terjual", "Total sold"),
                    val: t("{n} unit", "{n} units", { n: drawerSKU.total_observed_units }),
                    sub: t("{v}/hari", "{v}/day", { v: drawerSKU.observed_daily_demand }),
                  },
                  {
                    label: t("Organik", "Organic"),
                    val: t("{n} unit", "{n} units", { n: drawerSKU.organic_units }),
                    sub: t("{v}/hari", "{v}/day", { v: drawerSKU.organic_velocity }),
                  },
                  {
                    label: t("Iklan", "Paid ads"),
                    val: t("{n} unit", "{n} units", { n: drawerSKU.paid_ads_units }),
                    sub: t("{v}/hari", "{v}/day", { v: drawerSKU.paid_ads_velocity }),
                  },
                  {
                    label: t("Tanpa sumber", "Unattributed"),
                    val: t("{n} unit", "{n} units", { n: drawerSKU.unattributed_units }),
                    sub: `${t("Sumber", "Source")}: ${drawerSKU.primary_demand_source}`,
                  },
                ].map((c) => (
                  <div
                    key={c.label}
                    className={cn(
                      "rounded-xl border p-3",
                      isDark ? "border-slate-800 bg-slate-900" : "border-slate-200 bg-slate-50/70",
                    )}
                  >
                    <span className="text-[11px] text-slate-400">{c.label}</span>
                    <p className="mt-0.5 text-sm font-bold tabular-nums">{c.val}</p>
                    <p className="text-[11px] text-[#007AFF]">{c.sub}</p>
                  </div>
                ))}
              </div>

              {/* Multi-Horizon Forecast Table (7, 14, 30, 60, 90 Days) */}
              <div
                className={cn(
                  "mt-4 rounded-xl border p-4",
                  isDark ? "border-slate-800 bg-slate-900/80" : "border-blue-100 bg-blue-50/40",
                )}
              >
                <div className="flex flex-wrap items-center justify-between gap-1 text-xs">
                  <span className={cn("font-bold uppercase tracking-wider", isDark ? "text-sky-400" : "text-[#007AFF]")}>
                    {t("Prediksi Multi-Horizon ({m})", "Multi-Horizon Forecast ({m})", { m: drawerSKU.forecast_method.replaceAll("_", " ") })}
                  </span>
                  <span className={cn("font-semibold", isDark ? "text-emerald-400" : "text-emerald-600")}>
                    {t("Keyakinan {c}% · Akurasi {a}%", "Confidence {c}% · Accuracy {a}%", {
                      c: drawerSKU.confidence_pct.toFixed(0),
                      a: drawerSKU.forecast_accuracy_pct.toFixed(1),
                    })}
                  </span>
                </div>
                <table className="mt-2.5 w-full text-left text-xs">
                  <thead
                    className={cn(
                      "border-b text-[11px]",
                      isDark ? "border-slate-800 text-slate-400" : "border-slate-300 text-slate-500",
                    )}
                  >
                    <tr>
                      <th className="py-1.5">{t("Periode", "Horizon")}</th>
                      <th className="py-1.5 text-right">{t("Prediksi", "Predicted")}</th>
                      <th className="py-1.5 text-right">{t("Rentang (80% CI)", "Range (80% CI)")}</th>
                      <th className="py-1.5 text-right">{t("Kebutuhan Tambah Stok", "Stock to Add")}</th>
                    </tr>
                  </thead>
                  <tbody className={cn("divide-y", isDark ? "divide-slate-800" : "divide-slate-200")}>
                    {drawerSKU.horizons.map((h) => (
                      <tr key={h.horizon_days}>
                        <td className="py-1.5 font-semibold">{h.horizon_days} {t("Hari", "Days")}</td>
                        <td className={cn("py-1.5 text-right font-bold tabular-nums", isDark ? "text-sky-400" : "text-[#007AFF]")}>
                          {t("{n} unit", "{n} units", { n: h.predicted_units.toLocaleString(locale === "en" ? "en-US" : "id-ID") })}
                        </td>
                        <td className={cn("py-1.5 text-right tabular-nums", isDark ? "text-slate-400" : "text-slate-500")}>
                          {h.lower_bound_units.toLocaleString("id-ID")} – {h.upper_bound_units.toLocaleString("id-ID")}
                        </td>
                        <td className={cn("py-1.5 text-right font-semibold tabular-nums", isDark ? "text-emerald-400" : "text-emerald-600")}>
                          +{t("{n} unit", "{n} units", { n: h.net_replenish_qty.toLocaleString(locale === "en" ? "en-US" : "id-ID") })}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>

              {/* PROViO Stock Separation & Reorder / Safety Stock Explanation */}
              <div
                className={cn(
                  "mt-4 space-y-2 rounded-xl border p-4 text-xs",
                  isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-slate-50/70",
                )}
              >
                <p className={cn("font-bold uppercase tracking-wider", isDark ? "text-sky-400" : "text-[#007AFF]")}>
                  {t("Posisi Stok PROViO & Parameter Perencanaan", "PROViO Stock Position & Planning Parameters")}
                </p>
                <div className="grid grid-cols-3 gap-2">
                  <div className="min-w-0">
                    <span className="text-slate-400">{t("Available (Siap Jual)", "Available (Ready to Sell)")}</span>
                    <p className="font-bold text-sm">{t("{n} unit", "{n} units", { n: drawerSKU.available_stock })}</p>
                  </div>
                  <div>
                    <span className="text-slate-400">{t("Dipesan / Karantina", "Reserved / Quarantine")}</span>
                    <p className="font-bold text-sm">
                      {t("{a} / {b} unit", "{a} / {b} units", {
                        a: drawerSKU.reserved_stock,
                        b: drawerSKU.quarantined_stock + drawerSKU.damaged_stock,
                      })}
                    </p>
                  </div>
                  <div>
                    <span className="text-slate-400">{t("Incoming PO (Belum Tiba)", "Incoming PO (Not Arrived)")}</span>
                    <p className={cn("font-bold text-sm", isDark ? "text-emerald-400" : "text-emerald-600")}>
                      {t("{n} unit", "{n} units", { n: drawerSKU.incoming_stock })}
                    </p>
                  </div>
                </div>
                <p className={cn("pt-1", isDark ? "text-slate-300" : "text-slate-500")}>
                  <strong>{t("Cakupan stok", "Stock coverage")}:</strong> {drawerSKU.stock_coverage_days.toFixed(1)} {t("hari", "days")} ({drawerSKU.coverage_status}) ·{" "}
                  <strong>{t("Titik pesan ulang", "Reorder point")}:</strong> {t("{n} unit", "{n} units", { n: drawerSKU.calculated_reorder_point })} (
                  {t("lead time {d} hari", "lead time {d} days", { d: drawerSKU.supplier_lead_time_days })})
                </p>
                <p className={isDark ? "text-slate-300" : "text-slate-500"}>
                  <strong>
                    {t("Stok pengaman", "Safety stock")} ({drawerSKU.safety_stock_method}):
                  </strong>{" "}
                  {t("{n} unit", "{n} units", { n: drawerSKU.recommended_safety_stock })} —{" "}
                  {drawerSKU.safety_explanation}
                </p>
              </div>

              {/* Handoff Action to PROViO Procure */}
              <div className="mt-5 flex flex-col gap-3 border-t pt-4 sm:flex-row sm:flex-wrap sm:items-center sm:justify-between" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
                <div className="text-xs">
                  <span className="text-slate-400">{t("Rekomendasi Replenishment ke PROViO Procure:", "Replenishment recommendation for PROViO Procure:")}</span>
                  <p className="font-bold text-[#007AFF]">
                    +{t("{n} unit", "{n} units", { n: Math.max(10, drawerSKU.recommended_order_qty || drawerSKU.recommended_safety_stock) })} ·{" "}
                    {t("Estimasi", "Estimated")}{" "}
                    {fmtIDR(
                      Math.max(10, drawerSKU.recommended_order_qty || drawerSKU.recommended_safety_stock) *
                      drawerSKU.unit_cost,
                    )}
                  </p>
                </div>
                <button
                  type="button"
                  disabled={sendProcureMut.isPending}
                  onClick={() => sendProcureMut.mutate(drawerSKU)}
                  className="inline-flex h-11 w-full items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[13px] font-semibold text-white hover:bg-[#0066D6] disabled:opacity-60 sm:h-auto sm:w-auto sm:py-2 sm:text-xs"
                >
                  {sendProcureMut.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Send className="h-3.5 w-3.5" />}
                  {t("Kirim Rekomendasi ke PROViO Procure", "Send Recommendation to PROViO Procure")}
                </button>
              </div>
            </div>
          </div>
        )}
      </div>
    </DemandUIContext.Provider>
  );
}

export function DemandKPIGrid({ kpis, isDark }: { kpis: KPIMetric[]; isDark: boolean }) {
  const { locale } = useLocale();
  void isDark;
  const num = (n: number) => n.toLocaleString(locale === "en" ? "en-US" : "id-ID");
  // Same KPI cards and grid as the other inventory pages (e.g. Stock Opname).
  return (
    <div className="grid grid-cols-2 gap-2.5 sm:gap-3.5 lg:grid-cols-5 max-lg:[&>*:last-child:nth-child(odd)]:col-span-2">
      {kpis.map((k) => {
        const up = k.change_pct >= 0;
        return (
          <EnterpriseKpiCard
            key={k.key}
            label={k.label}
            value={`${num(k.current_value)}${k.unit ? ` ${k.unit}` : ""}`}
            trend={`${up ? "+" : ""}${k.change_pct.toFixed(1)}%`}
            trendPositive={up}
            subtext={`Prev ${num(k.previous_value)}`}
          />
        );
      })}
    </div>
  );
}

export function PaginationFooter({
  page,
  totalItems,
  pageSize,
  onPageChange,
  isDark,
}: {
  page: number;
  totalItems: number;
  pageSize: number;
  onPageChange: (p: number) => void;
  isDark: boolean;
}) {
  const { t } = useLocale();
  const totalPages = Math.max(1, Math.ceil(totalItems / pageSize));
  return (
    <div
      className={cn(
        "flex items-center justify-between gap-2 border-t px-3.5 py-2.5 text-xs sm:px-4",
        isDark ? "border-slate-800 text-slate-400" : "border-slate-200 text-slate-500",
      )}
    >
      <span>
        {t("Menampilkan", "Showing")} {totalItems === 0 ? 0 : (page - 1) * pageSize + 1}–{Math.min(page * pageSize, totalItems)} {t("dari", "of")}{" "}
        <strong className={isDark ? "text-slate-200" : "text-slate-800"}>{totalItems}</strong> SKU
      </span>
      <div className="flex items-center gap-1.5">
        <button
          type="button"
          disabled={page <= 1}
          onClick={() => onPageChange(page - 1)}
          className={cn(
            "inline-flex h-9 w-9 items-center justify-center rounded-lg border transition disabled:opacity-40 sm:h-auto sm:w-auto sm:p-1",
            isDark
              ? "border-slate-700 text-slate-200 hover:bg-slate-800"
              : "border-slate-300/60 text-slate-700 hover:bg-slate-100",
          )}
        >
          <ChevronLeft className="h-4 w-4" />
        </button>
        <span className={cn("px-2 font-semibold", isDark ? "text-slate-200" : "text-slate-700")}>
          {page} / {totalPages}
        </span>
        <button
          type="button"
          disabled={page >= totalPages}
          onClick={() => onPageChange(page + 1)}
          className={cn(
            "inline-flex h-9 w-9 items-center justify-center rounded-lg border transition disabled:opacity-40 sm:h-auto sm:w-auto sm:p-1",
            isDark
              ? "border-slate-700 text-slate-200 hover:bg-slate-800"
              : "border-slate-300/60 text-slate-700 hover:bg-slate-100",
          )}
        >
          <ChevronRight className="h-4 w-4" />
        </button>
      </div>
    </div>
  );
}
