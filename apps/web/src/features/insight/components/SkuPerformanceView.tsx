"use client";

import {
  AlertTriangle,
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  Boxes,
  CheckCircle2,
  Clock,
  Coins,
  Download,
  Flame,
  Layers,
  Package,
  Rocket,
  RotateCcw,
  Search,
  Sparkles,
  TrendingDown,
  X,
  Zap,
} from "lucide-react";
import React, { useEffect, useMemo, useState } from "react";
import { useAuth } from "@/features/insight/auth-context";
import Topbar from "@/features/insight/components/Topbar";

export type PerformanceTab = "induk" | "variasi";

type RawPerformanceRow = {
  sku_induk: string;
  nama_produk: string;
  nama_variasi?: string;
  total_order: number;
  total_qty: number;
  revenue: number;
  processing_time: string;
  total_return: number;
  return_rate: string;
  demand_status: string;
  processing_status: string;
  kontribusi_revenue_pct?: number;
};

type DemandTier = "BEST_SELLER" | "HIGH_DEMAND" | "GROWING" | "LOW_DEMAND";
type ProcessTier = "FAST" | "NORMAL" | "SLOW";

type EnrichedPerformanceRow = RawPerformanceRow & {
  id: string;
  revenue_share_pct: number;
  share_bar_pct: number;
  return_rate_num: number;
  processing_seconds: number;
  demand_tier: DemandTier;
  process_tier: ProcessTier;
};

const DEMAND_META: Record<
  DemandTier,
  {
    label: string;
    shortLabel: string;
    barColor: string;
    badgeBg: string;
    badgeText: string;
    badgeBorder: string;
    dotColor: string;
  }
> = {
  BEST_SELLER: {
    label: "Top 10% Best Seller",
    shortLabel: "Top 10% Best Seller",
    barColor: "#10B981",
    badgeBg: "#ECFDF5",
    badgeText: "#047857",
    badgeBorder: "#A7F3D0",
    dotColor: "#10B981",
  },
  HIGH_DEMAND: {
    label: "High Demand",
    shortLabel: "High Demand",
    barColor: "#007AFF",
    badgeBg: "#EFF6FF",
    badgeText: "#1D4ED8",
    badgeBorder: "#BFDBFE",
    dotColor: "#007AFF",
  },
  GROWING: {
    label: "Growing",
    shortLabel: "Growing",
    barColor: "#0EA5E9",
    badgeBg: "#F0F9FF",
    badgeText: "#0369A1",
    badgeBorder: "#BAE6FD",
    dotColor: "#0EA5E9",
  },
  LOW_DEMAND: {
    label: "Low Demand",
    shortLabel: "Low Demand",
    barColor: "#94A3B8",
    badgeBg: "#F8FAFC",
    badgeText: "#475569",
    badgeBorder: "#E2E8F0",
    dotColor: "#94A3B8",
  },
};

const PROCESS_META: Record<
  ProcessTier,
  {
    label: string;
    badgeBg: string;
    badgeText: string;
    badgeBorder: string;
    dotColor: string;
  }
> = {
  FAST: {
    label: "Fast (<24 Jam)",
    badgeBg: "#ECFDF5",
    badgeText: "#047857",
    badgeBorder: "#A7F3D0",
    dotColor: "#10B981",
  },
  NORMAL: {
    label: "Normal (1–2 Hari)",
    badgeBg: "#FFFBEB",
    badgeText: "#B45309",
    badgeBorder: "#FDE68A",
    dotColor: "#F59E0B",
  },
  SLOW: {
    label: "Slow (>2 Hari)",
    badgeBg: "#FEF2F2",
    badgeText: "#B91C1C",
    badgeBorder: "#FECACA",
    dotColor: "#EF4444",
  },
};

const DEMAND_ORDER: DemandTier[] = ["BEST_SELLER", "HIGH_DEMAND", "GROWING", "LOW_DEMAND"];
const PROCESS_ORDER: ProcessTier[] = ["FAST", "NORMAL", "SLOW"];

function classifyDemand(raw: string): DemandTier {
  const u = (raw || "").toUpperCase();
  if (u.includes("TOP 10") || u.includes("BEST")) return "BEST_SELLER";
  if (u.includes("HIGH")) return "HIGH_DEMAND";
  if (u.includes("GROWING")) return "GROWING";
  return "LOW_DEMAND";
}

function classifyProcess(raw: string): ProcessTier {
  const u = (raw || "").toUpperCase();
  if (u.includes("SLOW")) return "SLOW";
  if (u.includes("NORMAL")) return "NORMAL";
  return "FAST";
}

function formatIDR(val: number): string {
  const rounded = Math.round(val || 0);
  return `Rp ${rounded.toLocaleString("id-ID")}`;
}

function formatIDRCompact(val: number): string {
  const abs = Math.abs(val || 0);
  if (abs >= 1_000_000_000) return `Rp ${(val / 1_000_000_000).toFixed(2)} M`;
  if (abs >= 1_000_000) return `Rp ${(val / 1_000_000).toFixed(1)} Jt`;
  return formatIDR(val);
}

function formatProcessingDuration(sec: number): string {
  if (!Number.isFinite(sec) || sec <= 0) return "< 1 jam";
  const hours = sec / 3600;
  if (hours < 1) {
    return `${Math.max(1, Math.round(sec / 60))} menit`;
  }
  if (hours < 24) {
    return `${hours.toFixed(1)} jam`;
  }
  return `${(hours / 24).toFixed(1)} hari`;
}

