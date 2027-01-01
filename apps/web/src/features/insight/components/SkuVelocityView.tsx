"use client";

import {
  AlertTriangle,
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  Boxes,
  Clock,
  Download,
  Flame,
  Layers,
  Package,
  Rocket,
  Search,
  ShieldCheck,
  TrendingDown,
  TrendingUp,
  X,
} from "lucide-react";
import React, { useEffect, useMemo, useState } from "react";
import { useAuth } from "@/features/insight/auth-context";
import Topbar from "@/features/insight/components/Topbar";

export type VelocityTab = "induk" | "variasi";

type RawVelocityRow = {
  nama_produk: string;
  nama_variasi?: string;
  total_qty: number;
  avg_interval_hari: number;
  jumlah_interval: number;
  range_hari_global: number;
  velocity_score: number;
  kategori: string;
};

type TierKey = "HOT_SELLER" | "FAST_MOVING" | "STABLE" | "SLOW" | "DEAD_STOCK" | "LOW_DATA";

type EnrichedVelocityRow = RawVelocityRow & {
  id: string;
  daily_rate: number;
  tier: TierKey;
  tier_label: string;
  action_hint: string;
  speed_pct: number;
};

const TIER_META: Record<
  TierKey,
  {
    label: string;
    shortLabel: string;
    action: string;
    barColor: string;
    badgeBg: string;
    badgeText: string;
    badgeBorder: string;
    dotColor: string;
  }
> = {
  HOT_SELLER: {
    label: "Hot Seller",
    shortLabel: "Hot Seller",
    action: "Prioritas Restock & Jaga Buffer",
    barColor: "#10B981",
    badgeBg: "#ECFDF5",
    badgeText: "#047857",
    badgeBorder: "#A7F3D0",
    dotColor: "#10B981",
  },
  FAST_MOVING: {
    label: "Fast Moving",
    shortLabel: "Fast Moving",
    action: "Monitoring Stok Rutin",
    barColor: "#007AFF",
    badgeBg: "#EFF6FF",
    badgeText: "#1D4ED8",
    badgeBorder: "#BFDBFE",
    dotColor: "#007AFF",
  },
  STABLE: {
    label: "Stable",
    shortLabel: "Stable",
    action: "Pertahankan Harga & Konversi",
    barColor: "#0EA5E9",
    badgeBg: "#F0F9FF",
    badgeText: "#0369A1",
    badgeBorder: "#BAE6FD",
    dotColor: "#0EA5E9",
  },
  SLOW: {
    label: "Slow Moving",
    shortLabel: "Slow Moving",
    action: "Optimasi Promo / Bundling",
    barColor: "#F59E0B",
    badgeBg: "#FFFBEB",
    badgeText: "#B45309",
    badgeBorder: "#FDE68A",
    dotColor: "#F59E0B",
  },
  DEAD_STOCK: {
    label: "Dead Stock Warning",
    shortLabel: "Dead Stock",
    action: "Evaluasi Stok & Clearance",
    barColor: "#EF4444",
    badgeBg: "#FEF2F2",
    badgeText: "#B91C1C",
    badgeBorder: "#FECACA",
    dotColor: "#EF4444",
  },
  LOW_DATA: {
    label: "Low Data (<3 Order)",
    shortLabel: "Low Data",
    action: "Observasi Transaksi Baru",
    barColor: "#94A3B8",
    badgeBg: "#F8FAFC",
    badgeText: "#475569",
    badgeBorder: "#E2E8F0",
    dotColor: "#94A3B8",
  },
};

const TIER_ORDER: TierKey[] = [
  "HOT_SELLER",
  "FAST_MOVING",
  "STABLE",
  "SLOW",
  "DEAD_STOCK",
  "LOW_DATA",
];

function classifyTier(rawKategori: string): TierKey {
  const upper = (rawKategori || "").toUpperCase();
  if (upper.includes("HOT")) return "HOT_SELLER";
  if (upper.includes("FAST")) return "FAST_MOVING";
  if (upper.includes("STABLE") || upper.includes("NORMAL")) return "STABLE";
  if (upper.includes("SLOW")) return "SLOW";
  if (upper.includes("LOW DATA")) return "LOW_DATA";
  return "DEAD_STOCK";
}

