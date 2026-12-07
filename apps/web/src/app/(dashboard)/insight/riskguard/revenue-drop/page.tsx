"use client";
import React, { useState, useEffect } from 'react';
import { useAuth } from '@/features/insight/auth-context';
import Topbar from '@/features/insight/components/Topbar';

export default function RiskRevenueDropPage() {
  const { authFetch } = useAuth();
  const [data, setData] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [search, setSearch] = useState("");
  const [sortConfig, setSortConfig] = useState({ key: 'total_revenue', direction: 'desc' });
  const [currentPage, setCurrentPage] = useState(1);
  const [itemsPerPage] = useState(10);
  const [isExporting, setIsExporting] = useState(false);
  const [selectedRiskFilter, setSelectedRiskFilter] = useState<any>(null);

  useEffect(() => {
    // Check sessionStorage cache first
    const cachedData = sessionStorage.getItem('provio_riskguard_revenue_drop_cache');
    let hasCache = false;
    if (cachedData) {
      try {
        setData(JSON.parse(cachedData) || []);
        setLoading(false); // Instantly loaded!
        hasCache = true;
      } catch (e: any) {
        console.error('Failed to parse cached RiskGuard revenue drop:', e);
      }
    }

    authFetch('/api/v1/insight/riskguard/revenue-drop')
      .then(res => res.json())
      .then(json => {
        const freshData = Array.isArray(json) ? json : [];
        setData(freshData);
        try {
          sessionStorage.setItem('provio_riskguard_revenue_drop_cache', JSON.stringify(freshData));
        } catch (e: any) {
          console.warn("Storage quota exceeded, skipping cache save.");
        }
        setLoading(false);
      });
  }, []);

  const handleSort = (key: any) => {
    let direction = 'desc';
    if (sortConfig.key === key && sortConfig.direction === 'desc') {
      direction = 'asc';
    }
    setSortConfig({ key, direction });
  };

  const downloadCSV = () => {
    if (!filtered.length) return;
    setIsExporting(true);
    setTimeout(() => {
      const headers = ["Produk", "Variasi", "Total Revenue", "Revenue Rank %", "Decline %", "Risk Level"];
      const csvContent = [
        headers.join(","),
        ...filtered.map(item => [
          `"${item.nama_produk}"`,
          `"${item.nama_variasi}"`,
          item.total_revenue,
          item.revenue_rank_pct,
          item.decline_pct,
          item.risk_level
        ].join(","))
      ].join("\n");

      const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' });
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.setAttribute("download", `risk_revenue_drop_${new Date().toISOString().split('T')[0]}.csv`);
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      URL.revokeObjectURL(url);
      setIsExporting(false);
    }, 800);
  };

  const sortedData = [...data].sort((a, b) => {
    if (a[sortConfig.key] < b[sortConfig.key]) return sortConfig.direction === 'asc' ? -1 : 1;
    if (a[sortConfig.key] > b[sortConfig.key]) return sortConfig.direction === 'asc' ? 1 : -1;
    return 0;
  });

  const filtered = sortedData.filter(d => {
    const matchesSearch = d.nama_produk.toLowerCase().includes(search.toLowerCase()) ||
                          d.nama_variasi.toLowerCase().includes(search.toLowerCase());
    
    if (!matchesSearch) return false;
    
    if (selectedRiskFilter) {
      if (selectedRiskFilter === 'critical') return d.risk_level.includes('CRITICAL') || d.risk_level.includes('🟥');
      if (selectedRiskFilter === 'high_risk') return d.risk_level.includes('HIGH RISK') || d.risk_level.includes('🟧');
      if (selectedRiskFilter === 'warning') return d.risk_level.includes('WARNING') || d.risk_level.includes('🟨');
      if (selectedRiskFilter === 'low_risk') return d.risk_level.includes('LOW RISK') || d.risk_level.includes('🟩');
    }
    return true;
  });

  const stats = data.reduce((acc, item) => {
    const r = item.risk_level || '';
    if (r.includes('CRITICAL') || r.includes('🟥')) acc.critical++;
    else if (r.includes('HIGH RISK') || r.includes('🟧')) acc.high_risk++;
    else if (r.includes('WARNING') || r.includes('🟨')) acc.warning++;
    else if (r.includes('LOW RISK') || r.includes('🟩')) acc.low_risk++;
    return acc;
  }, { critical: 0, high_risk: 0, warning: 0, low_risk: 0 });

  const indexOfLastItem = currentPage * itemsPerPage;
  const indexOfFirstItem = indexOfLastItem - itemsPerPage;
  const currentItems = filtered.slice(indexOfFirstItem, indexOfLastItem);
  const totalPages = Math.ceil(filtered.length / itemsPerPage);

  if (loading) return (
    <div style={{ display: 'flex', height: '80vh', alignItems: 'center', justifyContent: 'center' }}>
      <p style={{ color: '#e11d48', fontWeight: '800', letterSpacing: '0.15em' }}>IDENTIFYING FINANCIAL DRIFT...</p>
    </div>
  );

  return (
    <>
      <Topbar
        title="Revenue Drop Risk"
        subtitle="Detect high-performing products experiencing sudden and severe revenue decay."
      />
      <div style={{ padding: '24px', background: '#f8fafc', minHeight: '100vh' }}>
        <div className="premium-card" style={{ padding: '32px' }}>
          <div style={{ marginBottom: '32px', display: 'flex', gap: '12px', alignItems: 'center', flexWrap: 'wrap' }}>
            <div style={{ position: 'relative', flex: 1, maxWidth: '400px' }}>
              <input
                type="text"
                placeholder="Search products..."
                className="premium-input"
                style={{ width: '100%' }}
                value={search}
                onChange={(e) => { setSearch(e.target.value); setCurrentPage(1); }}
              />
            </div>
            <button
              onClick={downloadCSV}
              disabled={isExporting}
              className="export-btn"
            >
              {isExporting ? (
                <>
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round" style={{ animation: 'spin 1s linear infinite' }}>
                    <path d="M21 12a9 9 0 1 1-6.219-8.56"></path>
                  </svg>
                  Processing...
                </>
              ) : (
                <>
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                    <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
                    <polyline points="7 10 12 15 17 10" />
                    <line x1="12" x2="12" y1="15" y2="3" />
                  </svg>
                  Export CSV
                </>
              )}
            </button>

            {/* Risk Status Stats Quick view */}
            <div style={{ display: 'flex', gap: '8px', alignItems: 'center', marginLeft: 'auto', flexWrap: 'wrap' }}>
              <span style={{ fontSize: '10px', fontWeight: '800', color: '#94a3b8', textTransform: 'uppercase', marginRight: '4px', letterSpacing: '0.05em' }}>
                Statistik Status Risiko:
              </span>
              {selectedRiskFilter && (
                <button
                  onClick={() => { setSelectedRiskFilter(null); setCurrentPage(1); }}
                  style={{
                    background: '#f1f5f9',
                    color: '#64748b',
                    border: 'none',
                    padding: '4px 8px',
                    borderRadius: '6px',
                    fontSize: '10px',
                    fontWeight: '700',
                    cursor: 'pointer',
                    marginRight: '6px',
                    display: 'flex',
                    alignItems: 'center',
                    gap: '4px',
                    transition: 'all 0.2s'
                  }}
                  onMouseEnter={(e) => { e.currentTarget.style.background = '#e2e8f0'; e.currentTarget.style.color = '#334155'; }}
                  onMouseLeave={(e) => { e.currentTarget.style.background = '#f1f5f9'; e.currentTarget.style.color = '#64748b'; }}
                >
                  ✕ Reset
                </button>
              )}
              <div style={{ display: 'flex', gap: '6px', alignItems: 'center', flexWrap: 'wrap' }}>
                <span
                  onClick={() => {
                    setSelectedRiskFilter((prev: any) => prev === 'critical' ? null : 'critical');
                    setCurrentPage(1);
                  }}
                  className={`stat-badge stat-badge-critical ${selectedRiskFilter === 'critical' ? 'active' : ''} ${selectedRiskFilter && selectedRiskFilter !== 'critical' ? 'dimmed' : ''}`}
                >
                  🟥 CRITICAL: <strong style={{ fontWeight: '900' }}>{stats.critical}</strong>
                </span>
                <span
                  onClick={() => {
                    setSelectedRiskFilter((prev: any) => prev === 'high_risk' ? null : 'high_risk');
                    setCurrentPage(1);
                  }}
                  className={`stat-badge stat-badge-high-risk ${selectedRiskFilter === 'high_risk' ? 'active' : ''} ${selectedRiskFilter && selectedRiskFilter !== 'high_risk' ? 'dimmed' : ''}`}
                >
                  🟧 HIGH RISK: <strong style={{ fontWeight: '900' }}>{stats.high_risk}</strong>
                </span>
                <span
                  onClick={() => {
                    setSelectedRiskFilter((prev: any) => prev === 'warning' ? null : 'warning');
                    setCurrentPage(1);
                  }}
                  className={`stat-badge stat-badge-warning ${selectedRiskFilter === 'warning' ? 'active' : ''} ${selectedRiskFilter && selectedRiskFilter !== 'warning' ? 'dimmed' : ''}`}
                >
                  🟨 WARNING: <strong style={{ fontWeight: '900' }}>{stats.warning}</strong>
                </span>
                <span
                  onClick={() => {
                    setSelectedRiskFilter((prev: any) => prev === 'low_risk' ? null : 'low_risk');
                    setCurrentPage(1);
                  }}
                  className={`stat-badge stat-badge-low-risk ${selectedRiskFilter === 'low_risk' ? 'active' : ''} ${selectedRiskFilter && selectedRiskFilter !== 'low_risk' ? 'dimmed' : ''}`}
                >
                  🟩 LOW RISK: <strong style={{ fontWeight: '900' }}>{stats.low_risk}</strong>
                </span>
              </div>
            </div>
          </div>

          <div style={{ overflowX: 'auto' }}>
            <table className="premium-table">
              <thead>
                <tr>
                  <th onClick={() => handleSort('nama_produk')} style={{ cursor: 'pointer' }}>Product & Variation {sortConfig.key === 'nama_produk' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}</th>
                  <th onClick={() => handleSort('total_revenue')} style={{ textAlign: 'right', cursor: 'pointer' }}>Total Revenue {sortConfig.key === 'total_revenue' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}</th>
                  <th onClick={() => handleSort('revenue_rank_pct')} style={{ textAlign: 'center', cursor: 'pointer' }}>Market Rank {sortConfig.key === 'revenue_rank_pct' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}</th>
                  <th onClick={() => handleSort('decline_pct')} style={{ textAlign: 'center', cursor: 'pointer' }}>Drop (%) {sortConfig.key === 'decline_pct' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}</th>
                  <th onClick={() => handleSort('risk_level')} style={{ textAlign: 'center', cursor: 'pointer' }}>Risk Status {sortConfig.key === 'risk_level' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}</th>
                </tr>
              </thead>
              <tbody>
                {currentItems.map((item, i) => (
                  <tr key={i}>
                    <td>
                      <div style={{ fontWeight: '700', color: '#1e293b' }}>{item.nama_produk}</div>
                      <div style={{ fontSize: '11px', color: '#94a3b8', fontWeight: '600' }}>{item.nama_variasi}</div>
                    </td>
                    <td style={{ textAlign: 'right', fontWeight: '900', color: '#0f172a' }}>Rp {item.total_revenue.toLocaleString()}</td>
                    <td style={{ textAlign: 'center' }}>
                      <div style={{ padding: '4px 10px', background: '#f1f5f9', color: '#475569', borderRadius: '6px', fontWeight: '800', fontSize: '12px', display: 'inline-block' }}>
                        Top {item.revenue_rank_pct}%
                      </div>
                    </td>
                    <td style={{ textAlign: 'center', fontWeight: '900', color: '#e11d48' }}>{item.decline_pct}%</td>
                    <td style={{ textAlign: 'center' }}>
                      <span style={{
                        padding: '6px 12px',
                        borderRadius: '8px',
                        fontSize: '11px',
                        fontWeight: '800',
                        background: item.risk_level.includes('CRITICAL') || item.risk_level.includes('🟥') ? '#fef2f2' : 
                                    (item.risk_level.includes('HIGH RISK') || item.risk_level.includes('🟧') ? '#fff7ed' : 
                                    (item.risk_level.includes('WARNING') || item.risk_level.includes('🟨') ? '#fffbeb' : '#f0fdf4')),
                        color: item.risk_level.includes('CRITICAL') || item.risk_level.includes('🟥') ? '#991b1b' : 
                               (item.risk_level.includes('HIGH RISK') || item.risk_level.includes('🟧') ? '#9a3412' : 
                               (item.risk_level.includes('WARNING') || item.risk_level.includes('🟨') ? '#92400e' : '#166534')),
                      }}>
                        {item.risk_level}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <div style={{ marginTop: '32px', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <div style={{ fontSize: '13px', color: '#94a3b8', fontWeight: '500' }}>
              Showing <span style={{ color: '#1e293b', fontWeight: '700' }}>{indexOfFirstItem + 1}-{Math.min(indexOfLastItem, filtered.length)}</span> of {filtered.length} entries
            </div>
            <div style={{ display: 'flex', gap: '6px' }}>
              <button disabled={currentPage === 1} onClick={() => setCurrentPage(prev => prev - 1)} className="page-btn">Prev</button>
              {[...Array(totalPages)].map((_, i) => (
                (i + 1 === 1 || i + 1 === totalPages || Math.abs(currentPage - (i + 1)) <= 1) && (
                  <button key={i} onClick={() => setCurrentPage(i + 1)} className={`page-btn ${currentPage === i + 1 ? 'active' : ''}`}>{i + 1}</button>
                )
              ))}
              <button disabled={currentPage === totalPages} onClick={() => setCurrentPage(prev => prev + 1)} className="page-btn">Next</button>
            </div>
          </div>
        </div>

        <style jsx>{`
        .premium-card { background: white; border-radius: 24px; box-shadow: 0 10px 15px -3px rgb(0 0 0 / 0.05); border: 1px solid #f1f5f9; }
        .premium-input { width: 320px; padding: 12px 20px; border-radius: 12px; border: 1px solid #e2e8f0; background: #f8fafc; font-size: 14px; font-weight: 500; outline: none; transition: all 0.2s; }
        .premium-input:focus { border-color: #e11d48; background: white; box-shadow: 0 0 0 4px rgb(225 29 72 / 0.1); }
        .export-btn { padding: 0 18px; height: 42px; font-size: 13px; background: transparent; color: #64748b; border: 1px solid #e2e8f0; border-radius: 10px; font-weight: 600; cursor: pointer; display: flex; align-items: center; gap: 8px; transition: all 0.2s ease; white-space: nowrap; }
        .export-btn:hover:not(:disabled) { border-color: #6366f1; color: #6366f1; }
        .export-btn:disabled { background: #f1f5f9; color: #94a3b8; cursor: not-allowed; }
        @keyframes spin { to { transform: rotate(360deg); } }
        .premium-table { width: 100%; border-collapse: separate; border-spacing: 0 8px; }
        .premium-table th { padding: 12px 16px; color: #94a3b8; font-size: 11px; font-weight: 800; text-transform: uppercase; letter-spacing: 0.1em; }
        .premium-table td { padding: 16px; background: #fcfdfe; border-top: 1px solid #f1f5f9; border-bottom: 1px solid #f1f5f9; font-size: 14px; }
        .premium-table tr td:first-child { border-left: 1px solid #f1f5f9; border-top-left-radius: 12px; border-bottom-left-radius: 12px; }
        .premium-table tr td:last-child { border-right: 1px solid #f1f5f9; border-top-right-radius: 12px; border-bottom-right-radius: 12px; }
        .page-btn { padding: 8px 14px; border-radius: 10px; border: 1px solid #e2e8f0; background: white; color: #475569; font-weight: 700; font-size: 13px; cursor: pointer; transition: all 0.2s; }
        .page-btn.active { background: #e11d48; color: white; border-color: #e11d48; }
        .page-btn:disabled { opacity: 0.5; cursor: not-allowed; }

        .stat-badge {
          padding: 5px 12px;
          border-radius: 8px;
          font-size: 11px;
          font-weight: 800;
          display: flex;
          align-items: center;
          gap: 4px;
          cursor: pointer;
          transition: all 0.2s ease;
          border: 1px solid transparent;
          user-select: none;
        }
        .stat-badge:hover {
          transform: translateY(-1px);
        }
        .stat-badge.dimmed {
          opacity: 0.45;
        }
        .stat-badge.dimmed:hover {
          opacity: 0.8;
        }
        .stat-badge-critical {
          background: #fef2f2;
          color: #991b1b;
          border-color: #fecaca;
        }
        .stat-badge-critical.active {
          border-color: #991b1b;
          border-width: 2px;
          box-shadow: 0 0 0 3px rgba(153, 27, 27, 0.2);
          transform: scale(1.05);
        }
        .stat-badge-high-risk {
          background: #fff7ed;
          color: #c2410c;
          border-color: #fed7aa;
        }
        .stat-badge-high-risk.active {
          border-color: #c2410c;
          border-width: 2px;
          box-shadow: 0 0 0 3px rgba(194, 65, 12, 0.2);
          transform: scale(1.05);
        }
        .stat-badge-warning {
          background: #fffbeb;
          color: #92400e;
          border-color: #fde68a;
        }
        .stat-badge-warning.active {
          border-color: #92400e;
          border-width: 2px;
          box-shadow: 0 0 0 3px rgba(146, 64, 14, 0.2);
          transform: scale(1.05);
        }
        .stat-badge-low-risk {
          background: #f0fdf4;
          color: #166534;
          border-color: #bbf7d0;
        }
        .stat-badge-low-risk.active {
          border-color: #166534;
          border-width: 2px;
          box-shadow: 0 0 0 3px rgba(22, 101, 52, 0.2);
          transform: scale(1.05);
        }
      `}</style>
      </div>
    </>
  );
}
