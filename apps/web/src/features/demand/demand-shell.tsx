"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Activity,
  AlertTriangle,
  ArrowDownRight,
  ArrowUpRight,
  Boxes,
  Calendar,
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  Gauge,
  Layers,
  LayoutDashboard,
  Loader2,
  Megaphone,
  Moon,
  RefreshCw,
  Search,
  Send,
  Settings,
  ShieldCheck,
  Sparkles,
  Sun,
  Target,
  TrendingUp,
  X,
} from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { createContext, useContext, useEffect, useState } from "react";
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
  toggleTheme: () => void;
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
  toggleTheme: () => { },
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
  { href: "/demand/stock-coverage", label: "Stock Coverage", icon: Boxes },
  { href: "/demand/stockout-prediction", label: "Stockout Prediction", icon: AlertTriangle },
  { href: "/demand/reorder-point", label: "Reorder Point", icon: Activity },
  { href: "/demand/safety-stock", label: "Safety Stock", icon: ShieldCheck },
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

  useEffect(() => {
    const readDark = () => {
      try {
        return (
          document.documentElement.classList.contains("dark") ||
          window.localStorage.getItem("provio-theme") === "dark" ||
          window.localStorage.getItem("provio.demand.theme") === "dark"
        );
      } catch {
        return document.documentElement.classList.contains("dark");
      }
    };
    const syncFromDom = () => {
      setIsDark(document.documentElement.classList.contains("dark"));
    };

    const initial = readDark();
    document.documentElement.classList.toggle("dark", initial);
    setIsDark(initial);

    const observer = new MutationObserver(syncFromDom);
    observer.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ["class"],
    });
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    if (pathname === "/demand/reorder-point" && filter.search) {
      setFilter((current) => ({ ...current, search: "" }));
    }
  }, [pathname, filter.search]);

  function toggleTheme() {
    setIsDark((prev) => {
      const next = !prev;
      document.documentElement.classList.toggle("dark", next);
      try {
        window.localStorage.setItem("provio-theme", next ? "dark" : "light");
        window.localStorage.setItem("provio.demand.theme", next ? "dark" : "light");
      } catch {
        /* ignore storage errors */
      }
      return next;
    });
  }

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
        toggleTheme,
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
      <div
        className={cn(
          "min-h-[calc(100vh-4rem)] rounded-2xl p-4 transition-colors sm:p-6",
          isDark ? "bg-[#0B1220] text-slate-100" : "bg-slate-50/70 text-slate-900",
        )}
      >
        {/* Breadcrumb & Page Header */}
        <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-start">
          <div>
            <div className="flex items-center gap-1.5 text-[11.5px] font-semibold uppercase tracking-wider text-[#007AFF]">
              <span>PROViO Inventory</span>
              <span>/</span>
              <span>Demand Engine</span>
              <span>/</span>
              <span>{translateUI(breadcrumb, locale)}</span>
            </div>
            <h1 className={cn("mt-1 text-xl font-bold sm:text-2xl", isDark ? "text-white" : "text-slate-900")}>
              {translateUI(title, locale)}
            </h1>
            <p className={cn("mt-0.5 text-[13px]", isDark ? "text-slate-400" : "text-slate-500")}>
              {translateUI(description, locale)}
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {actions}
            <button
              type="button"
              disabled={snapshotMut.isPending}
              onClick={() => snapshotMut.mutate()}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-3.5 py-2 text-[12.5px] font-semibold text-white shadow-xs hover:bg-[#0066D6] disabled:opacity-60"
            >
              {snapshotMut.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <RefreshCw className="h-3.5 w-3.5" />}
              {t("Hitung Ulang Forecast", "Recalculate Forecast")}
            </button>
            <button
              type="button"
              onClick={toggleTheme}
              title={isDark ? "Light Mode" : "Dark Mode"}
              className={cn(
                "rounded-xl border p-2 transition",
                isDark ? "border-slate-800 bg-slate-900 text-amber-400" : "border-slate-200 bg-white text-slate-600",
              )}
            >
              {isDark ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
            </button>
          </div>
        </div>

        {/* Submenu Pills */}
        <div
          className={cn(
            "mt-4 flex gap-1 overflow-x-auto rounded-xl border p-1",
            isDark ? "border-slate-800 bg-slate-900/90" : "border-slate-200 bg-white",
          )}
        >
          {DEMAND_NAV.map((item) => {
            const Icon = item.icon;
            const active = item.exact ? pathname === item.href : pathname.startsWith(item.href);
            return (
              <Link
                key={item.href}
                href={item.href}
                className={cn(
                  "inline-flex shrink-0 items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-[12px] font-semibold transition",
                  active
                    ? "bg-[#007AFF] text-white shadow-2xs"
                    : isDark
                      ? "text-slate-400 hover:bg-slate-800 hover:text-white"
                      : "text-slate-600 hover:bg-slate-100 hover:text-slate-900",
                )}
              >
                <Icon className="h-3.5 w-3.5" />
                {tr(`nav.${item.href}`) !== `nav.${item.href}` ? tr(`nav.${item.href}`) : item.label}
              </Link>
            );
          })}
        </div>

        {/* Global Filters Bar (Date Range, Horizon, Marketplace, Warehouse, Category, Search) */}
        <div
          className={cn(
            "mt-3.5 grid grid-cols-1 gap-2.5 rounded-2xl border p-3 sm:grid-cols-2",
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
                "w-full rounded-lg border px-2.5 py-1.5 text-[12px] font-medium outline-none",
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
                "rounded-lg border px-2.5 py-1.5 text-[12px] font-semibold text-[#007AFF] outline-none",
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
              "rounded-lg border px-2.5 py-1.5 text-[12px] font-medium outline-none",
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
              "rounded-lg border px-2.5 py-1.5 text-[12px] font-medium outline-none",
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
              "rounded-lg border px-2.5 py-1.5 text-[12px] font-medium outline-none",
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
            <div className="relative">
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
        {report?.sources && (
          <div className="mt-2.5 flex flex-wrap items-center gap-2 text-[11px]">
            {report.sources.map((s) => (
              <span
                key={s.source_name}
                className={cn(
                  "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 font-medium",
                  s.freshness === "FRESH"
                    ? cn("border-emerald-500/30 bg-emerald-500/10", isDark ? "text-emerald-400" : "text-emerald-600")
                    : s.freshness === "AGING"
                      ? cn("border-amber-500/30 bg-amber-500/10", isDark ? "text-amber-400" : "text-amber-600")
                      : cn("border-rose-500/30 bg-rose-500/10", isDark ? "text-rose-400" : "text-rose-600"),
                )}
              >
                <span className="h-1.5 w-1.5 rounded-full bg-current" />
                {s.source_name}: <strong>{s.freshness}</strong>
                {s.attribution_window ? ` (${s.attribution_window})` : ""}
              </span>
            ))}
            <span className="text-slate-400">· {t("Periode", "Period")}: {report.analysis_period}</span>
          </div>
        )}

        {/* Main Content */}
        <div className="mt-4">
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
                "h-full w-full max-w-2xl overflow-y-auto border-l p-6 shadow-2xl",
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
                  { label: "Total Observed", val: `${drawerSKU.total_observed_units} unit`, sub: `${drawerSKU.observed_daily_demand}/hr` },
                  { label: "Organic Demand", val: `${drawerSKU.organic_units} unit`, sub: `${drawerSKU.organic_velocity}/hr` },
                  { label: "Paid Ads Demand", val: `${drawerSKU.paid_ads_units} unit`, sub: `${drawerSKU.paid_ads_velocity}/hr` },
                  { label: "Unattributed", val: `${drawerSKU.unattributed_units} unit`, sub: `${t("Sumber", "Source")}: ${drawerSKU.primary_demand_source}` },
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
                <div className="flex items-center justify-between text-xs">
                  <span className={cn("font-bold uppercase tracking-wider", isDark ? "text-sky-400" : "text-[#007AFF]")}>
                    Multi-Horizon Demand Forecast ({drawerSKU.forecast_method})
                  </span>
                  <span className={cn("font-semibold", isDark ? "text-emerald-400" : "text-emerald-600")}>
                    Confidence {drawerSKU.confidence_pct.toFixed(0)}% · Accuracy {drawerSKU.forecast_accuracy_pct.toFixed(1)}%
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
                      <th className="py-1.5">Horizon</th>
                      <th className="py-1.5 text-right">Predicted Units</th>
                      <th className="py-1.5 text-right">{t("Rentang (80% CI)", "Range (80% CI)")}</th>
                      <th className="py-1.5 text-right">{t("Kebutuhan Tambah Stok", "Stock to Add")}</th>
                    </tr>
                  </thead>
                  <tbody className={cn("divide-y", isDark ? "divide-slate-800" : "divide-slate-200")}>
                    {drawerSKU.horizons.map((h) => (
                      <tr key={h.horizon_days}>
                        <td className="py-1.5 font-semibold">{h.horizon_days} {t("Hari", "Days")}</td>
                        <td className={cn("py-1.5 text-right font-bold tabular-nums", isDark ? "text-sky-400" : "text-[#007AFF]")}>
                          {h.predicted_units.toLocaleString("id-ID")} unit
                        </td>
                        <td className={cn("py-1.5 text-right tabular-nums", isDark ? "text-slate-400" : "text-slate-500")}>
                          {h.lower_bound_units.toLocaleString("id-ID")} – {h.upper_bound_units.toLocaleString("id-ID")}
                        </td>
                        <td className={cn("py-1.5 text-right font-semibold tabular-nums", isDark ? "text-emerald-400" : "text-emerald-600")}>
                          +{h.net_replenish_qty.toLocaleString("id-ID")} unit
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>

              {/* PROVIO Stock Separation & Reorder / Safety Stock Explanation */}
              <div
                className={cn(
                  "mt-4 space-y-2 rounded-xl border p-4 text-xs",
                  isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-slate-50/70",
                )}
              >
                <p className={cn("font-bold uppercase tracking-wider", isDark ? "text-sky-400" : "text-[#007AFF]")}>
                  {t("Posisi Stok PROVIO & Parameter Perencanaan", "PROViO Stock Position & Planning Parameters")}
                </p>
                <div className="grid grid-cols-3 gap-2">
                  <div>
                    <span className="text-slate-400">{t("Available (Siap Jual)", "Available (Ready to Sell)")}</span>
                    <p className="font-bold text-sm">{drawerSKU.available_stock} unit</p>
                  </div>
                  <div>
                    <span className="text-slate-400">Reserved / Quarantine</span>
                    <p className="font-bold text-sm">
                      {drawerSKU.reserved_stock} / {drawerSKU.quarantined_stock + drawerSKU.damaged_stock} unit
                    </p>
                  </div>
                  <div>
                    <span className="text-slate-400">{t("Incoming PO (Belum Tiba)", "Incoming PO (Not Arrived)")}</span>
                    <p className={cn("font-bold text-sm", isDark ? "text-emerald-400" : "text-emerald-600")}>
                      {drawerSKU.incoming_stock} unit
                    </p>
                  </div>
                </div>
                <p className={cn("pt-1", isDark ? "text-slate-300" : "text-slate-500")}>
                  <strong>Stock Coverage:</strong> {drawerSKU.stock_coverage_days.toFixed(1)} {t("hari", "days")} ({drawerSKU.coverage_status}) ·{" "}
                  <strong>Reorder Point:</strong> {drawerSKU.calculated_reorder_point} unit (Lead Time {drawerSKU.supplier_lead_time_days} {t("hari", "days")})
                </p>
                <p className={isDark ? "text-slate-300" : "text-slate-500"}>
                  <strong>Safety Stock ({drawerSKU.safety_stock_method}):</strong> {drawerSKU.recommended_safety_stock} unit —{" "}
                  {drawerSKU.safety_explanation}
                </p>
              </div>

              {/* Handoff Action to PROViO Procure */}
              <div className="mt-5 flex flex-wrap items-center justify-between gap-3 border-t pt-4" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
                <div className="text-xs">
                  <span className="text-slate-400">{t("Rekomendasi Replenishment ke PROViO Procure:", "Replenishment recommendation for PROViO Procure:")}</span>
                  <p className="font-bold text-[#007AFF]">
                    +{Math.max(10, drawerSKU.recommended_order_qty || drawerSKU.recommended_safety_stock)} unit · {t("Estimasi", "Estimated")}{" "}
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
                  className="inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 py-2 text-xs font-semibold text-white hover:bg-[#0066D6] disabled:opacity-60"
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
  return (
    <div className="grid grid-cols-2 gap-3 lg:grid-cols-5">
      {kpis.map((k) => {
        const up = k.change_pct >= 0;
        return (
          <div
            key={k.key}
            className={cn(
              "rounded-2xl border p-3.5",
              isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
            )}
          >
            <div className="flex items-center justify-between gap-1 text-[11px] text-slate-400">
              <span className="truncate font-medium">{k.label}</span>
              <span className="rounded bg-blue-500/10 px-1.5 py-0.5 text-[9.5px] font-bold text-[#007AFF]">
                {k.data_freshness}
              </span>
            </div>
            <p className={cn("mt-1.5 text-xl font-bold tabular-nums", isDark ? "text-white" : "text-slate-900")}>
              {k.current_value.toLocaleString("id-ID")}{" "}
              <span className="text-xs font-medium text-slate-400">{k.unit}</span>
            </p>
            <div className="mt-1 flex items-center justify-between text-[11px]">
              <span className={cn("inline-flex items-center font-semibold tabular-nums", up ? "text-emerald-600" : "text-rose-500")}>
                {up ? <ArrowUpRight className="h-3 w-3" /> : <ArrowDownRight className="h-3 w-3" />}
                {k.change_pct >= 0 ? "+" : ""}
                {k.change_pct.toFixed(1)}%
              </span>
              <span className="text-slate-400 tabular-nums">Prev: {k.previous_value.toLocaleString("id-ID")}</span>
            </div>
          </div>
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
        "flex items-center justify-between border-t px-4 py-2.5 text-xs",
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
            "rounded-lg border p-1 transition disabled:opacity-40",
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
            "rounded-lg border p-1 transition disabled:opacity-40",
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
