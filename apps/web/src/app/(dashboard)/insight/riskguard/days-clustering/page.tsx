"use client";

import React, { useEffect, useMemo, useState } from 'react';
import {
  ChevronLeft,
  ChevronRight,
  Clock,
  Download,
  Loader2,
  Search,
  X,
} from 'lucide-react';
import { useAuth } from '@/features/insight/auth-context';
import Topbar from '@/features/insight/components/Topbar';

type DaysClusterItem = {
  product_name: string;
  hari_terakhir_terjual: string;
  profit: number;
  return_on_cogs: number;
  total_qty: number;
  revenue: number;
  total_cost: number;
  performa_score: number;
  margin_pct: number;
  roas_real: number;
  stability?: number;
  cogs_cost?: number;
  ad_cost: number;
  admin_fee_nominal: number;
  promo_nominal: number;
  shipping_nominal: number;
  processing_nominal: number;
  kinerja_hari?: string;
  kinerja_produk?: string;
};

type ClusterConfig = {
  key: string;
  emoji: string;
  title: string;
  range: string;
  accentBar: string;
  badgeBg: string;
  badgeText: string;
  cardHoverBorder: string;
};

const CLUSTERS: ClusterConfig[] = [
  {
    key: '🔥 Sangat Aktif (0-3 Hari)',
    emoji: '🔥',
    title: 'Sangat Aktif',
    range: '0–3 Hari',
    accentBar: '#ef4444',
    badgeBg: '#fef2f2',
    badgeText: '#dc2626',
    cardHoverBorder: '#fca5a5',
  },
  {
    key: '⭐ Aktif (4-7 Hari)',
    emoji: '⭐',
    title: 'Aktif',
    range: '4–7 Hari',
    accentBar: '#10b981',
    badgeBg: '#ecfdf5',
    badgeText: '#059669',
    cardHoverBorder: '#6ee7b7',
  },
  {
    key: '⚠️ Mulai Melambat (8-14 Hari)',
    emoji: '⚠️',
    title: 'Mulai Melambat',
    range: '8–14 Hari',
    accentBar: '#f59e0b',
    badgeBg: '#fffbeb',
    badgeText: '#d97706',
    cardHoverBorder: '#fcd34d',
  },
  {
    key: '🐢 Berisiko Pasif (15-30 Hari)',
    emoji: '🐢',
    title: 'Berisiko Pasif',
    range: '15–30 Hari',
    accentBar: '#f97316',
    badgeBg: '#fff7ed',
    badgeText: '#ea580c',
    cardHoverBorder: '#fdba74',
  },
  {
    key: '❄️ Produk Pasif (>30 Hari)',
    emoji: '❄️',
    title: 'Produk Pasif',
    range: '>30 Hari',
    accentBar: '#3b82f6',
    badgeBg: '#eff6ff',
    badgeText: '#2563eb',
    cardHoverBorder: '#93c5fd',
  },
];

const ITEMS_PER_PAGE = 5;

function formatIDR(val: number): string {
  return `Rp ${Math.round(val || 0).toLocaleString('id-ID')}`;
}

