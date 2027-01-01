"use client";

import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  AlertOctagon,
  AlertTriangle,
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  ChevronLeft,
  ChevronRight,
  Download,
  Loader2,
  Package,
  RefreshCw,
  Search,
  ShieldCheck,
  X,
} from 'lucide-react';
import { useAuth } from '@/features/insight/auth-context';
import Topbar from '@/features/insight/components/Topbar';

type SLARiskItem = {
  sku_induk: string;
  nama_produk: string;
  total_order: number;
  late_orders: number;
  late_rate: number;
  sla_status: string;
};

type RiskLevel = 'high' | 'medium' | 'safe';
type RiskFilter = 'all' | RiskLevel;
type SortKey = 'nama_produk' | 'total_order' | 'late_orders' | 'late_rate' | 'sla_status';
type SortDirection = 'asc' | 'desc';

const ITEMS_PER_PAGE = 10;

function getRiskLevel(item: SLARiskItem): RiskLevel {
  const status = (item.sla_status || '').toLowerCase();
  if (status.includes('high') || item.late_rate > 20) return 'high';
  if (status.includes('medium') || item.late_rate > 10) return 'medium';
  return 'safe';
}

const RISK_META: Record<
  RiskLevel,
  {
    label: string;
    rank: number;
    badgeClass: string;
    dotClass: string;
    barClass: string;
  }
> = {
  high: {
    label: 'Risiko Tinggi',
    rank: 3,
    badgeClass: 'bg-rose-50 text-rose-700 border-rose-200/80',
    dotClass: 'bg-rose-500',
    barClass: 'bg-rose-500',
  },
  medium: {
    label: 'Risiko Sedang',
    rank: 2,
    badgeClass: 'bg-amber-50 text-amber-700 border-amber-200/80',
    dotClass: 'bg-amber-500',
    barClass: 'bg-amber-500',
  },
  safe: {
    label: 'Aman',
    rank: 1,
    badgeClass: 'bg-emerald-50 text-emerald-700 border-emerald-200/80',
    dotClass: 'bg-emerald-500',
    barClass: 'bg-emerald-500',
  },
};

