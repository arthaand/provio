"use client";

import React, { useEffect, useMemo, useState } from 'react';
import {
  Activity,
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  ChevronLeft,
  ChevronRight,
  Download,
  Loader2,
  Search,
  TrendingDown,
  X,
} from 'lucide-react';
import { useAuth } from '@/features/insight/auth-context';
import Topbar from '@/features/insight/components/Topbar';

export type RiskTrendDropTab = 'sales-trend' | 'revenue-drop';

type SalesTrendRow = {
  nama_produk: string;
  nama_variasi?: string;
  sku?: string;
  q1: number;
  q2: number;
  q3: number;
  q4: number;
  q5: number;
  growth_pct: number;
  risk_status: string;
};

type RevenueDropRow = {
  nama_produk: string;
  nama_variasi?: string;
  total_revenue: number;
  revenue_rank_pct: number;
  decline_pct: number;
  risk_level: string;
};

type SortDirection = 'asc' | 'desc';
type RevenueRiskFilter = 'all' | 'critical' | 'high_risk' | 'warning' | 'low_risk';

const ITEMS_PER_PAGE = 10;

function Sparkline({ data }: { data: number[] }) {
  const width = 108;
  const height = 28;
  const padding = 4;
  const max = Math.max(...data, 0);
  const min = Math.min(...data, 0);
  const range = max - min || 1;
  const step = data.length > 1 ? (width - 2 * padding) / (data.length - 1) : 0;

  const points = data
    .map((val, i) => {
      const x = padding + i * step;
      const y = padding + (height - 2 * padding) - ((val - min) / range) * (height - 2 * padding);
      return `${x},${y}`;
    })
    .join(' ');

  const last = data[data.length - 1] ?? 0;
  const prev = data[data.length - 2] ?? 0;
  const color = last >= prev ? '#10b981' : '#e11d48';

  return (
    <svg width={width} height={height} className="inline-block overflow-visible" aria-hidden="true">
      <polyline
        fill="none"
        stroke={color}
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
        points={points}
      />
      {data.map((val, i) => {
        const x = padding + i * step;
        const y = padding + (height - 2 * padding) - ((val - min) / range) * (height - 2 * padding);
        return (
          <circle
            key={i}
            cx={x}
            cy={y}
            r={i === data.length - 1 ? 3 : 2.5}
            fill={i === data.length - 1 ? color : '#ffffff'}
            stroke={color}
            strokeWidth="1.75"
          />
        );
      })}
    </svg>
  );
}