export default function ProfitOSDaysClusteringPage() {
  const { authFetch } = useAuth();
  const [clusters, setClusters] = useState<Record<string, DaysClusterItem[]>>({});
  const [loading, setLoading] = useState(true);
  const [searchTerm, setSearchTerm] = useState('');
  const [selectedProduct, setSelectedProduct] = useState<DaysClusterItem | null>(null);
  const [pages, setPages] = useState<Record<string, number>>(() =>
    Object.fromEntries(CLUSTERS.map((c) => [c.key, 1])),
  );
  const [isExporting, setIsExporting] = useState(false);

  useEffect(() => {
    const cachedData = sessionStorage.getItem('provio_riskguard_days_clustering_cache');
    let hasCache = false;
    if (cachedData) {
      try {
        const parsed = JSON.parse(cachedData);
        if (parsed && typeof parsed === 'object') {
          setClusters(parsed);
          setLoading(false);
          hasCache = true;
        }
      } catch (e) {
        console.error('Failed to parse cached RiskGuard days clustering:', e);
      }
    }

    authFetch('/api/v1/insight/riskguard/days-clustering')
      .then((res) => res.json())
      .then((json) => {
        if (json && typeof json === 'object') {
          setClusters(json);
          try {
            sessionStorage.setItem('provio_riskguard_days_clustering_cache', JSON.stringify(json));
          } catch {
            console.warn('Storage quota exceeded, skipping cache save.');
          }
        }
        setLoading(false);
      })
      .catch((err) => {
        console.error(err);
        if (!hasCache) setLoading(false);
      });
  }, [authFetch]);

  const totalProducts = useMemo(
    () => CLUSTERS.reduce((sum, c) => sum + (clusters[c.key]?.length || 0), 0),
    [clusters],
  );

  const handlePageChange = (catKey: string, direction: number, totalPages: number) => {
    setPages((prev) => {
      const currentPage = prev[catKey] || 1;
      const newPage = Math.min(Math.max(1, currentPage + direction), totalPages);
      return { ...prev, [catKey]: newPage };
    });
  };

  const handleSearchChange = (value: string) => {
    setSearchTerm(value);
    setPages(Object.fromEntries(CLUSTERS.map((c) => [c.key, 1])));
  };

  const exportCSV = () => {
    if (isExporting || totalProducts === 0) return;
    setIsExporting(true);
    try {
      const headers = ['Kategori', 'Nama Produk', 'Hari Terakhir Terjual', 'Profit', 'Return on COGS (%)', 'Total Terjual'];
      const rows: string[][] = [];
      Object.entries(clusters).forEach(([clusterName, items]) => {
        if (!Array.isArray(items)) return;
        items.forEach((item) => {
          rows.push([
            `"${clusterName.replace(/"/g, '""')}"`,
            `"${(item.product_name || '').replace(/"/g, '""')}"`,
            `"${(item.hari_terakhir_terjual || '').replace(/"/g, '""')}"`,
            String(item.profit ?? 0),
            String(item.return_on_cogs ?? 0),
            String(item.total_qty ?? 0),
          ]);
        });
      });

      const content = [headers, ...rows].map((row) => row.join(',')).join('\n');
      const blob = new Blob([content], { type: 'text/csv;charset=utf-8;' });
      const url = window.URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `Segmentasi_Hari_${new Date().toISOString().split('T')[0]}.csv`;
      document.body.appendChild(a);
      a.click();
      document.body.removeChild(a);
      window.URL.revokeObjectURL(url);
    } finally {
      setIsExporting(false);
    }
  };

  return (
    <>
      <Topbar
        title="Segmentasi Siklus Penjualan"
        subtitle="Segmentasi produk berdasarkan tingkat aktivitas dan recency (jumlah hari sejak penjualan terakhir)."
      >
        <button
          type="button"
          onClick={exportCSV}
          disabled={loading || isExporting || totalProducts === 0}
          className="pv-topbar-btn"
        >
          {isExporting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Download className="h-3.5 w-3.5" />}
          <span>{isExporting ? 'Menyimpan...' : 'Ekspor CSV'}</span>
        </button>
      </Topbar>

      <div className="space-y-4">
        {/* Search & Summary Bar */}
        <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
          <div className="relative w-full sm:w-80">
            <Search className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-slate-400" />
            <input
              type="text"
              placeholder="Cari nama produk..."
              value={searchTerm}
              onChange={(e) => handleSearchChange(e.target.value)}
              className="w-full h-9 pl-9 pr-8 text-[13px] text-slate-800 placeholder:text-slate-400 bg-white border border-slate-200 rounded-xl shadow-2xs focus:outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/15 transition-all"
            />
            {searchTerm && (
              <button
                type="button"
                aria-label="Hapus pencarian"
                onClick={() => handleSearchChange('')}
                className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600 p-0.5 rounded cursor-pointer"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            )}
          </div>

          {!loading && (
            <div className="text-[12px] text-slate-500 tabular-nums">
              Total <span className="font-semibold text-slate-800">{totalProducts.toLocaleString('id-ID')}</span> produk dalam 5 klaster
            </div>
          )}
        </div>

        {/* Loading State */}
        {loading ? (
          <div className="flex min-h-[320px] items-center justify-center rounded-2xl border border-slate-200 bg-white">
            <div className="flex flex-col items-center gap-3 text-slate-500">
              <Loader2 className="h-6 w-6 animate-spin text-blue-600" />
              <span className="text-[13px] font-medium">Memuat segmentasi siklus penjualan...</span>
            </div>
          </div>
        ) : (
          /* 5-Column Responsive Grid — minmax(0, 1fr) + min-w-0 prevents any right-edge clipping */
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-5 gap-3.5 items-start">
            {CLUSTERS.map((cluster) => {
              const query = searchTerm.trim().toLowerCase();
              const catData = (clusters[cluster.key] || []).filter((item) => {
                if (!query) return true;
                return (item.product_name || '').toLowerCase().includes(query);
              });

              const totalPages = Math.max(1, Math.ceil(catData.length / ITEMS_PER_PAGE));
              const currentPage = Math.min(pages[cluster.key] || 1, totalPages);
              const startIndex = (currentPage - 1) * ITEMS_PER_PAGE;
              const visibleData = catData.slice(startIndex, startIndex + ITEMS_PER_PAGE);

              return (
                <section
                  key={cluster.key}
                  className="min-w-0 flex flex-col rounded-2xl border border-slate-200/90 bg-slate-100/70 overflow-hidden"
                >
                  {/* Top Accent Line */}
                  <div className="h-1 w-full shrink-0" style={{ backgroundColor: cluster.accentBar }} />

                  {/* Column Header */}
                  <div className="p-3.5 pb-2.5">
                    <div className="flex items-start justify-between gap-2 min-w-0">
                      <div className="min-w-0 flex-1">
                        <h2 className="flex items-center gap-1.5 text-[12.5px] font-bold leading-snug text-slate-800 min-w-0">
                          <span className="shrink-0" aria-hidden="true">
                            {cluster.emoji}
                          </span>
                          <span className="truncate">{cluster.title}</span>
                        </h2>
                        <p className="mt-0.5 text-[11px] font-medium text-slate-500">
                          ({cluster.range})
                        </p>
                      </div>
                      <span
                        className="shrink-0 inline-flex items-center justify-center min-w-[28px] h-6 px-2 rounded-full text-[11.5px] font-bold tabular-nums"
                        style={{ backgroundColor: cluster.badgeBg, color: cluster.badgeText }}
                      >
                        {catData.length.toLocaleString('id-ID')}
                      </span>
                    </div>
                  </div>

                  {/* Product Cards */}
                  <div className="px-2.5 pb-2.5 flex flex-col gap-2.5 flex-1 min-w-0">
                    {visibleData.length > 0 ? (
                      visibleData.map((item, i) => {
                        const profit = Number(item.profit ?? 0);
                        return (
                          <button
                            type="button"
                            key={`${cluster.key}-${item.product_name}-${i}`}
                            onClick={() => setSelectedProduct(item)}
                            className="w-full min-w-0 text-left rounded-xl border border-slate-200/80 bg-white p-3 shadow-2xs transition-all hover:shadow-sm hover:-translate-y-0.5 hover:border-slate-300 cursor-pointer"
                          >
                            <div className="line-clamp-2 text-[12px] font-semibold leading-snug text-slate-800 break-words">
                              {item.product_name || 'Produk Tanpa Nama'}
                            </div>

                            <div className="mt-2 inline-flex max-w-full items-center gap-1.5 rounded-lg bg-slate-50 border border-slate-100 px-2 py-1 text-[10.5px] font-semibold text-slate-600">
                              <Clock className="h-3 w-3 shrink-0 text-slate-400" />
                              <span className="truncate">{item.hari_terakhir_terjual || '-'}</span>
                            </div>

                            {/* Compact 2-tier stats so values never collide or push column width */}
                            <div className="mt-2.5 pt-2 border-t border-slate-100 space-y-1.5">
                              <div className="flex items-center justify-between gap-2 min-w-0">
                                <span className="text-[10px] font-semibold uppercase tracking-wide text-slate-400 shrink-0">
                                  Profit
                                </span>
                                <span
                                  className={`text-[11.5px] font-bold tabular-nums truncate ${
                                    profit >= 0 ? 'text-emerald-600' : 'text-rose-600'
                                  }`}
                                >
                                  {formatIDR(profit)}
                                </span>
                              </div>
                              <div className="grid grid-cols-2 gap-2 pt-0.5">
                                <div className="min-w-0">
                                  <div className="text-[9.5px] font-semibold uppercase tracking-wide text-slate-400 truncate">
                                    RoC
                                  </div>
                                  <div className="text-[11px] font-bold text-slate-700 tabular-nums truncate">
                                    {Number(item.return_on_cogs ?? 0)}%
                                  </div>
                                </div>
                                <div className="min-w-0 text-right">
                                  <div className="text-[9.5px] font-semibold uppercase tracking-wide text-slate-400 truncate">
                                    Terjual
                                  </div>
                                  <div className="text-[11px] font-bold text-slate-700 tabular-nums truncate">
                                    {Math.round(Number(item.total_qty ?? 0)).toLocaleString('id-ID')}
                                  </div>
                                </div>
                              </div>
                            </div>
                          </button>
                        );
                      })
                    ) : (
                      <div className="flex items-center justify-center rounded-xl border border-dashed border-slate-300 bg-white/60 px-3 py-8 text-center text-[11.5px] font-medium text-slate-400">
                        Tidak ada produk
                      </div>
                    )}
                  </div>

                  {/* Column Pagination */}
                  {catData.length > ITEMS_PER_PAGE && (
                    <div className="mt-auto px-3 py-2.5 border-t border-slate-200/80 bg-slate-50/70 flex items-center justify-between gap-2">
                      <button
                        type="button"
                        aria-label="Halaman sebelumnya"
                        onClick={() => handlePageChange(cluster.key, -1, totalPages)}
                        disabled={currentPage <= 1}
                        className="inline-flex h-7 w-7 items-center justify-center rounded-lg border border-slate-200 bg-white text-slate-600 hover:bg-blue-600 hover:text-white hover:border-blue-600 disabled:opacity-35 disabled:hover:bg-white disabled:hover:text-slate-600 disabled:hover:border-slate-200 disabled:cursor-not-allowed transition-colors cursor-pointer"
                      >
                        <ChevronLeft className="h-3.5 w-3.5" />
                      </button>
                      <span className="text-[11.5px] font-semibold text-slate-700 tabular-nums">
                        {currentPage} / {totalPages}
                      </span>
                      <button
                        type="button"
                        aria-label="Halaman berikutnya"
                        onClick={() => handlePageChange(cluster.key, 1, totalPages)}
                        disabled={currentPage >= totalPages}
                        className="inline-flex h-7 w-7 items-center justify-center rounded-lg border border-slate-200 bg-white text-slate-600 hover:bg-blue-600 hover:text-white hover:border-blue-600 disabled:opacity-35 disabled:hover:bg-white disabled:hover:text-slate-600 disabled:hover:border-slate-200 disabled:cursor-not-allowed transition-colors cursor-pointer"
                      >
                        <ChevronRight className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  )}
                </section>
              );
            })}
          </div>
        )}

        {/* Detail Modal */}
        {selectedProduct && (
          <div
            className="fixed inset-0 z-[1000] flex items-center justify-center bg-slate-900/55 backdrop-blur-[3px] p-4 sm:p-6"
            onClick={() => setSelectedProduct(null)}
          >
            <div
              className="w-full max-w-2xl max-h-[90vh] overflow-y-auto rounded-2xl bg-white shadow-2xl border border-slate-200"
              onClick={(e) => e.stopPropagation()}
            >
              <div className="flex items-start justify-between gap-4 border-b border-slate-200 bg-slate-50/90 px-5 py-4 sm:px-6">
                <div className="min-w-0">
                  <h3 className="text-[16px] sm:text-[18px] font-bold leading-snug text-slate-900 break-words">
                    {selectedProduct.product_name}
                  </h3>
                  <div className="mt-2 flex flex-wrap gap-2">
                    {selectedProduct.kinerja_hari && (
                      <span className="rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1 text-[11px] font-semibold text-rose-700">
                        {selectedProduct.kinerja_hari}
                      </span>
                    )}
                    {selectedProduct.kinerja_produk && (
                      <span className="rounded-lg border border-indigo-200 bg-indigo-50 px-2.5 py-1 text-[11px] font-semibold text-indigo-700">
                        {selectedProduct.kinerja_produk}
                      </span>
                    )}
                  </div>
                </div>
                <button
                  type="button"
                  aria-label="Tutup detail"
                  onClick={() => setSelectedProduct(null)}
                  className="shrink-0 inline-flex h-8 w-8 items-center justify-center rounded-lg border border-slate-200 bg-white text-slate-500 hover:bg-rose-500 hover:text-white hover:border-rose-500 transition-colors cursor-pointer"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>

              <div className="p-5 sm:p-6 space-y-5">
                {/* 3 Main Financial Metrics */}
                <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                  <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-3.5 min-w-0">
                    <div className="text-[10.5px] font-semibold uppercase tracking-wide text-slate-500">
                      Pendapatan Kotor
                    </div>
                    <div className="mt-1 text-[16px] font-bold text-slate-900 tabular-nums truncate">
                      {formatIDR(selectedProduct.revenue)}
                    </div>
                  </div>
                  <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-3.5 min-w-0">
                    <div className="text-[10.5px] font-semibold uppercase tracking-wide text-slate-500">
                      Total Biaya &amp; HPP
                    </div>
                    <div className="mt-1 text-[16px] font-bold text-rose-600 tabular-nums truncate">
                      {formatIDR(selectedProduct.total_cost)}
                    </div>
                  </div>
                  <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-3.5 min-w-0">
                    <div className="text-[10.5px] font-semibold uppercase tracking-wide text-slate-500">
                      Keuntungan Bersih
                    </div>
                    <div
                      className={`mt-1 text-[16px] font-bold tabular-nums truncate ${
                        selectedProduct.profit >= 0 ? 'text-emerald-600' : 'text-rose-600'
                      }`}
                    >
                      {formatIDR(selectedProduct.profit)}
                    </div>
                  </div>
                </div>

                <div>
                  <h4 className="mb-3 text-[12px] font-bold uppercase tracking-wider text-slate-500">
                    Rincian Efisiensi &amp; Performa
                  </h4>
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                    {[
                      { label: 'Total Terjual (Qty)', value: `${Math.round(selectedProduct.total_qty || 0).toLocaleString('id-ID')} Unit` },
                      { label: 'Skor Performa', value: `${selectedProduct.performa_score ?? 0} / 100` },
                      { label: 'Margin Keuntungan', value: `${Number(selectedProduct.margin_pct ?? 0).toFixed(1)}%` },
                      { label: 'Return on COGS', value: `${Number(selectedProduct.return_on_cogs ?? 0)}%` },
                      { label: 'ROAS (Return on Ad Spend)', value: `${Number(selectedProduct.roas_real ?? 0)}x` },
                      { label: 'Stabilitas Penjualan', value: `${Number(selectedProduct.stability ?? 0).toFixed(2)}` },
                    ].map((row) => (
                      <div
                        key={row.label}
                        className="flex items-center justify-between gap-3 rounded-xl border border-slate-200/80 bg-white px-3.5 py-2.5"
                      >
                        <span className="text-[12px] font-medium text-slate-500">{row.label}</span>
                        <span className="text-[12.5px] font-bold text-slate-800 tabular-nums">{row.value}</span>
                      </div>
                    ))}
                  </div>
                </div>

                <div>
                  <h4 className="mb-3 text-[12px] font-bold uppercase tracking-wider text-slate-500">
                    Struktur Biaya Finansial
                  </h4>
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                    {[
                      { label: 'Total HPP (COGS)', value: formatIDR(selectedProduct.cogs_cost || 0) },
                      { label: 'Biaya Iklan', value: formatIDR(selectedProduct.ad_cost) },
                      { label: 'Biaya Admin Shopee', value: formatIDR(selectedProduct.admin_fee_nominal) },
                      { label: 'Biaya Layanan Promo', value: formatIDR(selectedProduct.promo_nominal) },
                      { label: 'Biaya Gratis Ongkir', value: formatIDR(selectedProduct.shipping_nominal) },
                      { label: 'Biaya Pemrosesan Pesanan', value: formatIDR(selectedProduct.processing_nominal) },
                    ].map((row) => (
                      <div
                        key={row.label}
                        className="flex items-center justify-between gap-3 rounded-xl border border-slate-200/80 bg-white px-3.5 py-2.5"
                      >
                        <span className="text-[12px] font-medium text-slate-500">{row.label}</span>
                        <span className="text-[12.5px] font-bold text-slate-800 tabular-nums">{row.value}</span>
                      </div>
                    ))}
                  </div>
                </div>
              </div>
            </div>
          </div>
        )}
      </div>
    </>
  );
}
