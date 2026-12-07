"use client";

import React, { useState, useEffect } from 'react';
import { useAuth } from '@/features/insight/auth-context';
import Topbar from '@/features/insight/components/Topbar';

export default function DeadStockPage() {
  const { authFetch } = useAuth();
  const [data, setData] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<any>(null);
  const [search, setSearch] = useState("");
  const [sortConfig, setSortConfig] = useState({ key: 'cogs', direction: 'desc' });
  const [currentPage, setCurrentPage] = useState(1);
  const [isExporting, setIsExporting] = useState(false);
  const itemsPerPage = 10;

  useEffect(() => {
    // Check sessionStorage cache first
    const cachedData = sessionStorage.getItem('provio_riskguard_dead_stock_cache');
    let hasCache = false;
    if (cachedData) {
      try {
        setData(JSON.parse(cachedData) || []);
        setLoading(false); // Instantly loaded!
        hasCache = true;
      } catch (e: any) {
        console.error('Failed to parse cached RiskGuard dead stock:', e);
      }
    }

    const fetchData = async () => {
      try {
        const res = await authFetch('/api/v1/insight/riskguard/dead-stock');
        if (!res.ok) throw new Error("Failed to fetch dead stock data");
        const json = await res.json();
        const freshData = Array.isArray(json) ? json : [];
        setData(freshData);
        try {
          sessionStorage.setItem('provio_riskguard_dead_stock_cache', JSON.stringify(freshData));
        } catch (e: any) {
          console.warn("Storage quota exceeded, skipping cache save.");
        }
      } catch (err: any) {
        setError(err.message);
      } finally {
        setLoading(false);
      }
    };
    fetchData();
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
      const headers = ["Nama Produk", "SKU", "Parent SKU", "COGS (Rp)", "Notes", "Tanggal Dibuat"];
      const csvContent = [
        headers.join(","),
        ...filtered.map(item => [
          `"${(item.name || '').replace(/"/g, '""')}"`,
          `"${item.variation_sku || ''}"`,
          `"${item.parent_sku || ''}"`,
          Math.round(item.cogs || 0),
          `"${(item.notes || '').replace(/"/g, '""')}"`,
          item.created_at ? new Date(item.created_at).toISOString().split('T')[0] : ''
        ].join(","))
      ].join("\n");

      const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' });
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.setAttribute("download", `Dead_Stock_Report_${new Date().toISOString().split('T')[0]}.csv`);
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

  const filtered = sortedData.filter(d =>
    (d.name || "").toLowerCase().includes(search.toLowerCase()) ||
    (d.variation_sku || "").toLowerCase().includes(search.toLowerCase())
  );

  const indexOfLastItem = currentPage * itemsPerPage;
  const indexOfFirstItem = indexOfLastItem - itemsPerPage;
  const currentItems = filtered.slice(indexOfFirstItem, indexOfLastItem);
  const totalPages = Math.ceil(filtered.length / itemsPerPage);

  // Compute Dead Stock Metrics
  const totalItems = filtered.length;
  const totalCogsDecline = filtered.reduce((acc, curr) => acc + (curr.cogs || 0), 0);
  const avgCogs = totalItems > 0 ? Math.round(totalCogsDecline / totalItems) : 0;
  const maxCogsItem = filtered.length > 0 ? filtered.reduce((prev, current) => ((prev.cogs || 0) > (current.cogs || 0)) ? prev : current) : null;

  const SortIcon = ({ column }: any) => {
    if (sortConfig.key !== column) return <span style={{ opacity: 0.3, marginLeft: '4px' }}>↕</span>;
    return <span style={{ marginLeft: '4px' }}>{sortConfig.direction === 'asc' ? '↑' : '↓'}</span>;
  };

  return (
    <div className="db-container">
      <div className="db-content-wrapper" style={{ flex: 1, display: 'flex', flexDirection: 'column' }}>
        <Topbar
          title="Resiko Dead Stok 🚨"
          subtitle="Analisis produk stagnan yang terdaftar di Product Cost tetapi belum memiliki catatan penjualan di Shopee."
        />
        <div className="db-content" style={{ padding: '24px' }}>
          
          {/* KPI CARDS (Minimalist Status Cards) */}
          <div style={{ display: 'grid', gridTemplateColumns: '1fr', gap: '20px', marginBottom: '28px', maxWidth: '300px' }}>
            <div className="premium-card kpi-card-min" style={{ background: '#ffffff', padding: '24px', borderRadius: '12px', border: '1px solid #e2e8f0', borderLeft: '4px solid #f43f5e', boxShadow: '0 1px 3px 0 rgba(0, 0, 0, 0.05)' }}>
              <span style={{ fontSize: '10px', fontWeight: '700', color: '#64748b', textTransform: 'uppercase', letterSpacing: '0.1em' }}>Total Item Dead Stok</span>
              <div style={{ fontSize: '24px', fontWeight: '800', color: '#f43f5e', marginTop: '8px', letterSpacing: '-0.02em' }}>{totalItems} SKU</div>
              <span style={{ fontSize: '11px', color: '#94a3b8', marginTop: '6px', display: 'block' }}>0 Penjualan tercatat di database</span>
            </div>
          </div>

          {/* MAIN CONTENT CARD */}
          <div className="chart-card">
            <div className="chart-card-header" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '16px' }}>
              <div className="chart-card-title">Daftar Dead Stok ({filtered.length})</div>
              <div style={{ display: 'flex', gap: '12px', alignItems: 'center' }}>
                <input
                  type="text"
                  placeholder="Cari nama produk atau kode SKU..."
                  value={search}
                  onChange={(e) => { setSearch(e.target.value); setCurrentPage(1); }}
                  style={{
                    padding: '8px 12px',
                    borderRadius: '8px',
                    border: '1px solid #e2e8f0',
                    fontSize: '13px',
                    width: '250px'
                  }}
                />
                <button
                  onClick={downloadCSV}
                  disabled={isExporting || filtered.length === 0}
                  style={{
                    padding: '8px 16px',
                    fontSize: '12px',
                    background: isExporting ? '#f1f5f9' : 'transparent',
                    color: isExporting ? '#94a3b8' : '#64748b',
                    border: '1px solid #e2e8f0',
                    borderRadius: '10px',
                    fontWeight: '600',
                    cursor: (isExporting || filtered.length === 0) ? 'not-allowed' : 'pointer',
                    display: 'flex',
                    alignItems: 'center',
                    gap: '8px',
                    transition: 'all 0.2s ease',
                    height: '38px'
                  }}
                  onMouseEnter={(e) => { if (!isExporting && filtered.length > 0) { e.currentTarget.style.borderColor = '#2563eb'; e.currentTarget.style.color = '#2563eb'; } }}
                  onMouseLeave={(e) => { if (!isExporting && filtered.length > 0) { e.currentTarget.style.borderColor = '#e2e8f0'; e.currentTarget.style.color = '#64748b'; } }}
                >
                  {isExporting ? (
                    <>
                      <svg className="animate-spin" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round" style={{ animation: 'spin 1s linear infinite' }}>
                        <path d="M21 12a9 9 0 1 1-6.219-8.56"></path>
                      </svg>
                      <span>Menyimpan...</span>
                    </>
                  ) : (
                    <>
                      <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                        <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path>
                        <polyline points="7 10 12 15 17 10"></polyline>
                        <line x1="12" y1="15" x2="12" y2="3"></line>
                      </svg>
                      <span>Download CSV</span>
                    </>
                  )}
                </button>
              </div>
            </div>

            {loading ? (
              <div style={{ padding: '60px', textAlign: 'center', display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center' }}>
                <div className="db-loader" style={{ marginBottom: '16px' }}></div>
                <p style={{ color: '#6366f1', fontWeight: '800', letterSpacing: '0.15em' }}>MENGANALISIS DEAD STOK...</p>
              </div>
            ) : error ? (
              <div style={{ padding: '40px', textAlign: 'center', color: '#ef4444', fontWeight: '600' }}>Error: {error}</div>
            ) : (
              <>
                <div style={{ overflowX: 'auto' }}>
                  <table className="sku-table">
                    <thead>
                      <tr>
                        <th style={{ width: '60px' }}>No</th>
                        <th onClick={() => handleSort('name')} style={{ cursor: 'pointer' }}>
                          Nama Produk / Variasi <SortIcon column="name" />
                        </th>
                        <th onClick={() => handleSort('variation_sku')} style={{ cursor: 'pointer' }}>
                          SKU Code <SortIcon column="variation_sku" />
                        </th>
                        <th onClick={() => handleSort('parent_sku')} style={{ cursor: 'pointer' }}>
                          Parent SKU <SortIcon column="parent_sku" />
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {currentItems.length > 0 ? (
                        currentItems.map((item, idx) => {
                          const itemNumber = indexOfFirstItem + idx + 1;
                          return (
                            <tr key={item.id}>
                              <td style={{ fontWeight: '700', color: '#94a3b8' }}>{itemNumber}</td>
                              <td>
                                <div style={{ fontWeight: '600', color: '#0f172a', lineHeight: '1.4' }}>{item.name}</div>
                                {item.notes && <div style={{ fontSize: '11px', color: '#94a3b8', marginTop: '3px' }}>Notes: {item.notes}</div>}
                              </td>
                              <td>
                                <span style={{ fontSize: '11px', fontWeight: '600', color: '#4f46e5', background: '#f5f3ff', padding: '3px 8px', borderRadius: '6px', border: '1px solid #ede9fe' }}>
                                  {item.variation_sku}
                                </span>
                              </td>
                              <td style={{ fontSize: '12px', fontWeight: '500', color: '#64748b' }}>{item.parent_sku || '-'}</td>
                            </tr>
                          );
                        })
                      ) : (
                        <tr>
                          <td colSpan={4} style={{ padding: '40px', textAlign: 'center', color: '#94a3b8', fontSize: '13px', fontWeight: '600' }}>
                            Tidak ada item dead stok yang ditemukan.
                          </td>
                        </tr>
                      )}
                    </tbody>
                  </table>
                </div>

                {/* Pagination Controls */}
                {totalPages > 1 && (
                  <div style={{ display: 'flex', justifyContent: 'center', alignItems: 'center', gap: '8px', marginTop: '16px', padding: '8px' }}>
                    <button
                      onClick={() => setCurrentPage(prev => Math.max(1, prev - 1))}
                      disabled={currentPage === 1}
                      style={{ padding: '6px 12px', borderRadius: '6px', border: '1px solid #e2e8f0', background: 'white', cursor: currentPage === 1 ? 'not-allowed' : 'pointer' }}
                    >
                      Prev
                    </button>
                    <span style={{ fontSize: '13px', fontWeight: '600' }}>Halaman {currentPage} dari {totalPages}</span>
                    <button
                      onClick={() => setCurrentPage(prev => Math.min(totalPages, prev + 1))}
                      disabled={currentPage === totalPages}
                      style={{ padding: '6px 12px', borderRadius: '6px', border: '1px solid #e2e8f0', background: 'white', cursor: currentPage === totalPages ? 'not-allowed' : 'pointer' }}
                    >
                      Next
                    </button>
                  </div>
                )}
              </>
            )}
          </div>
        </div>
      </div>
      <style jsx>{`
        .premium-card {
            box-shadow: 0 1px 3px 0 rgba(0, 0, 0, 0.05), 0 1px 2px -1px rgba(0, 0, 0, 0.05);
            transition: all 0.2s cubic-bezier(0.4, 0, 0.2, 1);
        }
        .premium-card:hover {
            transform: translateY(-2px);
            box-shadow: 0 4px 6px -1px rgba(0,0,0,0.05), 0 2px 4px -2px rgba(0,0,0,0.05);
        }
        .db-loader {
          width: 24px;
          height: 24px;
          border: 3px solid #e2e8f0;
          border-top-color: #6366f1;
          border-radius: 50%;
          animation: spin 1s linear infinite;
        }
        @keyframes spin { to { transform: rotate(360deg); } }
      `}</style>
    </div>
  );
}