function escapeCsv(value: string | number): string {
  const text = String(value ?? '');
  if (/[",\n\r]/.test(text)) return `"${text.replace(/"/g, '""')}"`;
  return text;
}

function getRevenueRiskKey(level: string): Exclude<RevenueRiskFilter, 'all'> {
  const r = (level || '').toUpperCase();
  if (r.includes('CRITICAL') || r.includes('🟥')) return 'critical';
  if (r.includes('HIGH RISK') || r.includes('🟧')) return 'high_risk';
  if (r.includes('WARNING') || r.includes('🟨')) return 'warning';
  return 'low_risk';
}

const REVENUE_RISK_META: Record<
  Exclude<RevenueRiskFilter, 'all'>,
  { label: string; badgeClass: string; dotClass: string }
> = {
  critical: {
    label: 'Critical',
    badgeClass: 'bg-rose-50 text-rose-700 border-rose-200/80',
    dotClass: 'bg-rose-500',
  },
  high_risk: {
    label: 'High Risk',
    badgeClass: 'bg-orange-50 text-orange-700 border-orange-200/80',
    dotClass: 'bg-orange-500',
  },
  warning: {
    label: 'Warning',
    badgeClass: 'bg-amber-50 text-amber-700 border-amber-200/80',
    dotClass: 'bg-amber-500',
  },
  low_risk: {
    label: 'Low Risk',
    badgeClass: 'bg-emerald-50 text-emerald-700 border-emerald-200/80',
    dotClass: 'bg-emerald-500',
  },
};

function getTrendBadgeClass(status: string): string {
  if (status.includes('🚀') || status.includes('🔥') || status.includes('REBOUND') || status.includes('🔄')) {
    return 'bg-emerald-50 text-emerald-700 border-emerald-200/80';
  }
  if (status.includes('📉') || status.includes('⚠️') || status.includes('TURUN') || status.includes('MENURUN')) {
    return 'bg-rose-50 text-rose-700 border-rose-200/80';
  }
  return 'bg-slate-50 text-slate-600 border-slate-200/80';
}

function aggregateByProduct(rawData: SalesTrendRow[]): SalesTrendRow[] {
  const map = new Map<string, SalesTrendRow>();
  for (const item of rawData) {
    const key = item.nama_produk || '';
    if (!map.has(key)) {
      map.set(key, {
        nama_produk: item.nama_produk,
        sku: 'Aggregated View',
        nama_variasi: '',
        q1: 0,
        q2: 0,
        q3: 0,
        q4: 0,
        q5: 0,
        growth_pct: 0,
        risk_status: '🔍 ANALYZED',
      });
    }
    const agg = map.get(key)!;
    agg.q1 += Number(item.q1 || 0);
    agg.q2 += Number(item.q2 || 0);
    agg.q3 += Number(item.q3 || 0);
    agg.q4 += Number(item.q4 || 0);
    agg.q5 += Number(item.q5 || 0);
  }

  return Array.from(map.values()).map((item) => {
    const { q1, q2, q3, q4, q5 } = item;
    const growth_pct = q4 > 0 ? Number((((q5 - q4) / q4) * 100).toFixed(2)) : 0;
    let risk_status = '🔍 ANALYZED';
    if (q1 === 0 && q2 === 0 && q3 === 0 && q4 === 0 && q5 > 0) risk_status = '🚀 NEW SPIKE';
    else if (q1 === 0 && q2 === 0) risk_status = '🆕 NEW PRODUCT';
    else if (q5 > q4 && q4 > q3 && q3 > q2) risk_status = '🔥 STRONG UP TREND';
    else if (q5 > q4 * 1.5) risk_status = '🚀 ACCELERATING';
    else if (q4 < q3 && q5 > q4) risk_status = '🔄 REBOUND';
    else if (q5 < q4 && q4 >= q3) risk_status = '⚠️ TREND MENURUN';
    else if (q5 < q4 && q4 < q3) risk_status = '📉 PENJUALAN TURUN';
    else if (Math.abs(q5 - q4) <= q4 * 0.1 && Math.abs(q4 - q3) <= q3 * 0.1) risk_status = '⚖️ STABLE DEMAND';
    return { ...item, growth_pct, risk_status };
  });
}

export default function RiskTrendDropView({ initialTab }: { initialTab: RiskTrendDropTab }) {
  const { authFetch } = useAuth();
  const [activeTab, setActiveTab] = useState<RiskTrendDropTab>(initialTab);

  // Sales Trend state
  const [trendData, setTrendData] = useState<SalesTrendRow[]>([]);
  const [trendLoading, setTrendLoading] = useState(true);
  const [trendSearch, setTrendSearch] = useState('');
  const [trendView, setTrendView] = useState<'product' | 'variation'>('product');
  const [trendSort, setTrendSort] = useState<{ key: keyof SalesTrendRow; direction: SortDirection }>({
    key: 'growth_pct',
    direction: 'desc',
  });
  const [trendPage, setTrendPage] = useState(1);

  // Revenue Drop state
  const [dropData, setDropData] = useState<RevenueDropRow[]>([]);
  const [dropLoading, setDropLoading] = useState(true);
  const [dropSearch, setDropSearch] = useState('');
  const [dropRiskFilter, setDropRiskFilter] = useState<RevenueRiskFilter>('all');
  const [dropSort, setDropSort] = useState<{ key: keyof RevenueDropRow; direction: SortDirection }>({
    key: 'total_revenue',
    direction: 'desc',
  });
  const [dropPage, setDropPage] = useState(1);

  const [isExporting, setIsExporting] = useState(false);

  // Keep active tab synced with URL without forcing a full remount/refetch
  const switchTab = (next: RiskTrendDropTab) => {
    setActiveTab(next);
    if (typeof window !== 'undefined') {
      const targetPath =
        next === 'sales-trend'
          ? '/insight/riskguard/sales-trend'
          : '/insight/riskguard/revenue-drop';
      if (window.location.pathname !== targetPath) {
        window.history.replaceState(null, '', targetPath);
      }
    }
  };

  useEffect(() => {
    // Load Sales Trend (cache first)
    const trendCache = sessionStorage.getItem('provio_riskguard_sales_trend_cache');
    if (trendCache) {
      try {
        const parsed = JSON.parse(trendCache);
        if (Array.isArray(parsed)) {
          setTrendData(parsed);
          setTrendLoading(false);
        }
      } catch {
        /* ignore */
      }
    }
    authFetch('/api/v1/insight/riskguard/sales-trend')
      .then((res) => res.json())
      .then((json) => {
        const fresh = Array.isArray(json) ? json : [];
        setTrendData(fresh);
        try {
          sessionStorage.setItem('provio_riskguard_sales_trend_cache', JSON.stringify(fresh));
        } catch {
          /* ignore */
        }
      })
      .catch((err) => console.error(err))
      .finally(() => setTrendLoading(false));

    // Load Revenue Drop (cache first)
    const dropCache = sessionStorage.getItem('provio_riskguard_revenue_drop_cache');
    if (dropCache) {
      try {
        const parsed = JSON.parse(dropCache);
        if (Array.isArray(parsed)) {
          setDropData(parsed);
          setDropLoading(false);
        }
      } catch {
        /* ignore */
      }
    }
    authFetch('/api/v1/insight/riskguard/revenue-drop')
      .then((res) => res.json())
      .then((json) => {
        const fresh = Array.isArray(json) ? json : [];
        setDropData(fresh);
        try {
          sessionStorage.setItem('provio_riskguard_revenue_drop_cache', JSON.stringify(fresh));
        } catch {
          /* ignore */
        }
      })
      .catch((err) => console.error(err))
      .finally(() => setDropLoading(false));
  }, [authFetch]);

  // Derived Sales Trend rows
  const trendDisplay = useMemo(
    () => (trendView === 'product' ? aggregateByProduct(trendData) : trendData),
    [trendData, trendView],
  );

  const trendFiltered = useMemo(() => {
    const q = trendSearch.trim().toLowerCase();
    const factor = trendSort.direction === 'asc' ? 1 : -1;
    return [...trendDisplay]
      .filter((d) => {
        if (!q) return true;
        return (
          (d.nama_produk || '').toLowerCase().includes(q) ||
          (d.sku || '').toLowerCase().includes(q) ||
          (d.nama_variasi || '').toLowerCase().includes(q)
        );
      })
      .sort((a, b) => {
        const av = a[trendSort.key] ?? '';
        const bv = b[trendSort.key] ?? '';
        if (typeof av === 'number' && typeof bv === 'number') return (av - bv) * factor;
        return String(av).localeCompare(String(bv), 'id') * factor;
      });
  }, [trendDisplay, trendSearch, trendSort]);

  const trendTotalPages = Math.max(1, Math.ceil(trendFiltered.length / ITEMS_PER_PAGE));
  const safeTrendPage = Math.min(trendPage, trendTotalPages);
  const trendStartIdx = (safeTrendPage - 1) * ITEMS_PER_PAGE;
  const trendPageItems = trendFiltered.slice(trendStartIdx, trendStartIdx + ITEMS_PER_PAGE);

  // Derived Revenue Drop rows & counts
  const dropCounts = useMemo(() => {
    const acc = { all: dropData.length, critical: 0, high_risk: 0, warning: 0, low_risk: 0 };
    for (const item of dropData) {
      acc[getRevenueRiskKey(item.risk_level)] += 1;
    }
    return acc;
  }, [dropData]);

  const dropFiltered = useMemo(() => {
    const q = dropSearch.trim().toLowerCase();
    const factor = dropSort.direction === 'asc' ? 1 : -1;
    return [...dropData]
      .filter((d) => {
        if (dropRiskFilter !== 'all' && getRevenueRiskKey(d.risk_level) !== dropRiskFilter) {
          return false;
        }
        if (!q) return true;
        return (
          (d.nama_produk || '').toLowerCase().includes(q) ||
          (d.nama_variasi || '').toLowerCase().includes(q)
        );
      })
      .sort((a, b) => {
        const av = a[dropSort.key] ?? '';
        const bv = b[dropSort.key] ?? '';
        if (typeof av === 'number' && typeof bv === 'number') return (av - bv) * factor;
        return String(av).localeCompare(String(bv), 'id') * factor;
      });
  }, [dropData, dropRiskFilter, dropSearch, dropSort]);

  const dropTotalPages = Math.max(1, Math.ceil(dropFiltered.length / ITEMS_PER_PAGE));
  const safeDropPage = Math.min(dropPage, dropTotalPages);
  const dropStartIdx = (safeDropPage - 1) * ITEMS_PER_PAGE;
  const dropPageItems = dropFiltered.slice(dropStartIdx, dropStartIdx + ITEMS_PER_PAGE);

  const toggleTrendSort = (key: keyof SalesTrendRow) => {
    setTrendSort((prev) => ({
      key,
      direction: prev.key === key && prev.direction === 'desc' ? 'asc' : 'desc',
    }));
    setTrendPage(1);
  };

  const toggleDropSort = (key: keyof RevenueDropRow) => {
    setDropSort((prev) => ({
      key,
      direction: prev.key === key && prev.direction === 'desc' ? 'asc' : 'desc',
    }));
    setDropPage(1);
  };

  const renderSortIcon = (active: boolean, direction: SortDirection) => {
    if (!active) {
      return <ArrowUpDown className="h-3.5 w-3.5 text-slate-300 group-hover:text-slate-500 transition-colors" />;
    }
    return direction === 'asc' ? (
      <ArrowUp className="h-3.5 w-3.5 text-blue-600" />
    ) : (
      <ArrowDown className="h-3.5 w-3.5 text-blue-600" />
    );
  };

  const handleExportCSV = () => {
    if (isExporting) return;
    setIsExporting(true);
    try {
      const dateStr = new Date().toISOString().split('T')[0];
      let csv = '';
      let filename = '';

      if (activeTab === 'sales-trend') {
        if (!trendFiltered.length) return;
        const headers = ['Produk', 'Variasi', 'SKU', 'Q1', 'Q2', 'Q3', 'Q4', 'Q5', 'Growth %', 'Status'];
        const rows = trendFiltered.map((item) =>
          [
            escapeCsv(item.nama_produk),
            escapeCsv(item.nama_variasi || ''),
            escapeCsv(item.sku || ''),
            item.q1,
            item.q2,
            item.q3,
            item.q4,
            item.q5,
            item.growth_pct,
            escapeCsv(item.risk_status),
          ].join(','),
        );
        csv = [headers.join(','), ...rows].join('\n');
        filename = `risk_sales_trend_${dateStr}.csv`;
      } else {
        if (!dropFiltered.length) return;
        const headers = ['Produk', 'Variasi', 'Total Revenue', 'Revenue Rank %', 'Decline %', 'Risk Level'];
        const rows = dropFiltered.map((item) =>
          [
            escapeCsv(item.nama_produk),
            escapeCsv(item.nama_variasi || ''),
            item.total_revenue,
            item.revenue_rank_pct,
            item.decline_pct,
            escapeCsv(REVENUE_RISK_META[getRevenueRiskKey(item.risk_level)].label),
          ].join(','),
        );
        csv = [headers.join(','), ...rows].join('\n');
        filename = `risk_revenue_drop_${dateStr}.csv`;
      }

      const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' });
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.setAttribute('download', filename);
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      URL.revokeObjectURL(url);
    } finally {
      setIsExporting(false);
    }
  };

  const canExport =
    activeTab === 'sales-trend'
      ? !trendLoading && trendFiltered.length > 0
      : !dropLoading && dropFiltered.length > 0;

  return (
    <>
      <Topbar
        title="Sales Trend & Revenue Drop"
        subtitle="Pantau perubahan momentum penjualan per kuintil dan deteksi produk unggulan yang mengalami penurunan omset."
      >
        <button
          type="button"
          onClick={handleExportCSV}
          disabled={!canExport || isExporting}
          className="pv-topbar-btn"
        >
          {isExporting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Download className="h-3.5 w-3.5" />}
          <span>{isExporting ? 'Menyimpan...' : 'Ekspor CSV'}</span>
        </button>
      </Topbar>

      <div className="space-y-4">
        {/* Primary Module Tabs */}
        <div
          role="tablist"
          aria-label="Analisis Risiko Tren dan Omset"
          className="inline-flex flex-wrap items-center gap-1 rounded-xl border border-slate-200 bg-slate-100/90 p-1"
        >
          <button
            type="button"
            role="tab"
            aria-selected={activeTab === 'sales-trend'}
            onClick={() => switchTab('sales-trend')}
            className={`inline-flex items-center gap-2 rounded-lg px-3.5 py-2 text-[13px] font-semibold transition-all cursor-pointer ${
              activeTab === 'sales-trend'
                ? 'bg-white text-slate-900 shadow-xs'
                : 'text-slate-600 hover:text-slate-900'
            }`}
          >
            <Activity className={`h-4 w-4 ${activeTab === 'sales-trend' ? 'text-blue-600' : 'text-slate-400'}`} />
            <span>Sales Trend Risk</span>
            <span
              className={`rounded-full px-1.5 py-0.5 text-[10.5px] font-bold tabular-nums ${
                activeTab === 'sales-trend' ? 'bg-blue-50 text-blue-700' : 'bg-slate-200/70 text-slate-500'
              }`}
            >
              {trendLoading ? '–' : trendDisplay.length.toLocaleString('id-ID')}
            </span>
          </button>

          <button
            type="button"
            role="tab"
            aria-selected={activeTab === 'revenue-drop'}
            onClick={() => switchTab('revenue-drop')}
            className={`inline-flex items-center gap-2 rounded-lg px-3.5 py-2 text-[13px] font-semibold transition-all cursor-pointer ${
              activeTab === 'revenue-drop'
                ? 'bg-white text-slate-900 shadow-xs'
                : 'text-slate-600 hover:text-slate-900'
            }`}
          >
            <TrendingDown className={`h-4 w-4 ${activeTab === 'revenue-drop' ? 'text-rose-600' : 'text-slate-400'}`} />
            <span>Revenue Drop Risk</span>
            <span
              className={`rounded-full px-1.5 py-0.5 text-[10.5px] font-bold tabular-nums ${
                activeTab === 'revenue-drop' ? 'bg-rose-50 text-rose-700' : 'bg-slate-200/70 text-slate-500'
              }`}
            >
              {dropLoading ? '–' : dropData.length.toLocaleString('id-ID')}
            </span>
          </button>
        </div>

        {/* Active Tab Card */}
        {activeTab === 'sales-trend' ? (
          <div className="bg-white rounded-2xl border border-slate-200/80 shadow-xs overflow-hidden">
            {/* Toolbar */}
            <div className="px-5 py-4 border-b border-slate-100 flex flex-col lg:flex-row lg:items-center lg:justify-between gap-3">
              <div className="flex flex-col sm:flex-row sm:items-center gap-3">
                <div className="inline-flex items-center rounded-xl bg-slate-100/80 border border-slate-200/60 p-1 self-start">
                  <button
                    type="button"
                    onClick={() => {
                      setTrendView('product');
                      setTrendPage(1);
                    }}
                    className={`rounded-lg px-3 py-1.5 text-[12px] font-semibold transition-all cursor-pointer ${
                      trendView === 'product'
                        ? 'bg-white text-slate-900 shadow-xs'
                        : 'text-slate-500 hover:text-slate-800'
                    }`}
                  >
                    Nama Produk
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setTrendView('variation');
                      setTrendPage(1);
                    }}
                    className={`rounded-lg px-3 py-1.5 text-[12px] font-semibold transition-all cursor-pointer ${
                      trendView === 'variation'
                        ? 'bg-white text-slate-900 shadow-xs'
                        : 'text-slate-500 hover:text-slate-800'
                    }`}
                  >
                    Nama Variasi
                  </button>
                </div>

                <div className="relative w-full sm:w-72">
                  <Search className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-slate-400" />
                  <input
                    type="text"
                    placeholder="Cari SKU atau nama produk..."
                    value={trendSearch}
                    onChange={(e) => {
                      setTrendSearch(e.target.value);
                      setTrendPage(1);
                    }}
                    className="w-full h-9 pl-9 pr-8 text-[13px] text-slate-800 placeholder:text-slate-400 bg-slate-50/70 border border-slate-200 rounded-xl focus:outline-none focus:bg-white focus:border-blue-500 focus:ring-2 focus:ring-blue-500/15 transition-all"
                  />
                  {trendSearch && (
                    <button
                      type="button"
                      aria-label="Hapus pencarian"
                      onClick={() => {
                        setTrendSearch('');
                        setTrendPage(1);
                      }}
                      className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600 p-0.5 rounded cursor-pointer"
                    >
                      <X className="h-3.5 w-3.5" />
                    </button>
                  )}
                </div>
              </div>

              <div className="text-[12px] text-slate-500 tabular-nums">
                {trendLoading
                  ? 'Memuat data...'
                  : trendFiltered.length === 0
                    ? '0 produk'
                    : `Menampilkan ${trendStartIdx + 1}–${Math.min(trendStartIdx + ITEMS_PER_PAGE, trendFiltered.length)} dari ${trendFiltered.length.toLocaleString('id-ID')} entri`}
              </div>
            </div>

            <div className="overflow-x-auto">
              <table className="stack-table w-full border-collapse text-left">
                <thead>
                  <tr className="bg-slate-50/80 border-b border-slate-200/80">
                    <th className="py-3 pl-5 pr-3 text-[11px] font-semibold uppercase tracking-wider text-slate-500">
                      <button
                        type="button"
                        onClick={() => toggleTrendSort('nama_produk')}
                        className="group inline-flex items-center gap-1.5 hover:text-slate-800 cursor-pointer"
                      >
                        <span>Produk &amp; SKU</span>
                        {renderSortIcon(trendSort.key === 'nama_produk', trendSort.direction)}
                      </button>
                    </th>
                    {(['q1', 'q2', 'q3', 'q4', 'q5'] as const).map((qKey) => (
                      <th
                        key={qKey}
                        className="py-3 px-2.5 text-[11px] font-semibold uppercase tracking-wider text-slate-500 text-right whitespace-nowrap"
                      >
                        <button
                          type="button"
                          onClick={() => toggleTrendSort(qKey)}
                          className="group inline-flex items-center gap-1 hover:text-slate-800 cursor-pointer"
                        >
                          <span>{qKey.toUpperCase()}</span>
                          {renderSortIcon(trendSort.key === qKey, trendSort.direction)}
                        </button>
                      </th>
                    ))}
                    <th className="py-3 px-3 text-[11px] font-semibold uppercase tracking-wider text-slate-500 text-center whitespace-nowrap">
                      Trend Velocity
                    </th>
                    <th className="py-3 px-3 text-[11px] font-semibold uppercase tracking-wider text-slate-500 text-right whitespace-nowrap">
                      <button
                        type="button"
                        onClick={() => toggleTrendSort('growth_pct')}
                        className="group inline-flex items-center gap-1 hover:text-slate-800 cursor-pointer"
                      >
                        <span>Growth</span>
                        {renderSortIcon(trendSort.key === 'growth_pct', trendSort.direction)}
                      </button>
                    </th>
                    <th className="py-3 pl-3 pr-5 text-[11px] font-semibold uppercase tracking-wider text-slate-500 text-center whitespace-nowrap">
                      <button
                        type="button"
                        onClick={() => toggleTrendSort('risk_status')}
                        className="group inline-flex items-center gap-1 hover:text-slate-800 cursor-pointer"
                      >
                        <span>Status</span>
                        {renderSortIcon(trendSort.key === 'risk_status', trendSort.direction)}
                      </button>
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {trendLoading ? (
                    Array.from({ length: 6 }).map((_, idx) => (
                      <tr key={idx}>
                        <td className="py-4 pl-5 pr-3">
                          <div className="h-4 w-52 rounded bg-slate-100 animate-pulse mb-2" />
                          <div className="h-3 w-28 rounded bg-slate-100 animate-pulse" />
                        </td>
                        <td colSpan={8} className="py-4 px-3">
                          <div className="h-4 w-full rounded bg-slate-100 animate-pulse" />
                        </td>
                      </tr>
                    ))
                  ) : trendPageItems.length === 0 ? (
                    <tr>
                      <td colSpan={9} className="py-14 px-5 text-center text-[13px] text-slate-500">
                        Tidak ada data tren penjualan yang cocok.
                      </td>
                    </tr>
                  ) : (
                    trendPageItems.map((item, idx) => (
                      <tr key={`${item.sku || 'sku'}-${item.nama_produk}-${idx}`} className="hover:bg-slate-50/80 transition-colors">
                        <td className="py-3.5 pl-5 pr-3 align-middle">
                          <div className="max-w-sm flex flex-wrap items-center gap-1.5 font-semibold text-[13px] leading-snug text-slate-800">
                            <span>{item.nama_produk}</span>
                            {item.nama_variasi && item.nama_variasi !== 'NO_VARIATION' && (
                              <span className="rounded-md bg-slate-100 px-1.5 py-0.5 text-[10.5px] font-medium text-slate-600 whitespace-nowrap">
                                {item.nama_variasi}
                              </span>
                            )}
                          </div>
                          <div className="mt-0.5 font-mono text-[10.5px] text-slate-400">
                            {item.sku || '-'}
                          </div>
                        </td>
                        <td className="py-3.5 px-2.5 text-right text-[13px] text-slate-600 tabular-nums">{item.q1}</td>
                        <td className="py-3.5 px-2.5 text-right text-[13px] text-slate-600 tabular-nums">{item.q2}</td>
                        <td className="py-3.5 px-2.5 text-right text-[13px] text-slate-600 tabular-nums">{item.q3}</td>
                        <td className="py-3.5 px-2.5 text-right text-[13px] text-slate-600 tabular-nums">{item.q4}</td>
                        <td className="py-3.5 px-2.5 text-right text-[13px] font-bold text-slate-900 tabular-nums">{item.q5}</td>
                        <td className="py-3.5 px-3 text-center">
                          <Sparkline data={[item.q1, item.q2, item.q3, item.q4, item.q5]} />
                        </td>
                        <td
                          className={`py-3.5 px-3 text-right text-[13px] font-bold tabular-nums whitespace-nowrap ${
                            item.growth_pct >= 0 ? 'text-emerald-600' : 'text-rose-600'
                          }`}
                        >
                          {item.growth_pct > 0 ? `+${item.growth_pct}%` : `${item.growth_pct}%`}
                        </td>
                        <td className="py-3.5 pl-3 pr-5 text-center">
                          <span
                            className={`inline-flex items-center rounded-full border px-2.5 py-1 text-[11px] font-semibold whitespace-nowrap ${getTrendBadgeClass(item.risk_status || '')}`}
                          >
                            {item.risk_status}
                          </span>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>

            {!trendLoading && trendTotalPages > 1 && (
              <div className="px-5 py-3.5 border-t border-slate-100 bg-slate-50/50 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2.5">
                <div className="text-[12px] text-slate-500 tabular-nums">
                  Halaman <span className="font-semibold text-slate-800">{safeTrendPage}</span> dari{' '}
                  <span className="font-semibold text-slate-800">{trendTotalPages}</span>
                </div>
                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    disabled={safeTrendPage <= 1}
                    onClick={() => setTrendPage((p) => Math.max(1, p - 1))}
                    className="inline-flex items-center gap-1 h-8 px-2.5 rounded-lg border border-slate-200 bg-white text-[12px] font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-45 disabled:cursor-not-allowed cursor-pointer"
                  >
                    <ChevronLeft className="h-3.5 w-3.5" />
                    <span>Sebelumnya</span>
                  </button>
                  <button
                    type="button"
                    disabled={safeTrendPage >= trendTotalPages}
                    onClick={() => setTrendPage((p) => Math.min(trendTotalPages, p + 1))}
                    className="inline-flex items-center gap-1 h-8 px-2.5 rounded-lg border border-slate-200 bg-white text-[12px] font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-45 disabled:cursor-not-allowed cursor-pointer"
                  >
                    <span>Berikutnya</span>
                    <ChevronRight className="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
            )}
          </div>
        ) : (
          <div className="bg-white rounded-2xl border border-slate-200/80 shadow-xs overflow-hidden">
            {/* Toolbar */}
            <div className="px-5 py-4 border-b border-slate-100 flex flex-col xl:flex-row xl:items-center xl:justify-between gap-3">
              <div className="flex flex-col sm:flex-row sm:items-center gap-3 flex-wrap">
                <div className="relative w-full sm:w-72">
                  <Search className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-slate-400" />
                  <input
                    type="text"
                    placeholder="Cari produk atau variasi..."
                    value={dropSearch}
                    onChange={(e) => {
                      setDropSearch(e.target.value);
                      setDropPage(1);
                    }}
                    className="w-full h-9 pl-9 pr-8 text-[13px] text-slate-800 placeholder:text-slate-400 bg-slate-50/70 border border-slate-200 rounded-xl focus:outline-none focus:bg-white focus:border-blue-500 focus:ring-2 focus:ring-blue-500/15 transition-all"
                  />
                  {dropSearch && (
                    <button
                      type="button"
                      aria-label="Hapus pencarian"
                      onClick={() => {
                        setDropSearch('');
                        setDropPage(1);
                      }}
                      className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600 p-0.5 rounded cursor-pointer"
                    >
                      <X className="h-3.5 w-3.5" />
                    </button>
                  )}
                </div>

                <div className="inline-flex flex-wrap items-center gap-1 rounded-xl bg-slate-100/80 border border-slate-200/60 p-1 self-start">
                  {(
                    [
                      { key: 'all', label: 'Semua' },
                      { key: 'critical', label: 'Critical' },
                      { key: 'high_risk', label: 'High Risk' },
                      { key: 'warning', label: 'Warning' },
                      { key: 'low_risk', label: 'Low Risk' },
                    ] as Array<{ key: RevenueRiskFilter; label: string }>
                  ).map((chip) => {
                    const active = dropRiskFilter === chip.key;
                    return (
                      <button
                        key={chip.key}
                        type="button"
                        onClick={() => {
                          setDropRiskFilter(chip.key);
                          setDropPage(1);
                        }}
                        className={`inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1 text-[12px] font-medium transition-all cursor-pointer ${
                          active
                            ? 'bg-white text-slate-900 shadow-xs'
                            : 'text-slate-500 hover:text-slate-800'
                        }`}
                      >
                        <span>{chip.label}</span>
                        <span
                          className={`rounded-full px-1.5 text-[10.5px] tabular-nums ${
                            active ? 'bg-slate-100 text-slate-700 font-semibold' : 'text-slate-400'
                          }`}
                        >
                          {dropLoading ? '–' : dropCounts[chip.key]}
                        </span>
                      </button>
                    );
                  })}
                </div>
              </div>

              <div className="text-[12px] text-slate-500 tabular-nums whitespace-nowrap">
                {dropLoading
                  ? 'Memuat data...'
                  : dropFiltered.length === 0
                    ? '0 produk'
                    : `Menampilkan ${dropStartIdx + 1}–${Math.min(dropStartIdx + ITEMS_PER_PAGE, dropFiltered.length)} dari ${dropFiltered.length.toLocaleString('id-ID')} entri`}
              </div>
            </div>

            <div className="overflow-x-auto">
              <table className="stack-table w-full border-collapse text-left">
                <thead>
                  <tr className="bg-slate-50/80 border-b border-slate-200/80">
                    <th className="py-3 pl-5 pr-3 text-[11px] font-semibold uppercase tracking-wider text-slate-500">
                      <button
                        type="button"
                        onClick={() => toggleDropSort('nama_produk')}
                        className="group inline-flex items-center gap-1.5 hover:text-slate-800 cursor-pointer"
                      >
                        <span>Produk &amp; Variasi</span>
                        {renderSortIcon(dropSort.key === 'nama_produk', dropSort.direction)}
                      </button>
                    </th>
                    <th className="py-3 px-3 text-[11px] font-semibold uppercase tracking-wider text-slate-500 text-right whitespace-nowrap">
                      <button
                        type="button"
                        onClick={() => toggleDropSort('total_revenue')}
                        className="group inline-flex items-center gap-1 hover:text-slate-800 cursor-pointer"
                      >
                        <span>Total Revenue</span>
                        {renderSortIcon(dropSort.key === 'total_revenue', dropSort.direction)}
                      </button>
                    </th>
                    <th className="py-3 px-3 text-[11px] font-semibold uppercase tracking-wider text-slate-500 text-center whitespace-nowrap">
                      <button
                        type="button"
                        onClick={() => toggleDropSort('revenue_rank_pct')}
                        className="group inline-flex items-center gap-1 hover:text-slate-800 cursor-pointer"
                      >
                        <span>Market Rank</span>
                        {renderSortIcon(dropSort.key === 'revenue_rank_pct', dropSort.direction)}
                      </button>
                    </th>
                    <th className="py-3 px-3 text-[11px] font-semibold uppercase tracking-wider text-slate-500 text-right whitespace-nowrap">
                      <button
                        type="button"
                        onClick={() => toggleDropSort('decline_pct')}
                        className="group inline-flex items-center gap-1 hover:text-slate-800 cursor-pointer"
                      >
                        <span>Drop (%)</span>
                        {renderSortIcon(dropSort.key === 'decline_pct', dropSort.direction)}
                      </button>
                    </th>
                    <th className="py-3 pl-3 pr-5 text-[11px] font-semibold uppercase tracking-wider text-slate-500 text-center whitespace-nowrap">
                      <button
                        type="button"
                        onClick={() => toggleDropSort('risk_level')}
                        className="group inline-flex items-center gap-1 hover:text-slate-800 cursor-pointer"
                      >
                        <span>Risk Status</span>
                        {renderSortIcon(dropSort.key === 'risk_level', dropSort.direction)}
                      </button>
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {dropLoading ? (
                    Array.from({ length: 6 }).map((_, idx) => (
                      <tr key={idx}>
                        <td className="py-4 pl-5 pr-3">
                          <div className="h-4 w-56 rounded bg-slate-100 animate-pulse mb-2" />
                          <div className="h-3 w-28 rounded bg-slate-100 animate-pulse" />
                        </td>
                        <td colSpan={4} className="py-4 px-3">
                          <div className="h-4 w-full rounded bg-slate-100 animate-pulse" />
                        </td>
                      </tr>
                    ))
                  ) : dropPageItems.length === 0 ? (
                    <tr>
                      <td colSpan={5} className="py-14 px-5 text-center text-[13px] text-slate-500">
                        Tidak ada produk dengan penurunan omset yang cocok.
                      </td>
                    </tr>
                  ) : (
                    dropPageItems.map((item, idx) => {
                      const riskKey = getRevenueRiskKey(item.risk_level);
                      const riskMeta = REVENUE_RISK_META[riskKey];
                      return (
                        <tr
                          key={`${item.nama_produk}-${item.nama_variasi || 'var'}-${idx}`}
                          className="hover:bg-slate-50/80 transition-colors"
                        >
                          <td className="py-3.5 pl-5 pr-3 align-middle">
                            <div className="max-w-md font-semibold text-[13px] leading-snug text-slate-800">
                              {item.nama_produk}
                            </div>
                            {item.nama_variasi && (
                              <div className="mt-0.5 text-[11px] font-medium text-slate-400">
                                {item.nama_variasi}
                              </div>
                            )}
                          </td>
                          <td className="py-3.5 px-3 text-right text-[13px] font-bold text-slate-900 tabular-nums whitespace-nowrap">
                            Rp {Math.round(Number(item.total_revenue ?? 0)).toLocaleString('id-ID')}
                          </td>
                          <td className="py-3.5 px-3 text-center whitespace-nowrap">
                            <span className="inline-flex items-center rounded-md bg-slate-100 px-2 py-0.5 text-[11.5px] font-semibold text-slate-600 tabular-nums">
                              Top {item.revenue_rank_pct}%
                            </span>
                          </td>
                          <td className="py-3.5 px-3 text-right text-[13px] font-bold text-rose-600 tabular-nums whitespace-nowrap">
                            {item.decline_pct}%
                          </td>
                          <td className="py-3.5 pl-3 pr-5 text-center">
                            <span
                              className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[11.5px] font-semibold whitespace-nowrap ${riskMeta.badgeClass}`}
                            >
                              <span className={`h-1.5 w-1.5 rounded-full ${riskMeta.dotClass}`} />
                              {riskMeta.label}
                            </span>
                          </td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </div>

            {!dropLoading && dropTotalPages > 1 && (
              <div className="px-5 py-3.5 border-t border-slate-100 bg-slate-50/50 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2.5">
                <div className="text-[12px] text-slate-500 tabular-nums">
                  Halaman <span className="font-semibold text-slate-800">{safeDropPage}</span> dari{' '}
                  <span className="font-semibold text-slate-800">{dropTotalPages}</span>
                </div>
                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    disabled={safeDropPage <= 1}
                    onClick={() => setDropPage((p) => Math.max(1, p - 1))}
                    className="inline-flex items-center gap-1 h-8 px-2.5 rounded-lg border border-slate-200 bg-white text-[12px] font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-45 disabled:cursor-not-allowed cursor-pointer"
                  >
                    <ChevronLeft className="h-3.5 w-3.5" />
                    <span>Sebelumnya</span>
                  </button>
                  <button
                    type="button"
                    disabled={safeDropPage >= dropTotalPages}
                    onClick={() => setDropPage((p) => Math.min(dropTotalPages, p + 1))}
                    className="inline-flex items-center gap-1 h-8 px-2.5 rounded-lg border border-slate-200 bg-white text-[12px] font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-45 disabled:cursor-not-allowed cursor-pointer"
                  >
                    <span>Berikutnya</span>
                    <ChevronRight className="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
            )}
          </div>
        )}
      </div>
    </>
  );
}
