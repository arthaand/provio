"use client";

import React, { useState, useEffect } from 'react';
import { useAuth } from '@/features/insight/auth-context';
import Topbar from '@/features/insight/components/Topbar';

export default function SalesProDetailView({
  title,
  dataKey,
  columns,
  initialSort = { key: '', direction: 'asc' },
  hideTopbar = false,
}: any) {
  const [data, setData] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<any>(null);
  const [searchTerm, setSearchTerm] = useState('');
  const [currentPage, setCurrentPage] = useState(1);
  const [sortConfig, setSortConfig] = useState(initialSort);
  const itemsPerPage = 15;

  const [selectedFilter1, setSelectedFilter1] = useState<any>(null);
  const [selectedFilter2, setSelectedFilter2] = useState<any>(null);

  const { authFetch } = useAuth();

  useEffect(() => {
    if (!authFetch) return;
    let cancelled = false;
    const fetchData = async () => {
      try {
        const res = await authFetch('/api/v1/insight/salespro/dashboard');
        if (!res.ok) throw new Error('Failed to fetch data');
        const json = await res.json();
        if (!cancelled) setData(json[dataKey] || []);
      } catch (err: any) {
        if (!cancelled) setError(err.message);
      } finally {
        if (!cancelled) setLoading(false);
      }
    };
    fetchData();
    return () => {
      cancelled = true;
    };
  }, [dataKey, authFetch]);

  const handleSort = (key: any) => {
    let direction = 'asc';
    if (sortConfig.key === key && sortConfig.direction === 'asc') {
      direction = 'desc';
    }
    setSortConfig({ key, direction });
    setCurrentPage(1);
  };

  const [isExporting, setIsExporting] = useState(false);

  const downloadCSV = () => {
    if (!data.length) return;
    setIsExporting(true);

    setTimeout(() => {
      const headers = columns.map((col: any) => col.label).join(',');
      const rows = data.map(item =>
        columns.map((col: any) => {
          const val = item[col.key] !== undefined && item[col.key] !== null ? item[col.key] : '';
          return `"${String(val).replace(/"/g, '""')}"`;
        }).join(',')
      ).join('\n');

      const csvContent = "\uFEFF" + headers + "\n" + rows; // Add UTF-8 BOM
      const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' });
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.setAttribute("href", url);
      link.setAttribute("download", `${dataKey}_${new Date().toISOString().slice(0, 10)}.csv`);
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      URL.revokeObjectURL(url);
      setIsExporting(false);
    }, 800);
  };

  const processedData = data.map(item => {
    const enriched = { ...item };

    // Enrich Variasi Terlaris with dynamic categories
    if (dataKey === 'variasi_terlaris') {
      const qty = item.total_terjual || 0;
      if (qty >= 500) enriched.terlaris_level = '🔥 Super Laris';
      else if (qty >= 100) enriched.terlaris_level = '⚡ Laris';
      else enriched.terlaris_level = '👍 Sedang';
    }

    // Enrich Distribusi Harga with dynamic categories
    if (dataKey === 'range_harga') {
      const pct = item.kontribusi_revenue_pct || 0;
      if (pct >= 20) enriched.revenue_level = '💎 Utama (>20%)';
      else if (pct >= 5) enriched.revenue_level = '✨ Menengah (5-20%)';
      else enriched.revenue_level = '💤 Rendah (<5%)';
    }

    return enriched;
  });

  const getFilterStats = (key: any): Record<string, number> => {
    const stats: Record<string, number> = {};
    processedData.forEach(item => {
      const val = item[key];
      if (val !== undefined && val !== null && val !== '') {
        stats[val] = (stats[val] || 0) + 1;
      }
    });
    return stats;
  };

  const filterConfig: Array<{
    key?: string;
    label: string;
    active: any;
    setActive: (v: any) => void;
    stats: Record<string, number>;
  }> = [];
  if (dataKey === 'moving_sales_induk' || dataKey === 'moving_sales_variasi') {
    filterConfig.push({
      key: 'kategori',
      label: 'Filter Kategori:',
      stats: getFilterStats('kategori'),
      active: selectedFilter1,
      setActive: (val: any) => { setSelectedFilter1(val); setCurrentPage(1); }
    });
  } else if (dataKey === 'variasi_terlaris') {
    filterConfig.push({
      key: 'terlaris_level',
      label: 'Filter Performa:',
      stats: getFilterStats('terlaris_level'),
      active: selectedFilter1,
      setActive: (val: any) => { setSelectedFilter1(val); setCurrentPage(1); }
    });
  } else if (dataKey === 'performa_induk' || dataKey === 'performa_variasi') {
    filterConfig.push({
      key: 'demand_status',
      label: 'Filter Demand:',
      stats: getFilterStats('demand_status'),
      active: selectedFilter1,
      setActive: (val: any) => { setSelectedFilter1(val); setCurrentPage(1); }
    });
    filterConfig.push({
      key: 'processing_status',
      label: 'Filter Proses:',
      stats: getFilterStats('processing_status'),
      active: selectedFilter2,
      setActive: (val: any) => { setSelectedFilter2(val); setCurrentPage(1); }
    });
  }

  const filteredData = processedData.filter(item => {
    // 1. Search filter
    const matchesSearch = Object.values(item).some(val =>
      String(val).toLowerCase().includes(searchTerm.toLowerCase())
    );
    if (!matchesSearch) return false;

    // 2. Filter 1
    if (selectedFilter1) {
      let key = '';
      if (dataKey.startsWith('moving_sales')) key = 'kategori';
      else if (dataKey === 'variasi_terlaris') key = 'terlaris_level';
      else if (dataKey.startsWith('performa')) key = 'demand_status';

      if (item[key] !== selectedFilter1) return false;
    }

    // 3. Filter 2
    if (selectedFilter2 && dataKey.startsWith('performa')) {
      if (item.processing_status !== selectedFilter2) return false;
    }

    return true;
  });

  const sortedData = [...filteredData].sort((a, b) => {
    if (!sortConfig.key) return 0;

    let aVal = a[sortConfig.key];
    let bVal = b[sortConfig.key];

    if (aVal === null || aVal === undefined) aVal = typeof bVal === 'number' ? 0 : '';
    if (bVal === null || bVal === undefined) bVal = typeof aVal === 'number' ? 0 : '';

    if (typeof aVal === 'string' && typeof bVal === 'string') {
      if (aVal.endsWith('%') && bVal.endsWith('%')) {
        const aNum = parseFloat(aVal);
        const bNum = parseFloat(bVal);
        if (!isNaN(aNum) && !isNaN(bNum)) {
          return sortConfig.direction === 'asc' ? aNum - bNum : bNum - aNum;
        }
      }
      return sortConfig.direction === 'asc' ? aVal.localeCompare(bVal) : bVal.localeCompare(aVal);
    }

    return sortConfig.direction === 'asc' ? aVal - bVal : bVal - aVal;
  });

  const paginatedData = sortedData.slice((currentPage - 1) * itemsPerPage, currentPage * itemsPerPage);
  const totalPages = Math.max(1, Math.ceil(sortedData.length / itemsPerPage));

  const getBadgeStyles = (text: any) => {
    if (!text || typeof text !== 'string') return { bg: 'rgba(241, 245, 249, 0.8)', color: '#475569', border: '1px solid #e2e8f0' };

    const upperText = text.toUpperCase();

    if (upperText.includes('HOT SELLER') || upperText.includes('HIGH')) {
      return { bg: 'rgba(16, 185, 129, 0.1)', color: '#10b981', border: '1px solid rgba(16, 185, 129, 0.2)' };
    }
    if (upperText.includes('FAST MOVING') || upperText.includes('FAST')) {
      return { bg: 'rgba(99, 102, 241, 0.1)', color: '#6366f1', border: '1px solid rgba(99, 102, 241, 0.2)' };
    }
    if (upperText.includes('STABLE') || upperText.includes('NORMAL')) {
      return { bg: 'rgba(59, 130, 246, 0.1)', color: '#3b82f6', border: '1px solid rgba(59, 130, 246, 0.2)' };
    }
    if (upperText.includes('SLOW') || upperText.includes('WARNING') || upperText.includes('MEDIUM')) {
      return { bg: 'rgba(245, 158, 11, 0.1)', color: '#f59e0b', border: '1px solid rgba(245, 158, 11, 0.2)' };
    }
    if (upperText.includes('DEAD') || upperText.includes('CRITICAL') || upperText.includes('LOW')) {
      return { bg: 'rgba(239, 68, 68, 0.1)', color: '#ef4444', border: '1px solid rgba(239, 68, 68, 0.2)' };
    }

    return { bg: 'rgba(241, 245, 249, 0.8)', color: '#475569', border: '1px solid #e2e8f0' };
  };

  const getFilterBadgeStyles = (text: any) => {
    if (!text || typeof text !== 'string') return { bg: '#f1f5f9', text: '#475569', border: '#e2e8f0', activeBorder: '#64748b', activeShadow: 'rgba(100, 116, 139, 0.2)' };

    const upperText = text.toUpperCase();

    if (upperText.includes('HOT SELLER') || upperText.includes('HIGH') || upperText.includes('SUPER') || upperText.includes('FAST') || upperText.includes('UTAMA')) {
      return { bg: '#ecfdf5', text: '#065f46', border: '#a7f3d0', activeBorder: '#047857', activeShadow: 'rgba(16, 185, 129, 0.2)' };
    }
    if (upperText.includes('STABLE') || upperText.includes('NORMAL') || upperText.includes('LARIS') || upperText.includes('MENENGAH')) {
      return { bg: '#eff6ff', text: '#1e40af', border: '#bfdbfe', activeBorder: '#2563eb', activeShadow: 'rgba(37, 99, 235, 0.2)' };
    }
    if (upperText.includes('SLOW') || upperText.includes('MEDIUM') || upperText.includes('SEDANG')) {
      return { bg: '#fffbeb', text: '#92400e', border: '#fde68a', activeBorder: '#d97706', activeShadow: 'rgba(245, 158, 11, 0.2)' };
    }
    if (upperText.includes('DEAD') || upperText.includes('CRITICAL') || upperText.includes('LOW') || upperText.includes('RENDAH')) {
      return { bg: '#fef2f2', text: '#991b1b', border: '#fca5a5', activeBorder: '#dc2626', activeShadow: 'rgba(239, 68, 68, 0.2)' };
    }

    return { bg: '#f1f5f9', text: '#475569', border: '#e2e8f0', activeBorder: '#64748b', activeShadow: 'rgba(100, 116, 139, 0.2)' };
  };

  const renderKpiIcon = (type: any) => {
    const strokeWidth = "2.5";
    switch (type) {
      case 'money':
        return (
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={strokeWidth} strokeLinecap="round" strokeLinejoin="round">
            <line x1="12" y1="1" x2="12" y2="23"></line>
            <path d="M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6"></path>
          </svg>
        );
      case 'qty':
        return (
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={strokeWidth} strokeLinecap="round" strokeLinejoin="round">
            <path d="M21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16z"></path>
            <polyline points="3.27 6.96 12 12.01 20.73 6.96"></polyline>
            <line x1="12" y1="22.08" x2="12" y2="12"></line>
          </svg>
        );
      case 'score':
        return (
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={strokeWidth} strokeLinecap="round" strokeLinejoin="round">
            <polyline points="23 6 13.5 15.5 8.5 10.5 1 18"></polyline>
            <polyline points="17 6 23 6 23 12"></polyline>
          </svg>
        );
      case 'status':
      case 'status_retur':
        return (
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={strokeWidth} strokeLinecap="round" strokeLinejoin="round">
            <circle cx="12" cy="8" r="7"></circle>
            <polyline points="8.21 13.89 7 23 12 20 17 23 15.79 13.88"></polyline>
          </svg>
        );
      default:
        return (
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={strokeWidth} strokeLinecap="round" strokeLinejoin="round">
            <path d="M20.59 13.41l-7.17 7.17a2 2 0 0 1-2.83 0L2 12V2h10l8.59 8.59a2 2 0 0 1 0 2.82z"></path>
            <line x1="7" y1="7" x2="7.01" y2="7"></line>
          </svg>
        );
    }
  };

  const getDisplayTitle = (rawTitle: any) => {
    if (rawTitle.includes('Velocity SKU Induk')) return '⚡ Velocity SKU Induk';
    if (rawTitle.includes('Velocity SKU Variasi')) return '📦 Velocity SKU Variasi';
    if (rawTitle.includes('Terlaris')) return '🏆 Variasi Terlaris';
    if (rawTitle.includes('Distribusi Harga')) return '📊 Distribusi Harga';
    if (rawTitle.includes('Performa SKU Induk')) return '🔥 Performa SKU Induk';
    if (rawTitle.includes('Performa SKU Variasi')) return '✨ Performa SKU Variasi';
    return rawTitle;
  };

  let kpis: any[] = [];
  if (data && data.length > 0) {
    if (dataKey === 'moving_sales_induk' || dataKey === 'moving_sales_variasi') {
      const totalVolume = data.reduce((acc, c) => acc + (c.total_qty || 0), 0);
      const avgScore = data.reduce((acc, c) => acc + (c.velocity_score || 0), 0) / data.length;
      const hotSellers = data.filter(c => (c.kategori || '').includes('HOT SELLER')).length;

      kpis = [
        { label: 'Total Volume Penjualan', value: totalVolume.toLocaleString('id-ID'), desc: 'Total kuantitas produk terjual', type: 'qty', colorClass: 'indigo' },
        { label: 'Avg Velocity Score', value: avgScore.toFixed(2), desc: 'Skor rata-rata perputaran stok', type: 'score', colorClass: 'blue' },
        { label: 'Hot Seller SKU', value: `${hotSellers} SKU`, desc: 'Produk dengan penjualan sangat cepat', type: 'status', colorClass: 'emerald' }
      ];
    } else if (dataKey === 'variasi_terlaris') {
      const totalRevenue = data.reduce((acc, c) => acc + (c.revenue || 0), 0);
      const totalVolume = data.reduce((acc, c) => acc + (c.total_terjual || 0), 0);
      const topVar = [...data].sort((a, b) => b.revenue - a.revenue)[0];
      const topVarName = topVar ? `${topVar.nama_produk} (${topVar.nama_variasi || '-'})` : '-';

      kpis = [
        { label: 'Total Revenue Terlaris', value: `Rp ${Math.round(totalRevenue).toLocaleString('id-ID')}`, desc: 'Total pendapatan dari variasi terlaris', type: 'money', colorClass: 'emerald' },
        { label: 'Total Volume Terjual', value: totalVolume.toLocaleString('id-ID') + ' unit', desc: 'Total unit variasi terkirim', type: 'qty', colorClass: 'indigo' },
        { label: 'Kontributor Utama', value: topVarName, desc: 'Variasi dengan revenue tertinggi', type: 'text', colorClass: 'purple' }
      ];
    } else if (dataKey === 'range_harga') {
      const totalRevenue = data.reduce((acc, c) => acc + (c.revenue || 0), 0);
      const totalOrders = data.reduce((acc, c) => acc + (c.total_order || 0), 0);
      const topRange = [...data].sort((a, b) => b.revenue - a.revenue)[0];
      const topRangeVal = topRange ? topRange.range_harga : '-';

      kpis = [
        { label: 'Total Revenue Terdistribusi', value: `Rp ${Math.round(totalRevenue).toLocaleString('id-ID')}`, desc: 'Total omzet di seluruh range harga', type: 'money', colorClass: 'emerald' },
        { label: 'Total Pesanan Masuk', value: totalOrders.toLocaleString('id-ID') + ' order', desc: 'Akumulasi seluruh transaksi', type: 'qty', colorClass: 'blue' },
        { label: 'Range Harga Terpopuler', value: topRangeVal, desc: 'Range harga penyumbang omzet terbesar', type: 'text', colorClass: 'indigo' }
      ];
    } else if (dataKey === 'performa_induk' || dataKey === 'performa_variasi') {
      const totalVolume = data.reduce((acc, c) => acc + (c.total_qty || 0), 0);
      const totalRevenue = data.reduce((acc, c) => acc + (c.revenue || 0), 0);
      const returnRateSum = data.reduce((acc, c) => {
        const rate = parseFloat(c.return_rate || '0');
        return acc + (isNaN(rate) ? 0 : rate);
      }, 0);
      const avgReturnRate = (returnRateSum / data.length).toFixed(2);

      kpis = [
        { label: 'Total Volume SKU', value: totalVolume.toLocaleString('id-ID') + ' unit', desc: 'Total unit terjual pada menu performa', type: 'qty', colorClass: 'indigo' },
        { label: 'Total Pendapatan', value: `Rp ${Math.round(totalRevenue).toLocaleString('id-ID')}`, desc: 'Total omzet kotor produk performa', type: 'money', colorClass: 'emerald' },
        { label: 'Rata-rata Rasio Retur', value: `${avgReturnRate}%`, desc: 'Persentase tingkat pengembalian barang', type: 'status_retur', colorClass: 'red' }
      ];
    }
  }

  if (loading) return (
    <div style={{ padding: '24px 28px', minHeight: '80vh', display: 'flex', flexDirection: 'column', fontFamily: 'Inter, system-ui, sans-serif' }}>
      <style dangerouslySetInnerHTML={{
        __html: `
        @keyframes shimmer {
          0% { background-position: -200% 0; }
          100% { background-position: 200% 0; }
        }
        .skeleton-shimmer {
          background: linear-gradient(90deg, #f1f5f9 25%, #e2e8f0 50%, #f1f5f9 75%);
          background-size: 200% 100%;
          animation: shimmer 1.5s infinite linear;
        }
      `}} />
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '28px' }}>
        <div>
          <div style={{ height: '24px', width: '250px', borderRadius: '6px', marginBottom: '8px' }} className="skeleton-shimmer" />
          <div style={{ height: '14px', width: '150px', borderRadius: '4px' }} className="skeleton-shimmer" />
        </div>
      </div>
      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: '16px', marginBottom: '24px' }}>
        {[1, 2, 3].map((i) => (
          <div key={i} style={{ background: 'white', borderRadius: '16px', padding: '20px', border: '1px solid #e5e7eb', height: '110px' }} className="skeleton-shimmer" />
        ))}
      </div>
      <div style={{ background: 'white', borderRadius: '16px', padding: '20px', border: '1px solid #e5e7eb', height: '350px' }} className="skeleton-shimmer" />
    </div>
  );

  if (error) return <div className="db-content" style={{ padding: '24px', color: 'red' }}>Error: {error}</div>;

  return (
    <>
      {!hideTopbar && <Topbar title={getDisplayTitle(title)} subtitle="Detail analisis data PROViO SalesPro" />}

      <div className={`${hideTopbar ? '' : 'db-content'} salespro-detail-container`}>

        {kpis.length > 0 && (
          <div className="kpi-grid">
            {kpis.map((kpi, index) => (
              <div className="kpi-card" key={index}>
                <div className={`kpi-icon-wrapper ${kpi.colorClass}`}>
                  {renderKpiIcon(kpi.type)}
                </div>
                <div className="kpi-info">
                  <span className="kpi-label">{kpi.label}</span>
                  <h3 className="kpi-value" title={kpi.value}>{kpi.value}</h3>
                  <p className="kpi-desc">{kpi.desc}</p>
                </div>
                <div className="kpi-bg-glow"></div>
              </div>
            ))}
          </div>
        )}

        <div className="chart-card">
          <div className="chart-card-header" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '12px', marginBottom: '16px' }}>
            <div className="chart-card-title">{title} ({sortedData.length})</div>
            <div style={{ display: 'flex', gap: '10px', alignItems: 'center' }}>
              {/* Search */}
              <div style={{ position: 'relative' }}>
                <span style={{ position: 'absolute', left: '10px', top: '50%', transform: 'translateY(-50%)', fontSize: '14px', color: '#94a3b8' }}>🔍</span>
                <input
                  type="text"
                  placeholder="Cari data..."
                  value={searchTerm}
                  onChange={(e) => { setSearchTerm(e.target.value); setCurrentPage(1); }}
                  style={{
                    paddingLeft: '32px', paddingRight: '12px', paddingTop: '8px', paddingBottom: '8px',
                    borderRadius: '10px', border: '1px solid #e2e8f0',
                    fontSize: '13px', width: '240px', outline: 'none'
                  }}
                />
              </div>

              {/* CSV Export Button */}
              <button
                onClick={downloadCSV}
                disabled={isExporting}
                style={{
                  padding: '8px 16px', fontSize: '12px', fontWeight: '600',
                  background: 'transparent', color: '#64748b',
                  border: '1px solid #e2e8f0', borderRadius: '10px',
                  cursor: isExporting ? 'not-allowed' : 'pointer',
                  display: 'flex', alignItems: 'center', gap: '6px',
                  transition: 'all 0.2s ease', height: '38px'
                }}
                onMouseEnter={e => { if (!isExporting) { e.currentTarget.style.borderColor = '#3b82f6'; e.currentTarget.style.color = '#3b82f6'; } }}
                onMouseLeave={e => { if (!isExporting) { e.currentTarget.style.borderColor = '#e2e8f0'; e.currentTarget.style.color = '#64748b'; } }}
              >
                {isExporting ? '⏳ Mengekspor...' : '⬇ Export CSV'}
              </button>
            </div>
          </div>

          {/* Dynamic Statistics Filters like in funnel page */}
          {filterConfig.length > 0 && (
            <div className="filter-wrapper">
              {filterConfig.map((cfg, idx) => (
                <div className="filter-row" key={idx} style={{ marginTop: idx > 0 ? '10px' : '0' }}>
                  <span className="filter-label-title">{cfg.label}</span>
                  <div className="badge-row">
                    {cfg.active && (
                      <button
                        onClick={() => cfg.setActive(null)}
                        className="reset-filter-btn"
                      >
                        ✕ Reset
                      </button>
                    )}
                    {Object.entries(cfg.stats).map(([val, count]) => {
                      const style = getFilterBadgeStyles(val);
                      const isActive = cfg.active === val;
                      const isDimmed = cfg.active && !isActive;
                      return (
                        <span
                          key={val}
                          onClick={() => cfg.setActive(isActive ? null : val)}
                          className={`stat-badge ${isActive ? 'active' : ''} ${isDimmed ? 'dimmed' : ''}`}
                          style={{
                            backgroundColor: style.bg,
                            color: style.text,
                            borderColor: isActive ? style.activeBorder : style.border,
                            borderWidth: isActive ? '2px' : '1px',
                            boxShadow: isActive ? `0 0 0 3px ${style.activeShadow}` : 'none',
                            transform: isActive ? 'scale(1.05)' : 'none'
                          }}
                        >
                          {val}: <strong style={{ fontWeight: '900', marginLeft: '2px' }}>{count}</strong>
                        </span>
                      );
                    })}
                  </div>
                </div>
              ))}
            </div>
          )}

          <div style={{ overflowX: 'auto' }}>
            <table className="stack-table sku-table">
              <thead>
                <tr>
                  <th style={{ width: '50px', textAlign: 'center' }}>#</th>
                  {columns.map((col: any) => {
                    const isRightAlign = col.isCurrency || typeof data[0]?.[col.key] === 'number';
                    return (
                      <th
                        key={col.key}
                        onClick={() => handleSort(col.key)}
                        style={{
                          cursor: 'pointer',
                          textAlign: isRightAlign ? 'right' : 'left'
                        }}
                      >
                        {col.label}
                        <span style={{
                          marginLeft: '4px',
                          opacity: sortConfig.key === col.key ? 1 : 0.3
                        }}>
                          {sortConfig.key === col.key ? (sortConfig.direction === 'asc' ? '↑' : '↓') : '↕'}
                        </span>
                      </th>
                    );
                  })}
                </tr>
              </thead>
              <tbody>
                {paginatedData.map((item, i) => (
                  <tr key={i}>
                    <td style={{ textAlign: 'center', color: '#94a3b8', fontSize: '12px' }}>
                      {(currentPage - 1) * itemsPerPage + i + 1}
                    </td>
                    {columns.map((col: any) => {
                      const isNumber = typeof item[col.key] === 'number';
                      const isRightAlign = col.isCurrency || isNumber;

                      let cellContent = item[col.key] !== null && item[col.key] !== undefined ? item[col.key] : '-';

                      if (col.isCurrency) {
                        cellContent = <span style={{ fontWeight: '600', color: '#10b981' }}>Rp {Math.round(item[col.key] || 0).toLocaleString('id-ID')}</span>;
                      } else if (col.isBadge) {
                        const styles = getBadgeStyles(item[col.key]);
                        cellContent = (
                          <span
                            className="badge"
                            style={{
                              backgroundColor: styles.bg,
                              color: styles.color,
                              border: styles.border,
                            }}
                          >
                            {item[col.key]}
                          </span>
                        );
                      } else if (col.key === 'nama_produk') {
                        cellContent = (
                          <div style={{ fontWeight: '600', color: '#0f172a', fontSize: '13px', whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis', maxWidth: '280px' }} title={item[col.key]}>
                            {item[col.key]}
                          </div>
                        );
                      } else if (col.key === 'nama_variasi') {
                        cellContent = (
                          <span style={{
                            fontWeight: '600', fontSize: '12px', color: '#4338ca',
                            background: '#e0e7ff', padding: '3px 8px', borderRadius: '6px'
                          }}>
                            {item[col.key]}
                          </span>
                        );
                      } else if (isNumber) {
                        const formatted = Number.isInteger(item[col.key])
                          ? item[col.key].toLocaleString('id-ID')
                          : item[col.key].toFixed(2);

                        cellContent = <span style={{ fontWeight: '600' }}>{formatted}</span>;
                      } else if (col.key.includes('pct') || col.key.includes('rate')) {
                        cellContent = <span style={{ fontWeight: '600', color: '#0284c7' }}>{item[col.key]}</span>;
                      }

                      return (
                        <td
                          key={col.key}
                          style={{ textAlign: isRightAlign ? 'right' : 'left' }}
                        >
                          {cellContent}
                        </td>
                      );
                    })}
                  </tr>
                ))}
                {!paginatedData.length && (
                  <tr>
                    <td colSpan={columns.length + 1} style={{ textAlign: 'center', padding: '40px', color: '#94a3b8' }}>
                      Data tidak ditemukan
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>

          {totalPages > 1 && (
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', padding: '16px 4px 4px', flexWrap: 'wrap', gap: '8px' }}>
              <div style={{ fontSize: '12px', color: '#94a3b8' }}>
                Menampilkan {Math.min((currentPage - 1) * itemsPerPage + 1, sortedData.length)}–{Math.min(currentPage * itemsPerPage, sortedData.length)} dari {sortedData.length} entri
              </div>
              <div style={{ display: 'flex', gap: '6px', alignItems: 'center' }}>
                <button
                  onClick={() => setCurrentPage(1)}
                  disabled={currentPage === 1}
                  className="page-btn"
                >«</button>
                <button
                  onClick={() => setCurrentPage(prev => Math.max(1, prev - 1))}
                  disabled={currentPage === 1}
                  className="page-btn"
                  style={{ width: 'auto', padding: '0 12px' }}
                >Prev</button>
                <span style={{ fontSize: '13px', fontWeight: '700', color: '#0f172a', padding: '0 8px' }}>
                  {currentPage} / {totalPages}
                </span>
                <button
                  onClick={() => setCurrentPage(prev => Math.min(totalPages, prev + 1))}
                  disabled={currentPage === totalPages}
                  className="page-btn"
                  style={{ width: 'auto', padding: '0 12px' }}
                >Next</button>
                <button
                  onClick={() => setCurrentPage(totalPages)}
                  disabled={currentPage === totalPages}
                  className="page-btn"
                >»</button>
              </div>
            </div>
          )}
        </div>
      </div>

      <style jsx>{`
        .salespro-detail-container {
          display: flex;
          flex-direction: column;
          gap: 16px;
          font-family: 'Inter', system-ui, sans-serif;
          margin-top: -10px;
        }

        .kpi-grid {
          display: grid;
          grid-template-columns: repeat(3, 1fr);
          gap: 16px;
          margin-bottom: 0;
        }
        
        .kpi-card {
          background: #ffffff;
          border-radius: 16px;
          padding: 16px 20px;
          border: 1px solid rgba(226, 232, 240, 0.8);
          box-shadow: 0 1px 3px 0 rgba(0, 0, 0, 0.02), 0 1px 2px -1px rgba(0, 0, 0, 0.01);
          transition: all 0.25s cubic-bezier(0.4, 0, 0.2, 1);
          display: flex;
          flex-direction: row;
          gap: 16px;
          align-items: center;
          position: relative;
          overflow: hidden;
        }
        
        .kpi-card:hover {
          transform: translateY(-2px);
          box-shadow: 0 12px 20px -8px rgba(99, 102, 241, 0.12);
          border-color: rgba(99, 102, 241, 0.4);
        }
        
        .kpi-icon-wrapper {
          width: 44px;
          height: 44px;
          border-radius: 12px;
          display: flex;
          align-items: center;
          justify-content: center;
          flex-shrink: 0;
          transition: transform 0.2s ease;
        }

        .kpi-card:hover .kpi-icon-wrapper {
          transform: scale(1.05);
        }

        .kpi-icon-wrapper.red { background: #fef2f2; color: #ef4444; }
        .kpi-icon-wrapper.blue { background: #eff6ff; color: #3b82f6; }
        .kpi-icon-wrapper.emerald { background: #ecfdf5; color: #10b981; }
        .kpi-icon-wrapper.indigo { background: #eef2ff; color: #6366f1; }
        .kpi-icon-wrapper.purple { background: #faf5ff; color: #a855f7; }
        
        .kpi-info {
          display: flex;
          flex-direction: column;
          z-index: 2;
          overflow: hidden;
          width: 100%;
        }
        
        .kpi-label {
          font-size: 11px;
          font-weight: 700;
          color: #64748b;
          text-transform: uppercase;
          letter-spacing: 0.06em;
        }
        
        .kpi-value {
          font-size: 20px;
          font-weight: 800;
          color: #0f172a;
          margin: 6px 0;
          white-space: nowrap;
          overflow: hidden;
          text-overflow: ellipsis;
        }
        
        .kpi-desc {
          font-size: 11px;
          color: #94a3b8;
          white-space: nowrap;
          overflow: hidden;
          text-overflow: ellipsis;
        }
        
        .kpi-bg-glow {
          position: absolute;
          width: 100px;
          height: 100px;
          background: radial-gradient(circle, rgba(99, 102, 241, 0.03) 0%, rgba(255,255,255,0) 70%);
          top: -30px;
          right: -30px;
          pointer-events: none;
          z-index: 1;
        }

        /* Filter Section Styles */
        .filter-wrapper {
          padding: 14px 0;
          border-bottom: 1px solid #f1f5f9;
          display: flex;
          flex-direction: column;
          gap: 10px;
          margin-bottom: 16px;
        }

        .filter-row {
          display: flex;
          align-items: center;
          gap: 12px;
          flex-wrap: wrap;
        }

        .filter-label-title {
          font-size: 12px;
          font-weight: 700;
          color: #475569;
          min-width: 100px;
        }

        .badge-row {
          display: flex;
          gap: 8px;
          flex-wrap: wrap;
          align-items: center;
        }

        .stat-badge {
          padding: 6px 12px;
          border-radius: 20px;
          font-size: 11.5px;
          font-weight: 700;
          border: 1px solid #cbd5e1;
          cursor: pointer;
          transition: all 0.2s;
          display: inline-flex;
          align-items: center;
          user-select: none;
        }

        .stat-badge:hover {
          transform: translateY(-1px);
        }

        .stat-badge.dimmed {
          opacity: 0.35;
        }

        .reset-filter-btn {
          background: #f1f5f9;
          border: 1px solid #e2e8f0;
          color: #64748b;
          font-size: 11.5px;
          font-weight: 700;
          padding: 5px 10px;
          border-radius: 20px;
          cursor: pointer;
          transition: all 0.2s;
        }

        .reset-filter-btn:hover {
          background: #e2e8f0;
          color: #0f172a;
        }

        .badge {
          padding: 4px 10px;
          border-radius: 8px;
          font-size: 11px;
          font-weight: 700;
          display: inline-block;
          white-space: nowrap;
          letter-spacing: 0.02em;
        }

        .page-btn {
          width: 32px;
          height: 32px;
          border-radius: 8px;
          border: 1px solid #e2e8f0;
          background: white;
          color: #0f172a;
          display: flex;
          align-items: center;
          justify-content: center;
          cursor: pointer;
          transition: all 0.2s;
          font-weight: 800;
          font-size: 12px;
        }
        
        .page-btn:hover:not(:disabled) {
          border-color: #0f172a;
          background: #f8fafc;
        }
        
        .page-btn:disabled {
          opacity: 0.3;
          cursor: not-allowed;
        }

        @keyframes spin {
          from { transform: rotate(0deg); }
          to { transform: rotate(360deg); }
        }

        @media (max-width: 900px) {
          .kpi-grid {
            grid-template-columns: 1fr;
          }
        }
      `}</style>
    </>
  );
}