function formatIntervalLabel(days: number): { primary: string; secondary: string } {
  if (!Number.isFinite(days) || days <= 0) {
    return { primary: "< 1 jam", secondary: "Order beruntun" };
  }
  if (days < 1) {
    const hours = days * 24;
    if (hours < 1) {
      const mins = Math.max(1, Math.round(hours * 60));
      return { primary: `${mins} menit`, secondary: `${days.toFixed(2)} hari` };
    }
    return { primary: `${hours.toFixed(1)} jam`, secondary: `${days.toFixed(2)} hari` };
  }
  return { primary: `${days.toFixed(2)} hari`, secondary: `~${Math.round(days * 24)} jam` };
}

function formatVelocityScore(score: number): string {
  if (!Number.isFinite(score) || score <= 0) return "0.000001";
  if (score < 0.01) return score.toFixed(6);
  if (score < 1) return score.toFixed(4);
  return score.toFixed(2);
}

type SortKey = "nama_produk" | "nama_variasi" | "total_qty" | "daily_rate" | "avg_interval_hari" | "velocity_score";

export default function SkuVelocityView({ initialTab = "induk" }: { initialTab?: VelocityTab }) {
  const { authFetch, storeId } = useAuth();
  const [activeTab, setActiveTab] = useState<VelocityTab>(initialTab);
  const [indukRaw, setIndukRaw] = useState<RawVelocityRow[]>([]);
  const [variasiRaw, setVariasiRaw] = useState<RawVelocityRow[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [search, setSearch] = useState("");
  const [selectedTier, setSelectedTier] = useState<TierKey | "ALL">("ALL");
  const [sortConfig, setSortConfig] = useState<{ key: SortKey; direction: "asc" | "desc" }>({
    key: "total_qty",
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
        if (!res.ok) throw new Error("Gagal memuat data SKU Velocity");
        const json = await res.json();
        if (cancelled) return;
        setIndukRaw(Array.isArray(json.moving_sales_induk) ? json.moving_sales_induk : []);
        setVariasiRaw(Array.isArray(json.moving_sales_variasi) ? json.moving_sales_variasi : []);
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

  const enrichedRows = useMemo<EnrichedVelocityRow[]>(() => {
    if (!rawRows.length) return [];
    const maxDaily = Math.max(
      0.01,
      ...rawRows.map((r) => {
        const days = Math.max(1, r.range_hari_global || 90);
        return (r.total_qty || 0) / days;
      }),
    );

    return rawRows.map((r, idx) => {
      const days = Math.max(1, r.range_hari_global || 90);
      const dailyRate = (r.total_qty || 0) / days;
      const tier = classifyTier(r.kategori);
      const meta = TIER_META[tier];
      // Logarithmic-smoothed visual meter so top sellers don't crush mid-tier bars to 1px
      const ratio = Math.min(1, Math.sqrt(dailyRate / maxDaily));
      return {
        ...r,
        id: `${r.nama_produk}-${r.nama_variasi ?? "induk"}-${idx}`,
        daily_rate: dailyRate,
        tier,
        tier_label: meta.label,
        action_hint: meta.action,
        speed_pct: Math.max(4, Math.round(ratio * 100)),
      };
    });
  }, [rawRows]);

  const summary = useMemo(() => {
    const totalSkus = enrichedRows.length;
    const totalUnits = enrichedRows.reduce((acc, r) => acc + (r.total_qty || 0), 0);
    const windowDays = Math.max(
      1,
      Math.round(enrichedRows.reduce((m, r) => Math.max(m, r.range_hari_global || 0), 0) || 90),
    );
    const totalDailyRate = enrichedRows.reduce((acc, r) => acc + r.daily_rate, 0);

    const tierCounts: Record<TierKey, number> = {
      HOT_SELLER: 0,
      FAST_MOVING: 0,
      STABLE: 0,
      SLOW: 0,
      DEAD_STOCK: 0,
      LOW_DATA: 0,
    };
    for (const r of enrichedRows) {
      tierCounts[r.tier] += 1;
    }

    const fastAndHot = tierCounts.HOT_SELLER + tierCounts.FAST_MOVING;
    const slowAndDead = tierCounts.SLOW + tierCounts.DEAD_STOCK;

    return {
      totalSkus,
      totalUnits,
      windowDays,
      totalDailyRate,
      tierCounts,
      fastAndHot,
      slowAndDead,
    };
  }, [enrichedRows]);

  const filteredAndSorted = useMemo(() => {
    const q = search.trim().toLowerCase();
    const filtered = enrichedRows.filter((row) => {
      if (selectedTier !== "ALL" && row.tier !== selectedTier) return false;
      if (!q) return true;
      return (
        row.nama_produk.toLowerCase().includes(q) ||
        (row.nama_variasi || "").toLowerCase().includes(q) ||
        row.tier_label.toLowerCase().includes(q)
      );
    });

    return [...filtered].sort((a, b) => {
      const dir = sortConfig.direction === "asc" ? 1 : -1;
      switch (sortConfig.key) {
        case "nama_produk":
          return a.nama_produk.localeCompare(b.nama_produk) * dir;
        case "nama_variasi":
          return (a.nama_variasi || "").localeCompare(b.nama_variasi || "") * dir;
        case "total_qty":
          return (a.total_qty - b.total_qty) * dir;
        case "daily_rate":
          return (a.daily_rate - b.daily_rate) * dir;
        case "avg_interval_hari":
          return (a.avg_interval_hari - b.avg_interval_hari) * dir;
        case "velocity_score":
          return (a.velocity_score - b.velocity_score) * dir;
        default:
          return 0;
      }
    });
  }, [enrichedRows, search, selectedTier, sortConfig]);

  const totalPages = Math.max(1, Math.ceil(filteredAndSorted.length / pageSize));
  const safePage = Math.min(page, totalPages);
  const paginatedRows = filteredAndSorted.slice((safePage - 1) * pageSize, safePage * pageSize);

  const toggleSort = (key: SortKey) => {
    setSortConfig((prev) => {
      if (prev.key === key) {
        return { key, direction: prev.direction === "asc" ? "desc" : "asc" };
      }
      const defaultAsc = key === "nama_produk" || key === "nama_variasi" || key === "avg_interval_hari" || key === "velocity_score";
      return { key, direction: defaultAsc ? "asc" : "desc" };
    });
    setPage(1);
  };

  const handleSwitchTab = (tab: VelocityTab) => {
    setActiveTab(tab);
    setSelectedTier("ALL");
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
        ? ["Rank", "Nama Produk", "Variasi", "Unit Terjual", "Unit/Hari", "Avg Jeda Order (Hari)", "Frekuensi Repeat", "Velocity Score", "Kategori", "Rekomendasi"]
        : ["Rank", "Nama Produk", "Unit Terjual", "Unit/Hari", "Avg Jeda Order (Hari)", "Frekuensi Repeat", "Velocity Score", "Kategori", "Rekomendasi"];

    const lines = filteredAndSorted.map((r, i) => {
      const cells =
        activeTab === "variasi"
          ? [
              i + 1,
              r.nama_produk,
              r.nama_variasi || "-",
              r.total_qty,
              r.daily_rate.toFixed(2),
              r.avg_interval_hari.toFixed(2),
              r.jumlah_interval,
              formatVelocityScore(r.velocity_score),
              r.tier_label,
              r.action_hint,
            ]
          : [
              i + 1,
              r.nama_produk,
              r.total_qty,
              r.daily_rate.toFixed(2),
              r.avg_interval_hari.toFixed(2),
              r.jumlah_interval,
              formatVelocityScore(r.velocity_score),
              r.tier_label,
              r.action_hint,
            ];
      return cells.map((c) => `"${String(c).replace(/"/g, '""')}"`).join(",");
    });

    const csv = "\uFEFF" + headers.join(",") + "\n" + lines.join("\n");
    const blob = new Blob([csv], { type: "text/csv;charset=utf-8;" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `salespro_sku_velocity_${activeTab}_${new Date().toISOString().slice(0, 10)}.csv`;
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

  return (
    <>
      <Topbar
        title="SKU Velocity"
        subtitle="Analisis terpadu kecepatan perputaran penjualan SKU Induk (Parent) dan SKU Variasi (Variant) untuk menjaga ketersediaan produk cepat laku dan mendeteksi stok lambat."
      />

      <div className="px-4 pt-5 pb-8 sm:px-7">
        <div className="space-y-5">
          {/* Top Mode Bar: Segmented Switcher (Parent SKU vs Variant SKU) + Window Badge + Export */}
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
                Rentang Observasi: <strong className="font-semibold text-slate-800">{summary.windowDays} Hari</strong>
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
                        {activeTab === "induk" ? "Total SKU Induk Aktif" : "Total SKU Variasi Aktif"}
                      </p>
                      <p className="mt-1.5 text-2xl font-extrabold tracking-tight text-slate-900 tabular-nums">
                        {summary.totalSkus.toLocaleString("id-ID")}
                        <span className="ml-1.5 text-sm font-semibold text-slate-400">SKU</span>
                      </p>
                    </div>
                    <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-blue-50 text-[#007AFF]">
                      {activeTab === "induk" ? <Package className="h-5 w-5" /> : <Layers className="h-5 w-5" />}
                    </div>
                  </div>
                  <p className="mt-2.5 text-xs text-slate-500">
                    Memiliki riwayat pesanan selesai dalam {summary.windowDays} hari terakhir
                  </p>
                </div>

                <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs">
                  <div className="flex items-start justify-between">
                    <div>
                      <p className="text-[11.5px] font-semibold tracking-wide text-slate-500 uppercase">
                        Volume & Laju Penjualan
                      </p>
                      <p className="mt-1.5 text-2xl font-extrabold tracking-tight text-slate-900 tabular-nums">
                        {summary.totalUnits.toLocaleString("id-ID")}
                        <span className="ml-1.5 text-sm font-semibold text-slate-400">unit</span>
                      </p>
                    </div>
                    <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-indigo-50 text-indigo-600">
                      <Boxes className="h-5 w-5" />
                    </div>
                  </div>
                  <p className="mt-2.5 text-xs text-slate-500">
                    Rata-rata kecepatan gabungan{" "}
                    <strong className="font-semibold text-slate-700">
                      {summary.totalDailyRate.toFixed(1)} unit/hari
                    </strong>
                  </p>
                </div>

                <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs">
                  <div className="flex items-start justify-between">
                    <div>
                      <p className="text-[11.5px] font-semibold tracking-wide text-slate-500 uppercase">
                        Hot & Fast Moving
                      </p>
                      <p className="mt-1.5 text-2xl font-extrabold tracking-tight text-emerald-600 tabular-nums">
                        {summary.fastAndHot.toLocaleString("id-ID")}
                        <span className="ml-1.5 text-sm font-semibold text-emerald-600/70">
                          SKU ({summary.totalSkus > 0 ? Math.round((summary.fastAndHot / summary.totalSkus) * 100) : 0}%)
                        </span>
                      </p>
                    </div>
                    <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-emerald-50 text-emerald-600">
                      <Flame className="h-5 w-5" />
                    </div>
                  </div>
                  <p className="mt-2.5 text-xs text-slate-500">
                    {summary.tierCounts.HOT_SELLER} Hot Seller · {summary.tierCounts.FAST_MOVING} Fast Moving (wajib jaga stok)
                  </p>
                </div>

                <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs">
                  <div className="flex items-start justify-between">
                    <div>
                      <p className="text-[11.5px] font-semibold tracking-wide text-slate-500 uppercase">
                        Slow & Dead Stock Warning
                      </p>
                      <p className="mt-1.5 text-2xl font-extrabold tracking-tight text-amber-600 tabular-nums">
                        {summary.slowAndDead.toLocaleString("id-ID")}
                        <span className="ml-1.5 text-sm font-semibold text-amber-600/70">
                          SKU ({summary.totalSkus > 0 ? Math.round((summary.slowAndDead / summary.totalSkus) * 100) : 0}%)
                        </span>
                      </p>
                    </div>
                    <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-amber-50 text-amber-600">
                      <AlertTriangle className="h-5 w-5" />
                    </div>
                  </div>
                  <p className="mt-2.5 text-xs text-slate-500">
                    {summary.tierCounts.SLOW} Slow · {summary.tierCounts.DEAD_STOCK} Dead Stock Warning (butuh evaluasi)
                  </p>
                </div>
              </div>

              {/* Velocity Distribution Bar + Interactive Tier Filter Chips */}
              <div className="rounded-2xl border border-slate-200/90 bg-white p-4 shadow-2xs">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <h2 className="text-[13.5px] font-bold text-slate-900">
                      Distribusi Kategori Kecepatan ({activeTab === "induk" ? "SKU Induk" : "SKU Variasi"})
                    </h2>
                    <p className="text-xs text-slate-500">
                      Klik salah satu segmen di bawah untuk memfilter daftar SKU berdasarkan klasifikasi perputaran.
                    </p>
                  </div>
                  {selectedTier !== "ALL" && (
                    <button
                      type="button"
                      onClick={() => {
                        setSelectedTier("ALL");
                        setPage(1);
                      }}
                      className="inline-flex items-center gap-1 rounded-lg bg-slate-100 px-2.5 py-1 text-xs font-semibold text-slate-600 hover:bg-slate-200 hover:text-slate-900"
                    >
                      <X className="h-3.5 w-3.5" />
                      Reset Filter
                    </button>
                  )}
                </div>

                {/* Stacked Bar */}
                {summary.totalSkus > 0 && (
                  <div className="mt-3 flex h-2.5 w-full overflow-hidden rounded-full bg-slate-100">
                    {TIER_ORDER.map((tier) => {
                      const count = summary.tierCounts[tier];
                      if (count === 0) return null;
                      const pct = (count / summary.totalSkus) * 100;
                      return (
                        <button
                          key={tier}
                          type="button"
                          onClick={() => {
                            setSelectedTier((prev) => (prev === tier ? "ALL" : tier));
                            setPage(1);
                          }}
                          title={`${TIER_META[tier].label}: ${count} SKU (${pct.toFixed(1)}%)`}
                          style={{
                            width: `${pct}%`,
                            backgroundColor: TIER_META[tier].barColor,
                            opacity: selectedTier === "ALL" || selectedTier === tier ? 1 : 0.25,
                          }}
                          className="h-full transition-opacity hover:opacity-90"
                        />
                      );
                    })}
                  </div>
                )}

                {/* Filter Chips */}
                <div className="mt-3.5 flex flex-wrap items-center gap-2">
                  <button
                    type="button"
                    onClick={() => {
                      setSelectedTier("ALL");
                      setPage(1);
                    }}
                    className={`inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-xs font-semibold transition ${
                      selectedTier === "ALL"
                        ? "border-slate-900 bg-slate-900 text-white shadow-2xs"
                        : "border-slate-200 bg-white text-slate-600 hover:bg-slate-50"
                    }`}
                  >
                    Semua
                    <span
                      className={`rounded-full px-1.5 py-0.2 text-[11px] font-bold tabular-nums ${
                        selectedTier === "ALL" ? "bg-white/20 text-white" : "bg-slate-100 text-slate-700"
                      }`}
                    >
                      {summary.totalSkus}
                    </span>
                  </button>

                  {TIER_ORDER.map((tier) => {
                    const count = summary.tierCounts[tier];
                    const meta = TIER_META[tier];
                    const active = selectedTier === tier;
                    return (
                      <button
                        key={tier}
                        type="button"
                        onClick={() => {
                          setSelectedTier(active ? "ALL" : tier);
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
                        <span
                          className="h-2 w-2 rounded-full"
                          style={{ backgroundColor: meta.dotColor }}
                        />
                        <span>{meta.shortLabel}</span>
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
                      Daftar Kecepatan {activeTab === "induk" ? "Parent SKU (Induk)" : "Variant SKU (Variasi)"}
                      <span className="ml-2 rounded-lg bg-slate-100 px-2 py-0.5 text-xs font-bold text-slate-600 tabular-nums">
                        {filteredAndSorted.length.toLocaleString("id-ID")} item
                      </span>
                    </h3>
                    <p className="mt-0.5 text-xs text-slate-500">
                      Klik judul kolom untuk mengurutkan berdasarkan volume unit, kecepatan harian, atau jeda antar-order.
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
                            ? "Cari nama produk atau variasi..."
                            : "Cari nama produk induk..."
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
                            <span>Nama Produk</span>
                            {renderSortIcon("nama_produk")}
                          </button>
                        </th>
                        {activeTab === "variasi" && (
                          <th className="min-w-[160px] px-4 py-3">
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
                            <span>Total Terjual</span>
                            {renderSortIcon("total_qty")}
                          </button>
                        </th>
                        <th className="px-4 py-3 text-right">
                          <button
                            type="button"
                            onClick={() => toggleSort("daily_rate")}
                            className="ml-auto inline-flex items-center gap-1.5 font-bold uppercase hover:text-slate-900"
                          >
                            <span>Laju Harian</span>
                            {renderSortIcon("daily_rate")}
                          </button>
                        </th>
                        <th className="px-4 py-3 text-right">
                          <button
                            type="button"
                            onClick={() => toggleSort("avg_interval_hari")}
                            className="ml-auto inline-flex items-center gap-1.5 font-bold uppercase hover:text-slate-900"
                          >
                            <span>Rata-rata Jeda Order</span>
                            {renderSortIcon("avg_interval_hari")}
                          </button>
                        </th>
                        <th className="min-w-[165px] px-4 py-3">
                          <button
                            type="button"
                            onClick={() => toggleSort("velocity_score")}
                            className="inline-flex items-center gap-1.5 font-bold uppercase hover:text-slate-900"
                            title="Semakin kecil skor jeda per unit, semakin cepat perputaran stok"
                          >
                            <span>Indeks Velocity</span>
                            {renderSortIcon("velocity_score")}
                          </button>
                        </th>
                        <th className="min-w-[190px] px-4 py-3">Status & Rekomendasi</th>
                      </tr>
                    </thead>

                    <tbody className="divide-y divide-slate-100 text-[13px]">
                      {paginatedRows.length === 0 ? (
                        <tr>
                          <td
                            colSpan={activeTab === "variasi" ? 8 : 7}
                            className="px-6 py-14 text-center text-sm text-slate-400"
                          >
                            Tidak ada SKU yang cocok dengan filter pencarian saat ini.
                          </td>
                        </tr>
                      ) : (
                        paginatedRows.map((row, idx) => {
                          const rank = (safePage - 1) * pageSize + idx + 1;
                          const meta = TIER_META[row.tier];
                          const intervalInfo = formatIntervalLabel(row.avg_interval_hari);

                          return (
                            <tr
                              key={row.id}
                              className="transition-colors hover:bg-slate-50/90"
                            >
                              <td className="px-4 py-3.5 text-center text-xs font-semibold text-slate-400 tabular-nums">
                                {rank}
                              </td>

                              <td className="max-w-[360px] px-4 py-3.5">
                                <p
                                  className="line-clamp-2 leading-snug font-semibold text-slate-900"
                                  title={row.nama_produk}
                                >
                                  {row.nama_produk}
                                </p>
                              </td>

                              {activeTab === "variasi" && (
                                <td className="px-4 py-3.5">
                                  <span className="inline-flex max-w-[200px] truncate rounded-lg border border-indigo-100 bg-indigo-50/70 px-2.5 py-1 text-xs font-semibold text-indigo-700">
                                    {row.nama_variasi || "Default"}
                                  </span>
                                </td>
                              )}

                              <td className="px-4 py-3.5 text-right tabular-nums">
                                <span className="font-bold text-slate-900">
                                  {row.total_qty.toLocaleString("id-ID")}
                                </span>
                                <span className="ml-1 text-xs text-slate-400">unit</span>
                              </td>

                              <td className="px-4 py-3.5 text-right tabular-nums">
                                <span className="font-bold text-[#007AFF]">
                                  {row.daily_rate >= 10
                                    ? row.daily_rate.toFixed(1)
                                    : row.daily_rate.toFixed(2)}
                                </span>
                                <span className="ml-1 text-xs text-slate-400">/hari</span>
                              </td>

                              <td className="px-4 py-3.5 text-right tabular-nums">
                                <div className="font-semibold text-slate-800">{intervalInfo.primary}</div>
                                <div className="text-[11px] text-slate-400">
                                  {row.jumlah_interval.toLocaleString("id-ID")}x repeat
                                </div>
                              </td>

                              <td className="px-4 py-3.5">
                                <div className="flex items-center gap-2.5">
                                  <div className="h-2 w-20 overflow-hidden rounded-full bg-slate-100">
                                    <div
                                      className="h-full rounded-full transition-all"
                                      style={{
                                        width: `${row.speed_pct}%`,
                                        backgroundColor: meta.barColor,
                                      }}
                                    />
                                  </div>
                                  <span
                                    className="font-mono text-[11.5px] font-semibold text-slate-600 tabular-nums"
                                    title="Skor rasio interval penjualan terhadap volume (semakin kecil semakin cepat)"
                                  >
                                    {formatVelocityScore(row.velocity_score)}
                                  </span>
                                </div>
                              </td>

                              <td className="px-4 py-3.5">
                                <div className="flex flex-col items-start gap-1">
                                  <span
                                    style={{
                                      backgroundColor: meta.badgeBg,
                                      color: meta.badgeText,
                                      borderColor: meta.badgeBorder,
                                    }}
                                    className="inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-0.5 text-[11.5px] font-bold"
                                  >
                                    {row.tier === "HOT_SELLER" && <Flame className="h-3 w-3" />}
                                    {row.tier === "FAST_MOVING" && <Rocket className="h-3 w-3" />}
                                    {row.tier === "STABLE" && <ShieldCheck className="h-3 w-3" />}
                                    {row.tier === "SLOW" && <TrendingDown className="h-3 w-3" />}
                                    {row.tier === "DEAD_STOCK" && <AlertTriangle className="h-3 w-3" />}
                                    {row.tier === "LOW_DATA" && <TrendingUp className="h-3 w-3" />}
                                    {meta.label}
                                  </span>
                                  <span className="text-[11px] text-slate-500">{row.action_hint}</span>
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