function escapeCsvValue(value: string | number): string {
  const text = String(value ?? '');
  if (/[",\n\r]/.test(text)) {
    return `"${text.replace(/"/g, '""')}"`;
  }
  return text;
}

export default function SLARiskPage() {
  const { authFetch } = useAuth();
  const [data, setData] = useState<SLARiskItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [searchTerm, setSearchTerm] = useState('');
  const [riskFilter, setRiskFilter] = useState<RiskFilter>('all');
  const [currentPage, setCurrentPage] = useState(1);
  const [isExporting, setIsExporting] = useState(false);
  const [sortConfig, setSortConfig] = useState<{ key: SortKey; direction: SortDirection }>({
    key: 'late_rate',
    direction: 'desc',
  });

  const fetchData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await authFetch('/api/v1/insight/opscore/sla-risk');
      if (!res.ok) {
        throw new Error(`Gagal memuat data (HTTP ${res.status})`);
      }
      const json = await res.json();
      setData(Array.isArray(json) ? json : []);
    } catch (err) {
      console.error(err);
      setError(err instanceof Error ? err.message : 'Terjadi kesalahan saat memuat data SLA.');
    } finally {
      setLoading(false);
    }
  }, [authFetch]);

  useEffect(() => {
    fetchData();
  }, [fetchData]);

  const counts = useMemo(() => {
    let high = 0;
    let medium = 0;
    let safe = 0;
    for (const item of data) {
      const level = getRiskLevel(item);
      if (level === 'high') high += 1;
      else if (level === 'medium') medium += 1;
      else safe += 1;
    }
    return { all: data.length, high, medium, safe };
  }, [data]);

  const filteredData = useMemo(() => {
    const query = searchTerm.trim().toLowerCase();
    return data.filter((item) => {
      const matchesFilter = riskFilter === 'all' || getRiskLevel(item) === riskFilter;
      if (!matchesFilter) return false;
      if (!query) return true;
      const name = (item.nama_produk || '').toLowerCase();
      const sku = (item.sku_induk || '').toLowerCase();
      return name.includes(query) || sku.includes(query);
    });
  }, [data, riskFilter, searchTerm]);

  const sortedData = useMemo(() => {
    const factor = sortConfig.direction === 'asc' ? 1 : -1;
    return [...filteredData].sort((a, b) => {
      switch (sortConfig.key) {
        case 'nama_produk':
          return (a.nama_produk || '').localeCompare(b.nama_produk || '', 'id') * factor;
        case 'sla_status':
          return (RISK_META[getRiskLevel(a)].rank - RISK_META[getRiskLevel(b)].rank) * factor;
        default: {
          const av = Number(a[sortConfig.key] ?? 0);
          const bv = Number(b[sortConfig.key] ?? 0);
          return (av - bv) * factor;
        }
      }
    });
  }, [filteredData, sortConfig]);

  const totalPages = Math.max(1, Math.ceil(sortedData.length / ITEMS_PER_PAGE));
  const safeCurrentPage = Math.min(currentPage, totalPages);
  const startIdx = (safeCurrentPage - 1) * ITEMS_PER_PAGE;
  const currentItems = sortedData.slice(startIdx, startIdx + ITEMS_PER_PAGE);

  const handleSort = (key: SortKey) => {
    setSortConfig((prev) => ({
      key,
      direction: prev.key === key && prev.direction === 'desc' ? 'asc' : 'desc',
    }));
    setCurrentPage(1);
  };

  const handleFilterChange = (next: RiskFilter) => {
    setRiskFilter(next);
    setCurrentPage(1);
  };

  const resetFilters = () => {
    setSearchTerm('');
    setRiskFilter('all');
    setCurrentPage(1);
  };

  const downloadCSV = () => {
    if (!sortedData.length || isExporting) return;
    setIsExporting(true);
    try {
      const headers = ['SKU Induk', 'Nama Produk', 'Total Pesanan', 'Pesanan Terlambat', 'Tingkat Keterlambatan (%)', 'Status'];
      const rows = sortedData.map((item) => {
        const meta = RISK_META[getRiskLevel(item)];
        return [
          escapeCsvValue(item.sku_induk || ''),
          escapeCsvValue(item.nama_produk || ''),
          escapeCsvValue(item.total_order ?? 0),
          escapeCsvValue(item.late_orders ?? 0),
          escapeCsvValue((item.late_rate ?? 0).toFixed(2)),
          escapeCsvValue(meta.label),
        ].join(',');
      });

      const csvContent = [headers.join(','), ...rows].join('\n');
      const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' });
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.setAttribute('download', `sla_risk_report_${new Date().toISOString().slice(0, 10)}.csv`);
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      URL.revokeObjectURL(url);
    } finally {
      setIsExporting(false);
    }
  };

  const renderSortIcon = (key: SortKey) => {
    if (sortConfig.key !== key) {
      return <ArrowUpDown className="h-3.5 w-3.5 text-slate-300 group-hover:text-slate-500 transition-colors" />;
    }
    return sortConfig.direction === 'asc' ? (
      <ArrowUp className="h-3.5 w-3.5 text-blue-600" />
    ) : (
      <ArrowDown className="h-3.5 w-3.5 text-blue-600" />
    );
  };

  const hasActiveFilter = searchTerm.trim().length > 0 || riskFilter !== 'all';

  const summaryCards: Array<{
    key: RiskFilter;
    label: string;
    value: number;
    hint: string;
    icon: React.ReactNode;
    iconBg: string;
    valueClass: string;
    activeRing: string;
  }> = [
    {
      key: 'all',
      label: 'Total Produk',
      value: counts.all,
      hint: 'Semua SKU terpantau',
      icon: <Package className="h-4 w-4 text-slate-600" />,
      iconBg: 'bg-slate-100',
      valueClass: 'text-slate-900',
      activeRing: 'ring-2 ring-slate-400/50 border-slate-300',
    },
    {
      key: 'high',
      label: 'Risiko Tinggi',
      value: counts.high,
      hint: '>20% terlambat',
      icon: <AlertOctagon className="h-4 w-4 text-rose-600" />,
      iconBg: 'bg-rose-50',
      valueClass: 'text-rose-600',
      activeRing: 'ring-2 ring-rose-500/30 border-rose-300',
    },
    {
      key: 'medium',
      label: 'Risiko Sedang',
      value: counts.medium,
      hint: '10–20% terlambat',
      icon: <AlertTriangle className="h-4 w-4 text-amber-600" />,
      iconBg: 'bg-amber-50',
      valueClass: 'text-amber-600',
      activeRing: 'ring-2 ring-amber-500/30 border-amber-300',
    },
    {
      key: 'safe',
      label: 'Aman',
      value: counts.safe,
      hint: '≤10% terlambat',
      icon: <ShieldCheck className="h-4 w-4 text-emerald-600" />,
      iconBg: 'bg-emerald-50',
      valueClass: 'text-emerald-600',
      activeRing: 'ring-2 ring-emerald-500/30 border-emerald-300',
    },
  ];

  const filterTabs: Array<{ key: RiskFilter; label: string; count: number }> = [
    { key: 'all', label: 'Semua', count: counts.all },
    { key: 'high', label: 'Tinggi', count: counts.high },
    { key: 'medium', label: 'Sedang', count: counts.medium },
    { key: 'safe', label: 'Aman', count: counts.safe },
  ];

  return (
    <>
      <Topbar
        title="Peringatan Risiko SLA"
        subtitle="Deteksi produk yang sering terlambat dikirim dan berisiko terkena penalti marketplace."
      >
        <button
          type="button"
          onClick={downloadCSV}
          disabled={loading || isExporting || sortedData.length === 0}
          className="pv-topbar-btn"
        >
          {isExporting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Download className="h-3.5 w-3.5" />}
          <span>{isExporting ? 'Menyimpan...' : 'Ekspor CSV'}</span>
        </button>
      </Topbar>

      <div className="space-y-5">
        {/* KPI Summary Strip */}
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-3.5">
          {summaryCards.map((card) => {
            const isActive = riskFilter === card.key;
            return (
              <button
                key={card.key}
                type="button"
                onClick={() => handleFilterChange(card.key)}
                className={`text-left bg-white rounded-2xl border p-4 transition-all hover:border-slate-300 hover:shadow-sm cursor-pointer ${
                  isActive ? `${card.activeRing} shadow-sm` : 'border-slate-200/80'
                }`}
              >
                <div className="flex items-center justify-between gap-2 mb-3">
                  <span className="text-[12px] font-medium text-slate-500">{card.label}</span>
                  <span className={`inline-flex h-7 w-7 items-center justify-center rounded-lg ${card.iconBg}`}>
                    {card.icon}
                  </span>
                </div>
                {loading ? (
                  <div className="h-7 w-14 rounded-md bg-slate-100 animate-pulse mb-1" />
                ) : (
                  <div className={`text-2xl font-bold tracking-tight tabular-nums ${card.valueClass}`}>
                    {card.value.toLocaleString('id-ID')}
                  </div>
                )}
                <div className="text-[11px] text-slate-400 mt-1">{card.hint}</div>
              </button>
            );
          })}
        </div>

        {/* Main Table Card */}
        <div className="bg-white rounded-2xl border border-slate-200/80 shadow-xs overflow-hidden">
          {/* Toolbar */}
          <div className="px-5 py-4 border-b border-slate-100 flex flex-col lg:flex-row lg:items-center lg:justify-between gap-3">
            <div className="flex flex-col sm:flex-row sm:items-center gap-3">
              {/* Search */}
              <div className="relative w-full sm:w-72">
                <Search className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-slate-400" />
                <input
                  type="text"
                  placeholder="Cari SKU atau nama produk..."
                  value={searchTerm}
                  onChange={(e) => {
                    setSearchTerm(e.target.value);
                    setCurrentPage(1);
                  }}
                  className="w-full h-9 pl-9 pr-8 text-[13px] text-slate-800 placeholder:text-slate-400 bg-slate-50/70 border border-slate-200 rounded-xl focus:outline-none focus:bg-white focus:border-blue-500 focus:ring-2 focus:ring-blue-500/15 transition-all"
                />
                {searchTerm && (
                  <button
                    type="button"
                    aria-label="Hapus pencarian"
                    onClick={() => {
                      setSearchTerm('');
                      setCurrentPage(1);
                    }}
                    className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600 p-0.5 rounded"
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                )}
              </div>

              {/* Filter Tabs */}
              <div className="inline-flex items-center p-1 rounded-xl bg-slate-100/80 border border-slate-200/60 self-start">
                {filterTabs.map((tab) => {
                  const active = riskFilter === tab.key;
                  return (
                    <button
                      key={tab.key}
                      type="button"
                      onClick={() => handleFilterChange(tab.key)}
                      className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg text-[12px] font-medium transition-all cursor-pointer ${
                        active
                          ? 'bg-white text-slate-900 shadow-xs'
                          : 'text-slate-500 hover:text-slate-800'
                      }`}
                    >
                      <span>{tab.label}</span>
                      <span
                        className={`text-[10.5px] tabular-nums px-1.5 py-0.2 rounded-full ${
                          active ? 'bg-slate-100 text-slate-700 font-semibold' : 'text-slate-400'
                        }`}
                      >
                        {loading ? '–' : tab.count}
                      </span>
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="text-[12px] text-slate-500 tabular-nums">
              {loading
                ? 'Memuat data...'
                : sortedData.length === 0
                  ? '0 produk'
                  : `Menampilkan ${startIdx + 1}–${Math.min(startIdx + ITEMS_PER_PAGE, sortedData.length)} dari ${sortedData.length.toLocaleString('id-ID')} produk`}
            </div>
          </div>

          {/* Error Banner */}
          {error && !loading && (
            <div className="m-5 flex flex-col sm:flex-row sm:items-center justify-between gap-3 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-[13px] text-rose-700">
              <span>{error}</span>
              <button
                type="button"
                onClick={fetchData}
                className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-white border border-rose-200 text-rose-700 font-medium hover:bg-rose-100/60 transition-colors self-start sm:self-auto cursor-pointer"
              >
                <RefreshCw className="h-3.5 w-3.5" />
                Coba Lagi
              </button>
            </div>
          )}

          {/* Table */}
          {!error && (
            <div className="overflow-x-auto">
              <table className="stack-table w-full border-collapse text-left">
                <thead>
                  <tr className="bg-slate-50/80 border-b border-slate-200/80">
                    <th className="py-3 pl-5 pr-3 text-[11px] font-semibold uppercase tracking-wider text-slate-500">
                      <button
                        type="button"
                        onClick={() => handleSort('nama_produk')}
                        className="group inline-flex items-center gap-1.5 hover:text-slate-800 transition-colors cursor-pointer"
                      >
                        <span>Produk</span>
                        {renderSortIcon('nama_produk')}
                      </button>
                    </th>
                    <th className="py-3 px-3 text-[11px] font-semibold uppercase tracking-wider text-slate-500 text-right whitespace-nowrap">
                      <button
                        type="button"
                        onClick={() => handleSort('total_order')}
                        className="group inline-flex items-center gap-1.5 hover:text-slate-800 transition-colors cursor-pointer"
                      >
                        <span>Total Pesanan</span>
                        {renderSortIcon('total_order')}
                      </button>
                    </th>
                    <th className="py-3 px-3 text-[11px] font-semibold uppercase tracking-wider text-slate-500 text-right whitespace-nowrap">
                      <button
                        type="button"
                        onClick={() => handleSort('late_orders')}
                        className="group inline-flex items-center gap-1.5 hover:text-slate-800 transition-colors cursor-pointer"
                      >
                        <span>Terlambat</span>
                        {renderSortIcon('late_orders')}
                      </button>
                    </th>
                    <th className="py-3 px-3 text-[11px] font-semibold uppercase tracking-wider text-slate-500 text-left whitespace-nowrap w-52">
                      <button
                        type="button"
                        onClick={() => handleSort('late_rate')}
                        className="group inline-flex items-center gap-1.5 hover:text-slate-800 transition-colors cursor-pointer"
                      >
                        <span>Tingkat Terlambat</span>
                        {renderSortIcon('late_rate')}
                      </button>
                    </th>
                    <th className="py-3 pl-3 pr-5 text-[11px] font-semibold uppercase tracking-wider text-slate-500 text-center whitespace-nowrap w-40">
                      <button
                        type="button"
                        onClick={() => handleSort('sla_status')}
                        className="group inline-flex items-center gap-1.5 hover:text-slate-800 transition-colors cursor-pointer"
                      >
                        <span>Status</span>
                        {renderSortIcon('sla_status')}
                      </button>
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {loading ? (
                    Array.from({ length: 6 }).map((_, idx) => (
                      <tr key={idx}>
                        <td className="py-4 pl-5 pr-3">
                          <div className="h-4 w-56 rounded bg-slate-100 animate-pulse mb-2" />
                          <div className="h-3 w-28 rounded bg-slate-100 animate-pulse" />
                        </td>
                        <td className="py-4 px-3">
                          <div className="h-4 w-10 rounded bg-slate-100 animate-pulse ml-auto" />
                        </td>
                        <td className="py-4 px-3">
                          <div className="h-4 w-10 rounded bg-slate-100 animate-pulse ml-auto" />
                        </td>
                        <td className="py-4 px-3">
                          <div className="flex items-center gap-3">
                            <div className="h-2 w-24 rounded-full bg-slate-100 animate-pulse" />
                            <div className="h-4 w-10 rounded bg-slate-100 animate-pulse" />
                          </div>
                        </td>
                        <td className="py-4 pl-3 pr-5">
                          <div className="h-6 w-24 rounded-full bg-slate-100 animate-pulse mx-auto" />
                        </td>
                      </tr>
                    ))
                  ) : currentItems.length === 0 ? (
                    <tr>
                      <td colSpan={5} className="py-14 px-5 text-center">
                        <div className="mx-auto mb-3 flex h-11 w-11 items-center justify-center rounded-2xl bg-slate-100 text-slate-400">
                          <Search className="h-5 w-5" />
                        </div>
                        <p className="text-[14px] font-semibold text-slate-800">
                          {hasActiveFilter ? 'Tidak ada produk yang cocok' : 'Belum ada data risiko SLA'}
                        </p>
                        <p className="mt-1 text-[12.5px] text-slate-500">
                          {hasActiveFilter
                            ? 'Coba ubah kata kunci pencarian atau filter status.'
                            : 'Data akan muncul setelah pesanan memiliki batas kirim dan waktu pengiriman.'}
                        </p>
                        {hasActiveFilter && (
                          <button
                            type="button"
                            onClick={resetFilters}
                            className="mt-4 inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-[12.5px] font-medium text-slate-700 hover:bg-slate-50 transition-colors cursor-pointer"
                          >
                            Reset Filter
                          </button>
                        )}
                      </td>
                    </tr>
                  ) : (
                    currentItems.map((item, idx) => {
                      const level = getRiskLevel(item);
                      const meta = RISK_META[level];
                      const lateRate = Number(item.late_rate ?? 0);
                      const lateOrders = Number(item.late_orders ?? 0);
                      const totalOrders = Number(item.total_order ?? 0);

                      return (
                        <tr
                          key={`${item.sku_induk || 'sku'}-${item.nama_produk || idx}-${idx}`}
                          className="hover:bg-slate-50/80 transition-colors"
                        >
                          <td className="py-3.5 pl-5 pr-3 align-middle">
                            <div className="max-w-md font-semibold text-[13px] leading-snug text-slate-800">
                              {item.nama_produk || 'Produk Tanpa Nama'}
                            </div>
                            <div className="mt-1 inline-flex items-center rounded-md bg-slate-100/90 px-1.5 py-0.5 font-mono text-[10.5px] text-slate-500">
                              {item.sku_induk || '-'}
                            </div>
                          </td>
                          <td className="py-3.5 px-3 text-right align-middle text-[13px] font-medium text-slate-700 tabular-nums">
                            {totalOrders.toLocaleString('id-ID')}
                          </td>
                          <td
                            className={`py-3.5 px-3 text-right align-middle text-[13px] font-semibold tabular-nums ${
                              lateOrders > 0 ? 'text-rose-600' : 'text-slate-400'
                            }`}
                          >
                            {lateOrders.toLocaleString('id-ID')}
                          </td>
                          <td className="py-3.5 px-3 align-middle">
                            <div className="flex items-center gap-2.5">
                              <div className="h-2 flex-1 max-w-[100px] rounded-full bg-slate-100 overflow-hidden">
                                <div
                                  className={`h-full rounded-full transition-all ${meta.barClass}`}
                                  style={{ width: `${Math.min(Math.max(lateRate, 0), 100)}%` }}
                                />
                              </div>
                              <span className="min-w-[46px] text-right text-[13px] font-semibold text-slate-800 tabular-nums">
                                {lateRate.toFixed(1)}%
                              </span>
                            </div>
                          </td>
                          <td className="py-3.5 pl-3 pr-5 text-center align-middle">
                            <span
                              className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[11.5px] font-semibold whitespace-nowrap ${meta.badgeClass}`}
                            >
                              <span className={`h-1.5 w-1.5 rounded-full ${meta.dotClass}`} />
                              {meta.label}
                            </span>
                          </td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </div>
          )}

          {/* Pagination Footer */}
          {!loading && !error && totalPages > 1 && (
            <div className="px-5 py-3.5 border-t border-slate-100 bg-slate-50/50 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2.5">
              <div className="text-[12px] text-slate-500 tabular-nums">
                Halaman <span className="font-semibold text-slate-800">{safeCurrentPage}</span> dari{' '}
                <span className="font-semibold text-slate-800">{totalPages}</span>
              </div>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  disabled={safeCurrentPage <= 1}
                  onClick={() => setCurrentPage((prev) => Math.max(1, prev - 1))}
                  className="inline-flex items-center gap-1 h-8 px-2.5 rounded-lg border border-slate-200 bg-white text-[12px] font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-45 disabled:cursor-not-allowed transition-colors cursor-pointer"
                >
                  <ChevronLeft className="h-3.5 w-3.5" />
                  <span>Sebelumnya</span>
                </button>
                <button
                  type="button"
                  disabled={safeCurrentPage >= totalPages}
                  onClick={() => setCurrentPage((prev) => Math.min(totalPages, prev + 1))}
                  className="inline-flex items-center gap-1 h-8 px-2.5 rounded-lg border border-slate-200 bg-white text-[12px] font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-45 disabled:cursor-not-allowed transition-colors cursor-pointer"
                >
                  <span>Berikutnya</span>
                  <ChevronRight className="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    </>
  );
}