type SortKey =
  | "nama_produk"
  | "nama_variasi"
  | "total_order"
  | "total_qty"
  | "revenue"
  | "revenue_share_pct"
  | "return_rate_num"
  | "processing_seconds";

export default function SkuPerformanceView({
  initialTab = "induk",
}: {
  initialTab?: PerformanceTab;
}) {
  const { authFetch, storeId } = useAuth();
  const [activeTab, setActiveTab] = useState<PerformanceTab>(initialTab);
  const [indukRaw, setIndukRaw] = useState<RawPerformanceRow[]>([]);
  const [variasiRaw, setVariasiRaw] = useState<RawPerformanceRow[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [search, setSearch] = useState("");
  const [selectedDemand, setSelectedDemand] = useState<DemandTier | "ALL">("ALL");
  const [selectedProcess, setSelectedProcess] = useState<ProcessTier | "ALL">("ALL");
  const [sortConfig, setSortConfig] = useState<{ key: SortKey; direction: "asc" | "desc" }>({
    key: "revenue",
    direction: "desc",
  });
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);

  useEffect(() => {
    setActiveTab(initialTab);
  }, [initialTab]);

  useEffect(() => {
    if (!authFetch) return;
    let cancelled = false;
    setLoading(true);
    setError(null);

    (async () => {
      try {
        const res = await authFetch("/api/v1/insight/salespro/dashboard");
        if (!res.ok) throw new Error("Gagal memuat data SKU Performance");
        const json = await res.json();
        if (cancelled) return;
        setIndukRaw(Array.isArray(json.performa_induk) ? json.performa_induk : []);
        setVariasiRaw(Array.isArray(json.performa_variasi) ? json.performa_variasi : []);
      } catch (err: unknown) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : "Terjadi kesalahan saat memuat data");
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [authFetch, storeId]);

  const rawRows = activeTab === "induk" ? indukRaw : variasiRaw;

  const enrichedRows = useMemo<EnrichedPerformanceRow[]>(() => {
    if (!rawRows.length) return [];
    const totalRev = rawRows.reduce((acc, r) => acc + (r.revenue || 0), 0);
    const maxShare = Math.max(
      0.01,
      ...rawRows.map((r) =>
        r.kontribusi_revenue_pct && r.kontribusi_revenue_pct > 0
          ? r.kontribusi_revenue_pct
          : totalRev > 0
            ? ((r.revenue || 0) / totalRev) * 100
            : 0,
      ),
    );

    return rawRows.map((r, idx) => {
      const sharePct =
        r.kontribusi_revenue_pct && r.kontribusi_revenue_pct > 0
          ? r.kontribusi_revenue_pct
          : totalRev > 0
            ? ((r.revenue || 0) / totalRev) * 100
            : 0;
      const retNum =
        r.total_qty > 0
          ? ((r.total_return || 0) / r.total_qty) * 100
          : parseFloat(String(r.return_rate || "0").replace("%", "")) || 0;
      const procSec = Math.max(0, parseFloat(String(r.processing_time || "0")) || 0);

      return {
        ...r,
        id: `${r.sku_induk}-${r.nama_produk}-${r.nama_variasi ?? "induk"}-${idx}`,
        revenue_share_pct: sharePct,
        share_bar_pct: Math.max(4, Math.round(Math.sqrt(sharePct / maxShare) * 100)),
        return_rate_num: retNum,
        processing_seconds: procSec,
        demand_tier: classifyDemand(r.demand_status),
        process_tier: classifyProcess(r.processing_status),
      };
    });
  }, [rawRows]);

  const summary = useMemo(() => {
    const totalSkus = enrichedRows.length;
    const totalRevenue = enrichedRows.reduce((acc, r) => acc + (r.revenue || 0), 0);
    const totalUnits = enrichedRows.reduce((acc, r) => acc + (r.total_qty || 0), 0);
    const totalOrders = enrichedRows.reduce((acc, r) => acc + (r.total_order || 0), 0);
    const totalReturns = enrichedRows.reduce((acc, r) => acc + (r.total_return || 0), 0);
    const weightedReturnPct = totalUnits > 0 ? (totalReturns / totalUnits) * 100 : 0;

    let weightedProcSecSum = 0;
    let procOrderWeight = 0;
    const demandCounts: Record<DemandTier, number> = {
      BEST_SELLER: 0,
      HIGH_DEMAND: 0,
      GROWING: 0,
      LOW_DEMAND: 0,
    };
    const demandRevenue: Record<DemandTier, number> = {
      BEST_SELLER: 0,
      HIGH_DEMAND: 0,
      GROWING: 0,
      LOW_DEMAND: 0,
    };
    const processCounts: Record<ProcessTier, number> = {
      FAST: 0,
      NORMAL: 0,
      SLOW: 0,
    };

    for (const r of enrichedRows) {
      demandCounts[r.demand_tier] += 1;
      demandRevenue[r.demand_tier] += r.revenue || 0;
      processCounts[r.process_tier] += 1;
      if (r.processing_seconds > 0 && r.total_order > 0) {
        weightedProcSecSum += r.processing_seconds * r.total_order;
        procOrderWeight += r.total_order;
      }
    }

    const avgProcSec = procOrderWeight > 0 ? weightedProcSecSum / procOrderWeight : 0;
    const topDemandSkus = demandCounts.BEST_SELLER + demandCounts.HIGH_DEMAND;
    const topDemandRevShare =
      totalRevenue > 0
        ? ((demandRevenue.BEST_SELLER + demandRevenue.HIGH_DEMAND) / totalRevenue) * 100
        : 0;

    return {
      totalSkus,
      totalRevenue,
      totalUnits,
      totalOrders,
      totalReturns,
      weightedReturnPct,
      avgProcSec,
      demandCounts,
      demandRevenue,
      processCounts,
      topDemandSkus,
      topDemandRevShare,
    };
  }, [enrichedRows]);

  const filteredAndSorted = useMemo(() => {
    const q = search.trim().toLowerCase();
    const filtered = enrichedRows.filter((row) => {
      if (selectedDemand !== "ALL" && row.demand_tier !== selectedDemand) return false;
      if (selectedProcess !== "ALL" && row.process_tier !== selectedProcess) return false;
      if (!q) return true;
      return (
        row.nama_produk.toLowerCase().includes(q) ||
        (row.sku_induk || "").toLowerCase().includes(q) ||
        (row.nama_variasi || "").toLowerCase().includes(q)
      );
    });

    return [...filtered].sort((a, b) => {
      const dir = sortConfig.direction === "asc" ? 1 : -1;
      switch (sortConfig.key) {
        case "nama_produk":
          return a.nama_produk.localeCompare(b.nama_produk) * dir;
        case "nama_variasi":
          return (a.nama_variasi || "").localeCompare(b.nama_variasi || "") * dir;
        case "total_order":
          return (a.total_order - b.total_order) * dir;
        case "total_qty":
          return (a.total_qty - b.total_qty) * dir;
        case "revenue":
          return (a.revenue - b.revenue) * dir;
        case "revenue_share_pct":
          return (a.revenue_share_pct - b.revenue_share_pct) * dir;
        case "return_rate_num":
          return (a.return_rate_num - b.return_rate_num) * dir;
        case "processing_seconds":
          return (a.processing_seconds - b.processing_seconds) * dir;
        default:
          return 0;
      }
    });
  }, [enrichedRows, search, selectedDemand, selectedProcess, sortConfig]);

  const totalPages = Math.max(1, Math.ceil(filteredAndSorted.length / pageSize));
  const safePage = Math.min(page, totalPages);
  const paginatedRows = filteredAndSorted.slice((safePage - 1) * pageSize, safePage * pageSize);

  const toggleSort = (key: SortKey) => {
    setSortConfig((prev) => {
      if (prev.key === key) {
        return { key, direction: prev.direction === "asc" ? "desc" : "asc" };
      }
      const defaultAsc =
        key === "nama_produk" || key === "nama_variasi" || key === "processing_seconds";
      return { key, direction: defaultAsc ? "asc" : "desc" };
    });
    setPage(1);
  };

  const handleSwitchTab = (tab: PerformanceTab) => {
    setActiveTab(tab);
    setSelectedDemand("ALL");
    setSelectedProcess("ALL");
    setPage(1);
    if (typeof window !== "undefined") {
      const url = new URL(window.location.href);
      url.searchParams.set("tab", tab);
      window.history.replaceState({}, "", url.toString());
    }
  };

  const exportCSV = () => {
    if (!filteredAndSorted.length) return;
    const headers =
      activeTab === "variasi"
        ? [
            "Rank",
            "SKU Induk",
            "Nama Produk",
            "Variasi",
            "Total Pesanan",
            "Total Unit",
            "Revenue (IDR)",
            "Kontribusi Omzet (%)",
            "Unit Retur",
            "Rasio Retur (%)",
            "Status Demand",
            "Status Proses",
            "Waktu Proses",
          ]
        : [
            "Rank",
            "SKU Induk",
            "Nama Produk",
            "Total Pesanan",
            "Total Unit",
            "Revenue (IDR)",
            "Kontribusi Omzet (%)",
            "Unit Retur",
            "Rasio Retur (%)",
            "Status Demand",
            "Status Proses",
            "Waktu Proses",
          ];

    const lines = filteredAndSorted.map((r, i) => {
      const cells =
        activeTab === "variasi"
          ? [
              i + 1,
              r.sku_induk || "-",
              r.nama_produk,
              r.nama_variasi || "-",
              r.total_order,
              r.total_qty,
              Math.round(r.revenue),
              r.revenue_share_pct.toFixed(2),
              r.total_return,
              r.return_rate_num.toFixed(2),
              DEMAND_META[r.demand_tier].label,
              PROCESS_META[r.process_tier].label,
              formatProcessingDuration(r.processing_seconds),
            ]
          : [
              i + 1,
              r.sku_induk || "-",
              r.nama_produk,
              r.total_order,
              r.total_qty,
              Math.round(r.revenue),
              r.revenue_share_pct.toFixed(2),
              r.total_return,
              r.return_rate_num.toFixed(2),
              DEMAND_META[r.demand_tier].label,
              PROCESS_META[r.process_tier].label,
              formatProcessingDuration(r.processing_seconds),
            ];
      return cells.map((c) => `"${String(c).replace(/"/g, '""')}"`).join(",");
    });

    const csv = "\uFEFF" + headers.join(",") + "\n" + lines.join("\n");
    const blob = new Blob([csv], { type: "text/csv;charset=utf-8;" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `salespro_sku_performance_${activeTab}_${new Date().toISOString().slice(0, 10)}.csv`;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    URL.revokeObjectURL(url);
  };

  const renderSortIcon = (key: SortKey) => {
    if (sortConfig.key !== key) {
      return <ArrowUpDown className="h-3.5 w-3.5 text-slate-300" />;
    }
    return sortConfig.direction === "asc" ? (
      <ArrowUp className="h-3.5 w-3.5 text-[#007AFF]" />
    ) : (
      <ArrowDown className="h-3.5 w-3.5 text-[#007AFF]" />
    );
  };

  const hasActiveFilters = selectedDemand !== "ALL" || selectedProcess !== "ALL";

  return (
    <>
      <Topbar
        title="SKU Performance"
        subtitle="Analisis terpadu omzet, volume pesanan, kontribusi pendapatan, rasio retur, dan kecepatan pemrosesan untuk SKU Induk (Parent) maupun SKU Variasi (Variant)."
      />

      <div className="px-4 pt-5 pb-8 sm:px-7">
        <div className="space-y-5">
          {/* Top Mode Bar: Segmented Switcher (Parent SKU vs Variant SKU) + Export */}
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200/90 bg-white p-2.5 shadow-2xs">
            <div className="grid w-full grid-cols-2 items-center gap-1.5 rounded-xl bg-slate-100/90 p-1 sm:inline-flex sm:w-auto sm:flex-wrap [&>button]:justify-center">
              <button
                type="button"
                onClick={() => handleSwitchTab("induk")}
                className={`inline-flex items-center gap-2 rounded-lg px-4 py-2 text-[13px] font-semibold transition-all ${
                  activeTab === "induk"
                    ? "bg-white text-slate-900 shadow-xs ring-1 ring-slate-200/80"
                    : "text-slate-600 hover:text-slate-900"
                }`}
              >
                <Package className={`h-4 w-4 ${activeTab === "induk" ? "text-[#007AFF]" : "text-slate-400"}`} />
                <span>Parent SKU (Induk)</span>
                <span
                  className={`rounded-full px-2 py-0.5 text-[11px] font-bold tabular-nums ${
                    activeTab === "induk" ? "bg-[#007AFF]/10 text-[#007AFF]" : "bg-slate-200/80 text-slate-600"
                  }`}
                >
                  {indukRaw.length.toLocaleString("id-ID")}
                </span>
              </button>

              <button
                type="button"
                onClick={() => handleSwitchTab("variasi")}
                className={`inline-flex items-center gap-2 rounded-lg px-4 py-2 text-[13px] font-semibold transition-all ${
                  activeTab === "variasi"
                    ? "bg-white text-slate-900 shadow-xs ring-1 ring-slate-200/80"
                    : "text-slate-600 hover:text-slate-900"
                }`}
              >
                <Layers className={`h-4 w-4 ${activeTab === "variasi" ? "text-[#007AFF]" : "text-slate-400"}`} />
                <span>Variant SKU (Variasi)</span>
                <span
                  className={`rounded-full px-2 py-0.5 text-[11px] font-bold tabular-nums ${
                    activeTab === "variasi" ? "bg-[#007AFF]/10 text-[#007AFF]" : "bg-slate-200/80 text-slate-600"
                  }`}
                >
                  {variasiRaw.length.toLocaleString("id-ID")}
                </span>
              </button>
            </div>

            <div className="flex flex-wrap items-center gap-2.5">
              <span className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-medium text-slate-600">
                <Clock className="h-3.5 w-3.5 text-slate-400" />
                Avg SLA Proses:{" "}
                <strong className="font-semibold text-slate-800">
                  {formatProcessingDuration(summary.avgProcSec)}
                </strong>
              </span>

              <button
                type="button"
                onClick={exportCSV}
                disabled={loading || filteredAndSorted.length === 0}
                className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3.5 py-2 text-xs font-semibold text-slate-700 shadow-2xs transition hover:border-[#007AFF] hover:text-[#007AFF] disabled:cursor-not-allowed disabled:opacity-50"
              >
                <Download className="h-3.5 w-3.5" />
                Export CSV
              </button>
            </div>
          </div>

          {loading ? (
            <div className="space-y-4">
              <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 xl:grid-cols-4">
                {[1, 2, 3, 4].map((n) => (
                  <div key={n} className="h-28 animate-pulse rounded-2xl border border-slate-200 bg-white p-4" />
                ))}
              </div>
              <div className="h-96 animate-pulse rounded-2xl border border-slate-200 bg-white p-5" />
            </div>
          ) : error ? (
            <div className="rounded-2xl border border-rose-200 bg-rose-50 p-5 text-sm font-medium text-rose-700">
              {error}
            </div>
          ) : (
            <>
              {/* 4 Executive KPI Cards */}
              <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 xl:grid-cols-4">
                <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs">
                  <div className="flex items-start justify-between">
                    <div>
                      <p className="text-[11.5px] font-semibold tracking-wide text-slate-500 uppercase">
                        Total Pendapatan SKU
                      </p>
                      <p
                        className="mt-1.5 text-2xl font-extrabold tracking-tight text-slate-900 tabular-nums"
                        title={formatIDR(summary.totalRevenue)}
                      >
                        {formatIDRCompact(summary.totalRevenue)}
                      </p>
                    </div>
                    <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-emerald-50 text-emerald-600">
                      <Coins className="h-5 w-5" />
                    </div>
                  </div>
                  <p className="mt-2.5 truncate text-xs text-slate-500" title={formatIDR(summary.totalRevenue)}>
                    {formatIDR(summary.totalRevenue)} dari {summary.totalSkus.toLocaleString("id-ID")} SKU
                  </p>
                </div>

                <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs">
                  <div className="flex items-start justify-between">
                    <div>
                      <p className="text-[11.5px] font-semibold tracking-wide text-slate-500 uppercase">
                        Total Unit & Pesanan
                      </p>
                      <p className="mt-1.5 text-2xl font-extrabold tracking-tight text-slate-900 tabular-nums">
                        {summary.totalUnits.toLocaleString("id-ID")}
                        <span className="ml-1.5 text-sm font-semibold text-slate-400">unit</span>
                      </p>
                    </div>
                    <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-blue-50 text-[#007AFF]">
                      <Boxes className="h-5 w-5" />
                    </div>
                  </div>
                  <p className="mt-2.5 text-xs text-slate-500">
                    Terkirim dalam{" "}
                    <strong className="font-semibold text-slate-700">
                      {summary.totalOrders.toLocaleString("id-ID")} baris pesanan
                    </strong>
                  </p>
                </div>

                <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs">
                  <div className="flex items-start justify-between">
                    <div>
                      <p className="text-[11.5px] font-semibold tracking-wide text-slate-500 uppercase">
                        Best Seller & High Demand
                      </p>
                      <p className="mt-1.5 text-2xl font-extrabold tracking-tight text-[#007AFF] tabular-nums">
                        {summary.topDemandSkus.toLocaleString("id-ID")}
                        <span className="ml-1.5 text-sm font-semibold text-[#007AFF]/70">SKU</span>
                      </p>
                    </div>
                    <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-indigo-50 text-indigo-600">
                      <Flame className="h-5 w-5" />
                    </div>
                  </div>
                  <p className="mt-2.5 text-xs text-slate-500">
                    Menyumbang{" "}
                    <strong className="font-semibold text-emerald-600">
                      {summary.topDemandRevShare.toFixed(1)}%
                    </strong>{" "}
                    dari total omzet
                  </p>
                </div>

                <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs">
                  <div className="flex items-start justify-between">
                    <div>
                      <p className="text-[11.5px] font-semibold tracking-wide text-slate-500 uppercase">
                        Rasio Retur Tertimbang
                      </p>
                      <p
                        className={`mt-1.5 text-2xl font-extrabold tracking-tight tabular-nums ${
                          summary.weightedReturnPct > 3
                            ? "text-rose-600"
                            : summary.weightedReturnPct > 1
                              ? "text-amber-600"
                              : "text-emerald-600"
                        }`}
                      >
                        {summary.weightedReturnPct.toFixed(2)}%
                      </p>
                    </div>
                    <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-amber-50 text-amber-600">
                      <RotateCcw className="h-5 w-5" />
                    </div>
                  </div>
                  <p className="mt-2.5 text-xs text-slate-500">
                    {summary.totalReturns.toLocaleString("id-ID")} unit retur ·{" "}
                    <strong className="font-semibold text-slate-700">
                      {summary.processCounts.SLOW} SKU
                    </strong>{" "}
                    proses lambat (&gt;2 hari)
                  </p>
                </div>
              </div>

              {/* Interactive Demand & Processing SLA Filter Panel */}
              <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <h2 className="text-[13.5px] font-bold text-slate-900">
                      Segmentasi Demand & Kecepatan Pemrosesan ({activeTab === "induk" ? "SKU Induk" : "SKU Variasi"})
                    </h2>
                    <p className="text-xs text-slate-500">
                      Proporsi bar menunjukkan kontribusi omzet per kelas demand. Klik badge untuk menyaring tabel.
                    </p>
                  </div>
                  {hasActiveFilters && (
                    <button
                      type="button"
                      onClick={() => {
                        setSelectedDemand("ALL");
                        setSelectedProcess("ALL");
                        setPage(1);
                      }}
                      className="inline-flex items-center gap-1 rounded-lg bg-slate-100 px-2.5 py-1 text-xs font-semibold text-slate-600 hover:bg-slate-200 hover:text-slate-900"
                    >
                      <X className="h-3.5 w-3.5" />
                      Reset Semua Filter
                    </button>
                  )}
                </div>

                {/* Revenue Share Bar by Demand Tier */}
                {summary.totalRevenue > 0 && (
                  <div className="mt-3 flex h-2.5 w-full overflow-hidden rounded-full bg-slate-100">
                    {DEMAND_ORDER.map((tier) => {
                      const rev = summary.demandRevenue[tier];
                      if (rev <= 0) return null;
                      const pct = (rev / summary.totalRevenue) * 100;
                      return (
                        <button
                          key={tier}
                          type="button"
                          onClick={() => {
                            setSelectedDemand((prev) => (prev === tier ? "ALL" : tier));
                            setPage(1);
                          }}
                          title={`${DEMAND_META[tier].label}: ${formatIDR(rev)} (${pct.toFixed(1)}% omzet)`}
                          style={{
                            width: `${pct}%`,
                            backgroundColor: DEMAND_META[tier].barColor,
                            opacity: selectedDemand === "ALL" || selectedDemand === tier ? 1 : 0.25,
                          }}
                          className="h-full transition-opacity hover:opacity-90"
                        />
                      );
                    })}
                  </div>
                )}

                {/* Row 1: Demand Filter Chips */}
                <div className="mt-3.5 flex flex-wrap items-center gap-2">
                  <span className="mr-1 text-xs font-bold text-slate-500">Demand:</span>
                  <button
                    type="button"
                    onClick={() => {
                      setSelectedDemand("ALL");
                      setPage(1);
                    }}
                    className={`inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-xs font-semibold transition ${
                      selectedDemand === "ALL"
                        ? "border-slate-900 bg-slate-900 text-white shadow-2xs"
                        : "border-slate-200 bg-white text-slate-600 hover:bg-slate-50"
                    }`}
                  >
                    Semua
                    <span
                      className={`rounded-full px-1.5 py-0.2 text-[11px] font-bold tabular-nums ${
                        selectedDemand === "ALL" ? "bg-white/20 text-white" : "bg-slate-100 text-slate-700"
                      }`}
                    >
                      {summary.totalSkus}
                    </span>
                  </button>

                  {DEMAND_ORDER.map((tier) => {
                    const count = summary.demandCounts[tier];
                    const meta = DEMAND_META[tier];
                    const active = selectedDemand === tier;
                    return (
                      <button
                        key={tier}
                        type="button"
                        onClick={() => {
                          setSelectedDemand(active ? "ALL" : tier);
                          setPage(1);
                        }}
                        style={
                          active
                            ? {
                                backgroundColor: meta.badgeBg,
                                borderColor: meta.dotColor,
                                color: meta.badgeText,
                              }
                            : undefined
                        }
                        className={`inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-xs font-semibold transition ${
                          active
                            ? "ring-2 ring-offset-1"
                            : "border-slate-200 bg-white text-slate-700 hover:bg-slate-50"
                        }`}
                      >
                        <span className="h-2 w-2 rounded-full" style={{ backgroundColor: meta.dotColor }} />
                        <span>{meta.shortLabel}</span>
                        <span className="rounded-full bg-slate-100 px-1.5 py-0.2 text-[11px] font-bold text-slate-700 tabular-nums">
                          {count}
                        </span>
                      </button>
                    );
                  })}
                </div>

                {/* Row 2: Processing SLA Filter Chips */}
                <div className="mt-2.5 flex flex-wrap items-center gap-2 border-t border-slate-100 pt-2.5">
                  <span className="mr-1 text-xs font-bold text-slate-500">SLA Proses:</span>
                  <button
                    type="button"
                    onClick={() => {
                      setSelectedProcess("ALL");
                      setPage(1);
                    }}
                    className={`inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-xs font-semibold transition ${
                      selectedProcess === "ALL"
                        ? "border-slate-900 bg-slate-900 text-white shadow-2xs"
                        : "border-slate-200 bg-white text-slate-600 hover:bg-slate-50"
                    }`}
                  >
                    Semua SLA
                  </button>

                  {PROCESS_ORDER.map((pt) => {
                    const count = summary.processCounts[pt];
                    const meta = PROCESS_META[pt];
                    const active = selectedProcess === pt;
                    return (
                      <button
                        key={pt}
                        type="button"
                        onClick={() => {
                          setSelectedProcess(active ? "ALL" : pt);
                          setPage(1);
                        }}
                        style={
                          active
                            ? {
                                backgroundColor: meta.badgeBg,
                                borderColor: meta.dotColor,
                                color: meta.badgeText,
                              }
                            : undefined
                        }
                        className={`inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-xs font-semibold transition ${
                          active
                            ? "ring-2 ring-offset-1"
                            : "border-slate-200 bg-white text-slate-700 hover:bg-slate-50"
                        }`}
                      >
                        <span className="h-2 w-2 rounded-full" style={{ backgroundColor: meta.dotColor }} />
                        <span>{meta.label}</span>
                        <span className="rounded-full bg-slate-100 px-1.5 py-0.2 text-[11px] font-bold text-slate-700 tabular-nums">
                          {count}
                        </span>
                      </button>
                    );
                  })}
                </div>
              </div>

              {/* Main Data Table Card */}
              <div className="overflow-hidden rounded-2xl border border-slate-200/90 bg-white shadow-2xs">
                {/* Search & Controls Header */}
                <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-100 px-5 py-4">
                  <div>
                    <h3 className="text-sm font-bold text-slate-900">
                      Tabel Performa {activeTab === "induk" ? "Parent SKU (Induk)" : "Variant SKU (Variasi)"}
                      <span className="ml-2 rounded-lg bg-slate-100 px-2 py-0.5 text-xs font-bold text-slate-600 tabular-nums">
                        {filteredAndSorted.length.toLocaleString("id-ID")} item
                      </span>
                    </h3>
                    <p className="mt-0.5 text-xs text-slate-500">
                      Diurutkan berdasarkan kontribusi omzet, volume pesanan, rasio retur, dan durasi pemrosesan.
                    </p>
                  </div>

                  <div className="flex flex-wrap items-center gap-2.5">
                    <div className="relative">
                      <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-slate-400" />
                      <input
                        type="text"
                        value={search}
                        onChange={(e) => {
                          setSearch(e.target.value);
                          setPage(1);
                        }}
                        placeholder={
                          activeTab === "variasi"
                            ? "Cari SKU, produk, atau variasi..."
                            : "Cari SKU induk atau nama produk..."
                        }
                        className="h-9 w-64 rounded-xl border border-slate-200 bg-slate-50/70 pr-8 pl-9 text-xs text-slate-900 placeholder:text-slate-400 focus:border-[#007AFF] focus:bg-white focus:outline-none sm:w-72"
                      />
                      {search && (
                        <button
                          type="button"
                          onClick={() => {
                            setSearch("");
                            setPage(1);
                          }}
                          className="absolute top-1/2 right-2.5 -translate-y-1/2 text-slate-400 hover:text-slate-700"
                        >
                          <X className="h-3.5 w-3.5" />
                        </button>
                      )}
                    </div>

                    <select
                      aria-label="Jumlah baris per halaman"
                      value={pageSize}
                      onChange={(e) => {
                        setPageSize(Number(e.target.value));
                        setPage(1);
                      }}
                      className="h-9 rounded-xl border border-slate-200 bg-white px-2.5 text-xs font-semibold text-slate-700 focus:border-[#007AFF] focus:outline-none"
                    >
                      <option value={15}>15 / hal</option>
                      <option value={20}>20 / hal</option>
                      <option value={50}>50 / hal</option>
                      <option value={100}>100 / hal</option>
                    </select>
                  </div>
                </div>

                {/* Responsive Table */}
                <div className="overflow-x-auto">
                  <table className="stack-table w-full border-collapse text-left">
                    <thead>
                      <tr className="border-b border-slate-200/80 bg-slate-50/80 text-[11px] font-bold tracking-wider text-slate-500 uppercase">
                        <th className="w-12 px-4 py-3 text-center">#</th>
                        <th className="min-w-[260px] px-4 py-3">
                          <button
                            type="button"
                            onClick={() => toggleSort("nama_produk")}
                            className="inline-flex items-center gap-1.5 font-bold uppercase hover:text-slate-900"
                          >
                            <span>Produk & SKU</span>
                            {renderSortIcon("nama_produk")}
                          </button>
                        </th>
                        {activeTab === "variasi" && (
                          <th className="min-w-[155px] px-4 py-3">
                            <button
                              type="button"
                              onClick={() => toggleSort("nama_variasi")}
                              className="inline-flex items-center gap-1.5 font-bold uppercase hover:text-slate-900"
                            >
                              <span>Variasi</span>
                              {renderSortIcon("nama_variasi")}
                            </button>
                          </th>
                        )}
                        <th className="px-4 py-3 text-right">
                          <button
                            type="button"
                            onClick={() => toggleSort("total_qty")}
                            className="ml-auto inline-flex items-center gap-1.5 font-bold uppercase hover:text-slate-900"
                          >
                            <span>Qty & Order</span>
                            {renderSortIcon("total_qty")}
                          </button>
                        </th>
                        <th className="px-4 py-3 text-right">
                          <button
                            type="button"
                            onClick={() => toggleSort("revenue")}
                            className="ml-auto inline-flex items-center gap-1.5 font-bold uppercase hover:text-slate-900"
                          >
                            <span>Revenue</span>
                            {renderSortIcon("revenue")}
                          </button>
                        </th>
                        <th className="min-w-[155px] px-4 py-3">
                          <button
                            type="button"
                            onClick={() => toggleSort("revenue_share_pct")}
                            className="inline-flex items-center gap-1.5 font-bold uppercase hover:text-slate-900"
                          >
                            <span>Kontribusi</span>
                            {renderSortIcon("revenue_share_pct")}
                          </button>
                        </th>
                        <th className="px-4 py-3 text-right">
                          <button
                            type="button"
                            onClick={() => toggleSort("return_rate_num")}
                            className="ml-auto inline-flex items-center gap-1.5 font-bold uppercase hover:text-slate-900"
                          >
                            <span>Retur</span>
                            {renderSortIcon("return_rate_num")}
                          </button>
                        </th>
                        <th className="min-w-[165px] px-4 py-3">Demand</th>
                        <th className="min-w-[155px] px-4 py-3">
                          <button
                            type="button"
                            onClick={() => toggleSort("processing_seconds")}
                            className="inline-flex items-center gap-1.5 font-bold uppercase hover:text-slate-900"
                          >
                            <span>SLA Proses</span>
                            {renderSortIcon("processing_seconds")}
                          </button>
                        </th>
                      </tr>
                    </thead>

                    <tbody className="divide-y divide-slate-100 text-[13px]">
                      {paginatedRows.length === 0 ? (
                        <tr>
                          <td
                            colSpan={activeTab === "variasi" ? 9 : 8}
                            className="px-6 py-14 text-center text-sm text-slate-400"
                          >
                            Tidak ada SKU yang cocok dengan filter pencarian saat ini.
                          </td>
                        </tr>
                      ) : (
                        paginatedRows.map((row, idx) => {
                          const rank = (safePage - 1) * pageSize + idx + 1;
                          const dMeta = DEMAND_META[row.demand_tier];
                          const pMeta = PROCESS_META[row.process_tier];

                          return (
                            <tr key={row.id} className="transition-colors hover:bg-slate-50/90">
                              <td className="px-4 py-3.5 text-center text-xs font-semibold text-slate-400 tabular-nums">
                                {rank}
                              </td>

                              <td className="max-w-[350px] px-4 py-3.5">
                                <p
                                  className="line-clamp-2 leading-snug font-semibold text-slate-900"
                                  title={row.nama_produk}
                                >
                                  {row.nama_produk}
                                </p>
                                {row.sku_induk && (
                                  <span className="mt-1 inline-block rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[11px] font-medium text-slate-600">
                                    SKU: {row.sku_induk}
                                  </span>
                                )}
                              </td>

                              {activeTab === "variasi" && (
                                <td className="px-4 py-3.5">
                                  <span className="inline-flex max-w-[195px] truncate rounded-lg border border-indigo-100 bg-indigo-50/70 px-2.5 py-1 text-xs font-semibold text-indigo-700">
                                    {row.nama_variasi || "Default"}
                                  </span>
                                </td>
                              )}

                              <td className="px-4 py-3.5 text-right tabular-nums">
                                <div className="font-bold text-slate-900">
                                  {row.total_qty.toLocaleString("id-ID")}{" "}
                                  <span className="text-xs font-normal text-slate-400">unit</span>
                                </div>
                                <div className="text-[11px] text-slate-400">
                                  {row.total_order.toLocaleString("id-ID")} pesanan
                                </div>
                              </td>

                              <td className="px-4 py-3.5 text-right font-bold text-emerald-700 tabular-nums">
                                {formatIDR(row.revenue)}
                              </td>

                              <td className="px-4 py-3.5">
                                <div className="flex items-center gap-2">
                                  <div className="h-2 w-16 overflow-hidden rounded-full bg-slate-100">
                                    <div
                                      className="h-full rounded-full"
                                      style={{
                                        width: `${row.share_bar_pct}%`,
                                        backgroundColor: dMeta.barColor,
                                      }}
                                    />
                                  </div>
                                  <span className="text-xs font-bold text-slate-700 tabular-nums">
                                    {row.revenue_share_pct >= 0.1
                                      ? `${row.revenue_share_pct.toFixed(2)}%`
                                      : row.revenue_share_pct > 0
                                        ? "<0.1%"
                                        : "0%"}
                                  </span>
                                </div>
                              </td>

                              <td className="px-4 py-3.5 text-right tabular-nums">
                                <span
                                  className={`inline-flex items-center rounded-md px-2 py-0.5 text-xs font-bold ${
                                    row.return_rate_num > 5
                                      ? "bg-rose-50 text-rose-700"
                                      : row.return_rate_num > 0
                                        ? "bg-amber-50 text-amber-700"
                                        : "bg-emerald-50 text-emerald-700"
                                  }`}
                                >
                                  {row.return_rate_num.toFixed(2)}%
                                </span>
                                {row.total_return > 0 && (
                                  <div className="mt-0.5 text-[11px] text-slate-400">
                                    {row.total_return.toLocaleString("id-ID")} unit
                                  </div>
                                )}
                              </td>

                              <td className="px-4 py-3.5">
                                <span
                                  style={{
                                    backgroundColor: dMeta.badgeBg,
                                    color: dMeta.badgeText,
                                    borderColor: dMeta.badgeBorder,
                                  }}
                                  className="inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-[11.5px] font-bold"
                                >
                                  {row.demand_tier === "BEST_SELLER" && <Flame className="h-3 w-3" />}
                                  {row.demand_tier === "HIGH_DEMAND" && <Rocket className="h-3 w-3" />}
                                  {row.demand_tier === "GROWING" && <Sparkles className="h-3 w-3" />}
                                  {row.demand_tier === "LOW_DEMAND" && <TrendingDown className="h-3 w-3" />}
                                  {dMeta.label}
                                </span>
                              </td>

                              <td className="px-4 py-3.5">
                                <div className="flex flex-col items-start gap-0.5">
                                  <span
                                    style={{
                                      backgroundColor: pMeta.badgeBg,
                                      color: pMeta.badgeText,
                                      borderColor: pMeta.badgeBorder,
                                    }}
                                    className="inline-flex items-center gap-1 rounded-lg border px-2 py-0.5 text-[11px] font-bold"
                                  >
                                    {row.process_tier === "FAST" && <Zap className="h-3 w-3" />}
                                    {row.process_tier === "NORMAL" && <CheckCircle2 className="h-3 w-3" />}
                                    {row.process_tier === "SLOW" && <AlertTriangle className="h-3 w-3" />}
                                    {row.process_tier}
                                  </span>
                                  <span className="text-[11px] font-medium text-slate-500 tabular-nums">
                                    Avg {formatProcessingDuration(row.processing_seconds)}
                                  </span>
                                </div>
                              </td>
                            </tr>
                          );
                        })
                      )}
                    </tbody>
                  </table>
                </div>

                {/* Pagination Footer */}
                {filteredAndSorted.length > 0 && (
                  <div className="flex flex-wrap items-center justify-between gap-3 border-t border-slate-100 bg-slate-50/50 px-5 py-3.5">
                    <p className="text-xs text-slate-500">
                      Menampilkan{" "}
                      <strong className="font-semibold text-slate-800">
                        {((safePage - 1) * pageSize + 1).toLocaleString("id-ID")}–
                        {Math.min(safePage * pageSize, filteredAndSorted.length).toLocaleString("id-ID")}
                      </strong>{" "}
                      dari{" "}
                      <strong className="font-semibold text-slate-800">
                        {filteredAndSorted.length.toLocaleString("id-ID")}
                      </strong>{" "}
                      SKU
                    </p>

                    <div className="flex items-center gap-1.5">
                      <button
                        type="button"
                        onClick={() => setPage(1)}
                        disabled={safePage === 1}
                        className="h-8 rounded-lg border border-slate-200 bg-white px-2.5 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-40"
                      >
                        «
                      </button>
                      <button
                        type="button"
                        onClick={() => setPage((p) => Math.max(1, p - 1))}
                        disabled={safePage === 1}
                        className="h-8 rounded-lg border border-slate-200 bg-white px-3 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-40"
                      >
                        Prev
                      </button>
                      <span className="px-2.5 text-xs font-bold text-slate-800 tabular-nums">
                        Hal {safePage} / {totalPages}
                      </span>
                      <button
                        type="button"
                        onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                        disabled={safePage === totalPages}
                        className="h-8 rounded-lg border border-slate-200 bg-white px-3 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-40"
                      >
                        Next
                      </button>
                      <button
                        type="button"
                        onClick={() => setPage(totalPages)}
                        disabled={safePage === totalPages}
                        className="h-8 rounded-lg border border-slate-200 bg-white px-2.5 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-40"
                      >
                        »
                      </button>
                    </div>
                  </div>
                )}
              </div>
            </>
          )}
        </div>
      </div>
    </>
  );
}
